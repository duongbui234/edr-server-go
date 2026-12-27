# Bộ mẫu CEF dùng chung

Mỗi mẫu gồm ba tệp:

| Tệp | Nội dung | Ai kiểm |
| --- | --- | --- |
| `<tên>.json` | Một bản tin của topic `alert` | — |
| `<tên>.cef` | Dòng trong tệp xuất ở trang Cảnh báo | test của `internal/alertmanagement` |
| `<tên>.siem.cef` | Dòng gửi SIEM | test của `internal/contract/alertcontract` |

Mỗi tệp `.cef` chứa đúng một dòng, kết thúc bằng một ký tự xuống dòng. Cả hai
dòng do một hàm dựng, `alertcontract.BuildCEF` (06.19 mục 7, 06.22 mục 7,
ADR 0017).

Cách đọc một mẫu:

- Dòng tệp xuất là của cảnh báo vừa tạo từ đúng bản tin đó: trạng thái `new`,
  `cnt` và số Máy bằng của bản tin.
- Dòng gửi SIEM có `externalId` là `metadata.uid` (ID bản tin) và không có `cs2`
  (trạng thái).
- `dhost` là tên Máy của bản cài thấy muộn nhất có tên (tệp xuất: của bản cài thấy
  muộn nhất). Rỗng thì bỏ cả khoá.
- `cn1` là số bản cài khác nhau. `cs4` là tối đa 10 tên khác nhau, mới thấy trước,
  ngăn bằng dấu phẩy; dấu phẩy trong tên thành dấu cách. Không có tên nào thì bỏ
  cả `cs4` và nhãn.
- `cs5` là `edr.ioc.value`, chỉ khi `edr.source` là `ioc`.
- `src`, `suser`, `fname`, `filePath`, `fileHash` lấy lần lượt từ đối tượng
  `src_endpoint.ip`, `user.name`, `file.name`, `file.path`, `file.hash.sha256`.
  Có nhiều đối tượng cùng tên thì lấy giá trị nhỏ nhất khi so từng byte, để kết
  quả không phụ thuộc thứ tự đến.
- `act` là `disposition_id` của sự kiện mẫu muộn nhất có giá trị này.

Mẫu `ky-tu-dac-biet` có tên luật nhiều dòng. Bản tin trên topic không bao giờ
như vậy (`alertcontract` gộp tên về một dòng trước khi gửi); mẫu giữ ký tự xuống
dòng để hàm dựng CEF tự lo, không dựa vào bên gửi.

Mẫu `muoi-lam-may` xếp bản cài cũ trước, nên bản dựng lấy 10 dòng đầu thay vì 10
dòng mới nhất sẽ sai. Mẫu `khop-ioc` có một tên Máy chứa dấu phẩy.

Trần 8.000 byte và thứ tự bỏ trường (06.22 mục 7.3) không có mẫu ở đây vì dòng
quá dài để đọc; `cef_test.go` kiểm chúng.
