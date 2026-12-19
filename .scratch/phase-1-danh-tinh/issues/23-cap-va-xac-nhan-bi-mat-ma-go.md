# 23: Cấp và xác nhận bí mật mã gỡ

**What to build:** Agent đã chứng minh giữ khoá riêng nhận bí mật mã gỡ của mình qua phiên mTLS và xác nhận sau khi lưu an toàn. Người quản trị chỉ thấy trạng thái trên chi tiết Máy. Xem [spec Phase 1](../spec.md), nhu cầu 16–17, 28, Q15, Q24, Q37, Q41 và ca 12.

**Blocked by:** [15 · Danh sách và chi tiết Máy](15-danh-sach-va-chi-tiet-may.md), [19 · Xác thực bản cài và phát hiện nhân bản](19-xac-thuc-ban-cai-va-phat-hien-nhan-ban.md)

**Status:** resolved

- [x] Kiểm Enroll lần đầu, bản lưu và mọi lần gửi lại đều để trống uninstall_secret, giữ số trường 4. Phát lại CSR thiếu khoá riêng không nhận được bí mật. Dùng danh tính đã xác thực để chọn bí mật.
- [x] Chỉ chuyển sau khi chấp nhận phiên và Hello báo có hỗ trợ. Agent Phase 0 vẫn gửi lô và nhận Ack, console báo “Chưa hỗ trợ mã gỡ”. Nâng cấp chính Agent đó thì cấp bổ sung trên cùng danh tính.
- [x] Ngắt trước khi lưu và sau khi lưu nhưng mất xác nhận. Phiên hợp lệ tiếp theo có hỗ trợ nhận lại cùng bí mật. Agent đã lưu xác nhận lại, không gọi Enroll hay trừ thêm lượt. Kiểm xác nhận lưu độc lập với Ack telemetry.
- [x] Khi server đã nhận xác nhận, hiển thị đã lưu và dừng gửi. Agent báo mất sau xác nhận thì hiện “Cần xử lý”, không tự cấp lại. Khởi tạo lại thuộc việc 4.3.
- [x] Kiểm lỗi ghi kiểm toán chặn cấp bí mật. Không lộ giá trị qua console, API quản trị, log hoặc kiểm toán. Kiểm tương thích hợp đồng với Agent cũ và đồng bộ protobuf, LLD, lab mTLS, mã sinh.
- [x] Đổi giữa hai Máy có trạng thái lưu khác nhau. Trạng thái mã gỡ trong ngăn bên phải thuộc đúng Agent hiện hành của Máy đang chọn, kể cả khi phản hồi đến sai thứ tự.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestUninstallSecretOverMTLS` (Agent cũ không báo hỗ trợ vẫn gửi lô và nhận Ack, trạng thái chưa hỗ trợ; ngắt trước khi lưu nhận lại cùng bí mật; đã xác nhận thì dừng gửi; báo mất sau xác nhận thành cần xử lý, không tự cấp lại), `TestUninstallSecretSimulatorPersists` (nâng cấp chính Agent đó, cấp trên cùng danh tính, không gọi Enroll hay trừ lượt), `TestUninstallSecretSessionAuthority`, `TestUninstallSecretAuditFailureDefersDelivery` và `TestUninstallSecretNeverLeaksToAuditOrLogs` (không có bí mật ở dạng hex hay base64 trong mọi cột audit và log hai service) đạt; Enroll và mọi lần gửi lại để trống trường 4 (`TestConcurrentEnrollRetriesIssueOnce`, `TestEnrollRetriesAfterLostResponse`). Console: `machines.spec.ts` kiểm “Chưa hỗ trợ mã gỡ”, “Cần xử lý” và đổi Máy khi phản hồi sai thứ tự; `phase1.spec.ts` bước 11 và ca 12 trên lab thật. Khởi tạo lại thuộc việc 4.3.
