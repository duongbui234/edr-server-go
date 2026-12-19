# Viết API Gateway bằng Go cho Phase 1

Status: accepted (19/12/2026, vòng 1 Phase 1, Q2)

Web Console cần một đường vào HTTPS cho các thao tác quản trị. Theo [04.3 mục 9.8](../03-kien-truc-backend-ban-01-04.html), Identity & Access giữ bảng quyền và kiểm phiên ở mỗi yêu cầu cần đăng nhập. API Gateway lấy IP từ kết nối tin cậy, loại bỏ thông tin nhận dạng do trình duyệt tự khai và chỉ chuyển yêu cầu khi `Check` cho phép. Nơi sở hữu dữ liệu kiểm phạm vi nhóm trên đối tượng thực tế.

Chọn viết `edr-api-gateway` bằng Go theo [ADR 0001](0001-mot-go-module-ranh-gioi-container-do-linter-ep.md) để dùng lại nền tảng chạy và kiểm thử của backend. Envoy và Traefik cũng có thể hỏi Identity & Access trước khi chuyển tiếp. Với lựa chọn tự viết, đội backend chịu trách nhiệm bảo trì đường HTTPS, định tuyến và kiểm thử việc chuyển đúng danh tính cho từng yêu cầu.

Quyết định này áp dụng cho [kế hoạch Phase 1](../04-ke-hoach-trien-khai-backend-va-console.md). Người dùng duyệt thiết kế ngày 19/12/2026. 04.3 v0.8 mục 17 ghi quyết định ở việc mở 15.
