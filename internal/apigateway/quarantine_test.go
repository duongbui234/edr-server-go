package apigateway_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// quarantineClient giả đường tệp cách ly của Agent Management: ghi lại yêu cầu cuối, trả câu trả lời đặt sẵn.
type quarantineClient struct {
	in         proto.Message                     // Yêu cầu gần nhất; nil là Gateway chưa gọi.
	items      *am.ListQuarantineItemsResponse   // Trả cho ListQuarantineItems.
	restored   *am.RestoreQuarantineItemResponse // Trả cho RestoreQuarantineItem.
	exceptions *am.ListFileExceptionsResponse    // Trả cho ListFileExceptions.
	err        error                             // Lỗi trả kèm mọi câu trả lời, nếu có.
}

// ListQuarantineItems lưu yêu cầu rồi trả items và err đã đặt.
func (c *quarantineClient) ListQuarantineItems(_ context.Context, in *am.ListQuarantineItemsRequest, _ ...grpc.CallOption) (*am.ListQuarantineItemsResponse, error) {
	c.in = in
	return c.items, c.err
}

// RestoreQuarantineItem lưu yêu cầu rồi trả restored và err đã đặt.
func (c *quarantineClient) RestoreQuarantineItem(_ context.Context, in *am.RestoreQuarantineItemRequest, _ ...grpc.CallOption) (*am.RestoreQuarantineItemResponse, error) {
	c.in = in
	return c.restored, c.err
}

// ListFileExceptions lưu yêu cầu rồi trả exceptions và err đã đặt.
func (c *quarantineClient) ListFileExceptions(_ context.Context, in *am.ListFileExceptionsRequest, _ ...grpc.CallOption) (*am.ListFileExceptionsResponse, error) {
	c.in = in
	return c.exceptions, c.err
}

// RemoveFileException lưu yêu cầu rồi trả phản hồi rỗng và err đã đặt.
func (c *quarantineClient) RemoveFileException(_ context.Context, in *am.RemoveFileExceptionRequest, _ ...grpc.CallOption) (*am.RemoveFileExceptionResponse, error) {
	c.in = in
	return &am.RemoveFileExceptionResponse{}, c.err
}

// quarantineDo gửi một yêu cầu của SOC Analyst mà Identity & Access cho phép làm action. client nil là
// Gateway chưa được gắn đường tệp cách ly.
func quarantineDo(t *testing.T, client am.AgentQuarantineServiceClient, method, path, action, body string) *httptest.ResponseRecorder {
	t.Helper()
	return quarantineDoAs(t, eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "soc_analyst", action: action}, client, method, path, body)
}

// quarantineDoAs như quarantineDo, với quyết định và danh tính do auth trả.
func quarantineDoAs(t *testing.T, auth eventAuth, client am.AgentQuarantineServiceClient, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, apigateway.WithAgentQuarantine(client))
	require.NoError(t, err)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

const (
	quarantinePath = "/api/v1/quarantine"
	exceptionsPath = "/api/v1/file-exceptions"
	sampleItem     = "8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90"
	sampleSHA256   = "5e88abababababababababababababababababababababababababababababab"
	restoreBody    = `{"batch_id":"` + commandBatch + `","agent_id":"` + commandAgent + `","item_id":"` + sampleItem + `",
		"expires_in_seconds":86400,"alert_id":"` + commandAlert + `"}`
	removeBody = `{"agent_id":"` + commandAgent + `","sha256":"` + sampleSHA256 + `"}`
)

// quarantineRoute là một trong bốn tuyến của LLD 9.4 mục 8.4 cùng yêu cầu hợp lệ của nó.
type quarantineRoute struct {
	name, method, path, action, body string
	want                             proto.Message // Yêu cầu gRPC phải tới Agent Management, chưa có actor.
}

var quarantineRoutes = []quarantineRoute{
	{"xem tệp cách ly", http.MethodGet, quarantinePath + "?agent_id=" + commandAgent + "&item_id=" + sampleItem + "&limit=100&cursor=trang-1", "quarantine.read", "",
		&am.ListQuarantineItemsRequest{AgentId: commandAgent, ItemId: sampleItem, Limit: 100, Cursor: "trang-1"}},
	{"khôi phục", http.MethodPost, quarantinePath + "/restore", "quarantine.write", restoreBody,
		&am.RestoreQuarantineItemRequest{BatchId: commandBatch, AgentId: commandAgent, ItemId: sampleItem, ExpiresInSeconds: 86400, AlertId: mustHex(commandAlert)}},
	{"xem ngoại lệ", http.MethodGet, exceptionsPath + "?agent_id=" + commandAgent + "&limit=1&cursor=trang-1", "quarantine.read", "",
		&am.ListFileExceptionsRequest{AgentId: commandAgent, Limit: 1, Cursor: "trang-1"}},
	{"gỡ ngoại lệ", http.MethodPost, exceptionsPath + "/remove", "quarantine.write", removeBody,
		&am.RemoveFileExceptionRequest{AgentId: commandAgent, Sha256: mustHex(sampleSHA256)}},
}

// TestQuarantineRoutesPassRequests kiểm mỗi tuyến chuyển đúng từng trường, với danh tính lấy từ phiên đã kiểm.
func TestQuarantineRoutesPassRequests(t *testing.T) {
	actor := policyActor()
	actor.Role = "soc_analyst"
	for _, route := range quarantineRoutes {
		t.Run(route.name, func(t *testing.T) {
			client := &quarantineClient{restored: &am.RestoreQuarantineItemResponse{CommandId: sampleCommandID}}
			w := quarantineDo(t, client, route.method, route.path, route.action, route.body)
			require.Less(t, w.Code, 300, w.Body.String())
			want := proto.Clone(route.want)
			want.ProtoReflect().Set(want.ProtoReflect().Descriptor().Fields().ByName("actor"), protoValue(actor))
			require.True(t, proto.Equal(want, client.in), "muốn %v, có %v", want, client.in)
		})
	}
	// Không có tham số tuỳ chọn thì để Agent Management dùng mặc định của nó.
	client := &quarantineClient{}
	quarantineDo(t, client, http.MethodGet, quarantinePath+"?agent_id="+strings.ToUpper(commandAgent), "quarantine.read", "")
	require.True(t, proto.Equal(&am.ListQuarantineItemsRequest{Actor: actor, AgentId: commandAgent}, client.in), client.in)
	quarantineDo(t, client, http.MethodPost, quarantinePath+"/restore", "quarantine.write", strings.Replace(restoreBody, `"`+commandAlert+`"`, "null", 1))
	require.Empty(t, client.in.(*am.RestoreQuarantineItemRequest).GetAlertId(), "tạo từ trang Máy thì không có cảnh báo")
}

// TestListQuarantineJSON kiểm khuôn của LLD 9.4 mục 8.4: tệp đủ thông tin và tệp của Agent bản cũ, trong đó
// cỡ 0 là tệp rỗng còn không biết cỡ là null; danh sách trống là mảng rỗng.
func TestListQuarantineJSON(t *testing.T) {
	at := func(hour, minute int) *timestamppb.Timestamp {
		return timestamppb.New(time.Date(2026, 12, 29, hour, minute, 0, 0, time.UTC))
	}
	client := &quarantineClient{items: &am.ListQuarantineItemsResponse{
		Items: []*am.QuarantineItem{
			{ItemId: sampleItem, FileName: "hoadon.dll", Path: `C:\KeToan\bin\hoadon.dll`, Sha256: mustHex(sampleSHA256), DetectionType: "LabTrojan",
				Size: proto.Int64(0), QuarantinedAt: at(5, 30), CommandId: sampleCommandID, CommandState: "pending"},
			{ItemId: "cu-1", FileName: "a.txt", QuarantinedAt: at(5, 0), Gone: true},
		},
		NextCursor: "trang-2", InventoryAt: at(1, 2), Incomplete: true, CanRestore: true,
	}}
	w := quarantineDo(t, client, http.MethodGet, quarantinePath+"?agent_id="+commandAgent, "quarantine.read", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"items":[
		{"item_id":"`+sampleItem+`","file_name":"hoadon.dll","path":"C:\\KeToan\\bin\\hoadon.dll","sha256":"`+sampleSHA256+`","detection_type":"LabTrojan",
		 "size":0,"quarantined_at":"2026-12-29T05:30:00Z","command_id":"`+sampleCommandID+`","command_state":"pending","gone":false},
		{"item_id":"cu-1","file_name":"a.txt","path":null,"sha256":null,"detection_type":null,
		 "size":null,"quarantined_at":"2026-12-29T05:00:00Z","command_id":null,"command_state":null,"gone":true}],
		"next_cursor":"trang-2","inventory_at":"2026-12-29T01:02:00Z","incomplete":true,"can_restore":true}`, w.Body.String())

	w = quarantineDo(t, &quarantineClient{}, http.MethodGet, quarantinePath+"?agent_id="+commandAgent, "quarantine.read", "")
	require.JSONEq(t, `{"items":[],"next_cursor":null,"inventory_at":null,"incomplete":false,"can_restore":false}`, w.Body.String())
}

// TestRestoreQuarantineJSON kiểm lệnh mới và lệnh đang có đều trả 200; phản hồi thiếu mã lệnh là sai hợp đồng nên
// trả 503 thay vì để Console mở một lệnh không có mã.
func TestRestoreQuarantineJSON(t *testing.T) {
	restore := func(out *am.RestoreQuarantineItemResponse) *httptest.ResponseRecorder {
		return quarantineDo(t, &quarantineClient{restored: out}, http.MethodPost, quarantinePath+"/restore", "quarantine.write", restoreBody)
	}
	w := restore(&am.RestoreQuarantineItemResponse{CommandId: sampleCommandID})
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"command_id":"`+sampleCommandID+`","existing":false}`, w.Body.String())
	w = restore(&am.RestoreQuarantineItemResponse{CommandId: sampleCommandID, Existing: true})
	require.JSONEq(t, `{"command_id":"`+sampleCommandID+`","existing":true}`, w.Body.String())
	requireCommandError(t, restore(&am.RestoreQuarantineItemResponse{}), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
}

// TestFileExceptionsJSON kiểm danh sách ngoại lệ, gồm dòng mà lệnh đã xoá theo hạn lưu, và lần gỡ trả 204.
func TestFileExceptionsJSON(t *testing.T) {
	created := timestamppb.New(time.Date(2026, 12, 29, 6, 5, 0, 0, time.UTC))
	client := &quarantineClient{exceptions: &am.ListFileExceptionsResponse{NextCursor: "trang-2", Items: []*am.FileException{
		{Sha256: mustHex(sampleSHA256), FileName: "hoadon.dll", Path: `C:\KeToan\bin\hoadon.dll`, CreatedAt: created, CreatedByName: "lan",
			CommandId: sampleCommandID, CommandState: "unknown"},
		{Sha256: mustHex(sampleSHA256), FileName: "a.txt", CreatedAt: created, CreatedByName: "minh"},
	}}}
	w := quarantineDo(t, client, http.MethodGet, exceptionsPath+"?agent_id="+commandAgent, "quarantine.read", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"items":[
		{"sha256":"`+sampleSHA256+`","file_name":"hoadon.dll","path":"C:\\KeToan\\bin\\hoadon.dll","created_at":"2026-12-29T06:05:00Z",
		 "created_by_name":"lan","command_id":"`+sampleCommandID+`","command_state":"unknown"},
		{"sha256":"`+sampleSHA256+`","file_name":"a.txt","path":null,"created_at":"2026-12-29T06:05:00Z",
		 "created_by_name":"minh","command_id":null,"command_state":null}],"next_cursor":"trang-2"}`, w.Body.String())
	w = quarantineDo(t, &quarantineClient{}, http.MethodGet, exceptionsPath+"?agent_id="+commandAgent, "quarantine.read", "")
	require.JSONEq(t, `{"items":[],"next_cursor":null}`, w.Body.String())

	w = quarantineDo(t, &quarantineClient{}, http.MethodPost, exceptionsPath+"/remove", "quarantine.write", removeBody)
	require.Equal(t, http.StatusNoContent, w.Code)
	require.Empty(t, w.Body.String())
}

// TestQuarantineRoutesRefuseBadInput kiểm yêu cầu sai khuôn dừng ở Gateway với 400, không lệnh hay ngoại lệ
// nào đổi.
func TestQuarantineRoutesRefuseBadInput(t *testing.T) {
	list := quarantinePath + "?agent_id=" + commandAgent
	exceptions := exceptionsPath + "?agent_id=" + commandAgent
	restore := func(old, new string) string { return strings.Replace(restoreBody, old, new, 1) }
	remove := func(old, new string) string { return strings.Replace(removeBody, old, new, 1) }
	for _, tt := range []struct{ name, method, path, action, body string }{
		{"xem thiếu bản cài", http.MethodGet, quarantinePath, "quarantine.read", ""},
		{"xem bản cài sai dạng", http.MethodGet, quarantinePath + "?agent_id=KT-05", "quarantine.read", ""},
		{"xem bản cài toàn số 0", http.MethodGet, quarantinePath + "?agent_id=00000000-0000-0000-0000-000000000000", "quarantine.read", ""},
		{"xem bản cài lặp", http.MethodGet, list + "&agent_id=" + commandAgent, "quarantine.read", ""},
		{"tham số lạ", http.MethodGet, list + "&machine_id=" + sampleMachineID, "quarantine.read", ""},
		{"mã mục rỗng", http.MethodGet, list + "&item_id=", "quarantine.read", ""},
		{"mã mục 129 ký tự", http.MethodGet, list + "&item_id=" + strings.Repeat("a", 129), "quarantine.read", ""},
		{"mã mục có dấu", http.MethodGet, list + "&item_id=m%E1%BB%A5c", "quarantine.read", ""},
		{"mã mục có ký tự điều khiển", http.MethodGet, list + "&item_id=a%0A", "quarantine.read", ""},
		{"limit 0", http.MethodGet, list + "&limit=0", "quarantine.read", ""},
		{"limit 101", http.MethodGet, list + "&limit=101", "quarantine.read", ""},
		{"limit là chữ", http.MethodGet, list + "&limit=x", "quarantine.read", ""},
		{"cursor rỗng", http.MethodGet, list + "&cursor=", "quarantine.read", ""},
		{"cursor không phải UTF-8", http.MethodGet, list + "&cursor=%ff", "quarantine.read", ""},
		{"ngoại lệ thiếu bản cài", http.MethodGet, exceptionsPath, "quarantine.read", ""},
		{"ngoại lệ bản cài sai dạng", http.MethodGet, exceptionsPath + "?agent_id=x", "quarantine.read", ""},
		{"ngoại lệ có tham số lạ", http.MethodGet, exceptions + "&item_id=" + sampleItem, "quarantine.read", ""},
		{"ngoại lệ limit 101", http.MethodGet, exceptions + "&limit=101", "quarantine.read", ""},
		{"khôi phục không có thân", http.MethodPost, quarantinePath + "/restore", "quarantine.write", ""},
		{"khôi phục null", http.MethodPost, quarantinePath + "/restore", "quarantine.write", "null"},
		{"khôi phục có trường lạ", http.MethodPost, quarantinePath + "/restore", "quarantine.write", restore(`"batch_id"`, `"force":true,"batch_id"`)},
		{"khôi phục thiếu mã đợt", http.MethodPost, quarantinePath + "/restore", "quarantine.write", restore(`"batch_id":"`+commandBatch+`",`, "")},
		{"khôi phục bản cài sai dạng", http.MethodPost, quarantinePath + "/restore", "quarantine.write", restore(commandAgent, "KT-05")},
		{"khôi phục bản cài null", http.MethodPost, quarantinePath + "/restore", "quarantine.write", restore(`"`+commandAgent+`"`, "null")},
		{"khôi phục thiếu mục", http.MethodPost, quarantinePath + "/restore", "quarantine.write", restore(`"item_id":"`+sampleItem+`",`, "")},
		{"khôi phục mục có ký tự NUL", http.MethodPost, quarantinePath + "/restore", "quarantine.write", restore(sampleItem, `a\u0000`)},
		{"khôi phục hạn dưới 1 giờ", http.MethodPost, quarantinePath + "/restore", "quarantine.write", restore("86400", "3599")},
		{"khôi phục hạn quá 7 ngày", http.MethodPost, quarantinePath + "/restore", "quarantine.write", restore("86400", "604801")},
		{"khôi phục thiếu hạn", http.MethodPost, quarantinePath + "/restore", "quarantine.write", restore(`"expires_in_seconds":86400,`, "")},
		{"khôi phục mã cảnh báo sai", http.MethodPost, quarantinePath + "/restore", "quarantine.write", restore(commandAlert, "9d1c")},
		{"khôi phục có tham số trên địa chỉ", http.MethodPost, quarantinePath + "/restore?dry_run=true", "quarantine.write", restoreBody},
		{"gỡ thiếu bản cài", http.MethodPost, exceptionsPath + "/remove", "quarantine.write", remove(`"agent_id":"`+commandAgent+`",`, "")},
		{"gỡ thiếu mã băm", http.MethodPost, exceptionsPath + "/remove", "quarantine.write", `{"agent_id":"` + commandAgent + `"}`},
		{"gỡ mã băm 63 ký tự", http.MethodPost, exceptionsPath + "/remove", "quarantine.write", remove(sampleSHA256, sampleSHA256[1:])},
		{"gỡ mã băm chữ hoa", http.MethodPost, exceptionsPath + "/remove", "quarantine.write", remove(sampleSHA256, strings.ToUpper(sampleSHA256))},
		{"gỡ mã băm không phải hex", http.MethodPost, exceptionsPath + "/remove", "quarantine.write", remove(sampleSHA256, strings.Repeat("g", 64))},
		{"gỡ có trường lạ", http.MethodPost, exceptionsPath + "/remove", "quarantine.write", remove(`{`, `{"note":"x",`)},
		{"gỡ có tham số trên địa chỉ", http.MethodPost, exceptionsPath + "/remove?x=1", "quarantine.write", removeBody},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &quarantineClient{}
			requireCommandError(t, quarantineDo(t, client, tt.method, tt.path, tt.action, tt.body), http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.in)
		})
	}
	// Đúng ranh giới thì đi tiếp: mã mục 128 ký tự, kể cả dấu cách và dấu ngã, hai đầu của ASCII in được.
	client := &quarantineClient{}
	w := quarantineDo(t, client, http.MethodGet, list+"&item_id="+strings.Repeat("a", 126)+"%20~", "quarantine.read", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Len(t, client.in.(*am.ListQuarantineItemsRequest).GetItemId(), 128)
}

// TestQuarantineErrorsMapToHTTP kiểm bảng mã lỗi của LLD 9.4 mục 8.4 ở cả bốn tuyến, và lời nội bộ không lọt ra
// ngoài.
func TestQuarantineErrorsMapToHTTP(t *testing.T) {
	const domain = "agentmanagement.edr"
	refused := func(reason string) error { return rpcerr.New(codes.FailedPrecondition, domain, reason, "bí mật") }
	for _, tt := range []struct {
		name string
		err  error
		code int
		body string
	}{
		{"sai khuôn", rpcerr.New(codes.InvalidArgument, domain, "INVALID_REQUEST", "bí mật"), http.StatusBadRequest, "INVALID_REQUEST"},
		{"sai vai trò", rpcerr.New(codes.PermissionDenied, domain, "FORBIDDEN", "bí mật"), http.StatusForbidden, "FORBIDDEN"},
		{"không có hoặc ngoài phạm vi", rpcerr.New(codes.NotFound, domain, "NOT_FOUND", "bí mật"), http.StatusNotFound, "NOT_FOUND"},
		{"đợt lệnh đã dùng", rpcerr.New(codes.AlreadyExists, domain, "COMMAND_BATCH_CONFLICT", "bí mật"), http.StatusConflict, "COMMAND_BATCH_CONFLICT"},
		{"bản cài đã kết thúc", refused("AGENT_ENDED"), http.StatusConflict, "AGENT_ENDED"},
		{"Agent chưa hỗ trợ", refused("AGENT_UNSUPPORTED"), http.StatusConflict, "AGENT_UNSUPPORTED"},
		{"tệp không có mã băm", refused("RESTORE_NO_HASH"), http.StatusConflict, "RESTORE_NO_HASH"},
		{"quá số ngoại lệ", refused("FILE_EXCEPTION_LIMIT"), http.StatusConflict, "FILE_EXCEPTION_LIMIT"},
		{"lý do lạ", refused("LẠ"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"kiểm toán không ghi được", rpcerr.New(codes.Unavailable, domain, "SERVICE_UNAVAILABLE", "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"Agent Management dừng", status.Error(codes.Unavailable, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"quá hạn RPC", status.Error(codes.DeadlineExceeded, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"mTLS bị từ chối", status.Error(codes.PermissionDenied, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"Agent Management bản cũ", status.Error(codes.Unimplemented, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			for _, route := range quarantineRoutes {
				w := quarantineDo(t, &quarantineClient{err: tt.err}, route.method, route.path, route.action, route.body)
				requireCommandError(t, w, tt.code, tt.body)
			}
		})
	}
}

// TestQuarantineRoutesNeedPermissionAndClient kiểm Read-only gọi thẳng tuyến ghi nhận 403, Gateway chưa gắn client
// trả 503, và Identity & Access cấp hành động khác thì Gateway dừng; không ca nào chạm Agent Management.
func TestQuarantineRoutesNeedPermissionAndClient(t *testing.T) {
	for _, route := range quarantineRoutes {
		t.Run(route.name, func(t *testing.T) {
			client := &quarantineClient{}
			denied := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_FORBIDDEN, role: "read_only", action: route.action}
			requireCommandError(t, quarantineDoAs(t, denied, client, route.method, route.path, route.body), http.StatusForbidden, "FORBIDDEN")
			requireCommandError(t, quarantineDo(t, nil, route.method, route.path, route.action, route.body), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
			requireCommandError(t, quarantineDo(t, client, route.method, route.path, "commands.read", route.body), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
			require.GreaterOrEqual(t, quarantineDo(t, client, http.MethodDelete, route.path, route.action, "").Code, 400)
			require.Nil(t, client.in)
		})
	}
}
