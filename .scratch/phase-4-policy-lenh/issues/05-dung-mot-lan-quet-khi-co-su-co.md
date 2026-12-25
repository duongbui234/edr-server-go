# 05: Đúng một lần quét khi có sự cố

**What to build:** Mất mạng, khởi động lại hay mất thông báo giữa chừng thì lệnh vẫn tới Agent và Máy chỉ quét đúng một lần. Máy khởi động lại khi đang quét thì lệnh ghi Bị gián đoạn, không tự chạy lại. Xem [spec Phase 4](../spec.md), nhu cầu 20, 24–26.

**Blocked by:** [04 · Kết quả quét hiện trên Console](04-ket-qua-quet-tren-console.md)

**Status:** ready-for-agent

- [ ] Giết Agent giả lập, Agent Gateway, Agent Management ở từng bước từ lúc gửi tới lúc có kết quả: Agent quét đúng một lần, trạng thái cuối đúng.
- [ ] Lệnh đã gửi mà chưa có xác nhận được gửi lại cùng ID ở phiên sau, chỉ khi còn hạn.
- [ ] Agent nhận lại ID đã có thì chỉ báo lại trạng thái đang giữ, không chạy lại.
- [ ] Bỏ thông báo trên `agent.downlink`: Agent vẫn nhận lệnh trong 90 giây.
- [ ] Agent dừng khi đang quét, mở lại thì báo Bị gián đoạn. Console hiện đúng và cho bấm quét lại.
- [ ] Phiên bị thay giữa lúc gửi thì phiên cũ không xác nhận thay phiên mới được.
