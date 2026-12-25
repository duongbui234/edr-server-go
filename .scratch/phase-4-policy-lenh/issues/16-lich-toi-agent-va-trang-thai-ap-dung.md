# 16: Lịch quét tới Agent, trang Máy cho biết đã áp chưa

**What to build:** Lưu lịch xong thì Agent trong nhóm nhận policy, áp dụng và báo lại. Trang Máy hiện từng mục đang Đã áp dụng, Đang chờ, Lỗi hay Agent chưa hỗ trợ. Xem [spec Phase 4](../spec.md), nhu cầu 48, 51, 54.

**Blocked by:** [15 · Đặt lịch quét cho một nhóm](15-dat-lich-quet-cho-nhom.md)

**Status:** ready-for-agent

- [ ] Agent tắt qua hai lần đổi policy, nối lại thì nhận thẳng bản mới nhất.
- [ ] Agent dừng giữa lúc áp dụng, mở lại thì dùng trọn bản cũ hoặc trọn bản mới.
- [ ] Mất thông báo trên bus thì policy vẫn tới Agent trong 90 giây.
- [ ] Agent chưa khai hỗ trợ policy thì không nhận frame policy, và Console ghi Agent chưa hỗ trợ.
- [ ] Báo cáo đến từ phiên cũ hay cho phiên bản cũ không ghi đè trạng thái mới.
- [ ] Khôi phục database về trước lần lưu gần nhất: Agent đang giữ bản mới hơn vẫn về đúng policy của server.
