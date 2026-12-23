package detectionengine_test

// Kiểm hai cách đọc sổ khớp mà trang cảnh báo và trang sự kiện dùng (06.16 mục
// 10, 06.19 mục 6.4), qua cổng gRPC mà API Gateway gọi, trên PostgreSQL thật.

import (
	"encoding/hex"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// hexEvent trả ID dạng 64 ký tự hex của sự kiện số n, như Event Search.
func hexEvent(n int) string {
	id := eventID(n)
	return hex.EncodeToString(id[:])
}

// TestAlertMatchesPageThroughTheViewersGroups: "Xem tất cả" đi qua hết các sự
// kiện của một cảnh báo, mới nhất trước, không lặp và không sót giữa các trang,
// và chỉ trong phạm vi nhóm của người xem.
func TestAlertMatchesPageThroughTheViewersGroups(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	rule := l.rule(t, spec{fields: []string{"src_endpoint.ip"}})
	matches := hits("192.0.2.10", 1, 8) // Bảy sự kiện của một cảnh báo.
	matches[4].AgentID, matches[4].GroupID = agentID(2), groupB
	l.step(t, ledger.Filters, matches...)
	alert := l.messages(t, rule)[0].AlertID

	pages := func(who *am.AdminActor, limit uint32) (events []string, count int) {
		t.Helper()
		cursor := ""
		for {
			resp, err := api.client.ListMatches(t.Context(), &dev1.ListMatchesRequest{
				Actor: who, By: &dev1.ListMatchesRequest_AlertId{AlertId: alert.String()}, Limit: limit, Cursor: cursor,
			})
			require.NoError(t, err)
			require.LessOrEqual(t, len(resp.GetMatches()), int(limit))
			for _, m := range resp.GetMatches() {
				events = append(events, m.GetEventId())
			}
			count++
			if cursor = resp.GetNextCursor(); cursor == "" {
				return events, count
			}
		}
	}

	all, count := pages(actor(), 3)
	require.Equal(t, []string{hexEvent(7), hexEvent(6), hexEvent(5), hexEvent(4), hexEvent(3), hexEvent(2), hexEvent(1)}, all)
	require.Equal(t, 3, count)
	onlyB, _ := pages(limitedTo(groupB), 3)
	require.Equal(t, []string{hexEvent(5)}, onlyB, "người của nhóm B không thấy bản cài của nhóm A")
	none := analyst()
	none.AllGroups = false
	empty, _ := pages(none, 3)
	require.Empty(t, empty)

	resp, err := api.client.ListMatches(t.Context(), &dev1.ListMatchesRequest{
		Actor: actor(), By: &dev1.ListMatchesRequest_AlertId{AlertId: alert.String()}, Limit: 1,
	})
	require.NoError(t, err)
	got := resp.GetMatches()[0]
	require.Equal(t, alert.String(), got.GetAlertId())
	require.Equal(t, rule.String(), got.GetRuleId())
	require.Equal(t, "Dò mật khẩu", got.GetRuleName())
	require.Equal(t, agentID(1).String(), got.GetAgentId())
	require.Equal(t, matches[6].Time, got.GetEventTime().AsTime())
	require.Equal(t, matches[6].ExpiresAt, got.GetEventExpiresAt().AsTime())

	for name, req := range map[string]*dev1.ListMatchesRequest{
		"ID cảnh báo sai": {Actor: actor(), By: &dev1.ListMatchesRequest_AlertId{AlertId: "abc"}},
		"cursor sai":      {Actor: actor(), By: &dev1.ListMatchesRequest_AlertId{AlertId: alert.String()}, Cursor: "%%%"},
		"limit quá lớn":   {Actor: actor(), By: &dev1.ListMatchesRequest_AlertId{AlertId: alert.String()}, Limit: 201},
	} {
		_, err := api.client.ListMatches(t.Context(), req)
		require.Equal(t, codes.InvalidArgument, status.Code(err), name)
	}
	_, err = api.client.ListMatches(t.Context(), &dev1.ListMatchesRequest{Actor: actor(), By: &dev1.ListMatchesRequest_RuleId{RuleId: rule.String()}})
	require.Equal(t, codes.Unimplemented, status.Code(err))
}

// TestEventMatchesListTheRulesThatMatched: chi tiết sự kiện hiện mọi luật đã khớp
// sự kiện đó, gồm cả luật đang Chạy thử, không gồm kết quả của lượt thử trên dữ
// liệu cũ.
func TestEventMatchesListTheRulesThatMatched(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	api := serveRules(t, l)
	alerting := l.rule(t, spec{fields: []string{"src_endpoint.ip"}})
	trial := l.rule(t, spec{mode: "trial"})
	lot := l.claim(t, ledger.Filters)
	found := program(t, lot, alerting, hits("192.0.2.10", 1, 3))
	found = append(found, program(t, lot, trial, hits("KT-01", 1, 2))...)
	require.NoError(t, l.Commit(t.Context(), lot, 1, l.slice(t, lot), eventread.Result{Matches: found}))
	l.safeAt(mark.Add(48 * time.Hour))
	preview := api.preview(t, analyst(), ruleOf(alerting), 1)
	l.previewStep(t, hit("192.0.2.10", 1))
	require.NotEqual(t, uuid.Nil, uuid.MustParse(preview))

	of := func(who *am.AdminActor, event string) []*dev1.Match {
		t.Helper()
		resp, err := api.client.ListMatches(t.Context(), &dev1.ListMatchesRequest{
			Actor: who, By: &dev1.ListMatchesRequest_EventId{EventId: event},
		})
		require.NoError(t, err)
		require.Empty(t, resp.GetNextCursor())
		return resp.GetMatches()
	}

	got := of(actor(), hexEvent(1))
	require.Len(t, got, 2, "kết quả của lượt thử không tính")
	byRule := map[string]*dev1.Match{}
	for _, m := range got {
		byRule[m.GetRuleId()] = m
	}
	require.NotEmpty(t, byRule[alerting.String()].GetAlertId())
	require.Empty(t, byRule[trial.String()].GetAlertId(), "chạy thử không có cảnh báo")
	require.Len(t, of(actor(), hexEvent(2)), 1)
	require.Empty(t, of(actor(), hexEvent(9)))
	require.Empty(t, of(limitedTo(groupB), hexEvent(1)), "sự kiện của nhóm A")

	_, err := api.client.ListMatches(t.Context(), &dev1.ListMatchesRequest{Actor: actor(), By: &dev1.ListMatchesRequest_EventId{EventId: "xyz"}})
	require.Equal(t, codes.InvalidArgument, status.Code(err))
}
