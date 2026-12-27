package integrationservice

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
)

// auditTimeout là hạn ghi kiểm toán của việc đã xảy ra, khi người gọi có thể đã đi.
const auditTimeout = 5 * time.Second

// GetSiemConfig trả cấu hình đích SIEM cho form của Administrator. Không có khoá riêng
// hay bản mã của nó: chỉ tên và hạn của các chứng chỉ, và khoá còn mở được hay không.
// Chưa khai thì version là 0.
//
// Lỗi: PERMISSION_DENIED khi không phải Administrator, UNAVAILABLE khi không đọc được
// kho.
func (s *Server) GetSiemConfig(ctx context.Context, req *integrationv1.GetSiemConfigRequest) (*integrationv1.GetSiemConfigResponse, error) {
	if _, err := requireAdmin(req.GetActor()); err != nil {
		return nil, err
	}
	config, found, err := s.store.SiemConfig(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc cấu hình SIEM", "err", err)
		return nil, unavailable("chưa đọc được cấu hình SIEM")
	}
	if !found {
		return &integrationv1.GetSiemConfigResponse{SecretReadable: true}, nil
	}
	out := &integrationv1.GetSiemConfigResponse{
		Version:        config.Version,
		Host:           config.Host,
		Port:           uint32(config.Port),
		MinSeverity:    uint32(config.MinSeverity), // #nosec G115 -- CHECK của bảng giữ trong 2–5.
		Enabled:        config.Enabled,
		Ca:             certificateInfos(config.CAPEM),
		SecretReadable: s.secretReadable(config),
	}
	if infos := certificateInfos(config.CertPEM); len(infos) > 0 {
		out.ClientCertificate = infos[0] // Chứng chỉ đầu là của EDR; phần sau là chuỗi trung gian.
	}
	return out, nil
}

// certificateInfos trả tên và hạn của từng chứng chỉ trong một chuỗi PEM đã lưu; chuỗi
// rỗng cho danh sách rỗng.
func certificateInfos(chain string) []*integrationv1.CertificateInfo {
	certs, _ := parseCertificates(chain) // Chuỗi trong kho do encodeCertificates dựng.
	out := make([]*integrationv1.CertificateInfo, 0, len(certs))
	for _, cert := range certs {
		subject := cert.Subject.String()
		if subject == "" { // Chứng chỉ chỉ có SAN, không có Subject.
			subject = strings.Join(cert.DNSNames, ", ")
		}
		out = append(out, &integrationv1.CertificateInfo{Subject: subject, NotAfter: timestamppb.New(cert.NotAfter)})
	}
	return out
}

// SaveSiemConfig lưu cấu hình đích SIEM, bật hoặc tắt việc gửi, cùng bản ghi kiểm toán.
// Không nối thử: bản thử là RPC riêng. Lưu xong thì báo luồng gửi.
//
// Lỗi: PERMISSION_DENIED khi không phải Administrator; INVALID_ARGUMENT kèm từng ô sai
// (gồm SECRET_REQUIRED khi đổi đích mà giữ khoá cũ); ABORTED khi người khác đã lưu;
// UNAVAILABLE khi không ghi được kho hay kiểm toán, không hỏi được broker lúc bật, hoặc
// chưa có tệp khoá.
func (s *Server) SaveSiemConfig(ctx context.Context, req *integrationv1.SaveSiemConfigRequest) (*integrationv1.SaveSiemConfigResponse, error) {
	// Khoá riêng trong yêu cầu được xoá ở mọi nhánh, kể cả khi bị từ chối.
	defer clear(req.GetClientCertificate().GetKeyPem())
	who, err := requireAdmin(req.GetActor())
	if err != nil {
		return nil, err
	}
	request := requestID(req.GetRequestId())
	draft, violations := parseSiemDraft(req, s.now())
	defer draft.clear()
	if len(violations) > 0 {
		s.recordRefusal(ctx, who, request, "validation_failed", map[string]any{"fields": violations})
		return nil, validationError(violations)
	}
	// Đọc tệp khoá trước khi mở giao dịch: thiếu tệp thì không đụng tới database.
	var box *secretbox.Box
	if draft.client != nil && !draft.client.remove {
		if box, err = secretbox.Load(s.keyDir, s.keyVersion); err != nil {
			s.log.ErrorContext(ctx, "chưa dùng được tệp khoá để lưu bí mật", "err", err)
			return nil, unavailable("chưa lưu được bí mật")
		}
	}
	start, err := s.enableFrom(ctx, draft)
	if err != nil {
		s.log.ErrorContext(ctx, "chưa bật được SIEM", "err", err)
		return nil, unavailable("chưa bật được SIEM, thử lại sau")
	}
	version, err := s.store.SaveSiemConfig(ctx, draft.version, who.id, func(current *siemConfig) (siemConfig, audit.Event, error) {
		next, changed, err := draft.apply(current, func(next siemConfig, key []byte) ([]byte, string) {
			return box.Seal(key, clientKeyAAD(next)), box.Version()
		})
		if err != nil {
			return siemConfig{}, audit.Event{}, err
		}
		next.start = start // Chỉ được dùng khi lời lưu này chuyển từ tắt sang bật.
		details := map[string]any{
			"changed": changed, "host": next.Host, "port": next.Port,
			"min_severity": next.MinSeverity, "enabled": next.Enabled,
		}
		// Chứng chỉ ghi bằng dấu SHA-256: đủ để biết đã đổi sang cái nào.
		if next.CAPEM != "" {
			details["ca_sha256"] = digest(next.CAPEM)
		}
		if next.CertPEM != "" {
			details["client_certificate_sha256"] = digest(next.CertPEM)
		}
		return next, siemEvent(who, request, contract.ActionSIEMSave, "", details), nil
	})
	switch {
	case errors.Is(err, errVersionConflict):
		s.recordRefusal(ctx, who, request, "version_conflict", nil)
		return nil, rpcerr.New(codes.Aborted, contract.Domain, contract.ReasonVersionConflict, "cấu hình đã được người khác lưu")
	case errors.Is(err, errSecretRequired):
		// Ghi đích người gọi định chuyển tới: đây là lúc ai đó muốn trỏ khoá đã lưu đi nơi khác.
		s.recordRefusal(ctx, who, request, "secret_required", map[string]any{"host": draft.host, "port": draft.port})
		return nil, validationError(map[string]string{"client_certificate": contract.FieldSecretRequired})
	case err != nil:
		s.log.ErrorContext(ctx, "lưu cấu hình SIEM", "err", err)
		return nil, unavailable("chưa lưu được cấu hình SIEM")
	}
	s.changed() // Báo luồng gửi ngay sau khi commit (mục 6.1).
	return &integrationv1.SaveSiemConfigResponse{Version: version}, nil
}

// enableFrom hỏi broker vị trí cuối topic khi lời lưu chuyển SIEM từ tắt sang bật: đó
// là chỗ "từ lúc bật" bắt đầu. Hỏi trước giao dịch nên không giữ khoá dòng khi chờ mạng;
// người khác lưu chen vào thì version đổi và lời lưu bị từ chối.
//
// Trả nil khi lời lưu không bật mới. Lỗi khi không đọc được kho hay không hỏi được broker.
func (s *Server) enableFrom(ctx context.Context, draft siemDraft) (*siem.Head, error) {
	if !draft.enabled {
		return nil, nil
	}
	current, found, err := s.store.SiemConfig(ctx)
	if err != nil {
		return nil, err
	}
	if found && current.Enabled {
		return nil, nil // Đang bật sẵn: giữ vị trí đang có.
	}
	if s.topicHead == nil {
		return nil, errors.New("dịch vụ chạy không có luồng gửi")
	}
	call, cancel := context.WithTimeout(ctx, headTimeout)
	defer cancel()
	head, err := s.topicHead(call)
	if err != nil {
		return nil, fmt.Errorf("hỏi vị trí cuối topic cảnh báo: %w", err)
	}
	return &head, nil
}

// TestSiem gửi một bản thử bằng cấu hình đã lưu (mục 7.4). Ý định được ghi kiểm toán
// trước khi nối; kết quả được ghi sau đó, kể cả khi người gọi đã huỷ. Nối hay ghi hỏng
// vẫn là RPC thành công, kèm error_code.
//
// Lỗi: PERMISSION_DENIED khi không phải Administrator, FAILED_PRECONDITION khi chưa
// khai SIEM, UNAVAILABLE khi không đọc được kho hay không ghi được kiểm toán.
func (s *Server) TestSiem(ctx context.Context, req *integrationv1.TestSiemRequest) (*integrationv1.TestSiemResponse, error) {
	who, err := requireAdmin(req.GetActor())
	if err != nil {
		return nil, err
	}
	config, found, err := s.store.SiemConfig(ctx)
	if err != nil {
		s.log.ErrorContext(ctx, "đọc cấu hình SIEM để gửi thử", "err", err)
		return nil, unavailable("chưa đọc được cấu hình SIEM")
	}
	if !found {
		return nil, rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.ReasonSIEMNotConfigured, "chưa khai SIEM")
	}
	request, code := requestID(req.GetRequestId()), siem.NewTestCode()
	intent := siemEvent(who, request, contract.ActionSIEMTest, "", map[string]any{"code": code, "host": config.Host, "port": config.Port})
	if err := s.store.RecordAudit(ctx, intent); err != nil {
		return nil, unavailable("chưa ghi được kiểm toán nên không gửi") // audit đã ghi log.
	}

	result := s.sendTest(ctx, config, code)
	details := map[string]any{"code": code, "written": result.Written}
	if result.ErrorCode != "" {
		details["error_code"] = result.ErrorCode
		s.log.WarnContext(ctx, "bản thử tới SIEM không trọn vẹn", "error_code", result.ErrorCode, "err", result.Err)
	}
	// WithoutCancel: người gọi huỷ yêu cầu không xoá được dấu vết của lần gửi.
	after, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditTimeout)
	defer cancel()
	// Ghi hỏng thì vẫn trả kết quả: việc đã xảy ra và bản ghi ý định đã nằm trong kho.
	_ = s.store.RecordAudit(after, siemEvent(who, request, contract.ActionSIEMTestResult, strings.ToLower(result.ErrorCode), details))

	response := &integrationv1.TestSiemResponse{Written: result.Written, ErrorCode: result.ErrorCode}
	if result.Written {
		response.Code = code // Không ghi được thì không có gì để tìm trên SIEM.
	}
	return response, nil
}

// sendTest dựng đích từ cấu hình đã lưu, mở khoá nếu có, rồi gửi một bản thử.
func (s *Server) sendTest(ctx context.Context, config siemConfig, code string) siem.Result {
	target, err := targetOf(s.keyDir, config)()
	if err != nil {
		return siem.Result{ErrorCode: outbound.Code(err), Err: err}
	}
	return s.sender.SendTest(ctx, target, code, s.now())
}

// targetOf trả hàm dựng đích nối từ cấu hình đã lưu. Bản thử và luồng gửi dùng chung,
// nên thử được thì gửi cũng được. Khoá chỉ được mở khi hàm được gọi, ngay trước khi nối.
//
// Hàm trả về *outbound.Error: TLS_UNKNOWN_CA khi CA đã lưu không đọc được,
// SECRET_UNREADABLE khi không mở được khoá đã lưu.
func targetOf(keyDir string, config siemConfig) func() (outbound.Target, error) {
	return func() (outbound.Target, error) {
		target := outbound.Target{Host: config.Host, Port: config.Port}
		if config.CAPEM != "" {
			target.RootCAs = x509.NewCertPool() // Có CA nội bộ thì chỉ tin CA đó.
			if !target.RootCAs.AppendCertsFromPEM([]byte(config.CAPEM)) {
				return outbound.Target{}, &outbound.Error{Code: contract.CodeTLSUnknownCA, Err: errors.New("CA đã lưu không đọc được")}
			}
		}
		if config.KeySealed != nil {
			key, err := openClientKey(keyDir, config)
			if err != nil {
				return outbound.Target{}, &outbound.Error{Code: contract.CodeSecretUnreadable, Err: err}
			}
			pair, err := tls.X509KeyPair([]byte(config.CertPEM), key)
			clear(key) // Bản PEM dạng rõ; khoá đã phân tích sống tới hết lần nối.
			if err != nil {
				return outbound.Target{}, &outbound.Error{Code: contract.CodeSecretUnreadable, Err: fmt.Errorf("ghép khoá với chứng chỉ đã lưu: %w", err)}
			}
			target.ClientCert = &pair
		}
		return target, nil
	}
}

// recordRefusal ghi một lời lưu bị từ chối, ngoài giao dịch đã rollback. Không ghi
// được thì vẫn từ chối; audit đã ghi log và đếm.
//
// details chỉ được mang mã trường và giá trị đã qua kiểm khuôn: nội dung sai có thể là
// khoá riêng dán nhầm ô.
func (s *Server) recordRefusal(ctx context.Context, who caller, request uuid.UUID, reason string, details map[string]any) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditTimeout)
	defer cancel()
	_ = s.store.RecordAudit(ctx, siemEvent(who, request, contract.ActionSIEMSave, reason, details))
}

// siemEvent dựng bản ghi kiểm toán của một việc trên đích SIEM.
//
// Tham số:
//   - who, request: người làm và ID yêu cầu của API Gateway.
//   - action:       một hằng contract.ActionSIEM….
//   - reason:       rỗng là thành công; khác rỗng là mã lý do của lần thất bại.
//   - details:      bằng chứng, không bao giờ có bí mật; nil là không có.
func siemEvent(who caller, request uuid.UUID, action, reason string, details map[string]any) audit.Event {
	event := audit.Event{
		EventType:  "integration",   // Nhóm việc của dịch vụ này.
		ActorType:  "user",          // Mọi RPC ghi đến từ người dùng qua Console.
		ActorID:    who.id.String(), // Tài khoản đã xác thực.
		ActorIP:    who.ip,          // IP người dùng.
		Action:     action,          // Việc đã làm hoặc đã thử.
		ObjectType: "integration",   // Loại đối tượng.
		ObjectID:   "siem",          // Đích duy nhất của Đợt 1.
		Outcome:    "success",       // Đổi bên dưới khi có mã lý do.
		ReasonCode: reason,          // CHECK của bảng đòi có khi và chỉ khi thất bại.
		RequestID:  request,         // Nối với log của lượt HTTP.
	}
	if reason != "" {
		event.Outcome = "failure"
	}
	if details != nil {
		// Chỉ gồm chuỗi, số, bool, slice chuỗi và map chuỗi nên Marshal không lỗi.
		event.Details, _ = json.Marshal(details)
	}
	return event
}

// requestID đọc ID yêu cầu do API Gateway cấp; không có hoặc sai khuôn thì tự sinh,
// vì cột request_id của kiểm toán không được rỗng.
func requestID(value string) uuid.UUID {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.New()
	}
	return id
}

// validationError dựng lỗi VALIDATION_FAILED kèm từng ô sai; API Gateway chép bảng này
// vào "fields" của phản hồi 422.
func validationError(fields map[string]string) error {
	violations := make([]*errdetails.BadRequest_FieldViolation, 0, len(fields))
	for _, field := range slices.Sorted(maps.Keys(fields)) { // Thứ tự cố định để test và log ổn định.
		violations = append(violations, &errdetails.BadRequest_FieldViolation{Field: field, Reason: fields[field]})
	}
	st, err := status.New(codes.InvalidArgument, "dữ liệu không đáp ứng yêu cầu").WithDetails(
		&errdetails.ErrorInfo{Reason: contract.ReasonValidationFailed, Domain: contract.Domain},
		&errdetails.BadRequest{FieldViolations: violations},
	)
	if err != nil {
		return unavailable("không dựng được lỗi trường")
	}
	return st.Err()
}
