# 29: Cột tìm kiếm trong kho sự kiện

**What to build:** Câu tìm theo dòng lệnh, tên tiến trình, đường dẫn, IP đích hay PID chạy đủ nhanh trên nhiều ngày dữ liệu, và các luật phát hiện đang có cho kết quả như cũ. Ticket này dọn đường cho cả đợt: tách tám trường hay tìm thành cột riêng, chưa đổi trang nào. Xem [spec Phase 3](../spec.md), nhu cầu 71 và 75, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 3, 14.

**Blocked by:** Không

**Status:** ready-for-agent

- [ ] LLD 9.9 đã được review độc lập trước khi viết mã; điểm nào phải đổi thì sửa LLD và báo người dùng.
- [ ] Tài liệu ở LLD 9.9 mục 14 đã sửa trước khi viết mã. Phần hợp đồng Agent (06.1 và các bản chép của nó) để ticket 36 sửa cùng mã.
- [ ] Migration của kho chạy lại được nhiều lần; sự kiện ghi trước migration vẫn tìm được, kết quả như sau migration.
- [ ] Cùng một câu trên cùng dữ liệu, đọc cột và đọc JSON cho kết quả giống nhau từng dòng, gồm trường vắng, rỗng và sai kiểu.
- [ ] Sự kiện có JSON cụt hoặc sai kiểu vẫn ghi được vào kho.
- [ ] Mọi test và ca lab của luật lọc, luật đếm vẫn đạt, không phải sửa kết quả mong đợi.
- [ ] Tìm một dòng lệnh trong 24 giờ dữ liệu mẫu xong dưới 1 giây; số đo dung lượng và thời gian ghi được chép lại vào LLD nếu khác.
