# 13: Server tự ngừng một phiên bản lỗi

**What to build:** Một bản hỏng làm lỗi 5 trên 20 Máy lúc nửa đêm. Server ngừng đưa bản đó xuống và báo SOC; sáng ra Administrator xem Máy nào lỗi vì sao rồi mới cho chạy tiếp. Xem [spec Phase 6](../spec.md), nhu cầu 26, 27, ngưỡng Q35.

**Blocked by:** [12 · Bản lỗi tự quay về bản cũ](12-ban-loi-tu-quay-ve.md)

**Status:** ready-for-agent

- [ ] Từ 5 Máy lỗi và quá 20% số Máy đã có kết quả trong 24 giờ, tính theo phiên bản trên mọi nhóm: ngừng trong 1 phút.
- [ ] Máy chưa nâng thì không nhận bản đó nữa, kể cả Máy đã nhận policy mà chưa tải.
- [ ] Có một cảnh báo hệ thống mức Cao, không lặp lại khi thêm Máy lỗi.
- [ ] Trang liệt kê Máy lỗi kèm lý do. Cho chạy tiếp thì đếm lại từ đầu, có kiểm toán.
- [ ] Hai bản Agent Management chạy cùng lúc, hoặc service bị giết giữa chừng: chỉ ngừng một lần, chỉ một cảnh báo.
