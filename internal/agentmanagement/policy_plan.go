package agentmanagement

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"fmt"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// policyEdit là phiên bản policy mới của một nhóm, chưa ghi.
type policyEdit struct {
	group        uuid.UUID
	setting      scanSetting // Nội dung mới.
	origin       string      // contract.PolicyOrigin*.
	restoredFrom int32       // Phiên bản được quay về; 0 khi origin không phải restore.
}

// policyLoss là một nhóm bên dưới sẽ mất giá trị riêng hoặc khoá riêng.
type policyLoss struct {
	group uuid.UUID
	name  string
	lost  scanSetting // Giá trị trước khi mất, để hiện và ghi kiểm toán.
	cause uuid.UUID   // Nhóm đang khoá.
}

// policyPlan là hậu quả đã tính của một thay đổi cây hoặc policy, chưa ghi gì.
type policyPlan struct {
	tree    groupTree                  // Cây sau thay đổi, gồm cả phần các nhóm bị mất.
	losses  []policyLoss               // Theo thứ tự ID.
	digest  string                     // Dấu vân tay của losses; rỗng khi losses rỗng.
	targets map[uuid.UUID]policyTarget // Policy đích mới của mọi nhóm.
	changed []uuid.UUID                // Các nhóm có nội dung policy đích đổi, theo thứ tự ID.
}

// plan tính hậu quả sau khi bên gọi đã sửa cây trong bộ nhớ: nhóm nào mất giá trị vì nằm dưới nhóm khoá,
// và policy đích nào đổi. Sửa luôn phần của các nhóm bị mất trên chính cây t.
func (t groupTree) plan() (policyPlan, error) {
	out := policyPlan{tree: t, targets: make(map[uuid.UUID]policyTarget, len(t))}
	ids := t.sortedIDs()
	for _, id := range ids {
		if node := t[id]; node.own.isSet() {
			if above := t.lockedAbove(id); above != nil {
				out.losses = append(out.losses, policyLoss{group: id, name: node.name, lost: node.own, cause: above.id})
			}
		}
	}
	// Tính xong cả danh sách rồi mới xoá: xoá dần thì khoá của một nhóm vừa mất không còn che nhóm dưới
	// nó. Nhóm dưới vẫn bị nhóm khoá phía trên che, nên kết quả không đổi; làm vậy để cause luôn là nhóm
	// trên cùng.
	for _, loss := range out.losses {
		t[loss.group].own = scanSetting{}
	}
	out.digest = lossesDigest(out.losses)
	for _, id := range ids {
		target, err := t.effective(id)
		if err != nil {
			return policyPlan{}, err
		}
		out.targets[id] = target
		if t[id].stale(target) {
			out.changed = append(out.changed, id)
		}
	}
	return out, nil
}

// lossesDigest là dấu vân tay của danh sách mất giá trị, để lúc lưu biết danh sách có đúng là bản người
// dùng đã xác nhận không. Gồm cả giá trị sẽ mất: nhóm vừa đổi lịch sau khi xem trước cũng phải hỏi lại.
func lossesDigest(losses []policyLoss) string {
	if len(losses) == 0 {
		return ""
	}
	sum := sha256.New()
	for _, loss := range losses {
		_, _ = fmt.Fprintf(sum, "%s %q %v %d %t\n", loss.group, loss.lost.mode, loss.lost.days, loss.lost.minute, loss.lost.locked)
	}
	return hex.EncodeToString(sum.Sum(nil))
}

// confirmed kiểm người dùng đã xác nhận đúng danh sách nhóm mất giá trị của lần này. digest là
// losses_digest họ nhận lúc xem trước, rỗng khi chưa xem. Trả POLICY_IMPACT_CHANGED khi có nhóm sẽ mất mà
// danh sách khác bản đã xác nhận. Số Máy đổi giữa hai lần thì không từ chối: Máy có thể đăng ký bất cứ
// lúc nào.
func (p policyPlan) confirmed(digest string) error {
	if p.digest != "" && p.digest != digest {
		return groupRefused(contract.PolicyImpactChanged, "Danh sách nhóm mất giá trị riêng khác với bản đã xác nhận.")
	}
	return nil
}

// impact đếm Máy bị ảnh hưởng và trả phần hiện cho người dùng. Máy chưa mở phiên nào thì chưa biết có hỗ
// trợ không, nên không tính là chưa hỗ trợ (LLD 9.3 mục 21).
func (p policyPlan) impact(ctx context.Context, db treeReader) (*am.PolicyImpact, error) {
	out := &am.PolicyImpact{
		Groups:       uint32(len(p.changed)), // #nosec G115 -- Tối đa MaxLiveGroups.
		LossesDigest: p.digest,
	}
	for _, loss := range p.losses {
		out.Losses = append(out.Losses, &am.PolicyLoss{
			GroupId: loss.group.String(), Name: loss.name, ScanSchedule: settingProto(loss.lost),
		})
	}
	if len(p.changed) == 0 {
		return out, nil
	}
	if err := db.QueryRowContext(ctx, `
		SELECT count(*), count(*) FILTER (WHERE s.session_id IS NOT NULL AND NOT COALESCE(p.supported, false))
		FROM agent a
		LEFT JOIN agent_policy p ON p.agent_id = a.agent_id AND p.section = $2
		LEFT JOIN agent_session s ON s.agent_id = a.agent_id AND s.is_current
		WHERE a.group_id = ANY($1::uuid[]) AND a.lifecycle IN ('active', 'lost')`,
		uuidStrings(p.changed), contract.PolicySectionScanSchedule).Scan(&out.Machines, &out.UnsupportedMachines); err != nil {
		return nil, fmt.Errorf("đếm Máy bị ảnh hưởng: %w", err)
	}
	return out, nil
}

// policyAuthor là người gây ra thay đổi, ghi vào từng phiên bản.
type policyAuthor struct {
	id   uuid.UUID // Người dùng đã xác thực.
	name string    // Tên đăng nhập lúc đó.
}

// write ghi phiên bản mới của các nhóm trong edits, của các nhóm mất giá trị, rồi policy đích của cả cây.
//
// Tham số:
//   - tx:         giao dịch đang giữ khoá cây.
//   - edits:      phiên bản mới do chính thao tác này tạo; thường có một, rỗng khi chỉ dời nhóm.
//   - lossOrigin: contract.PolicyOriginParentLock hoặc PolicyOriginGroupMove, cho các nhóm mất giá trị.
//   - by:         người thao tác.
//
// Cập nhật version trên cây trong bộ nhớ. Trả lỗi database; bên gọi rollback.
func (p policyPlan) write(ctx context.Context, tx *sql.Tx, edits []policyEdit, lossOrigin string, by policyAuthor) error {
	for _, edit := range edits {
		if err := p.tree[edit.group].saveVersion(ctx, tx, edit, by); err != nil {
			return err
		}
	}
	if err := p.writeLosses(ctx, tx, lossOrigin, by); err != nil {
		return err
	}
	return p.writeTargets(ctx, tx)
}

// nextPolicyVersion là số phiên bản mới của nhóm g trong câu SQL dùng nó. Lớn hơn cả bản lớn nhất còn lưu
// lẫn bản nhóm đang trỏ tới: nhóm khôi phục sau khi lịch sử của nó đã xoá theo hạn còn số mà không còn dòng,
// và đếm lại từ đầu thì người đang xem bản cũ lưu đè được mà không ai báo.
const nextPolicyVersion = `1 + GREATEST(g.policy_version, (SELECT max(version) FROM agent_group_policy WHERE group_id = g.group_id))`

// writeLosses thêm một phiên bản rỗng cho mỗi nhóm trong p.losses và trỏ nhóm tới nó. Cả danh sách đi trong
// một câu: khoá một mục ở nhóm gốc có thể làm gần 1.000 nhóm mất giá trị, và ghi từng nhóm từng mất 3 giây
// khi máy nặng tải, trong khi yêu cầu của API Gateway chỉ có 5 giây. Không cập nhật version trên cây: sau bước này không ai đọc version của các
// nhóm bị mất nữa.
//
// Tham số như write. Trả lỗi database.
func (p policyPlan) writeLosses(ctx context.Context, tx *sql.Tx, origin string, by policyAuthor) error {
	if len(p.losses) == 0 {
		return nil
	}
	groups, causes := make([]uuid.UUID, len(p.losses)), make([]uuid.UUID, len(p.losses))
	for i, loss := range p.losses {
		groups[i], causes[i] = loss.group, loss.cause
	}
	if _, err := tx.ExecContext(ctx, `
		WITH saved AS (
		  INSERT INTO agent_group_policy (group_id, version, origin, cause_group_id, created_by, created_by_name)
		  SELECT g.group_id, `+nextPolicyVersion+`, $3, lost.cause, $4, $5
		  FROM unnest($1::uuid[], $2::uuid[]) AS lost(group_id, cause) JOIN agent_group g USING (group_id)
		  RETURNING group_id, version)
		UPDATE agent_group g SET policy_version = saved.version FROM saved WHERE g.group_id = saved.group_id`,
		uuidStrings(groups), uuidStrings(causes), origin, by.id, by.name); err != nil {
		return fmt.Errorf("ghi phiên bản của các nhóm mất giá trị: %w", err)
	}
	return nil
}

// saveVersion thêm một phiên bản cho nhóm n, trỏ nhóm tới nó và cập nhật n.version. Trả lỗi database.
func (n *groupNode) saveVersion(ctx context.Context, tx *sql.Tx, edit policyEdit, by policyAuthor) error {
	var mode, days, minute any // NULL khi kế thừa; ngày và giờ chỉ có ở lịch thật.
	if edit.setting.mode != "" {
		mode = edit.setting.mode
	}
	if edit.setting.mode == contract.ScanModeQuick || edit.setting.mode == contract.ScanModeFull {
		days, minute = edit.setting.days, edit.setting.minute
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO agent_group_policy (group_id, version, scan_mode, scan_days, scan_minute, scan_locked,
		                                origin, restored_from, created_by, created_by_name)
		SELECT g.group_id, `+nextPolicyVersion+`,
		       $2, $3::smallint[], $4, $5, $6, NULLIF($7::integer, 0), $8, $9
		FROM agent_group g WHERE g.group_id = $1
		RETURNING version`, edit.group, mode, days, minute, edit.setting.locked, edit.origin, edit.restoredFrom,
		by.id, by.name).Scan(&n.version); err != nil {
		return fmt.Errorf("ghi phiên bản policy: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE agent_group SET policy_version = $2 WHERE group_id = $1`, edit.group, n.version); err != nil {
		return fmt.Errorf("trỏ nhóm tới phiên bản mới: %w", err)
	}
	return nil
}

// writeTargets ghi policy đích khác với bản đang lưu, và thêm dòng còn thiếu, cả danh sách trong một câu như
// writeLosses. changed_at chỉ đổi khi nội dung đổi, nên khoá hay đổi nguồn không làm Máy bị tính chậm lại từ
// đầu. Trả lỗi database.
func (p policyPlan) writeTargets(ctx context.Context, tx *sql.Tx) error {
	var groups, sources, locks []uuid.UUID
	var contents [][]byte
	for _, id := range p.tree.sortedIDs() {
		node, target := p.tree[id], p.targets[id]
		if node.digest != nil && node.target.equal(target) {
			continue
		}
		groups, contents = append(groups, id), append(contents, target.content)
		sources, locks = append(sources, target.source), append(locks, target.locked)
	}
	if len(groups) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO agent_group_policy_target AS t (group_id, section, content, source_group_id, locked_by)
		SELECT group_id, $1, content, NULLIF(source, $6), NULLIF(locked, $6)
		FROM unnest($2::uuid[], $3::bytea[], $4::uuid[], $5::uuid[]) AS new(group_id, content, source, locked)
		ON CONFLICT (group_id, section) DO UPDATE
		SET content = EXCLUDED.content, source_group_id = EXCLUDED.source_group_id, locked_by = EXCLUDED.locked_by,
		    changed_at = CASE WHEN t.content = EXCLUDED.content THEN t.changed_at ELSE statement_timestamp() END`,
		contract.PolicySectionScanSchedule, uuidStrings(groups), contents, uuidStrings(sources), uuidStrings(locks),
		uuid.Nil); err != nil { // uuid.Nil là "không có" trong bộ nhớ, ghi thành NULL.
		return fmt.Errorf("ghi policy đích: %w", err)
	}
	return nil
}

// settingProto đổi phần cài đặt của một nhóm sang hợp đồng quản trị.
func settingProto(s scanSetting) *am.ScanScheduleSetting {
	return &am.ScanScheduleSetting{Value: scheduleProto(s), Locked: s.locked}
}

// scheduleProto đổi giá trị lịch sang hợp đồng quản trị; nil khi nhóm kế thừa.
func scheduleProto(s scanSetting) *am.ScanSchedule {
	if s.mode == "" {
		return nil
	}
	out := &am.ScanSchedule{Mode: s.mode, MinuteOfDay: uint32(s.minute)} // #nosec G115 -- 0–1439.
	for _, day := range s.days {
		out.IsoDays = append(out.IsoDays, uint32(day)) // #nosec G115 -- 1–7.
	}
	return out
}

// uuidStrings đổi ID sang chữ, dạng mảng mà driver gửi được cho tham số uuid[].
func uuidStrings(ids []uuid.UUID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}
