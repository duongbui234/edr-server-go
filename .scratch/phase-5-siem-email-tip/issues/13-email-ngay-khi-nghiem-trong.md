# 13: Email ngay khi có cảnh báo Nghiêm trọng

**What to build:** Administrator tạo một quy tắc với mức độ tối thiểu và người nhận. KT-05 có cảnh báo Nghiêm trọng, và trong một phút đội trực nhận được thư có liên kết mở đúng cảnh báo đó. Quy tắc ở ticket này áp cho mọi nhóm và mọi nguồn; email cho các mức khác làm ở ticket 15. Xem [spec Phase 5](../spec.md), nhu cầu 24, 26, 28, 29, 32, 33, mục Email.

**Blocked by:** [12 · Khai máy chủ email và gửi thử](12-khai-may-chu-email-va-gui-thu.md)

**Status:** resolved

- [x] Quy tắc có tên, mức độ tối thiểu và 1–20 địa chỉ. Địa chỉ sai hoặc địa chỉ thứ 21 bị báo ngay tại ô nhập.
- [x] Quy tắc được xét ở mọi bản tin, và email được xếp hàng trong cùng giao dịch nhận bản tin đó.
- [x] Integration Service dừng: Alert Management vẫn nhận cảnh báo. Chạy lại thì email được gửi.
- [x] Mỗi cặp quy tắc và cảnh báo chỉ có một email. Cảnh báo tăng số lần, hoặc bản tin tới hai lần, thì không có email thứ hai.
- [x] Cảnh báo mức Cao sau đó tăng lên Nghiêm trọng thì có một email vào lúc tăng.
- [x] Quy tắc mới chỉ xét bản tin tới sau lúc lưu.
- [x] Email có tên luật, mức độ, tên Máy, nhóm, số lần, giờ và liên kết. Chỉ có chữ thường, không có HTML.
- [x] Không có IP, tài khoản, đường dẫn hay mã băm, kể cả trong thư về cảnh báo IoC.
- [x] Tên luật hay tên Máy có ký tự xuống dòng không thêm được tiêu đề thư hay người nhận.
- [x] Liên kết mở đúng cảnh báo. Người chưa đăng nhập thì đăng nhập xong được đưa tới đúng cảnh báo đó; hiện Console luôn đưa về danh sách Cảnh báo. Địa chỉ quay lại chỉ nhận đường dẫn trong Console.
- [x] SOC Analyst, Read-only và Administrator bị giới hạn nhóm không xem và không sửa được quy tắc và người nhận (Đ30). Mỗi lần tạo quy tắc có kiểm toán.
- [x] Có số đo từ lúc bản tin lên topic tới lúc thư vào hộp thư giả lập.

**Theo LLD đã duyệt (28/12/2026):**

- [x] Hàng chờ là dòng `email_match`, giao bằng `DeliverEmailMatches` qua mTLS; chứng chỉ client mới cho Alert Management (Đ14).
- [x] Đối soát mỗi 5 phút phần khớp 24 giờ gần nhất; khôi phục database một bên thì không email nào mất mà không có dòng (Đ14, Đ28).
- [x] Mỗi người nhận một thư riêng (Đ24). Thư liệt kê mọi Máy và nhóm của cảnh báo (Đ37).
- [x] Lỗi khi xét quy tắc không làm mất và không làm kẹt cảnh báo (Đ17).
- [x] Đường lùi và thứ tự nâng cấp theo 06.19 mục 25: Identity & Access lên trước API Gateway.

## Comments

Bằng chứng, rà ở ticket 18 (28/12/2026): test tích hợp `test/integration/alertmanagement/email_*_test.go` và `test/integration/integrationservice/email_*_test.go`; unit test nội dung và thư ở `internal/integrationservice/email`; `web/console/tests/email-rules.spec.ts` (lỗi tại ô nhập) và ca Email của `phase5.spec.ts` (liên kết, đăng nhập rồi về đúng cảnh báo, ba vai trò); `lab-smoke` (thư của KT-05, độ trễ); `scripts/lab-upgrade-phase5-dot2.sh` (quy tắc mới không gửi cảnh báo cũ, đường lùi, thứ tự nâng cấp).
