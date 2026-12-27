package integrationservice

import (
	"context"
	"log/slog"
	"net"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
)

// ServerOptions là những thứ cổng gRPC cần ngoài kho.
type ServerOptions struct {
	Log              *slog.Logger     // Ghi chi tiết lỗi, vì phản hồi gRPC chỉ mang câu chung.
	SecretKeyDir     string           // Thư mục tệp khoá mã hoá bí mật.
	SecretKeyVersion string           // Tệp khoá dùng để mã hoá bí mật mới.
	Policy           outbound.Policy  // Địa chỉ nào được nối ra ngoài.
	SyslogHostname   string           // HOSTNAME trong đầu syslog của mọi dòng gửi đi.
	Now              func() time.Time // Đồng hồ: hạn chứng chỉ lúc lưu và giờ ghi vào dòng gửi.
	// CloseTimeout là hạn chờ SIEM đóng kết nối sau một bản thử; 0 là 10 giây.
	CloseTimeout time.Duration
	// Resolver phân giải tên đích lúc nối; nil là của hệ thống. Test truyền DNS giả.
	Resolver *net.Resolver
}

// Server là cổng gRPC của Integration Service (06.22 mục 9.1): kiểm người gọi, gọi
// Store và đổi lỗi sang mã gRPC. Không có SQL ở đây. Hai RPC gửi lại chưa làm nên rơi
// về UnimplementedIntegrationServiceServer, trả UNIMPLEMENTED.
type Server struct {
	integrationv1.UnimplementedIntegrationServiceServer
	store      *Store           // Nơi đọc và ghi kho.
	log        *slog.Logger     // Log của tiến trình.
	keyDir     string           // Thư mục tệp khoá.
	keyVersion string           // Tệp khoá cho bí mật mới.
	sender     siem.Sender      // Đường gửi bản thử tới SIEM.
	now        func() time.Time // Đồng hồ tiêm vào.
}

// NewServer dựng cổng gRPC trên store với options.
func NewServer(store *Store, options ServerOptions) *Server {
	dialer := outbound.NewDialer(options.Policy) // Mọi kết nối ra ngoài qua đây.
	dialer.Resolver = options.Resolver
	return &Server{
		store:      store,
		log:        options.Log,
		keyDir:     options.SecretKeyDir,
		keyVersion: options.SecretKeyVersion,
		sender: siem.Sender{
			Dialer:       dialer,                 // Đã gắn chính sách địa chỉ.
			Hostname:     options.SyslogHostname, // Tên máy trong đầu syslog.
			CloseTimeout: options.CloseTimeout,   // 0: mặc định.
		},
		now: options.Now,
	}
}

// unavailable là lỗi trả ra khi kho, kiểm toán hay tệp khoá không dùng được. Chi tiết
// chỉ nằm trong log.
func unavailable(message string) error { return status.Error(codes.Unavailable, message) }

// GetOverview trả tình trạng các kết nối ra ngoài cho trang Tích hợp, không kèm địa
// chỉ hay cấu hình nào nên cả ba vai trò được xem. Bản này chưa có luồng gửi, nên SIEM
// đã khai là "đang tắt" hoặc "phải nạp lại khoá".
//
// Lỗi: PERMISSION_DENIED khi actor thiếu hoặc sai, UNAVAILABLE khi không đọc được
// kho, UNIMPLEMENTED khi kho ghi SIEM đang bật.
func (s *Server) GetOverview(ctx context.Context, req *integrationv1.GetOverviewRequest) (*integrationv1.GetOverviewResponse, error) {
	if _, err := requireViewer(req.GetActor()); err != nil {
		return nil, err
	}
	config, found, err := s.store.SiemConfig(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc tình trạng tích hợp", "err", err)
		return nil, unavailable("chưa đọc được tình trạng tích hợp")
	}
	state := integrationv1.ConnectionState_CONNECTION_STATE_NOT_CONFIGURED
	switch {
	case !found:
	case config.Enabled:
		// Chỉ xảy ra khi bản mới hơn đã bật gửi rồi bị hạ về bản này. Báo lỗi để Console
		// nói "không lấy được tình trạng", thay vì nói sai là đang tắt.
		s.log.ErrorContext(ctx, "kho ghi SIEM đang bật mà bản này chưa có luồng gửi")
		return nil, status.Error(codes.Unimplemented, "bản này chưa đọc được tình trạng của SIEM đang bật")
	case !s.secretReadable(config):
		state = integrationv1.ConnectionState_CONNECTION_STATE_SECRET_REQUIRED
	default:
		state = integrationv1.ConnectionState_CONNECTION_STATE_DISABLED
	}
	return &integrationv1.GetOverviewResponse{Siem: &integrationv1.SiemStatus{State: state}}, nil
}

// secretReadable cho biết khoá đã lưu còn mở được hay không. Không có khoá nào thì
// tính là được: không có gì phải nạp lại.
func (s *Server) secretReadable(config siemConfig) bool {
	if config.KeySealed == nil {
		return true
	}
	key, err := openClientKey(s.keyDir, config)
	clear(key) // Chỉ cần biết mở được, không dùng khoá.
	return err == nil
}

// caller là người gọi đã qua kiểm, dùng cho kiểm toán và cột updated_by.
type caller struct {
	id uuid.UUID  // ID tài khoản.
	ip netip.Addr // IP người dùng mà API Gateway quan sát.
}

// requireViewer kiểm lại người gọi mà API Gateway đã xác thực, phòng khi Gateway gắn
// thiếu: phải là một trong ba vai trò, có ID tài khoản và IP hợp lệ. Trang Tích hợp
// không theo phạm vi nhóm nên không xét nhóm. Trả PERMISSION_DENIED khi sai.
func requireViewer(actor *am.AdminActor) (caller, error) {
	denied := status.Error(codes.PermissionDenied, "thiếu danh tính đã xác thực")
	switch actor.GetRole() {
	case auth.RoleAdministrator, auth.RoleSOCAnalyst, auth.RoleReadOnly:
	default:
		return caller{}, denied
	}
	id, idErr := uuid.Parse(actor.GetUserId())
	ip, ipErr := netip.ParseAddr(actor.GetIp())
	// Zone ("%eth0") chỉ có ở địa chỉ link-local; IP của người dùng qua Gateway không mang nó.
	if idErr != nil || id == uuid.Nil || ipErr != nil || ip.Zone() != "" {
		return caller{}, denied
	}
	return caller{id: id, ip: ip}, nil
}

// requireAdmin như requireViewer nhưng chỉ cho Administrator: xem và sửa cấu hình,
// gửi bản thử. Lần bị Identity & Access từ chối đã được nó ghi kiểm toán; phép kiểm ở
// đây chỉ là lớp thứ hai.
func requireAdmin(actor *am.AdminActor) (caller, error) {
	who, err := requireViewer(actor)
	if err == nil && actor.GetRole() != auth.RoleAdministrator {
		err = status.Error(codes.PermissionDenied, "chỉ Administrator được cấu hình tích hợp")
	}
	return who, err
}
