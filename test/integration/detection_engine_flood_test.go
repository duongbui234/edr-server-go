package integration

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/pipe"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// Vòng chạy thật đọc gọn khi một giây dữ liệu đã khớp quá trần của một lát (LLD 06.16
// mục 4.2): luật lọc và luật đếm đều vẫn báo được, cảnh báo ghi "chưa đủ", đoạn đó
// thành đúng một khoảng trống overflow và số đo đọc gọn tăng.
//
// Trần M đặt thấp và cả 50 sự kiện mang cùng một giờ ghi kho, nên lát nào chứa chúng
// cũng quá trần: kết quả không phụ thuộc máy chạy nhanh chậm, cũng không phụ thuộc
// các lát được cắt ở đâu.
func TestEngineReadsCompactWhenOneSecondMatchesTooMuch(t *testing.T) {
	t.Parallel()
	store := newScanLab(t) // Kho riêng: test tự chọn giờ ghi kho.
	lab := newEngineLab(t, store.eventStore)
	lab.cfg.MaxMatches = 10

	burst := time.Now().UTC().Truncate(time.Second).Add(-30 * time.Second) // Giây bị dò dồn dập, đã nằm dưới mốc an toàn.
	var rows []scanRow
	for i := range 50 {
		at := formatStoreTime(burst.Add(time.Duration(i) * time.Millisecond))
		stamp := func(r *scanRow) { r.Time, r.IngestTime = at, formatStoreTime(burst) }
		rows = append(rows, store.process(t, "certutil -urlcache", stamp),
			store.login(t, "admin", "192.0.2.10", burst.Add(time.Duration(i)*time.Millisecond), 0, stamp))
	}
	store.put(t, rows...)

	filter := lab.rule(t, certutilQuery)
	count := lab.countRule(t, bruteForce, "src_endpoint.ip")
	// Mốc lùi về trước giây đó, để hai luật đọc qua nó như đọc bù.
	_, err := lab.db.ExecContext(t.Context(), `UPDATE scan_task SET scan_from = $1, live_since = $1, version_since = $1`, burst.Add(-10*time.Second))
	require.NoError(t, err)
	lab.start(t)

	for _, tt := range []struct {
		name string
		rule uuid.UUID
		kind string
	}{{"luật lọc", filter, "filter"}, {"luật đếm", count, "count"}} {
		messages := lab.waitCount(t, tt.rule, 5) // Đọc gọn giữ 5 sự kiện của thực thể.
		require.True(t, messages[0].Partial, "%s: cảnh báo ghi từ N lần trở lên", tt.name)

		var gaps, covering int
		require.NoError(t, lab.db.QueryRowContext(t.Context(), `SELECT count(*),
			count(*) FILTER (WHERE reason = 'overflow' AND state = 'waiting' AND scan_from <= $2 AND scan_to > $2)
			FROM scan_task WHERE rule_id = $1 AND kind = 'gap'`, tt.rule, burst).Scan(&gaps, &covering))
		require.Equal(t, 1, gaps, tt.name)
		require.Equal(t, 1, covering, "%s: khoảng trống chứa giây bị dò", tt.name)

		reads, ok := lab.metric(t, "edr_detection_compact_reads_total", map[string]string{"type": tt.kind})
		require.True(t, ok, "%s: số đo đọc gọn", tt.name)
		require.InDelta(t, 1, reads, 0, tt.name)
	}
	failures, _ := lab.metric(t, "edr_detection_rule_failures_total", nil)
	require.Zero(t, failures, "đọc gọn được thì không luật nào bị tính lỗi")
}

// Ca "Lát quá nặng" của LLD 06.16 mục 13: một IP đăng nhập sai 1.000 lần mỗi giây
// trong 10 phút. SOC được báo ngay "từ N lần trở lên", luật đó để lại đúng một
// khoảng trống overflow, và các luật khác không trễ.
//
// Test tự làm đồng hồ: sự kiện của cả 10 phút đã nằm trong kho với giờ ghi kho chọn
// sẵn, còn mốc an toàn được đẩy đi từng 5 giây, đúng chu kỳ của luật đếm. Mỗi chu kỳ
// chạy hết việc của làn lọc và làn đếm bằng đúng các bước của vòng quét (nhận việc,
// lát, Read, ghi hoặc trả lỗi). Vì vậy kết quả không phụ thuộc máy chạy nhanh chậm;
// thời gian và bộ nhớ chỉ được ghi ra để tham khảo, không kiểm.
//
// Bài mất vài phút và không rút ngắn được mà không bỏ bớt điều nó kiểm: khoảng bốn
// phần năm thời gian là câu đếm thật đọc cả cửa sổ 10 phút ở mỗi chu kỳ, và kho chỉ
// vượt trần bộ nhớ thật sau khoảng 8 phút dò. Đừng giảm tốc độ dò, độ dài cuộc dò,
// trần bộ nhớ hay số chu kỳ để chạy nhanh hơn.
func TestFloodOfFailedLogonsAlertsAtOnceAndLeavesOneGap(t *testing.T) {
	t.Parallel()
	const (
		perSecond = 1000
		seconds   = 600
		cycle     = 5 * time.Second
	)
	store := newScanLab(t)
	database := engineDatabase(t)
	admin, err := postgres.Open(t.Context(), engineDSN(t, database, "postgres"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	runtime, err := postgres.Open(t.Context(), engineDSN(t, database, "detection_engine_runtime"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = runtime.Close() })

	from := store.start // Giây đầu của cuộc dò, một giờ trước.
	// Cửa sổ gộp và ngày phát hiện bắt đầu một giờ trước cuộc dò, để test chạy lúc nào
	// cũng không bị mốc 03:00 cắt đôi.
	day := from.Add(-time.Hour)
	book := ledger.New(runtime, ledger.Options{
		MaxSlice: 5 * time.Minute, AlertMatches: 1000, DailyMatches: 50000,
		GroupStart: time.Duration(day.Hour())*time.Hour + time.Duration(day.Minute())*time.Minute,
	})

	store.queryAsAdmin(t, fmt.Sprintf(`INSERT INTO edr.events (event_id, agent_id, group_id, hostname, stream, record_seq, queue_epoch, time, received_at, class_uid, activity_id, status_id, user_name, src_ip, raw, ingest_time, expires_at)
		SELECT lower(hex(SHA256(toString(number)))), '%s', '%s', 'KT-05', 'TELEMETRY', number, '00112233445566778899aabbccddeeff', at, at, 3002, 1, 2, 'admin', '::ffff:203.0.113.7', '{}', at, at + INTERVAL 7 DAY
		FROM (SELECT number, toDateTime64('%s', 3, 'UTC') + toIntervalMillisecond(intDiv(number * 1000, %d)) AS at FROM numbers(%d))`,
		store.agent, store.group, formatStoreTime(from), perSecond, perSecond*seconds))
	// Sự kiện của hai luật còn lại, rải vào giữa cuộc dò.
	at := func(second int, edit func(*scanRow)) func(*scanRow) {
		return func(r *scanRow) {
			r.Time = formatStoreTime(from.Add(time.Duration(second) * time.Second))
			r.IngestTime, r.ReceivedAt = r.Time, r.Time
			if edit != nil {
				edit(r)
			}
		}
	}
	other := uuid.NewString()
	rows := []scanRow{
		store.process(t, "certutil -urlcache", at(100, nil)),
		store.process(t, "certutil -urlcache", at(450, func(r *scanRow) { r.AgentID = other })),
	}
	for second := 300; second < 303; second++ {
		rows = append(rows, store.login(t, "ketoan", "198.51.100.9", from, 0, at(second, func(r *scanRow) { r.StatusID = 1 })))
	}
	store.put(t, rows...)

	rules := &engineLab{store: store.eventStore, db: admin} // Chỉ mượn hai hàm tạo luật.
	flooded := rules.countRule(t, bruteForce, "src_endpoint.ip")
	quietCount := rules.countRule(t, `class_uid=3002 activity_id=1 status_id=1 | stats count by user.name | where count > 2`, "user.name")
	quietFilter := rules.rule(t, certutilQuery)
	exec := func(query string, args ...any) {
		_, err := admin.ExecContext(t.Context(), query, args...)
		require.NoError(t, err)
	}
	exec(`UPDATE scan_task SET scan_from = $1, live_since = $1, version_since = $1`, from)

	// messages đọc các bản tin trong outbox của một luật, theo thứ tự tạo, qua đúng hợp
	// đồng mà Alert Management dùng.
	messages := func(rule uuid.UUID) []alertcontract.Message {
		found, err := admin.QueryContext(t.Context(), `SELECT o.alert_id, o.payload FROM alert_outbox o JOIN alert_group g USING (alert_id)
			WHERE g.rule_id = $1 ORDER BY o.created_at`, rule)
		require.NoError(t, err)
		defer func() { require.NoError(t, found.Close()) }()
		var out []alertcontract.Message
		for found.Next() {
			var id, payload []byte
			require.NoError(t, found.Scan(&id, &payload))
			m, err := alertcontract.Decode(alertcontract.NewRecord(alertcontract.AlertID(id), payload))
			require.NoError(t, err)
			out = append(out, m)
		}
		require.NoError(t, found.Err())
		return out
	}

	var (
		compactReads, mostReads int
		slowest                 = map[bool]time.Duration{} // Theo Slice.Compact.
	)
	// turn chạy một lượt như scanner.turn: chọn lát, đọc, rồi ghi kết quả hoặc trả lỗi.
	turn := func(lot *ledger.Lot, horizon eventread.Horizon) {
		holds, seq, err := book.SyncHolds(t.Context(), func(context.Context) (eventread.Holds, error) {
			return eventread.NewHolds(noHolds(), time.Now())
		})
		require.NoError(t, err)
		planned, err := lot.Slice(horizon)
		require.NoError(t, err)
		programs := make([]pipe.Program, len(lot.Rules))
		for i, r := range lot.Rules {
			q, err := pipe.Parse(r.Query)
			require.NoError(t, err)
			programs[i], err = pipe.Compile(q, r.EntityFields, r.Window)
			require.NoError(t, err)
		}
		reads := 0
		slice, res, readErr := lot.Read(horizon, planned, func(part eventread.Slice) (eventread.Result, error) {
			view, err := eventread.Open(store.reader, holds, eventread.Scope{All: true}, time.Now())
			require.NoError(t, err)
			start := time.Now()
			defer func() { slowest[part.Compact] = max(slowest[part.Compact], time.Since(start)) }()
			reads++
			if part.Compact {
				compactReads++
			}
			return view.Scan(t.Context(), programs, part, 5000)
		})
		mostReads = max(mostReads, reads)
		if readErr != nil {
			require.ErrorIs(t, readErr, eventread.ErrTooHeavy)
			require.NoError(t, book.Fail(t.Context(), lot, slice, readErr))
			return
		}
		require.NoError(t, book.Commit(t.Context(), lot, seq, slice, res))
	}

	began := time.Now()
	for n := 1; n <= seconds/int(cycle/time.Second)+2; n++ { // Thêm hai chu kỳ sau khi cuộc dò dứt.
		safe := from.Add(time.Duration(n) * cycle)
		horizon := eventread.Horizon{Safe: safe, StoreNow: safe, ShortestRetention: 7 * 24 * time.Hour, LongestRetention: 90 * 24 * time.Hour}
		exec(`UPDATE scan_task SET next_run_at = clock_timestamp() - interval '1 second'`)
		for _, lane := range []ledger.Lane{ledger.Filters, ledger.Counts} {
			for claims := 0; ; claims++ {
				require.Less(t, claims, 20, "chu kỳ %d: một làn nhận việc mãi không hết", n)
				lot, err := book.Claim(t.Context(), lane)
				require.NoError(t, err)
				if lot == nil {
					break
				}
				// Lượt có thể nhận lại một luật đã tới mốc an toàn vì đã sang giờ tròn kế
				// tiếp: lát rỗng, không đọc kho, chỉ hẹn lại.
				turn(lot, horizon)
			}
		}

		// Không luật nào trễ: cuối chu kỳ cả ba đã đọc tới mốc an toàn, không luật nào lỗi.
		var behind string
		require.NoError(t, admin.QueryRowContext(t.Context(), `SELECT coalesce(string_agg(format('luật %s: mốc %s, %s lần lỗi %s, lát %s giây', rule_id, scan_from, failures, last_error, slice_seconds), '; '), '')
			FROM scan_task WHERE kind = 'live' AND (scan_from <> $1 OR failures <> 0)`, safe).Scan(&behind))
		require.Empty(t, behind, "chu kỳ %d, mốc an toàn %s", n, safe)
		if compactReads > 0 && n < seconds/int(cycle/time.Second) {
			// Đang bị dò dồn dập mà vẫn chờ chu kỳ, không chạy lại ngay: làn đếm còn chỗ cho luật khác.
			var waits bool
			require.NoError(t, admin.QueryRowContext(t.Context(), `SELECT mod(extract(epoch FROM next_run_at), 5) = 0
				FROM scan_task WHERE rule_id = $1 AND kind = 'live'`, flooded).Scan(&waits))
			require.True(t, waits, "chu kỳ %d", n)
		}
		switch safe.Sub(from) {
		case cycle: // SOC được báo ngay ở chu kỳ đầu.
			got := messages(flooded)
			require.Len(t, got, 1)
			require.Equal(t, int64(1000), got[0].Count)
			require.True(t, got[0].Partial, "từ 1.000 lần trở lên")
		case 105 * time.Second:
			require.Len(t, messages(quietFilter), 1, "sự kiện lúc 100 giây báo ngay ở chu kỳ của nó")
		case 305 * time.Second:
			got := messages(quietCount)
			require.Len(t, got, 1, "luật đếm cùng làn không bị trễ")
			require.Equal(t, int64(3), got[0].Count)
			require.False(t, got[0].Partial)
		case 455 * time.Second:
			require.Len(t, messages(quietFilter), 2)
		}
	}
	elapsed := time.Since(began)

	got := messages(flooded)
	last := got[len(got)-1]
	require.Equal(t, from.Add(seconds*time.Second-time.Millisecond), last.LastSeen.UTC(), "giờ cuối theo sát cuộc dò, kể cả khi đã chạm trần")
	require.True(t, last.Partial)
	var stored, groups int
	require.NoError(t, admin.QueryRowContext(t.Context(), `SELECT count(*) FROM rule_match WHERE rule_id = $1`, flooded).Scan(&stored))
	require.Equal(t, 1000, stored, "600.000 lần dò chỉ lưu tới trần của cảnh báo")
	require.NoError(t, admin.QueryRowContext(t.Context(), `SELECT count(*) FROM alert_group WHERE rule_id = $1 AND partial`, flooded).Scan(&groups))
	require.Equal(t, 1, groups)

	require.Positive(t, compactReads, "kho phải từng không đọc nổi lát đầy đủ")
	require.LessOrEqual(t, mostReads, 2, "mỗi lần giữ việc đọc tối đa hai câu (mục 6.1)")
	var gaps int
	var gapFrom, gapTo time.Time
	require.NoError(t, admin.QueryRowContext(t.Context(), `SELECT count(*), min(scan_from), max(scan_to) FROM scan_task WHERE kind = 'gap'`).Scan(&gaps, &gapFrom, &gapTo))
	require.Equal(t, 1, gaps, "một khoảng trống cho cả cuộc dò, và chỉ của luật bị dò")
	var reason, state string
	var owner uuid.UUID
	require.NoError(t, admin.QueryRowContext(t.Context(), `SELECT rule_id, reason, state FROM scan_task WHERE kind = 'gap'`).Scan(&owner, &reason, &state))
	require.Equal(t, flooded, owner)
	require.Equal(t, "overflow", reason)
	require.Equal(t, "waiting", state)
	require.True(t, gapFrom.After(from), "đoạn đầu còn đọc đủ được")
	require.Equal(t, from.Add(seconds*time.Second), gapTo.UTC(), "khoảng trống kéo tới hết cuộc dò")

	store.queryAsAdmin(t, `SYSTEM FLUSH LOGS`)
	memory := store.queryAsAdmin(t, `SELECT type, (query LIKE '%LIMIT 5 BY%' OR query LIKE '%reported AS%') AS compact, count(), formatReadableSize(max(memory_usage)), max(query_duration_ms)
		FROM system.query_log WHERE user = 'edr_detection' AND type != 'QueryStart' GROUP BY type, compact ORDER BY type, compact FORMAT TSV`)
	t.Logf("cả %d chu kỳ: %v; khoảng trống từ giây %v; %d lần đọc gọn; lâu nhất: đọc thường %v, đọc gọn %v\nquery_log (loại, đọc gọn, số câu, bộ nhớ lớn nhất, ms lâu nhất):\n%s",
		seconds/int(cycle/time.Second)+2, elapsed.Round(time.Second), gapFrom.Sub(from), compactReads, slowest[false], slowest[true], memory)
}
