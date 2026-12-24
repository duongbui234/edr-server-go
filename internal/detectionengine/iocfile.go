package detectionengine

// Đọc tệp CSV IoC mà SOC nhập (LLD 06.17 mục 3.1, 3.2). Đây là bước kiểm của cả hai
// lượt nhập (dry_run và ghi thật): chỉ đọc bytes trong bộ nhớ, không hỏi kho nào.
// Tệp là dữ liệu từ ngoài, nên mọi trần kiểm trước khi giữ lại thứ gì.

import (
	"bytes"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"io"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
)

const (
	// maxIocRows là số dòng dữ liệu nhiều nhất của một tệp (Q35).
	maxIocRows = 10_000
	// maxIocErrors là số lỗi nhiều nhất trả về; tổng số lỗi vẫn đếm đủ.
	maxIocErrors = 100
	// maxIocDescription là số ký tự nhiều nhất của cột description, bằng CHECK của bảng.
	maxIocDescription = 500
	// maxIocErrorValue là số ký tự giữ lại của ô sai, để thông báo lỗi không chép cả tệp.
	maxIocErrorValue = 64
	// iocDefaultTTL là hạn của dòng không ghi expires_at (Q36).
	iocDefaultTTL = 90 * 24 * time.Hour
)

// vietnam là múi giờ của ngày viết trơn trong expires_at. Việt Nam không đổi giờ theo
// mùa nên một độ lệch cố định là đủ, và không cần dữ liệu múi giờ trong image.
var vietnam = time.FixedZone("ICT", 7*60*60)

// emptyFileHashes là SHA-256, SHA-1 và MD5 của tệp rỗng. Một dòng như vậy khớp mọi tệp
// rỗng trên mọi Máy, nên bị coi là dòng sai (Đ4).
var emptyFileHashes = []string{
	"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
	"da39a3ee5e6b4b0d3255bfef95601890afd80709",
	"d41d8cd98f00b204e9800998ecf8427e",
}

// iocSeverities đổi chữ ở cột severity thành mức OCSF của cảnh báo.
var iocSeverities = map[string]int{"low": 2, "medium": 3, "high": 4, "critical": 5}

// iocRow là một giá trị đã chuẩn hoá, sẵn để ghi vào bảng ioc_entry.
type iocRow struct {
	Value       string    // Hex thường hoặc IP dạng chuẩn; khoá của dòng.
	Kind        string    // sha256, sha1, md5 hoặc ip.
	Severity    int       // Mức OCSF 2 tới 5.
	ExpiresAt   time.Time // Sự kiện vào kho sau giờ này không được đối chiếu nữa.
	Description string    // Hiện trong cảnh báo.
}

// iocFileError là một chỗ sai của tệp.
type iocFileError struct {
	Line   int    // Số dòng trong tệp, tính cả dòng tiêu đề. 0: lỗi của cả tệp.
	Column string // Tên cột, rỗng khi lỗi không thuộc cột nào.
	Code   string // Mã cố định; console đổi ra câu tiếng Việt.
	Value  string // Ô sai, cắt ở maxIocErrorValue ký tự.
}

// iocFile là nội dung của một tệp đọc được hết.
type iocFile struct {
	Rows       []iocRow // Mỗi giá trị một dòng, theo thứ tự xuất hiện đầu tiên.
	Duplicated int      // Số dòng đã gộp vào dòng trước vì trùng giá trị.
	Expired    int      // Số giá trị đã hết hạn lúc nhập: nhận nhưng không có hiệu lực.
	Ignored    []string // Tên cột lạ, để người nhập thấy mình gõ nhầm.
}

// fileErrors gom lỗi của một lượt đọc: giữ maxIocErrors lỗi đầu, đếm mọi lỗi.
type fileErrors struct {
	list  []iocFileError
	total int
}

// add ghi một chỗ sai. Tham số value là ô gốc người dùng gõ.
func (e *fileErrors) add(line int, column, code, value string) {
	e.total++
	if len(e.list) < maxIocErrors {
		e.list = append(e.list, iocFileError{Line: line, Column: column, Code: code, Value: cutRunes(value, maxIocErrorValue)})
	}
}

// cutRunes giữ nhiều nhất n ký tự đầu của s, không cắt giữa một ký tự.
func cutRunes(s string, n int) string {
	for i := range s {
		if n == 0 {
			return s[:i]
		}
		n--
	}
	return s
}

// parseIocFile đọc tệp CSV content.
//
// Tham số:
//   - content: nguyên tệp người dùng tải lên.
//   - now:     giờ của tiến trình lúc nhập, để tính hạn mặc định và đếm dòng đã hết hạn.
//
// Trả nội dung tệp khi không có lỗi nào. Có lỗi thì nội dung rỗng (không nhập dòng nào,
// Q34), kèm maxIocErrors lỗi đầu và tổng số lỗi.
func parseIocFile(content []byte, now time.Time) (iocFile, []iocFileError, int) {
	var errs fileErrors
	fail := func(line int, column, code, value string) (iocFile, []iocFileError, int) {
		errs.add(line, column, code, value)
		return iocFile{}, errs.list, errs.total
	}
	if len(content) > contract.MaxIocFile {
		return fail(0, "", "FILE_TOO_LARGE", "")
	}
	if !utf8.Valid(content) { // Gồm tệp UTF-16 mà Excel lưu dạng "Unicode Text".
		return fail(0, "", "FILE_ENCODING", "")
	}
	content = bytes.TrimPrefix(content, []byte("\ufeff")) // Excel thêm BOM; để lại thì cột đầu thành "\ufeffvalue".

	reader := csv.NewReader(bytes.NewReader(content))
	reader.FieldsPerRecord = -1 // Tự kiểm số ô, để báo đúng dòng thay vì dừng ở lỗi đầu.
	first, _, _ := bytes.Cut(content, []byte("\n"))
	if bytes.Count(first, []byte(";")) > bytes.Count(first, []byte(",")) {
		reader.Comma = ';' // Excel tiếng Việt xuất dấu chấm phẩy.
	}

	header, err := reader.Read()
	if errors.Is(err, io.EOF) {
		return fail(0, "", "FILE_EMPTY", "")
	}
	if err != nil {
		return fail(1, "", "ROW_INVALID", "")
	}
	columns, ignored := map[string]int{}, []string{} // Vị trí của từng cột đã biết.
	for i, name := range header {
		name = strings.TrimSpace(name)
		switch key := strings.ToLower(name); key {
		case "value", "type", "severity", "expires_at", "description":
			if _, dup := columns[key]; dup {
				return fail(1, key, "HEADER_DUPLICATE", name)
			}
			columns[key] = i
		case "": // Dấu tách thừa ở cuối dòng tiêu đề.
		default:
			ignored = append(ignored, cutRunes(name, maxIocErrorValue))
		}
	}
	if _, ok := columns["value"]; !ok {
		return fail(1, "value", "HEADER_NO_VALUE", "")
	}

	out := iocFile{Ignored: ignored}
	seen := map[string]int{} // Giá trị đã gặp và vị trí của nó trong out.Rows.
	rows := 0                // Số dòng dữ liệu, không tính dòng trắng.
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			// Bộ đọc đã đi qua phần hỏng nên lượt sau đọc tiếp; mỗi lỗi ăn ít nhất một dòng.
			line := 0
			if bad, ok := errors.AsType[*csv.ParseError](err); ok {
				line = bad.StartLine
			}
			rows++
			errs.add(line, "", "ROW_INVALID", "")
		} else {
			if !slices.ContainsFunc(record, func(cell string) bool { return strings.TrimSpace(cell) != "" }) {
				continue // Dòng chỉ có dấu tách, Excel để lại khi xoá nội dung ô.
			}
			rows++
			line, _ := reader.FieldPos(0)
			if row, ok := parseIocRow(line, record, header, columns, now, &errs); ok {
				if at, dup := seen[row.Value]; dup {
					out.Duplicated++
					kept := &out.Rows[at]
					kept.Severity = max(kept.Severity, row.Severity)
					if row.ExpiresAt.After(kept.ExpiresAt) {
						kept.ExpiresAt = row.ExpiresAt
					}
				} else {
					seen[row.Value] = len(out.Rows)
					out.Rows = append(out.Rows, row)
				}
			}
		}
		if rows > maxIocRows {
			errs = fileErrors{} // Tệp quá to thì lỗi từng dòng không còn ý nghĩa.
			return fail(0, "", "FILE_TOO_MANY_ROWS", "")
		}
	}
	if errs.total > 0 {
		return iocFile{}, errs.list, errs.total
	}
	if len(out.Rows) == 0 {
		return fail(0, "", "FILE_EMPTY", "") // Muốn bỏ cả danh sách thì xoá nó.
	}
	for _, row := range out.Rows {
		if !row.ExpiresAt.After(now) {
			out.Expired++
		}
	}
	return out, nil, 0
}

// parseIocRow kiểm và chuẩn hoá một dòng dữ liệu.
//
// Tham số:
//   - line:    số dòng trong tệp, cho thông báo lỗi.
//   - record:  các ô của dòng.
//   - header:  các ô tiêu đề, để biết ô nào thừa.
//   - columns: vị trí của cột đã biết.
//   - now:     giờ nhập.
//   - errs:    nơi ghi lỗi. Mỗi dòng ghi nhiều nhất một lỗi, lỗi đầu tiên.
//
// Trả false khi dòng sai.
func parseIocRow(line int, record, header []string, columns map[string]int, now time.Time, errs *fileErrors) (iocRow, bool) {
	cell := func(name string) string { // Ô của cột name; cột vắng hay dòng thiếu ô thì rỗng.
		i, ok := columns[name]
		if !ok || i >= len(record) {
			return ""
		}
		return strings.TrimSpace(record[i])
	}
	bad := func(column, code, value string) (iocRow, bool) {
		errs.add(line, column, code, value)
		return iocRow{}, false
	}
	for i := len(header); i < len(record); i++ {
		if strings.TrimSpace(record[i]) != "" { // Ô ngoài tiêu đề: thường là dấu tách lọt vào mô tả không có nháy.
			return bad("", "ROW_INVALID", record[i])
		}
	}

	raw := cell("value")
	value, kind, code := normalizeIoc(raw)
	if code != "" {
		return bad("value", code, raw)
	}
	row := iocRow{Value: value, Kind: kind, Severity: iocSeverities["high"], ExpiresAt: now.Add(iocDefaultTTL)}
	if kind == "ip" {
		row.Severity = iocSeverities["medium"] // Q36: IP hay bị dùng chung nên mặc định thấp hơn mã băm.
	}

	switch declared := strings.ToLower(cell("type")); declared {
	case "", kind:
	case "sha256", "sha1", "md5", "ip":
		return bad("type", "TYPE_MISMATCH", cell("type"))
	default:
		return bad("type", "TYPE_INVALID", cell("type"))
	}
	if text := cell("severity"); text != "" {
		severity, ok := iocSeverities[strings.ToLower(text)]
		if !ok {
			return bad("severity", "SEVERITY_INVALID", text)
		}
		row.Severity = severity
	}
	if text := cell("expires_at"); text != "" {
		expires, ok := parseIocExpiry(text)
		if !ok {
			return bad("expires_at", "EXPIRES_INVALID", text)
		}
		row.ExpiresAt = expires
	}
	row.Description = cell("description")
	if utf8.RuneCountInString(row.Description) > maxIocDescription {
		return bad("description", "DESCRIPTION_TOO_LONG", row.Description)
	}
	if strings.ContainsRune(row.Description, 0) { // PostgreSQL không lưu được NUL, ghi sẽ lỗi giữa chừng.
		return bad("description", "ROW_INVALID", row.Description)
	}
	return row, true
}

// parseIocExpiry đọc ô expires_at: một ngày (hết ngày đó, giờ Việt Nam) hoặc giờ RFC 3339.
// Trả false khi sai khuôn hoặc năm trước 1970: PostgreSQL không lưu được năm 0.
func parseIocExpiry(text string) (time.Time, bool) {
	if day, err := time.ParseInLocation(time.DateOnly, text, vietnam); err == nil {
		return day.AddDate(0, 0, 1), day.Year() >= 1970
	}
	at, err := time.Parse(time.RFC3339, text)
	return at, err == nil && at.Year() >= 1970
}

// normalizeIoc đổi một ô value thành giá trị chuẩn và loại của nó, đúng dạng cột đối
// chiếu của kho (mục 4). Trả code khác rỗng khi giá trị không dùng được.
func normalizeIoc(raw string) (value, kind, code string) {
	if raw == "" {
		return "", "", "VALUE_REQUIRED"
	}
	lower := strings.ToLower(raw)
	if _, err := hex.DecodeString(lower); err == nil {
		switch len(lower) {
		case 64:
			kind = "sha256"
		case 40:
			kind = "sha1"
		case 32:
			kind = "md5"
		}
		if kind != "" {
			if slices.Contains(emptyFileHashes, lower) {
				return "", "", "HASH_EMPTY_FILE"
			}
			return lower, kind, ""
		}
	}
	addr, err := netip.ParseAddr(raw)
	if err != nil {
		// Tên miền, URL và dải IP là thứ người ta hay có trong tệp: nói rõ là chưa nhận (Q33).
		if strings.ContainsRune(raw, '/') || (strings.ContainsRune(raw, '.') && !strings.ContainsAny(raw, " :[")) {
			return "", "", "VALUE_UNSUPPORTED"
		}
		return "", "", "VALUE_UNKNOWN"
	}
	if addr.Zone() != "" {
		return "", "", "IP_UNMATCHABLE" // Không sự kiện nào ghi zone.
	}
	addr = addr.Unmap() // ::ffff:a.b.c.d và a.b.c.d là một máy; kho lưu dạng IPv4.
	switch {
	case addr.IsPrivate(), addr.IsLoopback(), addr.IsLinkLocalUnicast(), addr.IsMulticast(), addr.IsUnspecified():
		return "", "", "IP_INTERNAL"
	case addr.Is6() && ipv4Compatible.Contains(addr):
		return "", "", "IP_UNMATCHABLE"
	}
	return addr.String(), "ip", ""
}

// ipv4Compatible là khối ::/96 đã bỏ dùng. Kho đổi địa chỉ trong khối này sang dạng khác
// với chữ người dùng gõ, nên IoC ở đây không bao giờ khớp.
var ipv4Compatible = netip.MustParsePrefix("::/96")
