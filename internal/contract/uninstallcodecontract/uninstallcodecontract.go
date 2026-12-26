// Package uninstallcodecontract giữ khuôn của mã gỡ (LLD 9.7 mục 4.1): cách Agent Management tính mã và cách Agent
// kiểm mã khi không có mạng. Hai bên phải tính giống hệt nhau từ cùng một bí mật, nên cách tính nằm ở một chỗ.
//
// Mã có 16 ký tự base32, mỗi ký tự 5 bit: 1 ký tự phiên bản, 5 ký tự giờ hết hạn (số phút từ epoch), 10 ký tự đầu của
// HMAC-SHA-256. Mã là bí mật có hạn: không ghi log, không đưa vào thông điệp lỗi.
package uninstallcodecontract

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Version là phiên bản cách tính mã gỡ hiện hành. Agent khai phiên bản cao nhất nó biết trong
// Hello.uninstall_code_version; server chỉ cấp mã cho Agent khai từ số này trở lên.
const Version = 1

// Giới hạn hạn dùng của một mã (Q25): Administrator chọn từ 1 giờ tới 7 ngày.
const (
	MinTTL = time.Hour
	MaxTTL = 7 * 24 * time.Hour
)

const (
	// alphabet là bảng chữ Crockford: bỏ I, L, O, U vì dễ đọc nhầm. Vị trí trong chuỗi là giá trị 5 bit.
	alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

	length       = 16 // Số ký tự của mã, không tính gạch nối.
	expiryDigits = 5  // 25 bit số phút, đủ tới năm 2089.
	tagDigits    = 10 // 50 bit đầu của HMAC.
	groupLength  = 4  // Mã viết thành các nhóm 4 ký tự cho dễ đọc.

	// maxTyped chặn chuỗi dán nhầm rất dài trước khi xử lý từng ký tự; mã gõ thừa dấu cách vẫn ngắn hơn nhiều.
	maxTyped = 256

	maxMinute = 1<<(5*expiryDigits) - 1 // Số phút lớn nhất ghi được trong mã.
)

// epoch là mốc 0 của số phút trong mã.
var epoch = time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

var (
	// ErrFormat: chuỗi gõ vào không đủ 16 ký tự hoặc có ký tự không thuộc bảng chữ. Chưa so với bí mật nào, nên Agent
	// không tính là một lần gõ sai.
	ErrFormat = errors.New("mã gỡ phải có 16 ký tự hợp lệ")
	// ErrVersion: đủ khuôn nhưng ký tự đầu là phiên bản không biết, do gõ nhầm hoặc Agent cũ hơn server.
	ErrVersion = errors.New("mã gỡ có phiên bản chưa hỗ trợ")
)

// ExpiresAt trả giờ hết hạn ghi trong mã cấp lúc now với hạn ttl: làm tròn lên chẵn phút, để người dùng không nhận ít
// hơn hạn đã chọn.
func ExpiresAt(now time.Time, ttl time.Duration) time.Time {
	at := now.Add(ttl).UTC()
	if whole := at.Truncate(time.Minute); whole.Equal(at) {
		return whole
	}
	return at.Truncate(time.Minute).Add(time.Minute)
}

// New tính mã gỡ, viết thành bốn nhóm có gạch nối.
//
// Tham số:
//   - secret:    bí mật mã gỡ dạng rõ của bản cài, đúng uplinkcontract.UninstallSecretBytes byte. Bên gọi tự xoá.
//   - agentID:   bản cài mà mã dùng được; mã của bản cài khác sẽ sai.
//   - expiresAt: giờ hết hạn, phải chẵn phút (lấy từ ExpiresAt).
//
// Trả lỗi khi bí mật sai độ dài, hoặc giờ hết hạn lẻ phút hay ngoài khoảng ghi được. Lỗi không chứa bí mật.
func New(secret []byte, agentID uuid.UUID, expiresAt time.Time) (string, error) {
	if len(secret) != uplinkcontract.UninstallSecretBytes {
		return "", errors.New("bí mật mã gỡ sai độ dài")
	}
	since := expiresAt.Sub(epoch)
	if since < 0 || since%time.Minute != 0 || since/time.Minute > maxMinute {
		return "", fmt.Errorf("giờ hết hạn %s không ghi được vào mã gỡ", expiresAt.UTC().Format(time.RFC3339))
	}
	minute := int64(since / time.Minute)
	code := make([]byte, 0, length)
	code = append(code, alphabet[Version])
	code = appendDigits(code, uint64(minute), expiryDigits) // #nosec G115 -- Đã kiểm không âm ở trên.
	code = append(code, tag(secret, agentID, minute)...)

	groups := make([]string, 0, length/groupLength)
	for i := 0; i < length; i += groupLength {
		groups = append(groups, string(code[i:i+groupLength]))
	}
	return strings.Join(groups, "-"), nil
}

// Code là mã gỡ đã đọc đúng khuôn, chưa kiểm với bí mật nào.
type Code struct {
	expiresAt time.Time
	minute    int64  // Số phút đọc từ mã, là một phần nội dung được xác thực.
	tag       []byte // 10 ký tự xác thực người dùng gõ.
}

// Parse đọc chuỗi người dùng gõ. Chữ thường, dấu cách, gạch nối, O thay 0, I hoặc L thay 1 đều được.
//
// Trả ErrFormat hoặc ErrVersion; cả hai không lặp lại chuỗi đã gõ.
func Parse(typed string) (Code, error) {
	if len(typed) > maxTyped {
		return Code{}, ErrFormat
	}
	digits := make([]byte, 0, length)
	for _, r := range typed {
		switch r {
		case ' ', '-', '\t', '\r', '\n', '\u00a0', '\u2010', '\u2011', '\u2012', '\u2013', '\u2014':
			continue // Gạch và khoảng trắng mà trình soạn thảo hay ứng dụng nhắn tin tự đổi.
		}
		value := digitOf(r)
		if value < 0 || len(digits) == length {
			return Code{}, ErrFormat
		}
		digits = append(digits, byte(value)) // #nosec G115 -- digitOf trả 0–31.
	}
	if len(digits) != length {
		return Code{}, ErrFormat
	}
	if digits[0] != Version {
		return Code{}, ErrVersion
	}
	var minute int64
	for _, d := range digits[1 : 1+expiryDigits] {
		minute = minute<<5 | int64(d)
	}
	code := Code{expiresAt: epoch.Add(time.Duration(minute) * time.Minute), minute: minute, tag: make([]byte, 0, tagDigits)}
	for _, d := range digits[1+expiryDigits:] {
		code.tag = append(code.tag, alphabet[d])
	}
	return code, nil
}

// ExpiresAt trả giờ hết hạn ghi trong mã. Chỉ tin được sau khi Matches trả true.
func (c Code) ExpiresAt() time.Time { return c.expiresAt }

// Matches báo mã có đúng là tính từ secret cho agentID không. So trong thời gian không đổi. Không xét hạn: bên gọi so
// ExpiresAt với đồng hồ của mình, để phân biệt mã sai với mã đúng đã hết hạn.
func (c Code) Matches(secret []byte, agentID uuid.UUID) bool {
	return len(secret) == uplinkcontract.UninstallSecretBytes && hmac.Equal(tag(secret, agentID, c.minute), c.tag)
}

// tag trả 10 ký tự base32 đầu của HMAC-SHA-256 với khoá secret. Nội dung là chuỗi chữ để kiểm tay được bằng openssl
// (LLD 9.7 mục 4.2); mọi phần có khuôn cố định nên hai bộ giá trị khác nhau không ra cùng một chuỗi.
func tag(secret []byte, agentID uuid.UUID, minute int64) []byte {
	mac := hmac.New(sha256.New, secret)
	mac.Write(fmt.Appendf(nil, "edr:uninstall-code:%d:%s:%d", Version, agentID, minute)) // Write của hash không bao giờ lỗi.
	sum := mac.Sum(nil)
	var head uint64
	for _, b := range sum[:7] { // 56 bit đầu, rồi bỏ 6 bit cuối còn 50.
		head = head<<8 | uint64(b)
	}
	return appendDigits(make([]byte, 0, tagDigits), head>>6, tagDigits)
}

// appendDigits nối value vào dst bằng đúng n ký tự base32, chữ số cao trước.
func appendDigits(dst []byte, value uint64, n int) []byte {
	for i := n - 1; i >= 0; i-- {
		dst = append(dst, alphabet[value>>(5*i)&31])
	}
	return dst
}

// digitOf đổi một ký tự người dùng gõ thành giá trị 0–31, -1 khi không thuộc bảng chữ.
func digitOf(r rune) int {
	switch {
	case r >= 'a' && r <= 'z':
		r -= 'a' - 'A'
	case r > 'z':
		return -1
	}
	switch r {
	case 'O':
		r = '0'
	case 'I', 'L':
		r = '1'
	}
	return strings.IndexRune(alphabet, r)
}
