package integrationservice

// Ba RPC cấu hình máy chủ email của EmailAdminService (LLD 06.22 mục 21, 25.2 và 26): đọc,
// lưu và gửi thử. Lịch sử gửi chưa làm nên rơi về Unimplemented.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
)

// Hạn của một lần gửi thử. Người bấm đang chờ và API Gateway chỉ chờ RPC 45 giây, nên
// ngắn hơn hai hạn của việc gửi thật (mục 21.1): 10 giây nối, 25 giây hội thoại, 8 giây chờ
// trả lời sau dấu chấm.
const (
	testSessionTimeout = 25 * time.Second
	testReplyTimeout   = 8 * time.Second
)

// emailAdmin là cổng gRPC của EmailAdminService. Nó dùng chung kho, log và đồng hồ với
// Server.
type emailAdmin struct {
	integrationv1.UnimplementedEmailAdminServiceServer
	*Server
}

// GetSmtpConfig trả cấu hình máy chủ email cho form của Administrator, không có mật khẩu
// hay bản mã của nó: chỉ cho biết đã lưu và còn mở được hay không. Chưa khai thì version là
// 0.
//
// Lỗi: PERMISSION_DENIED khi không phải Administrator toàn bộ nhóm, UNAVAILABLE khi không
// đọc được kho.
func (s emailAdmin) GetSmtpConfig(ctx context.Context, req *integrationv1.GetSmtpConfigRequest) (*integrationv1.GetSmtpConfigResponse, error) {
	if _, err := requireAdmin(req.GetActor()); err != nil {
		return nil, err
	}
	config, found, err := s.store.SmtpConfig(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc cấu hình máy chủ email", "err", err)
		return nil, unavailable("chưa đọc được cấu hình máy chủ email")
	}
	if !found {
		return &integrationv1.GetSmtpConfigResponse{SecretReadable: true}, nil
	}
	return &integrationv1.GetSmtpConfigResponse{
		Version:        config.Version,
		Host:           config.Host,
		Port:           uint32(config.Port),
		TlsMode:        contract.TLSModeOf(config.TLSMode),
		Ca:             certificateInfos(config.CAPEM),
		Username:       config.Username,
		HasPassword:    config.PasswordSealed != nil,
		SecretReadable: s.passwordReadable(config),
		FromAddress:    config.FromAddress,
		Enabled:        config.Enabled,
	}, nil
}

// SaveSmtpConfig lưu cấu hình máy chủ email, bật hoặc tắt, cùng bản ghi kiểm toán. Không
// nối thử: gửi thử là RPC riêng. Lưu xong thì báo vòng thăm dò.
//
// Lỗi: PERMISSION_DENIED; INVALID_ARGUMENT kèm từng ô sai (gồm SECRET_REQUIRED khi đổi đích
// mà giữ mật khẩu cũ); ABORTED khi người khác đã lưu; FAILED_PRECONDITION khi bật mà dịch vụ
// không biết địa chỉ Web Console; UNAVAILABLE khi không ghi được kho hay kiểm toán, hoặc
// chưa có tệp khoá.
func (s emailAdmin) SaveSmtpConfig(ctx context.Context, req *integrationv1.SaveSmtpConfigRequest) (*integrationv1.SaveSmtpConfigResponse, error) {
	defer clear(req.GetPassword()) // Mật khẩu trong yêu cầu được xoá ở mọi nhánh, kể cả khi bị từ chối.
	who, err := requireAdmin(req.GetActor())
	if err != nil {
		return nil, err
	}
	request := requestID(req.GetRequestId())
	draft, violations := parseSmtpDraft(req)
	if len(violations) > 0 {
		s.refuseSMTP(ctx, who, request, "validation_failed", map[string]any{"fields": violations})
		return nil, validationError(violations)
	}
	// Thư mang liên kết tới Web Console; không biết địa chỉ thì không bật (mục 28).
	if draft.enabled && s.consoleOrigin == "" {
		s.refuseSMTP(ctx, who, request, "console_origin_required", nil)
		return nil, rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.ReasonConsoleOriginRequired,
			"chưa khai EDR_API_GATEWAY_ORIGIN nên chưa bật được")
	}
	// Đọc tệp khoá trước khi mở giao dịch: thiếu tệp thì không đụng tới database.
	var box *secretbox.Box
	if draft.password != nil {
		if box, err = secretbox.Load(s.keyDir, s.keyVersion); err != nil {
			s.log.ErrorContext(ctx, "chưa dùng được tệp khoá để lưu bí mật", "err", err)
			return nil, unavailable("chưa lưu được bí mật")
		}
	}
	version, err := s.store.SaveSmtpConfig(ctx, draft.version, who.id, s.now(), func(current *smtpConfig) (smtpConfig, audit.Event, error) {
		next, changed, err := draft.apply(current, func(next smtpConfig, password []byte) ([]byte, string) {
			return box.Seal(password, smtpPasswordAAD(next)), box.Version()
		})
		if err != nil {
			return smtpConfig{}, audit.Event{}, err
		}
		details := map[string]any{
			"changed": changed, "host": next.Host, "port": next.Port, "tls_mode": next.TLSMode,
			"from_address": next.FromAddress, "username": next.Username, "enabled": next.Enabled,
		}
		if next.CAPEM != "" { // Dấu SHA-256: đủ để biết đã đổi sang CA nào.
			details["ca_sha256"] = digest(next.CAPEM)
		}
		return next, smtpEvent(who, request, contract.ActionSMTPSave, "", details), nil
	})
	switch {
	case errors.Is(err, errVersionConflict):
		s.refuseSMTP(ctx, who, request, "version_conflict", nil)
		return nil, rpcerr.New(codes.Aborted, contract.Domain, contract.ReasonVersionConflict, "cấu hình đã được người khác lưu")
	case errors.Is(err, errSecretRequired):
		// Ghi đích người gọi định chuyển tới: đây là lúc ai đó muốn trỏ mật khẩu đã lưu đi nơi khác.
		s.refuseSMTP(ctx, who, request, "secret_required", map[string]any{"host": draft.host, "port": draft.port})
		return nil, validationError(map[string]string{"password": contract.FieldSecretRequired})
	case errors.Is(err, errPasswordRequired):
		fields := map[string]string{"password": contract.FieldRequired}
		s.refuseSMTP(ctx, who, request, "validation_failed", map[string]any{"fields": fields})
		return nil, validationError(fields)
	case err != nil:
		s.log.ErrorContext(ctx, "lưu cấu hình máy chủ email", "err", err)
		return nil, unavailable("chưa lưu được cấu hình máy chủ email")
	}
	s.smtpChanged() // Thăm dò ngay sau khi commit (mục 24).
	return &integrationv1.SaveSmtpConfigResponse{Version: version}, nil
}

// TestSmtp gửi một thư thử bằng cấu hình đã lưu, kể cả khi đang tắt. Ý định được ghi kiểm
// toán trước khi nối; kết quả được ghi sau đó, kể cả khi người gọi đã huỷ. Máy chủ từ chối
// hay nối hỏng vẫn là RPC thành công, kèm error_code.
//
// Lỗi: PERMISSION_DENIED; INVALID_ARGUMENT khi địa chỉ sai; FAILED_PRECONDITION khi chưa
// khai máy chủ; UNAVAILABLE khi không đọc được kho hay không ghi được kiểm toán.
func (s emailAdmin) TestSmtp(ctx context.Context, req *integrationv1.TestSmtpRequest) (*integrationv1.TestSmtpResponse, error) {
	who, err := requireAdmin(req.GetActor())
	if err != nil {
		return nil, err
	}
	recipient, ok := email.ParseAddress(req.GetRecipient())
	switch {
	case req.GetRecipient() == "":
		return nil, validationError(map[string]string{"recipient": contract.FieldRequired})
	case !ok:
		return nil, validationError(map[string]string{"recipient": contract.FieldInvalid})
	}
	config, found, err := s.store.SmtpConfig(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc cấu hình máy chủ email để gửi thử", "err", err)
		return nil, unavailable("chưa đọc được cấu hình máy chủ email")
	}
	if !found {
		return nil, rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.ReasonSMTPNotConfigured, "chưa khai máy chủ email")
	}
	request := requestID(req.GetRequestId())
	intent := smtpEvent(who, request, contract.ActionSMTPTest, "",
		map[string]any{"recipient": recipient, "host": config.Host, "port": config.Port})
	if err := s.store.RecordAudit(ctx, intent); err != nil {
		return nil, unavailable("chưa ghi được kiểm toán nên không gửi") // audit đã ghi log.
	}

	code := siem.NewTestCode() // "EDR-TEST-…": mã để tìm thư trong hộp, không phải bí mật.
	response := &integrationv1.TestSmtpResponse{}
	details := map[string]any{"accepted": true}
	if err := s.sendTestMail(ctx, config, recipient, code); err != nil {
		response.ErrorCode = email.CodeOf(err)
		details["accepted"], details["error_code"] = false, response.ErrorCode
		// err không mang câu của máy chủ thư và không mang mật khẩu (email.Error).
		s.log.WarnContext(ctx, "thư thử không gửi được", "error_code", response.ErrorCode, "err", err)
	} else {
		response.Accepted, response.Code = true, code
	}
	// WithoutCancel: người gọi huỷ yêu cầu không xoá được dấu vết của lần gửi.
	after, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditTimeout)
	defer cancel()
	// Ghi hỏng thì vẫn trả kết quả: việc đã xảy ra và bản ghi ý định đã nằm trong kho.
	_ = s.store.RecordAudit(after, smtpEvent(who, request, contract.ActionSMTPTestResult, strings.ToLower(response.ErrorCode), details))
	return response, nil
}

// sendTestMail mở một phiên bằng cấu hình đã lưu và gửi thư thử mang mã code tới to. Trả
// nil khi máy chủ đã nhận thư; lỗi là *email.Error.
func (s emailAdmin) sendTestMail(ctx context.Context, config smtpConfig, to, code string) error {
	settings, err := smtpSettings(s.keyDir, config, s.consoleOrigin)
	if err != nil {
		return err
	}
	settings.Timeout, settings.ReplyTimeout = testSessionTimeout, testReplyTimeout
	session, err := email.Open(ctx, s.dialer, settings)
	clear(settings.Password) // Phiên đã đăng nhập xong hoặc đã hỏng; không còn cần mật khẩu.
	if err != nil {
		return err
	}
	defer session.Close()
	message := email.TrialMessage(config.FromAddress, to, code, settings.LocalName, s.now())
	if err := session.Send(config.FromAddress, to, message.Bytes(), nil); err != nil {
		return err
	}
	session.Quit()
	return nil
}

// passwordReadable cho biết mật khẩu đã lưu còn mở được hay không. Không có mật khẩu nào
// thì tính là được.
func (s *Server) passwordReadable(config smtpConfig) bool {
	if config.PasswordSealed == nil {
		return true
	}
	password, err := openSMTPPassword(s.keyDir, config)
	clear(password) // Chỉ cần biết mở được.
	return err == nil
}

// smtpOverview dựng tình trạng gửi email mà mọi vai trò thấy (mục 25.2): không có địa chỉ
// hay cấu hình. Số thư chờ và thư hỏng được đếm cả khi chưa khai máy chủ.
func (s *Server) smtpOverview(ctx context.Context) (*integrationv1.SmtpStatus, error) {
	config, found, err := s.store.SmtpConfig(ctx)
	if err != nil {
		return nil, err
	}
	status, err := s.store.SmtpStatus(ctx)
	if err != nil {
		return nil, err
	}
	now := s.now()
	counts, err := s.store.EmailCounts(ctx, now.Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	out := &integrationv1.SmtpStatus{
		LastSuccessAt:   timestamp(status.LastSuccessAt), // Vắng khi chưa gửi được lần nào.
		LastErrorCode:   status.LastErrorCode,            // Giữ cả sau khi đã khoẻ, kèm giờ.
		LastErrorAt:     timestamp(status.LastErrorAt),   // Vắng khi chưa lỗi lần nào.
		FailingSince:    timestamp(status.FailingSince),  // Vắng khi đang khoẻ.
		WaitingEmails:   uint64(counts.Waiting),          // #nosec G115 -- count không âm.
		OldestWaitingAt: timestamp(counts.Oldest),        // Vắng khi không còn thư chờ.
		Failed_24H:      uint64(counts.Failed),           // #nosec G115 -- count không âm.
		// Vòng theo dõi ngừng ghi nhịp. Chưa khai thì tình trạng không lấy gì từ nó nên không cũ.
		Stale: found && now.Sub(status.UpdatedAt) > staleAfter,
	}
	if found { // Chưa khai thì tình trạng không lấy gì từ vòng theo dõi nên không có giờ để ghi.
		out.UpdatedAt = timestamppb.New(status.UpdatedAt)
	}
	switch {
	case !found:
		out.State = integrationv1.ConnectionState_CONNECTION_STATE_NOT_CONFIGURED
	case !config.Enabled:
		out.State = integrationv1.ConnectionState_CONNECTION_STATE_DISABLED
	case !s.passwordReadable(config):
		out.State = integrationv1.ConnectionState_CONNECTION_STATE_SECRET_REQUIRED
	case status.FailingSince.Valid:
		out.State = integrationv1.ConnectionState_CONNECTION_STATE_RECONNECTING
	default:
		out.State = integrationv1.ConnectionState_CONNECTION_STATE_CONNECTED
	}
	return out, nil
}

// refuseSMTP ghi một lời lưu máy chủ email bị từ chối, ngoài giao dịch đã rollback. Không
// ghi được thì vẫn từ chối; audit đã ghi log và đếm.
//
// details chỉ được mang mã trường và giá trị đã qua kiểm khuôn.
func (s *Server) refuseSMTP(ctx context.Context, who caller, request uuid.UUID, reason string, details map[string]any) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditTimeout)
	defer cancel()
	_ = s.store.RecordAudit(ctx, smtpEvent(who, request, contract.ActionSMTPSave, reason, details))
}

// smtpEvent dựng bản ghi kiểm toán của một việc trên máy chủ email; tham số như siemEvent.
func smtpEvent(who caller, request uuid.UUID, action, reason string, details map[string]any) audit.Event {
	event := siemEvent(who, request, action, reason, details)
	event.ObjectID = "smtp" // Cùng loại đối tượng "integration", khác kết nối.
	return event
}
