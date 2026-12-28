# 01: LLD Integration Service và gửi SIEM

**What to build:** Bản thiết kế chi tiết của container Integration Service: phần kết nối ra ngoài dùng chung cho cả ba đợt, và việc gửi cảnh báo sang SIEM. LLD được duyệt trước khi viết mã Đợt 1. Xem [spec Phase 5](../spec.md), nhu cầu 1–22, mục Ranh giới, Kết nối ra ngoài và SIEM.

**Blocked by:** Không có, làm được ngay.

**Status:** resolved

- [x] Có database, role, danh tính mTLS, tài khoản bus, hợp đồng gRPC, lược đồ PostgreSQL, tuyến API kèm lỗi trả về, và trang Tích hợp.
- [x] Có bảng trạng thái của kết nối SIEM: ai chuyển, trong giao dịch nào. Với mỗi chỗ tiến trình có thể chết, nêu offset, phần 5 phút gửi lại và lần gửi lại bằng tay đang ở đâu.
- [x] Có cách kiểm địa chỉ IP ngay lúc nối, danh sách dải bị chặn, và cách Integration Service biết đâu là mạng container của EDR.
- [x] Nêu bộ nhận SIEM, máy chủ email và TAXII giả lập của lab đứng ở mạng nào. Chúng cũng là container, nên dễ vướng chính quy tắc chặn mạng container; không được nới quy tắc để lab chạy.
- [x] Có cách mã hoá bí mật dùng chung với bí mật mã gỡ, cách tạo tệp khoá, và Console báo gì khi mất khoá.
- [x] Nêu Administrator đổi địa chỉ đích mà giữ bí mật đã lưu thì bí mật đó có bị gửi tới máy chủ mới không. Câu trả lời dùng chung cho SMTP và TAXII.
- [x] Chốt điểm (a), (b), (h) ở mục Further Notes của spec, và phần SIEM của điểm (g). Chốt chỗ chạy ca 10.000 bản tin.
- [x] Chốt tên ba quyền mới đang là đề xuất ở [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 1.2.
- [x] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [x] LLD đã duyệt. Ticket 02–10 sửa lại nếu LLD đổi yêu cầu.

**Kết quả (28/12/2026):** [06.22](../../../docs/06-thiet-ke-chi-tiet/22-integration-service.md), tự duyệt mười hai điểm Đ1–Đ12 sau ba vòng review độc lập. Sửa theo LLD: ticket 04, 05, 07, 08, 09. Filebeat chưa chạy thử, kiểm ở ticket 04.
