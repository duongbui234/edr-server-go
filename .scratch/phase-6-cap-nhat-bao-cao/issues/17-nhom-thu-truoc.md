# 17: Nhóm thử nhận trước, ổn thì tự ra mọi Máy

**What to build:** Administrator chọn một nhóm thử. Bản mới tới nhóm đó trước; 4 giờ sau khi Máy đầu tiên nạp xong mà không có gì bất thường thì tự ra mọi Máy. Khi khẩn cấp thì phát hành ngay kèm lý do. Xem [spec Phase 6](../spec.md), nhu cầu 33–35, 38.

**Blocked by:** [16 · Phát hành bộ nhận diện mã độc](16-phat-hanh-bo-nhan-dien.md)

**Status:** ready-for-agent

- [ ] Nhóm thử gồm cả nhóm con. Máy ngoài nhóm thử không nhận bản đang thử.
- [ ] Giờ thử tính từ Máy đầu tiên nạp xong, theo đồng hồ database, chỉnh được 1–72 giờ.
- [ ] Phát hành bản khác khi đang thử thì bản mới thay chỗ và tính giờ lại.
- [ ] Phát hành ngay bắt buộc có lý do, lý do nằm trong kiểm toán.
- [ ] Agent Management dừng qua lúc hết giờ thử: chạy lại thì chuyển đúng một lần.
