package apigateway_test

import (
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const (
	commandsPath  = "/api/v1/commands"
	commandBatch  = "7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90"
	commandAgent  = "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05"
	commandAlert  = "9d1c4e0b7a52f36c8e4410d9b7c25a6f03e18b94d7c6a5120f3e9b8d7c6a5e41"
	createCommand = `{"batch_id":"` + commandBatch + `","kind":"scan","agent_ids":["` + commandAgent + `"],
		"scan_mode":"quick","expires_in_seconds":86400,"alert_id":"` + commandAlert + `"}`  // Đúng mẫu LLD 9.3 mục 6.5.
)

// TestCreateCommandsJSON kiểm yêu cầu mẫu của LLD 9.3 mục 6.5 tới Agent Management đúng
// từng trường, danh tính lấy từ phiên đã kiểm, và năm loại kết quả ra JSON với giá trị
// vắng là null.
func TestCreateCommandsJSON(t *testing.T) {
	client := &commandClient{created: &am.CreateScanCommandsResponse{Targets: []*am.CommandTarget{
		{AgentId: commandAgent, Hostname: "KT-05", Result: "created", CommandId: sampleCommandID, MachineId: sampleMachineID},
		{AgentId: "a1", Hostname: "KT-06", Result: "existing", CommandId: "c2", MachineId: "m2"},
		{AgentId: "a2", Hostname: "KT-07", Result: "unsupported", MachineId: "m3"},
		{AgentId: "a3", Hostname: "KT-08", Result: "agent_ended", MachineId: "m4", EndedReason: "replaced"},
		{AgentId: "a4", Result: "out_of_scope"},
	}}}
	w := commandDo(t, client, http.MethodPost, commandsPath, "commands.write", createCommand)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"batch_id":"`+commandBatch+`","targets":[
		{"agent_id":"`+commandAgent+`","hostname":"KT-05","result":"created","command_id":"`+sampleCommandID+`","machine_id":"`+sampleMachineID+`","ended_reason":null},
		{"agent_id":"a1","hostname":"KT-06","result":"existing","command_id":"c2","machine_id":"m2","ended_reason":null},
		{"agent_id":"a2","hostname":"KT-07","result":"unsupported","command_id":null,"machine_id":"m3","ended_reason":null},
		{"agent_id":"a3","hostname":"KT-08","result":"agent_ended","command_id":null,"machine_id":"m4","ended_reason":"replaced"},
		{"agent_id":"a4","hostname":null,"result":"out_of_scope","command_id":null,"machine_id":null,"ended_reason":null}]}`, w.Body.String())

	alert, err := hex.DecodeString(commandAlert)
	require.NoError(t, err)
	want := &am.CreateScanCommandsRequest{
		Actor: &am.AdminActor{
			UserId: "8767b332-a783-46d3-a8b8-1a2755469109", Role: "soc_analyst", Ip: "192.0.2.1",
			GroupIds: []string{"fa20ef1f-b339-4a30-a6bf-674c8416b2e2"},
		},
		BatchId: commandBatch, AgentIds: []string{commandAgent},
		ScanMode: uplink.ScanMode_SCAN_MODE_QUICK, ExpiresInSeconds: 86400, AlertId: alert,
	}
	require.True(t, proto.Equal(want, client.create), client.create)

	// Từ trang Máy: không có cảnh báo, quét toàn bộ, hạn dài nhất.
	w = commandDo(t, client, http.MethodPost, commandsPath, "commands.write", strings.NewReplacer(
		`"`+commandAlert+`"`, "null", `"quick"`, `"full"`, "86400", "604800").Replace(createCommand))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Empty(t, client.create.GetAlertId())
	require.Equal(t, uplink.ScanMode_SCAN_MODE_FULL, client.create.GetScanMode())
	require.EqualValues(t, 604800, client.create.GetExpiresInSeconds())
}

// TestCreateCommandsRefusesBadInput kiểm yêu cầu sai khuôn dừng ngay ở Gateway với 400,
// không tạo lệnh nào.
func TestCreateCommandsRefusesBadInput(t *testing.T) {
	replace := func(old, new string) string { return strings.Replace(createCommand, old, new, 1) }
	for _, tt := range []struct {
		name, body string
	}{
		{"không phải JSON", "quét"},
		{"thân rỗng", ""},
		{"null", "null"},
		{"trường lạ", replace(`"kind"`, `"force":true,"kind"`)},
		{"thiếu batch_id", replace(`"batch_id":"`+commandBatch+`",`, "")},
		{"batch_id sai dạng", replace(commandBatch, "7f3a")},
		{"batch_id toàn số 0", replace(commandBatch, "00000000-0000-0000-0000-000000000000")},
		{"batch_id có ngoặc", replace(commandBatch, "{"+commandBatch+"}")},
		{"loại lệnh lạ", replace(`"kind":"scan"`, `"kind":"restore_file"`)},
		{"thiếu loại lệnh", replace(`"kind":"scan",`, "")},
		{"không có bản cài nào", replace(`"`+commandAgent+`"`, "")},
		{"ID bản cài sai dạng", replace(commandAgent, "KT-05")},
		{"bản cài trùng nhau", replace(`"`+commandAgent+`"`, `"`+commandAgent+`","`+commandAgent+`"`)},
		{"bản cài trùng nhau, khác chữ hoa", replace(`"`+commandAgent+`"`, `"`+commandAgent+`","`+strings.ToUpper(commandAgent)+`"`)},
		{"kiểu quét lạ", replace(`"quick"`, `"deep"`)},
		{"thiếu kiểu quét", replace(`"scan_mode":"quick",`, "")},
		{"hạn dưới 1 giờ", replace("86400", "3599")},
		{"hạn quá 7 ngày", replace("86400", "604801")},
		{"thiếu hạn", replace(`"expires_in_seconds":86400,`, "")},
		{"hạn không phải số nguyên", replace("86400", "3600.5")},
		{"mã cảnh báo sai dạng", replace(commandAlert, "9d1c")},
		{"mã cảnh báo rỗng", replace(commandAlert, "")},
		{"thân quá 64 KiB", createCommand + strings.Repeat(" ", 64<<10)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &commandClient{}
			w := commandDo(t, client, http.MethodPost, commandsPath, "commands.write", tt.body)
			require.Equal(t, http.StatusBadRequest, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), `"code":"INVALID_REQUEST"`)
			require.Nil(t, client.create)
		})
	}

	client := &commandClient{}
	w := commandDo(t, client, http.MethodPost, commandsPath+"?dry_run=true", "commands.write", createCommand)
	require.Equal(t, http.StatusBadRequest, w.Code, "tham số trên địa chỉ không có nghĩa gì ở tuyến này")
	require.Nil(t, client.create)
}

// TestCreateCommandsTargetLimit kiểm trần 100 bản cài (Q13): 100 thì đi tiếp, quá thì nhận
// đúng mã của nó chứ không phải lỗi khuôn dạng, kể cả khi chọn nhầm vài trăm Máy.
func TestCreateCommandsTargetLimit(t *testing.T) {
	body := func(count int) string {
		ids := make([]string, count)
		for i := range ids {
			ids[i] = fmt.Sprintf("0b9e6c1e-52a0-4c58-8a53-%012x", i)
		}
		return strings.Replace(createCommand, commandAgent, strings.Join(ids, `","`), 1)
	}

	client := &commandClient{created: &am.CreateScanCommandsResponse{}}
	w := commandDo(t, client, http.MethodPost, commandsPath, "commands.write", body(100))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Len(t, client.create.GetAgentIds(), 100)

	for _, count := range []int{101, 300} {
		client := &commandClient{}
		w := commandDo(t, client, http.MethodPost, commandsPath, "commands.write", body(count))
		require.Equal(t, http.StatusBadRequest, w.Code, count)
		require.Contains(t, w.Body.String(), `"code":"COMMAND_TOO_MANY_TARGETS"`, count)
		require.Nil(t, client.create, count)
	}
}

// TestCreateCommandsErrors kiểm lỗi của Agent Management ra đúng mã HTTP và mã lỗi của LLD
// 9.3 mục 6.5, và lời nội bộ không lọt ra ngoài.
func TestCreateCommandsErrors(t *testing.T) {
	const domain = "agentmanagement.edr"
	for _, tt := range []struct {
		name string
		err  error
		code int
		body string
	}{
		{"sai khuôn", rpcerr.New(codes.InvalidArgument, domain, "INVALID_REQUEST", "bí mật"), http.StatusBadRequest, "INVALID_REQUEST"},
		{"quá trần", rpcerr.New(codes.InvalidArgument, domain, "COMMAND_TOO_MANY_TARGETS", "bí mật"), http.StatusBadRequest, "COMMAND_TOO_MANY_TARGETS"},
		{"sai vai trò", rpcerr.New(codes.PermissionDenied, domain, "FORBIDDEN", "bí mật"), http.StatusForbidden, "FORBIDDEN"},
		{"đợt lệnh đã dùng", rpcerr.New(codes.AlreadyExists, domain, "COMMAND_BATCH_CONFLICT", "bí mật"), http.StatusConflict, "COMMAND_BATCH_CONFLICT"},
		{"kiểm toán không ghi được", rpcerr.New(codes.Unavailable, domain, "SERVICE_UNAVAILABLE", "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"Agent Management dừng", status.Error(codes.Unavailable, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"quá hạn RPC", status.Error(codes.DeadlineExceeded, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"mTLS bị từ chối", status.Error(codes.PermissionDenied, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
		{"Agent Management bản cũ", status.Error(codes.Unimplemented, "bí mật"), http.StatusServiceUnavailable, "TEMPORARILY_UNAVAILABLE"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := commandDo(t, &commandClient{err: tt.err}, http.MethodPost, commandsPath, "commands.write", createCommand)
			requireCommandError(t, w, tt.code, tt.body)
		})
	}
}

// TestCreateCommandsNeedsPermission kiểm Read-only gọi thẳng API nhận 403 và Agent
// Management không nhận gì (LLD 9.3 mục 8).
func TestCreateCommandsNeedsPermission(t *testing.T) {
	client := &commandClient{}
	auth := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_FORBIDDEN, role: "read_only", action: "commands.write"}
	w := commandDoAs(t, auth, client, http.MethodPost, commandsPath, createCommand)
	requireCommandError(t, w, http.StatusForbidden, "FORBIDDEN")
	require.Nil(t, client.create)
}
