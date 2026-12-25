# 05: Đúng một lần quét khi có sự cố

**What to build:** Mất mạng, khởi động lại hay mất thông báo giữa chừng thì lệnh vẫn tới Agent và Máy chỉ quét đúng một lần. Máy khởi động lại khi đang quét thì lệnh ghi Bị gián đoạn, không tự chạy lại. Xem [spec Phase 4](../spec.md), nhu cầu 20, 24–26. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 6.4 (trần cho một Agent), 7, 10.1, 10.2, và bước 4 ở mục 14.

**Blocked by:** [04 · Kết quả quét hiện trên Console](04-ket-qua-quet-tren-console.md)

**Status:** ready-for-agent

- [ ] Giết Agent giả lập, Agent Gateway, Agent Management ở từng bước từ lúc gửi tới lúc có kết quả: Agent quét đúng một lần, trạng thái cuối đúng.
- [ ] Lệnh đã gửi mà chưa có xác nhận được gửi lại cùng ID ở lần đối chiếu sau hoặc ở phiên sau, chỉ khi còn hạn.
- [ ] Agent nhận lại ID đã có thì chỉ báo lại trạng thái đang giữ, không chạy lại.
- [ ] Bỏ thông báo trên `agent.downlink`: Agent vẫn nhận lệnh trong 90 giây.
- [ ] Agent dừng khi đang quét, mở lại thì báo Bị gián đoạn. Console hiện đúng và cho bấm quét lại.
- [ ] Phiên bị thay giữa lúc gửi thì phiên cũ không xác nhận thay phiên mới được.
- [ ] Bộ quét của Agent đứng yên 1 giờ thì Agent dừng lần quét và báo Lỗi, lý do bộ quét. Máy ngủ giữa lúc quét thì không tính là đứng yên.
- [ ] Đĩa hoặc hàng đợi của Agent đầy: không ghi được mã thì không quét; quét xong rồi thì kết quả vẫn tới khi có chỗ. Agent tạo hàng đợi mới thì kết quả chưa có `Ack` vẫn tới.
- [ ] Gateway nhận tối đa 600 bản ghi kết quả lệnh mỗi phút cho mỗi Agent. Một Agent gửi dồn thì bị hẹn gửi lại, luồng không dừng, và Máy khác vẫn có kết quả trong 5 giây.
- [ ] Gateway bị lùi về bản cũ khi Agent còn kết quả chưa gửi: Agent giữ lại và gửi khi có Gateway mới.
