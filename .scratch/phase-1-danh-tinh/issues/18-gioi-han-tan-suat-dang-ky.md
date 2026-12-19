# 18: Giới hạn tần suất đăng ký

**What to build:** Agent Gateway giới hạn đăng ký mới theo IP và cho các bản cài đang chờ duyệt hỏi đúng nhịp khi nhiều Máy cùng đi qua một proxy. Xem [spec Phase 1](../spec.md), nhu cầu 13, Q39–Q40.

**Blocked by:** [16 · Phát hiện xung đột đăng ký](16-phat-hien-xung-dot-dang-ky.md)

**Status:** resolved

- [x] Mặc định từng bản Gateway cho phép 60 yêu cầu đăng ký mới mỗi phút trên một IP. Thử ngưỡng cấu hình khác, IP khác và cửa sổ thời gian tiếp theo.
- [x] Xen các lượt hỏi hợp lệ vào 61 lần đăng ký mới cùng IP trong một phút. Lần mới thứ 61 nhận RATE_LIMITED và RetryInfo. Không tạo danh tính hay mất lượt cho yêu cầu bị chặn.
- [x] Chỉ tách lượt hỏi khớp đúng hồ sơ đang chờ. Thử sai khoá, token và install_id. Lượt hỏi hợp lệ tuân nhịp riêng, không gia hạn hồ sơ và vẫn chịu giới hạn bảo vệ tổng thể theo thiết kế lab.
- [x] Agent giả lập tôn trọng thời gian chờ. Kiểm không lộ token trong log. Ghi riêng kết quả lab và phần cần đo ở R9 trước khi đặt ngưỡng dùng cho sản phẩm.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestEnrollmentRateDefault` (60 lượt mỗi IP, lượt mới thứ 61 nhận RATE_LIMITED và RetryInfo, lượt hỏi xen kẽ không bị tính, không cấp danh tính hay mất lượt), `TestEnrollmentRateSeparateBudgets` (ngưỡng cấu hình khác, IP khác, sai khoá/token/install_id tính là đăng ký mới, lượt hỏi chịu ngân sách tổng, log không chứa token), `TestEnrollmentPollAcrossGateways` và `TestEnrollWindow` (cửa sổ kế tiếp) đạt; Agent giả lập chờ theo RetryInfo (`TestEnrollRetryWaits`). Giá trị lab: `EDR_AGENT_GATEWAY_ENROLL_PER_IP_PER_MINUTE=60`, `EDR_AGENT_GATEWAY_ENROLL_TOTAL_PER_MINUTE=600`. Ngưỡng dùng cho sản phẩm còn chờ đo ở R9, đã ghi trong kế hoạch và hướng dẫn Phase 1.
