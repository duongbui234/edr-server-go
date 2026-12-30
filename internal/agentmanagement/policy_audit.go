package agentmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Hành động của cây nhóm và policy trong bản ghi kiểm toán (LLD 9.3 mục 25). Đối tượng luôn là nhóm, kể
// cả khi lưu policy, nên lọc trang Kiểm toán theo loại agent_group ra đủ mọi thay đổi cần làm lại sau
// khôi phục (mục 27.3).
const (
	auditGroupObject   = "agent_group"
	auditGroupCreate   = "agent_group.create"
	auditGroupRename   = "agent_group.rename"
	auditGroupMove     = "agent_group.move"
	auditGroupDelete   = "agent_group.delete"
	auditGroupRestore  = "agent_group.restore" // Hệ thống tự khôi phục lúc khởi động (mục 20.2).
	auditPolicySave    = "agent_policy.save"   // Lưu, khoá và mở khoá.
	auditPolicyRestore = "agent_policy.restore"
	auditPolicyClear   = "agent_policy.clear" // Nhóm bên dưới mất giá trị riêng.
	auditPolicyRead    = "agent_policy.read"  // Chỉ ghi khi xem nhóm ngoài phạm vi.
)

// treeAuditDetails là audit_events.details của cây nhóm và policy. Mỗi hành động chỉ điền phần của nó; trường
// vắng không xuất hiện trong bản ghi.
type treeAuditDetails struct {
	Name          string        `json:"name,omitempty"`           // Tên nhóm vừa tạo hoặc vừa xoá.
	ParentID      string        `json:"parent_id,omitempty"`      // Nhóm cha của nhóm vừa tạo hoặc vừa xoá.
	NameBefore    string        `json:"name_before,omitempty"`    // Đổi tên, tự khôi phục.
	NameAfter     string        `json:"name_after,omitempty"`     // Như trên.
	ParentBefore  string        `json:"parent_before,omitempty"`  // Dời, tự khôi phục.
	ParentAfter   string        `json:"parent_after,omitempty"`   // Như trên.
	VersionBefore *int32        `json:"version_before,omitempty"` // Lưu, quay về; con trỏ để số 0 vẫn được ghi.
	VersionAfter  *int32        `json:"version_after,omitempty"`  // Như trên.
	RestoredFrom  int32         `json:"restored_from,omitempty"`  // Phiên bản được quay về.
	Before        *auditSetting `json:"before,omitempty"`         // Phần riêng của nhóm trước khi lưu.
	After         *auditSetting `json:"after,omitempty"`          // Phần riêng của nhóm sau khi lưu.
	Lists         []auditList   `json:"lists,omitempty"`          // Các danh sách vừa đổi khi lưu hoặc quay về; mục không đổi thì không có.
	Groups        *uint32       `json:"groups,omitempty"`         // Số nhóm có policy đích đổi.
	Machines      *uint32       `json:"machines,omitempty"`       // Số Máy hiện hành trong các nhóm đó.
	Lost          *auditSetting `json:"lost,omitempty"`           // Lịch nhóm này vừa mất; vắng khi lịch còn nguyên.
	LostLists     []auditLoss   `json:"lost_lists,omitempty"`     // Các danh sách nhóm này vừa mất.
	LockedBy      string        `json:"locked_by,omitempty"`      // Nhóm đang khoá, khiến giá trị bị mất.

	AgentVersionBefore *auditAgentVersion `json:"agent_version_before,omitempty"` // Thiết đặt đích trước khi lưu; chỉ khi nó đổi.
	AgentVersionAfter  *auditAgentVersion `json:"agent_version_after,omitempty"`  // Thiết đặt đích sau khi lưu.
	UpgradeMachines    *uint32            `json:"upgrade_machines,omitempty"`     // Số Máy sẽ nâng cấp.
	DowngradeMachines  *uint32            `json:"downgrade_machines,omitempty"`   // Số Máy đang chạy bản cao hơn đích mới.
	ConfirmDowngrade   bool               `json:"confirm_downgrade,omitempty"`    // Lần lưu kèm xác nhận hạ các Máy đó.
	LostAgentVersion   *auditAgentVersion `json:"lost_agent_version,omitempty"`   // Thiết đặt đích nhóm này vừa mất.
}

// auditAgentVersion là thiết đặt phiên bản đích trong bản ghi kiểm toán, cùng khuôn với REST.
type auditAgentVersion struct {
	Mode    string `json:"mode"`              // inherit, keep hoặc version.
	Version string `json:"version,omitempty"` // Chỉ có khi mode là version.
	Locked  bool   `json:"locked"`
}

// audited đổi thiết đặt đích sang khuôn của bản ghi kiểm toán.
func (s agentVersionSetting) audited() *auditAgentVersion {
	out := &auditAgentVersion{Mode: "version", Version: s.target, Locked: s.locked}
	switch s.target {
	case "":
		out.Mode = "inherit"
	case versionKeep:
		out.Mode, out.Version = "keep", ""
	}
	return out
}

// auditSetting là phần cài đặt của một nhóm trong bản ghi kiểm toán, cùng khuôn với REST (LLD 9.3 mục
// 23.3) để người đọc trang Kiểm toán không phải học thêm khuôn thứ hai.
type auditSetting struct {
	Value  *auditSchedule `json:"value"` // null là kế thừa nhóm cha.
	Locked bool           `json:"locked"`
}

// auditSchedule là một lịch. Ngày và giờ vắng khi mode là off.
type auditSchedule struct {
	Mode string  `json:"mode"`           // off, quick hoặc full.
	Days []int16 `json:"days,omitempty"` // 1 là thứ Hai … 7 là Chủ nhật.
	Time string  `json:"time,omitempty"` // HH:MM theo giờ của Máy.
}

// audited đổi phần cài đặt sang khuôn của bản ghi kiểm toán.
func (s scanSetting) audited() *auditSetting {
	out := &auditSetting{Locked: s.locked}
	if s.mode != "" {
		out.Value = &auditSchedule{Mode: s.mode, Days: s.days}
		if len(s.days) > 0 {
			out.Value.Time = fmt.Sprintf("%02d:%02d", s.minute/60, s.minute%60)
		}
	}
	return out
}

// auditValues là số giá trị tối đa kể ra cho phần thêm, và cho phần bớt, của một danh sách. Nội dung đủ nằm ở lịch sử
// policy; ghi cả danh sách thì bản ghi có thể vượt trần 1 MiB của topic audit (LLD 9.4 mục 9).
const auditValues = 100

// auditList là thay đổi của một danh sách trong bản ghi kiểm toán. Sửa ghi chú hay thứ tự thì added và removed là 0.
type auditList struct {
	Section       string   `json:"section"`                  // scan_exclusions hoặc app_blocks.
	Added         int      `json:"added"`                    // Số mục thêm.
	Removed       int      `json:"removed"`                  // Số mục bớt.
	AddedValues   []string `json:"added_values,omitempty"`   // Tối đa auditValues giá trị đầu.
	RemovedValues []string `json:"removed_values,omitempty"` // Như trên.
	LockedBefore  bool     `json:"locked_before"`
	LockedAfter   bool     `json:"locked_after"`
}

// auditLoss là một danh sách bị mất trong bản ghi kiểm toán, cùng khuôn với REST (LLD 9.4 mục 8.4).
type auditLoss struct {
	Section string `json:"section"`
	Entries int    `json:"entries"` // Số mục đã mất.
	Locked  bool   `json:"locked"`  // Mất cả khoá riêng.
}

// auditListChanges so hai danh sách của một nhóm trước và sau khi lưu. Trả nil khi không danh sách nào đổi.
func auditListChanges(before, after groupSetting) []auditList {
	var out []auditList
	for i, section := range listSections {
		old, now := before.lists[i], after.lists[i]
		if old.equal(now) {
			continue
		}
		change := auditList{Section: section, LockedBefore: old.locked, LockedAfter: now.locked}
		change.Added, change.AddedValues = missingFrom(old, now)
		change.Removed, change.RemovedValues = missingFrom(now, old)
		out = append(out, change)
	}
	return out
}

// missingFrom đếm các mục có trong entries mà base không có, so theo loại và giá trị. Trả kèm auditValues giá trị đầu.
func missingFrom(base, entries listSetting) (count int, values []string) {
	known := map[policyEntry]bool{}
	for _, entry := range base.entries {
		known[policyEntry{Kind: entry.Kind, Value: entry.Value}] = true
	}
	for _, entry := range entries.entries {
		if known[policyEntry{Kind: entry.Kind, Value: entry.Value}] {
			continue
		}
		if count++; count <= auditValues {
			values = append(values, entry.Value)
		}
	}
	return count, values
}

// writeTreeAudit thêm event kèm details vào giao dịch tx của bên gọi. Trả lỗi thì bên gọi phải huỷ cả
// giao dịch: không có bằng chứng thì không đổi cây, không lưu policy.
func writeTreeAudit(ctx context.Context, tx *sql.Tx, recorder *audit.Recorder, event audit.Event, details treeAuditDetails) error {
	raw, err := json.Marshal(details)
	if err != nil {
		return fmt.Errorf("đóng gói bằng chứng kiểm toán: %w", err)
	}
	event.Details = raw
	return recorder.Write(ctx, tx, event)
}

// auditLosses ghi một dòng cho mỗi nhóm bên dưới vừa mất giá trị riêng. event là bản ghi của thao tác
// chính, cho người thực hiện và ID yêu cầu, nên các dòng của cùng một lần khoá nối được với nhau.
func (s *policyService) auditLosses(ctx context.Context, tx *sql.Tx, event audit.Event, losses []policyLoss) error {
	for _, loss := range losses {
		details := treeAuditDetails{LockedBy: loss.cause.String()}
		if loss.lost.scan.isSet() {
			details.Lost = loss.lost.scan.audited()
		}
		if loss.lost.agent.isSet() {
			details.LostAgentVersion = loss.lost.agent.audited()
		}
		for i, list := range loss.lost.lists {
			if list.isSet() {
				details.LostLists = append(details.LostLists, auditLoss{Section: listSections[i], Entries: len(list.entries), Locked: list.locked})
			}
		}
		cleared := operationEvent(event, auditPolicyClear, auditGroupObject, loss.group.String())
		if err := writeTreeAudit(ctx, tx, s.audit, cleared, details); err != nil {
			return err
		}
	}
	return nil
}

// treeEditor là người sửa cây hoặc policy đã qua phép kiểm quyền.
type treeEditor struct {
	group  uuid.UUID    // Nhóm bị sửa.
	event  audit.Event  // Bản ghi kiểm toán thành công của thao tác, chưa có details.
	by     policyAuthor // Ghi vào từng phiên bản policy.
	dryRun bool         // Xem trước: không ghi gì, kể cả kiểm toán của lần bị từ chối.
}

// authorizeEdit kiểm lại người sửa: chỉ Administrator có phạm vi toàn bộ (LLD 9.3 Đ13), vì dời một nhóm
// hay khoá một mục ảnh hưởng cả những nhóm người giới hạn phạm vi không thấy.
//
// Tham số:
//   - actor:   người dùng, vai trò và phạm vi do Identity & Access cấp.
//   - action:  hành động ghi vào kiểm toán.
//   - groupID: nhóm trong yêu cầu, chưa kiểm dạng.
//   - dryRun:  yêu cầu chỉ xem trước.
//
// Trả FORBIDDEN, có dòng kiểm toán thất bại, khi sai vai trò hoặc phạm vi; actor sai khuôn thì không biết
// ai để ghi. Trả INVALID_REQUEST khi groupID sai dạng.
func (s *policyService) authorizeEdit(ctx context.Context, actor *am.AdminActor, action, groupID string, dryRun bool) (treeEditor, error) {
	scope, event, err := authorizeAgentActor(ctx, actor)
	if err != nil {
		return treeEditor{}, err
	}
	id, invalid := parseMachineID(groupID) // Cùng dạng UUID với mọi ID nhận từ API.
	editor := treeEditor{group: id, dryRun: dryRun, by: policyAuthor{id: uuid.MustParse(event.ActorID), name: actor.GetUsername()}}
	objectID := ""
	if invalid == nil {
		objectID = id.String() // ID sai dạng là chữ do người gọi viết, không đưa vào bản ghi.
	}
	editor.event = operationEvent(event, action, auditGroupObject, objectID)
	if actor.GetRole() != iam.RoleAdministrator || !scope.all {
		return treeEditor{}, s.editFailed(ctx, editor, adminForbidden())
	}
	return editor, invalid
}

// editFailed đổi lỗi của một lần sửa thành lỗi trả cho người gọi. Từ chối có lý do thì ghi một dòng kiểm
// toán thất bại bằng giao dịch riêng, sau khi giao dịch sửa đã huỷ; không ghi được dòng đó thì vẫn từ
// chối. Lỗi kho thì ghi log và trả UNAVAILABLE.
func (s *policyService) editFailed(ctx context.Context, editor treeEditor, err error) error {
	reason := rpcerr.Reason(err)
	if reason == "" {
		return s.unavailable(ctx, editor.event.Action, err)
	}
	if !editor.dryRun {
		editor.event.Outcome, editor.event.ReasonCode = "failure", reason
		_ = s.audit.Record(ctx, s.db, editor.event) // Recorder đã ghi log và số đo; quyết định từ chối giữ nguyên.
	}
	return err
}

// authorizeRead kiểm người xem policy hoặc lịch sử của một nhóm: cả ba vai trò, trong phạm vi được cấp.
//
// Trả phạm vi và ID nhóm. Lỗi: INVALID_REQUEST khi groupID sai dạng; FORBIDDEN khi sai vai trò, hoặc khi
// nhóm ngoài phạm vi, có dòng kiểm toán thất bại để người dò nhóm khác để lại dấu; UNAVAILABLE khi không
// ghi được dòng đó. Nhóm không có thật cũng là ngoài phạm vi với người giới hạn nhóm, để không dò được ID
// nào có thật.
func (s *policyService) authorizeRead(ctx context.Context, actor *am.AdminActor, groupID string) (adminScope, uuid.UUID, error) {
	scope, event, err := authorizeCommand(ctx, actor, commandReaders) // Cùng ba vai trò với commands.read.
	if err != nil {
		return adminScope{}, uuid.Nil, err
	}
	id, err := parseMachineID(groupID)
	if err != nil {
		return adminScope{}, uuid.Nil, err
	}
	if !scope.contains(id) {
		event = operationEvent(event, auditPolicyRead, auditGroupObject, id.String())
		event.Outcome, event.ReasonCode = "failure", iam.Forbidden
		if err := s.audit.Record(ctx, s.db, event); err != nil {
			return adminScope{}, uuid.Nil, adminUnavailable() // Recorder đã ghi log và số đo.
		}
		return adminScope{}, uuid.Nil, adminForbidden()
	}
	return scope, id, nil
}

// readFailed đổi lỗi của một lần đọc thành lỗi trả cho người gọi: từ chối có lý do thì giữ nguyên, lỗi
// kho thì ghi log và trả UNAVAILABLE. doing nói việc đang làm dở.
func (s *policyService) readFailed(ctx context.Context, doing string, err error) error {
	if rpcerr.Reason(err) != "" {
		return err
	}
	return s.unavailable(ctx, doing, err)
}

// rootFixed báo thao tác không áp dụng cho nhóm gốc (Q31).
func rootFixed() error {
	return groupRefused(contract.GroupRootFixed, "Không đổi tên, dời hay xoá được nhóm gốc.")
}
