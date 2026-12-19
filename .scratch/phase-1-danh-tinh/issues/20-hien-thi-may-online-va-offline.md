# 20: Hiển thị Máy online và offline

**What to build:** KT-05 chuyển từ “Chờ phiên đầu tiên” sang online khi mở phiên, offline khi ngắt hợp lệ và online lại với cùng danh tính khi nối lại. Xem [spec Phase 1](../spec.md), nhu cầu 18–19, Q16–Q17, Q46 và ca 4–6.

**Blocked by:** [15 · Danh sách và chi tiết Máy](15-danh-sach-va-chi-tiet-may.md), [19 · Xác thực bản cài và phát hiện nhân bản](19-xac-thuc-ban-cai-va-phat-hien-nhan-ban.md)

**Status:** resolved

- [x] Agent Management lưu phiên hiện hành và lần thấy cuối khi chấp nhận mở phiên. HelloResult trả mốc nhận theo luồng và heartbeat mặc định 60 giây. Lỗi đọc mốc hoặc gửi HelloResult sau khi mở cũng kết thúc đúng phiên.
- [x] Gateway ghi nối, ngắt và bản gộp mỗi 60 giây lên agent.status với Agent, phiên và giờ quan sát cuối. Kiểm bằng Redpanda thật. Ngắt hợp lệ của phiên hiện hành làm Máy offline ngay.
- [x] Danh sách và chi tiết dùng cùng kết quả do Agent Management tính. Hiện riêng kết nối, vòng đời, lần thấy cuối và lúc mở phiên. Thử lọc online, offline và trường hợp vừa offline vừa đang hoạt động.
- [x] Restart Gateway, nối lại bằng chứng chỉ cũ, kiểm cùng Agent ID, lượt token và mốc nhận. Đăng xuất console không ngắt phiên Agent. Ngắt Agent không kết thúc phiên người dùng.
- [x] Chạy thử qua Agent giả lập, API và trình duyệt. Bổ sung dữ liệu thử online và offline còn thiếu của việc 0.3. Mất kết nối im lặng được kiểm ở ticket 21.
- [x] Giữ ngăn KT-05 mở khi nối và ngắt phiên. Sau mỗi lần tải lại dữ liệu, đối chiếu dòng được chọn với ngăn bên phải về kết nối, vòng đời và lần thấy cuối.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestAgentPresence` (HelloResult trả mốc theo luồng và heartbeat 60 giây, kết nối, bản gộp và ngắt trên Redpanda thật cùng khoá phiên, ngắt hợp lệ chuyển offline ngay, danh sách và chi tiết cùng kết quả, lọc online/offline/vừa offline vừa đang hoạt động, nối lại giữ Agent ID), `TestHelloResultSendFailureEndsSession` (gửi HelloResult lỗi kết thúc đúng phiên) và `TestPresenceIntervalsDefaultToSixtySeconds` đạt. Console: `machines.spec.ts` kiểm “Mở phiên” tách khỏi lần thấy cuối và dòng với ngăn khớp sau mỗi lần tải; `phase1.spec.ts` bước 04–06 trên lab thật kiểm online, offline, Gateway dừng đột ngột, nối lại giữ Agent ID và lượt token, ngắt Agent không kết thúc phiên Console, đăng xuất phiên Console khác không ngắt Agent. Giới hạn: test chạy nhịp bản gộp nhanh hơn 60 giây; mặc định 60 giây được kiểm riêng.
