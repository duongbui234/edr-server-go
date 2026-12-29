# Bản cập nhật cho Agent đi qua đường policy, không có tin riêng

Status: accepted (người dùng, 29/12/2026, vòng hỏi Phase 6, Q16)

04.3 mục 9.5 từng dành một tin `PackageNotice` để báo Agent có phiên bản mới, và mục 9.6 để Agent tự hỏi bản chữ ký theo lịch. Phase 4 đã dựng một đường khác cho policy: server tính bản đích, đẩy khi có thay đổi, gửi bù khi Agent nối lại, và so chuỗi băm Agent báo về để biết Máy nào đã áp dụng.

Phase 6 dùng lại đường đó. Phiên bản Agent đích và bộ nhận diện đang phát hành là hai mục mới của `PolicyUpdate`. Mục chỉ nêu phiên bản cần có; tệp thì Agent vẫn tải qua `GET /pkg/…`. Agent khai trong `Hello` các mục nó hỗ trợ, nên Agent bản cũ không nhận nội dung lạ. Không có `PackageNotice` và Agent không tự hỏi theo lịch.

## Considered Options

- **`PackageNotice` như 04.3 cũ.** Tách bạch cập nhật với cấu hình. Phải làm lại phần gửi bù, chống mất tin và theo dõi trạng thái mà policy đã có.
- **Agent tự hỏi theo lịch.** Server đơn giản hơn. Tạm dừng hay quay lại bản trước chỉ có hiệu lực ở lần hỏi sau, trong khi đó là lúc cần nhanh nhất.

## Consequences

- Bộ nhận diện không thuộc policy của nhóm nào: server tự tính mục này theo bản đang phát hành và nhóm thử, như đã làm với ngoại lệ tệp của từng Máy.
- Áp dụng một mục cập nhật có thể mất hàng giờ, khác với các mục cấu hình vốn áp trong vài giây. Vì vậy hai mục này không tính vào trạng thái policy chung của Máy.
