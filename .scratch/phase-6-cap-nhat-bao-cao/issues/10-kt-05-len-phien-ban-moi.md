# 10: KT-05 tự lên phiên bản mới

**What to build:** KT-05 đang chạy 1.0 nhận đích 1.1, tự tải, kiểm, cài vào ngăn thứ hai, khởi động lại và báo 1.1. Trang Máy cho thấy từng bước. Xem [spec Phase 6](../spec.md), nhu cầu 20, 22, 23, ca bắt buộc "KT-05 từ 1.0 lên 1.1".

**Blocked by:** [09 · Đặt phiên bản Agent đích cho nhóm](09-dat-phien-ban-agent-dich.md)

**Status:** ready-for-agent

- [ ] Trang Máy hiện Đang chờ, Đang tải, Chờ khởi động lại, Đã lên. "Đã lên" chỉ khi Agent mở phiên với đúng phiên bản đó.
- [ ] Danh tính, hàng đợi gửi và mốc đã ACK giữ nguyên. Không mất sự kiện nào quanh lúc nâng cấp.
- [ ] Agent chờ ngẫu nhiên trong khoảng server đưa xuống, lab chỉnh được.
- [ ] Mất mạng hoặc giết Gateway giữa lúc tải: tải tiếp phần còn lại, mã băm đúng.
- [ ] Tráo một tệp ngay trong kho: Agent từ chối, báo lỗi, bản đang chạy còn nguyên.
- [ ] Gửi lại policy hay nối lại giữa chừng không đưa tiến độ về đầu.
