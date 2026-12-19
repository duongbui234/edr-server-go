# 01: Đề xuất cập nhật kiến trúc 04.3

**What to build:** Chuẩn bị đề xuất để Techlead xem xét những thay đổi luồng của Phase 1 trước khi cập nhật các LLD. Dùng KT-05 làm ví dụ xuyên suốt từ đăng ký đến thay Agent. Xem [spec Phase 1](../spec.md), mục Further Notes.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] Đối chiếu từng thay đổi với [04.3](../../../docs/03-kien-truc-backend-ban-01-04.html) mục 5, 9.2, 9.3, 9.7, 9.8 và 10.2. Ghi hành vi hiện tại, hành vi đề xuất, lý do và ảnh hưởng đến container, hợp đồng, topic và lab cũ.
- [x] Mô tả mTLS nội bộ từ Phase 1, hai CA, đường quản trị trên 443, đường Agent trên 8443 và lựa chọn API Gateway theo ADR 0004. Đối chiếu việc mở 15 của 04.3 mục 17.
- [x] Theo dõi được các nhánh cài mới trùng GUID, lấy lại chứng chỉ, cấp bí mật qua phiên mTLS, thay phiên, tải nền không kéo dài phiên và thu hồi khẩn cấp khi kiểm toán lỗi.
- [x] Chỉ rõ phần cần đội Agent đối chiếu với 04.2, nội dung chuyển sang 06.1, 06.11, 06.23 và giới hạn của bằng chứng proxy lab so với R9.
- [x] Ghi rõ đề xuất nào còn chờ, quyết định nào đã có nguồn duyệt. Không coi xác nhận Q1–Q47 là phê duyệt của Techlead hay PO. Giữ trạng thái đề xuất của ADR 0006, 0007 khi chưa có quyết định.
- [x] Kiểm liên kết, bảng và số mục. Nếu sửa trang HTML sau khi được duyệt, cập nhật lịch sử phiên bản và kiểm tra bằng trình duyệt theo quy ước dự án.

## Comments

**19/12/2026.** Hoàn thành bản đề xuất ở [hồ sơ thay đổi 04.3](../de-xuat-thay-doi-04-3.md). Đã kiểm liên kết, số cột và dẫn mục. Quyết định kiến trúc vẫn chờ Techlead duyệt theo 04.3 mục 18.
