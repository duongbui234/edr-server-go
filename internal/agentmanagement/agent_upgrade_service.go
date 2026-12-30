package agentmanagement

// AgentUpgradeService (06.21 mục 12.3): phần cho trang chọn phiên bản Agent đích và trang Gói cập nhật. Báo cáo tiến độ nằm ở
// agent_upgrade_report.go, Thử lại ở agent_upgrade_retry.go, ngừng và cho chạy tiếp ở upgrade_halt.go, danh sách Máy lỗi ở
// upgrade_failures.go, khoá và mở khoá sau khôi phục ở upgrade_lock.go.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// agentUpgradeService phục vụ AgentUpgradeService. Quyền gọi (ReportUpgrade cho Agent Gateway, phần còn lại cho API
// Gateway) nằm ở RPCPolicy trong NewGRPCServer.
type agentUpgradeService struct {
	am.UnimplementedAgentUpgradeServiceServer
	db       *sql.DB         // Pool role runtime của Agent Management.
	audit    *audit.Recorder // Kiểm toán của Thử lại nằm cùng giao dịch: không ghi được thì không làm.
	downlink *kgo.Client     // Gợi ý "policy đổi" sau khi Thử lại; nil thì Agent nhận ở lần đối chiếu 60 giây.
	notices  *PolicyNotices  // Gợi ý "policy đổi" cho cả nhóm sau khi cho chạy tiếp hay mở khoá; nil thì như trên.
	gate     treeGate        // Hàng chờ sửa cây nhóm, chung với policyService; mở khoá giữ khoá cây.
	log      *slog.Logger    // Chi tiết lỗi kho chỉ nằm ở đây.
	metrics  *UpgradeMetrics // Đếm kết quả và báo cáo bị bỏ; nil thì không đếm.
}

// ListAgentVersions trả mọi phiên bản Agent chọn được trong danh mục và mọi phiên bản đang ngừng, cao nhất trước, kèm khoá sau
// khôi phục khi đang khoá. Phiên bản đang ngừng mà gói đã xoá vẫn có mặt, với available là false. Danh sách phiên bản và bộ đếm
// tự ngừng là của cả server; số nhóm và số Máy chỉ trong phạm vi người xem. Người mở được khoá còn nhận từng đích cùng chuỗi
// băm của chúng, đọc chung một ảnh chụp với dòng khoá (06.21 mục 10.1).
//
// Tham số req mang người xem do API Gateway chuyển sang. Lỗi: PERMISSION_DENIED khi không phải một trong ba vai trò,
// UNAVAILABLE khi không đọc được kho.
func (s *agentUpgradeService) ListAgentVersions(ctx context.Context, req *am.ListAgentVersionsRequest) (*am.ListAgentVersionsResponse, error) {
	scope, _, err := authorizeCommand(ctx, req.GetActor(), commandReaders) // Ba vai trò, như packages.read.
	if err != nil {
		return nil, err
	}
	out := &am.ListAgentVersionsResponse{}
	err = readSnapshot(ctx, s.db, func(tx *sql.Tx) error {
		if out.Versions, err = readAgentVersions(ctx, tx, scope); err != nil {
			return err
		}
		out.Lock, err = readUpgradeLock(ctx, tx, managesAllUpgrades(req.GetActor(), scope))
		return err
	})
	if err != nil {
		s.log.ErrorContext(ctx, "đọc các phiên bản Agent", "err", err)
		return nil, adminUnavailable()
	}
	return out, nil
}

// readAgentVersions ghép danh mục gói loại agent với các lần ngừng đang mở, so phiên bản theo từng số, rồi điền số nhóm, số Máy,
// bộ đếm tự ngừng và lần cho chạy tiếp gần nhất của từng phiên bản.
//
// Tham số:
//   - tx:    ảnh chụp chung của cả phản hồi.
//   - scope: phạm vi người xem; chỉ lọc số nhóm và số Máy.
//
// Trả lỗi database.
func readAgentVersions(ctx context.Context, tx *sql.Tx, scope adminScope) ([]*am.AgentVersionSummary, error) {
	// CHECK của cả hai bảng bắt version là ba số, nên đổi sang mảng số không lỗi được.
	rows, err := tx.QueryContext(ctx, `
		SELECT version, c.version IS NOT NULL, h.halt_id, h.halted_at, COALESCE(h.failed, 0), COALESCE(h.tried, 0)
		FROM (SELECT version FROM package_catalog WHERE kind = 'agent') c
		FULL JOIN (SELECT version, halt_id, halted_at, failed, tried FROM agent_version_halt WHERE resumed_at IS NULL) h USING (version)
		ORDER BY string_to_array(version, '.')::int[] DESC`)
	if err != nil {
		return nil, fmt.Errorf("đọc danh mục và các lần ngừng: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*am.AgentVersionSummary
	byVersion := map[string]*am.AgentVersionSummary{}
	for rows.Next() {
		item := &am.AgentVersionSummary{}
		var haltID sql.NullString
		var haltedAt sql.NullTime
		var failed, tried uint32
		if err := rows.Scan(&item.Version, &item.Available, &haltID, &haltedAt, &failed, &tried); err != nil {
			return nil, fmt.Errorf("đọc một phiên bản Agent: %w", err)
		}
		if haltID.Valid {
			item.Halt = &am.AgentVersionHalt{
				HaltId:   haltID.String,                  // Gửi lại khi cho chạy tiếp.
				HaltedAt: timestamppb.New(haltedAt.Time), // Lúc ngừng.
				Failed:   failed,                         // Số Máy lỗi lúc ngừng.
				Tried:    tried,                          // Số Máy đã có kết quả lúc ngừng.
			}
		}
		out = append(out, item)
		byVersion[item.Version] = item
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, fmt.Errorf("duyệt các phiên bản Agent: %w", err)
	}
	for _, fill := range []func(context.Context, *sql.Tx, adminScope, map[string]*am.AgentVersionSummary) error{
		countVersionGroups, countVersionMachines, countRecentResults, readResumedBy,
	} {
		if err := fill(ctx, tx, scope, byVersion); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// eachVersionRow chạy query rồi gọi use cho từng dòng. Trả lỗi database, gắn với what để log nói việc đang làm dở.
func eachVersionRow(ctx context.Context, tx *sql.Tx, what string, use func(scan func(...any) error) error, query string, args ...any) error {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		if err := use(rows.Scan); err != nil {
			return fmt.Errorf("%s: %w", what, err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}

// countVersionGroups điền số nhóm trong phạm vi đang lấy mỗi phiên bản làm đích, kể cả đích theo nhóm cha.
func countVersionGroups(ctx context.Context, tx *sql.Tx, scope adminScope, versions map[string]*am.AgentVersionSummary) error {
	return eachVersionRow(ctx, tx, "đếm nhóm theo phiên bản đích", func(scan func(...any) error) error {
		var version string
		var groups uint32
		if err := scan(&version, &groups); err != nil {
			return err
		}
		if item := versions[version]; item != nil {
			item.Groups = groups
		}
		return nil
	}, `
		SELECT t.target, count(*) FROM agent_group_version_target t
		JOIN agent_group g ON g.group_id = t.group_id AND g.deleted_at IS NULL
		WHERE t.target IS NOT NULL AND ($1 OR t.group_id = ANY($2::uuid[]))
		GROUP BY t.target`, scope.all, scope.groups)
}

// countVersionMachines điền số Máy trong phạm vi theo trạng thái nâng cấp, ở mỗi phiên bản là đích của nhóm chứa Máy. Cùng câu
// tính trạng thái với trang Máy và trang Nhóm. Phiên bản không Máy nào để trống.
func countVersionMachines(ctx context.Context, tx *sql.Tx, scope adminScope, versions map[string]*am.AgentVersionSummary) error {
	return eachVersionRow(ctx, tx, "đếm Máy theo phiên bản đích", func(scan func(...any) error) error {
		var version, state string
		var count uint32
		if err := scan(&version, &state, &count); err != nil {
			return err
		}
		if item := versions[version]; item != nil {
			if item.Counts == nil {
				item.Counts = &am.UpgradeCounts{}
			}
			setUpgradeCount(item.Counts, state, count)
		}
		return nil
	}, `
		SELECT vt.target, up.state, count(*)
		FROM agent a`+upgradeStateJoin+`
		WHERE a.lifecycle IN ('active', 'lost') AND vt.target IS NOT NULL AND ($1 OR a.group_id = ANY($2::uuid[]))
		GROUP BY vt.target, up.state`, scope.all, scope.groups)
}

// countRecentResults điền bộ đếm tự ngừng trên mọi nhóm, đúng câu mà vòng quét dùng để ngừng.
func countRecentResults(ctx context.Context, tx *sql.Tx, _ adminScope, versions map[string]*am.AgentVersionSummary) error {
	return eachVersionRow(ctx, tx, "đếm kết quả 24 giờ", func(scan func(...any) error) error {
		var version string
		var failed, tried uint32
		if err := scan(&version, &failed, &tried); err != nil {
			return err
		}
		if item := versions[version]; item != nil {
			item.RecentFailed, item.RecentTried = failed, tried
		}
		return nil
	}, recentUpgradeResults)
}

// readResumedBy điền lần cho chạy tiếp gần nhất của mỗi phiên bản.
func readResumedBy(ctx context.Context, tx *sql.Tx, _ adminScope, versions map[string]*am.AgentVersionSummary) error {
	return eachVersionRow(ctx, tx, "đọc lần cho chạy tiếp", func(scan func(...any) error) error {
		var version, name string
		var at time.Time
		if err := scan(&version, &at, &name); err != nil {
			return err
		}
		if item := versions[version]; item != nil {
			item.ResumedAt, item.ResumedByName = timestamppb.New(at), name
		}
		return nil
	}, `
		SELECT DISTINCT ON (version) version, resumed_at, resumed_by_name
		FROM agent_version_halt WHERE resumed_at IS NOT NULL
		ORDER BY version, resumed_at DESC`)
}
