package identityaccess

import (
	"slices"

	am "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	alerts "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	events "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	integrations "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	packages "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
)

// routeActions là bảng phương thức + mẫu tuyến → hành động của 06.23 mục 1.1.
// Identity & Access giữ bảng này; Gateway chỉ gửi mẫu tuyến đã khớp, không
// gửi tên hành động. Tuyến không có ở đây bị coi là lỗi triển khai (503).
var routeActions = map[string]string{
	"GET " + alerts.AlertsPath:                alerts.AlertsRead,     // Danh sách cảnh báo trong nhóm đã cấp.
	"GET " + alerts.AlertPath:                 alerts.AlertsRead,     // Biết ID vẫn phải Check phiên và nhóm.
	"GET " + alerts.AlertSummaryPath:          alerts.AlertsRead,     // Số đếm trong nhóm đã cấp.
	"POST " + alerts.AlertStatusPath:          alerts.AlertsWrite,    // Đổi trạng thái; tuyến ghi nên Check đòi Origin và CSRF.
	"POST " + alerts.AlertExportPath:          alerts.AlertsExport,   // Tải tệp CEF, STIX; dữ liệu rời hệ thống nên đòi Origin và CSRF.
	"GET " + rules.RulesPath:                  rules.RulesRead,       // Danh sách luật phát hiện.
	"GET " + rules.RulePath:                   rules.RulesRead,       // Một luật và các phiên bản.
	"POST " + rules.RulesPath:                 rules.RulesWrite,      // Tạo luật SOC.
	"POST " + rules.RuleVersionsPath:          rules.RulesWrite,      // Sửa luật SOC.
	"POST " + rules.RulesCheckPath:            rules.RulesWrite,      // Kiểm truy vấn đang gõ; là POST vì nội dung dài.
	"POST " + rules.RuleModePath:              rules.RulesWrite,      // Đổi chế độ luật: chạy thử, bật, tạm dừng, chạy lại.
	"POST " + rules.RulePreviewsPath:          rules.RulesWrite,      // Chạy thử luật trên dữ liệu cũ; tốn tài nguyên kho nên cần quyền ghi.
	"GET " + rules.RuleScansPath:              rules.RulesRead,       // Tiến độ lượt chạy thử và khoảng trống.
	"GET " + rules.ScanMatchesPath:            rules.RulesRead,       // Kết quả mẫu, Detection engine lọc theo nhóm được cấp.
	"POST " + rules.ScanCancelPath:            rules.RulesWrite,      // Huỷ lượt chạy thử.
	"POST " + rules.ScanResolvePath:           rules.RulesWrite,      // Quét bù hay bỏ qua một khoảng trống phát hiện.
	"POST " + rules.RuleRescansPath:           rules.RulesWrite,      // Quét lại một đoạn tự chọn.
	"GET " + rules.IocListsPath:               rules.IocRead,         // Các danh sách IoC.
	"GET " + rules.IocEntriesPath:             rules.IocRead,         // Một trang IoC.
	"POST " + rules.IocImportsPath:            rules.IocWrite,        // Kiểm và nhập tệp IoC; đổi thứ mọi luật đối chiếu nên đòi Origin và CSRF.
	"POST " + rules.IocRevokePath:             rules.IocWrite,        // Thu hồi một IoC: ngừng đối chiếu nó.
	"GET " + rules.IocExclusionsPath:          rules.IocRead,         // Danh sách loại trừ.
	"POST " + rules.IocExclusionsPath:         rules.IocWrite,        // Loại trừ vĩnh viễn một giá trị.
	"DELETE " + rules.IocExclusionPath:        rules.IocWrite,        // Bỏ loại trừ.
	"DELETE " + rules.IocListPath:             rules.IocWrite,        // Xoá một danh sách.
	"GET " + events.CollectionPath:            events.CollectionRead, // GET thụ động, kiểm lại phiên và phạm vi.
	"GET " + events.EventsPath:                events.EventsRead,     // Danh sách chỉ đọc trong nhóm đã cấp.
	"POST " + events.SearchPath:               events.EventsRead,     // Tìm bằng câu truy vấn; là POST vì câu dài.
	"GET " + events.EventPath:                 events.EventsRead,     // Biết ID vẫn phải Check phiên và nhóm.
	"GET " + events.ProcessTreePath:           events.EventsRead,     // Cây tiến trình quanh một sự kiện.
	"GET " + events.LastIngestPath:            am.MachinesReadAction, // Kiểm quyền với bản cài của Máy.
	"GET " + events.SavedQueriesPath:          events.EventsRead,     // Truy vấn của mình và được chia sẻ.
	"POST " + events.SavedQueriesPath:         events.SavedQueriesWrite,
	"PUT " + events.SavedQueryPath:            events.SavedQueriesWrite, // Event Search còn kiểm chủ sở hữu.
	"DELETE " + events.SavedQueryPath:         events.SavedQueriesWrite,
	"GET " + events.ExportsPath:               events.EventsExport, // Việc xuất của chính người gọi.
	"POST " + events.ExportsPath:              events.EventsExport, // Tạo việc; dữ liệu rời hệ thống nên đòi Origin và CSRF.
	"GET " + events.ExportFilePath:            events.EventsExport, // Mỗi lần tải hỏi lại quyền hiện tại.
	"POST " + events.ExportCancelPath:         events.EventsExport, // Chỉ chủ việc huỷ được; Event Search kiểm.
	"GET " + alerts.AlertEventsPath:           events.EventsRead,   // Nội dung sự kiện mẫu của một cảnh báo.
	"GET " + alerts.AlertMatchesPath:          events.EventsRead,   // Mọi sự kiện của một cảnh báo.
	"POST " + am.RevokeCertificatePath:        am.EmergencyRevokeAction,
	"GET " + am.EnrollmentRequestsPath:        am.EnrollmentReadAction,
	"GET " + am.EnrollmentRequestPath:         am.EnrollmentReadAction,
	"POST " + am.ApproveEnrollmentRequestPath: am.EnrollmentDecideAction,
	"POST " + am.RejectEnrollmentRequestPath:  am.EnrollmentDecideAction,
	"GET " + am.MachinesPath:                  am.MachinesReadAction,
	"GET " + am.MachinePath:                   am.MachinesReadAction,
	"GET " + am.AgentGroupsPath:               am.GroupsReadAction,
	"POST " + am.AgentGroupsPath:              am.GroupsWriteAction,
	"GET " + am.AgentGroupTreePath:            am.GroupsReadAction, // Cả cây trong phạm vi; Agent Management lọc theo nhóm được cấp.
	"POST " + am.RenameAgentGroupPath:         am.GroupsWriteAction,
	"POST " + am.MoveAgentGroupPath:           am.GroupsWriteAction,
	"POST " + am.DeleteAgentGroupPath:         am.GroupsWriteAction,
	"GET " + am.GroupPolicyPath:               am.PoliciesReadAction,
	"PUT " + am.GroupPolicyPath:               am.PoliciesWriteAction,
	"GET " + am.PolicyVersionsPath:            am.PoliciesReadAction,
	"GET " + am.PolicyVersionPath:             am.PoliciesReadAction,
	"POST " + am.RestorePolicyPath:            am.PoliciesWriteAction,
	"POST " + am.MoveMachinesPath:             am.MachinesMoveAction,
	"GET " + am.AgentVersionsPath:             packages.PackagesRead,  // Phiên bản Agent chọn được làm đích; ba vai trò (06.21 mục 13).
	"GET " + am.VersionFailuresPath:           packages.PackagesRead,  // Máy lỗi ở một phiên bản; Agent Management lọc tên Máy theo phạm vi.
	"POST " + am.ResumeVersionPath:            packages.PackagesWrite, // Hiệu lực với mọi nhóm, nên Agent Management còn đòi phạm vi toàn bộ.
	"POST " + am.UnlockUpgradesPath:           packages.PackagesWrite, // Mở khoá sau khôi phục; cũng đòi phạm vi toàn bộ.
	"GET " + am.EnrollmentTokensPath:          am.TokensReadAction,
	"POST " + am.EnrollmentTokensPath:         am.TokensWriteAction,
	"POST " + am.RevokeEnrollmentTokenPath:    am.TokensWriteAction,
	"POST " + am.CommandsPath:                 am.CommandsWriteAction,  // Ra lệnh quét; tuyến ghi nên Check đòi Origin và CSRF.
	"GET " + am.CommandsPath:                  am.CommandsReadAction,   // Danh sách lệnh; Agent Management lọc theo nhóm được cấp.
	"GET " + am.CommandPath:                   am.CommandsReadAction,   // Biết ID vẫn phải Check phiên và nhóm.
	"GET " + am.QuarantinePath:                am.QuarantineReadAction, // Agent Management lọc theo nhóm hiện tại của bản cài.
	"POST " + am.RestoreQuarantinePath:        am.QuarantineWriteAction,
	"GET " + am.FileExceptionsPath:            am.QuarantineReadAction,
	"POST " + am.RemoveFileExceptionPath:      am.QuarantineWriteAction,
	"POST " + am.CancelCommandPath:            am.CommandsWriteAction,  // Huỷ lệnh chưa gửi, kể cả lệnh của người khác (LLD 9.3 mục 8).
	"POST " + am.UnenrollAgentPath:            am.UnenrollAction,       // Huỷ đăng ký một bản cài (LLD 9.7 mục 3.2).
	"POST " + am.UninstallCodesPath:           am.UninstallCodesAction, // Lấy mã gỡ; là POST vì mỗi lần lấy ghi một hồ sơ và mã chỉ trả một lần.
	"POST " + am.RotateUninstallSecretPath:    am.UninstallCodesAction, // Cấp lại bí mật: ai lấy được mã thì cũng huỷ được mã.
	"POST " + am.RetryUpgradePath:             am.RetryUpgradeAction,   // Thử lại một Máy nâng cấp lỗi (06.21 mục 9.4).
	"GET " + contract.SessionPath:             contract.SessionReadAction,
	"POST " + contract.ActivityPath:           contract.SessionActivityAction,
	"POST " + contract.LogoutPath:             contract.SessionLogoutAction,
	"POST " + contract.ChangeOwnPasswordPath:  contract.ChangePasswordAction,
	"GET " + contract.UsersPath:               contract.UsersReadAction,
	"POST " + contract.UsersPath:              contract.UsersCreateAction,
	"PUT " + contract.UserRolePath:            contract.UserSetRoleAction,
	"POST " + contract.UserLockPath:           contract.UserLockAction,
	"POST " + contract.UserUnlockPath:         contract.UserUnlockAction,
	"POST " + contract.UserResetPath:          contract.UserResetAction,
	"POST " + contract.UserRevokePath:         contract.UserRevokeAction,
	"DELETE " + contract.UserPath:             contract.UserDeleteAction,
	"GET " + contract.SecurityPolicyPath:      contract.SecurityPolicyReadAction,
	"PUT " + contract.SecurityPolicyPath:      contract.SecurityPolicyWriteAction,
	"GET " + contract.AuditPath:               contract.AuditReadAction, // Kho gom kiểm toán.
	"POST " + contract.AuditExportPath:        contract.AuditExportAction,
	"GET " + integrations.IntegrationsPath:    integrations.IntegrationsRead,  // Tình trạng kết nối ra ngoài, không có địa chỉ hay cấu hình.
	"GET " + integrations.SIEMPath:            integrations.IntegrationsWrite, // Cấu hình SIEM; chỉ Administrator xem.
	"PUT " + integrations.SIEMPath:            integrations.IntegrationsWrite, // Lưu đích SIEM; tuyến ghi nên đòi Origin và CSRF.
	"POST " + integrations.SIEMTestPath:       integrations.IntegrationsWrite, // Gửi bản thử: mở một kết nối ra ngoài.

	// Gửi lại đưa cảnh báo ra ngoài lần nữa, nên cũng đòi quyền ghi. Dòng trống ở trên để gofmt canh cột riêng.
	"POST " + integrations.SIEMResendsPath:      integrations.IntegrationsWrite, // Gửi lại cảnh báo của một khoảng.
	"POST " + integrations.SIEMResendCancelPath: integrations.IntegrationsWrite, // Huỷ lần gửi lại đang chạy.
	// Quy tắc email (06.19 mục 22.3). Đọc cũng đòi quyền ghi: danh sách mang địa chỉ người nhận.
	"GET " + alerts.EmailRulesPath:   integrations.EmailRulesWrite, // Danh sách quy tắc và tình trạng phần chờ giao.
	"POST " + alerts.EmailRulesPath:  integrations.EmailRulesWrite, // Tạo; tuyến ghi nên Check đòi Origin và CSRF.
	"PUT " + alerts.EmailRulePath:    integrations.EmailRulesWrite, // Sửa, bật, tắt.
	"DELETE " + alerts.EmailRulePath: integrations.EmailRulesWrite, // Xoá.
	// Máy chủ email (06.22 mục 25): cấu hình và thư thử chỉ cho Administrator, kể cả lượt đọc.
	"GET " + integrations.SMTPPath:      integrations.IntegrationsWrite, // Cấu hình máy chủ thư.
	"PUT " + integrations.SMTPPath:      integrations.IntegrationsWrite, // Lưu, bật, tắt.
	"POST " + integrations.SMTPTestPath: integrations.IntegrationsWrite, // Gửi thư thử.
	// Lịch sử gửi email (06.22 mục 25.3): dữ liệu là địa chỉ người nhận, nên cùng quyền với quy tắc.
	"POST " + integrations.EmailHistorySearchPath: integrations.EmailRulesWrite, // Tìm lịch sử; POST để địa chỉ không nằm trong URL.
	"GET " + integrations.EmailHistoryItemPath:    integrations.EmailRulesWrite, // Một dòng kèm cảnh báo.
	"GET " + integrations.EmailRuleHealthPath:     integrations.EmailRulesWrite, // Tình trạng gửi theo quy tắc.
	// Nguồn IoC (06.22 mục 41.3): cả lượt liệt kê cũng cần quyền ghi, vì có URL và tài khoản.
	"GET " + integrations.IocSourcesPath:        integrations.IntegrationsWrite, // Cấu hình các nguồn.
	"POST " + integrations.IocSourcesPath:       integrations.IntegrationsWrite, // Khai nguồn.
	"PUT " + integrations.IocSourcePath:         integrations.IntegrationsWrite, // Sửa nguồn.
	"DELETE " + integrations.IocSourcePath:      integrations.IntegrationsWrite, // Xoá nguồn và danh sách của nó.
	"POST " + integrations.IocSourceTestPath:    integrations.IntegrationsWrite, // Kéo thử: mở kết nối ra ngoài.
	"POST " + integrations.IocSourceEnablePath:  integrations.IntegrationsWrite, // Bật.
	"POST " + integrations.IocSourceDisablePath: integrations.IntegrationsWrite, // Tắt.
	"POST " + integrations.IocSourcePullPath:    integrations.IntegrationsWrite, // Áp hoặc bỏ bản kéo chờ xác nhận.
	// Kho gói cập nhật (06.20 mục 9.5). Update Service còn đòi phạm vi toàn bộ nhóm ở các tuyến packages.write.
	"GET " + packages.PackagesPath:             packages.PackagesRead,  // Danh sách gói, khoá đang tin, chỗ trống.
	"DELETE " + packages.PackagePath:           packages.PackagesWrite, // Xoá một gói; Agent Management quyết có xoá được không.
	"POST " + packages.PackageUploadsPath:      packages.PackagesWrite, // Mở lượt nhập gói; tuyến ghi nên Check đòi Origin và CSRF.
	"PUT " + packages.PackageUploadContentPath: packages.PackagesWrite, // Gửi một phần; cũng dời hạn không hoạt động của phiên.
	"GET " + packages.PackageUploadPath:        packages.PackagesWrite, // Tiến độ một lượt: có tên người và tên tệp nên không cho người chỉ xem.
	"POST " + packages.PackageUploadCancelPath: packages.PackagesWrite, // Huỷ lượt đang nhận.
	// Phát hành bộ nhận diện mã độc (06.20 mục 25.3), cùng hai hành động với kho gói. Agent Management còn đòi phạm vi toàn bộ
	// nhóm ở hai tuyến ghi.
	"GET " + am.ContentRolloutPath:         packages.PackagesRead,  // Bản đang phát hành, bản trước, bản đang thử.
	"GET " + am.ContentReleasesPath:        packages.PackagesRead,  // Mọi lần phát hành.
	"GET " + am.ContentReleaseMachinesPath: packages.PackagesRead,  // Máy của một lần phát hành; Agent Management lọc theo nhóm được cấp.
	"POST " + am.ReleaseContentPath:        packages.PackagesWrite, // Phát hành; tuyến ghi nên Check đòi Origin và CSRF.
	"POST " + am.ReleaseContentNowPath:     packages.PackagesWrite, // Phát hành ngay, không qua nhóm thử.
	"PUT " + am.ContentTrialPath:           packages.PackagesWrite, // Chọn nhóm thử và số giờ thử; đòi Origin và CSRF.
	"POST " + am.ContinueContentPath:       packages.PackagesWrite, // Cho bản bị giữ đi tiếp; đòi Origin và CSRF.
	"POST " + am.DropContentPath:           packages.PackagesWrite, // Bỏ bản đang thử; đòi Origin và CSRF.
	"POST " + am.PauseContentPath:          packages.PackagesWrite, // Tạm dừng; đòi Origin và CSRF.
	"POST " + am.ResumeContentPath:         packages.PackagesWrite, // Chạy tiếp bản đang tạm dừng; đòi Origin và CSRF.
	"POST " + am.ReturnContentPath:         packages.PackagesWrite, // Quay lại bản trước; đòi Origin và CSRF.
	// Gói luật ở Detection engine (06.16 mục 24.3), cùng hai hành động với kho gói. Áp dụng và gỡ còn đòi phạm vi toàn
	// bộ nhóm.
	"GET " + rules.RulePackagesPath:       packages.PackagesRead,  // Các gói đang giữ, và gói nào đang dùng.
	"GET " + rules.RulePackagePreviewPath: packages.PackagesRead,  // Việc sẽ làm nếu áp dụng; không ghi gì.
	"POST " + rules.RulePackageApplyPath:  packages.PackagesWrite, // Áp dụng đúng bản đã xem trước; đòi Origin và CSRF.
	"POST " + rules.RulePackageRemovePath: packages.PackagesWrite, // Gỡ một gói; đòi Origin và CSRF.
}

// everyRole là ba vai trò của Phase 1, dùng cho các hành động trên phiên của chính mình.
var everyRole = []string{contract.RoleAdministrator, contract.RoleSOCAnalyst, contract.RoleReadOnly}

// actionRoles là bảng quyền 06.23 mục 1.2 cho phiên đầy đủ.
var actionRoles = map[string][]string{
	alerts.AlertsRead:                  everyRole,                                             // Ba vai trò xem cảnh báo trong phạm vi được cấp.
	alerts.AlertsWrite:                 {contract.RoleAdministrator, contract.RoleSOCAnalyst}, // Read-only không xử lý cảnh báo.
	alerts.AlertsExport:                {contract.RoleAdministrator, contract.RoleSOCAnalyst}, // Read-only không mang dữ liệu ra ngoài.
	rules.RulesRead:                    everyRole,                                             // Ba vai trò xem hệ thống đang canh những gì.
	rules.RulesWrite:                   {contract.RoleAdministrator, contract.RoleSOCAnalyst}, // Read-only không viết luật.
	rules.IocRead:                      everyRole,                                             // Ba vai trò xem đang canh những giá trị nào.
	rules.IocWrite:                     {contract.RoleAdministrator, contract.RoleSOCAnalyst}, // Read-only không đổi danh sách IoC.
	events.EventsRead:                  everyRole,                                             // Ba vai trò tra cứu trong phạm vi được cấp.
	events.CollectionRead:              everyRole,                                             // Ba vai trò chỉ nhận số liệu trong phạm vi.
	events.SavedQueriesWrite:           {contract.RoleAdministrator, contract.RoleSOCAnalyst}, // Read-only chỉ xem và chạy.
	events.EventsExport:                {contract.RoleAdministrator, contract.RoleSOCAnalyst}, // Read-only không mang dữ liệu ra ngoài.
	am.EmergencyRevokeAction:           {contract.RoleAdministrator},
	am.EnrollmentReadAction:            {contract.RoleAdministrator},
	am.EnrollmentDecideAction:          {contract.RoleAdministrator},
	am.MachinesReadAction:              everyRole,
	am.GroupsReadAction:                everyRole, // Ba vai trò xem cây nhóm (LLD 9.3 Đ12).
	am.GroupsWriteAction:               {contract.RoleAdministrator},
	am.PoliciesReadAction:              everyRole,                    // Ba vai trò xem policy và lịch sử.
	am.PoliciesWriteAction:             {contract.RoleAdministrator}, // Agent Management còn đòi phạm vi toàn bộ (Đ13).
	am.MachinesMoveAction:              {contract.RoleAdministrator},
	am.TokensReadAction:                {contract.RoleAdministrator},
	am.TokensWriteAction:               {contract.RoleAdministrator},
	am.CommandsReadAction:              everyRole,                                             // Ba vai trò theo dõi lệnh trong phạm vi được cấp.
	am.CommandsWriteAction:             {contract.RoleAdministrator, contract.RoleSOCAnalyst}, // Read-only không ra lệnh, không huỷ.
	am.QuarantineReadAction:            everyRole,                                             // Ba vai trò xem tệp cách ly và ngoại lệ (LLD 9.4 mục 9).
	am.QuarantineWriteAction:           {contract.RoleAdministrator, contract.RoleSOCAnalyst}, // Read-only không khôi phục, không gỡ.
	am.UnenrollAction:                  {contract.RoleAdministrator},                          // SOC Analyst chỉ xem ai đã huỷ và vì sao (LLD 9.7 mục 9).
	am.UninstallCodesAction:            {contract.RoleAdministrator},                          // Như trên: thấy hồ sơ cấp mã, không lấy được mã.
	am.RetryUpgradeAction:              {contract.RoleAdministrator},                          // Người đặt đích là Administrator (06.21 mục 13).
	contract.SessionReadAction:         everyRole,
	contract.SessionActivityAction:     everyRole,
	contract.SessionLogoutAction:       everyRole,
	contract.ChangePasswordAction:      everyRole,
	contract.UsersReadAction:           {contract.RoleAdministrator},
	contract.UsersCreateAction:         {contract.RoleAdministrator},
	contract.UserSetRoleAction:         {contract.RoleAdministrator},
	contract.UserLockAction:            {contract.RoleAdministrator},
	contract.UserUnlockAction:          {contract.RoleAdministrator},
	contract.UserResetAction:           {contract.RoleAdministrator},
	contract.UserRevokeAction:          {contract.RoleAdministrator},
	contract.UserDeleteAction:          {contract.RoleAdministrator},
	contract.SecurityPolicyReadAction:  {contract.RoleAdministrator},
	contract.SecurityPolicyWriteAction: {contract.RoleAdministrator},
	contract.AuditReadAction:           {contract.RoleAdministrator}, // ADR 0014: chỉ Administrator xem.
	contract.AuditExportAction:         {contract.RoleAdministrator}, // Và chỉ Administrator mang ra ngoài.
	integrations.IntegrationsRead:      everyRole,                    // Ba vai trò xem SIEM đang thế nào (06.22 mục 10).
	integrations.IntegrationsWrite:     {contract.RoleAdministrator}, // Cấu hình quyết định cảnh báo đi tới đâu.
	integrations.EmailRulesWrite:       {contract.RoleAdministrator}, // Quy tắc email của Đợt 2.
	packages.PackagesRead:              everyRole,                    // Ba vai trò xem kho đang có gói nào (06.20 mục 10).
	packages.PackagesWrite:             {contract.RoleAdministrator}, // Gói nhập vào sẽ chạy trên mọi Máy.
}

// restrictedActions là các hành động phiên hạn chế (mật khẩu tạm hoặc hết
// tuổi) được làm. Ngoài đổi mật khẩu, cho đăng xuất vì nó chỉ giảm quyền.
var restrictedActions = []string{contract.ChangePasswordAction, contract.SessionLogoutAction}

// routeAction tra hành động của method và template do Gateway gửi.
// Trả false nếu tuyến chưa đăng ký ở Identity & Access.
func routeAction(method, template string) (string, bool) {
	action, ok := routeActions[method+" "+template]
	return action, ok
}

// roleAllowed cho biết vai trò role có được làm action trên phiên đầy đủ không.
func roleAllowed(role, action string) bool {
	return slices.Contains(actionRoles[action], role)
}

// validRole đối chiếu role với ba vai trò cố định; dùng khi nhận vai trò từ yêu cầu.
func validRole(role string) bool {
	return slices.Contains(everyRole, role)
}
