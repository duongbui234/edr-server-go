package agentsim

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

const (
	// commandKeep: số lệnh gần nhất luôn giữ lại (LLD 9.3 mục 7 quy tắc 10).
	// Xoá mã lệnh quá sớm thì server gửi lại sau khôi phục là Agent quét lần hai.
	commandKeep = 1000
	// snapshotResend: số lệnh gần nhất xếp lại ảnh chụp khi có hàng đợi mới
	// (quy tắc 9). Bằng số này để không vượt trần của Gateway cho một Agent.
	snapshotResend = 100
)

// commandRecord là một dòng của sổ lệnh.
type commandRecord struct {
	id            string                       // Mã lệnh từ server.
	kind          uplinkv1.CommandKind         // Loại lệnh; UNSPECIFIED khi server mới hơn gửi loại Agent chưa biết.
	mode          uplinkv1.ScanMode            // Kiểu quét; có thể là số Agent chưa biết. Chỉ có nghĩa ở lệnh quét.
	itemID        string                       // Mục cách ly phải khôi phục; rỗng ở lệnh quét.
	sha256        []byte                       // Nội dung server cho phép khôi phục, 32 byte; rỗng ở lệnh quét.
	expiresAtMs   int64                        // Hạn theo giờ server.
	state         uplinkv1.CommandState        // Trạng thái hiện tại.
	startedAtMs   int64                        // Giờ Máy lúc bắt đầu; 0 khi chưa.
	finishedAtMs  int64                        // Giờ Máy lúc xong hoặc dừng; 0 khi chưa.
	reason        uplinkv1.CommandResultReason // Lý do khi Lỗi hoặc Bị gián đoạn; WAITING_SCAN khi Đã nhận mà chờ lịch.
	detail        []byte                       // Lời giải thích, đã cắt.
	scanID        string                       // Mã lần quét khi xong.
	numFiles      uint32                       // Số tệp đã quét.
	numDetections uint32                       // Số phát hiện.
}

// snapshot dựng ảnh chụp đầy đủ của lệnh cho luồng COMMAND_RESULT.
func (c commandRecord) snapshot() *uplinkv1.CommandResultItemV1 {
	item := &uplinkv1.CommandResultItemV1{
		CommandId:        c.id,
		State:            c.state,
		StartedAtUnixMs:  c.startedAtMs,
		FinishedAtUnixMs: c.finishedAtMs,
		Reason:           c.reason,
		Detail:           c.detail,
	}
	if c.state == uplinkv1.CommandState_COMMAND_STATE_SUCCEEDED && c.kind == uplinkv1.CommandKind_COMMAND_KIND_SCAN {
		// Số liệu đi cùng trạng thái Xong trong một bản ghi (Đ3), nên server
		// không có lúc nào thấy Xong mà chưa có số.
		item.Result = &uplinkv1.CommandResultItemV1_Scan{Scan: &uplinkv1.ScanCommandResult{
			ScanId: c.scanID, NumFiles: c.numFiles, NumDetections: c.numDetections,
		}}
	}
	return item
}

// commandColumns là các cột scanCommand đọc, theo thứ tự.
const commandColumns = `command_id, kind, scan_mode, item_id, sha256, expires_at_ms, state, started_at_ms, finished_at_ms,
	reason, detail, scan_id, num_files, num_detections`

// scanCommand đọc một dòng có các cột commandColumns. Lỗi của driver trả nguyên.
func scanCommand(row interface{ Scan(...any) error }) (commandRecord, error) {
	var (
		c                         commandRecord
		kind, mode, state, reason int32 // Enum lưu dạng số.
	)
	err := row.Scan(&c.id, &kind, &mode, &c.itemID, &c.sha256, &c.expiresAtMs, &state, &c.startedAtMs, &c.finishedAtMs,
		&reason, &c.detail, &c.scanID, &c.numFiles, &c.numDetections)
	c.kind, c.mode = uplinkv1.CommandKind(kind), uplinkv1.ScanMode(mode)
	c.state, c.reason = uplinkv1.CommandState(state), uplinkv1.CommandResultReason(reason)
	return c, err
}

// acceptCommand ghi một lệnh vừa nhận vào sổ (quy tắc 1, 2). Lệnh mới vào ở
// RECEIVED. Lệnh đã có mã thì sổ giữ nguyên và chỉ xếp lại ảnh chụp, nên không
// bao giờ quét lần hai.
//
// Tham số:
//   - ctx: huỷ thì bỏ giao dịch; server gửi lại lệnh sau.
//   - cmd: frame Command của Gateway.
//
// Trả lỗi khi mã lệnh trống hoặc ghi tệp lỗi; khi đó Agent chưa nhận lệnh.
func (s *State) acceptCommand(ctx context.Context, cmd *uplinkv1.Command) error {
	if cmd.GetCommandId() == "" {
		return errors.New("frame Command thiếu mã lệnh")
	}
	kind := uplinkv1.CommandKind_COMMAND_KIND_UNSPECIFIED // Loại lệnh bản này chưa biết: nhận vào sổ rồi báo Lỗi.
	switch cmd.GetBody().(type) {
	case *uplinkv1.Command_Scan:
		kind = uplinkv1.CommandKind_COMMAND_KIND_SCAN
	case *uplinkv1.Command_Restore:
		kind = uplinkv1.CommandKind_COMMAND_KIND_RESTORE
	}
	return s.changeCommand(ctx, cmd.GetCommandId(), nil, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO command (command_id, kind, scan_mode, item_id, sha256, expires_at_ms, state) VALUES (?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (command_id) DO NOTHING`,
			cmd.GetCommandId(), int32(kind), int32(cmd.GetScan().GetMode()),
			cmd.GetRestore().GetItemId(), notNil(cmd.GetRestore().GetSha256()), cmd.GetExpiresAtUnixMs(),
			int32(uplinkv1.CommandState_COMMAND_STATE_RECEIVED)); err != nil {
			return fmt.Errorf("ghi lệnh vào sổ: %w", err)
		}
		// Bỏ lệnh cũ nhất ngoài commandKeep, chỉ khi đã xong và đã báo xong.
		if _, err := tx.ExecContext(ctx, `
			DELETE FROM command WHERE state >= ? AND `+snapshotQueued+`
			  AND ordinal <= (SELECT max(ordinal) FROM command) - ?`,
			int32(uplinkv1.CommandState_COMMAND_STATE_SUCCEEDED), commandKeep); err != nil {
			return fmt.Errorf("dọn sổ lệnh: %w", err)
		}
		return nil
	})
}

// saveCommand ghi trạng thái mới của lệnh vào sổ và xếp ảnh chụp trong cùng
// giao dịch. Hàng đợi đầy thì sổ vẫn được ghi, ảnh chụp xếp sau.
//
// Tham số:
//   - ctx:    huỷ thì bỏ giao dịch.
//   - c:      dòng mới; phải đã có trong sổ.
//   - report: báo cáo quét đi cùng kết quả (quy tắc 5); nil khi không có. Xếp
//     được cả hai hoặc không cái nào.
//
// Trả lỗi khi ghi tệp lỗi; phía gọi giữ trạng thái trong bộ nhớ và thử lại.
func (s *State) saveCommand(ctx context.Context, c commandRecord, report *scanv1.ScanItemV1) error {
	return s.changeCommand(ctx, c.id, report, func(tx *sql.Tx) error { return updateCommand(ctx, tx, c) })
}

// updateCommand ghi trạng thái, giờ, lý do và kết quả của c vào sổ, trong giao dịch
// của phía gọi. Trả lỗi khi ghi tệp lỗi.
func updateCommand(ctx context.Context, tx *sql.Tx, c commandRecord) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE command SET state = ?, started_at_ms = ?, finished_at_ms = ?, reason = ?, detail = ?,
		                   scan_id = ?, num_files = ?, num_detections = ?
		WHERE command_id = ?`,
		int32(c.state), c.startedAtMs, c.finishedAtMs, int32(c.reason), notNil(c.detail),
		c.scanID, c.numFiles, c.numDetections, c.id); err != nil {
		return fmt.Errorf("ghi trạng thái lệnh: %w", err)
	}
	return nil
}

// changeCommand chạy change trên sổ rồi xếp ảnh chụp của lệnh id, trong một
// giao dịch. Phần xếp hàng nằm trong SAVEPOINT: hàng đợi đầy chỉ bỏ phần này.
//
// Tham số:
//   - ctx:    huỷ thì bỏ giao dịch.
//   - id:     lệnh cần xếp ảnh chụp sau khi đổi.
//   - report: báo cáo quét đi cùng; nil khi không có.
//   - change: câu ghi sổ của phía gọi.
//
// Trả lỗi của change hoặc của tệp. Hàng đợi đầy không phải lỗi.
func (s *State) changeCommand(ctx context.Context, id string, report *scanv1.ScanItemV1, change func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch sổ lệnh: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := change(tx); err != nil {
		return err
	}
	queued, err := s.queueSnapshot(ctx, tx, id, report)
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit sổ lệnh: %w", err)
	}
	if queued {
		s.wakeSender()
	}
	return nil
}

// queueSnapshot xếp ảnh chụp hiện tại của lệnh id, kèm report nếu có. Ảnh chụp
// giống bản đang chờ gửi thì không xếp thêm: server gửi lại lệnh mỗi 60 giây
// khi chưa thấy xác nhận, không chặn ở đây thì hàng đợi đầy bản trùng.
//
// Trả true khi đã xếp; false khi không cần xếp hoặc hàng đợi đầy (ghi lại là còn
// nợ, queueOwedSnapshots xếp sau); lỗi của tệp.
func (s *State) queueSnapshot(ctx context.Context, tx *sql.Tx, id string, report *scanv1.ScanItemV1) (bool, error) {
	c, err := scanCommand(tx.QueryRowContext(ctx, `SELECT `+commandColumns+` FROM command WHERE command_id = ?`, id))
	if err != nil {
		return false, fmt.Errorf("đọc sổ lệnh: %w", err)
	}
	stream := uplinkv1.Stream_STREAM_COMMAND_RESULT
	var waiting bool
	if err := tx.QueryRowContext(ctx, `
		SELECT `+snapshotQueued+` AND queued_seq > coalesce((SELECT acked_seq FROM stream_progress WHERE stream = ?), 0)
		FROM command WHERE command_id = ?`, int(stream), id).Scan(&waiting); err != nil {
		return false, fmt.Errorf("đọc ảnh chụp đang chờ: %w", err)
	}
	if waiting {
		return false, nil
	}

	var seq int64 // Số của ảnh chụp trên luồng COMMAND_RESULT.
	queued, err := whenRoom(ctx, tx, func() error {
		var err error
		seq, err = s.queueItems(ctx, tx, c, report)
		return err
	})
	if err != nil {
		return false, err
	}
	if !queued {
		// Ghi là còn nợ, kể cả khi trạng thái này đã từng được xếp (báo lại định kỳ,
		// server gửi lại lệnh): queueOwedSnapshots xếp ngay khi có chỗ.
		if _, err := tx.ExecContext(ctx, `UPDATE command SET `+owedSnapshot+` WHERE command_id = ?`, id); err != nil {
			return false, fmt.Errorf("ghi ảnh chụp còn nợ: %w", err)
		}
		return false, nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE command SET queued_state = state, queued_reason = reason, queued_seq = ? WHERE command_id = ?`, seq, id); err != nil {
		return false, fmt.Errorf("ghi ảnh chụp đã xếp: %w", err)
	}
	return true, nil
}

// queueItems mã hoá và xếp báo cáo quét (nếu có) rồi ảnh chụp của c.
//
// Trả số của ảnh chụp trên luồng COMMAND_RESULT; *QueueFullError khi thiếu chỗ,
// phía gọi phải bỏ cả phần đã xếp; lỗi mã hoá hoặc lỗi tệp.
func (s *State) queueItems(ctx context.Context, tx *sql.Tx, c commandRecord, report *scanv1.ScanItemV1) (int64, error) {
	if report != nil {
		item, err := proto.Marshal(report)
		if err != nil {
			return 0, fmt.Errorf("mã hoá báo cáo quét: %w", err)
		}
		if _, _, err := s.enqueueTx(ctx, tx, uplinkv1.Stream_STREAM_SCAN, streamVersion, [][]byte{item}, int64(elementPayloadSize(item))); err != nil {
			return 0, err
		}
	}
	item, err := proto.Marshal(c.snapshot())
	if err != nil {
		return 0, fmt.Errorf("mã hoá kết quả lệnh: %w", err)
	}
	_, seq, err := s.enqueueTx(ctx, tx, uplinkv1.Stream_STREAM_COMMAND_RESULT, streamVersion, [][]byte{item}, int64(elementPayloadSize(item)))
	return seq, err
}

// queueOwedSnapshots xếp ảnh chụp của các lệnh mà lần trước hàng đợi đầy, hoặc
// của hàng đợi vừa tạo lại.
//
// Tham số:
//   - ctx:    huỷ thì dừng giữa chừng.
//   - report: dựng lại báo cáo quét của lệnh đã xong, vì lần trước cả hai cùng
//     không xếp được.
//
// Trả lỗi khi đọc, ghi tệp lỗi. Hàng đợi còn đầy thì thôi, lần gọi sau thử lại.
func (s *State) queueOwedSnapshots(ctx context.Context, report func(commandRecord) *scanv1.ScanItemV1) error {
	rows, err := s.db.QueryContext(ctx, `SELECT `+commandColumns+`, queued_seq FROM command WHERE NOT (`+snapshotQueued+`) ORDER BY ordinal`)
	if err != nil {
		return fmt.Errorf("đọc ảnh chụp còn nợ: %w", err)
	}
	type owed struct {
		command commandRecord
		seq     int64 // -1: báo cáo quét đã được xếp một lần, xem owedSnapshot.
	}
	var list []owed
	for rows.Next() {
		var o owed
		if o.command, err = scanCommand(rowWithSeq{rows, &o.seq}); err != nil {
			break
		}
		list = append(list, o)
	}
	// Đóng trước khi ghi: tệp chỉ có một kết nối.
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return fmt.Errorf("đọc ảnh chụp còn nợ: %w", err)
	}
	for _, o := range list {
		var item *scanv1.ScanItemV1
		if o.seq >= 0 {
			item = report(o.command)
		}
		if err := s.changeCommand(ctx, o.command.id, item, func(*sql.Tx) error { return nil }); err != nil {
			return err
		}
	}
	return nil
}

// rowWithSeq cho scanCommand đọc một dòng có thêm cột queued_seq ở cuối.
type rowWithSeq struct {
	rows *sql.Rows // Con trỏ dòng của queueOwedSnapshots.
	seq  *int64    // Nơi nhận queued_seq.
}

// Scan đọc các cột của commandColumns vào dest rồi cột queued_seq vào seq.
func (r rowWithSeq) Scan(dest ...any) error { return r.rows.Scan(append(dest, r.seq)...) }

// requeueSnapshot xếp lại ảnh chụp của một lệnh dù trạng thái không đổi (quy
// tắc 8). Trả lỗi khi đọc, ghi tệp lỗi.
func (s *State) requeueSnapshot(ctx context.Context, id string) error {
	return s.changeCommand(ctx, id, nil, func(*sql.Tx) error { return nil })
}

// unfinishedCommands đọc các lệnh chưa có kết quả cuối, theo thứ tự nhận. Trả
// lỗi khi đọc tệp lỗi.
func (s *State) unfinishedCommands(ctx context.Context) ([]commandRecord, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+commandColumns+` FROM command WHERE state < ? ORDER BY ordinal`,
		int32(uplinkv1.CommandState_COMMAND_STATE_SUCCEEDED))
	if err != nil {
		return nil, fmt.Errorf("đọc sổ lệnh: %w", err)
	}
	var list []commandRecord
	for rows.Next() {
		c, scanErr := scanCommand(rows)
		if scanErr != nil {
			err = scanErr
			break
		}
		list = append(list, c)
	}
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("đọc sổ lệnh: %w", err)
	}
	return list, nil
}

// scanningByCommand cho biết Agent có đang quét theo lệnh không. Lần quét đó bị ngắt thì không tự chạy lại, nên việc nâng cấp
// chờ nó (06.21 mục 8.3 bước 4). Lệnh mới nhận mà chưa quét thì không tính: khởi động lại xong nó vẫn chạy. Trả lỗi khi đọc
// tệp lỗi.
func (s *State) scanningByCommand(ctx context.Context) (bool, error) {
	var scanning bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM command WHERE state = ? AND kind = ?)`,
		int32(uplinkv1.CommandState_COMMAND_STATE_RUNNING), int32(uplinkv1.CommandKind_COMMAND_KIND_SCAN)).Scan(&scanning); err != nil {
		return false, fmt.Errorf("đọc sổ lệnh: %w", err)
	}
	return scanning, nil
}

// snapshotQueued là điều kiện "ảnh chụp cuối đã xếp hàng nói đúng dòng sổ hiện tại". So cả lý
// do: lệnh đang ở Đã nhận mà chuyển sang chờ lần quét theo lịch thì trạng thái không đổi, nhưng
// trang Lệnh phải biết (LLD 9.3 mục 24 bước 10).
const snapshotQueued = `queued_state = state AND queued_reason = reason`

// owedSnapshot là phần SET đánh dấu một lệnh còn nợ ảnh chụp. queued_seq = -1 cho
// biết báo cáo quét của lệnh đã được xếp một lần: xếp lại nó thì server thấy hai lần
// quét. Chỉ lệnh đã xong mới có báo cáo; ảnh chụp của lệnh còn chờ hay đang chạy mà bị
// đánh dấu như vậy thì báo cáo thật sau này sẽ không được gửi.
//
// Số 3 là COMMAND_STATE_SUCCEEDED, trạng thái cuối nhỏ nhất.
const owedSnapshot = `queued_state = 0, queued_seq = CASE WHEN queued_state = state AND state >= 3 THEN -1 ELSE queued_seq END`

// forgetSnapshots đánh dấu snapshotResend lệnh gần nhất là còn nợ ảnh chụp, vì
// NewQueue vừa bỏ các bản ghi chưa Ack. Chạy trong giao dịch của NewQueue. Trả lỗi
// khi ghi tệp lỗi.
func forgetSnapshots(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `
		UPDATE command SET `+owedSnapshot+`
		WHERE ordinal > (SELECT max(ordinal) FROM command) - ?`, snapshotResend); err != nil {
		return fmt.Errorf("đánh dấu ảnh chụp cần xếp lại: %w", err)
	}
	return nil
}
