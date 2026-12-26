package agentsim

import (
	"context"
	"fmt"
	"math/rand/v2"
	"time"

	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Thông số của kịch bản KT-05 (spec Phase 0, "Agent giả lập"): ba lần đăng
// nhập thất bại.
const (
	// kt05Attempts: số lần đăng nhập sai của kịch bản.
	kt05Attempts = 3
	// windowsEventLogonFailed: event 4625 của Windows Security log, "An
	// account failed to log on".
	windowsEventLogonFailed = 4625
)

// kt05Accounts, kt05SourceIPs: tập giá trị seed chọn ra. Tài khoản và IP
// nằm trong dải tài liệu (RFC 5737), không trỏ tới máy thật.
var (
	kt05Accounts  = []string{`KT05\administrator`, `KT05\ketoan01`, `KT05\guest`}
	kt05SourceIPs = []string{"192.0.2.10", "192.0.2.77", "198.51.100.23"}
)

// kt05Epoch: mốc thời gian gốc của bản ghi KT-05. Cố định (không lấy giờ
// máy) để cùng seed cho cùng byte bản ghi ở mọi lần chạy.
var kt05Epoch = time.Date(2026, time.December, 1, 8, 0, 0, 0, time.UTC)

// KT05Records sinh ba bản ghi TelemetryItemV1 đăng nhập thất bại (event
// 4625) của kịch bản KT-05, đã mã hoá protobuf, xác định hoàn toàn theo seed.
//
// Tham số:
//   - seed: hạt giống của bộ sinh số; cùng seed cho cùng byte.
//
// Trả ba bản ghi theo thứ tự thời gian; lỗi khi mã hoá lỗi.
func KT05Records(seed uint64) ([][]byte, error) {
	// PCG: bộ sinh có hạt giống của thư viện chuẩn, kết quả ổn định giữa các
	// phiên bản Go (math/rand/v2), khác rand toàn cục vốn tự gieo ngẫu nhiên.
	rng := rand.New(rand.NewPCG(seed, seed)) // #nosec G404 -- dữ liệu thử, không dùng cho bảo mật
	account := kt05Accounts[rng.IntN(len(kt05Accounts))]
	sourceIP := kt05SourceIPs[rng.IntN(len(kt05SourceIPs))]
	at := kt05Epoch.Add(time.Duration(rng.IntN(3600)) * time.Second)

	items := make([][]byte, 0, kt05Attempts)
	for range kt05Attempts {
		// Ba lần sai cách nhau vài giây, như người đoán mật khẩu bằng tay.
		at = at.Add(time.Duration(1+rng.IntN(10)) * time.Second)
		item, err := proto.MarshalOptions{Deterministic: true}.Marshal(&uplinkv1.TelemetryItemV1{
			EventTimeUnixMs: at.UnixMilli(),
			Body: &uplinkv1.TelemetryItemV1_Authentication{Authentication: &uplinkv1.AuthenticationV1{
				Operation: uplinkv1.AuthenticationV1_OPERATION_LOGON,
				Outcome:   uplinkv1.AuthenticationV1_OUTCOME_FAILURE,
				Account:   account,
				// Đăng nhập thất bại thì Windows ghi SID rỗng S-1-0-0 cho
				// tài khoản đích (chưa xác thực được là ai).
				Sid:            "S-1-0-0",
				SourceIp:       sourceIP,
				WindowsEventId: windowsEventLogonFailed,
				// Logon type 3: đăng nhập qua mạng (SMB, RDP trước NLA…).
				LogonType: "3",
			}},
		})
		if err != nil {
			return nil, fmt.Errorf("mã hoá bản ghi KT-05: %w", err)
		}
		items = append(items, item)
	}
	return items, nil
}

// KT05Report là kết quả một lần chạy KT-05 hoặc certutil, in ra để smoke test đọc.
type KT05Report struct {
	// AgentID: agent đã gửi.
	AgentID string
	// Enrolled: true nếu lần chạy này vừa Enroll (lần đầu của máy).
	Enrolled bool
	// Received: mốc telemetry server báo trong HelloResult của lần chạy
	// này, trước khi gửi; cho thấy server đã lưu bao nhiêu từ các lần trước.
	Received int64
	// Flush: số lô gửi, số bản ghi nhận Ack, mốc telemetry.
	Flush FlushResult
}

// RunKT05 chạy kịch bản KT-05: đăng ký nếu chưa, xếp ba bản ghi đăng nhập
// sai vào hàng đợi, mở phiên, gửi tới khi nhận Ack, đóng phiên.
//
// Mỗi lần chạy xếp thêm ba bản ghi mới (số thứ tự tiếp sau lần trước); bản
// ghi còn sót của lần trước (chưa Ack) được gửi trước.
//
// Tham số:
//   - ctx:  huỷ thì dừng; bản ghi chưa Ack vẫn ở hàng đợi cho lần sau.
//   - cfg:  địa chỉ Gateway, CA, token (lần đầu).
//   - st:   trạng thái của máy giả lập.
//   - seed: hạt giống cho KT05Records.
//
// Gửi bằng Deliver: lỗi tạm thời (broker hết hạn chờ, Gateway dừng, mất
// kết nối, hàng đợi đã nghỉ) được thử lại theo lịch Q34 tới khi gửi xong,
// hết cfg.DeliverTimeout (nếu dương) hoặc ctx bị huỷ.
//
// Trả báo cáo; lỗi của Enroll, lỗi vĩnh viễn của phiên (*SessionClosedError)
// hay lô (*RejectError, *StreamStoppedError), lỗi tệp trạng thái,
// context.DeadlineExceeded khi hết hạn gửi, hoặc ctx.Err(). Báo cáo vẫn có số đã làm khi lỗi. Chứng chỉ bị thu hồi
// (errors.Is(err, ErrCertRevoked)) thì việc đó được ghi vào tệp trạng thái,
// lần chạy sau dừng ngay.
func RunKT05(ctx context.Context, cfg Config, st *State, seed uint64) (KT05Report, error) {
	items, err := KT05Records(seed)
	if err != nil {
		return KT05Report{}, err
	}
	return sendTelemetry(ctx, cfg, st, items)
}

// sendTelemetry đăng ký nếu chưa, xếp items vào hàng đợi TELEMETRY rồi gửi tới khi
// nhận Ack. Đây là phần chung của RunKT05 và RunCertutil.
//
// Tham số items là các bản ghi TelemetryItemV1 đã mã hoá; các tham số còn lại, báo
// cáo và lỗi như RunKT05.
func sendTelemetry(ctx context.Context, cfg Config, st *State, items [][]byte) (KT05Report, error) {
	id, enrolled, err := EnsureEnrolled(ctx, cfg, st)
	if err != nil {
		return KT05Report{}, err
	}
	report := KT05Report{AgentID: id.AgentID, Enrolled: enrolled}
	if _, _, err := st.Enqueue(ctx, uplinkv1.Stream_STREAM_TELEMETRY, items); err != nil {
		return report, err
	}
	// Cảnh báo từ 80% trần trước khi phải bỏ telemetry (06.1 "Hàng đợi simulator").
	if err := logQueueUsage(ctx, cfg, st, id); err != nil {
		return report, err
	}
	// Deliver: server báo hàng đợi đã nghỉ thì bỏ hàng đợi (cả các bản ghi
	// vừa xếp), tạo hàng đợi mới rồi nối lại; lần gửi đó gửi 0 bản ghi.
	deliverCtx := ctx
	if cfg.DeliverTimeout > 0 {
		// Hạn chỉ bọc phần gửi: Enroll ở trên có thể chờ duyệt lâu hơn thế.
		var cancel context.CancelFunc
		deliverCtx, cancel = context.WithTimeout(ctx, cfg.DeliverTimeout)
		defer cancel()
	}
	delivered, err := Deliver(deliverCtx, cfg, id, st)
	report.Received = delivered.Received
	report.Flush = delivered.Flush
	return report, rememberEnd(ctx, st, id.AgentID, err)
}
