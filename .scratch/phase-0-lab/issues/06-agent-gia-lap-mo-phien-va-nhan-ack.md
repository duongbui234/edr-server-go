# 06: Agent giả lập mở phiên và nhận Ack

**What to build:** Agent giả lập đã đăng ký mở phiên mTLS `AgentSession/Connect`, gửi `Hello`, rồi chạy kịch bản máy KT-05: gửi một lô **telemetry** gồm ba lần đăng nhập sai và nhận `Ack`. Gateway lấy `agent_id` từ chứng chỉ, từ chối chứng chỉ do CA lạ ký ngay khi bắt tay, và trả `Reject` cho lô hỏng. `Ack` ở Phase 0 chưa đúng cam kết ghi bền (việc 2.1). Spec: [Phase 0](../spec.md), mục "Cổng agent", "Agent giả lập".

**Blocked by:** 05 (Agent giả lập đăng ký được)

**Status:** resolved

- [ ] Gateway phục vụ `AgentSession/Connect` (gRPC qua `ServeHTTP` trên HTTP/2) trên cùng cổng, chỉ cho kết nối có chứng chỉ; `agent_id` chỉ lấy từ URI trong chứng chỉ đã xác thực.
- [ ] `Hello` → `HelloResult` có giờ server, chu kỳ heartbeat và mốc đã nhận của từng luồng, đọc từ bảng mốc của Gateway (migration trong database của Gateway, theo 06.1).
- [ ] Lô hợp lệ → `Ack` lũy kế theo luồng; lô có `count` không khớp payload hoặc giải mã lỗi → `Reject` `INVALID_BATCH`; lô bắt đầu sau mốc+1 → `Reject` `SEQ_GAP` kèm `expected_seq`. Chỗ trả `Ack` mà chưa ghi Redpanda có comment trỏ tới việc 2.1.
- [ ] Heartbeat theo chu kỳ trong `HelloResult`.
- [ ] Agent giả lập có hàng đợi trong SQLite với `queue_epoch` 16 byte và số thứ tự theo từng bản ghi; kịch bản KT-05 với seed cố định tạo ba bản ghi `AuthenticationV1` đăng nhập thất bại (event 4625), gửi, nhận `Ack`, bỏ bản ghi đã nhận khỏi hàng đợi; báo số lô gửi, số bản ghi nhận `Ack`, lỗi.
- [ ] Test qua seam chính: mở phiên và nhận `Ack` cho KT-05; Gateway thấy đúng `agent_id` của chứng chỉ dù nội dung agent gửi ghi khác (lô của hợp đồng lab không có trường `agent_id`, nên test cho `Hello` mang `install_id` của agent khác); chứng chỉ do CA khác ký (kể cả ép gửi) bị từ chối khi bắt tay; lô hỏng và lô nhảy số nhận đúng `Reject`.
- [ ] Smoke test chạy kịch bản KT-05 trên Compose tới khi nhận `Ack`.
- [ ] Comment tiếng Việt theo luật trong AGENTS.md.

## Comments

**27/12/2026 (dọn trạng thái).** Đóng ticket theo phase: mã của Phase 0 vào `main` ngày 18/12/2026, các phase sau xây tiếp trên đó, và cách chạy lại bài kiểm nằm ở [hướng dẫn Phase 0, mục 5](../../../docs/phase/00-lab-va-hop-dong-gia-lap.md#5-chạy-thử-và-đối-chiếu). Các ô tiêu chí ở trên để nguyên vì chưa đối chiếu lại từng ô.
