package ledger

// Gỡ một gói luật (06.16 mục 23): bỏ lần nhập khỏi Detection engine, và khi gói đang dùng thì tạm dừng mọi luật của
// nó. Thứ tự khoá như lúc áp dụng (packageapply.go): khoá trần → rule_package_trust → rule → scan_task.

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// ActionPackageRemove là hành động kiểm toán của việc gỡ một gói luật.
const ActionPackageRemove = "rule_package.remove"

// packageRemoval là bằng chứng kiểm toán của một lần gỡ (06.16 mục 24.3).
type packageRemoval struct {
	Name    string      `json:"name"`    // Tên gói.
	Version string      `json:"version"` // Phiên bản của lần nhập bị gỡ.
	State   string      `json:"state"`   // Tình trạng lúc gỡ: pending, rejected hay applied.
	Paused  []uuid.UUID `json:"paused"`  // Luật vừa bị hệ thống tạm dừng; rỗng khi gói chưa được áp dụng.
}

// RemovedPackage là kết quả một lần gỡ.
type RemovedPackage struct {
	Name    string // Tên gói vừa gỡ.
	Version string // Phiên bản của lần nhập đó.
	Paused  int    // Số luật vừa bị tạm dừng.
}

// RemovePackage gỡ lần nhập id (06.16 mục 23), tất cả hoặc không gì cả.
//
// Gói chờ xem trước hay bị từ chối chỉ mất dòng của nó, không luật nào đổi. Gói đang dùng thì mọi luật mang tên gói rời
// gói: luật đang chạy bị tạm dừng với lý do left, luật đang tạm dừng hay Nháp giữ nguyên chế độ. Lần nhập được ghi vào
// rule_package_removed, nên Update Service được trả REMOVED và xoá tệp, còn lần giao tới muộn không làm gói sống lại.
// Nhập lại tệp là một lần nhập mới, được xem trước lại.
//
// Không đọc kho sự kiện, nên chạy được khi ClickHouse dừng.
//
// Tham số:
//   - rec:      nơi ghi kiểm toán, trong cùng giao dịch.
//   - by:       người gỡ.
//   - id:       lần nhập cần gỡ.
//   - expected: tình trạng người gỡ đang thấy: pending, rejected hay applied.
//
// Trả ErrPackageNotFound, ErrPackageChanged khi gói không còn ở tình trạng expected, audit.ErrWrite hay lỗi PostgreSQL.
// Lỗi nào thì cũng không có gì được lưu.
func (l *Ledger) RemovePackage(ctx context.Context, rec *audit.Recorder, by Author, id uuid.UUID, expected string) (RemovedPackage, error) {
	var out RemovedPackage
	err := l.inTx(ctx, func(tx *sql.Tx) error {
		// Khoá trần trước: từ đây không ai đổi chế độ, sửa luật hay áp dụng gói được.
		if err := lockCaps(ctx, tx); err != nil {
			return err
		}
		// Khoá dòng khoá đang tin: lượt báo và lượt giao của Update Service chờ, nên không chen lần nhập này vào lại.
		if _, err := lockTrust(ctx, tx); err != nil {
			return err
		}
		found, err := readPackages(ctx, tx, uuid.NullUUID{UUID: id, Valid: true}) // Valid: chỉ đọc đúng gói này.
		switch {
		case err != nil:
			return err
		case len(found) == 0:
			return ErrPackageNotFound
		case found[0].State != expected:
			// Ví dụ người gỡ thấy gói đang chờ mà người khác vừa áp dụng: gỡ lúc này là tạm dừng luật mà họ không biết.
			return ErrPackageChanged
		}
		info := found[0]
		// Mảng rỗng chứ không nil, để kiểm toán ghi [] thay vì null.
		paused := []uuid.UUID{}
		if info.State == contract.RulePackageApplied {
			if paused, err = leavePackage(ctx, tx, info.Name); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM rule_package WHERE package_id = $1`, id); err != nil {
			return fmt.Errorf("xoá gói luật: %w", err)
		}
		// ON CONFLICT: một mã đã gỡ có thể tới lần nữa khi database của Update Service bị lùi.
		if _, err := tx.ExecContext(ctx, `INSERT INTO rule_package_removed (package_id) VALUES ($1) ON CONFLICT DO NOTHING`, id); err != nil {
			return fmt.Errorf("ghi lần gỡ gói luật: %w", err)
		}
		out = RemovedPackage{Name: info.Name, Version: info.Version, Paused: len(paused)}
		return recordSuccess(ctx, tx, rec, by.packageEvent(ActionPackageRemove, id),
			packageRemoval{Name: info.Name, Version: info.Version, State: info.State, Paused: paused})
	})
	if err != nil {
		return RemovedPackage{}, err
	}
	return out, nil
}

// leavePackage đưa mọi luật của gói name ra khỏi gói: tạm dừng luật đang chạy, đánh dấu không còn trong gói, và bỏ dấu
// ẩn mà người vận hành đặt khi lùi bản (mục 27). Luật giữ tên gói, mã và phiên bản, để trang Luật nói được nó từ đâu
// ra và để lần nhập sau nhận lại đúng nó.
//
// Trả các luật vừa bị tạm dừng, hoặc lỗi PostgreSQL.
func leavePackage(ctx context.Context, tx *sql.Tx, name string) ([]uuid.UUID, error) {
	var (
		all  []string // Mọi luật của gói.
		left []string // Sẽ mang lý do left: vừa tạm dừng, hoặc hệ thống đã tạm dừng từ trước.
	)
	running := []uuid.UUID{} // Đang Chạy thử hoặc Bật: phải tạm dừng. Rỗng chứ không nil, cho kiểm toán.
	// NO KEY UPDATE theo rule_id, như applyPlan: lần ghi kết quả quét (FOR SHARE) chờ, và không khoá chéo với nó.
	if err := each(ctx, tx, func(rows *sql.Rows) error {
		var (
			id           uuid.UUID
			mode         string
			systemPaused bool // Hệ thống tạm dừng và chưa ai đổi từ đó.
		)
		if err := rows.Scan(&id, &mode, &systemPaused); err != nil {
			return err
		}
		all = append(all, id.String())
		switch {
		case mode == "trial" || mode == "alert":
			running = append(running, id)
			left = append(left, id.String())
		case systemPaused:
			// Ví dụ tạm dừng vì hết chỗ: nay lý do là rời gói, để lần nhập sau không tự bật nó như luật còn trong gói.
			left = append(left, id.String())
		}
		return nil
	}, `SELECT rule_id, mode, coalesce(mode = 'paused' AND package_pause_seq = change_seq, false)
		FROM rule WHERE package_name = $1 ORDER BY rule_id FOR NO KEY UPDATE`, name); err != nil {
		return nil, fmt.Errorf("khoá các luật của gói: %w", err)
	}
	// Một câu theo task_id, như applyPlan.
	if _, err := tx.ExecContext(ctx, `SELECT 1 FROM scan_task WHERE rule_id = ANY($1::uuid[])
		AND (kind = 'live' OR kind = 'gap' AND state IN ('active', 'waiting')) ORDER BY task_id FOR UPDATE`, all); err != nil {
		return nil, fmt.Errorf("khoá việc quét của các luật: %w", err)
	}
	for _, id := range running { // Tối đa 250 luật, bằng trần số luật đang chạy.
		if err := pauseRule(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE rule SET package_present = false, deleted_at = NULL WHERE package_name = $1`, name); err != nil {
		return nil, fmt.Errorf("đánh dấu luật rời gói: %w", err)
	}
	// Sau pauseRule, vì package_pause_seq phải bằng change_seq cuối cùng. Luật SOC đã tạm dừng không nằm trong left.
	if _, err := tx.ExecContext(ctx, `UPDATE rule SET package_pause = $2, package_pause_seq = change_seq WHERE rule_id = ANY($1::uuid[])`,
		left, pauseLeft); err != nil {
		return nil, fmt.Errorf("ghi lý do tạm dừng: %w", err)
	}
	return running, nil
}
