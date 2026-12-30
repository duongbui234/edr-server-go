package agentmanagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

const (
	// policyPurgeEvery: nhịp xoá phiên bản policy quá hạn lưu (LLD 9.3 mục 20.1).
	policyPurgeEvery = time.Hour
	// policyPurgeTimeout: hạn một lượt, để PostgreSQL treo không giữ mãi một kết nối của pool chung.
	policyPurgeTimeout = time.Minute
	// policyPurgeBatch: số dòng một giao dịch, để không giữ khoá lâu.
	policyPurgeBatch = 500
)

// versionColumns là phần của một phiên bản mà scanVersion đọc. Câu dùng nó phải đặt tên
// agent_group_policy là p và nối LEFT JOIN agent_group c vào p.cause_group_id; nhóm đã khoá có thể đã xoá
// nên không đọc từ cây.
const versionColumns = `p.version, p.created_at, p.created_by_name, p.origin, COALESCE(p.restored_from, 0), p.cause_group_id, COALESCE(c.name, '')`

// scanVersion đọc đúng thứ tự versionColumns. extra là đích cho các cột đứng sau. Tên nhóm đã khoá bị ẩn
// khi nhóm đó ngoài scope. Trả lỗi gốc để nơi gọi phân biệt phiên bản không có và lỗi kho.
func scanVersion(row interface{ Scan(...any) error }, scope adminScope, extra ...any) (*am.PolicyVersion, error) {
	out := &am.PolicyVersion{}
	var created time.Time
	var cause uuid.NullUUID
	var causeName string
	if err := row.Scan(append([]any{&out.Version, &created, &out.CreatedByName, &out.Origin, &out.RestoredFrom, &cause, &causeName}, extra...)...); err != nil {
		return nil, err
	}
	out.CreatedAt = timestamppb.New(created)
	if cause.Valid {
		out.Cause = groupRef(scope, cause.UUID, causeName)
	}
	return out, nil
}

// ListPolicyVersions trả một trang lịch sử policy của một nhóm, mới nhất trước, không kèm nội dung (LLD
// 9.3 mục 23.2).
//
// Lỗi như authorizeRead, thêm INVALID_ARGUMENT khi limit ngoài 1–100 hoặc before_version âm, NOT_FOUND
// khi nhóm không có hoặc đã xoá, UNAVAILABLE khi không đọc được kho.
func (s *policyService) ListPolicyVersions(ctx context.Context, req *am.ListPolicyVersionsRequest) (*am.ListPolicyVersionsResponse, error) {
	scope, id, err := s.authorizeRead(ctx, req.GetActor(), req.GetGroupId())
	if err != nil {
		return nil, err
	}
	limit := int(req.GetLimit())
	if limit == 0 {
		limit = contract.DefaultAdminLimit
	}
	if limit < 1 || limit > contract.MaxAdminLimit || req.GetBeforeVersion() < 0 {
		return nil, adminInvalid()
	}
	out := &am.ListPolicyVersionsResponse{}
	err = readSnapshot(ctx, s.db, func(tx *sql.Tx) error {
		if err := requireLiveGroup(ctx, tx, id); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `
			SELECT `+versionColumns+` FROM agent_group_policy p LEFT JOIN agent_group c ON c.group_id = p.cause_group_id
			WHERE p.group_id = $1 AND ($2::integer = 0 OR p.version < $2) ORDER BY p.version DESC LIMIT $3`,
			id, req.GetBeforeVersion(), limit+1)
		if err != nil {
			return fmt.Errorf("đọc lịch sử policy: %w", err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			version, err := scanVersion(rows, scope)
			if err != nil {
				return fmt.Errorf("đọc một phiên bản policy: %w", err)
			}
			if len(out.Items) == limit { // Dòng thừa chỉ để biết còn bản cũ hơn.
				out.HasMore = true
				break
			}
			out.Items = append(out.Items, version)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, s.readFailed(ctx, "đọc lịch sử policy", err)
	}
	return out, nil
}

// GetPolicyVersion trả một phiên bản cùng nội dung của bản ngay trước nó, để trang lịch sử hiện phần khác
// nhau. Hai danh sách và phiên bản đích so với phiên bản gần nhất trước đó CÓ phần đó: bản do Agent Management bản cũ
// lưu xen giữa không có, và so với nó thì trang báo nhầm là vừa thêm mọi mục (LLD 9.4 mục 8.3, 06.21 mục 6.3).
//
// Lỗi như ListPolicyVersions; NOT_FOUND cả khi phiên bản không có hoặc đã xoá theo hạn.
func (s *policyService) GetPolicyVersion(ctx context.Context, req *am.GetPolicyVersionRequest) (*am.GetPolicyVersionResponse, error) {
	scope, id, err := s.authorizeRead(ctx, req.GetActor(), req.GetGroupId())
	if err != nil {
		return nil, err
	}
	if req.GetVersion() < 1 {
		return nil, adminInvalid()
	}
	out := &am.GetPolicyVersionResponse{}
	err = readSnapshot(ctx, s.db, func(tx *sql.Tx) error {
		if err := requireLiveGroup(ctx, tx, id); err != nil {
			return err
		}
		out.Version, err = scanVersion(tx.QueryRowContext(ctx, `
			SELECT `+versionColumns+` FROM agent_group_policy p LEFT JOIN agent_group c ON c.group_id = p.cause_group_id
			WHERE p.group_id = $1 AND p.version = $2`, id, req.GetVersion()), scope)
		if errors.Is(err, sql.ErrNoRows) {
			return adminNotFound()
		}
		if err != nil {
			return fmt.Errorf("đọc phiên bản policy: %w", err)
		}
		setting, err := versionSetting(ctx, tx, id, req.GetVersion())
		if err != nil {
			return err
		}
		out.ScanSchedule = settingProto(setting)
		// Bản 1 không có bản trước; các bản khác có thể đã mất bản trước vì quá hạn lưu.
		switch previous, err := versionSetting(ctx, tx, id, req.GetVersion()-1); {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return err
		default:
			out.PreviousScanSchedule = settingProto(previous)
		}
		if err := fillVersionAgent(ctx, tx, id, req.GetVersion(), out); err != nil {
			return err
		}
		lists, known, err := versionLists(ctx, tx, id, req.GetVersion())
		if err != nil || !known {
			return err // Phiên bản không nói gì về danh sách thì cũng không có gì để so.
		}
		out.ScanExclusions, out.AppBlocks = lists[0].proto(), lists[1].proto()
		var before sql.Null[int32]
		if err := tx.QueryRowContext(ctx, `SELECT max(version) FROM agent_group_policy_list WHERE group_id = $1 AND version < $2`,
			id, req.GetVersion()).Scan(&before); err != nil {
			return fmt.Errorf("tìm phiên bản trước có danh sách: %w", err)
		}
		if lists, known, err = versionLists(ctx, tx, id, before.V); err == nil && known {
			out.PreviousScanExclusions, out.PreviousAppBlocks = lists[0].proto(), lists[1].proto()
		}
		return err
	})
	if err != nil {
		return nil, s.readFailed(ctx, "đọc phiên bản policy", err)
	}
	return out, nil
}

// fillVersionAgent điền phiên bản đích của phiên bản policy version và của phiên bản gần nhất trước đó có mục này.
// Phiên bản không nói gì về đích thì cả hai để trống. Trả lỗi database.
func fillVersionAgent(ctx context.Context, tx *sql.Tx, id uuid.UUID, version int32, out *am.GetPolicyVersionResponse) error {
	setting, confirmed, known, err := versionAgentSetting(ctx, tx, id, version)
	if err != nil || !known {
		return err
	}
	out.AgentVersion = setting.proto(confirmed)
	var before sql.Null[int32]
	if err := tx.QueryRowContext(ctx, `SELECT max(version) FROM agent_group_policy_agent_version WHERE group_id = $1 AND version < $2`,
		id, version).Scan(&before); err != nil {
		return fmt.Errorf("tìm phiên bản trước có phiên bản đích: %w", err)
	}
	// Không có bản trước thì before.V là 0, không phiên bản nào mang số đó.
	previous, confirmed, known, err := versionAgentSetting(ctx, tx, id, before.V)
	if err == nil && known {
		out.PreviousAgentVersion = previous.proto(confirmed)
	}
	return err
}

// requireLiveGroup trả NOT_FOUND khi nhóm không có hoặc đã xoá, để lịch sử của nhóm đã xoá không mở được
// bằng địa chỉ cũ trong khi trang Nhóm nói nhóm không còn.
func requireLiveGroup(ctx context.Context, tx *sql.Tx, id uuid.UUID) error {
	var live bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM agent_group WHERE group_id = $1 AND deleted_at IS NULL)`, id).Scan(&live); err != nil {
		return fmt.Errorf("kiểm nhóm còn dùng: %w", err)
	}
	if !live {
		return adminNotFound()
	}
	return nil
}

// versionSetting đọc nội dung một phiên bản của nhóm id. Trả lỗi bọc sql.ErrNoRows khi phiên bản không có
// hoặc đã xoá theo hạn.
func versionSetting(ctx context.Context, tx *sql.Tx, id uuid.UUID, version int32) (scanSetting, error) {
	var out scanSetting
	var days []byte // JSON, vì database/sql không quét thẳng mảng số của PostgreSQL.
	if err := tx.QueryRowContext(ctx, `
		SELECT COALESCE(scan_mode, ''), to_json(scan_days), COALESCE(scan_minute, 0), scan_locked
		FROM agent_group_policy WHERE group_id = $1 AND version = $2`, id, version).Scan(&out.mode, &days, &out.minute, &out.locked); err != nil {
		return scanSetting{}, fmt.Errorf("đọc nội dung phiên bản %d: %w", version, err)
	}
	if len(days) > 0 {
		if err := json.Unmarshal(days, &out.days); err != nil {
			return scanSetting{}, fmt.Errorf("đọc ngày quét của phiên bản %d: %w", version, err)
		}
	}
	return out, nil
}

// versionLists đọc hai danh sách của một phiên bản của nhóm id. Trả known = false khi phiên bản không có danh sách: do
// Agent Management bản cũ lưu, hoặc không có phiên bản đó. Trả lỗi database.
func versionLists(ctx context.Context, tx *sql.Tx, id uuid.UUID, version int32) (out [listCount]listSetting, known bool, err error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT section, entries, locked FROM agent_group_policy_list WHERE group_id = $1 AND version = $2`, id, version)
	if err != nil {
		return out, false, fmt.Errorf("đọc danh sách của phiên bản %d: %w", version, err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var section string
		var raw []byte
		var list listSetting
		if err := rows.Scan(&section, &raw, &list.locked); err != nil {
			return out, false, fmt.Errorf("đọc một danh sách của phiên bản %d: %w", version, err)
		}
		if err := json.Unmarshal(raw, &list.entries); err != nil {
			return out, false, fmt.Errorf("giải mã danh sách %s của phiên bản %d: %w", section, version, err)
		}
		out[slices.Index(listSections[:], section)], known = list, true // CHECK của bảng chỉ nhận hai tên này.
	}
	if err := rows.Err(); err != nil {
		return out, false, fmt.Errorf("duyệt danh sách của phiên bản %d: %w", version, err)
	}
	return out, known, nil
}

// PurgePolicyHistory xoá phiên bản policy quá contract.PolicyRetention, trừ bản hiện hành của nhóm chưa
// xoá (Đ18), từng lô một giao dịch. Giờ lưu do PostgreSQL ghi nên hạn cũng tính bằng đồng hồ đó. Nhiều
// tiến trình chạy cùng lúc được: bản đã bị bên kia xoá thì bỏ qua, và một bản đã thôi hiện hành không bao
// giờ hiện hành trở lại.
//
// Rồi dọn ba thứ chỉ có nghĩa nhờ các phiên bản đó (LLD 9.4 mục 4.1): danh sách và thiết đặt đích của phiên bản không
// còn, và nội dung không policy đích nào trỏ tới đã quá một ngày.
//
// Trả lỗi khi PostgreSQL lỗi; phần đã xoá giữ nguyên và lượt sau làm tiếp.
func PurgePolicyHistory(ctx context.Context, db *sql.DB) error {
	for {
		result, err := db.ExecContext(ctx, `
			DELETE FROM agent_group_policy WHERE (group_id, version) IN (
				SELECT p.group_id, p.version FROM agent_group_policy p JOIN agent_group g ON g.group_id = p.group_id
				WHERE p.created_at < statement_timestamp() - make_interval(secs => $1)
				  AND (p.version <> g.policy_version OR g.deleted_at IS NOT NULL)
				ORDER BY p.created_at LIMIT $2)`, contract.PolicyRetention.Seconds(), policyPurgeBatch)
		if err != nil {
			return fmt.Errorf("xoá lịch sử policy quá hạn: %w", err)
		}
		deleted, err := result.RowsAffected()
		if err != nil {
			return fmt.Errorf("đếm phiên bản policy vừa xoá: %w", err)
		}
		if deleted < policyPurgeBatch {
			break
		}
	}
	// Danh sách hiện hành của nhóm đang dùng luôn được giữ, kể cả khi bản cũ đã xoá phiên bản sinh ra nó (mục 4.4).
	if _, err := db.ExecContext(ctx, `
		DELETE FROM agent_group_policy_list l USING agent_group g
		WHERE g.group_id = l.group_id AND (l.version <> g.list_version OR g.deleted_at IS NOT NULL)
		  AND NOT EXISTS (SELECT 1 FROM agent_group_policy p WHERE p.group_id = l.group_id AND p.version = l.version)`); err != nil {
		return fmt.Errorf("xoá danh sách của phiên bản đã xoá: %w", err)
	}
	// Như danh sách: thiết đặt đích mà nhóm đang dùng trỏ tới (agent_version_rev) được giữ.
	if _, err := db.ExecContext(ctx, `
		DELETE FROM agent_group_policy_agent_version v USING agent_group g
		WHERE g.group_id = v.group_id AND (v.version <> g.agent_version_rev OR g.deleted_at IS NOT NULL)
		  AND NOT EXISTS (SELECT 1 FROM agent_group_policy p WHERE p.group_id = v.group_id AND p.version = v.version)`); err != nil {
		return fmt.Errorf("xoá phiên bản đích của phiên bản đã xoá: %w", err)
	}
	// SKIP LOCKED: lần lưu đang chạy khoá các nội dung nó sắp trỏ tới, theo thứ tự khác với câu này. Chờ nhau thì có thể
	// deadlock, và người lưu là bên bị huỷ.
	if _, err := db.ExecContext(ctx, `
		DELETE FROM agent_policy_content WHERE digest IN (
			SELECT c.digest FROM agent_policy_content c
			WHERE c.used_at < statement_timestamp() - interval '1 day' AND c.digest <> sha256('')
			  AND NOT EXISTS (SELECT 1 FROM agent_group_list_target t WHERE t.digest = c.digest)
			FOR UPDATE SKIP LOCKED)`); err != nil {
		return fmt.Errorf("xoá nội dung policy không ai dùng: %w", err)
	}
	return nil
}

// purgePolicyHistoryOnce chạy một lượt xoá trong hạn policyPurgeTimeout. Lượt dở được lượt sau làm tiếp.
func purgePolicyHistoryOnce(ctx context.Context, db *sql.DB) error {
	ctx, cancel := context.WithTimeout(ctx, policyPurgeTimeout)
	defer cancel()
	return PurgePolicyHistory(ctx, db)
}

// runPolicyHistoryPurge xoá lịch sử policy quá hạn mỗi giờ tới khi ctx bị huỷ, lượt đầu ngay lúc khởi
// động. Lỗi chỉ ghi log; lượt sau làm lại.
func runPolicyHistoryPurge(ctx context.Context, db *sql.DB, log *slog.Logger) {
	for ctx.Err() == nil {
		if err := purgePolicyHistoryOnce(ctx, db); err != nil && ctx.Err() == nil {
			log.WarnContext(ctx, "chưa xoá được lịch sử policy quá hạn", "err", err)
		}
		_ = sleepContext(ctx, policyPurgeEvery) // Lỗi duy nhất là ctx bị huỷ, điều kiện vòng lặp đã kiểm.
	}
}
