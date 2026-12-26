package agentmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uninstallcodecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// Tin gỡ: Agent vừa kiểm đúng mã gỡ và đang tự gỡ (LLD 9.7 mục 5). Tin đi trên luồng SCAN nên tới đây qua consumer agent.scan.
// Server đánh dấu bản cài đã gỡ, rồi so mã Agent nói đã dùng với hồ sơ cấp mã: Agent chỉ có đồng hồ của Máy để xét hạn, nên ai
// lùi đồng hồ là dùng lại được mã cũ, và chỉ bước so này phát hiện ra.

// maxCodeAhead là khoảng xa nhất mà giờ hết hạn của một mã thật có thể đứng sau giờ server nhận tin: hạn dài nhất, làm tròn lên
// một phút, cộng độ lệch giờ cho phép. Xa hơn thì coi như Agent không nói giờ nào. Thiếu chặn này thì trong tuần sau một lần
// khôi phục database, Agent bị chiếm quyền chỉ cần khai đại một giờ tương lai là hạ cảnh báo từ Cao xuống Trung bình.
const maxCodeAhead = maxCodeLifetime + contract.UninstallClockSkew

// maxCodeLifetime là khoảng dài nhất từ lúc cấp tới lúc hết hạn của một mã; khớp CHECK của bảng agent_uninstall_code.
const maxCodeLifetime = uninstallcodecontract.MaxTTL + time.Minute

// uninstallAlertNamespace là không gian tên của UUIDv5 cho ID cảnh báo gỡ. Không được đổi: xem uninstallAlertID.
var uninstallAlertNamespace = uuid.MustParse("e185c7f5-f68c-4e2c-92da-2d4f94fec80c")

// uninstallAlertID tính ID lần phát sinh của cảnh báo gỡ từ bản cài agentID, thay vì sinh ngẫu nhiên. Mỗi bản cài chỉ gỡ một
// lần, nên khôi phục database rồi đọc lại đúng tin gỡ cũ thì cảnh báo mang cùng ID và Alert Management bỏ bản trùng.
func uninstallAlertID(agentID uuid.UUID) uuid.UUID {
	return uuid.NewSHA1(uninstallAlertNamespace, agentID[:])
}

// errNoInstallation báo tin gỡ của một bản cài mà database không có, thường vì vừa khôi phục. Đọc lại không khác.
var errNoInstallation = errors.New("bản cài báo đã gỡ không có trong database")

// uninstallReport là một tin gỡ đã làm sạch.
type uninstallReport struct {
	agentID    uuid.UUID // Từ envelope do Gateway điền theo chứng chỉ, không phải Agent tự khai.
	receivedAt time.Time // Giờ server giữ chỗ bản ghi lần đầu, nên consumer chậm không làm mã thành hết hạn.
	// codeExpiresAt là giờ hết hạn ghi trong mã Agent nói đã dùng; NULL khi vắng hoặc vô lý.
	codeExpiresAt sql.NullTime
}

// uninstall tìm tin gỡ đầu tiên trong lô; found = false khi lô không có. Các tin sau trong cùng lô chỉ là bản lặp.
func (b scanBatch) uninstall() (report uninstallReport, found bool) {
	for _, record := range b.records {
		if event := record.GetUninstallEvent(); event != nil {
			return uninstallReport{agentID: b.agentID, receivedAt: b.receivedAt, codeExpiresAt: claimedExpiry(event, b.receivedAt)}, true
		}
	}
	return uninstallReport{}, false
}

// claimedExpiry đọc giờ hết hạn Agent khai. Trả NULL khi vắng, không dương, lẻ phút, hoặc xa hơn giờ nhận receivedAt quá
// maxCodeAhead: không mã nào server cấp có giờ như vậy (LLD 9.7 mục 5.3).
func claimedExpiry(event *scanv1.UninstallEvent, receivedAt time.Time) sql.NullTime {
	ms := event.GetCodeExpiresAtUnixMs()
	if ms <= 0 || ms%time.Minute.Milliseconds() != 0 {
		return sql.NullTime{}
	}
	at := time.UnixMilli(ms).UTC()
	if at.After(receivedAt.Add(maxCodeAhead)) {
		return sql.NullTime{}
	}
	return sql.NullTime{Time: at, Valid: true}
}

// applyUninstall áp tin gỡ của lô nếu có, trong một giao dịch riêng với phần quét và cách ly: giao dịch này cần khoá của Máy còn
// phần kia thì không.
//
// Trả nil khi đã áp, đã áp từ trước hoặc lô không có tin gỡ; errNoInstallation khi database không có bản cài. Lỗi khác là lỗi
// database: khi đó không gì được ghi, và bên gọi tự phân loại có nên thử lại không.
func (s *scanRecords) applyUninstall(ctx context.Context, batch scanBatch) error {
	report, found := batch.uninstall()
	if !found {
		return nil
	}
	target := lifecycleTarget{agentID: report.agentID}
	// Máy của một bản cài không bao giờ đổi, nên đọc trước khi khoá được.
	err := s.db.QueryRowContext(ctx, `SELECT machine_id FROM agent WHERE agent_id = $1`, report.agentID).Scan(&target.machineID)
	if errors.Is(err, sql.ErrNoRows) {
		return errNoInstallation
	}
	if err != nil {
		return fmt.Errorf("tìm Máy của tin gỡ: %w", err)
	}
	done, err := s.recordUninstall(ctx, target, report)
	if err != nil || done == nil {
		return err
	}
	done.ended.count(s.metrics)
	s.uninstalls.applied(done.verdict, done.audited)
	if !done.audited {
		s.log.ErrorContext(ctx, "đã áp tin gỡ nhưng không ghi được kiểm toán", "agent_id", report.agentID,
			"verdict", done.verdict, "cancelled_commands", len(done.ended.cancelled))
	}
	return nil
}

// appliedUninstall là kết quả của một tin gỡ vừa áp, để đếm sau khi đã commit.
type appliedUninstall struct {
	verdict string        // Kết luận về mã, một trong contract.Uninstall*.
	ended   endedCommands // Lệnh kết thúc theo bản cài.
	audited bool          // false: tin đã được áp mà thiếu dòng kiểm toán (Đ12).
}

// recordUninstall chạy giao dịch áp tin gỡ (LLD 9.7 mục 5.2): kết luận về mã, đổi vòng đời, thu hồi chứng chỉ, kết thúc lệnh,
// đóng yêu cầu cài lại đang chờ, xếp cảnh báo, rồi kiểm toán.
//
// Trả nil, nil khi bản cài đã có tin gỡ từ trước: tin lặp hoặc do DLQ phát lại không đổi gì và không có cảnh báo thứ hai. Lỗi là
// lỗi database; kiểm toán hỏng không phải lỗi.
func (s *scanRecords) recordUninstall(ctx context.Context, target lifecycleTarget, report uninstallReport) (*appliedUninstall, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("mở giao dịch áp tin gỡ: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	_, _, now, err := lockInstallation(ctx, tx, target)
	if err != nil {
		return nil, fmt.Errorf("khoá bản cài đã gỡ: %w", err)
	}
	done := &appliedUninstall{}
	if done.verdict, err = judgeUninstallCode(ctx, tx, report); err != nil {
		return nil, err
	}
	inserted, err := tx.ExecContext(ctx, `
		INSERT INTO agent_uninstall (agent_id, received_at, code_expires_at, verdict)
		VALUES ($1, $2, $3, $4) ON CONFLICT (agent_id) DO NOTHING`, report.agentID, report.receivedAt, report.codeExpiresAt, done.verdict)
	if err != nil {
		return nil, fmt.Errorf("ghi tin gỡ: %w", err)
	}
	if n, err := inserted.RowsAffected(); err != nil {
		return nil, fmt.Errorf("ghi tin gỡ: %w", err)
	} else if n == 0 {
		return nil, nil
	}
	// Bản cài đã bị thay thế giữ nguyên vòng đời: Máy đã có Agent khác, và trang vẫn hiện giờ gỡ của bản cũ.
	if _, err := tx.ExecContext(ctx, `
		UPDATE agent SET lifecycle = 'uninstalled' WHERE agent_id = $1 AND lifecycle IN ('active', 'lost', 'unenrolled')`, report.agentID); err != nil {
		return nil, fmt.Errorf("đổi vòng đời bản cài đã gỡ: %w", err)
	}
	if _, err := closeWaitingReinstalls(ctx, tx, target, now); err != nil {
		return nil, err
	}
	// Không phát thông báo thu hồi sau commit: Gateway mà đóng phiên ngay thì Agent mất Ack của chính tin này. Nó thấy ở lần
	// hỏi 10 giây một lần, còn Agent thì đang tự gỡ.
	if _, err := revokeAgentCertificates(ctx, tx, report.agentID, "", now); err != nil {
		return nil, err
	}
	if done.ended, err = endAgentCommands(ctx, tx, report.agentID, contract.CommandReasonAgentUninstalled, now); err != nil {
		return nil, err
	}
	// Giờ phát sinh là giờ nhận tin, không phải giờ áp, để đọc lại tin sau khi khôi phục vẫn ra đúng cảnh báo cũ.
	if err := enqueueAgentAlertAs(ctx, tx, uninstallAlertID(report.agentID), uninstallAlertKind(done.verdict), target.machineID, report.agentID, report.receivedAt); err != nil {
		return nil, fmt.Errorf("xếp cảnh báo gỡ: %w", err)
	}
	if done.audited, err = s.auditUninstall(ctx, tx, report, done, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit tin gỡ: %w", err)
	}
	return done, nil
}

// judgeUninstallCode so mã Agent nói đã dùng với hồ sơ cấp mã (LLD 9.7 mục 5.3), trong tx đã giữ khoá bản cài nên không lần cấp
// mã hay Cấp lại nào chen vào được. Tin gỡ mang giờ hết hạn chứ không mang mã, và mỗi giờ hết hạn chỉ ứng với một mã.
//
// Hết hạn được xét trước mọi thứ khác và không cần hồ sơ, nên khôi phục database không làm lọt một mã hết hạn. Trả một trong
// contract.Uninstall*, hoặc lỗi database.
func judgeUninstallCode(ctx context.Context, tx *sql.Tx, report uninstallReport) (verdict string, err error) {
	err = tx.QueryRowContext(ctx, `
		SELECT CASE
			WHEN $2::timestamptz IS NULL THEN 'unknown'
			WHEN $3::timestamptz > $2 + make_interval(secs => $4) THEN 'expired' -- Dung sai lệch giờ giữa Máy và server.
			WHEN EXISTS (SELECT 1 FROM agent_uninstall_code c JOIN agent a USING (agent_id) WHERE a.agent_id = $1 AND c.expires_at = $2
				AND c.issued_at >= COALESCE(a.uninstall_codes_valid_from, '-infinity')) THEN 'valid'
			WHEN EXISTS (SELECT 1 FROM agent_uninstall_code WHERE agent_id = $1 AND expires_at = $2) THEN 'voided' -- Cấp trước lần Cấp lại gần nhất.
			-- Mã cấp trước lần khôi phục gần đây: hồ sơ có thể đã mất theo bản sao.
			WHEN EXISTS (SELECT 1 FROM agent_restore_mark WHERE restored_at >= $2 - make_interval(secs => $5)) THEN 'unverified'
			ELSE 'unknown'
		END`, report.agentID, report.codeExpiresAt, report.receivedAt,
		contract.UninstallClockSkew.Seconds(), maxCodeLifetime.Seconds()).Scan(&verdict)
	if err != nil {
		return "", fmt.Errorf("đối chiếu mã gỡ: %w", err)
	}
	return verdict, nil
}

// uninstallAlertKind chọn loại cảnh báo theo kết luận về mã (LLD 9.7 mục 5.4). Kết luận lạ rơi vào mức Cao.
func uninstallAlertKind(verdict string) string {
	switch verdict {
	case contract.UninstallValid:
		return alertcontract.KindAgentUninstalled
	case contract.UninstallUnverified:
		return alertcontract.KindAgentUninstalledUnverified
	default:
		return alertcontract.KindAgentUninstalledWithoutCode
	}
}

// closeWaitingReinstalls đóng các yêu cầu cài lại đang chờ duyệt để thay bản cài của target: bản cài đó đã kết thúc nên không
// còn gì để thay. Bản cài đang chờ nhận APPROVAL_STALE ở lần hỏi kế tiếp rồi tự đăng ký lại (LLD 9.7 mục 3.4).
//
// Tham số:
//   - tx:  giao dịch đã giữ khoá của Máy, nên không yêu cầu mới nào chen vào được.
//   - now: giờ PostgreSQL, để yêu cầu đã quá hạn được ghi đúng là hết hạn.
//
// Trả số yêu cầu vừa đóng, hoặc lỗi database.
func closeWaitingReinstalls(ctx context.Context, tx *sql.Tx, target lifecycleTarget, now time.Time) (int64, error) {
	closed, err := tx.ExecContext(ctx, `
		UPDATE enrollment_request SET status = CASE WHEN expires_at <= $3 THEN 'expired' ELSE 'stale' END, decided_at = $3
		WHERE machine_id = $1 AND target_agent_id = $2 AND status = 'pending'`, target.machineID, target.agentID, now)
	if err != nil {
		return 0, fmt.Errorf("đóng yêu cầu cài lại đang chờ: %w", err)
	}
	return closed.RowsAffected()
}

// uninstallDetails là phần details của dòng kiểm toán agent.uninstall.
type uninstallDetails struct {
	Verdict       string     `json:"verdict"`                   // Kết luận về mã.
	CodeExpiresAt *time.Time `json:"code_expires_at,omitempty"` // Vắng khi Agent không nói hoặc nói một giờ vô lý.
}

// auditUninstall ghi một dòng agent.uninstall và một dòng cho mỗi lệnh bị huỷ theo, người thực hiện là chính Agent.
//
// Ghi sau một SAVEPOINT, tức một mốc quay lui nằm trong giao dịch: kiểm toán hỏng thì chỉ bỏ phần kiểm toán, phần còn lại vẫn
// commit (Đ12). Agent đã gỡ rồi nên từ chối không làm nó quay lại, còn chờ kiểm toán thì một tin giữ hàng nghìn Máy cùng
// partition. Hồ sơ agent_uninstall không sửa được và cảnh báo là bằng chứng thay thế.
//
// Trả false khi thiếu kiểm toán. Lỗi khi PostgreSQL không đặt hoặc không quay về được mốc: khi đó phải bỏ cả giao dịch.
func (s *scanRecords) auditUninstall(ctx context.Context, tx *sql.Tx, report uninstallReport, done *appliedUninstall, now time.Time) (bool, error) {
	details := uninstallDetails{Verdict: done.verdict}
	if report.codeExpiresAt.Valid {
		details.CodeExpiresAt = &report.codeExpiresAt.Time
	}
	raw, err := json.Marshal(details)
	if err != nil {
		return false, fmt.Errorf("đóng gói bằng chứng gỡ: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `SAVEPOINT uninstall_audit`); err != nil {
		return false, fmt.Errorf("đặt mốc trước kiểm toán tin gỡ: %w", err)
	}
	event := operationEvent(audit.Event{
		OccurredAt: now, ActorType: "agent", ActorID: report.agentID.String(),
		AgentID:   report.agentID, // Bảng kiểm toán bắt buộc có khi người thực hiện là Agent.
		RequestID: uuid.New(),     // Nối dòng gỡ với các dòng huỷ lệnh.
	}, contract.AuditUninstall, "agent", report.agentID.String())
	event.Details = raw
	if s.audit.Write(ctx, tx, event) == nil && done.ended.audit(ctx, tx, s.audit, event) == nil {
		return true, nil
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT uninstall_audit`); err != nil {
		return false, fmt.Errorf("bỏ phần kiểm toán hỏng của tin gỡ: %w", err)
	}
	return false, nil
}
