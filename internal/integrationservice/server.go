package integrationservice

import (
	"context"
	"log/slog"
	"net/netip"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
)

// Server là cổng gRPC của Integration Service (06.22 mục 9.1): kiểm người gọi, gọi
// Store và đổi lỗi sang mã gRPC. Không có SQL ở đây. Các RPC của cấu hình, bản thử
// và gửi lại chưa làm nên rơi về UnimplementedIntegrationServiceServer, trả
// UNIMPLEMENTED.
type Server struct {
	integrationv1.UnimplementedIntegrationServiceServer
	store *Store       // Nơi đọc kho.
	log   *slog.Logger // Ghi chi tiết lỗi kho, vì phản hồi gRPC chỉ mang câu chung.
}

// NewServer dựng cổng gRPC trên store, ghi lỗi vào log của tiến trình.
func NewServer(store *Store, log *slog.Logger) *Server {
	return &Server{store: store, log: log}
}

// GetOverview trả tình trạng các kết nối ra ngoài cho trang Tích hợp, không kèm địa
// chỉ hay cấu hình nào nên cả ba vai trò được xem. Bản này mới đọc được trường hợp
// chưa khai SIEM.
//
// Lỗi: PERMISSION_DENIED khi actor thiếu hoặc sai, UNAVAILABLE khi không đọc được
// kho, UNIMPLEMENTED khi kho đã có cấu hình SIEM.
func (s *Server) GetOverview(ctx context.Context, req *integrationv1.GetOverviewRequest) (*integrationv1.GetOverviewResponse, error) {
	if err := requireViewer(req.GetActor()); err != nil {
		return nil, err
	}
	configured, err := s.store.SiemConfigured(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc tình trạng tích hợp", "err", err)
		return nil, status.Error(codes.Unavailable, "chưa đọc được tình trạng tích hợp") // Chi tiết lỗi kho chỉ nằm trong log.
	}
	if configured {
		// Chỉ xảy ra khi bản mới hơn đã lưu cấu hình rồi bị hạ về bản này. Báo lỗi để
		// Console nói "không lấy được tình trạng", thay vì nói sai là chưa khai.
		s.log.ErrorContext(ctx, "kho đã có cấu hình SIEM mà bản này chưa đọc được tình trạng")
		return nil, status.Error(codes.Unimplemented, "bản này chưa đọc được tình trạng của SIEM đã khai")
	}
	return &integrationv1.GetOverviewResponse{
		Siem: &integrationv1.SiemStatus{State: integrationv1.ConnectionState_CONNECTION_STATE_NOT_CONFIGURED},
	}, nil
}

// requireViewer kiểm lại người gọi mà API Gateway đã xác thực, phòng khi Gateway gắn
// thiếu: phải là một trong ba vai trò, có ID tài khoản và IP hợp lệ. Trang Tích hợp
// không theo phạm vi nhóm nên không xét nhóm. Trả PERMISSION_DENIED khi sai.
func requireViewer(actor *am.AdminActor) error {
	denied := status.Error(codes.PermissionDenied, "thiếu danh tính đã xác thực")
	switch actor.GetRole() {
	case auth.RoleAdministrator, auth.RoleSOCAnalyst, auth.RoleReadOnly:
	default:
		return denied
	}
	id, idErr := uuid.Parse(actor.GetUserId())
	ip, ipErr := netip.ParseAddr(actor.GetIp())
	// Zone ("%eth0") chỉ có ở địa chỉ link-local; IP của người dùng qua Gateway không mang nó.
	if idErr != nil || id == uuid.Nil || ipErr != nil || ip.Zone() != "" {
		return denied
	}
	return nil
}
