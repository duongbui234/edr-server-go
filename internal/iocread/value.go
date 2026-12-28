// Package iocread đọc và chuẩn hoá IoC (mã băm, IP) từ dữ liệu ngoài (LLD 06.17 mục 3.2 và
// 18). Đây là thư viện thuần (Đ39): không giữ dữ liệu, không gọi mạng, không biết container
// nào. Detection engine dùng nó cho tệp CSV, tệp STIX, thu hồi và loại trừ; Integration
// Service dùng cho nguồn TAXII. Một quy tắc nằm một chỗ để "kéo thử" không nói khác "nạp
// thật".
package iocread

import (
	"encoding/hex"
	"net/netip"
	"slices"
	"strings"
)

// Mã lý do của một giá trị không dùng được (06.17 mục 3.2, 18.2). Mã đi ra tới Console, nơi
// đổi thành câu tiếng Việt, nên không đổi tên mã đã phát hành.
const (
	ValueRequired    = "VALUE_REQUIRED"    // Ô trống.
	ValueUnknown     = "VALUE_UNKNOWN"     // Không nhận ra là mã băm hay IP.
	ValueUnsupported = "VALUE_UNSUPPORTED" // Dải IP, tên miền, URL: chưa nhận (Q33).
	IPInternal       = "IP_INTERNAL"       // IP nội bộ, loopback, link-local, multicast, 0.0.0.0.
	IPUnmatchable    = "IP_UNMATCHABLE"    // Địa chỉ mà không sự kiện nào ghi đúng dạng đó.
	HashEmptyFile    = "HASH_EMPTY_FILE"   // Mã băm của tệp rỗng.
)

// emptyFileHashes là SHA-256, SHA-1 và MD5 của tệp rỗng. IoC như vậy khớp mọi tệp rỗng trên
// mọi Máy, nên không nhận (Đ4).
var emptyFileHashes = []string{
	"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
	"da39a3ee5e6b4b0d3255bfef95601890afd80709",
	"d41d8cd98f00b204e9800998ecf8427e",
}

// ipv4Compatible là khối ::/96 đã bỏ dùng. Kho đổi địa chỉ trong khối này sang dạng khác với
// chữ người dùng gõ, nên IoC ở đây không bao giờ khớp.
var ipv4Compatible = netip.MustParsePrefix("::/96")

// Normalize đổi một chuỗi thành giá trị chuẩn và loại của nó, đúng dạng cột đối chiếu của kho
// (06.17 mục 4). Mọi đường đưa IoC vào server đi qua hàm này.
//
// Tham số raw là chữ người dùng gõ hay nguồn gửi, đã bỏ khoảng trắng hai đầu.
//
// Trả giá trị (mã băm chữ thường, hoặc IP dạng chuẩn) và loại sha256, sha1, md5 hay ip. Giá
// trị không dùng được thì trả code khác rỗng là một trong các mã ở trên, còn value và kind
// rỗng.
func Normalize(raw string) (value, kind, code string) {
	if raw == "" {
		return "", "", ValueRequired
	}
	lower := strings.ToLower(raw) // Cùng mã băm viết hoa hay thường là một IoC.
	if _, err := hex.DecodeString(lower); err == nil {
		switch len(lower) { // Độ dài là thứ duy nhất phân biệt ba thuật toán.
		case 64:
			kind = "sha256"
		case 40:
			kind = "sha1"
		case 32:
			kind = "md5"
		}
		if kind != "" {
			if slices.Contains(emptyFileHashes, lower) {
				return "", "", HashEmptyFile
			}
			return lower, kind, ""
		}
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		// Tên miền, URL và dải IP là thứ người ta hay có trong tệp: nói rõ là chưa nhận (Q33).
		if strings.ContainsRune(raw, '/') || (strings.ContainsRune(raw, '.') && !strings.ContainsAny(raw, " :[")) {
			return "", "", ValueUnsupported
		}
		return "", "", ValueUnknown
	}
	if addr.Zone() != "" {
		return "", "", IPUnmatchable // Không sự kiện nào ghi zone (fe80::1%eth0).
	}
	addr = addr.Unmap() // ::ffff:a.b.c.d và a.b.c.d là một máy; kho lưu dạng IPv4.
	switch {
	case addr.IsPrivate(), addr.IsLoopback(), addr.IsLinkLocalUnicast(), addr.IsMulticast(), addr.IsUnspecified():
		return "", "", IPInternal
	case addr.Is6() && ipv4Compatible.Contains(addr):
		return "", "", IPUnmatchable
	}
	return addr.String(), "ip", ""
}

// DefaultSeverity trả mức OCSF của cảnh báo khi nguồn không nói gì (Q36, 06.17 mục 18.4): IP
// Trung bình (3) vì một địa chỉ hay bị dùng chung, mã băm Cao (4). kind là loại do Normalize
// trả.
func DefaultSeverity(kind string) int {
	if kind == "ip" {
		return 3
	}
	return 4
}
