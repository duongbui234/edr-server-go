# 05: Tách quyền PostgreSQL và nâng cấp dữ liệu cũ

**What to build:** Cho phép người vận hành khởi động lab mới hoặc nâng cấp volume Phase 0 mà vẫn dùng được danh tính cũ của KT-05. Áp dụng ADR 0009 sau khi Techlead duyệt 06.11 và 06.23. Xem [spec Phase 1](../spec.md), nhu cầu 28, Q18, Q35.

**Blocked by:** [02 · LLD 06.23 — Danh tính và quản trị](02-lld-06-23-danh-tinh-va-quan-tri.md), [03 · Cập nhật LLD 06.11 — Đăng ký Agent](03-lld-06-11-dang-ky-agent.md)

**Status:** resolved

- [x] Cả hai đường cài đặt tạo đủ database cho Agent Gateway, Agent Management và Identity & Access. Volume đã có dữ liệu nâng cấp được khi script khởi tạo lần đầu không chạy lại.
- [x] Mỗi database có role migration sở hữu đối tượng và role runtime chỉ đủ quyền nghiệp vụ. Chuyển cả quyền sở hữu bảng cũ. Giữ cô lập database theo ADR 0002.
- [x] Migration hoàn tất trước khi dịch vụ mở cổng. Dịch vụ và lệnh quản trị thông thường dùng được với riêng thông tin runtime, kể cả lệnh cấp token và thu hồi chứng chỉ.
- [x] Dùng chính role runtime để thử ghi nghiệp vụ, bị chặn đổi cấu trúc, chuyển sang role migration và truy cập chéo database. Kiểm quyền trên bảng kiểm toán thực tế ở ticket 07.
- [x] Chạy nâng cấp hai lần trên PostgreSQL có dữ liệu Phase 0. Đối chiếu nhóm, token, lượt, Agent ID, chứng chỉ và mốc nhận. KT-05 mở lại phiên với danh tính đã lưu. Giữ các bài thử lab và cài mới chạy được.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `make lab-smoke` trên lab mới đạt toàn bộ, gồm kết nối, chặn DDL, chặn `SET ROLE` migration và chặn kết nối chéo cho cả ba role runtime, `token create` và `cert revoke` chạy bằng role runtime. `make lab-upgrade` dựng dữ liệu bằng commit Phase 0 `17088c7` rồi nâng cấp hai lượt: dữ liệu bảng giữ nguyên, ba database do role migration sở hữu, role cũ bị khoá đăng nhập, KT-05 tiếp tục từ mốc 3.
