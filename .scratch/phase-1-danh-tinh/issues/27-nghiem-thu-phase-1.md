# 27: Nghiệm thu toàn bộ Phase 1

**What to build:** Chứng minh luồng KT-05 hoạt động trên lab cài mới và lab nâng cấp. Bàn giao bộ kiểm thử chạy lại được trong CI cùng hướng dẫn đọc Phase 1 cho người mới. Xem [spec Phase 1](../spec.md), Q47 và mục Testing Decisions.

**Blocked by:** [10 · Quản lý tài khoản và thu hồi phiên](10-quan-ly-tai-khoan-va-thu-hoi-phien.md), [12 · Cấu hình bảo mật và khôi phục quản trị](12-cau-hinh-bao-mat-va-khoi-phuc-quan-tri.md), [13 · Quản lý nhóm Máy và token đăng ký](13-quan-ly-nhom-may-va-token.md), [17 · Duyệt thay thế Agent](17-duyet-thay-the-agent.md), [18 · Giới hạn tần suất đăng ký](18-gioi-han-tan-suat-dang-ky.md), [21 · Xử lý mất liên lạc và bản tin đến muộn](21-mat-lien-lac-va-ban-tin-den-muon.md), [22 · Thay phiên giữa hai Agent Gateway](22-thay-phien-giua-hai-agent-gateway.md), [23 · Cấp và xác nhận bí mật mã gỡ](23-cap-va-xac-nhan-bi-mat-ma-go.md), [24 · Thu hồi chứng chỉ khẩn cấp](24-thu-hoi-chung-chi-khan-cap.md), [25 · Tự làm mới trang Máy và hết phiên](25-tu-lam-moi-trang-may-va-het-phien.md), [26 · Agent hoạt động qua HTTP proxy](26-agent-qua-http-proxy.md)

**Status:** resolved

- [x] Build Web Console và API Gateway từ cùng commit của repo `edr-server-go`. Chạy Playwright trên trình duyệt thật với console do bản API Gateway đã đóng gói phục vụ qua HTTPS 443, cùng Identity & Access, Agent Gateway, Agent Management và Agent giả lập. Kiểm tài nguyên console đều tải cục bộ trong lab. Mỗi ca bên dưới có kết quả riêng và có thể truy lỗi từ trình duyệt tới thành phần liên quan mà không lộ bí mật.
- [x] Ca 1. Đăng nhập Administrator. Trang Máy mở với bảng toàn chiều rộng, ngăn chi tiết đang đóng.
- [x] Ca 2. Tạo nhóm Kế toán, cấp token một lượt. Tải lại danh sách không thấy giá trị bí mật.
- [x] Ca 3. Dừng KT-05 sau đăng ký. Lọc nhóm Kế toán và chọn KT-05. Bảng đánh dấu đúng dòng. Ngăn bên phải hiện KT-05, “Chờ phiên đầu tiên”, chưa có lần thấy cuối.
- [x] Ca 4. Mở phiên mTLS bằng chứng chỉ vừa cấp. Bảng và ngăn đang mở cùng báo KT-05 online, đúng Agent ID và lần thấy cuối.
- [x] Ca 5. Ngắt hợp lệ rồi thử Gateway dừng đột ngột. Server chuyển offline ngay hoặc sau 180 giây tương ứng, console phản ánh ở lần tải thành công tiếp theo.
- [x] Ca 6. Nối lại bằng chứng chỉ cũ, KT-05 online với cùng Agent ID và số lượt token không đổi.
- [x] Ca 7. Cài mới cùng GUID với token mới. Có một yêu cầu chờ duyệt, chứng chỉ cũ còn dùng được, token mới chưa bị trừ lượt.
- [x] Ca 8. Duyệt rồi hỏi lại kết quả, mở phiên mới và quay lại bảng đã lọc. KT-05 có một dòng và hai bản cài trong ngăn chi tiết. Agent mới online, chứng chỉ cũ bị chặn.
- [x] Ca 9. Read-only có CSRF hợp lệ gọi thẳng API tạo token nhận 403, danh sách token không đổi.
- [x] Ca 10. Để trang Máy tự tải nền đến hết thời gian chờ. Yêu cầu tiếp theo nhận 401, console báo hết phiên và mở đăng nhập.
- [x] Ca 11. Chỉ qua proxy, đăng ký, mở phiên, xác nhận lưu bí mật rồi ngắt và bật lại proxy. Gửi bù 4–6 sau mốc 3, không đi thẳng, KT-05 online trở lại.
- [x] Ca 12. Nâng cấp volume có dữ liệu Phase 0 hai lần. Giữ Agent CA, chứng chỉ, Agent ID, nhóm, lượt token và Administrator đã khởi tạo. Agent cũ gửi lô và nhận Ack, nâng cấp chính Agent đó rồi nhận và xác nhận lưu bí mật trên cùng danh tính.
- [x] Trong các ca 1, 3 và 4, kiểm A + B trên nền sáng và tối ở 1366×768 và 1920×1080. Kiểm thêm màn hình hẹp, đổi dòng bằng bàn phím và đóng bằng Escape. Giữ từ khoá, bộ lọc và vị trí cuộn.
- [x] Đưa đủ 12 ca vào make check và CI. Chạy kèm kiểm thử tích hợp riêng cho hai Gateway, tranh lượt và duyệt đồng thời, lỗi kiểm toán, outbox, mTLS, quyền PostgreSQL và tương thích hợp đồng. Giữ Compose thông thường một Agent Gateway.
- [x] Chạy bộ Vitest của frontend trong CI cùng 12 ca Playwright. Kiểm tra logic biểu mẫu và lựa chọn Máy, rồi nghiệm thu luồng sử dụng qua trình duyệt với lab thật.
- [x] Ghi môi trường và kết quả chạy thực tế. Nếu dùng ví dụ 42–44 phải chứng minh đã có mốc 41. Nêu giới hạn của Ack trước việc 2.1, R9 và phần chưa có bằng chứng với EDR Agent Windows.
- [x] Hoàn thiện hướng dẫn Phase 1 bằng tiếng Việt theo mẫu Phase 0 và liên kết từ README gốc. Đối chiếu kế hoạch với mã đã giao, liên kết 27 ticket, thứ tự đọc từng tệp, luồng gọi và dữ liệu, ca lỗi, lệnh thử, kết quả mong đợi, bài tự kiểm và phần chuyển tiếp.
- [x] Dùng SVG riêng cho kiến trúc và từng bước kịch bản chính. Kiểm nền sáng, tối, bố cục co giãn, chữ và mũi tên. Kiểm liên kết, bảng Markdown và ghi rõ phần chưa kiểm chứng trước khi báo hoàn thành phase.

## Comments

**19/12/2026 (chạy trên `main`, chưa commit).** Máy Linux, Docker 29.10, PostgreSQL 16.16 và Redpanda do testcontainers dựng, Chromium của Playwright. Các lệnh dưới đây chạy trên cùng cây mã và đều đạt.

- `make proto`, `make lint` (0 lỗi) và `make secrets`. Repo có thêm `.gitleaks.toml`, chỉ bỏ qua UUID `token_id` trong fixture Playwright; chuỗi giống bí mật ở cùng thư mục vẫn bị bắt.
- `go test -race -count=1 ./...`, gồm các ca tích hợp: hai Gateway, tranh lượt và duyệt đồng thời, lỗi kiểm toán, outbox, mTLS, quyền PostgreSQL.
- `make console-check`: Vitest 7 ca, Playwright với API giả lập 22 ca.
- `make lab-console`: `gateway.spec.ts` và `phase1.spec.ts` chạy ca 1–11 trên image API Gateway phục vụ Console qua HTTPS cục bộ. Bước 03 và 04 kiểm A + B ở 1366×768 và 1920×1080, nền sáng và tối; bước 03 kiểm thêm màn hình hẹp, Enter và Escape, giữ từ khoá và bộ lọc.
- `make lab-upgrade`: ca 12 nâng cấp hai lượt từ dữ liệu Phase 0.
- `make lab-smoke`: 77 mục trên project Compose tạm.

CI gọi đúng các đích này (`console-check lab-console`, `lab-upgrade`, `lab-smoke`); chưa chạy trên GitHub. Ví dụ dùng mốc 3 rồi 4–6, không dùng 42–44. Giới hạn của Ack trước việc 2.1, R9 và phần chưa có bằng chứng với EDR Agent Windows được ghi ở mục 6 của [hướng dẫn Phase 1](../../../docs/phase/01-danh-tinh-va-quan-tri.md).

Hai lỗi kiểm thử đã sửa trong lần nghiệm thu này:
- `TestLoginLockoutHTTPS` lúc đạt lúc trượt vì API Gateway chỉ nhận 16 lượt login mỗi giây theo đồng hồ thật. Test chờ sang giây kế tiếp trước hai lượt cuối.
- Smoke đọc bản ghi đầu của topic `alert`, nhưng từ ticket 14 bản ghi đầu là `agent.enrolled`. Smoke giờ tìm đúng bản ghi theo `user_id`.

Các sơ đồ SVG của Phase 1 đã được sửa để nhãn không bị đè và hộp chân trang không che chữ. Đã xem lại trên cả nền sáng lẫn nền tối.
