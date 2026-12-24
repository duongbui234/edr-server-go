package integration

import (
	"cmp"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
	"github.com/duongbui234/edr-server-go/internal/pipe"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// grouping trả cách đếm theo trường name.
func grouping(t *testing.T, name string) pipe.Grouping {
	t.Helper()
	g, err := pipe.GroupingBy(name)
	require.NoError(t, err)
	return g
}

// countedValue đọc tay giá trị đếm của một dòng theo trường field, ok false khi dòng
// không có trường đó.
func countedValue(t *testing.T, row scanRow, field string) (string, bool) {
	t.Helper()
	switch field {
	case "edr.agent_id":
		return row.AgentID, true
	case "user.name":
		if row.UserName == nil {
			return "", false
		}
		return strings.ToLower(*row.UserName), true
	}
	var event struct {
		Process struct {
			CmdLine *string `json:"cmd_line"`
		} `json:"process"`
	}
	require.NoError(t, json.Unmarshal([]byte(row.Raw), &event))
	if event.Process.CmdLine == nil {
		return "", false
	}
	return strings.ToLower(*event.Process.CmdLine), true
}

// tally đếm tay theo field các sự kiện khớp c, nhóm nhiều nhất trước, hoà thì theo giá trị.
func (d *searchData) tally(t *testing.T, c searchCase, field string) eventread.Tally {
	t.Helper()
	out := eventread.Tally{Buckets: []eventread.Bucket{}}
	counts := map[string]int64{}
	for _, row := range d.matched(t, c) {
		out.Total++
		if value, ok := countedValue(t, row, field); ok {
			counts[value]++
		} else {
			out.Missing++
		}
	}
	for value, n := range counts {
		out.Buckets = append(out.Buckets, eventread.Bucket{Value: value, Count: n})
	}
	slices.SortFunc(out.Buckets, func(a, b eventread.Bucket) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(a.Value, b.Value))
	})
	return out
}

// Đếm cho đúng số như tính tay: mỗi sự kiện một lần dù gửi lại, theo lần ghi đầu, chữ
// không phân biệt hoa thường. Mở một nhóm thì danh sách có đúng các sự kiện đã đếm.
func TestTallyMatchesHandComputation(t *testing.T) {
	t.Parallel()
	d := newSearchData(t)
	// Thêm sự kiện có tên người dùng lẫn hoa thường, mỗi sự kiện gửi hai lần.
	var extra []scanRow
	for i, name := range []string{"Admin", "admin", "ADMIN", "bob", "Bob"} {
		row := d.lab.event(t, 1007, 1, map[string]any{"user": map[string]any{"name": name}, "process": map[string]any{"cmd_line": "X.EXE --HAY"}}, func(r *scanRow) {
			r.Time = formatStoreTime(d.to.Add(-time.Duration(i+1) * time.Hour))
			r.ReceivedAt, r.IngestTime = r.Time, r.Time
		})
		again := row
		again.AttemptID = "7f1c9a52-7a37-4d1f-9a0b-" + strings.Repeat("0", 11) + string(rune('1'+i))
		extra = append(extra, row, again)
	}
	d.rows = append(d.rows, extra...)
	d.lab.put(t, extra...)

	for _, c := range []searchCase{{}, {needle: true}, {groupB: true}, {agentB: true}} {
		for _, field := range []string{"edr.agent_id", "process.cmd_line", "user.name"} {
			scope, p := d.params(t, c, 1000, 0)
			view := d.view(t, scope)
			group := grouping(t, field)
			got, err := view.Tally(t.Context(), eventread.TallyParams{Filter: p.Filter, Where: p.Where, Group: group})
			require.NoError(t, err)
			want := d.tally(t, c, field)
			require.Equal(t, want, got, "%+v %s", c, field)

			// Mở từng nhóm, kể cả "không có trường này".
			open := func(value *string, count int64) {
				p.Bucket = &eventread.BucketFilter{By: group, Value: value}
				require.Len(t, walk(t, view, p), int(count), "%+v %s=%v", c, field, value)
			}
			for _, bucket := range got.Buckets {
				open(&bucket.Value, bucket.Count)
			}
			open(nil, got.Missing)
		}
	}
}

// TestEventSearchCountsByField kiểm RPC SearchEvents với câu có stats: bảng đếm và
// ngưỡng, mở một nhóm, chỉ đếm theo giờ phát sinh, quá 20.000 nhóm và hết giờ thì
// không có số, và kiểm toán như lượt tìm.
func TestEventSearchCountsByField(t *testing.T) {
	store := startEventStore(t, eventStoreOptions{})
	now := time.Now().UTC().Truncate(time.Millisecond)
	agent, group, user := uuid.NewString(), uuid.NewString(), uuid.NewString()
	process := func(seq int64, ago time.Duration, class uint32, raw string) eventStoreRow {
		row := testStoreRow(agent, group, 1, seq, now.Add(-ago))
		row.ClassUID, row.Raw = class, raw
		return row
	}
	named := func(seq int64, ago time.Duration, name string) eventStoreRow {
		return process(seq, ago, 1007, `{"process":{"name":"`+name+`"}}`)
	}
	rows := []eventStoreRow{
		named(1, time.Minute, "certutil.exe"),
		named(2, 2*time.Hour, "CertUtil.exe"), // Khác hoa thường vẫn cùng nhóm.
		named(3, 30*time.Hour, "certutil.exe"),
		named(4, 3*time.Minute, "cmd.exe"),
		named(5, 4*time.Minute, "cmd.exe"),
		process(6, 5*time.Minute, 1007, `{}`), // Không có process.name.
	}
	store.insertAsSink(t, rows...)
	store.insertAsSink(t, rows[3]) // Gửi lại: vẫn đếm một lần.

	var mu sync.Mutex
	stop := false
	target, err := url.Parse(store.httpURL)
	require.NoError(t, err)
	forward := httputil.NewSingleHostReverseProxy(target)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		stopped := stop
		mu.Unlock()
		if stopped {
			w.Header().Set("X-ClickHouse-Exception-Code", "159")
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		forward.ServeHTTP(w, r)
	}))
	defer proxy.Close()

	recorder := audit.New("event-search", slog.New(slog.NewTextHandler(io.Discard, nil)), prometheus.NewRegistry())
	srv, err := eventsearch.NewServer(proxy.URL, store.searchPassword, func() time.Time { return now }, 5*time.Second, eventSearchRuntimeDB, recorder)
	require.NoError(t, err)
	call := func(query string, edit func(*es.SearchEventsRequest)) (*es.SearchEventsResponse, error) {
		req := &es.SearchEventsRequest{
			Actor: &am.AdminActor{UserId: user, Role: "read_only", Ip: "127.0.0.1", GroupIds: []string{group}},
			Holds: &am.GetUplinkHoldsResponse{Complete: true},
			Query: query,
			From:  timestamppb.New(now.Add(-48 * time.Hour)),
			To:    timestamppb.New(now),
		}
		if edit != nil {
			edit(req)
		}
		return srv.SearchEvents(t.Context(), req)
	}
	counts := func(query string) *es.EventCounts {
		t.Helper()
		out, err := call(query, nil)
		require.NoError(t, err)
		require.NotNil(t, out.GetCounts(), "câu có stats trả bảng đếm")
		return out.GetCounts()
	}
	type item struct {
		value string
		count int64
	}
	items := func(c *es.EventCounts) []item {
		var out []item
		for _, one := range c.GetItems() {
			out = append(out, item{one.GetValue(), one.GetCount()})
		}
		return out
	}
	const byName = `class_uid=1007 | stats count by process.name`

	all := counts(byName)
	require.Equal(t, "process.name", all.GetField())
	require.Equal(t, []item{{"certutil.exe", 3}, {"cmd.exe", 2}}, items(all))
	require.EqualValues(t, 2, all.GetTotalGroups())
	require.EqualValues(t, 6, all.GetTotalEvents())
	require.EqualValues(t, 1, all.GetMissing())

	above := counts(byName + ` | where count > 2`)
	require.Equal(t, []item{{"certutil.exe", 3}}, items(above))
	require.EqualValues(t, 1, above.GetTotalGroups())
	require.EqualValues(t, 6, above.GetTotalEvents(), "tổng sự kiện khớp điều kiện, không phụ thuộc ngưỡng")

	open := func(value *string) []string {
		t.Helper()
		out, err := call(byName, func(r *es.SearchEventsRequest) {
			r.Group = &es.EventGroup{Field: "process.name", Value: value}
		})
		require.NoError(t, err)
		var ids []string
		for _, event := range out.GetPage().GetItems() {
			ids = append(ids, event.GetEventId())
		}
		return ids
	}
	cmd := "cmd.exe"
	require.ElementsMatch(t, []string{rows[3].EventID, rows[4].EventID}, open(&cmd))
	require.Equal(t, []string{rows[5].EventID}, open(nil), "không có giá trị là nhóm thiếu trường")

	_, err = call(byName, func(r *es.SearchEventsRequest) { r.TimeBasis = "received" })
	require.Equal(t, "EVENT_QUERY_INVALID", rpcerr.Reason(err))
	var problem *es.QueryProblem
	for _, detail := range status.Convert(err).Details() {
		if p, ok := detail.(*es.QueryProblem); ok {
			problem = p
		}
	}
	require.Equal(t, "STATS_INVALID", problem.GetReason())
	require.EqualValues(t, len(`class_uid=1007 `), problem.GetOffset(), "chỉ vào đoạn đếm")
	for name, edit := range map[string]func(*es.SearchEventsRequest){
		"trường nhóm lạ":     func(r *es.SearchEventsRequest) { r.Group = &es.EventGroup{Field: "khong_co"} },
		"bảng đếm có cursor": func(r *es.SearchEventsRequest) { r.Cursor = "bat-ky" },
	} {
		_, err := call(byName, edit)
		require.Equal(t, codes.InvalidArgument, status.Code(err), name)
	}

	// Lượt đếm đầu tiên ghi số nhóm trả về; lượt mở nhóm ghi thêm nhóm đã mở.
	var rowsOfTable, rowsOfGroup int
	require.NoError(t, eventSearchOwnerDB.QueryRowContext(t.Context(), `
		SELECT (details->>'rows')::int FROM audit_events
		WHERE actor_id = $1 AND action = 'events.search' AND details->>'query' = $2 AND details->'group' IS NULL`,
		user, byName).Scan(&rowsOfTable))
	require.Equal(t, 2, rowsOfTable)
	require.NoError(t, eventSearchOwnerDB.QueryRowContext(t.Context(), `
		SELECT (details->>'rows')::int FROM audit_events
		WHERE actor_id = $1 AND action = 'events.search' AND details->'group'->>'value' = 'cmd.exe'`,
		user).Scan(&rowsOfGroup))
	require.Equal(t, 2, rowsOfGroup)

	mu.Lock()
	stop = true
	mu.Unlock()
	out, err := call(byName, nil)
	require.Equal(t, codes.DeadlineExceeded, status.Code(err))
	require.Nil(t, out, "hết giờ thì không trả số nào")
	mu.Lock()
	stop = false
	mu.Unlock()

	// 20.001 giá trị khác nhau của một trường.
	many := make([]eventStoreRow, 20_001)
	for i := range many {
		many[i] = process(int64(100+i), time.Minute, 1006, `{"process":{"name":"p`+strconv.Itoa(i)+`"}}`)
	}
	store.insertAsSink(t, many...)
	_, err = call(`class_uid=1006 | stats count by process.name`, nil)
	require.Equal(t, codes.InvalidArgument, status.Code(err))
	require.Equal(t, "EVENT_TOO_MANY_GROUPS", rpcerr.Reason(err))
}
