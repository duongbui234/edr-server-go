package taxii

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// maxDepth là số tầng JSON lồng nhau tối đa của một đối tượng (06.22 mục 37.4).
const maxDepth = 32

// errTooManyItems là lỗi của trang có nhiều phần tử hơn trần. Một trang 10 MiB toàn "{}" là hàng
// triệu phần tử, mỗi cái tốn bộ nhớ gấp nhiều lần số byte của nó.
var errTooManyItems = errors.New("một trang có quá nhiều phần tử")

// maxID là độ dài dài nhất của id STIX được giữ, bằng CHECK của cột ioc_source_object.object_id.
const maxID = 100

// envelope là một trang "objects" đã đọc của server TAXII.
type envelope struct {
	more    bool     // Server còn trang sau.
	next    string   // Giá trị server muốn nhận lại để trả trang sau; rỗng khi nó không dùng.
	objects [][]byte // JSON nguyên văn của từng đối tượng đủ nông, theo thứ tự trong trang.
	bad     int      // Số phần tử không phải đối tượng, hoặc lồng quá sâu.
	deepIDs []string // id đọc được của các đối tượng bị bỏ vì lồng quá sâu.
}

// parseEnvelope đọc thân một trang theo từng token, nên một đối tượng lồng quá sâu chỉ làm
// hỏng chính nó: giải mã cả trang một lượt thì encoding/json từ chối luôn trang khi có đối
// tượng lồng quá 10.000 tầng (06.22 mục 37.4).
//
// Tham số:
//   - body:  thân phản hồi đã giải nén, đã qua trần kích thước.
//   - depth: số tầng tối đa của một đối tượng.
//   - items: số phần tử tối đa của "objects".
//
// objects trỏ thẳng vào body: người giữ một đối tượng lâu hơn trang phải chép nó ra.
//
// Trả lỗi khi body không phải đúng một envelope TAXII 2.1: không phải đối tượng JSON,
// "more", "next" hay "objects" sai kiểu, JSON cụt hay còn chữ phía sau; errTooManyItems khi quá
// items phần tử.
func parseEnvelope(body []byte, depth, items int) (envelope, error) {
	var page envelope
	decoder := json.NewDecoder(bytes.NewReader(body))
	if err := expect(decoder, '{'); err != nil {
		return envelope{}, err
	}
	for decoder.More() {
		token, err := decoder.Token() // Tên trường; Token tự bỏ dấu ':' theo sau.
		if err != nil {
			return envelope{}, fmt.Errorf("đọc tên trường: %w", err)
		}
		key, ok := token.(string)
		if !ok {
			return envelope{}, errors.New("tên trường không phải chuỗi")
		}
		switch key {
		case "more":
			err = decoder.Decode(&page.more)
		case "next":
			err = decoder.Decode(&page.next)
		case "objects":
			err = readObjects(decoder, body, depth, items, &page)
		default:
			_, err = skipValue(decoder) // Trường lạ: bỏ qua, kể cả khi lồng rất sâu.
		}
		if err != nil {
			return envelope{}, fmt.Errorf("đọc trường %.20q: %w", key, err)
		}
	}
	if err := expect(decoder, '}'); err != nil {
		return envelope{}, err
	}
	// Sau envelope chỉ được còn khoảng trắng: chữ thừa nghĩa là đây không phải phản hồi TAXII.
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return envelope{}, errors.New("còn dữ liệu sau envelope")
	}
	return page, nil
}

// readObjects đọc mảng "objects" và chia phần tử vào page.objects hay page.bad.
//
// Tham số: decoder đang đứng ngay trước mảng; body là toàn trang, để cắt JSON nguyên văn;
// depth là số tầng tối đa; items là số phần tử tối đa; page nhận kết quả.
//
// Trả lỗi khi "objects" không phải mảng hoặc JSON hỏng; errTooManyItems khi quá items phần tử.
func readObjects(decoder *json.Decoder, body []byte, depth, items int, page *envelope) error {
	if err := expect(decoder, '['); err != nil {
		return err
	}
	for decoder.More() {
		if len(page.objects)+page.bad == items {
			return errTooManyItems
		}
		start := decoder.InputOffset() // Có thể còn đứng trước dấu phẩy và khoảng trắng.
		levels, err := skipValue(decoder)
		if err != nil {
			return err
		}
		raw := bytes.TrimLeft(body[start:decoder.InputOffset()], ", \t\r\n")
		// Chỉ đếm, không giữ: một trang đầy số hay chuỗi không được tốn thêm bộ nhớ.
		if levels > depth || len(raw) == 0 || raw[0] != '{' {
			page.bad++
			if id := topLevelID(raw); levels > depth && id != "" {
				page.deepIDs = append(page.deepIDs, id)
			}
			continue
		}
		page.objects = append(page.objects, raw)
	}
	return expect(decoder, ']')
}

// topLevelID đọc trường "id" ở tầng ngoài cùng của một đối tượng bằng Token, nên không dựng giá trị lồng sâu nào.
// Trả rỗng khi raw không phải đối tượng, không có id kiểu chuỗi, hay id dài quá maxID.
func topLevelID(raw []byte) string {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if expect(decoder, '{') != nil {
		return ""
	}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return ""
		}
		if key != "id" {
			if _, err := skipValue(decoder); err != nil {
				return ""
			}
			continue
		}
		value, err := decoder.Token()
		if id, ok := value.(string); err == nil && ok && len(id) <= maxID {
			return id
		}
		return ""
	}
	return ""
}

// expect đọc một token và đòi nó là dấu mở hay đóng want. Trả lỗi khi khác.
func expect(decoder *json.Decoder, want json.Delim) error {
	token, err := decoder.Token()
	if err != nil {
		return fmt.Errorf("chờ %q: %w", want, err)
	}
	if token != want {
		return fmt.Errorf("chờ %q", want)
	}
	return nil
}

// skipValue đọc trọn một giá trị JSON bằng Token, không đệ quy và không dựng giá trị nào.
//
// Trả số tầng lồng của giá trị (0 với chuỗi, số, bool, null) hoặc lỗi cú pháp.
func skipValue(decoder *json.Decoder) (int, error) {
	level, deepest := 0, 0
	for {
		token, err := decoder.Token()
		if err != nil {
			return 0, fmt.Errorf("đọc giá trị: %w", err)
		}
		switch token {
		case json.Delim('{'), json.Delim('['):
			level++
			deepest = max(deepest, level)
		case json.Delim('}'), json.Delim(']'):
			level--
		}
		if level == 0 {
			return deepest, nil
		}
	}
}
