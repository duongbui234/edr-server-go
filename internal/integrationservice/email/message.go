package email

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"mime"
	"net/mail"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// maxAddress là độ dài tối đa của một địa chỉ email (RFC 5321 mục 4.5.3.1.3).
const maxAddress = 254

// ParseAddress kiểm một địa chỉ email người dùng nhập (mục 23): một địa chỉ ASCII trần theo
// net/mail, không tên hiển thị, không ngoặc, không xuống dòng, tối đa 254 ký tự.
//
// Trả dạng chữ thường, là dạng lưu và so trùng, và false khi địa chỉ không nhận được.
func ParseAddress(value string) (string, bool) {
	if len(value) > maxAddress {
		return "", false
	}
	for i := range len(value) {
		if value[i] < ' ' || value[i] > '~' { // Gồm CR, LF và mọi ký tự ngoài ASCII.
			return "", false
		}
	}
	parsed, err := mail.ParseAddress(value)
	// Chuỗi vào phải đúng là địa chỉ: net/mail còn nhận "Tên <a@b>", "<a@b>" và khoảng trắng.
	if err != nil || parsed.Name != "" || parsed.Address != value || strings.ContainsAny(value, ` "`) {
		return "", false
	}
	return strings.ToLower(value), true
}

// LocalName trả tên máy dùng cho EHLO và phần phải của Message-ID, lấy từ origin của Web
// Console (EDR_API_GATEWAY_ORIGIN). IP viết thành address literal (RFC 5321 mục 4.1.3).
// Origin rỗng hay sai thì trả "localhost"; chỉ thư thử gặp ca đó, vì không bật được việc
// gửi khi thiếu origin.
func LocalName(origin string) string {
	parsed, err := url.Parse(origin)
	if err != nil || parsed.Hostname() == "" {
		return "localhost"
	}
	host := parsed.Hostname()
	if ip, err := netip.ParseAddr(host); err == nil {
		if ip.Is4() {
			return "[" + host + "]"
		}
		return "[IPv6:" + ip.WithZone("").String() + "]"
	}
	if strings.ContainsFunc(host, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return "localhost"
	}
	return host
}

// Message là một thư chữ thuần gửi tới đúng một người (mục 23).
type Message struct {
	From    string    // Địa chỉ gửi đã kiểm; tên hiển thị luôn là "EDR Server".
	To      string    // Địa chỉ nhận đã kiểm.
	Subject string    // Chủ đề dạng chữ; được mã hoá RFC 2047.
	Body    string    // Thân UTF-8, xuống dòng bằng "\n".
	ID      string    // Phần trái của Message-ID, từ MessageID.
	Host    string    // Phần phải của Message-ID, từ LocalName.
	Date    time.Time // Lúc dựng thư.
}

// Bytes dựng cả thư theo RFC 5322: tiêu đề, rồi thân mã base64, mọi dòng kết thúc CRLF.
func (m Message) Bytes() []byte {
	var out bytes.Buffer
	header := func(name, value string) {
		out.WriteString(name + ": " + value + "\r\n")
	}
	header("From", "EDR Server <"+m.From+">")
	header("To", m.To)
	// QEncoding mã hoá mọi ký tự điều khiển, nên chủ đề không chèn được dòng tiêu đề; chủ đề
	// dài thành nhiều "encoded word" cách nhau dấu cách, gấp dòng ở đó.
	header("Subject", strings.ReplaceAll(mime.QEncoding.Encode("utf-8", m.Subject), "?= =?", "?=\r\n =?"))
	header("Date", m.Date.Format(time.RFC1123Z))
	header("Message-ID", "<"+m.ID+"@"+m.Host+">")
	header("Auto-Submitted", "auto-generated") // RFC 3834: hộp thư tự động không trả lời.
	header("MIME-Version", "1.0")
	header("Content-Type", "text/plain; charset=utf-8")
	header("Content-Transfer-Encoding", "base64")
	out.WriteString("\r\n")
	// Dạng chuẩn của text/plain là CRLF (RFC 2045), rồi mới mã base64.
	encoded := base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(m.Body, "\n", "\r\n")))
	for len(encoded) > 0 {
		n := min(76, len(encoded)) // Trần độ dài dòng của base64 trong MIME.
		out.WriteString(encoded[:n] + "\r\n")
		encoded = encoded[n:]
	}
	return out.Bytes()
}

// MessageID trả 32 ký tự hex đầu của SHA-256 trên các phần. Mỗi phần đi kèm độ dài, nên đổi
// ranh giới giữa hai phần cũng đổi ID. Cùng tập phần luôn cho cùng ID, kể cả sau khi khôi
// phục, để máy chủ thư bỏ được bản gửi lại.
func MessageID(parts ...string) string {
	hash := sha256.New()
	for _, part := range parts {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(part)))
		hash.Write(size[:])
		hash.Write([]byte(part))
	}
	return hex.EncodeToString(hash.Sum(nil))[:32]
}

// TrialMessage dựng thư thử của trang Tích hợp.
//
// Tham số:
//   - from, to: địa chỉ đã kiểm.
//   - code:     mã EDR-TEST-… để người nhận tìm đúng thư.
//   - host:     LocalName của Web Console.
//   - at:       lúc gửi.
func TrialMessage(from, to, code, host string, at time.Time) Message {
	return Message{
		From:    from,
		To:      to,
		Subject: "[EDR] Thư thử " + code,
		Body: "Đây là thư thử gửi từ trang Tích hợp của EDR Server.\n\n" +
			"Mã thư: " + code + "\n\n" +
			"Thư này không mang dữ liệu cảnh báo nào.\n",
		ID:   MessageID(code, to),
		Host: host,
		Date: at,
	}
}
