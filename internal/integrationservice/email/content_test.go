package email_test

import (
	"encoding/hex"
	"net/mail"
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // Máy chạy test có thể không có zoneinfo.
	"unicode"
	"unicode/utf8"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/integrationservice/email"
)

// Địa chỉ IP, URL, đường dẫn, tài khoản, địa chỉ email và mã băm trong chữ do người đặt bị
// ẩn; ký tự điều khiển và đảo chiều bị bỏ; chữ thường dùng còn nguyên.
func TestRedact(t *testing.T) {
	sha := strings.Repeat("0123456789abcdef", 4)
	cases := []struct {
		name string // Tên ca.
		in   string // Chữ do người đặt.
		want string // Chữ đi vào thư.
	}{
		{"xuống dòng và tab", "Tải tệp\r\nBcc: x\ttin", "Tải tệpBcc: xtin"},
		{"đảo chiều và vô hình", "a\u202Ebc\u200Bd\u2028e\u2029f", "abcdef"},
		{"IPv4 kèm cổng", "nối tới 203.0.113.9:443 lạ", "nối tới [đã ẩn]:443 lạ"},
		{"IPv4 dính chữ", "host10.0.0.5x", "host[đã ẩn]x"},
		{"số phiên bản bốn phần", "Windows 10.0.19045.3803", "Windows [đã ẩn]"},
		{"ba phần không phải IP", "phiên bản 10.0.19045", "phiên bản 10.0.19045"},
		{"URL", "tải http://203.0.113.9/a.ps1 về", "tải [đã ẩn] về"},
		{"URL lược đồ lạ", "x ldap+s://dc/ou y", "x [đã ẩn] y"},
		{"IPv6 trong ngoặc", "tới [2001:db8::1]:443", "tới [[đã ẩn]]:443"},
		{"IPv6 kèm giao diện", "tới fe80::1%eth0 rồi", "tới [đã ẩn] rồi"},
		{"IPv6 đủ tám nhóm", "tới 2001:0db8:0:0:0:0:0:1", "tới [đã ẩn]"},
		{"IPv6 chứa IPv4", "tới ::ffff:10.0.0.1", "tới [đã ẩn]"},
		{"IPv6 sau nhãn", "server:2001:db8::1 addr:fe80::1", "server:[đã ẩn] addr:[đã ẩn]"},
		{"IPv6 trước dấu hai chấm", "tới fe80::1:lạ", "tới [đã ẩn]:lạ"},
		{"phạm vi C++ sau tên", "a std::add x::ab", "a std::add x::ab"},
		{"tên miền tài khoản", `đăng nhập CORP\an lạ`, "đăng nhập [đã ẩn] lạ"},
		{"đường dẫn Windows", `chạy C:\Users\an\x.exe`, "chạy [đã ẩn]"},
		{"UNC", `tới \\may\chia-se`, "tới [đã ẩn]"},
		{"đường dẫn Unix", "đọc /home/an/x/y xong", "đọc [đã ẩn] xong"},
		{"đường dẫn sau dấu bằng", "path=/etc/passwd", "path=[đã ẩn]"},
		{"đường dẫn trong ngoặc", `("/var/log/x")`, `("[đã ẩn]`},
		{"đường dẫn Windows gạch xuôi", "c:/Users/an", "c:[đã ẩn]"},
		{"một gạch chéo", "và/hoặc 24/7 /quét", "và/hoặc 24/7 /quét"},
		{"địa chỉ email", "gửi an@corp.test nhé", "gửi [đã ẩn] nhé"},
		{"a còng đứng đầu", "@types và a@", "@types và a@"},
		{"SHA-256", "mã " + sha + " lạ", "mã [đã ẩn] lạ"},
		{"MD5", "d41d8cd98f00b204e9800998ecf8427e", "[đã ẩn]"},
		{"31 ký tự hex", strings.Repeat("a", 31), strings.Repeat("a", 31)},
		{"C++ và giờ", "std::string lúc 22:40:00", "std::string lúc 22:40:00"},
		{"tiếng Việt", "certutil tải tệp từ Internet", "certutil tải tệp từ Internet"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, email.Redact(tt.in))
		})
	}
}

// Tên Máy bị sửa một phần hay có ký tự lạ thì thay cả tên.
func TestRedactHostname(t *testing.T) {
	for _, keep := range []string{"KT-05", "may_chu.noi-bo", "PC01"} {
		require.Equal(t, keep, email.RedactHostname(keep))
	}
	for _, hide := range []string{
		"", "10.0.0.5", "KT 05", "KT\n05", `CORP\KT`, "a@b", "http://x", strings.Repeat("ab", 16), "KT-05)",
	} {
		require.Equal(t, "(tên Máy đã ẩn)", email.RedactHostname(hide), "%q", hide)
	}
}

// Không tên nào thêm được dòng hay tiêu đề thư, và kết quả luôn là UTF-8 hợp lệ.
func FuzzRedact(f *testing.F) {
	for _, seed := range []string{"KT-05", "a\r\nBcc: x@y", "203.0.113.9", "::1", "\xff\xfe", "Kho\u2028x", `C:\a`} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, name string) {
		for _, out := range []string{email.Redact(name), email.RedactHostname(name)} {
			require.True(t, utf8.ValidString(out))
			require.False(t, strings.ContainsFunc(out, func(r rune) bool {
				return unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
			}), "%q", out)
		}
		zone := time.UTC
		subject, body := email.AlertsText(name, []email.Alert{{
			ID: make([]byte, 32), Severity: 5, Detection: name, Hostnames: []string{name}, GroupNames: []string{name},
		}}, "https://edr.example.com", zone)
		data := email.Message{From: "a@example.test", To: "b@example.test", Subject: subject, Body: body, ID: "i", Host: "h"}.Bytes()
		parsed, err := mail.ReadMessage(strings.NewReader(string(data)))
		require.NoError(t, err)
		require.Len(t, parsed.Header, 9, "không thêm được tiêu đề")
		require.NotContains(t, subject, "\n")
	})
}

// Thư một cảnh báo đúng như ví dụ ở mục 23.
func TestAlertsTextMatchesTheDesignExample(t *testing.T) {
	zone, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	require.NoError(t, err)
	first := time.Date(2026, 12, 28, 15, 40, 0, 0, time.UTC)
	id := []byte(strings.Repeat("\xab", 32))
	subject, body := email.AlertsText("Kho", []email.Alert{{
		ID: id, Severity: 5, Detection: "certutil tải tệp từ Internet", MachineCount: 2,
		Hostnames: []string{"KT-05", "KT-11"}, GroupNames: []string{"Kho", "Kế toán 2"}, EventCount: 6,
		FirstSeen: first, LastSeen: first.Add(4 * time.Minute), MatchedAt: first,
	}}, "https://edr.example.com/", zone)
	require.Equal(t, "[EDR] Nghiêm trọng: certutil tải tệp từ Internet", subject)
	require.Equal(t, "Quy tắc: Kho\n"+
		"Giờ theo múi Asia/Ho_Chi_Minh. Số liệu lấy lúc cảnh báo khớp quy tắc.\n\n"+
		"1. [Nghiêm trọng] certutil tải tệp từ Internet\n"+
		"   Máy: KT-05, KT-11 (tổng 2 máy)\n"+
		"   Nhóm: Kho, Kế toán 2\n"+
		"   Số lần: 6\n"+
		"   Lần đầu: 28/12/2026 22:40:00. Lần cuối: 28/12/2026 22:44:00\n"+
		"   Xem: https://edr.example.com/alerts/"+hex.EncodeToString(id)+"\n\n"+
		"Thư này không ghi địa chỉ IP, tài khoản, đường dẫn hay mã băm. Mở liên kết và đăng nhập để xem chi tiết.\n", body)
}

// Quá 100 cảnh báo thì liệt kê mức cao trước, mới trước, và đếm phần còn lại theo mức.
func TestAlertsTextListsAHundredAndCountsTheRest(t *testing.T) {
	start := time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC)
	var alerts []email.Alert
	for i := range 90 {
		alerts = append(alerts, email.Alert{ID: make([]byte, 32), Severity: 4, Detection: "cao", MatchedAt: start.Add(time.Duration(i) * time.Second)})
	}
	for i := range 80 {
		alerts = append(alerts, email.Alert{ID: make([]byte, 32), Severity: 5, Detection: "gấp", MatchedAt: start.Add(time.Duration(i) * time.Second)})
	}
	subject, body := email.AlertsText("Kho", alerts, "https://edr.example.com", time.UTC)
	require.Equal(t, "[EDR] 170 cảnh báo, cao nhất Nghiêm trọng (Kho)", subject)
	require.Equal(t, 80, strings.Count(body, "[Nghiêm trọng] gấp"))
	require.Equal(t, 20, strings.Count(body, "[Cao] cao"))
	require.Contains(t, body, "100. [Cao] cao")
	require.NotContains(t, body, "101. ")
	require.Contains(t, body, "Còn 70 cảnh báo không liệt kê: Cao 70.\nXem tất cả: https://edr.example.com/alerts\n")
}

// Đúng một cảnh báo nhưng không phải Nghiêm trọng thì chủ đề đếm, không nêu tên luật.
func TestAlertsTextSubjectOfASingleHighAlert(t *testing.T) {
	subject, _ := email.AlertsText(`Kho "A"`, []email.Alert{{ID: make([]byte, 32), Severity: 4, Detection: "x"}},
		"https://edr.example.com", time.UTC)
	require.Equal(t, `[EDR] 1 cảnh báo, cao nhất Cao (Kho "A")`, subject)
}

// Thư báo ghi tên quy tắc, nhóm không còn, hệ quả và liên kết tới trang quy tắc.
func TestNoticeText(t *testing.T) {
	subject, body := email.NoticeText("Kho", []string{"Kế toán", `C:\x`}, "https://edr.example.com/")
	require.Equal(t, `[EDR] Quy tắc "Kho": nhóm không còn`, subject)
	require.Contains(t, body, "Quy tắc: Kho\n")
	require.Contains(t, body, "Nhóm không còn: Kế toán, [đã ẩn].\n")
	require.Contains(t, body, "quy tắc không còn khớp cảnh báo mới")
	require.Contains(t, body, "https://edr.example.com/email-rules")
}
