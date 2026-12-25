package apigateway_test

import (
	"context"
	"encoding/hex"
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

// commandClient giả đường lệnh của Agent Management: ghi lại yêu cầu cuối của từng RPC và
// trả câu trả lời đặt sẵn.
type commandClient struct {
	am.AgentCommandServiceClient                                // Nhúng để FetchCommands, RPC của Agent Gateway, vẫn thoả interface.
	created                      *am.CreateScanCommandsResponse // Trả cho CreateScanCommands.
	page                         *am.ListCommandsResponse       // Trả cho ListCommands.
	command                      *am.AgentCommand               // Hồ sơ trả cho GetCommand và CancelCommand.
	err                          error                          // Lỗi trả kèm mọi câu trả lời, nếu có.
	create                       *am.CreateScanCommandsRequest  // Yêu cầu tạo gần nhất; nil là Gateway chưa gọi.
	list                         *am.ListCommandsRequest        // Yêu cầu danh sách gần nhất.
	get                          *am.GetCommandRequest          // Yêu cầu chi tiết gần nhất.
	cancel                       *am.CancelCommandRequest       // Yêu cầu huỷ gần nhất.
}

// CreateScanCommands lưu yêu cầu rồi trả created và err đã đặt.
func (c *commandClient) CreateScanCommands(_ context.Context, in *am.CreateScanCommandsRequest, _ ...grpc.CallOption) (*am.CreateScanCommandsResponse, error) {
	c.create = in
	return c.created, c.err
}

// ListCommands lưu yêu cầu rồi trả page và err đã đặt.
func (c *commandClient) ListCommands(_ context.Context, in *am.ListCommandsRequest, _ ...grpc.CallOption) (*am.ListCommandsResponse, error) {
	c.list = in
	return c.page, c.err
}

// GetCommand lưu yêu cầu rồi trả command và err đã đặt.
func (c *commandClient) GetCommand(_ context.Context, in *am.GetCommandRequest, _ ...grpc.CallOption) (*am.GetCommandResponse, error) {
	c.get = in
	return &am.GetCommandResponse{Command: c.command}, c.err
}

// CancelCommand lưu yêu cầu rồi trả command và err đã đặt.
func (c *commandClient) CancelCommand(_ context.Context, in *am.CancelCommandRequest, _ ...grpc.CallOption) (*am.CancelCommandResponse, error) {
	c.cancel = in
	return &am.CancelCommandResponse{Command: c.command}, c.err
}

// commandDo gửi một yêu cầu của SOC Analyst mà Identity & Access cho phép làm action.
// client nil là Gateway chưa được gắn đường lệnh. body rỗng là không có thân.
func commandDo(t *testing.T, client am.AgentCommandServiceClient, method, path, action, body string) *httptest.ResponseRecorder {
	t.Helper()
	return commandDoAs(t, eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "soc_analyst", action: action}, client, method, path, body)
}

// commandDoAs như commandDo, với quyết định và danh tính do auth trả.
func commandDoAs(t *testing.T, auth eventAuth, client am.AgentCommandServiceClient, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, apigateway.WithAgentCommands(client))
	require.NoError(t, err)
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

// requireCommandError kiểm một phản hồi lỗi: mã HTTP, mã lỗi, và lời nội bộ của RPC không
// lọt ra ngoài.
func requireCommandError(t *testing.T, w *httptest.ResponseRecorder, code int, reason string) {
	t.Helper()
	require.Equal(t, code, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"code":"`+reason+`"`)
	require.NotContains(t, w.Body.String(), "bí mật")
}

const (
	sampleCommandID = "c1a7e0d2-3b54-4f1e-9c86-5a2b7d9e4f10"
	sampleMachineID = "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17"
)

// Lệnh mẫu và JSON của nó, chép từ LLD 9.3 mục 6.5. Hai phía viết riêng, nên đổi tên trường
// hay cách ghi giờ ở một phía là test hỏng.
var sampleCommand = &am.AgentCommand{
	CommandId: sampleCommandID, BatchId: commandBatch, Kind: "scan", ScanMode: "quick", State: "succeeded",
	AgentId: commandAgent, MachineId: sampleMachineID, Hostname: "KT-05",
	GroupId: "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11", CreatedByName: "lan",
	CreatedAt:  timestamppb.New(time.Date(2026, 12, 25, 7, 35, 10, 0, time.UTC)),
	ExpiresAt:  timestamppb.New(time.Date(2026, 12, 26, 7, 35, 10, 0, time.UTC)),
	SentAt:     timestamppb.New(time.Date(2026, 12, 25, 7, 35, 10, 0, time.UTC)),
	ReceivedAt: timestamppb.New(time.Date(2026, 12, 25, 7, 35, 10, 0, time.UTC)),
	StartedAt:  timestamppb.New(time.Date(2026, 12, 25, 7, 35, 10, 0, time.UTC)),
	FinishedAt: timestamppb.New(time.Date(2026, 12, 25, 7, 41, 52, 0, time.UTC)),
	EndedAt:    timestamppb.New(time.Date(2026, 12, 25, 7, 41, 52, 0, time.UTC)),
	ScanId:     "S-20261225-0001", NumFiles: proto.Uint64(48213), NumDetections: proto.Uint64(1),
	AlertId:        mustHex(commandAlert),
	LastActivityAt: timestamppb.New(time.Date(2026, 12, 25, 7, 41, 52, 0, time.UTC)),
}

const sampleCommandJSON = `{
	"command_id": "c1a7e0d2-3b54-4f1e-9c86-5a2b7d9e4f10",
	"batch_id": "7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90",
	"kind": "scan", "scan_mode": "quick", "state": "succeeded",
	"agent_id": "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05",
	"machine_id": "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17",
	"hostname": "KT-05", "group_id": "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11",
	"created_by_name": "lan",
	"created_at": "2026-12-25T07:35:10Z", "expires_at": "2026-12-26T07:35:10Z",
	"sent_at": "2026-12-25T07:35:10Z", "received_at": "2026-12-25T07:35:10Z",
	"started_at": "2026-12-25T07:35:10Z", "finished_at": "2026-12-25T07:41:52Z",
	"ended_at": "2026-12-25T07:41:52Z", "last_activity_at": "2026-12-25T07:41:52Z",
	"scan_id": "S-20261225-0001", "num_files": 48213, "num_detections": 1,
	"reason": null, "detail": null, "cancel_reason": null, "cancelled_by_name": null,
	"alert_id": "9d1c4e0b7a52f36c8e4410d9b7c25a6f03e18b94d7c6a5120f3e9b8d7c6a5e41",
	"restore": null
}`

// Lệnh vừa tạo và chưa gửi: mọi mốc và kết quả còn vắng.
var (
	pendingCommand = &am.AgentCommand{
		CommandId: sampleCommandID, BatchId: commandBatch, Kind: "scan", ScanMode: "full", State: "pending",
		AgentId: commandAgent, MachineId: sampleMachineID, Hostname: "KT-05",
		GroupId: "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11", CreatedByName: "lan",
		CreatedAt:      timestamppb.New(time.Date(2026, 12, 25, 7, 35, 10, 0, time.UTC)),
		ExpiresAt:      timestamppb.New(time.Date(2026, 12, 26, 7, 35, 10, 0, time.UTC)),
		LastActivityAt: timestamppb.New(time.Date(2026, 12, 25, 7, 35, 10, 0, time.UTC)),
	}
	pendingCommandJSON = `{
		"command_id": "c1a7e0d2-3b54-4f1e-9c86-5a2b7d9e4f10", "batch_id": "7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90",
		"kind": "scan", "scan_mode": "full", "state": "pending",
		"agent_id": "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05", "machine_id": "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17",
		"hostname": "KT-05", "group_id": "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11", "created_by_name": "lan",
		"created_at": "2026-12-25T07:35:10Z", "expires_at": "2026-12-26T07:35:10Z",
		"sent_at": null, "received_at": null, "started_at": null, "finished_at": null, "ended_at": null,
		"last_activity_at": "2026-12-25T07:35:10Z",
		"scan_id": null, "num_files": null, "num_detections": null,
		"reason": null, "detail": null, "cancel_reason": null, "cancelled_by_name": null, "alert_id": null, "restore": null
	}`

	// Lệnh khôi phục một tệp cách ly (LLD 9.4 mục 8.4): không có kiểu quét, và mang tệp của nó.
	restoreCommand = &am.AgentCommand{
		CommandId: sampleCommandID, BatchId: commandBatch, Kind: "restore", State: "failed",
		AgentId: commandAgent, MachineId: sampleMachineID, Hostname: "KT-05",
		GroupId: "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11", CreatedByName: "lan",
		CreatedAt:      timestamppb.New(time.Date(2026, 12, 29, 6, 5, 0, 0, time.UTC)),
		ExpiresAt:      timestamppb.New(time.Date(2026, 12, 30, 6, 5, 0, 0, time.UTC)),
		LastActivityAt: timestamppb.New(time.Date(2026, 12, 29, 6, 6, 0, 0, time.UTC)),
		Reason:         "path_occupied",
		Restore:        &am.RestoreTarget{ItemId: sampleItem, FileName: "hoadon.dll", Path: `C:\KeToan\bin\hoadon.dll`, Sha256: mustHex(sampleSHA256)},
	}
	restoreCommandJSON = `{
		"command_id": "c1a7e0d2-3b54-4f1e-9c86-5a2b7d9e4f10", "batch_id": "7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90",
		"kind": "restore", "scan_mode": null, "state": "failed",
		"agent_id": "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05", "machine_id": "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17",
		"hostname": "KT-05", "group_id": "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11", "created_by_name": "lan",
		"created_at": "2026-12-29T06:05:00Z", "expires_at": "2026-12-30T06:05:00Z",
		"sent_at": null, "received_at": null, "started_at": null, "finished_at": null, "ended_at": null,
		"last_activity_at": "2026-12-29T06:06:00Z",
		"scan_id": null, "num_files": null, "num_detections": null,
		"reason": "path_occupied", "detail": null, "cancel_reason": null, "cancelled_by_name": null, "alert_id": null,
		"restore": {"item_id": "8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90", "file_name": "hoadon.dll", "path": "C:\\KeToan\\bin\\hoadon.dll",
			"sha256": "5e88abababababababababababababababababababababababababababababab"}
	}`
)

// mustHex đổi 64 ký tự hex của một hằng trong test sang byte; hằng sai thì dừng cả gói test.
func mustHex(text string) []byte {
	data, err := hex.DecodeString(text)
	if err != nil {
		panic(err)
	}
	return data
}

// TestListCommandsJSON kiểm danh sách qua HTTP: khuôn JSON của lệnh đã xong và lệnh chưa
// gửi, mốc trang sau, và danh tính lấy từ phiên đã kiểm.
func TestListCommandsJSON(t *testing.T) {
	client := &commandClient{page: &am.ListCommandsResponse{Items: []*am.AgentCommand{sampleCommand, pendingCommand}, NextCursor: "trang-2"}}
	w := commandDo(t, client, http.MethodGet, commandsPath+"?limit=100&cursor=trang-1", "commands.read", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"items":[`+sampleCommandJSON+`,`+pendingCommandJSON+`],"next_cursor":"trang-2"}`, w.Body.String())
	require.EqualValues(t, 100, client.list.GetLimit())
	require.Equal(t, "trang-1", client.list.GetCursor())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.list.GetActor().GetUserId())
	require.Equal(t, []string{"fa20ef1f-b339-4a30-a6bf-674c8416b2e2"}, client.list.GetActor().GetGroupIds())

	client.page = &am.ListCommandsResponse{}
	w = commandDo(t, client, http.MethodGet, commandsPath, "commands.read", "")
	require.JSONEq(t, `{"items":[],"next_cursor":null}`, w.Body.String())
	client.list.Actor = nil
	require.True(t, proto.Equal(&am.ListCommandsRequest{Kinds: []string{"scan", "restore"}}, client.list), "không lọc gì thì mọi ô trống, và hỏi cả hai loại lệnh")
}

// TestRestoreCommandJSON kiểm lệnh khôi phục ở danh sách, chi tiết và huỷ: kiểu quét là null kể cả khi Agent
// Management gửi kèm một giá trị, và chỗ cũ không biết thì là null.
func TestRestoreCommandJSON(t *testing.T) {
	client := &commandClient{page: &am.ListCommandsResponse{Items: []*am.AgentCommand{restoreCommand, pendingCommand}}, command: restoreCommand}
	w := commandDo(t, client, http.MethodGet, commandsPath, "commands.read", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"items":[`+restoreCommandJSON+`,`+pendingCommandJSON+`],"next_cursor":null}`, w.Body.String())
	w = commandDo(t, client, http.MethodGet, commandsPath+"/"+sampleCommandID, "commands.read", "")
	require.JSONEq(t, restoreCommandJSON, w.Body.String())

	bare := proto.CloneOf(restoreCommand)
	bare.ScanMode, bare.Restore.Path = "quick", ""
	w = commandDo(t, &commandClient{command: bare}, http.MethodPost, commandsPath+"/"+sampleCommandID+"/cancel", "commands.write", "")
	require.JSONEq(t, strings.Replace(restoreCommandJSON, `"path": "C:\\KeToan\\bin\\hoadon.dll"`, `"path": null`, 1), w.Body.String())
}

// TestListCommandsPassesFilters kiểm mọi bộ lọc của LLD 9.3 mục 6.3 tới Agent Management
// đúng trường, đúng giá trị.
func TestListCommandsPassesFilters(t *testing.T) {
	client := &commandClient{page: &am.ListCommandsResponse{}}
	w := commandDo(t, client, http.MethodGet, commandsPath+"?machine_id="+sampleMachineID+"&group_id=6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11"+
		"&states=pending,unknown&created_by_name=Lan+Anh&created_from=2026-12-25T09:00:00%2B07:00&created_to=2026-12-26T00:00:00.000Z"+
		"&batch_id="+commandBatch+"&alert_id="+commandAlert, "commands.read", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	client.list.Actor = nil
	require.True(t, proto.Equal(&am.ListCommandsRequest{
		MachineId: sampleMachineID, GroupId: "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11",
		States: []string{"pending", "unknown"}, CreatedByName: "Lan Anh",
		CreatedFrom: timestamppb.New(time.Date(2026, 12, 25, 2, 0, 0, 0, time.UTC)),
		CreatedTo:   timestamppb.New(time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)),
		BatchId:     commandBatch, AlertId: mustHex(commandAlert),
		Kinds: []string{"scan", "restore"},
	}, client.list), client.list)
}

// TestGetAndCancelCommandJSON kiểm hai tuyến trên một lệnh: cùng khuôn JSON, mã lệnh lấy từ
// đường dẫn.
func TestGetAndCancelCommandJSON(t *testing.T) {
	client := &commandClient{command: sampleCommand}
	w := commandDo(t, client, http.MethodGet, commandsPath+"/"+sampleCommandID, "commands.read", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, sampleCommandJSON, w.Body.String())
	require.Equal(t, sampleCommandID, client.get.GetCommandId())
	require.Equal(t, "soc_analyst", client.get.GetActor().GetRole())

	cancelled := proto.CloneOf(pendingCommand)
	cancelled.State, cancelled.CancelReason, cancelled.CancelledByName = "cancelled", "user", "minh"
	cancelled.EndedAt = timestamppb.New(time.Date(2026, 12, 25, 7, 36, 0, 0, time.UTC))
	client = &commandClient{command: cancelled}
	w = commandDo(t, client, http.MethodPost, commandsPath+"/"+sampleCommandID+"/cancel", "commands.write", "")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, strings.NewReplacer(`"state": "pending"`, `"state": "cancelled"`, `"ended_at": null`, `"ended_at": "2026-12-25T07:36:00Z"`,
		`"cancel_reason": null`, `"cancel_reason": "user"`, `"cancelled_by_name": null`, `"cancelled_by_name": "minh"`).Replace(pendingCommandJSON), w.Body.String())
	require.Equal(t, sampleCommandID, client.cancel.GetCommandId())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.cancel.GetActor().GetUserId())
}

// TestCommandRoutesRefuseBadInput kiểm tham số lạ, lặp, rỗng hay sai kiểu bị trả 400 ngay ở
// Gateway: bỏ qua một bộ lọc gõ sai sẽ cho người xem một danh sách khác thứ họ tưởng.
func TestCommandRoutesRefuseBadInput(t *testing.T) {
	const one = commandsPath + "/" + sampleCommandID
	for _, tt := range []struct{ method, path, action, body string }{
		{http.MethodGet, commandsPath + "?state=pending", "commands.read", ""},
		{http.MethodGet, commandsPath + "?states=", "commands.read", ""},
		{http.MethodGet, commandsPath + "?states=done", "commands.read", ""},
		{http.MethodGet, commandsPath + "?states=pending,", "commands.read", ""},
		{http.MethodGet, commandsPath + "?states=pending,pending", "commands.read", ""},
		{http.MethodGet, commandsPath + "?states=pending&states=sent", "commands.read", ""},
		{http.MethodGet, commandsPath + "?machine_id=KT-05", "commands.read", ""},
		{http.MethodGet, commandsPath + "?group_id=ke-toan", "commands.read", ""},
		{http.MethodGet, commandsPath + "?batch_id=00000000-0000-0000-0000-000000000000", "commands.read", ""},
		{http.MethodGet, commandsPath + "?alert_id=9d1c", "commands.read", ""},
		{http.MethodGet, commandsPath + "?created_by_name=%ff", "commands.read", ""},
		{http.MethodGet, commandsPath + "?created_by_name=" + strings.Repeat("a", 129), "commands.read", ""},
		{http.MethodGet, commandsPath + "?created_from=2026-12-25", "commands.read", ""},
		{http.MethodGet, commandsPath + "?created_to=2026-12-25T00:00:00.000001Z", "commands.read", ""},
		{http.MethodGet, commandsPath + "?kinds=scan", "commands.read", ""},
		{http.MethodGet, commandsPath + "?limit=0", "commands.read", ""},
		{http.MethodGet, commandsPath + "?limit=101", "commands.read", ""},
		{http.MethodGet, commandsPath + "?limit=nhiều", "commands.read", ""},
		{http.MethodGet, commandsPath + "?cursor=", "commands.read", ""},
		{http.MethodGet, commandsPath + "?cursor=%ff", "commands.read", ""},
		{http.MethodGet, commandsPath + "?%zz", "commands.read", ""},
		{http.MethodGet, commandsPath + "/c1", "commands.read", ""},
		{http.MethodGet, one + "?full=true", "commands.read", ""},
		{http.MethodPost, commandsPath + "/c1/cancel", "commands.write", ""},
		{http.MethodPost, one + "/cancel?force=true", "commands.write", ""},
		{http.MethodPost, one + "/cancel", "commands.write", `{"reason":"bấm nhầm"}`},
	} {
		t.Run(tt.method+" "+tt.path+" "+tt.body, func(t *testing.T) {
			client := &commandClient{}
			w := commandDo(t, client, tt.method, tt.path, tt.action, tt.body)
			requireCommandError(t, w, http.StatusBadRequest, "INVALID_REQUEST")
			require.Nil(t, client.list)
			require.Nil(t, client.get)
			require.Nil(t, client.cancel)
		})
	}
}

// TestCommandErrorsMapToHTTP kiểm lỗi của ba tuyến còn lại theo bảng ở LLD 9.3 mục 6.5.
func TestCommandErrorsMapToHTTP(t *testing.T) {
	const domain = "agentmanagement.edr"
	const one = commandsPath + "/" + sampleCommandID
	for _, tt := range []struct {
		name, method, path, action string
		err                        error
		code                       int
		body                       string
	}{
		{"cursor không khớp bộ lọc", http.MethodGet, commandsPath, "commands.read",
			rpcerr.New(codes.InvalidArgument, domain, "INVALID_REQUEST", "bí mật"), http.StatusBadRequest, "INVALID_REQUEST"},
		{"lọc theo nhóm ngoài phạm vi", http.MethodGet, commandsPath, "commands.read",
			rpcerr.New(codes.PermissionDenied, domain, "FORBIDDEN", "bí mật"), http.StatusForbidden, "FORBIDDEN"},
		{"không có hoặc ngoài phạm vi", http.MethodGet, one, "commands.read",
			rpcerr.New(codes.NotFound, domain, "NOT_FOUND", "bí mật"), http.StatusNotFound, "NOT_FOUND"},
		{"huỷ lệnh không có", http.MethodPost, one + "/cancel", "commands.write",
			rpcerr.New(codes.NotFound, domain, "NOT_FOUND", "bí mật"), http.StatusNotFound, "NOT_FOUND"},
		{"huỷ không kịp", http.MethodPost, one + "/cancel", "commands.write",
			rpcerr.New(codes.FailedPrecondition, domain, "COMMAND_ALREADY_SENT", "bí mật"), http.StatusConflict, "COMMAND_ALREADY_SENT"},
		{"huỷ lệnh đã kết thúc", http.MethodPost, one + "/cancel", "commands.write",
			rpcerr.New(codes.FailedPrecondition, domain, "COMMAND_ENDED", "bí mật"), http.StatusConflict, "COMMAND_ENDED"},
		{"huỷ mà kiểm toán không ghi được", http.MethodPost, one + "/cancel", "commands.write",
			rpcerr.New(codes.Unavailable, domain, "SERVICE_UNAVAILABLE", "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"Agent Management dừng", http.MethodGet, one, "commands.read",
			status.Error(codes.Unavailable, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"lý do lạ", http.MethodPost, one + "/cancel", "commands.write",
			rpcerr.New(codes.FailedPrecondition, domain, "COMMAND_FROZEN", "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := commandDo(t, &commandClient{err: tt.err}, tt.method, tt.path, tt.action, "")
			requireCommandError(t, w, tt.code, tt.body)
		})
	}

	t.Run("chưa gắn đường lệnh", func(t *testing.T) {
		requireCommandError(t, commandDo(t, nil, http.MethodGet, commandsPath, "commands.read", ""), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
		requireCommandError(t, commandDo(t, nil, http.MethodPost, commandsPath, "commands.write", createCommand), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
	})
	t.Run("Agent Management trả lệnh rỗng", func(t *testing.T) {
		requireCommandError(t, commandDo(t, &commandClient{}, http.MethodGet, one, "commands.read", ""), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
	})
	t.Run("Identity & Access cấp hành động khác", func(t *testing.T) {
		client := &commandClient{command: sampleCommand}
		requireCommandError(t, commandDo(t, client, http.MethodPost, one+"/cancel", "commands.read", ""), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE")
		require.Nil(t, client.cancel)
	})
}
