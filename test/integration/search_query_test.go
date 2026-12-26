package integration

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"io"
	"log/slog"
	"math/rand/v2"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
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
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// queryWithin gửi sql bằng tài khoản Event Search kèm max_execution_time, như đường
// tìm làm khi lượt tìm còn lại ít giờ. Trả mã lỗi ClickHouse, rỗng khi câu chạy xong.
func queryWithin(t *testing.T, store *eventStore, seconds, sql string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, store.httpURL+"/?max_execution_time="+seconds, strings.NewReader(sql))
	require.NoError(t, err)
	request.SetBasicAuth(eventstorecontract.EventSearchUser, store.searchPassword)
	response, err := http.DefaultClient.Do(request)
	require.NoError(t, err)
	defer func() { _ = response.Body.Close() }()
	_, err = io.Copy(io.Discard, response.Body)
	require.NoError(t, err)
	return response.Header.Get("X-ClickHouse-Exception-Code")
}

// Tài khoản Event Search chỉ đọc, nhưng rút ngắn được hạn của một câu và không nới
// quá 30 giây. Đây là cách duy nhất huỷ một câu đang chạy: qua HTTPS, đóng kết nối
// không dừng được câu (LLD 9.9 mục 5.2).
func TestEventSearchAccountShortensItsQueryTime(t *testing.T) {
	t.Parallel()
	store := startEventStore(t, eventStoreOptions{})
	const endless = "SELECT count() FROM numbers_mt(1000000000000) WHERE cityHash64(number) = 1"

	require.Empty(t, queryWithin(t, store, "1", "SELECT 1"))
	started := time.Now()
	require.Equal(t, "159", queryWithin(t, store, "1", endless), "kho tự dừng câu quá hạn")
	require.Less(t, time.Since(started), 10*time.Second)
	// Nới hạn thì kho từ chối trước khi chạy: trần 30 giây của tài khoản vẫn giữ.
	require.NotEmpty(t, queryWithin(t, store, "31", "SELECT 1"))
}

// searchData là một tập sự kiện ngẫu nhiên có đủ các trường hợp khó của hợp đồng đọc:
// bản sao khác nhóm, bản sao có giờ nhận muộn hơn nhiều, bản sao khớp mà lần ghi đầu
// không khớp, dòng hết hạn và dòng đang bị chặn.
type searchData struct {
	lab    *scanLab
	view   func(t *testing.T, scope eventread.Scope) *eventread.View
	rows   []scanRow
	from   time.Time // Cận dưới của mọi lượt tìm.
	to     time.Time // Cận trên của mọi lượt tìm.
	groupB string
	agentB string
	held   func(row scanRow) bool // Dòng nằm trong phạm vi đang chặn.
}

// needle là chuỗi mà câu truy vấn của test tìm trong dòng lệnh.
const needle = "needle"

// newSearchData dựng kho, ghi dữ liệu và trả cách mở lượt đọc bằng tài khoản Event
// Search. Nguồn ngẫu nhiên có hạt giống cố định, nên lần chạy nào cũng cùng dữ liệu.
func newSearchData(t *testing.T) *searchData {
	t.Helper()
	lab := newScanLab(t)
	endpoint, err := url.Parse(lab.httpURL)
	require.NoError(t, err)
	reader := eventread.NewStore(*endpoint, eventstorecontract.EventSearchUser, lab.searchPassword, http.DefaultClient, 5*time.Second)
	now := time.Now().UTC().Truncate(time.Millisecond)
	d := &searchData{lab: lab, from: now.Add(-96 * time.Hour), to: now, groupB: uuid.NewString(), agentB: uuid.NewString()}

	rng := rand.New(rand.NewPCG(29, 30))
	agentC := uuid.NewString()
	agents := []string{lab.agent, d.agentB, agentC}
	cmd := func() string {
		if rng.IntN(5) < 2 {
			return `x.exe --` + needle
		}
		return `x.exe --hay`
	}
	at := func(ts time.Time) string { return formatStoreTime(ts) }
	for i := range 120 {
		occurred := now.Add(-70 * time.Hour).Add(time.Duration(rng.Int64N(int64(48*time.Hour/time.Millisecond))) * time.Millisecond)
		if i%10 == 9 {
			occurred = d.rows[len(d.rows)-1].occurred(t) // Vài sự kiện trùng giờ, để ID phá hoà.
		}
		received := occurred.Add(time.Duration(rng.Int64N(int64(time.Hour/time.Millisecond))) * time.Millisecond)
		agent := agents[rng.IntN(len(agents))]
		row := lab.process(t, cmd(), func(r *scanRow) {
			r.AgentID = agent
			if rng.IntN(3) == 0 {
				r.GroupID = d.groupB
			}
			r.Time, r.ReceivedAt, r.IngestTime = at(occurred), at(received), at(received)
			r.ExpiresAt = at(now.Add(7 * 24 * time.Hour))
			if rng.IntN(10) == 0 {
				r.ExpiresAt = at(now.Add(-time.Hour))
			}
		})
		d.rows = append(d.rows, row)
		for n := rng.IntN(5) - 2; n > 0; n-- {
			again := row
			again.AttemptID = uuid.NewString()
			later := received.Add(time.Duration(n) * time.Millisecond).Add(time.Duration(rng.Int64N(int64(20*time.Hour/time.Millisecond))) * time.Millisecond)
			again.ReceivedAt, again.IngestTime = at(later), at(later)
			if rng.IntN(3) == 0 {
				again.GroupID = d.groupB // Máy đổi nhóm giữa hai lần ghi.
			}
			if rng.IntN(3) == 0 {
				again.Raw = `{"process":{"cmd_line":"` + cmd() + `"}}`
			}
			d.rows = append(d.rows, again)
		}
	}
	lab.put(t, d.rows...)

	// Chặn một đoạn record_seq của bản cài thứ ba, mọi epoch.
	holds := &am.GetUplinkHoldsResponse{Complete: true, Holds: []*am.UplinkHold{{
		AgentId: agentC, Stream: uplinkv1.Stream_STREAM_TELEMETRY, FirstSeq: 20, LastSeq: 80}}}
	d.held = func(row scanRow) bool { return row.AgentID == agentC && row.RecordSeq >= 20 && row.RecordSeq <= 80 }
	d.view = func(t *testing.T, scope eventread.Scope) *eventread.View {
		t.Helper()
		held, err := eventread.NewHolds(holds, time.Now())
		require.NoError(t, err)
		view, err := eventread.Open(reader, held, scope, time.Now())
		require.NoError(t, err)
		return view
	}
	return d
}

// occurred đọc lại giờ phát sinh của dòng.
func (r scanRow) occurred(t *testing.T) time.Time { return parseStoreTime(t, r.Time) }

// searchCase là một lượt tìm mà test tính tay được.
type searchCase struct {
	basis  eventread.TimeBasis
	groupB bool // Chỉ được xem nhóm B.
	agentB bool // Chỉ tìm bản cài thứ hai.
	needle bool // Câu process.cmd_line="*needle*"; false là câu trống.
}

// matched tính tay các sự kiện khớp theo hợp đồng đọc (06.4 mục 5): bỏ dòng bị chặn và
// hết hạn, chọn lần ghi đầu trên mọi nhóm, rồi mới áp nhóm, bộ lọc và câu. Thứ tự
// không xác định.
func (d *searchData) matched(t *testing.T, c searchCase) []scanRow {
	t.Helper()
	expired := formatStoreTime(time.Now().Add(time.Minute))
	first := map[string]scanRow{}
	for _, row := range d.rows {
		if d.held(row) || row.ExpiresAt <= expired {
			continue
		}
		best, ok := first[row.EventID]
		if !ok || cmp.Or(strings.Compare(row.ReceivedAt, best.ReceivedAt), strings.Compare(row.IngestTime, best.IngestTime)) < 0 {
			first[row.EventID] = row
		}
	}
	key := func(row scanRow) string {
		if c.basis == eventread.Received {
			return row.ReceivedAt
		}
		return row.Time
	}
	var matched []scanRow
	for _, row := range first {
		switch {
		case c.groupB && row.GroupID != d.groupB, c.agentB && row.AgentID != d.agentB,
			c.needle && !strings.Contains(row.Raw, needle),
			key(row) < formatStoreTime(d.from), key(row) >= formatStoreTime(d.to):
			continue
		}
		matched = append(matched, row)
	}
	return matched
}

// want là các sự kiện khớp theo đúng thứ tự danh sách: mới nhất trước, cùng giờ thì ID
// lớn trước.
func (d *searchData) want(t *testing.T, c searchCase) []string {
	t.Helper()
	matched := d.matched(t, c)
	key := func(row scanRow) string {
		if c.basis == eventread.Received {
			return row.ReceivedAt
		}
		return row.Time
	}
	slices.SortFunc(matched, func(a, b scanRow) int {
		return cmp.Or(strings.Compare(key(b), key(a)), strings.Compare(b.EventID, a.EventID))
	})
	out := make([]string, len(matched))
	for i, row := range matched {
		out[i] = row.EventID
	}
	return out
}

// params dựng yêu cầu tìm của trường hợp c.
func (d *searchData) params(t *testing.T, c searchCase, limit, batch int) (eventread.Scope, eventread.SearchParams) {
	t.Helper()
	scope := eventread.Scope{All: true}
	if c.groupB {
		scope = eventread.Scope{Groups: []uuid.UUID{uuid.MustParse(d.groupB)}}
	}
	p := eventread.SearchParams{Filter: eventread.Filter{Basis: c.basis, From: d.from, To: d.to}, Limit: limit, Batch: batch}
	if c.agentB {
		p.Agent = uuid.MustParse(d.agentB)
	}
	if c.needle {
		where := program(t, `process.cmd_line="*`+needle+`*"`)
		p.Where = &where
	}
	return scope, p
}

// walk đi hết các trang của một lượt tìm và trả ID theo thứ tự nhận. Trang chưa phải
// cuối thì đầy, và mọi trang là trọn (không hết giờ).
func walk(t *testing.T, view *eventread.View, p eventread.SearchParams) []string {
	t.Helper()
	out := []string{}
	for range 1000 {
		page, err := view.Search(t.Context(), p)
		require.NoError(t, err)
		require.True(t, page.Complete)
		require.LessOrEqual(t, len(page.Events), p.Limit)
		for _, event := range page.Events {
			out = append(out, event.ID)
		}
		if page.Next.Time.IsZero() {
			return out
		}
		require.Len(t, page.Events, p.Limit, "trang chưa phải cuối thì đầy")
		p.After = page.Next
	}
	t.Fatal("phân trang không dừng")
	return nil
}

// Tìm bằng câu truy vấn trả đúng tập và đúng thứ tự như tính tay, ở mọi cỡ trang và cỡ
// lô, theo cả hai loại giờ: có bản sao khác nhóm, bị chặn, hết hạn, và bản sao khớp mà
// lần ghi đầu không khớp.
func TestSearchMatchesHandComputation(t *testing.T) {
	t.Parallel()
	d := newSearchData(t)
	check := func(c searchCase, limit, batch int) {
		t.Helper()
		scope, p := d.params(t, c, limit, batch)
		require.Equal(t, d.want(t, c), walk(t, d.view(t, scope), p), "%+v limit=%d batch=%d", c, limit, batch)
	}
	for _, basis := range []eventread.TimeBasis{eventread.Occurred, eventread.Received} {
		for _, c := range []searchCase{
			{basis: basis}, {basis: basis, needle: true}, {basis: basis, groupB: true, needle: true}, {basis: basis, agentB: true},
		} {
			require.NotEmpty(t, d.want(t, c), "%+v", c)
			check(c, 7, 3)
		}
		full := searchCase{basis: basis, needle: true}
		for _, limit := range []int{1, 1000} {
			for _, batch := range []int{1, 1000} {
				check(full, limit, batch)
			}
		}
	}
}

// Hết giờ giữa khoảng thì trang trả phần đã tìm kèm mốc; đi tiếp từ con trỏ ghép đủ,
// không thiếu, không lặp (LLD 9.9 mục 5.2).
func TestSearchResumesAfterRunningOutOfTime(t *testing.T) {
	t.Parallel()
	d := newSearchData(t)
	for _, basis := range []eventread.TimeBasis{eventread.Occurred, eventread.Received} {
		c := searchCase{basis: basis, needle: true}
		scope, p := d.params(t, c, 1000, 4)
		view := d.view(t, scope)
		var got []string
		partial := 0
		for calls := 0; ; calls++ {
			require.Less(t, calls, 1000, "tìm không tiến được")
			// Đồng hồ giả: mỗi lần hỏi là thêm một giây, nên lượt dừng sau vài lô.
			start := time.Now()
			now := start
			p.Clock = func() time.Time { now = now.Add(time.Second); return now }
			p.NoNewSlice, p.Cancel = start.Add(6*time.Second), start.Add(time.Hour)
			page, err := view.Search(t.Context(), p)
			require.NoError(t, err)
			for _, event := range page.Events {
				got = append(got, event.ID)
				if !page.Complete {
					require.False(t, event.Time.Before(page.SearchedTo) && basis == eventread.Occurred, "trả sự kiện cũ hơn mốc đã tìm")
				}
			}
			if page.Complete {
				require.True(t, page.Next.Time.IsZero(), "cỡ trang đủ lớn nên lượt trọn là lượt cuối")
				break
			}
			partial++
			require.False(t, page.Next.Time.IsZero())
			require.Equal(t, page.Next.Time, page.SearchedTo)
			p.After = page.Next
		}
		require.Positive(t, partial)
		require.Equal(t, d.want(t, c), got)
	}
}

// Sự kiện phát sinh đúng ở cận dưới của khoảng, cùng giờ với nhau: lô đầy dừng ngay ở
// cận dưới thì lượt tìm vẫn đọc nốt, không coi như đã hết.
func TestSearchReadsEveryEventAtTheLowerBound(t *testing.T) {
	t.Parallel()
	lab := newScanLab(t)
	endpoint, err := url.Parse(lab.httpURL)
	require.NoError(t, err)
	reader := eventread.NewStore(*endpoint, eventstorecontract.EventSearchUser, lab.searchPassword, http.DefaultClient, 5*time.Second)
	rows := []scanRow{
		lab.process(t, "x.exe --"+needle, nil), lab.process(t, "x.exe --"+needle, nil), lab.process(t, "x.exe --"+needle, nil),
	}
	rows[1].Time, rows[2].Time = rows[0].Time, rows[0].Time
	lab.put(t, rows...)
	holds, err := eventread.NewHolds(noHolds(), time.Now())
	require.NoError(t, err)
	view, err := eventread.Open(reader, holds, eventread.Scope{All: true}, time.Now())
	require.NoError(t, err)

	from := parseStoreTime(t, rows[0].Time)
	got := walk(t, view, eventread.SearchParams{Filter: eventread.Filter{From: from, To: from.Add(time.Hour)}, Limit: 10, Batch: 1})
	require.ElementsMatch(t, eventIDs(rows...), got)
}

// TestEventSearchSearchesByQuery kiểm RPC SearchEvents: câu lọc và phân trang, cursor
// gắn với câu, câu sai kèm vị trí, khoảng quá 30 ngày, kho dừng giữa chừng rồi tìm
// tiếp, và kiểm toán ghi trước khi trả.
func TestEventSearchSearchesByQuery(t *testing.T) {
	store := startEventStore(t, eventStoreOptions{})
	now := time.Now().UTC().Truncate(time.Millisecond)
	agent, group, user := uuid.NewString(), uuid.NewString(), uuid.NewString()
	process := func(seq int64, ago time.Duration, cmd string) eventStoreRow {
		row := testStoreRow(agent, group, 1, seq, now.Add(-ago))
		row.ClassUID, row.Raw = 1007, `{"process":{"cmd_line":"`+cmd+`"}}`
		return row
	}
	// Hai sự kiện khớp nằm ở hai lát khác nhau của lượt tìm (lát đầu dài 1 giờ).
	newer := process(1, 10*time.Minute, "certutil -urlcache -f http://vi-du/a")
	other := process(2, 20*time.Minute, "notepad.exe")
	older := process(3, 3*time.Hour, "certutil -urlcache -f http://vi-du/b")
	store.insertAsSink(t, newer, other, older)

	// Proxy trước kho: ghi hạn gửi kèm từng câu, và khi stopAt > 0 thì câu thứ stopAt
	// nhận mã 159 như khi kho tự dừng câu quá hạn.
	target, err := url.Parse(store.httpURL)
	require.NoError(t, err)
	forward := httputil.NewSingleHostReverseProxy(target)
	var mu sync.Mutex
	var stopAt, seen int
	var limits []string
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen++
		stop := seen == stopAt
		limits = append(limits, r.URL.Query().Get("max_execution_time"))
		mu.Unlock()
		if stop {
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
	request := func(edit func(*es.SearchEventsRequest)) *es.SearchEventsRequest {
		req := &es.SearchEventsRequest{
			Actor: &am.AdminActor{UserId: user, Role: "read_only", Ip: "127.0.0.1", GroupIds: []string{group}},
			Holds: &am.GetUplinkHoldsResponse{Complete: true},
		}
		if edit != nil {
			edit(req)
		}
		return req
	}
	search := func(edit func(*es.SearchEventsRequest)) *es.EventPage {
		t.Helper()
		out, err := srv.SearchEvents(t.Context(), request(edit))
		require.NoError(t, err)
		return out.GetPage()
	}
	ids := func(page *es.EventPage) []string {
		out := []string{}
		for _, item := range page.GetItems() {
			out = append(out, item.GetEventId())
		}
		return out
	}
	const certutil = `process.cmd_line="*certutil*"`

	all := search(nil)
	require.Equal(t, []string{newer.EventID, other.EventID, older.EventID}, ids(all), "câu trống là mọi sự kiện")
	require.True(t, all.GetComplete())
	require.Empty(t, all.GetNextCursor())

	first := search(func(r *es.SearchEventsRequest) { r.Query, r.Limit = certutil, 1 })
	require.Equal(t, []string{newer.EventID}, ids(first))
	require.NotEmpty(t, first.GetNextCursor())
	second := search(func(r *es.SearchEventsRequest) { r.Query, r.Limit, r.Cursor = certutil, 1, first.GetNextCursor() })
	require.Equal(t, []string{older.EventID}, ids(second))
	require.Empty(t, second.GetNextCursor())
	for name, edit := range map[string]func(*es.SearchEventsRequest){
		"câu khác":     func(r *es.SearchEventsRequest) { r.Query = `process.cmd_line="*notepad*"` },
		"bỏ câu":       func(r *es.SearchEventsRequest) { r.Query = "" },
		"thêm bộ lọc":  func(r *es.SearchEventsRequest) { r.Query, r.ClassUid = certutil, 1007 },
		"đổi loại giờ": func(r *es.SearchEventsRequest) { r.Query, r.TimeBasis = certutil, "received" },
		"đổi khoảng":   func(r *es.SearchEventsRequest) { r.Query, r.To = certutil, timestamppb.New(now.Add(-time.Minute)) },
		"cursor hỏng":  func(r *es.SearchEventsRequest) { r.Query, r.Cursor = certutil, "khong-phai-cursor" },
	} {
		req := request(func(r *es.SearchEventsRequest) { r.Cursor = first.GetNextCursor(); edit(r) })
		_, err := srv.SearchEvents(t.Context(), req)
		require.Equal(t, codes.InvalidArgument, status.Code(err), name)
	}

	for _, tt := range []struct {
		query, reason  string
		offset, length uint32
	}{
		{query: `khong_co=1`, reason: "FIELD_UNKNOWN", offset: 0, length: 8},
		{query: `user.name="đỗ" AND class_uid=x`, reason: "VALUE_INVALID", offset: 32, length: 1}, // đ 2 byte, ỗ 3 byte.
	} {
		_, err := srv.SearchEvents(t.Context(), request(func(r *es.SearchEventsRequest) { r.Query = tt.query }))
		require.Equal(t, codes.InvalidArgument, status.Code(err), tt.query)
		require.Equal(t, "EVENT_QUERY_INVALID", rpcerr.Reason(err), tt.query)
		var problems []*es.QueryProblem
		for _, detail := range status.Convert(err).Details() {
			if p, ok := detail.(*es.QueryProblem); ok {
				problems = append(problems, p)
			}
		}
		require.Len(t, problems, 1, tt.query)
		require.Equal(t, tt.reason, problems[0].GetReason(), tt.query)
		require.Equal(t, tt.offset, problems[0].GetOffset(), tt.query)
		require.Equal(t, tt.length, problems[0].GetLength(), tt.query)
		require.NotEmpty(t, problems[0].GetMessage())
	}
	_, err = srv.SearchEvents(t.Context(), request(func(r *es.SearchEventsRequest) {
		r.From, r.To = timestamppb.New(now.Add(-31*24*time.Hour)), timestamppb.New(now)
	}))
	require.Equal(t, "EVENT_TIME_RANGE_LIMIT", rpcerr.Reason(err))

	// Kho dừng ở lát thứ hai: trả phần đã tìm, rồi đi tiếp từ cursor thì đủ.
	mu.Lock()
	seen, stopAt, limits = 0, 3, nil
	mu.Unlock()
	partial := search(func(r *es.SearchEventsRequest) { r.Query = certutil })
	require.False(t, partial.GetComplete())
	require.Equal(t, []string{newer.EventID}, ids(partial))
	require.Equal(t, now.Add(-time.Hour), partial.GetSearchedTo().AsTime())
	require.NotEmpty(t, partial.GetNextCursor())
	mu.Lock()
	stopAt = 0
	for _, limit := range limits {
		require.Contains(t, []string{"26", "25", "24"}, limit, "mỗi câu gửi kèm số giây còn lại của lượt, huỷ ở giây 27")
	}
	mu.Unlock()
	rest := search(func(r *es.SearchEventsRequest) { r.Query, r.Cursor = certutil, partial.GetNextCursor() })
	require.True(t, rest.GetComplete())
	require.Equal(t, []string{older.EventID}, ids(rest))

	var details string
	err = eventSearchOwnerDB.QueryRowContext(t.Context(), `
		SELECT details FROM audit_events WHERE actor_id = $1 AND action = 'events.search' AND details->>'complete' = 'false'`,
		user).Scan(&details)
	require.NoError(t, err)
	require.Contains(t, details, `certutil`)

	// Số đo (LLD 9.9 mục 12): mỗi lượt đọc kho tính một lần theo loại, lượt trả thiếu được đếm.
	// Yêu cầu sai bị chặn trước khi đọc kho thì không tính.
	counted, err := srv.SearchEvents(t.Context(), request(func(r *es.SearchEventsRequest) { r.Query = "class_uid=1007 | stats count by process.cmd_line" }))
	require.NoError(t, err)
	// Bảng đếm nói nó đã đếm khoảng nào. Không chọn giờ thì khoảng là 24 giờ tính tới lúc đếm,
	// và mở một nhóm phải tìm đúng khoảng đó chứ không phải 24 giờ tính tới lúc bấm.
	require.Equal(t, now.Add(-24*time.Hour), counted.GetCounts().GetFrom().AsTime())
	require.Equal(t, now, counted.GetCounts().GetTo().AsTime())
	_, err = srv.GetProcessTree(t.Context(), &es.GetProcessTreeRequest{
		Actor: request(nil).GetActor(), Holds: request(nil).GetHolds(),
		EventId: newer.EventID, EventTime: timestamppb.New(parseStoreTime(t, newer.Time)),
	})
	require.Equal(t, codes.InvalidArgument, status.Code(err), "sự kiện không có PID: %v", err)
	registry := prometheus.NewRegistry()
	require.NoError(t, registry.Register(srv.QueryCollector()))
	families, err := registry.Gather()
	require.NoError(t, err)
	measured := map[string]float64{}
	for _, family := range families {
		for _, metric := range family.GetMetric() {
			series := family.GetName() + " " + metric.GetLabel()[0].GetValue()
			if histogram := metric.GetHistogram(); histogram != nil {
				measured[series] = float64(histogram.GetSampleCount())
			} else {
				measured[series] = metric.GetCounter().GetValue()
			}
		}
	}
	require.Equal(t, map[string]float64{
		"edr_event_search_query_seconds search":    5, // Câu trống, hai trang, lượt dừng giữa chừng và lượt tìm tiếp.
		"edr_event_search_query_seconds stats":     1,
		"edr_event_search_query_seconds tree":      1,
		"edr_event_search_incomplete_total search": 1,
		"edr_event_search_incomplete_total tree":   0,
	}, measured)
	require.Contains(t, details, `"rows": 1`)
	require.Contains(t, details, `"from":`)
	require.Contains(t, details, `"to":`)

	_, err = eventSearchOwnerDB.ExecContext(t.Context(), "REVOKE INSERT ON audit_events FROM event_search_runtime")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := eventSearchOwnerDB.ExecContext(context.Background(), "GRANT INSERT ON audit_events TO event_search_runtime")
		require.NoError(t, err)
	})
	out, err := srv.SearchEvents(t.Context(), request(nil))
	require.Equal(t, codes.Unavailable, status.Code(err), "không ghi được kiểm toán thì không trả dòng nào")
	require.Nil(t, out)
}

// groupSearch là Event Search trên một kho có ba nhóm Máy, cùng cách gọi tìm và đếm theo nhóm.
type groupSearch struct {
	srv                  *eventsearch.Server
	parent, child, other string         // Nhóm cha, nhóm con của nó, và một nhóm không liên quan.
	events               map[string]int // Số thứ tự của sự kiện theo event_id: 1 và 4 ở parent, 2 và 5 ở child, 3 ở other. Số lớn thì cũ hơn.
	user                 string         // Người dùng của mọi yêu cầu, riêng cho mỗi bài để đọc kiểm toán.
	mu                   sync.Mutex
	asked                []map[string]string // Các trường đã gửi tới kho ở mỗi câu, gồm cả câu SQL.
}

// startGroupSearch dựng kho, ghi năm sự kiện và đặt một proxy ghi lại đúng những gì Event Search gửi tới kho.
func startGroupSearch(t *testing.T) *groupSearch {
	t.Helper()
	store := startEventStore(t, eventStoreOptions{})
	g := &groupSearch{parent: uuid.NewString(), child: uuid.NewString(), other: uuid.NewString(), user: uuid.NewString(), events: map[string]int{}}
	now := time.Now().UTC().Truncate(time.Millisecond)
	agent := uuid.NewString()
	var rows []eventStoreRow
	for i, group := range []string{g.parent, g.child, g.other, g.parent, g.child} {
		row := testStoreRow(agent, group, 1, int64(i+1), now.Add(-time.Duration(i+1)*time.Minute))
		row.ClassUID, row.Raw = 1007, `{"process":{"cmd_line":"certutil"}}`
		g.events[row.EventID] = i + 1
		rows = append(rows, row)
	}
	store.insertAsSink(t, rows...)

	target, err := url.Parse(store.httpURL)
	require.NoError(t, err)
	forward := httputil.NewSingleHostReverseProxy(target)
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		fields, err := multipartFields(r.Header.Get("Content-Type"), body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		g.mu.Lock()
		g.asked = append(g.asked, fields)
		g.mu.Unlock()
		forward.ServeHTTP(w, r)
	}))
	t.Cleanup(proxy.Close)
	recorder := audit.New("event-search", slog.New(slog.NewTextHandler(io.Discard, nil)), prometheus.NewRegistry())
	g.srv, err = eventsearch.NewServer(proxy.URL, store.searchPassword, func() time.Time { return now }, 5*time.Second, eventSearchRuntimeDB, recorder)
	require.NoError(t, err)
	return g
}

// multipartFields đọc các trường của một thân multipart/form-data.
func multipartFields(contentType string, body []byte) (map[string]string, error) {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return nil, err
	}
	fields := map[string]string{}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			return fields, nil
		}
		if err != nil {
			return nil, err
		}
		value, err := io.ReadAll(part)
		if err != nil {
			return nil, err
		}
		fields[part.FormName()] = string(value)
	}
}

// sent trả các câu đã gửi tới kho từ lần gọi trước, rồi quên chúng.
func (g *groupSearch) sent() []map[string]string {
	g.mu.Lock()
	defer g.mu.Unlock()
	asked := g.asked
	g.asked = nil
	return asked
}

// request dựng yêu cầu lọc theo nhóm group đã bung thành groups. scope là phạm vi người xem; rỗng là toàn bộ.
func (g *groupSearch) request(scope []string, group string, groups ...string) *es.SearchEventsRequest {
	return &es.SearchEventsRequest{
		Actor: &am.AdminActor{UserId: g.user, Role: "read_only", Ip: "127.0.0.1", AllGroups: len(scope) == 0, GroupIds: scope},
		Holds: noHolds(), GroupId: group, GroupIds: groups,
	}
}

// numbers gọi SearchEvents và trả số thứ tự các sự kiện của trang cùng cursor trang sau.
func (g *groupSearch) numbers(t *testing.T, req *es.SearchEventsRequest) ([]int, string) {
	t.Helper()
	out, err := g.srv.SearchEvents(t.Context(), req)
	require.NoError(t, err)
	require.True(t, out.GetPage().GetComplete())
	numbers := []int{}
	for _, item := range out.GetPage().GetItems() {
		numbers = append(numbers, g.events[item.GetEventId()])
	}
	return numbers, out.GetPage().GetNextCursor()
}

// manyGroups trả group cùng đủ nhóm lạ để danh sách dài đúng trần của cây nhóm (Đ18 của LLD 9.3).
func manyGroups(group string) []string {
	groups := []string{group}
	for len(groups) < contract.MaxKnownGroups {
		groups = append(groups, uuid.NewString())
	}
	return groups
}

// TestEventSearchFiltersByGroup: lọc theo nhóm Máy chỉ thu hẹp phạm vi của người xem, ở danh sách, bảng đếm và
// khi mở một nhóm của bảng đếm; cursor gắn với nhóm đã chọn; nhóm gốc gửi đúng câu của lúc không lọc (LLD 9.9
// mục 5.4, LLD 9.3 mục 23.4).
func TestEventSearchFiltersByGroup(t *testing.T) {
	t.Parallel()
	g := startGroupSearch(t)
	missing := uuid.NewString()

	t.Run("danh sách và số đếm", func(t *testing.T) {
		for _, tt := range []struct {
			name string
			req  func() *es.SearchEventsRequest
			want []int
		}{
			{"không lọc", func() *es.SearchEventsRequest { return g.request(nil, "") }, []int{1, 2, 3, 4, 5}},
			{"nhóm cha gồm nhóm con", func() *es.SearchEventsRequest { return g.request(nil, g.parent, g.parent, g.child) }, []int{1, 2, 4, 5}},
			{"một nhóm", func() *es.SearchEventsRequest { return g.request(nil, g.child, g.child) }, []int{2, 5}},
			{"nhóm không có sự kiện", func() *es.SearchEventsRequest { return g.request(nil, missing, missing) }, []int{}},
			// Danh sách của API Gateway có lỡ kèm nhóm con ngoài phạm vi thì Event Search vẫn không trả.
			{"nhóm con ngoài phạm vi", func() *es.SearchEventsRequest {
				return g.request([]string{g.parent, g.other}, g.parent, g.parent, g.child)
			}, []int{1, 4}},
			{"không giao với phạm vi", func() *es.SearchEventsRequest { return g.request([]string{g.other}, g.parent, g.parent, g.child) }, []int{}},
			{"người không có nhóm nào", func() *es.SearchEventsRequest {
				req := g.request(nil, g.parent, g.parent)
				req.Actor.AllGroups = false
				return req
			}, []int{}},
			{"2.000 nhóm", func() *es.SearchEventsRequest { return g.request(nil, g.parent, manyGroups(g.parent)...) }, []int{1, 4}},
			{"2.000 nhóm trong phạm vi dài bằng thế", func() *es.SearchEventsRequest {
				groups := manyGroups(g.child)
				return g.request(groups, g.child, groups...)
			}, []int{2, 5}},
		} {
			t.Run(tt.name, func(t *testing.T) {
				got, _ := g.numbers(t, tt.req())
				require.Equal(t, tt.want, got)

				count := tt.req()
				count.Query = `class_uid=1007 | stats count by process.cmd_line`
				out, err := g.srv.SearchEvents(t.Context(), count)
				require.NoError(t, err)
				require.EqualValues(t, len(tt.want), out.GetCounts().GetTotalEvents(), "số đếm phải khớp danh sách")

				opened, certutil := tt.req(), "certutil"
				opened.Query, opened.Group = count.Query, &es.EventGroup{Field: "process.cmd_line", Value: &certutil}
				got, _ = g.numbers(t, opened)
				require.Equal(t, tt.want, got, "mở một dòng của bảng đếm")
			})
		}
	})

	t.Run("nhóm gốc là đúng câu của lúc không lọc", func(t *testing.T) {
		for name, scope := range map[string][]string{"toàn bộ nhóm": nil, "hai nhóm": {g.parent, g.other}} {
			g.sent()
			want, _ := g.numbers(t, g.request(scope, ""))
			plain := g.sent()
			got, _ := g.numbers(t, g.request(scope, contract.RootGroupID))
			require.Equal(t, want, got, name)
			require.NotEmpty(t, plain, name)
			require.Equal(t, plain, g.sent(), name)
		}
	})

	t.Run("dời nhóm giữa hai trang", func(t *testing.T) {
		page := func(cursor, group string, groups ...string) *es.SearchEventsRequest {
			req := g.request(nil, group, groups...)
			req.Limit, req.Cursor = 1, cursor
			return req
		}
		first, cursor := g.numbers(t, page("", g.parent, g.parent, g.child))
		require.Equal(t, []int{1}, first)
		// Nhóm con vừa bị dời đi, nhóm khác vừa được dời vào: trang sau theo cây mới, không báo cursor hỏng.
		second, next := g.numbers(t, page(cursor, g.parent, g.parent, g.other))
		require.Equal(t, []int{3}, second)
		third, next := g.numbers(t, page(next, strings.ToUpper(g.parent), g.parent, g.other))
		require.Equal(t, []int{4}, third)
		require.Empty(t, next)

		_, unfiltered := g.numbers(t, page("", ""))
		for name, req := range map[string]*es.SearchEventsRequest{
			"đổi sang nhóm khác":         page(cursor, g.child, g.child),
			"bỏ lọc nhóm":                page(cursor, ""),
			"thêm lọc nhóm":              page(unfiltered, g.parent, g.parent),
			"đổi sang nhóm gốc":          page(cursor, contract.RootGroupID),
			"từ không lọc sang nhóm gốc": page(unfiltered, contract.RootGroupID),
		} {
			_, err := g.srv.SearchEvents(t.Context(), req)
			require.Equal(t, codes.InvalidArgument, status.Code(err), name)
		}
	})

	// Một lỗi ở bên gọi phải ra lỗi, không được thành "không lọc" mà không ai biết.
	t.Run("yêu cầu lệch", func(t *testing.T) {
		g.sent()
		for name, req := range map[string]*es.SearchEventsRequest{
			"có nhóm đã chọn mà thiếu danh sách": g.request(nil, g.parent),
			"có danh sách mà thiếu nhóm đã chọn": g.request(nil, "", g.parent),
			"danh sách có phần tử rỗng":          g.request(nil, g.parent, g.parent, ""),
			"danh sách có phần tử toàn số 0":     g.request(nil, g.parent, uuid.Nil.String()),
			"nhóm đã chọn không phải UUID":       g.request(nil, "Kế toán", g.parent),
			"nhóm đã chọn toàn số 0":             g.request(nil, uuid.Nil.String(), g.parent),
		} {
			_, err := g.srv.SearchEvents(t.Context(), req)
			require.Equal(t, codes.InvalidArgument, status.Code(err), name)
		}
		require.Empty(t, g.sent(), "không câu nào tới kho")
	})

	t.Run("kiểm toán ghi nhóm đã chọn, không ghi danh sách", func(t *testing.T) {
		reader := uuid.NewString()
		req := g.request(nil, g.parent, g.parent, g.child)
		req.Actor.UserId = reader
		g.numbers(t, req)
		var details string
		require.NoError(t, eventSearchOwnerDB.QueryRowContext(t.Context(),
			`SELECT details FROM audit_events WHERE actor_id = $1 AND action = 'events.search'`, reader).Scan(&details))
		require.Contains(t, details, `"group_id": "`+g.parent+`"`)
		require.NotContains(t, details, g.child)
	})
}
