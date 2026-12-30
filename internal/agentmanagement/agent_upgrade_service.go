package agentmanagement

// AgentUpgradeService (06.21 mục 12.3): phần cho trang chọn phiên bản Agent đích. Báo cáo tiến độ nằm ở
// agent_upgrade_report.go, Thử lại ở agent_upgrade_retry.go. Tự ngừng và mở khoá chưa có.

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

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
	log      *slog.Logger    // Chi tiết lỗi kho chỉ nằm ở đây.
	metrics  *UpgradeMetrics // Đếm kết quả và báo cáo bị bỏ; nil thì không đếm.
}

// ListAgentVersions trả mọi phiên bản Agent chọn được trong danh mục và mọi phiên bản đang ngừng, cao nhất trước. Phiên
// bản đang ngừng mà gói đã xoá vẫn có mặt, với available là false. Danh sách không theo phạm vi nhóm: kho gói và việc
// ngừng là của cả server.
//
// Tham số req mang người xem do API Gateway chuyển sang. Lỗi: PERMISSION_DENIED khi không phải một trong ba vai trò,
// UNAVAILABLE khi không đọc được kho.
func (s *agentUpgradeService) ListAgentVersions(ctx context.Context, req *am.ListAgentVersionsRequest) (*am.ListAgentVersionsResponse, error) {
	if _, _, err := authorizeCommand(ctx, req.GetActor(), commandReaders); err != nil { // Ba vai trò, như packages.read.
		return nil, err
	}
	versions, err := readAgentVersions(ctx, s.db)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc các phiên bản Agent", "err", err)
		return nil, adminUnavailable()
	}
	return &am.ListAgentVersionsResponse{Versions: versions}, nil
}

// readAgentVersions ghép danh mục gói loại agent với các lần ngừng đang mở, so phiên bản theo từng số. Trả lỗi database.
func readAgentVersions(ctx context.Context, db *sql.DB) ([]*am.AgentVersionSummary, error) {
	// CHECK của cả hai bảng bắt version là ba số, nên đổi sang mảng số không lỗi được.
	rows, err := db.QueryContext(ctx, `
		SELECT version, c.version IS NOT NULL, h.halt_id, h.halted_at, COALESCE(h.failed, 0), COALESCE(h.tried, 0)
		FROM (SELECT version FROM package_catalog WHERE kind = 'agent') c
		FULL JOIN (SELECT version, halt_id, halted_at, failed, tried FROM agent_version_halt WHERE resumed_at IS NULL) h USING (version)
		ORDER BY string_to_array(version, '.')::int[] DESC`)
	if err != nil {
		return nil, fmt.Errorf("đọc danh mục và các lần ngừng: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []*am.AgentVersionSummary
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
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("duyệt các phiên bản Agent: %w", err)
	}
	return out, nil
}
