# Bộ mẫu CEF dùng chung

Mỗi mẫu gồm một bản tin của topic `alert` (`<tên>.json`) và dòng CEF phải ra
(`<tên>.cef`, kết thúc bằng một ký tự xuống dòng). Hàm dựng CEF viết bằng Go ở
`internal/alertmanagement` (xuất tệp, 06.19 mục 7) kiểm theo bộ này. Phần gửi SIEM
của Phase 5 cũng viết bằng Go và dùng lại hàm đó (ADR 0017), nên cũng theo bộ này.

Cách đọc một mẫu:

- Dòng CEF là của cảnh báo vừa tạo từ đúng bản tin đó: trạng thái `new`, `cnt` bằng
  `count` của bản tin.
- `dhost` là tên Máy của bản cài thấy gần nhất. Rỗng thì bỏ cả khoá.
- `src`, `suser`, `fname`, `filePath`, `fileHash` lấy lần lượt từ đối tượng
  `src_endpoint.ip`, `user.name`, `file.name`, `file.path`, `file.hash.sha256`.
  Có nhiều đối tượng cùng tên thì lấy giá trị nhỏ nhất khi so từng byte, để kết
  quả không phụ thuộc thứ tự đến.
- `act` là `disposition_id` của sự kiện mẫu muộn nhất có giá trị này.

Mẫu `ky-tu-dac-biet` có tên luật nhiều dòng. Bản tin trên topic không bao giờ
như vậy (`alertcontract` gộp tên về một dòng trước khi gửi); mẫu giữ ký tự xuống
dòng để hàm dựng CEF tự lo, không dựa vào bên gửi.
