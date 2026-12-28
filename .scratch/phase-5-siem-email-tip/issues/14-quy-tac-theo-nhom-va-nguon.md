# 14: Quy tắc theo nhóm và nguồn cảnh báo

**What to build:** Administrator đặt quy tắc riêng cho nhóm Kế toán, gồm cả nhóm con. Cảnh báo bắt đầu ở Kho rồi lan sang Kế toán thì đội Kế toán được báo đúng lúc đó. Xem [spec Phase 5](../spec.md), nhu cầu 24, 25, 27, mục Email.

**Blocked by:** [13 · Email ngay khi có cảnh báo Nghiêm trọng](13-email-ngay-khi-nghiem-trong.md)

**Status:** resolved

- [x] Quy tắc chọn được một nhóm hoặc "Mọi nhóm", và chọn được nguồn cảnh báo.
- [x] Nhóm con tạo sau khi lưu quy tắc cũng khớp. Nhóm bị dời thì xét theo cây lúc nhận bản tin.
- [x] Cảnh báo Nghiêm trọng ở Kho rồi lan sang Kế toán: quy tắc của mỗi nhóm có đúng một email, vào lúc nó khớp.
- [x] Cảnh báo không gắn Máy chỉ khớp "Mọi nhóm".
- [x] Agent Management dừng: Alert Management vẫn nhận cảnh báo, quy tắc theo nhóm xét trên bản chép cây nhóm gần nhất, rồi xét lại sau lần đồng bộ kế (Đ13).
- [x] Nhóm mà quy tắc đang dùng bị xoá thì Console cho thấy, quy tắc không còn khớp và người nhận được một thư báo (Đ15).
- [x] Sửa, tắt và xoá được quy tắc. Sửa quy tắc không xét lại cảnh báo cũ cho tới khi có bản tin mới (Q34).
- [x] Hai Administrator cùng sửa: người lưu sau, dựa trên dữ liệu đã cũ, bị từ chối. Mỗi thay đổi có kiểm toán.

**Theo LLD đã duyệt (28/12/2026):**

- [x] RPC `GetGroupDirectory` ở Agent Management và bản chép cây ở Alert Management, đồng bộ mỗi 10 giây.
- [x] Không đồng bộ được cây quá 15 phút khi có quy tắc theo nhóm thì có cảnh báo hệ thống (Đ18).
- [x] Một quy tắc chọn được nhiều nguồn; tên quy tắc duy nhất; tối đa 100 quy tắc (Đ16).

## Comments

Bằng chứng, rà ở ticket 18 (28/12/2026): `test/integration/alertmanagement/email_groups_test.go`, `email_rules_test.go`, `email_intake_test.go` (sửa hay thêm quy tắc không xét lại cảnh báo cũ) và `email_end_to_end_test.go`; `web/console/tests/email-rules.spec.ts` (nhóm đã xoá, bản đã cũ).
