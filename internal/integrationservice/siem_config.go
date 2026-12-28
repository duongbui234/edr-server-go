package integrationservice

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"time"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/siem"
)

// certClockSkew là dung sai khi so hạn chứng chỉ với đồng hồ của máy này: chứng chỉ
// thường do máy khác cấp, đồng hồ lệch vài phút không được làm nó bị coi là hết hạn
// hay chưa tới hạn (CODING_STANDARDS.md, "Thời gian giữa nhiều máy").
const certClockSkew = 5 * time.Minute

// siemConfig là cấu hình đích SIEM đúng như lưu trong bảng siem_config.
type siemConfig struct {
	Version     uint64 // Tăng mỗi lần lưu; 0 khi chưa khai.
	Host        string // Tên máy (chữ thường) hoặc IP.
	Port        uint16 // Cổng syslog TLS.
	MinSeverity int    // 2–5.
	CAPEM       string // CA nội bộ, đã mã hoá lại từ DER; rỗng là dùng CA hệ thống.
	CertPEM     string // Chứng chỉ phía EDR kèm chuỗi; rỗng là không dùng.
	KeySealed   []byte // Khoá riêng của CertPEM đã mã hoá; nil khi không dùng.
	KeyVersion  string // Tệp khoá đã mã hoá KeySealed.
	Enabled     bool   // true khi luồng gửi phải chạy.
	// start là vị trí cuối topic đã hỏi cho lời lưu này; chỉ dùng khi ghi một lần chuyển
	// từ tắt sang bật, không đọc từ kho.
	start *siem.Head
}

// sameDestination cho biết hai cấu hình có cùng đích hay không: địa chỉ, cổng và CA
// tin cậy. Khoá đã lưu chỉ được dùng với đúng đích lúc nó được nạp (06.22 Đ1).
func (c siemConfig) sameDestination(other siemConfig) bool {
	return c.Host == other.Host && c.Port == other.Port && c.CAPEM == other.CAPEM
}

// clientDraft là phần chứng chỉ phía EDR của một lời lưu.
type clientDraft struct {
	remove  bool   // true: bỏ chứng chỉ đang dùng.
	certPEM string // Chứng chỉ mới, đã mã hoá lại từ DER.
	keyPEM  []byte // Khoá mới dạng PEM; bí mật, xoá sau khi mã hoá.
}

// siemDraft là một lời lưu đã qua kiểm khuôn.
type siemDraft struct {
	version     uint64       // Bản người dùng đang sửa.
	host        string       // Đã chuẩn hoá.
	port        uint16       // 1–65535.
	minSeverity int          // 2–5.
	ca          *string      // nil: giữ CA đang lưu; rỗng: CA hệ thống.
	client      *clientDraft // nil: giữ chứng chỉ đang lưu.
	enabled     bool         // Công tắc Bật.
}

// clear xoá khoá dạng rõ còn trong lời lưu.
func (d siemDraft) clear() {
	if d.client != nil {
		clear(d.client.keyPEM)
	}
}

// parseSiemDraft kiểm mọi trường của lời lưu và chuẩn hoá chúng. Chưa đụng tới cấu
// hình đang lưu; phép so với cấu hình cũ nằm ở apply.
//
// Tham số:
//   - req: yêu cầu từ API Gateway, chưa được tin.
//   - now: giờ hiện tại, để kiểm hạn chứng chỉ phía EDR.
//
// Trả bảng tên trường → mã lỗi trường (contract.Field…); rỗng khi mọi trường đúng.
// Không lỗi nào mang theo nội dung người dùng gửi.
func parseSiemDraft(req *integrationv1.SaveSiemConfigRequest, now time.Time) (siemDraft, map[string]string) {
	fields := map[string]string{}
	draft := siemDraft{version: req.GetVersion(), enabled: req.GetEnabled()}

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
	if severity := req.GetMinSeverity(); severity < 2 || severity > 5 { // Thang 2 Thấp … 5 Nghiêm trọng.
		fields["min_severity"] = contract.FieldOutOfRange
	} else {
		draft.minSeverity = int(severity)
	}
	if req.CaPem != nil {
		ca, code := parseCA(req.GetCaPem())
		if code != "" {
			fields["ca_pem"] = code
		}
		draft.ca = &ca
	}
	if client := req.ClientCertificate; client != nil {
		draft.client = parseClient(client, now, fields)
	}
	if len(fields) > 0 {
		draft.clear()
		return siemDraft{}, fields
	}
	return draft, nil
}

// normalizeHost kiểm địa chỉ đích: tên DNS hoặc IP, không lược đồ, cổng, dấu cách hay
// vùng ("%eth0"). Trả dạng chuẩn (IP viết gọn, tên viết thường) để so đích không bị
// lừa bởi cách viết, hoặc mã lỗi trường.
func normalizeHost(host string) (string, string) {
	switch {
	case host == "":
		return "", contract.FieldRequired
	case len(host) > 253: // Trần của tên miền.
		return "", contract.FieldInvalid
	}
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Zone() != "" { // Địa chỉ có vùng lách được phép so dải bị chặn.
			return "", contract.FieldInvalid
		}
		return ip.String(), ""
	}
	numeric := true // Mọi nhãn toàn chữ số: đó là một IPv4 viết sai, không phải tên.
	for label := range strings.SplitSeq(host, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", contract.FieldInvalid
		}
		for _, r := range label {
			switch {
			case r >= '0' && r <= '9':
			case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '-', r == '_':
				numeric = false
			default: // Gồm ':', '/', '%', dấu cách và mọi ký tự ngoài ASCII.
				return "", contract.FieldInvalid
			}
		}
	}
	if numeric {
		return "", contract.FieldInvalid
	}
	return strings.ToLower(host), ""
}

// parseCA kiểm ô CA tin cậy. Rỗng (hoặc chỉ có khoảng trắng) nghĩa là dùng CA hệ
// thống. Trả chuỗi PEM mã hoá lại từ DER, hoặc mã lỗi trường.
func parseCA(text string) (string, string) {
	if len(text) > contract.MaxPEM {
		return "", contract.FieldTooLarge
	}
	if strings.TrimSpace(text) == "" {
		return "", ""
	}
	certs, ok := parseCertificates(text)
	if !ok {
		return "", contract.FieldNotCertificate
	}
	if !slices.ContainsFunc(certs, func(c *x509.Certificate) bool { return c.BasicConstraintsValid && c.IsCA }) {
		return "", contract.FieldNotCA
	}
	return encodeCertificates(certs), ""
}

// parseClient kiểm chứng chỉ và khoá phía EDR, ghi lỗi vào fields. Trả nil khi sai.
func parseClient(client *integrationv1.ClientCertificate, now time.Time, fields map[string]string) *clientDraft {
	if client.GetRemove() {
		if client.GetCertPem() != "" || len(client.GetKeyPem()) != 0 { // Vừa bỏ vừa nạp là yêu cầu mâu thuẫn.
			fields["client_certificate"] = contract.FieldInvalid
			return nil
		}
		return &clientDraft{remove: true}
	}
	const certField, keyField = "client_certificate.cert_pem", "client_certificate.key_pem"
	var certs []*x509.Certificate
	switch {
	case client.GetCertPem() == "":
		fields[certField] = contract.FieldRequired
	case len(client.GetCertPem()) > contract.MaxPEM:
		fields[certField] = contract.FieldTooLarge
	default:
		parsed, ok := parseCertificates(client.GetCertPem())
		if !ok {
			fields[certField] = contract.FieldNotCertificate
		}
		certs = parsed
	}
	var key []byte
	switch {
	case len(client.GetKeyPem()) == 0:
		fields[keyField] = contract.FieldRequired
	case len(client.GetKeyPem()) > contract.MaxPEM:
		fields[keyField] = contract.FieldTooLarge
	default:
		parsed, code := parsePrivateKey(client.GetKeyPem())
		if code != "" {
			fields[keyField] = code
		}
		key = parsed
	}
	if len(certs) == 0 || key == nil {
		clear(key)
		return nil
	}
	certPEM := encodeCertificates(certs)
	// X509KeyPair kiểm khoá công khai trong chứng chỉ đầu khớp khoá riêng.
	if _, err := tls.X509KeyPair([]byte(certPEM), key); err != nil {
		fields[keyField] = contract.FieldKeyMismatch
		clear(key)
		return nil
	}
	leaf := certs[0]
	if now.After(leaf.NotAfter.Add(certClockSkew)) || now.Before(leaf.NotBefore.Add(-certClockSkew)) {
		fields[certField] = contract.FieldCertExpired
		clear(key)
		return nil
	}
	return &clientDraft{certPEM: certPEM, keyPEM: key}
}

// pemBegin mở đầu mọi khối PEM.
var pemBegin = []byte("-----BEGIN ")

// parseCertificates đọc một chuỗi chỉ gồm khối CERTIFICATE. Trả ok=false khi có bất cứ
// thứ gì khác: khối khoá riêng, chữ thừa, khối hỏng.
//
// Không dựa vào tls.X509KeyPair hay x509.CertPool cho việc này: chúng lặng lẽ bỏ qua
// khối lạ, nên tệp gộp chứng chỉ và khoá dán vào ô chứng chỉ sẽ để khoá dạng rõ trong
// database (06.22 mục 4.4).
func parseCertificates(text string) ([]*x509.Certificate, bool) {
	// Tệp lưu bằng một số trình soạn thảo trên Windows có dấu BOM ở đầu.
	rest := bytes.TrimSpace(bytes.TrimPrefix([]byte(text), []byte("\ufeff")))
	var certs []*x509.Certificate
	for len(rest) > 0 {
		if !bytes.HasPrefix(rest, pemBegin) {
			return nil, false
		}
		block, remaining := pem.Decode(rest)
		if block == nil || block.Type != "CERTIFICATE" || len(block.Headers) != 0 {
			return nil, false
		}
		// pem.Decode nhảy qua một khối hỏng để lấy khối sau: đoạn vừa đọc phải chỉ có
		// đúng một dấu mở khối.
		if bytes.Count(rest[:len(rest)-len(remaining)], pemBegin) != 1 {
			return nil, false
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return nil, false
		}
		certs = append(certs, cert)
		rest = bytes.TrimSpace(remaining)
	}
	return certs, len(certs) > 0
}

// encodeCertificates dựng lại chuỗi PEM từ DER đã đọc được. Thứ lưu vào database là
// chuỗi này, không phải chuỗi người dùng gửi.
func encodeCertificates(certs []*x509.Certificate) string {
	var b strings.Builder
	for _, cert := range certs {
		b.Write(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}))
	}
	return b.String()
}

// parsePrivateKey đọc ô khoá riêng: đúng một khối khoá không đặt mật khẩu. Trả khoá mã
// hoá lại từ DER (bên gọi phải clear), hoặc nil kèm mã lỗi trường.
func parsePrivateKey(data []byte) ([]byte, string) {
	trimmed := bytes.TrimSpace(data)
	if !bytes.HasPrefix(trimmed, pemBegin) || bytes.Count(trimmed, pemBegin) != 1 {
		return nil, contract.FieldNotPrivateKey
	}
	block, rest := pem.Decode(trimmed)
	if block == nil {
		return nil, contract.FieldNotPrivateKey
	}
	defer clear(block.Bytes)             // DER của khoá, xoá ở mọi nhánh; bản PEM trả về là bản sao khác.
	if len(bytes.TrimSpace(rest)) != 0 { // Còn chữ sau khối khoá: ô không đúng một khoá.
		return nil, contract.FieldNotPrivateKey
	}
	if block.Type == "ENCRYPTED PRIVATE KEY" || strings.Contains(block.Headers["Proc-Type"], "ENCRYPTED") {
		return nil, contract.FieldKeyEncrypted
	}
	var err error
	switch block.Type {
	case "PRIVATE KEY": // PKCS#8.
		_, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	case "RSA PRIVATE KEY": // PKCS#1.
		_, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "EC PRIVATE KEY": // SEC 1.
		_, err = x509.ParseECPrivateKey(block.Bytes)
	default:
		return nil, contract.FieldNotPrivateKey
	}
	if err != nil { // Lỗi của x509 có thể nhắc nội dung khoá nên không giữ lại.
		return nil, contract.FieldNotPrivateKey
	}
	return pem.EncodeToMemory(&pem.Block{Type: block.Type, Bytes: block.Bytes}), ""
}

// errSecretRequired báo lời lưu đổi đích mà vẫn muốn giữ khoá đã lưu (06.22 Đ1).
var errSecretRequired = errors.New("đổi đích thì phải nạp lại chứng chỉ và khoá")

// apply ghép lời lưu vào cấu hình đang có.
//
// Tham số:
//   - current: cấu hình đang lưu; nil khi khai lần đầu.
//   - seal:    mã hoá khoá mới, buộc vào đích của cấu hình sau khi ghép.
//
// Trả cấu hình sau khi ghép và tên các phần đã đổi (cho kiểm toán); errSecretRequired
// khi đổi đích mà giữ khoá cũ.
func (d siemDraft) apply(current *siemConfig, seal func(next siemConfig, key []byte) ([]byte, string)) (siemConfig, []string, error) {
	var old siemConfig // Toàn giá trị rỗng khi khai lần đầu.
	if current != nil {
		old = *current
	}
	next := old
	next.Host, next.Port, next.MinSeverity, next.Enabled = d.host, d.port, d.minSeverity, d.enabled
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
		{"min_severity", next.MinSeverity != old.MinSeverity},
		{"ca", next.CAPEM != old.CAPEM},
		{"enabled", next.Enabled != old.Enabled},
	} {
		if field.diff {
			changed = append(changed, field.name)
		}
	}
	switch {
	case d.client == nil: // Giữ chứng chỉ đang lưu, chỉ khi đích không đổi.
		if old.KeySealed != nil && !next.sameDestination(old) {
			return siemConfig{}, nil, errSecretRequired
		}
	case d.client.remove:
		next.CertPEM, next.KeySealed, next.KeyVersion = "", nil, ""
		if old.CertPEM != "" {
			changed = append(changed, "client_certificate")
		}
	default:
		next.CertPEM = d.client.certPEM
		next.KeySealed, next.KeyVersion = seal(next, d.client.keyPEM)
		changed = append(changed, "client_certificate") // Khoá nạp lại tính là đổi, dù trùng khoá cũ.
	}
	return next, changed, nil
}

// digest trả SHA-256 dạng hex của một chuỗi PEM; rỗng khi chuỗi rỗng. Kiểm toán ghi
// dấu này thay cho chứng chỉ.
func digest(text string) string {
	if text == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}
