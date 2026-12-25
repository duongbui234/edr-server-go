package eventread_test

import (
	"encoding/json"
	"slices"
	"strings"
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

// holdsOf dựng phạm vi chặn gồm các khoảng [first, last] của cùng một Agent.
func holdsOf(t *testing.T, spans ...[2]int64) eventread.Holds {
	t.Helper()
	resp := &am.GetUplinkHoldsResponse{Complete: true}
	for _, s := range spans {
		resp.Holds = append(resp.Holds, testHold(func(h *am.UplinkHold) { h.FirstSeq, h.LastSeq = s[0], s[1] }))
	}
	holds, err := eventread.NewHolds(resp, testNow)
	require.NoError(t, err)
	return holds
}

// TestHoldsCompareIgnoresOrder kiểm phép so hai ảnh chụp chỉ theo nội dung. So
// nhầm là "khác" thì mỗi giây sinh một khoảng trống phát hiện cho mọi luật.
func TestHoldsCompareIgnoresOrder(t *testing.T) {
	a, b := [2]int64{1, 9}, [2]int64{20, 30}
	require.True(t, holdsOf(t, a, b).Equal(holdsOf(t, b, a)))
	require.True(t, holdsOf(t, a, b, a).Equal(holdsOf(t, a, b)), "khoảng lặp lại không phải thay đổi")
	require.False(t, holdsOf(t, a).Equal(holdsOf(t, a, b)))
	require.False(t, holdsOf(t, a).Equal(holdsOf(t)))
	require.True(t, holdsOf(t).Equal(eventread.Holds{}))
	require.True(t, holdsOf(t).Empty())
	require.False(t, holdsOf(t, a).Empty())
}

// TestHoldsWithout kiểm phần vừa gỡ: đúng các khoảng không còn, không kèm khoảng
// vừa thêm hay khoảng vẫn chặn.
func TestHoldsWithout(t *testing.T) {
	a, b, c := [2]int64{1, 9}, [2]int64{20, 30}, [2]int64{40, 50}
	require.True(t, holdsOf(t, a, b, c).Without(holdsOf(t, c, a)).Equal(holdsOf(t, b)))
	require.True(t, holdsOf(t, a).Without(holdsOf(t, a, b)).Empty(), "khoảng mới bị chặn không phải khoảng vừa gỡ")
	require.True(t, holdsOf(t, a, b).Without(holdsOf(t)).Equal(holdsOf(t, a, b)))
	require.True(t, holdsOf(t, a).Without(holdsOf(t, [2]int64{5, 9})).Equal(holdsOf(t, a)), "khoảng thu hẹp: gỡ cả khoảng cũ")

	// Phần vừa gỡ không phải phạm vi chặn. Mở lượt đọc bằng nó sẽ lộ dữ liệu.
	_, err := eventread.Open(nil, holdsOf(t, a, b).Without(holdsOf(t, a)), eventread.Scope{All: true}, testNow)
	require.Error(t, err)
}

// TestHoldsCovers kiểm câu hỏi "có gì mới bị chặn so với ảnh chụp cũ không": khoảng
// thu hẹp hay được gỡ thì không, khoảng rộng hơn, Agent khác, hay mọi epoch thì có.
func TestHoldsCovers(t *testing.T) {
	of := func(changes ...func(*am.UplinkHold)) eventread.Holds {
		resp := &am.GetUplinkHoldsResponse{Complete: true}
		for _, change := range changes {
			resp.Holds = append(resp.Holds, testHold(change))
		}
		holds, err := eventread.NewHolds(resp, testNow)
		require.NoError(t, err)
		return holds
	}
	old := of(nil) // Một Agent, luồng telemetry, một epoch, số 7 tới 9.
	require.True(t, old.Covers(old))
	require.True(t, old.Covers(of()), "gỡ hết")
	require.True(t, old.Covers(of(func(h *am.UplinkHold) { h.FirstSeq = 8 })), "thu hẹp")
	for name, change := range map[string]func(*am.UplinkHold){
		"thêm số ở đầu":  func(h *am.UplinkHold) { h.FirstSeq = 6 },
		"thêm số ở cuối": func(h *am.UplinkHold) { h.LastSeq = 10 },
		"Agent khác":     func(h *am.UplinkHold) { h.AgentId = "0195f2a0-0000-7000-8000-000000000006" },
		"luồng khác":     func(h *am.UplinkHold) { h.Stream = uplink.Stream_STREAM_ALERT },
		"epoch khác":     func(h *am.UplinkHold) { h.QueueEpoch = []byte("fedcba9876543210") },
		"mọi epoch":      func(h *am.UplinkHold) { h.QueueEpoch = nil },
	} {
		require.False(t, old.Covers(of(nil, change)), name)
	}
	allEpochs := of(func(h *am.UplinkHold) { h.QueueEpoch = nil })
	require.True(t, allEpochs.Covers(old), "chặn mọi epoch bao trùm một epoch")
	require.False(t, of().Covers(old))
}

// TestHoldsRoundTripThroughJSON kiểm phạm vi lưu ở PostgreSQL đọc lại y nguyên,
// và phạm vi đọc lại không mở được lượt đọc vì nó luôn là phạm vi cũ.
func TestHoldsRoundTripThroughJSON(t *testing.T) {
	for name, holds := range map[string]eventread.Holds{
		"rỗng": holdsOf(t), "giá trị rỗng của Go": {}, "hai khoảng": holdsOf(t, [2]int64{20, 30}, [2]int64{1, 9}),
	} {
		t.Run(name, func(t *testing.T) {
			data, err := json.Marshal(holds)
			require.NoError(t, err)
			require.True(t, strings.HasPrefix(string(data), "["), "luôn là mảng, không bao giờ là null: %s", data)
			var got eventread.Holds
			require.NoError(t, json.Unmarshal(data, &got))
			require.True(t, holds.Equal(got))
			_, err = eventread.Open(nil, got, eventread.Scope{All: true}, testNow)
			require.Error(t, err)
		})
	}
}

// TestHoldsRejectsDamagedJSON kiểm cột đã lưu bị sửa sai thì báo lỗi, không đi
// tiếp vào tham số truy vấn.
func TestHoldsRejectsDamagedJSON(t *testing.T) {
	const good = `{"agent_id":"0195f2a0-0000-7000-8000-000000000005","stream":1,"queue_epoch":"","first_seq":1,"last_seq":2}`
	var holds eventread.Holds
	require.NoError(t, json.Unmarshal([]byte("["+good+"]"), &holds))
	for name, bad := range map[string]string{
		"không phải mảng":       good,
		"epoch chen SQL":        "[" + strings.Replace(good, `"queue_epoch":""`, `"queue_epoch":"',1,1)"`, 1) + "]",
		"epoch ngắn":            "[" + strings.Replace(good, `"queue_epoch":""`, `"queue_epoch":"ab"`, 1) + "]",
		"thiếu bản cài":         `[{"stream":1,"queue_epoch":"","first_seq":1,"last_seq":2}]`,
		"thiếu luồng":           "[" + strings.Replace(good, `"stream":1`, `"stream":0`, 1) + "]",
		"khoảng ngược":          "[" + strings.Replace(good, `"last_seq":2`, `"last_seq":0`, 1) + "]",
		"một khoảng hỏng ở sau": "[" + good + `,{"first_seq":1}]`,
	} {
		t.Run(name, func(t *testing.T) {
			var got eventread.Holds
			require.Error(t, json.Unmarshal([]byte(bad), &got))
			require.True(t, got.Empty())
		})
	}
}
