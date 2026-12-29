# Khoá ký gói cập nhật nằm ngoài server

Status: accepted (người dùng, 29/12/2026, vòng hỏi Phase 6, Q3)

EDR Server nhận ba loại gói cập nhật: gói Agent, bộ nhận diện mã độc và gói luật. Ai đẩy được một gói giả xuống Agent thì chạy được mã với quyền cao nhất trên mọi Máy, nên việc tin một gói không được dựa vào server.

Mỗi loại gói có một cặp khoá ký riêng. Phần bí mật do bên phát hành giữ, không bao giờ nằm trên server. Server chỉ đọc phần công khai từ tệp do người vận hành đặt trên máy chủ, nhận nhiều khoá cùng lúc cho mỗi loại, và không có đường nào trên Console để thêm hay đổi khoá. Agent có sẵn khoá công khai của mình và tự kiểm lại chữ ký số trước khi cài, không tin kết quả kiểm của server.

## Considered Options

- **Server tự ký gói sau khi Administrator tải lên.** Tiện nhất, không cần công cụ riêng. Bỏ, vì chiếm được server là ký được gói giả.
- **Một khoá cho cả ba loại gói.** Ít việc hơn. Bỏ, vì khoá ký gói luật được dùng thường xuyên và ở nhiều tay hơn; lộ nó thì lộ luôn quyền thay phần mềm trên mọi Máy.
- **Quản lý khoá công khai trên Console.** Đổi khoá không cần vào máy chủ. Bỏ, vì chiếm được một tài khoản Administrator là thêm được khoá của kẻ tấn công.

## Consequences

- Chiếm được tài khoản Administrator hay cả server vẫn đẩy được một gói cũ đã ký hợp lệ, nhưng không đẩy được gói giả.
- Đổi khoá của gói Agent phải đi trước một bản: phát hành bản Agent có cả khoá cũ và mới, chờ mọi Máy lên bản đó rồi mới ký bằng khoá mới.
- Khoá lộ thì gỡ khoá công khai khỏi tệp trên máy chủ rồi khởi động lại. Gói đã ký bằng khoá đó không nhập được nữa.
- Lab cần một công cụ dòng lệnh để sinh khoá, đóng gói và ký. Khoá của lab không dùng cho nơi khác.
