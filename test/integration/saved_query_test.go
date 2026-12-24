package integration

import (
	"context"
	"io"
	"log/slog"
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
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// savedActor là người gọi một RPC truy vấn đã lưu, với tên đăng nhập và vai trò như
// Identity & Access xác nhận.
func savedActor(username, role string) *am.AdminActor {
	return &am.AdminActor{UserId: uuid.NewString(), Username: username, Role: role, Ip: "127.0.0.1", AllGroups: true}
}

// savedServer dựng Event Search chỉ để gọi các RPC truy vấn đã lưu. Các RPC này không
// đọc kho sự kiện, nên địa chỉ ClickHouse không cần có ai nghe.
func savedServer(t *testing.T) *eventsearch.Server {
	t.Helper()
	recorder := audit.New("event-search", slog.New(slog.NewTextHandler(io.Discard, nil)), prometheus.NewRegistry())
	srv, err := eventsearch.NewServer("http://127.0.0.1:1", "khong-dung", time.Now, 5*time.Second, eventSearchRuntimeDB, recorder)
	require.NoError(t, err)
	return srv
}

// saveRequest là yêu cầu lưu mới hợp lệ của actor; edit đổi phần bài test cần.
func saveRequest(actor *am.AdminActor, name string, edit ...func(*es.SaveQueryRequest)) *es.SaveQueryRequest {
	req := &es.SaveQueryRequest{Actor: actor, Name: name, Query: "status_id = 2", RangeSeconds: 86400, TimeBasis: "event"}
	for _, change := range edit {
		change(req)
	}
	return req
}

// savedNames trả tên các truy vấn actor thấy, theo thứ tự server trả.
func savedNames(t *testing.T, srv *eventsearch.Server, actor *am.AdminActor) []string {
	t.Helper()
	out, err := srv.ListSavedQueries(t.Context(), &es.ListSavedQueriesRequest{Actor: actor})
	require.NoError(t, err)
	require.False(t, out.GetTruncated())
	names := []string{}
	for _, item := range out.GetItems() {
		names = append(names, item.GetName())
	}
	return names
}

// requireReason kiểm mã gRPC và reason của một lỗi.
func requireReason(t *testing.T, err error, code codes.Code, reason string) {
	t.Helper()
	require.Equal(t, code, status.Code(err), err)
	require.Equal(t, reason, rpcerr.Reason(err), err)
}

// auditCount đếm bản ghi kiểm toán thành công của một người theo hành động và cờ chia sẻ.
func auditCount(t *testing.T, actor *am.AdminActor, action, shared string) int {
	t.Helper()
	var n int
	require.NoError(t, eventSearchOwnerDB.QueryRowContext(t.Context(), `
		SELECT count(*) FROM audit_events
		WHERE actor_id = $1 AND action = $2 AND details->>'shared' = $3 AND outcome = 'success' AND object_type = 'saved_query'`,
		actor.GetUserId(), action, shared).Scan(&n))
	return n
}

func TestEventSearchSavedQueries(t *testing.T) {
	srv := savedServer(t)
	suffix := uuid.NewString()[:8] // Database dùng chung giữa các bài, tên riêng cho lần chạy này.
	an := savedActor("an", "soc_analyst")
	binh := savedActor("binh", "soc_analyst")
	admin := savedActor("quantri", "administrator")
	viewer := savedActor("xem", "read_only")
	name := "Đăng nhập lỗi " + suffix
	sees := func(actor *am.AdminActor) []string { // Chỉ các truy vấn của lần chạy này.
		found := []string{}
		for _, n := range savedNames(t, srv, actor) {
			if strings.HasSuffix(n, suffix) {
				found = append(found, n)
			}
		}
		return found
	}

	first, err := srv.SaveQuery(t.Context(), saveRequest(an, "  "+name+"  "))
	require.NoError(t, err)
	created := first.GetSaved()
	require.Equal(t, name, created.GetName()) // Bỏ khoảng trắng hai đầu.
	require.Equal(t, "an", created.GetOwnerName())
	require.Equal(t, an.GetUserId(), created.GetOwnerId())
	require.Equal(t, uint32(1), created.GetVersion())
	require.False(t, created.GetShared())
	require.Equal(t, "status_id = 2", created.GetQuery())
	require.Equal(t, uint32(86400), created.GetRangeSeconds())
	require.Equal(t, "event", created.GetTimeBasis())

	// Truy vấn riêng: chỉ chủ thấy, người khác kể cả Administrator nhận NOT_FOUND.
	require.Equal(t, []string{name}, sees(an))
	for _, other := range []*am.AdminActor{binh, admin, viewer} {
		require.Empty(t, sees(other))
	}
	update := func(actor *am.AdminActor, version uint32, edit ...func(*es.SaveQueryRequest)) (*es.SavedQuery, error) {
		out, err := srv.SaveQuery(t.Context(), saveRequest(actor, name, append([]func(*es.SaveQueryRequest){
			func(r *es.SaveQueryRequest) { r.QueryId, r.Version = created.GetQueryId(), version },
		}, edit...)...))
		return out.GetSaved(), err
	}
	remove := func(actor *am.AdminActor, version uint32) error {
		_, err := srv.DeleteSavedQuery(t.Context(), &es.DeleteSavedQueryRequest{Actor: actor, QueryId: created.GetQueryId(), Version: version})
		return err
	}
	for _, other := range []*am.AdminActor{binh, admin} {
		_, err = update(other, 1)
		require.Equal(t, codes.NotFound, status.Code(err))
		require.Equal(t, codes.NotFound, status.Code(remove(other, 1)))
	}

	// Chia sẻ: cả đội thấy. Người không phải chủ và không phải Administrator không sửa được.
	shared := func(r *es.SaveQueryRequest) { r.Shared = true }
	got, err := update(an, 1, shared)
	require.NoError(t, err)
	require.Equal(t, uint32(2), got.GetVersion())
	require.True(t, got.GetShared())
	for _, other := range []*am.AdminActor{binh, admin, viewer} {
		require.Equal(t, []string{name}, sees(other))
	}
	_, err = update(binh, 2, shared)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Equal(t, codes.PermissionDenied, status.Code(remove(binh, 2)))

	// Read-only chỉ xem.
	_, err = srv.SaveQuery(t.Context(), saveRequest(viewer, "Của người xem "+suffix))
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	_, err = update(viewer, 2, shared)
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Equal(t, codes.PermissionDenied, status.Code(remove(viewer, 2)))

	// Administrator sửa truy vấn chia sẻ; chủ vẫn là người lưu.
	got, err = update(admin, 2, shared, func(r *es.SaveQueryRequest) { r.Query = "status_id = 1" })
	require.NoError(t, err)
	require.Equal(t, "an", got.GetOwnerName())
	require.Equal(t, an.GetUserId(), got.GetOwnerId())
	require.Equal(t, uint32(3), got.GetVersion())

	// Chủ còn giữ bản cũ: bị từ chối, bản của Administrator còn nguyên.
	_, err = update(an, 2, shared, func(r *es.SaveQueryRequest) { r.Query = "status_id = 0" })
	requireReason(t, err, codes.Aborted, contract.SavedQueryChangedReason)
	requireReason(t, remove(an, 2), codes.Aborted, contract.SavedQueryChangedReason)
	out, err := srv.ListSavedQueries(t.Context(), &es.ListSavedQueriesRequest{Actor: an})
	require.NoError(t, err)
	require.Len(t, out.GetItems(), 1)
	require.Equal(t, "status_id = 1", out.GetItems()[0].GetQuery())
	require.Equal(t, uint32(3), out.GetItems()[0].GetVersion())

	// Administrator bỏ chia sẻ: truy vấn trở lại riêng của chủ.
	got, err = update(admin, 3)
	require.NoError(t, err)
	require.False(t, got.GetShared())
	require.Empty(t, sees(admin))
	require.Empty(t, sees(binh))
	require.Equal(t, []string{name}, sees(an))

	require.NoError(t, remove(an, 4))
	require.Empty(t, sees(an))
	require.Equal(t, codes.NotFound, status.Code(remove(an, 4)))

	// Mỗi việc một bản ghi kiểm toán, kèm cờ chia sẻ sau việc đó.
	require.Equal(t, 1, auditCount(t, an, "saved_query.create", "false"))
	require.Equal(t, 1, auditCount(t, an, "saved_query.update", "true"))
	require.Equal(t, 1, auditCount(t, admin, "saved_query.update", "true"))
	require.Equal(t, 1, auditCount(t, admin, "saved_query.update", "false"))
	require.Equal(t, 1, auditCount(t, an, "saved_query.delete", "false"))
}

func TestEventSearchSavedQueryRejects(t *testing.T) {
	srv := savedServer(t)
	an := savedActor("an", "soc_analyst")
	for label, edit := range map[string]func(*es.SaveQueryRequest){
		"tên rỗng":                func(r *es.SaveQueryRequest) { r.Name = "   " },
		"tên quá dài":             func(r *es.SaveQueryRequest) { r.Name = strings.Repeat("ệ", 101) },
		"tên có NUL":              func(r *es.SaveQueryRequest) { r.Name = "a\x00b" },
		"tên có xuống dòng":       func(r *es.SaveQueryRequest) { r.Name = "a\nb" },
		"khoảng dưới một phút":    func(r *es.SaveQueryRequest) { r.RangeSeconds = 59 },
		"khoảng trên 30 ngày":     func(r *es.SaveQueryRequest) { r.RangeSeconds = 30*86400 + 1 },
		"mốc thời gian lạ":        func(r *es.SaveQueryRequest) { r.TimeBasis = "ingest" },
		"ID sai khuôn":            func(r *es.SaveQueryRequest) { r.QueryId, r.Version = "1", 1 },
		"sửa mà không kèm số bản": func(r *es.SaveQueryRequest) { r.QueryId = uuid.NewString() },
	} {
		_, err := srv.SaveQuery(t.Context(), saveRequest(an, "Bị từ chối", edit))
		require.Equal(t, codes.InvalidArgument, status.Code(err), label)
		require.Empty(t, rpcerr.Reason(err), label)
	}

	// Câu không dịch được thì không lưu được, và lỗi chỉ rõ chỗ sai.
	for label, edit := range map[string]func(*es.SaveQueryRequest){
		"câu rỗng":    func(r *es.SaveQueryRequest) { r.Query = "  " },
		"trường lạ":   func(r *es.SaveQueryRequest) { r.Query = "khong_co = 1" },
		"câu quá dài": func(r *es.SaveQueryRequest) { r.Query = strings.Repeat("a", 8193) },
		"đếm theo giờ nhận": func(r *es.SaveQueryRequest) {
			r.Query, r.TimeBasis = "status_id = 2 | stats count by user.name", "received"
		},
	} {
		_, err := srv.SaveQuery(t.Context(), saveRequest(an, "Câu sai", edit))
		requireReason(t, err, codes.InvalidArgument, contract.QueryInvalidReason)
		problems := 0
		for _, detail := range status.Convert(err).Details() {
			if _, ok := detail.(*es.QueryProblem); ok {
				problems++
			}
		}
		require.NotZero(t, problems, label)
	}
	require.Empty(t, savedNames(t, srv, an))

	// Câu đếm không ngưỡng của trang Sự kiện lưu được.
	_, err := srv.SaveQuery(t.Context(), saveRequest(an, "Đếm theo người", func(r *es.SaveQueryRequest) {
		r.Query = "status_id = 2 | stats count by user.name"
	}))
	require.NoError(t, err)

	// Một người không có hai truy vấn cùng tên, không phân biệt hoa thường; đổi tên cũng vậy.
	_, err = srv.SaveQuery(t.Context(), saveRequest(an, "ĐẾM THEO NGƯỜI"))
	requireReason(t, err, codes.AlreadyExists, contract.SavedQueryNameReason)
	other, err := srv.SaveQuery(t.Context(), saveRequest(an, "Khác"))
	require.NoError(t, err)
	_, err = srv.SaveQuery(t.Context(), saveRequest(an, "đếm theo người", func(r *es.SaveQueryRequest) {
		r.QueryId, r.Version = other.GetSaved().GetQueryId(), other.GetSaved().GetVersion()
	}))
	requireReason(t, err, codes.AlreadyExists, contract.SavedQueryNameReason)

	// Người khác dùng cùng tên được.
	_, err = srv.SaveQuery(t.Context(), saveRequest(savedActor("binh", "soc_analyst"), "Khác"))
	require.NoError(t, err)
}

func TestEventSearchSavedQueryLimit(t *testing.T) {
	srv := savedServer(t)
	an := savedActor("an", "soc_analyst")
	for i := range contract.MaxSavedQueries - 1 {
		_, err := srv.SaveQuery(t.Context(), saveRequest(an, "Truy vấn "+strconv.Itoa(i)))
		require.NoError(t, err)
	}
	// Còn đúng một chỗ: trong các yêu cầu đồng thời chỉ một yêu cầu lọt.
	var wg sync.WaitGroup
	results := make([]error, 8)
	for i := range results {
		wg.Go(func() {
			_, results[i] = srv.SaveQuery(t.Context(), saveRequest(an, "Chen "+strconv.Itoa(i)))
		})
	}
	wg.Wait()
	saved := 0
	for _, err := range results {
		if err == nil {
			saved++
			continue
		}
		requireReason(t, err, codes.FailedPrecondition, contract.SavedQueryLimitReason)
	}
	require.Equal(t, 1, saved)
	require.Len(t, savedNames(t, srv, an), contract.MaxSavedQueries)
}

// Danh sách quá lớn cho một phản hồi thì cắt bớt truy vấn của người khác, không mất
// truy vấn của mình và không làm phản hồi vượt trần message của gRPC.
func TestEventSearchSavedQueryListIsBounded(t *testing.T) {
	srv := savedServer(t)
	long := `user.name = "` + strings.Repeat("ộ", 8000) + `"` // Khoảng 24 KiB một câu.
	for _, name := range []string{"doimot", "doihai"} {       // Hai người, mỗi người 100 câu dài: gần 5 MiB.
		team := savedActor(name, "soc_analyst")
		// Database dùng chung: xoá lại để các bài khác thấy danh sách đầy đủ.
		t.Cleanup(func() {
			_, err := eventSearchOwnerDB.ExecContext(context.Background(), "DELETE FROM saved_query WHERE owner_id = $1", team.GetUserId())
			require.NoError(t, err)
		})
		for i := range contract.MaxSavedQueries {
			_, err := srv.SaveQuery(t.Context(), saveRequest(team, "Dài "+strconv.Itoa(i), func(r *es.SaveQueryRequest) {
				r.Query, r.Shared = long, true
			}))
			require.NoError(t, err)
		}
	}
	an := savedActor("an", "soc_analyst")
	mine, err := srv.SaveQuery(t.Context(), saveRequest(an, "zzz của tôi"))
	require.NoError(t, err)

	out, err := srv.ListSavedQueries(t.Context(), &es.ListSavedQueriesRequest{Actor: an})
	require.NoError(t, err)
	require.True(t, out.GetTruncated())
	require.Equal(t, mine.GetSaved().GetQueryId(), out.GetItems()[0].GetQueryId())
	require.Less(t, proto.Size(out), 4<<20)
}

func TestEventSearchSavedQueryNeedsAudit(t *testing.T) {
	srv := savedServer(t)
	an := savedActor("an", "soc_analyst")
	_, err := eventSearchOwnerDB.ExecContext(t.Context(), "REVOKE INSERT ON audit_events FROM event_search_runtime")
	require.NoError(t, err)
	restore := func() {
		_, err := eventSearchOwnerDB.ExecContext(context.Background(), "GRANT INSERT ON audit_events TO event_search_runtime")
		require.NoError(t, err)
	}
	t.Cleanup(restore)
	_, err = srv.SaveQuery(t.Context(), saveRequest(an, "Không có kiểm toán"))
	require.Equal(t, codes.Unavailable, status.Code(err))
	restore()
	require.Empty(t, savedNames(t, srv, an)) // Cùng giao dịch: không ghi được kiểm toán thì không lưu.

	// Tắt kiểm toán thì không có PostgreSQL, nên không có truy vấn đã lưu.
	bare, err := eventsearch.NewServer("http://127.0.0.1:1", "khong-dung", time.Now, 5*time.Second, nil, nil)
	require.NoError(t, err)
	_, err = bare.ListSavedQueries(t.Context(), &es.ListSavedQueriesRequest{Actor: an})
	require.Equal(t, codes.Unavailable, status.Code(err))
	_, err = bare.SaveQuery(t.Context(), saveRequest(an, "x"))
	require.Equal(t, codes.Unavailable, status.Code(err))
	_, err = bare.DeleteSavedQuery(t.Context(), &es.DeleteSavedQueryRequest{Actor: an, QueryId: uuid.NewString(), Version: 1})
	require.Equal(t, codes.Unavailable, status.Code(err))
}
