package apigateway

// Ba tuyến máy chủ email của trang Tích hợp (06.22 mục 25): đọc cấu hình, lưu và gửi thư
// thử, cùng thẻ tình trạng gửi email trong GET /api/v1/integrations.

import (
	"context"
	"errors"
	"io"
	"net/http"
	"unicode/utf16"
	"unicode/utf8"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	integrations "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

// WithEmailAdmin gắn client cấu hình máy chủ email của Integration Service. Không gắn, hoặc
// gắn nil, thì các tuyến email trả 503.
func WithEmailAdmin(client integrationv1.EmailAdminServiceClient) Option {
	return func(g *gateway) { g.emailAdmin = client }
}

// registerEmailIntegration nối tuyến máy chủ email. Cả lượt đọc cũng cần integrations.write:
// địa chỉ máy chủ, tên đăng nhập và tên chứng chỉ chỉ dành cho Administrator.
func (g *gateway) registerEmailIntegration() {
	g.protected(http.MethodGet, integrations.SMTPPath, integrations.IntegrationsWrite, g.getSMTPConfig)
	g.protected(http.MethodPut, integrations.SMTPPath, integrations.IntegrationsWrite, g.putSMTPConfig)
	g.protected(http.MethodPost, integrations.SMTPTestPath, integrations.IntegrationsWrite, g.testSMTP)
}

// smtpStatusJSON là SmtpStatus ở REST. Không có địa chỉ hay cấu hình nào, vì cả ba vai trò
// đọc được.
type smtpStatusJSON struct {
	State           string  `json:"state"`             // Tên ở contract.StateName.
	LastSuccessAt   *string `json:"last_success_at"`   // Lần gần nhất máy chủ nhận một thư.
	LastErrorCode   string  `json:"last_error_code"`   // Mã lỗi; rỗng khi chưa lỗi lần nào.
	LastErrorAt     *string `json:"last_error_at"`     // Giờ của lỗi trên.
	FailingSince    *string `json:"failing_since"`     // Gửi đang hỏng từ lúc nào; null khi khoẻ.
	WaitingEmails   uint64  `json:"waiting_emails"`    // Số thư đang chờ.
	OldestWaitingAt *string `json:"oldest_waiting_at"` // Mục chờ cũ nhất.
	Failed24H       uint64  `json:"failed_24h"`        // Thư không gửi được trong 24 giờ.
	Stale           bool    `json:"stale"`             // Vòng theo dõi không còn ghi nhịp.
	UpdatedAt       *string `json:"updated_at"`        // Giờ của các số trên; null khi chưa khai.
}

// toSMTPStatusJSON đổi SmtpStatus sang REST. Trả nil khi phản hồi không có (Integration
// Service bản cũ hơn, lúc lùi riêng nó), và ok=false khi tình trạng là giá trị Gateway chưa
// biết.
func toSMTPStatusJSON(status *integrationv1.SmtpStatus) (*smtpStatusJSON, bool) {
	if status == nil {
		return nil, true
	}
	state := integrations.StateName(status.GetState())
	if state == "" {
		return nil, false
	}
	return &smtpStatusJSON{
		State:           state,
		LastSuccessAt:   optionalEventTime(status.LastSuccessAt),
		LastErrorCode:   status.GetLastErrorCode(),
		LastErrorAt:     optionalEventTime(status.LastErrorAt),
		FailingSince:    optionalEventTime(status.FailingSince),
		WaitingEmails:   status.GetWaitingEmails(),
		OldestWaitingAt: optionalEventTime(status.OldestWaitingAt),
		Failed24H:       status.GetFailed_24H(),
		Stale:           status.GetStale(),
		UpdatedAt:       optionalEventTime(status.UpdatedAt),
	}, true
}

// smtpConfigJSON là thân GET /api/v1/integrations/smtp. Không có trường nào mang mật khẩu:
// chỉ cho biết đã lưu và còn mở được hay không.
type smtpConfigJSON struct {
	Version        uint64            `json:"version"`         // 0: chưa khai; gửi lại khi lưu.
	Host           string            `json:"host"`            // Máy chủ thư.
	Port           uint32            `json:"port"`            // Cổng.
	TLSMode        string            `json:"tls_mode"`        // implicit hay starttls; rỗng khi chưa khai.
	CA             []certificateJSON `json:"ca"`              // CA nội bộ; [] là dùng CA hệ thống.
	Username       string            `json:"username"`        // Rỗng: không đăng nhập.
	HasPassword    bool              `json:"has_password"`    // Đã lưu mật khẩu.
	SecretReadable bool              `json:"secret_readable"` // false: phải nhập lại mật khẩu.
	FromAddress    string            `json:"from_address"`    // Địa chỉ gửi.
	Enabled        bool              `json:"enabled"`         // Đang bật hay không.
}

// smtpSavedJSON là thân trả về của PUT.
type smtpSavedJSON struct {
	Version uint64 `json:"version"` // Bản vừa lưu.
}

// smtpTestJSON là thân trả về của POST …/smtp/test.
type smtpTestJSON struct {
	Accepted  bool   `json:"accepted"`   // Máy chủ đã nhận; không nghĩa là thư tới hộp thư.
	Code      string `json:"code"`       // Mã EDR-TEST-… ghi trong thư; rỗng khi không nhận.
	ErrorCode string `json:"error_code"` // Mã ở 06.22 mục 21.2; rỗng khi được nhận.
}

// getSMTPConfig trả cấu hình máy chủ email cho form của Administrator.
//
// Tham số:
//   - session: yêu cầu đã gửi Check, cho ID của yêu cầu.
//   - actor:   danh tính do Check trả.
func (g *gateway) getSMTPConfig(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.emailRequest(w, r, session) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), integrationRPCTimeout)
	defer cancel()
	out, err := g.emailAdmin.GetSmtpConfig(ctx, &integrationv1.GetSmtpConfigRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(),
	})
	if err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	body := smtpConfigJSON{
		Version: out.GetVersion(), Host: out.GetHost(), Port: out.GetPort(),
		TLSMode: integrations.TLSModeName(out.GetTlsMode()), Username: out.GetUsername(),
		HasPassword: out.GetHasPassword(), SecretReadable: out.GetSecretReadable(),
		FromAddress: out.GetFromAddress(), Enabled: out.GetEnabled(),
		CA: make([]certificateJSON, 0, len(out.GetCa())), // make thay vì nil để JSON là [] chứ không phải null.
	}
	for _, info := range out.GetCa() {
		body.CA = append(body.CA, toCertificateJSON(info))
	}
	w.Header().Set("Cache-Control", "no-store") // Cấu hình gắn với quyền của một phiên.
	writeJSON(w, http.StatusOK, body)
}

// putSMTPConfig lưu cấu hình máy chủ email. Gateway chỉ kiểm khuôn của thân; giá trị từng ô
// do Integration Service kiểm và trả 422 kèm "fields".
//
// Thân sai khuôn, có trường lạ hay quá contract.MaxSMTPBody là 400; bản đã cũ hay bật khi
// chưa khai địa chỉ Web Console là 409.
func (g *gateway) putSMTPConfig(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.emailRequest(w, r, session) {
		return
	}
	request, ok := readSMTPBody(w, r)
	if !ok {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	request.Actor, request.RequestId = adminActor(actor), session.GetRequestId() // Người sửa lấy từ Check, không từ thân.
	ctx, cancel := context.WithTimeout(r.Context(), integrationRPCTimeout)
	defer cancel()
	// Từ đây mật khẩu (nếu có) thuộc message đã gửi: không sửa nữa (CODING_STANDARDS, "Bí mật trong bộ nhớ").
	out, err := g.emailAdmin.SaveSmtpConfig(ctx, request)
	if err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, smtpSavedJSON{Version: out.GetVersion()})
}

// testSMTP gửi một thư thử bằng cấu hình đã lưu tới địa chỉ trong thân. Máy chủ từ chối
// vẫn là 200 kèm error_code; 409 khi chưa khai, 422 khi địa chỉ sai, 503 khi dịch vụ không
// trả lời hay không ghi được kiểm toán.
func (g *gateway) testSMTP(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest, actor *iam.CheckedIdentity) {
	if !g.emailRequest(w, r, session) {
		return
	}
	var body struct {
		Recipient string `json:"recipient"` // Địa chỉ nhận thư thử.
	}
	if !readJSON(w, r, &body) {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), siemTestRPCTimeout) // Cùng hạn với bản thử SIEM.
	defer cancel()
	out, err := g.emailAdmin.TestSmtp(ctx, &integrationv1.TestSmtpRequest{
		Actor: adminActor(actor), RequestId: session.GetRequestId(), Recipient: body.Recipient,
	})
	if err != nil {
		writeIntegrationError(w, session.GetRequestId(), err)
		return
	}
	writeJSON(w, http.StatusOK, smtpTestJSON{Accepted: out.GetAccepted(), Code: out.GetCode(), ErrorCode: out.GetErrorCode()})
}

// emailRequest kiểm hai điều chung của các tuyến máy chủ email: không có tham số truy vấn,
// và Gateway đã được gắn client. Sai thì tự trả lỗi và trả false.
func (g *gateway) emailRequest(w http.ResponseWriter, r *http.Request, session *iam.SessionRequest) bool {
	if r.URL.RawQuery != "" {
		writeAuthError(w, session.GetRequestId(), auth.InvalidRequest)
		return false
	}
	if g.emailAdmin == nil {
		writeAuthError(w, session.GetRequestId(), auth.Unavailable)
		return false
	}
	return true
}

// readSMTPBody đọc thân PUT thành yêu cầu lưu, chưa có actor. Mật khẩu đi thẳng vào []byte,
// không qua string, và mọi bản chép của thân được xoá trước khi trả về.
//
// Trả false khi thân quá contract.MaxSMTPBody, không phải UTF-8 hay JSON, thiếu một trong
// version, host, port, tls_mode, username, from_address, enabled, có trường lạ, hoặc sai kiểu.
func readSMTPBody(w http.ResponseWriter, r *http.Request) (*integrationv1.SaveSmtpConfigRequest, bool) {
	// Cấp đủ ngay từ đầu: io.ReadAll nới dần bộ đệm và bỏ lại những bản chép không xoá được.
	buffer := make([]byte, integrations.MaxSMTPBody+1)
	defer clear(buffer)
	n, err := io.ReadFull(http.MaxBytesReader(w, r.Body, integrations.MaxSMTPBody), buffer)
	// Đọc hết thân ngắn hơn bộ đệm trả EOF hoặc ErrUnexpectedEOF; lỗi khác là quá trần hay đứt kết nối.
	if !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) || !utf8.Valid(buffer[:n]) {
		return nil, false
	}
	body, ok := readObject(buffer[:n], "version", "host", "port", "tls_mode", "ca_pem", "username", "password", "from_address", "enabled")
	defer clearObject(body)
	if !ok {
		return nil, false
	}
	var version *uint64
	var host, tlsMode, caPEM, username, fromAddress *string
	var port *uint32
	var enabled *bool
	if !body.take("version", &version) || !body.take("host", &host) || !body.take("port", &port) ||
		!body.take("tls_mode", &tlsMode) || !body.take("ca_pem", &caPEM) || !body.take("username", &username) ||
		!body.take("from_address", &fromAddress) || !body.take("enabled", &enabled) ||
		version == nil || host == nil || port == nil || tlsMode == nil || username == nil || fromAddress == nil || enabled == nil {
		return nil, false
	}
	out := &integrationv1.SaveSmtpConfigRequest{
		Version: *version, Host: *host, Port: *port, Username: *username, FromAddress: *fromAddress, Enabled: *enabled,
		TlsMode: integrations.TLSModeOf(*tlsMode), // Tên lạ thành UNSPECIFIED; dịch vụ trả 422 cho ô tls_mode.
		CaPem:   caPEM,                            // Vắng: giữ CA đang có; chuỗi rỗng: dùng CA hệ thống.
	}
	// Vắng hoặc null: giữ mật khẩu đang lưu. Chuỗi rỗng đi tiếp để dịch vụ báo ô bắt buộc.
	if raw, present := body["password"]; present && string(raw) != "null" {
		if out.Password, ok = unquoteSecret(raw); !ok {
			return nil, false
		}
	}
	return out, true
}

// unquoteSecret giải một chuỗi JSON đã đúng cú pháp thành []byte mà không tạo string, nhận
// mọi chuỗi thoát của JSON: trình khách được phép viết "<", "&" hay chữ có dấu thành \uXXXX,
// và mật khẩu có thể chứa chúng. unquoteBytes không dùng được vì nó chỉ nhận chuỗi của PEM.
//
// Trả false khi raw không phải chuỗi hoặc có nửa cặp surrogate: thay bằng ký tự khác sẽ
// lặng lẽ lưu sai mật khẩu.
func unquoteSecret(raw []byte) ([]byte, bool) {
	if len(raw) < 2 || raw[0] != '"' {
		return nil, false
	}
	raw = raw[1 : len(raw)-1]        // Bỏ hai dấu ngoặc.
	out := make([]byte, 0, len(raw)) // Mọi chuỗi thoát dài hơn byte nó thay nên không nới, không bỏ lại bản chép.
	fail := func() ([]byte, bool) {
		clear(out[:cap(out)])
		return nil, false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c != '\\' {
			out = append(out, c)
			continue
		}
		i++ // Cú pháp đã kiểm nên sau '\' còn ký tự.
		switch raw[i] {
		case '"', '\\', '/':
			out = append(out, raw[i])
		case 'b':
			out = append(out, '\b')
		case 'f':
			out = append(out, '\f')
		case 'n':
			out = append(out, '\n')
		case 'r':
			out = append(out, '\r')
		case 't':
			out = append(out, '\t')
		case 'u':
			r, ok := hexRune(raw[i+1:])
			if !ok {
				return fail()
			}
			i += 4
			if utf16.IsSurrogate(r) { // Ký tự ngoài mặt phẳng cơ bản viết thành hai \uXXXX.
				if len(raw) < i+7 || raw[i+1] != '\\' || raw[i+2] != 'u' {
					return fail()
				}
				low, ok := hexRune(raw[i+3:])
				if !ok {
					return fail()
				}
				if r = utf16.DecodeRune(r, low); r == utf8.RuneError {
					return fail()
				}
				i += 6
			}
			out = utf8.AppendRune(out, r)
		default:
			return fail()
		}
	}
	return out, true
}

// hexRune đọc bốn chữ số hex đầu của text.
func hexRune(text []byte) (rune, bool) {
	if len(text) < 4 {
		return 0, false
	}
	var r rune
	for _, c := range text[:4] {
		switch {
		case c >= '0' && c <= '9':
			r = r<<4 | rune(c-'0')
		case c >= 'a' && c <= 'f':
			r = r<<4 | rune(c-'a'+10)
		case c >= 'A' && c <= 'F':
			r = r<<4 | rune(c-'A'+10)
		default:
			return 0, false
		}
	}
	return r, true
}
