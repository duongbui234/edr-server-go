package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/eventstorecontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
)

// Tài khoản edr_detection chỉ đọc được bảng lịch sử và mốc đọc an toàn (06.16
// mục 4.3). Mọi đường còn lại bị kho từ chối: bảng khác, tiến trình của tài
// khoản khác, ghi, đổi giới hạn tài nguyên và gọi ra ngoài mạng.
func TestDetectionAccountReadsOnlyEventsAndHorizon(t *testing.T) {
	t.Parallel()
	store := startEventStore(t, eventStoreOptions{})
	row := testStoreRow(uuid.NewString(), uuid.NewString(), 1, 1, time.Now().UTC())
	store.insertAsSink(t, row)

	out, err := store.queryAsDetection(t.Context(), "SELECT event_id FROM edr.events")
	require.NoError(t, err)
	require.Equal(t, row.EventID, strings.TrimSpace(out))
	horizon := store.horizon(t)
	require.Zero(t, horizon.Running, "không có INSERT nào đang chạy")
	require.Equal(t, horizon.StoreNow, horizon.Horizon, "kho rảnh thì mốc là giờ hiện tại của kho")
	// Thời hạn mặc định chép từ Q16/Q27/Q51: TELEMETRY 7 ngày, ALERT 90 ngày.
	require.Equal(t, int64(7*24*3600), horizon.ShortestRetention)
	require.Equal(t, int64(90*24*3600), horizon.LongestRetention)
	// Detection engine đọc cùng mốc đó qua thư viện dùng chung.
	endpoint, err := url.Parse(store.httpURL)
	require.NoError(t, err)
	got, err := eventread.NewStore(*endpoint, eventstorecontract.DetectionUser, store.detectionPassword, http.DefaultClient, 5*time.Second).Horizon(t.Context())
	require.NoError(t, err)
	require.False(t, got.Safe.Before(horizon.Horizon), "mốc đọc sau không được lùi")
	require.Equal(t, got.StoreNow, got.Safe)
	require.WithinDuration(t, horizon.StoreNow, got.StoreNow, time.Minute)
	require.Equal(t, 7*24*time.Hour, got.ShortestRetention)
	require.Equal(t, 90*24*time.Hour, got.LongestRetention)

	// Kho chỉ tạo system.query_log ở lần xả nhật ký đầu tiên; chưa có bảng thì
	// ca "nhật ký truy vấn" lỗi vì thiếu bảng, không phải vì thiếu quyền.
	store.queryAsAdmin(t, "SYSTEM FLUSH LOGS")
	for _, tt := range []struct {
		name string
		sql  string // Câu mà edr_detection gửi.
		code string // Tên lỗi ClickHouse phải trả; lỗi khác là test đang sai chỗ.
	}{
		{"bảng đầu vào", "SELECT count() FROM edr.events_raw", "ACCESS_DENIED"},
		{"thời hạn lưu", "SELECT * FROM edr.event_retention", "ACCESS_DENIED"},
		{"lịch sử migration", "SELECT * FROM edr.schema_migrations", "ACCESS_DENIED"},
		{"tiến trình của tài khoản khác", "SELECT query_kind, elapsed, user FROM system.processes", "ACCESS_DENIED"},
		{"nhật ký truy vấn", "SELECT query FROM system.query_log", "ACCESS_DENIED"},
		{"ghi bảng đầu vào", "INSERT INTO edr.events_raw (record_seq) VALUES (1)", "ACCESS_DENIED|READONLY"},
		{"ghi bảng lịch sử", "INSERT INTO edr.events (record_seq) VALUES (1)", "ACCESS_DENIED|READONLY"},
		{"xoá bảng", "DROP TABLE edr.events", "ACCESS_DENIED|READONLY"},
		{"nới trần bộ nhớ", "SELECT 1 SETTINGS max_memory_usage = 0", "READONLY"},
		{"nới hạn thời gian", "SELECT 1 SETTINGS max_execution_time = 0", "READONLY"},
		{"gọi ra ngoài", "SELECT * FROM url('http://127.0.0.1:8123/ping', 'RawBLOB', 'v String')", "ACCESS_DENIED|READONLY"},
		{"đọc tệp của máy chủ", "SELECT * FROM file('/etc/passwd', 'RawBLOB', 'v String')", "ACCESS_DENIED|READONLY"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := store.queryAsDetection(t.Context(), tt.sql)
			require.Error(t, err)
			require.Regexp(t, tt.code, err.Error())
			require.NotContains(t, err.Error(), store.detectionPassword)
		})
	}

	// Quyền trên system.processes mà migration này thêm cho edr_migration chỉ
	// gồm ba cột của view. Cột query chứa nội dung câu của tài khoản khác.
	_, err = store.query(t.Context(), eventstorecontract.MigrationUser, store.migrationPassword,
		"SELECT query FROM system.processes")
	require.ErrorContains(t, err, "ACCESS_DENIED")
}

// INSERT chạy chậm giữ mốc đọc an toàn ở giờ nó bắt đầu (06.16 mục 4.1). Dòng
// của nó mang giờ ghi kho sớm hơn lúc hiện ra tới vài giây; luật lấy giờ hiện
// tại làm mốc sẽ đi qua dòng đó trong lúc nó chưa đọc được.
func TestHorizonWaitsForSlowestRunningInsert(t *testing.T) {
	t.Parallel()
	store := startEventStore(t, eventStoreOptions{})
	slowDownStoreWrites(t, store)

	// 25 dòng mất ít nhất 2,5 giây; lô nhanh một dòng mất 0,1 giây.
	slowAgent, fastAgent := uuid.NewString(), uuid.NewString()
	done := make(chan error, 1)
	go func() { done <- store.insertBatch(t.Context(), slowAgent, 25) }()
	var started eventHorizon
	require.Eventually(t, func() bool {
		started = store.horizon(t)
		return started.Running == 1
	}, 10*time.Second, 10*time.Millisecond, "kho phải thấy INSERT đang chạy")
	require.NoError(t, store.insertBatch(t.Context(), fastAgent, 1))
	var held eventHorizon
	require.Eventually(t, func() bool {
		held = store.horizon(t)
		return held.StoreNow.Sub(started.StoreNow) >= 1500*time.Millisecond
	}, 10*time.Second, 20*time.Millisecond)

	require.Equal(t, int64(1), held.Running, "chỉ còn INSERT chậm")
	require.WithinDuration(t, started.Horizon, held.Horizon, 200*time.Millisecond, "mốc đứng yên trong lúc INSERT chậm còn chạy")
	require.Len(t, store.storedRows(t, fastAgent), 1, "lô nhanh đã đọc được")
	require.Empty(t, store.storedRows(t, slowAgent), "dòng của INSERT chậm chưa đọc được")

	require.NoError(t, <-done)
	after := store.horizon(t)
	require.Zero(t, after.Running)
	require.Equal(t, after.StoreNow, after.Horizon, "hết INSERT thì mốc chạy tiếp")
	rows := store.storedRows(t, slowAgent)
	require.Len(t, rows, 25)
	for _, row := range rows {
		ingest := row.ingestTime(t)
		require.Less(t, ingest, held.StoreNow.Add(-time.Second),
			"dòng phải mang giờ ghi kho cũ hơn lúc nó hiện ra, nếu không test không dựng được ca bỏ sót")
		require.False(t, ingest.Before(held.Horizon), "dòng ghi kho lúc %s hiện ra dưới mốc %s", row.IngestTime, held.Horizon)
		require.True(t, ingest.Before(after.Horizon), "INSERT xong thì mốc mới bao gồm dòng của nó")
	}
}

// Cam kết C2 của 06.16: dòng nào có giờ ghi kho nhỏ hơn mốc đã công bố thì đã
// đọc được lúc đó. Nhiều INSERT dài ngắn khác nhau chạy chồng lên nhau trong
// khi bên đọc liên tục lấy mốc rồi đếm dòng dưới mốc. Đếm lại sau khi mọi
// INSERT xong phải ra đúng số cũ ở từng mốc: thêm một dòng nghĩa là một luật
// đã dời mốc qua dòng đó và bỏ sót nó.
func TestRowsNeverAppearBelowPublishedHorizon(t *testing.T) {
	t.Parallel()
	store := startEventStore(t, eventStoreOptions{})
	slowDownStoreWrites(t, store)

	const writers, inserts = 6, 10 // Tối đa 6 INSERT cùng chạy.
	total := 0
	var writing sync.WaitGroup
	for writer := range writers {
		// Hạt giống cố định theo writer để lần chạy sau có cùng độ dài INSERT:
		// 1 tới 6 dòng, tức 0,1 tới 0,6 giây.
		random := rand.New(rand.NewPCG(uint64(writer), 16)) // #nosec G404 -- độ dài INSERT trong test, không phải bí mật.
		sizes := make([]int, inserts)
		for i := range sizes {
			sizes[i] = 1 + random.IntN(6)
			total += sizes[i]
		}
		writing.Go(func() {
			for _, size := range sizes {
				if err := store.insertBatch(t.Context(), uuid.NewString(), size); err != nil {
					t.Errorf("INSERT của writer %d: %v", writer, err)
					return
				}
			}
		})
	}
	done := make(chan struct{})
	go func() { writing.Wait(); close(done) }()

	type published struct {
		horizon time.Time // Mốc kho trả.
		rows    string    // Số dòng dưới mốc, đếm ngay sau khi nhận mốc.
	}
	count := func(horizon time.Time) string {
		return strings.TrimSpace(store.queryAsAdmin(t, fmt.Sprintf(
			"SELECT count() FROM edr.events WHERE ingest_time < toDateTime64('%s', 3, 'UTC')", formatStoreTime(horizon))))
	}
	var seen []published
	overlapped := 0 // Số lần mốc gặp từ hai INSERT trở lên; ít quá thì test không thử được gì.
	for running := true; running; {
		select {
		case <-done:
			running = false
		default:
		}
		state := store.horizon(t)
		if state.Running > 1 {
			overlapped++
		}
		seen = append(seen, published{horizon: state.Horizon, rows: count(state.Horizon)})
	}
	require.Equal(t, fmt.Sprint(total), strings.TrimSpace(store.queryAsAdmin(t, "SELECT count() FROM edr.events")))
	require.Greater(t, overlapped, 20, "phải có nhiều lần mốc gặp các INSERT chạy chồng nhau")
	for _, p := range seen {
		require.Equal(t, p.rows, count(p.horizon), "có dòng hiện ra dưới mốc %s sau khi mốc đã công bố", p.horizon)
	}
}

// Migration 00002 trên kho đã có dữ liệu: chỉ mục dựng cả cho dòng ghi trước
// đó, chạy lại sau khi dừng giữa chừng thì làm nốt, và một lát quét chỉ mở
// phần kho vừa ghi thay vì cả thời hạn lưu.
func TestDetectionIndexCoversRowsWrittenBeforeMigration(t *testing.T) {
	t.Parallel()
	store := startEventStore(t, eventStoreOptions{})
	// Đưa kho về lúc 00002 mới chạy được một phần: view đã có, chỉ mục và dòng
	// phiên bản thì chưa.
	store.queryAsAdmin(t, "ALTER TABLE edr.events DROP INDEX ix_ingest SETTINGS mutations_sync = 1")
	store.queryAsAdmin(t, "DELETE FROM edr.schema_migrations WHERE version = 2")
	// 200.000 dòng của một nhóm, giờ phát sinh và giờ ghi kho cùng trải đều 6
	// ngày, tức khoảng 25 khối 8.192 dòng. received_at là lúc này để mọi dòng ở
	// một phân vùng.
	store.queryAsAdmin(t, `INSERT INTO edr.events
		(event_id, agent_id, group_id, queue_epoch, record_seq, stream, time, received_at, ingest_time, expires_at)
		SELECT lower(hex(SHA256(toString(number)))), toUUID('00000000-0000-0000-0000-000000000001'),
			toUUID('00000000-0000-0000-0000-000000000002'), repeat('0', 32), number, 'TELEMETRY',
			now64(3, 'UTC') - INTERVAL 6 DAY + toIntervalMillisecond(number * 2592) AS at, now64(3, 'UTC'), at,
			now64(3, 'UTC') + INTERVAL 7 DAY
		FROM numbers(200000)`)
	store.queryAsAdmin(t, "OPTIMIZE TABLE edr.events FINAL")

	output, err := store.migrate(t.Context(), nil)
	require.NoError(t, err, output)
	require.Contains(t, output, "00002_phat_hien.sql", "phiên bản 2 chạy lại")
	require.Eventually(t, func() bool {
		return strings.TrimSpace(store.queryAsAdmin(t,
			"SELECT count() FROM system.mutations WHERE database = 'edr' AND table = 'events' AND NOT is_done")) == "0"
	}, 30*time.Second, 100*time.Millisecond, "MATERIALIZE INDEX chạy nền phải xong")

	// EXPLAIN dạng JSON liệt kê từng chỉ mục cùng số khối trước và sau khi lọc.
	plan := store.queryAsAdmin(t, `EXPLAIN indexes = 1, json = 1 SELECT count() FROM edr.events
		WHERE ingest_time >= now64(3, 'UTC') - INTERVAL 1 HOUR AND ingest_time < now64(3, 'UTC') FORMAT TSVRaw`)
	var tree any
	require.NoError(t, json.Unmarshal([]byte(plan), &tree), plan)
	index := findPlanIndex(tree, "ix_ingest")
	require.NotNil(t, index, "lát quét phải dùng ix_ingest: %s", plan)
	require.GreaterOrEqual(t, index["Initial Granules"], float64(20))
	require.LessOrEqual(t, index["Selected Granules"], float64(2), "một giờ cuối chỉ nằm trong một hai khối")
}

// findPlanIndex tìm trong cây EXPLAIN đã giải mã mục chỉ mục tên name.
//
// Trả mục đó (có "Initial Granules" và "Selected Granules"), hoặc nil khi kế
// hoạch không dùng chỉ mục.
func findPlanIndex(node any, name string) map[string]any {
	switch node := node.(type) {
	case []any:
		for _, child := range node {
			if found := findPlanIndex(child, name); found != nil {
				return found
			}
		}
	case map[string]any:
		if node["Name"] == name {
			return node
		}
		for _, child := range node {
			if found := findPlanIndex(child, name); found != nil {
				return found
			}
		}
	}
	return nil
}

// eventHorizon là một dòng của view ingest_horizon (06.16 mục 4.1).
type eventHorizon struct {
	StoreNow          time.Time // Giờ của kho.
	Horizon           time.Time // Mốc đọc an toàn.
	Running           int64     // Số INSERT của Event sink đang chạy.
	ShortestRetention int64     // Thời hạn lưu ngắn nhất, giây.
	LongestRetention  int64     // Thời hạn lưu dài nhất, giây.
}

// queryAsDetection gửi sql bằng tài khoản edr_detection. Trả thân phản hồi;
// lỗi như eventStore.query.
func (s *eventStore) queryAsDetection(ctx context.Context, sql string) (string, error) {
	return s.query(ctx, eventstorecontract.DetectionUser, s.detectionPassword, sql)
}

// horizon đọc view ingest_horizon bằng tài khoản edr_detection, đúng cách
// Detection engine đọc; test dừng khi kho từ chối hoặc trả sai dạng.
func (s *eventStore) horizon(t *testing.T) eventHorizon {
	t.Helper()
	out, err := s.queryAsDetection(t.Context(), "SELECT store_now, horizon, running_inserts, shortest_retention, longest_retention FROM "+
		eventstorecontract.Database+"."+eventstorecontract.HorizonView+" FORMAT TSV")
	require.NoError(t, err)
	fields := strings.Split(strings.TrimSpace(out), "\t")
	require.Len(t, fields, 5, out)
	number := func(field string) int64 {
		value, err := strconv.ParseInt(field, 10, 64)
		require.NoError(t, err, out)
		return value
	}
	return eventHorizon{
		StoreNow: parseStoreTime(t, fields[0]), Horizon: parseStoreTime(t, fields[1]), Running: number(fields[2]),
		ShortestRetention: number(fields[3]), LongestRetention: number(fields[4]),
	}
}

// slowDownStoreWrites làm view ghi chính chậm thêm 0,1 giây cho mỗi dòng của
// một INSERT, giống lúc kho quá tải. Giờ ghi kho (now64) đặt khi view bắt đầu
// xử lý, phần chậm nằm sau đó, nên dòng hiện ra muộn hơn giờ ghi kho của nó.
// Làm chậm việc gửi thân yêu cầu không dựng được ca này: kho chỉ đặt giờ ghi
// sau khi nhận hết thân.
//
// ClickHouse không cho ngủ quá 3 giây mỗi khối, nên một INSERT tối đa 29 dòng.
func slowDownStoreWrites(t *testing.T, store *eventStore) {
	t.Helper()
	view := eventstorecontract.Database + "." + eventstorecontract.View
	query := strings.TrimSpace(store.queryAsAdmin(t, "SELECT as_select FROM system.tables WHERE database = '"+
		eventstorecontract.Database+"' AND name = '"+eventstorecontract.View+"' FORMAT TSVRaw"))
	require.Contains(t, query, "ingest_time")
	store.queryAsAdmin(t, "ALTER TABLE "+view+" MODIFY QUERY SELECT * FROM ("+query+") WHERE sleepEachRow(0.1) = 0")
}

// insertBatch INSERT size dòng của agent vào events_raw trong một câu, bằng
// tài khoản Event sink. Trả lỗi thay vì dừng test, vì test gọi cả từ goroutine
// khác, nơi require không dừng được test.
func (s *eventStore) insertBatch(ctx context.Context, agent string, size int) error {
	group, now := uuid.NewString(), time.Now().UTC()
	body := "INSERT INTO " + eventstorecontract.Database + "." + eventstorecontract.InputTable + " FORMAT JSONEachRow\n"
	for seq := range size {
		line, err := json.Marshal(testStoreRow(agent, group, 1, int64(seq+1), now))
		if err != nil {
			return err
		}
		body += string(line) + "\n"
	}
	_, err := s.query(ctx, eventstorecontract.EventSinkUser, s.sinkPassword, body)
	return err
}
