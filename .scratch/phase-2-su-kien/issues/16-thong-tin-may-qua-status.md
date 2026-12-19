# 16: Thông tin Máy qua `Status` và chặng Agent

**What to build:** Thông tin Máy đi qua `Status` trên `agent.status`, tách khỏi tin kết nối của Phase 1; chặng Agent của Tình trạng thu thập có số liệu từ mốc 2B. Xem [spec Phase 2](../spec.md), nhu cầu 51, 57; Q19, Q37; 06.1 việc mở 14; LLD 9.1 mục 5.2.

**Blocked by:** [11 · Tình trạng thu thập](11-tinh-trang-thu-thap.md), [15 · Hàng đợi đầy và khai báo khoảng đã bỏ](15-hang-doi-day-va-khai-bao-khoang.md)

**Status:** ready-for-agent

- [ ] Phân loại tin bằng hai header loại và phiên bản theo 06.1; tin thiếu cả hai là tin kết nối Phase 1. Thử thiếu một header, sai phiên bản, key sai và tin trùng. Nâng bên đọc trước bên phát.
- [ ] Tên Máy trong `Status` là trường optional để phân biệt thiếu hẳn với chuỗi rỗng. Cập nhật hồ sơ Máy không đổi tên Máy lúc nhận của sự kiện cũ.
- [ ] Xen kẽ nối, ngắt, bản gộp Phase 1 và `Status` mới: tin cũ không làm phiên đã đóng thành online. Cập nhật thông tin Máy và tình trạng kết nối độc lập.
- [ ] `Status` mang số bản ghi và byte payload chờ gửi cùng tuổi bản ghi chờ lâu nhất. Agent Management giữ bản mới nhất của bản cài hiện hành cùng giờ nhận `Status`, xuất gauge có nhãn nhóm kèm giờ nhận. Tuổi số đo tính từ giờ nhận `Status`; quá 90 giây là “Chưa có số liệu”.
- [ ] Ghi ba trường hàng đợi là đề xuất chờ đội Agent xác nhận (LLD 9.1 việc mở 6).
