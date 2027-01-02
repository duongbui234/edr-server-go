package apigateway

import (
	"encoding/json"
	"net/http"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Phiên bản Agent đích của nhóm trên REST (06.21 mục 12.4).

// agentVersionModes nối chữ của trường mode trong REST với hợp đồng gRPC.
var agentVersionModes = map[string]am.AgentVersionMode{
	"inherit": am.AgentVersionMode_AGENT_VERSION_MODE_INHERIT, // Theo nhóm cha.
	"keep":    am.AgentVersionMode_AGENT_VERSION_MODE_KEEP,    // Giữ nguyên bản đang chạy.
	"version": am.AgentVersionMode_AGENT_VERSION_MODE_VERSION, // Đúng phiên bản ở trường version.
}

// agentVersionJSON là thiết đặt phiên bản đích của riêng một nhóm.
type agentVersionJSON struct {
	Mode    string  `json:"mode"`    // inherit, keep hoặc version.
	Version *string `json:"version"` // Chỉ có khi mode là version.
	Locked  bool    `json:"locked"`  // Nhóm bên dưới không đặt riêng được.
}

// effectiveAgentVersionJSON là đích đang có hiệu lực ở một nhóm.
type effectiveAgentVersionJSON struct {
	Version   *string       `json:"version"`   // null là không có đích.
	Source    *groupRefJSON `json:"source"`    // Nhóm đã đặt; null khi chưa nhóm nào đặt.
	LockedBy  *groupRefJSON `json:"locked_by"` // Nhóm đang khoá.
	Available bool          `json:"available"` // Gói còn trong danh mục; false thì Máy chưa nhận được đích.
	Halted    bool          `json:"halted"`    // Server đang ngừng phiên bản này.
}

// upgradeImpactJSON là số Máy bị ảnh hưởng của một lần đặt đích.
type upgradeImpactJSON struct {
	Upgrade       uint32 `json:"upgrade"`        // Sẽ nâng cấp.
	Downgrade     uint32 `json:"downgrade"`      // Đang chạy bản cao hơn đích.
	OnTarget      uint32 `json:"on_target"`      // Đã ở đích.
	Unsupported   uint32 `json:"unsupported"`    // Agent chưa hỗ trợ.
	DownloadBytes int64  `json:"download_bytes"` // Lượng tải ước tính.
	Machines      uint32 `json:"machines"`       // Tổng số Máy của các nhóm nhận đích.
}

// upgradeCountsJSON là số Máy của một nhóm theo trạng thái nâng cấp (06.21 mục 5.2).
type upgradeCountsJSON struct {
	OnTarget    uint32 `json:"on_target"`   // Đã lên.
	Waiting     uint32 `json:"waiting"`     // Đang chờ.
	Downloading uint32 `json:"downloading"` // Đang tải.
	Restarting  uint32 `json:"restarting"`  // Chờ khởi động lại.
	Failed      uint32 `json:"failed"`      // Lỗi.
	Higher      uint32 `json:"higher"`      // Cao hơn đích.
	Unsupported uint32 `json:"unsupported"` // Agent chưa hỗ trợ.
}

// agentVersionSummaryJSON là một phiên bản của GET /agent-versions.
type agentVersionSummaryJSON struct {
	Version   string             `json:"version"`   // Ba số.
	Available bool               `json:"available"` // Còn trong danh mục, tức chọn làm đích được.
	Groups    uint32             `json:"groups"`    // Số nhóm trong phạm vi đang lấy làm đích.
	Counts    *upgradeCountsJSON `json:"counts"`    // Máy trong phạm vi có đích là phiên bản này; null khi không Máy nào.
	// RecentFailed, RecentTried: bộ đếm tự ngừng trong 24 giờ, trên mọi nhóm, kể cả ngoài phạm vi.
	RecentFailed  uint32            `json:"recent_failed"`
	RecentTried   uint32            `json:"recent_tried"`
	Halt          *agentVersionHalt `json:"halt"`            // null khi không đang ngừng.
	ResumedAt     *time.Time        `json:"resumed_at"`      // Lần cho chạy tiếp gần nhất; null khi chưa có.
	ResumedByName *string           `json:"resumed_by_name"` // Người cho chạy tiếp lần đó.
}

// agentVersionHalt là lần ngừng đang mở của một phiên bản.
type agentVersionHalt struct {
	HaltID   string    `json:"halt_id"`   // Gửi lại khi cho chạy tiếp.
	HaltedAt time.Time `json:"halted_at"` // Lúc ngừng.
	Failed   uint32    `json:"failed"`    // Số Máy lỗi lúc ngừng.
	Tried    uint32    `json:"tried"`     // Số Máy đã có kết quả lúc ngừng.
}

// listAgentVersions trả các phiên bản Agent chọn được làm đích và các phiên bản đang ngừng, cao nhất trước, kèm lock khi việc
// nâng cấp đang khoá sau khôi phục (06.21 mục 12.4). Không nhận tham số nào.
func (g *gateway) listAgentVersions(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.upgrades.ListAgentVersions(r.Context(), &am.ListAgentVersionsRequest{Actor: adminActor(actor)})
	if err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	versions := make([]agentVersionSummaryJSON, 0, len(out.GetVersions())) // Luôn là mảng.
	for _, item := range out.GetVersions() {
		version := agentVersionSummaryJSON{
			Version: item.GetVersion(), Available: item.GetAvailable(), Groups: item.GetGroups(), Counts: toUpgradeCountsJSON(item.GetCounts()),
			RecentFailed: item.GetRecentFailed(), RecentTried: item.GetRecentTried(), ResumedByName: optionalMachineText(item.GetResumedByName()),
		}
		if at := item.GetResumedAt(); at != nil {
			resumed := at.AsTime()
			version.ResumedAt = &resumed
		}
		if halt := item.GetHalt(); halt != nil {
			version.Halt = &agentVersionHalt{
				HaltID: halt.GetHaltId(), HaltedAt: halt.GetHaltedAt().AsTime(), Failed: halt.GetFailed(), Tried: halt.GetTried(),
			}
		}
		versions = append(versions, version)
	}
	writeJSON(w, http.StatusOK, struct {
		Versions []agentVersionSummaryJSON `json:"versions"`
		Lock     *upgradeLockJSON          `json:"lock,omitempty"` // Chỉ có khi đang khoá.
	}{versions, toUpgradeLockJSON(out.GetLock())})
}

// retryUpgrade cho một Máy thử lại phiên bản đích mà nó đã lỗi (06.21 mục 9.4) và trả 204. Nút trên trang chỉ hiện khi bấm
// được, nên 409 nghĩa là trang đã cũ: người khác vừa bấm, đích vừa đổi, hoặc gói vừa bị xoá.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu trong lỗi.
//   - actor:   danh tính và phạm vi nhóm do Check trả, không lấy gì từ trình duyệt.
func (g *gateway) retryUpgrade(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body struct {
		// Version là phiên bản người bấm đang thấy trên trang. Agent Management kiểm khuôn, và từ chối khi đích đã khác.
		Version string `json:"version"`
	}
	machineID, agentID, ok := installationPath(r)
	if !ok || !readBodyWithin(w, r, &body, maxLifecycleBody) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	_, err := g.upgrades.RetryUpgrade(r.Context(), &am.RetryUpgradeRequest{
		Actor: adminActor(actor), MachineId: machineID, AgentId: agentID, Version: body.Version,
	})
	if status.Code(err) == codes.NotFound && rpcerr.Reason(err) == auth.NotFound {
		writeError(w, session.GetRequestId(), http.StatusNotFound, auth.NotFound, "Không tìm thấy bản cài này của Máy.")
		return
	}
	if err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// parseAgentVersion đọc agent_version trong thân lưu. raw rỗng là vắng cả mục: trả nil, true, tức giữ nguyên thiết đặt
// đang có. Trả false khi raw là null, có trường lạ, thiếu mode hay locked, hoặc mode lạ. Phiên bản đúng khuôn và đi cùng
// đúng mode hay không do Agent Management kiểm.
func parseAgentVersion(raw json.RawMessage) (*am.AgentVersionSetting, bool) {
	if len(raw) == 0 {
		return nil, true
	}
	var in *struct {
		Mode    *string `json:"mode"`
		Version *string `json:"version"` // Vắng hoặc null khi mode không phải version.
		Locked  *bool   `json:"locked"`
	}
	if !decodeStrict(raw, &in) || in == nil || in.Mode == nil || in.Locked == nil {
		return nil, false
	}
	mode, known := agentVersionModes[*in.Mode]
	if !known {
		return nil, false
	}
	return &am.AgentVersionSetting{Mode: mode, Version: textOrEmpty(in.Version), Locked: *in.Locked}, true
}

// toAgentVersionJSON đổi thiết đặt đích sang JSON; nil khi vắng, tức không có gì để nói về mục này.
func toAgentVersionJSON(in *am.AgentVersionSetting) *agentVersionJSON {
	if in == nil {
		return nil
	}
	out := &agentVersionJSON{Version: optionalMachineText(in.GetVersion()), Locked: in.GetLocked()}
	for name, mode := range agentVersionModes {
		if mode == in.GetMode() {
			out.Mode = name
		}
	}
	return out
}

// toEffectiveAgentVersionJSON đổi đích đang có hiệu lực sang JSON; nil khi Agent Management bản cũ không trả.
func toEffectiveAgentVersionJSON(in *am.EffectiveAgentVersion) *effectiveAgentVersionJSON {
	if in == nil {
		return nil
	}
	return &effectiveAgentVersionJSON{
		Version: optionalMachineText(in.GetVersion()), Source: toGroupRefJSON(in.GetSource()), LockedBy: toGroupRefJSON(in.GetLockedBy()),
		Available: in.GetAvailable(), Halted: in.GetHalted(),
	}
}

// toUpgradeImpactJSON đổi ảnh hưởng của một lần đặt đích; nil khi lần lưu không đụng phiên bản đích.
func toUpgradeImpactJSON(in *am.UpgradeImpact) *upgradeImpactJSON {
	if in == nil {
		return nil
	}
	return &upgradeImpactJSON{
		Upgrade: in.GetUpgrade(), Downgrade: in.GetDowngrade(), OnTarget: in.GetOnTarget(), Unsupported: in.GetUnsupported(),
		DownloadBytes: in.GetDownloadBytes(), Machines: in.GetMachines(),
	}
}

// toUpgradeCountsJSON đổi số Máy theo trạng thái nâng cấp; nil khi nhóm không có đích hoặc không có Máy.
func toUpgradeCountsJSON(in *am.UpgradeCounts) *upgradeCountsJSON {
	if in == nil {
		return nil
	}
	return &upgradeCountsJSON{
		OnTarget: in.GetOnTarget(), Waiting: in.GetWaiting(), Downloading: in.GetDownloading(), Restarting: in.GetRestarting(),
		Failed: in.GetFailed(), Higher: in.GetHigher(), Unsupported: in.GetUnsupported(),
	}
}
