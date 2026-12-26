# 29: Xem tệp cách ly trên trang Máy

**What to build:** SOC Analyst mở một Máy và thấy các tệp Agent đang giữ trong khu cách ly: tên, đường dẫn cũ, mã băm, lý do và giờ cách ly. Xem [spec Phase 4](../spec.md), nhu cầu 63.

**Blocked by:** [25 · Nghiệm thu Đợt 2](25-nghiem-thu-dot-2.md), [26 · LLD loại trừ quét, chặn ứng dụng và tệp cách ly](26-lld-loai-tru-chan-ung-dung-cach-ly.md)

**Status:** ready-for-agent

- [ ] Danh sách dựng từ sự kiện cách ly. Sự kiện trùng hoặc tới ngược thứ tự ra cùng một danh sách, theo vị trí tin (LLD 9.4 mục 5).
- [ ] Sự kiện của Agent bản cũ, thiếu đường dẫn hay mã băm, vẫn hiện và ghi rõ thiếu gì.
- [ ] Lịch sử bảo vệ và cảnh báo của Phase 2 và 3 chạy như cũ.
- [ ] Tên và đường dẫn do Agent gửi hiện dưới dạng chữ thường, không chạy được mã trong trang.
- [ ] Máy chưa có bản kê nào thì trang nói danh sách có thể thiếu tệp cách ly trước đó.
- [ ] Phạm vi nhóm áp dụng như các phần khác của trang Máy.
