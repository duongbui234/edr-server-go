package agentmanagement

import (
	"context"
	"database/sql"
	"fmt"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// uninstallCodeStatus là tình trạng của mã k đã cấp cho bản cài a, xét theo đúng thứ tự của contract.CodeSuperseded tới
// CodeUsable. Mã đã bị huỷ mà Máy chưa nhận bí mật mới thì vẫn gỡ được Máy, nên phải khác với mã đã hết đúng.
const uninstallCodeStatus = `CASE
	WHEN k.secret_version < a.uninstall_secret_version THEN 'superseded' -- Máy đã nhận bí mật mới.
	WHEN k.issued_at < a.uninstall_codes_valid_from THEN 'voided' -- NULL là chưa cấp lại lần nào: điều kiện không đúng.
	WHEN k.expires_at <= statement_timestamp() THEN 'expired'
	ELSE 'usable' END`

// installationUninstalls gắn vào từng bản cài mọi điều về việc gỡ nó, trừ việc huỷ đăng ký (LLD 9.7 mục 8.3). Một câu cho mọi
// bản cài của Máy, nên Máy cài lại nhiều lần không thành nhiều lượt hỏi.
//
// Tham số:
//   - tx:            snapshot chỉ đọc của GetMachine.
//   - installations: lịch sử đã lọc theo phạm vi nhóm của người gọi.
//
// Trả lỗi database; phía gọi trả 503.
func installationUninstalls(ctx context.Context, tx *sql.Tx, installations []*am.MachineInstallation) error {
	if len(installations) == 0 {
		return nil
	}
	byAgent := make(map[string]*am.MachineInstallation, len(installations))
	agentIDs := make([]string, 0, len(installations))
	for _, installation := range installations {
		byAgent[installation.GetAgentId()] = installation
		agentIDs = append(agentIDs, installation.GetAgentId())
	}
	// Dòng agent_secret_rotation chỉ nối khi bản cài còn nối về được: Agent Management bản cũ thu hồi mà không xoá dòng chờ.
	//
	// secret_doubtful_since chỉ có khi bí mật server đang giữ có thể cũ hơn bí mật trên Máy: lần khôi phục muộn nhất mà từ đó hai
	// bên chưa đối chiếu. Xét từng lần, vì lần mới nhất có thể vô hại mà lần trước đó thì không. Loại hai ca chắc chắn không thể:
	// bản cài đăng ký sau lần khôi phục, và bản cài đã bị thu hồi từ trước đó, vì từ lúc thu hồi không cấp lại bí mật được nữa.
	// Phiên tính tới lần thấy cuối, vì ended_at của phiên đứt ngang chỉ được ghi khi Agent nối lại.
	//
	// unverified_restored_at là lần khôi phục đứng sau kết luận "chưa đối chiếu được": lần gần nhất trước lúc nhận tin, hoặc lần
	// đầu tiên sau đó khi tin được đọc lại từ topic. Các lần khôi phục về sau không làm giờ này đổi.
	rows, err := tx.QueryContext(ctx, `
		SELECT a.agent_id, a.uninstall_code_version, a.uninstall_secret_stored_at IS NOT NULL, a.uninstall_secret_lost_at IS NOT NULL,
		       r.requested_at, COALESCE(r.requested_by_name, ''), COALESCE(r.reason, ''),
		       code.issued_at, code.expires_at, COALESCE(code.issued_by_name, ''), COALESCE(code.reason, ''), COALESCE(code.status, ''),
		       code.voided_at, COALESCE(code.usable, 0),
		       u.received_at, COALESCE(u.verdict, ''),
		       (SELECT max(m.restored_at) FROM agent_restore_mark m WHERE a.enrolled_at < m.restored_at
		          AND NOT EXISTS (SELECT 1 FROM agent_certificate old WHERE old.agent_id = a.agent_id AND old.revoked_at < m.restored_at)
		          AND NOT EXISTS (SELECT 1 FROM agent_session s WHERE s.agent_id = a.agent_id AND s.opened_at >= m.restored_at
		                          AND s.last_seen_at > s.opened_at + make_interval(secs => $2))),
		       (SELECT count(*) FROM agent_quarantine_item q WHERE q.agent_id = a.agent_id AND q.present),
		       COALESCE(i.skipped, false), u.code_expires_at,
		       CASE WHEN u.verdict = 'unverified' THEN COALESCE(
		         (SELECT max(m.restored_at) FROM agent_restore_mark m WHERE m.restored_at <= u.received_at AND m.restored_at >= u.code_expires_at - make_interval(secs => $3)),
		         (SELECT min(m.restored_at) FROM agent_restore_mark m WHERE m.restored_at > u.received_at)) END
		FROM agent a`+agentValidCertificate+`
		LEFT JOIN agent_secret_rotation r ON r.agent_id = a.agent_id AND `+agentEndedReason+` = ''
		LEFT JOIN agent_uninstall u ON u.agent_id = a.agent_id
		LEFT JOIN agent_quarantine_inventory i ON i.agent_id = a.agent_id
		LEFT JOIN LATERAL (
			-- Đếm trước khi cắt còn lần cấp gần nhất.
			SELECT rated.*, count(*) FILTER (WHERE rated.status = 'usable') OVER () AS usable
			FROM (
				SELECT k.code_id, k.issued_at, k.expires_at, k.issued_by_name, k.reason, `+uninstallCodeStatus+` AS status,
				       CASE WHEN k.issued_at < a.uninstall_codes_valid_from THEN a.uninstall_codes_valid_from END AS voided_at
				FROM agent_uninstall_code k WHERE k.agent_id = a.agent_id
			) rated
			ORDER BY rated.issued_at DESC, rated.code_id LIMIT 1
		) code ON true
		WHERE a.agent_id = ANY($1::uuid[])`, agentIDs, contract.SecretDoubtClears.Seconds(), maxCodeLifetime.Seconds())
	if err != nil {
		return fmt.Errorf("đọc tình trạng gỡ của bản cài: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			agentID                         string
			codeVersion                     int
			stored, lost                    bool
			requested, issued, expires      sql.NullTime
			voided, uninstalled, doubtSince sql.NullTime
			usedExpiry, unverifiedSince     sql.NullTime
			rotation                        am.SecretRotation
			code                            am.UninstallCodeRecord
			out                             am.InstallationUninstall
		)
		if err := rows.Scan(&agentID, &codeVersion, &stored, &lost,
			&requested, &rotation.RequestedByName, &rotation.Reason,
			&issued, &expires, &code.IssuedByName, &code.Reason, &code.Status, &voided, &out.UsableCodes,
			&uninstalled, &out.Verdict, &doubtSince, &out.QuarantinedFiles, &out.QuarantineIncomplete, &usedExpiry, &unverifiedSince); err != nil {
			return fmt.Errorf("đọc tình trạng gỡ của một bản cài: %w", err)
		}
		out.CodeAvailability = codeAvailability(codeVersion, stored, lost)
		if requested.Valid {
			rotation.RequestedAt = machineTimestamp(requested)
			out.Rotation = &rotation
		}
		if issued.Valid {
			code.IssuedAt, code.ExpiresAt, code.VoidedAt = machineTimestamp(issued), machineTimestamp(expires), machineTimestamp(voided)
			out.LastCode = &code
		}
		out.UninstalledAt, out.UsedCodeExpiresAt = machineTimestamp(uninstalled), machineTimestamp(usedExpiry)
		out.SecretDoubtfulSince, out.UnverifiedRestoredAt = machineTimestamp(doubtSince), machineTimestamp(unverifiedSince)
		byAgent[agentID].Uninstall = &out
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("duyệt tình trạng gỡ của bản cài: %w", err)
	}
	return nil
}
