package agentsim

import (
	"context"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// ReportStatus lập một Status (tên Máy và hàng đợi gửi lúc này), xếp nó vào
// luồng STREAM_STATUS rồi gửi và chờ Ack như một lô sự kiện (06.1 việc mở
// 14, đề xuất chưa chốt). Agent Management lấy tên Máy và ba số đo hàng đợi
// từ đây cho hồ sơ Máy và chặng Agent của tình trạng thu thập (LLD 9.1 mục
// 5.2).
//
// Status cũ còn chờ Ack (lần trước mất mạng) được gửi nốt trước, rồi mới lập cái
// mới: mỗi lúc nhiều nhất một Status chưa được Ack, và cái mới mang trạng thái
// lúc này (LLD 9.4 mục 21.1). Số đo chụp trước khi xếp Status, nên không tính
// chính Status này.
//
// Tham số:
//   - ctx: huỷ thì dừng; Status chưa Ack vẫn ở hàng đợi cho lần sau.
//
// Trả mốc luồng STATUS sau khi gửi; 0 khi Gateway của phiên này không nhận
// Status và luồng đang được giữ tới phiên sau. Lỗi: *StreamStoppedError khi luồng STATUS
// đã dừng để đối soát từ trước (không xếp Status nào); *RecordTooLargeError hoặc
// *QueueFullError khi không xếp được Status (Status không bao giờ lớn tới
// vậy, nhưng hàng đợi chỉ còn cảnh báo tại máy thì có thể đầy); lỗi như
// Flush khi gửi (*RejectError, *SessionClosedError, lỗi stream hay tệp).
func (s *Session) ReportStatus(ctx context.Context) (int64, error) {
	// Luồng đã dừng thì không ai gửi hay xoá Status nữa. Kiểm trước khi xếp:
	// Hold gọi hàm này mỗi phút, xếp tiếp thì hàng đợi đầy dần.
	if err := s.st.checkRunning(ctx, uplinkv1.Stream_STREAM_STATUS); err != nil {
		return 0, err
	}
	if s.held[uplinkv1.Stream_STREAM_STATUS] {
		return 0, nil // Bản đang chạy thử gặp Gateway không nhận Status: cũng không xếp thêm.
	}
	old, err := s.flushStream(ctx, uplinkv1.Stream_STREAM_STATUS, uplinkcontract.StatusPayloadV1)
	if err != nil {
		return old.AckedSeq, err
	}
	if s.held[uplinkv1.Stream_STREAM_STATUS] {
		return 0, nil // Lần gửi nốt vừa rồi mới phát hiện Gateway không nhận Status.
	}
	status, err := s.st.statusSnapshot(ctx, s.hostname)
	if err != nil {
		return 0, err
	}
	if s.content != nil {
		status.Content = s.content.status()
	}
	item, err := proto.Marshal(status)
	if err != nil {
		return 0, fmt.Errorf("mã hoá Status: %w", err)
	}
	if _, _, err := s.st.Enqueue(ctx, uplinkv1.Stream_STREAM_STATUS, [][]byte{item}); err != nil {
		return 0, err
	}
	res, err := s.flushStream(ctx, uplinkv1.Stream_STREAM_STATUS, uplinkcontract.StatusPayloadV1)
	if err == nil && s.content != nil && !s.held[uplinkv1.Stream_STREAM_STATUS] { // Luồng bị giữ thì server chưa nhận gì.
		s.content.acked(ctx, status.Content) // Mọi Status đã được Ack, gồm chính Status này.
	}
	return res.AckedSeq, err
}

// rejectReasons đổi lý do từ chối trong tệp trạng thái sang enum của
// Status. Lý do không có ở đây không được báo (tệp mới hơn mã).
var rejectReasons = map[RecordRejectReason]uplinkv1.StatusRejectReason{
	RejectQueueFull: uplinkv1.StatusRejectReason_STATUS_REJECT_REASON_QUEUE_FULL,
	RejectTooLarge:  uplinkv1.StatusRejectReason_STATUS_REJECT_REASON_RECORD_TOO_LARGE,
}

// statusSnapshot đọc tệp trạng thái thành một StatusV1: tên Máy, số bản ghi
// và byte payload chưa Ack của mọi luồng, tuổi bản ghi chờ lâu nhất theo
// đồng hồ của State, bộ đếm bản ghi bị từ chối trước khi cấp số, và lớp bảo
// vệ (protectionStatus).
//
// Tuổi lấy từ giờ xếp hàng ghi trong tệp (cột enqueued_at_ms). EDR Agent
// thật dùng đồng hồ đơn điệu của máy; simulator dùng đồng hồ của State vì
// đồng hồ đơn điệu của Go không sống qua lần khởi động lại tiến trình. Bản
// ghi xếp trước khi có cột (NULL) không được tính tuổi. Đồng hồ lùi thì tuổi
// là 0, không âm.
//
// Tham số:
//   - ctx:      huỷ thì bỏ lần đọc.
//   - hostname: tên Máy hiện tại; luôn gửi (simulator luôn biết tên mình).
//
// Trả StatusV1; lỗi khi đọc tệp lỗi.
func (s *State) statusSnapshot(ctx context.Context, hostname string) (*uplinkv1.StatusV1, error) {
	var (
		records, bytes int64
		oldest         *int64 // NULL khi hàng đợi trống hoặc chỉ có bản ghi cũ.
	)
	// Một câu SELECT cho cả ba số để chúng cùng một thời điểm của tệp.
	if err := s.db.QueryRowContext(ctx, `
		SELECT (SELECT count(*) FROM queue_record),
		       (SELECT payload_bytes FROM queue_usage WHERE id = 1),
		       (SELECT min(enqueued_at_ms) FROM queue_record)`).Scan(&records, &bytes, &oldest); err != nil {
		return nil, fmt.Errorf("đọc hàng đợi cho Status: %w", err)
	}
	queue := &uplinkv1.StatusQueueV1{
		PendingRecords:      uint64(records), // #nosec G115 -- count(*) không âm
		PendingPayloadBytes: uint64(bytes),   // #nosec G115 -- CHECK trong migration 00007 giữ ≥ 0
	}
	if oldest != nil {
		// max(0, …): đồng hồ hệ thống chỉnh lùi không cho tuổi âm.
		queue.OldestPendingAgeMs = uint64(max(0, s.clock.Now().UnixMilli()-*oldest)) // #nosec G115 -- đã chặn ≥ 0
	}
	rows, err := s.db.QueryContext(ctx, `SELECT stream, reason, count FROM record_rejection ORDER BY stream, reason`)
	if err != nil {
		return nil, fmt.Errorf("đọc bộ đếm bản ghi bị từ chối: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			stream int32
			reason string
			count  int64
		)
		if err := rows.Scan(&stream, &reason, &count); err != nil {
			return nil, fmt.Errorf("đọc bộ đếm bản ghi bị từ chối: %w", err)
		}
		code, known := rejectReasons[RecordRejectReason(reason)]
		if !known {
			continue
		}
		queue.Rejected = append(queue.Rejected, &uplinkv1.StatusRejectedV1{
			Stream:  uplinkv1.Stream(stream),
			Reason:  code,
			Records: uint64(count), // #nosec G115 -- bộ đếm chỉ cộng số dương
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc bộ đếm bản ghi bị từ chối: %w", err)
	}
	protection, err := s.protectionStatus(ctx)
	if err != nil {
		return nil, err
	}
	// Protection nil (Agent bản cũ hay vừa thức dậy) thì trường vắng mặt trong Status.
	return &uplinkv1.StatusV1{Hostname: proto.String(hostname), Queue: queue, Protection: protection}, nil
}

// isStatusStopped cho biết err là lỗi làm luồng STATUS dừng để đối soát:
// Gateway từ chối lô Status bằng mã dừng luồng (ví dụ UNSUPPORTED_VERSION
// khi Gateway chưa đọc được Status), hoặc luồng đã dừng từ trước. Deliver
// bỏ qua lỗi này: Status không được chặn việc gửi sự kiện.
//
// Tham số:
//   - err: lỗi của ReportStatus.
//
// Trả true khi là lỗi dừng luồng STATUS.
func isStatusStopped(err error) bool {
	var stopped *StreamStoppedError
	if errors.As(err, &stopped) {
		return stopped.Stream == uplinkv1.Stream_STREAM_STATUS
	}
	var rejected *RejectError
	return errors.As(err, &rejected) && stopsStream(rejected.Reject.GetCode())
}
