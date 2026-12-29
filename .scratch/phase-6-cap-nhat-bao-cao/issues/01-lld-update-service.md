# 01: LLD Update Service và dạng gói

**What to build:** Bản thiết kế chi tiết của Update Service: dạng gói, chữ ký số, cách nhập, kho gói, việc xoá, và cách báo cho Agent Management cùng Detection engine. LLD được duyệt trước khi viết mã của ticket 02–07. Phần bộ nhận diện để ticket 15. Xem [spec Phase 6](../spec.md), nhu cầu 1–14, mục Gói và chữ ký số, Ranh giới.

**Blocked by:** Không có, làm được ngay.

**Status:** resolved

- [x] Có định dạng gói tới từng byte, thuật toán ký, thứ tự kiểm, và luật của mọi trường đọc từ tệp lạ.
- [x] Có bảng trạng thái của lượt tải lên và của gói. Mỗi chỗ tiến trình có thể chết thì nêu thư mục và dòng database đang ở đâu, ai làm nốt.
- [x] Có hợp đồng gRPC, lược đồ PostgreSQL, tuyến API kèm lỗi trả về, trang Gói cập nhật, quyền và kiểm toán.
- [x] Chốt điểm (a), (b), (e) ở mục Further Notes của spec.
- [x] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [x] LLD đã duyệt. Ticket 02–07 sửa lại nếu LLD đổi yêu cầu.

**Kết quả (30/12/2026):** [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md), tự duyệt mười hai điểm Đ1–Đ12 sau năm vòng review độc lập, cùng [ADR 0021](../../../docs/adr/0021-dinh-dang-goi-va-thuat-toan-ky.md). Sửa theo LLD: ticket 03, 05, 06, 07, 21, 22. Mã thật chưa có, nên việc dừng giữa chừng và khôi phục mới thử trên mô hình; ticket 05–07 kiểm lại trên PostgreSQL và volume thật.
