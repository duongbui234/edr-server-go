# Gói cập nhật dùng định dạng riêng, ký bằng ECDSA P-256

Status: accepted (tự duyệt, 30/12/2026, cùng LLD 06.20)

Gói cập nhật do người dùng tải lên server, rồi server đưa xuống mọi Agent. Định dạng gói và thuật toán ký là hợp đồng với Agent đã cài: đổi chúng thì phải ra một bản Agent hiểu cả hai cách, chờ mọi Máy lên bản đó rồi mới bỏ cách cũ.

Một gói là phần đầu có chữ ký số, theo sau là nội dung các tệp nối liền nhau. Phần đầu chứa manifest: loại gói, phiên bản, và tên, cỡ, SHA-256 của từng tệp. Chữ ký số nằm trên đúng các byte của manifest, dùng ECDSA đường cong P-256 với SHA-256. Một gói mang được tối đa bốn chữ ký số và chỉ cần một chữ ký số đúng. Chi tiết từng byte ở [06.20 mục 4](../06-thiet-ke-chi-tiet/20-update-service.md#4-định-dạng-gói).

## Considered Options

- **Zip hoặc tar kèm một tệp chữ ký số.** Mở được bằng công cụ có sẵn. Bỏ, vì phải đọc danh sách tệp, đường dẫn và phần nén của một tệp lạ trước khi biết ai ký; tên trùng, đường dẫn thoát ra ngoài và bom nén đều nằm ở bước đó.
- **Ký trên cả tệp gói.** Đơn giản nhất. Bỏ, vì Agent chỉ tải vài tệp đã đổi của bộ nhận diện nên không bao giờ có cả gói để kiểm.
- **Ed25519.** Nhanh, khó dùng sai hơn. Bỏ, vì thư viện mã hoá có sẵn của Windows và phần lớn thiết bị giữ khoá hỗ trợ P-256 từ lâu, còn Ed25519 thì thường phải kèm thêm thư viện vào Agent.
- **Authenticode của Windows.** Windows tự kiểm được bộ cài. Không thay được chữ ký số của gói, vì bộ nhận diện và gói luật không phải tệp chạy. Bộ cài thật vẫn nên có thêm Authenticode.

## Consequences

- Trước khi chữ ký số đúng, server và Agent chỉ đọc vài số độ dài của tệp lạ.
- Không mở được gói bằng công cụ có sẵn; dùng `edr-package inspect`.
- Đổi khoá không cần đóng gói lại: ký thêm bằng khoá mới, Agent giữ khoá nào cũng kiểm được.
- Phải giữ bí mật cả khoá lẫn máy ký: ECDSA để lộ khoá nếu số ngẫu nhiên lúc ký bị lặp. Công cụ ký dùng thư viện chuẩn của Go, đã phòng việc này.
