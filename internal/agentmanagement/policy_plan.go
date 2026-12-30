package agentmanagement

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// groupSections là các mục policy đặt theo nhóm, mục nào cũng kế thừa, ghi đè và khoá như nhau. Ngoại lệ tệp không có
// ở đây: nó thuộc từng bản cài.
var groupSections = append(append([]string{contract.PolicySectionScanSchedule}, listSections[:]...), contract.PolicySectionAgentVersion)

// groupSetting là phần policy của riêng một nhóm, gồm mọi mục trong groupSections. Giá trị rỗng là kế thừa tất cả.
type groupSetting struct {
	scan  scanSetting            // Lịch quét.
	lists [listCount]listSetting // Theo thứ tự listSections.
	agent agentVersionSetting    // Phiên bản Agent đích (06.21 mục 4.1).
}

// isSet báo nhóm có giá trị riêng hoặc khoá riêng ở ít nhất một mục.
func (s groupSetting) isSet() bool {
	return slices.ContainsFunc(groupSections, s.isSetAt)
}

// isSetAt như isSet, cho riêng mục section.
func (s groupSetting) isSetAt(section string) bool {
	if i := slices.Index(listSections[:], section); i >= 0 {
		return s.lists[i].isSet()
	}
	if section == contract.PolicySectionAgentVersion {
		return s.agent.isSet()
	}
	return s.scan.isSet()
}

// isLockedAt báo nhóm có khoá riêng ở mục section.
func (s groupSetting) isLockedAt(section string) bool {
	if i := slices.Index(listSections[:], section); i >= 0 {
		return s.lists[i].locked
	}
	if section == contract.PolicySectionAgentVersion {
		return s.agent.locked
	}
	return s.scan.locked
}

// equal so hai phần cài đặt theo nội dung.
func (s groupSetting) equal(o groupSetting) bool {
	return !slices.ContainsFunc(groupSections, func(section string) bool { return !s.equalAt(o, section) })
}

// equalAt như equal, cho riêng mục section.
func (s groupSetting) equalAt(o groupSetting, section string) bool {
	if i := slices.Index(listSections[:], section); i >= 0 {
		return s.lists[i].equal(o.lists[i])
	}
	if section == contract.PolicySectionAgentVersion {
		return s.agent == o.agent
	}
	return s.scan.equal(o.scan)
}

// take chuyển mục section từ s sang to, để lại giá trị rỗng ở s.
func (s *groupSetting) take(section string, to *groupSetting) {
	if i := slices.Index(listSections[:], section); i >= 0 {
		to.lists[i], s.lists[i] = s.lists[i], listSetting{}
		return
	}
	if section == contract.PolicySectionAgentVersion {
		to.agent, s.agent = s.agent, agentVersionSetting{}
		return
	}
	to.scan, s.scan = s.scan, scanSetting{}
}

// policyEdit là phiên bản policy mới của một nhóm, chưa ghi.
type policyEdit struct {
	group        uuid.UUID
	setting      groupSetting // Nội dung mới của mọi mục, kể cả mục không đổi.
	origin       string       // contract.PolicyOrigin*.
	restoredFrom int32        // Phiên bản được quay về; 0 khi origin không phải restore.
	cause        uuid.UUID    // Nhóm đang khoá; uuid.Nil khi không mất gì vì khoá.
	// Yêu cầu nêu một số phiên bản làm đích của nhóm, kể cả khi trùng thiết đặt đang có. Điều kiện để xác nhận hạ, và để bản
	// xem trước đếm Máy dù thiết đặt không đổi.
	namesVersion      bool
	confirmsDowngrade bool // Lần lưu này kèm xác nhận hạ; ghi vào cột downgrade_confirmed, chỉ để xem lại.
}

// policyLoss là một nhóm bên dưới sẽ mất giá trị riêng hoặc khoá riêng ở một hay nhiều mục.
type policyLoss struct {
	group uuid.UUID
	name  string       // Tên nhóm, để hiện cho người xác nhận.
	lost  groupSetting // Chỉ các mục bị mất, để hiện và ghi kiểm toán; mục còn giữ thì rỗng.
	cause uuid.UUID    // Nhóm đang khoá; các mục do nhiều nhóm khoá thì là nhóm gần gốc nhất.
}

// policyPlan là hậu quả đã tính của một thay đổi cây hoặc policy, chưa ghi gì.
type policyPlan struct {
	tree     groupTree                     // Cây sau thay đổi, đã bỏ phần các nhóm bị mất.
	losses   []policyLoss                  // Theo thứ tự ID.
	digest   string                        // Dấu vân tay của losses; rỗng khi losses rỗng.
	targets  map[uuid.UUID]policyTarget    // Policy đích mới của mọi nhóm ở mục lịch quét.
	versions map[uuid.UUID]versionDecision // Phiên bản Agent đích mới của mọi nhóm.
	lists    *listMerger                   // Policy đích mới của mọi nhóm ở hai danh sách.
	over     map[uuid.UUID]bool            // Các nhóm vượt trần từ trước: policy đích của hai danh sách giữ bản cũ.
	changed  []uuid.UUID                   // Các nhóm có nội dung gửi xuống Agent đổi, theo thứ tự ID.
	due      []dueSection                  // Từng mục đổi của các nhóm trong changed, trừ phiên bản đích.
}

// dueSection là một mục mà Agent của một nhóm phải nhận bản mới và được tính vào trạng thái áp dụng.
type dueSection struct {
	group   uuid.UUID
	section string // Lịch quét hoặc một phần tử của listSections. Phiên bản đích không tính trạng thái (06.21 mục 4.3).
}

// plan tính hậu quả sau khi bên gọi đã sửa cây trong bộ nhớ: nhóm nào mất giá trị vì vừa rơi vào dưới một nhóm khoá,
// và policy đích nào đổi. Sửa luôn phần của các nhóm bị mất trên chính cây t, chỉ ở đúng mục bị khoá.
//
// Nhóm đã nằm dưới khoá từ trước thao tác này thì không tính là mất. Ca đó chỉ có khi Agent Management bản cũ dời nhóm:
// danh sách của nhóm còn đó mà không có hiệu lực (LLD 9.4 mục 4.4).
//
// Trả POLICY_TOO_MANY_ENTRIES hoặc POLICY_TOO_LARGE như overLimit, và lỗi khi không tuần tự hoá được nội dung.
func (t groupTree) plan() (policyPlan, error) {
	before := t.loaded()
	out := policyPlan{tree: t, targets: make(map[uuid.UUID]policyTarget, len(t)), versions: make(map[uuid.UUID]versionDecision, len(t))}
	ids := t.sortedIDs()
	for _, id := range ids {
		node := t[id]
		loss := policyLoss{group: id, name: node.name}
		for _, section := range groupSections {
			above := t.lockedAbove(id, section)
			if above == nil || !node.own.isSetAt(section) || before.lockedAbove(id, section) != nil {
				continue
			}
			// Bỏ ngay được: above là nhóm khoá trên cùng nên không bao giờ mất khoá của nó, và mọi nhóm dưới id vẫn
			// thấy above.
			node.own.take(section, &loss.lost)
			if loss.cause == uuid.Nil || t.depth(above.id) < t.depth(loss.cause) {
				loss.cause = above.id
			}
		}
		if loss.cause != uuid.Nil {
			out.losses = append(out.losses, loss)
		}
	}
	out.digest = lossesDigest(out.losses)
	out.lists = newListMerger(t)
	var err error
	if out.over, err = overLimit(out.lists, newListMerger(before)); err != nil {
		return policyPlan{}, err
	}
	for _, id := range ids {
		node, had := t[id], len(out.due)
		target, err := t.effective(id)
		if err != nil {
			return policyPlan{}, err
		}
		out.targets[id] = target
		out.versions[id] = t.effectiveVersion(id)
		if node.stale(target) {
			out.due = append(out.due, dueSection{id, contract.PolicySectionScanSchedule})
		}
		if !out.over[id] {
			for i, target := range out.lists.at(id) {
				digest, _, err := target.list.fingerprint()
				if err != nil {
					return policyPlan{}, err
				}
				if !bytes.Equal(node.lists[i].digest, digest) {
					out.due = append(out.due, dueSection{id, listSections[i]})
				}
			}
		}
		// Đổi phiên bản đích cũng phải báo Agent ngay, dù mục đó không nằm trong due.
		if len(out.due) > had || out.versions[id].target != node.versionStored.target {
			out.changed = append(out.changed, id)
		}
	}
	return out, nil
}

// lossesDigest là dấu vân tay của danh sách mất giá trị, để lúc lưu biết danh sách có đúng là bản người
// dùng đã xác nhận không. Tính trên giá trị đầy đủ, kể cả từng mục và ghi chú mà phản hồi chỉ nêu số lượng: nhóm
// vừa đổi lịch hay danh sách sau khi xem trước cũng phải hỏi lại.
func lossesDigest(losses []policyLoss) string {
	if len(losses) == 0 {
		return ""
	}
	sum := sha256.New()
	for _, loss := range losses {
		scan := loss.lost.scan
		_, _ = fmt.Fprintf(sum, "%s %q %v %d %t", loss.group, scan.mode, scan.days, scan.minute, scan.locked)
		for _, list := range loss.lost.lists {
			_, _ = fmt.Fprintf(sum, " %q %t", list.entries, list.locked) // %q bọc nháy từng chuỗi nên hai danh sách khác nhau không ra cùng dòng.
		}
		_, _ = fmt.Fprintf(sum, " %q %t", loss.lost.agent.target, loss.lost.agent.locked)
		_, _ = fmt.Fprintln(sum)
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

// impact đếm Máy bị ảnh hưởng và trả phần hiện cho người dùng. Agent chưa hỗ trợ tính theo đúng các mục đang đổi của
// nhóm chứa nó. Hai loại Máy không tính là chưa hỗ trợ: chưa mở phiên nào nên chưa biết (LLD 9.3 mục 21), và chỉ thiếu
// một danh sách mà danh sách đó nay trống (Đ8 của LLD 9.4), vì không có gì để theo.
func (p policyPlan) impact(ctx context.Context, db treeReader) (*am.PolicyImpact, error) {
	out := &am.PolicyImpact{
		Groups:       uint32(len(p.changed)), // #nosec G115 -- Tối đa MaxLiveGroups.
		LossesDigest: p.digest,
	}
	for _, loss := range p.losses {
		item := &am.PolicyLoss{GroupId: loss.group.String(), Name: loss.name}
		if loss.lost.scan.isSet() {
			item.ScanSchedule = settingProto(loss.lost.scan)
		}
		if loss.lost.agent.isSet() {
			item.AgentVersion = loss.lost.agent.proto(false)
		}
		for i, list := range loss.lost.lists {
			if list.isSet() {
				// Chỉ số mục: 1.000 nhóm có thể mất hàng nghìn dòng, quá trần 4 MiB của gRPC.
				item.Lists = append(item.Lists, &am.PolicyListLoss{
					Section: listSections[i], Entries: uint32(len(list.entries)), Locked: list.locked, // #nosec G115 -- Tối đa MaxPolicyEntries.
				})
			}
		}
		out.Losses = append(out.Losses, item)
	}
	if len(p.changed) == 0 {
		return out, nil
	}
	var groups []uuid.UUID // Mỗi phần tử là một mục có nội dung thật mà Agent phải nhận, cùng vị trí với sections.
	var sections []string
	for _, due := range p.due {
		if i := slices.Index(listSections[:], due.section); i >= 0 && p.lists.at(due.group)[i].list.count == 0 {
			continue
		}
		groups, sections = append(groups, due.group), append(sections, due.section)
	}
	if err := db.QueryRowContext(ctx, `
		SELECT (SELECT count(*) FROM agent a WHERE a.group_id = ANY($1::uuid[]) AND a.lifecycle IN ('active', 'lost')),
		       (SELECT count(DISTINCT a.agent_id)
		        FROM unnest($2::uuid[], $3::text[]) AS due(group_id, section)
		        JOIN agent a ON a.group_id = due.group_id AND a.lifecycle IN ('active', 'lost')
		        JOIN agent_session s ON s.agent_id = a.agent_id AND s.is_current
		        LEFT JOIN agent_policy p ON p.agent_id = a.agent_id AND p.section = due.section
		        WHERE NOT COALESCE(p.supported, false))`,
		uuidStrings(p.changed), uuidStrings(groups), sections).Scan(&out.Machines, &out.UnsupportedMachines); err != nil {
		return nil, fmt.Errorf("đếm Máy bị ảnh hưởng: %w", err)
	}
	return out, nil
}

// policyAuthor là người gây ra thay đổi, ghi vào từng phiên bản.
type policyAuthor struct {
	id   uuid.UUID // Người dùng đã xác thực.
	name string    // Tên đăng nhập lúc đó.
}

// write ghi phiên bản mới của nhóm trong edits và của các nhóm mất giá trị, rồi policy đích của cả cây.
//
// Tham số:
//   - tx:         giao dịch đang giữ khoá cây.
//   - edits:      phiên bản mới do chính thao tác này tạo; thường có một, rỗng khi chỉ dời nhóm.
//   - lossOrigin: contract.PolicyOriginParentLock hoặc PolicyOriginGroupMove, cho các nhóm mất giá trị.
//   - by:         người thao tác.
//   - jitter:     khoảng chờ ngẫu nhiên đưa xuống Agent cùng phiên bản đích.
//
// Cập nhật version trên cây trong bộ nhớ. Trả lỗi database; bên gọi rollback.
func (p policyPlan) write(ctx context.Context, tx *sql.Tx, edits []policyEdit, lossOrigin string, by policyAuthor, jitter time.Duration) error {
	for _, loss := range p.losses {
		// own đã bỏ đúng các mục bị khoá; phiên bản mới chép nguyên các mục còn lại (LLD 9.4 mục 4.2).
		edits = append(edits, policyEdit{group: loss.group, setting: p.tree[loss.group].own, origin: lossOrigin, cause: loss.cause})
	}
	if err := p.tree.saveVersions(ctx, tx, edits, by); err != nil {
		return err
	}
	return p.writeTargets(ctx, tx, jitter)
}

// versionRow là một phiên bản trong tham số JSON của saveVersions. Tên trường là tên cột của câu SQL.
type versionRow struct {
	GroupID      uuid.UUID     `json:"group_id"`  // Nhóm nhận phiên bản mới.
	ScanMode     *string       `json:"scan_mode"` // null khi kế thừa.
	ScanDays     []int16       `json:"scan_days"` // null khi không có lịch thật, cùng scan_minute.
	ScanMinute   *int16        `json:"scan_minute"`
	ScanLocked   bool          `json:"scan_locked"`
	Origin       string        `json:"origin"`         // contract.PolicyOrigin*.
	RestoredFrom *int32        `json:"restored_from"`  // null khi không phải quay về.
	CauseGroupID *uuid.UUID    `json:"cause_group_id"` // null khi không mất gì vì khoá.
	Lists        []versionList `json:"lists"`          // Luôn đủ hai phần tử, kể cả khi trống.
	AgentTarget  *string       `json:"agent_target"`   // Phiên bản đích: null là kế thừa, "keep" hoặc ba số.
	AgentLocked  bool          `json:"agent_locked"`   // Khoá mục phiên bản đích.
	// Lần lưu này kèm xác nhận hạ. Chỉ để xem lại, không bao giờ được dùng lại (06.21 Đ7).
	AgentConfirmed bool `json:"agent_confirmed"`
}

// versionList là phần của một danh sách trong một phiên bản.
type versionList struct {
	Section string        `json:"section"` // Một phần tử của listSections.
	Entries []policyEntry `json:"entries"` // Khác nil: cột không nhận null.
	Locked  bool          `json:"locked"`
}

// saveVersions thêm một phiên bản cho mỗi nhóm trong edits rồi trỏ nhóm tới nó, cả policy_version, list_version lẫn
// agent_version_rev. Mọi phiên bản có đủ hai dòng danh sách và một dòng phiên bản đích, để về sau phân biệt được "trống"
// hay "kế thừa" với "bản cũ lưu, không biết" (LLD 9.4 mục 4.1, 06.21 mục 6.3).
//
// Cả danh sách đi trong một câu: khoá một mục ở nhóm gốc có thể làm gần 1.000 nhóm mất giá trị, và ghi từng nhóm từng
// mất 3 giây khi máy nặng tải, trong khi yêu cầu của API Gateway chỉ có 5 giây.
//
// Số phiên bản mới lớn hơn cả bản lớn nhất còn lưu lẫn bản nhóm đang trỏ tới: nhóm khôi phục sau khi lịch sử của nó đã
// xoá theo hạn còn số mà không còn dòng, và đếm lại từ đầu thì người đang xem bản cũ lưu đè được mà không ai báo.
//
// Cập nhật version của các nhóm có trên cây. Trả lỗi database.
func (t groupTree) saveVersions(ctx context.Context, tx *sql.Tx, edits []policyEdit, by policyAuthor) error {
	if len(edits) == 0 {
		return nil
	}
	rows := make([]versionRow, len(edits))
	for i, edit := range edits {
		scan := edit.setting.scan
		row := versionRow{GroupID: edit.group, ScanLocked: scan.locked, Origin: edit.origin}
		if scan.mode != "" {
			row.ScanMode = &scan.mode
		}
		if scan.mode == contract.ScanModeQuick || scan.mode == contract.ScanModeFull {
			row.ScanDays, row.ScanMinute = scan.days, &scan.minute
		}
		if edit.restoredFrom != 0 {
			row.RestoredFrom = &edit.restoredFrom
		}
		if edit.cause != uuid.Nil {
			row.CauseGroupID = &edit.cause
		}
		if target := edit.setting.agent.target; target != "" {
			row.AgentTarget = &target
		}
		row.AgentLocked = edit.setting.agent.locked
		row.AgentConfirmed = edit.confirmsDowngrade
		for j, list := range edit.setting.lists {
			row.Lists = append(row.Lists, versionList{Section: listSections[j], Entries: append([]policyEntry{}, list.entries...), Locked: list.locked})
		}
		rows[i] = row
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return fmt.Errorf("đóng gói phiên bản policy: %w", err)
	}
	saved, err := tx.QueryContext(ctx, `
		WITH new AS (
		  SELECT r.*, 1 + GREATEST(g.policy_version, (SELECT max(version) FROM agent_group_policy WHERE group_id = g.group_id)) AS version
		  FROM jsonb_to_recordset($1::jsonb) AS r(group_id uuid, scan_mode text, scan_days smallint[], scan_minute smallint, scan_locked boolean,
		                                          origin text, restored_from integer, cause_group_id uuid, lists jsonb,
		                                          agent_target text, agent_locked boolean, agent_confirmed boolean)
		  JOIN agent_group g USING (group_id)
		), policies AS (
		  INSERT INTO agent_group_policy (group_id, version, scan_mode, scan_days, scan_minute, scan_locked,
		                                  origin, restored_from, cause_group_id, created_by, created_by_name)
		  SELECT group_id, version, scan_mode, scan_days, scan_minute, scan_locked, origin, restored_from, cause_group_id, $2, $3 FROM new
		), lists AS (
		  INSERT INTO agent_group_policy_list (group_id, version, section, entries, locked)
		  SELECT new.group_id, new.version, l.section, l.entries, l.locked
		  FROM new CROSS JOIN LATERAL jsonb_to_recordset(new.lists) AS l(section text, entries jsonb, locked boolean)
		), agent_versions AS (
		  INSERT INTO agent_group_policy_agent_version (group_id, version, target, locked, downgrade_confirmed)
		  SELECT group_id, version, agent_target, agent_locked, agent_confirmed FROM new
		)
		UPDATE agent_group g SET policy_version = new.version, list_version = new.version, agent_version_rev = new.version
		FROM new WHERE g.group_id = new.group_id
		RETURNING g.group_id, g.policy_version`, string(raw), by.id, by.name)
	if err != nil {
		return fmt.Errorf("ghi phiên bản policy: %w", err)
	}
	defer func() { _ = saved.Close() }()
	for saved.Next() {
		var id uuid.UUID
		var version int32
		if err := saved.Scan(&id, &version); err != nil {
			return fmt.Errorf("đọc số phiên bản vừa ghi: %w", err)
		}
		if node := t[id]; node != nil {
			node.version = version
		}
	}
	if err := saved.Err(); err != nil {
		return fmt.Errorf("ghi phiên bản policy: %w", err)
	}
	return nil
}

// writeTargets ghi policy đích của mọi mục khác với bản đang lưu, và thêm dòng còn thiếu. Cây đang đúng thì không ghi
// gì. jitter là khoảng chờ ngẫu nhiên đang cấu hình: đổi nó thì lượt ghi kế tiếp ghi lại nội dung phiên bản đích của
// mọi nhóm có đích. Trả lỗi database.
func (p policyPlan) writeTargets(ctx context.Context, tx *sql.Tx, jitter time.Duration) error {
	if err := p.writeSchedules(ctx, tx); err != nil {
		return err
	}
	if err := p.writeVersions(ctx, tx, jitter); err != nil {
		return err
	}
	return p.writeLists(ctx, tx)
}

// writeSchedules là phần lịch quét của writeTargets, cả danh sách trong một câu như saveVersions. changed_at chỉ đổi
// khi nội dung đổi, nên khoá hay đổi nguồn không làm Máy bị tính chậm lại từ đầu. Trả lỗi database.
func (p policyPlan) writeSchedules(ctx context.Context, tx *sql.Tx) error {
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
