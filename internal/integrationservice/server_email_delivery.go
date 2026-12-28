package integrationservice

// Cổng gRPC nhận cảnh báo cần gửi email từ Alert Management (LLD 06.22 mục 22.1 và 25,
// 06.19 mục 21): kiểm khuôn, làm sạch chuỗi, gọi kho và đổi lỗi sang mã gRPC. Bảng quyền
// chỉ cho danh tính alert-management gọi.

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"net"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Trần số phần tử của một yêu cầu (email.proto). Trần byte do gRPC giữ (mặc định 4 MiB).
const (
	maxDeliveryRules   = 200  // Quy tắc một lô.
	maxDeliveryMatches = 200  // Cảnh báo một lô.
	maxDeliveryUpdates = 200  // Cập nhật một lô.
	maxDeliveryNotices = 100  // Thư báo một lô.
	maxReconcileKeys   = 1000 // Khoá một lần đối soát.
	maxListNames       = 10   // Tên Máy, tên nhóm của một cảnh báo: CHECK của cột.
)

// Trần số ký tự của các chuỗi; chuỗi dài hơn bị cắt chứ không làm hỏng lô.
const (
	maxRuleNameRunes      = 100                       // CHECK của email_rule.name.
	maxDetectionNameRunes = 200                       // CHECK của email_item.detection_name.
	maxGroupNameRunes     = 200                       // Cột không có CHECK; chặn để thư không phình.
	maxHostnameRunes      = alertcontract.MaxHostname // Như trên.
)

// emailDelivery là phần EmailDeliveryService của cổng gRPC, dùng chung trường với Server.
type emailDelivery struct {
	integrationv1.UnimplementedEmailDeliveryServiceServer
	*Server
}

// DeliverEmailMatches ghi cả yêu cầu trong một giao dịch; trả OK nghĩa là đã lưu bền. Giao
// lại an toàn.
//
// Lỗi: INVALID_ARGUMENT (khuôn sai), UNAVAILABLE (kho lỗi tạm, gửi lại được), CANCELLED và
// DEADLINE_EXCEEDED (lời gọi đã bị bỏ), INTERNAL (kho hay mã từ chối: gửi nguyên lại cũng
// vậy, bên gọi tách lô).
func (s emailDelivery) DeliverEmailMatches(ctx context.Context, req *integrationv1.DeliverEmailMatchesRequest) (*integrationv1.DeliverEmailMatchesResponse, error) {
	in, err := parseDelivery(req)
	if err != nil {
		return nil, invalidDelivery(err)
	}
	closed, err := s.store.IntakeEmail(ctx, in, s.now())
	if err != nil {
		return nil, s.deliveryFailed(ctx, "nhận cảnh báo cần gửi email", err)
	}
	if s.emailQueued != nil {
		s.emailQueued(closed) // Đã commit: đánh thức worker, không chờ nhịp hỏi việc.
	}
	return &integrationv1.DeliverEmailMatchesResponse{}, nil
}

// ReconcileEmailMatches trả các khoá mà Integration Service chưa có, để Alert Management
// giao lại phần mất sau một lần khôi phục.
//
// Lỗi: như DeliverEmailMatches.
func (s emailDelivery) ReconcileEmailMatches(ctx context.Context, req *integrationv1.ReconcileEmailMatchesRequest) (*integrationv1.ReconcileEmailMatchesResponse, error) {
	keys := req.GetKeys()
	if len(keys) > maxReconcileKeys {
		return nil, invalidDelivery(errors.New("quá 1.000 khoá"))
	}
	rules := make([]uuid.UUID, len(keys))
	alerts := make([][]byte, len(keys))
	matched := make([]time.Time, len(keys))
	for i, key := range keys {
		rule, err := uuid.Parse(key.GetRuleId())
		if err != nil || len(key.GetAlertId()) != len(alertcontract.AlertID{}) {
			return nil, invalidDelivery(errors.New("khoá sai khuôn"))
		}
		at, err := timeOf(key.GetMatchedAt())
		if err != nil || at == nil {
			return nil, invalidDelivery(errors.New("khoá thiếu lúc khớp"))
		}
		rules[i], alerts[i], matched[i] = rule, key.GetAlertId(), *at
	}
	missing, err := s.store.MissingEmailMatches(ctx, rules, alerts, matched)
	if err != nil {
		return nil, s.deliveryFailed(ctx, "đối soát cảnh báo cần gửi email", err)
	}
	out := &integrationv1.ReconcileEmailMatchesResponse{}
	for _, i := range missing {
		out.Missing = append(out.Missing, keys[i]) // Trả đúng khoá bên gọi đã gửi.
	}
	return out, nil
}

// invalidDelivery dựng lỗi INVALID_ARGUMENT. err là câu của chính dịch vụ, không chép giá
// trị bên gọi gửi.
func invalidDelivery(err error) error {
	return rpcerr.New(codes.InvalidArgument, contract.Domain, contract.ReasonValidationFailed, err.Error())
}

// deliveryFailed ghi log một lỗi kho của hai RPC trên và đổi nó sang mã gRPC.
func (s emailDelivery) deliveryFailed(ctx context.Context, what string, err error) error {
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return status.Error(codes.Canceled, "lời gọi đã bị huỷ")
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "lời gọi quá hạn")
	case storeTransient(err):
		s.log.WarnContext(ctx, what, storeErrorAttrs(err)...)
		return unavailable("kho tạm thời không dùng được")
	default:
		s.log.ErrorContext(ctx, what, storeErrorAttrs(err)...)
		return status.Error(codes.Internal, "kho từ chối yêu cầu")
	}
}

// storeTransient cho biết lỗi của một câu SQL có tự hết khi làm lại không (mục 22.1 và 22.3):
// mất kết nối, hết giờ, tranh chấp, hết chỗ. Lỗi còn lại, gồm dữ liệu bị từ chối và lỗi quét
// kết quả, làm lại cũng vậy.
func storeTransient(err error) bool {
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		for _, class := range []string{"08", "40", "53", "57", "58", "55P03"} {
			if strings.HasPrefix(pg.Code, class) {
				return true
			}
		}
		return false
	}
	// Không có SQLSTATE: lỗi trên đường tới PostgreSQL, không phải câu trả lời của nó.
	for _, target := range []error{driver.ErrBadConn, sql.ErrConnDone, sql.ErrTxDone, pgconn.ErrConnClosed,
		io.EOF, io.ErrUnexpectedEOF, context.DeadlineExceeded, context.Canceled} {
		if errors.Is(err, target) {
			return true
		}
	}
	var network net.Error
	_, connecting := errors.AsType[*pgconn.ConnectError](err)
	return connecting || errors.As(err, &network) || pgconn.SafeToRetry(err) || pgconn.Timeout(err)
}

// storeErrorAttrs là các trường log của một lỗi kho. Lỗi của PostgreSQL chỉ ghi mã, bảng và
// ràng buộc: thông điệp của nó có thể kèm giá trị trong hàng, như địa chỉ người nhận.
func storeErrorAttrs(err error) []any {
	if pg, ok := errors.AsType[*pgconn.PgError](err); ok {
		return []any{"sqlstate", pg.Code, "table", pg.TableName, "constraint", pg.ConstraintName}
	}
	return []any{"err", err}
}

// parseDelivery kiểm khuôn một lô và làm sạch mọi chuỗi. Lỗi là câu của dịch vụ, không chép
// giá trị bên gọi gửi.
func parseDelivery(req *integrationv1.DeliverEmailMatchesRequest) (emailIntake, error) {
	var in emailIntake
	switch {
	case len(req.GetRules()) > maxDeliveryRules:
		return in, errors.New("quá 200 quy tắc")
	case len(req.GetMatches()) > maxDeliveryMatches:
		return in, errors.New("quá 200 cảnh báo")
	case len(req.GetUpdates()) > maxDeliveryUpdates:
		return in, errors.New("quá 200 cập nhật")
	case len(req.GetNotices()) > maxDeliveryNotices:
		return in, errors.New("quá 100 thư báo")
	}
	rules := map[uuid.UUID]bool{}
	for _, rule := range req.GetRules() {
		parsed, err := parseDeliveryRule(rule)
		if err != nil {
			return in, err
		}
		if rules[parsed.RuleID] {
			return in, errors.New("quy tắc lặp trong một yêu cầu")
		}
		rules[parsed.RuleID] = true
		in.rules = append(in.rules, parsed)
	}
	for i, match := range req.GetMatches() {
		parsed, err := parseDeliveryMatch(match)
		if err != nil {
			return in, err
		}
		if !rules[parsed.RuleID] {
			return in, errors.New("cảnh báo của quy tắc không có trong yêu cầu")
		}
		parsed.Ord = i
		in.matches = append(in.matches, parsed)
	}
	for _, update := range req.GetUpdates() {
		rule, err := uuid.Parse(update.GetRuleId())
		if err != nil || len(update.GetAlertId()) != len(alertcontract.AlertID{}) || !validSeverity(update.GetSeverityId()) {
			return in, errors.New("cập nhật sai khuôn")
		}
		in.updates = append(in.updates, intakeUpdate{
			RuleID: rule, AlertID: hex.EncodeToString(update.GetAlertId()),
			Closed: update.GetClosed(), SeverityID: update.GetSeverityId(),
		})
	}
	for _, notice := range req.GetNotices() {
		id, err := uuid.Parse(notice.GetNoticeId())
		if err != nil {
			return in, errors.New("thư báo sai khuôn")
		}
		rule, err := uuid.Parse(notice.GetRuleId())
		if err != nil || !rules[rule] {
			return in, errors.New("thư báo của quy tắc không có trong yêu cầu")
		}
		in.notices = append(in.notices, intakeNotice{NoticeID: id, RuleID: rule, GroupName: columnText(notice.GetGroupName(), maxGroupNameRunes)})
	}
	return in, nil
}

// parseDeliveryRule kiểm một ảnh quy tắc: ID, 1–20 địa chỉ chữ thường, cửa sổ 1–5 phút.
func parseDeliveryRule(rule *integrationv1.EmailRuleSnapshot) (intakeRule, error) {
	id, err := uuid.Parse(rule.GetRuleId())
	if err != nil {
		return intakeRule{}, errors.New("ID quy tắc sai khuôn")
	}
	out := intakeRule{RuleID: id, Name: columnText(rule.GetName(), maxRuleNameRunes), DigestMinutes: rule.GetDigestMinutes()}
	if out.Name == "" { // CHECK đòi ít nhất 1 ký tự.
		out.Name = "(không tên)"
	}
	if out.DigestMinutes < 1 || out.DigestMinutes > 5 {
		return intakeRule{}, errors.New("cửa sổ gom ngoài 1–5 phút")
	}
	if len(rule.GetRecipients()) < 1 || len(rule.GetRecipients()) > alertmanagementcontract.MaxRecipients {
		return intakeRule{}, errors.New("quy tắc phải có 1–20 người nhận")
	}
	seen := map[string]bool{}
	for _, address := range rule.GetRecipients() {
		// Địa chỉ đi vào lệnh RCPT và tiêu đề To, nên kiểm lại dù Alert Management đã kiểm.
		lower, ok := email.ParseAddress(address)
		if !ok || lower != address {
			return intakeRule{}, errors.New("địa chỉ người nhận sai khuôn")
		}
		if !seen[address] {
			seen[address] = true
			out.Recipients = append(out.Recipients, address)
		}
	}
	if group := rule.GetGroupId(); group != "" {
		parsed, err := uuid.Parse(group)
		if err != nil {
			return intakeRule{}, errors.New("ID nhóm sai khuôn")
		}
		out.GroupID = &parsed
	}
	return out, nil
}

// parseDeliveryMatch kiểm một cảnh báo đã khớp và đổi nó sang hàng của insert_matches.
func parseDeliveryMatch(match *integrationv1.EmailMatch) (intakeMatch, error) {
	rule, err := uuid.Parse(match.GetRuleId())
	if err != nil || len(match.GetAlertId()) != len(alertcontract.AlertID{}) || !validSeverity(match.GetSeverityId()) {
		return intakeMatch{}, errors.New("cảnh báo sai khuôn")
	}
	matched, err1 := timeOf(match.GetMatchedAt())
	first, err2 := timeOf(match.GetFirstSeenAt())
	last, err3 := timeOf(match.GetLastSeenAt())
	topic, err4 := timeOf(match.GetTopicAt())
	if errors.Join(err1, err2, err3, err4) != nil || matched == nil {
		return intakeMatch{}, errors.New("mốc giờ của cảnh báo sai khuôn")
	}
	return intakeMatch{
		RuleID: rule, AlertID: hex.EncodeToString(match.GetAlertId()), SeverityID: match.GetSeverityId(),
		DetectionName: columnText(match.GetDetectionName(), maxDetectionNameRunes),
		MachineCount:  int32(min(match.GetMachineCount(), math.MaxInt32)), // #nosec G115 -- đã chặn trần.
		Hostnames:     columnTexts(match.GetHostnames(), maxHostnameRunes),
		GroupNames:    columnTexts(match.GetGroupNames(), maxGroupNameRunes),
		EventCount:    int64(min(match.GetEventCount(), math.MaxInt64)), // #nosec G115 -- đã chặn trần.
		FirstSeenAt:   first, LastSeenAt: last, MatchedAt: *matched, TopicAt: topic,
		Closed: match.GetClosed(), TooOld: match.GetTooOld(), Redelivery: match.GetRedelivery(),
		// Tuổi âm chỉ do đồng hồ; trần một năm để phép trừ khoảng thời gian không tràn.
		AgeSeconds: min(max(match.GetAge().AsDuration(), 0), 365*24*time.Hour).Seconds(),
	}, nil
}

// validSeverity cho biết severity nằm trong thang 2 Thấp … 5 Nghiêm trọng.
func validSeverity(severity uint32) bool {
	return severity >= alertcontract.SeverityLow && severity <= alertcontract.SeverityCritical
}

// timeOf đổi một Timestamp tuỳ chọn: vắng là nil, ngoài miền là lỗi. Cắt về micro giây, độ
// chính xác của timestamptz, để giá trị ghi và giá trị đối soát so bằng nhau.
func timeOf(value *timestamppb.Timestamp) (*time.Time, error) {
	if value == nil {
		return nil, nil
	}
	if err := value.CheckValid(); err != nil {
		return nil, err
	}
	at := value.AsTime().Truncate(time.Microsecond)
	return &at, nil
}

// columnText bỏ ký tự điều khiển (gồm byte 0 mà PostgreSQL không nhận) rồi cắt còn limit ký
// tự.
func columnText(value string, limit int) string {
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
	runes := 0
	for i := range value {
		if runes == limit {
			return value[:i]
		}
		runes++
	}
	return value
}

// columnTexts là columnText trên tối đa 10 phần tử đầu; không bao giờ trả nil, vì cột mảng
// là NOT NULL.
func columnTexts(values []string, limit int) []string {
	out := make([]string, 0, maxListNames)
	for _, value := range values[:min(len(values), maxListNames)] {
		out = append(out, columnText(value, limit))
	}
	return out
}
