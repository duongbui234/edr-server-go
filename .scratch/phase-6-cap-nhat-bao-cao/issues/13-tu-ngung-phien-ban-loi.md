# 13: Server tự ngừng một phiên bản lỗi

**What to build:** Một bản hỏng làm lỗi 5 trên 20 Máy lúc nửa đêm. Server ngừng đưa bản đó xuống và báo SOC; sáng ra Administrator xem Máy nào lỗi vì sao rồi mới cho chạy tiếp. Xem [spec Phase 6](../spec.md), nhu cầu 26, 27, ngưỡng Q35, và [06.21](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md) mục 5.3, 9.2, 9.3.

**Blocked by:** [12 · Bản lỗi tự quay về bản cũ](12-ban-loi-tu-quay-ve.md)

**Status:** ready-for-agent

- [ ] Từ 5 Máy lỗi và quá 20% số Máy đã có kết quả trong 24 giờ, tính theo phiên bản trên mọi nhóm: ngừng trong 1 phút. Chỉ đếm lần thử mà server đã cho phép; lỗi cũ Agent nhắc lại thì không đếm.
- [ ] Máy chưa nâng thì không nhận bản đó nữa, kể cả Máy đã nhận policy mà chưa tải.
- [ ] Có một cảnh báo hệ thống mức Cao, không lặp lại khi thêm Máy lỗi. Chạy tiếp rồi bị ngừng lần nữa trong ngày thì là cảnh báo mới. Tài khoản chỉ có phạm vi một nhóm cũng xem được.
- [ ] Trang liệt kê Máy lỗi kèm lý do. Cho chạy tiếp thì đếm lại từ đầu, kể cả khi bấm đúng lúc server đang đếm; Máy đã lỗi không tự thử lại, kể cả Máy lỗi vì im lặng trước hay sau lúc ngừng; có kiểm toán. Cần `packages.write` phạm vi toàn bộ.
- [ ] Đang ngừng thì không chọn mới phiên bản đó cho nhóm nào được, nhưng vẫn Thử lại được cho từng Máy.
- [ ] Hai bản Agent Management chạy cùng lúc, hoặc service bị giết giữa chừng: chỉ ngừng một lần, chỉ một cảnh báo.

**Điểm chờ người dùng (đã hỏi 30/12/2026):** 06.21 Đ4 (đợi tới 2 giờ mới tính im lặng) và mục 7.2 (Máy im lặng tự đi tiếp) làm ở ticket 12. Tiêu chí ở ticket này đúng với mọi câu trả lời; chỉ giờ mà một bản làm im mọi Máy bị ngừng là đổi theo Đ4.
