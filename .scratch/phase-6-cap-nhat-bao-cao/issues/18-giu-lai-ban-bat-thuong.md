# 18: Giữ lại bản bất thường và nhắc khi quá lâu không có bản mới

**What to build:** Nhóm thử có dấu hiệu xấu thì bản mới dừng ở đó và SOC được báo. Quá 7 ngày không ai nhập bản mới cũng được báo. Xem [spec Phase 6](../spec.md), nhu cầu 36, 42, ca bắt buộc của bộ nhận diện.

**Blocked by:** [17 · Nhóm thử nhận trước, ổn thì tự ra mọi Máy](17-nhom-thu-truoc.md)

**Status:** ready-for-agent

- [ ] Giữ lại khi 24 giờ chưa Máy nào nạp, có Máy nạp lỗi, hoặc nhóm thử có quá 10 tệp bị cách ly trong thời gian thử. Trang nói rõ lý do.
- [ ] Không Máy nào ngoài nhóm thử nhận bản bị giữ. Administrator cho đi tiếp hoặc bỏ.
- [ ] Một cảnh báo hệ thống cho mỗi lần giữ, mức Trung bình.
- [ ] Nhắc 7 ngày chỉ tính sau lần nhập đầu tiên, không nhắc lặp mỗi giờ.
