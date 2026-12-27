package alertcontract

// Dựng một dòng CEF (Common Event Format, khuôn chữ mà SIEM đọc được) theo 06.22
// mục 7 và 06.19 mục 7. Tệp xuất ở trang Cảnh báo (Alert Management) và phần gửi
// SIEM (Integration Service) cùng gọi BuildCEF, nên hai nơi không lệch nhau về tên
// trường, thứ tự hay cách thoát ký tự. Tệp này không chạm mạng hay database: cùng
// đầu vào luôn ra cùng một dòng.

import (
	"bytes"
	"cmp"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

// MaxCEFBytes là trần của một dòng CEF, tính bằng byte và không kể ký tự xuống
// dòng (06.22 mục 7.3). RFC 5425 (syslog qua TLS) khuyên bên nhận đọc được 8.192
// byte; chừa dưới 200 byte cho đầu syslog. SIEM gặp dòng dài hơn thường cắt cụt
// giữa một trường.
const MaxCEFBytes = 8000

// MaxCEFHosts là số tên Máy tối đa ở trường cs4. Cảnh báo có thể gắn hàng nghìn
// Máy, nên dòng CEF chỉ nêu vài tên mới nhất; tổng số nằm ở cn1.
const MaxCEFHosts = 10

// CEFLine là các dữ kiện của một dòng CEF. Dòng gửi SIEM dựng bằng CEFFromMessage;
// tệp xuất dựng từ hồ sơ đã lọc theo phạm vi người xuất. Trường rỗng hay bằng 0
// thì không có mặt trên dòng, trừ cnt, start và end.
//
// Mọi chuỗi ở đây có thể do kẻ tấn công đặt (tên luật, tên Máy, tên tệp, tài
// khoản); BuildCEF thoát ký tự, bên gọi đưa giá trị thô.
type CEFLine struct {
	AlertID AlertID // cs1: cảnh báo, chung cho mọi dòng của nó để SIEM gom lại.
	// MessageID là externalId: ID bản tin, để SIEM bỏ dòng gửi trùng. uuid.Nil ở
	// tệp xuất, vì một dòng của tệp là cả cảnh báo chứ không phải một bản tin.
	MessageID uuid.UUID

	RuleID   uuid.UUID // Phần đầu dòng: ID loại sự kiện của CEF. SIEM lọc theo luật bằng giá trị này.
	Title    string    // Phần đầu dòng: tên hiện ở SIEM.
	Severity int       // SeverityLow tới SeverityCritical của OCSF; đổi sang thang 0–10 của CEF.
	Source   Source    // cat: nơi phát hiện. Cũng quyết định có viết cs5 hay không.

	FirstSeen time.Time // start: giờ phát sinh sớm nhất.
	LastSeen  time.Time // end: giờ phát sinh muộn nhất.
	Count     uint64    // cnt: dòng SIEM là số sự kiện mới của bản tin; tệp xuất là tổng của cảnh báo.

	Observables []Observable // Nguồn của src hoặc c6a2, suser, fname, filePath, fileHash.

	LatestHostname string  // dhost: tên một Máy, thường là Máy thấy gần nhất. Rỗng thì bỏ.
	HostCount      int     // cn1: số bản cài khác nhau, kể cả những bản không nằm trong Agents. 0 thì bỏ.
	Agents         []Agent // Nguồn của cs4: chỉ đọc Hostname và LastSeen. Thứ tự bất kỳ.

	IoC         string   // cs5: giá trị chỉ dấu đã khớp; chỉ viết khi Source là SourceIoC.
	Disposition int      // act: lớp bảo vệ trên máy đã làm gì (OCSF). 0: không có thông tin.
	Status      string   // cs2: trạng thái xử lý, chỉ tệp xuất điền. SIEM không nhận trạng thái (Q5).
	Attacks     []string // cs3: mã kỹ thuật MITRE ATT&CK.
}

// CEFFromMessage lấy từ một bản tin các dữ kiện của dòng gửi SIEM (06.22 mục 7.2).
// Đây là bước dựng dòng của luồng gửi SIEM: phần gửi không tự rút trường nào.
//
// Tham số m là bản tin đã qua Decode. Trả CEFLine có MessageID và không có Status.
// Số Máy, tên Máy và cnt là của phần mới trong bản tin này, không phải của cả cảnh
// báo (Đ5). Không có lỗi: trường bản tin không có thì dòng không có.
func CEFFromMessage(m Message) CEFLine {
	line := CEFLine{
		AlertID:     m.AlertID,               // Gom các dòng của cùng cảnh báo.
		MessageID:   m.OccurrenceID,          // Gửi lại giữ nguyên, nên SIEM bỏ trùng được.
		RuleID:      m.RuleID,                // Loại sự kiện.
		Title:       m.Title,                 // Tên hiện cho người trực.
		Severity:    m.Severity,              // Mức độ OCSF.
		Source:      m.Source,                // Nơi phát hiện.
		FirstSeen:   m.FirstSeen,             // Đầu khoảng của phần mới.
		LastSeen:    m.LastSeen,              // Cuối khoảng của phần mới.
		Count:       uint64(max(m.Count, 0)), // Phần tăng thêm; Decode đã từ chối số âm, max chặn việc đổi kiểu thành số khổng lồ.
		Observables: m.Observables,           // Địa chỉ, tài khoản, tệp.
		Agents:      m.Agents,                // Tên cho cs4.
		Attacks:     m.Attacks,               // Kỹ thuật MITRE.
	}
	if m.IoC != nil {
		line.IoC = m.IoC.Value // Giá trị đầy đủ, để SIEM nối với log tường lửa.
	}

	// Một bản cài đổi nhóm giữa cửa sổ có hai phần tử trong Agents, nên đếm theo ID.
	installs := map[uuid.UUID]bool{}
	for _, a := range m.Agents {
		installs[a.ID] = true
	}
	line.HostCount = len(installs)
	for _, a := range agentsNewestFirst(m.Agents) {
		if a.Hostname != "" { // dhost là bản cài thấy muộn nhất CÓ tên.
			line.LatestHostname = a.Hostname
			break
		}
	}

	// act là kết quả của sự kiện mẫu muộn nhất có giá trị này. Cùng giờ thì lấy
	// event_id nhỏ nhất, đúng cách câu SQL của tệp xuất chọn.
	var latest *Evidence
	for i := range m.Evidence {
		e := &m.Evidence[i]
		if e.Disposition == 0 {
			continue
		}
		if latest == nil || cmp.Or(e.Time.Compare(latest.Time), bytes.Compare(latest.EventID[:], e.EventID[:])) > 0 {
			latest = e
		}
	}
	if latest != nil {
		line.Disposition = latest.Disposition
	}
	return line
}

// BuildCEF dựng một dòng CEF, không kèm ký tự xuống dòng: tệp xuất tự nối các
// dòng, phần gửi SIEM đóng khung syslog quanh nó.
//
// Tên luật, tên tệp, tài khoản và tên Máy đều có thể do kẻ tấn công đặt, nên mọi
// giá trị đi qua cefHeader hoặc cefValue: sót một ký tự xuống dòng là chèn được
// một dòng CEF giả vào SIEM.
//
// Dòng không bao giờ quá MaxCEFBytes. Quá trần thì bỏ lần lượt tới khi vừa, theo
// 06.22 mục 7.3: từng tên trong cs4 từ cuối (hết tên thì cả cs4), cs3, filePath,
// fname, suser. Luôn bỏ cả giá trị, không cắt giữa chừng, nên không đứt giữa một
// ký tự và giá trị còn lại đúng nguyên. AlertID và số Máy không bao giờ bị bỏ.
//
// Mỗi giá trị còn được cắt theo trần của hợp đồng (06.19 mục 3.1) trước khi ghép.
// Dữ liệu từ topic hay database đã trong trần nên không bị cắt gì; bước này chỉ để
// phần không được bỏ luôn đủ nhỏ, kể cả khi bên gọi đưa dữ liệu chưa kiểm.
//
// Tham số line là dữ kiện của dòng. Không có lỗi: mọi đầu vào đều viết ra được.
func BuildCEF(line CEFLine) []byte {
	parts := cefParts{
		user:     cefObserved(line.Observables, "user.name"),
		fileName: cefObserved(line.Observables, "file.name"),
		filePath: cefObserved(line.Observables, "file.path"),
		hosts:    cefHosts(line.Agents),
		mitre:    strings.Join(line.Attacks, ","),
	}
	for {
		out := renderCEF(line, parts)
		if len(out) <= MaxCEFBytes {
			return out
		}
		// Mỗi vòng bỏ đúng một thứ rồi đo lại, để không bỏ nhiều hơn cần.
		switch {
		case len(parts.hosts) > 0:
			parts.hosts = parts.hosts[:len(parts.hosts)-1] // Tên cuối là Máy thấy lâu nhất.
		case parts.mitre != "":
			parts.mitre = "" // Tra lại được từ luật.
		case parts.filePath != "":
			parts.filePath = ""
		case parts.fileName != "":
			parts.fileName = ""
		case parts.user != "":
			parts.user = ""
		default:
			// Không tới được: phần còn lại, mỗi giá trị ở trần và toàn ký tự bốn byte,
			// vẫn dưới MaxCEFBytes. FuzzBuildCEF giữ tính chất này.
			return out
		}
	}
}

// cefParts là những giá trị của dòng được phép bỏ khi dòng quá trần. Tách khỏi
// CEFLine để việc bỏ không sửa dữ liệu của bên gọi.
type cefParts struct {
	hosts    []string // cs4: tên Máy đã chọn, mới thấy trước.
	mitre    string   // cs3.
	filePath string   // filePath.
	fileName string   // fname.
	user     string   // suser.
}

// cefSeverity đổi severity_id của OCSF (2 thấp tới 5 nghiêm trọng) sang thang 0–10
// của CEF (06.19 mục 7).
var cefSeverity = map[int]string{SeverityLow: "3", SeverityMedium: "5", SeverityHigh: "8", SeverityCritical: "10"}

// renderCEF viết một dòng từ line và parts, theo đúng thứ tự trường của 06.22 mục
// 7.2. Tham số parts giữ các trường có thể bỏ. Trả dòng không kèm xuống dòng.
func renderCEF(line CEFLine, parts cefParts) []byte {
	var out bytes.Buffer
	// Bảy phần đầu, ngăn bằng dấu gạch đứng: phiên bản CEF, hãng, sản phẩm, phiên
	// bản sản phẩm, ID loại sự kiện (ID luật), tên và mức độ.
	out.WriteString("CEF:0|EDR Server|EDR Server|1.0|" + line.RuleID.String() + "|" +
		cefHeader(cut(line.Title, MaxTitle)) + "|" + cefSeverity[line.Severity] + "|")

	ext := cefExtension{out: &out}
	ext.labelled("cs1", "AlertID", line.AlertID.String()) // Không dùng externalId vì trường đó chỉ nhận 40 ký tự.
	if line.MessageID != uuid.Nil {
		ext.add("externalId", line.MessageID.String()) // ID bản tin dài 36 ký tự, vừa trường này.
	}
	ext.add("start", strconv.FormatInt(line.FirstSeen.UnixMilli(), 10)) // CEF nhận giờ là số mili giây từ 1970.
	ext.add("end", strconv.FormatInt(line.LastSeen.UnixMilli(), 10))
	ext.add("cnt", strconv.FormatUint(line.Count, 10))

	// src chỉ nhận IPv4; địa chỉ IPv6 có chỗ riêng là c6a2. Chuỗi không phải địa
	// chỉ thì bỏ, vì SIEM đọc hai trường này theo kiểu địa chỉ.
	if address, err := netip.ParseAddr(cefObserved(line.Observables, "src_endpoint.ip")); err == nil {
		if address.Is4() {
			ext.add("src", address.String())
		} else {
			ext.labelled("c6a2", "Source IPv6 Address", address.String())
		}
	}
	ext.add("suser", parts.user)
	ext.add("fname", parts.fileName)
	ext.add("filePath", parts.filePath)
	ext.add("fileHash", cefObserved(line.Observables, "file.hash.sha256"))
	ext.add("dhost", cut(line.LatestHostname, MaxHostname))
	if line.HostCount > 0 { // Cảnh báo hệ thống không gắn Máy thì không nói "0 Máy".
		ext.labelled("cn1", "HostCount", strconv.Itoa(line.HostCount))
	}
	ext.labelled("cs4", "Hosts", strings.Join(parts.hosts, ","))
	if line.Source == SourceIoC {
		ext.labelled("cs5", "IoC", cut(line.IoC, MaxIndicatorValue)) // Trần bằng trần của hợp đồng, nên giá trị thật luôn đầy đủ.
	}
	ext.add("cat", cut(string(line.Source), MaxObservableName))
	if line.Disposition != 0 {
		ext.add("act", strconv.Itoa(line.Disposition)) // Chỉ cảnh báo tại máy mới có.
	}
	ext.labelled("cs2", "Status", cut(line.Status, MaxObservableName))
	ext.labelled("cs3", "MITRE", parts.mitre)
	return out.Bytes()
}

// cefObserved trả giá trị của đối tượng tên name đi vào dòng, đã cắt theo trần của
// hợp đồng; rỗng khi không có. Lấy giá trị nhỏ nhất (so từng byte) thay vì dòng
// đầu tiên để kết quả không phụ thuộc thứ tự đọc từ kho.
//
// Tham số: observables là đối tượng của bản tin hoặc cảnh báo; name là tên trường
// OCSF, ví dụ "user.name".
func cefObserved(observables []Observable, name string) string {
	first := ""
	for _, o := range observables {
		if o.Name == name && (first == "" || o.Value < first) {
			first = o.Value
		}
	}
	return cut(first, MaxObservableValue)
}

// agentsNewestFirst trả bản sao của agents, bản cài thấy muộn nhất đứng trước.
// Không sửa slice của bên gọi. Cùng giờ thì xếp theo ID rồi tên, để cùng đầu vào
// luôn ra cùng thứ tự.
func agentsNewestFirst(agents []Agent) []Agent {
	return slices.SortedFunc(slices.Values(agents), func(a, b Agent) int {
		return cmp.Or(b.LastSeen.Compare(a.LastSeen), bytes.Compare(a.ID[:], b.ID[:]), cmp.Compare(a.Hostname, b.Hostname))
	})
}

// cefHosts chọn tên cho cs4: tối đa MaxCEFHosts tên khác nhau, mới thấy trước. Bản
// cài chưa biết tên bị bỏ qua (nó vẫn được đếm ở cn1).
//
// Tham số agents theo thứ tự bất kỳ.
func cefHosts(agents []Agent) []string {
	var names []string
	for _, a := range agentsNewestFirst(agents) {
		// cs4 ngăn các tên bằng dấu phẩy, mà CEF không có cách thoát dấu phẩy trong
		// một tên. Giữ nguyên thì một tên thành hai Máy ở SIEM.
		name := strings.ReplaceAll(cut(a.Hostname, MaxHostname), ",", " ")
		if name == "" || slices.Contains(names, name) {
			continue
		}
		names = append(names, name)
		if len(names) == MaxCEFHosts {
			break
		}
	}
	return names
}

// cefExtension viết phần mở rộng "khoá=giá trị" của một dòng CEF, cách nhau bằng
// dấu cách.
type cefExtension struct {
	out     *bytes.Buffer // Dòng đang dựng.
	started bool          // true: đã có một cặp, cặp sau cần dấu cách đứng trước.
}

// add viết một cặp khoá=giá trị. Giá trị rỗng thì bỏ cả cặp, để SIEM không hiểu
// "không biết" thành một chuỗi rỗng.
//
// Tham số: key là tên trường CEF do code này đặt, value là giá trị chưa thoát.
func (e *cefExtension) add(key, value string) {
	if value == "" {
		return
	}
	if e.started {
		e.out.WriteByte(' ')
	}
	e.started = true
	e.out.WriteString(key + "=" + cefValue.Replace(blankControls(value, true)))
}

// labelled viết một trường tự đặt tên của CEF cùng nhãn của nó (cs1Label=… cs1=…).
//
// Tham số: key là cs1–cs5, cn1 hoặc c6a2; label là tên hiện ở SIEM; value rỗng thì
// không viết cả nhãn.
func (e *cefExtension) labelled(key, label, value string) {
	if value == "" {
		return
	}
	e.add(key+"Label", label)
	e.add(key, value)
}

// cefValue thoát ký tự của phần mở rộng: gạch chéo ngược, dấu bằng (ngăn khoá và
// giá trị) và hai ký tự xuống dòng, viết thành \r và \n. NewReplacer đi một lượt
// nên gạch chéo vừa thêm không bị thoát lần nữa.
var cefValue = strings.NewReplacer(`\`, `\\`, `=`, `\=`, "\r", `\r`, "\n", `\n`)

// cefHeaderReplacer thoát ký tự của phần đầu: gạch chéo ngược và gạch đứng.
var cefHeaderReplacer = strings.NewReplacer(`\`, `\\`, `|`, `\|`)

// cefHeader đưa s vào phần đầu của dòng CEF. Phần đầu không có cách viết xuống
// dòng, nên xuống dòng và ký tự điều khiển thành dấu cách.
func cefHeader(s string) string {
	return cefHeaderReplacer.Replace(blankControls(s, false))
}

// blankControls thay ký tự điều khiển và hai ký tự ngắt dòng của Unicode bằng dấu
// cách; byte không phải UTF-8 thành U+FFFD (strings.Map làm việc này). keepBreaks
// giữ lại CR và LF cho bên gọi tự viết thành \r, \n.
func blankControls(s string, keepBreaks bool) string {
	return strings.Map(func(r rune) rune {
		if keepBreaks && (r == '\r' || r == '\n') {
			return r
		}
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' {
			return ' '
		}
		return r
	}, s)
}
