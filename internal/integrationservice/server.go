package integrationservice

import (
	"context"
	"database/sql"
	"log/slog"
	"net"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/taxii"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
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
	// TopicHead hỏi vị trí cuối topic alert, lúc bật SIEM và gửi lại một khoảng chưa gửi;
	// nil thì không làm được hai việc đó.
	TopicHead func(context.Context) (siem.Head, error)
	// TopicRange hỏi đoạn topic của một lần gửi lại theo giờ bắt đầu từ from; nil thì không
	// gửi lại được.
	TopicRange func(ctx context.Context, from time.Time) (siem.Range, error)
	// SiemChanged báo luồng gửi rằng cấu hình SIEM vừa đổi; nil thì luồng tự đọc lại
	// sau vài giây.
	SiemChanged func()
	// ConsoleOrigin là địa chỉ Web Console (EDR_API_GATEWAY_ORIGIN): tên EHLO, Message-ID
	// và liên kết trong thư. Rỗng thì không bật được việc gửi email.
	ConsoleOrigin string
	// SmtpChanged báo vòng thăm dò rằng cấu hình máy chủ email vừa đổi; nil thì vòng tự
	// thấy ở nhịp kế.
	SmtpChanged func()
	// EmailQueued báo luồng gửi email rằng vừa nhận một lô, kèm số mục đóng ngay theo trạng
	// thái; nil thì luồng tự thấy ở nhịp kế.
	EmailQueued func(closedByState map[string]int)
	// TestPullTimeout là hạn đọc nguồn của một lần kéo thử nguồn IoC; 0 là 30 giây. Test đặt ngắn.
	TestPullTimeout time.Duration
	// IocMetrics đếm lượt kéo thử, chung với vòng kéo; nil thì không đăng ký số đo nào.
	IocMetrics *IocMetrics
	// Detection là Detection engine nhận danh sách khi Administrator áp bản kéo chờ, cùng client với vòng kéo; nil thì
	// việc áp trả UNAVAILABLE.
	Detection SourceListReceiver
	// Lifetime bị huỷ khi service bắt đầu dừng; nil là không bao giờ. Việc áp bản kéo không theo lời gọi HTTP, nên thiếu
	// nó thì tiến trình thoát giữa chừng và nguồn bị giữ tới hết hạn claim.
	Lifetime context.Context
	// StopTimeout là ngân sách của việc dừng, như IocLoopOptions.StopTimeout; 0 là 10 giây.
	StopTimeout time.Duration
}

// headTimeout là hạn hỏi broker lúc bật SIEM: broker không trả lời thì trả 503 thay vì
// giữ người dùng chờ tới hạn của HTTP.
const headTimeout = 5 * time.Second

// Server là cổng gRPC của Integration Service (06.22 mục 9.1): kiểm người gọi, gọi
// Store và đổi lỗi sang mã gRPC. Không có SQL ở đây. RPC thêm vào hợp đồng mà chưa làm thì
// rơi về UnimplementedIntegrationServiceServer, trả UNIMPLEMENTED. Các RPC máy chủ email và lịch
// sử gửi của EmailAdminService nằm ở emailAdmin, dùng chung các trường dưới đây.
type Server struct {
	integrationv1.UnimplementedIntegrationServiceServer
	store      *Store           // Nơi đọc và ghi kho.
	log        *slog.Logger     // Log của tiến trình.
	keyDir     string           // Thư mục tệp khoá.
	keyVersion string           // Tệp khoá cho bí mật mới.
	sender     siem.Sender      // Đường gửi bản thử tới SIEM.
	now        func() time.Time // Đồng hồ tiêm vào.

	topicHead  func(context.Context) (siem.Head, error)             // Vị trí cuối topic.
	topicRange func(context.Context, time.Time) (siem.Range, error) // Đoạn topic theo giờ.
	changed    func()                                               // Báo luồng gửi.

	dialer        *outbound.Dialer     // Đường nối ra ngoài, dùng cho gửi thử email.
	consoleOrigin string               // Địa chỉ Web Console; rỗng là chưa khai.
	smtpChanged   func()               // Báo vòng thăm dò.
	emailQueued   func(map[string]int) // Báo luồng gửi email.

	taxii      *taxii.Client // Đường đọc nguồn IoC, cho kéo thử.
	testSlots  chan struct{} // Chỗ của các lần kéo thử đang chạy.
	testPull   time.Duration // Hạn đọc nguồn của một lần kéo thử.
	iocMetrics *IocMetrics   // Số đo edr_ioc_source_*.

	detection SourceListReceiver // Detection engine, cho việc áp bản kéo chờ; nil là chưa khai.
	lifetime  context.Context    // Bị huỷ khi service bắt đầu dừng.
	stop      time.Duration      // Ngân sách dừng.
}

// NewServer dựng cổng gRPC trên store với options.
func NewServer(store *Store, options ServerOptions) *Server {
	dialer := outbound.NewDialer(options.Policy) // Mọi kết nối ra ngoài qua đây.
	dialer.Resolver = options.Resolver
	changed := options.SiemChanged
	if changed == nil {
		changed = func() {}
	}
	smtpChanged := options.SmtpChanged
	if smtpChanged == nil {
		smtpChanged = func() {}
	}
	testPull := options.TestPullTimeout
	if testPull == 0 {
		testPull = iocTestPull
	}
	iocMetrics := options.IocMetrics
	if iocMetrics == nil {
		iocMetrics = NewIocMetrics(nil)
	}
	lifetime := options.Lifetime
	if lifetime == nil {
		lifetime = context.Background()
	}
	stop := options.StopTimeout
	if stop == 0 {
		stop = iocStopTimeout
	}
	return &Server{
		store:      store,                    // Kho PostgreSQL của service.
		log:        options.Log,              // Chi tiết lỗi chỉ ghi ở đây, không trả cho người gọi.
		keyDir:     options.SecretKeyDir,     // Thư mục khoá, để mã hoá khoá riêng khi lưu và mở khi gửi thử.
		keyVersion: options.SecretKeyVersion, // Khoá dùng cho lần mã hoá mới.
		sender: siem.Sender{
			Dialer:       dialer,                 // Đã gắn chính sách địa chỉ.
			Hostname:     options.SyslogHostname, // Tên máy trong đầu syslog.
			CloseTimeout: options.CloseTimeout,   // 0: mặc định.
		},
		now:        options.Now,        // Đồng hồ tiêm vào, cho test.
		topicHead:  options.TopicHead,  // Hỏi cuối topic lúc bật; thiếu nó thì không bật được.
		topicRange: options.TopicRange, // Đổi khoảng giờ thành offset lúc tạo lần gửi lại.
		changed:    changed,            // Báo luồng gửi ngay sau khi lưu.

		dialer:        dialer,                // Cùng chính sách địa chỉ với đường tới SIEM.
		consoleOrigin: options.ConsoleOrigin, // Tên EHLO; điều kiện để bật email.
		smtpChanged:   smtpChanged,           // Thăm dò ngay sau khi lưu.
		emailQueued:   options.EmailQueued,   // nil: luồng gửi tự thấy ở nhịp kế.

		taxii:      taxii.NewClient(dialer, taxii.Limits{}), // Trần mặc định của mục 37.4.
		testSlots:  make(chan struct{}, iocTestSlots),       // Kéo thử chạy cùng lúc có giới hạn.
		testPull:   testPull,
		iocMetrics: iocMetrics,
		detection:  options.Detection, // Chỉ dùng khi áp bản kéo chờ.
		lifetime:   lifetime,          // Cắt việc áp bản kéo khi service dừng.
		stop:       stop,              // Việc áp được thêm một nửa, việc nhả nguồn một phần tư.
	}
}

// staleAfter là tuổi nhịp của luồng gửi mà từ đó số liệu bị coi là cũ (mục 9.1).
const staleAfter = time.Minute

// unavailable là lỗi trả ra khi kho, kiểm toán hay tệp khoá không dùng được. Chi tiết
// chỉ nằm trong log.
func unavailable(message string) error { return status.Error(codes.Unavailable, message) }

// GetOverview trả tình trạng các kết nối ra ngoài cho trang Tích hợp, không kèm địa
// chỉ hay cấu hình nào nên cả ba vai trò được xem. Số chờ và bản chờ cũ nhất lấy từ
// siem_status, do vòng theo dõi của luồng gửi ghi (mục 8).
//
// Lỗi: PERMISSION_DENIED khi actor thiếu hoặc sai, UNAVAILABLE khi không đọc được kho.
func (s *Server) GetOverview(ctx context.Context, req *integrationv1.GetOverviewRequest) (*integrationv1.GetOverviewResponse, error) {
	if _, err := requireViewer(req.GetActor()); err != nil {
		return nil, err
	}
	siemView, err := s.siemOverview(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc tình trạng tích hợp", "err", err)
		return nil, unavailable("chưa đọc được tình trạng tích hợp")
	}
	smtpView, err := s.smtpOverview(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc tình trạng tích hợp", "err", err)
		return nil, unavailable("chưa đọc được tình trạng tích hợp")
	}
	sources, err := s.iocOverview(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc tình trạng tích hợp", "err", err)
		return nil, unavailable("chưa đọc được tình trạng tích hợp")
	}
	return &integrationv1.GetOverviewResponse{Siem: siemView, Smtp: smtpView, IocSources: sources}, nil
}

// siemOverview dựng tình trạng kết nối SIEM. Trả lỗi của kho.
func (s *Server) siemOverview(ctx context.Context) (*integrationv1.SiemStatus, error) {
	config, found, err := s.store.SiemConfig(ctx)
	if err != nil {
		return nil, err
	}
	if !found {
		return &integrationv1.SiemStatus{State: integrationv1.ConnectionState_CONNECTION_STATE_NOT_CONFIGURED}, nil
	}
	progress, err := s.store.SiemStatus(ctx)
	if err != nil {
		return nil, err
	}
	gaps, err := s.store.SiemGaps(ctx)
	if err != nil {
		return nil, err
	}
	resend, resent, err := s.store.LatestResend(ctx)
	if err != nil {
		return nil, err
	}
	out := &integrationv1.SiemStatus{
		LastSentAt:    timestamp(progress.LastSentAt),  // Vắng khi chưa gửi lần nào.
		LastErrorCode: progress.LastErrorCode,          // Giữ cả sau khi đã khoẻ, kèm giờ.
		LastErrorAt:   timestamp(progress.LastErrorAt), // Vắng khi chưa lỗi lần nào.
		UpdatedAt:     timestamp(progress.UpdatedAt),   // Console ghi "cập nhật lúc".
	}
	for _, gap := range gaps {
		out.Gaps = append(out.Gaps, &integrationv1.SiemGap{
			Id:     gap.ID.String(),           // Để bấm "Gửi lại" đúng khoảng này.
			From:   timestamppb.New(gap.From), // Giờ đầu khoảng, chỉ để hiện.
			To:     timestamp(gap.To),         // Vắng khi SIEM còn đang tắt.
			Lost:   gap.Lost,                  // Topic đã xoá: không gửi lại được.
			Resent: gap.Resent,                // Đã gửi lại xong.
		})
	}
	if resent {
		out.Resend = &integrationv1.SiemResend{
			Id:        resend.ID.String(),           // Để huỷ.
			State:     resend.State,                 // running, done, cancelled hoặc failed.
			From:      timestamppb.New(resend.From), // Đầu khoảng được yêu cầu.
			To:        timestamppb.New(resend.To),   // Cuối khoảng đó.
			SentCount: uint64(resend.SentCount),     // #nosec G115 -- chỉ cộng thêm từ 0.
			SentUntil: timestamp(resend.SentUntil),  // Vắng khi chưa ghi dòng nào.
			ErrorCode: resend.ErrorCode,             // Vì sao dừng, hay đang vướng gì.
		}
	}
	// SIEM tắt thì không có gì đang hỏng, đang chờ hay cũ.
	if config.Enabled {
		out.DownSince = timestamp(progress.DownSince)
		out.PendingMessages = uint64(progress.Pending) // #nosec G115 -- hiệu hai offset đã kiểm end > next.
		out.OldestPendingAt = timestamp(progress.OldestPending)
		// Nhịp muộn hơn trong hai mốc: vừa bật mà luồng chưa kịp ghi thì chưa phải số cũ.
		beat := progress.UpdatedAt.Time
		if progress.EnabledAt.Time.After(beat) {
			beat = progress.EnabledAt.Time
		}
		out.Stale = !beat.IsZero() && s.now().Sub(beat) > staleAfter
	}
	switch {
	case !s.secretReadable(config):
		out.State = integrationv1.ConnectionState_CONNECTION_STATE_SECRET_REQUIRED
	case !config.Enabled:
		out.State = integrationv1.ConnectionState_CONNECTION_STATE_DISABLED
	// Luồng chưa áp lần bật này thì kết nối (nếu có) không phải của nó. Vòng theo dõi thấy kẹt
	// thì không được nói "đang gửi" dù kết nối còn mở; lý do nằm ở last_error_code.
	case progress.Connected && progress.AppliedCurrent && progress.Fault == "":
		out.State = integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED
	default:
		out.State = integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING
	}
	return out, nil
}

// timestamp đổi giờ đọc từ kho sang Protobuf; NULL trong kho là trường vắng.
func timestamp(at sql.NullTime) *timestamppb.Timestamp {
	if !at.Valid {
		return nil
	}
	return timestamppb.New(at.Time)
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
// thiếu: phải là một trong ba vai trò, có ID tài khoản và IP hợp lệ. Tình trạng kết nối
// không mang dữ liệu của Máy nào nên không xét nhóm. Trả PERMISSION_DENIED khi sai.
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

// requireAdmin như requireViewer nhưng chỉ cho Administrator có phạm vi toàn bộ nhóm: xem và
// sửa cấu hình, gửi bản thử, gửi lại. Đích SIEM nhận cảnh báo của mọi nhóm, nên người chỉ được
// cấp vài nhóm mà đổi được đích thì đọc được cảnh báo của nhóm khác; cùng luật với
// groups.write (LLD 9.3 Đ13).
//
// Lần bị Identity & Access từ chối theo vai trò đã được nó ghi kiểm toán, phép kiểm vai trò ở
// đây chỉ là lớp thứ hai. Phạm vi nhóm thì chỉ kiểm ở đây, như các cấu hình chung khác.
//
// Hai lời từ chối quyền mang reason FORBIDDEN để API Gateway trả 403; thiếu danh tính là lỗi
// triển khai nên không mang, và Gateway trả 503.
func requireAdmin(actor *am.AdminActor) (caller, error) {
	who, err := requireViewer(actor)
	switch {
	case err != nil:
	case actor.GetRole() != auth.RoleAdministrator:
		err = rpcerr.New(codes.PermissionDenied, contract.Domain, auth.Forbidden, "chỉ Administrator được cấu hình tích hợp")
	case !actor.GetAllGroups():
		err = rpcerr.New(codes.PermissionDenied, contract.Domain, auth.Forbidden, "cấu hình tích hợp cần phạm vi toàn bộ nhóm")
	}
	return who, err
}
