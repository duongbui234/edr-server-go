package alertmanagement

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	integrations "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// EmailRuleServer là cổng gRPC quản trị quy tắc email (06.19 mục 22.1), chỉ API Gateway gọi. Nó kiểm người gọi và
// nội dung, gọi Store và đổi lỗi sang mã gRPC. Không có SQL ở đây.
type EmailRuleServer struct {
	alertsv1.UnimplementedEmailRuleServiceServer
	store *Store       // Nơi ghi quy tắc.
	log   *slog.Logger // Ghi chi tiết lỗi kho.
}

// NewEmailRuleServer dựng cổng gRPC quy tắc email trên store, ghi lỗi vào log.
func NewEmailRuleServer(store *Store, log *slog.Logger) *EmailRuleServer {
	return &EmailRuleServer{store: store, log: log}
}

// ListEmailRules trả mọi quy tắc chưa xoá và tình trạng phần chờ giao.
func (s *EmailRuleServer) ListEmailRules(ctx context.Context, req *alertsv1.ListEmailRulesRequest) (*alertsv1.ListEmailRulesResponse, error) {
	if _, err := s.caller(ctx, req.GetActor(), req.GetRequestId(), actionEmailRuleList, uuid.Nil); err != nil {
		return nil, err
	}
	list, err := s.store.ListEmailRules(ctx)
	if err != nil {
		return nil, s.ruleFailure(ctx, err)
	}
	out := &alertsv1.ListEmailRulesResponse{
		MaxRules:           contract.MaxEmailRules,   // Để trang nói còn thêm được mấy quy tắc.
		PendingMatches:     uint64(list.Pending),     // #nosec G115 -- count(*) không âm.
		ChangesPending:     list.ChangesPending,      // Người vừa gỡ còn có thể nhận thư.
		UndeliveredMatches: uint64(list.Undelivered), // #nosec G115 -- count(*) không âm.
		UnevaluatedAlerts:  uint64(list.Unevaluated), // #nosec G115 -- count(*) không âm.
		ServerTime:         timestamppb.New(list.ReadAt),
	}
	if list.OldestPending.Valid {
		out.OldestPendingAt = timestamppb.New(list.OldestPending.Time)
	}
	if list.GroupSyncedAt.Valid {
		out.GroupSyncedAt = timestamppb.New(list.GroupSyncedAt.Time)
	}
	for _, rule := range list.Rules {
		out.Rules = append(out.Rules, emailRuleMessage(rule))
	}
	return out, nil
}

// CreateEmailRule tạo một quy tắc.
func (s *EmailRuleServer) CreateEmailRule(ctx context.Context, req *alertsv1.CreateEmailRuleRequest) (*alertsv1.CreateEmailRuleResponse, error) {
	who, err := s.caller(ctx, req.GetActor(), req.GetRequestId(), actionEmailRuleCreate, uuid.Nil)
	if err != nil {
		return nil, err
	}
	spec, err := emailRuleSpec(req.GetSpec())
	if err != nil {
		return nil, err
	}
	rule, err := s.store.CreateEmailRule(ctx, who, spec)
	if err != nil {
		return nil, s.ruleFailure(ctx, err)
	}
	return &alertsv1.CreateEmailRuleResponse{Rule: emailRuleMessage(rule)}, nil
}

// UpdateEmailRule sửa, bật hoặc tắt một quy tắc.
func (s *EmailRuleServer) UpdateEmailRule(ctx context.Context, req *alertsv1.UpdateEmailRuleRequest) (*alertsv1.UpdateEmailRuleResponse, error) {
	id, idErr := uuid.Parse(req.GetRuleId())
	who, err := s.caller(ctx, req.GetActor(), req.GetRequestId(), actionEmailRuleUpdate, id)
	if err != nil {
		return nil, err
	}
	revision, ok := ruleRevision(req.GetRevision())
	if idErr != nil || !ok {
		return nil, status.Error(codes.InvalidArgument, "ID hoặc phiên bản quy tắc không hợp lệ")
	}
	spec, err := emailRuleSpec(req.GetSpec())
	if err != nil {
		return nil, err
	}
	rule, err := s.store.UpdateEmailRule(ctx, who, id, revision, spec)
	if err != nil {
		return nil, s.ruleFailure(ctx, err)
	}
	return &alertsv1.UpdateEmailRuleResponse{Rule: emailRuleMessage(rule)}, nil
}

// DeleteEmailRule xoá một quy tắc.
func (s *EmailRuleServer) DeleteEmailRule(ctx context.Context, req *alertsv1.DeleteEmailRuleRequest) (*alertsv1.DeleteEmailRuleResponse, error) {
	id, idErr := uuid.Parse(req.GetRuleId())
	who, err := s.caller(ctx, req.GetActor(), req.GetRequestId(), actionEmailRuleDelete, id)
	if err != nil {
		return nil, err
	}
	revision, ok := ruleRevision(req.GetRevision())
	if idErr != nil || !ok {
		return nil, status.Error(codes.InvalidArgument, "ID hoặc phiên bản quy tắc không hợp lệ")
	}
	if err := s.store.DeleteEmailRule(ctx, who, id, revision); err != nil {
		return nil, s.ruleFailure(ctx, err)
	}
	return &alertsv1.DeleteEmailRuleResponse{}, nil
}

// ruleRevision đổi revision của RPC sang cột bigint; false khi bằng 0 hay quá lớn.
func ruleRevision(revision uint64) (int64, bool) {
	if revision == 0 || revision > 1<<62 {
		return 0, false
	}
	return int64(revision), true
}

// caller kiểm người gọi của cả bốn RPC: Administrator có toàn bộ nhóm (Đ30), vì quy tắc gửi dữ liệu của mọi nhóm tới
// địa chỉ tuỳ ý. Bị từ chối thì ghi kiểm toán failure.
//
// Tham số:
//   - actor:     do API Gateway chuyển sau khi Identity & Access xác nhận phiên.
//   - requestID: ID yêu cầu HTTP trong thân RPC; thiếu thì lấy từ metadata.
//   - action:    hành động ghi kiểm toán khi từ chối.
//   - rule:      quy tắc đang nhắm tới, uuid.Nil khi không có.
//
// Trả PERMISSION_DENIED khi không đủ quyền.
func (s *EmailRuleServer) caller(ctx context.Context, actor *am.AdminActor, requestIDText, action string, rule uuid.UUID) (Actor, error) {
	viewer, err := newViewer(actor)
	if err != nil {
		return Actor{}, err
	}
	request, err := uuid.Parse(requestIDText)
	if err != nil || request == uuid.Nil {
		request = requestID(ctx)
	}
	who := Actor{ID: viewer.id, IP: viewer.ip, Request: request}
	if actor.GetRole() != auth.RoleAdministrator || !viewer.scope.All {
		// Không ghi được kiểm toán thì vẫn từ chối; Recorder đã ghi log và số đo.
		_ = s.store.RecordRuleDenied(ctx, who, action, rule)
		return Actor{}, status.Error(codes.PermissionDenied, "quy tắc email cần Administrator có toàn bộ nhóm")
	}
	return who, nil
}

// ruleFailure đổi lỗi của Store sang lỗi gRPC. Lỗi lạ được ghi log và trả câu chung.
func (s *EmailRuleServer) ruleFailure(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, ErrEmailRuleNotFound):
		return rpcerr.New(codes.NotFound, contract.Domain, contract.EmailRuleNotFoundReason, "không tìm thấy quy tắc email")
	case errors.Is(err, ErrEmailRuleConflict):
		return rpcerr.New(codes.Aborted, contract.Domain, contract.VersionConflictReason, "quy tắc đã được người khác lưu")
	case errors.Is(err, ErrEmailRuleName):
		return rpcerr.New(codes.AlreadyExists, contract.Domain, contract.EmailRuleNameReason, "tên quy tắc đã có")
	case errors.Is(err, ErrEmailRuleLimit):
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.EmailRuleLimitReason, "đã đủ số quy tắc email")
	case errors.Is(err, ErrEmailRuleGroup):
		return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.GroupUnknownReason, "chưa chọn được nhóm này")
	case errors.Is(err, audit.ErrWrite):
		return status.Error(codes.Unavailable, "chưa ghi được kiểm toán") // Recorder đã ghi log và số đo.
	case ctx.Err() != nil:
		return status.FromContextError(ctx.Err()).Err() // Người dùng đóng trang hay quá hạn của lời gọi.
	default:
		s.log.ErrorContext(ctx, "không xử lý được quy tắc email", "err", err)
		return status.Error(codes.Unavailable, "chưa xử lý được quy tắc email")
	}
}

// emailSources là bốn nguồn cảnh báo, đúng giá trị CHECK của cột sources, theo thứ tự lưu.
var emailSources = []string{"rule", "ioc", "endpoint", "system"}

// emailRuleSpec kiểm và chuẩn hoá nội dung người dùng gửi. Địa chỉ được đổi sang chữ thường và bỏ trùng trước khi đếm.
//
// Trả INVALID_ARGUMENT kèm mã của từng ô sai. Khoá "recipients.<i>" chỉ địa chỉ thứ i (đếm từ 0) của danh sách gửi
// lên, để trang đánh dấu đúng dòng. Nhóm có thật hay không do Store quyết.
func emailRuleSpec(in *alertsv1.EmailRuleSpec) (EmailRuleSpec, error) {
	fields := map[string]string{}
	spec := EmailRuleSpec{Name: strings.TrimSpace(in.GetName()), Enabled: in.GetEnabled()}
	switch {
	case spec.Name == "":
		fields["name"] = integrations.FieldRequired
	case utf8.RuneCountInString(spec.Name) > contract.MaxEmailRuleName:
		fields["name"] = integrations.FieldTooLarge
	// Tên đi vào tiêu đề thư: không ký tự điều khiển hay dấu ngắt dòng.
	case strings.ContainsFunc(spec.Name, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }):
		fields["name"] = integrations.FieldInvalid
	}
	if severity := in.GetMinSeverity(); severity < 2 || severity > 5 {
		fields["min_severity"] = integrations.FieldOutOfRange
	} else {
		spec.MinSeverity = int16(severity)
	}
	if digest := in.GetDigestMinutes(); digest < contract.MinDigestMinutes || digest > contract.MaxDigestMinutes {
		fields["digest_minutes"] = integrations.FieldOutOfRange
	} else {
		spec.DigestMinutes = int16(digest)
	}

	for _, source := range in.GetSources() {
		if !slices.Contains(emailSources, source) {
			fields["sources"] = integrations.FieldInvalid
		}
	}
	spec.Sources = slices.DeleteFunc(slices.Clone(emailSources), func(source string) bool {
		return !slices.Contains(in.GetSources(), source)
	})
	if len(in.GetSources()) == 0 {
		fields["sources"] = integrations.FieldRequired
	}

	spec.Recipients = []string{}
	seen := map[string]bool{}
	for i, value := range in.GetRecipients() {
		address := strings.ToLower(strings.Trim(value, " \t")) // Không cắt xuống dòng: địa chỉ có xuống dòng là sai.
		if address == "" {
			continue // Dòng trống của ô nhập.
		}
		if !validRecipient(address) {
			fields["recipients."+strconv.Itoa(i)] = integrations.FieldInvalid
			continue
		}
		if !seen[address] {
			seen[address] = true
			spec.Recipients = append(spec.Recipients, address)
		}
	}
	switch {
	case len(spec.Recipients) > contract.MaxRecipients:
		fields["recipients"] = integrations.FieldTooLarge
	case len(spec.Recipients) == 0 && !slices.ContainsFunc(slices.Collect(maps.Keys(fields)), isRecipientField):
		fields["recipients"] = integrations.FieldRequired
	}

	if group := in.GetGroupId(); group != "" { // Rỗng là "Mọi nhóm".
		id, err := uuid.Parse(group)
		if err != nil {
			fields["group_id"] = integrations.FieldInvalid
		}
		spec.GroupID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if len(fields) > 0 {
		return EmailRuleSpec{}, ruleValidationError(fields)
	}
	return spec, nil
}

// isRecipientField cho biết khoá lỗi có thuộc ô địa chỉ không.
func isRecipientField(field string) bool { return strings.HasPrefix(field, "recipients.") }

// validRecipient cho biết address là một địa chỉ ASCII trần dùng được: không tên hiển thị, không khoảng trắng hay
// xuống dòng, tối đa 254 byte (06.22 mục 23). Nhờ vậy địa chỉ không chèn được tiêu đề thư.
func validRecipient(address string) bool {
	if len(address) > contract.MaxEmailAddress {
		return false
	}
	for i := range len(address) {
		if address[i] <= ' ' || address[i] > '~' {
			return false
		}
	}
	parsed, err := mail.ParseAddress(address)
	// Chỉ nhận đúng địa chỉ trần: dạng "Tên <a@b>", "<a@b>" hay có chú thích đều cho Address khác chuỗi gửi lên.
	return err == nil && parsed.Name == "" && parsed.Address == address
}

// ruleValidationError dựng lỗi VALIDATION_FAILED kèm từng ô sai, không chép giá trị người dùng gõ.
func ruleValidationError(fields map[string]string) error {
	violations := make([]*errdetails.BadRequest_FieldViolation, 0, len(fields))
	for _, field := range slices.Sorted(maps.Keys(fields)) { // Thứ tự cố định để test và log ổn định.
		violations = append(violations, &errdetails.BadRequest_FieldViolation{Field: field, Reason: fields[field]})
	}
	st, err := status.New(codes.InvalidArgument, "quy tắc email không hợp lệ").WithDetails(
		&errdetails.ErrorInfo{Reason: contract.ValidationFailedReason, Domain: contract.Domain},
		&errdetails.BadRequest{FieldViolations: violations},
	)
	if err != nil {
		return status.Error(codes.Unavailable, "không dựng được lỗi trường")
	}
	return st.Err()
}

// emailRuleMessage đổi một quy tắc của kho sang message của hợp đồng.
func emailRuleMessage(r EmailRule) *alertsv1.EmailRule {
	group := ""
	if r.Spec.GroupID.Valid {
		group = r.Spec.GroupID.UUID.String()
	}
	return &alertsv1.EmailRule{
		RuleId: r.ID.String(),
		Spec: &alertsv1.EmailRuleSpec{
			Name: r.Spec.Name, MinSeverity: uint32(r.Spec.MinSeverity), GroupId: group, Sources: r.Spec.Sources, // #nosec G115 -- CHECK 2..5.
			Recipients: r.Spec.Recipients, DigestMinutes: uint32(r.Spec.DigestMinutes), Enabled: r.Spec.Enabled, // #nosec G115 -- CHECK 1..5.
		},
		Revision:     uint64(r.Revision), // #nosec G115 -- CHECK revision >= 1.
		UpdatedAt:    timestamppb.New(r.UpdatedAt),
		GroupName:    r.GroupName,
		GroupDeleted: r.GroupDeleted,
	}
}
