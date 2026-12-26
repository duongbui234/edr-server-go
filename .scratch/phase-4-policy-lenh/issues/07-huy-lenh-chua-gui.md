# 07: Huỷ lệnh chưa gửi

**What to build:** Người dùng huỷ được một lệnh bấm nhầm khi lệnh chưa giao cho Gateway. Agent bị thu hồi hoặc bị thay thế thì các lệnh đang chờ của nó tự huỷ, kèm lý do. Xem [spec Phase 4](../spec.md), nhu cầu 18, 19, 23, 75.

**Blocked by:** [03 · Bấm quét trên trang Máy, Agent nhận lệnh](03-bam-quet-agent-nhan-lenh.md)

**Status:** ready-for-agent

- [ ] Huỷ đúng lúc Gateway đang lấy lệnh: hoặc huỷ được và Agent không nhận, hoặc báo không huỷ kịp. Không có trường hợp thứ ba.
- [ ] Không huỷ kịp thì Console nói rõ lệnh đã gửi đi.
- [ ] Thu hồi khẩn cấp và thay bản cài đều tự huỷ lệnh đang chờ trong cùng giao dịch. Thu hồi khẩn cấp vẫn chạy khi kiểm toán hỏng.
- [ ] Mỗi lần huỷ có bản ghi kiểm toán. Read-only không huỷ được.
