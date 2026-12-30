# 10: KT-05 tự lên phiên bản mới

**What to build:** KT-05 đang chạy 1.0 nhận đích 1.1, tự tải, kiểm, cài vào ngăn thứ hai, khởi động lại và báo 1.1. Trang Máy cho thấy từng bước. Xem [spec Phase 6](../spec.md), nhu cầu 20, 22, 23, ca bắt buộc "KT-05 từ 1.0 lên 1.1", và [06.21](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md) mục 7, 8, 12.

**Blocked by:** [09 · Đặt phiên bản Agent đích cho nhóm](09-dat-phien-ban-agent-dich.md)

**Status:** ready-for-agent

- [ ] Trang Máy hiện Đang chờ, Đang tải, Chờ khởi động lại, Đã lên. "Đã lên" chỉ khi Agent mở phiên với đúng phiên bản đó.
- [ ] Agent hỏi server ngay trước khi tải và ngay trước khi cài; không được trả lời hoặc bị từ chối thì giữ bản đang chạy. Server ghi trạng thái xuống database rồi mới cho phép. Giấy phép cài hết hạn sau 10 phút, hoặc khi Agent khởi động lại mà vẫn ở ngăn cũ.
- [ ] Agent cũ với server mới, Agent mới với Gateway cũ, Gateway mới với Agent Management cũ: phiên vẫn mở, chỉ là không nâng cấp.
- [ ] Bản cập nhật không chiếm chỗ của hàng đợi sự kiện: thiếu chỗ thì không tải, báo lỗi.
- [ ] Báo cáo nâng cấp sai nội dung không bao giờ làm hỏng việc mở phiên.
- [ ] Danh tính, hàng đợi gửi và mốc đã ACK giữ nguyên. Không mất sự kiện nào quanh lúc nâng cấp.
- [ ] Agent chờ ngẫu nhiên trong khoảng server đưa xuống, lab chỉnh được.
- [ ] Mất mạng hoặc giết Gateway giữa lúc tải: tải tiếp phần còn lại, mã băm đúng.
- [ ] Tráo một tệp ngay trong kho: Agent từ chối, báo lỗi, bản đang chạy còn nguyên.
- [ ] Gửi lại policy hay nối lại giữa chừng không đưa tiến độ về đầu.
- [ ] Dời nhóm xuống dưới một nhóm có đích khác thì hộp xác nhận và kiểm toán nói số Máy sẽ nâng cấp, như lúc lưu hay quay về một phiên bản policy (06.21 việc mở 5).
