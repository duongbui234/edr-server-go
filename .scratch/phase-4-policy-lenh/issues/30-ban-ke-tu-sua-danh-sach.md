# 30: Bản kê tự sửa danh sách tệp cách ly

**What to build:** Agent gửi bản kê đầy đủ khi khởi động và mỗi ngày. Server sửa lại danh sách cho khớp, nên mất vài sự kiện thì danh sách vẫn đúng lại trong một ngày. Xem [spec Phase 4](../spec.md), nhu cầu 70.

**Blocked by:** [29 · Xem tệp cách ly trên trang Máy](29-xem-tep-cach-ly.md)

**Status:** ready-for-agent

- [ ] Bỏ một sự kiện cách ly rồi gửi bản kê: tệp hiện ra. Bỏ một sự kiện khôi phục rồi gửi bản kê: tệp biến mất.
- [ ] Sự kiện xảy ra sau lúc chụp bản kê không bị bản kê ghi đè.
- [ ] Khu cách ly trống thì gửi bản kê trống, khác với không gửi.
- [ ] Bản kê lớn được chia theo LLD. Nhận thiếu một phần thì chỉ khoảng mã của phần đó đứng yên, các khoảng khác vẫn được sửa (LLD 9.4 mục 5.2).
- [ ] Tệp cách ly từ trước khi nâng cấp hiện ra khi có bản kê đầu tiên.
- [ ] Trang Máy cho biết bản kê gần nhất lúc nào.
