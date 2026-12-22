package eventread_test

import (
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	agents "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// testHold là một khoảng chặn hợp lệ; change (có thể nil) làm hỏng một trường.
func testHold(change func(*am.UplinkHold)) *am.UplinkHold {
	h := &am.UplinkHold{
		AgentId: "0195F2A0-0000-7000-8000-000000000005", // Chữ hoa: phải được đổi về dạng chuẩn.
		Stream:  uplink.Stream_STREAM_TELEMETRY, QueueEpoch: []byte("0123456789abcdef"), FirstSeq: 7, LastSeq: 9,
	}
	if change != nil {
		change(h)
	}
	return h
}

// TestNewHoldsRejectsUnusableSnapshots kiểm một ảnh chụp thiếu hoặc có khoảng
// hỏng làm hỏng cả lượt đọc, thay vì đọc kho với phạm vi chặn thiếu.
func TestNewHoldsRejectsUnusableSnapshots(t *testing.T) {
	complete := func(holds ...*am.UplinkHold) *am.GetUplinkHoldsResponse {
		return &am.GetUplinkHoldsResponse{Complete: true, Holds: holds}
	}
	broken := func(change func(*am.UplinkHold)) *am.GetUplinkHoldsResponse {
		return complete(testHold(nil), testHold(change)) // Khoảng hỏng đứng sau khoảng tốt.
	}
	tests := []struct {
		name string
		resp *am.GetUplinkHoldsResponse
	}{
		{"không có phản hồi", nil},
		{"thiếu dấu hoàn tất", &am.GetUplinkHoldsResponse{Holds: []*am.UplinkHold{testHold(nil)}}},
		{"quá số khoảng", complete(slices.Repeat([]*am.UplinkHold{testHold(nil)}, agents.MaxUplinkHolds+1)...)},
		{"ID bản cài sai", broken(func(h *am.UplinkHold) { h.AgentId = "KT-05" })},
		{"ID bản cài rỗng", broken(func(h *am.UplinkHold) { h.AgentId = uuid.Nil.String() })},
		{"luồng chưa đặt", broken(func(h *am.UplinkHold) { h.Stream = uplink.Stream_STREAM_UNSPECIFIED })},
		{"luồng lạ", broken(func(h *am.UplinkHold) { h.Stream = 99 })},
		{"epoch sai độ dài", broken(func(h *am.UplinkHold) { h.QueueEpoch = []byte("ngan") })},
		{"số đầu dưới 1", broken(func(h *am.UplinkHold) { h.FirstSeq = 0 })},
		{"khoảng ngược", broken(func(h *am.UplinkHold) { h.LastSeq = h.FirstSeq - 1 })},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			holds, err := eventread.NewHolds(tt.resp, testNow)
			require.Error(t, err)
			_, err = eventread.Open(nil, holds, eventread.Scope{All: true}, testNow)
			require.Error(t, err, "giá trị trả kèm lỗi cũng không mở được lượt đọc")
		})
	}
}

// TestOpenRequiresFreshHolds kiểm Open chỉ nhận phạm vi vừa lấy: quên lấy, để
// quá 30 giây, hoặc đồng hồ máy vừa lùi đều phải lấy lại.
func TestOpenRequiresFreshHolds(t *testing.T) {
	f := newFakeStore(t)
	open := func(holds eventread.Holds, now time.Time) error {
		_, err := eventread.Open(f.store, holds, eventread.Scope{All: true}, now)
		return err
	}
	holds, err := eventread.NewHolds(&am.GetUplinkHoldsResponse{Complete: true}, testNow)
	require.NoError(t, err)

	require.Error(t, open(eventread.Holds{}, testNow), "chưa lấy phạm vi không được hiểu là không chặn gì")
	require.NoError(t, open(holds, testNow))
	require.NoError(t, open(holds, testNow.Add(eventread.MaxHoldsAge)))
	require.Error(t, open(holds, testNow.Add(eventread.MaxHoldsAge+time.Millisecond)))
	require.Error(t, open(holds, testNow.Add(-time.Millisecond)))
	require.Empty(t, f.queries, "mở lượt đọc không chạm kho")
}
