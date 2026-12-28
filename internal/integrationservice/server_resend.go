package integrationservice

// Hai RPC gửi lại bằng tay (06.22 mục 6.4 và 9.1): kiểm yêu cầu, hỏi topic chỗ bắt đầu và
// điểm dừng, rồi để kho tạo hay huỷ lần gửi lại cùng bản ghi kiểm toán. Việc gửi do
// goroutine gửi lại của luồng gửi làm.

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const (
	// resendReach là khoảng xa nhất gửi lại được theo giờ: hạn lưu của topic alert.
	resendReach = 7 * 24 * time.Hour
	// resendAhead: to quá now + resendAhead thì lấy đúng mốc đó (đồng hồ người dùng lệch).
	resendAhead = time.Minute
)

// resendTimes đọc khoảng giờ của một yêu cầu gửi lại theo giờ và kiểm nó.
//
// Tham số:
//   - req: yêu cầu của Administrator.
//   - now: giờ của dịch vụ.
//
// Trả khoảng [from, to) đã kẹp to, hoặc bảng trường sai (from, to → mã).
func resendTimes(req *integrationv1.StartSiemResendRequest, now time.Time) (from, to time.Time, violations map[string]string) {
	violations = map[string]string{}
	// read đọc một mốc của yêu cầu: vắng là REQUIRED, ngoài miền của Timestamp là INVALID.
	// name là tên ô trả về cho form; value lấy thẳng từ yêu cầu.
	read := func(name string, value *timestamppb.Timestamp) time.Time {
		switch {
		case value == nil:
			violations[name] = contract.FieldRequired
		case !value.IsValid():
			violations[name] = contract.FieldInvalid
		default:
			return value.AsTime()
		}
		return time.Time{}
	}
	from, to = read("from", req.GetFrom()), read("to", req.GetTo())
	if len(violations) > 0 {
		return from, to, violations
	}
	asked := to // Giữ mốc người dùng gõ: "to đứng trước from" và "cả khoảng ở tương lai" là hai lỗi khác nhau.
	if latest := now.Add(resendAhead); to.After(latest) {
		to = latest
	}
	switch {
	case from.Before(now.Add(-resendReach)): // Quá hạn lưu của topic: không còn gì để gửi.
		violations["from"] = contract.FieldOutOfRange
	case !from.Before(asked):
		violations["to"] = contract.FieldInvalid
	case !from.Before(to): // Cả khoảng nằm ở tương lai.
		violations["from"] = contract.FieldOutOfRange
	}
	return from, to, violations
}

// StartSiemResend tạo một lần gửi lại: theo khoảng giờ trong 7 ngày gần nhất, hoặc đúng một
// khoảng chưa gửi (gap_id).
//
// Lỗi: PERMISSION_DENIED khi không phải Administrator; INVALID_ARGUMENT kèm ô from, to hoặc
// gap_id; FAILED_PRECONDITION (SIEM_DISABLED, SIEM_RESEND_RUNNING); UNAVAILABLE khi không
// đọc, ghi được kho hay kiểm toán, hoặc không hỏi được broker.
func (s *Server) StartSiemResend(ctx context.Context, req *integrationv1.StartSiemResendRequest) (*integrationv1.StartSiemResendResponse, error) {
	who, err := requireAdmin(req.GetActor())
	if err != nil {
		return nil, err
	}
	job := newResend{ID: uuid.New(), Actor: who.id}
	if raw := req.GetGapId(); raw != "" {
		if job.Gap, err = uuid.Parse(raw); err != nil || job.Gap == uuid.Nil {
			return nil, validationError(map[string]string{"gap_id": contract.FieldInvalid})
		}
	} else {
		var violations map[string]string
		if job.From, job.To, violations = resendTimes(req, s.now()); len(violations) > 0 {
			return nil, validationError(violations)
		}
	}
	// Xem trước để trả đúng lý do cả khi broker đang hỏng; StartResend kiểm lại trong giao dịch.
	config, found, err := s.store.SiemConfig(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc cấu hình SIEM để gửi lại", "err", err)
		return nil, unavailable("chưa tạo được lần gửi lại")
	}
	if !found || !config.Enabled {
		return nil, resendRefused(contract.ReasonSIEMDisabled, "SIEM đang tắt")
	}
	if err := s.locate(ctx, &job); err != nil {
		s.log.ErrorContext(ctx, "hỏi topic cảnh báo để gửi lại", "err", err)
		return nil, unavailable("chưa tạo được lần gửi lại, thử lại sau")
	}

	request := requestID(req.GetRequestId())
	err = s.store.StartResend(ctx, job, func(from, to time.Time) audit.Event {
		details := map[string]any{"from": from.UTC().Format(time.RFC3339Nano), "to": to.UTC().Format(time.RFC3339Nano)}
		if job.Gap != uuid.Nil {
			details["gap_id"] = job.Gap.String()
		}
		return siemEvent(who, request, contract.ActionSIEMResend, "", details)
	})
	switch {
	case errors.Is(err, errSIEMDisabled):
		return nil, resendRefused(contract.ReasonSIEMDisabled, "SIEM đang tắt")
	case errors.Is(err, errResendRunning):
		return nil, resendRefused(contract.ReasonResendRunning, "đang có một lần gửi lại")
	case errors.Is(err, errGapUnusable):
		return nil, validationError(map[string]string{"gap_id": contract.FieldInvalid})
	case err != nil:
		s.log.ErrorContext(ctx, "tạo lần gửi lại", "err", err)
		return nil, unavailable("chưa tạo được lần gửi lại")
	}
	s.changed() // Báo goroutine gửi lại.
	return &integrationv1.StartSiemResendResponse{Id: job.ID.String()}, nil
}

// locate điền ID topic của job và, với lần gửi lại theo giờ, chỗ bắt đầu và điểm dừng. Hỏi
// broker trước giao dịch nên không giữ khoá dòng khi chờ mạng.
func (s *Server) locate(ctx context.Context, job *newResend) error {
	if s.topicHead == nil || s.topicRange == nil {
		return errors.New("dịch vụ chạy không có luồng gửi")
	}
	call, cancel := context.WithTimeout(ctx, headTimeout)
	defer cancel()
	if job.Gap != uuid.Nil { // Offset có sẵn ở khoảng; chỉ cần biết topic còn là topic đó.
		head, err := s.topicHead(call)
		job.TopicID = head.TopicID
		return err
	}
	found, err := s.topicRange(call, job.From)
	job.TopicID, job.Start, job.End, job.Truncated = found.TopicID, found.Start, found.End, found.Truncated
	return err
}

// resendRefused là lỗi FAILED_PRECONDITION mang reason để API Gateway đổi thành 409.
func resendRefused(reason, message string) error {
	return rpcerr.New(codes.FailedPrecondition, contract.Domain, reason, message)
}

// CancelSiemResend huỷ lần gửi lại đang chạy. Huỷ xong thì không dòng nào của nó được ghi
// thêm, trừ lô đang ghi dở.
//
// Lỗi: PERMISSION_DENIED khi không phải Administrator, NOT_FOUND, FAILED_PRECONDITION
// (SIEM_RESEND_NOT_RUNNING), UNAVAILABLE.
func (s *Server) CancelSiemResend(ctx context.Context, req *integrationv1.CancelSiemResendRequest) (*integrationv1.CancelSiemResendResponse, error) {
	who, err := requireAdmin(req.GetActor())
	if err != nil {
		return nil, err
	}
	notFound := rpcerr.New(codes.NotFound, contract.Domain, contract.ReasonResendNotFound, "không có lần gửi lại đó")
	id, err := uuid.Parse(req.GetId())
	if err != nil {
		return nil, notFound
	}
	event := siemEvent(who, requestID(req.GetRequestId()), contract.ActionSIEMResendCancel, "", map[string]any{"id": id.String()})
	err = s.store.CancelResend(ctx, id, event)
	switch {
	case errors.Is(err, errResendNotFound):
		return nil, notFound
	case errors.Is(err, errResendNotRunning):
		return nil, resendRefused(contract.ReasonResendNotRunning, "lần gửi lại đã kết thúc")
	case err != nil:
		s.log.ErrorContext(ctx, "huỷ lần gửi lại", "err", err)
		return nil, unavailable("chưa huỷ được lần gửi lại")
	}
	s.changed()
	return &integrationv1.CancelSiemResendResponse{}, nil
}
