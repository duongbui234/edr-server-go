# 38: Nhập danh sách IoC từ tệp CSV

**What to build:** SOC Analyst nhận một tệp mã băm và IP xấu, kiểm trước, biết dòng nào sai và vì sao, rồi nhập vào một danh sách có tên. Ticket này chưa đối chiếu với sự kiện. Xem [spec Phase 3](../spec.md), nhu cầu 76–78 và 82, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 3.1–3.3, 7, 8, 12.

**Blocked by:** Không

**Status:** resolved

- [x] 06.17 đã được review độc lập trước khi viết mã; điểm nào phải đổi thì sửa 06.17 và báo người dùng.
- [x] Tài liệu ở 06.17 mục 12 đã sửa trước khi viết mã.
- [x] SQL ở 06.17 mục 3.3 và 3.4 đã chạy trên PostgreSQL thật, gồm tên hai ràng buộc cũ mà migration phải bỏ.
- [x] Đọc được hai dấu tách, có hoặc không có BOM, ô có nháy; cột lạ được liệt kê. Bộ đọc có fuzz và không treo với tệp hỏng.
- [x] **Kiểm tệp** không ghi gì. Có dòng sai thì không nhập dòng nào, trả 100 lỗi đầu kèm số dòng, cột, lý do và tổng số lỗi.
- [x] IP nội bộ, mã băm của tệp rỗng, dải IP, tên miền và URL là dòng sai. Dòng trùng và dòng hết hạn không làm từ chối tệp, có đếm trong kết quả.
- [x] Tệp đúng thì hiện số thêm, giữ, bỏ trước khi nhập. Bỏ quá nửa danh sách thì phải gõ lại tên danh sách.
- [x] Nhập lại cùng tên thì thay trọn danh sách. Lỗi ở bất kỳ bước nào thì danh sách cũ còn nguyên.
- [x] Hai người cùng nhập một danh sách: người sau nhận 409 `IOC_LIST_CHANGED`. Quá 50.000 IoC đang hiệu lực: từ chối với `IOC_LIMIT`.
- [x] IoC không ghi hạn thì hết hạn sau 90 ngày. Trang IoC lọc được theo danh sách, loại, tình trạng và giá trị.
- [x] Read-only xem được, không có nút sửa và gọi tuyến ghi nhận 403. Mỗi lần nhập có bản ghi `ioc.import`.
- [x] Luật hệ thống "Đối chiếu IoC" đã được tạo; chưa có luật này thì nhập trả 503 `IOC_NOT_READY`. Luật lọc và luật đếm chạy như cũ.

## Comments

**24/12/2026 · review 06.17 trước khi viết mã.** Một agent độc lập đối chiếu 06.17 với mã của Detection engine. Đã sửa 06.17 (dòng **Thay đổi 24/12/2026** thứ ba) và các tài liệu ở mục 12 của nó. Điểm đổi quyết định đã duyệt: Đ8, không bỏ kết quả đầu của mỗi cảnh báo IoC (06.17 việc mở 3, chờ người dùng xem ở PR Đợt 6). Điểm giữ nguyên dù review nêu: không tự quét đoạn tạm dừng (Q14). SQL của PostgreSQL ở mục 3.3 và 3.4 kiểm bằng test tích hợp của ticket này.

**24/12/2026 · bằng chứng theo nhóm ô.**

1. Review và tài liệu: commit `e32561a`, trước khi viết mã.
2. SQL mục 3.3 và 3.4 (phần nhập): test tích hợp `test/integration/detectionengine/ioc_test.go` chạy migration `00006_ioc.sql` và việc đối chiếu lùi trên PostgreSQL 16; `Down` rồi `Up` lại chạy được trên database dùng một lần. SQL của thu hồi, loại trừ, xoá là ticket 39.
3. Bộ đọc CSV: `TestParseIocFile*` và `FuzzParseIocFile` (chạy 90 giây).
4. Kiểm và nhập: `TestIocImport*`, `TestIocEntriesAreFilteredAndPaged`, `TestIocAccessAndArguments`; tuyến REST ở `internal/apigateway/ioc_test.go`; trang ở `web/console/tests/ioc.spec.ts`.
5. Luật hệ thống: `TestIocImportNeedsTheSeededRule`, `TestIocRuleRunsInItsOwnLane`; toàn bộ test tích hợp của Detection engine đạt. Ticket này chỉ dời mốc của luật IoC, chưa đối chiếu sự kiện (ticket 40 và 42).

**25/12/2026 · đã chốt** (người dùng, 25/12/2026): giữ điểm bổ sung cho Đ8, kết quả đầu của mỗi cảnh báo IoC không bao giờ bị bỏ (06.17 mục 5.4, việc mở 3).
