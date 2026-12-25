package integration

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	agents "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// TestEventSearchReadContract thử API nội bộ với ClickHouse thật, hai bản sao
// khác nhóm cùng INSERT, TTL sát cận, snapshot chặn và cursor trùng giờ.
func TestEventSearchReadContract(t *testing.T) {
	store := startEventStore(t, eventStoreOptions{})
	now := time.Now().UTC().Truncate(time.Millisecond) // Cùng ngày với TTL vật lý của kho test.
	agent, originalGroup, otherGroup := uuid.NewString(), uuid.NewString(), uuid.NewString()
	receipt := now.Add(-time.Hour)
	first := testStoreRow(agent, originalGroup, 1, 44, receipt)
	first.Hostname = "KT-05"
	first.Raw = `{"class_uid":3002,"user":{"name":"test-account"},"payload":"synthetic-envelope","edr":{"group_id":"internal","windows_event_id":4625}}`
	laterCopy := first
	laterCopy.GroupID, laterCopy.Hostname = otherGroup, "Tên sau"
	laterCopy.ReceivedAt = formatStoreTime(receipt.Add(time.Minute))
	next := testStoreRow(agent, otherGroup, 1, 45, receipt)
	next.Time = first.Time
	older := testStoreRow(agent, otherGroup, 1, 46, receipt)
	older.Time = formatStoreTime(now.Add(-48 * time.Hour))
	store.insertAsSink(t, laterCopy, next, first, older)

	srv, err := eventsearch.NewServer(store.httpURL, store.searchPassword, func() time.Time { return now }, 5*time.Second, nil, nil)
	require.NoError(t, err)
	req := &es.ReadEventsRequest{
		Actor: &am.AdminActor{UserId: uuid.NewString(), Role: "read_only", Ip: "127.0.0.1", GroupIds: []string{otherGroup}},
		Holds: &am.GetUplinkHoldsResponse{Complete: true},
	}
	get := func() *es.ReadEventsResponse {
		t.Helper()
		out, err := srv.ReadEvents(t.Context(), req)
		require.NoError(t, err)
		return out
	}
	filter := &es.EventFilters{TimeBasis: "received",
		From: timestamppb.New(receipt.Add(time.Minute)), To: timestamppb.New(now)}
	req.Query = &es.ReadEventsRequest_Filters{Filters: filter}
	require.Empty(t, get().GetItems(), "bản ghi thắng vẫn phải khớp khoảng nhận đã chọn")
	req.Query = &es.ReadEventsRequest_EventId{EventId: first.EventID}
	missing, err := srv.ReadEvents(t.Context(), req)
	require.Equal(t, codes.NotFound, status.Code(err))
	require.Nil(t, missing)

	req.Actor.GroupIds = []string{originalGroup}
	for range 3 {
		item := get().GetItems()[0]
		require.Equal(t, "KT-05", item.GetHostname())
		require.Equal(t, receipt, item.GetReceivedAt().AsTime())
		require.JSONEq(t, `{"class_uid":3002,"user":{"name":"test-account"},"edr":{"windows_event_id":4625}}`, string(item.GetOcsfJson()))
	}

	// Bản ghi lại có received_at giống hệt nhưng ingest_time muộn hơn.
	// Giá trị giờ ghi do test đặt trực tiếp để không phụ thuộc lịch máy.
	beforeReplay := get().GetItems()[0]
	store.queryAsAdmin(t, fmt.Sprintf(`INSERT INTO edr.events
		SELECT * REPLACE ('Tên sau khi phát lại' AS hostname, ingest_time + INTERVAL 1 SECOND AS ingest_time)
		FROM edr.events WHERE event_id = '%s' AND group_id = '%s'`, first.EventID, originalGroup))
	require.Equal(t, beforeReplay.GetIngestTime().AsTime(), get().GetItems()[0].GetIngestTime().AsTime())
	require.Equal(t, "KT-05", get().GetItems()[0].GetHostname())
	require.Equal(t, receipt.Add(-time.Minute), get().GetItems()[0].GetTime().AsTime())

	// Chặn cả hai bản sao của 44 theo khoá nguồn; 45 cùng Agent vẫn đọc được.
	badEpoch := make([]byte, 16)
	req.Holds.Holds = []*am.UplinkHold{{
		AgentId: agent, Stream: uplink.Stream_STREAM_TELEMETRY, FirstSeq: 44, LastSeq: 44, QueueEpoch: badEpoch,
	}}
	require.NotEmpty(t, get().GetItems(), "epoch khác không chặn bản ghi")
	epoch, err := hex.DecodeString(first.QueueEpoch)
	require.NoError(t, err)
	req.Holds.Holds[0].QueueEpoch = epoch
	held, heldErr := srv.ReadEvents(t.Context(), req)
	require.Equal(t, codes.NotFound, status.Code(heldErr))
	require.Nil(t, held)
	req.Holds.Holds[0].QueueEpoch = nil // NULL ở PostgreSQL có nghĩa mọi epoch.
	req.Query = &es.ReadEventsRequest_Filters{Filters: &es.EventFilters{AgentId: agent}}
	req.Actor.GroupIds = []string{originalGroup, otherGroup}
	require.Len(t, get().GetItems(), 1)
	require.Equal(t, next.EventID, get().GetItems()[0].GetEventId())

	// Trang mặc định bỏ giờ phát sinh cũ; sắp nhất quán theo ID khi trùng giờ.
	// Tập lớn vẫn được truyền và áp đủ. Khoảng thực sự chặn nằm ở cuối ảnh.
	unrelated := &am.UplinkHold{
		// Đủ độ dài tối đa của mỗi tuple để kiểm giới hạn multipart.
		AgentId: uuid.NewString(), Stream: uplink.Stream_STREAM_TELEMETRY, QueueEpoch: make([]byte, 16),
		FirstSeq: 9223372036854775807, LastSeq: 9223372036854775807,
	}
	groupHold := req.Holds.Holds[0]
	req.Holds.Holds = slices.Repeat([]*am.UplinkHold{unrelated}, agents.MaxUplinkHolds-1)
	req.Holds.Holds = append(req.Holds.Holds, groupHold)
	require.Len(t, get().GetItems(), 1)
	req.Holds.Holds = append(req.Holds.Holds, unrelated)
	out, err := srv.ReadEvents(t.Context(), req)
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Nil(t, out)
	req.Holds.Holds = nil
	filter = &es.EventFilters{Limit: 1, ClassUid: 3002}
	req.Query = &es.ReadEventsRequest_Filters{Filters: filter}
	page := get()
	require.Equal(t, max(first.EventID, next.EventID), page.GetItems()[0].GetEventId())
	require.NotEmpty(t, page.GetNextCursor())
	require.Empty(t, page.GetItems()[0].GetOcsfJson())
	filter.Cursor = page.GetNextCursor()
	page = get()
	require.Equal(t, min(first.EventID, next.EventID), page.GetItems()[0].GetEventId())
	require.Empty(t, page.GetNextCursor())
	filter.Cursor = ""
	filter.Limit = 201
	_, err = srv.ReadEvents(t.Context(), req)
	require.Equal(t, "EVENT_PAGE_LIMIT", rpcerr.Reason(err))
	filter.Limit = 1
	filter.From = timestamppb.New(now.Add(-31 * 24 * time.Hour))
	_, err = srv.ReadEvents(t.Context(), req)
	require.Equal(t, "EVENT_TIME_RANGE_LIMIT", rpcerr.Reason(err))
	filter.From = nil
	filter.TimeBasis = "received"
	require.NotEmpty(t, get().GetNextCursor(), "giờ nhận mới đưa cả phát sinh cũ vào tập")

	req.Query = &es.ReadEventsRequest_LastIngestAgentId{LastIngestAgentId: agent}
	require.NotNil(t, get().GetLastIngestAt())
	now = receipt.Add(7*24*time.Hour - 5*time.Second - time.Millisecond)
	req.Actor.GroupIds = []string{originalGroup}
	require.NotNil(t, get().GetLastIngestAt(), "còn đúng một mili giây trước ngưỡng ẩn")
	now = now.Add(time.Millisecond)
	require.Nil(t, get().GetLastIngestAt(), "ẩn tại ngưỡng expires_at - skew")
	req.Query = &es.ReadEventsRequest_EventId{EventId: first.EventID}
	_, expiredErr := srv.ReadEvents(t.Context(), req)
	require.Equal(t, heldErr.Error(), expiredErr.Error(), "ID chặn và hết hạn có cùng lỗi")
	req.Holds.Complete = false
	_, err = srv.ReadEvents(t.Context(), req)
	require.Equal(t, codes.Unavailable, status.Code(err))

	for _, sql := range []string{"SELECT * FROM edr.events_raw", "INSERT INTO edr.events_raw SELECT * FROM edr.events_raw"} {
		_, err := store.query(t.Context(), "edr_event_search", store.searchPassword, sql)
		require.Error(t, err)
		require.False(t, strings.Contains(err.Error(), store.searchPassword))
	}
}

// TestEventSearchReadsReplayAcrossUTCMidnight kiểm bản ghi lại qua nửa đêm
// UTC (spec Phase 2: "phát lại qua nửa đêm UTC"; 06.4 mục 6 "Retry toàn lô …
// sau mốc nửa đêm UTC: nhóm và ngày received_at giữ nguyên"; phát hiện a5 của
// review trục Spec phần 4). Gateway nhận số 44 lúc D 23:59:59.900 UTC; bản
// đầu ghi kho lúc D 23:59:59.950, bản ghi lại sau khi Event sink khởi động lại
// lúc D+1 00:00:05. Hai bản cùng received_at nên cùng phân vùng ngày D (kho
// phân vùng theo toDate(received_at)), cùng hạn lưu tính từ received_at, và
// Event Search trả một ID với giờ ghi kho của bản đầu. D là hôm qua theo giờ
// máy để giờ ghi kho của bản ghi lại không ở tương lai.
func TestEventSearchReadsReplayAcrossUTCMidnight(t *testing.T) {
	t.Parallel()
	store := startEventStore(t, eventStoreOptions{})
	now := time.Now().UTC().Truncate(time.Millisecond)
	// midnight: 00:00 UTC của hôm nay, tức nửa đêm giữa D (hôm qua) và D+1.
	midnight := now.Truncate(24 * time.Hour)
	receipt := midnight.Add(-100 * time.Millisecond) // D 23:59:59.900
	agent, group := uuid.NewString(), uuid.NewString()
	row := testStoreRow(agent, group, 1, 44, receipt)
	store.insertAsSink(t, row)
	// Đặt thẳng giờ ghi kho của hai bản (giống ca phát lại ở test trên) để
	// không phụ thuộc giờ chạy test: bản đầu trước nửa đêm, bản ghi lại sau.
	first := midnight.Add(-50 * time.Millisecond)
	replay := midnight.Add(5 * time.Second)
	store.queryAsAdmin(t, fmt.Sprintf(`INSERT INTO edr.events
		SELECT * REPLACE (toDateTime64('%s', 3, 'UTC') AS ingest_time)
		FROM edr.events WHERE event_id = '%s'`, formatStoreTime(replay), row.EventID))
	store.queryAsAdmin(t, fmt.Sprintf(`ALTER TABLE edr.events
		UPDATE ingest_time = toDateTime64('%s', 3, 'UTC')
		WHERE event_id = '%s' AND ingest_time != toDateTime64('%s', 3, 'UTC')
		SETTINGS mutations_sync = 1`, formatStoreTime(first), row.EventID, formatStoreTime(replay)))

	stored := store.storedRows(t, agent)
	require.Len(t, stored, 2, "hai bản sao vật lý của 44")
	for _, replica := range stored {
		require.Equal(t, receipt, replica.receivedAt(t), "bản ghi lại giữ received_at của lần nhận đầu")
		require.Equal(t, receipt.Add(7*24*time.Hour), replica.expiresAt(t), "hạn lưu tính từ received_at, không từ giờ ghi kho")
	}
	require.ElementsMatch(t, []time.Time{first, replay}, []time.Time{stored[0].ingestTime(t), stored[1].ingestTime(t)},
		"một bản ghi kho trước nửa đêm, một bản sau")
	require.Equal(t, receipt.Format("20060102"), strings.TrimSpace(store.queryAsAdmin(t, fmt.Sprintf(
		"SELECT DISTINCT _partition_id FROM edr.events WHERE event_id = '%s'", row.EventID))),
		"cả hai bản ở phân vùng ngày D của received_at")

	srv, err := eventsearch.NewServer(store.httpURL, store.searchPassword, func() time.Time { return now }, 5*time.Second, nil, nil)
	require.NoError(t, err)
	req := &es.ReadEventsRequest{
		Actor: &am.AdminActor{UserId: uuid.NewString(), Role: "read_only", Ip: "127.0.0.1", GroupIds: []string{group}},
		Holds: &am.GetUplinkHoldsResponse{Complete: true},
		// Khoảng giờ nhận bao quanh nửa đêm, không phụ thuộc giờ phát sinh.
		Query: &es.ReadEventsRequest_Filters{Filters: &es.EventFilters{
			AgentId: agent, TimeBasis: "received",
			From: timestamppb.New(receipt.Add(-time.Hour)), To: timestamppb.New(now),
		}},
	}
	out, err := srv.ReadEvents(t.Context(), req)
	require.NoError(t, err)
	require.Len(t, out.GetItems(), 1, "hai bản sao qua nửa đêm vẫn là một ID")
	item := out.GetItems()[0]
	require.Equal(t, row.EventID, item.GetEventId())
	require.Equal(t, receipt, item.GetReceivedAt().AsTime())
	require.Equal(t, first, item.GetIngestTime().AsTime(), "giờ ghi kho của bản đầu")
}

// TestEventSearchReadsBusyStoreWithinMemoryLimit kiểm trang danh sách và lần
// ghi kho cuối khi khoảng đọc có nhiều sự kiện hơn mức một truy vấn giữ nổi.
// Trước đây Event Search chọn lần ghi đầu cho mọi sự kiện trong khoảng rồi mới
// lấy trang, nên từ khoảng 180.000 sự kiện là vượt trần 256 MiB của tài khoản
// edr_event_search và người dùng nhận UNAVAILABLE.
//
// Kho có 300.000 sự kiện, cứ ba sự kiện chung một giờ. 3.000 sự kiện cũ được
// nhận lại lần nữa, với giờ nhận xen giữa các sự kiện mới nhất. Bản nhận lại
// không phải lần ghi đầu nên không được hiện ở giờ đó, nhưng chúng chiếm phần
// lớn các dòng đọc trước. Event Search phải đọc tiếp cho đủ trang, không trả
// trang ngắn như thể đã hết sự kiện.
func TestEventSearchReadsBusyStoreWithinMemoryLimit(t *testing.T) {
	t.Parallel()
	store := startEventStore(t, eventStoreOptions{})
	now := time.Now().UTC().Truncate(time.Millisecond)
	newest := now.Add(-time.Hour) // Giờ của ba sự kiện mới nhất; sự kiện thứ i lùi 30 ms mỗi ba sự kiện.
	agent, group := uuid.NewString(), uuid.NewString()
	insert := func(first, count int, hostname, receivedAt, ingestTime string) {
		store.queryAsAdmin(t, fmt.Sprintf(`INSERT INTO edr.events (event_id, agent_id, group_id, hostname, queue_epoch,
				record_seq, stream, time, received_at, class_uid, activity_id, status_id, severity_id, ocsf_version, raw,
				ingest_time, ingest_attempt_id, expires_at)
			WITH toDateTime64('%s', 3, 'UTC') AS newest, number + %d AS i,
				newest - toIntervalMillisecond(30 * intDiv(i, 3)) AS event_time
			SELECT lower(hex(SHA256(toString(i)))), '%s', '%s', '%s', repeat('0', 32), i + 1, 'TELEMETRY', event_time,
				%s AS received, 3002, 1, 2, 1, '1.4.0', '{}', %s, generateUUIDv4(), received + INTERVAL 7 DAY
			FROM numbers(%d)`, formatStoreTime(newest), first, agent, group, hostname, receivedAt, ingestTime, count))
	}
	insert(0, 300_000, "KT-05", "event_time", "event_time + INTERVAL 2 SECOND")
	// Giờ nhận lại nằm trong khoảng 100–599 ms trước newest, lẫn với sự kiện 12–59.
	insert(200_000, 3_000, "bản nhận lại", "newest - toIntervalMillisecond(100 + number % 500)", "newest + INTERVAL 30 MINUTE")

	// Thứ tự mong đợi: giờ giảm dần, cùng giờ thì ID giảm dần.
	want := make([]string, 0, 150)
	for i := 0; i < 150; i += 3 {
		var sameTime []string
		for j := i; j < i+3; j++ {
			sum := sha256.Sum256([]byte(strconv.Itoa(j)))
			sameTime = append(sameTime, hex.EncodeToString(sum[:]))
		}
		slices.Sort(sameTime)
		slices.Reverse(sameTime)
		want = append(want, sameTime...)
	}

	srv, err := eventsearch.NewServer(store.httpURL, store.searchPassword, func() time.Time { return now }, 5*time.Second, nil, nil)
	require.NoError(t, err)
	request := func() *es.ReadEventsRequest {
		return &es.ReadEventsRequest{
			Actor: &am.AdminActor{UserId: uuid.NewString(), Role: "read_only", Ip: "127.0.0.1", GroupIds: []string{group}},
			Holds: &am.GetUplinkHoldsResponse{Complete: true},
		}
	}
	for _, basis := range []string{"event", "received"} {
		t.Run("danh sách theo giờ "+basis, func(t *testing.T) {
			filter := &es.EventFilters{TimeBasis: basis, Limit: 50} // Không lọc Agent, khoảng 24 giờ như mặc định của Console.
			req := request()
			req.Query = &es.ReadEventsRequest_Filters{Filters: filter}
			var got []string
			for range 3 {
				page, err := srv.ReadEvents(t.Context(), req)
				require.NoError(t, err)
				require.Len(t, page.GetItems(), 50)
				require.NotEmpty(t, page.GetNextCursor())
				for _, item := range page.GetItems() {
					require.Equal(t, "KT-05", item.GetHostname(), "lần ghi đầu, không phải bản nhận lại")
					got = append(got, item.GetEventId())
				}
				filter.Cursor = page.GetNextCursor()
			}
			require.Equal(t, want, got)
		})
	}
	t.Run("lần ghi kho cuối", func(t *testing.T) {
		req := request()
		req.Query = &es.ReadEventsRequest_LastIngestAgentId{LastIngestAgentId: agent}
		out, err := srv.ReadEvents(t.Context(), req)
		require.NoError(t, err)
		require.Equal(t, newest.Add(2*time.Second), out.GetLastIngestAt().AsTime(), "không lấy giờ ghi của bản nhận lại")
	})
}

// TestUplinkHoldSnapshot qua mTLS thật: chỉ API Gateway và Detection engine đọc
// đủ ảnh chụp, runtime PostgreSQL của Agent Management không được tự bỏ khoảng.
func TestUplinkHoldSnapshot(t *testing.T) {
	l := startLab(t)
	dial := func(name string) am.AgentAdministrationServiceClient {
		t.Helper()
		id := loadInternalIdentity(t, l.internalIdentities, name)
		conn, err := grpc.NewClient(l.managementConfig.GRPCAddr,
			grpc.WithTransportCredentials(credentials.NewTLS(id.ClientTLS(mtls.AgentManagement))))
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.Close() })
		return am.NewAgentAdministrationServiceClient(conn)
	}
	req := &am.GetUplinkHoldsRequest{}
	_, err := dial(mtls.AgentGateway).GetUplinkHolds(t.Context(), req)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	api := dial(mtls.APIGateway)
	out, err := api.GetUplinkHolds(t.Context(), req)
	require.NoError(t, err)
	require.True(t, out.GetComplete())
	require.Empty(t, out.GetHolds())
	// Detection engine cần đúng RPC này và không được gọi gì khác: chiếm được nó
	// không cho phép xem Máy, cấp token hay thu hồi chứng chỉ (LLD 06.16 mục 10).
	detection := dial(mtls.DetectionEngine)
	out, err = detection.GetUplinkHolds(t.Context(), req)
	require.NoError(t, err)
	require.True(t, out.GetComplete())
	_, err = detection.ListMachines(t.Context(), &am.ListMachinesRequest{})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	_, err = detection.CreateEnrollmentToken(t.Context(), &am.CreateEnrollmentTokenRequest{})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	_, err = detection.EmergencyRevokeCertificate(t.Context(), &am.EmergencyRevokeCertificateRequest{})
	require.Equal(t, codes.PermissionDenied, status.Code(err))

	agent := uuid.NewString() // Bản cài chỉ có trong phạm vi phục hồi, chưa có hồ sơ.
	t.Cleanup(func() {
		_, _ = managementOwnerDB.ExecContext(context.Background(), "DELETE FROM agent_receive_hold WHERE agent_id = $1", agent)
	})
	_, err = managementOwnerDB.ExecContext(t.Context(), `
		INSERT INTO agent_receive_hold (agent_id, stream, queue_epoch, first_seq, last_seq)
		VALUES ($1, 1, NULL, 44, 47), ($1, 2, decode('00112233445566778899aabbccddeeff', 'hex'), 50, 50),
		       ($1, 4, NULL, 1, 100)`, agent)
	require.NoError(t, err)
	out, err = api.GetUplinkHolds(t.Context(), req)
	require.NoError(t, err)
	require.True(t, out.GetComplete())
	require.Len(t, out.GetHolds(), 2, "không có phạm vi Status vì luồng này không vào kho sự kiện")
	require.Equal(t, agent, out.GetHolds()[0].GetAgentId())
	require.Equal(t, int64(44), out.GetHolds()[0].GetFirstSeq())
	require.Equal(t, int64(47), out.GetHolds()[0].GetLastSeq())
	require.Empty(t, out.GetHolds()[0].GetQueueEpoch())
	require.Equal(t, "00112233445566778899aabbccddeeff", hex.EncodeToString(out.GetHolds()[1].GetQueueEpoch()))
	_, err = sharedDB.ExecContext(t.Context(), "DELETE FROM agent_receive_hold WHERE agent_id = $1", agent)
	require.ErrorContains(t, err, "permission denied")
	_, err = managementOwnerDB.ExecContext(t.Context(), `
		INSERT INTO agent_receive_hold (agent_id, stream, first_seq, last_seq)
		SELECT $1, 1, seq, seq FROM generate_series(1, $2::int) AS seq`, agent, agents.MaxUplinkHolds)
	require.NoError(t, err)
	out, err = api.GetUplinkHolds(t.Context(), req)
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Nil(t, out, "không trả ảnh chụp đã cắt")
}

// TestEventSearchAuditCommit giữ kết quả ClickHouse cho tới khi ghi được
// bằng chứng bằng đúng role runtime; lỗi INSERT chỉ trả Unavailable.
func TestEventSearchAuditCommit(t *testing.T) {
	store := startEventStore(t, eventStoreOptions{})
	now := time.Now().UTC().Truncate(time.Millisecond)
	agent, group, user := uuid.NewString(), uuid.NewString(), uuid.NewString()
	event := testStoreRow(agent, group, 1, 44, now.Add(-time.Hour))
	event.Raw = `{"user":{"name":"synthetic-content-not-for-audit"}}`
	store.insertAsSink(t, event)
	recorder := audit.New("event-search", slog.New(slog.NewTextHandler(io.Discard, nil)), prometheus.NewRegistry())
	srv, err := eventsearch.NewServer(store.httpURL, store.searchPassword, func() time.Time { return now }, 5*time.Second, eventSearchRuntimeDB, recorder)
	require.NoError(t, err)
	req := &es.ReadEventsRequest{
		Actor: &am.AdminActor{UserId: user, Role: "soc_analyst", Ip: "127.0.0.1", GroupIds: []string{group}},
		Holds: &am.GetUplinkHoldsResponse{Complete: true},
		Query: &es.ReadEventsRequest_Filters{Filters: &es.EventFilters{AgentId: agent, ClassUid: 3002}},
	}
	out, err := srv.ReadEvents(t.Context(), req)
	require.NoError(t, err)
	require.Len(t, out.GetItems(), 1)
	var details string
	err = eventSearchOwnerDB.QueryRowContext(t.Context(), `
		SELECT details FROM audit_events WHERE actor_id = $1 AND action = 'events.read'`, user).Scan(&details)
	require.NoError(t, err)
	require.Contains(t, details, agent)
	require.Contains(t, details, `"class_uid": 3002`)
	require.Contains(t, details, `"rows": 1`)
	require.Contains(t, details, `"from":`)
	require.Contains(t, details, `"to":`)
	require.NotContains(t, details, "synthetic-content-not-for-audit")

	// Đọc sự kiện của một cảnh báo: kiểm toán ghi từng ID đã hỏi.
	byRefs := &es.ReadEventsRequest{Actor: req.Actor, Holds: req.Holds, Query: &es.ReadEventsRequest_Refs{Refs: &es.EventRefs{
		Items: []*es.EventRef{{EventId: event.EventID, Time: timestamppb.New(now.Add(-time.Hour - time.Minute))}},
	}}}
	out, err = srv.ReadEvents(t.Context(), byRefs)
	require.NoError(t, err)
	require.Len(t, out.GetItems(), 1)
	err = eventSearchOwnerDB.QueryRowContext(t.Context(), `
		SELECT details FROM audit_events WHERE actor_id = $1 AND details ? 'event_ids'`, user).Scan(&details)
	require.NoError(t, err)
	require.Contains(t, details, event.EventID)
	require.Contains(t, details, `"rows": 1`)
	_, err = eventSearchRuntimeDB.ExecContext(t.Context(), "SELECT details FROM audit_events")
	require.ErrorContains(t, err, "permission denied")
	_, err = eventSearchOwnerDB.ExecContext(t.Context(), "REVOKE INSERT ON audit_events FROM event_search_runtime")
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := eventSearchOwnerDB.ExecContext(context.Background(), "GRANT INSERT ON audit_events TO event_search_runtime")
		require.NoError(t, err)
	})
	out, err = srv.ReadEvents(t.Context(), req)
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Nil(t, out)
	req.Query = &es.ReadEventsRequest_EventId{EventId: event.EventID}
	out, err = srv.ReadEvents(t.Context(), req)
	require.Equal(t, codes.Unavailable, status.Code(err))
	require.Nil(t, out)
}

// TestEventSearchQueryBudget giữ tám lượt mở tại biên HTTP trước ClickHouse
// thật để kiểm giới hạn, sau đó thả proxy và thử lại khi ngân sách đã trả.
func TestEventSearchQueryBudget(t *testing.T) {
	store := startEventStore(t, eventStoreOptions{})
	target, err := url.Parse(store.httpURL)
	require.NoError(t, err)
	proxy := httputil.NewSingleHostReverseProxy(target)
	entered := make(chan struct{}, 9)
	release := make(chan struct{})
	waitCtx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	httpProxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Một lượt đọc danh sách gửi hai truy vấn nối tiếp. Chỉ báo khi còn
		// đang giữ; sau khi thả thì không ai đọc kênh này nữa.
		select {
		case entered <- struct{}{}:
		case <-release:
		case <-waitCtx.Done():
		}
		select {
		case <-waitCtx.Done():
			w.WriteHeader(http.StatusServiceUnavailable)
		case <-release:
			proxy.ServeHTTP(w, r)
		}
	}))
	defer httpProxy.Close()
	defer cancel()

	srv, err := eventsearch.NewServer(httpProxy.URL, store.searchPassword, time.Now, 5*time.Second, nil, nil)
	require.NoError(t, err)
	read := func(ctx context.Context, id string) error {
		_, err := srv.ReadEvents(ctx, &es.ReadEventsRequest{
			Actor: &am.AdminActor{UserId: id, Role: "read_only", Ip: "127.0.0.1", AllGroups: true},
			Holds: &am.GetUplinkHoldsResponse{Complete: true},
			Query: &es.ReadEventsRequest_Filters{Filters: &es.EventFilters{}},
		})
		return err
	}
	user := uuid.NewString()
	completed := make(chan error, 8)
	start := func(id string) {
		t.Helper()
		go func() { completed <- read(waitCtx, id) }()
		select {
		case <-entered:
		case <-waitCtx.Done():
			t.Fatal("lượt truy vấn không tới proxy")
		}
	}
	// Tìm bằng câu truy vấn lấy lượt từ cùng ngân sách.
	search := func(id string) error {
		_, err := srv.SearchEvents(waitCtx, &es.SearchEventsRequest{
			Actor: &am.AdminActor{UserId: id, Role: "read_only", Ip: "127.0.0.1", AllGroups: true},
			Holds: &am.GetUplinkHoldsResponse{Complete: true},
		})
		return err
	}
	start(user)
	start(user)
	require.Equal(t, "EVENT_USER_QUERY_LIMIT", rpcerr.Reason(read(waitCtx, user)))
	require.Equal(t, "EVENT_USER_QUERY_LIMIT", rpcerr.Reason(search(user)))
	for range 6 {
		start(uuid.NewString())
	}
	require.Equal(t, "EVENT_GLOBAL_QUERY_LIMIT", rpcerr.Reason(read(waitCtx, uuid.NewString())))
	require.Equal(t, "EVENT_GLOBAL_QUERY_LIMIT", rpcerr.Reason(search(uuid.NewString())))
	close(release)
	for range 8 {
		require.NoError(t, <-completed)
	}
	require.NoError(t, read(waitCtx, user))
	lateCtx, cancelLate := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancelLate()
	require.Equal(t, codes.DeadlineExceeded, status.Code(read(lateCtx, user)))
}

// TestEventSearchReadsByRefs đọc sự kiện của một cảnh báo theo ID kèm giờ phát
// sinh (06.19 mục 6.4): chỉ trả sự kiện đọc được trong phạm vi nhóm, không lộ
// phần đang chặn hay đã hết hạn, và không quét cả kho.
func TestEventSearchReadsByRefs(t *testing.T) {
	t.Parallel()
	store := startEventStore(t, eventStoreOptions{})
	now := time.Now().UTC().Truncate(time.Millisecond)
	agent, groupA, groupB := uuid.NewString(), uuid.NewString(), uuid.NewString()

	// 200.000 dòng nền của cùng nhóm, giờ phát sinh trải đều 6 ngày, tức khoảng
	// 25 khối 8.192 dòng. Một lượt đọc quét cả bảng sẽ đọc đủ 200.000 dòng.
	store.queryAsAdmin(t, fmt.Sprintf(`INSERT INTO edr.events
		(event_id, agent_id, group_id, queue_epoch, record_seq, stream, time, received_at, ingest_time, expires_at, raw)
		SELECT lower(hex(SHA256(toString(number)))), generateUUIDv4(), '%s', repeat('0', 32), number, 'TELEMETRY',
			now64(3, 'UTC') - INTERVAL 6 DAY + toIntervalMillisecond(number * 2592) AS at, now64(3, 'UTC'), at,
			now64(3, 'UTC') + INTERVAL 7 DAY, '{}'
		FROM numbers(200000)`, groupA))
	store.queryAsAdmin(t, "OPTIMIZE TABLE edr.events FINAL")

	row := func(seq int64, group string, received time.Time) eventStoreRow {
		return testStoreRow(agent, group, 1, seq, received)
	}
	first := row(1, groupA, now.Add(-time.Hour))
	first.Hostname = "KT-05"
	replay := first // Bản nhận lại muộn hơn, khác tên: lần ghi đầu phải thắng.
	replay.Hostname, replay.ReceivedAt = "Tên sau", formatStoreTime(now.Add(-time.Minute))
	old := row(2, groupA, now.Add(-72*time.Hour))
	otherGroup := row(3, groupB, now.Add(-2*time.Hour))
	held := row(4, groupA, now.Add(-3*time.Hour))
	expired := row(5, groupA, now.Add(-7*24*time.Hour+time.Second))
	store.insertAsSink(t, first, replay, old, otherGroup, held, expired)

	srv, err := eventsearch.NewServer(store.httpURL, store.searchPassword, func() time.Time { return now }, 5*time.Second, nil, nil)
	require.NoError(t, err)
	ref := func(r eventStoreRow) *es.EventRef {
		at, err := time.Parse("2006-01-02 15:04:05.000", r.Time)
		require.NoError(t, err)
		return &es.EventRef{EventId: r.EventID, Time: timestamppb.New(at)}
	}
	request := func(refs ...*es.EventRef) *es.ReadEventsRequest {
		return &es.ReadEventsRequest{
			Actor: &am.AdminActor{UserId: uuid.NewString(), Role: "read_only", Ip: "127.0.0.1", GroupIds: []string{groupA}},
			Holds: &am.GetUplinkHoldsResponse{Complete: true, Holds: []*am.UplinkHold{{
				AgentId: agent, Stream: uplink.Stream_STREAM_TELEMETRY, FirstSeq: 4, LastSeq: 4,
			}}},
			Query: &es.ReadEventsRequest_Refs{Refs: &es.EventRefs{Items: refs}},
		}
	}

	wrongTime := ref(old)
	wrongTime.Time = timestamppb.New(now)
	out, err := srv.ReadEvents(t.Context(), request(ref(first), ref(old), ref(otherGroup), ref(held), ref(expired),
		&es.EventRef{EventId: strings.Repeat("f", 64), Time: timestamppb.New(now)}))
	require.NoError(t, err)
	byID := map[string]*es.EventItem{}
	for _, item := range out.GetItems() {
		byID[item.GetEventId()] = item
	}
	require.Len(t, byID, 2, "khác nhóm, đang chặn, hết hạn và không có đều không trả")
	require.Equal(t, "KT-05", byID[first.EventID].GetHostname(), "lần ghi đầu, không phải bản nhận lại")
	require.Contains(t, byID, old.EventID)
	require.Empty(t, byID[first.EventID].GetOcsfJson(), "đọc theo ID không kèm OCSF")

	out, err = srv.ReadEvents(t.Context(), request(wrongTime))
	require.NoError(t, err)
	require.Empty(t, out.GetItems(), "giờ sai thì không tìm thấy, và không báo lỗi")

	// Đọc số dòng kho đã quét cho đúng câu này.
	store.queryAsAdmin(t, "SYSTEM FLUSH LOGS")
	store.queryAsAdmin(t, "TRUNCATE TABLE system.query_log SETTINGS mutations_sync = 1")
	_, err = srv.ReadEvents(t.Context(), request(ref(first), ref(old)))
	require.NoError(t, err)
	store.queryAsAdmin(t, "SYSTEM FLUSH LOGS")
	read, err := strconv.Atoi(strings.TrimSpace(store.queryAsAdmin(t,
		"SELECT max(read_rows) FROM system.query_log WHERE user = 'edr_event_search' AND type = 'QueryFinish'")))
	require.NoError(t, err)
	require.Positive(t, read)
	require.Less(t, read, 60_000, "đọc hai sự kiện không được quét cả 200.000 dòng")

	// Một sự kiện đọc theo ID kèm giờ: có OCSF, và cũng chỉ tìm ở giờ đó.
	byEvent := request()
	byEvent.Query = &es.ReadEventsRequest_EventId{EventId: first.EventID}
	byEvent.EventTime = ref(first).GetTime()
	store.queryAsAdmin(t, "TRUNCATE TABLE system.query_log SETTINGS mutations_sync = 1")
	out, err = srv.ReadEvents(t.Context(), byEvent)
	require.NoError(t, err)
	require.Len(t, out.GetItems(), 1)
	require.NotEmpty(t, out.GetItems()[0].GetOcsfJson())
	store.queryAsAdmin(t, "SYSTEM FLUSH LOGS")
	read, err = strconv.Atoi(strings.TrimSpace(store.queryAsAdmin(t,
		"SELECT max(read_rows) FROM system.query_log WHERE user = 'edr_event_search' AND type = 'QueryFinish'")))
	require.NoError(t, err)
	require.Less(t, read, 60_000)
	byEvent.EventTime = timestamppb.New(now)
	_, err = srv.ReadEvents(t.Context(), byEvent)
	require.Equal(t, codes.NotFound, status.Code(err))

	// Số lượng và khuôn của ref được kiểm trước khi chạm kho.
	for name, req := range map[string]*es.ReadEventsRequest{
		"rỗng":      request(),
		"quá 50":    request(slices.Repeat([]*es.EventRef{ref(first)}, 51)...),
		"ID sai":    request(&es.EventRef{EventId: "abc", Time: timestamppb.New(now)}),
		"thiếu giờ": request(&es.EventRef{EventId: first.EventID}),
		"giờ đi kèm danh sách": {Actor: request().Actor, Holds: request().Holds, EventTime: timestamppb.New(now),
			Query: &es.ReadEventsRequest_Filters{Filters: &es.EventFilters{}}},
	} {
		_, err := srv.ReadEvents(t.Context(), req)
		require.Equal(t, codes.InvalidArgument, status.Code(err), name)
	}
}
