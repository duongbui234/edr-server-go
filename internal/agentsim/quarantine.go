package agentsim

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tệp này giữ sổ cách ly và việc đưa tệp vào khu cách ly (LLD 9.4 mục 7 bước 1, 3, 4). restore.go đưa tệp ra,
// inventory.go gửi bản kê.

// Trạng thái của một dòng trong sổ cách ly.
const (
	itemMoving   = 1 // Đang chuyển vào: đã ghi sổ, chưa chắc tệp đã chuyển xong.
	itemHeld     = 2 // Đang giữ.
	itemReturned = 3 // Đã trả: tệp đã về chỗ cũ, còn việc dọn.
)

// itemStateNames là tên trạng thái trong JSON của lệnh quarantine-list.
var itemStateNames = map[int]string{itemMoving: "moving", itemHeld: "held", itemReturned: "returned"}

// moveAttempts: số lần chép lại một tệp cứ bị ghi thêm trong lúc chép. Quá số này thì để tệp yên tới lần quét sau.
const moveAttempts = 5

// quarantineItem là một dòng của sổ cách ly.
type quarantineItem struct {
	id              string // UUID.
	state           int    // itemMoving, itemHeld hoặc itemReturned.
	fileID          int64  // Mã tệp trên đĩa lúc bị cách ly, để biết chỗ cũ có còn chính tệp đó không.
	path            string // Tên thật lúc bị cách ly; byte gốc, có thể không phải UTF-8.
	sha256          string // Hex; rỗng khi chưa tính được.
	size            int64  // Byte.
	detectionType   string // Vì sao bị cách ly.
	owner, acl      string // Trả lại khi khôi phục.
	quarantinedAtMs int64  // Giờ Máy, mili giây Unix.
}

// itemColumns là các cột scanItem đọc, theo thứ tự.
const itemColumns = `item_id, state, file_id, path, sha256, size, detection_type, owner, acl, quarantined_at_ms`

// scanItem đọc một dòng có các cột itemColumns. Lỗi của driver trả nguyên, gồm sql.ErrNoRows.
func scanItem(row interface{ Scan(...any) error }) (quarantineItem, error) {
	var i quarantineItem
	err := row.Scan(&i.id, &i.state, &i.fileID, &i.path, &i.sha256, &i.size, &i.detectionType, &i.owner, &i.acl, &i.quarantinedAtMs)
	return i, err
}

// quarantineItems đọc các dòng sổ; tail là phần WHERE, ORDER BY viết sẵn trong mã. Trả lỗi khi đọc tệp lỗi.
func quarantineItems(ctx context.Context, q sqlReader, tail string, args ...any) ([]quarantineItem, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+itemColumns+` FROM quarantine_item `+tail, args...)
	if err != nil {
		return nil, fmt.Errorf("đọc sổ cách ly: %w", err)
	}
	var (
		out  []quarantineItem
		item quarantineItem
	)
	for err == nil && rows.Next() {
		if item, err = scanItem(rows); err == nil {
			out = append(out, item)
		}
	}
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("đọc sổ cách ly: %w", err)
	}
	return out, nil
}

// storedContent đọc tệp của mục id trong khu cách ly. found = false khi không có, hoặc mới chép được một phần: bản dở
// thì không phải là tệp. Trả lỗi khi đọc tệp trạng thái lỗi.
func storedContent(ctx context.Context, q sqlReader, id string) (content []byte, found bool, err error) {
	err = q.QueryRowContext(ctx, `SELECT content FROM quarantine_file WHERE item_id = ? AND complete`, id).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("đọc khu cách ly: %w", err)
	}
	return content, true, nil
}

// isNotFound cho biết err là không có tệp ở đường dẫn hay mã đó.
func isNotFound(err error) bool { return errors.Is(err, errFileNotFound) }

// isolate đưa một tệp vào khu cách ly (bước 1). Sổ được ghi trước khi đụng tệp, và tệp được chuyển theo mã chứ không
// theo tên, nên bị tráo tên giữa chừng không làm chuyển nhầm tệp khác.
//
// Tham số:
//   - id:        mã tệp trên đĩa giả.
//   - detection: loại phát hiện.
//
// Trả mã mục cách ly, rỗng khi tệp vẫn ở chỗ cũ; detected = false khi tệp hoá ra được phép (ngoại lệ, loại trừ theo mã
// băm) hoặc đã biến mất. Lỗi khi đọc, ghi tệp trạng thái lỗi; việc dở được recover làm tiếp ở nhịp sau của bên chạy lệnh,
// hoặc ở đầu lần cách ly kế tiếp.
func (g *fileGuard) isolate(ctx context.Context, id int64, detection string) (itemID string, detected bool, err error) {
	g.moves.Lock()
	defer g.moves.Unlock()
	// Lần trước lỗi giữa chừng thì tệp này có thể còn ở chỗ cũ cùng một dòng Đang chuyển vào. Xử lý dòng đó trước, nếu
	// không mỗi lần thử lại thêm một dòng cho cùng một tệp.
	if err := g.finishMoves(ctx); err != nil {
		return "", false, err
	}
	item, err := g.recordMove(ctx, id, detection)
	if err != nil || item == nil {
		return "", false, err
	}
	g.step(IsolateRecorded)
	for range moveAttempts {
		content, err := g.copyIn(ctx, *item)
		if err != nil {
			return "", false, err
		}
		if content == nil { // Tệp vừa bị xoá, chưa chép được gì.
			return "", false, g.forget(ctx, item.id)
		}
		g.step(IsolateCopied)
		// Xét lại trên đúng nội dung vừa chép, trước khi chỗ cũ mất tệp: lúc đầu tệp có thể bị khoá nên chưa biết
		// mã, hoặc vừa bị ghi thêm.
		allowed, err := allowedHash(ctx, g.st.db, hashOf(content))
		if err != nil {
			return "", false, err
		}
		if allowed {
			return "", false, g.forget(ctx, item.id)
		}
		moved, err := g.removeOriginal(ctx, *item)
		if err != nil {
			return "", false, err
		}
		if !moved {
			continue // Nội dung vừa đổi: chép lại.
		}
		g.step(IsolateMoved)
		if err := g.hold(ctx, item.id); err != nil {
			return "", false, err
		}
		g.step(IsolateHeld)
		return item.id, true, nil
	}
	g.log.WarnContext(ctx, "tệp bị ghi liên tục nên chưa cách ly được, để lần kiểm sau", "path", item.path)
	return "", true, errors.Join(g.forget(ctx, item.id), g.reportDetected(ctx, *item))
}

// recordMove kiểm lần cuối rồi ghi dòng Đang chuyển vào, trong một giao dịch: policy vừa đổi thì hoặc được thấy ở đây,
// hoặc tới sau khi đã ghi sổ.
//
// Trả nil khi tệp được phép hoặc đã biến mất; lỗi khi đọc, ghi tệp lỗi.
func (g *fileGuard) recordMove(ctx context.Context, id int64, detection string) (*quarantineItem, error) {
	var item *quarantineItem
	err := g.st.inTx(ctx, "sổ cách ly", func(tx *sql.Tx) error {
		node, err := nodeByID(ctx, tx, id)
		if isNotFound(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if excluded, err := excludedPath(ctx, tx, node.path); err != nil || excluded {
			return err // Thư mục vừa được loại trừ, hoặc tệp vừa được chuyển vào đó, sau khi check đã xét.
		}
		sum := node.hash()
		if allowed, err := allowedHash(ctx, tx, sum); err != nil || allowed {
			return err
		}
		item = &quarantineItem{
			id: uuid.NewString(), state: itemMoving, fileID: node.id, path: node.path, sha256: sum, size: int64(len(node.content)),
			detectionType: detection, owner: node.owner, acl: node.acl, quarantinedAtMs: g.clock.Now().UnixMilli(),
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO quarantine_item (`+itemColumns+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			item.id, item.state, item.fileID, item.path, item.sha256, item.size, item.detectionType, item.owner, item.acl, item.quarantinedAtMs); err != nil {
			return fmt.Errorf("ghi sổ cách ly: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return item, nil
}

// copyIn chép tệp vào khu cách ly thành hai lần ghi, như chép một tệp lớn: bị giết ở giữa thì chỉ có bản dở.
//
// Trả nội dung đã chép đủ, không nil; nil khi tệp đã bị xoá trước khi chép được trọn. Lỗi khi đọc, ghi tệp lỗi.
func (g *fileGuard) copyIn(ctx context.Context, item quarantineItem) ([]byte, error) {
	write := func(part func([]byte) []byte, complete bool) ([]byte, error) {
		var content []byte
		err := g.st.inTx(ctx, "chép vào khu cách ly", func(tx *sql.Tx) error {
			node, err := nodeByID(ctx, tx, item.fileID)
			if isNotFound(err) {
				return nil
			}
			if err != nil {
				return err
			}
			content = notNil(part(node.content))
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO quarantine_file (item_id, content, complete) VALUES (?, ?, ?)
				ON CONFLICT (item_id) DO UPDATE SET content = excluded.content, complete = excluded.complete`,
				item.id, content, complete); err != nil {
				return fmt.Errorf("ghi khu cách ly: %w", err)
			}
			return nil
		})
		return content, err
	}
	if content, err := write(func(b []byte) []byte { return b[:len(b)/2] }, false); err != nil || content == nil {
		return nil, err
	}
	g.step(IsolateCopying)
	return write(func(b []byte) []byte { return b }, true)
}

// removeOriginal xoá tệp ở chỗ cũ, chỉ khi nó vẫn đúng nội dung vừa chép. Agent thật đổi tên qua handle nên không có
// khe hở này; đĩa giả chép rồi xoá, nên phải so để không làm mất phần chương trình khác vừa ghi thêm.
//
// Trả true khi chỗ cũ không còn tệp, kể cả khi người dùng vừa tự xoá nó: lúc đó khu cách ly giữ bản duy nhất. Trả
// false khi nội dung đã đổi. Lỗi khi ghi tệp lỗi.
func (g *fileGuard) removeOriginal(ctx context.Context, item quarantineItem) (bool, error) {
	moved := false
	err := g.st.inTx(ctx, "chuyển tệp vào khu cách ly", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM disk_node WHERE id = ? AND content = (SELECT content FROM quarantine_file WHERE item_id = ?)`,
			item.fileID, item.id); err != nil {
			return fmt.Errorf("xoá tệp ở chỗ cũ: %w", err)
		}
		_, err := nodeByID(ctx, tx, item.fileID)
		if moved = isNotFound(err); moved {
			return nil
		}
		return err
	})
	return moved, err
}

// hold đổi một mục sang Đang giữ và xếp sự kiện cách ly cùng cảnh báo tại máy, trong một giao dịch. Mã băm và cỡ tính
// lại từ chính bản đang nằm trong khu cách ly: tệp có thể đã bị ghi thêm ngay trước khi chuyển, và giữ mã cũ thì không
// bao giờ khôi phục được. Hàng đợi đầy thì sự kiện được ghi nợ. Trả lỗi khi đọc, ghi tệp lỗi.
func (g *fileGuard) hold(ctx context.Context, id string) error {
	err := g.st.inTx(ctx, "giữ tệp cách ly", func(tx *sql.Tx) error {
		content, found, err := storedContent(ctx, tx, id)
		if err != nil {
			return err
		}
		if !found {
			return fmt.Errorf("khu cách ly không có tệp của mục %s", id)
		}
		item, err := scanItem(tx.QueryRowContext(ctx, `
			UPDATE quarantine_item SET state = ?, sha256 = ?, size = ? WHERE item_id = ? RETURNING `+itemColumns,
			itemHeld, hashOf(content), len(content), id))
		if err != nil {
			return fmt.Errorf("ghi sổ cách ly: %w", err)
		}
		if err := g.oweEvent(ctx, tx, item, scanv1.QuarantineEvent_ACTION_ISOLATE, uuid.NewString()); err != nil {
			return err
		}
		if err := g.oweAlert(ctx, tx, item, uplinkv1.EndpointAlertV1_ACTION_QUARANTINED); err != nil {
			return err
		}
		_, err = g.st.moveOwedRecords(ctx, tx)
		return err
	})
	if err == nil {
		g.st.wakeSender()
		if g.held != nil {
			g.held(ctx, 1)
		}
	}
	return err
}

// oweEvent ghi nợ một sự kiện cách ly hoặc khôi phục thành công của item.
//
// Tham số:
//   - tx:          giao dịch đổi trạng thái của mục.
//   - action:      ACTION_ISOLATE hoặc ACTION_RESTORE.
//   - operationID: mã thao tác; với khôi phục là mã lệnh.
//
// Trả lỗi khi mã hoá hoặc ghi tệp lỗi.
func (g *fileGuard) oweEvent(ctx context.Context, tx *sql.Tx, item quarantineItem, action scanv1.QuarantineEvent_Action, operationID string) error {
	raw, err := proto.Marshal(&scanv1.ScanItemV1{
		EventTimeUnixMs: g.clock.Now().UnixMilli(), // Giờ Máy lúc thao tác xong.
		Body: &scanv1.ScanItemV1_QuarantineEvent{QuarantineEvent: &scanv1.QuarantineEvent{
			ItemId: item.id, FileName: wireText(baseName(item.path)), Action: action, Outcome: scanv1.QuarantineEvent_OUTCOME_SUCCESS,
			OperationId: operationID, Path: wireText(item.path), Sha256: item.sha256, DetectionType: wireText(item.detectionType),
			Size: &item.size,
		}},
	})
	if err != nil {
		return fmt.Errorf("mã hoá sự kiện cách ly: %w", err)
	}
	return oweRecord(ctx, tx, uplinkv1.Stream_STREAM_SCAN, item.id, raw)
}

// oweAlert ghi nợ cảnh báo tại máy của item. Mã mục cách ly đi cùng để từ cảnh báo tới được tệp, chỉ khi tệp thật sự
// đã bị cách ly. Trả lỗi khi mã hoá hoặc ghi tệp lỗi.
func (g *fileGuard) oweAlert(ctx context.Context, tx *sql.Tx, item quarantineItem, action uplinkv1.EndpointAlertV1_Action) error {
	finding := &uplinkv1.EndpointAlertV1{
		Uid:           item.id, // Mỗi lần phát hiện một mã riêng; mã mục cách ly đã duy nhất.
		DetectionType: wireText(item.detectionType),
		SeverityId:    4, // Mức OCSF "High", như phát hiện cố định của bộ quét giả.
		File:          &uplinkv1.FileObservationV1{Path: wireText(item.path), Sha256: item.sha256, Size: &item.size, Owner: wireText(item.owner)},
		Action:        action,
	}
	if action == uplinkv1.EndpointAlertV1_ACTION_QUARANTINED {
		finding.QuarantineItemId = item.id
	}
	raw, err := proto.Marshal(&uplinkv1.AlertItemV1{EventTimeUnixMs: g.clock.Now().UnixMilli(), Finding: finding})
	if err != nil {
		return fmt.Errorf("mã hoá cảnh báo tại máy: %w", err)
	}
	return oweRecord(ctx, tx, uplinkv1.Stream_STREAM_ALERT, item.id, raw)
}

// reportDetected báo một tệp xấu mà Agent không cách ly được. Trả lỗi khi ghi tệp lỗi.
func (g *fileGuard) reportDetected(ctx context.Context, item quarantineItem) error {
	if err := g.st.inTx(ctx, "cảnh báo tại máy", func(tx *sql.Tx) error {
		return g.oweAlert(ctx, tx, item, uplinkv1.EndpointAlertV1_ACTION_DETECTED)
	}); err != nil {
		return err
	}
	return g.st.queueOwedRecords(ctx)
}

// wireText sửa một chuỗi thành UTF-8 hợp lệ trước khi gửi, thay phần hỏng bằng U+FFFD (bước 4). Sai một byte là
// Gateway từ chối cả lô và luồng SCAN dừng. Khôi phục luôn dùng đường dẫn trong sổ, không dùng bản đã sửa.
func wireText(s string) string { return strings.ToValidUTF8(s, "\ufffd") }

// forget bỏ dòng sổ và bản chép của một mục mà tệp vẫn ở chỗ cũ. Trả lỗi khi ghi tệp lỗi.
func (g *fileGuard) forget(ctx context.Context, id string) error {
	return g.st.inTx(ctx, "bỏ mục cách ly", func(tx *sql.Tx) error { return dropItem(ctx, tx, id) })
}

// dropItem xoá bản trong khu cách ly và dòng sổ của mục id. Trả lỗi khi ghi tệp lỗi.
func dropItem(ctx context.Context, tx *sql.Tx, id string) error {
	for _, query := range []string{`DELETE FROM quarantine_file WHERE item_id = ?`, `DELETE FROM quarantine_item WHERE item_id = ?`} {
		if _, err := tx.ExecContext(ctx, query, id); err != nil {
			return fmt.Errorf("bỏ mục cách ly: %w", err)
		}
	}
	return nil
}

// recover làm tiếp mọi việc dở của khu cách ly: mục Đang chuyển vào rồi mục Đã trả, theo bảng ở LLD 9.4 mục 7. Phải xong
// một lần trước khi Agent quét hay làm lệnh; sau đó gọi lại mỗi nhịp, vì đĩa có thể lỗi cả khi Agent đang chạy.
//
// Trả lỗi khi đọc, ghi tệp lỗi.
func (g *fileGuard) recover(ctx context.Context) error {
	g.moves.Lock() // Mục mà một lần cách ly khác đang chuyển không phải là mục dở.
	defer g.moves.Unlock()
	if err := g.finishMoves(ctx); err != nil {
		return err
	}
	return g.settleReturned(ctx)
}

// finishMoves xử lý các mục Đang chuyển vào mà lần cách ly trước bỏ lại, vì Agent bị giết hoặc vì ghi đĩa lỗi. Bên gọi
// phải đang giữ g.moves. Trả lỗi khi đọc, ghi tệp lỗi.
func (g *fileGuard) finishMoves(ctx context.Context) error {
	items, err := quarantineItems(ctx, g.st.db, `WHERE state = ? ORDER BY rowid`, itemMoving)
	if err != nil {
		return err
	}
	for _, item := range items {
		stays, err := g.stillInPlace(ctx, item)
		if err == nil && stays {
			err = g.forget(ctx, item.id)
		} else if err == nil {
			err = g.hold(ctx, item.id)
		}
		if err != nil {
			return fmt.Errorf("làm tiếp mục cách ly %s: %w", item.id, err)
		}
	}
	return nil
}

// stillInPlace cho biết có được bỏ bản trong khu cách ly của một mục Đang chuyển vào không: khu cách ly chưa có bản
// trọn, hoặc chỗ cũ còn chính tệp đó. Mọi ca khác thì tệp đã rời chỗ cũ và bản cách ly có thể là bản duy nhất.
//
// So mã tệp, không so tên hay nội dung: tệp bị ghi thêm sau khi chép có nội dung khác nhưng chưa hề rời chỗ cũ, còn tệp
// cùng nội dung do người khác vừa đặt vào là một tệp khác. Trả lỗi khi đọc tệp lỗi.
func (g *fileGuard) stillInPlace(ctx context.Context, item quarantineItem) (bool, error) {
	_, found, err := storedContent(ctx, g.st.db, item.id)
	if err != nil || !found {
		return !found, err
	}
	node, err := nodeAt(ctx, g.st.db, item.path)
	if isNotFound(err) {
		return false, nil
	}
	return err == nil && node.id == item.fileID, err
}

// settleReturned dọn các mục Đã trả: xoá bản còn trong khu cách ly, rồi bỏ dòng sổ khi sự kiện của mục đã vào hàng đợi.
// Trả lỗi khi ghi tệp lỗi; gọi lại được.
func (g *fileGuard) settleReturned(ctx context.Context) error {
	return g.st.inTx(ctx, "dọn mục đã trả", func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM quarantine_file WHERE item_id IN (SELECT item_id FROM quarantine_item WHERE state = ?)`, itemReturned); err != nil {
			return fmt.Errorf("xoá bản đã trả: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM quarantine_item WHERE state = ? AND item_id NOT IN (SELECT item_id FROM owed_record)`, itemReturned); err != nil {
			return fmt.Errorf("bỏ dòng sổ đã trả: %w", err)
		}
		return nil
	})
}

// QuarantinedFile là một dòng của State.Quarantine.
type QuarantinedFile struct {
	ItemID        string    `json:"item_id"`         // Mã mục, trùng mã server thấy.
	State         string    `json:"state"`           // moving, held hoặc returned.
	Path          string    `json:"path"`            // Chỗ cũ.
	FileName      string    `json:"file_name"`       // Tên tệp.
	SHA256        string    `json:"sha256"`          // Mã băm ghi trong sổ; rỗng khi chưa tính được.
	Size          int64     `json:"size"`            // Cỡ ghi trong sổ, byte.
	DetectionType string    `json:"detection_type"`  // Vì sao bị cách ly.
	Owner         string    `json:"owner,omitempty"` // Chủ sở hữu cũ.
	ACL           string    `json:"acl,omitempty"`   // Quyền cũ.
	QuarantinedAt time.Time `json:"quarantined_at"`  // Giờ Máy lúc bị cách ly, UTC.
	StoredSHA256  string    `json:"stored_sha256"`   // Mã băm của bản đang nằm trong khu cách ly; rỗng khi không có.
}

// Quarantine liệt kê sổ cách ly theo mã mục, gồm cả mục đang chuyển dở, để lab và bài thử so với danh sách ở server. Trả
// lỗi khi đọc tệp lỗi.
func (s *State) Quarantine(ctx context.Context) ([]QuarantinedFile, error) {
	items, err := quarantineItems(ctx, s.db, `ORDER BY item_id`)
	if err != nil {
		return nil, err
	}
	out := make([]QuarantinedFile, 0, len(items)) // Không nil, để khu trống in ra [] thay vì null.
	for _, i := range items {
		f := QuarantinedFile{
			ItemID: i.id, State: itemStateNames[i.state], Path: i.path, FileName: baseName(i.path), SHA256: i.sha256, Size: i.size,
			DetectionType: i.detectionType, Owner: i.owner, ACL: i.acl, QuarantinedAt: time.UnixMilli(i.quarantinedAtMs).UTC(),
		}
		content, found, err := storedContent(ctx, s.db, i.id)
		if err != nil {
			return nil, err
		}
		if found {
			f.StoredSHA256 = hashOf(content)
		}
		out = append(out, f)
	}
	return out, nil
}
