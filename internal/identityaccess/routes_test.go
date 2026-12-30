package identityaccess

import (
	"testing"

	"github.com/stretchr/testify/require"
	healthv1 "google.golang.org/grpc/health/grpc_health_v1"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	alerts "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	events "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	integrations "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestWhoReadsAlertsAlsoReadsRules: Alert Management cho mọi người xem được cảnh báo thấy
// luôn cảnh báo tình trạng phát hiện, vì ai xem được cảnh báo cũng xem được luật (06.19 mục
// 6.1). Bảng quyền đổi khác đi thì phải xét lại điều đó.
func TestWhoReadsAlertsAlsoReadsRules(t *testing.T) {
	require.Subset(t, actionRoles[rules.RulesRead], actionRoles[alerts.AlertsRead])
}

// TestGatewayPolicyCoversEveryRPC: RPC một phản hồi lẫn RPC stream đều phải có
// trong bảng quyền mTLS; thiếu thì API Gateway bị từ chối khi chạy thật, mà các
// ca thử qua bufconn không thấy.
func TestGatewayPolicyCoversEveryRPC(t *testing.T) {
	policy := gatewayPolicy()
	prefix := "/" + iam.IdentityAccessService_ServiceDesc.ServiceName + "/"
	want := []string{healthv1.Health_Check_FullMethodName}
	for _, method := range iam.IdentityAccessService_ServiceDesc.Methods {
		want = append(want, prefix+method.MethodName)
	}
	require.NotEmpty(t, iam.IdentityAccessService_ServiceDesc.Streams, "ExportAuditRecords là RPC stream")
	for _, stream := range iam.IdentityAccessService_ServiceDesc.Streams {
		want = append(want, prefix+stream.StreamName)
	}
	require.Len(t, policy, len(want))
	for _, rpc := range want {
		require.Equal(t, []string{mtls.APIGateway}, policy[rpc], rpc)
	}
}

// Read-only xem truy vấn đã lưu và chạy truy vấn chia sẻ, nhưng không lưu, sửa hay xoá
// (LLD 9.9 mục 10).
func TestSavedQueryRoutePermissions(t *testing.T) {
	for route, writes := range map[[2]string]bool{
		{"GET", events.SavedQueriesPath}:  false,
		{"POST", events.SavedQueriesPath}: true,
		{"PUT", events.SavedQueryPath}:    true,
		{"DELETE", events.SavedQueryPath}: true,
	} {
		action, ok := routeAction(route[0], route[1])
		require.True(t, ok, route)
		require.True(t, roleAllowed(contract.RoleAdministrator, action), route)
		require.True(t, roleAllowed(contract.RoleSOCAnalyst, action), route)
		require.Equal(t, !writes, roleAllowed(contract.RoleReadOnly, action), route)
	}
}

// Read-only không tạo, xem hay tải tệp xuất: cả ba tuyến đều mang dữ liệu ra khỏi hệ
// thống (LLD 9.9 mục 10).
func TestExportRoutePermissions(t *testing.T) {
	for _, route := range [][2]string{
		{"GET", events.ExportsPath},
		{"POST", events.ExportsPath},
		{"GET", events.ExportFilePath},
		{"POST", events.ExportCancelPath},
	} {
		action, ok := routeAction(route[0], route[1])
		require.True(t, ok, route)
		require.Equal(t, events.EventsExport, action, route)
		require.True(t, roleAllowed(contract.RoleAdministrator, action), route)
		require.True(t, roleAllowed(contract.RoleSOCAnalyst, action), route)
		require.False(t, roleAllowed(contract.RoleReadOnly, action), route)
	}
}

// Quy tắc email gửi dữ liệu của mọi nhóm tới địa chỉ tuỳ ý, nên cả đọc lẫn ghi chỉ Administrator (06.19 mục 22.3).
// Phạm vi toàn bộ nhóm do Alert Management kiểm thêm.
func TestEmailRuleRoutePermissions(t *testing.T) {
	for _, route := range [][2]string{
		{"GET", alerts.EmailRulesPath},
		{"POST", alerts.EmailRulesPath},
		{"PUT", alerts.EmailRulePath},
		{"DELETE", alerts.EmailRulePath},
		// Lịch sử gửi và tình trạng theo quy tắc cũng mang dữ liệu người nhận (06.22 mục 25.3).
		{"POST", "/api/v1/email-history/search"},
		{"GET", "/api/v1/email-history/{entry_id}"},
		{"GET", "/api/v1/email-history/rule-health"},
	} {
		action, ok := routeAction(route[0], route[1])
		require.True(t, ok, route)
		require.Equal(t, integrations.EmailRulesWrite, action, route)
		require.True(t, roleAllowed(contract.RoleAdministrator, action), route)
		require.False(t, roleAllowed(contract.RoleSOCAnalyst, action), route)
		require.False(t, roleAllowed(contract.RoleReadOnly, action), route)
	}
}

// Read-only xem được danh sách IoC mà không đổi được (06.17 mục 7).
func TestIocRoutePermissions(t *testing.T) {
	for route, writes := range map[[2]string]bool{
		{"GET", rules.IocListsPath}:        false,
		{"GET", rules.IocEntriesPath}:      false,
		{"POST", rules.IocImportsPath}:     true,
		{"POST", rules.IocRevokePath}:      true,
		{"GET", rules.IocExclusionsPath}:   false,
		{"POST", rules.IocExclusionsPath}:  true,
		{"DELETE", rules.IocExclusionPath}: true,
		{"DELETE", rules.IocListPath}:      true,
	} {
		action, ok := routeAction(route[0], route[1])
		require.True(t, ok, route)
		require.True(t, roleAllowed(contract.RoleAdministrator, action), route)
		require.True(t, roleAllowed(contract.RoleSOCAnalyst, action), route)
		require.Equal(t, !writes, roleAllowed(contract.RoleReadOnly, action), route)
	}
}

// Ba vai trò cùng xem cây nhóm, policy và lịch sử; chỉ Administrator sửa cây, sửa policy và chuyển Máy (LLD 9.3
// Đ12, mục 25). Mỗi tuyến phải ra đúng tên hành động đã chốt, vì API Gateway từ chối khi hai bên hiểu khác nhau.
func TestGroupAndPolicyRoutePermissions(t *testing.T) {
	for _, tt := range []struct {
		method, template, action string
		everyone                 bool // Cả ba vai trò; false là chỉ Administrator.
	}{
		{"GET", "/api/v1/agent-groups", "groups.read", true},
		{"GET", "/api/v1/agent-groups/tree", "groups.read", true},
		{"POST", "/api/v1/agent-groups", "groups.write", false},
		{"POST", "/api/v1/agent-groups/{group_id}/rename", "groups.write", false},
		{"POST", "/api/v1/agent-groups/{group_id}/move", "groups.write", false},
		{"POST", "/api/v1/agent-groups/{group_id}/delete", "groups.write", false},
		{"GET", "/api/v1/agent-groups/{group_id}/policy", "policies.read", true},
		{"PUT", "/api/v1/agent-groups/{group_id}/policy", "policies.write", false},
		{"GET", "/api/v1/agent-groups/{group_id}/policy/versions", "policies.read", true},
		{"GET", "/api/v1/agent-groups/{group_id}/policy/versions/{version}", "policies.read", true},
		{"POST", "/api/v1/agent-groups/{group_id}/policy/versions/{version}/restore", "policies.write", false},
		{"POST", "/api/v1/machines/move", "machines.move", false},
	} {
		t.Run(tt.method+" "+tt.template, func(t *testing.T) {
			action, ok := routeAction(tt.method, tt.template)
			require.True(t, ok)
			require.Equal(t, tt.action, action)
			require.True(t, roleAllowed(contract.RoleAdministrator, action))
			require.Equal(t, tt.everyone, roleAllowed(contract.RoleSOCAnalyst, action))
			require.Equal(t, tt.everyone, roleAllowed(contract.RoleReadOnly, action))
		})
	}
}

// Read-only xem lệnh, tệp cách ly và ngoại lệ mà không ra lệnh, khôi phục hay gỡ được (LLD 9.3 mục 8, 9.4 mục 9). Mỗi tuyến phải ra
// đúng tên hành động đã chốt, vì API Gateway từ chối khi hai bên hiểu khác nhau.
func TestCommandRoutePermissions(t *testing.T) {
	for _, tt := range []struct {
		method, template, action string
		readOnly                 bool // Read-only có được làm không.
	}{
		{"POST", "/api/v1/commands", "commands.write", false},
		{"GET", "/api/v1/commands", "commands.read", true},
		{"GET", "/api/v1/commands/{command_id}", "commands.read", true},
		{"POST", "/api/v1/commands/{command_id}/cancel", "commands.write", false},
		{"GET", "/api/v1/quarantine", "quarantine.read", true},
		{"POST", "/api/v1/quarantine/restore", "quarantine.write", false},
		{"GET", "/api/v1/file-exceptions", "quarantine.read", true},
		{"POST", "/api/v1/file-exceptions/remove", "quarantine.write", false},
	} {
		t.Run(tt.method+" "+tt.template, func(t *testing.T) {
			action, ok := routeAction(tt.method, tt.template)
			require.True(t, ok)
			require.Equal(t, tt.action, action)
			require.True(t, roleAllowed(contract.RoleAdministrator, action))
			require.True(t, roleAllowed(contract.RoleSOCAnalyst, action))
			require.Equal(t, tt.readOnly, roleAllowed(contract.RoleReadOnly, action))
		})
	}
}

// Huỷ đăng ký, lấy mã gỡ, cấp lại bí mật (LLD 9.7 mục 9, Q8) và thử lại việc nâng cấp (06.21 mục 13) chỉ dành cho
// Administrator. SOC Analyst và Read-only chỉ xem
// trạng thái, qua machines.read. Mỗi tuyến phải ra đúng tên hành động đã chốt (Đ11), vì API Gateway từ chối khi hai bên hiểu
// khác nhau.
func TestAgentLifecycleRoutePermissions(t *testing.T) {
	const installation = "/api/v1/machines/{machine_id}/agents/{agent_id}"
	for _, tt := range []struct {
		template, action string
	}{
		{installation + "/unenroll", "agents.unenroll"},
		{installation + "/uninstall-codes", "uninstall_codes.write"},
		{installation + "/uninstall-secret/rotate", "uninstall_codes.write"},
		{installation + "/retry-upgrade", "agents.retry_upgrade"},
	} {
		t.Run(tt.template, func(t *testing.T) {
			action, ok := routeAction("POST", tt.template)
			require.True(t, ok)
			require.Equal(t, tt.action, action)
			require.True(t, roleAllowed(contract.RoleAdministrator, action))
			require.False(t, roleAllowed(contract.RoleSOCAnalyst, action))
			require.False(t, roleAllowed(contract.RoleReadOnly, action))
			_, ok = routeAction("GET", tt.template)
			require.False(t, ok, "không có tuyến đọc nào, nhất là để đọc lại mã")
		})
	}
}

// TestIntegrationPermissions: cả ba vai trò xem được tình trạng tích hợp; chỉ
// Administrator xem và sửa cấu hình SIEM hay quy tắc email (06.22 mục 10).
func TestIntegrationPermissions(t *testing.T) {
	action, ok := routeAction("GET", "/api/v1/integrations")
	require.True(t, ok)
	require.Equal(t, "integrations.read", action)
	// Xem, lưu, gửi thử, gửi lại và huỷ gửi lại đều đòi quyền ghi: bảng này quyết định ai làm được.
	for _, route := range []struct{ method, template string }{
		{"GET", "/api/v1/integrations/siem"},
		{"PUT", "/api/v1/integrations/siem"},
		{"POST", "/api/v1/integrations/siem/test"},
		{"POST", "/api/v1/integrations/siem/resends"},
		{"POST", "/api/v1/integrations/siem/resends/{resend_id}/cancel"},
		{"GET", "/api/v1/integrations/smtp"},
		{"PUT", "/api/v1/integrations/smtp"},
		{"POST", "/api/v1/integrations/smtp/test"},
	} {
		action, ok := routeAction(route.method, route.template)
		require.True(t, ok, "%s %s", route.method, route.template)
		require.Equal(t, "integrations.write", action, "%s %s", route.method, route.template)
	}
	for _, tt := range []struct {
		action          string // Tên hành động, đúng chuỗi của LLD.
		analyst, reader bool   // SOC Analyst, Read-only có được làm không; Administrator luôn được.
	}{
		{action: "integrations.read", analyst: true, reader: true},
		{action: "integrations.write"},
		{action: "email_rules.write"},
	} {
		t.Run(tt.action, func(t *testing.T) {
			require.True(t, roleAllowed(contract.RoleAdministrator, tt.action))
			require.Equal(t, tt.analyst, roleAllowed(contract.RoleSOCAnalyst, tt.action))
			require.Equal(t, tt.reader, roleAllowed(contract.RoleReadOnly, tt.action))
		})
	}
}

// TestPackagePermissions: cả ba vai trò xem được kho gói cập nhật; chỉ Administrator nhập
// và xoá (06.20 mục 10, quyết định 13 của Phase 6).
func TestPackagePermissions(t *testing.T) {
	// Phiên bản Agent và Máy lỗi, cùng tiến trình phát hành bộ nhận diện, đọc như kho gói; cho chạy tiếp và mở khoá chỉ
	// Administrator (06.21 mục 13).
	for _, template := range []string{
		"/api/v1/packages", "/api/v1/content-rollout", "/api/v1/content-releases", "/api/v1/content-releases/{release_id}/machines",
		"/api/v1/agent-versions", "/api/v1/agent-versions/{version}/failures",
	} {
		action, ok := routeAction("GET", template)
		require.True(t, ok, template)
		require.Equal(t, "packages.read", action, template)
	}
	for _, path := range []string{"/api/v1/agent-versions/{version}/resume", "/api/v1/agent-upgrades/unlock"} {
		action, ok := routeAction("POST", path)
		require.True(t, ok, path)
		require.Equal(t, "packages.write", action, path)
	}
	for _, route := range [][2]string{ // Xoá gói, và mọi tuyến về lượt nhập gói, kể cả tuyến xem tiến độ.
		{"DELETE", "/api/v1/packages/{package_id}"},
		{"POST", "/api/v1/package-uploads"},
		{"PUT", "/api/v1/package-uploads/{upload_id}/content"},
		{"GET", "/api/v1/package-uploads/{upload_id}"},
		{"POST", "/api/v1/package-uploads/{upload_id}/cancel"},
		{"POST", "/api/v1/content-rollout/release"}, // Phát hành bộ nhận diện (06.20 mục 25.3).
		{"POST", "/api/v1/content-rollout/release-now"},
		{"PUT", "/api/v1/content-rollout/trial"},
		{"POST", "/api/v1/content-releases/{release_id}/continue"},
		{"POST", "/api/v1/content-releases/{release_id}/drop"},
		{"POST", "/api/v1/content-releases/{release_id}/pause"}, // Tạm dừng, Chạy tiếp, Quay lại (06.20 mục 27.2).
		{"POST", "/api/v1/content-releases/{release_id}/resume"},
		{"POST", "/api/v1/content-releases/{release_id}/return"},
	} {
		action, ok := routeAction(route[0], route[1])
		require.True(t, ok, route)
		require.Equal(t, "packages.write", action, route)
	}
	for _, tt := range []struct {
		action          string // Tên hành động, đúng chuỗi của LLD.
		analyst, reader bool   // SOC Analyst, Read-only có được làm không; Administrator luôn được.
	}{
		{action: "packages.read", analyst: true, reader: true},
		{action: "packages.write"},
	} {
		t.Run(tt.action, func(t *testing.T) {
			require.True(t, roleAllowed(contract.RoleAdministrator, tt.action))
			require.Equal(t, tt.analyst, roleAllowed(contract.RoleSOCAnalyst, tt.action))
			require.Equal(t, tt.reader, roleAllowed(contract.RoleReadOnly, tt.action))
		})
	}
}
