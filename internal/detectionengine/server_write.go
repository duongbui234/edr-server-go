package detectionengine

// Các RPC ghi của trang Luật: CreateRule, AddRuleVersion, CheckQuery và SetRuleMode
// (06.16 mục 10). Chạy thử trên dữ liệu cũ ở server_preview.go.
// Mọi lời gọi ghi bị từ chối, dù vì quyền, vì sửa chồng hay vì nội dung sai, đều để
// lại một dòng kiểm toán; lần ghi được thì kiểm toán nằm cùng giao dịch ở gói ledger.

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/protoadapt"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	dev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// CreateRule tạo luật SOC ở chế độ Nháp với phiên bản 1. Trả các mã lỗi ghi ở proto.
func (s *server) CreateRule(ctx context.Context, req *dev1.CreateRuleRequest) (*dev1.CreateRuleResponse, error) {
	by, err := s.writer(ctx, req.GetActor(), ledger.ActionCreate, uuid.Nil)
	if err != nil {
		return nil, err
	}
	in := checkContent(req.GetContent())
	if !in.ok() {
		return nil, s.refuseContent(ctx, by, ledger.ActionCreate, uuid.Nil, in)
	}
	rule, err := s.book.CreateRule(ctx, s.audit, by, in.name, in.content)
	if err != nil {
		return nil, s.writeFailure(ctx, by, ledger.ActionCreate, uuid.Nil, err)
	}
	return &dev1.CreateRuleResponse{Rule: ruleMessage(rule, time.Time{})}, nil // Nháp không quét nên không cần giờ kho.
}

// AddRuleVersion thêm phiên bản cho luật SOC và dùng ngay. Trả các mã lỗi ghi ở proto.
func (s *server) AddRuleVersion(ctx context.Context, req *dev1.AddRuleVersionRequest) (*dev1.AddRuleVersionResponse, error) {
	id, parseErr := uuid.Parse(req.GetRuleId()) // ID sai khuôn thì không có luật nào để kiểm toán; uuid.Nil ghi ô trống.
	by, err := s.writer(ctx, req.GetActor(), ledger.ActionUpdate, id)
	if err != nil {
		return nil, err
	}
	if parseErr != nil {
		return nil, status.Error(codes.InvalidArgument, "ID luật không hợp lệ")
	}
	in := checkContent(req.GetContent())
	if !in.ok() {
		return nil, s.refuseContent(ctx, by, ledger.ActionUpdate, id, in)
	}
	rule, err := s.book.AddVersion(ctx, s.audit, by, id, req.GetExpectedChangeSeq(), in.name, in.content)
	if err != nil {
		return nil, s.writeFailure(ctx, by, ledger.ActionUpdate, id, err)
	}
	return &dev1.AddRuleVersionResponse{Rule: ruleMessage(rule, s.storeNow(ctx))}, nil
}

// SetRuleMode đổi chế độ một luật (06.16 mục 3.2). Trả các mã lỗi ghi ở proto.
func (s *server) SetRuleMode(ctx context.Context, req *dev1.SetRuleModeRequest) (*dev1.SetRuleModeResponse, error) {
	id, parseErr := uuid.Parse(req.GetRuleId()) // Như AddRuleVersion: ID sai khuôn thì uuid.Nil.
	mode := contract.ModeName(req.GetMode())    // Rỗng khi giá trị lạ hoặc UNSPECIFIED.
	action := ledger.ModeAction(mode)           // Hành động theo chế độ được yêu cầu, cho kiểm toán.
	by, err := s.writer(ctx, req.GetActor(), action, id)
	if err != nil {
		return nil, err
	}
	if parseErr != nil {
		return nil, status.Error(codes.InvalidArgument, "ID luật không hợp lệ")
	}
	if action == ledger.ActionSetMode { // Nháp hoặc giá trị lạ: không luật nào đặt được.
		s.refused(ctx, by, action, id, "mode_invalid")
		return nil, status.Error(codes.InvalidArgument, "chế độ không đặt được")
	}
	change := ledger.ModeChange{
		Rule:     id,                         // Luật cần đổi.
		Expected: req.GetExpectedChangeSeq(), // Bản người đổi đang thấy.
		Mode:     mode,                       // Chế độ muốn có.

		ConfirmUntrialled: req.GetConfirmUntrialled(), // Chỉ có nghĩa khi bật luật chưa từng thử.
	}
	rule, rewound, err := s.book.SetMode(ctx, s.audit, by, change, runnable, s.safeHorizon)
	if err != nil {
		return nil, s.writeFailure(ctx, by, action, id, err)
	}
	if rewound {
		s.log.WarnContext(ctx, clockBackMessage)
	}
	return &dev1.SetRuleModeResponse{Rule: ruleMessage(rule, s.storeNow(ctx))}, nil
}

// runnable cho biết truy vấn của r dịch được không, bằng đúng hàm vòng quét dùng.
func runnable(r ledger.Rule) error {
	_, err := compile(r)
	return err
}

// modeHorizonTimeout là hạn hỏi mốc an toàn khi đổi chế độ. Ngắn hơn hạn 5 giây của
// API Gateway, để kho treo vẫn kịp ghi kiểm toán và trả lỗi nói rõ; SetMode cũng gọi
// nó khi đang giữ khoá trong một giao dịch.
const modeHorizonTimeout = 3 * time.Second

// safeHorizon đọc mốc an toàn của kho với hạn modeHorizonTimeout.
func (s *server) safeHorizon(ctx context.Context) (eventread.Horizon, error) {
	ctx, cancel := context.WithTimeout(ctx, modeHorizonTimeout)
	defer cancel()
	return s.horizon(ctx)
}

// CheckQuery kiểm câu truy vấn của một nội dung đang soạn, không lưu gì và không ghi
// kiểm toán. Câu sai không phải lỗi gRPC: chỗ sai nằm trong problems, rỗng khi câu
// dùng được. Trả PERMISSION_DENIED khi actor không được viết luật.
func (s *server) CheckQuery(_ context.Context, req *dev1.CheckQueryRequest) (*dev1.CheckQueryResponse, error) {
	if err := checkActor(req.GetActor()); err != nil {
		return nil, err
	}
	if !canWrite(req.GetActor().GetRole()) {
		return nil, status.Error(codes.PermissionDenied, "vai trò này không được viết luật")
	}
	return &dev1.CheckQueryResponse{Problems: checkContent(req.GetContent()).problems}, nil
}

// canWrite cho biết vai trò role được viết luật (rules.write, 06.16 mục 10).
func canWrite(role string) bool { return role == auth.RoleAdministrator || role == auth.RoleSOCAnalyst }

// writer xác nhận actor được ghi luật và trả người làm thay đổi. Kiểm lại vai trò ở
// đây dù Identity & Access đã kiểm, để lỗi ở API Gateway không thành quyền ghi cho
// Read-only.
//
// Tham số:
//   - action, id: việc đang thử, cho dòng kiểm toán khi bị từ chối; id là uuid.Nil khi
//     tạo luật.
//
// Trả PERMISSION_DENIED khi danh tính thiếu, IP sai dạng hoặc vai trò không được ghi.
func (s *server) writer(ctx context.Context, actor *am.AdminActor, action string, id uuid.UUID) (ledger.Author, error) {
	by, err := author(ctx, actor)
	if err != nil {
		return ledger.Author{}, err
	}
	if !canWrite(actor.GetRole()) {
		s.refused(ctx, by, action, id, "forbidden")
		return ledger.Author{}, status.Error(codes.PermissionDenied, "vai trò này không được viết luật")
	}
	return by, nil
}

// author dựng người làm thay đổi từ danh tính API Gateway chuyển tới, để ghi vào phiên bản luật và kiểm toán. Chưa kiểm
// vai trò có được làm việc đó không.
//
// Trả PERMISSION_DENIED khi danh tính thiếu, vai trò lạ, IP sai dạng hoặc phạm vi nhóm sai.
func author(ctx context.Context, actor *am.AdminActor) (ledger.Author, error) {
	view, err := viewerScope(actor) // Số đếm trong phản hồi của lần ghi cũng theo phạm vi nhóm.
	if err != nil {
		return ledger.Author{}, err
	}
	ip, err := netip.ParseAddr(actor.GetIp())
	if err != nil || ip.Zone() != "" {
		return ledger.Author{}, status.Error(codes.PermissionDenied, "thiếu địa chỉ của người dùng")
	}
	// UserID: viewerScope đã kiểm UUID. Request: nối dòng kiểm toán với log của API Gateway.
	return ledger.Author{UserID: uuid.MustParse(actor.GetUserId()), IP: ip, Request: requestID(ctx), View: view}, nil
}

// refused ghi một lần bị từ chối. Không ghi được thì vẫn từ chối: Recorder đã ghi log
// và số đo.
func (s *server) refused(ctx context.Context, by ledger.Author, action string, id uuid.UUID, reason string) {
	_ = s.book.Refused(ctx, s.audit, by, action, id, reason)
}

// refuseContent trả lỗi INVALID_ARGUMENT kèm mọi chỗ sai của nội dung, sau khi ghi
// kiểm toán. Reason là QUERY_INVALID khi câu truy vấn sai, không thì CONTENT_INVALID.
func (s *server) refuseContent(ctx context.Context, by ledger.Author, action string, id uuid.UUID, in checked) error {
	reason, audited := contract.ContentInvalidReason, "content_invalid"
	if len(in.problems) > 0 {
		reason, audited = contract.QueryInvalidReason, "query_invalid"
	}
	s.refused(ctx, by, action, id, audited)
	// Reason, Domain: bên gọi rẽ nhánh theo cặp này, không theo câu chữ.
	details := []protoadapt.MessageV1{&errdetails.ErrorInfo{Reason: reason, Domain: contract.Domain}}
	if len(in.violations) > 0 {
		details = append(details, &errdetails.BadRequest{FieldViolations: in.violations})
	}
	for _, p := range in.problems {
		details = append(details, p)
	}
	base := status.New(codes.InvalidArgument, "nội dung luật chưa dùng được")
	full, err := base.WithDetails(details...)
	if err != nil { // Chỉ xảy ra khi không tuần tự hoá được detail; vẫn trả đúng mã lỗi.
		return base.Err()
	}
	return full.Err()
}

// writeFailure đổi lỗi ghi sổ luật sang lỗi gRPC. Lần bị từ chối vì nghiệp vụ được ghi
// kiểm toán ở đây, sau khi giao dịch đã huỷ. Lỗi hạ tầng chỉ vào log: bên gọi không
// thấy câu SQL hay tên bảng.
func (s *server) writeFailure(ctx context.Context, by ledger.Author, action string, id uuid.UUID, err error) error {
	switch {
	case errors.Is(err, ledger.ErrRuleNotFound):
		s.refused(ctx, by, action, id, "rule_not_found")
		return rpcerr.New(codes.NotFound, contract.Domain, contract.NotFoundReason, "không tìm thấy luật")
	case errors.Is(err, ledger.ErrRuleNotEditable):
		s.refused(ctx, by, action, id, "not_editable")
		return rpcerr.New(codes.PermissionDenied, contract.Domain, contract.NotEditableReason, "luật đi kèm server chỉ nhân bản được")
	case errors.Is(err, ledger.ErrRuleChanged):
		s.refused(ctx, by, action, id, "rule_changed")
		return rpcerr.New(codes.Aborted, contract.Domain, contract.ChangedReason, "người khác vừa sửa luật")
	case errors.Is(err, ledger.ErrModeNotAllowed):
		s.refused(ctx, by, action, id, "mode_not_allowed")
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.ModeNotAllowedReason, "không đổi được sang chế độ này")
	case errors.Is(err, ledger.ErrRuleNotTrialled):
		s.refused(ctx, by, action, id, "not_trialled")
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.NotTrialledReason, "luật chưa từng chạy thử, cần xác nhận")
	case errors.Is(err, ledger.ErrFilterLimit):
		s.refused(ctx, by, action, id, "limit_filter")
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.FilterLimitReason, "đã đủ số luật lọc đang chạy")
	case errors.Is(err, ledger.ErrCountingLimit):
		s.refused(ctx, by, action, id, "limit_counting")
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.CountingLimitReason, "đã đủ số luật đếm đang chạy")
	case errors.Is(err, ledger.ErrFrequentCountingLimit):
		s.refused(ctx, by, action, id, "limit_frequent_counting")
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.FrequentCountingLimitReason, "đã đủ số luật đếm chạy dày đang chạy")
	case errors.Is(err, ledger.ErrRuleNotRunnable):
		s.refused(ctx, by, action, id, "query_invalid")
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.NotRunnableReason, "truy vấn của luật không chạy được")
	case errors.Is(err, ledger.ErrHorizonUnknown) && ctx.Err() == nil:
		s.log.WarnContext(ctx, "không đọc được mốc an toàn của kho để đổi chế độ, chạy thử hay quét lại", "action", action, "err", err)
		s.refused(ctx, by, action, id, "store_unavailable")
		return status.Error(codes.Unavailable, "chưa đọc được mốc an toàn của kho sự kiện")
	case errors.Is(err, ledger.ErrVersionNotFound):
		s.refused(ctx, by, action, id, "version_not_found")
		return rpcerr.New(codes.NotFound, contract.Domain, contract.NotFoundReason, "không tìm thấy phiên bản của luật")
	case errors.Is(err, ledger.ErrPreviewRunning):
		s.refused(ctx, by, action, id, "preview_running")
		return rpcerr.New(codes.ResourceExhausted, contract.Domain, contract.PreviewRunningReason, "luật đang có lượt chạy thử")
	case errors.Is(err, ledger.ErrScanNotFound):
		s.refused(ctx, by, action, id, "scan_not_found")
		return rpcerr.New(codes.NotFound, contract.Domain, contract.ScanNotFoundReason, "không tìm thấy lượt chạy thử")
	case errors.Is(err, ledger.ErrPreviewNotRunning):
		s.refused(ctx, by, action, id, "preview_not_running")
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.PreviewNotRunningReason, "lượt chạy thử đã xong hoặc đã huỷ")
	case errors.Is(err, ledger.ErrGapNotFound):
		s.refused(ctx, by, action, id, "gap_not_found")
		return rpcerr.New(codes.NotFound, contract.Domain, contract.GapNotFoundReason, "không tìm thấy khoảng trống")
	case errors.Is(err, ledger.ErrGapNotWaiting):
		s.refused(ctx, by, action, id, "gap_not_waiting")
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.GapNotWaitingReason, "khoảng trống không còn chờ quyết")
	case errors.Is(err, ledger.ErrGapChanged):
		s.refused(ctx, by, action, id, "gap_changed")
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.GapChangedReason, "khoảng trống đã đổi từ lúc người quyết xem")
	case errors.Is(err, ledger.ErrRuleNotRunning):
		s.refused(ctx, by, action, id, "rule_not_running")
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.RuleNotRunningReason, "luật không chạy nên không quét lại được")
	case errors.Is(err, ledger.ErrRescanRange):
		s.refused(ctx, by, action, id, "range_invalid")
		return rpcerr.New(codes.InvalidArgument, contract.Domain, contract.RescanRangeInvalidReason, "đoạn quét lại không dùng được")
	case errors.Is(err, audit.ErrWrite):
		return status.Error(codes.Unavailable, "chưa ghi được kiểm toán") // Recorder đã ghi log và số đo.
	case ctx.Err() != nil:
		return status.FromContextError(ctx.Err()).Err()
	}
	s.log.ErrorContext(ctx, "không lưu được luật", "action", action, "err", err)
	return status.Error(codes.Unavailable, "chưa lưu được luật")
}

// requestID lấy ID yêu cầu do API Gateway cấp trong metadata, để kiểm toán nối được
// với log. Không có hoặc sai khuôn thì tự sinh, vì cột request_id không được rỗng.
func requestID(ctx context.Context) uuid.UUID {
	if values := metadata.ValueFromIncomingContext(ctx, auth.RequestIDMetadata); len(values) == 1 {
		if id, err := uuid.Parse(values[0]); err == nil && id != uuid.Nil {
			return id
		}
	}
	return uuid.New()
}
