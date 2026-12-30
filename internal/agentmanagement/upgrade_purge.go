package agentmanagement

// Dọn phần nâng cấp Agent quá hạn lưu (06.21 mục 9.5). Phiên bản đích trong lịch sử policy đi cùng phiên bản policy của nó, nên
// PurgePolicyHistory xoá phần đó.

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// upgradePurgeEvery: nhịp dọn. Hạn lưu là một năm nên một lần mỗi ngày là đủ.
const upgradePurgeEvery = 24 * time.Hour

// PurgeUpgradeHistory xoá, khi quá contract.PolicyRetention (365 ngày):
//   - dòng tiến độ đổi lần cuối đã lâu, mà phiên bản không còn là đích của nhóm chứa Agent: còn là đích thì dòng này quyết Máy có
//     được tải lại không;
//   - lần ngừng đã cho chạy tiếp, và khoá đã mở.
//
// Lần ngừng đang mở và khoá chưa mở không bao giờ bị xoá. Trả lỗi database; phần đã xoá giữ nguyên và lượt sau làm tiếp.
func PurgeUpgradeHistory(ctx context.Context, db *sql.DB) error {
	for {
		result, err := db.ExecContext(ctx, `
			DELETE FROM agent_upgrade WHERE (agent_id, version) IN (
				SELECT u.agent_id, u.version FROM agent_upgrade u JOIN agent a ON a.agent_id = u.agent_id
				WHERE u.changed_at < statement_timestamp() - make_interval(secs => $1)
				  AND NOT EXISTS (SELECT 1 FROM agent_group_version_target t WHERE t.group_id = a.group_id AND t.target = u.version)
				LIMIT $2 FOR UPDATE OF u SKIP LOCKED)`, // Báo cáo đang giữ dòng thì để lượt sau.
			contract.PolicyRetention.Seconds(), policyPurgeBatch)
		if err != nil {
			return fmt.Errorf("xoá tiến độ nâng cấp quá hạn: %w", err)
		}
		deleted, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("đếm tiến độ nâng cấp vừa xoá: %w", err)
		}
		if deleted < policyPurgeBatch {
			break
		}
	}
	// resumed_at và released_at rỗng (đang ngừng, đang khoá) thì phép so ra NULL, nên dòng đó ở lại.
	if _, err := db.ExecContext(ctx, `DELETE FROM agent_version_halt WHERE resumed_at < statement_timestamp() - make_interval(secs => $1)`,
		contract.PolicyRetention.Seconds()); err != nil {
		return fmt.Errorf("xoá lần ngừng quá hạn: %w", err)
	}
	if _, err := db.ExecContext(ctx, `DELETE FROM agent_upgrade_lock WHERE released_at < statement_timestamp() - make_interval(secs => $1)`,
		contract.PolicyRetention.Seconds()); err != nil {
		return fmt.Errorf("xoá khoá nâng cấp quá hạn: %w", err)
	}
	return nil
}
