package apigateway

import (
	"net/http"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// Các phép chiếu dưới đây giữ đúng tập trường công khai của 06.11 mục 4.
type machineJSON struct {
	MachineID      string     `json:"machine_id"`
	IdentityStatus string     `json:"identity_status"`
	Hostname       string     `json:"hostname"`
	GroupID        string     `json:"group_id"`
	AgentID        *string    `json:"agent_id"` // null khi Máy không còn Agent hiện hành.
	AgentVersion   string     `json:"agent_version"`
	Connection     *string    `json:"connection"` // null như agent_id.
	Lifecycle      *string    `json:"lifecycle"`  // Của Agent hiện hành, hoặc của bản cài mới nhất khi Máy chỉ còn lịch sử (LLD 9.7 mục 8.4).
	LastSeenAt     *time.Time `json:"last_seen_at"`
	PolicyState    *string    `json:"policy_state"` // applied, pending, failed, unsupported; null khi chỉ còn lịch sử.
	PolicySlow     bool       `json:"policy_slow"`  // Online quá 5 phút mà chưa áp policy mới.
	// Upgrade là việc nâng cấp Agent; null khi nhóm không có đích, chỉ còn lịch sử, hoặc Agent Management bản cũ.
	Upgrade *machineUpgradeJSON `json:"upgrade"`
	// Content là bộ nhận diện mã độc của Máy; null khi chỉ còn lịch sử, hoặc Agent Management bản cũ.
	Content *machineContentJSON `json:"content"`
	// Protection là tình trạng lớp bảo vệ (LLD 9.4 mục 21.3); null khi chỉ còn lịch sử, hoặc Agent Management bản cũ.
	Protection *machineProtectionJSON `json:"protection"`
}

// machineContentJSON là bộ nhận diện mã độc của Agent hiện hành (06.20 mục 28).
type machineContentJSON struct {
	Version    *string    `json:"version"`     // Bản đang chạy theo Status gần nhất; null khi chưa có hoặc chưa biết.
	State      string     `json:"state"`       // Một trong contract.ContentStates.
	Expected   *string    `json:"expected"`    // Bản đem ra so; null khi chưa phát hành bản nào.
	Failure    *string    `json:"failure"`     // Mã lý do không nạp được bản đang giao; null khi không lỗi.
	Detail     *string    `json:"detail"`      // Lời của Agent; Console phải hiện như văn bản thường.
	Overdue    bool       `json:"overdue"`     // Quá 3 ngày chưa lên bản đem ra so.
	InTrial    bool       `json:"in_trial"`    // Máy đang được giao bản đang thử.
	ReportedAt *time.Time `json:"reported_at"` // Giờ nhận Status gần nhất; null khi chưa có.
}

// machineProtectionJSON là lớp bảo vệ của một Máy: công cụ quét và phần chặn tệp độc (LLD 9.4 mục 24).
type machineProtectionJSON struct {
	State      string     `json:"state"`       // Lúc này: on, off, error hoặc unknown.
	Reason     *string    `json:"reason"`      // Của last_state; null khi đang bật hay chưa từng báo.
	Detail     *string    `json:"detail"`      // Lời của Agent; Console phải hiện như văn bản thường.
	Since      *time.Time `json:"since"`       // Lúc bắt đầu last_state; null khi chưa từng báo.
	ReportedAt *time.Time `json:"reported_at"` // Lần Agent báo gần nhất; null khi chưa từng báo.
	LastState  *string    `json:"last_state"`  // Lần cuối Agent nói gì: on, off hoặc error; null khi chưa từng báo.
}

// machineUpgradeJSON là việc nâng cấp của Agent hiện hành (06.21 mục 5.2 và 15).
type machineUpgradeJSON struct {
	State                string     `json:"state"`                  // on_target, waiting, downloading, restarting, failed, higher hoặc unsupported.
	Target               string     `json:"target"`                 // Phiên bản đích của nhóm.
	Reason               *string    `json:"reason"`                 // Mã lý do, chỉ có khi state là failed.
	Detail               *string    `json:"detail"`                 // Lời giải thích của Agent; Console phải hiện như văn bản thường.
	Blocked              *string    `json:"blocked"`                // halted, package_missing hoặc restore_locked khi server chưa cho cài.
	ChangedAt            *time.Time `json:"changed_at"`             // Lần đổi trạng thái gần nhất; null khi Agent chưa bắt đầu.
	Retryable            bool       `json:"retryable"`              // Bấm Thử lại được.
	DowngradeConfirmedAt *time.Time `json:"downgrade_confirmed_at"` // Lần xác nhận hạ mà Máy chưa nhận; chỉ có khi state là higher.
}

// machinePolicyJSON là tình trạng một mục policy trên Agent hiện hành (LLD 9.3 mục 23.3).
type machinePolicyJSON struct {
	Section    string     `json:"section"`     // scan_schedule, scan_exclusions, app_blocks hoặc file_exceptions.
	State      string     `json:"state"`       // Như policy_state của Máy.
	Slow       bool       `json:"slow"`        // Như policy_slow của Máy.
	Failure    *string    `json:"failure"`     // Mã lỗi, chỉ có khi state là failed.
	Detail     *string    `json:"detail"`      // Lời giải thích của Agent; Console phải hiện như văn bản thường.
	ReportedAt *time.Time `json:"reported_at"` // Báo cáo gần nhất; null khi chưa có.
}

type machineCertificateJSON struct {
	SerialHex string     `json:"serial_hex"`
	NotBefore time.Time  `json:"not_before"`
	NotAfter  time.Time  `json:"not_after"`
	RevokedAt *time.Time `json:"revoked_at"`
}

type machineInstallationJSON struct {
	AgentID             string                  `json:"agent_id"`
	InstallID           string                  `json:"install_id"`
	GroupID             string                  `json:"group_id"`
	EnrolledAt          time.Time               `json:"enrolled_at"`
	AgentVersion        string                  `json:"agent_version"`
	Lifecycle           string                  `json:"lifecycle"`
	ReplacedBy          *string                 `json:"replaced_by"`
	Certificate         *machineCertificateJSON `json:"certificate"`
	LastSeenAt          *time.Time              `json:"last_seen_at"`           // null khi chưa thấy phiên hợp lệ.
	LastEventReceivedAt *time.Time              `json:"last_event_received_at"` // null khi chưa xác nhận sự kiện.
	ReceiveGaps         []machineGapJSON        `json:"receive_gaps"`           // Mảng rỗng khi chưa ghi khoảng thiếu.
	Unenrollment        *unenrollmentJSON       `json:"unenrollment"`           // null khi chưa huỷ đăng ký.
	// Uninstall là phần lấy mã, cấp lại bí mật và tin gỡ; null khi Agent Management bản cũ chưa gửi.
	Uninstall *installationUninstallJSON `json:"uninstall"`
}

// machineGapJSON chỉ chiếu thông tin cần xem trên Console.
type machineGapJSON struct {
	Kind        int32      `json:"kind"`         // Loại khoảng theo ReceiveGapKind.
	Stream      int32      `json:"stream"`       // Luồng theo Stream của 06.1.
	RecordedAt  *time.Time `json:"recorded_at"`  // Giờ Agent Management ghi khoảng.
	AgentReason *int32     `json:"agent_reason"` // Lý do do Agent khai cho loại 1, null nếu vắng mặt.
	RecordCount *string    `json:"record_count"` // Số bản ghi đã bỏ hoặc cần đối soát, dạng chuỗi để giữ đủ int64.
}

// machineLastScanJSON là lần quét gần nhất của Agent hiện hành, theo báo cáo Agent gửi
// (LLD 9.3 mục 6.2).
type machineLastScanJSON struct {
	FinishedAt    *time.Time `json:"finished_at"`    // Giờ quét xong theo Máy, đã kẹp ở server.
	NumFiles      uint64     `json:"num_files"`      // Số tệp đã quét.
	NumDetections uint64     `json:"num_detections"` // Số phát hiện.
	Source        string     `json:"source"`         // unknown, command hoặc schedule.
	CommandID     *string    `json:"command_id"`     // Lệnh đã gây ra lần quét; null ở nguồn khác.
}

// listMachines nhận query sau Check và chuyển danh tính từ identity. Agent
// Management giới hạn trang và nhóm; lỗi dưới RPC dùng mã HTTP của 06.11. lifecycle đi nguyên vẹn, gồm cả ended, unenrolled
// và uninstalled (LLD 9.7 mục 8.4): Agent Management biết giá trị nào hợp lệ.
func (g *gateway) listMachines(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	query, limit, ok := adminListQuery(r, "q", "group_id", "connection", "lifecycle", "policy_state", "policy_slow", "upgrade_state", "content_state", "protection_state")
	slow := query.Get("policy_slow")
	if !ok || query.Has("policy_slow") && slow != "true" && slow != "false" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	for _, values := range query {
		if !utf8.ValidString(values[0]) {
			writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
			return
		}
	}
	out, err := g.admin.ListMachines(r.Context(), &am.ListMachinesRequest{
		Actor: adminActor(identity), Limit: limit, Cursor: query.Get("cursor"),
		Q: query.Get("q"), GroupId: query.Get("group_id"),
		Connection: query.Get("connection"), Lifecycle: query.Get("lifecycle"),
		PolicyState: query.Get("policy_state"), PolicySlow: slow == "true",
		UpgradeState:    query.Get("upgrade_state"),    // Agent Management biết giá trị nào hợp lệ, như lifecycle.
		ContentState:    query.Get("content_state"),    // Như trên.
		ProtectionState: query.Get("protection_state"), // Giá trị lạ thì Agent Management trả lỗi, thành 400.
	})
	if err != nil {
		writeAgentAdministrationError(w, session.GetRequestId(), err)
		return
	}
	page := struct {
		adminPageJSON[machineJSON]
		Groups []groupJSON `json:"groups"`
	}{
		adminPageJSON: adminPageJSON[machineJSON]{
			Items: make([]machineJSON, 0, len(out.GetItems())), NextCursor: cursorJSON(out.GetNextCursor()),
		},
		Groups: make([]groupJSON, 0, len(out.GetGroups())),
	}
	for _, machine := range out.GetItems() {
		page.Items = append(page.Items, toMachineJSON(machine))
	}
	for _, group := range out.GetGroups() {
		page.Groups = append(page.Groups, toGroupJSON(group))
	}
	writeJSON(w, http.StatusOK, page)
}

// getMachine lấy Machine ID từ mẫu tuyến rồi chuyển identity đã Check. Lỗi
// đầu vào hoặc RPC trả mã HTTP 06.11; JSON phẳng gồm các phần chi tiết công khai.
func (g *gateway) getMachine(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, identity *iam.CheckedIdentity) {
	id := r.PathValue("machine_id")
	if len(id) != 36 || uuid.Validate(id) != nil || r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.admin.GetMachine(r.Context(), &am.GetMachineRequest{Actor: adminActor(identity), MachineId: id})
	if err != nil || out.GetMachine() == nil {
		writeAgentAdministrationError(w, session.GetRequestId(), err)
		return
	}
	detail := struct {
		machineJSON
		ConnectionIP          *string                   `json:"connection_ip"` // IP nguồn Gateway thấy ở lần kết nối gần nhất; null khi chưa biết.
		OSVersion             string                    `json:"os_version"`
		SessionOpenedAt       *time.Time                `json:"session_opened_at"`
		Certificate           *machineCertificateJSON   `json:"certificate"`
		UninstallSecretStatus *string                   `json:"uninstall_secret_status"`
		SupportsScan          bool                      `json:"supports_scan"` // Agent hiện hành có nhận lệnh quét không; không xét chứng chỉ.
		LastScan              *machineLastScanJSON      `json:"last_scan"`     // null khi chưa có báo cáo quét nào.
		Policy                []machinePolicyJSON       `json:"policy"`        // Từng mục policy; mảng rỗng khi chỉ còn lịch sử.
		Installations         []machineInstallationJSON `json:"installations"`
	}{
		machineJSON: toMachineJSON(out.GetMachine()), OSVersion: out.GetOsVersion(),
		ConnectionIP:    optionalMachineText(out.GetConnectionIp()),
		SessionOpenedAt: optionalTime(out.GetSessionOpenedAt()), Certificate: toMachineCertificateJSON(out.GetCertificate()),
		UninstallSecretStatus: optionalMachineText(out.GetUninstallSecretStatus()),
		SupportsScan:          out.GetSupportsScan(), LastScan: toMachineLastScanJSON(out.GetLastScan()),
		Policy:        make([]machinePolicyJSON, 0, len(out.GetPolicy())),
		Installations: make([]machineInstallationJSON, 0, len(out.GetInstallations())),
	}
	for _, section := range out.GetPolicy() {
		detail.Policy = append(detail.Policy, machinePolicyJSON{
			Section: section.GetSection(), State: section.GetState(), Slow: section.GetSlow(),
			Failure: optionalMachineText(section.GetFailure()), Detail: optionalMachineText(section.GetDetail()),
			ReportedAt: optionalTime(section.GetReportedAt()),
		})
	}
	for _, install := range out.GetInstallations() {
		gaps := make([]machineGapJSON, 0, len(install.GetReceiveGaps()))
		for _, gap := range install.GetReceiveGaps() {
			item := machineGapJSON{
				Kind: int32(gap.GetKind()), Stream: int32(gap.GetStream()), // Cùng giá trị enum trong hợp đồng nội bộ.
				RecordedAt: optionalTime(gap.GetRecordedAt()), // Giữ nguyên giờ ghi khoảng.
			}
			if reason := int32(gap.GetAgentReason()); reason != 0 {
				item.AgentReason = &reason
			}
			count := gap.GetDroppedRecords()
			if gap.GetKind() == am.ReceiveGapKind_RECEIVE_GAP_KIND_SERVER_BEHIND {
				// Hai cận đóng của khoảng loại 3 cho biết số cần đối soát.
				count = gap.GetLastSeq() - gap.GetFirstSeq() + 1
			}
			if count > 0 {
				value := strconv.FormatInt(count, 10)
				item.RecordCount = &value
			}
			gaps = append(gaps, item)
		}
		detail.Installations = append(detail.Installations, machineInstallationJSON{
			AgentID: install.GetAgentId(), InstallID: install.GetInstallId(), GroupID: install.GetGroupId(),
			EnrolledAt: install.GetEnrolledAt().AsTime(), AgentVersion: install.GetAgentVersion(), Lifecycle: install.GetLifecycle(),
			ReplacedBy: optionalMachineText(install.GetReplacedBy()), Certificate: toMachineCertificateJSON(install.GetCertificate()),
			LastSeenAt:          optionalTime(install.GetLastSeenAt()),          // Mốc phiên của đúng bản cài.
			LastEventReceivedAt: optionalTime(install.GetLastEventReceivedAt()), // Nguồn Agent Management, độc lập kho.
			ReceiveGaps:         gaps,                                           // Lịch sử đã lọc theo nhóm ở Agent Management.
			Unenrollment:        toUnenrollmentJSON(install.GetUnenrollment()),
			Uninstall:           toUninstallJSON(install.GetUninstall()),
		})
	}
	writeJSON(w, http.StatusOK, detail)
}

// toMachineJSON chuyển phần chung, giữ các trường Agent vắng mặt là null.
func toMachineJSON(machine *am.Machine) machineJSON {
	return machineJSON{
		MachineID: machine.GetMachineId(), IdentityStatus: machine.GetIdentityStatus(), Hostname: machine.GetHostname(),
		GroupID: machine.GetGroupId(), AgentID: optionalMachineText(machine.GetAgentId()), AgentVersion: machine.GetAgentVersion(),
		Connection: optionalMachineText(machine.GetConnection()), Lifecycle: optionalMachineText(machine.GetLifecycle()),
		LastSeenAt:  optionalTime(machine.GetLastSeenAt()),
		PolicyState: optionalMachineText(machine.GetPolicyState()), PolicySlow: machine.GetPolicySlow(),
		Upgrade:    toMachineUpgradeJSON(machine.GetUpgrade()),
		Content:    toMachineContentJSON(machine.GetContent()),
		Protection: toMachineProtectionJSON(machine.GetProtection()),
	}
}

// toMachineContentJSON chuyển bộ nhận diện của một Máy, giữ null khi vắng.
func toMachineContentJSON(content *am.MachineContent) *machineContentJSON {
	if content == nil {
		return nil
	}
	return &machineContentJSON{
		Version: optionalMachineText(content.GetVersion()), State: content.GetState(), Expected: optionalMachineText(content.GetExpected()),
		Failure: optionalMachineText(content.GetFailure()), Detail: optionalMachineText(content.GetDetail()),
		Overdue: content.GetOverdue(), InTrial: content.GetInTrial(), ReportedAt: optionalTime(content.GetReportedAt()),
	}
}

// toMachineProtectionJSON chuyển lớp bảo vệ của một Máy, giữ null khi không có (Máy chỉ còn lịch sử).
func toMachineProtectionJSON(protection *am.MachineProtection) *machineProtectionJSON {
	if protection == nil {
		return nil
	}
	return &machineProtectionJSON{
		State: protection.GetState(), Reason: optionalMachineText(protection.GetReason()),
		Detail: optionalMachineText(protection.GetDetail()), Since: optionalTime(protection.GetSince()),
		ReportedAt: optionalTime(protection.GetReportedAt()), LastState: optionalMachineText(protection.GetLastState()),
	}
}

// toMachineUpgradeJSON chuyển việc nâng cấp của một Máy, giữ null khi nhóm không có đích.
func toMachineUpgradeJSON(upgrade *am.MachineUpgrade) *machineUpgradeJSON {
	if upgrade == nil {
		return nil
	}
	return &machineUpgradeJSON{
		State: upgrade.GetState(), Target: upgrade.GetTarget(),
		Reason: optionalMachineText(upgrade.GetReason()), Detail: optionalMachineText(upgrade.GetDetail()),
		Blocked: optionalMachineText(upgrade.GetBlocked()), ChangedAt: optionalTime(upgrade.GetChangedAt()),
		Retryable: upgrade.GetRetryable(), DowngradeConfirmedAt: optionalTime(upgrade.GetDowngradeConfirmedAt()),
	}
}

// toMachineCertificateJSON giữ metadata cert, hoặc null nếu chưa có chứng chỉ.
func toMachineCertificateJSON(cert *am.MachineCertificate) *machineCertificateJSON {
	if cert == nil {
		return nil
	}
	return &machineCertificateJSON{
		SerialHex: cert.GetSerialHex(), NotBefore: cert.GetNotBefore().AsTime(),
		NotAfter: cert.GetNotAfter().AsTime(), RevokedAt: optionalTime(cert.GetRevokedAt()),
	}
}

// toMachineLastScanJSON chuyển lần quét gần nhất, giữ null khi chưa có báo cáo nào.
func toMachineLastScanJSON(scan *am.LastScan) *machineLastScanJSON {
	if scan == nil {
		return nil
	}
	return &machineLastScanJSON{
		FinishedAt: optionalTime(scan.GetFinishedAt()), NumFiles: scan.GetNumFiles(), NumDetections: scan.GetNumDetections(),
		Source: scan.GetSource(), CommandID: optionalMachineText(scan.GetCommandId()),
	}
}

// optionalMachineText chuyển chuỗi vắng mặt của protobuf thành JSON null.
func optionalMachineText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
