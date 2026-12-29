# 27: Dashboard: tình trạng bảo vệ và cài đặt Agent

**What to build:** Mở Dashboard là thấy bao nhiêu Máy đạt, không đạt, chưa biết, Agent đang ở phiên bản nào và nâng cấp tới đâu. Bấm vào số nào thì mở đúng danh sách của số đó. Xem [spec Phase 6](../spec.md), nhu cầu 57, 58, 62–64, 67.

**Blocked by:** [26 · Máy đạt, không đạt và chưa biết](26-may-dat-khong-dat-chua-biet.md)

**Status:** ready-for-agent

- [ ] Lọc theo nhóm Máy; mỗi khối ghi giờ của số liệu; tự làm mới mỗi phút.
- [ ] Số dòng của danh sách mở ra bằng đúng con số vừa bấm khi dữ liệu đứng yên.
- [ ] Dừng Agent Management: chỉ khối của nó báo lỗi, trang vẫn dùng được.
- [ ] Người bị giới hạn nhóm chỉ thấy số của nhóm mình.
- [ ] Đăng nhập xong vẫn vào trang Cảnh báo.
- [ ] Tự làm mới không kéo dài phiên của người đã bỏ máy.
