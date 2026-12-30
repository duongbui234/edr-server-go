package agentmanagement

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	healthpb "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	enrollv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// ServerOptions là phần cấu hình của gRPC nội bộ Agent Management.
type ServerOptions struct {
	// Downlink phát gợi ý sau commit; lab không dựng Kafka có thể để nil.
	Downlink *kgo.Client
	// PolicyNotices phát gợi ý "policy đổi" ở vòng nền; bên gọi chạy Run của nó.
	// nil thì Agent chỉ nhận policy ở lần đối chiếu 60 giây.
	PolicyNotices *PolicyNotices
	// AgentCertTTL: hạn chứng chỉ agent cấp lúc Enroll. 04.3 mục 9.7: 10 năm;
	// đặt ngắn hơn để thử chứng chỉ hết hạn (06.11).
	AgentCertTTL time.Duration
	// Log: logger của service. Không ghi token hay khoá vào đây.
	Log *slog.Logger
	// Audit dùng chung bộ đếm báo lỗi kiểm toán của tiến trình.
	Audit *audit.Recorder
	// UninstallSecrets mã hoá bí mật Agent trước khi ghi PostgreSQL.
	UninstallSecrets *UninstallSecrets
	// RejectedObservations đếm giờ quan sát do Gateway gửi sai hoặc thiếu.
	RejectedObservations prometheus.Counter
	// PresenceNow là đồng hồ của Agent Management: phép chiếu trạng thái Máy, giờ
	// tạo, gửi và hạn của lệnh (LLD 9.3). Mặc định là time.Now.
	PresenceNow func() time.Time
	// LostAfter là thời gian offline trước khi báo mất liên lạc lâu. 0 nghĩa
	// là dùng mặc định 30 ngày; cấu hình EDR_* không bao giờ truyền 0 vì Run
	// đã từ chối giá trị không dương.
	LostAfter time.Duration
	// RevocationEvidence đếm kết quả đường dự phòng thu hồi khẩn cấp.
	RevocationEvidence *prometheus.CounterVec
	// UnrecognizedSessions đếm lần mở phiên bị từ chối vì server không nhận ra Agent, xem NewUnrecognizedSessions; lab dựng
	// gRPC riêng có thể để nil.
	UnrecognizedSessions *prometheus.CounterVec
	// CommandMetrics đếm lệnh kết thúc vì có lệnh mới, bị huỷ, bị thu hồi hoặc thay
	// bản cài; lab dựng gRPC riêng có thể để nil.
	CommandMetrics *CommandMetrics
	// PolicyMetrics đếm báo cáo policy sai và đo thời gian Agent áp policy; lab
	// dựng gRPC riêng có thể để nil.
	PolicyMetrics *PolicyMetrics
	// UpgradeMetrics đếm kết quả nâng cấp Agent và báo cáo nâng cấp sai khuôn; lab dựng gRPC riêng có thể để nil.
	UpgradeMetrics *UpgradeMetrics
	// GatewayContact ghi mỗi lần trả lời được danh sách thu hồi cho Agent Gateway; UpgradeSweeper của cùng tiến trình đọc.
	// nil khi không chạy vòng quét đó.
	GatewayContact *GatewayContact
	// PackageUses cho biết phiên bản nào trong kho gói đang được dùng, nên không xoá được (06.20 mục 8.2).
	// nil là đọc phiên bản đang làm đích của các nhóm (06.21 mục 6.4) và bộ nhận diện đang thử, đang phát hành hay đang giữ
	// để quay lại (06.20 mục 29). Test của phép đua truyền hàm riêng.
	PackageUses PackageUses
	// UpgradeJitter là khoảng chờ ngẫu nhiên ghi vào nội dung phiên bản đích (06.21 mục 17); 0 là Agent tải ngay. Phải
	// bằng giá trị đã đưa cho RepairGroupTree, nếu không thì mỗi lần sửa cây lại đổi nội dung của mọi nhóm.
	UpgradeJitter time.Duration
	// ContentJitter là khoảng chờ ngẫu nhiên ghi vào nội dung mỗi lần phát hành bộ nhận diện (06.20 mục 35); 0 là Agent tải
	// ngay. Đổi thì chỉ các lần phát hành sau dùng giá trị mới.
	ContentJitter time.Duration
	// ContentMetrics đếm lần xin nạp bị từ chối và phần Status bất thường của bộ nhận diện; lab dựng gRPC riêng có thể để nil.
	ContentMetrics *ContentMetrics
}

// NewGRPCServer tạo gRPC server mTLS của Agent Management: đường Agent, quản
// trị và đường lệnh. Các RPC của Agent, FetchCommands và health.Check chỉ nhận
// cuộc gọi từ Agent Gateway.
//
// Tham số:
//   - db:       database của Agent Management, đã chạy migration.
//   - ca:       Agent CA đã mở, dùng để ký chứng chỉ Agent.
//   - identity: cặp khoá của Agent Management và Internal CA công khai.
//   - opts:     hạn chứng chỉ Agent, logger.
//
// Trả server chưa lắng nghe; phía gọi gọi Serve(listener) và Stop/GracefulStop.
func NewGRPCServer(db *sql.DB, ca *CA, identity *mtls.Identity, opts ServerOptions) *grpc.Server {
	if opts.PresenceNow == nil {
		opts.PresenceNow = time.Now
	}
	if opts.LostAfter == 0 {
		opts.LostAfter = 30 * 24 * time.Hour
	}
	if opts.PackageUses == nil {
		opts.PackageUses = packageUsesNow
	}
	if opts.Audit == nil {
		// Lab tích hợp dựng gRPC riêng bằng logger, ngoài khung chạy app.
		opts.Audit = audit.New("agent-management", opts.Log, prometheus.NewRegistry())
	}
	// API Gateway là bên gọi nội bộ cho các RPC quản trị. Cho bắt tay mTLS
	// nhưng các RPC của Agent chỉ nằm trong quyền của Agent Gateway. Detection
	// engine và Event Search (worker xuất tệp) chỉ được gọi đúng một RPC đọc phạm vi
	// bị chặn; Alert Management chỉ được đọc danh sách nhóm; Update Service chỉ được
	// báo danh mục gói và xin xoá một phiên bản.
	policy := mtls.RPCPolicy{
		amv1.AgentAdministrationService_GetUplinkHolds_FullMethodName:             {mtls.APIGateway, mtls.DetectionEngine, mtls.EventSearch}, // Bên đọc kho cần ảnh chụp trước mỗi lượt.
		amv1.AgentAdministrationService_EmergencyRevokeCertificate_FullMethodName: {mtls.APIGateway},
		amv1.AgentAdministrationService_ListEnrollmentRequests_FullMethodName:     {mtls.APIGateway},
		amv1.AgentAdministrationService_GetEnrollmentRequest_FullMethodName:       {mtls.APIGateway},
		amv1.AgentAdministrationService_ApproveEnrollmentRequest_FullMethodName:   {mtls.APIGateway},
		amv1.AgentAdministrationService_RejectEnrollmentRequest_FullMethodName:    {mtls.APIGateway},
		amv1.AgentAdministrationService_ListMachines_FullMethodName:               {mtls.APIGateway},
		amv1.AgentAdministrationService_GetMachine_FullMethodName:                 {mtls.APIGateway},
		amv1.AgentAdministrationService_GetConnectionIps_FullMethodName:           {mtls.APIGateway}, // IP kết nối cho chi tiết cảnh báo.
		amv1.AgentAdministrationService_GetReceiveGapCounts_FullMethodName:        {mtls.APIGateway}, // Chỉ Gateway gửi phạm vi đã xác thực.
		amv1.AgentAdministrationService_ListAgentGroups_FullMethodName:            {mtls.APIGateway},
		amv1.AgentAdministrationService_CreateAgentGroup_FullMethodName:           {mtls.APIGateway},
		amv1.AgentAdministrationService_ListEnrollmentTokens_FullMethodName:       {mtls.APIGateway},
		amv1.AgentAdministrationService_CreateEnrollmentToken_FullMethodName:      {mtls.APIGateway},
		amv1.AgentAdministrationService_RevokeEnrollmentToken_FullMethodName:      {mtls.APIGateway},
		amv1.AgentManagementService_Enroll_FullMethodName:                         {mtls.AgentGateway},
		amv1.AgentManagementService_ClassifyEnrollment_FullMethodName:             {mtls.AgentGateway},
		amv1.AgentManagementService_OpenSession_FullMethodName:                    {mtls.AgentGateway},
		amv1.AgentManagementService_CheckSessions_FullMethodName:                  {mtls.AgentGateway},
		amv1.AgentManagementService_GetUninstallSecret_FullMethodName:             {mtls.AgentGateway},
		amv1.AgentManagementService_ReportUninstallSecret_FullMethodName:          {mtls.AgentGateway},
		amv1.AgentManagementService_ListRevokedCertificates_FullMethodName:        {mtls.AgentGateway},
		amv1.AgentManagementService_ReserveUplink_FullMethodName:                  {mtls.AgentGateway}, // Giữ chỗ lô trước khi ghi bus (06.1).
		amv1.AgentManagementService_CommitUplink_FullMethodName:                   {mtls.AgentGateway}, // Dời mốc sau khi bus xác nhận (06.1).
		amv1.AgentManagementService_DeclareGap_FullMethodName:                     {mtls.AgentGateway}, // Ghi khoảng Agent đã bỏ, dời mốc (06.1).
		amv1.AgentCommandService_FetchCommands_FullMethodName:                     {mtls.AgentGateway}, // Chỉ nơi đang giữ phiên được lấy lệnh (LLD 9.3 mục 6.3).
		amv1.AgentCommandService_CreateScanCommands_FullMethodName:                {mtls.APIGateway},
		amv1.AgentCommandService_ListCommands_FullMethodName:                      {mtls.APIGateway},
		amv1.AgentCommandService_GetCommand_FullMethodName:                        {mtls.APIGateway},
		amv1.AgentCommandService_CancelCommand_FullMethodName:                     {mtls.APIGateway},
		amv1.AgentPolicyService_FetchPolicy_FullMethodName:                        {mtls.AgentGateway}, // Chỉ nơi đang giữ phiên được lấy policy (LLD 9.3 mục 23.2).
		amv1.AgentPolicyService_ReportPolicy_FullMethodName:                       {mtls.AgentGateway},
		amv1.AgentPolicyService_GetGroupTree_FullMethodName:                       {mtls.APIGateway},
		amv1.AgentPolicyService_ResolveGroupFilter_FullMethodName:                 {mtls.APIGateway},
		amv1.AgentPolicyService_RenameAgentGroup_FullMethodName:                   {mtls.APIGateway},
		amv1.AgentPolicyService_MoveAgentGroup_FullMethodName:                     {mtls.APIGateway},
		amv1.AgentPolicyService_DeleteAgentGroup_FullMethodName:                   {mtls.APIGateway},
		amv1.AgentPolicyService_MoveMachines_FullMethodName:                       {mtls.APIGateway},
		amv1.AgentPolicyService_GetGroupPolicy_FullMethodName:                     {mtls.APIGateway},
		amv1.AgentPolicyService_SaveGroupPolicy_FullMethodName:                    {mtls.APIGateway},
		amv1.AgentPolicyService_ListPolicyVersions_FullMethodName:                 {mtls.APIGateway},
		amv1.AgentPolicyService_GetPolicyVersion_FullMethodName:                   {mtls.APIGateway},
		amv1.AgentPolicyService_RestorePolicyVersion_FullMethodName:               {mtls.APIGateway},
		amv1.AgentQuarantineService_ListQuarantineItems_FullMethodName:            {mtls.APIGateway}, // Tệp cách ly và ngoại lệ (LLD 9.4 mục 8.3).
		amv1.AgentQuarantineService_RestoreQuarantineItem_FullMethodName:          {mtls.APIGateway},
		amv1.AgentQuarantineService_ListFileExceptions_FullMethodName:             {mtls.APIGateway},
		amv1.AgentQuarantineService_RemoveFileException_FullMethodName:            {mtls.APIGateway},
		amv1.AgentLifecycleService_UnenrollAgent_FullMethodName:                   {mtls.APIGateway}, // LLD 9.7 mục 8.3.
		amv1.AgentLifecycleService_IssueUninstallCode_FullMethodName:              {mtls.APIGateway},
		amv1.AgentLifecycleService_RotateUninstallSecret_FullMethodName:           {mtls.APIGateway},
		amv1.GroupDirectoryService_GetGroupDirectory_FullMethodName:               {mtls.AlertManagement}, // Bản chép cây nhóm cho quy tắc email (06.19 mục 20).
		amv1.PackageCatalogService_SyncPackages_FullMethodName:                    {mtls.UpdateService},   // Danh mục gói (06.20 mục 9.3).
		amv1.PackageCatalogService_RetirePackage_FullMethodName:                   {mtls.UpdateService},
		amv1.AgentUpgradeService_ReportUpgrade_FullMethodName:                     {mtls.AgentGateway}, // Chỉ nơi đang giữ phiên được báo tiến độ (06.21 mục 12.3).
		amv1.AgentUpgradeService_ListAgentVersions_FullMethodName:                 {mtls.APIGateway},
		amv1.AgentUpgradeService_RetryUpgrade_FullMethodName:                      {mtls.APIGateway},
		amv1.AgentContentService_RequestContentLoad_FullMethodName:                {mtls.AgentGateway}, // Chỉ nơi đang giữ phiên được xin nạp (06.20 mục 26.1).
		amv1.AgentContentService_GetContentRollout_FullMethodName:                 {mtls.APIGateway},
		amv1.AgentContentService_ListContentReleases_FullMethodName:               {mtls.APIGateway},
		amv1.AgentContentService_ListContentLoads_FullMethodName:                  {mtls.APIGateway},
		amv1.AgentContentService_StartContentRelease_FullMethodName:               {mtls.APIGateway},
		amv1.AgentContentService_ReleaseContentNow_FullMethodName:                 {mtls.APIGateway},
		amv1.AgentContentService_SetContentTrial_FullMethodName:                   {mtls.APIGateway},
		amv1.AgentContentService_ContinueContentTrial_FullMethodName:              {mtls.APIGateway}, // Cho đi tiếp bản bị giữ; quyền người bấm kiểm trong RPC.
		amv1.AgentContentService_DropContentTrial_FullMethodName:                  {mtls.APIGateway}, // Bỏ bản đang thử; như trên.
		amv1.AgentContentService_PauseContentRelease_FullMethodName:               {mtls.APIGateway}, // Tạm dừng; quyền người bấm kiểm trong RPC.
		amv1.AgentContentService_ResumeContentRelease_FullMethodName:              {mtls.APIGateway}, // Chạy tiếp; như trên.
		amv1.AgentContentService_ReturnToPreviousContent_FullMethodName:           {mtls.APIGateway}, // Quay lại bản trước; như trên.
		amv1.AgentUpgradeService_ListVersionFailures_FullMethodName:               {mtls.APIGateway},
		amv1.AgentUpgradeService_ResumeAgentVersion_FullMethodName:                {mtls.APIGateway}, // Cần phạm vi toàn bộ, kiểm lại trong RPC.
		amv1.AgentUpgradeService_UnlockAgentUpgrades_FullMethodName:               {mtls.APIGateway}, // Như trên (06.21 mục 10.1).
		healthpb.Health_Check_FullMethodName:                                      {mtls.AgentGateway},
	}
	srv := grpc.NewServer(
		grpc.Creds(credentials.NewTLS(identity.ServerTLS(mtls.AgentGateway, mtls.APIGateway, mtls.DetectionEngine, mtls.EventSearch, mtls.AlertManagement, mtls.UpdateService))),
		grpc.UnaryInterceptor(policy.Unary()),   // Kiểm quyền trước khi RPC một lượt chạy.
		grpc.StreamInterceptor(policy.Stream()), // Stream cũng cần mục được phép trong bảng quyền.
	)
	enrollment := &service{db: db, ca: ca, opts: opts}
	gate := newTreeGate() // Một hàng chờ cho mọi đường sửa cây của tiến trình này.
	amv1.RegisterAgentManagementServiceServer(srv, enrollment)
	amv1.RegisterAgentAdministrationServiceServer(srv, &administrationService{
		db: db, audit: opts.Audit, // Kiểm toán của Agent Management dùng chung giao dịch.
		presenceNow:        opts.PresenceNow,        // Chụp một lần cho mỗi lần đọc trạng thái.
		lostAfter:          opts.LostAfter,          // Ngưỡng mất liên lạc áp dụng cho cả bảng và chi tiết.
		enrollment:         enrollment,              // Cùng Agent CA, hạn chứng chỉ và cấu hình bí mật với Enroll.
		revocationEvidence: opts.RevocationEvidence, // Nhật ký hoặc bộ đếm chỉ dùng kết quả có cấu trúc.
		gate:               gate,
		jitter:             opts.UpgradeJitter, // Tạo nhóm ghi dòng phiên bản đích của nhóm mới.
	})
	amv1.RegisterAgentCommandServiceServer(srv, &commandService{
		db: db, audit: opts.Audit, // Lệnh và kiểm toán của nó nằm trong một giao dịch.
		downlink:  opts.Downlink, // Gợi ý "có lệnh mới" sau commit.
		log:       opts.Log,      // Chi tiết lỗi kho chỉ nằm ở đây.
		metrics:   opts.CommandMetrics,
		now:       opts.PresenceNow, // Đồng hồ xét hạn của lệnh.
		lostAfter: opts.LostAfter,   // Cùng phép tính online với trang Máy.
	})
	amv1.RegisterAgentPolicyServiceServer(srv, &policyService{
		db: db, audit: opts.Audit, // Cây nhóm, policy và kiểm toán của chúng nằm trong một giao dịch.
		log:       opts.Log, // Chi tiết lỗi kho chỉ nằm ở đây.
		gate:      gate,
		notices:   opts.PolicyNotices, // Gợi ý "policy đổi" sau commit.
		metrics:   opts.PolicyMetrics,
		now:       opts.PresenceNow, // Cùng phép tính online với trang Máy.
		lostAfter: opts.LostAfter,
		jitter:    opts.UpgradeJitter, // Lưu, quay về và dời nhóm ghi lại phiên bản đích.
	})
	amv1.RegisterAgentUpgradeServiceServer(srv, &agentUpgradeService{
		db: db, audit: opts.Audit, // Thử lại, cho chạy tiếp, mở khoá và kiểm toán của chúng nằm trong một giao dịch.
		downlink: opts.Downlink,      // Gợi ý "policy đổi" cho đúng Agent vừa được thử lại.
		notices:  opts.PolicyNotices, // Gợi ý cho các nhóm có đích sau khi cho chạy tiếp hay mở khoá.
		gate:     gate,               // Mở khoá xếp hàng cùng các lần sửa cây nhóm.
		log:      opts.Log,           // Chi tiết lỗi kho chỉ nằm ở đây.
		metrics:  opts.UpgradeMetrics,
	})
	amv1.RegisterAgentContentServiceServer(srv, &contentService{
		db: db, audit: opts.Audit, // Mỗi lần phát hành và kiểm toán của nó nằm trong một giao dịch.
		log:     opts.Log,           // Chi tiết lỗi kho chỉ nằm ở đây.
		notices: opts.PolicyNotices, // Gợi ý "policy đổi" sau commit.
		metrics: opts.ContentMetrics,
		jitter:  opts.ContentJitter,
	})
	amv1.RegisterGroupDirectoryServiceServer(srv, &directoryService{db: db, log: opts.Log})
	amv1.RegisterPackageCatalogServiceServer(srv, &catalogService{db: db, log: opts.Log, uses: opts.PackageUses})
	amv1.RegisterAgentQuarantineServiceServer(srv, &quarantineService{
		db: db, audit: opts.Audit, // Lệnh khôi phục, ngoại lệ và kiểm toán nằm trong một giao dịch.
		downlink:  opts.Downlink, // Gợi ý "policy đổi" và "có lệnh mới" sau commit.
		log:       opts.Log,      // Chi tiết lỗi kho chỉ nằm ở đây.
		metrics:   opts.CommandMetrics,
		now:       opts.PresenceNow, // Đồng hồ xét hạn của lệnh.
		lostAfter: opts.LostAfter,   // Cùng phép tính online với trang Máy.
	})
	amv1.RegisterAgentLifecycleServiceServer(srv, &lifecycleService{
		db: db, audit: opts.Audit, // Mọi thao tác và kiểm toán của nó nằm trong một giao dịch.
		downlink: opts.Downlink, // Gợi ý thu hồi và bí mật mới sau commit.
		log:      opts.Log,      // Chi tiết lỗi kho chỉ nằm ở đây.
		metrics:  opts.CommandMetrics,
		secrets:  opts.UninstallSecrets, // Cùng khoá với đường cấp bí mật lúc đăng ký.
	})
	// Health: server chỉ được tạo sau khi database và CA đã sẵn sàng, nên
	// báo SERVING ngay. Khi dừng, GracefulStop đóng cổng và Gateway thấy lỗi kết nối.
	hs := health.NewServer()
	hs.SetServingStatus("", healthpb.HealthCheckResponse_SERVING)
	healthpb.RegisterHealthServer(srv, hs)
	return srv
}

// service hiện thực AgentManagementService.
type service struct {
	// Nhúng bản "chưa hiện thực" để RPC thêm vào hợp đồng sau mà service chưa
	// hiện thực trả UNIMPLEMENTED, thay vì không biên dịch được.
	amv1.UnimplementedAgentManagementServiceServer

	// db: database của Agent Management (token, agent, chứng chỉ).
	db *sql.DB
	// ca: CA nội bộ, ký chứng chỉ agent trong Enroll.
	ca *CA
	// opts: hạn chứng chỉ và logger (ServerOptions).
	opts ServerOptions
}

// Enroll kiểm CSR và token trước khi mở giao dịch của 06.11 mục 3.
// ctx có hạn chờ của Gateway, req mang dữ liệu nguyên văn cùng IP quan sát.
// Trả kết quả đã lưu hoặc mới commit. CSR hỏng trả INVALID_CSR; ID hoặc
// GUID sai trả INVALID_ARGUMENT. Lỗi gửi lại hoặc token giữ ErrorInfo.
// Lỗi hạ tầng trả INTERNAL để Gateway báo SERVER_UNAVAILABLE cho Agent.
func (s *service) Enroll(ctx context.Context, req *amv1.EnrollRequest) (*amv1.EnrollResponse, error) {
	in, err := checkEnrollment(req.GetRequest())
	if err != nil {
		return nil, err
	}
	var pendingID uuid.UUID
	if id := req.GetPendingRequestId(); id != "" {
		pendingID, err = uuid.Parse(id)
		if err != nil || pendingID == uuid.Nil {
			return nil, status.Error(codes.InvalidArgument, "ID hồ sơ đăng ký không hợp lệ")
		}
	}
	in.peerIP, _ = netip.ParseAddr(req.GetPeerIp()) // IP do Gateway đã xác thực qua mTLS quan sát.
	resp, err := s.enrollTx(ctx, in, pendingID)
	if err != nil {
		// Lỗi đã có status (lỗi nghiệp vụ) thì trả nguyên; lỗi khác là lỗi hạ tầng.
		if _, isStatus := status.FromError(err); isStatus {
			return nil, err
		}
		// Thông báo thô của PostgreSQL có thể mang giá trị cả hàng.
		var pgErr *pgconn.PgError
		sqlState := ""
		if errors.As(err, &pgErr) {
			sqlState = pgErr.SQLState()
		}
		s.opts.Log.ErrorContext(ctx, "Enroll lỗi", "sqlstate", sqlState)
		return nil, status.Error(codes.Internal, "Agent Management không xử lý được Enroll")
	}
	// Không ghi token: lộ log thì lộ token (04.3 mục 9.2, quy tắc).
	s.opts.Log.InfoContext(ctx, "Enroll thành công", "agent_id", resp.GetAgentId(), "install_id", in.installID, "peer_ip", req.GetPeerIp())
	return &amv1.EnrollResponse{Response: resp}, nil
}

// checkEnrollment xác minh req do Agent gửi trước khi đọc hoặc khoá hồ sơ.
// Trả dữ kiện đã kiểm, hoặc lỗi install ID, CSR hay khuôn dạng token.
func checkEnrollment(req *enrollv1.EnrollRequest) (checkedEnroll, error) {
	if req == nil {
		return checkedEnroll{}, status.Error(codes.InvalidArgument, "thiếu yêu cầu Enroll của agent")
	}
	installID, err := uuid.Parse(req.GetInstallId())
	if err != nil || installID == uuid.Nil {
		return checkedEnroll{}, status.Error(codes.InvalidArgument, "install_id phải là UUID khác rỗng")
	}
	pub, err := parseAgentCSR(req.GetCsrDer())
	if err != nil {
		return checkedEnroll{}, enrollcontract.Error(codes.InvalidArgument, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_INVALID_CSR, err.Error())
	}
	pubDER, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return checkedEnroll{}, enrollcontract.Error(codes.InvalidArgument, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_INVALID_CSR, "khoá công khai không mã hoá được")
	}
	pubHash := sha256.Sum256(pubDER) // Hai CSR ký hợp lệ bằng cùng khoá có cùng dấu khoá.
	tokenHash, ok := hashToken(req.GetToken())
	if !ok {
		return checkedEnroll{}, invalidEnrollToken()
	}
	return checkedEnroll{
		host:      req.GetHost(), // Thông tin Máy tự khai, chỉ dùng khi tạo hồ sơ hoặc cấp mới.
		installID: installID,     // UUID chuẩn hoá để tra và khoá bản cài.
		pub:       pub,           // Khoá đã kiểm chữ ký CSR, dùng khi cấp chứng chỉ mới.
		pubDER:    pubDER,        // Khoá DER lưu để ký khi Administrator duyệt.
		pubHash:   pubHash[:],    // Dấu khoá dùng khi tìm yêu cầu lặp.
		tokenHash: tokenHash,     // Dấu token để tìm token ban đầu, không giữ token nguyên văn.
	}, nil
}

// checkedEnroll là dữ kiện Enroll đã qua kiểm cú pháp và chữ ký CSR.
type checkedEnroll struct {
	host      *enrollv1.HostInfo // Thông tin Máy do Agent tự khai.
	installID uuid.UUID          // ID ổn định do bản cài sinh trước lần gọi đầu.
	pub       *ecdsa.PublicKey   // Khoá P-384 đã kiểm chữ ký trong CSR.
	pubDER    []byte             // SubjectPublicKeyInfo đã xác minh, giữ trong hồ sơ chờ.
	pubHash   []byte             // Dấu SHA-256 của SubjectPublicKeyInfo, so khi gửi lại.
	tokenHash []byte             // Dấu SHA-256 của token, dùng để tra token gốc.
	peerIP    netip.Addr         // IP Gateway quan sát; zero khi Gateway không có IP.
}

const (
	machineVerified      = "verified"              // GUID đã xác định cho một Máy.
	machineDuplicateGUID = "legacy_duplicate_guid" // Nhiều hồ sơ cũ khai cùng GUID.
)

// lockEnrollKey tuần tự hoá giao dịch theo key do server tạo, kể cả khi
// hàng chưa tồn tại. Lỗi PostgreSQL hoặc hết hạn ctx khiến bên gọi rollback.
// Dùng namespace tách install ID, GUID và Machine ID. Khoá tự nhả khi kết thúc tx.
func lockEnrollKey(ctx context.Context, tx *sql.Tx, namespace, key string) error {
	_, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, namespace+":"+key)
	return err
}

// lockMachine khoá Máy của giao dịch đăng ký hoặc thay thế bằng ID ổn định.
// ctx giới hạn thời gian chờ, tx giữ khoá cho tới commit hoặc rollback.
func lockMachine(ctx context.Context, tx *sql.Tx, machineID uuid.UUID) error {
	return lockEnrollKey(ctx, tx, "machine-id", machineID.String())
}

// enrollTx giữ khoá install ID của in. Lượt đã phân loại chỉ đọc hồ sơ
// pendingID. Lượt thường tìm kết quả cũ trước khi có thể cấp mới. Trả kết
// quả sau commit, hoặc lỗi nghiệp vụ hay lỗi hạ tầng làm rollback.
func (s *service) enrollTx(ctx context.Context, in checkedEnroll, pendingID uuid.UUID) (*enrollv1.EnrollResponse, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := lockEnrollKey(ctx, tx, "install-id", in.installID.String()); err != nil {
		return nil, fmt.Errorf("khoá install_id: %w", err)
	}
	var response *enrollv1.EnrollResponse
	if pendingID == uuid.Nil {
		response, err = retryEnrolledAgent(ctx, tx, in)
	}
	if err == nil && response == nil {
		response, err = s.retryPendingEnrollment(ctx, tx, in, pendingID)
	}
	if pendingID == uuid.Nil && err == nil && response == nil {
		response, err = s.enrollNewAgent(ctx, tx, in)
	}
	var outcome *committedEnrollOutcome
	if err != nil && !errors.As(err, &outcome) {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit Enroll: %w", err)
	}
	if outcome != nil {
		return nil, outcome.error
	}
	return response, nil
}

// retryEnrolledAgent đọc bản cài theo install ID đã khoá trong tx. Trả nil,
// nil nếu chưa từng cấp, hoặc phản hồi đã lưu khi khoá, token gốc và chứng
// chỉ còn dùng được. Bản cài đã cấp lỗi luôn trả lỗi, tránh rơi vào cấp mới.
func retryEnrolledAgent(ctx context.Context, tx *sql.Tx, in checkedEnroll) (*enrollv1.EnrollResponse, error) {
	var agentID, machineID uuid.UUID
	err := tx.QueryRowContext(ctx, `
		SELECT agent_id, machine_id FROM agent WHERE install_id = $1
		ORDER BY (lifecycle IN ('active','lost')) DESC, enrolled_at DESC, agent_id LIMIT 1`, in.installID).
		Scan(&agentID, &machineID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("tìm bản cài đã cấp: %w", err)
	}
	if err := lockMachine(ctx, tx, machineID); err != nil {
		return nil, fmt.Errorf("khoá Máy khi gửi lại: %w", err)
	}
	return readEnrolledAgent(ctx, tx, in, agentID, machineID)
}

// readEnrolledAgent đọc đúng agentID thuộc machineID đang khoá. Đối chiếu
// in rồi trả kết quả đã cấp nếu bản cài và chứng chỉ còn hiệu lực.
// Lỗi nghiệp vụ mang status, lỗi đọc hoặc giải mã làm rollback giao dịch.
func readEnrolledAgent(ctx context.Context, tx *sql.Tx, in checkedEnroll, agentID, machineID uuid.UUID) (*enrollv1.EnrollResponse, error) {
	// Đọc sau khi có khoá Máy để thấy quyết định thay thế vừa commit.
	var publicKeyHash, originalTokenHash, existing []byte
	var current bool
	err := tx.QueryRowContext(ctx, `
		SELECT a.public_key_sha256, t.token_hash, a.enroll_response, a.lifecycle IN ('active','lost')
		FROM agent a JOIN enrollment_token t ON a.enrolled_with_token_id = t.token_id
		WHERE a.agent_id = $1 AND a.install_id = $2 AND a.machine_id = $3`,
		agentID, in.installID, machineID).Scan(&publicKeyHash, &originalTokenHash, &existing, &current)
	if err != nil {
		return nil, fmt.Errorf("đọc kết quả Enroll: %w", err)
	}
	if subtle.ConstantTimeCompare(publicKeyHash, in.pubHash) != 1 {
		return nil, enrollcontract.Error(codes.AlreadyExists, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_INSTALL_ID_CONFLICT, "install_id đã đăng ký với khoá khác")
	}
	if subtle.ConstantTimeCompare(originalTokenHash, in.tokenHash) != 1 {
		return nil, invalidEnrollToken()
	}
	if !current {
		return nil, enrollcontract.Error(codes.FailedPrecondition, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_ENROLLMENT_AGENT_TERMINATED, "bản cài đã kết thúc vòng đời")
	}
	response := &enrollv1.EnrollResponse{}
	if err := proto.Unmarshal(existing, response); err != nil {
		return nil, fmt.Errorf("đọc protobuf EnrollResponse: %w", err)
	}
	certificate, err := x509.ParseCertificate(response.GetCertificateDer())
	if err != nil {
		return nil, fmt.Errorf("đọc chứng chỉ đã cấp: %w", err)
	}
	// Tra đúng chứng chỉ trong kết quả đã lưu. Khoá chia sẻ tuần tự hoá với
	// thu hồi; không dựa vào chứng chỉ hiện hành khác nếu sau này có gia hạn.
	var revoked bool
	var notBefore, notAfter time.Time
	err = tx.QueryRowContext(ctx, `
		SELECT revoked_at IS NOT NULL, not_before, not_after FROM agent_certificate
		WHERE agent_id = $1 AND serial_hex = $2 FOR SHARE`,
		agentID, agentmanagementcontract.SerialHex(certificate.SerialNumber)).Scan(&revoked, &notBefore, &notAfter)
	if err != nil {
		return nil, fmt.Errorf("đọc hiệu lực chứng chỉ đã cấp: %w", err)
	}
	if revoked {
		return nil, enrollcontract.Error(codes.PermissionDenied, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_CERT_REVOKED, "chứng chỉ đã bị thu hồi")
	}
	var now time.Time
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return nil, fmt.Errorf("đọc giờ kiểm hiệu lực chứng chỉ: %w", err)
	}
	if now.Before(notBefore) || !now.Before(notAfter) {
		return nil, enrollcontract.Error(codes.FailedPrecondition, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_ENROLLMENT_CERT_EXPIRED, "chứng chỉ đã cấp không còn hiệu lực")
	}
	// Cả kết quả cũ đều đi qua biên ADR 0006 trước khi rời Agent Management.
	response.UninstallSecret = nil
	return response, nil
}

// enrollToken mang nhóm và ID token đã khoá trong giao dịch, chỉ dùng khi
// kiểm và trừ lượt cho agent mới. now là giờ database sau khi lấy khoá.
type enrollToken struct {
	id    uuid.UUID
	group uuid.UUID
	now   time.Time
}

// invalidEnrollToken giữ thông báo giống nhau cho token không tìm thấy,
// đã bị thu hồi và token gửi lại không khớp token ban đầu.
func invalidEnrollToken() error {
	return enrollcontract.Error(codes.PermissionDenied, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_TOKEN_INVALID, "token không hợp lệ")
}

// lockEnrollmentToken tìm dòng token theo dấu tokenHash sau khi cầm khoá
// install ID và Máy, rồi giữ nhóm của token khỏi bị xoá tới khi tx kết thúc
// (LLD 9.3 mục 20.2). Khi tìm thấy dòng, trả cả nhóm và giờ DB dù token mất
// hiệu lực, để duyệt có thể xử lý hạn hồ sơ trước. CHECK trong DB
// cùng khoá dòng giữ số lượt nhất quán khi nhiều bản cài tranh lượt cuối.
//
// Lỗi của token: TOKEN_INVALID khi không có, đã thu hồi hoặc nhóm của nó đã xoá;
// TOKEN_EXPIRED; TOKEN_EXHAUSTED. Lỗi khác là lỗi kho, kèm enrollToken rỗng.
func lockEnrollmentToken(ctx context.Context, tx *sql.Tx, tokenHash []byte) (enrollToken, error) {
	var token enrollToken
	var maxUses, usedCount int
	var revoked bool
	var expiresAt time.Time
	err := tx.QueryRowContext(ctx, `
		SELECT token_id, group_id, max_uses, used_count, revoked_at IS NOT NULL, expires_at
		FROM enrollment_token WHERE token_hash = $1 FOR UPDATE`, tokenHash).
		Scan(&token.id, &token.group, &maxUses, &usedCount, &revoked, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return enrollToken{}, invalidEnrollToken()
	}
	if err != nil {
		return enrollToken{}, fmt.Errorf("đọc token: %w", err)
	}
	groupLive, err := lockLiveGroup(ctx, tx, token.group)
	if err != nil {
		return enrollToken{}, err
	}
	// Đọc giờ sau khi có cả hai khoá, vì chờ bên đang xoá nhóm có thể lâu hơn hạn còn lại của token.
	if err := tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&token.now); err != nil {
		return enrollToken{}, fmt.Errorf("đọc giờ kiểm token: %w", err)
	}
	if revoked || !groupLive {
		return token, invalidEnrollToken()
	}
	if !token.now.Before(expiresAt) {
		return token, enrollcontract.Error(codes.PermissionDenied, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_TOKEN_EXPIRED, "token đã quá hạn")
	}
	if usedCount >= maxUses {
		return token, enrollcontract.Error(codes.FailedPrecondition, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_TOKEN_EXHAUSTED, "token đã dùng hết lượt")
	}
	return token, nil
}

// enrollNewAgent tìm Máy theo GUID do Agent khai sau khi đã loại gửi lại.
// Trả kết quả cấp trong tx của Enroll, hoặc lỗi đầu vào, token, Máy hay hạ tầng.
func (s *service) enrollNewAgent(ctx context.Context, tx *sql.Tx, in checkedEnroll) (*enrollv1.EnrollResponse, error) {
	guid := strings.ToLower(strings.TrimSpace(in.host.GetMachineGuid()))
	// Chỉ kiểm thông tin tự khai khi nhận bản cài mới. Lần hỏi lại tra đúng
	// hồ sơ cũ dù Agent đã đổi hostname. PostgreSQL text không nhận byte NUL.
	for _, value := range []string{guid, in.host.GetHostname(), in.host.GetOsVersion(), in.host.GetAgentVersion()} {
		if len(value) > 4<<10 || strings.IndexByte(value, 0) >= 0 {
			return nil, status.Error(codes.InvalidArgument, "thông tin Máy không hợp lệ")
		}
	}
	if guid == "" {
		return nil, enrollcontract.Error(codes.InvalidArgument, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_MACHINE_GUID_REQUIRED, "đăng ký mới cần GUID của Máy")
	}
	if err := lockEnrollKey(ctx, tx, "machine-guid", guid); err != nil {
		return nil, fmt.Errorf("khoá GUID: %w", err)
	}
	var machineID uuid.UUID
	var identityStatus string
	err := tx.QueryRowContext(ctx, `
		SELECT machine_id, identity_status FROM machine WHERE guid_key = $1
		ORDER BY (identity_status = 'legacy_duplicate_guid') DESC, machine_id LIMIT 1`, guid).
		Scan(&machineID, &identityStatus)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("tìm Máy theo GUID: %w", err)
	}
	if machineID != uuid.Nil {
		if err := lockMachine(ctx, tx, machineID); err != nil {
			return nil, fmt.Errorf("khoá Máy khi đăng ký: %w", err)
		}
	}
	token, err := lockEnrollmentToken(ctx, tx, in.tokenHash)
	if err != nil {
		return nil, err
	}
	if identityStatus == machineDuplicateGUID {
		return nil, enrollcontract.Error(codes.FailedPrecondition, enrollv1.EnrollErrorReason_ENROLL_ERROR_REASON_MACHINE_IDENTITY_REVIEW_REQUIRED, "GUID của Máy cần được xác minh")
	}
	if machineID == uuid.Nil {
		machineID = uuid.New()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO machine (machine_id, guid_key, identity_status) VALUES ($1, $2, $3)`,
			machineID, guid, machineVerified); err != nil {
			return nil, fmt.Errorf("ghi Máy mới: %w", err)
		}
	} else {
		var targetID, targetGroup uuid.UUID
		err := tx.QueryRowContext(ctx, `
			SELECT agent_id, group_id FROM agent WHERE machine_id = $1 AND lifecycle IN ('active','lost')`, machineID).
			Scan(&targetID, &targetGroup)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("tìm Agent hiện hành: %w", err)
		}
		if err == nil {
			return nil, s.createPendingEnrollment(ctx, tx, in, token, machineID, targetID, targetGroup)
		}
	}
	agentID := uuid.New()
	if _, err := tx.ExecContext(ctx, `UPDATE enrollment_token SET used_count = used_count + 1 WHERE token_id = $1`, token.id); err != nil {
		return nil, fmt.Errorf("trừ lượt token: %w", err)
	}
	response, err := s.issueAgent(ctx, tx, in, token, machineID, agentID)
	if err != nil {
		return nil, err
	}
	if err := s.opts.Audit.Write(ctx, tx, audit.Event{
		OccurredAt: token.now,        // Giờ quyết định lấy từ PostgreSQL.
		EventType:  "agent",          // Kiểm toán nghiệp vụ cấp danh tính Agent.
		ActorType:  "anonymous",      // Enroll chưa dùng chứng chỉ mTLS Agent.
		ActorIP:    in.peerIP,        // IP do Gateway quan sát.
		Action:     "agent.enroll",   // Hành động cấp mới, chỉ ghi một lần.
		ObjectType: "agent",          // Đối tượng vừa được cấp danh tính.
		ObjectID:   agentID.String(), // ID server vừa cấp, không dùng dữ liệu tự khai.
		Outcome:    "success",        // Có hiệu lực khi giao dịch commit.
		RequestID:  uuid.New(),       // ID riêng do server cấp cho lần gọi này.
	}); err != nil {
		return nil, err
	}
	if err := enqueueAgentAlert(ctx, tx, alertcontract.KindAgentEnrolled, machineID, agentID, token.now); err != nil {
		return nil, fmt.Errorf("lưu cảnh báo Enroll: %w", err)
	}
	return response, nil
}

// issueAgent ký và ghi kết quả cho agentID trên machineID bằng token đã khoá.
// in là dữ kiện Agent đã kiểm. Bên gọi chịu trách nhiệm trừ lượt, ghi kiểm
// toán và outbox, rồi commit. Lỗi ký, mã hoá hay PostgreSQL buộc rollback.
func (s *service) issueAgent(ctx context.Context, tx *sql.Tx, in checkedEnroll, token enrollToken, machineID, agentID uuid.UUID) (*enrollv1.EnrollResponse, error) {
	serial, err := newSerial()
	if err != nil {
		return nil, err
	}
	// X.509 chỉ ghi thời gian tới giây; PostgreSQL phải khớp chứng chỉ đã cấp.
	now := token.now.Truncate(time.Second)
	certDER, err := s.ca.signAgentCert(in.pub, agentID.String(), serial, now, s.opts.AgentCertTTL)
	if err != nil {
		return nil, err
	}
	secret, keyVersion, err := s.opts.UninstallSecrets.issue(agentID)
	if err != nil {
		return nil, err
	}
	response := &enrollv1.EnrollResponse{
		AgentId:        agentID.String(),        // Danh tính mới đã ghi trong chứng chỉ.
		CertificateDer: certDER,                 // Agent dùng để mở mTLS sau đăng ký.
		CaChainDer:     [][]byte{s.ca.cert.Raw}, // Agent CA gốc, chưa có CA trung gian.
	}
	// Giữ kết quả protobuf theo đúng thứ tự trường. Không gửi bí mật trong Enroll.
	stored, err := proto.MarshalOptions{Deterministic: true}.Marshal(response)
	if err != nil {
		return nil, fmt.Errorf("tuần tự hoá EnrollResponse: %w", err)
	}
	host := in.host
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO agent (agent_id, machine_id, install_id, public_key_sha256, group_id, enrolled_with_token_id,
		                   machine_guid, hostname, os_version, agent_version, enroll_response,
		                   uninstall_secret_enc, uninstall_secret_key_version, enrolled_at, group_changed_at)
		-- group_changed_at thường để NULL: câu gửi policy dùng enrolled_at. Chỉ ghi khi dấu xác nhận hạ của nhóm muộn hơn
		-- enrolled_at, tức đồng hồ PostgreSQL vừa lùi, để bản cài vào sau lần xác nhận vẫn không hạ (06.21 mục 4.1). Câu này chạy
		-- sau lockLiveGroup nên thấy lần xác nhận vừa commit.
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14,
		        (SELECT downgrade_confirmed_at FROM agent_group_version_target WHERE group_id = $5 AND downgrade_confirmed_at > $14))`,
		agentID, machineID, in.installID, in.pubHash, token.group, token.id,
		host.GetMachineGuid(), host.GetHostname(), host.GetOsVersion(), host.GetAgentVersion(), stored, secret, keyVersion, token.now); err != nil {
		return nil, fmt.Errorf("ghi Agent: %w", err)
	}
	// Gateway tính lại serial_hex cùng định dạng để tra chứng chỉ bị thu hồi.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO agent_certificate (serial_hex, agent_id, not_before, not_after)
		VALUES ($1, $2, $3, $4)`,
		agentmanagementcontract.SerialHex(serial), agentID, now.Add(-backdate), now.Add(s.opts.AgentCertTTL)); err != nil {
		return nil, fmt.Errorf("ghi chứng chỉ: %w", err)
	}
	return response, nil
}

// parseAgentCSR đọc CSR agent gửi và kiểm theo 06.11: chữ ký đúng (chứng
// minh agent giữ khoá riêng) và khoá là ECDSA P-384.
//
// Tham số:
//   - der: EnrollRequest.csr_der.
//
// Trả khoá công khai trong CSR. Lỗi mô tả chỗ sai; phía gọi đổi thành INVALID_CSR.
func parseAgentCSR(der []byte) (*ecdsa.PublicKey, error) {
	csr, err := x509.ParseCertificateRequest(der)
	if err != nil {
		return nil, errors.New("CSR không đọc được")
	}
	// Chữ ký của CSR do khoá riêng tương ứng tạo; sai thì người gửi không
	// giữ khoá riêng của khoá công khai trong CSR.
	if err := csr.CheckSignature(); err != nil {
		return nil, errors.New("chữ ký CSR sai")
	}
	pub, ok := csr.PublicKey.(*ecdsa.PublicKey)
	if !ok || pub.Curve != elliptic.P384() {
		return nil, errors.New("khoá trong CSR phải là ECDSA P-384")
	}
	return pub, nil
}
