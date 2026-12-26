package agentsim

import (
	"context"
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Kịch bản dải nghiệm thu 2A (kế hoạch "Nghiệm thu Phase 2", spec Phase 2
// "Ca bắt buộc"; ví dụ 42–50 của 06.1): KT-05 gửi 1–41, ba lần đăng nhập sai
// cho 42–44 và sáu sự kiện loại khác cho 45–50. Nội dung mỗi số cố định theo
// số, không theo seed hay giờ máy, để lần gửi lại sau khi mất Ack có cùng
// byte (cùng fingerprint, 06.1) và lab so được với fixture.
var (
	// planMidnight: nửa đêm UTC mà dải 42–50 vắt qua. 42–44 ngay trước, 45–50
	// đúng mốc này, để bộ lọc giờ phát sinh đi qua hai ngày UTC.
	planMidnight = time.Date(2026, time.December, 2, 0, 0, 0, 0, time.UTC)
	// planOtherKinds: sáu loại telemetry ngoài Xác thực cho 45–50, viết bằng
	// protojson giống fixture tổng hợp của ticket 17
	// (test/integration/testdata/event-types.json): khởi chạy tiến trình,
	// nạp DLL, mở kết nối, tạo tệp, Windows 7045 và Windows 4698 có Subject.
	// Đường dẫn, địa chỉ là giá trị lab, không trỏ tới máy thật (RFC 5737).
	planOtherKinds = []string{
		`{"process":{"operation":"OPERATION_LAUNCH","pid":81,"parentPid":42,"createdTimeUnixMs":"1764576001000","cmdLine":"a.exe --lab","account":"LabUser","sid":"S-1-0-0","integrityId":3,"image":{"path":"C:\\Lab\\a.exe","sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","signerSubject":"CN=Lab Signer"}}}`,
		`{"moduleLoad":{"pid":81,"file":{"path":"C:\\Lab\\a.dll","sha1":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","md5":"cccccccccccccccccccccccccccccccc","signerSubject":"CN=Lab Signer"}}}`,
		`{"networkOpen":{"pid":81,"source":{"ip":"192.0.2.9","port":0},"destination":{"ip":"192.0.2.8","port":443},"protocolNum":6,"directionId":2}}`,
		`{"fileCreate":{"pid":81,"file":{"path":"C:\\Lab\\a.txt","size":"0","owner":"LabUser"}}}`,
		`{"windowsServiceCreate":{"name":"LabSvc","cmdLine":"C:\\Lab\\a.exe --service","serviceAccount":"SYSTEM"}}`,
		`{"scheduledTaskCreate":{"name":"LabJob","executablePath":"C:\\Lab\\a.exe","cmdLine":"C:\\Lab\\a.exe --job","subjectAccount":"An","subjectSid":"S-1-0-0","runAs":"SYSTEM"}}`,
	}
)

// Mốc số của dải nghiệm thu.
const (
	// planLastBefore: số cuối của phần gửi trước (1–41), đều đăng nhập thành công.
	planLastBefore = 41
	// planLastFailure: số cuối của ba lần đăng nhập sai (42–44).
	planLastFailure = 44
	// planLastOther: số cuối của sáu sự kiện loại khác (45–50).
	planLastOther = 50
	// windowsEventLogonSuccess: event 4624 "An account was successfully logged on".
	windowsEventLogonSuccess = 4624
)

// PlanRecord sinh bản ghi số seq của dải nghiệm thu, đã mã hoá protobuf
// TelemetryItemV1:
//   - 1–41: đăng nhập thành công 4624 của KT05\ketoan01, cách nhau 10 giây
//     từ 23:00 UTC ngày 01/12/2026 (ngoài cửa sổ của dải 42–50);
//   - 42–44: ba lần đăng nhập thất bại 4625 như KT-05 (KT05\guest từ
//     192.0.2.77, logon type 3, SID S-1-0-0) lúc 23:59:57, 58, 59 UTC;
//   - 45–50: sáu loại telemetry của ticket 17, cùng đúng nửa đêm UTC
//     02/12/2026 (trùng giờ để thử phân trang theo cursor);
//   - từ 51: đăng nhập thành công, mỗi số một giây sau nửa đêm (cho ca cần
//     hàng trăm bản ghi như khôi phục về epoch cũ Q49).
//
// Tham số:
//   - seq: record_seq của bản ghi trong luồng TELEMETRY, từ 1.
//
// Trả byte bản ghi, cùng số luôn cho cùng byte. Lỗi khi seq không dương hay
// khi mã hoá lỗi.
func PlanRecord(seq int64) ([]byte, error) {
	if seq <= 0 {
		return nil, fmt.Errorf("số bản ghi %d phải từ 1", seq)
	}
	item := &uplinkv1.TelemetryItemV1{}
	switch {
	case seq <= planLastBefore:
		item.EventTimeUnixMs = planMidnight.Add(-time.Hour + time.Duration(seq)*10*time.Second).UnixMilli()
		item.Body = planLogon(uplinkv1.AuthenticationV1_OUTCOME_SUCCESS)
	case seq <= planLastFailure:
		// 42 lúc 23:59:57, 43 lúc 23:59:58, 44 lúc 23:59:59.
		item.EventTimeUnixMs = planMidnight.Add(time.Duration(seq-planLastFailure-1) * time.Second).UnixMilli()
		item.Body = planLogon(uplinkv1.AuthenticationV1_OUTCOME_FAILURE)
	case seq <= planLastOther:
		// protojson điền body; giờ đặt sau vì JSON fixture không mang giờ.
		if err := protojson.Unmarshal([]byte(planOtherKinds[seq-planLastFailure-1]), item); err != nil {
			return nil, fmt.Errorf("đọc fixture loại khác cho số %d: %w", seq, err)
		}
		item.EventTimeUnixMs = planMidnight.UnixMilli()
	default:
		item.EventTimeUnixMs = planMidnight.Add(time.Duration(seq-planLastOther) * time.Second).UnixMilli()
		item.Body = planLogon(uplinkv1.AuthenticationV1_OUTCOME_SUCCESS)
	}
	// Deterministic: cùng thông điệp luôn cho cùng byte, kể cả thứ tự trường.
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(item)
	if err != nil {
		return nil, fmt.Errorf("mã hoá bản ghi %d: %w", seq, err)
	}
	return raw, nil
}

// planLogon dựng nội dung đăng nhập của dải nghiệm thu.
//
// Tham số:
//   - outcome: SUCCESS cho phần gửi trước và phần sau 50; FAILURE cho 42–44.
//
// Trả body Authentication: thất bại mang đúng các trường của KT-05 (4625,
// SID rỗng S-1-0-0), thành công là 4624 của tài khoản kế toán.
func planLogon(outcome uplinkv1.AuthenticationV1_Outcome) *uplinkv1.TelemetryItemV1_Authentication {
	auth := &uplinkv1.AuthenticationV1{
		Operation: uplinkv1.AuthenticationV1_OPERATION_LOGON,
		Outcome:   outcome,
		// Logon type 3: đăng nhập qua mạng, như KT-05.
		LogonType: "3",
	}
	if outcome == uplinkv1.AuthenticationV1_OUTCOME_FAILURE {
		auth.Account = `KT05\guest`
		auth.Sid = "S-1-0-0" // Windows ghi SID rỗng cho tài khoản chưa xác thực được.
		auth.SourceIp = "192.0.2.77"
		auth.WindowsEventId = windowsEventLogonFailed
	} else {
		auth.Account = `KT05\ketoan01`
		auth.SourceIp = "192.0.2.10"
		auth.WindowsEventId = windowsEventLogonSuccess
	}
	return &uplinkv1.TelemetryItemV1_Authentication{Authentication: auth}
}

// PlanReport là kết quả một lần RunPlan, lệnh kt05-plan in ra cho lab đọc.
type PlanReport struct {
	// AgentID: agent đã gửi.
	AgentID string
	// QueueEpoch: epoch của hàng đợi lúc gửi (16 byte). Lab tính event_id
	// mong đợi theo 06.4 mục 2 từ agent_id, epoch và số.
	QueueEpoch []byte
	// Received: mốc telemetry server báo trong HelloResult của phiên đầu, trước
	// khi gửi: cho thấy server đã lưu tới đâu, kể cả khi Agent chưa nhận Ack.
	Received int64
	// Flush: số lô, số bản ghi nhận Ack và mốc telemetry Agent đã lưu.
	Flush FlushResult
	// AckDropped: mốc trong Ack bị bỏ khi chạy với dropAck; 0 khi không bỏ.
	AckDropped int64
}

// RunPlan chạy một bước của kịch bản dải nghiệm thu trên tệp trạng thái st:
// đăng ký nếu chưa, xếp các số còn thiếu tới until bằng PlanRecord (số đã
// xếp ở lần trước thì giữ nguyên), rồi gửi.
//
// Với dropAck, RunPlan mô phỏng mất Ack sau khi server đã lưu mốc (kế hoạch
// mục 4, ca "Mất Ack sau khi lưu mốc"): mở một phiên, gửi đúng một lô đầu
// của hàng đợi, nhận Ack nhưng không bỏ bản ghi khỏi hàng đợi và không lưu
// mốc, rồi đóng phiên như mạng bị ngắt. Lần chạy sau đọc mốc thật qua
// HelloResult và chỉ gửi phần server chưa có. Không có dropAck thì gửi bằng
// Deliver như kt05 (lịch thử lại Q34, hạn cfg.DeliverTimeout).
//
// Tham số:
//   - ctx:     huỷ thì dừng; bản ghi chưa Ack vẫn ở hàng đợi.
//   - cfg:     địa chỉ Gateway, CA, token (lần đầu), hạn gửi.
//   - st:      trạng thái của máy giả lập.
//   - until:   số cuối cần có trong hàng đợi; nhỏ hơn số đã cấp thì không xếp thêm.
//   - dropAck: bỏ Ack của lô đầu như mô tả ở trên.
//
// Trả báo cáo (có số đã làm khi lỗi). Lỗi: của Enroll, của tệp trạng thái,
// của PlanRecord; với dropAck: lỗi mở phiên, Gateway trả Reject (*RejectError)
// hay không trả Ack, hàng đợi rỗng; không có dropAck: các lỗi của Deliver.
func RunPlan(ctx context.Context, cfg Config, st *State, until int64, dropAck bool) (PlanReport, error) {
	id, _, err := EnsureEnrolled(ctx, cfg, st)
	if err != nil {
		return PlanReport{}, err
	}
	report := PlanReport{AgentID: id.AgentID}
	progress, err := st.Progress(ctx, uplinkv1.Stream_STREAM_TELEMETRY)
	if err != nil {
		return report, err
	}
	// Xếp liền một lần: Enqueue cấp số tiếp sau số đã cấp, nên phần tử i của
	// items nhận đúng số progress.LastSeq + 1 + i.
	var items [][]byte
	for seq := progress.LastSeq + 1; seq <= until; seq++ {
		item, err := PlanRecord(seq)
		if err != nil {
			return report, err
		}
		items = append(items, item)
	}
	if len(items) > 0 {
		if _, _, err := st.Enqueue(ctx, uplinkv1.Stream_STREAM_TELEMETRY, items); err != nil {
			return report, err
		}
	}
	if report.QueueEpoch, err = st.QueueEpoch(ctx); err != nil {
		return report, err
	}
	if dropAck {
		return dropFirstAck(ctx, cfg, id, st, report)
	}
	deliverCtx := ctx
	if cfg.DeliverTimeout > 0 {
		// Như kt05: hạn chỉ bọc phần gửi, không bọc Enroll.
		var cancel context.CancelFunc
		deliverCtx, cancel = context.WithTimeout(ctx, cfg.DeliverTimeout)
		defer cancel()
	}
	delivered, err := Deliver(deliverCtx, cfg, id, st)
	report.Received = delivered.Received
	report.Flush = delivered.Flush
	// Deliver có thể thay hàng đợi đã nghỉ: in epoch đang dùng sau khi gửi.
	if epoch, epochErr := st.QueueEpoch(ctx); epochErr == nil {
		report.QueueEpoch = epoch
	}
	return report, rememberEnd(ctx, st, id.AgentID, err)
}

// dropFirstAck là nhánh dropAck của RunPlan: một phiên, một lô, Ack bị bỏ.
//
// Tham số:
//   - ctx:    huỷ thì đóng phiên.
//   - cfg:    cấu hình nối Gateway.
//   - id:     định danh đã đăng ký.
//   - st:     trạng thái; mốc và hàng đợi KHÔNG đổi sau lô (chỉ HelloResult
//     của phiên này được lưu, như mọi lần mở phiên).
//   - report: báo cáo đang điền (AgentID, QueueEpoch).
//
// Trả báo cáo với Received, Flush.Batches = 1 và AckDropped. Lỗi khi mở
// phiên lỗi, hàng đợi rỗng, Gateway trả Reject hay khung khác Ack.
func dropFirstAck(ctx context.Context, cfg Config, id Identity, st *State, report PlanReport) (PlanReport, error) {
	session, err := Connect(ctx, cfg, id, st)
	if err != nil {
		return report, rememberEnd(ctx, st, id.AgentID, err)
	}
	// Đóng phiên ngay sau Ack: phía Agent coi như mất kết nối trước khi nhận.
	defer session.Close()
	report.Received, _ = ReceivedOf(session.Hello, uplinkv1.Stream_STREAM_TELEMETRY)
	batch, err := st.pending(ctx, uplinkv1.Stream_STREAM_TELEMETRY, uplinkcontract.MaxBatchRecords, uplinkcontract.MaxBatchPayloadBytes)
	if err != nil {
		return report, err
	}
	if len(batch.items) == 0 {
		return report, errors.New("hàng đợi telemetry rỗng: không có lô để bỏ Ack")
	}
	reply, err := session.Send(&uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_Batch{Batch: &uplinkv1.UplinkBatch{
		Stream:         uplinkv1.Stream_STREAM_TELEMETRY,
		FirstSeq:       batch.first,
		Count:          uint32(len(batch.items)), // #nosec G115 -- tối đa MaxBatchRecords
		PayloadVersion: uplinkcontract.TelemetryPayloadV1,
		Payload:        telemetryPayload(batch.items),
	}}})
	if err != nil {
		return report, err
	}
	report.Flush.Batches = 1
	if r := reply.GetReject(); r != nil {
		return report, &RejectError{Reject: r}
	}
	ack := reply.GetAck()
	if ack == nil || ack.GetReceived().GetStream() != uplinkv1.Stream_STREAM_TELEMETRY {
		return report, fmt.Errorf("cổng agent trả %T thay vì Ack telemetry", reply.GetBody())
	}
	// Không gọi st.ack: hàng đợi vẫn giữ lô vừa gửi, mốc Agent giữ nguyên.
	report.AckDropped = ack.GetReceived().GetAckedSeq()
	report.Flush.AckedSeq = report.Received
	return report, nil
}
