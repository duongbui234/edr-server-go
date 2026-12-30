package apigateway

// Danh sách Máy lỗi, cho chạy tiếp phiên bản đang ngừng và mở khoá sau khôi phục trên REST (06.21 mục 12.4, 13).

import (
	"encoding/hex"
	"net/http"
	"time"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// targetsDigestBytes: độ dài chuỗi băm của bộ đích (SHA-256).
const targetsDigestBytes = 32

// upgradeLockJSON là khoá sau khi khôi phục database. Hai trường cuối chỉ có khi người xem mở được khoá, nên trang dựa vào chúng
// để hiện nút "Xem lại và mở khoá".
type upgradeLockJSON struct {
	LockID   string    `json:"lock_id"`   // Gửi lại khi mở.
	LockedAt time.Time `json:"locked_at"` // Lúc chạy command restored.
	// Targets: mỗi đích đang có một dòng; mảng rỗng khi không nhóm nào có đích. Vắng khi người xem không mở được.
	Targets *[]unlockTargetJSON `json:"targets,omitempty"`
	// TargetsDigest: chuỗi băm của bộ đích, viết bằng hex. Gửi lại khi mở, để không mở một bộ đích chưa ai xem.
	TargetsDigest string `json:"targets_digest,omitempty"`
}

// unlockTargetJSON là việc sẽ xảy ra với một phiên bản đích nếu mở khoá lúc này.
type unlockTargetJSON struct {
	Version   string          `json:"version"`   // Đích đang ghi.
	Groups    []*groupRefJSON `json:"groups"`    // Các nhóm tự đặt phiên bản này.
	Upgrade   uint32          `json:"upgrade"`   // Máy sẽ nâng cấp.
	Downgrade uint32          `json:"downgrade"` // Máy sẽ hạ.
	Unseen    uint32          `json:"unseen"`    // Máy chưa nối lại từ lúc khoá.
	Failed    uint32          `json:"failed"`    // Máy đang lỗi ở phiên bản này.
	Blocked   *string         `json:"blocked"`   // halted, package_missing hoặc null.
}

// versionFailureJSON là một Máy lỗi.
type versionFailureJSON struct {
	MachineID   string        `json:"machine_id"`   // Để mở trang Máy.
	AgentID     string        `json:"agent_id"`     // Cần khi Thử lại.
	Hostname    string        `json:"hostname"`     // Tên Máy.
	Group       *groupRefJSON `json:"group"`        // Nhóm hiện tại.
	FromVersion *string       `json:"from_version"` // null khi không biết.
	Reason      string        `json:"reason"`       // Mã lý do ở 06.21 mục 7.2.
	Detail      *string       `json:"detail"`       // Lời của Agent; null khi không có.
	FailedAt    time.Time     `json:"failed_at"`    // Lúc lỗi.
	Retryable   bool          `json:"retryable"`    // Hiện nút Thử lại.
}

// toUpgradeLockJSON đổi khoá sang JSON; nil khi không khoá. Agent Management chỉ gửi chuỗi băm cho người mở được khoá.
func toUpgradeLockJSON(in *am.AgentUpgradeLock) *upgradeLockJSON {
	if in == nil {
		return nil
	}
	out := &upgradeLockJSON{LockID: in.GetLockId(), LockedAt: in.GetLockedAt().AsTime()}
	if len(in.GetTargetsDigest()) == 0 {
		return out
	}
	targets := make([]unlockTargetJSON, 0, len(in.GetTargets())) // Luôn là mảng.
	for _, target := range in.GetTargets() {
		groups := make([]*groupRefJSON, 0, len(target.GetGroups()))
		for _, group := range target.GetGroups() {
			groups = append(groups, toGroupRefJSON(group))
		}
		targets = append(targets, unlockTargetJSON{
			Version: target.GetVersion(), Groups: groups, Upgrade: target.GetUpgrade(), Downgrade: target.GetDowngrade(),
			Unseen: target.GetUnseen(), Failed: target.GetFailed(), Blocked: optionalMachineText(target.GetBlocked()),
		})
	}
	out.Targets, out.TargetsDigest = &targets, hex.EncodeToString(in.GetTargetsDigest())
	return out
}

// listVersionFailures trả một trang các Máy đang lỗi ở một phiên bản, mới nhất trước, cùng số Máy lỗi ngoài phạm vi. limit từ 1
// tới 100, thiếu thì Agent Management dùng mặc định. Khuôn của phiên bản do Agent Management kiểm.
func (g *gateway) listVersionFailures(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	query, limit, ok := adminListQuery(r)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	out, err := g.upgrades.ListVersionFailures(r.Context(), &am.ListVersionFailuresRequest{
		Actor: adminActor(actor), Version: r.PathValue("version"), Limit: limit, Cursor: query.Get("cursor"),
	})
	if err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	items := make([]versionFailureJSON, 0, len(out.GetItems())) // Luôn là mảng.
	for _, item := range out.GetItems() {
		items = append(items, versionFailureJSON{
			MachineID: item.GetMachineId(), AgentID: item.GetAgentId(), Hostname: item.GetHostname(), Group: toGroupRefJSON(item.GetGroup()),
			FromVersion: optionalMachineText(item.GetFromVersion()), Reason: item.GetReason(), Detail: optionalMachineText(item.GetDetail()),
			FailedAt: item.GetFailedAt().AsTime(), Retryable: item.GetRetryable(),
		})
	}
	writeJSON(w, http.StatusOK, struct {
		Items        []versionFailureJSON `json:"items"`
		NextCursor   *string              `json:"next_cursor"`
		OutsideScope uint32               `json:"outside_scope"` // Chỉ có số, không có tên Máy.
	}{items, cursorJSON(out.GetNextCursor()), out.GetOutsideScope()})
}

// resumeAgentVersion cho một phiên bản đang ngừng chạy tiếp (06.21 mục 9.3) và trả 204. 409 VERSION_NOT_HALTED nghĩa là trang đã
// cũ: người khác vừa bấm, hoặc phiên bản vừa bị ngừng một lần khác.
func (g *gateway) resumeAgentVersion(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body struct {
		// HaltID là lần ngừng người bấm đang thấy trên trang. Agent Management kiểm khuôn.
		HaltID string `json:"halt_id"`
	}
	if !readBodyWithin(w, r, &body, maxLifecycleBody) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	_, err := g.upgrades.ResumeAgentVersion(r.Context(), &am.ResumeAgentVersionRequest{
		Actor: adminActor(actor), Version: r.PathValue("version"), HaltId: body.HaltID,
	})
	if err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// unlockAgentUpgrades mở khoá sau khôi phục (06.21 mục 10.1) và trả 204. 409 UPGRADES_NOT_LOCKED hoặc UPGRADE_TARGETS_CHANGED thì
// trang tải lại rồi người dùng xem lại.
func (g *gateway) unlockAgentUpgrades(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	var body struct {
		LockID        string `json:"lock_id"`        // Khoá người bấm đang xem.
		TargetsDigest string `json:"targets_digest"` // Bộ đích người bấm đang xem, viết bằng hex.
	}
	if !readBodyWithin(w, r, &body, maxLifecycleBody) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	digest, err := hex.DecodeString(body.TargetsDigest)
	if err != nil || len(digest) != targetsDigestBytes {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	_, err = g.upgrades.UnlockAgentUpgrades(r.Context(), &am.UnlockAgentUpgradesRequest{
		Actor: adminActor(actor), LockId: body.LockID, TargetsDigest: digest,
	})
	if err != nil {
		writePolicyError(w, session.GetRequestId(), err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
