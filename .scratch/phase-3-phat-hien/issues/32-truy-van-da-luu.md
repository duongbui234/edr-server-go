# 32: Truy vấn đã lưu và chia sẻ

**What to build:** SOC Analyst lưu câu hay dùng, mở lại bằng một cú bấm và chia sẻ cho cả đội. Xem [spec Phase 3](../spec.md), nhu cầu 72, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 7, 10, 11.

**Blocked by:** [30 · Tìm sự kiện bằng câu truy vấn](30-tim-su-kien-bang-cau-truy-van.md)

**Status:** ready-for-agent

- [ ] SQL ở LLD 9.9 mục 7 đã chạy trên PostgreSQL thật trước khi viết mã.
- [ ] Administrator và SOC Analyst lưu, sửa, xoá được; Read-only chỉ xem và chạy truy vấn chia sẻ, gọi tuyến ghi nhận 403.
- [ ] Danh sách chia "Của tôi" và "Của đội". Mở một truy vấn thì điền câu, tính khoảng giờ lùi từ lúc mở và chạy.
- [ ] Chạy truy vấn chia sẻ dùng quyền của người chạy; người bị giới hạn nhóm Máy chỉ thấy sự kiện của nhóm mình.
- [ ] Truy vấn riêng của người khác trả `NOT_FOUND`, kể cả với Administrator. Truy vấn chia sẻ do chủ hoặc Administrator sửa, xoá.
- [ ] Hai người cùng sửa một truy vấn: người sau nhận 409 `SAVED_QUERY_CHANGED`, bản của người trước còn nguyên.
- [ ] Câu không dịch được thì không lưu được. Mỗi người tối đa 100 truy vấn, không trùng tên.
- [ ] Tạo, sửa, xoá, chia sẻ đều có bản ghi trên trang Kiểm toán.
