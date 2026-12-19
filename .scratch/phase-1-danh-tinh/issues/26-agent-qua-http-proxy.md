# 26: Agent hoạt động qua HTTP proxy

**What to build:** Người triển khai có thể đăng ký, mở phiên, tải tiếp gói và gửi bù từ mạng chỉ cho phép đi qua HTTP proxy. Dùng luồng Agent giả lập hiện có để kiểm độc lập với Web Console. Xem [spec Phase 1](../spec.md), nhu cầu 27, việc 1.5, TS-COM-09 và ca 11.

**Blocked by:** [04 · Cập nhật LLD 06.1 — Phiên Agent](04-lld-06-1-phien-agent.md), [06 · Bảo vệ giao tiếp nội bộ bằng mTLS](06-mtls-noi-bo.md)

**Status:** resolved

- [x] Chạy cùng kịch bản hai lần với hai trạng thái cài mới độc lập. Một lần trực tiếp và một lần chỉ qua HTTP CONNECT. Kiểm proxy thấy đường hầm và môi trường thử chặn được đường thẳng.
- [x] Đăng ký qua TLS xác thực server rồi mở phiên mTLS. Kiểm tên Gateway và CA trên cả hai đường, thử sai CA, sai tên và thiếu chứng chỉ với thao tác cần mTLS.
- [x] Kiểm cả gRPC và HTTP tải gói. Ngắt giữa chừng rồi tải tiếp bằng Range qua proxy, đối chiếu nội dung hoàn chỉnh với gói gốc.
- [x] Trên hàng đợi mới gửi 1–3 và kiểm mốc 3. Tắt proxy, giữ 4–6 trong hàng đợi và xác nhận không nối thẳng. Bật lại, giữ danh tính, đối chiếu mốc và gửi bù đúng phần còn thiếu.
- [x] Thu bằng chứng từ Agent, proxy và Gateway. Việc xác nhận trạng thái trên console và chuyển bí mật qua proxy được kiểm cùng hệ thống ở ticket 27. Kết quả lab chưa quyết định giao thức R9 hoặc chứng minh ghi bền telemetry.

## Comments

**19/12/2026.** Đã kiểm bằng `TestAgentThroughHTTPConnect` với PostgreSQL 16.16 trên hai trạng thái cài mới độc lập. Cả đường trực tiếp lẫn HTTP CONNECT nhận Ack 3, nối lại gửi bù 4–6 và nhận Ack 6. Khi proxy dừng, gRPC và tải gói cùng thất bại. Khi proxy chạy lại, tải tiếp từ byte 16.384 và đối chiếu SHA-256 của gói 65.536 byte. Đã kiểm sai tên, sai CA, thiếu chứng chỉ và URL proxy không hợp lệ. Bằng chứng giới hạn ở Agent giả lập và proxy lab. [Kiểm thử](../../../test/integration/http_proxy_test.go) · [Cách chạy](../../../README.md)
