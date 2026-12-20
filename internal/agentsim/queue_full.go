package agentsim

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// DefaultQueueLimitBytes là trần payload chờ gửi mặc định của một Agent,
// cộng mọi luồng (06.1 "Hàng đợi simulator", Q20): 64 MiB.
const DefaultQueueLimitBytes int64 = 64 << 20

// maxQueueLimitBytes chặn trần quá lớn (1 TiB): queueLevel nhân số byte với
// 100, trần lớn hơn thế có thể tràn int64 và cũng không phải cấu hình thật.
const maxQueueLimitBytes int64 = 1 << 40

// RejectQueueFull: hàng đợi đầy mà không còn telemetry để bỏ, chỉ còn cảnh
// báo tại máy và lịch sử bảo vệ (06.1 "Hàng đợi simulator", Q21), nên bản
// ghi mới bị từ chối trước khi cấp số.
const RejectQueueFull RecordRejectReason = "queue_full"

// SetQueueLimit đặt trần byte payload chờ gửi của mọi luồng. Gọi ngay sau
// OpenState, trước khi xếp hàng; lệnh edr-agent-sim lấy giá trị từ
// EDR_AGENT_SIM_QUEUE_LIMIT_BYTES, ca thử đầy dùng 64 KiB.
//
// Tham số:
//   - limit: số byte tối đa, tính như elementPayloadSize cho từng bản ghi.
//
// Trả lỗi khi limit không dương (0 không có nghĩa "không giới hạn") hoặc
// lớn hơn 1 TiB; khi đó trần cũ giữ nguyên.
func (s *State) SetQueueLimit(limit int64) error {
	if limit <= 0 || limit > maxQueueLimitBytes {
		return fmt.Errorf("trần hàng đợi %d byte, phải dương và không quá %d byte", limit, maxQueueLimitBytes)
	}
	s.queueLimit = limit
	return nil
}

// QueueFullError: Enqueue từ chối vì hàng đợi đầy và bỏ hết telemetry đang
// chờ cũng không đủ chỗ (06.1 "Hàng đợi simulator"). Không bản ghi nào của
// lần gọi được cấp số; hàng đợi, kể cả telemetry, giữ nguyên; bộ đếm
// RejectQueueFull của luồng đã tăng Rejected.
type QueueFullError struct {
	// Stream: luồng của các bản ghi bị từ chối.
	Stream uplinkv1.Stream
	// Rejected: số bản ghi của lần gọi (đã cộng vào bộ đếm).
	Rejected int
	// NeededBytes: payload các bản ghi đó cần.
	NeededBytes int64
	// AvailableBytes: chỗ có được nếu bỏ hết telemetry đang chờ, cộng chỗ
	// còn trống (âm khi trần vừa bị hạ dưới mức đang dùng).
	AvailableBytes int64
	// LimitBytes: trần hiện hành.
	LimitBytes int64
}

// Error mô tả lỗi cho log, không kèm nội dung bản ghi.
func (e *QueueFullError) Error() string {
	return fmt.Sprintf("hàng đợi đầy: %d bản ghi của luồng %s cần %d byte, chỉ có %d byte kể cả khi bỏ hết telemetry (trần %d byte)",
		e.Rejected, e.Stream, e.NeededBytes, e.AvailableBytes, e.LimitBytes)
}

// makeRoom dọn chỗ cho needed byte trong giao dịch xếp hàng (06.1 "Hàng đợi
// simulator" và "Khai báo khoảng đã bỏ"). Đủ chỗ thì không làm gì. Thiếu thì
// bỏ telemetry cũ nhất, vừa đủ, và ghi hoặc nối dài khoảng đã bỏ của luồng
// telemetry trong cùng giao dịch, để khoảng không bao giờ mất khi bản ghi đã
// mất. Không đụng luồng khác: cảnh báo tại máy và lịch sử bảo vệ được giữ.
//
// Tham số:
//   - ctx:    huỷ thì bỏ lần đọc, ghi.
//   - tx:     giao dịch của Enqueue; phía gọi rollback khi có lỗi.
//   - needed: payload các bản ghi sắp xếp hàng cần.
//
// Trả nil khi đã đủ chỗ. *QueueFullError (chưa có Stream, Rejected) khi bỏ
// hết telemetry vẫn thiếu; khi đó chưa xoá gì. Lỗi khi đọc, ghi tệp lỗi
// hoặc hàng đợi telemetry đứt dãy.
func (s *State) makeRoom(ctx context.Context, tx *sql.Tx, needed int64) error {
	var used int64
	if err := tx.QueryRowContext(ctx, `SELECT payload_bytes FROM queue_usage WHERE id = 1`).Scan(&used); err != nil {
		return fmt.Errorf("đọc dung lượng hàng đợi: %w", err)
	}
	free := s.queueLimit - used
	if needed <= free {
		return nil
	}
	shortfall := needed - free
	telemetry := uplinkv1.Stream_STREAM_TELEMETRY
	rows, err := tx.QueryContext(ctx,
		`SELECT seq, payload_bytes FROM queue_record WHERE stream = ? ORDER BY seq`, int(telemetry))
	if err != nil {
		return fmt.Errorf("đọc telemetry để bỏ: %w", err)
	}
	var (
		firstDropped, lastDropped int64 // Khoảng sẽ bỏ; 0 khi chưa chọn bản nào.
		freed                     int64 // Payload các bản ghi đã chọn bỏ.
	)
	for freed < shortfall && rows.Next() {
		var seq, size int64
		if err := rows.Scan(&seq, &size); err != nil {
			_ = rows.Close()
			return fmt.Errorf("đọc telemetry để bỏ: %w", err)
		}
		if firstDropped == 0 {
			firstDropped = seq
		}
		lastDropped = seq
		freed += size
	}
	// Đóng trước khi ghi: giao dịch chỉ có một kết nối (SetMaxOpenConns(1)).
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return fmt.Errorf("đọc telemetry để bỏ: %w", err)
	}
	if freed < shortfall {
		return &QueueFullError{NeededBytes: needed, AvailableBytes: free + freed, LimitBytes: s.queueLimit}
	}
	if _, err := tx.ExecContext(ctx,
		`DELETE FROM queue_record WHERE stream = ? AND seq BETWEEN ? AND ?`, int(telemetry), firstDropped, lastDropped); err != nil {
		return fmt.Errorf("bỏ telemetry cũ: %w", err)
	}
	return recordDroppedRange(ctx, tx, telemetry, firstDropped, lastDropped)
}

// recordDroppedRange ghi khoảng first..last vừa bỏ của luồng: nối dài khoảng
// đang có hoặc tạo khoảng mới ngay sau mốc. Khoảng phải liền với phần đã
// có, vì bản ghi bị bỏ luôn là bản cũ nhất còn chờ.
//
// Tham số:
//   - ctx:         huỷ thì bỏ lần ghi.
//   - tx:          giao dịch đã xoá bản ghi.
//   - stream:      luồng bị bỏ.
//   - first, last: số đầu, số cuối vừa bỏ.
//
// Trả lỗi khi đọc, ghi tệp lỗi hoặc khoảng không liền (tệp hỏng: số đã bỏ
// mà server không bao giờ được báo).
func recordDroppedRange(ctx context.Context, tx *sql.Tx, stream uplinkv1.Stream, first, last int64) error {
	var gapFirst, gapLast int64
	err := tx.QueryRowContext(ctx, `SELECT first_seq, last_seq FROM queue_gap WHERE stream = ?`, int(stream)).Scan(&gapFirst, &gapLast)
	switch {
	case err == nil:
		if first != gapLast+1 {
			return fmt.Errorf("luồng %s bỏ từ số %d nhưng khoảng đã bỏ kết thúc ở %d", stream, first, gapLast)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE queue_gap SET last_seq = ? WHERE stream = ?`, last, int(stream)); err != nil {
			return fmt.Errorf("nối dài khoảng đã bỏ: %w", err)
		}
		return nil
	case !errors.Is(err, sql.ErrNoRows):
		return fmt.Errorf("đọc khoảng đã bỏ: %w", err)
	}
	var acked int64
	if err := tx.QueryRowContext(ctx, `SELECT acked_seq FROM stream_progress WHERE stream = ?`, int(stream)).Scan(&acked); err != nil {
		return fmt.Errorf("đọc mốc: %w", err)
	}
	if first != acked+1 {
		return fmt.Errorf("luồng %s bỏ từ số %d nhưng mốc là %d", stream, first, acked)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO queue_gap (stream, first_seq, last_seq, reason) VALUES (?, ?, ?, ?)`,
		int(stream), first, last, int32(uplinkv1.GapReason_GAP_REASON_QUEUE_FULL)); err != nil {
		return fmt.Errorf("ghi khoảng đã bỏ: %w", err)
	}
	return nil
}

// pendingGap đọc khoảng đã bỏ mà server chưa xác nhận của luồng, dạng
// GapNotice sẵn để gửi (06.1 "Khai báo khoảng đã bỏ" bước 1).
//
// Tham số:
//   - ctx:    huỷ thì bỏ lần đọc.
//   - stream: luồng cần đọc.
//
// Trả GapNotice với dropped_records = last − first + 1; nil khi không có
// khoảng. Lỗi khi đọc tệp lỗi.
func (s *State) pendingGap(ctx context.Context, stream uplinkv1.Stream) (*uplinkv1.GapNotice, error) {
	var (
		first, last int64
		reason      int32 // GapReason lưu dạng số.
	)
	err := s.db.QueryRowContext(ctx, `SELECT first_seq, last_seq, reason FROM queue_gap WHERE stream = ?`, int(stream)).
		Scan(&first, &last, &reason)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("đọc khoảng đã bỏ: %w", err)
	}
	return &uplinkv1.GapNotice{
		Stream:         stream,
		FirstSeq:       first,
		LastSeq:        last,
		DroppedRecords: uint64(last - first + 1), // #nosec G115 -- CHECK của bảng: last ≥ first
		Reason:         uplinkv1.GapReason(reason),
	}, nil
}

// QueueLevel là mức đầy của hàng đợi so với trần (06.1 "Hàng đợi
// simulator"), như Agent thật cảnh báo người vận hành.
type QueueLevel int

const (
	// QueueLevelNormal: dưới 80% trần.
	QueueLevelNormal QueueLevel = iota
	// QueueLevelWarning: từ 80% tới dưới 95% trần.
	QueueLevelWarning
	// QueueLevelCritical: từ 95% trần trở lên; sắp phải bỏ telemetry.
	QueueLevelCritical
)

// String trả tên mức cho log.
func (l QueueLevel) String() string {
	switch l {
	case QueueLevelWarning:
		return "warning"
	case QueueLevelCritical:
		return "critical"
	}
	return "normal"
}

// queueLevel tính mức đầy của used byte so với trần limit. So bằng số
// nguyên (used × 100 với limit × ngưỡng) để 80% của 65 536 byte (52 428,8)
// không bị làm tròn: 52 429 byte đã là cảnh báo.
//
// Tham số:
//   - used:  payload đang chờ gửi.
//   - limit: trần, dương.
//
// Trả mức; không lỗi.
func queueLevel(used, limit int64) QueueLevel {
	switch {
	case used*100 >= limit*95:
		return QueueLevelCritical
	case used*100 >= limit*80:
		return QueueLevelWarning
	}
	return QueueLevelNormal
}

// QueueUsage là mức dùng của hàng đợi gửi (06.1 "Hàng đợi simulator"):
// payload so với trần, và riêng dung lượng thật của tệp SQLite.
type QueueUsage struct {
	// PayloadBytes: payload đang chờ gửi, cộng mọi luồng.
	PayloadBytes int64
	// LimitBytes: trần hiện hành.
	LimitBytes int64
	// Level: mức đầy của PayloadBytes so với LimitBytes.
	Level QueueLevel
	// FileBytes: dung lượng tệp SQLite chính cộng hai tệp -wal, -shm trên
	// đĩa. Lớn hơn payload (định danh, chỉ mục, trang trống, nhật ký WAL),
	// nên đo riêng thay vì suy từ payload.
	FileBytes int64
}

// QueueUsage đo mức dùng hàng đợi. Lệnh gửi ghi log cảnh báo theo Level.
//
// Tham số:
//   - ctx: huỷ thì bỏ lần đọc.
//
// Trả mức dùng; lỗi khi đọc tệp lỗi hay không stat được tệp chính.
func (s *State) QueueUsage(ctx context.Context) (QueueUsage, error) {
	usage := QueueUsage{LimitBytes: s.queueLimit}
	if err := s.db.QueryRowContext(ctx, `SELECT payload_bytes FROM queue_usage WHERE id = 1`).Scan(&usage.PayloadBytes); err != nil {
		return QueueUsage{}, fmt.Errorf("đọc dung lượng hàng đợi: %w", err)
	}
	usage.Level = queueLevel(usage.PayloadBytes, usage.LimitBytes)
	for _, suffix := range stateFileSuffixes {
		info, err := os.Stat(s.path + suffix)
		// Tệp -wal, -shm có thể chưa có (vừa checkpoint, chưa ghi lần nào).
		if errors.Is(err, fs.ErrNotExist) && suffix != "" {
			continue
		}
		if err != nil {
			return QueueUsage{}, fmt.Errorf("đo tệp trạng thái: %w", err)
		}
		usage.FileBytes += info.Size()
	}
	return usage, nil
}

// QueuedRecords đếm bản ghi đang chờ gửi của một luồng, như độ sâu hàng
// đợi Agent thật báo trong Status (04.2 mục 11).
//
// Tham số:
//   - ctx:    huỷ thì bỏ lần đọc.
//   - stream: luồng cần đếm.
//
// Trả số bản ghi; lỗi khi đọc tệp lỗi.
func (s *State) QueuedRecords(ctx context.Context, stream uplinkv1.Stream) (int64, error) {
	var n int64
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM queue_record WHERE stream = ?`, int(stream)).Scan(&n); err != nil {
		return 0, fmt.Errorf("đếm bản ghi chờ gửi: %w", err)
	}
	return n, nil
}
