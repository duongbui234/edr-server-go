package eventread_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// TestViewSendsScopeAndHolds kiểm mọi loại truy vấn đều mang phạm vi nhóm, phạm
// vi chặn, giờ và dung sai của lượt đọc. Thiếu ở một loại thì loại đó lộ dữ
// liệu đang chặn hoặc của nhóm khác.
func TestViewSendsScopeAndHolds(t *testing.T) {
	const agent = "0195f2a0-0000-7000-8000-000000000005"
	groupA, groupB := uuid.New(), uuid.New()
	f := newFakeStore(t, reply{}, reply{}, reply{}, reply{}, reply{})
	holds, err := eventread.NewHolds(&am.GetUplinkHoldsResponse{Complete: true, Holds: []*am.UplinkHold{
		testHold(nil),
		testHold(func(h *am.UplinkHold) { h.QueueEpoch, h.FirstSeq, h.LastSeq = nil, 1, 1 }),
	}}, testNow)
	require.NoError(t, err)
	// Giờ theo múi Việt Nam: tham số gửi kho vẫn phải là UTC.
	now := testNow.In(time.FixedZone("ICT", 7*3600))
	view, err := eventread.Open(f.store, holds, eventread.Scope{Groups: []uuid.UUID{groupA, groupB}}, now)
	require.NoError(t, err)

	_, _, err = view.Page(t.Context(), eventread.Filter{From: testNow.Add(-time.Hour), To: testNow}, eventread.Cursor{}, 1)
	require.NoError(t, err)
	_, err = view.ByID(t.Context(), eventID(1))
	require.ErrorIs(t, err, eventread.ErrNotFound)
	at, err := view.LastIngest(t.Context(), uuid.MustParse(agent))
	require.NoError(t, err)
	require.True(t, at.IsZero(), "chưa có sự kiện thì không có mốc")

	require.Len(t, f.queries, 5, "trang và mốc cuối mỗi loại hai câu, chi tiết một câu")
	for i, q := range f.queries {
		require.Equal(t, "[('"+agent+"',1,'30313233343536373839616263646566',7,9),('"+agent+"',1,'',1,1)]", q.Get("param_holds"), "câu %d", i)
		require.Equal(t, "['"+groupA.String()+"','"+groupB.String()+"']", q.Get("param_groups"), "câu %d", i)
		require.Equal(t, "false", q.Get("param_all_groups"), "câu %d", i)
		require.Equal(t, "2026-12-22 10:00:00.123", q.Get("param_now"), "câu %d", i)
		require.Equal(t, "5000", q.Get("param_skew_ms"), "câu %d", i)
	}
	require.False(t, f.queries[2].Has("param_from"), "tham số của một truy vấn không dính sang truy vấn sau")
}

// TestPageCursor kiểm mốc trang sau: lấy từ dòng cuối đã trả chứ không từ dòng
// đọc dư, theo đúng loại giờ đang sắp, và rỗng khi đã hết.
func TestPageCursor(t *testing.T) {
	tests := []struct {
		name  string
		basis eventread.TimeBasis
		limit int
		want  eventread.Cursor
	}{
		{"còn trang, giờ phát sinh", eventread.Occurred, 2, eventread.Cursor{Time: testNow.Add(-2 * time.Second), EventID: eventID(2)}},
		{"còn trang, giờ nhận", eventread.Received, 2, eventread.Cursor{Time: testNow.Add(-4 * time.Second), EventID: eventID(2)}},
		{"vừa đủ một trang", eventread.Occurred, 3, eventread.Cursor{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFakeStore(t, reply{}, reply{body: eventRow(1) + eventRow(2) + eventRow(3)})
			filter := eventread.Filter{Basis: tt.basis, From: testNow.Add(-time.Hour), To: testNow}
			events, next, err := f.open(t).Page(t.Context(), filter, eventread.Cursor{}, tt.limit)
			require.NoError(t, err)
			require.Len(t, events, tt.limit)
			require.Equal(t, tt.want, next)
		})
	}
	t.Run("cỡ trang 0", func(t *testing.T) {
		f := newFakeStore(t)
		_, _, err := f.open(t).Page(t.Context(), eventread.Filter{}, eventread.Cursor{}, 0)
		require.Error(t, err)
		require.Empty(t, f.queries)
	})
}

// TestViewRejectsRowsWithoutIdentity kiểm dòng thiếu ID hoặc giờ ghi kho làm
// hỏng lượt đọc: view của kho không thể sinh ra dòng như vậy.
func TestViewRejectsRowsWithoutIdentity(t *testing.T) {
	for name, body := range map[string]string{
		"ID sai khuôn":      `{"event_id":"abc","ingest_time_ms":1}`,
		"thiếu giờ ghi kho": `{"event_id":"` + eventID(1) + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := newFakeStore(t, reply{body: body}).open(t).ByID(t.Context(), eventID(1))
			require.Error(t, err)
			require.NotErrorIs(t, err, eventread.ErrNotFound)
			_, _, err = newFakeStore(t, reply{}, reply{body: body}).open(t).Page(t.Context(), eventread.Filter{}, eventread.Cursor{}, 5)
			require.Error(t, err)
		})
	}
}
