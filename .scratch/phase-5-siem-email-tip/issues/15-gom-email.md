# 15: Gom email

**What to build:** Cảnh báo dưới mức Nghiêm trọng được gom thành một email cho mỗi quy tắc. Một đợt mã độc trên 200 Máy cũng không thành 200 thư. Xem [spec Phase 5](../spec.md), nhu cầu 30, 31, 34, mục Email.

**Blocked by:** [13 · Email ngay khi có cảnh báo Nghiêm trọng](13-email-ngay-khi-nghiem-trong.md)

**Status:** resolved

- [x] Cảnh báo dưới mức Nghiêm trọng gom 5 phút cho mỗi quy tắc. Chỉnh được từ 1 tới 5 phút.
- [x] 200 cảnh báo Nghiêm trọng trong một phút: mỗi người nhận 10 email gửi ngay của mỗi quy tắc, phần còn lại nằm trong email gom. Cộng lại đủ 200 cảnh báo (Đ22).
- [x] Cảnh báo đã đóng trước lúc gửi thì không nằm trong email gom. Không còn cảnh báo nào thì không gửi.
- [x] Mỗi cảnh báo trong email gom có liên kết riêng. Một thư liệt kê tối đa 100 cảnh báo, phần còn lại đếm theo mức (Đ23).
- [x] Email gom theo cùng quy tắc nội dung ở ticket 13: không IP, tài khoản, đường dẫn, mã băm.
- [x] Giết Alert Management, rồi Integration Service, giữa cửa sổ gom: không sót cảnh báo nào.

**Theo LLD đã duyệt (28/12/2026):**

- [x] Trần đếm theo (quy tắc, người nhận), tính bằng thư chứ không bằng cảnh báo (Đ22).
- [x] Cảnh báo đang chờ gom mà tăng lên Nghiêm trọng thì đi ngay khi còn dưới trần (Đ19).

## Comments

Bằng chứng, rà ở ticket 18 (28/12/2026): `test/integration/integrationservice/email_send_test.go`, `email_delivery_test.go`, `email_failure_test.go`, `email_process_test.go`, `test/integration/alertmanagement/email_process_test.go` (giết Alert Management và Integration Service) và unit test nội dung thư.
