package agentmanagement

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// GetGroupPolicy trả phần policy của riêng một nhóm, lịch, hai danh sách và phiên bản Agent đích đang có hiệu lực kèm
// nhóm nguồn và nhóm khoá, và lần lưu gần nhất (LLD 9.3 mục 23.2, LLD 9.4 mục 8.3, 06.21 mục 4.1). Nguồn ngoài phạm vi người xem thì giá trị vẫn hiện,
// còn tên, ID nhóm và ghi chú của mục thì không.
//
// Lỗi như authorizeRead, thêm NOT_FOUND khi nhóm không có hoặc đã xoá, và UNAVAILABLE khi không đọc được kho.
func (s *policyService) GetGroupPolicy(ctx context.Context, req *am.GetGroupPolicyRequest) (*am.GetGroupPolicyResponse, error) {
	scope, id, err := s.authorizeRead(ctx, req.GetActor(), req.GetGroupId())
	if err != nil {
		return nil, err
	}
	out := &am.GetGroupPolicyResponse{}
	err = readSnapshot(ctx, s.db, func(tx *sql.Tx) error {
		tree, err := loadGroupTree(ctx, tx)
		if err != nil {
			return err
		}
		node := tree[id]
		if node == nil {
			return adminNotFound()
		}
		target, err := tree.effective(id)
		if err != nil {
			return err
		}
		out.Version, out.ScanSchedule = node.version, settingProto(node.own.scan)
		out.ScanExclusions, out.AppBlocks = node.own.lists[0].proto(), node.own.lists[1].proto()
		lists := newListMerger(tree).at(id)
		out.EffectiveExclusions, out.EffectiveBlocks = tree.effectiveListProto(scope, lists[0]), tree.effectiveListProto(scope, lists[1])
		// Đếm lại thay vì đọc cột over_limit: bản cũ vừa dời nhóm mà bước tự sửa chưa chạy thì cột chưa kịp đổi.
		out.ListsOverLimit = lists.count() > contract.MaxPolicyEntries
		out.Effective = &am.EffectiveSchedule{Source: tree.ref(scope, target.source), LockedBy: tree.ref(scope, target.locked)}
		if source := tree[target.source]; source != nil {
			out.Effective.Value = scheduleProto(source.own.scan)
		}
		out.AgentVersion = node.own.agent.proto(false) // Phần của riêng nhóm; cờ xác nhận hạ chỉ có ở lịch sử.
		if out.EffectiveAgentVersion, err = tree.effectiveVersionProto(ctx, tx, scope, id); err != nil {
			return err
		}
		var saved sql.NullTime
		// Không có dòng: nhóm chưa từng đặt gì, hoặc vừa được khôi phục sau khi lịch sử đã xoá theo hạn.
		err = tx.QueryRowContext(ctx, `SELECT created_at, created_by_name FROM agent_group_policy WHERE group_id = $1 AND version = $2`,
			id, node.version).Scan(&saved, &out.SavedByName)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("đọc lần lưu gần nhất: %w", err)
		}
		if saved.Valid {
			out.SavedAt = timestamppb.New(saved.Time)
		}
		return nil
	})
	if err != nil {
		return nil, s.readFailed(ctx, "đọc policy của nhóm", err)
	}
	return out, nil
}

// ref dẫn tới nhóm id trong phản hồi cho người có phạm vi scope: ẩn ID và tên khi nhóm ngoài phạm vi, nil
// khi id là uuid.Nil.
func (t groupTree) ref(scope adminScope, id uuid.UUID) *am.GroupRef {
	if node := t[id]; node != nil {
		return groupRef(scope, id, node.name)
	}
	return nil
}

// groupRef như groupTree.ref, cho nhóm có thể đã xoá nên không còn trên cây.
func groupRef(scope adminScope, id uuid.UUID, name string) *am.GroupRef {
	if !scope.contains(id) {
		return &am.GroupRef{OutsideScope: true}
	}
	return &am.GroupRef{GroupId: id.String(), Name: name}
}

// SaveGroupPolicy lưu phần policy của riêng một nhóm, gồm khoá và mở khoá, hoặc chỉ xem trước khi dry_run
// (LLD 9.3 mục 20.3, LLD 9.4 mục 4.2, 06.21 mục 6.1). Vắng cả mục nào là giữ nguyên mục đó, nên Console bản cũ không
// xoá nhầm phiên bản đích. Mọi mục đi chung một phiên bản. confirm_downgrade là xác nhận hạ cho các Máy của những nhóm lấy
// đích từ nhóm này, chỉ đi cùng một số phiên bản và vẫn tạo phiên bản mới khi thiết đặt không đổi (06.21 mục 6.1 bước 4).
// Lỗi như changePolicy, thêm INVALID_ARGUMENT POLICY_ENTRY_INVALID kèm từng mục sai của hai danh sách, và khi vừa chọn một
// phiên bản khác hoặc xác nhận hạ: FAILED_PRECONDITION AGENT_VERSION_UNAVAILABLE, AGENT_VERSION_HALTED.
func (s *policyService) SaveGroupPolicy(ctx context.Context, req *am.SaveGroupPolicyRequest) (*am.SaveGroupPolicyResponse, error) {
	var setting groupSetting
	var err error
	setting.scan, err = settingFromProto(req.GetScanSchedule())
	requested := [listCount]*am.PolicyListSetting{req.GetScanExclusions(), req.GetAppBlocks()} // Theo thứ tự listSections.
	var bad []contract.PolicyEntryError
	for i, in := range requested {
		var wrong []contract.PolicyEntryError
		setting.lists[i], wrong = listFromProto(listSections[i], in)
		bad = append(bad, wrong...)
	}
	if in := req.GetAgentVersion(); in != nil {
		var wrong error
		if setting.agent, wrong = agentVersionFromProto(in); err == nil {
			err = wrong
		}
	}
	if err == nil {
		err = entriesInvalid(bad)
	}
	version, impact, err := s.changePolicy(ctx, req.GetActor(), policyChange{
		action: auditPolicySave, group: req.GetGroupId(), expected: req.GetExpectedVersion(),
		dryRun: req.GetDryRun(), confirmed: req.GetConfirmedLosses(), invalid: err,
		downgrade: downgradeConfirm{asked: req.GetConfirmDowngrade(), machines: req.GetConfirmDowngradeMachines()},
		edit: func(ctx context.Context, tx *sql.Tx, node *groupNode) (policyEdit, error) {
			named := false
			if req.GetAgentVersion() == nil {
				setting.agent = node.own.agent
			} else {
				named = setting.agent.mode() == am.AgentVersionMode_AGENT_VERSION_MODE_VERSION
				if err := checkNewTarget(ctx, tx, node.own.agent, setting.agent, req.GetDryRun(), req.GetConfirmDowngrade()); err != nil {
					return policyEdit{}, err
				}
			}
			if req.GetScanSchedule() == nil {
				setting.scan = node.own.scan
			}
			for i, in := range requested {
				if in == nil {
					setting.lists[i] = node.own.lists[i]
				}
			}
			return policyEdit{setting: setting, origin: contract.PolicyOriginSave, namesVersion: named}, nil
		},
	})
	if err != nil {
		return nil, err
	}
	return &am.SaveGroupPolicyResponse{Version: version, Impact: impact}, nil
}

// RestorePolicyVersion quay về nội dung của một phiên bản cũ, gồm cả trạng thái khoá, bằng cách tạo phiên
// bản mới. Phiên bản do Agent Management bản cũ lưu không nói gì về hai danh sách và phiên bản đích, nên quay về nó
// giữ nguyên các mục đó (LLD 9.4 mục 4.4). Phiên bản đích cũng giữ nguyên khi bên gọi không đặt
// includes_agent_version: Console bản cũ không cho người dùng thấy đích sẽ đổi (06.21 mục 6.3). Cờ xác nhận hạ của phiên bản
// cũ không được mang theo: muốn Máy hạ thì chính yêu cầu này phải có confirm_downgrade (06.21 Đ7). Cùng xem trước, xác nhận
// và mã lỗi với SaveGroupPolicy; thêm NOT_FOUND khi phiên bản không có hoặc đã xoá theo hạn.
func (s *policyService) RestorePolicyVersion(ctx context.Context, req *am.RestorePolicyVersionRequest) (*am.RestorePolicyVersionResponse, error) {
	var invalid error
	if req.GetVersion() < 1 {
		invalid = adminInvalid()
	}
	version, impact, err := s.changePolicy(ctx, req.GetActor(), policyChange{
		action: auditPolicyRestore, group: req.GetGroupId(), expected: req.GetExpectedVersion(),
		dryRun: req.GetDryRun(), confirmed: req.GetConfirmedLosses(), invalid: invalid,
		downgrade: downgradeConfirm{asked: req.GetConfirmDowngrade(), machines: req.GetConfirmDowngradeMachines()},
		edit: func(ctx context.Context, tx *sql.Tx, node *groupNode) (policyEdit, error) {
			setting := node.own
			var err error
			if setting.scan, err = versionSetting(ctx, tx, node.id, req.GetVersion()); errors.Is(err, sql.ErrNoRows) {
				return policyEdit{}, adminNotFound()
			} else if err != nil {
				return policyEdit{}, err
			}
			lists, known, err := versionLists(ctx, tx, node.id, req.GetVersion())
			if err != nil {
				return policyEdit{}, err
			}
			if known {
				setting.lists = lists
			}
			named := false
			if req.GetIncludesAgentVersion() {
				// Cờ xác nhận hạ của phiên bản cũ không được dùng lại (06.21 mục 6.3).
				agent, _, known, err := versionAgentSetting(ctx, tx, node.id, req.GetVersion())
				if err != nil {
					return policyEdit{}, err
				}
				if known {
					named = agent.mode() == am.AgentVersionMode_AGENT_VERSION_MODE_VERSION
					if err := checkNewTarget(ctx, tx, node.own.agent, agent, req.GetDryRun(), req.GetConfirmDowngrade()); err != nil {
						return policyEdit{}, err
					}
					setting.agent = agent
				}
			}
			return policyEdit{setting: setting, origin: contract.PolicyOriginRestore, restoredFrom: req.GetVersion(), namesVersion: named}, nil
		},
	})
	if err != nil {
		return nil, err
	}
	return &am.RestorePolicyVersionResponse{Version: version, Impact: impact}, nil
}

// policyChange là một yêu cầu lưu hoặc quay về.
type policyChange struct {
	action    string           // auditPolicySave hoặc auditPolicyRestore.
	group     string           // Nhóm cần sửa, chưa kiểm dạng.
	expected  int32            // Phiên bản người dùng đang xem.
	dryRun    bool             // Chỉ tính ảnh hưởng.
	confirmed string           // losses_digest người dùng đã xác nhận.
	invalid   error            // Lỗi khuôn dạng của nội dung, trả sau phép kiểm quyền; nil khi hợp lệ.
	downgrade downgradeConfirm // Xác nhận hạ đi cùng yêu cầu.
	// edit trả nội dung mới của nhóm, gọi sau khi đã giữ khoá cây và phiên bản đã khớp.
	edit func(ctx context.Context, tx *sql.Tx, node *groupNode) (policyEdit, error)
}

// changePolicy là đường chung của lưu và quay về: kiểm phiên bản, tính ảnh hưởng, ghi phiên bản mới,
// policy đích của mọi nhóm bị ảnh hưởng và kiểm toán trong một giao dịch, rồi báo Agent sau commit. Nội
// dung không đổi thì thành công mà không ghi gì, trừ khi yêu cầu xác nhận hạ: khi đó ghi phiên bản mới và dấu xác nhận.
//
// Trả phiên bản hiện hành sau thao tác và ảnh hưởng của nó. Lỗi:
//   - PERMISSION_DENIED FORBIDDEN: không phải Administrator có phạm vi toàn bộ;
//   - INVALID_ARGUMENT: ID hay nội dung sai khuôn;
//   - NOT_FOUND: nhóm không có hoặc đã xoá;
//   - FAILED_PRECONDITION POLICY_VERSION_CONFLICT: có người vừa lưu;
//   - FAILED_PRECONDITION POLICY_SECTION_LOCKED: đặt giá trị hay khoá ở mục mà nhóm phía trên đang khoá;
//   - FAILED_PRECONDITION POLICY_TOO_MANY_ENTRIES, POLICY_TOO_LARGE: thay đổi làm vượt trần, như overLimit; xem
//     trước cũng bị từ chối;
//   - FAILED_PRECONDITION POLICY_IMPACT_CHANGED: có nhóm mất giá trị mà danh sách chưa được xác nhận;
//   - FAILED_PRECONDITION AGENT_VERSION_UNAVAILABLE, AGENT_VERSION_HALTED: phiên bản vừa chọn không dùng được;
//   - INVALID_ARGUMENT CONFIRM_DOWNGRADE_NOT_ALLOWED: xác nhận hạ mà yêu cầu không chọn một số phiên bản;
//   - FAILED_PRECONDITION DOWNGRADE_COUNT_CHANGED: các nhóm nhận đích đã có thêm Máy so với lúc xem;
//   - UNAVAILABLE: kho hoặc kiểm toán không ghi được, không gì đổi.
func (s *policyService) changePolicy(ctx context.Context, actor *am.AdminActor, change policyChange) (int32, *am.PolicyImpact, error) {
	editor, err := s.authorizeEdit(ctx, actor, change.action, change.group, change.dryRun)
	if err != nil {
		return 0, nil, err
	}
	if change.invalid != nil {
		return 0, nil, change.invalid
	}
	impact := &am.PolicyImpact{}
	var version int32
	var changed []uuid.UUID // Các nhóm có policy đích đổi, để báo Agent sau commit.
	err = editGroupTree(ctx, s.db, s.gate, editor.dryRun, func(tx *sql.Tx, tree groupTree) error {
		node := tree[editor.group]
		if node == nil {
			return adminNotFound()
		}
		version = node.version
		if version != change.expected {
			return groupRefused(contract.PolicyVersionConflict, "Có người vừa lưu policy của nhóm này.")
		}
		edit, err := change.edit(ctx, tx, node)
		if err != nil {
			return err
		}
		before := node.own
		if change.downgrade.asked {
			if !edit.namesVersion {
				return downgradeNotAllowed()
			}
			// Nhóm dưới ổ khoá không có đích riêng nào có hiệu lực, nên lần xác nhận sẽ không tới Máy nào mà vẫn báo thành công.
			if tree.lockedAbove(node.id, contract.PolicySectionAgentVersion) != nil {
				return groupRefused(contract.PolicySectionLocked, "Nhóm phía trên đang khoá mục này.")
			}
		}
		for _, section := range groupSections {
			// Chỉ xét mục đang đổi: danh sách bản cũ để lại dưới khoá không được chặn việc sửa mục khác của nhóm.
			if edit.setting.isSetAt(section) && !edit.setting.equalAt(before, section) && tree.lockedAbove(node.id, section) != nil {
				return groupRefused(contract.PolicySectionLocked, "Nhóm phía trên đang khoá mục này.")
			}
		}
		// Bản xem trước của một số phiên bản vẫn đếm dù thiết đặt không đổi: hộp "Hạ các Máy này" phải nói bao nhiêu Máy trước
		// khi người dùng đánh dấu (06.21 mục 15).
		preview := editor.dryRun && edit.namesVersion
		if edit.setting.equal(before) && !change.downgrade.asked && !preview {
			return nil
		}
		edit.group, node.own, edit.confirmsDowngrade = node.id, edit.setting, change.downgrade.asked
		plan, err := tree.plan()
		if err != nil {
			return err
		}
		if impact, err = plan.impact(ctx, tx); err != nil {
			return err
		}
		if edit.setting.agent != before.agent || change.downgrade.asked || preview {
			// Số Máy sẽ nâng cấp chỉ có khi lần lưu đụng phiên bản đích (06.21 mục 6.2).
			if impact.Upgrade, err = plan.upgradeImpact(ctx, tx, node.id, change.downgrade.asked); err != nil {
				return err
			}
		}
		if editor.dryRun {
			return nil
		}
		if err := plan.confirmed(change.confirmed); err != nil {
			return err
		}
		var receiving []uuid.UUID // Các nhóm nhận dấu xác nhận hạ.
		if change.downgrade.asked {
			receiving = plan.receivingGroups(node.id)
			if err := holdReceivingGroups(ctx, tx, receiving, change.downgrade.machines); err != nil {
				return err
			}
		}
		if err := plan.write(ctx, tx, []policyEdit{edit}, contract.PolicyOriginParentLock, editor.by, s.jitter); err != nil {
			return err
		}
		if change.downgrade.asked {
			if err := stampDowngrade(ctx, tx, receiving); err != nil {
				return err
			}
		}
		version = node.version
		details := treeAuditDetails{
			VersionBefore: &change.expected, VersionAfter: &version, RestoredFrom: edit.restoredFrom,
			Before: before.scan.audited(), After: edit.setting.scan.audited(), Lists: auditListChanges(before, edit.setting),
			Groups: &impact.Groups, Machines: &impact.Machines,
		}
		if up := impact.Upgrade; up != nil {
			details.AgentVersionBefore, details.AgentVersionAfter = before.agent.audited(), edit.setting.agent.audited()
			details.UpgradeMachines, details.DowngradeMachines = &up.Upgrade, &up.Downgrade
			details.ConfirmDowngrade = change.downgrade.asked
		}
		if err := writeTreeAudit(ctx, tx, s.audit, editor.event, details); err != nil {
			return err
		}
		// Dấu xác nhận đổi nội dung gửi xuống Agent mà không đổi đích, nên nhóm chỉ xác nhận cũng phải được báo.
		changed = append(slices.Clone(plan.changed), receiving...)
		slices.SortFunc(changed, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
		changed = slices.Compact(changed)
		return s.auditLosses(ctx, tx, editor.event, plan.losses)
	})
	if err != nil {
		return 0, nil, s.editFailed(ctx, editor, err)
	}
	s.notices.groupsChanged(changed)
	return version, impact, nil
}

// settingFromProto kiểm và đổi phần cài đặt trong yêu cầu; in nil ra giá trị rỗng. Ngày được xếp tăng dần
// để cùng một lịch luôn ra cùng nội dung. Trả INVALID_REQUEST khi kiểu lạ, ngày thiếu, lặp hay ngoài 1–7,
// giờ ngoài một ngày, hoặc "không quét" mà vẫn kèm ngày giờ: người gọi đang hiểu sai, và bỏ qua thì họ
// tưởng lịch đã được đặt.
func settingFromProto(in *am.ScanScheduleSetting) (scanSetting, error) {
	out := scanSetting{locked: in.GetLocked()}
	value := in.GetValue()
	if value == nil {
		return out, nil
	}
	switch out.mode = value.GetMode(); out.mode {
	case contract.ScanModeOff:
		if len(value.GetIsoDays()) != 0 || value.GetMinuteOfDay() != 0 {
			return scanSetting{}, adminInvalid()
		}
		return out, nil
	case contract.ScanModeQuick, contract.ScanModeFull:
	default:
		return scanSetting{}, adminInvalid()
	}
	for _, day := range value.GetIsoDays() {
		if day < 1 || day > 7 || slices.Contains(out.days, int16(day)) { // #nosec G115 -- Hai vế trước đã giữ 1–7.
			return scanSetting{}, adminInvalid()
		}
		out.days = append(out.days, int16(day)) // #nosec G115 -- Như trên.
	}
	if len(out.days) == 0 || value.GetMinuteOfDay() >= 24*60 {
		return scanSetting{}, adminInvalid()
	}
	slices.Sort(out.days)
	out.minute = int16(value.GetMinuteOfDay()) // #nosec G115 -- Vừa kiểm dưới 1440.
	return out, nil
}
