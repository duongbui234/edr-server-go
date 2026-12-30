package agentmanagement

// Tự ngừng một phiên bản Agent và cho chạy tiếp (06.21 mục 5.3, 9.2, 9.3). Server ngừng đưa một phiên bản xuống khi từ 5 Máy
// và quá 20% số Máy đã thử bị lỗi trong 24 giờ, gửi một cảnh báo hệ thống, và chỉ đưa lại khi Administrator bấm cho chạy tiếp.
// Đang ngừng không lưu ở đâu khác ngoài dòng agent_version_halt chưa có resumed_at: câu ở mục 4.2 (agentVersionJoin) đọc dòng
// đó nên từ lúc commit, Máy chưa được phép nhận proceed = false.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/twmb/franz-go/pkg/kgo"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	iam "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// upgradeHaltLock là khoá advisory chung của việc đếm để ngừng và việc cho chạy tiếp (06.21 mục 9.2), cả việc mở khoá sau khôi
// phục. Thiếu nó thì một vòng quét đã đếm xong trước lúc Administrator bấm chạy tiếp có thể ngừng lại ngay sau đó bằng con số
// cũ. Ai cần cả khoá cây nhóm thì lấy khoá cây trước rồi mới tới khoá này, không bao giờ ngược lại.
const upgradeHaltLock = "edr:agent-management:upgrade-halt"

// recentUpgradeResults là bộ đếm của tự ngừng (06.21 mục 9.2): mỗi phiên bản một dòng, với số Máy lỗi (failed) và số Máy đã có
// kết quả (tried) trong 24 giờ, trên mọi nhóm. Trang Gói cập nhật hiện đúng bộ số này. Chỉ đếm:
//   - kết quả của lần thử server đã cho phép (counted), và chưa bị một lần cho chạy tiếp xoá;
//   - Máy còn đang dùng: bản cài bị thu hồi hay gỡ giữa chừng không được làm ngừng một bản tốt.
const recentUpgradeResults = `
	SELECT u.version, count(*) FILTER (WHERE u.state = 'failed') AS failed, count(*) AS tried
	FROM agent_upgrade u
	JOIN agent a ON a.agent_id = u.agent_id AND a.lifecycle IN ('active', 'lost') -- Mỗi Máy chỉ có một bản cài hiện hành.
	WHERE u.finished_at > statement_timestamp() - interval '24 hours' -- Chỉ upgraded và failed có finished_at.
	  AND u.counted
	GROUP BY u.version`

// lockUpgradeHalt giữ upgradeHaltLock tới hết giao dịch tx. Trả lỗi database, gồm cả khi ctx hết hạn lúc đang chờ.
func lockUpgradeHalt(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, upgradeHaltLock); err != nil {
		return fmt.Errorf("lấy khoá tự ngừng: %w", err)
	}
	return nil
}

// upgradeHaltDetails là audit_events.details của agent_version.halt (06.21 mục 13).
type upgradeHaltDetails struct {
	HaltID string `json:"halt_id"` // Lần ngừng, cũng là occurrence_id của cảnh báo.
	Failed uint32 `json:"failed"`  // Số Máy lỗi lúc ngừng.
	Tried  uint32 `json:"tried"`   // Số Máy đã có kết quả lúc ngừng.
}

// haltedVersion là một lần ngừng vừa thêm.
type haltedVersion struct {
	id      uuid.UUID
	version string
	failed  uint32
	tried   uint32
}

// haltFailingVersions ngừng mọi phiên bản đang là đích mà đủ lỗi, mỗi phiên bản một dòng agent_version_halt kèm một dòng kiểm
// toán trong cùng giao dịch (06.21 mục 9.2). Phiên bản đang ngừng rồi thì không thêm gì, nên không có cảnh báo lặp.
//
// Tham số:
//   - db:       pool role runtime.
//   - recorder: kiểm toán; không ghi được thì không ngừng gì.
//
// Trả các nhóm có đích là một phiên bản vừa ngừng, để bên gọi báo Agent của chúng sau khi giao dịch đã commit, và các phiên bản
// vừa ngừng để ghi log. Lỗi database hay kiểm toán thì không có gì được ghi.
func haltFailingVersions(ctx context.Context, db *sql.DB, recorder *audit.Recorder) (groups []uuid.UUID, versions []string, err error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("mở giao dịch tự ngừng: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Câu đếm phải là câu sau câu lấy khoá: READ COMMITTED chụp lại dữ liệu ở đầu mỗi câu, nên nó thấy mọi điều mà bên giữ khoá
	// trước đó đã commit.
	if err := lockUpgradeHalt(ctx, tx); err != nil {
		return nil, nil, err
	}
	rows, err := tx.QueryContext(ctx, `
		INSERT INTO agent_version_halt (version, failed, tried)
		SELECT r.version, r.failed, r.tried
		FROM (`+recentUpgradeResults+`) AS r
		WHERE r.failed >= 5 AND r.failed * 5 > r.tried -- Từ 5 Máy và quá 20% (Q20).
		  AND EXISTS (SELECT 1 FROM agent_group_version_target t JOIN agent_group g ON g.group_id = t.group_id
		              WHERE t.target = r.version AND g.deleted_at IS NULL) -- Không còn là đích thì không có gì để ngừng.
		ON CONFLICT (version) WHERE resumed_at IS NULL DO NOTHING -- Đang ngừng rồi: không thêm dòng, không thêm cảnh báo.
		RETURNING halt_id, version, failed, tried`)
	if err != nil {
		return nil, nil, fmt.Errorf("ngừng các phiên bản lỗi: %w", err)
	}
	var halted []haltedVersion
	for rows.Next() {
		var h haltedVersion
		if err = rows.Scan(&h.id, &h.version, &h.failed, &h.tried); err != nil {
			break
		}
		halted = append(halted, h)
	}
	if err := errors.Join(err, rows.Err(), rows.Close()); err != nil {
		return nil, nil, fmt.Errorf("đọc các phiên bản vừa ngừng: %w", err)
	}
	if len(halted) == 0 {
		return nil, nil, nil // Không có gì để ghi; rollback chỉ nhả khoá.
	}
	// Actor là chính Agent Management: không người dùng nào bấm.
	event := audit.Event{ActorType: "system", ActorID: mtls.AgentManagement, RequestID: uuid.New()}
	for _, h := range halted {
		e := operationEvent(event, contract.AuditVersionHalt, contract.AuditVersionObject, h.version)
		if err := writeAuditDetails(ctx, tx, recorder, e, upgradeHaltDetails{HaltID: h.id.String(), Failed: h.failed, Tried: h.tried}); err != nil {
			return nil, nil, err
		}
		versions = append(versions, h.version)
	}
	if groups, err = groupsTargeting(ctx, tx, versions); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit việc tự ngừng: %w", err)
	}
	return groups, versions, nil
}

// groupsTargeting trả các nhóm đang dùng có đích là một trong versions, hoặc mọi nhóm có đích khi versions là nil. Máy của các
// nhóm này nhận nội dung mới sau khi việc ngừng hay khoá đổi. Trả lỗi database.
func groupsTargeting(ctx context.Context, tx *sql.Tx, versions []string) ([]uuid.UUID, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT t.group_id FROM agent_group_version_target t
		JOIN agent_group g ON g.group_id = t.group_id AND g.deleted_at IS NULL
		WHERE t.target IS NOT NULL AND ($1::text[] IS NULL OR t.target = ANY($1::text[]))`, versions)
	if err != nil {
		return nil, fmt.Errorf("tìm nhóm có đích: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var groups []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("đọc nhóm có đích: %w", err)
		}
		groups = append(groups, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt nhóm có đích: %w", err)
	}
	return groups, nil
}

// publishNextHaltAlert gửi cảnh báo của một lần ngừng chưa gửi (06.21 mục 9.2). Không dùng agent_alert_outbox vì bảng đó buộc
// có Máy, và bản Agent Management cũ gặp dòng không có Máy thì kẹt cả hàng; dòng agent_version_halt tự là hàng chờ.
//
// Dừng giữa lúc broker đã nhận và lúc commit thì gửi lại với cùng occurrence_id là halt_id, Alert Management bỏ trùng.
//
// Tham số:
//   - db:       pool role runtime.
//   - producer: producer ghi topic alert.raw.
//   - skipped:  các halt_id đã bỏ qua vì không dựng được bản tin; phải khác nil, như publishNextAgentAlert.
//
// Trả true khi vừa gửi và commit xong một dòng, false khi hết dòng hoặc lỗi. Dòng không dựng được bản tin thì lỗi là
// *alertcontract.UnsendableError.
func publishNextHaltAlert(ctx context.Context, db *sql.DB, producer *kgo.Client, skipped []string) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mở giao dịch gửi cảnh báo ngừng: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var (
		haltID   uuid.UUID
		version  string
		haltedAt time.Time
	)
	// SKIP LOCKED: bản Agent Management khác đang gửi dòng này thì không gửi trùng và không chờ.
	err = tx.QueryRowContext(ctx, `
		SELECT halt_id, version, halted_at FROM agent_version_halt
		WHERE alert_published_at IS NULL AND halt_id <> ALL($1::uuid[])
		ORDER BY halted_at, halt_id LIMIT 1 FOR UPDATE SKIP LOCKED`, skipped).Scan(&haltID, &version, &haltedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("đọc cảnh báo ngừng chờ gửi: %w", err)
	}
	record, err := alertcontract.SystemAlert{
		Kind:         alertcontract.KindUpgradeHalted, // Chọn tên, mức độ và cách gộp của luật hệ thống.
		OccurrenceID: haltID,                          // Gửi lại giữ nguyên, để Alert Management bỏ trùng.
		OccurredAt:   haltedAt.UTC(),                  // Giờ ngừng; cũng là một phần của thực thể cảnh báo.
		AgentVersion: version,                         // Phiên bản bị ngừng.
	}.Record()
	if err != nil {
		return false, err
	}
	if err := producer.ProduceSync(ctx, record).FirstErr(); err != nil {
		return false, fmt.Errorf("gửi cảnh báo ngừng lên Redpanda: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent_version_halt SET alert_published_at = clock_timestamp() WHERE halt_id = $1`, haltID); err != nil {
		return false, fmt.Errorf("đánh dấu đã gửi cảnh báo ngừng: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit mốc đã gửi cảnh báo ngừng: %w", err)
	}
	return true, nil
}

// managesAllUpgrades báo người này được cho chạy tiếp và mở khoá (06.21 mục 13): packages.write, tức Administrator, và phạm vi
// toàn bộ nhóm, vì một lần bấm có hiệu lực với mọi nhóm. API Gateway đã hỏi Identity & Access; kiểm lại ở đây để một lỗi ở
// Gateway không thành quyền.
func managesAllUpgrades(actor *am.AdminActor, scope adminScope) bool {
	return actor.GetRole() == iam.RoleAdministrator && scope.all
}

// upgradeResumeDetails là audit_events.details của agent_version.resume.
type upgradeResumeDetails struct {
	HaltID    string `json:"halt_id"`   // Lần ngừng vừa được đóng.
	Uncounted int64  `json:"uncounted"` // Số kết quả thôi được đếm.
}

// ResumeAgentVersion cho chạy tiếp một phiên bản đang ngừng (06.21 mục 9.3): đóng đúng lần ngừng người bấm đang xem, và bỏ đếm
// mọi kết quả của phiên bản đó để bộ đếm về 0 mà không phải so giờ. Máy đã lỗi không tự thử lại.
//
// Lỗi:
//   - PERMISSION_DENIED FORBIDDEN: không phải Administrator có phạm vi toàn bộ;
//   - INVALID_ARGUMENT INVALID_REQUEST: phiên bản hay halt_id sai khuôn;
//   - FAILED_PRECONDITION VERSION_NOT_HALTED: halt_id không còn mở, ví dụ người khác vừa bấm;
//   - UNAVAILABLE: kho hoặc kiểm toán không ghi được.
//
// Mọi trường hợp lỗi đều không đổi gì. Lần bị từ chối có dòng kiểm toán thất bại, trừ khi actor sai khuôn.
func (s *agentUpgradeService) ResumeAgentVersion(ctx context.Context, req *am.ResumeAgentVersionRequest) (*am.ResumeAgentVersionResponse, error) {
	scope, event, err := authorizeAgentActor(ctx, req.GetActor())
	if err != nil {
		return nil, err
	}
	event = operationEvent(event, contract.AuditVersionResume, contract.AuditVersionObject, "")
	_, versionErr := packagecontract.ParseVersion(req.GetVersion())
	if versionErr == nil {
		event.ObjectID = req.GetVersion() // Chỉ phiên bản đúng khuôn mới vào kiểm toán.
	}
	haltID, haltErr := uuid.Parse(req.GetHaltId())
	switch {
	case !managesAllUpgrades(req.GetActor(), scope):
		return nil, s.refuse(ctx, event, adminForbidden())
	case versionErr != nil || haltErr != nil:
		return nil, s.refuse(ctx, event, adminInvalid())
	}
	groups, refusal, err := s.resume(ctx, event, req.GetActor().GetUsername(), haltID, req.GetVersion())
	if err != nil {
		return nil, s.unavailable(ctx, "cho chạy tiếp phiên bản", err)
	}
	if refusal != nil {
		return nil, s.refuse(ctx, event, refusal)
	}
	s.notices.groupsChanged(groups)
	return &am.ResumeAgentVersionResponse{}, nil
}

// resume chạy giao dịch của ResumeAgentVersion.
//
// Tham số:
//   - event:   bản ghi kiểm toán thành công, còn thiếu details.
//   - name:    tên đăng nhập của người bấm, để trang nói ai đã cho chạy tiếp.
//   - haltID:  lần ngừng người bấm đang xem.
//   - version: phiên bản của lần ngừng đó.
//
// Trả các nhóm có đích là version để báo Agent sau commit; refusal khi lần ngừng không còn mở; err khi kho hay kiểm toán lỗi.
func (s *agentUpgradeService) resume(ctx context.Context, event audit.Event, name string, haltID uuid.UUID, version string) (groups []uuid.UUID, refusal, err error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// Cùng khoá với vòng đếm: vòng nào đang đếm dở thì xong trước, vòng sau đếm lại theo kết quả đã bỏ đếm.
	if err := lockUpgradeHalt(ctx, tx); err != nil {
		return nil, nil, err
	}
	closed, err := tx.ExecContext(ctx, `
		UPDATE agent_version_halt SET resumed_at = statement_timestamp(), resumed_by = $3, resumed_by_name = $4
		WHERE halt_id = $1 AND version = $2 AND resumed_at IS NULL`, haltID, version, event.ActorID, name)
	if err != nil {
		return nil, nil, fmt.Errorf("đóng lần ngừng: %w", err)
	}
	if n, err := closed.RowsAffected(); err != nil {
		return nil, nil, fmt.Errorf("đếm lần ngừng vừa đóng: %w", err)
	} else if n != 1 {
		return nil, groupRefused(contract.VersionNotHalted, "Phiên bản này không còn đang ngừng ở lần đang xem."), nil
	}
	uncounted, err := tx.ExecContext(ctx, `UPDATE agent_upgrade SET counted = false WHERE version = $1 AND counted`, version)
	if err != nil {
		return nil, nil, fmt.Errorf("thôi đếm kết quả cũ: %w", err)
	}
	count, err := uncounted.RowsAffected()
	if err != nil {
		return nil, nil, fmt.Errorf("đếm kết quả vừa bỏ: %w", err)
	}
	if err := writeAuditDetails(ctx, tx, s.audit, event, upgradeResumeDetails{HaltID: haltID.String(), Uncounted: count}); err != nil {
		return nil, nil, err
	}
	if groups, err = groupsTargeting(ctx, tx, []string{version}); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("commit việc cho chạy tiếp: %w", err)
	}
	return groups, nil, nil
}
