package agentsim_test

import (
	"bytes"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// planMidnight là nửa đêm UTC mà dải 42–50 của kịch bản nghiệm thu vắt qua
// (kế hoạch "Nghiệm thu Phase 2", Web Console): giá trị độc lập với mã để
// test không tính lại kỳ vọng theo cách hàm sinh làm.
var planMidnight = time.Date(2026, time.December, 2, 0, 0, 0, 0, time.UTC)

// Dải nghiệm thu 2A (kế hoạch "Nghiệm thu Phase 2"; spec Phase 2 "Ca bắt
// buộc"): 1–41 là đăng nhập thành công, 42–44 là ba lần đăng nhập thất bại
// 4625 của KT-05 ngay trước nửa đêm UTC, 45–50 là sáu loại telemetry khác
// (ticket 17) cùng đúng nửa đêm để thử phân trang khi trùng giờ. Trong chín
// sự kiện 42–50 có đúng ba lần sai. Cùng số cho cùng byte, để gửi lại sau khi
// mất Ack tạo cùng fingerprint.
func TestPlanRecordsFollowTheAcceptanceRange(t *testing.T) {
	t.Parallel()
	failuresInRange := 0
	kinds := map[string]bool{}
	for seq := int64(1); seq <= 50; seq++ {
		raw, err := agentsim.PlanRecord(seq)
		if err != nil {
			t.Fatalf("PlanRecord(%d): %v", seq, err)
		}
		again, err := agentsim.PlanRecord(seq)
		if err != nil || !bytes.Equal(raw, again) {
			t.Fatalf("PlanRecord(%d) không xác định theo số: %v", seq, err)
		}
		var item uplinkv1.TelemetryItemV1
		if err := proto.Unmarshal(raw, &item); err != nil {
			t.Fatalf("bản ghi %d không phải TelemetryItemV1: %v", seq, err)
		}
		at := time.UnixMilli(item.GetEventTimeUnixMs()).UTC()
		auth := item.GetAuthentication()
		failed := auth.GetOutcome() == uplinkv1.AuthenticationV1_OUTCOME_FAILURE
		switch {
		case seq <= 41:
			if auth.GetWindowsEventId() != 4624 || auth.GetOutcome() != uplinkv1.AuthenticationV1_OUTCOME_SUCCESS {
				t.Fatalf("bản ghi %d phải là đăng nhập thành công 4624: %v", seq, &item)
			}
			if !at.Before(planMidnight.Add(-10 * time.Second)) {
				t.Fatalf("bản ghi %d lúc %s rơi vào cửa sổ của dải 42–50", seq, at)
			}
		case seq <= 44:
			if auth.GetWindowsEventId() != 4625 || !failed || auth.GetOperation() != uplinkv1.AuthenticationV1_OPERATION_LOGON {
				t.Fatalf("bản ghi %d phải là đăng nhập thất bại 4625: %v", seq, &item)
			}
			if want := planMidnight.Add(time.Duration(seq-45) * time.Second); !at.Equal(want) {
				t.Fatalf("bản ghi %d lúc %s, cần %s (ngay trước nửa đêm UTC)", seq, at, want)
			}
		default:
			if auth != nil {
				t.Fatalf("bản ghi %d phải là loại khác Xác thực: %v", seq, &item)
			}
			if !at.Equal(planMidnight) {
				t.Fatalf("bản ghi %d lúc %s, cần đúng nửa đêm UTC để trùng giờ", seq, at)
			}
			// Tên trường oneof body (process, module_load…) là loại sự kiện.
			body := item.ProtoReflect().WhichOneof(item.ProtoReflect().Descriptor().Oneofs().ByName("body"))
			if body == nil {
				t.Fatalf("bản ghi %d không có nội dung", seq)
			}
			kinds[string(body.Name())] = true
		}
		if seq >= 42 && failed {
			failuresInRange++
		}
	}
	if failuresInRange != 3 {
		t.Fatalf("dải 42–50 có %d lần sai, cần đúng 3", failuresInRange)
	}
	if len(kinds) != 6 {
		t.Fatalf("45–50 có %d loại khác nhau, cần sáu loại telemetry: %v", len(kinds), kinds)
	}
}

// Số 0 hay âm không thuộc hàng đợi nào: hàm sinh báo lỗi thay vì trả byte.
func TestPlanRecordRejectsNonPositiveSeq(t *testing.T) {
	t.Parallel()
	for _, seq := range []int64{0, -1} {
		if _, err := agentsim.PlanRecord(seq); err == nil {
			t.Fatalf("PlanRecord(%d) không báo lỗi", seq)
		}
	}
}
