package integrationservice

// Cấu hình máy chủ email: kiểm một lời lưu, ghép nó vào cấu hình đang có và dựng cách mở
// phiên SMTP từ cấu hình đã lưu (LLD 06.22 mục 21 và 23). Không có SQL ở đây.

import (
	"bytes"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/email"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
)

const (
	// maxSMTPUsername là số byte tối đa của tên đăng nhập; CHECK của bảng đếm ký tự nên
	// trần theo byte không bao giờ rộng hơn nó.
	maxSMTPUsername = 254
)

// smtpConfig là cấu hình máy chủ email đúng như lưu trong bảng smtp_config.
type smtpConfig struct {
	Version        uint64    // Tăng mỗi lần lưu; 0 khi chưa khai.
	Host           string    // Tên máy (chữ thường) hoặc IP.
	Port           uint16    // Thường 465, 587 hay 25.
	TLSMode        string    // contract.TLSImplicit hay contract.TLSStartTLS.
	CAPEM          string    // CA nội bộ, đã mã hoá lại từ DER; rỗng là dùng CA hệ thống.
	Username       string    // Rỗng là không đăng nhập.
	PasswordSealed []byte    // Mật khẩu đã mã hoá; nil khi không đăng nhập.
	KeyVersion     string    // Tệp khoá đã mã hoá PasswordSealed.
	FromAddress    string    // Địa chỉ gửi và MAIL FROM, chữ thường.
	Enabled        bool      // true khi phải thăm dò và gửi.
	UpdatedAt      time.Time // Lần lưu gần nhất; chỉ đọc.
}

// sameDestination cho biết mật khẩu đã lưu có còn đi tới đúng chỗ lúc nó được nhập: địa
// chỉ, cổng, CA tin cậy và tên đăng nhập (06.22 Đ1). Chế độ TLS không thuộc đích vì chế độ
// nào cũng kiểm chứng chỉ rồi mới gửi mật khẩu.
func (c smtpConfig) sameDestination(other smtpConfig) bool {
	return c.Host == other.Host && c.Port == other.Port && c.CAPEM == other.CAPEM && c.Username == other.Username
}

// smtpDraft là một lời lưu đã qua kiểm khuôn.
type smtpDraft struct {
	version     uint64  // Bản người dùng đang sửa.
	host        string  // Đã chuẩn hoá.
	port        uint16  // 1–65535.
	tlsMode     string  // contract.TLS….
	ca          *string // nil: giữ CA đang lưu; rỗng: CA hệ thống.
	username    string  // Rỗng: không đăng nhập, bỏ mật khẩu đã lưu.
	password    []byte  // nil: giữ mật khẩu đang lưu. Trỏ vào yêu cầu gRPC, người gọi clear.
	fromAddress string  // Chữ thường.
	enabled     bool    // Công tắc Bật.
}

// parseSmtpDraft kiểm mọi trường của lời lưu và chuẩn hoá chúng. Chưa đụng tới cấu hình
// đang lưu; phép so với cấu hình cũ nằm ở apply.
//
// req là yêu cầu từ API Gateway, chưa được tin. Trả bảng tên trường → mã lỗi trường
// (contract.Field…); rỗng khi mọi trường đúng. Không lỗi nào mang theo nội dung người dùng
// gửi.
func parseSmtpDraft(req *integrationv1.SaveSmtpConfigRequest) (smtpDraft, map[string]string) {
	fields := map[string]string{}
	draft := smtpDraft{version: req.GetVersion(), username: req.GetUsername(), enabled: req.GetEnabled()}

	host, code := normalizeHost(req.GetHost())
	if code != "" {
		fields["host"] = code
	}
	draft.host = host

	if port := req.GetPort(); port < 1 || port > 65535 {
		fields["port"] = contract.FieldOutOfRange
	} else {
		draft.port = uint16(port)
	}
	draft.tlsMode = contract.TLSModeName(req.GetTlsMode())
	if draft.tlsMode == "" { // Không có giá trị mặc định: chọn hộ người dùng cách mã hoá là đoán.
		fields["tls_mode"] = contract.FieldInvalid
	}
	if req.CaPem != nil {
		ca, code := parseCA(req.GetCaPem())
		if code != "" {
			fields["ca_pem"] = code
		}
		draft.ca = &ca
	}
	switch {
	case len(draft.username) > maxSMTPUsername:
		fields["username"] = contract.FieldTooLarge
	// Ký tự điều khiển: CR và LF chen được lệnh SMTP, byte 0 là dấu cách của AUTH PLAIN.
	case strings.ContainsFunc(draft.username, unicode.IsControl):
		fields["username"] = contract.FieldInvalid
	}
	if req.Password != nil {
		draft.password = req.GetPassword()
		switch {
		case len(draft.password) == 0:
			fields["password"] = contract.FieldRequired
		case len(draft.password) > contract.MaxSMTPPassword:
			fields["password"] = contract.FieldTooLarge
		case bytes.IndexByte(draft.password, 0) >= 0, draft.username == "": // Mật khẩu không có chủ.
			fields["password"] = contract.FieldInvalid
		}
	}
	if req.GetFromAddress() == "" {
		fields["from_address"] = contract.FieldRequired
	} else if address, ok := email.ParseAddress(req.GetFromAddress()); ok {
		draft.fromAddress = address
	} else {
		fields["from_address"] = contract.FieldInvalid
	}
	if len(fields) > 0 {
		return smtpDraft{}, fields
	}
	return draft, nil
}

// errPasswordRequired báo lời lưu có tên đăng nhập mà chưa từng có mật khẩu.
var errPasswordRequired = errors.New("đăng nhập thì phải nhập mật khẩu")

// apply ghép lời lưu vào cấu hình đang có.
//
// Tham số:
//   - current: cấu hình đang lưu; nil khi khai lần đầu.
//   - seal:    mã hoá mật khẩu mới, buộc vào đích của cấu hình sau khi ghép. Chỉ được gọi
//     khi lời lưu mang mật khẩu.
//
// Trả cấu hình sau khi ghép và tên các phần đã đổi (cho kiểm toán); errPasswordRequired khi
// thiếu mật khẩu, errSecretRequired khi đổi đích mà muốn giữ mật khẩu cũ.
func (d smtpDraft) apply(current *smtpConfig, seal func(next smtpConfig, password []byte) ([]byte, string)) (smtpConfig, []string, error) {
	var old smtpConfig // Toàn giá trị rỗng khi khai lần đầu.
	if current != nil {
		old = *current
	}
	next := old
	next.Host, next.Port, next.TLSMode, next.Username = d.host, d.port, d.tlsMode, d.username
	next.FromAddress, next.Enabled = d.fromAddress, d.enabled
	if d.ca != nil {
		next.CAPEM = *d.ca
	}
	changed := []string{}
	for _, field := range []struct {
		name string
		diff bool
	}{
		{"host", next.Host != old.Host},
		{"port", next.Port != old.Port},
		{"tls_mode", next.TLSMode != old.TLSMode},
		{"ca", next.CAPEM != old.CAPEM},
		{"username", next.Username != old.Username},
		{"from_address", next.FromAddress != old.FromAddress},
		{"enabled", next.Enabled != old.Enabled},
	} {
		if field.diff {
			changed = append(changed, field.name)
		}
	}
	switch {
	case d.username == "": // Không đăng nhập: không giữ lại bí mật nào.
		next.PasswordSealed, next.KeyVersion = nil, ""
		if old.PasswordSealed != nil {
			changed = append(changed, "password")
		}
	case d.password != nil:
		next.PasswordSealed, next.KeyVersion = seal(next, d.password)
		changed = append(changed, "password") // Nhập lại tính là đổi, dù trùng mật khẩu cũ.
	case old.PasswordSealed == nil:
		return smtpConfig{}, nil, errPasswordRequired
	case !next.sameDestination(old):
		return smtpConfig{}, nil, errSecretRequired
	}
	return next, changed, nil
}

// smtpSettings dựng cách mở phiên từ cấu hình đã lưu. Gửi thử, thăm dò và việc gửi dùng
// chung, nên thử được thì gửi cũng được. Mật khẩu chỉ được mở ở đây, ngay trước khi nối.
//
// Tham số:
//   - keyDir:        thư mục tệp khoá.
//   - config:        cấu hình đã lưu.
//   - consoleOrigin: EDR_API_GATEWAY_ORIGIN, cho tên EHLO.
//
// Trả Settings mà bên gọi phải clear(Password) sau email.Open. Lỗi là *email.Error:
// TLS_UNKNOWN_CA khi CA đã lưu không đọc được, SECRET_UNREADABLE khi không mở được mật khẩu.
func smtpSettings(keyDir string, config smtpConfig, consoleOrigin string) (email.Settings, error) {
	settings := email.Settings{
		Target:    outbound.Target{Host: config.Host, Port: config.Port}, // Host cũng là tên chứng chỉ phải khớp.
		Mode:      config.TLSMode,                                        // TLS ngay hay STARTTLS bắt buộc.
		Username:  config.Username,                                       // Rỗng: không đăng nhập.
		LocalName: email.LocalName(consoleOrigin),                        // Tên EDR tự xưng ở EHLO.
	}
	if config.CAPEM != "" {
		settings.Target.RootCAs = x509.NewCertPool() // Có CA nội bộ thì chỉ tin CA đó.
		if !settings.Target.RootCAs.AppendCertsFromPEM([]byte(config.CAPEM)) {
			return email.Settings{}, &email.Error{Code: contract.CodeTLSUnknownCA, Link: true}
		}
	}
	if config.PasswordSealed != nil {
		password, err := openSMTPPassword(keyDir, config)
		if err != nil {
			return email.Settings{}, fmt.Errorf("%w: %w", &email.Error{Code: contract.CodeSecretUnreadable, Link: true}, err)
		}
		settings.Password = password
	}
	return settings, nil
}
