package email

// Chủ đề và thân của thư cảnh báo và thư báo nhóm không còn (06.22 mục 23). Nội dung chỉ lấy
// từ những gì bên gọi truyền vào, tức các cột của mục chờ và tên quy tắc: không có tiêu đề,
// mô tả, thực thể hay bằng chứng của cảnh báo trên đường này.

import (
	"cmp"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
)

// maxListed là số cảnh báo nhiều nhất một thư liệt kê (Đ23); phần còn lại chỉ đếm theo mức.
const maxListed = 100

// timeLayout là cách ghi giờ trong thư: ngày/tháng/năm giờ:phút:giây.
const timeLayout = "02/01/2006 15:04:05"

// severityNames là tên mức như Web Console ghi.
var severityNames = map[int]string{
	alertcontract.SeverityLow:      "Thấp",
	alertcontract.SeverityMedium:   "Trung bình",
	alertcontract.SeverityHigh:     "Cao",
	alertcontract.SeverityCritical: "Nghiêm trọng",
}

// Alert là một cảnh báo trong thư, đúng như mục chờ giữ lúc nó khớp quy tắc. Các chuỗi còn
// thô: AlertsText lọc chúng.
type Alert struct {
	ID           []byte    // 32 byte, thành liên kết mở cảnh báo.
	Severity     int       // 2 Thấp … 5 Nghiêm trọng.
	Detection    string    // Tên luật, không phải tiêu đề cảnh báo.
	MachineCount int       // Tổng số Máy lúc khớp, có thể lớn hơn số tên.
	Hostnames    []string  // Tối đa 10 tên Máy, do Agent tự khai.
	GroupNames   []string  // Tên các nhóm của những Máy đó.
	EventCount   int64     // "Số lần".
	FirstSeen    time.Time // Lần phát sinh đầu; zero thì bỏ dòng giờ.
	LastSeen     time.Time // Lần phát sinh cuối.
	MatchedAt    time.Time // Lúc khớp quy tắc: xếp thứ tự liệt kê.
}

// AlertsText dựng chủ đề và thân của thư mang alerts (ít nhất một cảnh báo).
//
// Tham số:
//   - rule:    tên quy tắc.
//   - alerts:  mọi cảnh báo của lượt gửi; chỉ 100 cảnh báo đầu theo mức rồi độ mới được liệt
//     kê, phần còn lại được đếm.
//   - console: EDR_API_GATEWAY_ORIGIN, gốc của liên kết.
//   - zone:    múi giờ của giờ ghi trong thư.
//
// Trả chủ đề một dòng và thân xuống dòng bằng "\n".
func AlertsText(rule string, alerts []Alert, console string, zone *time.Location) (subject, body string) {
	alerts = slices.Clone(alerts)
	slices.SortStableFunc(alerts, func(a, b Alert) int {
		return cmp.Or(cmp.Compare(b.Severity, a.Severity), b.MatchedAt.Compare(a.MatchedAt))
	})
	rule = Redact(rule)
	console = strings.TrimRight(console, "/")
	highest := alerts[0].Severity
	if len(alerts) == 1 && highest == alertcontract.SeverityCritical {
		subject = "[EDR] Nghiêm trọng: " + Redact(alerts[0].Detection)
	} else {
		subject = fmt.Sprintf("[EDR] %d cảnh báo, cao nhất %s (%s)", len(alerts), severityNames[highest], rule)
	}

	var out strings.Builder
	fmt.Fprintf(&out, "Quy tắc: %s\n", rule)
	fmt.Fprintf(&out, "Giờ theo múi %s. Số liệu lấy lúc cảnh báo khớp quy tắc.\n\n", zone)
	for i, alert := range alerts[:min(len(alerts), maxListed)] {
		fmt.Fprintf(&out, "%d. [%s] %s\n", i+1, severityNames[alert.Severity], Redact(alert.Detection))
		hosts := make([]string, len(alert.Hostnames))
		for j, name := range alert.Hostnames {
			hosts[j] = RedactHostname(name)
		}
		if len(hosts) > 0 {
			fmt.Fprintf(&out, "   Máy: %s (tổng %d máy)\n", strings.Join(hosts, ", "), alert.MachineCount)
		} else {
			fmt.Fprintf(&out, "   Máy: tổng %d máy\n", alert.MachineCount)
		}
		if len(alert.GroupNames) > 0 {
			groups := make([]string, len(alert.GroupNames))
			for j, name := range alert.GroupNames {
				groups[j] = Redact(name)
			}
			fmt.Fprintf(&out, "   Nhóm: %s\n", strings.Join(groups, ", "))
		}
		fmt.Fprintf(&out, "   Số lần: %d\n", alert.EventCount)
		if !alert.FirstSeen.IsZero() && !alert.LastSeen.IsZero() {
			fmt.Fprintf(&out, "   Lần đầu: %s. Lần cuối: %s\n",
				alert.FirstSeen.In(zone).Format(timeLayout), alert.LastSeen.In(zone).Format(timeLayout))
		}
		fmt.Fprintf(&out, "   Xem: %s/alerts/%s\n\n", console, hex.EncodeToString(alert.ID))
	}
	if len(alerts) > maxListed {
		rest := map[int]int{} // Mức → số cảnh báo không liệt kê.
		for _, alert := range alerts[maxListed:] {
			rest[alert.Severity]++
		}
		var counts []string
		for severity := alertcontract.SeverityCritical; severity >= alertcontract.SeverityLow; severity-- {
			if n := rest[severity]; n > 0 {
				counts = append(counts, fmt.Sprintf("%s %d", severityNames[severity], n))
			}
		}
		fmt.Fprintf(&out, "Còn %d cảnh báo không liệt kê: %s.\n", len(alerts)-maxListed, strings.Join(counts, ", "))
		fmt.Fprintf(&out, "Xem tất cả: %s/alerts\n\n", console)
	}
	out.WriteString("Thư này không ghi địa chỉ IP, tài khoản, đường dẫn hay mã băm. Mở liên kết và đăng nhập để xem chi tiết.\n")
	return subject, out.String()
}

// NoticeText dựng thư báo rằng các nhóm của một quy tắc đã bị xoá.
//
// Tham số:
//   - rule:    tên quy tắc.
//   - groups:  tên các nhóm không còn.
//   - console: EDR_API_GATEWAY_ORIGIN.
func NoticeText(rule string, groups []string, console string) (subject, body string) {
	rule = Redact(rule)
	names := make([]string, len(groups))
	for i, name := range groups {
		names[i] = Redact(name)
	}
	subject = "[EDR] Quy tắc \"" + rule + "\": nhóm không còn" // %q sẽ thêm "\" vào tên có dấu nháy.
	body = fmt.Sprintf("Quy tắc: %s\n\n"+
		"Nhóm không còn: %s.\n"+
		"Vì vậy quy tắc không còn khớp cảnh báo mới.\n\n"+
		"Xem và sửa quy tắc: %s/email-rules\n",
		rule, strings.Join(names, ", "), strings.TrimRight(console, "/"))
	return subject, body
}
