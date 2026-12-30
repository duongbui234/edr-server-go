package apigateway

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// scheduleJSON là một lịch quét (LLD 9.3 mục 23.3). Ngày và giờ vắng khi mode là off.
type scheduleJSON struct {
	Mode string   `json:"mode"`           // off là không quét theo lịch; quick hoặc full là kiểu quét.
	Days []uint32 `json:"days,omitempty"` // 1 là thứ Hai … 7 là Chủ nhật.
	Time *string  `json:"time,omitempty"` // HH:MM theo giờ của từng Máy; con trỏ để phân biệt thiếu với rỗng.
}

// settingJSON là phần policy của riêng một nhóm trong phản hồi.
type settingJSON struct {
	Value  *scheduleJSON `json:"value"`  // null là kế thừa nhóm cha.
	Locked bool          `json:"locked"` // Nhóm bên dưới không đặt riêng được.
}

// groupRefJSON dẫn tới một nhóm; ngoài phạm vi người xem thì ID và tên là null.
type groupRefJSON struct {
	GroupID      *string `json:"group_id"`
	Name         *string `json:"name"`
	OutsideScope bool    `json:"outside_scope"`
}

// groupPolicyJSON là phản hồi của GET /agent-groups/{group_id}/policy.
type groupPolicyJSON struct {
	Version      int32         `json:"version"`       // 0 là chưa từng đặt gì; gửi lại ở expected_version khi lưu.
	ScanSchedule settingJSON   `json:"scan_schedule"` // Phần của riêng nhóm này.
	Effective    effectiveJSON `json:"effective"`     // Lịch đang có hiệu lực.
	SavedAt      *time.Time    `json:"saved_at"`      // null khi chưa từng lưu.
	SavedByName  *string       `json:"saved_by_name"` // Như trên.

	ScanExclusions      policyListJSON    `json:"scan_exclusions"`      // Loại trừ quét của riêng nhóm này (LLD 9.4 mục 8.4).
	AppBlocks           policyListJSON    `json:"app_blocks"`           // Chặn ứng dụng của riêng nhóm này.
	EffectiveExclusions effectiveListJSON `json:"effective_exclusions"` // Loại trừ quét đang có hiệu lực.
	EffectiveBlocks     effectiveListJSON `json:"effective_blocks"`     // Chặn ứng dụng đang có hiệu lực.
	ListsOverLimit      bool              `json:"lists_over_limit"`     // Nhóm quá số mục, Máy còn dùng danh sách cũ (LLD 9.4 mục 4.4).

	AgentVersion          *agentVersionJSON          `json:"agent_version"`           // Phiên bản Agent đích của riêng nhóm (06.21 mục 4.1).
	EffectiveAgentVersion *effectiveAgentVersionJSON `json:"effective_agent_version"` // Đích đang có hiệu lực.
}

// effectiveJSON là lịch đang có hiệu lực ở một nhóm và nguồn của nó.
type effectiveJSON struct {
	Value    *scheduleJSON `json:"value"`     // null khi chưa nhóm nào đặt.
	Source   *groupRefJSON `json:"source"`    // Nhóm đã đặt giá trị.
	LockedBy *groupRefJSON `json:"locked_by"` // Nhóm đang khoá; null khi không khoá.
}

// impactJSON là ảnh hưởng của lưu, khoá, quay về và dời nhóm.
type impactJSON struct {
	Groups              uint32     `json:"groups"`               // Số nhóm có policy đích đổi.
	Machines            uint32     `json:"machines"`             // Số Máy hiện hành trong các nhóm đó.
	UnsupportedMachines uint32     `json:"unsupported_machines"` // Trong đó, số Máy có Agent chưa hỗ trợ.
	Losses              []lossJSON `json:"losses"`               // Các nhóm bên dưới sẽ mất giá trị riêng.
	LossesDigest        *string    `json:"losses_digest"`        // Gửi lại nguyên ở confirmed_losses; null khi losses rỗng.

	Upgrade *upgradeImpactJSON `json:"upgrade"` // Số Máy sẽ nâng cấp; null khi không đụng phiên bản Agent đích.
}

// lossJSON là một nhóm sẽ mất giá trị riêng hoặc khoá riêng.
type lossJSON struct {
	GroupID      string         `json:"group_id"`
	Name         string         `json:"name"`
	ScanSchedule *settingJSON   `json:"scan_schedule"` // Lịch sẽ mất; null khi nhóm đó không mất lịch.
	Lists        []listLossJSON `json:"lists"`         // Các danh sách sẽ mất; vắng danh sách nào là không mất danh sách đó.

	AgentVersion *agentVersionJSON `json:"agent_version"` // Phiên bản Agent đích sẽ mất; null khi không mất mục này.
}

// savedPolicyJSON là phản hồi của lưu và quay về.
type savedPolicyJSON struct {
	Version int32      `json:"version"` // Phiên bản hiện hành sau thao tác; dry_run thì là bản đang có.
	Impact  impactJSON `json:"impact"`
}

// policyVersionJSON là một phiên bản trong lịch sử, chưa kèm nội dung.
type policyVersionJSON struct {
	Version       int32         `json:"version"`
	CreatedAt     time.Time     `json:"created_at"`
	CreatedByName string        `json:"created_by_name"`
	Origin        string        `json:"origin"`        // save, restore, parent_lock, group_move hoặc group_delete.
	RestoredFrom  *int32        `json:"restored_from"` // Phiên bản được quay về; null khi không phải restore.
	Cause         *groupRefJSON `json:"cause"`         // Nhóm đang khoá, khi origin là parent_lock hoặc group_move.
}

// getGroupPolicy trả policy riêng và policy có hiệu lực của nhóm trên đường dẫn.
func (g *gateway) getGroupPolicy(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("group_id")
	if !queryUUID(id) || r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.policies.GetGroupPolicy(r.Context(), &am.GetGroupPolicyRequest{Actor: adminActor(actor), GroupId: id})
	if err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, groupPolicyJSON{
		Version: out.GetVersion(), ScanSchedule: toSettingJSON(out.GetScanSchedule()),
		Effective: effectiveJSON{
			Value:  toScheduleJSON(out.GetEffective().GetValue()),
			Source: toGroupRefJSON(out.GetEffective().GetSource()), LockedBy: toGroupRefJSON(out.GetEffective().GetLockedBy()),
		},
		SavedAt: optionalTime(out.GetSavedAt()), SavedByName: optionalMachineText(out.GetSavedByName()),
		ScanExclusions: toPolicyListJSON(out.GetScanExclusions()), AppBlocks: toPolicyListJSON(out.GetAppBlocks()),
		EffectiveExclusions: toEffectiveListJSON(out.GetEffectiveExclusions()), EffectiveBlocks: toEffectiveListJSON(out.GetEffectiveBlocks()),
		ListsOverLimit:        out.GetListsOverLimit(),
		AgentVersion:          toAgentVersionJSON(out.GetAgentVersion()),
		EffectiveAgentVersion: toEffectiveAgentVersionJSON(out.GetEffectiveAgentVersion()),
	})
}

// policySaveBody là thân của PUT /agent-groups/{group_id}/policy. Con trỏ và RawMessage để phân biệt
// thiếu trường với giá trị 0 hay null: null ở value là kế thừa, còn thiếu value là yêu cầu sai và không
// được hiểu thành bỏ lịch.
type policySaveBody struct {
	ExpectedVersion *int32 `json:"expected_version"` // Phiên bản đang xem; 0 là chưa từng đặt.
	ScanSchedule    *struct {
		Value  json.RawMessage `json:"value"`  // null hoặc scheduleJSON.
		Locked *bool           `json:"locked"` //
	} `json:"scan_schedule"` // Vắng cả mục là giữ nguyên.
	ScanExclusions  json.RawMessage `json:"scan_exclusions"`  // policyListBody; vắng là giữ nguyên, null là yêu cầu sai.
	AppBlocks       json.RawMessage `json:"app_blocks"`       // Như trên.
	AgentVersion    json.RawMessage `json:"agent_version"`    // agentVersionJSON; vắng là giữ nguyên, null là yêu cầu sai.
	DryRun          bool            `json:"dry_run"`          // Chỉ tính ảnh hưởng.
	ConfirmedLosses *string         `json:"confirmed_losses"` // impact.losses_digest của lần xem trước.
	downgradeBody
}

// downgradeBody là hai trường xác nhận hạ phiên bản, dùng chung cho lưu và quay về (06.21 mục 6.1). Vắng là không xác nhận.
type downgradeBody struct {
	ConfirmDowngrade bool `json:"confirm_downgrade"` // Người dùng đã đánh dấu ô "Hạ các Máy này".
	// impact.upgrade.machines của lần xem trước người dùng đang nhìn: tổng Máy của các nhóm nhận. Lúc lưu mà tổng lớn hơn thì
	// Agent Management từ chối DOWNGRADE_COUNT_CHANGED.
	ConfirmDowngradeMachines uint32 `json:"confirm_downgrade_machines"`
}

// saveGroupPolicy lưu, khoá hay mở khoá policy của nhóm trên đường dẫn, hoặc chỉ xem trước. Thân tối đa
// maxPolicyBody. Trả phiên bản hiện hành và ảnh hưởng.
func (g *gateway) saveGroupPolicy(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body policySaveBody
	id, ok := groupRequestWithin(w, r, &body, maxPolicyBody)
	exclusions, exclusionsOK := parsePolicyList(body.ScanExclusions)
	blocks, blocksOK := parsePolicyList(body.AppBlocks)
	agentVersion, agentVersionOK := parseAgentVersion(body.AgentVersion)
	if !ok || !exclusionsOK || !blocksOK || !agentVersionOK || body.ExpectedVersion == nil || *body.ExpectedVersion < 0 {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	in := &am.SaveGroupPolicyRequest{
		Actor: adminActor(actor), GroupId: id, ExpectedVersion: *body.ExpectedVersion,
		DryRun: body.DryRun, ConfirmedLosses: textOrEmpty(body.ConfirmedLosses),
		ScanExclusions: exclusions, AppBlocks: blocks, // nil là giữ nguyên danh sách đang có.
		AgentVersion: agentVersion, // nil là giữ nguyên phiên bản đích đang đặt.
		// Vắng là không xác nhận hạ. Agent Management mới là nơi xét yêu cầu có hợp lệ không.
		ConfirmDowngrade: body.ConfirmDowngrade, ConfirmDowngradeMachines: body.ConfirmDowngradeMachines,
	}
	if section := body.ScanSchedule; section != nil {
		schedule, ok := parseSchedule(section.Value)
		if !ok || section.Locked == nil {
			writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
			return
		}
		in.ScanSchedule = &am.ScanScheduleSetting{Value: schedule, Locked: *section.Locked}
	}
	out, err := g.policies.SaveGroupPolicy(r.Context(), in)
	if err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, savedPolicyJSON{Version: out.GetVersion(), Impact: toImpactJSON(out.GetImpact())})
}

// restorePolicyVersion quay về phiên bản trên đường dẫn, cùng xem trước và xác nhận với saveGroupPolicy.
func (g *gateway) restorePolicyVersion(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body struct {
		ExpectedVersion *int32  `json:"expected_version"`
		DryRun          bool    `json:"dry_run"`
		ConfirmedLosses *string `json:"confirmed_losses"`
		// Console đã cho người dùng xem phiên bản Agent đích của bản này. Vắng là Console bản cũ: giữ nguyên đích đang đặt.
		IncludesAgentVersion bool `json:"includes_agent_version"`
		downgradeBody             // Quay về một đích thấp hơn muốn Máy hạ thì chính lần quay về này phải xác nhận.
	}
	id, ok := groupRequest(w, r, &body)
	version, valid := positiveInt32(r.PathValue("version"))
	if !ok || !valid || body.ExpectedVersion == nil || *body.ExpectedVersion < 0 {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.policies.RestorePolicyVersion(r.Context(), &am.RestorePolicyVersionRequest{
		Actor: adminActor(actor), GroupId: id, Version: version, ExpectedVersion: *body.ExpectedVersion,
		DryRun: body.DryRun, ConfirmedLosses: textOrEmpty(body.ConfirmedLosses),
		IncludesAgentVersion: body.IncludesAgentVersion,
		ConfirmDowngrade:     body.ConfirmDowngrade, ConfirmDowngradeMachines: body.ConfirmDowngradeMachines,
	})
	if err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, savedPolicyJSON{Version: out.GetVersion(), Impact: toImpactJSON(out.GetImpact())})
}

// listPolicyVersions trả một trang lịch sử, mới nhất trước. limit từ 1 tới MaxAdminLimit, thiếu thì Agent
// Management dùng mặc định; before_version là phiên bản cuối của trang trước.
func (g *gateway) listPolicyVersions(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	in := &am.ListPolicyVersionsRequest{Actor: adminActor(actor), GroupId: r.PathValue("group_id")}
	query, ok := singleValues(r, "limit", "before_version")
	if ok && query.Has("limit") {
		in.Limit, ok = positiveInt32(query.Get("limit"))
	}
	if ok && query.Has("before_version") {
		in.BeforeVersion, ok = positiveInt32(query.Get("before_version"))
	}
	if !ok || !queryUUID(in.GetGroupId()) || in.GetLimit() > contract.MaxAdminLimit {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.policies.ListPolicyVersions(r.Context(), in)
	if err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	items := make([]policyVersionJSON, 0, len(out.GetItems()))
	for _, version := range out.GetItems() {
		items = append(items, toPolicyVersionJSON(version))
	}
	writeJSON(w, http.StatusOK, struct {
		Items   []policyVersionJSON `json:"items"`
		HasMore bool                `json:"has_more"`
	}{items, out.GetHasMore()})
}

// getPolicyVersion trả một phiên bản cùng nội dung của nó và của bản trước, để Console hiện phần khác nhau.
func (g *gateway) getPolicyVersion(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	id := r.PathValue("group_id")
	version, ok := positiveInt32(r.PathValue("version"))
	if !ok || !queryUUID(id) || r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.policies.GetPolicyVersion(r.Context(), &am.GetPolicyVersionRequest{Actor: adminActor(actor), GroupId: id, Version: version})
	if err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	detail := struct {
		policyVersionJSON
		ScanSchedule         settingJSON  `json:"scan_schedule"`
		PreviousScanSchedule *settingJSON `json:"previous_scan_schedule"` // null khi không có bản trước hoặc đã xoá theo hạn.
		// Hai danh sách; null khi phiên bản do Agent Management bản cũ lưu, vì bản đó không nói gì về danh sách.
		ScanExclusions *policyListJSON `json:"scan_exclusions"`
		AppBlocks      *policyListJSON `json:"app_blocks"`
		// Của phiên bản gần nhất trước đó có danh sách; null khi không có.
		PreviousScanExclusions *policyListJSON `json:"previous_scan_exclusions"`
		PreviousAppBlocks      *policyListJSON `json:"previous_app_blocks"`
		// Phiên bản Agent đích; null khi phiên bản do Agent Management bản cũ lưu.
		AgentVersion         *agentVersionJSON `json:"agent_version"`
		PreviousAgentVersion *agentVersionJSON `json:"previous_agent_version"` // Của phiên bản gần nhất trước đó có mục này.
	}{
		policyVersionJSON: toPolicyVersionJSON(out.GetVersion()), ScanSchedule: toSettingJSON(out.GetScanSchedule()),
		PreviousScanSchedule: toOptionalSettingJSON(out.GetPreviousScanSchedule()),
		ScanExclusions:       toVersionListJSON(out.GetScanExclusions()), AppBlocks: toVersionListJSON(out.GetAppBlocks()),
		PreviousScanExclusions: toVersionListJSON(out.GetPreviousScanExclusions()), PreviousAppBlocks: toVersionListJSON(out.GetPreviousAppBlocks()),
		AgentVersion: toAgentVersionJSON(out.GetAgentVersion()), PreviousAgentVersion: toAgentVersionJSON(out.GetPreviousAgentVersion()),
	}
	writeJSON(w, http.StatusOK, detail)
}

// parseSchedule đọc value trong yêu cầu lưu. Trả nil, true khi là null, tức kế thừa. Trả false khi thiếu,
// có trường lạ, thiếu ngày hay giờ, hoặc giờ không đúng dạng HH:MM. Ngày trùng, ngoài 1–7 và kiểu lạ do
// Agent Management kiểm.
func parseSchedule(raw json.RawMessage) (*am.ScanSchedule, bool) {
	if len(raw) == 0 {
		return nil, false
	}
	var in *scheduleJSON
	if !decodeStrict(raw, &in) {
		return nil, false
	}
	if in == nil {
		return nil, true
	}
	out := &am.ScanSchedule{Mode: in.Mode, IsoDays: in.Days}
	if in.Mode == contract.ScanModeOff {
		return out, in.Days == nil && in.Time == nil // Kèm ngày giờ là người gọi hiểu sai, không bỏ qua.
	}
	if len(in.Days) == 0 || in.Time == nil || len(*in.Time) != len("15:04") {
		return nil, false
	}
	at, err := time.Parse("15:04", *in.Time)
	out.MinuteOfDay = uint32(at.Hour()*60 + at.Minute()) // #nosec G115 -- 0–1439.
	return out, err == nil
}

// positiveInt32 đọc một số nguyên dương viết thường, như số phiên bản trên đường dẫn. Trả false khi có
// dấu, số 0 ở đầu hay quá int32, để một phiên bản chỉ có một địa chỉ.
func positiveInt32(text string) (int32, bool) {
	n, err := strconv.ParseInt(text, 10, 32)
	return int32(n), err == nil && n > 0 && strconv.FormatInt(n, 10) == text
}

// toScheduleJSON đổi một lịch sang JSON; nil khi vắng, tức kế thừa hoặc chưa nhóm nào đặt.
func toScheduleJSON(in *am.ScanSchedule) *scheduleJSON {
	if in == nil {
		return nil
	}
	out := &scheduleJSON{Mode: in.GetMode()}
	if in.GetMode() != contract.ScanModeOff {
		at := fmt.Sprintf("%02d:%02d", in.GetMinuteOfDay()/60, in.GetMinuteOfDay()%60)
		out.Days, out.Time = in.GetIsoDays(), &at
	}
	return out
}

// toSettingJSON đổi phần policy của riêng một nhóm sang JSON.
func toSettingJSON(in *am.ScanScheduleSetting) settingJSON {
	return settingJSON{Value: toScheduleJSON(in.GetValue()), Locked: in.GetLocked()}
}

// toOptionalSettingJSON như toSettingJSON, nhưng trả nil khi cả phần lịch vắng: không có gì để nói, khác với một nhóm
// đang kế thừa.
func toOptionalSettingJSON(in *am.ScanScheduleSetting) *settingJSON {
	if in == nil {
		return nil
	}
	out := toSettingJSON(in)
	return &out
}

// toGroupRefJSON đổi một tham chiếu nhóm sang JSON; nil khi vắng.
func toGroupRefJSON(in *am.GroupRef) *groupRefJSON {
	if in == nil {
		return nil
	}
	return &groupRefJSON{GroupID: optionalMachineText(in.GetGroupId()), Name: optionalMachineText(in.GetName()), OutsideScope: in.GetOutsideScope()}
}

// toImpactJSON đổi ảnh hưởng sang JSON; losses luôn là mảng để Console không phải kiểm null.
func toImpactJSON(in *am.PolicyImpact) impactJSON {
	out := impactJSON{
		Groups: in.GetGroups(), Machines: in.GetMachines(), UnsupportedMachines: in.GetUnsupportedMachines(),
		Losses: make([]lossJSON, 0, len(in.GetLosses())), LossesDigest: optionalMachineText(in.GetLossesDigest()),
		Upgrade: toUpgradeImpactJSON(in.GetUpgrade()),
	}
	for _, loss := range in.GetLosses() {
		out.Losses = append(out.Losses, lossJSON{
			GroupID: loss.GetGroupId(), Name: loss.GetName(),
			ScanSchedule: toOptionalSettingJSON(loss.GetScanSchedule()), Lists: toListLossesJSON(loss.GetLists()),
			AgentVersion: toAgentVersionJSON(loss.GetAgentVersion()),
		})
	}
	return out
}

// toPolicyVersionJSON đổi một phiên bản sang JSON.
func toPolicyVersionJSON(in *am.PolicyVersion) policyVersionJSON {
	out := policyVersionJSON{
		Version: in.GetVersion(), CreatedAt: in.GetCreatedAt().AsTime(), CreatedByName: in.GetCreatedByName(),
		Origin: in.GetOrigin(), Cause: toGroupRefJSON(in.GetCause()),
	}
	if from := in.GetRestoredFrom(); from != 0 {
		out.RestoredFrom = &from
	}
	return out
}
