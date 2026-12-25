# 38: Nhập danh sách IoC từ tệp CSV

**What to build:** SOC Analyst nhận một tệp mã băm và IP xấu, kiểm trước, biết dòng nào sai và vì sao, rồi nhập vào một danh sách có tên. Ticket này chưa đối chiếu với sự kiện. Xem [spec Phase 3](../spec.md), nhu cầu 76–78 và 82, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 3.1–3.3, 7, 8, 12.

**Blocked by:** Không

**Status:** ready-for-agent

- [ ] 06.17 đã được review độc lập trước khi viết mã; điểm nào phải đổi thì sửa 06.17 và báo người dùng.
- [ ] Tài liệu ở 06.17 mục 12 đã sửa trước khi viết mã.
- [ ] SQL ở 06.17 mục 3.3 và 3.4 đã chạy trên PostgreSQL thật, gồm tên hai ràng buộc cũ mà migration phải bỏ.
- [ ] Đọc được hai dấu tách, có hoặc không có BOM, ô có nháy; cột lạ được liệt kê. Bộ đọc có fuzz và không treo với tệp hỏng.
- [ ] **Kiểm tệp** không ghi gì. Có dòng sai thì không nhập dòng nào, trả 100 lỗi đầu kèm số dòng, cột, lý do và tổng số lỗi.
- [ ] IP nội bộ, mã băm của tệp rỗng, dải IP, tên miền và URL là dòng sai. Dòng trùng và dòng hết hạn không làm từ chối tệp, có đếm trong kết quả.
- [ ] Tệp đúng thì hiện số thêm, giữ, bỏ trước khi nhập. Bỏ quá nửa danh sách thì phải gõ lại tên danh sách.
- [ ] Nhập lại cùng tên thì thay trọn danh sách. Lỗi ở bất kỳ bước nào thì danh sách cũ còn nguyên.
- [ ] Hai người cùng nhập một danh sách: người sau nhận 409 `IOC_LIST_CHANGED`. Quá 50.000 IoC đang hiệu lực: từ chối với `IOC_LIMIT`.
- [ ] IoC không ghi hạn thì hết hạn sau 90 ngày. Trang IoC lọc được theo danh sách, loại, tình trạng và giá trị.
- [ ] Read-only xem được, không có nút sửa và gọi tuyến ghi nhận 403. Mỗi lần nhập có bản ghi `ioc.import`.
- [ ] Luật hệ thống "Đối chiếu IoC" đã được tạo; chưa có luật này thì nhập trả 503 `IOC_NOT_READY`. Luật lọc và luật đếm chạy như cũ.
