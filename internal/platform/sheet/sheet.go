// Package sheet giữ luật chung cho tệp CSV mà người dùng mở bằng bảng tính: tệp
// xuất nhật ký kiểm toán của API Gateway và tệp xuất sự kiện của Event Search.
package sheet

import "strings"

// Safe chèn ' để bảng tính không chạy chữ trong ô như công thức. Một
// số ô chứa chữ người dùng gõ, hay tên lấy từ máy trạm, nên người mở tệp không
// được bị chúng điều khiển. Hai chỗ phải chặn:
//
//   - đầu ô: ô bắt đầu bằng =, +, -, @, tab hoặc xuống dòng;
//   - giữa ô, ngay sau ";", tab hay xuống dòng: Excel ở máy dùng ";" làm dấu
//     tách (gồm Windows tiếng Việt) cắt dòng tại đó, và dấu ngoặc kép giữa ô
//     không giữ được ô. Dấu ngoặc kép hay dấu cách chen giữa vẫn phải chặn.
//
// cell là chữ của một ô trước khi csv.Writer bọc ngoặc kép. Trả ô đã chèn ',
// hoặc nguyên cell khi không có gì phải chặn.
func Safe(cell string) string {
	var out strings.Builder // Chỉ cấp phát khi phải chèn giữa ô.
	copied := 0             // Số byte đầu của cell đã chép vào out.
	for i := range len(cell) {
		if strings.IndexByte(";\t\r\n", cell[i]) < 0 {
			continue
		}
		rest := strings.TrimLeft(cell[i+1:], `" `)
		if rest != "" && strings.IndexByte("=+-@", rest[0]) >= 0 {
			// ' đứng ngay sau chỗ cắt, nên mảnh bị tách ra luôn bắt đầu bằng nó.
			out.WriteString(cell[copied : i+1])
			out.WriteByte('\'')
			copied = i + 1
		}
	}
	if copied > 0 {
		out.WriteString(cell[copied:])
		cell = out.String()
	}
	if cell != "" && strings.IndexByte("=+-@\t\r\n", cell[0]) >= 0 {
		return "'" + cell
	}
	return cell
}
