# 29: Cột tìm kiếm trong kho sự kiện

**What to build:** Câu tìm theo dòng lệnh, tên tiến trình, đường dẫn, IP đích hay PID chạy đủ nhanh trên nhiều ngày dữ liệu, và các luật phát hiện đang có cho kết quả như cũ. Ticket này dọn đường cho cả đợt: tách tám trường hay tìm thành cột riêng, chưa đổi trang nào. Xem [spec Phase 3](../spec.md), nhu cầu 71 và 75, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 3, 14.

**Blocked by:** Không

**Status:** resolved

- [x] LLD 9.9 đã được review độc lập trước khi viết mã; điểm nào phải đổi thì sửa LLD và báo người dùng.
- [x] Tài liệu ở LLD 9.9 mục 14 đã sửa trước khi viết mã. Phần hợp đồng Agent (06.1 và các bản chép của nó) để ticket 36 sửa cùng mã.
- [x] Migration của kho chạy lại được nhiều lần; sự kiện ghi trước migration vẫn tìm được, kết quả như sau migration.
- [x] Cùng một câu trên cùng dữ liệu, đọc cột và đọc JSON cho kết quả giống nhau từng dòng, gồm trường vắng, rỗng và sai kiểu.
- [x] Sự kiện có JSON cụt hoặc sai kiểu vẫn ghi được vào kho.
- [ ] Mọi test và ca lab của luật lọc, luật đếm vẫn đạt, không phải sửa kết quả mong đợi.
- [x] Tìm một dòng lệnh trong 24 giờ dữ liệu mẫu xong dưới 1 giây; số đo dung lượng và thời gian ghi được chép lại vào LLD nếu khác.

## Comments

**24/12/2026** Đã làm xong trên nhánh `phase3/dot-5-ticket-29`. Bằng chứng:

- Review LLD 9.9 độc lập: 2 lỗi chặn (câu quét thiếu cột mới; câu đếm quá 30 giây trên khoảng dài) và 10 điểm nên sửa, đã sửa LLD trước khi viết mã, không đổi quyết định đã duyệt.
- `TestSearchColumnsReadLikeTheJSON`: cột cho đúng giá trị như đọc JSON (đủ, vắng, rỗng, sai kiểu, JSON cụt), cả dòng ghi trước migration; migration chạy lại được.
- `TestScanUsesEverySearchColumn`: tám trường làm điều kiện, trường gộp và trường đếm. Test này bắt thêm một lỗi: bí danh `file_path` của câu mô tả kết quả che cột `file_path`.
- Test tích hợp của luật, đếm, động cơ phát hiện, kho và Event Search đạt, không sửa kết quả mong đợi. Ô "ca lab" đánh dấu khi CI của PR Đợt 5 xanh.
- Đo trên 17,28 triệu sự kiện: tìm dòng lệnh 0,34–0,51 giây; số đo ở LLD 9.9 mục 3.
