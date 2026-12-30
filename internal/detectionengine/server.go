package detectionengine

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// behindAfter là phần mốc của luật được trễ thêm ngoài một chu kỳ trước khi
// trang Luật báo "chậm lịch". Cùng ngưỡng với cảnh báo vận hành
// edr_detection_scan_lag_seconds (LLD 06.16 mục 12).
//
// Khi kho không trả lời, mốc (đồng hồ ClickHouse) được so với giờ của tiến trình
// này, nên ngưỡng này cũng là dung sai lệch đồng hồ giữa hai máy.
const behindAfter = time.Minute

// server trả lời ba dịch vụ gRPC của Detection engine: luật và IoC (LLD 06.16 mục 10), gói luật cho Update Service và
// gói luật cho API Gateway (mục 20 tới 24). Nó kiểm người gọi và tham số, gọi sổ khớp, đổi lỗi sang mã gRPC. Không có SQL
// ở đây.
type server struct {
	dev1.UnimplementedDetectionEngineServiceServer
	dev1.UnimplementedRulePackageServiceServer
	dev1.UnimplementedRulePackageAdminServiceServer
	book    *ledger.Ledger                                   // Nơi đọc và ghi luật, đọc tình trạng chạy.
	audit   *audit.Recorder                                  // Ghi bằng chứng kiểm toán của mọi thay đổi luật.
	horizon func(context.Context) (eventread.Horizon, error) // Đồng hồ kho, để biết luật có chậm lịch không.
	now     func() time.Time                                 // Đồng hồ của tiến trình, chỉ dùng khi kho không trả lời.
	log     *slog.Logger                                     // Ghi chi tiết lỗi kho, vì phản hồi gRPC chỉ mang câu chung.
	// stixReading đúng khi đang có một lượt kiểm hay nhập tệp STIX. Mỗi lượt giữ cả tệp 16 MiB
	// cùng mọi đối tượng của nó, nên chỉ cho một lượt một lúc để bộ nhớ có trần (Đ49).
	stixReading atomic.Bool
	timings     Timings // Nơi ghi thời gian của các giao dịch nặng.
	// Hai chỗ đọc tệp rules.json (mục 20). Tách ra để người chỉ được xem không làm chậm việc nhận và áp dụng gói.
	previewReader, writeReader fileReader
	previewing                 userTurns // Ai đang có một lượt xem trước.
}

// Timings là các số đo thời gian mà cổng gRPC ghi. Bên gọi NewGRPCServer tạo và tự đăng ký chúng.
type Timings struct {
	SourceApply  prometheus.Observer // edr_ioc_source_apply_seconds: một giao dịch giao danh sách nguồn IoC.
	PackageApply prometheus.Observer // edr_detection_rule_package_apply_seconds: một lần áp dụng gói luật.
}

// rpcPolicy là bảng quyền gọi của cổng gRPC: API Gateway gọi mọi RPC của trang Luật và trang IoC; Integration Service
// chỉ gọi hai RPC danh sách của nguồn (06.17 mục 25.3); Update Service chỉ gọi hai RPC giao gói luật. RPC thiếu trong
// bảng bị từ chối.
func rpcPolicy() mtls.RPCPolicy {
	return mtls.RPCPolicy{
		dev1.DetectionEngineService_ListRules_FullMethodName:          {mtls.APIGateway}, // Danh sách luật.
		dev1.DetectionEngineService_GetRule_FullMethodName:            {mtls.APIGateway}, // Một luật và các phiên bản.
		dev1.DetectionEngineService_CreateRule_FullMethodName:         {mtls.APIGateway}, // Tạo luật SOC.
		dev1.DetectionEngineService_AddRuleVersion_FullMethodName:     {mtls.APIGateway}, // Sửa luật SOC.
		dev1.DetectionEngineService_CheckQuery_FullMethodName:         {mtls.APIGateway}, // Kiểm truy vấn đang gõ.
		dev1.DetectionEngineService_SetRuleMode_FullMethodName:        {mtls.APIGateway}, // Đổi chế độ luật.
		dev1.DetectionEngineService_StartPreview_FullMethodName:       {mtls.APIGateway}, // Chạy thử trên dữ liệu cũ.
		dev1.DetectionEngineService_ListScans_FullMethodName:          {mtls.APIGateway}, // Lượt chạy thử và khoảng trống.
		dev1.DetectionEngineService_ListMatches_FullMethodName:        {mtls.APIGateway}, // Kết quả khớp của lượt chạy thử.
		dev1.DetectionEngineService_CancelPreview_FullMethodName:      {mtls.APIGateway}, // Huỷ lượt chạy thử.
		dev1.DetectionEngineService_ResolveGap_FullMethodName:         {mtls.APIGateway}, // Quét bù hay bỏ qua khoảng trống.
		dev1.DetectionEngineService_StartRescan_FullMethodName:        {mtls.APIGateway}, // Quét lại một đoạn tự chọn.
		dev1.DetectionEngineService_ImportIocList_FullMethodName:      {mtls.APIGateway}, // Kiểm và nhập tệp IoC.
		dev1.DetectionEngineService_ListIocLists_FullMethodName:       {mtls.APIGateway}, // Các danh sách IoC.
		dev1.DetectionEngineService_ListIocEntries_FullMethodName:     {mtls.APIGateway}, // Một trang IoC.
		dev1.DetectionEngineService_RevokeIoc_FullMethodName:          {mtls.APIGateway}, // Thu hồi một IoC.
		dev1.DetectionEngineService_ListIocExclusions_FullMethodName:  {mtls.APIGateway}, // Danh sách loại trừ.
		dev1.DetectionEngineService_AddIocExclusion_FullMethodName:    {mtls.APIGateway}, // Loại trừ một giá trị.
		dev1.DetectionEngineService_RemoveIocExclusion_FullMethodName: {mtls.APIGateway}, // Bỏ loại trừ.
		dev1.DetectionEngineService_DeleteIocList_FullMethodName:      {mtls.APIGateway}, // Xoá một danh sách.
		// Integration Service không gọi được RPC nào khác: bị chiếm thì nó vẫn không nhập tệp hay thu hồi được.
		dev1.DetectionEngineService_ApplySourceIocList_FullMethodName:  {mtls.IntegrationService}, // Giao danh sách của nguồn.
		dev1.DetectionEngineService_DeleteSourceIocList_FullMethodName: {mtls.IntegrationService}, // Xoá danh sách của nguồn.

		// Update Service giao gói nhưng không áp dụng được: áp dụng luôn cần một người đã xem trước.
		dev1.RulePackageService_SyncRulePackages_FullMethodName: {mtls.UpdateService}, // Báo các gói còn trong kho.
		dev1.RulePackageService_PutRulePackage_FullMethodName:   {mtls.UpdateService}, // Giao nội dung một gói.

		dev1.RulePackageAdminService_ListRulePackages_FullMethodName:   {mtls.APIGateway}, // Các gói đang giữ.
		dev1.RulePackageAdminService_PreviewRulePackage_FullMethodName: {mtls.APIGateway}, // Xem trước một gói.
		dev1.RulePackageAdminService_ApplyRulePackage_FullMethodName:   {mtls.APIGateway}, // Áp dụng bản đã xem trước.
		dev1.RulePackageAdminService_RemoveRulePackage_FullMethodName:  {mtls.APIGateway}, // Gỡ một gói.
	}
}

// NewGRPCServer dựng cổng gRPC mTLS của Detection engine. Run và test tích hợp
// cùng dùng hàm này, để test đi qua đúng phép kiểm quyền của bản chạy thật.
//
// Tham số:
//   - book:     sổ khớp trên database đã chạy migration.
//   - horizon:  Store.Horizon của kho sự kiện.
//   - now:      đồng hồ của tiến trình (time.Now khi chạy thật). Chỉ dùng để tính
//     "chậm lịch" khi kho không trả lời.
//   - recorder: nơi ghi kiểm toán của các RPC ghi luật.
//   - identity: chứng chỉ server của dịch vụ (cặp nhận lời gọi, không phải cặp
//     dùng để gọi Agent Management) và Internal CA, từ mtls.Load.
//   - log:      logger của tiến trình.
//   - timings:  nơi ghi thời gian của các giao dịch nặng; cả hai trường đều phải có.
//
// Trả server chưa lắng nghe; phía gọi gọi Serve và Stop hoặc GracefulStop.
func NewGRPCServer(book *ledger.Ledger, horizon func(context.Context) (eventread.Horizon, error), now func() time.Time, identity *mtls.Identity, recorder *audit.Recorder, log *slog.Logger, timings Timings) *grpc.Server {
	policy := rpcPolicy()
	srv := grpc.NewServer(
		// Từ chối danh tính khác ngay ở bước bắt tay.
		grpc.Creds(credentials.NewTLS(identity.ServerTLS(mtls.APIGateway, mtls.IntegrationService, mtls.UpdateService))),
		grpc.UnaryInterceptor(policy.Unary()),   // Kiểm từng RPC đơn.
		grpc.StreamInterceptor(policy.Stream()), // Kiểm RPC luồng (ApplySourceIocList).
		// Mặc định 4 MiB không chứa được tệp rules.json 20 MiB hay tệp STIX 16 MiB.
		grpc.MaxRecvMsgSize(contract.MaxReceiveBytes),
	)
	s := &server{
		book: book, audit: recorder, horizon: horizon, now: now, log: log, timings: timings,
		previewReader: newFileReader(), // Riêng cho xem trước.
		writeReader:   newFileReader(), // Chung cho nhận gói và áp dụng.
	}
	dev1.RegisterDetectionEngineServiceServer(srv, s)
	dev1.RegisterRulePackageServiceServer(srv, s)
	dev1.RegisterRulePackageAdminServiceServer(srv, s)
	return srv
}

// ListRules trả mọi luật chưa xoá kèm tình trạng chạy, sắp theo tên. Trả các mã
// lỗi ghi ở proto.
func (s *server) ListRules(ctx context.Context, req *dev1.ListRulesRequest) (*dev1.ListRulesResponse, error) {
	viewer, err := viewerScope(req.GetActor()) // Luật hiện cho mọi người; phạm vi nhóm chỉ giới hạn số đếm.
	if err != nil {
		return nil, err
	}
	rules, err := s.book.Rules(ctx, viewer)
	if err != nil {
		return nil, s.readFailure(ctx, err)
	}
	now := s.storeNow(ctx)
	out := &dev1.ListRulesResponse{}
	for _, r := range rules {
		out.Rules = append(out.Rules, ruleMessage(r, now))
	}
	return out, nil
}

// GetRule trả một luật và mọi phiên bản, mới nhất trước. Trả các mã lỗi ghi ở
// proto.
func (s *server) GetRule(ctx context.Context, req *dev1.GetRuleRequest) (*dev1.GetRuleResponse, error) {
	viewer, err := viewerScope(req.GetActor())
	if err != nil {
		return nil, err
	}
	id, err := uuid.Parse(req.GetRuleId())
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, "ID luật không hợp lệ")
	}
	rule, versions, err := s.book.RuleHistory(ctx, id, viewer)
	if errors.Is(err, ledger.ErrRuleNotFound) {
		return nil, rpcerr.New(codes.NotFound, contract.Domain, contract.NotFoundReason, "không tìm thấy luật")
	}
	if err != nil {
		return nil, s.readFailure(ctx, err)
	}
	out := &dev1.GetRuleResponse{Rule: ruleMessage(rule, s.storeNow(ctx))}
	for _, v := range versions {
		out.Versions = append(out.Versions, &dev1.RuleVersion{
			Version:   v.Version,                            // Số phiên bản; cảnh báo cũ ghi số này.
			Content:   contentMessage(rule.Name, v.Content), // Tên thuộc về luật, không theo phiên bản.
			CreatedBy: v.CreatedBy,                          // user_id, hoặc system.
			CreatedAt: timestamppb.New(v.CreatedAt),         // Giờ tạo.
		})
	}
	return out, nil
}

// checkActor kiểm người dùng mà API Gateway chuyển sau khi Identity & Access đã
// xác nhận phiên. Kiểm lại ở đây để lỗi ở Gateway không thành lộ luật. Trả
// PERMISSION_DENIED khi vai trò lạ hoặc thiếu ID người dùng.
func checkActor(actor *am.AdminActor) error {
	denied := status.Error(codes.PermissionDenied, "thiếu danh tính đã xác thực")
	switch actor.GetRole() {
	case auth.RoleAdministrator, auth.RoleSOCAnalyst, auth.RoleReadOnly:
	default:
		return denied
	}
	if id, err := uuid.Parse(actor.GetUserId()); err != nil || id == uuid.Nil {
		return denied
	}
	return nil
}

// storeNow trả giờ hiện tại của kho sự kiện. Kho không trả lời thì dùng giờ của
// tiến trình: trang Luật phải mở được và báo "chậm lịch" đúng lúc kho dừng
// (LLD 06.16 mục 11).
func (s *server) storeNow(ctx context.Context) time.Time {
	ctx, cancel := context.WithTimeout(ctx, scrapeTimeout)
	defer cancel()
	h, err := s.horizon(ctx)
	if err != nil {
		s.log.WarnContext(ctx, "không hỏi được đồng hồ kho, dùng đồng hồ của dịch vụ", "err", err)
		return s.now()
	}
	return h.StoreNow
}

// readFailure đổi lỗi đọc sổ khớp sang lỗi gRPC và ghi chi tiết vào log. Bên gọi
// chỉ biết là chưa đọc được, không thấy câu SQL hay tên bảng.
func (s *server) readFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return status.FromContextError(ctx.Err()).Err() // Bên gọi huỷ hoặc hết hạn, không phải lỗi của dịch vụ.
	}
	s.log.ErrorContext(ctx, "không đọc được luật", "err", err)
	return status.Error(codes.Unavailable, "chưa đọc được luật")
}

// ruleMessage đổi một luật sang khuôn gRPC. now là giờ kho, để tính "chậm lịch".
func ruleMessage(r ledger.RuleStatus, now time.Time) *dev1.Rule {
	out := &dev1.Rule{
		RuleId:       r.ID.String(),                     // ID ổn định.
		Source:       r.Source,                          // system, vendor hoặc soc.
		Mode:         contract.Mode(r.Mode),             // Chế độ hiện tại.
		Version:      r.Version,                         // Phiên bản đang chạy.
		ChangeSeq:    r.ChangeSeq,                       // Để bản sửa sau phát hiện hai người cùng sửa.
		Content:      contentMessage(r.Name, r.Content), // Nội dung đang chạy.
		MatchesToday: r.MatchesToday,                    // Số khớp trong ngày phát hiện.
		ResumeMode:   contract.Mode(r.ResumeMode),       // Chế độ quay về; UNSPECIFIED khi không tạm dừng.
	}
	if scan := r.Scan; scan != nil {
		out.Health = &dev1.RuleHealth{
			ScannedTo: timestamppb.New(scan.ScannedTo), // Đã xét tới đâu.
			Failures:  scan.Failures,                   // Số lần lỗi liên tiếp.
			LastError: scan.LastError,                  // Mã lỗi, không có nội dung sự kiện.
			OpenGaps:  scan.OpenGaps,                   // Khoảng trống chưa quét xong.

			UnscannedSeconds: scan.UnscannedSeconds, // Còn bao nhiêu giây ghi kho chưa ai xét.
			// Luật tạm dừng đứng yên là đúng ý người dùng, không phải chậm lịch.
			Behind: scan.Active && now.Sub(scan.ScannedTo) > time.Duration(r.Content.EverySeconds)*time.Second+behindAfter,
		}
		if !scan.LastOKAt.IsZero() {
			out.Health.LastOkAt = timestamppb.New(scan.LastOKAt)
		}
	}
	return out
}

// contentMessage đổi nội dung một phiên bản sang khuôn gRPC. name là tên luật.
func contentMessage(name string, c ledger.RuleContent) *dev1.RuleContent {
	return &dev1.RuleContent{
		Query:           c.Query,           // Truy vấn pipe.
		EverySeconds:    c.EverySeconds,    // Chu kỳ chạy.
		WindowSeconds:   c.WindowSeconds,   // Cửa sổ đếm; 0 là luật lọc.
		AlertPerEvent:   c.AlertPerEvent,   // Cách gộp: mỗi sự kiện hay theo thực thể.
		EntityFields:    c.EntityFields,    // Trường tạo nên thực thể.
		GroupSeconds:    c.GroupSeconds,    // Độ dài cửa sổ gộp.
		CooldownSeconds: c.CooldownSeconds, // Khoảng cách tối thiểu giữa hai bản tin.
		SeverityId:      c.SeverityID,      // Mức độ; 0 là theo sự kiện.
		RiskScore:       c.RiskScore,       // Điểm rủi ro.
		Attack:          c.Attack,          // Mã MITRE ATT&CK.
		Name:            name,              // Tên luật.
		Description:     c.Description,     // Giải thích cho người xử lý.
	}
}
