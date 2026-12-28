# 11: LLD email

**What to build:** Bản thiết kế chi tiết của quy tắc email và việc gửi email. Phần quy tắc thêm vào [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md), phần gửi thêm vào LLD của ticket 01. LLD được duyệt trước khi viết mã Đợt 2. Xem [spec Phase 5](../spec.md), nhu cầu 23–37, mục Email.

**Blocked by:** [01 · LLD Integration Service và gửi SIEM](01-lld-integration-service-va-siem.md)

**Status:** resolved

- [x] Có lược đồ quy tắc, hàng chờ và lịch sử gửi, hợp đồng gRPC giữa Alert Management và Integration Service, tuyến API, trang Console.
- [x] Có bảng trạng thái của một email, từ lúc cảnh báo khớp quy tắc tới lúc gửi hoặc bỏ. Mỗi chỗ một trong hai tiến trình có thể chết thì nêu email ở trạng thái nào và có thể trùng hay không.
- [x] Nêu rõ cửa sổ gom 5 phút bắt đầu từ lúc nào, và mức 10 email trong 10 phút tính cho từng quy tắc hay cho cả hệ thống.
- [x] Nêu email gom có tối đa bao nhiêu cảnh báo và phần còn lại hiện thế nào.
- [x] Nêu nhóm bị xoá khi đang có quy tắc dùng nó thì quy tắc ra sao.
- [x] Chốt điểm (c), (d) ở mục Further Notes của spec, và phần email của điểm (g).
- [x] Phần xét quy tắc ở [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) theo đúng điều đã chốt ở việc mở 7 của bản đó: xét ở mọi bản tin, không chỉ khi cảnh báo vừa được tạo.
- [x] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [x] LLD đã duyệt. Ticket 12–18 sửa lại nếu LLD đổi yêu cầu.

**Kết quả (28/12/2026):** [06.19 mục 16–29](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) và [06.22 mục 19–32](../../../docs/06-thiet-ke-chi-tiet/22-integration-service.md), tự duyệt Đ13–Đ37 sau bốn lượt review độc lập. Sửa theo LLD: ticket 12–18, 04.3 v1.27, 06.23 mục 1.2, GLOSSARY. Chưa chạy thử: máy chủ SMTP thật và Mailpit, mã Go.
