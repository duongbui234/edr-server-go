# 32: Tải báo cáo ra PDF và CSV

**What to build:** SOC Analyst tải PDF để nộp và CSV để tính tiếp. Màn hình, PDF và CSV có cùng số vì dựng từ cùng một bản số liệu. Xem [spec Phase 6](../spec.md), nhu cầu 70, 76.

**Blocked by:** [31 · Tạo báo cáo tình trạng bảo vệ và xem trên màn hình](31-bao-cao-tinh-trang-bao-ve.md)

**Status:** ready-for-agent

- [ ] PDF hiện đúng tiếng Việt và không tải gì từ mạng.
- [ ] Ô CSV bắt đầu bằng ký tự công thức bị vô hiệu hoá. Tên Máy có ký tự điều khiển không làm hỏng tệp.
- [ ] Báo cáo 10.000 Máy xong trong 60 giây; có số đo bộ nhớ.
- [ ] Read-only gọi thẳng tuyến tải thì bị từ chối dù biết ID. Mỗi lần tải có kiểm toán.
