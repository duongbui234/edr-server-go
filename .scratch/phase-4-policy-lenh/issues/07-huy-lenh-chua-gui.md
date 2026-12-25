# 07: Huỷ lệnh chưa gửi

**What to build:** Người dùng huỷ được một lệnh bấm nhầm khi lệnh chưa giao cho Gateway. Agent bị thu hồi hoặc bị thay thế thì các lệnh đang chờ của nó tự huỷ, còn lệnh đã gửi thì ghi Không rõ kết quả, đều kèm lý do. Xem [spec Phase 4](../spec.md), nhu cầu 18, 19, 23, 75. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 5.4, 8, 9, và bước 6 ở mục 14.

**Blocked by:** [03 · Bấm quét trên trang Máy, Agent nhận lệnh](03-bam-quet-agent-nhan-lenh.md)

**Status:** ready-for-agent

- [ ] Trang chi tiết lệnh có nút **Huỷ lệnh** khi lệnh ở Chờ gửi, hỏi lại một lần. Người có quyền ra lệnh huỷ được cả lệnh của người khác, trong phạm vi nhóm của mình.
- [ ] Huỷ đúng lúc Gateway đang lấy lệnh: hoặc huỷ được và Agent không nhận, hoặc báo không huỷ kịp. Không có trường hợp thứ ba.
- [ ] Không huỷ kịp thì Console nói rõ lệnh đã gửi đi.
- [ ] Thu hồi khẩn cấp, thay bản cài và CLI `cert revoke` kết thúc mọi lệnh chưa xong của bản cài trong cùng giao dịch: Chờ gửi thành Đã huỷ; Đã gửi, Đã nhận, Đang chạy thành Không rõ kết quả.
- [ ] Thu hồi chạy đua với tạo lệnh thì không còn lệnh Chờ gửi nào cho Agent đã bị thu hồi.
- [ ] Kiểm toán hỏng thì thu hồi khẩn cấp và `cert revoke` vẫn chạy: bản ghi của thu hồi khẩn cấp được ghi bù sau, `cert revoke` in cảnh báo kèm mã các lệnh. Thay bản cài thì huỷ cả giao dịch như hiện nay.
- [ ] Mỗi lần huỷ có bản ghi kiểm toán, kể cả khi hệ thống tự huỷ. Read-only không huỷ được.
