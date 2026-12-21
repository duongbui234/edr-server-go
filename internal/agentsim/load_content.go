package agentsim

import (
	"fmt"
	"math/rand/v2"
	"time"

	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Tập giá trị bộ sinh tải chọn cho bản ghi đăng nhập. Tài khoản là tên lab,
// IP nằm trong dải tài liệu (RFC 5737), không trỏ tới máy thật.
var (
	loadAccounts  = []string{`LOAD\ketoan01`, `LOAD\nhansu02`, `LOAD\administrator`, `LOAD\guest`, `LOAD\svc-backup`}
	loadSourceIPs = []string{"192.0.2.10", "192.0.2.77", "198.51.100.23", "203.0.113.5"}
)

// loadContent sinh nội dung bản ghi telemetry cho một Agent của chế độ tải
// (kế hoạch Q33, "Bộ sinh tải"): nội dung theo seed và chỉ số Agent, giờ
// phát sinh do phía gọi đưa vào lúc chạy. Loại bản ghi trải qua đăng nhập
// thành công, thất bại và sáu loại Phase 2 của dải nghiệm thu (planOtherKinds)
// để Event normalize và kho chạy đủ các ánh xạ, không chỉ Authentication.
// Không an toàn cho nhiều goroutine; mỗi Agent giữ một bộ sinh.
type loadContent struct {
	// rng: bộ sinh số có hạt giống (PCG), ổn định giữa các phiên bản Go.
	rng *rand.Rand
	// others: sáu bản ghi mẫu loại khác, đã đọc từ planOtherKinds một lần;
	// mỗi lần sinh chép lại rồi đặt giờ và PID.
	others []*uplinkv1.TelemetryItemV1
}

// newLoadContent tạo bộ sinh cho một Agent.
//
// Tham số:
//   - seed:  hạt giống chung của bài thử (EDR_AGENT_SIM_SEED).
//   - index: chỉ số Agent trong bài thử; Agent khác nhau cho dãy khác nhau
//     dù cùng seed.
//
// Trả bộ sinh; lỗi khi bản ghi mẫu không đọc được (lỗi lập trình).
func newLoadContent(seed uint64, index int) (*loadContent, error) {
	others := make([]*uplinkv1.TelemetryItemV1, 0, len(planOtherKinds))
	for i, raw := range planOtherKinds {
		item := &uplinkv1.TelemetryItemV1{}
		if err := protojson.Unmarshal([]byte(raw), item); err != nil {
			return nil, fmt.Errorf("đọc bản ghi mẫu loại khác %d: %w", i, err)
		}
		others = append(others, item)
	}
	return &loadContent{
		// Hai nửa của hạt giống PCG: seed chung và chỉ số Agent, nên mỗi Agent
		// một dãy riêng mà cả bài vẫn tái lập được từ một seed.
		rng:    rand.New(rand.NewPCG(seed, uint64(index))), // #nosec G404 G115 -- dữ liệu thử, index không âm
		others: others,
	}, nil
}

// next sinh bản ghi kế tiếp, đã mã hoá protobuf TelemetryItemV1.
//
// Tham số:
//   - at: giờ phát sinh, lấy lúc chạy; ghi vào event_time_unix_ms.
//
// Trả byte bản ghi (Deterministic: cùng nội dung luôn cho cùng byte); lỗi khi
// mã hoá lỗi.
func (c *loadContent) next(at time.Time) ([]byte, error) {
	var item *uplinkv1.TelemetryItemV1
	// Hai phần đầu là đăng nhập thành công và thất bại, phần còn lại là sáu
	// loại khác, mỗi loại cùng xác suất.
	switch kind := c.rng.IntN(len(c.others) + 2); kind {
	case 0, 1:
		outcome := uplinkv1.AuthenticationV1_OUTCOME_SUCCESS
		eventID := uint32(windowsEventLogonSuccess)
		sid := "S-1-5-21-1000" // SID lab của tài khoản đã xác thực.
		if kind == 1 {
			outcome = uplinkv1.AuthenticationV1_OUTCOME_FAILURE
			eventID = windowsEventLogonFailed
			sid = "S-1-0-0" // Windows ghi SID rỗng khi chưa xác thực được tài khoản.
		}
		item = &uplinkv1.TelemetryItemV1{Body: &uplinkv1.TelemetryItemV1_Authentication{Authentication: &uplinkv1.AuthenticationV1{
			Operation:      uplinkv1.AuthenticationV1_OPERATION_LOGON,
			Outcome:        outcome,
			Account:        loadAccounts[c.rng.IntN(len(loadAccounts))],
			Sid:            sid,
			SourceIp:       loadSourceIPs[c.rng.IntN(len(loadSourceIPs))],
			WindowsEventId: eventID,
			LogonType:      "3", // Đăng nhập qua mạng, như KT-05.
		}}}
	default:
		item = proto.CloneOf(c.others[kind-2])
		// PID khác nhau giữa các bản ghi để fingerprint (06.1) và nội dung
		// trong kho không trùng hệt nhau.
		pid := uint32(1000 + c.rng.IntN(60000)) // #nosec G115 -- nằm trong [1000, 61000)
		switch body := item.GetBody().(type) {
		case *uplinkv1.TelemetryItemV1_Process:
			body.Process.Pid = pid
		case *uplinkv1.TelemetryItemV1_ModuleLoad:
			body.ModuleLoad.Pid = pid
		case *uplinkv1.TelemetryItemV1_NetworkOpen:
			body.NetworkOpen.Pid = pid
		case *uplinkv1.TelemetryItemV1_FileCreate:
			body.FileCreate.Pid = pid
		}
	}
	item.EventTimeUnixMs = at.UnixMilli()
	raw, err := proto.MarshalOptions{Deterministic: true}.Marshal(item)
	if err != nil {
		return nil, fmt.Errorf("mã hoá bản ghi tải: %w", err)
	}
	return raw, nil
}
