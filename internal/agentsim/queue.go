package agentsim

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// QueueEpoch trả queue_epoch của hàng đợi; lần đầu thì sinh và lưu.
//
// Tham số:
//   - ctx: huỷ thì bỏ lần đọc, ghi.
//
// Trả 16 byte epoch. Lỗi khi đọc, ghi tệp hay nguồn ngẫu nhiên lỗi.
func (s *State) QueueEpoch(ctx context.Context) ([]byte, error) {
	var epoch []byte
	err := s.db.QueryRowContext(ctx, `SELECT queue_epoch FROM queue WHERE id = 1`).Scan(&epoch)
	if err == nil {
		return epoch, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("đọc queue_epoch: %w", err)
	}
	epoch = make([]byte, uplinkcontract.QueueEpochBytes)
	if _, err := rand.Read(epoch); err != nil {
		return nil, fmt.Errorf("sinh queue_epoch: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO queue (id, queue_epoch) VALUES (1, ?)`, epoch); err != nil {
		return nil, fmt.Errorf("lưu queue_epoch: %w", err)
	}
	return epoch, nil
}

// NewQueue bỏ hàng đợi gửi hiện tại và tạo hàng đợi mới, khi Gateway báo hàng
// đợi đã nghỉ (06.1, QUEUE_EPOCH_RETIRED): epoch mới, mọi luồng đánh số lại từ
// 1, mốc về 0. Bản ghi chưa Ack của hàng đợi cũ bị bỏ, không gửi lại: server
// đã tính chúng vào khoảng mất loại 2 khi hàng đợi đó nghỉ. Định danh Agent
// (chứng chỉ, install_id) giữ nguyên, khác RemoveState.
//
// Tham số:
//   - ctx: huỷ thì bỏ giao dịch; hàng đợi cũ giữ nguyên.
//
// Trả số bản ghi chưa Ack đã bỏ, cộng mọi luồng, để phía gọi ghi log. Lỗi khi
// đọc, ghi tệp hay nguồn ngẫu nhiên lỗi; khi đó không có gì đổi.
func (s *State) NewQueue(ctx context.Context) (int64, error) {
	epoch := make([]byte, uplinkcontract.QueueEpochBytes)
	if _, err := rand.Read(epoch); err != nil {
		return 0, fmt.Errorf("sinh queue_epoch: %w", err)
	}
	// Một giao dịch: bị giết giữa chừng thì hoặc còn nguyên hàng đợi cũ, hoặc
	// đã có hàng đợi mới rỗng; không bao giờ epoch mới đi cùng số của epoch cũ.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mở giao dịch hàng đợi mới: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var dropped int64
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM queue_record`).Scan(&dropped); err != nil {
		return 0, fmt.Errorf("đếm bản ghi bỏ lại: %w", err)
	}
	// Xoá bản ghi trước dòng tiến độ mà chúng tham chiếu.
	if _, err := tx.ExecContext(ctx, `DELETE FROM queue_record`); err != nil {
		return 0, fmt.Errorf("bỏ bản ghi của hàng đợi cũ: %w", err)
	}
	// Khoảng đã bỏ thuộc hàng đợi cũ: server đã tính cả nó vào khoảng loại 2
	// khi hàng đợi nghỉ, nên không khai báo nữa.
	if _, err := tx.ExecContext(ctx, `DELETE FROM queue_gap`); err != nil {
		return 0, fmt.Errorf("bỏ khoảng của hàng đợi cũ: %w", err)
	}
	// Không còn dòng tiến độ thì luồng bắt đầu lại từ 1 (lastSeq tạo lại dòng
	// với last_seq 0) và Hello không báo mốc nào, tức mốc 0 cho mọi luồng.
	if _, err := tx.ExecContext(ctx, `DELETE FROM stream_progress`); err != nil {
		return 0, fmt.Errorf("bỏ tiến độ của hàng đợi cũ: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO queue (id, queue_epoch) VALUES (1, ?)
		ON CONFLICT (id) DO UPDATE SET queue_epoch = excluded.queue_epoch`, epoch); err != nil {
		return 0, fmt.Errorf("lưu queue_epoch mới: %w", err)
	}
	if err := forgetSnapshots(ctx, tx); err != nil {
		return 0, err
	}
	// Tin gỡ cũng mất theo hàng đợi cũ: Uninstaller xếp lại nó với số mới.
	if _, err := tx.ExecContext(ctx, `UPDATE uninstall SET event_seq = 0`); err != nil {
		return 0, fmt.Errorf("quên số của tin gỡ: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("commit hàng đợi mới: %w", err)
	}
	// Sự kiện cách ly chưa Ack vừa mất theo hàng đợi cũ: lệnh session đang chạy
	// phải gửi lại bản kê (LLD 9.4 mục 7 bước 2). Tiến trình khởi động lại thì
	// luôn gửi, nên không cần nhớ trên đĩa.
	s.renewed.Store(true)
	return dropped, nil
}

// RecordRejectReason là lý do simulator từ chối một bản ghi trước khi cấp
// số; mỗi lý do có bộ đếm riêng theo luồng (bảng record_rejection).
type RecordRejectReason string

// RejectTooLarge: lô chỉ chứa bản ghi đó đã dài hơn
// uplinkcontract.MaxBatchPayloadBytes (kế hoạch Q47), nên không lô nào gửi
// được nó.
const RejectTooLarge RecordRejectReason = "too_large"

// RecordTooLargeError: Enqueue từ chối các bản ghi mà riêng lô một phần tử
// của chúng đã vượt trần byte (kế hoạch Q47). Chỉ các bản ghi này không được
// cấp số; các bản hợp lệ cùng lần gọi vẫn được xếp hàng. Bộ đếm
// RejectTooLarge của luồng đã tăng một cho mỗi bản ghi bị từ chối.
type RecordTooLargeError struct {
	// Stream: loại dữ liệu của bản ghi.
	Stream uplinkv1.Stream
	// Indexes: vị trí trong items của Enqueue của mọi bản ghi bị từ chối,
	// tăng dần; độ dài là số đã cộng vào bộ đếm.
	Indexes []int
	// PayloadBytes: độ dài payload của lô chỉ chứa bản ghi bị từ chối đầu
	// tiên, tính cả tag và độ dài bao ngoài.
	PayloadBytes int
}

// Error mô tả lỗi cho log, không kèm nội dung bản ghi.
func (e *RecordTooLargeError) Error() string {
	return fmt.Sprintf("bản ghi %v của luồng %s quá lớn: lô một phần tử của bản đầu dài %d byte, trần %d byte (%d bản ghi bị từ chối)",
		e.Indexes, e.Stream, e.PayloadBytes, uplinkcontract.MaxBatchPayloadBytes, len(e.Indexes))
}

// Enqueue cấp số thứ tự liền mạch cho các bản ghi rồi lưu vào hàng đợi của
// luồng, trong một giao dịch (06.1: mỗi luồng một dãy bắt đầu từ 1).
//
// Trước khi cấp số, đo payload của lô chỉ chứa từng bản ghi (kế hoạch Q47).
// Bản ghi vượt uplinkcontract.MaxBatchPayloadBytes bị từ chối riêng: không
// được cấp số, nên số kế tiếp vẫn liền mạch và không cần GapNotice. Các bản
// còn lại của lần gọi vẫn được xếp hàng theo thứ tự với số liền nhau. Bộ đếm
// theo luồng tăng một cho mỗi bản ghi quá lớn. Không cắt nội dung bản ghi.
// Xếp xong thì đánh thức Hold đang chạy trên cùng State.
//
// Hàng đợi giữ tối đa trần SetQueueLimit byte payload, cộng mọi luồng (06.1
// "Hàng đợi simulator", Q20–Q21). Thiếu chỗ thì bỏ telemetry cũ nhất, vừa
// đủ, và ghi khoảng đã bỏ trong cùng giao dịch; lần gửi sau khai báo khoảng
// bằng GapNotice trước. Cảnh báo tại máy và lịch sử bảo vệ không bao giờ bị
// bỏ. Bỏ hết telemetry vẫn thiếu thì cả lần gọi bị từ chối trước khi cấp
// số, không bỏ gì, và bộ đếm RejectQueueFull của luồng tăng số bản ghi.
//
// Tham số:
//   - ctx:    huỷ thì bỏ giao dịch.
//   - stream: luồng của bản ghi.
//   - items:  bản ghi đã mã hoá (với telemetry: một TelemetryItemV1 mỗi phần tử).
//
// Trả số đầu và số cuối đã cấp cho các bản hợp lệ. Lỗi: *RecordTooLargeError
// khi có bản ghi quá lớn, kèm số đã cấp cho phần còn lại (0, 0 khi mọi bản
// đều quá lớn); *QueueFullError khi hàng đợi đầy mà không bỏ được đủ
// telemetry; lỗi khi items rỗng, hàng đợi đứt dãy hoặc ghi tệp lỗi (khi đó
// không bản nào được xếp hàng).
func (s *State) Enqueue(ctx context.Context, stream uplinkv1.Stream, items [][]byte) (first, last int64, err error) {
	if len(items) == 0 {
		return 0, 0, errors.New("không có bản ghi nào để xếp hàng")
	}
	var (
		tooLarge *RecordTooLargeError
		accepted [][]byte // Bản ghi được cấp số, giữ thứ tự của items.
		needed   int64    // Payload của các bản được nhận, để dọn chỗ dưới trần.
	)
	for i, item := range items {
		size := elementPayloadSize(item)
		if size > uplinkcontract.MaxBatchPayloadBytes {
			if tooLarge == nil {
				tooLarge = &RecordTooLargeError{Stream: stream, PayloadBytes: size}
			}
			tooLarge.Indexes = append(tooLarge.Indexes, i)
			continue
		}
		accepted = append(accepted, item)
		needed += int64(size)
	}
	if tooLarge != nil {
		// Đếm trước khi mở giao dịch: tệp chỉ có một kết nối. Bản bị từ chối
		// vẫn được đếm khi phần còn lại sau đó gặp hàng đợi đầy.
		if err := s.countRejected(ctx, stream, RejectTooLarge, len(tooLarge.Indexes)); err != nil {
			return 0, 0, err
		}
		if len(accepted) == 0 {
			return 0, 0, tooLarge
		}
	}
	first, last, err = s.enqueueAccepted(ctx, stream, accepted, needed)
	if err != nil {
		return 0, 0, err
	}
	// Status do chính vòng gửi xếp rồi gửi ngay, nên không cần đánh thức nó.
	if stream != uplinkv1.Stream_STREAM_STATUS {
		s.wakeSender()
	}
	if tooLarge != nil {
		return first, last, tooLarge
	}
	return first, last, nil
}

// wakeSender báo cho Hold đang chạy trên cùng State là vừa có bản ghi mới. Gọi
// sau khi giao dịch xếp hàng đã commit. Không bao giờ chờ.
func (s *State) wakeSender() {
	select {
	case s.queued <- struct{}{}:
	default: // Đã có tín hiệu chưa đọc: lần gửi tới lấy cả phần này.
	}
}

// enqueueAccepted là phần ghi của Enqueue cho các bản ghi đã qua kiểm cỡ:
// dọn chỗ dưới trần rồi cấp số liền mạch và lưu, trong một giao dịch.
//
// Tham số:
//   - ctx:    huỷ thì bỏ giao dịch.
//   - stream: luồng của bản ghi.
//   - items:  bản ghi đã qua kiểm cỡ, khác rỗng.
//   - needed: tổng payload của items, để dọn chỗ dưới trần.
//
// Trả số đầu và số cuối đã cấp; *QueueFullError khi hàng đợi đầy mà không bỏ
// được đủ telemetry (bộ đếm RejectQueueFull tăng len(items)); lỗi khi hàng
// đợi đứt dãy hoặc ghi tệp lỗi.
func (s *State) enqueueAccepted(ctx context.Context, stream uplinkv1.Stream, items [][]byte, needed int64) (first, last int64, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("mở giao dịch hàng đợi: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if first, last, err = s.enqueueTx(ctx, tx, stream, streamVersion, items, needed); err != nil {
		var full *QueueFullError
		if !errors.As(err, &full) {
			return 0, 0, err
		}
		// Rollback trước khi ghi bộ đếm: tệp chỉ có một kết nối, giao dịch
		// còn mở thì countRejected chờ mãi. Rollback bỏ cả dòng tiến độ
		// lastSeq vừa tạo, nên luồng chưa có bản ghi vẫn như chưa từng có.
		_ = tx.Rollback()
		full.Stream, full.Rejected = stream, len(items)
		if err := s.countRejected(ctx, stream, RejectQueueFull, len(items)); err != nil {
			return 0, 0, err
		}
		return 0, 0, full
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("commit hàng đợi: %w", err)
	}
	return first, last, nil
}

// enqueueTx dọn chỗ dưới trần, cấp số liền mạch và lưu bản ghi trong giao dịch
// tx của phía gọi. Sổ lệnh dùng nó để ghi trạng thái và ảnh chụp cùng lúc.
//
// Tham số:
//   - ctx:     huỷ thì bỏ lần ghi.
//   - tx:      giao dịch của phía gọi; phía gọi commit hay rollback.
//   - stream:  luồng của bản ghi.
//   - version: payload_version của lô phải mang bản ghi; streamVersion là phiên
//     bản thường của luồng.
//   - items:   bản ghi đã qua kiểm cỡ, khác rỗng.
//   - needed:  tổng payload của items.
//
// Trả số đầu và số cuối đã cấp; *QueueFullError (chưa điền Stream, Rejected)
// khi không bỏ được đủ telemetry, lúc đó chưa bỏ bản nào và chưa cấp số nào;
// lỗi khi hàng đợi đứt dãy hoặc ghi tệp lỗi.
func (s *State) enqueueTx(ctx context.Context, tx *sql.Tx, stream uplinkv1.Stream, version uint32, items [][]byte, needed int64) (first, last int64, err error) {
	if last, err = lastSeq(ctx, tx, stream); err != nil {
		return 0, 0, err
	}
	if err := s.makeRoom(ctx, tx, needed); err != nil {
		return 0, 0, err
	}
	first = last + 1
	// Một giờ cho cả lần xếp hàng: Status tính tuổi bản ghi chờ lâu nhất từ đây.
	enqueuedAt := s.clock.Now().UnixMilli()
	for _, item := range items {
		last++
		if _, err := tx.ExecContext(ctx, `INSERT INTO queue_record (stream, seq, item, enqueued_at_ms, payload_version) VALUES (?, ?, ?, ?, ?)`,
			int(stream), last, item, enqueuedAt, version); err != nil {
			return 0, 0, fmt.Errorf("lưu bản ghi: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE stream_progress SET last_seq = ? WHERE stream = ?`, last, int(stream)); err != nil {
		return 0, 0, fmt.Errorf("ghi số cuối: %w", err)
	}
	return first, last, nil
}

// streamVersion ở queue_record.payload_version nghĩa là bản ghi đi trong lô có
// phiên bản thường của luồng, do bên gửi biết. Chỉ bản kê cách ly ghi số khác.
const streamVersion uint32 = 0

// queuedBatch là một lô sắp gửi, đọc từ hàng đợi.
type queuedBatch struct {
	first   int64    // Số của bản ghi đầu; 0 khi hàng đợi rỗng.
	version uint32   // payload_version chung của mọi bản ghi trong lô; streamVersion là phiên bản thường.
	items   [][]byte // Bản ghi, theo thứ tự số.
}

// pending đọc lô kế tiếp của luồng: các bản ghi chưa nhận Ack đầu hàng đợi,
// theo thứ tự số, trong hai trần của một lô (kế hoạch Q12). Bản ghi khác
// payload_version mở lô mới: Gateway đọc cả lô theo một phiên bản, nên bản kê
// cách ly không bao giờ chung lô với sự kiện khác (LLD 9.4 mục 8.1).
//
// Tham số:
//   - ctx:      huỷ thì bỏ lần đọc.
//   - stream:   luồng cần đọc.
//   - limit:    số bản ghi tối đa của lô (uplinkcontract.MaxBatchRecords).
//   - maxBytes: độ dài payload tối đa của lô, tính cả tag và độ dài bao
//     ngoài từng phần tử (uplinkcontract.MaxBatchPayloadBytes).
//
// Trả lô; lô không có bản ghi nào khi hàng đợi rỗng. Bản ghi
// đầu luôn được lấy, kể cả khi riêng nó đã vượt maxBytes (tệp trạng thái có
// từ trước khi Enqueue kiểm cỡ): Gateway sẽ từ chối lô đó bằng INVALID_BATCH
// và luồng dừng để đối soát, thay vì kẹt mãi ở một lô rỗng.
func (s *State) pending(ctx context.Context, stream uplinkv1.Stream, limit, maxBytes int) (queuedBatch, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT seq, item, payload_version FROM queue_record WHERE stream = ? ORDER BY seq LIMIT ?`, int(stream), limit)
	if err != nil {
		return queuedBatch{}, fmt.Errorf("đọc hàng đợi: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var (
		batch queuedBatch
		size  int // Độ dài payload nếu ghép các bản ghi hiện có thành một lô.
	)
	for rows.Next() {
		var (
			seq     int64
			item    []byte
			version uint32
		)
		if err := rows.Scan(&seq, &item, &version); err != nil {
			return queuedBatch{}, fmt.Errorf("đọc bản ghi: %w", err)
		}
		if batch.first == 0 {
			batch.first, batch.version = seq, version
		}
		// Bản ghi đã nhận Ack bị xoá theo dãy, nên số còn lại phải liền mạch.
		if seq != batch.first+int64(len(batch.items)) {
			return queuedBatch{}, fmt.Errorf("hàng đợi luồng %s đứt dãy ở số %d", stream, seq)
		}
		if version != batch.version {
			break
		}
		// Thêm bản ghi này mà vượt trần byte thì lô dừng ở bản trước; bản
		// này mở lô sau. Không bao giờ dừng ở lô rỗng.
		framed := elementPayloadSize(item)
		if len(batch.items) > 0 && size+framed > maxBytes {
			break
		}
		size += framed
		batch.items = append(batch.items, item)
	}
	return batch, rows.Err()
}

// ack ghi mốc server đã nhận và bỏ các bản ghi tới mốc khỏi hàng đợi (06.1:
// Ack và HelloResult lũy kế theo từng luồng).
//
// Tham số:
//   - ctx:    huỷ thì bỏ giao dịch.
//   - cursor: luồng và mốc server trả. Mốc thấp hơn mốc đã lưu (Ack trễ) thì
//     giữ mốc cũ; mốc vượt số đã cấp là lỗi của server, báo lỗi.
//
// Trả nil khi đã lưu; lỗi khi mốc vượt số đã cấp hoặc ghi tệp lỗi.
func (s *State) ack(ctx context.Context, cursor *uplinkv1.Cursor) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch Ack: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	stream, acked := int(cursor.GetStream()), cursor.GetAckedSeq()
	last, err := lastSeq(ctx, tx, cursor.GetStream())
	if err != nil {
		return err
	}
	if acked > last {
		return fmt.Errorf("server báo mốc %d của luồng %s vượt số đã cấp %d", acked, cursor.GetStream(), last)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE stream_progress SET acked_seq = max(acked_seq, ?) WHERE stream = ?`, acked, stream); err != nil {
		return fmt.Errorf("ghi mốc: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM queue_record WHERE stream = ? AND seq <= ?`, stream, acked); err != nil {
		return fmt.Errorf("bỏ bản ghi đã nhận: %w", err)
	}
	// Cắt phần khoảng đã bỏ mà server đã có: cả khoảng khi server đã ghi
	// GapNotice (Ack hay HelloResult tới last_seq), phần đầu khi server đã
	// nhận các bản ghi đó trước khi Agent bỏ (Ack bị mất).
	if _, err := tx.ExecContext(ctx, `DELETE FROM queue_gap WHERE stream = ? AND last_seq <= ?`, stream, acked); err != nil {
		return fmt.Errorf("bỏ khoảng server đã nhận: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE queue_gap SET first_seq = ? + 1 WHERE stream = ? AND first_seq <= ?`, acked, stream, acked); err != nil {
		return fmt.Errorf("cắt khoảng server đã nhận: %w", err)
	}
	return tx.Commit()
}

// lastSeq tạo dòng tiến độ của luồng nếu chưa có, rồi trả số đã cấp cho bản
// ghi gần nhất. Enqueue và ack cùng cần bước này trong giao dịch của mình.
//
// Tham số:
//   - ctx:    huỷ thì bỏ lần đọc.
//   - tx:     giao dịch của phía gọi.
//   - stream: luồng cần đọc.
//
// Trả last_seq (0 với luồng chưa có bản ghi nào); lỗi khi đọc, ghi tệp lỗi.
func lastSeq(ctx context.Context, tx *sql.Tx, stream uplinkv1.Stream) (int64, error) {
	if _, err := tx.ExecContext(ctx, `INSERT INTO stream_progress (stream) VALUES (?) ON CONFLICT DO NOTHING`, int(stream)); err != nil {
		return 0, fmt.Errorf("tạo tiến độ luồng: %w", err)
	}
	var last int64
	if err := tx.QueryRowContext(ctx, `SELECT last_seq FROM stream_progress WHERE stream = ?`, int(stream)).Scan(&last); err != nil {
		return 0, fmt.Errorf("đọc số cuối: %w", err)
	}
	return last, nil
}

// countRejected cộng n vào bộ đếm bản ghi bị từ chối của (luồng, lý do),
// trong giao dịch riêng: bản ghi bị từ chối không vào hàng đợi nên không có
// giao dịch xếp hàng nào để đi cùng.
//
// Tham số:
//   - ctx:    huỷ thì bỏ lần ghi.
//   - stream: loại dữ liệu của bản ghi.
//   - reason: lý do từ chối.
//   - n:      số bản ghi bị từ chối, ≥ 1.
//
// Trả lỗi khi ghi tệp lỗi.
func (s *State) countRejected(ctx context.Context, stream uplinkv1.Stream, reason RecordRejectReason, n int) error {
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO record_rejection (stream, reason, count) VALUES (?, ?, ?)
		ON CONFLICT (stream, reason) DO UPDATE SET count = count + excluded.count`,
		int(stream), string(reason), n); err != nil {
		return fmt.Errorf("ghi bộ đếm bản ghi bị từ chối: %w", err)
	}
	return nil
}

// RejectedRecords đọc bộ đếm bản ghi simulator đã từ chối trước khi cấp số,
// theo loại dữ liệu và lý do (kế hoạch Q47), như Agent thật báo trong Status.
//
// Tham số:
//   - ctx:    huỷ thì bỏ lần đọc.
//   - stream: loại dữ liệu.
//   - reason: lý do từ chối.
//
// Trả số bản ghi đã từ chối, 0 khi chưa từng có. Lỗi khi đọc tệp lỗi.
func (s *State) RejectedRecords(ctx context.Context, stream uplinkv1.Stream, reason RecordRejectReason) (int64, error) {
	var n int64
	err := s.db.QueryRowContext(ctx,
		`SELECT count FROM record_rejection WHERE stream = ? AND reason = ?`, int(stream), string(reason)).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("đọc bộ đếm bản ghi bị từ chối: %w", err)
	}
	return n, nil
}

// StreamProgress là tiến độ của một luồng trong hàng đợi gửi, như Agent thật
// báo trong Status (04.2 mục 11): số đã cấp, mốc server đã nhận.
type StreamProgress struct {
	// LastSeq: số đã cấp cho bản ghi gần nhất; 0 khi luồng chưa có bản ghi.
	LastSeq int64
	// AckedSeq: mốc server đã nhận (Ack, HelloResult). Bản ghi từ
	// AckedSeq + 1 tới LastSeq còn trong hàng đợi, chờ gửi.
	AckedSeq int64
	// Stopped: mã Reject làm luồng dừng để đối soát (SEQ_CONFLICT,
	// INVALID_BATCH, UNSUPPORTED_VERSION); UNSPECIFIED khi luồng đang chạy.
	Stopped uplinkv1.RejectCode
	// StoppedAtSeq: first_seq của lô bị từ chối; 0 khi luồng đang chạy.
	StoppedAtSeq int64
	// GapFirst, GapLast: khoảng đã bỏ khi hàng đợi đầy mà server chưa xác
	// nhận (06.1 "Khai báo khoảng đã bỏ"); lần gửi sau khai báo nó bằng
	// GapNotice trước mọi lô. Cả hai 0 khi không có khoảng.
	GapFirst, GapLast int64
}

// Progress đọc tiến độ của một luồng. Lệnh và test dùng nó để biết hàng đợi
// còn bao nhiêu bản ghi chưa Ack mà không đọc thẳng tệp SQLite.
//
// Tham số:
//   - ctx:    huỷ thì bỏ lần đọc.
//   - stream: luồng cần đọc.
//
// Trả tiến độ; luồng chưa từng có bản ghi trả giá trị 0. Lỗi khi đọc tệp lỗi.
func (s *State) Progress(ctx context.Context, stream uplinkv1.Stream) (StreamProgress, error) {
	var (
		p       StreamProgress
		stopped int32 // RejectCode lưu dạng số.
	)
	// LEFT JOIN: luồng không có khoảng đã bỏ đọc 0 cho hai cột khoảng.
	err := s.db.QueryRowContext(ctx, `
		SELECT p.last_seq, p.acked_seq, p.stopped_code, p.stopped_at_seq,
		       coalesce(g.first_seq, 0), coalesce(g.last_seq, 0)
		FROM stream_progress p LEFT JOIN queue_gap g ON g.stream = p.stream
		WHERE p.stream = ?`,
		int(stream)).Scan(&p.LastSeq, &p.AckedSeq, &stopped, &p.StoppedAtSeq, &p.GapFirst, &p.GapLast)
	if errors.Is(err, sql.ErrNoRows) {
		// Dòng tiến độ chỉ tạo khi luồng nhận bản ghi đầu tiên hoặc mốc đầu tiên.
		return StreamProgress{}, nil
	}
	if err != nil {
		return StreamProgress{}, fmt.Errorf("đọc tiến độ luồng %s: %w", stream, err)
	}
	p.Stopped = uplinkv1.RejectCode(stopped)
	return p, nil
}

// stopStream ghi luồng dừng để đối soát sau khi Gateway trả code cho lô bắt
// đầu từ firstSeq (06.1 "Lỗi và hành vi reconnect"). Bản ghi chưa Ack giữ
// nguyên trong hàng đợi; Flush không gửi luồng này nữa, kể cả sau khi mở lại
// tệp. Hàng đợi mới (NewQueue) xoá dòng tiến độ nên bỏ luôn trạng thái dừng.
//
// Tham số:
//   - ctx:      huỷ thì bỏ lần ghi.
//   - stream:   luồng bị dừng.
//   - code:     SEQ_CONFLICT, INVALID_BATCH hoặc UNSUPPORTED_VERSION.
//   - firstSeq: first_seq của lô bị từ chối.
//
// Trả lỗi khi ghi tệp lỗi (CHECK của cột từ chối mã khác ba mã trên).
func (s *State) stopStream(ctx context.Context, stream uplinkv1.Stream, code uplinkv1.RejectCode, firstSeq int64) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE stream_progress SET stopped_code = ?, stopped_at_seq = ? WHERE stream = ?`,
		int32(code), firstSeq, int(stream)); err != nil {
		return fmt.Errorf("ghi luồng %s dừng: %w", stream, err)
	}
	return nil
}

// checkRunning kiểm luồng còn được gửi: chưa bị stopStream ghi dừng. Flush và
// ReportStatus hỏi trước khi gửi hay xếp thêm bản ghi.
//
// Tham số:
//   - ctx:    huỷ thì bỏ lần đọc.
//   - stream: luồng sắp gửi.
//
// Trả nil khi luồng đang chạy hoặc chưa có bản ghi nào; *StreamStoppedError
// khi luồng đã dừng để đối soát; lỗi khi đọc tệp lỗi.
func (s *State) checkRunning(ctx context.Context, stream uplinkv1.Stream) error {
	progress, err := s.Progress(ctx, stream)
	if err != nil {
		return err
	}
	if progress.Stopped != uplinkv1.RejectCode_REJECT_CODE_UNSPECIFIED {
		return &StreamStoppedError{Stream: stream, Code: progress.Stopped, FirstSeq: progress.StoppedAtSeq}
	}
	return nil
}

// lastAcks đọc mốc đã nhận của mọi luồng, gửi trong Hello.last_seen_ack.
//
// Tham số:
//   - ctx: huỷ thì bỏ lần đọc.
//
// Trả mốc của các luồng đã có tiến độ (luồng chưa có coi như mốc 0); lỗi
// khi đọc tệp lỗi.
func (s *State) lastAcks(ctx context.Context) ([]*uplinkv1.Cursor, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT stream, acked_seq FROM stream_progress ORDER BY stream`)
	if err != nil {
		return nil, fmt.Errorf("đọc mốc: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*uplinkv1.Cursor
	for rows.Next() {
		var (
			stream int32
			acked  int64
		)
		if err := rows.Scan(&stream, &acked); err != nil {
			return nil, fmt.Errorf("đọc mốc: %w", err)
		}
		out = append(out, &uplinkv1.Cursor{Stream: uplinkv1.Stream(stream), AckedSeq: acked})
	}
	return out, rows.Err()
}
