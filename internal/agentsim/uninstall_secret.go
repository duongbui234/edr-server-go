package agentsim

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"slices"
)

// Tệp này giữ các bí mật mã gỡ trên đĩa và quy tắc bỏ chúng (LLD 9.7 mục 6.1). uninstall_delivery.go nghe server và gọi
// vào đây; uninstall_code.go dùng các bí mật này để kiểm mã.

// maxUninstallSecrets là số bí mật tối đa Agent giữ cho một bản cài. Bình thường có một hoặc hai; chỉ chạm trần sau vài
// lần khôi phục database liên tiếp.
const maxUninstallSecrets = 4

var (
	// errSecretChanged: server giao lại một phiên bản Agent đang giữ nhưng với giá trị khác. Server không dùng lại số cũ
	// (mục 6.2 bước 1), nên Agent không ghi đè: không biết bên nào sai thì giữ cái đã từng xác nhận.
	errSecretChanged = errors.New("bí mật mã gỡ vừa nhận trùng phiên bản đang giữ nhưng khác nội dung")
	// errOtherInstall: tin thuộc về một bản cài không còn là bản hiện tại của Máy, ví dụ phiên cũ đóng muộn sau khi Máy
	// đã đăng ký lại.
	errOtherInstall = errors.New("tin về bí mật mã gỡ thuộc bản cài khác với bản đang có trên Máy")
)

// droppedSecrets là quy tắc bỏ bí mật của mục 6.1, không đụng đĩa.
//
//   - Bỏ các số nhỏ hơn phiên bản server đang dùng, và chỉ khi Agent đang giữ chính phiên bản đó. Vừa nhận một số lớn
//     hơn thì chưa phải lý do để bỏ cái nào: server có thể chưa biết Agent đã lưu nó.
//   - Vượt maxUninstallSecrets thì bỏ số nhỏ nhất, trừ cái server đang dùng và trừ offered. Bỏ offered thì Agent sắp báo
//     đã lưu một thứ nó không còn giữ.
//
// Tham số:
//   - held:    các phiên bản đang giữ, tăng dần, gồm cả offered.
//   - current: phiên bản server nói đang dùng để tính mã; 0 khi không nói (Gateway bản cũ) hoặc chưa có.
//   - offered: phiên bản vừa lưu; 0 khi tin này không giao bí mật nào.
//
// Trả các phiên bản phải bỏ, tăng dần; nil khi không bỏ gì.
func droppedSecrets(held []int64, current, offered int64) []int64 {
	var dropped, kept []int64
	using := slices.Contains(held, current)
	for _, v := range held {
		if using && v < current && v != offered {
			dropped = append(dropped, v)
		} else {
			kept = append(kept, v)
		}
	}
	for _, v := range kept {
		if len(held)-len(dropped) <= maxUninstallSecrets {
			break
		}
		if v != current && v != offered {
			dropped = append(dropped, v)
		}
	}
	return dropped
}

// saveSecret lưu một bí mật vừa nhận cạnh các bí mật đang có, rồi áp droppedSecrets, trong một giao dịch: Agent chỉ được
// báo STORED sau khi hàm này trả nil.
//
// Tham số:
//   - agentID: bản cài của phiên nhận bí mật, từ chứng chỉ của phiên.
//   - version: phiên bản của bí mật, dương.
//   - current: phiên bản server nói đang dùng; 0 khi không nói.
//   - value:   bí mật dạng rõ. Bên gọi tự xoá khỏi bộ nhớ.
//
// Lưu lại đúng cái đang có là thành công. Bí mật của bản cài cũ trên Máy bị bỏ từ đây, vì bản cài mới đã có mã gỡ của
// riêng nó (mục 3.4). Trả errOtherInstall, errSecretChanged, hoặc lỗi đĩa; khi đó không có gì đổi. Lỗi không chứa bí mật.
func (s *State) saveSecret(ctx context.Context, agentID string, version, current int64, value []byte) error {
	return s.inTx(ctx, "bí mật mã gỡ", func(tx *sql.Tx) error {
		if err := requireInstall(ctx, tx, agentID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO uninstall_secret (agent_id, version, secret) VALUES (?, ?, ?) ON CONFLICT DO NOTHING`, agentID, version, value); err != nil {
			return fmt.Errorf("ghi bí mật mã gỡ: %w", err)
		}
		var stored []byte
		if err := tx.QueryRowContext(ctx, `SELECT secret FROM uninstall_secret WHERE agent_id = ? AND version = ?`, agentID, version).Scan(&stored); err != nil {
			return fmt.Errorf("đọc lại bí mật mã gỡ: %w", err)
		}
		defer clear(stored)
		if subtle.ConstantTimeCompare(stored, value) != 1 {
			return errSecretChanged
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM uninstall_secret WHERE agent_id <> ?`, agentID); err != nil {
			return fmt.Errorf("bỏ bí mật mã gỡ của bản cài cũ: %w", err)
		}
		_, err := dropSecrets(ctx, tx, agentID, current, version)
		return err
	})
}

// useSecret ghi nhận server đang dùng phiên bản current để tính mã, và bỏ các bí mật cũ hơn khi Agent giữ đúng phiên bản
// đó.
//
// Trả true khi Agent đang giữ current; false thì bên gọi báo LOST. Lỗi errOtherInstall, hoặc lỗi đĩa.
func (s *State) useSecret(ctx context.Context, agentID string, current int64) (held bool, err error) {
	err = s.inTx(ctx, "bí mật mã gỡ", func(tx *sql.Tx) error {
		if err := requireInstall(ctx, tx, agentID); err != nil {
			return err
		}
		held, err = dropSecrets(ctx, tx, agentID, current, 0)
		return err
	})
	return held && err == nil, err
}

// holdsSecret cho biết Agent có giữ bí mật version của bản cài agentID không, không bỏ gì. Trả lỗi khi đọc tệp lỗi.
func (s *State) holdsSecret(ctx context.Context, agentID string, version int64) (bool, error) {
	held, err := heldVersions(ctx, s.db, agentID)
	return slices.Contains(held, version), err
}

// requireInstall kiểm agentID là bản cài hiện tại của Máy. Trả errOtherInstall khi không phải; lỗi khi đọc tệp lỗi.
func requireInstall(ctx context.Context, tx *sql.Tx, agentID string) error {
	var same bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM identity WHERE id = ? AND agent_id = ?)`, currentInstall, agentID).Scan(&same); err != nil {
		return fmt.Errorf("đọc bản cài hiện tại: %w", err)
	}
	if !same {
		return errOtherInstall
	}
	return nil
}

// dropSecrets áp droppedSecrets lên đĩa cho bản cài agentID, trong giao dịch của phía gọi.
//
// Trả true khi Agent đang giữ current; lỗi khi đọc, ghi tệp lỗi.
func dropSecrets(ctx context.Context, tx *sql.Tx, agentID string, current, offered int64) (bool, error) {
	held, err := heldVersions(ctx, tx, agentID)
	if err != nil {
		return false, err
	}
	for _, version := range droppedSecrets(held, current, offered) {
		if _, err := tx.ExecContext(ctx, `DELETE FROM uninstall_secret WHERE agent_id = ? AND version = ?`, agentID, version); err != nil {
			return false, fmt.Errorf("bỏ bí mật mã gỡ cũ: %w", err)
		}
	}
	return slices.Contains(held, current), nil
}

// heldVersions đọc các phiên bản bí mật đang giữ của bản cài agentID, tăng dần. Trả lỗi khi đọc tệp lỗi.
func heldVersions(ctx context.Context, q sqlReader, agentID string) ([]int64, error) {
	rows, err := q.QueryContext(ctx, `SELECT version FROM uninstall_secret WHERE agent_id = ? ORDER BY version`, agentID)
	if err != nil {
		return nil, fmt.Errorf("đọc phiên bản bí mật mã gỡ: %w", err)
	}
	var (
		held    []int64
		version int64
	)
	for err == nil && rows.Next() {
		if err = rows.Scan(&version); err == nil {
			held = append(held, version)
		}
	}
	// Đóng trước khi ghi: giao dịch chỉ có một kết nối.
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("đọc phiên bản bí mật mã gỡ: %w", err)
	}
	return held, nil
}

// storedSecret là một bí mật mã gỡ đọc từ đĩa để kiểm mã.
type storedSecret struct {
	agentID string // Bản cài mà bí mật thuộc về; có thể là bản cài trước trên cùng Máy.
	value   []byte // 32 byte dạng rõ; bên gọi xoá bằng clearSecrets.
}

// uninstallSecrets đọc mọi bí mật đang giữ, của cả bản cài cũ. Trả lỗi khi đọc tệp lỗi; khi đó phần đã đọc được xoá khỏi
// bộ nhớ.
func (s *State) uninstallSecrets(ctx context.Context) ([]storedSecret, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT agent_id, secret FROM uninstall_secret ORDER BY agent_id, version`)
	if err != nil {
		return nil, fmt.Errorf("đọc bí mật mã gỡ: %w", err)
	}
	var out []storedSecret
	for err == nil && rows.Next() {
		var secret storedSecret
		if err = rows.Scan(&secret.agentID, &secret.value); err == nil {
			out = append(out, secret)
		}
	}
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		clearSecrets(out)
		return nil, fmt.Errorf("đọc bí mật mã gỡ: %w", err)
	}
	return out, nil
}

// clearSecrets xoá các bí mật dạng rõ khỏi bộ nhớ (CODING_STANDARDS "Bí mật trong bộ nhớ").
func clearSecrets(secrets []storedSecret) {
	for _, s := range secrets {
		clear(s.value)
	}
}
