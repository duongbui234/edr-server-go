package apigateway_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const exportID = "7a1f3c52-9d84-4b6e-a1c5-0e2f8b7d6a91"

// exportSearch giả bốn RPC xuất tệp của Event Search.
type exportSearch struct {
	es.EventSearchServiceClient // Nhúng để các RPC khác vẫn thoả interface.

	created  *es.CreateExportRequest
	listed   *es.ListExportsRequest
	download *es.DownloadExportRequest
	canceled *es.CancelExportRequest
	err      error // Lỗi CreateExport, ListExports và CancelExport trả thay cho kết quả.

	parts     []*es.DownloadExportResponse // Các phần DownloadExport gửi, theo thứ tự.
	streamErr error                        // Lỗi sau phần cuối; nil là luồng kết thúc bình thường.
	deadline  time.Duration                // Hạn còn lại của context lúc Gateway mở luồng.
}

// exportSample là một việc của người dùng kiểm thử ở trạng thái state.
func exportSample(state, format string) *es.ExportJob {
	at := func(minute int) *timestamppb.Timestamp {
		return timestamppb.New(time.Date(2026, 12, 24, 8, minute, 0, 5_000_000, time.UTC))
	}
	job := &es.ExportJob{
		JobId: exportID, Query: "status_id = 2", From: at(0), To: at(5), TimeBasis: "event",
		Format: format, State: state, CreatedAt: at(6),
	}
	switch state {
	case "done":
		job.RowCount, job.ExpiresAt = 1200, at(7)
	case "failed":
		job.Reason, job.ExpiresAt = "EXPORT_TOO_LARGE", at(7)
	}
	return job
}

func (c *exportSearch) CreateExport(_ context.Context, in *es.CreateExportRequest, _ ...grpc.CallOption) (*es.CreateExportResponse, error) {
	c.created = in
	if c.err != nil {
		return nil, c.err
	}
	return &es.CreateExportResponse{Job: exportSample("queued", in.GetFormat())}, nil
}

func (c *exportSearch) ListExports(_ context.Context, in *es.ListExportsRequest, _ ...grpc.CallOption) (*es.ListExportsResponse, error) {
	c.listed = in
	if c.err != nil {
		return nil, c.err
	}
	return &es.ListExportsResponse{Items: []*es.ExportJob{exportSample("running", "csv"), exportSample("failed", "jsonl")}}, nil
}

func (c *exportSearch) DownloadExport(ctx context.Context, in *es.DownloadExportRequest, _ ...grpc.CallOption) (grpc.ServerStreamingClient[es.DownloadExportResponse], error) {
	c.download = in
	if until, ok := ctx.Deadline(); ok {
		c.deadline = time.Until(until)
	}
	return &downloadParts{parts: c.parts, err: c.streamErr}, nil
}

func (c *exportSearch) CancelExport(_ context.Context, in *es.CancelExportRequest, _ ...grpc.CallOption) (*es.CancelExportResponse, error) {
	c.canceled = in
	if c.err != nil {
		return nil, c.err
	}
	return &es.CancelExportResponse{Job: exportSample("cancelled", "csv")}, nil
}

// downloadParts là luồng giả trả lần lượt parts rồi err, hoặc io.EOF khi err là nil.
type downloadParts struct {
	grpc.ClientStream // Gateway chỉ dùng Recv.
	parts             []*es.DownloadExportResponse
	err               error
}

func (s *downloadParts) Recv() (*es.DownloadExportResponse, error) {
	if len(s.parts) > 0 {
		part := s.parts[0]
		s.parts = s.parts[1:]
		return part, nil
	}
	if s.err != nil {
		return nil, s.err
	}
	return nil, io.EOF
}

// exportHandler dựng Gateway với Identity & Access cho phép events.export.
func exportHandler(t *testing.T, client es.EventSearchServiceClient) http.Handler {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	a := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "soc_analyst", action: "events.export"}
	handler, err := apigateway.NewHandler(a, nil, "https://console.test", dist, apigateway.WithEventSearch(client))
	require.NoError(t, err)
	return handler
}

// deadlineRecorder là ResponseRecorder nhớ thêm hạn ghi mà handler đặt cho kết nối.
type deadlineRecorder struct {
	*httptest.ResponseRecorder
	writeDeadline time.Time
}

// SetWriteDeadline là phương thức http.ResponseController gọi tới.
func (r *deadlineRecorder) SetWriteDeadline(at time.Time) error {
	r.writeDeadline = at
	return nil
}

// callExport gửi một yêu cầu qua Gateway kiểm thử.
func callExport(t *testing.T, client es.EventSearchServiceClient, method, path, body string) *deadlineRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	exportHandler(t, client).ServeHTTP(w, req)
	return w
}

const exportBody = `{"query":"status_id = 2","from":"2026-12-24T08:00:00.005Z","to":"2026-12-24T08:05:00.005Z","time_basis":"event","format":"csv"}`

// Tạo việc chuyển đúng mọi trường và trả 201; danh sách chỉ có expires_at, reason ở việc
// đã kết thúc và hỏng. Danh tính lấy từ phiên đã kiểm.
func TestExportRoutes(t *testing.T) {
	client := &exportSearch{}
	w := callExport(t, client, http.MethodPost, "/api/v1/events/exports", exportBody)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.JSONEq(t, `{"job_id":"`+exportID+`","query":"status_id = 2","from":"2026-12-24T08:00:00.005Z",
		"to":"2026-12-24T08:05:00.005Z","time_basis":"event","format":"csv","state":"queued","row_count":0,
		"created_at":"2026-12-24T08:06:00.005Z"}`, w.Body.String())
	require.Equal(t, "status_id = 2", client.created.GetQuery())
	require.Equal(t, "2026-12-24T08:00:00.005Z", client.created.GetFrom().AsTime().Format("2006-01-02T15:04:05.000Z"))
	require.Equal(t, "2026-12-24T08:05:00.005Z", client.created.GetTo().AsTime().Format("2006-01-02T15:04:05.000Z"))
	require.Equal(t, "event", client.created.GetTimeBasis())
	require.Equal(t, "csv", client.created.GetFormat())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.created.GetActor().GetUserId())
	require.Equal(t, []string{"fa20ef1f-b339-4a30-a6bf-674c8416b2e2"}, client.created.GetActor().GetGroupIds())

	w = callExport(t, client, http.MethodGet, "/api/v1/events/exports", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"items":[
		{"job_id":"`+exportID+`","query":"status_id = 2","from":"2026-12-24T08:00:00.005Z","to":"2026-12-24T08:05:00.005Z",
		 "time_basis":"event","format":"csv","state":"running","row_count":0,"created_at":"2026-12-24T08:06:00.005Z"},
		{"job_id":"`+exportID+`","query":"status_id = 2","from":"2026-12-24T08:00:00.005Z","to":"2026-12-24T08:05:00.005Z",
		 "time_basis":"event","format":"jsonl","state":"failed","reason":"EXPORT_TOO_LARGE","row_count":0,
		 "created_at":"2026-12-24T08:06:00.005Z","expires_at":"2026-12-24T08:07:00.005Z"}]}`, w.Body.String())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.listed.GetActor().GetUserId())

	// Huỷ hay xoá tệp: không có thân, trả việc sau khi huỷ.
	w = callExport(t, client, http.MethodPost, "/api/v1/events/exports/"+exportID+"/cancel", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"state":"cancelled"`)
	require.Equal(t, exportID, client.canceled.GetJobId())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.canceled.GetActor().GetUserId())
}

// Tải tệp ghép đúng các phần, đặt tên và loại theo việc, và nới hạn ghi của riêng tuyến
// này lên 10 phút thay cho hạn chung 60 giây của cổng HTTPS.
func TestExportDownloadStreamsTheFile(t *testing.T) {
	for format, contentType := range map[string]string{"csv": "text/csv; charset=utf-8", "jsonl": "application/x-ndjson"} {
		client := &exportSearch{parts: []*es.DownloadExportResponse{
			{Job: exportSample("done", format)}, {Data: []byte("dòng một\n")}, {Data: []byte("dòng hai\n")},
		}}
		before := time.Now()
		w := callExport(t, client, http.MethodGet, "/api/v1/events/exports/"+exportID+"/file", "")
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Equal(t, "dòng một\ndòng hai\n", w.Body.String())
		require.Equal(t, contentType, w.Header().Get("Content-Type"))
		require.Equal(t, `attachment; filename="edr-events-20261224-080600.`+format+`"`, w.Header().Get("Content-Disposition"))
		require.Equal(t, "no-store", w.Header().Get("Cache-Control"))
		require.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"))
		require.Equal(t, exportID, client.download.GetJobId())
		require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.download.GetActor().GetUserId())
		require.WithinDuration(t, before.Add(10*time.Minute), w.writeDeadline, time.Minute)
		require.InDelta(t, (10 * time.Minute).Seconds(), client.deadline.Seconds(), 60)
	}
}

// Luồng hỏng giữa chừng thì kết nối bị huỷ: bên tải nhận lỗi đọc, không phải một tệp
// cụt trông như đủ. Đi qua máy chủ HTTP thật vì đó là hành vi của kết nối.
func TestExportDownloadAbortsWhenTheStreamBreaks(t *testing.T) {
	client := &exportSearch{
		parts:     []*es.DownloadExportResponse{{Job: exportSample("done", "csv")}, {Data: []byte("nửa tệp")}},
		streamErr: status.Error(codes.Unavailable, "mất kho"),
	}
	server := httptest.NewServer(exportHandler(t, client))
	defer server.Close()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/api/v1/events/exports/"+exportID+"/file", nil)
	require.NoError(t, err)
	res, err := server.Client().Do(req)
	if err != nil {
		return // Kết nối đứt trước cả khi header tới nơi: cũng là không có tệp.
	}
	defer func() { require.NoError(t, res.Body.Close()) }()
	_, err = io.ReadAll(res.Body)
	require.Error(t, err)
}

// Lỗi trước byte đầu tiên đi ra thành JSON có mã HTTP đúng.
func TestExportRoutesMapErrors(t *testing.T) {
	refusal := func(code codes.Code, reason string) error {
		return rpcerr.New(code, "eventsearch", reason, "chi tiết nội bộ")
	}
	invalid, err := status.New(codes.InvalidArgument, "câu sai").WithDetails(
		&errdetails.ErrorInfo{Domain: "eventsearch", Reason: "EVENT_QUERY_INVALID"},
		&es.QueryProblem{Reason: "STATS_NOT_EXPORTABLE", Offset: 2, Length: 5, Message: "bỏ phần stats"})
	require.NoError(t, err)
	file := "/api/v1/events/exports/" + exportID + "/file"
	cancelPath := "/api/v1/events/exports/" + exportID + "/cancel"
	for name, c := range map[string]struct {
		rpc          error
		method, path string
		code         int
		reason       string
	}{
		"đang có việc chưa xong": {refusal(codes.AlreadyExists, "EXPORT_IN_PROGRESS"), http.MethodPost, "", http.StatusConflict, "EXPORT_IN_PROGRESS"},
		"câu không xuất được":    {invalid.Err(), http.MethodPost, "", http.StatusBadRequest, "EVENT_QUERY_INVALID"},
		"vai trò không được":     {status.Error(codes.PermissionDenied, "x"), http.MethodPost, "", http.StatusForbidden, "FORBIDDEN"},
		"Event Search dừng":      {status.Error(codes.Unavailable, "x"), http.MethodPost, "", http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		"liệt kê khi dừng":       {status.Error(codes.Unavailable, "x"), http.MethodGet, "", http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		"tệp của người khác":     {status.Error(codes.NotFound, "x"), http.MethodGet, file, http.StatusNotFound, "NOT_FOUND"},
		"tệp chưa xong":          {refusal(codes.FailedPrecondition, "EXPORT_NOT_READY"), http.MethodGet, file, http.StatusConflict, "EXPORT_NOT_READY"},
		"tải khi vai trò sai":    {status.Error(codes.PermissionDenied, "x"), http.MethodGet, file, http.StatusForbidden, "FORBIDDEN"},
		"tải khi kho dừng":       {status.Error(codes.Unavailable, "x"), http.MethodGet, file, http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		"kho tệp đầy":            {refusal(codes.ResourceExhausted, "EXPORT_STORAGE_FULL"), http.MethodPost, "", http.StatusServiceUnavailable, "EXPORT_STORAGE_FULL"},
		"tệp đã hết an toàn":     {refusal(codes.FailedPrecondition, "EXPORT_STALE"), http.MethodGet, file, http.StatusConflict, "EXPORT_STALE"},
		"quyền nhóm đã hẹp hơn":  {refusal(codes.PermissionDenied, "EXPORT_SCOPE_CHANGED"), http.MethodGet, file, http.StatusForbidden, "EXPORT_SCOPE_CHANGED"},
		"huỷ việc không có":      {status.Error(codes.NotFound, "x"), http.MethodPost, cancelPath, http.StatusNotFound, "NOT_FOUND"},
		"huỷ khi vai trò sai":    {status.Error(codes.PermissionDenied, "x"), http.MethodPost, cancelPath, http.StatusForbidden, "FORBIDDEN"},
		"huỷ khi dừng":           {status.Error(codes.Unavailable, "x"), http.MethodPost, cancelPath, http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
	} {
		client := &exportSearch{err: c.rpc, streamErr: c.rpc}
		path, body := c.path, ""
		if path == "" {
			path = "/api/v1/events/exports"
		}
		if c.method == http.MethodPost && path != cancelPath {
			body = exportBody
		}
		w := callExport(t, client, c.method, path, body)
		require.Equal(t, c.code, w.Code, name+": "+w.Body.String())
		require.Contains(t, w.Body.String(), `"code":"`+c.reason+`"`, name)
		require.NotContains(t, w.Body.String(), "chi tiết nội bộ", name)
		require.Empty(t, w.Header().Get("Content-Disposition"), name)
	}
}

// Yêu cầu sai khuôn dừng ở Gateway.
func TestExportRoutesRejectMalformedRequests(t *testing.T) {
	file := "/api/v1/events/exports/" + exportID + "/file"
	for name, request := range map[string][3]string{
		"trường lạ":          {http.MethodPost, "/api/v1/events/exports", strings.Replace(exportBody, "{", `{"limit":1,`, 1)},
		"giờ sai khuôn":      {http.MethodPost, "/api/v1/events/exports", strings.Replace(exportBody, "2026-12-24T08:00:00.005Z", "hôm qua", 1)},
		"tham số lạ khi tạo": {http.MethodPost, "/api/v1/events/exports?format=csv", exportBody},
		"tham số lạ khi xem": {http.MethodGet, "/api/v1/events/exports?owner=all", ""},
		"tham số lạ khi tải": {http.MethodGet, file + "?inline=1", ""},
		"ID không phải UUID": {http.MethodGet, "/api/v1/events/exports/1/file", ""},
		"huỷ ID sai":         {http.MethodPost, "/api/v1/events/exports/1/cancel", ""},
		"huỷ kèm tham số":    {http.MethodPost, "/api/v1/events/exports/" + exportID + "/cancel?force=1", ""},
		"huỷ kèm thân":       {http.MethodPost, "/api/v1/events/exports/" + exportID + "/cancel", `{"all":true}`},
	} {
		client := &exportSearch{}
		w := callExport(t, client, request[0], request[1], request[2])
		require.Equal(t, http.StatusBadRequest, w.Code, name+": "+w.Body.String())
		require.Nil(t, client.created, name)
		require.Nil(t, client.listed, name)
		require.Nil(t, client.download, name)
		require.Nil(t, client.canceled, name)
	}
}
