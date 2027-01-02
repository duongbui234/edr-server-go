package agentmanagement

// Khoá mọi việc nâng cấp Agent sau khi khôi phục database, và mở khoá (06.21 mục 10.1). Bản sao mang theo đích, nhóm của Máy và
// các lần ngừng của lúc sao lưu; mọi quyết định sau đó đã mất, nên không Máy nào được đổi phiên bản cho tới khi một Administrator
// xem lại và đồng ý. Chỗ chặn duy nhất là câu ở mục 4.2 (agentVersionJoin): còn một dòng agent_upgrade_lock chưa mở, hoặc một
// dấu khôi phục chưa khoá, thì nội dung gửi xuống không có phiên bản và mọi lần xin tải bị từ chối.

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// upgradeLockDetails là audit_events.details của agent_upgrade.lock (06.21 mục 13).
type upgradeLockDetails struct {
	LockID                string `json:"lock_id"`                 // Khoá vừa thêm.
	DowngradeConfirmation int64  `json:"downgrade_confirmations"` // Số dấu xác nhận hạ đã xoá.
	ReturnedToWaiting     int64  `json:"returned_to_waiting"`     // Số dòng tiến độ về "đang chờ".
}

// lockRestoredUpgrades làm phần nâng cấp Agent của một lần khôi phục database (06.21 mục 10 và 10.1), trong giao dịch tx:
//
//  1. bỏ khoá chưa mở mà bản sao có sẵn rồi thêm khoá mới, để trang mở từ trước lần khôi phục này không mở được;
//  2. xoá mọi dấu xác nhận hạ: mở khoá là đồng ý với các đích, không phải xác nhận hạ;
//  3. đưa mọi lần tải, cài và "đã lên" về "đang chờ", và thôi đếm mọi kết quả (forgetRestoredUpgrades);
//  4. đánh dấu mọi dấu khôi phục là đã khoá, rồi ghi kiểm toán.
//
// Khoá cả khi chưa nhóm nào có đích, để luật không phụ thuộc bản sao có gì. Command restored gọi trong giao dịch của nó, lúc
// các dịch vụ còn dừng; bản mới làm nốt cho lệnh của bản cũ thì gọi qua CompleteRestoreLock, đang giữ khoá cây nhóm.
//
// Tham số:
//   - tx:       giao dịch của bên gọi; lỗi thì bên gọi phải rollback.
//   - recorder: kiểm toán; không ghi được thì không khoá.
//   - event:    người làm và ID yêu cầu: người vận hành chạy lệnh, hoặc chính Agent Management.
//   - lockedAt: giờ khoá; không hợp lệ thì lấy giờ PostgreSQL lúc này.
//
// Trả lỗi database hay kiểm toán.
func lockRestoredUpgrades(ctx context.Context, tx *sql.Tx, recorder *audit.Recorder, event audit.Event, lockedAt sql.NullTime) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM agent_upgrade_lock WHERE released_at IS NULL`); err != nil {
		return fmt.Errorf("bỏ khoá nâng cấp của bản sao: %w", err)
	}
	var lockID uuid.UUID
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO agent_upgrade_lock (locked_at) VALUES (COALESCE($1::timestamptz, statement_timestamp())) RETURNING lock_id`,
		lockedAt).Scan(&lockID); err != nil {
		return fmt.Errorf("khoá nâng cấp sau khôi phục: %w", err)
	}
	// Xoá thẳng thay vì so giờ, vì máy chủ mới có thể có đồng hồ khác (mục 10). CHECK của bảng đòi hai cột cùng rỗng.
	forgotten, err := tx.ExecContext(ctx, `
		UPDATE agent_group_version_target SET downgrade_confirmed_at = NULL, downgrade_content = ''
		WHERE downgrade_confirmed_at IS NOT NULL`)
	if err != nil {
		return fmt.Errorf("xoá dấu xác nhận hạ của bản sao: %w", err)
	}
	confirmations, err := forgotten.RowsAffected()
	if err != nil {
		return fmt.Errorf("đếm dấu xác nhận hạ vừa xoá: %w", err)
	}
	waiting, err := forgetRestoredUpgrades(ctx, tx)
	if err != nil {
		return err
	}
	// Mọi dấu, không chỉ dấu mới nhất: một khoá thay cho mọi lần khôi phục trước nó.
	if _, err := tx.ExecContext(ctx, `UPDATE agent_restore_mark SET upgrades_locked = true WHERE NOT upgrades_locked`); err != nil {
		return fmt.Errorf("đánh dấu lần khôi phục đã khoá: %w", err)
	}
	locked := operationEvent(event, contract.AuditUpgradeLock, contract.AuditUpgradeLockObject, lockID.String())
	return writeAuditDetails(ctx, tx, recorder, locked, upgradeLockDetails{
		LockID: lockID.String(), DowngradeConfirmation: confirmations, ReturnedToWaiting: waiting,
	})
}

// CompleteRestoreLock khoá nâng cấp cho lần khôi phục mà command restored của bản cũ chỉ ghi dấu (06.21 mục 10.1): lệnh đó không
// biết khoá, nên dấu của nó có upgrades_locked là false. Lúc khởi động, ngay sau lượt sửa cây, và trước mỗi vòng quét; không có
// dấu nào chưa khoá thì chỉ tốn một câu đọc. locked_at lấy giờ của dấu mới nhất, không lấy giờ làm nốt: Gateway không khởi động
// lại theo Agent Management, nên lấy giờ làm nốt thì mọi Máy đã nối lại từ lâu bị ghi là chưa nối lại.
//
// Trả lỗi database hay kiểm toán; khi đó chưa có gì đổi, câu ở mục 4.2 vẫn chặn, và lần gọi sau làm lại.
func CompleteRestoreLock(ctx context.Context, db *sql.DB, recorder *audit.Recorder) error {
	var pending bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM agent_restore_mark WHERE NOT upgrades_locked)`).Scan(&pending); err != nil {
		return fmt.Errorf("tìm lần khôi phục chưa khoá: %w", err)
	}
	if !pending {
		return nil
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch khoá nâng cấp: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Khoá cây nhóm rồi mới tìm: hai bản cùng khởi động thì bản sau không thấy dấu nào nữa, nên không thay lock_id.
	if err := lockGroupTree(ctx, tx); err != nil {
		return err
	}
	var lockedAt sql.NullTime
	if err := tx.QueryRowContext(ctx, `SELECT max(restored_at) FROM agent_restore_mark WHERE NOT upgrades_locked`).Scan(&lockedAt); err != nil {
		return fmt.Errorf("đọc lần khôi phục chưa khoá: %w", err)
	}
	if !lockedAt.Valid {
		return nil // Bản khác vừa làm xong.
	}
	event := audit.Event{ActorType: "system", ActorID: mtls.AgentManagement, RequestID: uuid.New()}
	if err := lockRestoredUpgrades(ctx, tx, recorder, event, lockedAt); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit khoá nâng cấp: %w", err)
	}
	return nil
}

// upgradeTargetsDigest là chuỗi băm của mọi điều sẽ có hiệu lực khi mở khoá (06.21 mục 10.1). Lúc cho xem và lúc mở dùng cùng
// câu này. Không gồm số Máy, vì số đó tự đổi khi Máy nối lại.
const upgradeTargetsDigest = `
	SELECT sha256(convert_to(COALESCE(string_agg(
	    concat_ws('|', t.group_id, t.target, encode(t.downgrade_content, 'hex'), -- Nhóm nào, về bản nào, có xác nhận hạ nào.
	      c.version IS NOT NULL, COALESCE(h.halt_id::text, '')), -- Gói vừa trở lại kho, hay phiên bản vừa được chạy tiếp, thì cũng là đổi.
	    E'\n' ORDER BY t.group_id), ''), 'UTF8'))
	FROM agent_group_version_target t
	JOIN agent_group g ON g.group_id = t.group_id AND g.deleted_at IS NULL
	LEFT JOIN package_catalog c ON c.kind = 'agent' AND c.version = t.target
	LEFT JOIN agent_version_halt h ON h.version = t.target AND h.resumed_at IS NULL
	WHERE t.target IS NOT NULL`

// readUnlockTargets đọc việc sẽ xảy ra với từng phiên bản đang là đích nếu mở khoá lúc này (06.21 mục 10.1), cao nhất trước:
// các nhóm tự đặt nó, bốn số Máy, và vì sao phiên bản còn chưa đi được. Hộp mở khoá và dòng kiểm toán lúc mở dùng cùng hàm này.
//
// Tham số:
//   - tx:       ảnh chụp đang xem, hoặc giao dịch đang mở khoá.
//   - lockedAt: giờ khoá; phiên mở trước lúc đó chưa cho biết Máy đang chạy bản nào.
//
// Trả lỗi database.
func readUnlockTargets(ctx context.Context, tx *sql.Tx, lockedAt time.Time) ([]*am.UnlockTarget, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT t.target, g.group_id, g.name,
		       COALESCE(t.source_group_id = t.group_id, false), -- Nhóm tự đặt, không phải theo nhóm cha.
		       CASE WHEN c.version IS NULL THEN 'package_missing' WHEN h.halt_id IS NOT NULL THEN 'halted' ELSE '' END
		FROM agent_group_version_target t
		JOIN agent_group g ON g.group_id = t.group_id AND g.deleted_at IS NULL
		LEFT JOIN package_catalog c ON c.kind = 'agent' AND c.version = t.target
		LEFT JOIN agent_version_halt h ON h.version = t.target AND h.resumed_at IS NULL
		WHERE t.target IS NOT NULL
		ORDER BY string_to_array(t.target, '.')::int[] DESC, g.name, g.group_id`)
	if err != nil {
		return nil, fmt.Errorf("đọc các đích đang đặt: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var targets []*am.UnlockTarget
	byVersion := map[string]*am.UnlockTarget{}
	for rows.Next() {
		var version, name, blocked string
		var groupID uuid.UUID
		var own bool
		if err := rows.Scan(&version, &groupID, &name, &own, &blocked); err != nil {
			return nil, fmt.Errorf("đọc một đích đang đặt: %w", err)
		}
		target := byVersion[version]
		if target == nil {
			target = &am.UnlockTarget{Version: version, Blocked: blocked}
			byVersion[version] = target
			targets = append(targets, target)
		}
		if own {
			target.Groups = append(target.Groups, &am.GroupRef{GroupId: groupID.String(), Name: name}) // Người xem có phạm vi toàn bộ.
		}
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("duyệt các đích đang đặt: %w", err)
	}
	return targets, countUnlockMachines(ctx, tx, lockedAt, byVersion)
}

// countUnlockMachines điền bốn số Máy của 06.21 mục 10.1 vào từng đích trong targets. Agent chưa hỗ trợ không so phiên bản:
// agent_version của nó có thể không phải ba số, và ép kiểu sẽ làm hỏng cả giao dịch mở khoá. Trả lỗi database.
func countUnlockMachines(ctx context.Context, tx *sql.Tx, lockedAt time.Time, targets map[string]*am.UnlockTarget) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT vt.target,
		       -- Sẽ nâng cấp, hoặc sẽ hạ theo một xác nhận có sau lần khôi phục: đã nối lại, chỉ đang bị khoá giữ lại.
		       count(*) FILTER (WHERE x.seen AND sp.supported AND vv.running < vg.target AND va.blocked = 'restore_locked' AND NOT x.failing),
		       count(*) FILTER (WHERE x.seen AND sp.supported AND vv.running > vg.target AND va.confirmed
		           AND NOT COALESCE(vu.state = 'held' AND vu.reported_at > vt.downgrade_confirmed_at, false)
		           AND va.blocked = 'restore_locked' AND NOT x.failing),
		       count(*) FILTER (WHERE NOT x.seen), -- Chưa nối lại từ lúc khoá.
		       count(*) FILTER (WHERE vu.state = 'failed')
		FROM agent a`+agentVersionJoin+upgradeFacts+`
		CROSS JOIN LATERAL (SELECT string_to_array(vt.target, '.')::int[] AS target) AS vg
		CROSS JOIN LATERAL (SELECT
		    COALESCE(vs.opened_at BETWEEN $1 AND statement_timestamp(), false) AS seen,
		    -- Dòng lỗi đang chặn việc tải lại, như blocksDownload (mục 7.2).
		    COALESCE(vu.state = 'failed' AND (vu.reason <> 'silent' OR NOT vu.counted), false) AS failing) AS x
		WHERE a.lifecycle IN ('active', 'lost') AND vt.target IS NOT NULL
		GROUP BY vt.target`, lockedAt)
	if err != nil {
		return fmt.Errorf("đếm Máy theo đích: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var version string
		var upgrade, downgrade, unseen, failed uint32
		if err := rows.Scan(&version, &upgrade, &downgrade, &unseen, &failed); err != nil {
			return fmt.Errorf("đọc số Máy của một đích: %w", err)
		}
		if target := targets[version]; target != nil { // Đích của nhóm đã xoá không có trong danh sách.
			target.Upgrade, target.Downgrade, target.Unseen, target.Failed = upgrade, downgrade, unseen, failed
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("duyệt số Máy theo đích: %w", err)
	}
	return nil
}

// readUpgradeLock đọc khoá đang mở cho trang Gói cập nhật và trang Nhóm; nil khi không khoá. Lúc còn một lần khôi phục chưa khoá
// (command restored của bản cũ, bản này chưa làm nốt) thì chưa có khoá nào đúng để hiện, nên cũng trả nil.
//
// Tham số:
//   - tx:        ảnh chụp chung của cả phản hồi, để dòng khoá, danh sách đích, các số và chuỗi băm cùng một thời điểm.
//   - canUnlock: người xem mở được khoá; false thì không trả đích và chuỗi băm.
//
// Trả lỗi database.
func readUpgradeLock(ctx context.Context, tx *sql.Tx, canUnlock bool) (*am.AgentUpgradeLock, error) {
	lockID, lockedAt, err := openUpgradeLock(ctx, tx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := &am.AgentUpgradeLock{LockId: lockID.String(), LockedAt: timestamppb.New(lockedAt)}
	if !canUnlock {
		return out, nil
	}
	if out.Targets, err = readUnlockTargets(ctx, tx, lockedAt); err != nil {
		return nil, err
	}
	if err := tx.QueryRowContext(ctx, upgradeTargetsDigest).Scan(&out.TargetsDigest); err != nil {
		return nil, fmt.Errorf("băm các đích đang đặt: %w", err)
	}
	return out, nil
}

// openUpgradeLock đọc khoá chưa mở và giờ khoá. Trả sql.ErrNoRows khi không khoá, hoặc còn một lần khôi phục chưa khoá.
func openUpgradeLock(ctx context.Context, tx *sql.Tx) (lockID uuid.UUID, lockedAt time.Time, err error) {
	err = tx.QueryRowContext(ctx, `
		SELECT lock_id, locked_at FROM agent_upgrade_lock
		WHERE released_at IS NULL AND NOT EXISTS (SELECT 1 FROM agent_restore_mark WHERE NOT upgrades_locked)`).Scan(&lockID, &lockedAt)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return uuid.Nil, time.Time{}, fmt.Errorf("đọc khoá nâng cấp: %w", err)
	}
	return lockID, lockedAt, err
}

// upgradeUnlockDetails là audit_events.details của agent_upgrade.unlock (06.21 mục 13).
type upgradeUnlockDetails struct {
	LockID   string                `json:"lock_id"`   // Khoá vừa mở.
	LockedAt time.Time             `json:"locked_at"` // Lúc khoá.
	Targets  []upgradeUnlockTarget `json:"targets"`   // Việc người bấm đã đồng ý, theo từng đích.
}

// upgradeUnlockTarget là số Máy của một đích lúc mở khoá.
type upgradeUnlockTarget struct {
	Version   string `json:"version"`   // Phiên bản đích.
	Upgrade   uint32 `json:"upgrade"`   // Sẽ nâng cấp.
	Downgrade uint32 `json:"downgrade"` // Sẽ hạ.
	Unseen    uint32 `json:"unseen"`    // Chưa nối lại.
	Failed    uint32 `json:"failed"`    // Đã lỗi.
}

// UnlockAgentUpgrades mở khoá sau khi khôi phục database (06.21 mục 10.1). Lần bấm có hiệu lực với mọi nhóm, nên chỉ
// Administrator có phạm vi toàn bộ được làm, và chỉ khi các đích đúng như lúc họ xem.
//
// Lỗi:
//   - PERMISSION_DENIED FORBIDDEN: không phải Administrator có phạm vi toàn bộ;
//   - INVALID_ARGUMENT INVALID_REQUEST: lock_id sai khuôn hoặc chuỗi băm không đủ 32 byte;
//   - FAILED_PRECONDITION UPGRADES_NOT_LOCKED: lock_id không còn mở, hoặc database vừa được khôi phục thêm;
//   - FAILED_PRECONDITION UPGRADE_TARGETS_CHANGED: đích, xác nhận hạ, việc ngừng hay gói đã khác với lúc xem;
//   - UNAVAILABLE: kho hoặc kiểm toán không ghi được.
//
// Mọi trường hợp lỗi đều không đổi gì. Lần bị từ chối có dòng kiểm toán thất bại, trừ khi actor sai khuôn.
func (s *agentUpgradeService) UnlockAgentUpgrades(ctx context.Context, req *am.UnlockAgentUpgradesRequest) (*am.UnlockAgentUpgradesResponse, error) {
	scope, event, err := authorizeAgentActor(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	event = operationEvent(event, contract.AuditUpgradeUnlock, contract.AuditUpgradeLockObject, "")
	lockID, idErr := uuid.Parse(req.GetLockId())
	if idErr == nil {
		event.ObjectID = lockID.String() // Chỉ ID đúng khuôn mới vào kiểm toán.
	}
	switch {
	case !managesAllUpgrades(req.GetActor(), scope):
		return nil, s.refuse(ctx, event, adminForbidden())
	case idErr != nil || len(req.GetTargetsDigest()) != sha256.Size:
		return nil, s.refuse(ctx, event, adminInvalid())
	}
	groups, refusal, err := s.unlock(ctx, event, req.GetActor().GetUsername(), lockID, req.GetTargetsDigest())
	if err != nil {
		return nil, s.unavailable(ctx, "mở khoá nâng cấp", err)
	}
	if refusal != nil {
		return nil, s.refuse(ctx, event, refusal)
	}
	s.notices.groupsChanged(groups)
	return &am.UnlockAgentUpgradesResponse{}, nil
}

// unlock chạy giao dịch của UnlockAgentUpgrades, theo đúng thứ tự của 06.21 mục 10.1: khoá cây nhóm rồi khoá tự ngừng trước khi
// đọc, nên từ đó không ai đổi được đích, xác nhận hạ hay việc ngừng.
//
// Tham số:
//   - event:  bản ghi kiểm toán thành công, còn thiếu details.
//   - name:   tên đăng nhập của người bấm.
//   - lockID: khoá người bấm đang xem.
//   - digest: chuỗi băm người bấm đã xem.
//
// Trả các nhóm có đích để báo Agent sau commit; refusal khi không mở được; err khi kho hay kiểm toán lỗi.
func (s *agentUpgradeService) unlock(ctx context.Context, event audit.Event, name string, lockID uuid.UUID, digest []byte) (groups []uuid.UUID, refusal, err error) {
	leave, err := s.gate.enter(ctx) // Xếp hàng cùng các lần sửa cây, để không giữ nhiều kết nối đang chờ khoá.
	if err != nil {
		return nil, nil, err
	}
	defer leave()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockGroupTree(ctx, tx); err != nil {
		return nil, nil, err
	}
	if err := lockUpgradeHalt(ctx, tx); err != nil {
		return nil, nil, err
	}
	current, lockedAt, err := openUpgradeLock(ctx, tx)
	switch {
	case errors.Is(err, sql.ErrNoRows), err == nil && current != lockID:
		return nil, groupRefused(contract.UpgradesNotLocked, "Khoá này đã được mở, hoặc database vừa được khôi phục thêm lần nữa."), nil
	case err != nil:
		return nil, nil, err
	}
	var now []byte
	if err := tx.QueryRowContext(ctx, upgradeTargetsDigest).Scan(&now); err != nil {
		return nil, nil, fmt.Errorf("băm các đích đang đặt: %w", err)
	}
	if !bytes.Equal(now, digest) {
		return nil, groupRefused(contract.UpgradeTargetsChanged, "Đích vừa được đổi, xem lại trước khi mở."), nil
	}
	targets, err := readUnlockTargets(ctx, tx, lockedAt)
	if err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_upgrade_lock SET released_at = statement_timestamp(), released_by = $2, released_by_name = $3
		WHERE lock_id = $1 AND released_at IS NULL`, lockID, event.ActorID, name); err != nil {
		return nil, nil, fmt.Errorf("mở khoá: %w", err)
	}
	details := upgradeUnlockDetails{LockID: lockID.String(), LockedAt: lockedAt.UTC(), Targets: []upgradeUnlockTarget{}}
	for _, t := range targets {
		details.Targets = append(details.Targets, upgradeUnlockTarget{
			Version: t.GetVersion(), Upgrade: t.GetUpgrade(), Downgrade: t.GetDowngrade(), Unseen: t.GetUnseen(), Failed: t.GetFailed(),
		})
	}
	if err := writeAuditDetails(ctx, tx, s.audit, event, details); err != nil {
		return nil, nil, err
	}
	if groups, err = groupsTargeting(ctx, tx, nil); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit việc mở khoá: %w", err)
	}
	return groups, nil, nil
}
