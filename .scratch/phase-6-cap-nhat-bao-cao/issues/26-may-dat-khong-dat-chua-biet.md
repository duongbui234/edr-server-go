# 26: Máy đạt, không đạt và chưa biết

**What to build:** Trang Máy cho biết mỗi Máy đạt hay không và vì tiêu chí nào, lọc được theo từng tiêu chí. Administrator chỉnh các mốc thời gian cho cả tổ chức. Xem [spec Phase 6](../spec.md), nhu cầu 57–59, bảng Q24.

**Blocked by:** [14 · Hạ phiên bản chỉ khi có xác nhận](14-ha-phien-ban-co-xac-nhan.md), [16 · Phát hành bộ nhận diện mã độc](16-phat-hanh-bo-nhan-dien.md), [20 · Biết lớp bảo vệ trên Máy có đang bật không](20-tinh-trang-lop-bao-ve.md), [25 · LLD dashboard, tiêu chí và số liệu theo ngày](25-lld-dashboard-va-so-lieu-theo-ngay.md)

**Status:** ready-for-agent

- [ ] Đủ sáu tiêu chí, mỗi tiêu chí có đạt, vi phạm, chưa biết.
- [ ] Tiêu chí không áp dụng thì tính là đạt: nhóm không đặt đích, chưa phát hành bộ nhận diện nào.
- [ ] Chỉ đếm Máy còn Agent hiện hành, trong phạm vi nhóm của người xem.
- [ ] Đổi mốc thời gian thì kết quả đổi theo ngay, có kiểm toán. Chỉ Administrator có phạm vi toàn bộ đổi được.
- [ ] Sau khi nâng cấp server, Agent cũ là "Chưa biết", không thành không đạt hàng loạt.

**Thêm theo ticket 15, đã duyệt (tự duyệt, 30/12/2026).**

- [ ] Tiêu chí bộ nhận diện dùng đúng câu ở [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện) mục 28, với mốc 3 ngày thay bằng mốc Administrator chỉnh. Bản đang phát hành bị tạm dừng thì so với bản trước; không có bản trước thì không Máy nào vi phạm vì quá hạn.
- [ ] Tiêu chí lớp bảo vệ theo bảng ở [LLD 9.4](../../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ) mục 24: vi phạm ngay khi Agent báo tắt hoặc lỗi, không đợi 15 phút. Máy tắt nguồn bình thường thì giữ trạng thái trước đó, nên sáng hôm sau không có cả tổ chức "không được bảo vệ".
- [ ] Đọc lớp bảo vệ bằng phép nối ở mục 24 của LLD đó, không đọc thẳng cột `state`: Máy đang nối mà quá 3 phút không báo là "Chưa biết", dù tin cuối nói "đang bật".
- [ ] Chưa phát hành bộ nhận diện nào (`content.state = 'none'`) thì Máy báo thiếu bộ nhận diện vẫn đạt tiêu chí lớp bảo vệ. Sau lần phát hành đầu tiên thì là vi phạm.
