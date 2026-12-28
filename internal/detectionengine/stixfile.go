package detectionengine

// Đọc tệp STIX 2.1 mà SOC nhập (LLD 06.17 mục 19). Như parseIocFile của CSV, đây là bước
// kiểm của cả hai lượt nhập: chỉ đọc bytes trong bộ nhớ, không hỏi kho nào. Khác CSV ở hai
// điểm: IoC không dùng được bị bỏ qua và đếm thay vì làm hỏng cả tệp, và trần lớn hơn (Đ49).
// Quy tắc của từng đối tượng nằm ở internal/iocread, dùng chung với nguồn TAXII (Đ39).

import (
	"bytes"
	"encoding/json"
	"time"
	"unicode/utf8"

	contract "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	"github.com/duongbui234/edr-server-go/internal/iocread"
)

const (
	// maxStixObjects là số phần tử nhiều nhất của mảng objects, kể cả đối tượng không phải
	// chỉ dấu (Đ49). Số giá trị nhận được dùng chung trần maxIocRows với CSV.
	maxStixObjects = 20_000
	// maxStixDepth là số tầng {} và [] lồng nhau nhiều nhất của tệp. STIX thật rất nông; trần
	// chặn tệp dựng để ăn bộ nhớ của bộ giải mã.
	maxStixDepth = 32
)

// stixFile là nội dung của một tệp STIX đọc được. Phần nhúng iocFile là thứ đi tiếp vào sổ,
// giống hệt CSV; Ignored của nó luôn rỗng vì STIX không có cột.
type stixFile struct {
	iocFile

	Indicators int             // Số chỉ dấu đã xét, đã gom các phiên bản cùng id.
	Others     int             // Số đối tượng loại khác: không phải IoC, không tính là bỏ.
	Skipped    []iocread.Count // Số bỏ qua theo từng lý do.
	Examples   []iocread.Skip  // Vài chỗ bỏ đầu tiên, để người nhập tìm lại trong tệp.
}

// parseStixFile đọc tệp STIX content.
//
// Tham số:
//   - content: nguyên tệp người dùng tải lên.
//   - now:     giờ của tiến trình lúc nhập, để tính hạn mặc định và đếm giá trị đã hết hạn.
//
// Trả nội dung tệp và danh sách lỗi rỗng. Tệp không dùng được thì nội dung rỗng, lỗi đầu là
// lỗi của cả tệp (Line = 0): FILE_TOO_LARGE, STIX_NOT_JSON, STIX_NOT_BUNDLE, STIX_VERSION,
// STIX_TOO_DEEP, STIX_TOO_MANY_OBJECTS, STIX_TOO_MANY_VALUES hoặc STIX_NO_VALUES. Riêng
// STIX_NO_VALUES có thêm tối đa 99 chỗ bị bỏ, để người nhập biết vì sao.
func parseStixFile(content []byte, now time.Time) (stixFile, []iocFileError) {
	fail := func(code string) (stixFile, []iocFileError) { // Từ chối cả tệp.
		return stixFile{}, []iocFileError{{Code: code}}
	}
	if len(content) > contract.MaxStixFile {
		return fail("FILE_TOO_LARGE")
	}
	if !utf8.Valid(content) { // encoding/json lặng lẽ thay byte hỏng, nên kiểm trước.
		return fail("STIX_NOT_JSON")
	}
	content = bytes.TrimPrefix(content, []byte("\ufeff")) // Công cụ trên Windows thêm BOM; JSON không nhận.
	if !jsonDepthWithin(content, maxStixDepth) {          // Trước mọi lần giải mã.
		return fail("STIX_TOO_DEEP")
	}
	if !json.Valid(content) { // Kiểm cả tệp một lần, để lỗi cú pháp không bị báo là sai khuôn.
		return fail("STIX_NOT_JSON")
	}
	objects, code := bundleObjects(content)
	if code != "" {
		return fail(code)
	}

	var out stixFile
	seen := map[string]int{} // Giá trị đã gặp và vị trí của nó trong out.Rows.
	var newest []time.Time   // modified của chỉ dấu đang cho mô tả của từng dòng.
	tooMany := false         // Đã quá trần giá trị: thôi đọc.
	report := iocread.Read(objects, func(indicator iocread.Indicator) bool {
		expires := indicator.ValidUntil
		if expires.IsZero() { // 06.17 mục 18.4: modified cộng 90 ngày; modified ở tương lai thì lấy giờ nhập.
			from := indicator.Modified
			if from.After(now) {
				from = now
			}
			expires = from.Add(iocDefaultTTL)
		}
		for _, v := range indicator.Values {
			at, dup := seen[v.Value]
			if !dup {
				if len(out.Rows) == maxIocRows {
					tooMany = true
					return false
				}
				seen[v.Value] = len(out.Rows)
				newest = append(newest, indicator.Modified)
				out.Rows = append(out.Rows, iocRow{
					Value: v.Value, Kind: v.Kind, // Đã chuẩn hoá; khoá của dòng.
					Severity:    iocread.DefaultSeverity(v.Kind), // STIX không nói mức độ.
					ExpiresAt:   expires,
					Description: indicator.Description,
				})
				continue
			}
			out.Duplicated++
			kept := &out.Rows[at]
			if expires.After(kept.ExpiresAt) { // Hạn muộn nhất thắng.
				kept.ExpiresAt = expires
			}
			if indicator.Modified.After(newest[at]) { // Mô tả đi theo bản sửa mới nhất.
				newest[at] = indicator.Modified
				kept.Description = indicator.Description
			}
		}
		return true
	})
	if tooMany {
		return fail("STIX_TOO_MANY_VALUES")
	}
	if len(out.Rows) == 0 {
		// Nhập danh sách rỗng là xoá nó mà không nói. Sau lỗi của cả tệp kèm các chỗ bị bỏ đầu
		// tiên (Line là thứ tự đối tượng): không có chúng thì người nhập không biết vì sao, ví dụ
		// tệp chỉ có tên miền hay mẫu có thêm điều kiện.
		_, problems := fail("STIX_NO_VALUES")
		for _, x := range report.Examples[:min(len(report.Examples), maxIocErrors-1)] {
			problems = append(problems, iocFileError{Line: x.Position, Code: x.Code, Value: x.Pattern})
		}
		return stixFile{}, problems
	}
	for _, row := range out.Rows {
		if !row.ExpiresAt.After(now) {
			out.Expired++
		}
	}
	out.Indicators, out.Others = report.Indicators, report.Others
	out.Skipped, out.Examples = report.Skipped, report.Examples
	return out, nil
}

// jsonDepthWithin cho biết content lồng {} và [] không quá limit tầng. Đếm thẳng trên byte,
// bỏ qua chữ trong chuỗi, nên không cấp bộ nhớ theo độ sâu. content chưa chắc đúng cú pháp.
func jsonDepthWithin(content []byte, limit int) bool {
	depth, inString := 0, false
	for i := 0; i < len(content); i++ {
		switch c := content[i]; {
		case inString:
			switch c {
			case '\\':
				i++ // Ký tự sau dấu thoát không đóng được chuỗi.
			case '"':
				inString = false
			}
		case c == '"':
			inString = true
		case c == '{' || c == '[':
			if depth++; depth > limit {
				return false
			}
		case c == '}' || c == ']':
			depth--
		}
	}
	return true
}

// bundleObjects trả các phần tử của mảng objects trong một bundle. content đã là JSON đúng
// cú pháp. Đọc từng token để dừng ngay khi quá trần đối tượng, thay vì dựng cả mảng rồi đếm.
//
// Trả mã lỗi khác rỗng khi không phải {"type":"bundle","objects":[…]} (STIX_NOT_BUNDLE, gồm
// cả khoá objects lặp lại), khi bundle khai spec_version khác 2.1 tức STIX 2.0
// (STIX_VERSION), hay quá maxStixObjects đối tượng (STIX_TOO_MANY_OBJECTS).
func bundleObjects(content []byte) (objects []json.RawMessage, code string) {
	const notBundle, notJSON = "STIX_NOT_BUNDLE", "STIX_NOT_JSON"
	dec := json.NewDecoder(bytes.NewReader(content))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, notBundle
	}
	var kind, version json.RawMessage // Trường type và spec_version của bundle; nil khi vắng.
	listed := false                   // Đã gặp khoá objects.
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return nil, notJSON
		}
		switch key {
		case "objects":
			if listed {
				return nil, notBundle // Hai mảng thì không biết người gửi định nhập mảng nào.
			}
			listed = true
			if t, err := dec.Token(); err != nil || t != json.Delim('[') {
				return nil, notBundle
			}
			for dec.More() {
				if len(objects) == maxStixObjects {
					return nil, "STIX_TOO_MANY_OBJECTS"
				}
				var object json.RawMessage
				if err := dec.Decode(&object); err != nil {
					return nil, notJSON
				}
				objects = append(objects, object)
			}
			if _, err := dec.Token(); err != nil { // Dấu ] đóng mảng.
				return nil, notJSON
			}
		case "type":
			err = dec.Decode(&kind)
		case "spec_version":
			err = dec.Decode(&version)
		default:
			var unused json.RawMessage // id và trường lạ: đọc qua.
			err = dec.Decode(&unused)
		}
		if err != nil {
			return nil, notJSON
		}
	}
	var name string
	if !listed || json.Unmarshal(kind, &name) != nil || name != "bundle" {
		return nil, notBundle
	}
	if version != nil && string(version) != `"2.1"` { // Bundle 2.1 không có trường này; 2.0 ghi "2.0".
		return nil, "STIX_VERSION"
	}
	return objects, ""
}
