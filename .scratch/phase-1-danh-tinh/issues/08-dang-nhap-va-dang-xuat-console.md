# 08: Đăng nhập và đăng xuất Web Console

**What to build:** Administrator mở Web Console trên HTTPS, đăng nhập, tới trang Máy và đăng xuất. Trang Máy có thể trống đến khi ticket 15 cung cấp danh sách thật. Xem [spec Phase 1](../spec.md), nhu cầu 2–3, 8, Q1–Q4, Q10, Q12, Q38, Q46 và ca 1.

**Blocked by:** [06 · Bảo vệ giao tiếp nội bộ bằng mTLS](06-mtls-noi-bo.md), [07 · Khởi tạo Administrator và ghi kiểm toán](07-khoi-tao-administrator-va-kiem-toan.md)

**Status:** resolved

- [x] Khởi tạo project React, TypeScript và Vite tại `web/console/` trong repo `edr-server-go`, có `package.json`, tệp khoá phụ thuộc và cấu hình build riêng. Ghi cách chạy Vite khi phát triển và kết nối tới API Gateway của lab.
- [x] Build console thành tệp tĩnh và đóng gói cùng API Gateway. Cả giao diện và API quản trị dùng chung địa chỉ HTTPS trên cổng 443. Smoke test chứng minh chỉ công bố 443 và 8443, đường quản trị không dùng được trên 8443 và kho dữ liệu vẫn cô lập.
- [x] Đăng nhập kiểm IP, tài khoản và Argon2id. Lỗi xác thực trả thông báo chung. Thành công tạo mã phiên ngẫu nhiên 32 byte, chỉ lưu hash tại server, trả cookie HttpOnly, Secure, SameSite=Strict và token CSRF.
- [x] API Gateway lấy IP từ kết nối tin cậy, bỏ header danh tính tự khai, gọi Identity & Access qua mTLS. Kiểm từng yêu cầu cần phiên theo IP, phương thức, đường dẫn chuẩn hoá và quyền. Yêu cầu ghi dùng cookie phải qua CSRF. Lỗi Check trả lỗi tạm thời và dừng chuyển tiếp.
- [x] Kiểm mặc định 3 phiên, 30 phút không hoạt động và tối đa 12 giờ bằng đồng hồ điều khiển được. Thử phiên thứ tư, đổi IP, cả hai hạn phiên và dùng cookie cũ sau đăng xuất.
- [x] Kiểm toán đăng nhập thành công, thất bại, từ chối quyền, đăng xuất và hết phiên. Không cấp phiên nếu ghi kiểm toán thất bại. Console nhận 401 thì yêu cầu đăng nhập lại, nhận 403 thì giữ phiên và báo thiếu quyền.
- [x] Kiểm hợp đồng OpenAPI, gRPC và quyền gọi của hai Gateway. Chạy Playwright từ đăng nhập tới trang Máy rồi đăng xuất trên lab thật, không cần Internet để tải tài nguyên.
- [x] Dùng [prototype](../prototype-console.html) làm mẫu cho điều hướng, màu sáng và tối, nhãn trạng thái và tiêu điểm bàn phím. Sau đăng nhập mở khung bảng Máy toàn chiều rộng. Không đưa bộ chuyển A/B/C hay dữ liệu mẫu vào sản phẩm.
- [x] Dựng khung bằng Tailwind CSS, shadcn/ui và Lucide. Dùng React Router cho đường đăng nhập và trang Máy. Dùng React Hook Form và Zod cho biểu mẫu đăng nhập để các màn hình quản trị dùng cùng cách xử lý trường nhập và lỗi.
- [x] Chạy Vitest để kiểm dữ liệu biểu mẫu. Chạy ca Playwright đăng nhập qua bản API Gateway đã đóng gói để kiểm console tải đủ tài nguyên cục bộ và gọi được API trong mạng cách ly.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestConsoleSessionHTTPS`, 6 ca Playwright với API giả lập, Vitest 7 ca, và ca Playwright `gateway.spec.ts` qua image `edr-api-gateway` thật trên lab (`https://localhost`) đều đạt. Smoke kiểm trang console, 401 khi thiếu phiên, `LOGIN_DENIED` chung và chỉ công bố hai cổng. Lab công bố HTTPS ở `127.0.0.1:443` (đổi bằng `EDR_API_GATEWAY_PUBLISH`) và đặt `gw_priority` cho mạng `ingress` để Gateway thấy IP nguồn `172.30.243.1`. Lệch so với 06.23: phiên hạn chế được đăng xuất (việc mở 6 của 06.23). Chưa đo Argon2id trên phần cứng lab.
