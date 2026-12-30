package agentmanagement

// Phiên bản Agent đích của nhóm (06.21 mục 4 và 6). Administrator đặt cho một nhóm một trong ba thứ: kế thừa nhóm
// cha, giữ nguyên bản đang chạy, hoặc một phiên bản có trong kho gói. Nhóm con kế thừa, ghi đè và bị khoá đúng như
// lịch quét, nên thiết đặt này đi chung đường sửa cây với các mục policy khác (policy_plan.go).
//
// Đích có hiệu lực của từng nhóm được tính sẵn vào agent_group_version_target trong cùng giao dịch. Nội dung gửi
// xuống một Agent ghép trong SQL từ các mảnh Protobuf mã hoá sẵn ở đó (agentVersionJoin): câu so chuỗi băm và câu gửi
// vì vậy không thể lệch nhau.

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// versionKeep là "Giữ nguyên bản đang chạy" ở cột target của agent_group_policy_agent_version.
const versionKeep = "keep"

// versionPattern là khuôn ba số của một phiên bản, viết thành hằng chữ của SQL và trùng CHECK của các bảng. Agent tự
// khai agent_version, nên mọi phép so số trong SQL phải qua khuôn này trước: ép một chữ lạ sang số làm cả câu lỗi.
const versionPattern = `'^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'`

// agentVersionSetting là thiết đặt phiên bản đích của riêng một nhóm. Giá trị rỗng là kế thừa và không khoá.
type agentVersionSetting struct {
	target string // Rỗng: kế thừa. versionKeep: giữ nguyên bản đang chạy. Còn lại là phiên bản ba số.
	locked bool   // Nhóm bên dưới không đặt riêng được.
}

// isSet báo nhóm có giá trị riêng hoặc khoá riêng, tức có gì đó để mất khi nhóm phía trên khoá.
func (s agentVersionSetting) isSet() bool { return s.target != "" || s.locked }

// mode trả lựa chọn của thiết đặt trong hợp đồng quản trị.
func (s agentVersionSetting) mode() am.AgentVersionMode {
	switch s.target {
	case "":
		return am.AgentVersionMode_AGENT_VERSION_MODE_INHERIT
	case versionKeep:
		return am.AgentVersionMode_AGENT_VERSION_MODE_KEEP
	default:
		return am.AgentVersionMode_AGENT_VERSION_MODE_VERSION
	}
}

// proto đổi thiết đặt sang hợp đồng quản trị. confirmed là cờ đã lưu cùng một phiên bản policy cũ, chỉ để xem lại;
// thiết đặt hiện hành truyền false.
func (s agentVersionSetting) proto(confirmed bool) *am.AgentVersionSetting {
	out := &am.AgentVersionSetting{
		Mode:               s.mode(),  // Kế thừa, giữ nguyên hay một phiên bản.
		Locked:             s.locked,  // Ổ khoá, như lịch quét.
		DowngradeConfirmed: confirmed, // Lần lưu đó có kèm xác nhận hạ.
	}
	if out.Mode == am.AgentVersionMode_AGENT_VERSION_MODE_VERSION {
		out.Version = s.target
	}
	return out
}

// agentVersionFromProto kiểm và đổi phần phiên bản đích trong yêu cầu lưu. Trả INVALID_REQUEST khi lựa chọn lạ, phiên
// bản không phải ba số viết đúng một cách, hoặc kế thừa hay giữ nguyên mà vẫn kèm phiên bản: người gọi đang hiểu sai,
// và bỏ qua thì họ tưởng đích đã được đặt.
func agentVersionFromProto(in *am.AgentVersionSetting) (agentVersionSetting, error) {
	out := agentVersionSetting{locked: in.GetLocked()}
	switch in.GetMode() {
	case am.AgentVersionMode_AGENT_VERSION_MODE_INHERIT:
	case am.AgentVersionMode_AGENT_VERSION_MODE_KEEP:
		out.target = versionKeep
	case am.AgentVersionMode_AGENT_VERSION_MODE_VERSION:
		if _, err := packagecontract.ParseVersion(in.GetVersion()); err != nil {
			return agentVersionSetting{}, adminInvalid()
		}
		out.target = in.GetVersion()
		return out, nil
	default:
		return agentVersionSetting{}, adminInvalid()
	}
	if in.GetVersion() != "" {
		return agentVersionSetting{}, adminInvalid()
	}
	return out, nil
}

// versionDecision là đích có hiệu lực ở một nhóm, đã tính dọc đường từ nhóm gốc xuống.
type versionDecision struct {
	target string    // Phiên bản phải chạy; rỗng là không có đích (chưa ai đặt, hoặc đã chọn giữ nguyên).
	source uuid.UUID // Nhóm đã đặt; uuid.Nil khi chưa nhóm nào đặt.
	locked uuid.UUID // Nhóm đang khoá mục này, có thể là chính nó; uuid.Nil khi không khoá.
}

// storedVersionTarget là dòng agent_group_version_target của một nhóm như đang lưu.
type storedVersionTarget struct {
	versionDecision
	exists      bool         // false: nhóm chưa có dòng, do Agent Management bản cũ tạo.
	decidedAt   sql.NullTime // Lúc có đích này hoặc bỏ đích; NULL khi chưa từng có quyết định.
	content     []byte       // Mảnh target_content đang lưu; đổi khi khoảng chờ ngẫu nhiên đổi.
	confirmedAt sql.NullTime // Lần xác nhận hạ về đúng đích này (upgrade_downgrade.go).
}

// versionTargetColumns là các cột của dòng đích mà versionTargetRow đọc; câu dùng nó phải đặt tên
// agent_group_version_target là vt.
const versionTargetColumns = `vt.group_id IS NOT NULL, COALESCE(vt.target, ''), vt.decided_at, vt.target_content,
	vt.source_group_id, vt.locked_by, vt.downgrade_confirmed_at`

// versionTargetRow nhận một dòng versionTargetColumns; dùng được với phép nối trái nên cột nào cũng có thể NULL.
type versionTargetRow struct {
	out            storedVersionTarget // Phần quét thẳng được.
	source, locked uuid.NullUUID       // NULL thành uuid.Nil.
}

// fields trả đích quét, đúng thứ tự versionTargetColumns.
func (r *versionTargetRow) fields() []any {
	return []any{&r.out.exists, &r.out.target, &r.out.decidedAt, &r.out.content, &r.source, &r.locked, &r.out.confirmedAt}
}

// stored trả dòng vừa quét.
func (r *versionTargetRow) stored() storedVersionTarget {
	out := r.out
	out.source, out.locked = r.source.UUID, r.locked.UUID
	return out
}

// effectiveVersion tính đích của id: giá trị gần nhất thắng, "giữ nguyên" chặn đích của nhóm cha, và các nhóm dưới
// một nhóm đang khoá không đóng góp gì (06.21 mục 4.1). Không đọc dòng đích đang lưu.
func (t groupTree) effectiveVersion(id uuid.UUID) versionDecision {
	var out versionDecision
	for _, node := range t.path(id) {
		if set := node.own.agent.target; set != "" {
			out.target, out.source = set, node.id
			if set == versionKeep {
				out.target = ""
			}
		}
		if node.own.agent.locked {
			out.locked = node.id
			break
		}
	}
	return out
}

// targetFragment mã hoá mảnh AgentVersionV1 gồm phiên bản và khoảng chờ ngẫu nhiên. Rỗng khi không có đích, đúng như
// CHECK của bảng. jitter là EDR_AGENT_MANAGEMENT_UPGRADE_JITTER, đã kiểm nằm trong 0–24 giờ.
func targetFragment(version string, jitter time.Duration) ([]byte, error) {
	if version == "" {
		return []byte{}, nil // Khác nil: cột không nhận NULL.
	}
	return marshalFragment(&uplink.AgentVersionV1{
		Version:       version,                      // Phiên bản Agent phải chạy.
		JitterSeconds: uint32(jitter / time.Second), // #nosec G115 -- Tối đa 24 giờ.
	})
}

// decidedFragment mã hoá mảnh AgentVersionV1 gồm lúc quyết định. Rỗng khi nhóm chưa từng có quyết định nào.
func decidedFragment(at sql.NullTime) ([]byte, error) {
	if !at.Valid {
		return []byte{}, nil
	}
	return marshalFragment(&uplink.AgentVersionV1{DecidedAtUnixMs: at.Time.UnixMilli()})
}

// marshalFragment mã hoá một mảnh. Các mảnh nối lại đọc ra như một message mã hoá một lần, vì Protobuf cho phép nối
// các trường khác số của cùng một message (06.21 mục 4.2).
func marshalFragment(part *uplink.AgentVersionV1) ([]byte, error) {
	out, err := proto.MarshalOptions{Deterministic: true}.Marshal(part)
	if err != nil {
		return nil, fmt.Errorf("mã hoá nội dung phiên bản đích: %w", err)
	}
	return out, nil
}

// writeVersions ghi dòng đích của mọi nhóm có đích, nguồn, nhóm khoá hoặc khoảng chờ khác bản đang lưu, và thêm dòng
// còn thiếu, cả danh sách trong một câu như writeSchedules. Cây đang đúng thì không ghi gì.
//
// decided_at chỉ đổi khi đích đổi: GREATEST(giờ PostgreSQL, giá trị cũ + 1 ms), để đồng hồ vừa lùi cũng không làm
// quyết định mới trông cũ hơn quyết định trước (06.21 mục 4.1). Đổi đích thì dấu xác nhận hạ của đích cũ bị xoá.
//
// Trả lỗi database hoặc lỗi mã hoá.
func (p policyPlan) writeVersions(ctx context.Context, tx *sql.Tx, jitter time.Duration) error {
	var (
		groups, sources, locks []uuid.UUID
		targets                []string
		decided                []*time.Time // nil ghi thành NULL.
		decidedParts, parts    [][]byte
		now                    time.Time // Đọc một lần, chỉ khi có đích đổi.
	)
	for _, id := range p.tree.sortedIDs() {
		old, next := p.tree[id].versionStored, p.versions[id]
		part, err := targetFragment(next.target, jitter)
		if err != nil {
			return err
		}
		if old.exists && old.versionDecision == next && bytes.Equal(old.content, part) {
			continue
		}
		at := old.decidedAt
		if next.target != old.target {
			if now.IsZero() {
				if err := tx.QueryRowContext(ctx, `SELECT statement_timestamp()`).Scan(&now); err != nil {
					return fmt.Errorf("đọc giờ quyết định đích: %w", err)
				}
			}
			// Cắt tới mili giây vì Agent so theo mili giây: hai quyết định phải khác nhau ở đúng độ mịn đó.
			decidedAt := now.Truncate(time.Millisecond)
			if floor := old.decidedAt.Time.Truncate(time.Millisecond).Add(time.Millisecond); old.decidedAt.Valid && decidedAt.Before(floor) {
				decidedAt = floor
			}
			at = sql.NullTime{Time: decidedAt, Valid: true}
		}
		decidedPart, err := decidedFragment(at)
		if err != nil {
			return err
		}
		var stamp *time.Time
		if at.Valid {
			stamp = &at.Time
		}
		groups, targets, decided = append(groups, id), append(targets, next.target), append(decided, stamp)
		decidedParts, parts = append(decidedParts, decidedPart), append(parts, part)
		sources, locks = append(sources, next.source), append(locks, next.locked)
	}
	if len(groups) == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO agent_group_version_target AS t (group_id, target, decided_at, decided_content, target_content, source_group_id, locked_by)
		SELECT group_id, NULLIF(target, ''), decided_at, decided_content, target_content, NULLIF(source, $8), NULLIF(locked, $8)
		FROM unnest($1::uuid[], $2::text[], $3::timestamptz[], $4::bytea[], $5::bytea[], $6::uuid[], $7::uuid[])
		     AS new(group_id, target, decided_at, decided_content, target_content, source, locked)
		ON CONFLICT (group_id) DO UPDATE
		SET target = EXCLUDED.target, decided_at = EXCLUDED.decided_at, decided_content = EXCLUDED.decided_content,
		    target_content = EXCLUDED.target_content, source_group_id = EXCLUDED.source_group_id, locked_by = EXCLUDED.locked_by,
		    downgrade_confirmed_at = CASE WHEN t.target IS DISTINCT FROM EXCLUDED.target THEN NULL ELSE t.downgrade_confirmed_at END,
		    downgrade_content = CASE WHEN t.target IS DISTINCT FROM EXCLUDED.target THEN ''::bytea ELSE t.downgrade_content END`,
		uuidStrings(groups), targets, decided, decidedParts, parts, uuidStrings(sources), uuidStrings(locks),
		uuid.Nil); err != nil { // uuid.Nil là "không có" trong bộ nhớ, ghi thành NULL.
		return fmt.Errorf("ghi phiên bản đích của nhóm: %w", err)
	}
	return nil
}

// agentVersionJoin nối vào bản cài a (cần agent_id, group_id, enrolled_at, group_changed_at) đích của nhóm và nội dung
// mục phiên bản Agent của riêng nó. Đây là định nghĩa duy nhất của "Agent này phải lên bản nào" (06.21 mục 4.2): gửi
// policy và mọi phép đếm đều dựng câu từ nó. Cho ra:
//   - vt: dòng đích của nhóm;
//   - va.confirmed: dấu xác nhận hạ dùng được cho Agent này, tức có sau lần Agent vào nhóm và không ở tương lai;
//   - va.blocked: vì sao chưa gửi đích xuống, NULL là gửi bình thường;
//   - vw.content: AgentVersionV1 đã ghép; NULL khi nhóm thiếu dòng, rỗng khi chưa từng có quyết định.
//
// Khoá sau khi khôi phục database (mục 10.1) chặn khi còn một dòng agent_upgrade_lock chưa mở, hoặc một dấu khôi phục mà
// command restored của bản cũ để lại và bản này chưa kịp khoá. EXISTS không phụ thuộc bản cài nên PostgreSQL tính một lần cho
// cả câu.
const agentVersionJoin = `
	LEFT JOIN agent_group_version_target vt ON vt.group_id = a.group_id
	LEFT JOIN package_catalog vc ON vc.kind = 'agent' AND vc.version = vt.target -- Vắng khi gói không còn dùng được.
	LEFT JOIN agent_version_halt vh ON vh.version = vt.target AND vh.resumed_at IS NULL -- Có dòng khi đang ngừng.
	LEFT JOIN agent_upgrade vu ON vu.agent_id = a.agent_id AND vu.version = vt.target -- Tiến độ với đúng đích này.
	LEFT JOIN agent_upgrade_lock vl ON vl.released_at IS NULL -- Nhiều nhất một dòng (index agent_upgrade_lock_open).
	CROSS JOIN LATERAL (SELECT
		COALESCE(vt.downgrade_confirmed_at > COALESCE(a.group_changed_at, a.enrolled_at)
			AND vt.downgrade_confirmed_at <= statement_timestamp(), false) AS confirmed,
		CASE WHEN vt.target IS NULL THEN NULL
		     WHEN vc.version IS NULL THEN 'package_missing'
		     -- Lần thử lại bấm sau khi phiên bản bị ngừng vẫn được đi.
		     WHEN vh.halt_id IS NOT NULL AND COALESCE(vu.retry_at <= vh.halted_at, true) THEN 'halted'
		     -- Xét sau cùng, nên Máy đang bị khoá vẫn nói được gói thiếu hay phiên bản đang ngừng.
		     WHEN vl.lock_id IS NOT NULL OR EXISTS (SELECT 1 FROM agent_restore_mark rm WHERE NOT rm.upgrades_locked)
		     THEN 'restore_locked' END AS blocked
	) AS va
	CROSS JOIN LATERAL (SELECT CASE
		WHEN vt.group_id IS NULL THEN NULL -- Chưa biết đích: không gửi gì.
		WHEN vt.target IS NULL OR va.blocked IS NOT NULL THEN vt.decided_content -- Chỉ có lúc quyết định.
		ELSE vt.decided_content || vt.target_content || '\x1220'::bytea || vc.manifest_sha256 -- 0x12 0x20: trường 2, 32 byte.
			|| CASE WHEN va.confirmed THEN vt.downgrade_content ELSE ''::bytea END
			|| COALESCE(vu.retry_content, ''::bytea) END AS content
	) AS vw`

// upgradeFacts nối vào bản cài a ba thứ cần để so nó với một đích: phiên hiện hành (vs), báo cáo của Agent về mục
// phiên bản đích (vp), và vv.running là bản đang chạy dạng ba số (NULL khi Agent khai chữ lạ). sp.supported: Agent khai
// mục này và bản đang chạy so được; khai mục mà bản không phải ba số thì coi như chưa hỗ trợ (06.21 mục 4.3).
const upgradeFacts = `
	LEFT JOIN agent_session vs ON vs.agent_id = a.agent_id AND vs.is_current
	LEFT JOIN agent_policy vp ON vp.agent_id = a.agent_id AND vp.section = 'agent_version'
	CROSS JOIN LATERAL (SELECT CASE WHEN a.agent_version ~ ` + versionPattern + `
		THEN string_to_array(a.agent_version, '.')::int[] END AS running) AS vv
	CROSS JOIN LATERAL (SELECT COALESCE(vp.supported, false) AND vv.running IS NOT NULL AS supported) AS sp`

// upgradeStateJoin cho ra up.state, trạng thái nâng cấp của bản cài a theo đúng thứ tự xét của 06.21 mục 5.2; NULL khi
// nhóm không có đích. Phiên bản so theo từng số, nên 1.10.0 cao hơn 1.9.0.
const upgradeStateJoin = agentVersionJoin + upgradeFacts + `
	CROSS JOIN LATERAL (SELECT string_to_array(vt.target, '.')::int[] AS target) AS vg
	CROSS JOIN LATERAL (SELECT CASE
		WHEN vt.target IS NULL THEN NULL
		WHEN vv.running = vg.target THEN 'on_target'
		WHEN vs.agent_id IS NOT NULL AND NOT sp.supported THEN 'unsupported'
		WHEN vv.running > vg.target AND (NOT va.confirmed
			OR COALESCE(vu.state = 'held' AND vu.reported_at > vt.downgrade_confirmed_at, false)) THEN 'higher'
		WHEN vu.state IN ('failed', 'restarting', 'downloading') THEN vu.state
		ELSE 'waiting' END AS state) AS up`

// upgradeImpact đếm Máy hiện hành của các nhóm nhận đích từ nhóm saved sau thay đổi (06.21 mục 6.2): chính nó và các
// nhóm bên dưới không tự đặt riêng.
//
// Tham số:
//   - db:    ảnh chụp hoặc giao dịch đang sửa cây.
//   - saved: nhóm đang lưu; cây trong p đã sửa và đã bỏ phần các nhóm bị mất.
//
// confirmed là yêu cầu có kèm xác nhận hạ: khi đó lượng tải tính cả Máy sẽ hạ. Không có đích thì chỉ đếm tổng số Máy. Trả
// lỗi database.
func (p policyPlan) upgradeImpact(ctx context.Context, db treeReader, saved uuid.UUID, confirmed bool) (*am.UpgradeImpact, error) {
	var groups []uuid.UUID
	for _, id := range p.tree.sortedIDs() {
		source := p.versions[id].source
		// Nhóm nhận đích từ một nhóm nằm thấp hơn saved thì lần lưu này không đụng tới nó.
		if p.tree.contains(saved, id) && (source == saved || !p.tree.contains(saved, source)) {
			groups = append(groups, id)
		}
	}
	return p.countImpact(ctx, db, groups, confirmed)
}

// movedUpgradeImpact như upgradeImpact, cho việc dời một nhánh: đếm ở mọi nhóm có đích đổi, và chúng có thể nhận các
// đích khác nhau. Trả nil khi không nhóm nào đổi đích, để hộp xác nhận không nói tới việc nâng cấp.
func (p policyPlan) movedUpgradeImpact(ctx context.Context, db treeReader) (*am.UpgradeImpact, error) {
	var groups []uuid.UUID
	for _, id := range p.tree.sortedIDs() {
		if p.versions[id].target != p.tree[id].versionStored.target {
			groups = append(groups, id)
		}
	}
	if len(groups) == 0 {
		return nil, nil
	}
	return p.countImpact(ctx, db, groups, false) // Dời nhóm không bao giờ mang xác nhận hạ.
}

// countImpact đếm Máy hiện hành của các nhóm trong groups theo đích mới của từng nhóm trong p. Dùng được cả ở bản xem
// trước, khi dòng đích mới chưa được ghi. confirmed thì lượng tải tính cả Máy sẽ hạ. Trả lỗi database.
func (p policyPlan) countImpact(ctx context.Context, db treeReader, groups []uuid.UUID, confirmed bool) (*am.UpgradeImpact, error) {
	targets := make([]string, len(groups)) // Cùng vị trí với groups; rỗng là nhóm không có đích.
	for i, id := range groups {
		targets[i] = p.versions[id].target
	}
	out := &am.UpgradeImpact{}
	if err := db.QueryRowContext(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE vv.running = vg.target),
		       count(*) FILTER (WHERE vg.target IS NOT NULL AND vv.running IS DISTINCT FROM vg.target AND vs.agent_id IS NOT NULL AND NOT sp.supported),
		       count(*) FILTER (WHERE sp.supported AND vv.running < vg.target),
		       count(*) FILTER (WHERE sp.supported AND vv.running > vg.target),
		       -- Máy sẽ hạ chỉ được tính vào lượng tải khi có xác nhận (06.21 mục 6.2).
		       COALESCE(sum(pc.total_bytes) FILTER (WHERE sp.supported AND (vv.running < vg.target OR $3 AND vv.running > vg.target)), 0)::bigint
		FROM unnest($1::uuid[], $2::text[]) AS new(group_id, target)
		JOIN agent a ON a.group_id = new.group_id AND a.lifecycle IN ('active', 'lost')
		LEFT JOIN package_catalog pc ON pc.kind = 'agent' AND pc.version = new.target`+upgradeFacts+`
		CROSS JOIN LATERAL (SELECT string_to_array(NULLIF(new.target, ''), '.')::int[] AS target) AS vg`,
		uuidStrings(groups), targets, confirmed).
		Scan(&out.Machines, &out.OnTarget, &out.Unsupported, &out.Upgrade, &out.Downgrade, &out.DownloadBytes); err != nil {
		return nil, fmt.Errorf("đếm Máy sẽ nâng cấp: %w", err)
	}
	return out, nil
}

// countUpgrades điền số Máy theo trạng thái nâng cấp vào từng nhóm có đích trong nodes. Nhóm không có đích, hoặc chưa
// có Máy nào, để trống trường này.
//
// Tham số:
//   - tx:    ảnh chụp đã đọc cây.
//   - scope: phạm vi người xem.
//   - nodes: các nhóm sẽ trả.
func countUpgrades(ctx context.Context, tx *sql.Tx, scope adminScope, nodes map[uuid.UUID]*am.GroupNode) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT a.group_id, up.state, count(*)
		FROM agent a`+upgradeStateJoin+`
		WHERE a.lifecycle IN ('active', 'lost') AND vt.target IS NOT NULL AND ($1 OR a.group_id = ANY($2::uuid[]))
		GROUP BY a.group_id, up.state`, scope.all, scope.groups)
	if err != nil {
		return fmt.Errorf("đếm Máy theo trạng thái nâng cấp: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id uuid.UUID
		var state string
		var count uint32
		if err := rows.Scan(&id, &state, &count); err != nil {
			return fmt.Errorf("đọc số Máy theo trạng thái nâng cấp: %w", err)
		}
		node := nodes[id]
		if node == nil {
			continue
		}
		if node.Upgrade == nil {
			node.Upgrade = &am.UpgradeCounts{}
		}
		setUpgradeCount(node.Upgrade, state, count)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("duyệt số Máy theo trạng thái nâng cấp: %w", err)
	}
	return nil
}

// setUpgradeCount đặt số Máy của một trạng thái (06.21 mục 5.2) vào counts. Trạng thái lạ thì bỏ qua.
func setUpgradeCount(counts *am.UpgradeCounts, state string, count uint32) {
	switch state {
	case contract.UpgradeOnTarget:
		counts.OnTarget = count
	case contract.UpgradeWaiting:
		counts.Waiting = count
	case contract.UpgradeDownloading:
		counts.Downloading = count
	case contract.UpgradeRestarting:
		counts.Restarting = count
	case contract.UpgradeFailed:
		counts.Failed = count
	case contract.UpgradeHigher:
		counts.Higher = count
	case contract.UpgradeUnsupported:
		counts.Unsupported = count
	}
}

// effectiveVersionProto dựng phần "đích đang có hiệu lực" của trang Nhóm.
//
// Tham số:
//   - tx:    ảnh chụp đã đọc cây t.
//   - scope: phạm vi người xem; nhóm nguồn hay nhóm khoá ngoài phạm vi thì không lộ tên.
//   - id:    nhóm đang xem, chắc chắn có trên cây.
//
// Trả lỗi database.
func (t groupTree) effectiveVersionProto(ctx context.Context, tx *sql.Tx, scope adminScope, id uuid.UUID) (*am.EffectiveAgentVersion, error) {
	decision := t.effectiveVersion(id)
	out := &am.EffectiveAgentVersion{
		Version:  decision.target,               // Rỗng là không có đích.
		Source:   t.ref(scope, decision.source), // Nhóm đã đặt, kể cả khi đặt "giữ nguyên".
		LockedBy: t.ref(scope, decision.locked), // Nhóm đang khoá.
	}
	if confirmed := t[id].versionStored.confirmedAt; confirmed.Valid {
		out.DowngradeConfirmedAt = timestamppb.New(confirmed.Time)
	}
	if decision.target == "" {
		return out, nil
	}
	if err := tx.QueryRowContext(ctx, `
		SELECT EXISTS (SELECT 1 FROM package_catalog WHERE kind = 'agent' AND version = $1),
		       EXISTS (SELECT 1 FROM agent_version_halt WHERE version = $1 AND resumed_at IS NULL)`,
		decision.target).Scan(&out.Available, &out.Halted); err != nil {
		return nil, fmt.Errorf("đọc tình trạng phiên bản đích: %w", err)
	}
	return out, nil
}

// checkNewTarget kiểm phiên bản mà thiết đặt next vừa chọn (06.21 mục 6.1 bước 2 và 3). Chỉ kiểm khi đó là một phiên
// bản khác thiết đặt đang có, hoặc yêu cầu xác nhận hạ về nó (confirm): gói bị khoá không được chặn việc sửa lịch quét hay
// ổ khoá, và đích đang dùng thì vốn không xoá được. Phiên bản đang ngừng chỉ bị từ chối khi khác thiết đặt đang có.
//
// Lúc lưu thật, dòng danh mục được giữ bằng FOR SHARE: RetirePackage khoá cùng dòng bằng FOR UPDATE, nên xoá gói và
// chọn chính gói đó chạy lần lượt và đúng một bên thắng (06.20 mục 8.2). Bản xem trước chạy trong giao dịch chỉ đọc
// nên không khoá được.
//
// Trả AGENT_VERSION_UNAVAILABLE khi phiên bản không có trong danh mục, AGENT_VERSION_HALTED khi đang ngừng, hoặc lỗi
// database.
func checkNewTarget(ctx context.Context, tx *sql.Tx, current, next agentVersionSetting, dryRun, confirm bool) error {
	changed := next.target != current.target
	if next.target == "" || next.target == versionKeep || !changed && !confirm {
		return nil
	}
	query := `SELECT 1 FROM package_catalog WHERE kind = 'agent' AND version = $1`
	if !dryRun {
		query += ` FOR SHARE`
	}
	var found int
	err := tx.QueryRowContext(ctx, query, next.target).Scan(&found)
	if errors.Is(err, sql.ErrNoRows) {
		return groupRefused(contract.AgentVersionUnavailable, "Phiên bản này không còn trong kho gói.")
	}
	if err != nil {
		return fmt.Errorf("kiểm phiên bản trong danh mục: %w", err)
	}
	if !changed {
		return nil // Đích đang dùng bị ngừng vẫn xác nhận hạ được: Máy chưa nhận gì tới khi phiên bản được chạy tiếp.
	}
	var halted bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM agent_version_halt WHERE version = $1 AND resumed_at IS NULL)`,
		next.target).Scan(&halted); err != nil {
		return fmt.Errorf("kiểm phiên bản đang ngừng: %w", err)
	}
	if halted {
		return groupRefused(contract.AgentVersionHalted, "Server đang ngừng phiên bản này.")
	}
	return nil
}

// versionAgentSetting đọc thiết đặt đích của một phiên bản policy. Trả known = false khi phiên bản không có dòng: do
// Agent Management bản cũ lưu, hoặc không có phiên bản đó. confirmed là cờ xác nhận hạ đã lưu, chỉ để xem lại. Trả
// lỗi database.
func versionAgentSetting(ctx context.Context, tx *sql.Tx, id uuid.UUID, version int32) (out agentVersionSetting, confirmed, known bool, err error) {
	err = tx.QueryRowContext(ctx, `
		SELECT COALESCE(target, ''), locked, downgrade_confirmed
		FROM agent_group_policy_agent_version WHERE group_id = $1 AND version = $2`, id, version).Scan(&out.target, &out.locked, &confirmed)
	if errors.Is(err, sql.ErrNoRows) {
		return agentVersionSetting{}, false, false, nil
	}
	if err != nil {
		return agentVersionSetting{}, false, false, fmt.Errorf("đọc phiên bản đích của phiên bản policy %d: %w", version, err)
	}
	return out, confirmed, true, nil
}

// targetPackageUses là PackageUses của việc đặt đích: mọi phiên bản Agent mà một nhóm đang dùng lấy làm đích
// (06.21 mục 6.4). Nhóm tự đặt một phiên bản thì đích của chính nó là phiên bản đó, nên một bảng là đủ. Bộ nhận diện
// sau này thêm phần của nó. Câu đọc này không khoá dòng hay cây nhóm, như PackageUses đòi.
func targetPackageUses(ctx context.Context, tx *sql.Tx) (map[PackageKey]PackageUsage, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT DISTINCT t.target FROM agent_group_version_target t
		JOIN agent_group g ON g.group_id = t.group_id AND g.deleted_at IS NULL -- Bản cũ xoá nhóm thì dòng đích còn lại.
		WHERE t.target IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("đọc phiên bản đang là đích: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[PackageKey]PackageUsage{}
	for rows.Next() {
		key := PackageKey{Kind: packagecontract.KindAgent}
		if err := rows.Scan(&key.Version); err != nil {
			return nil, fmt.Errorf("đọc một phiên bản đang là đích: %w", err)
		}
		out[key] = PackageUsage{Uses: []am.CatalogPackageUse{am.CatalogPackageUse_CATALOG_PACKAGE_USE_TARGET}}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt phiên bản đang là đích: %w", err)
	}
	return out, nil
}
