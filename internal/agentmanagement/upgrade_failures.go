package agentmanagement

// Danh sách Máy lỗi ở một phiên bản (06.21 mục 12.3, 15), cho trang Gói cập nhật.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// failedRows chọn các dòng lỗi của phiên bản $1 trên những bản cài đang dùng. Bản cài đã thu hồi hay gỡ không còn Máy để xem.
const failedRows = `
	FROM agent_upgrade u
	JOIN agent a ON a.agent_id = u.agent_id AND a.lifecycle IN ('active', 'lost')
	LEFT JOIN agent_group g ON g.group_id = a.group_id`

// ListVersionFailures trả các Máy đang lỗi ở một phiên bản, mới nhất trước. Cả ba vai trò xem được, nhưng chỉ thấy Máy trong
// phạm vi; Máy ngoài phạm vi chỉ đếm thành outside_scope, để người xem biết còn lỗi ở nơi khác mà không biết Máy nào.
//
// Tham số req mang người xem, phiên bản, limit (1–100, mặc định 50) và cursor của trang trước.
//
// Lỗi: PERMISSION_DENIED khi không phải một trong ba vai trò, INVALID_ARGUMENT khi phiên bản, limit hay cursor sai khuôn,
// UNAVAILABLE khi không đọc được kho.
func (s *agentUpgradeService) ListVersionFailures(ctx context.Context, req *am.ListVersionFailuresRequest) (*am.ListVersionFailuresResponse, error) {
	scope, _, err := authorizeCommand(ctx, req.GetActor(), commandReaders) // Ba vai trò, như packages.read.
	if err != nil {
		return nil, err
	}
	if _, err := packagecontract.ParseVersion(req.GetVersion()); err != nil {
		return nil, adminInvalid()
	}
	// Cursor gắn với phiên bản, nên không mang sang danh sách của phiên bản khác được.
	limit, after, err := adminPage(req.GetLimit(), req.GetCursor(), req.GetVersion())
	if err != nil {
		return nil, err
	}
	out := &am.ListVersionFailuresResponse{}
	err = readSnapshot(ctx, s.db, func(tx *sql.Tx) error {
		return readVersionFailures(ctx, tx, scope, req.GetVersion(), limit, after, out)
	})
	if err != nil {
		s.log.ErrorContext(ctx, "đọc các Máy lỗi của phiên bản", "err", err)
		return nil, adminUnavailable()
	}
	return out, nil
}

// readVersionFailures điền một trang và số Máy ngoài phạm vi vào out.
//
// Tham số:
//   - tx:      ảnh chụp chung, để hai phần khớp nhau.
//   - scope:   phạm vi người xem.
//   - version: phiên bản đã kiểm khuôn.
//   - limit:   số dòng một trang.
//   - after:   mốc của trang trước; mốc rỗng là trang đầu.
//
// Trả lỗi database.
func readVersionFailures(ctx context.Context, tx *sql.Tx, scope adminScope, version string, limit int, after adminCursor, out *am.ListVersionFailuresResponse) error {
	// Nút Thử lại tính bằng đúng câu của trang Máy (upgradeRetryJoin). vt là đích hiện tại của nhóm, nên phải đúng là version thì
	// mới bấm được.
	rows, err := tx.QueryContext(ctx, `
		SELECT a.machine_id, a.agent_id, a.hostname, g.group_id, g.name, COALESCE(u.from_version, ''), u.reason,
		       COALESCE(u.detail, ''), u.finished_at,
		       COALESCE(vt.target = u.version AND vc.version IS NOT NULL AND vr.pending, false)
		`+failedRows+upgradeStateJoin+upgradeRetryJoin+`
		WHERE u.version = $1 AND u.state = 'failed' AND ($2 OR a.group_id = ANY($3::uuid[]))
		  AND ($4::timestamptz IS NULL OR u.finished_at < $4 OR u.finished_at = $4 AND u.agent_id > $5)
		ORDER BY u.finished_at DESC, u.agent_id -- Theo index agent_upgrade_failed.
		LIMIT $6`, version, scope.all, scope.groups, after.pageStart(), after.ID, limit+1) // Đọc dư một dòng để biết còn trang sau.
	if err != nil {
		return fmt.Errorf("đọc Máy lỗi: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item am.VersionFailure
		var machineID, agentID uuid.UUID
		var groupID uuid.NullUUID // NULL: hồ sơ cũ chưa có nhóm.
		var groupName sql.NullString
		var failedAt sql.NullTime
		if err := rows.Scan(&machineID, &agentID, &item.Hostname, &groupID, &groupName, &item.FromVersion, &item.Reason,
			&item.Detail, &failedAt, &item.Retryable); err != nil {
			return fmt.Errorf("đọc một Máy lỗi: %w", err)
		}
		item.MachineId, item.AgentId, item.FailedAt = machineID.String(), agentID.String(), timestamppb.New(failedAt.Time)
		if groupID.Valid {
			item.Group = &am.GroupRef{GroupId: groupID.UUID.String(), Name: groupName.String} // Đã lọc theo phạm vi.
		}
		out.Items = append(out.Items, &item)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return fmt.Errorf("duyệt Máy lỗi: %w", err)
	}
	if len(out.Items) > limit {
		out.Items = out.Items[:limit]
		last := out.Items[limit-1]
		out.NextCursor = nextAdminCursor(last.GetFailedAt().AsTime(), last.GetAgentId(), version)
	}
	if scope.all {
		return nil
	}
	if err := tx.QueryRowContext(ctx, `SELECT count(*) `+failedRows+`
		WHERE u.version = $1 AND u.state = 'failed' AND (a.group_id = ANY($2::uuid[])) IS NOT TRUE`,
		version, scope.groups).Scan(&out.OutsideScope); err != nil {
		return fmt.Errorf("đếm Máy lỗi ngoài phạm vi: %w", err)
	}
	return nil
}
