# 33: Xuất sự kiện ra CSV và JSON chạy nền

**What to build:** SOC Analyst xuất kết quả đang tìm ra tệp để phân tích ở công cụ khác, rời trang trong lúc chờ và tải tệp trong 24 giờ. Xem [spec Phase 3](../spec.md), nhu cầu 73 và 75, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 8, 10, 11.

**Blocked by:** [30 · Tìm sự kiện bằng câu truy vấn](30-tim-su-kien-bang-cau-truy-van.md)

**Status:** ready-for-agent

- [ ] SQL ở LLD 9.9 mục 8.2 đã chạy trên PostgreSQL thật trước khi viết mã.
- [ ] Bấm **Xuất** thì tạo việc chạy nền. Trang Tệp xuất hiện số sự kiện đã lấy, tệp tải được và giờ hết hạn; quá 24 giờ thì không tải được nữa.
- [ ] CSV có BOM, đúng các cột của LLD, ô công thức được chặn. JSON là mỗi dòng một sự kiện, đã bỏ trường nội bộ.
- [ ] Tệp có đúng các sự kiện mà câu đó tìm ra, mới nhất trước; sự kiện vào kho sau lúc tạo việc không có trong tệp.
- [ ] 100.000 sự kiện thì xuất xong; 100.001 thì việc hỏng với `EXPORT_TOO_LARGE`, không còn mảnh tệp nào.
- [ ] Event Search tự hỏi Agent Management phạm vi đang bị chặn, bằng chứng chỉ client riêng. Dữ liệu đang bị chặn không có trong tệp; không hỏi được thì việc chờ, không xuất thiếu kiểm tra.
- [ ] Dừng Event Search giữa chừng: bản khác làm tiếp, tệp đủ và không lặp dòng. Hai bản chạy cùng lúc không cùng làm một việc.
- [ ] Mỗi người một việc chưa xong, việc thứ hai trả 409 `EXPORT_IN_PROGRESS`. Read-only nhận 403; tải tệp của người khác nhận 404.
- [ ] Tạo việc và mỗi lần tải ghi `events.export`, `events.export_download` trước khi trả; ghi lỗi thì không trả.
