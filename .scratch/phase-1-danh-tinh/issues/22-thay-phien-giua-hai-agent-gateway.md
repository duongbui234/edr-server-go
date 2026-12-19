# 22: Thay phiên giữa hai Agent Gateway

**What to build:** Cho cùng một bản cài KT-05 nối lại qua Gateway thứ hai. Phiên B thay A, chỉ A bị đóng và B tiếp tục gửi dữ liệu. Xem [spec Phase 1](../spec.md), nhu cầu 22–23, Q6–Q7, Q27, Q42.

**Blocked by:** [20 · Hiển thị Máy online và offline](20-hien-thi-may-online-va-offline.md)

**Status:** resolved

- [x] Dùng hai bản Agent Gateway trong kiểm thử tích hợp với PostgreSQL và Redpanda thật. Compose thông thường vẫn chạy một bản. Thử mở đồng thời để kiểm chỉ một phiên hiện hành trên mỗi Agent.
- [x] Thông báo agent.downlink chỉ gồm Agent ID và loại thay đổi. Gateway hỏi Agent Management về đúng cặp Agent ID và ID phiên mình giữ. A nhận REPLACED khi được xác nhận đã bị thay.
- [x] Trì hoãn kết quả hỏi về A đến sau khi Gateway đã giữ B. Phát lại thông báo cũ, bản gộp và tin ngắt của A. B vẫn online, giờ quan sát của B không đổi do tin của A.
- [x] Bỏ thông báo thay phiên. Mỗi Gateway đối chiếu theo lô mỗi 60 giây. Mô phỏng lỗi đường gọi theo 06.1, kiểm lần đối chiếu thành công kế tiếp đóng A và không đóng B.
- [x] Quan sát SessionClosed từ Agent và kiểm Máy qua API. Kết nối sai định danh vẫn nhận DUPLICATE_SESSION và không thay B. Không mở rộng sang cam kết ghi bền lô của việc 2.1.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestCheckSessionsAuthority` (mở đồng thời chỉ một phiên hiện hành, Gateway chỉ hỏi được cặp của mình), `TestAgentReplacementDownlink` (hai Gateway với PostgreSQL và Redpanda thật, thông báo chỉ gồm Agent ID và loại, A nhận REPLACED, phát lại tin cũ của A không đổi B, kết nối sai định danh nhận DUPLICATE_SESSION và không thay B), `TestAgentReplacementReconciliation` (bỏ thông báo, lỗi đường gọi, đối chiếu thành công kế tiếp đóng A, không đóng B) và `TestAgentReplacementDelayedOpen` đạt. Compose thông thường vẫn một Agent Gateway. Giới hạn: test chạy nhịp đối chiếu 90 ms thay cho 60 giây.
