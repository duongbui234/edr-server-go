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

// TestMachineUpgradeFieldsAndFilter kiểm phần nâng cấp của danh sách và chi tiết Máy (06.21 mục 12.4): đủ mọi trường, vắng
// thì null, và bộ lọc tới Agent Management nguyên vẹn.
func TestMachineUpgradeFieldsAndFilter(t *testing.T) {
	changed := timestamppb.New(time.Date(2026, 12, 30, 9, 15, 0, 0, time.UTC))
	for _, tt := range []struct {
		name    string
		upgrade *am.MachineUpgrade
		want    string
	}{
		{"lỗi kèm lời của Agent", &am.MachineUpgrade{State: "failed", Target: "1.1.0", Reason: "storage", Detail: "<b>đĩa đầy</b>", ChangedAt: changed, Retryable: true},
			`{"state":"failed","target":"1.1.0","reason":"storage","detail":"<b>đĩa đầy</b>","blocked":null,"changed_at":"2026-12-30T09:15:00Z","retryable":true,"downgrade_confirmed_at":null}`},
		{"đang chờ vì gói không còn", &am.MachineUpgrade{State: "waiting", Target: "1.1.0", Blocked: "package_missing"},
			`{"state":"waiting","target":"1.1.0","reason":null,"detail":null,"blocked":"package_missing","changed_at":null,"retryable":false,"downgrade_confirmed_at":null}`},
		{"cao hơn đích, đã xác nhận hạ", &am.MachineUpgrade{State: "higher", Target: "1.0.0", DowngradeConfirmedAt: changed},
			`{"state":"higher","target":"1.0.0","reason":null,"detail":null,"blocked":null,"changed_at":null,"retryable":false,"downgrade_confirmed_at":"2026-12-30T09:15:00Z"}`},
		{"nhóm không có đích", nil, `null`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			machine := &am.Machine{MachineId: sampleMachineID, Upgrade: tt.upgrade}
			client := &machineClient{page: &am.ListMachinesResponse{Items: []*am.Machine{machine}}, machine: &am.GetMachineResponse{Machine: machine}}
			get := alertGateway(t, "machines.read", nil, client)

			w := get("/api/v1/machines?upgrade_state=failed")
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.Equal(t, "failed", client.list.GetUpgradeState())
			var page struct {
				Items []struct {
					Upgrade json.RawMessage `json:"upgrade"`
				} `json:"items"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
			require.JSONEq(t, tt.want, string(page.Items[0].Upgrade))

			w = get("/api/v1/machines/" + sampleMachineID)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var detail struct {
				Upgrade json.RawMessage `json:"upgrade"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &detail))
			require.JSONEq(t, tt.want, string(detail.Upgrade))
		})
	}
}

// TestMachineContentFieldsAndFilter kiểm bộ nhận diện ở danh sách và chi tiết Máy (06.20 mục 25.3, 28): đủ mọi trường, vắng thì
// null, và bộ lọc tới Agent Management nguyên vẹn.
func TestMachineContentFieldsAndFilter(t *testing.T) {
	for _, tt := range []struct {
		name    string
		content *am.MachineContent
		want    string
	}{
		{"không nạp được bản mới", &am.MachineContent{Version: "1.0.0", State: "failed", Expected: "2.0.0", Failure: "engine", Detail: "<b>tệp hỏng</b>",
			Overdue: true, InTrial: true, ReportedAt: timestamppb.New(time.Date(2026, 12, 30, 9, 15, 0, 0, time.UTC))},
			`{"version":"1.0.0","state":"failed","expected":"2.0.0","failure":"engine","detail":"<b>tệp hỏng</b>","overdue":true,"in_trial":true,"reported_at":"2026-12-30T09:15:00Z"}`},
		{"chưa phát hành bản nào", &am.MachineContent{State: "none"},
			`{"version":null,"state":"none","expected":null,"failure":null,"detail":null,"overdue":false,"in_trial":false,"reported_at":null}`},
		{"Agent Management bản cũ", nil, `null`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			machine := &am.Machine{MachineId: sampleMachineID, Content: tt.content}
			client := &machineClient{page: &am.ListMachinesResponse{Items: []*am.Machine{machine}}, machine: &am.GetMachineResponse{Machine: machine}}
			get := alertGateway(t, "machines.read", nil, client)

			w := get("/api/v1/machines?content_state=behind")
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.Equal(t, "behind", client.list.GetContentState())
			var page struct {
				Items []struct {
					Content json.RawMessage `json:"content"`
				} `json:"items"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
			require.JSONEq(t, tt.want, string(page.Items[0].Content))

			w = get("/api/v1/machines/" + sampleMachineID)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var detail struct {
				Content json.RawMessage `json:"content"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &detail))
			require.JSONEq(t, tt.want, string(detail.Content))
		})
	}
}

// TestMachineProtectionFieldsAndFilter kiểm phần lớp bảo vệ của danh sách và chi tiết Máy (LLD 9.4 mục 21.2): trường vắng
// thì null, Máy chỉ còn lịch sử thì cả khối null, lời của Agent giữ nguyên chữ, và bộ lọc tới Agent Management nguyên vẹn.
func TestMachineProtectionFieldsAndFilter(t *testing.T) {
	at := timestamppb.New(time.Date(2026, 12, 30, 9, 15, 0, 0, time.UTC))
	for _, tt := range []struct {
		name       string
		protection *am.MachineProtection
		want       string
	}{
		{"bị tắt kèm lời của Agent", &am.MachineProtection{State: "off", Reason: "turned_off", Detail: "<b>tắt</b>", Since: at, ReportedAt: at, LastState: "off"},
			`{"state":"off","reason":"turned_off","detail":"<b>tắt</b>","since":"2026-12-30T09:15:00Z","reported_at":"2026-12-30T09:15:00Z","last_state":"off"}`},
		{"chưa từng báo", &am.MachineProtection{State: "unknown"},
			`{"state":"unknown","reason":null,"detail":null,"since":null,"reported_at":null,"last_state":null}`},
		{"chỉ còn lịch sử", nil, `null`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			machine := &am.Machine{MachineId: sampleMachineID, Protection: tt.protection}
			client := &machineClient{page: &am.ListMachinesResponse{Items: []*am.Machine{machine}}, machine: &am.GetMachineResponse{Machine: machine}}
			get := alertGateway(t, "machines.read", nil, client)

			w := get("/api/v1/machines?protection_state=not_on")
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.Equal(t, "not_on", client.list.GetProtectionState())
			var page struct {
				Items []struct {
					Protection json.RawMessage `json:"protection"`
				} `json:"items"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &page))
			require.JSONEq(t, tt.want, string(page.Items[0].Protection))

			w = get("/api/v1/machines/" + sampleMachineID)
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			var detail struct {
				Protection json.RawMessage `json:"protection"`
			}
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &detail))
			require.JSONEq(t, tt.want, string(detail.Protection))
		})
	}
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

// TestListEndedMachines kiểm bộ lọc Đã kết thúc (LLD 9.7 mục 8.4, Đ5): giá trị tới Agent Management nguyên vẹn, và Máy không
// còn Agent hiện hành ra null ở agent_id, connection và policy_state chứ không phải chuỗi rỗng.
func TestListEndedMachines(t *testing.T) {
	client := &machineClient{page: &am.ListMachinesResponse{Items: []*am.Machine{
		{MachineId: sampleMachineID, Hostname: "KT-12", Lifecycle: "unenrolled"},
	}}}
	get := alertGateway(t, "machines.read", nil, client)
	for _, lifecycle := range []string{"ended", "unenrolled", "uninstalled", "active"} {
		w := get("/api/v1/machines?lifecycle=" + lifecycle)
		require.Equal(t, http.StatusOK, w.Code, w.Body.String())
		require.Equal(t, lifecycle, client.list.GetLifecycle())
		var body struct {
			Items []map[string]any `json:"items"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		require.Equal(t, "unenrolled", body.Items[0]["lifecycle"])
		for _, field := range []string{"agent_id", "connection", "policy_state"} {
			require.Contains(t, body.Items[0], field)
			require.Nil(t, body.Items[0][field], field)
		}
	}
}

// TestGetMachineLifecycleFields kiểm hai trường mới của mỗi bản cài (LLD 9.7 mục 8.3, 8.4): đủ mọi trường, vắng thì null,
// chuỗi rỗng thì null; và vòng đời của Máy chỉ còn lịch sử không còn là null.
func TestGetMachineLifecycleFields(t *testing.T) {
	at := func(hour int) *timestamppb.Timestamp {
		return timestamppb.New(time.Date(2027, 1, 4, hour, 0, 0, 0, time.UTC))
	}
	client := &machineClient{machine: &am.GetMachineResponse{
		Machine: &am.Machine{MachineId: sampleMachineID, Lifecycle: "uninstalled"},
		Installations: []*am.MachineInstallation{
			{
				Lifecycle:    "uninstalled",
				Unenrollment: &am.AgentUnenrollment{UnenrolledAt: at(2), UnenrolledByName: "hoa", Reason: "<b>thanh lý</b>"},
				Uninstall: &am.InstallationUninstall{
					CodeAvailability: "available",
					Rotation:         &am.SecretRotation{RequestedAt: at(3), RequestedByName: "minh", Reason: "nghi lộ"},
					LastCode: &am.UninstallCodeRecord{IssuedAt: at(1), ExpiresAt: at(9), IssuedByName: "hoa", Reason: "biên bản 12",
						Status: "voided", VoidedAt: at(3)},
					UsableCodes: 2, UninstalledAt: at(4), Verdict: "voided", SecretDoubtfulSince: at(0),
					QuarantinedFiles: 3, QuarantineIncomplete: true, UsedCodeExpiresAt: at(9), UnverifiedRestoredAt: at(2),
				},
			},
			{Lifecycle: "replaced", Uninstall: &am.InstallationUninstall{
				CodeAvailability: "not_stored", LastCode: &am.UninstallCodeRecord{IssuedAt: at(1), ExpiresAt: at(9), IssuedByName: "hoa", Reason: "x", Status: "usable"},
			}},
			{Lifecycle: "active"}, // Agent Management bản cũ không gửi hai trường này.
		},
	}}
	w := alertGateway(t, "machines.read", nil, client)("/api/v1/machines/" + sampleMachineID)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	var body struct {
		Lifecycle     *string `json:"lifecycle"`
		AgentID       *string `json:"agent_id"`
		Installations []struct {
			Unenrollment json.RawMessage `json:"unenrollment"`
			Uninstall    json.RawMessage `json:"uninstall"`
		} `json:"installations"`
	}
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
	require.Nil(t, body.AgentID)
	require.NotNil(t, body.Lifecycle)
	require.Equal(t, "uninstalled", *body.Lifecycle)
	require.JSONEq(t, `{"unenrolled_at":"2027-01-04T02:00:00Z","unenrolled_by_name":"hoa","reason":"<b>thanh lý</b>"}`, string(body.Installations[0].Unenrollment))
	require.JSONEq(t, `{
		"code_availability":"available",
		"rotation":{"requested_at":"2027-01-04T03:00:00Z","requested_by_name":"minh","reason":"nghi lộ"},
		"last_code":{"issued_at":"2027-01-04T01:00:00Z","expires_at":"2027-01-04T09:00:00Z","issued_by_name":"hoa","reason":"biên bản 12",
			"status":"voided","voided_at":"2027-01-04T03:00:00Z"},
		"usable_codes":2,"uninstalled_at":"2027-01-04T04:00:00Z","verdict":"voided","secret_doubtful_since":"2027-01-04T00:00:00Z",
		"quarantined_files":3,"quarantine_incomplete":true,"used_code_expires_at":"2027-01-04T09:00:00Z","unverified_restored_at":"2027-01-04T02:00:00Z"}`, string(body.Installations[0].Uninstall))
	require.JSONEq(t, `null`, string(body.Installations[1].Unenrollment))
	require.JSONEq(t, `{"code_availability":"not_stored","rotation":null,
		"last_code":{"issued_at":"2027-01-04T01:00:00Z","expires_at":"2027-01-04T09:00:00Z","issued_by_name":"hoa","reason":"x","status":"usable","voided_at":null},
		"usable_codes":0,"uninstalled_at":null,"verdict":null,"secret_doubtful_since":null,"quarantined_files":0,"quarantine_incomplete":false,"used_code_expires_at":null,"unverified_restored_at":null}`,
		string(body.Installations[1].Uninstall))
	require.JSONEq(t, `null`, string(body.Installations[2].Unenrollment))
	require.JSONEq(t, `null`, string(body.Installations[2].Uninstall))
}
