# 09: Agent giả lập chịu được restart

**What to build:** Agent giả lập bị tắt giữa chừng rồi chạy lại vẫn là cùng một **agent**: giữ khoá, chứng chỉ, `agent_id`, `queue_epoch` và các bản ghi chưa nhận `Ack`, mở phiên lại và gửi tiếp từ mốc mà `HelloResult` trả về, không mất và không tạo bản ghi mới trùng số. Đây là điều kiện "giữ khoá, danh tính và hàng đợi qua lần restart" của việc 0.4. Spec: [Phase 0](../spec.md), mục "Agent giả lập".

**Blocked by:** 06 (Agent giả lập mở phiên và nhận Ack)

**Status:** resolved

**Ghi chú từ ticket 06:** đã có một phần: hàng đợi và mốc nằm trong SQLite; `TestAgentSimSendsQueuedRecordsAfterRestart` và lần chạy thứ hai của `TestKT05ReceivesAck` kiểm gửi tiếp đúng số sau khi mở lại tệp; smoke kiểm KT-05 nhận `Ack` tới 6 sau khi dựng lại lab. Còn thiếu: tắt đột ngột (kill) giữa lúc ghi, tắt trước khi nhận `Ack`, xoá tệp trạng thái.

- [ ] Ghi vào SQLite theo cách tắt đột ngột (kill) không làm hỏng tệp và không mất bản ghi đã cấp số.
- [ ] Chạy lại: không Enroll lại, dùng cùng `agent_id` và `queue_epoch`, gửi `Hello` với `last_seen_ack` đã lưu.
- [ ] Bản ghi có số ≤ mốc trong `HelloResult` được bỏ khỏi hàng đợi; phần còn lại gửi tiếp, có thể chia lô khác lần trước.
- [ ] Xoá tệp trạng thái thì agent giả lập coi là cài mới (Enroll lại, `queue_epoch` mới); ghi rõ hành vi này.
- [ ] Test qua seam chính: gửi lô, tắt agent giả lập trước khi nhận `Ack`, chạy lại, server nhận đủ bản ghi một lần; định danh không đổi sau restart.
- [ ] Comment tiếng Việt theo luật trong AGENTS.md.

## Comments

**27/12/2026 (dọn trạng thái).** Đóng ticket theo phase: mã của Phase 0 vào `main` ngày 18/12/2026, các phase sau xây tiếp trên đó, và cách chạy lại bài kiểm nằm ở [hướng dẫn Phase 0, mục 5](../../../docs/phase/00-lab-va-hop-dong-gia-lap.md#5-chạy-thử-và-đối-chiếu). Các ô tiêu chí ở trên để nguyên vì chưa đối chiếu lại từng ô.
