package detectionengine_test

// Kiểm việc dọn dữ liệu cũ mỗi giờ (06.16 mục 5): mỗi bảng giữ đúng hạn, và khoảng trống
// chờ quyết đã quá mọi thời hạn lưu thì thành đã mất. Dòng được ghi thẳng bằng giờ lùi về
// trước; việc dọn chạy bằng role runtime, nên test cũng kiểm quyền DELETE của role đó.

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// sweep chạy một lượt dọn với kho giả đang trả lời.
func (l *lab) sweep(t *testing.T) ledger.Swept {
	t.Helper()
	swept, err := l.Cleanup(t.Context(), func(context.Context) (eventread.Horizon, error) { return l.horizon, nil })
	require.NoError(t, err)
	return swept
}

// match ghi một dòng sổ khớp: khớp cách đây matched, sự kiện hết hạn cách đây expired
// (âm: còn hạn).
func (l *lab) match(t *testing.T, rule uuid.UUID, scope, name string, matched, expired time.Duration) {
	t.Helper()
	l.exec(t, `INSERT INTO rule_match (rule_id, scope, event_id, rule_version, entity, agent_id, group_id, event_time, matched_at, event_expires_at)
		VALUES ($1, $2, sha256(convert_to($3, 'UTF8')), 1, $3, $4, $4, clock_timestamp(),
		  clock_timestamp() - make_interval(secs => $5), clock_timestamp() - make_interval(secs => $6))`,
		rule, scope, name, uuid.New(), matched.Seconds(), expired.Seconds())
}

// kept trả các dòng còn lại của một câu truy vấn trả một cột chữ, theo thứ tự.
func (l *lab) kept(t *testing.T, query string) []string {
	t.Helper()
	rows, err := l.admin.QueryContext(t.Context(), query)
	require.NoError(t, err)
	defer func() { require.NoError(t, rows.Close()) }()
	var out []string
	for rows.Next() {
		var name string
		require.NoError(t, rows.Scan(&name))
		out = append(out, name)
	}
	require.NoError(t, rows.Err())
	return out
}

// TestCleanupKeepsEachTableForItsOwnTime: mỗi bảng dọn đúng hạn ở 06.16 mục 5, và dòng
// còn việc phải làm thì không bị dọn dù cũ (ticket 12, việc mở 13).
func TestCleanupKeepsEachTableForItsOwnTime(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	rule := l.rule(t, spec{})
	const day = 24 * time.Hour

	// Sổ khớp: 1 ngày sau khi sự kiện hết hạn; kết quả chạy thử 7 ngày sau khi khớp.
	preview := uuid.New()
	l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, state, scan_from, scan_to, range_from, finished_at)
		VALUES ($1, $2, 'preview', 'done', $3, $3, $3, clock_timestamp() - interval '8 days')`, preview, rule, mark)
	scope := "preview:" + preview.String()
	l.match(t, rule, "alert", "hết hạn hơn một ngày", 30*day, 25*time.Hour)
	l.match(t, rule, "alert", "mới hết hạn", 30*day, 23*time.Hour)
	l.match(t, rule, "alert", "khớp lâu nhưng còn hạn", 30*day, -day)
	l.match(t, rule, scope, "lượt thử quá 7 ngày", 8*day, -day)
	l.match(t, rule, scope, "lượt thử 6 ngày", 6*day, -day)

	// Outbox: 7 ngày sau khi gửi; bản tin chưa gửi thì giữ dù cũ.
	for _, row := range []struct {
		name             string
		created, sentAgo time.Duration // sentAgo 0: chưa gửi.
	}{{"gửi 8 ngày trước", 9 * day, 8 * day}, {"gửi 6 ngày trước", 9 * day, 6 * day}, {"chưa gửi", 100 * day, 0}} {
		l.exec(t, `INSERT INTO alert_outbox (occurrence_id, alert_id, payload, created_at, published_at)
			VALUES ($1, sha256('a'), convert_to($2, 'UTF8'), clock_timestamp() - make_interval(secs => $3),
			  CASE WHEN $4::float8 > 0 THEN clock_timestamp() - make_interval(secs => $4) END)`,
			uuid.New(), row.name, row.created.Seconds(), row.sentAgo.Seconds())
	}

	// Cảnh báo đang gộp: không còn phần chờ và bản tin cuối đã gửi quá 90 ngày; chưa gửi lần
	// nào thì tính từ khi hết cửa sổ (24 giờ). Đầu cửa sổ là giờ của Máy: Máy chạy lùi đồng hồ
	// cả năm vẫn phải giữ cooldown và trần của cảnh báo vừa gửi, Máy chạy trước cả năm không
	// được để dòng nằm mãi.
	for _, row := range []struct {
		name    string
		started time.Duration // Đầu cửa sổ gộp, tính lùi từ bây giờ. Âm: ở tương lai.
		sent    time.Duration // Lần gửi gần nhất, tính lùi từ bây giờ. 0: chưa gửi lần nào.
		pending bool
	}{
		{"gửi 91 ngày trước", 92 * day, 91 * day, false},
		{"gửi 89 ngày trước", 92 * day, 89 * day, false},
		{"cũ nhưng còn chờ gửi", 100 * day, 100 * day, true},
		{"chưa gửi, cửa sổ qua 91 ngày", 92 * day, 0, false},
		{"Máy lùi đồng hồ một năm, vừa gửi", 365 * day, time.Minute, false},
		{"Máy chạy trước một năm, gửi đã 91 ngày", -365 * day, 91 * day, false},
	} {
		l.exec(t, `INSERT INTO alert_group (alert_id, rule_id, rule_version, entity, window_start, pending_last, send_after, last_sent_at)
			VALUES (sha256(convert_to($2, 'UTF8')), $1, 1, $2, clock_timestamp() - make_interval(secs => $3),
			  CASE WHEN $4 THEN clock_timestamp() END, CASE WHEN $4 THEN clock_timestamp() + interval '1 hour' END,
			  CASE WHEN $5::float8 > 0 THEN clock_timestamp() - make_interval(secs => $5) END)`,
			rule, row.name, row.started.Seconds(), row.pending, row.sent.Seconds())
	}

	// Việc quét: done, skipped, lost giữ 90 ngày. Khoảng chờ quyết giữ, trừ khi đã quá
	// thời hạn lưu dài nhất thì thành lost. Đoạn chưa quét đã quá thời hạn ngắn nhất (kho
	// giả: 30 ngày) còn có thêm một dòng 'expired'.
	oldest := l.horizon.StoreNow.Add(-l.horizon.LongestRetention)
	for _, row := range []struct {
		name, state       string
		finished, created time.Duration // finished 0: cột finished_at để trống.
		to                time.Time
	}{
		{"done 91 ngày", "done", 91 * day, 92 * day, mark},
		{"skipped 89 ngày", "skipped", 89 * day, 200 * day, mark},
		{"lost 91 ngày không có giờ xong", "lost", 0, 91 * day, mark},
		{"chờ quyết còn dữ liệu", "waiting", 0, 200 * day, oldest.Add(day)},
		{"chờ quyết đã quá hạn lưu", "waiting", 0, 200 * day, oldest.Add(-time.Second)},
		{"đang quét, tạo lâu", "active", 0, 200 * day, oldest.Add(-time.Second)},
	} {
		l.exec(t, `INSERT INTO scan_task (task_id, rule_id, kind, reason, state, scan_from, scan_to, last_error, created_at, finished_at)
			VALUES ($1, $2, 'gap', 'paused', $3, $4, $5, $6, clock_timestamp() - make_interval(secs => $7),
			  CASE WHEN $8::float8 > 0 THEN clock_timestamp() - make_interval(secs => $8) END)`,
			uuid.New(), rule, row.state, row.to.Add(-time.Hour), row.to, row.name, row.created.Seconds(), row.finished.Seconds())
	}

	// Số đếm theo ngày: 365 ngày.
	for _, age := range []int{366, 364} {
		l.exec(t, `INSERT INTO rule_day (rule_id, scope, day, matches) VALUES ($1, 'alert', (now() AT TIME ZONE 'utc')::date - $2::int, 1)`, rule, age)
	}

	swept := l.sweep(t)

	require.Equal(t, ledger.Swept{Lost: 1, Expired: 2, Matches: 2, Outbox: 1, Groups: 3, Scans: 2, Days: 1}, swept)
	require.ElementsMatch(t, []string{"mới hết hạn", "khớp lâu nhưng còn hạn", "lượt thử 6 ngày"}, l.kept(t, `SELECT entity FROM rule_match`))
	require.ElementsMatch(t, []string{"gửi 6 ngày trước", "chưa gửi"}, l.kept(t, `SELECT convert_from(payload, 'UTF8') FROM alert_outbox`))
	require.ElementsMatch(t, []string{"gửi 89 ngày trước", "cũ nhưng còn chờ gửi", "Máy lùi đồng hồ một năm, vừa gửi"},
		l.kept(t, `SELECT entity FROM alert_group WHERE rule_id <> '`+ledger.HealthRuleID.String()+`'`))
	require.ElementsMatch(t, []string{
		"skipped 89 ngày skipped", "chờ quyết còn dữ liệu waiting", "chờ quyết đã quá hạn lưu lost", "đang quét, tạo lâu active",
	}, l.kept(t, `SELECT last_error || ' ' || state FROM scan_task WHERE kind = 'gap' AND reason = 'paused'`))
	require.Equal(t, 2, l.number(t, `SELECT count(*) FROM scan_task WHERE reason = 'expired' AND state = 'lost'`),
		"hai đoạn chưa quét (chờ quyết, đang quét) đã quá thời hạn ngắn nhất")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM scan_task WHERE kind = 'live'`), "mốc của luật không bao giờ bị dọn")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM scan_task WHERE kind = 'preview'`), "lượt thử xong 8 ngày còn giữ")
	require.Equal(t, 1, l.number(t, `SELECT count(*) FROM rule_day`))
	require.Equal(t, ledger.Swept{}, l.sweep(t), "chạy lại ngay thì không còn gì")
}

// TestCleanupWorksThroughMoreThanOneBatch: nhiều dòng hơn một giao dịch dọn được thì
// vẫn dọn hết trong một lượt.
func TestCleanupWorksThroughMoreThanOneBatch(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	rule := l.rule(t, spec{})
	const rows = 12_000 // Hơn hai lô 5.000.
	l.exec(t, fmt.Sprintf(`INSERT INTO rule_match (rule_id, scope, event_id, rule_version, entity, agent_id, group_id, event_time, event_expires_at)
		SELECT $1, 'alert', sha256(convert_to(n::text, 'UTF8')), 1, 'x', $1, $1, now(), now() - interval '2 days'
		FROM generate_series(1, %d) AS n`, rows), rule)

	require.Equal(t, int64(rows), l.sweep(t).Matches)
	require.Zero(t, l.number(t, `SELECT count(*) FROM rule_match`))
}

// TestCleanupStillDeletesWhenTheStoreIsDown: kho sự kiện dừng thì chỉ việc chuyển khoảng
// chờ quyết sang đã mất phải đợi; các bảng vẫn được dọn, và lỗi được trả về để ghi log.
func TestCleanupStillDeletesWhenTheStoreIsDown(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	rule := l.rule(t, spec{})
	l.match(t, rule, "alert", "hết hạn", 48*time.Hour, 48*time.Hour)
	l.addGap(t, rule, "paused", "waiting", mark.Add(-200*24*time.Hour), mark.Add(-199*24*time.Hour))
	down := errors.New("kho dừng")

	swept, err := l.Cleanup(t.Context(), func(context.Context) (eventread.Horizon, error) { return eventread.Horizon{}, down })

	require.ErrorIs(t, err, down)
	require.Equal(t, ledger.Swept{Matches: 1}, swept)
	require.Equal(t, "waiting", l.tasks(t, rule, "gap")[0].State)
}

// TestCleanupRecordsDataThatExpiredWhileNothingReadIt: đoạn chưa quét mà không lượt nào đọc
// (chờ người quyết, hoặc đang đợi thử lại) vẫn phải hiện phần đã quá hạn lưu ngắn nhất là
// đã mất, kèm cảnh báo, thay vì đợi tới khi cả đoạn cũ hơn thời hạn dài nhất (06.16 mục 7, 13).
func TestCleanupRecordsDataThatExpiredWhileNothingReadIt(t *testing.T) {
	t.Parallel()
	l := newHealthLab(t, limits)
	const week = 7 * 24 * time.Hour
	from := mark.Add(-time.Hour)
	waiting, broken, seen := l.rule(t, spec{}), l.rule(t, spec{}), l.rule(t, spec{})
	l.addGap(t, waiting, "paused", "waiting", from, mark)
	l.addGap(t, broken, "failed", "active", from, mark)
	// Đoạn xin quét lại đã được xét một lần; đoạn vừa gỡ chặn thường quá hạn mà rỗng.
	l.addGap(t, seen, "manual", "active", from, mark)
	l.addGap(t, seen, "released", "active", from, mark)

	// lost trả các đoạn đã ghi là mất vì quá hạn của một luật.
	lost := func(rule uuid.UUID) [][2]time.Time {
		var out [][2]time.Time
		for _, g := range l.tasks(t, rule, "gap") {
			if g.Reason == "expired" {
				require.Equal(t, "lost", g.State)
				out = append(out, [2]time.Time{g.From, g.To})
			}
		}
		return out
	}
	// keepAt đặt đồng hồ kho và thời hạn ngắn nhất một tuần: phần trước at-week đã hết hạn.
	keepAt := func(at time.Time) {
		l.safeAt(at)
		l.horizon.ShortestRetention = week
	}

	keepAt(mark.Add(week - 30*time.Minute))
	l.sweep(t)
	l.sweep(t) // Chạy lại ngay thì không ghi lặp.

	for _, rule := range []uuid.UUID{waiting, broken} {
		require.Equal(t, [][2]time.Time{{from, mark.Add(-30 * time.Minute)}}, lost(rule))
	}
	require.Empty(t, lost(seen))
	require.Len(t, l.healthTitled(t, "hết hạn"), 2)

	// Sau đó phần hết hạn dài thêm: vẫn một dòng, không vượt quá cuối đoạn.
	keepAt(mark.Add(week + time.Hour))
	l.sweep(t)

	for _, rule := range []uuid.UUID{waiting, broken} {
		require.Equal(t, [][2]time.Time{{from, mark}}, lost(rule))
	}
}

// TestCleanupGoesOnAfterAStepFails: một bước dọn hỏng (ở đây role mất quyền xoá outbox)
// không được chặn các bước sau, và lỗi vẫn được trả để ghi log.
func TestCleanupGoesOnAfterAStepFails(t *testing.T) {
	t.Parallel()
	l := newLab(t, limits)
	rule := l.rule(t, spec{})
	l.exec(t, `INSERT INTO rule_day (rule_id, scope, day, matches) VALUES ($1, 'alert', (now() AT TIME ZONE 'utc')::date - 366, 1)`, rule)
	l.exec(t, `REVOKE DELETE ON alert_outbox FROM detection_engine_runtime`)

	swept, err := l.Cleanup(t.Context(), func(context.Context) (eventread.Horizon, error) { return l.horizon, nil })

	require.ErrorContains(t, err, "outbox")
	require.EqualValues(t, 1, swept.Days, "bước sau bước hỏng vẫn chạy")
}
