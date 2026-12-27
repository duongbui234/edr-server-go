// Package siem gửi dòng CEF tới SIEM qua syslog TLS (LLD 06.22 mục 6 và 7): đóng khung
// syslog, bản thử, đóng sạch và luồng gửi cảnh báo từ topic alert.
package siem

import (
	"crypto/rand"
	"strconv"
	"strings"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

const (
	// facility local0 (16) của syslog: dải dành cho ứng dụng tự đặt.
	facility = 16
	// severityInfo là mức syslog của bản thử (6, thông tin).
	severityInfo = 6
	// appName là trường APP-NAME của RFC 5424, cố định để SIEM lọc theo nguồn.
	appName = "edr-server"
	// msgIDTest là trường MSGID của bản thử, phân biệt với "alert".
	msgIDTest = "test"
	// msgIDAlert là trường MSGID của dòng cảnh báo.
	msgIDAlert = "alert"
	// timeLayout: RFC 3339 theo UTC tới micro giây, đúng độ chính xác tối đa của RFC 5424.
	timeLayout = "2006-01-02T15:04:05.000000Z"
	// testPrefix mở đầu mã của bản thử, để tìm trên SIEM.
	testPrefix = "EDR-TEST-"
	// crockford là bảng chữ base32 của Crockford: bỏ I, L, O, U để người đọc không
	// nhầm khi gõ mã vào ô tìm kiếm của SIEM.
	crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
)

// alertSeverity đổi mức độ của cảnh báo (OCSF) sang mức syslog của PRI (mục 7.1).
// Decode chỉ cho bốn giá trị này đi qua.
var alertSeverity = map[int]int{
	alertcontract.SeverityLow:      5, // notice.
	alertcontract.SeverityMedium:   4, // warning.
	alertcontract.SeverityHigh:     3, // error.
	alertcontract.SeverityCritical: 2, // critical.
}

// AlertMessage dựng bản tin syslog của một bản tin cảnh báo (mục 7.1): giờ là CreatedAt
// của bản tin nên gửi lại ra đúng dòng cũ, MSG là dòng CEF dùng chung với tệp xuất.
//
// Tham số:
//   - m:        bản tin đã qua alertcontract.Decode.
//   - hostname: EDR_INTEGRATION_SERVICE_SYSLOG_HOSTNAME.
//
// Trả bản tin chưa đóng khung.
func AlertMessage(m alertcontract.Message, hostname string) []byte {
	line := alertcontract.BuildCEF(alertcontract.CEFFromMessage(m))
	return message(alertSeverity[m.Severity], m.CreatedAt, hostname, msgIDAlert, string(line))
}

// message dựng một bản tin RFC 5424: "<PRI>1 TIMESTAMP HOSTNAME APP-NAME - MSGID - MSG".
// Không có PROCID, structured data hay BOM.
//
// Tham số:
//   - severity: mức syslog 0–7.
//   - at:       giờ ghi vào bản tin, đổi sang UTC.
//   - hostname: EDR_INTEGRATION_SERVICE_SYSLOG_HOSTNAME.
//   - msgID:    "test" hoặc "alert".
//   - msg:      dòng CEF.
func message(severity int, at time.Time, hostname, msgID, msg string) []byte {
	var b strings.Builder
	b.WriteString("<")
	b.WriteString(strconv.Itoa(facility*8 + severity)) // PRI = facility × 8 + mức.
	b.WriteString(">1 ")                               // Phiên bản 1 của RFC 5424.
	b.WriteString(at.UTC().Format(timeLayout))
	b.WriteString(" ")
	b.WriteString(hostname)
	b.WriteString(" " + appName + " - ") // "-": không có PROCID.
	b.WriteString(msgID)
	b.WriteString(" - ") // "-": không có structured data.
	b.WriteString(msg)
	return []byte(b.String())
}

// Frame đóng khung một bản tin theo RFC 5425: độ dài tính bằng byte, một dấu cách,
// rồi bản tin. SIEM dựa vào độ dài này để tách các bản tin trên cùng một kết nối.
func Frame(msg []byte) []byte {
	head := strconv.Itoa(len(msg)) + " "
	return append([]byte(head), msg...)
}

// NewTestCode trả mã mới của một bản thử: "EDR-TEST-" và 8 ký tự ngẫu nhiên. Mã chỉ
// để tìm lại dòng trên SIEM, không phải bí mật.
func NewTestCode() string {
	var random [8]byte
	_, _ = rand.Read(random[:]) // crypto/rand.Read không bao giờ trả lỗi (Go 1.24+).
	code := []byte(testPrefix)
	for _, b := range random {
		code = append(code, crockford[int(b)%len(crockford)]) // 256 chia hết cho 32 nên không lệch.
	}
	return string(code)
}

// TestMessage dựng bản tin của bản thử (mục 7.4): một dòng CEF cố định mang mã code ở
// externalId.
//
// Tham số:
//   - code:     mã từ NewTestCode.
//   - hostname: tên máy ghi vào đầu syslog.
//   - at:       giờ gửi.
func TestMessage(code, hostname string, at time.Time) []byte {
	// code chỉ gồm chữ và số nên không cần thoát ký tự đặc biệt của CEF.
	line := "CEF:0|EDR Server|EDR Server|1.0|edr-test|Bản thử kết nối|1|externalId=" + code + " msg=Gửi từ trang Tích hợp"
	return message(severityInfo, at, hostname, msgIDTest, line)
}
