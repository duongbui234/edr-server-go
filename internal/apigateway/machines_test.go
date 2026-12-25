package apigateway_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
)

// TestGetMachineScanFields kiểm hai trường của lệnh quét trong chi tiết Máy (LLD 9.3 mục
// 6.5): có hỗ trợ quét không, và lần quét gần nhất. Agent Management bản cũ không gửi hai
// trường này thì Máy hiện là chưa hỗ trợ và chưa có báo cáo quét.
func TestGetMachineScanFields(t *testing.T) {
	finished := timestamppb.New(time.Date(2026, 12, 25, 7, 41, 52, 0, time.UTC))
	for _, tt := range []struct {
		name     string
		machine  *am.GetMachineResponse
		supports bool
		lastScan string
	}{
		{"quét theo lệnh", &am.GetMachineResponse{Machine: &am.Machine{}, SupportsScan: true, LastScan: &am.LastScan{
			FinishedAt: finished, NumFiles: 48213, NumDetections: 1, Source: "command", CommandId: sampleCommandID,
		}}, true, `{"finished_at":"2026-12-25T07:41:52Z","num_files":48213,"num_detections":1,"source":"command","command_id":"` + sampleCommandID + `"}`},
		{"không có mã lệnh", &am.GetMachineResponse{Machine: &am.Machine{}, SupportsScan: true, LastScan: &am.LastScan{
			FinishedAt: finished, Source: "unknown",
		}}, true, `{"finished_at":"2026-12-25T07:41:52Z","num_files":0,"num_detections":0,"source":"unknown","command_id":null}`},
		{"Agent Management bản cũ", &am.GetMachineResponse{Machine: &am.Machine{}}, false, `null`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			w := alertGateway(t, "machines.read", nil, &machineClient{machine: tt.machine})("/api/v1/machines/" + sampleMachineID)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var body struct {
				SupportsScan *bool           `json:"supports_scan"`
				LastScan     json.RawMessage `json:"last_scan"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.NotNil(t, body.SupportsScan)
			require.Equal(t, tt.supports, *body.SupportsScan)
			require.JSONEq(t, tt.lastScan, string(body.LastScan))
		})
	}
}

// ListMachines lưu yêu cầu rồi trả page và err đã đặt.
func (c *machineClient) ListMachines(_ context.Context, in *am.ListMachinesRequest, _ ...grpc.CallOption) (*am.ListMachinesResponse, error) {
	c.list = in
	return c.page, c.err
}

// TestListMachinesPolicyFilterAndFields kiểm bộ lọc và hai trường policy của danh sách Máy (LLD 9.3 mục 23.3).
// Giá trị của policy_state do Agent Management kiểm; policy_slow chỉ nhận true hoặc false.
func TestListMachinesPolicyFilterAndFields(t *testing.T) {
	client := &machineClient{page: &am.ListMachinesResponse{Items: []*am.Machine{
		{MachineId: sampleMachineID, PolicyState: "pending", PolicySlow: true}, {MachineId: sampleMachineID},
	}}}
	get := alertGateway(t, "machines.read", nil, client)
	w := get("/api/v1/machines?policy_state=pending&policy_slow=true&connection=online")
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, "pending", client.list.GetPolicyState())
	require.True(t, client.list.GetPolicySlow())
	require.Equal(t, "online", client.list.GetConnection())
	var body struct {
		Items []map[string]any `json:"items"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Equal(t, "pending", body.Items[0]["policy_state"])
	require.Equal(t, true, body.Items[0]["policy_slow"])
	require.Contains(t, body.Items[1], "policy_state", "Agent Management bản cũ không gửi trường này")
	require.Nil(t, body.Items[1]["policy_state"])
	require.Equal(t, false, body.Items[1]["policy_slow"])

	require.Equal(t, http.StatusOK, get("/api/v1/machines?policy_slow=false").Code)
	require.False(t, client.list.GetPolicySlow())
	require.Empty(t, client.list.GetPolicyState())
	client.list = nil
	for _, query := range []string{"policy_slow=1", "policy_slow=", "policy_slow=true&policy_slow=true", "policy=pending"} {
		require.Equal(t, http.StatusBadRequest, get("/api/v1/machines?"+query).Code, query)
	}
	require.Nil(t, client.list, "yêu cầu sai không tới Agent Management")
}

// TestGetMachinePolicySections kiểm phần policy của chi tiết Máy: lỗi kèm lý do, mục chưa có báo cáo, và Máy
// chỉ còn lịch sử có mảng rỗng chứ không phải null.
func TestGetMachinePolicySections(t *testing.T) {
	reported := timestamppb.New(time.Date(2026, 12, 28, 7, 32, 26, 0, time.UTC))
	for _, tt := range []struct {
		name     string
		sections []*am.MachinePolicySection
		want     string
	}{
		{"áp không được", []*am.MachinePolicySection{{Section: "scan_schedule", State: "failed", Failure: "storage", Detail: "<b>đĩa đầy</b>", ReportedAt: reported}},
			`[{"section":"scan_schedule","state":"failed","slow":false,"failure":"storage","detail":"<b>đĩa đầy</b>","reported_at":"2026-12-28T07:32:26Z"}]`},
		{"chậm, chưa báo lần nào", []*am.MachinePolicySection{{Section: "scan_schedule", State: "pending", Slow: true}},
			`[{"section":"scan_schedule","state":"pending","slow":true,"failure":null,"detail":null,"reported_at":null}]`},
		{"chỉ còn lịch sử", nil, `[]`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &machineClient{machine: &am.GetMachineResponse{Machine: &am.Machine{}, Policy: tt.sections}}
			w := alertGateway(t, "machines.read", nil, client)("/api/v1/machines/" + sampleMachineID)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var body struct {
				Policy json.RawMessage `json:"policy"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
			require.JSONEq(t, tt.want, string(body.Policy))
		})
	}
}
