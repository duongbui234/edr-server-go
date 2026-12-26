package agentsim

import (
	"context"
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Thông số kịch bản hàng đợi đầy của 06.1 (ca "Hàng đợi đầy": mốc 41, Agent
// bỏ 42–1000, server nhận tiếp 1001).
const (
	// queueFullCursor: mốc server trước khi mất kết nối.
	queueFullCursor = 41
	// queueFullLastDropped: số cuối Agent bỏ khi hàng đợi đầy.
	queueFullLastDropped = 1000
	// queueFullItemBytes: độ dài mỗi bản ghi của kịch bản. Mỗi bản chiếm 68
	// byte payload (tag 1, độ dài 1, nội dung 66), nên 959 bản ghi 42–1000
	// (65 212 byte) vừa trong trần 64 KiB của ca thử.
	queueFullItemBytes = 66
	// maxQueueFullLimit: trần lớn nhất kịch bản chịu chạy (256 KiB). Kịch bản
	// xếp thêm trần / 68 bản ghi rồi gửi ở nhịp 100 bản ghi/giây; trần 64 MiB
	// mặc định sẽ mất hàng giờ.
	maxQueueFullLimit = 256 << 10
)

// QueueFullRecords sinh bản ghi TelemetryItemV1 đăng nhập sai cùng độ dài
// queueFullItemBytes cho các số first..last, xác định theo số. Cùng độ dài
// để kịch bản tính được trước số bản ghi bị bỏ.
//
// Tham số:
//   - first, last: khoảng số, 1 ≤ first ≤ last ≤ 9 999 999 (tài khoản mang
//     số 7 chữ số); phần tử i của kết quả dành cho số first + i.
//
// Trả byte từng bản ghi. Lỗi khi khoảng sai hoặc mã hoá không ra đúng độ dài.
func QueueFullRecords(first, last int64) ([][]byte, error) {
	if first < 1 || last < first || last > 9_999_999 {
		return nil, fmt.Errorf("khoảng %d–%d không hợp lệ cho bản ghi kịch bản hàng đợi đầy", first, last)
	}
	out := make([][]byte, 0, last-first+1)
	for seq := first; seq <= last; seq++ {
		item, err := queueFullRecord(seq)
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}

// queueFullRecord mã hoá bản ghi số seq: lần đăng nhập sai qua mạng như
// KT-05, tài khoản mang số để mỗi số một nội dung, rồi đệm tên tài khoản cho
// đủ queueFullItemBytes. Thêm k ký tự vào chuỗi ngắn hơn 128 byte làm bản
// ghi dài thêm đúng k byte, nên đệm một lần là đủ.
//
// Tham số:
//   - seq: số của bản ghi, 1 ≤ seq ≤ 9 999 999.
//
// Trả byte bản ghi; lỗi khi mã hoá lỗi hoặc độ dài không khớp.
func queueFullRecord(seq int64) ([]byte, error) {
	auth := &uplinkv1.AuthenticationV1{
		Operation:      uplinkv1.AuthenticationV1_OPERATION_LOGON,
		Outcome:        uplinkv1.AuthenticationV1_OUTCOME_FAILURE,
		Account:        fmt.Sprintf(`KT05\qf%07d`, seq),
		SourceIp:       kt05SourceIPs[0], // Dải tài liệu RFC 5737, không trỏ máy thật.
		WindowsEventId: windowsEventLogonFailed,
	}
	msg := &uplinkv1.TelemetryItemV1{
		// Giờ cố định theo số: cùng số cho cùng byte ở mọi lần chạy.
		EventTimeUnixMs: kt05Epoch.UnixMilli() + seq*1000,
		Body:            &uplinkv1.TelemetryItemV1_Authentication{Authentication: auth},
	}
	marshal := proto.MarshalOptions{Deterministic: true}
	item, err := marshal.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("mã hoá bản ghi hàng đợi đầy: %w", err)
	}
	if pad := queueFullItemBytes - len(item); pad > 0 {
		auth.Account += strings.Repeat("_", pad)
		if item, err = marshal.Marshal(msg); err != nil {
			return nil, fmt.Errorf("mã hoá bản ghi hàng đợi đầy: %w", err)
		}
	}
	if len(item) != queueFullItemBytes {
		return nil, fmt.Errorf("bản ghi hàng đợi đầy số %d dài %d byte, cần %d", seq, len(item), queueFullItemBytes)
	}
	return item, nil
}

// QueueFullReport là kết quả kịch bản hàng đợi đầy, in ra để test lab đọc.
type QueueFullReport struct {
	// AgentID: agent đã chạy kịch bản.
	AgentID string
	// GapFirst, GapLast: khoảng Agent đã bỏ khi hàng đợi đầy (42–1000).
	GapFirst, GapLast int64
	// Usage: mức dùng hàng đợi ngay sau khi bỏ, trước khi nối lại.
	Usage QueueUsage
	// Flush: lần gửi sau khi nối lại: GapNotice, số bản ghi khai bỏ, số lô,
	// số bản ghi nhận Ack, mốc telemetry cuối.
	Flush FlushResult
}

// RunQueueFull chạy ca "Hàng đợi đầy" của 06.1 trên tệp trạng thái mới:
//
//  1. đăng ký nếu chưa, xếp 1–41 và gửi tới mốc 41;
//  2. "mất kết nối": xếp 42–1000;
//  3. xếp vừa đúng trần, nên hàng đợi bỏ đúng 42–1000 và ghi khoảng;
//  4. nối lại: Deliver gửi GapNotice 42–1000, chờ Ack, rồi gửi từ 1001.
//
// Chạy với trần nhỏ (EDR_AGENT_SIM_QUEUE_LIMIT_BYTES=65536): bước 3 tính số
// bản ghi theo trần hiện hành của st.
//
// Tham số:
//   - ctx: huỷ thì dừng; dữ liệu chưa Ack vẫn ở tệp.
//   - cfg: địa chỉ Gateway, CA, token (lần đầu); cfg.DeliverTimeout giới hạn
//     mỗi lần gửi; cfg.Log nhận dòng cảnh báo mức dùng hàng đợi.
//   - st:  trạng thái máy giả lập, luồng telemetry chưa có bản ghi nào.
//
// Trả báo cáo (vẫn có số đã làm khi lỗi). Lỗi khi luồng telemetry đã có bản
// ghi, trần không hợp kịch bản (959 bản ghi không vừa, hoặc trần trên 256
// KiB), Enroll hay một lần gửi lỗi, mốc sau bước 1 khác 41, hay khoảng sau
// bước 3 khác 42–1000. Chứng chỉ bị thu hồi thì việc đó được ghi vào tệp.
func RunQueueFull(ctx context.Context, cfg Config, st *State) (QueueFullReport, error) {
	telemetry := uplinkv1.Stream_STREAM_TELEMETRY
	id, _, err := EnsureEnrolled(ctx, cfg, st)
	if err != nil {
		return QueueFullReport{}, err
	}
	report := QueueFullReport{AgentID: id.AgentID}
	progress, err := st.Progress(ctx, telemetry)
	if err != nil {
		return report, err
	}
	// Các con số 41 và 42–1000 chỉ đúng khi luồng bắt đầu từ 1.
	if progress.LastSeq != 0 {
		return report, fmt.Errorf("kịch bản hàng đợi đầy cần tệp trạng thái mới: luồng telemetry đã cấp tới số %d", progress.LastSeq)
	}
	recordBytes := int64(elementPayloadSize(make([]byte, queueFullItemBytes)))
	offline := int64(queueFullLastDropped - queueFullCursor)
	if offline*recordBytes > st.queueLimit || st.queueLimit > maxQueueFullLimit {
		return report, fmt.Errorf("trần hàng đợi %d byte không hợp kịch bản: cần từ %d tới %d byte (ca thử dùng 65536)",
			st.queueLimit, offline*recordBytes, maxQueueFullLimit)
	}

	// Bước 1: gửi 1–41.
	if err := enqueueQueueFullRecords(ctx, cfg, st, id, 1, queueFullCursor); err != nil {
		return report, err
	}
	sent, err := deliverWithTimeout(ctx, cfg, id, st)
	if err != nil {
		return report, rememberEnd(ctx, st, id.AgentID, err)
	}
	if sent.Flush.AckedSeq != queueFullCursor {
		return report, fmt.Errorf("mốc sau khi gửi 1–%d là %d", queueFullCursor, sent.Flush.AckedSeq)
	}
	// Bước 2: mất kết nối, 959 bản ghi chờ gửi.
	if err := enqueueQueueFullRecords(ctx, cfg, st, id, queueFullCursor+1, queueFullLastDropped); err != nil {
		return report, err
	}
	// Bước 3: thêm floor(trần / 68) bản ghi. Hàng đợi đang có 959 bản và chỗ
	// trống ít hơn một bản ghi sau lần thêm này, nên phải bỏ đúng cả 959.
	fill := st.queueLimit / recordBytes
	if err := enqueueQueueFullRecords(ctx, cfg, st, id, queueFullLastDropped+1, queueFullLastDropped+fill); err != nil {
		return report, err
	}
	if progress, err = st.Progress(ctx, telemetry); err != nil {
		return report, err
	}
	report.GapFirst, report.GapLast = progress.GapFirst, progress.GapLast
	if report.GapFirst != queueFullCursor+1 || report.GapLast != queueFullLastDropped {
		return report, fmt.Errorf("khoảng đã bỏ là %d–%d, mong đợi %d–%d", report.GapFirst, report.GapLast, queueFullCursor+1, queueFullLastDropped)
	}
	if report.Usage, err = st.QueueUsage(ctx); err != nil {
		return report, err
	}
	// Bước 4: nối lại.
	delivered, err := deliverWithTimeout(ctx, cfg, id, st)
	report.Flush = delivered.Flush
	return report, rememberEnd(ctx, st, id.AgentID, err)
}

// enqueueQueueFullRecords xếp bản ghi kịch bản first..last vào luồng
// telemetry rồi ghi log mức dùng hàng đợi.
//
// Tham số:
//   - ctx, cfg:  context và cấu hình (cfg.Log nhận log).
//   - st, id:    tệp trạng thái và định danh (agent_id cho log).
//   - first, last: khoảng số của bản ghi.
//
// Trả lỗi khi sinh bản ghi, xếp hàng (kể cả *QueueFullError) hay đo mức dùng lỗi.
func enqueueQueueFullRecords(ctx context.Context, cfg Config, st *State, id Identity, first, last int64) error {
	items, err := QueueFullRecords(first, last)
	if err != nil {
		return err
	}
	if _, _, err := st.Enqueue(ctx, uplinkv1.Stream_STREAM_TELEMETRY, items); err != nil {
		return err
	}
	return logQueueUsage(ctx, cfg, st, id)
}

// logQueueUsage ghi log cảnh báo khi hàng đợi từ 80% trần (06.1 "Hàng đợi
// simulator"), như Agent thật báo người vận hành Máy trước khi phải bỏ dữ
// liệu; kèm khoảng đã bỏ nếu có. Dưới 80% thì không ghi gì.
//
// Tham số:
//   - ctx: huỷ thì bỏ lần đọc.
//   - cfg: cfg.Log nhận dòng log.
//   - st:  tệp trạng thái.
//   - id:  định danh, để gắn agent_id vào log.
//
// Trả lỗi khi đọc tệp trạng thái lỗi.
func logQueueUsage(ctx context.Context, cfg Config, st *State, id Identity) error {
	usage, err := st.QueueUsage(ctx)
	if err != nil || usage.Level == QueueLevelNormal {
		return err
	}
	progress, err := st.Progress(ctx, uplinkv1.Stream_STREAM_TELEMETRY)
	if err != nil {
		return err
	}
	cfg.logger().WarnContext(ctx, "hàng đợi gửi sắp đầy",
		"agent_id", id.AgentID, "level", usage.Level.String(),
		"payload_bytes", usage.PayloadBytes, "limit_bytes", usage.LimitBytes, "file_bytes", usage.FileBytes,
		"dropped_first", progress.GapFirst, "dropped_last", progress.GapLast)
	return nil
}

// deliverWithTimeout gọi Deliver trong hạn cfg.DeliverTimeout (nếu dương),
// để lệnh một lần không treo khi Gateway hỏng hẳn.
//
// Tham số giống Deliver. Trả nguyên kết quả của Deliver.
func deliverWithTimeout(ctx context.Context, cfg Config, id Identity, st *State) (DeliverReport, error) {
	if cfg.DeliverTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, cfg.DeliverTimeout)
		defer cancel()
	}
	return Deliver(ctx, cfg, id, st)
}
