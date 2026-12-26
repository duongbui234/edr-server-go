# 34: LLD huỷ đăng ký và mã gỡ

**What to build:** Bản thiết kế chi tiết của luồng 9.7, theo [ADR 0015](../../../docs/adr/0015-huy-dang-ky-co-hieu-luc-ngay-o-server.md) và [ADR 0016](../../../docs/adr/0016-ma-go-tu-mang-gio-het-han.md), để người dùng duyệt trước khi viết mã Đợt 4. Xem [spec Phase 4](../spec.md), nhu cầu 72–88, mục Vòng đời và mã gỡ.

**Blocked by:** [01 · LLD đường gửi xuống và lệnh](01-lld-duong-gui-xuong-va-lenh.md)

**Status:** resolved

- [x] Có bảng chuyển vòng đời của Agent, gồm huỷ đăng ký, thu hồi khẩn cấp, thay thế, đã gỡ, và cài lại sau từng trường hợp.
- [x] Có định dạng mã gỡ, thuật toán bảo vệ, cách Agent kiểm khi không có mạng và ví dụ kiểm được bằng tay. Dùng thư viện mật mã chuẩn, so khớp trong thời gian không đổi.
- [x] Chốt điểm (d) ở mục Further Notes của spec: độ dài mã đủ an toàn mà người ta gõ tay được, và giới hạn số lần thử ở Agent.
- [x] Nêu đường đi của tin gỡ khi chứng chỉ của Agent đã bị thu hồi.
- [x] Nêu cách tránh cảnh báo mức Cao sai khi khôi phục database làm mất hồ sơ cấp mã.
- [x] Chốt tên các quyền về huỷ đăng ký và mã gỡ đang là đề xuất ở [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 1.2.
- [x] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [x] Người dùng đã duyệt. Ticket 35–40 sửa lại nếu LLD đổi yêu cầu.

## Kết quả

[LLD 9.7](../../../docs/06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md), duyệt cả mười hai điểm (người dùng, 26/12/2026). Ba lượt review độc lập; phần đã chạy ở mục 17 của LLD.
