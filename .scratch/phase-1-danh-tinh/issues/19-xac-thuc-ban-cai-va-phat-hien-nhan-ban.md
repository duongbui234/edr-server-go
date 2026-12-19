# 19: Xác thực bản cài và phát hiện nhân bản

**What to build:** Khi có kết nối dùng chứng chỉ của KT-05 với thông tin bản cài khác, server từ chối phiên nghi nhân bản, tạo cảnh báo và giữ nguyên phiên hợp lệ. Xem [spec Phase 1](../spec.md), nhu cầu 23, 26, 28, Q6, Q31, Q38, Q43.

**Blocked by:** [04 · Cập nhật LLD 06.1 — Phiên Agent](04-lld-06-1-phien-agent.md), [06 · Bảo vệ giao tiếp nội bộ bằng mTLS](06-mtls-noi-bo.md), [14 · Đăng ký Agent an toàn khi mất phản hồi](14-dang-ky-lai-khi-mat-phan-hoi.md)

**Status:** resolved

- [x] Agent Gateway chỉ lấy Agent ID và số sê-ri từ chứng chỉ mTLS. Chuyển cùng ID Gateway, install_id, machine_guid và phiên bản Agent trong Hello tới OpenSession qua hợp đồng nội bộ đã kiểm tương thích.
- [x] Agent Management đối chiếu hồ sơ cấp phát, số sê-ri, thu hồi, vòng đời và cặp định danh trong mọi lần mở phiên. Thử chứng chỉ ngắn hạn trước và sau hạn, chứng chỉ sai CA, đã thu hồi và Agent kết thúc vòng đời.
- [x] Với chứng chỉ hợp lệ, thử sai riêng từng định danh trước phiên đầu, khi đang có phiên, khi offline và mất liên lạc lâu. Agent nhận DUPLICATE_SESSION, không nhận bí mật. Giữ nguyên phiên và trạng thái trước đó.
- [x] Kiểm cảnh báo nghi nhân bản được lưu bền dù phiên bị từ chối. Sau gián đoạn gửi lại trên alert với cùng ID lần phát sinh. Ghi rõ giới hạn khi bản sao có cùng khoá riêng và toàn bộ danh tính.
- [x] Chỉ chấp nhận ngoại lệ thiếu GUID với hồ sơ có trước nâng cấp, Agent còn hợp lệ, chứng chỉ, số sê-ri và install_id khớp. Không tự lấy GUID từ Hello để sửa hồ sơ. Kiểm hồ sơ mới không thể dùng ngoại lệ.
- [x] Chạy thử qua cổng Agent, kiểm lý do SessionClosed và mốc nhận của phiên hợp lệ. Dùng dữ liệu thử cho các trạng thái chưa có luồng tự chuyển.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestSessionAgentIDComesFromCertificate`, `TestSessionRecordsHelloVersionAndGateway` (phiên bản trong Hello và Gateway đã xác thực được ghi, danh tính khác Gateway bị chặn OpenSession), `TestSessionRejectsUnrecordedCertificate` (sê-ri chưa ghi nhận, Agent không có hồ sơ), `TestTicket19ShortCertificateLifetime`, `TestCertificateFromAnotherCAIsRejected`, `TestTicket19GatewayIdentityMatrix` (sai install_id hoặc GUID khi đang có phiên, offline, mất liên lạc lâu đều nhận DUPLICATE_SESSION, phiên hợp lệ vẫn nhận Ack, ngoại lệ GUID chỉ cho hồ sơ trước nâng cấp), `TestTicket19RejectsCloneBeforeFirstSession`, `TestCloneWithOtherGUIDKeepsConnectionState` (GUID khác không rỗng, trạng thái Máy không đổi sau từ chối) và `TestTicket19OpenSessionInternalRejectsClone` đạt. Cảnh báo nghi nhân bản lưu bền trong outbox. Giới hạn: gửi bù trên `alert` giữ ID lần phát sinh được kiểm trên cơ chế outbox dùng chung với `agent.enrolled`; bản sao có cùng khoá riêng và đủ danh tính không phân biệt được, đã ghi trong 06.11.
