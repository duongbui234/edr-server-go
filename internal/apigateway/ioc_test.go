package apigateway_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// iocClient giả Detection engine cho các tuyến IoC: ghi lại yêu cầu cuối và trả câu trả
// lời đặt sẵn.
type iocClient struct {
	dev1.DetectionEngineServiceClient                              // Nhúng để RPC khác vẫn thoả interface.
	imported                          *dev1.ImportIocListRequest   // Yêu cầu nhập gần nhất; nil là chưa gọi.
	asked                             *dev1.ListIocEntriesRequest  // Yêu cầu trang IoC gần nhất.
	result                            *dev1.ImportIocListResponse  // Phản hồi của lần nhập.
	entries                           *dev1.ListIocEntriesResponse // Trang IoC trả về.
	err                               error                        // Lỗi trả thay cho phản hồi, nếu có.

	revoked          *dev1.RevokeIocRequest          // Yêu cầu thu hồi gần nhất.
	listedExclusions *dev1.ListIocExclusionsRequest  // Yêu cầu đọc danh sách loại trừ gần nhất.
	excluded         *dev1.AddIocExclusionRequest    // Yêu cầu loại trừ gần nhất.
	unexcluded       *dev1.RemoveIocExclusionRequest // Yêu cầu bỏ loại trừ gần nhất.
	deleted          *dev1.DeleteIocListRequest      // Yêu cầu xoá danh sách gần nhất.
}

// exclusion là dòng loại trừ mà client giả trả.
var exclusion = &dev1.IocExclusion{
	Value: "2001:db8::1", Kind: "ip", Reason: "máy của đội", CreatedBy: "lan",
	CreatedAt: timestamppb.New(time.Date(2026, 12, 24, 1, 2, 3, 0, time.UTC)),
}

// RevokeIoc lưu yêu cầu, trả 2 danh sách hoặc err đã đặt.
func (c *iocClient) RevokeIoc(_ context.Context, in *dev1.RevokeIocRequest, _ ...grpc.CallOption) (*dev1.RevokeIocResponse, error) {
	c.revoked = in
	return &dev1.RevokeIocResponse{Lists: 2}, c.err
}

// ListIocExclusions lưu yêu cầu, trả một dòng.
func (c *iocClient) ListIocExclusions(_ context.Context, in *dev1.ListIocExclusionsRequest, _ ...grpc.CallOption) (*dev1.ListIocExclusionsResponse, error) {
	c.listedExclusions = in
	return &dev1.ListIocExclusionsResponse{Exclusions: []*dev1.IocExclusion{exclusion}}, c.err
}

// AddIocExclusion lưu yêu cầu, trả dòng vừa thêm.
func (c *iocClient) AddIocExclusion(_ context.Context, in *dev1.AddIocExclusionRequest, _ ...grpc.CallOption) (*dev1.AddIocExclusionResponse, error) {
	c.excluded = in
	return &dev1.AddIocExclusionResponse{Exclusion: exclusion}, c.err
}

// RemoveIocExclusion lưu yêu cầu, trả một việc đối chiếu lùi.
func (c *iocClient) RemoveIocExclusion(_ context.Context, in *dev1.RemoveIocExclusionRequest, _ ...grpc.CallOption) (*dev1.RemoveIocExclusionResponse, error) {
	c.unexcluded = in
	return &dev1.RemoveIocExclusionResponse{ScanId: ruleID}, c.err
}

// DeleteIocList lưu yêu cầu rồi trả err đã đặt.
func (c *iocClient) DeleteIocList(_ context.Context, in *dev1.DeleteIocListRequest, _ ...grpc.CallOption) (*dev1.DeleteIocListResponse, error) {
	c.deleted = in
	return &dev1.DeleteIocListResponse{}, c.err
}

// ImportIocList lưu yêu cầu rồi trả result và err đã đặt.
func (c *iocClient) ImportIocList(_ context.Context, in *dev1.ImportIocListRequest, _ ...grpc.CallOption) (*dev1.ImportIocListResponse, error) {
	c.imported = in
	return c.result, c.err
}

// ListIocLists trả một danh sách cố định.
func (c *iocClient) ListIocLists(context.Context, *dev1.ListIocListsRequest, ...grpc.CallOption) (*dev1.ListIocListsResponse, error) {
	return &dev1.ListIocListsResponse{Lists: []*dev1.IocList{{
		ListId: ruleID, Name: "Nguồn A", Revision: 2, FileName: "a.csv", ImportedBy: "lan",
		ImportedAt: timestamppb.New(time.Date(2026, 12, 24, 1, 2, 3, 0, time.UTC)), Active: 4, Expired: 1, Revoked: 2, Excluded: 3,
		RetroRemainingSeconds: 86400, RetroIncomplete: true,
	}, {
		// Danh sách của một nguồn TAXII: cột của tệp để giá trị giữ chỗ (06.17 mục 20).
		ListId: sourceListID, Name: "CERT-A", Revision: 7, ImportedBy: "integration-service",
		ImportedAt: timestamppb.New(time.Date(2026, 12, 28, 1, 0, 0, 0, time.UTC)), Active: 9, SourceId: sourceID,
	}}}, c.err
}

// ListIocEntries lưu yêu cầu rồi trả entries và err đã đặt.
func (c *iocClient) ListIocEntries(_ context.Context, in *dev1.ListIocEntriesRequest, _ ...grpc.CallOption) (*dev1.ListIocEntriesResponse, error) {
	c.asked = in
	return c.entries, c.err
}

// iocDo gửi một yêu cầu qua Gateway cho phép action. body rỗng là không có thân.
func iocDo(t *testing.T, client *iocClient, method, action, path, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	handler := iocGateway(t, client, action)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

// iocGateway dựng Gateway với một phiên được phép làm action, gọi vào client. Dùng khi một bài cần
// nhiều yêu cầu cùng lúc trên cùng một tiến trình.
func iocGateway(t *testing.T, client *iocClient, action string) http.Handler {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "soc_analyst", action: action}
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, apigateway.WithDetectionEngine(client))
	require.NoError(t, err)
	return handler
}

// serveIoc gửi một lượt nhập POST với thân body và trả phản hồi. Không dùng t nên gọi được từ
// goroutine khác.
func serveIoc(handler http.Handler, path, contentType string, body io.Reader) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, body)
	req.Header.Set("Content-Type", contentType)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

// gatedBody là thân yêu cầu gửi chậm: lần đọc đầu báo entered rồi chờ release.
type gatedBody struct {
	entered chan struct{}   // Đóng ở lần đọc đầu.
	release chan struct{}   // Bài đóng kênh này để thân chảy tiếp.
	once    sync.Once       // Chỉ báo entered một lần.
	rest    *strings.Reader // Nội dung thân.
}

// Read hiện thực io.Reader.
func (b *gatedBody) Read(p []byte) (int, error) {
	b.once.Do(func() { close(b.entered) })
	<-b.release
	return b.rest.Read(p)
}

// sourceID và sourceListID là nguồn TAXII giả và danh sách của nó trong fake ListIocLists.
const (
	sourceID     = "0192f000-0000-7000-8000-0000000000aa"
	sourceListID = "0192f000-0000-7000-8000-0000000000bb"
)

const importPath = "/api/v1/ioc/imports?list=Ngu%E1%BB%93n+A&file=a.csv&revision=2&dry_run=true"

// Hai tuyến đọc trả JSON đúng khuôn Console đọc và chuyển đúng bộ lọc.
func TestIocReadRoutes(t *testing.T) {
	client := &iocClient{entries: &dev1.ListIocEntriesResponse{NextCursor: "trang-2", Entries: []*dev1.IocEntry{{
		ListId: ruleID, ListName: "Nguồn A", Value: "203.0.113.10", Kind: "ip", SeverityId: 3, Description: "C2",
		ExpiresAt:   timestamppb.New(time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)),
		AddedAt:     timestamppb.New(time.Date(2026, 12, 24, 0, 0, 0, 0, time.UTC)),
		State:       dev1.IocState_IOC_STATE_ACTIVE,
		LastMatchAt: timestamppb.New(time.Date(2026, 12, 24, 3, 4, 5, 0, time.UTC)),
	}}}}

	w := iocDo(t, client, http.MethodGet, "ioc.read", "/api/v1/ioc/lists", "", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"items":[{"list_id":"`+ruleID+`","name":"Nguồn A","revision":2,"file_name":"a.csv","imported_by":"lan",
		"imported_at":"2026-12-24T01:02:03.000Z","active":4,"expired":1,"revoked":2,"excluded":3,"retro_remaining_seconds":86400,"retro_incomplete":true,
		"source_id":""},
		{"list_id":"`+sourceListID+`","name":"CERT-A","revision":7,"file_name":"","imported_by":"integration-service",
		"imported_at":"2026-12-28T01:00:00.000Z","active":9,"expired":0,"revoked":0,"excluded":0,"retro_remaining_seconds":0,"retro_incomplete":false,
		"source_id":"`+sourceID+`"}]}`, w.Body.String())

	w = iocDo(t, client, http.MethodGet, "ioc.read", "/api/v1/ioc/entries?list_id="+ruleID+"&kind=ip&state=active&q=203&limit=10&cursor=abc", "", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"next_cursor":"trang-2","items":[{"list_id":"`+ruleID+`","list_name":"Nguồn A","value":"203.0.113.10","kind":"ip",
		"severity_id":3,"description":"C2","expires_at":"2027-01-01T00:00:00.000Z","added_at":"2026-12-24T00:00:00.000Z",
		"state":"active","revoked_by":"","revoke_reason":"","revoked_at":null,"last_match_at":"2026-12-24T03:04:05.000Z","source_id":""}]}`, w.Body.String())
	require.Equal(t, ruleID, client.asked.GetListId())
	require.Equal(t, "ip", client.asked.GetKind())
	require.Equal(t, dev1.IocState_IOC_STATE_ACTIVE, client.asked.GetState())
	require.Equal(t, "203", client.asked.GetQ())
	require.EqualValues(t, 10, client.asked.GetLimit())
	require.Equal(t, "abc", client.asked.GetCursor())

	// value đi từ cảnh báo tới đúng IoC của nó. IoC chưa khớp lần nào thì last_match_at là null.
	// Dòng thuộc danh sách của một nguồn mang ID nguồn, để hộp thoại nói đúng phạm vi thu hồi.
	client.entries.Entries[0].LastMatchAt, client.entries.Entries[0].SourceId = nil, sourceID
	w = iocDo(t, client, http.MethodGet, "ioc.read", "/api/v1/ioc/entries?value=203.0.113.10", "", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "203.0.113.10", client.asked.GetValue())
	require.Contains(t, w.Body.String(), `"last_match_at":null`)
	require.Contains(t, w.Body.String(), `"source_id":"`+sourceID+`"`)

	for _, bad := range []string{"?state=gone", "?limit=0", "?limit=x", "?unknown=1", "?kind=ip&kind=md5", "?q=", "?value=", "?q=%ff", "?value=a%00b"} {
		client.asked = nil
		w = iocDo(t, client, http.MethodGet, "ioc.read", "/api/v1/ioc/entries"+bad, "", "")
		require.Equal(t, http.StatusBadRequest, w.Code, bad)
		require.Nil(t, client.asked, bad)
	}
	w = iocDo(t, client, http.MethodGet, "ioc.read", "/api/v1/ioc/lists?x=1", "", "")
	require.Equal(t, http.StatusBadRequest, w.Code)
}

// Tuyến nhập chuyển nguyên tệp và tham số, trả kết quả, lỗi của tệp và từng lỗi với mã cố
// định.
func TestIocImportRoute(t *testing.T) {
	const csv = "value\n203.0.113.10\n"
	client := &iocClient{result: &dev1.ImportIocListResponse{
		Summary: &dev1.IocImportSummary{Added: 1, ActiveTotal: 1},
	}}

	w := iocDo(t, client, http.MethodPost, "ioc.write", importPath, "text/csv; charset=utf-8", csv)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"committed":false,"list_id":"","scan_id":"","summary":{"added":1,"kept":0,"removed":0,"revived":0,
		"duplicated":0,"expired":0,"excluded":0,"active_total":1,"ignored_columns":[],"indicators":0,"other_objects":0,"skipped":[]},
		"skipped_examples":[]}`, w.Body.String())
	require.Equal(t, "Nguồn A", client.imported.GetListName())
	require.Equal(t, "a.csv", client.imported.GetFileName())
	require.Equal(t, []byte(csv), client.imported.GetContent())
	require.EqualValues(t, 2, client.imported.GetExpectedRevision())
	require.True(t, client.imported.GetDryRun())
	require.NotEmpty(t, client.imported.GetRequestId())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.imported.GetActor().GetUserId())

	client.result = &dev1.ImportIocListResponse{ErrorCount: 101, Errors: []*dev1.IocFileError{{Line: 3, Column: "value", Code: "IP_INTERNAL", Value: "10.0.0.8"}}}
	w = iocDo(t, client, http.MethodPost, "ioc.write", importPath, "text/csv", csv)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"code":"IOC_FILE_INVALID"`)
	require.Contains(t, w.Body.String(), `"error_count":101,"errors":[{"line":3,"column":"value","code":"IP_INTERNAL","value":"10.0.0.8"}]`)

	limit, err := status.New(codes.FailedPrecondition, "nội bộ").WithDetails(&errdetails.ErrorInfo{
		Reason: "IOC_LIMIT", Domain: "detection-engine.edr", Metadata: map[string]string{"active": "50000", "adding": "1"},
	})
	require.NoError(t, err)
	for _, tt := range []struct {
		name string
		err  error
		code int
		want string
	}{
		{"người khác vừa nhập", rpcerr.New(codes.Aborted, "detection-engine.edr", "IOC_LIST_CHANGED", "nội bộ"), http.StatusConflict, `"code":"IOC_LIST_CHANGED"`},
		{"quá trần", limit.Err(), http.StatusConflict, `"fields":{"active":"50000","adding":"1"}`},
		{"chưa seed", rpcerr.New(codes.Unavailable, "detection-engine.edr", "IOC_NOT_READY", "nội bộ"), http.StatusServiceUnavailable, `"code":"IOC_NOT_READY"`},
		{"sai tham số", status.Error(codes.InvalidArgument, "nội bộ"), http.StatusBadRequest, `"code":"INVALID_REQUEST"`},
		{"lỗi khác", status.Error(codes.Internal, "nội bộ"), http.StatusServiceUnavailable, `"code":"TEMPORARILY_UNAVAILABLE"`},
	} {
		client.err = tt.err
		w = iocDo(t, client, http.MethodPost, "ioc.write", importPath, "text/csv", csv)
		require.Equal(t, tt.code, w.Code, "%s: %s", tt.name, w.Body.String())
		require.Contains(t, w.Body.String(), tt.want, tt.name)
		require.NotContains(t, w.Body.String(), "nội bộ", tt.name)
	}
}

// Tệp STIX đi cùng tuyến với format=stix và thân là JSON; kết quả kèm số bỏ qua và ví dụ.
func TestIocImportRouteSendsStixFiles(t *testing.T) {
	const bundle = `{"type":"bundle","objects":[]}`
	stixPath := strings.Replace(importPath, "a.csv", "a.json", 1) + "&format=stix"
	client := &iocClient{result: &dev1.ImportIocListResponse{
		Summary: &dev1.IocImportSummary{
			Added: 1, ActiveTotal: 1, Indicators: 3, OtherObjects: 2,
			Skipped: []*dev1.IocSkipCount{{Code: "PATTERN_CONDITION", Count: 2}},
		},
		SkippedExamples: []*dev1.IocFileError{{Line: 4, Code: "PATTERN_CONDITION", Value: "[a AND b]"}},
	}}

	w := iocDo(t, client, http.MethodPost, "ioc.write", stixPath, "application/json", bundle)

	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"committed":false,"list_id":"","scan_id":"","summary":{"added":1,"kept":0,"removed":0,"revived":0,
		"duplicated":0,"expired":0,"excluded":0,"active_total":1,"ignored_columns":[],"indicators":3,"other_objects":2,
		"skipped":[{"code":"PATTERN_CONDITION","count":2}]},
		"skipped_examples":[{"line":4,"column":"","code":"PATTERN_CONDITION","value":"[a AND b]"}]}`, w.Body.String())
	require.Equal(t, dev1.IocFileFormat_IOC_FILE_FORMAT_STIX, client.imported.GetFormat())
	require.Equal(t, []byte(bundle), client.imported.GetContent())

	// format=csv viết rõ thì giống không viết.
	w = iocDo(t, client, http.MethodPost, "ioc.write", importPath+"&format=csv", "text/csv", "value\n")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, dev1.IocFileFormat_IOC_FILE_FORMAT_UNSPECIFIED, client.imported.GetFormat())

	// Tệp STIX được lớn hơn trần của CSV.
	w = iocDo(t, client, http.MethodPost, "ioc.write", stixPath, "application/json", strings.Repeat(" ", 16<<20))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Len(t, client.imported.GetContent(), 16<<20)

	// Tệp STIX không dùng được: 422 như CSV, câu không nói về dòng.
	client.result = &dev1.ImportIocListResponse{ErrorCount: 1, Errors: []*dev1.IocFileError{{Code: "STIX_NO_VALUES"}}}
	w = iocDo(t, client, http.MethodPost, "ioc.write", stixPath, "application/json", bundle)
	require.Equal(t, http.StatusUnprocessableEntity, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"message":"Tệp STIX không dùng được nên không nhập gì."`)
	require.Contains(t, w.Body.String(), `"code":"STIX_NO_VALUES"`)

	// Detection engine đang đọc một tệp STIX khác.
	client.err = rpcerr.New(codes.ResourceExhausted, "detection-engine.edr", "IOC_IMPORT_BUSY", "nội bộ")
	w = iocDo(t, client, http.MethodPost, "ioc.write", stixPath, "application/json", bundle)
	require.Equal(t, http.StatusTooManyRequests, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"code":"IOC_IMPORT_BUSY"`)
}

// Gateway chỉ nhận thân một tệp STIX một lúc: lượt thứ hai bị từ chối trước khi thân được đọc.
func TestIocImportRouteReadsOneStixBodyAtATime(t *testing.T) {
	stixPath := strings.Replace(importPath, "a.csv", "a.json", 1) + "&format=stix"
	const bundle = `{"type":"bundle","objects":[]}`
	client := &iocClient{result: &dev1.ImportIocListResponse{Summary: &dev1.IocImportSummary{}}}
	g := iocGateway(t, client, "ioc.write")
	slow := &gatedBody{entered: make(chan struct{}), release: make(chan struct{}), rest: strings.NewReader(bundle)}
	first := make(chan int)
	go func() { first <- serveIoc(g, stixPath, "application/json", slow).Code }()
	<-slow.entered // Lượt đầu đang đọc thân, tức đang giữ chỗ.

	body := strings.NewReader(bundle)
	w := serveIoc(g, stixPath, "application/json", body)

	require.Equal(t, http.StatusTooManyRequests, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"code":"IOC_IMPORT_BUSY"`)
	require.Equal(t, len(bundle), body.Len(), "thân không được đọc")
	// Tệp CSV không chờ chỗ của STIX.
	require.Equal(t, http.StatusOK, serveIoc(g, importPath, "text/csv", strings.NewReader("value\n")).Code)

	close(slow.release)
	require.Equal(t, http.StatusOK, <-first)
	require.Equal(t, http.StatusOK, serveIoc(g, stixPath, "application/json", strings.NewReader(bundle)).Code, "chỗ đã được nhả")
}

// Yêu cầu sai dạng dừng ở Gateway: Detection engine không được gọi.
func TestIocImportRouteRejectsMalformedRequests(t *testing.T) {
	client := &iocClient{}
	for name, tt := range map[string]struct {
		path, contentType, body string
		code                    int
	}{
		"sai kiểu thân":        {importPath, "application/json", "value\n", http.StatusBadRequest},
		"thiếu dry_run":        {"/api/v1/ioc/imports?list=a&file=a.csv&revision=0", "text/csv", "value\n", http.StatusBadRequest},
		"dry_run lạ":           {"/api/v1/ioc/imports?list=a&file=a.csv&revision=0&dry_run=1", "text/csv", "value\n", http.StatusBadRequest},
		"revision âm":          {"/api/v1/ioc/imports?list=a&file=a.csv&revision=-1&dry_run=true", "text/csv", "value\n", http.StatusBadRequest},
		"tham số lạ":           {importPath + "&x=1", "text/csv", "value\n", http.StatusBadRequest},
		"tên danh sách rỗng":   {"/api/v1/ioc/imports?list=&file=a.csv&revision=0&dry_run=true", "text/csv", "value\n", http.StatusBadRequest},
		"tên không phải UTF-8": {"/api/v1/ioc/imports?list=%ff&file=a.csv&revision=0&dry_run=true", "text/csv", "value\n", http.StatusBadRequest},
		"tệp quá 3 MiB":        {importPath, "text/csv", strings.Repeat("a", 3<<20+1), http.StatusRequestEntityTooLarge},
		"định dạng lạ":         {importPath + "&format=xml", "text/csv", "value\n", http.StatusBadRequest},
		"định dạng rỗng":       {importPath + "&format=", "text/csv", "value\n", http.StatusBadRequest},
		"hai định dạng":        {importPath + "&format=csv&format=stix", "text/csv", "value\n", http.StatusBadRequest},
		"STIX gửi là CSV":      {importPath + "&format=stix", "text/csv", "{}", http.StatusBadRequest},
		"STIX quá 16 MiB":      {importPath + "&format=stix", "application/json", strings.Repeat("a", 16<<20+1), http.StatusRequestEntityTooLarge},
	} {
		w := iocDo(t, client, http.MethodPost, "ioc.write", tt.path, tt.contentType, tt.body)
		require.Equal(t, tt.code, w.Code, "%s: %s", name, w.Body.String())
		require.Nil(t, client.imported, name)
	}
}

// Các tuyến thu hồi, loại trừ và xoá chuyển đúng tham số và trả JSON đúng khuôn Console đọc.
func TestIocChangeRoutes(t *testing.T) {
	client := &iocClient{}
	const json = "application/json"

	w := iocDo(t, client, http.MethodPost, "ioc.write", "/api/v1/ioc/revoke", json, `{"value":"203.0.113.10","reason":"báo nhầm"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"lists":2}`, w.Body.String())
	require.Equal(t, "203.0.113.10", client.revoked.GetValue())
	require.Equal(t, "báo nhầm", client.revoked.GetReason())
	require.Empty(t, client.revoked.GetListId(), "bấm từ một cảnh báo: mọi danh sách")
	require.NotEmpty(t, client.revoked.GetRequestId())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.revoked.GetActor().GetUserId())

	// Bấm ở một dòng của trang IoC thì gửi kèm danh sách của dòng đó.
	w = iocDo(t, client, http.MethodPost, "ioc.write", "/api/v1/ioc/revoke", json, `{"value":"203.0.113.10","reason":"báo nhầm","list_id":"`+sourceListID+`"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, sourceListID, client.revoked.GetListId())

	w = iocDo(t, client, http.MethodGet, "ioc.read", "/api/v1/ioc/exclusions?limit=10&cursor=abc", "", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"next_cursor":null,"items":[{"value":"2001:db8::1","kind":"ip","reason":"máy của đội","created_by":"lan",
		"created_at":"2026-12-24T01:02:03.000Z"}]}`, w.Body.String())
	require.EqualValues(t, 10, client.listedExclusions.GetLimit())
	require.Equal(t, "abc", client.listedExclusions.GetCursor())

	w = iocDo(t, client, http.MethodPost, "ioc.write", "/api/v1/ioc/exclusions", json, `{"value":"2001:db8::1","reason":"máy của đội"}`)
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"value":"2001:db8::1"`)
	require.Equal(t, "máy của đội", client.excluded.GetReason())

	// IPv6 đi trong đường dẫn với dấu hai chấm để nguyên: Gateway từ chối đường dẫn mã hoá
	// khác dạng chuẩn, nên Console không được đổi ":" thành "%3A".
	w = iocDo(t, client, http.MethodDelete, "ioc.write", "/api/v1/ioc/exclusions/2001%3Adb8%3A%3A1", json, `{"reason":"đối chiếu lại"}`)
	require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
	require.Nil(t, client.unexcluded)
	w = iocDo(t, client, http.MethodDelete, "ioc.write", "/api/v1/ioc/exclusions/2001:db8::1", json, `{"reason":"đối chiếu lại"}`)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"scan_id":"`+ruleID+`"}`, w.Body.String())
	require.Equal(t, "2001:db8::1", client.unexcluded.GetValue())
	require.Equal(t, "đối chiếu lại", client.unexcluded.GetReason())

	w = iocDo(t, client, http.MethodDelete, "ioc.write", "/api/v1/ioc/lists/"+ruleID, json, `{"revision":3,"reason":"hết dùng"}`)
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	require.Equal(t, ruleID, client.deleted.GetListId())
	require.EqualValues(t, 3, client.deleted.GetExpectedRevision())
	require.Equal(t, "hết dùng", client.deleted.GetReason())

	for name, tt := range map[string]struct {
		method, path, contentType, body string
	}{
		"thu hồi, sai kiểu thân":    {http.MethodPost, "/api/v1/ioc/revoke", "text/plain", `{"value":"a","reason":"b"}`},
		"thu hồi, trường lạ":        {http.MethodPost, "/api/v1/ioc/revoke", json, `{"value":"a","reason":"b","x":1}`},
		"thu hồi, danh sách sai":    {http.MethodPost, "/api/v1/ioc/revoke", json, `{"value":"a","reason":"b","list_id":"CERT-A"}`},
		"loại trừ, có danh sách":    {http.MethodPost, "/api/v1/ioc/exclusions", json, `{"value":"a","reason":"b","list_id":"` + sourceListID + `"}`},
		"thu hồi, có query":         {http.MethodPost, "/api/v1/ioc/revoke?x=1", json, `{"value":"a","reason":"b"}`},
		"loại trừ, không phải JSON": {http.MethodPost, "/api/v1/ioc/exclusions", json, `value=a`},
		"đọc loại trừ, tham số lạ":  {http.MethodGet, "/api/v1/ioc/exclusions?q=a", "", ""},
		"đọc loại trừ, limit sai":   {http.MethodGet, "/api/v1/ioc/exclusions?limit=0", "", ""},
		"xoá, ID không phải UUID":   {http.MethodDelete, "/api/v1/ioc/lists/abc", json, `{"revision":1,"reason":"b"}`},
		"xoá, thiếu revision":       {http.MethodDelete, "/api/v1/ioc/lists/" + ruleID, json, `{"reason":"b"}`},
		"bỏ loại trừ, thiếu thân":   {http.MethodDelete, "/api/v1/ioc/exclusions/a", json, ``},
	} {
		action := "ioc.write"
		if tt.method == http.MethodGet {
			action = "ioc.read"
		}
		fresh := &iocClient{}
		w = iocDo(t, fresh, tt.method, action, tt.path, tt.contentType, tt.body)
		require.Equal(t, http.StatusBadRequest, w.Code, "%s: %s", name, w.Body.String())
		require.True(t, fresh.revoked == nil && fresh.excluded == nil && fresh.unexcluded == nil && fresh.deleted == nil && fresh.listedExclusions == nil, name)
	}
}

// Lỗi của Detection engine ở các tuyến đổi danh sách đi ra với mã cố định, không lộ thông
// điệp nội bộ.
func TestIocChangeRouteErrors(t *testing.T) {
	for _, tt := range []struct {
		code   codes.Code
		reason string
		want   int
	}{
		{codes.NotFound, "IOC_NOT_FOUND", http.StatusNotFound},
		{codes.NotFound, "IOC_LIST_NOT_FOUND", http.StatusNotFound},
		{codes.AlreadyExists, "IOC_ALREADY_EXCLUDED", http.StatusConflict},
		{codes.FailedPrecondition, "IOC_EXCLUSION_LIMIT", http.StatusConflict},
		{codes.Aborted, "IOC_LIST_CHANGED", http.StatusConflict},
		{codes.FailedPrecondition, "IOC_LIST_FROM_SOURCE", http.StatusConflict}, // Nhập đè hay xoá danh sách của nguồn.
	} {
		client := &iocClient{err: rpcerr.New(tt.code, "detection-engine.edr", tt.reason, "nội bộ")}
		w := iocDo(t, client, http.MethodPost, "ioc.write", "/api/v1/ioc/revoke", "application/json", `{"value":"a","reason":"b"}`)
		require.Equal(t, tt.want, w.Code, "%s: %s", tt.reason, w.Body.String())
		require.Contains(t, w.Body.String(), `"code":"`+tt.reason+`"`)
		require.NotContains(t, w.Body.String(), "nội bộ")
	}
}
