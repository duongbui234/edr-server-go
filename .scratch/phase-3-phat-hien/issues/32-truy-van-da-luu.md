# 32: Truy vấn đã lưu và chia sẻ

**What to build:** SOC Analyst lưu câu hay dùng, mở lại bằng một cú bấm và chia sẻ cho cả đội. Xem [spec Phase 3](../spec.md), nhu cầu 72, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 7, 10, 11.

**Blocked by:** [30 · Tìm sự kiện bằng câu truy vấn](30-tim-su-kien-bang-cau-truy-van.md)

**Status:** resolved

- [x] SQL ở LLD 9.9 mục 7 đã chạy trên PostgreSQL thật trước khi viết mã.
- [x] Administrator và SOC Analyst lưu, sửa, xoá được; Read-only chỉ xem và chạy truy vấn chia sẻ, gọi tuyến ghi nhận 403.
- [x] Danh sách chia "Của tôi" và "Của đội". Mở một truy vấn thì điền câu, tính khoảng giờ lùi từ lúc mở và chạy.
- [x] Chạy truy vấn chia sẻ dùng quyền của người chạy; người bị giới hạn nhóm Máy chỉ thấy sự kiện của nhóm mình.
- [x] Truy vấn riêng của người khác trả `NOT_FOUND`, kể cả với Administrator. Truy vấn chia sẻ do chủ hoặc Administrator sửa, xoá.
- [x] Hai người cùng sửa một truy vấn: người sau nhận 409 `SAVED_QUERY_CHANGED`, bản của người trước còn nguyên.
- [x] Câu không dịch được thì không lưu được. Mỗi người tối đa 100 truy vấn, không trùng tên.
- [x] Tạo, sửa, xoá, chia sẻ đều có bản ghi trên trang Kiểm toán.

## Comments

24/12/2026, xong trên nhánh `phase3/dot-5-ticket-32`. Bằng chứng theo từng dòng:

1. SQL mục 7 chạy trên PostgreSQL 16.16 dùng một lần: bảng, hai index, quyền của role runtime, ràng buộc, tên không trùng kể cả chữ hoa có dấu.
2. `TestEventSearchSavedQueries` (Read-only bị `PermissionDenied`), `TestSavedQueryRoutePermissions` (bảng quyền), `TestSavedQueryRoutesTranslateErrors` (403), `events.spec` (Read-only không có nút Lưu, Sửa, Xoá).
3. `events.spec` "lưu câu đang xem…": hai phần "Của tôi", "Của đội"; mở truy vấn thì điền câu, `to - from` đúng độ dài đã lưu, bỏ bộ lọc cũ.
4. Mở truy vấn chỉ gửi câu và khoảng giờ tới `POST /events/search`, nên phạm vi nhóm là của người chạy (đã kiểm ở `TestEventSearchSearchesByQuery`). Truy vấn đã lưu không giữ phạm vi.
5. `TestEventSearchSavedQueries`.
6. `TestEventSearchSavedQueries`: `Aborted SAVED_QUERY_CHANGED`, nội dung của người trước còn nguyên.
7. `TestEventSearchSavedQueryRejects`, `TestEventSearchSavedQueryLimit` (tám yêu cầu đồng thời ở chỗ thứ 100, một lọt).
8. `TestEventSearchSavedQueries`, `TestEventSearchSavedQueryNeedsAudit`. Bản ghi tới trang Kiểm toán qua trigger `audit_outbox` có sẵn; kiểm trên lab ở ticket 37.

