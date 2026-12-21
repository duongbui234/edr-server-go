package agentsim

import (
	"context"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Kịch bản lịch sử bảo vệ và cảnh báo tại máy của mốc 2B (ticket 20 Phase 2;
// spec Phase 2 việc 2.4, Q42, Q51): KT-05 gửi một cảnh báo tại máy trên luồng
// ALERT và ba bản ghi ScanReport, QuarantineEvent, TamperEvent trên luồng
// SCAN, cùng phiên mTLS với telemetry. Nội dung là fixture tổng hợp của
// ticket 17 và 18 (test/integration/testdata/event-types.json, fixture SCAN
// của test/integration/scan_history_test.go), không phải payload EDR Agent
// thật. Mỗi số luôn cho cùng byte, để lần gửi lại sau khi mất Ack có cùng
// fingerprint (06.1) và lab so được ID với công thức 06.4 mục 2.

// protectionTimeUnixMs là giờ phát sinh của mọi bản ghi trong kịch bản: một
// giờ sau nửa đêm UTC của dải nghiệm thu (planMidnight), nằm ngoài cửa sổ
// 23:00–00:00 của dải 1–50 để bộ lọc giờ phát sinh tách được hai kịch bản.
var protectionTimeUnixMs = planMidnight.Add(time.Hour).UnixMilli()

// protectionAlerts trả cảnh báo tại máy của kịch bản (luồng ALERT, số 1):
// cảm biến phát hiện LabDetection, mức 4, đã cách ly tệp C:\Lab\sample.txt
// của tiến trình 81. Event normalize chuyển thành class 2004 có is_alert.
func protectionAlerts() []*uplinkv1.AlertItemV1 {
	return []*uplinkv1.AlertItemV1{{
		EventTimeUnixMs: protectionTimeUnixMs, // Giờ phát hiện cố định, xem protectionTimeUnixMs.
		Finding: &uplinkv1.EndpointAlertV1{
			Uid:           "A1",                                                   // Mã phát hiện của cảm biến, không phải event_id.
			DetectionType: "LabDetection",                                         // Loại phát hiện, thành finding_info.types.
			SeverityId:    4,                                                      // Mức OCSF "High".
			File:          &uplinkv1.FileObservationV1{Path: `C:\Lab\sample.txt`}, // Tệp lab, không trỏ tới máy thật.
			Action:        uplinkv1.EndpointAlertV1_ACTION_QUARANTINED,            // Hành động tại Máy: đã cách ly.
			Pid:           81,                                                     // Tiến trình liên quan.
		},
	}}
}

// protectionScans trả ba bản ghi lịch sử bảo vệ của kịch bản (luồng SCAN, số
// 1–3), theo thứ tự: báo cáo quét S1 (class 6007), cách ly mục Q1 (class
// 7002), can thiệp T1 (class 2004 có edr.tamper_type).
func protectionScans() []*scanv1.ScanItemV1 {
	return []*scanv1.ScanItemV1{
		{EventTimeUnixMs: protectionTimeUnixMs, Body: &scanv1.ScanItemV1_ScanReport{ScanReport: &scanv1.ScanReport{
			ScanId:        "S1", // Mã lần quét, thành scan.uid.
			NumFiles:      12,   // Số tệp đã quét.
			NumDetections: 1,    // Số phát hiện trong lần quét.
		}}},
		{EventTimeUnixMs: protectionTimeUnixMs, Body: &scanv1.ScanItemV1_QuarantineEvent{QuarantineEvent: &scanv1.QuarantineEvent{
			ItemId:      "Q1",                                   // Mã mục cách ly, thành edr.item_id.
			FileName:    "a.txt",                                // Tên tệp Agent ghi nhận.
			OperationId: "Q1-OP1",                               // Mã thao tác, bắt buộc theo 06.4.
			Action:      scanv1.QuarantineEvent_ACTION_ISOLATE,  // Đưa tệp vào khu cách ly.
			Outcome:     scanv1.QuarantineEvent_OUTCOME_SUCCESS, // Thao tác thành công.
		}}},
		{EventTimeUnixMs: protectionTimeUnixMs, Body: &scanv1.ScanItemV1_TamperEvent{TamperEvent: &scanv1.TamperEvent{
			FindingId:  "T1",        // Mã phát hiện can thiệp.
			TamperType: "synthetic", // Loại can thiệp, giữ nguyên ở edr.tamper_type.
			ProcessId:  81,          // PID Agent quan sát.
		}}},
	}
}

// ProtectionRecords trả byte protobuf của các bản ghi trong kịch bản, theo
// thứ tự số: alerts là AlertItemV1 của luồng ALERT, scans là ScanItemV1 của
// luồng SCAN. RunProtection xếp đúng các byte này; test và lab dùng chúng làm
// giá trị mong đợi trên bus.
//
// Trả lỗi khi mã hoá protobuf lỗi.
func ProtectionRecords() (alerts, scans [][]byte, err error) {
	for _, item := range protectionAlerts() {
		b, err := proto.Marshal(item)
		if err != nil {
			return nil, nil, fmt.Errorf("mã hoá cảnh báo tại máy: %w", err)
		}
		alerts = append(alerts, b)
	}
	for _, item := range protectionScans() {
		b, err := proto.Marshal(item)
		if err != nil {
			return nil, nil, fmt.Errorf("mã hoá lịch sử bảo vệ: %w", err)
		}
		scans = append(scans, b)
	}
	return alerts, scans, nil
}

// ProtectionReport là kết quả một lần RunProtection.
type ProtectionReport struct {
	// AgentID: agent đã gửi.
	AgentID string
	// QueueEpoch: epoch của hàng đợi sau khi gửi (16 byte). Lab tính event_id
	// mong đợi theo 06.4 mục 2 từ agent_id, epoch, luồng và số.
	QueueEpoch []byte
	// AlertAckedSeq, ScanAckedSeq: mốc server đã xác nhận của hai luồng, Agent
	// đã lưu sau Ack hoặc HelloResult.
	AlertAckedSeq, ScanAckedSeq int64
}

// RunProtection chạy kịch bản lịch sử bảo vệ trên tệp trạng thái st: đăng ký
// nếu chưa, xếp các số còn thiếu của hai luồng (số đã xếp ở lần trước thì giữ
// nguyên, nên chạy lại không thêm bản ghi), rồi gửi như Deliver: telemetry
// còn chờ (nếu có), ALERT, SCAN, rồi một Status, theo lịch thử lại Q34 và hạn
// cfg.DeliverTimeout.
//
// Tham số:
//   - ctx: huỷ thì dừng; bản ghi chưa Ack vẫn ở hàng đợi.
//   - cfg: địa chỉ Gateway, CA, token (lần đầu), hạn gửi.
//   - st:  trạng thái của máy giả lập.
//
// Trả báo cáo (có agent_id khi lỗi sau Enroll). Lỗi: của Enroll, của tệp
// trạng thái, của ProtectionRecords, các lỗi của Deliver (kể cả luồng ALERT
// hay SCAN bị Gateway dừng bằng SEQ_CONFLICT, INVALID_BATCH,
// UNSUPPORTED_VERSION).
func RunProtection(ctx context.Context, cfg Config, st *State) (ProtectionReport, error) {
	id, _, err := EnsureEnrolled(ctx, cfg, st)
	if err != nil {
		return ProtectionReport{}, err
	}
	report := ProtectionReport{AgentID: id.AgentID}
	alerts, scans, err := ProtectionRecords()
	if err != nil {
		return report, err
	}
	for _, s := range []struct {
		stream uplinkv1.Stream // Luồng của phần bản ghi này.
		items  [][]byte        // Bản ghi số 1, 2… của luồng.
	}{
		{uplinkv1.Stream_STREAM_ALERT, alerts},
		{uplinkv1.Stream_STREAM_SCAN, scans},
	} {
		progress, err := st.Progress(ctx, s.stream)
		if err != nil {
			return report, err
		}
		// Enqueue cấp số tiếp sau số đã cấp, nên phần tử i của phần còn thiếu
		// nhận đúng số progress.LastSeq + 1 + i, khớp nội dung theo số.
		if missing := s.items[min(progress.LastSeq, int64(len(s.items))):]; len(missing) > 0 {
			if _, _, err := st.Enqueue(ctx, s.stream, missing); err != nil {
				return report, err
			}
		}
	}

	deliverCtx := ctx
	if cfg.DeliverTimeout > 0 {
		// Như kt05: hạn chỉ bọc phần gửi, không bọc Enroll.
		var cancel context.CancelFunc
		deliverCtx, cancel = context.WithTimeout(ctx, cfg.DeliverTimeout)
		defer cancel()
	}
	sender := newUplinkSender(cfg, id, st)
	sender.extra = []payloadStream{
		{stream: uplinkv1.Stream_STREAM_ALERT, version: uplinkcontract.AlertPayloadV1},
		{stream: uplinkv1.Stream_STREAM_SCAN, version: uplinkcontract.ScanPayloadV1},
	}
	defer sender.close()
	sendErr := sender.send(deliverCtx, true)

	// Đọc mốc và epoch sau khi gửi, kể cả khi lỗi: hàng đợi có thể đã được
	// thay khi server báo hàng đợi đã nghỉ.
	if report.QueueEpoch, err = st.QueueEpoch(ctx); err != nil {
		return report, err
	}
	for _, s := range []struct {
		stream uplinkv1.Stream // Luồng cần đọc mốc.
		acked  *int64          // Trường báo cáo nhận mốc.
	}{
		{uplinkv1.Stream_STREAM_ALERT, &report.AlertAckedSeq},
		{uplinkv1.Stream_STREAM_SCAN, &report.ScanAckedSeq},
	} {
		progress, err := st.Progress(ctx, s.stream)
		if err != nil {
			return report, err
		}
		*s.acked = progress.AckedSeq
	}
	return report, rememberRevocation(ctx, st, sendErr)
}
