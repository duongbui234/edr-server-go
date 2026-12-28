package apigateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"
	"unicode/utf8"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	integrations "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// siemTestRPCTimeout là hạn của RPC gửi bản thử, cả SIEM lẫn thư thử (06.22 mục 21.1, hạn
// của thư thử ngắn hơn ở Integration Service). Dịch vụ có thể mất 10 giây nối và bắt
// tay, 1 giây đọc thử, 10 giây ghi và 10 giây chờ SIEM đóng (06.22 mục 4 và 7.4), cộng
// hai lần ghi kiểm toán. Ngắn hơn WriteTimeout 60 giây của cổng HTTPS để còn trả lời.
const siemTestRPCTimeout = 45 * time.Second

// Mã lỗi REST riêng của trang Tích hợp; web/console/src/integrations rẽ nhánh theo.
const (
	codeIntegrationConflict = "INTEGRATION_VERSION_CONFLICT" // Người khác đã lưu sau bản đang sửa.
	codeSIEMNotConfigured   = "SIEM_NOT_CONFIGURED"          // Gửi thử khi chưa khai SIEM.
	codeSMTPNotConfigured   = "SMTP_NOT_CONFIGURED"          // Gửi thử khi chưa khai máy chủ email.
	codeConsoleOrigin       = "CONSOLE_ORIGIN_REQUIRED"      // Bật email khi chưa khai EDR_API_GATEWAY_ORIGIN.
)

// siemConfigJSON là thân GET /api/v1/integrations/siem. Không có trường nào mang khoá
// hay PEM: chỉ tên và hạn của chứng chỉ, và khoá còn mở được hay không.
type siemConfigJSON struct {
	Version           uint64            `json:"version"`            // 0: chưa khai; gửi lại khi lưu.
	Host              string            `json:"host"`               // Tên hoặc IP của SIEM.
	Port              uint32            `json:"port"`               // Cổng syslog TLS.
	MinSeverity       uint32            `json:"min_severity"`       // Mức cảnh báo thấp nhất được gửi.
	Enabled           bool              `json:"enabled"`            // Đang bật gửi hay không.
	CA                []certificateJSON `json:"ca"`                 // CA nội bộ; [] là dùng CA hệ thống.
	ClientCertificate *certificateJSON  `json:"client_certificate"` // null: không dùng chứng chỉ phía EDR.
	SecretReadable    bool              `json:"secret_readable"`    // false: phải nạp lại chứng chỉ và khoá.
}

// certificateJSON là phần của một chứng chỉ mà người dùng cần để nhận ra nó.
type certificateJSON struct {
	Subject  string  `json:"subject"`   // Tên trong chứng chỉ.
	NotAfter *string `json:"not_after"` // Hết hạn lúc nào.
}

// siemSavedJSON là thân trả về của PUT: số bản mới để lần lưu sau gửi lại.
type siemSavedJSON struct {
	Version uint64 `json:"version"` // Bản vừa lưu.
}

// siemTestJSON là thân trả về của POST …/siem/test.
type siemTestJSON struct {
	Written   bool   `json:"written"`    // Đã ghi lên kết nối; không nghĩa là SIEM đã đọc.
	Code      string `json:"code"`       // Mã EDR-TEST-… để tìm trên SIEM; rỗng khi chưa ghi được.
	ErrorCode string `json:"error_code"` // Mã lỗi nối (06.22 mục 4.3); rỗng khi trọn vẹn.
}

// getSIEMConfig trả cấu hình đích SIEM cho form của Administrator.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu.
//   - actor:   danh tính do Check trả.
//
// Tham số truy vấn nào cũng là 400; chưa gắn client hoặc dịch vụ không trả lời là 503.
func (g *gateway) getSIEMConfig(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.integrationRequest(w, r, session) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), integrationRPCTimeout)
	defer cancel()
	out, err := g.integrations.GetSiemConfig(ctx, &integrationv1.GetSiemConfigRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(),
	})
	if err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	body := siemConfigJSON{
		Version: out.GetVersion(), Host: out.GetHost(), Port: out.GetPort(), MinSeverity: out.GetMinSeverity(),
		Enabled: out.GetEnabled(), SecretReadable: out.GetSecretReadable(),
		CA: make([]certificateJSON, 0, len(out.GetCa())), // make thay vì nil để JSON là [] chứ không phải null.
	}
	for _, info := range out.GetCa() {
		body.CA = append(body.CA, toCertificateJSON(info))
	}
	if info := out.GetClientCertificate(); info != nil {
		certificate := toCertificateJSON(info)
		body.ClientCertificate = &certificate
	}
	w.Header().Set("Cache-Control", "no-store") // Cấu hình gắn với quyền của một phiên, không để trình duyệt giữ lại.
	writeJSON(w, http.StatusOK, body)
}

// putSIEMConfig lưu cấu hình đích SIEM. Gateway chỉ kiểm khuôn của thân; giá trị từng ô
// do Integration Service kiểm và trả 422 kèm "fields".
//
// Thân sai khuôn, có trường lạ hay quá contract.MaxSIEMBody là 400; bản đã cũ là 409.
func (g *gateway) putSIEMConfig(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.integrationRequest(w, r, session) {
		return
	}
	request, ok := readSIEMBody(w, r)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	request.Actor, request.RequestId = adminActor(actor), session.GetRequestId() // Người sửa lấy từ Check, không từ thân.
	ctx, cancel := context.WithTimeout(r.Context(), integrationRPCTimeout)
	defer cancel()
	// Từ đây khoá riêng (nếu có) thuộc message đã gửi: không sửa nữa (CODING_STANDARDS, "Bí mật trong bộ nhớ").
	out, err := g.integrations.SaveSiemConfig(ctx, request)
	if err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, siemSavedJSON{Version: out.GetVersion()})
}

// testSIEM gửi một bản thử bằng cấu hình đã lưu. Nối hỏng vẫn là 200 kèm error_code;
// 409 khi chưa khai SIEM, 503 khi dịch vụ không trả lời hay không ghi được kiểm toán.
// Không nhận thân: đích chỉ lấy từ cấu hình đã lưu.
func (g *gateway) testSIEM(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.integrationRequest(w, r, session) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), siemTestRPCTimeout)
	defer cancel()
	out, err := g.integrations.TestSiem(ctx, &integrationv1.TestSiemRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(),
	})
	if err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, siemTestJSON{Written: out.GetWritten(), Code: out.GetCode(), ErrorCode: out.GetErrorCode()})
}

// integrationRequest kiểm hai điều chung của các tuyến cấu hình tích hợp: không có tham
// số truy vấn, và Gateway đã được gắn client. Sai thì tự trả lỗi và trả false.
func (g *gateway) integrationRequest(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest) bool {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return false
	}
	if g.integrations == nil {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return false
	}
	return true
}

// toCertificateJSON đổi tên và hạn của một chứng chỉ sang REST.
func toCertificateJSON(info *integrationv1.CertificateInfo) certificateJSON {
	return certificateJSON{Subject: info.GetSubject(), NotAfter: optionalEventTime(info.GetNotAfter())}
}

// resendRefusals là câu trả cho mỗi lý do dịch vụ từ chối tạo hay huỷ một lần gửi lại. Lý do
// ra HTTP 409 với mã cùng tên.
var resendRefusals = map[string]string{
	integrations.ReasonSIEMDisabled:     "SIEM đang tắt. Hãy bật rồi gửi lại.",
	integrations.ReasonResendRunning:    "Đang có một lần gửi lại. Hãy chờ nó xong hoặc huỷ nó.",
	integrations.ReasonResendNotRunning: "Lần gửi lại này đã kết thúc.",
}

// writeIntegrationError đổi lỗi của Integration Service sang REST. Chỉ các quyết định
// nghiệp vụ đã biết đi ra; lỗi khác là 503 và thông báo gRPC không đi ra.
//
// Tham số:
//   - id:  ID của yêu cầu.
//   - err: lỗi của lời gọi RPC.
func writeIntegrationError(w http.ResponseWriter, id string, err error) {
	switch code, reason := status.Code(err), rpcerr.Reason(err); {
	case code == codes.PermissionDenied && reason == auth.Forbidden:
		writeAuthError(w, id, auth.Forbidden) // Administrator bị giới hạn nhóm (06.22 Đ30).
	case code == codes.Aborted && reason == integrations.ReasonVersionConflict:
		writeError(w, id, http.StatusConflict, codeIntegrationConflict, "Cấu hình đã được người khác lưu. Hãy tải lại rồi sửa tiếp.")
	case code == codes.NotFound && reason == integrations.ReasonIocSourceNotFound:
		writeError(w, id, http.StatusNotFound, auth.NotFound, "Không tìm thấy nguồn IoC.")
	case iocRefusals[reason].code != "" && (code == codes.AlreadyExists || code == codes.FailedPrecondition || code == codes.Aborted):
		writeError(w, id, http.StatusConflict, iocRefusals[reason].code, iocRefusals[reason].message)
	case code == codes.FailedPrecondition && resendRefusals[reason] != "":
		writeError(w, id, http.StatusConflict, reason, resendRefusals[reason])
	case code == codes.NotFound && reason == integrations.ReasonResendNotFound:
		writeError(w, id, http.StatusNotFound, auth.NotFound, "Không tìm thấy lần gửi lại.")
	case code == codes.NotFound && reason == integrations.ReasonEmailNotFound:
		writeError(w, id, http.StatusNotFound, auth.NotFound, "Không còn email này trong lịch sử.")
	case code == codes.FailedPrecondition && reason == integrations.ReasonSIEMNotConfigured:
		writeError(w, id, http.StatusConflict, codeSIEMNotConfigured, "Chưa khai SIEM. Hãy lưu cấu hình trước khi gửi thử.")
	case code == codes.FailedPrecondition && reason == integrations.ReasonSMTPNotConfigured:
		writeError(w, id, http.StatusConflict, codeSMTPNotConfigured, "Chưa khai máy chủ email. Hãy lưu cấu hình trước khi gửi thử.")
	case code == codes.FailedPrecondition && reason == integrations.ReasonConsoleOriginRequired:
		writeError(w, id, http.StatusConflict, codeConsoleOrigin,
			"Chưa khai địa chỉ Web Console (EDR_API_GATEWAY_ORIGIN) nên chưa bật được gửi email.")
	case code == codes.InvalidArgument && reason == integrations.ReasonValidationFailed:
		fields := map[string]string{}
		for _, detail := range status.Convert(err).Details() {
			if bad, ok := detail.(*errdetails.BadRequest); ok {
				for _, violation := range bad.GetFieldViolations() {
					fields[violation.GetField()] = violation.GetReason() // Tên ô → mã; không có giá trị người dùng gõ.
				}
			}
		}
		writeFieldError(w, id, http.StatusUnprocessableEntity, auth.ValidationFailed, "Dữ liệu không đáp ứng yêu cầu.", fields)
	default:
		writeAuthError(w, id, auth.Unavailable)
	}
}

// readSIEMBody đọc thân PUT thành yêu cầu lưu, chưa có actor. Khoá riêng đi thẳng vào
// []byte, không qua string, và mọi bản chép của thân được xoá trước khi trả về.
//
// Trả false khi thân quá contract.MaxSIEMBody, không phải UTF-8 hay JSON, thiếu một
// trong version, host, port, min_severity, enabled, có trường lạ, hoặc sai kiểu.
func readSIEMBody(w http.ResponseWriter, r *http.Request) (*integrationv1.SaveSiemConfigRequest, bool) {
	// Cấp đủ ngay từ đầu: io.ReadAll nới dần bộ đệm và bỏ lại những bản chép không xoá được.
	buffer := make([]byte, integrations.MaxSIEMBody+1)
	defer clear(buffer)
	n, err := io.ReadFull(http.MaxBytesReader(w, r.Body, integrations.MaxSIEMBody), buffer)
	// Đọc hết thân ngắn hơn bộ đệm trả EOF hoặc ErrUnexpectedEOF; lỗi khác là quá trần hay đứt kết nối.
	if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) || !utf8.Valid(buffer[:n]) {
		return nil, false
	}
	body, ok := readObject(buffer[:n], "version", "host", "port", "min_severity", "enabled", "ca_pem", "client_certificate")
	defer clearObject(body)
	if !ok {
		return nil, false
	}
	var version *uint64
	var host, caPEM *string
	var port, minSeverity *uint32
	var enabled *bool
	if !body.take("version", &version) || !body.take("host", &host) || !body.take("port", &port) ||
		!body.take("min_severity", &minSeverity) || !body.take("enabled", &enabled) || !body.take("ca_pem", &caPEM) ||
		version == nil || host == nil || port == nil || minSeverity == nil || enabled == nil {
		return nil, false
	}
	out := &integrationv1.SaveSiemConfigRequest{
		Version: *version, Host: *host, Port: *port, MinSeverity: *minSeverity, Enabled: *enabled,
		CaPem: caPEM, // Vắng: giữ CA đang có; chuỗi rỗng: dùng CA hệ thống.
	}
	if raw, present := body["client_certificate"]; present && string(raw) != "null" {
		if out.ClientCertificate, ok = readClientCertificate(raw); !ok {
			return nil, false
		}
	}
	return out, true
}

// readClientCertificate đọc ô client_certificate của thân PUT: {remove, cert_pem,
// key_pem}, trường nào cũng được vắng.
func readClientCertificate(raw json.RawMessage) (*integrationv1.ClientCertificate, bool) {
	object, ok := readObject(raw, "remove", "cert_pem", "key_pem")
	defer clearObject(object)
	if !ok {
		return nil, false
	}
	out := &integrationv1.ClientCertificate{}
	if !object.take("remove", &out.Remove) || !object.take("cert_pem", &out.CertPem) {
		return nil, false
	}
	if key, present := object["key_pem"]; present && string(key) != "null" {
		if out.KeyPem, ok = unquoteBytes(key); !ok {
			return nil, false
		}
	}
	return out, true
}

// rawObject là một đối tượng JSON chưa giải giá trị, để mỗi bản chép đều xoá được.
type rawObject map[string]json.RawMessage

// readObject giải data thành rawObject và đòi mọi khoá nằm trong allowed, đúng cả chữ
// hoa thường. Bản đồ trả về vẫn phải được clearObject khi trả false.
func readObject(data []byte, allowed ...string) (rawObject, bool) {
	var object rawObject
	// json.Unmarshal kiểm cú pháp toàn bộ data trước khi giải, kể cả phần thừa phía sau.
	if json.Unmarshal(data, &object) != nil || object == nil {
		return object, false
	}
	known := 0
	for _, name := range allowed {
		if _, ok := object[name]; ok {
			known++
		}
	}
	return object, known == len(object) // Còn khoá nào ngoài allowed là trường lạ.
}

// take giải giá trị của name vào out. Vắng thì để nguyên out và trả true; sai kiểu trả false.
func (o rawObject) take(name string, out any) bool {
	raw, ok := o[name]
	return !ok || json.Unmarshal(raw, out) == nil
}

// clearObject xoá mọi bản chép giá trị: một trong số đó có thể chứa khoá riêng.
func clearObject(object rawObject) {
	for _, raw := range object {
		clear(raw)
	}
}

// unquoteBytes giải một chuỗi JSON đã đúng cú pháp thành []byte mà không tạo string.
// Chỉ nhận các chuỗi thoát mà một tệp PEM cần (xuống dòng, tab, gạch chéo, ngoặc kép);
// \uXXXX bị từ chối. Trả false khi raw không phải chuỗi.
func unquoteBytes(raw []byte) ([]byte, bool) {
	if len(raw) < 2 || raw[0] != '"' {
		return nil, false
	}
	raw = raw[1 : len(raw)-1]        // Bỏ hai dấu ngoặc.
	out := make([]byte, 0, len(raw)) // Kết quả không dài hơn đầu vào nên không nới, không bỏ lại bản chép.
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c == '\\' {
			i++ // Cú pháp đã kiểm nên sau '\' còn ký tự.
			switch raw[i] {
			case 'n':
				c = '\n'
			case 'r':
				c = '\r'
			case 't':
				c = '\t'
			case '"', '\\', '/':
				c = raw[i]
			default:
				clear(out)
				return nil, false
			}
		}
		out = append(out, c)
	}
	return out, true
}
