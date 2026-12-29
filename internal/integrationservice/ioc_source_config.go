package integrationservice

import (
	"bytes"
	"database/sql"
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	detection "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
)

// Miền của các số người dùng đặt cho một nguồn IoC; CHECK của bảng ioc_source giữ cùng miền.
const (
	minPullSeconds     = 900   // 15 phút (Q22).
	maxPullSeconds     = 86400 // 24 giờ.
	maxValidityDays    = 365   // Một năm.
	minIocSeverity     = 2     // Thấp.
	maxIocSeverity     = 5     // Nghiêm trọng.
	maxIocsPerSource   = 40000 // Trần một danh sách (Q24).
	maxURLBytes        = 2048  // Cột url.
	maxUsernameRunes   = 256   // Cột username.
	defaultHTTPSPort   = 443   // Bỏ khỏi URL chuẩn.
	minNormalizedBytes = 10    // "https://a/".
)

// iocSource là cấu hình một nguồn đúng như trong bảng ioc_source.
type iocSource struct {
	ID              uuid.UUID     // Cũng là khoá của danh sách ở Detection engine.
	Name            string        // Tên trên trang và tên danh sách IoC.
	URL             string        // URL collection đã chuẩn hoá: https, kết thúc bằng "/".
	AuthKind        string        // contract.IocAuth….
	Username        string        // Chỉ với basic.
	Sealed          []byte        // Mật khẩu hay token đã mã hoá; nil khi không đăng nhập.
	KeyVersion      string        // Tệp khoá đã mã hoá Sealed.
	CAPEM           string        // CA riêng, mã hoá lại từ DER; rỗng là CA hệ thống.
	IntervalSeconds int           // Chu kỳ kéo phần mới.
	ValidityDays    int           // Số ngày hiệu lực của chỉ dấu không tự nói hạn.
	SeveritySHA256  int           // Mức độ cảnh báo cho SHA-256.
	SeveritySHA1    int           // Cho SHA-1.
	SeverityMD5     int           // Cho MD5.
	SeverityIP      int           // Cho địa chỉ IP.
	MaxIocs         int           // Trần số IoC của danh sách.
	Enabled         bool          // Vòng kéo đang chạy nguồn này.
	ContentVersion  int           // Tăng khi URL đổi: kéo thử cũ không còn nói về nguồn này.
	TestedVersion   sql.NullInt64 // ContentVersion của lần kéo thử thành công gần nhất.
	Version         uint64        // Khoá lạc quan của cấu hình.
}

// tested cho biết URL hiện tại đã kéo thử được.
func (s iocSource) tested() bool {
	return s.TestedVersion.Valid && s.TestedVersion.Int64 == int64(s.ContentVersion)
}

// endpoint trả tên máy và cổng của URL đã chuẩn hoá.
func (s iocSource) endpoint() (host string, port uint16) {
	parsed, err := url.Parse(s.URL) // URL trong kho do normalizeCollectionURL dựng nên luôn đọc được.
	if err != nil {
		return "", 0
	}
	port = defaultHTTPSPort
	if number, err := strconv.ParseUint(parsed.Port(), 10, 16); err == nil {
		port = uint16(number)
	}
	return parsed.Hostname(), port
}

// normalizeCollectionURL kiểm URL collection người dùng khai: https, không tên đăng nhập,
// chuỗi truy vấn hay "#" (mục 37.1). Trả dạng chuẩn (tên máy viết thường, bỏ cổng 443, thêm
// "/" cuối) để hai cách viết cùng một đích không qua được phép so đổi đích, hoặc mã lỗi trường.
func normalizeCollectionURL(raw string) (string, string) {
	switch {
	case raw == "":
		return "", contract.FieldRequired
	case len(raw) > maxURLBytes || strings.ContainsFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }):
		return "", contract.FieldInvalid
	}
	parsed, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(parsed.Scheme, "https") || parsed.Opaque != "" || parsed.User != nil ||
		parsed.RawQuery != "" || parsed.ForceQuery || strings.Contains(raw, "#") {
		return "", contract.FieldInvalid
	}
	host, code := normalizeHost(parsed.Hostname())
	if code != "" {
		return "", code
	}
	port := defaultHTTPSPort
	if text := parsed.Port(); text != "" {
		number, err := strconv.ParseUint(text, 10, 16)
		if err != nil || number == 0 {
			return "", contract.FieldInvalid
		}
		port = int(number)
	}
	authority := host
	if strings.Contains(host, ":") { // IPv6 phải nằm trong ngoặc vuông.
		authority = "[" + host + "]"
	}
	if port != defaultHTTPSPort {
		authority = net.JoinHostPort(host, strconv.Itoa(port))
	}
	path := parsed.EscapedPath()
	if !strings.HasSuffix(path, "/") {
		path += "/"
	}
	canonical := "https://" + authority + path
	if len(canonical) < minNormalizedBytes || len(canonical) > maxURLBytes {
		return "", contract.FieldInvalid
	}
	return canonical, ""
}

// iocDraft là một lời khai hay sửa nguồn đã qua kiểm khuôn.
type iocDraft struct {
	id       uuid.UUID // uuid.Nil: khai mới.
	version  uint64    // Bản người dùng đang sửa; 0 khi khai mới.
	settings iocSource // Chỉ các trường người dùng đặt.
	secret   []byte    // Mật khẩu hay token mới, dạng rõ; nil: giữ. Bên gọi phải clear.
	ca       *string   // nil: giữ CA đang lưu; rỗng: CA hệ thống.
}

// clear xoá bí mật dạng rõ còn trong lời lưu.
func (d iocDraft) clear() { clear(d.secret) }

// parseIocDraft kiểm mọi trường của lời lưu và chuẩn hoá chúng. Phép so với cấu hình đang
// lưu nằm ở apply. source_id do RPC kiểm trước.
//
// Trả bảng tên trường → mã lỗi (contract.Field…); rỗng khi mọi trường đúng. Không lỗi nào
// mang theo nội dung người dùng gửi.
func parseIocDraft(req *integrationv1.SaveIocSourceRequest) (iocDraft, map[string]string) {
	fields := map[string]string{}
	in := req.GetSettings()
	draft := iocDraft{version: req.GetVersion()}
	s := &draft.settings

	// Cùng luật với tên danh sách IoC ở Detection engine, vì tên nguồn thành tên danh sách.
	s.Name = strings.TrimSpace(in.GetName())
	switch {
	case s.Name == "":
		fields["name"] = contract.FieldRequired
	case utf8.RuneCountInString(s.Name) > detection.MaxIocListName:
		fields["name"] = contract.FieldTooLarge
	case !utf8.ValidString(s.Name) || strings.ContainsFunc(s.Name, unicode.IsControl):
		fields["name"] = contract.FieldInvalid
	}
	address, code := normalizeCollectionURL(in.GetUrl())
	if code != "" {
		fields["url"] = code
	}
	s.URL = address

	if s.AuthKind = contract.IocAuthName(in.GetAuthKind()); s.AuthKind == "" {
		fields["auth_kind"] = contract.FieldRequired
	}
	s.Username = in.GetUsername()
	switch {
	case s.AuthKind == contract.IocAuthBasic && s.Username == "":
		fields["username"] = contract.FieldRequired
	case s.AuthKind == contract.IocAuthBasic && (utf8.RuneCountInString(s.Username) > maxUsernameRunes ||
		strings.Contains(s.Username, ":") || strings.ContainsFunc(s.Username, unicode.IsControl)):
		// Header Basic tách tên và mật khẩu ở dấu ':' đầu tiên.
		fields["username"] = contract.FieldInvalid
	case s.AuthKind != contract.IocAuthBasic && s.Username != "":
		fields["username"] = contract.FieldInvalid
	}
	if req.Secret != nil {
		draft.secret = req.GetSecret() // Cùng mảng với yêu cầu: xoá draft là xoá luôn bản trong yêu cầu.
		switch {
		case s.AuthKind == contract.IocAuthNone:
			fields["secret"] = contract.FieldInvalid
		case len(draft.secret) == 0:
			fields["secret"] = contract.FieldRequired
		case len(draft.secret) > contract.MaxIocSourceSecret:
			fields["secret"] = contract.FieldTooLarge
		case s.AuthKind == contract.IocAuthBearer && !printable(draft.secret):
			fields["secret"] = contract.FieldInvalid // Token nằm trần trong một dòng header.
		// Byte không phải UTF-8 không gõ được từ Console; nhận vào là gửi đi một header khác ý người khai.
		case !utf8.Valid(draft.secret) || bytes.ContainsFunc(draft.secret, unicode.IsControl):
			fields["secret"] = contract.FieldInvalid
		}
	}
	if req.CaPem != nil {
		ca, code := parseCA(req.GetCaPem())
		if code != "" {
			fields["ca_pem"] = code
		}
		draft.ca = &ca
	}

	number := func(field string, value uint32, low, high int, into *int) {
		if int64(value) < int64(low) || int64(value) > int64(high) {
			fields[field] = contract.FieldOutOfRange
			return
		}
		*into = int(value)
	}
	number("interval_seconds", in.GetIntervalSeconds(), minPullSeconds, maxPullSeconds, &s.IntervalSeconds)
	number("validity_days", in.GetValidityDays(), 1, maxValidityDays, &s.ValidityDays)
	number("severity_sha256", in.GetSeveritySha256(), minIocSeverity, maxIocSeverity, &s.SeveritySHA256)
	number("severity_sha1", in.GetSeveritySha1(), minIocSeverity, maxIocSeverity, &s.SeveritySHA1)
	number("severity_md5", in.GetSeverityMd5(), minIocSeverity, maxIocSeverity, &s.SeverityMD5)
	number("severity_ip", in.GetSeverityIp(), minIocSeverity, maxIocSeverity, &s.SeverityIP)
	number("max_iocs", in.GetMaxIocs(), 1, maxIocsPerSource, &s.MaxIocs)

	if len(fields) > 0 {
		draft.clear()
		return iocDraft{}, fields
	}
	return draft, nil
}

// printable cho biết mọi byte là ký tự ASCII in được, không dấu cách.
func printable(value []byte) bool {
	for _, b := range value {
		if b < 0x21 || b > 0x7e {
			return false
		}
	}
	return true
}

// apply ghép lời lưu vào cấu hình đang có (06.22 mục 38.1).
//
// Tham số:
//   - current: cấu hình đang lưu; nil khi khai mới.
//   - seal:    mã hoá bí mật mới, gắn vào nguồn và đích của cấu hình sau khi ghép.
//
// Trả cấu hình sau khi ghép và tên các phần đã đổi (cho kiểm toán). errSecretRequired khi
// cần bí mật mà lời lưu không mang: khai mới, chuyển sang có đăng nhập, hay đổi máy chủ,
// cổng, CA, kiểu đăng nhập hoặc tên đăng nhập (Đ42).
func (d iocDraft) apply(current *iocSource, seal func(next iocSource, plain []byte) ([]byte, string)) (iocSource, []string, error) {
	old := iocSource{ContentVersion: 1} // Khai mới.
	if current != nil {
		old = *current
	}
	next := old
	s := d.settings
	next.ID = d.id
	next.Name, next.URL, next.AuthKind, next.Username = s.Name, s.URL, s.AuthKind, s.Username
	next.IntervalSeconds, next.ValidityDays, next.MaxIocs = s.IntervalSeconds, s.ValidityDays, s.MaxIocs
	next.SeveritySHA256, next.SeveritySHA1, next.SeverityMD5, next.SeverityIP = s.SeveritySHA256, s.SeveritySHA1, s.SeverityMD5, s.SeverityIP
	if d.ca != nil {
		next.CAPEM = *d.ca
	}
	changed := []string{}
	for _, field := range []struct {
		name string
		diff bool
	}{
		{"name", next.Name != old.Name},
		{"url", next.URL != old.URL},
		{"auth_kind", next.AuthKind != old.AuthKind},
		{"username", next.Username != old.Username},
		{"ca", next.CAPEM != old.CAPEM},
		{"interval_seconds", next.IntervalSeconds != old.IntervalSeconds},
		{"validity_days", next.ValidityDays != old.ValidityDays},
		{"severity_sha256", next.SeveritySHA256 != old.SeveritySHA256},
		{"severity_sha1", next.SeveritySHA1 != old.SeveritySHA1},
		{"severity_md5", next.SeverityMD5 != old.SeverityMD5},
		{"severity_ip", next.SeverityIP != old.SeverityIP},
		{"max_iocs", next.MaxIocs != old.MaxIocs},
	} {
		if field.diff {
			changed = append(changed, field.name)
		}
	}
	oldHost, oldPort := old.endpoint()
	host, port := next.endpoint()
	moved := host != oldHost || port != oldPort || next.CAPEM != old.CAPEM ||
		next.AuthKind != old.AuthKind || next.Username != old.Username
	switch {
	case next.AuthKind == contract.IocAuthNone:
		next.Sealed, next.KeyVersion = nil, ""
	case d.secret != nil:
		next.Sealed, next.KeyVersion = seal(next, d.secret)
		changed = append(changed, "secret") // Nhập lại tính là đổi, dù trùng bí mật cũ.
	case old.Sealed == nil || moved:
		return iocSource{}, nil, errSecretRequired
	}
	if current != nil && next.URL != old.URL {
		// Đổi URL là đổi nguồn mà chưa ai xem nó đưa gì: tắt và đòi kéo thử lại (Đ42).
		next.ContentVersion++
		next.Enabled = false
	}
	return next, changed, nil
}
