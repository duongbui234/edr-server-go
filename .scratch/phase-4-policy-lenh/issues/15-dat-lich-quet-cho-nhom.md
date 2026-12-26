# 15: Đặt lịch quét cho một nhóm

**What to build:** Administrator đặt lịch quét cho nhóm Kế toán gồm loại quét, ngày trong tuần và giờ. Nhóm con kế thừa hoặc thay bằng lịch riêng, và Console cho biết giá trị đang có hiệu lực đến từ nhóm nào. Ticket này chưa gửi lịch xuống Agent. Xem [spec Phase 4](../spec.md), nhu cầu 40, 43, 44, 47, 48, 50, 55, 56.

**Blocked by:** [14 · Cây nhóm](14-cay-nhom.md)

**Status:** ready-for-agent

- [ ] Trước khi lưu, Console hiện số nhóm và số Máy bị ảnh hưởng. Lưu xong là có hiệu lực ngay, không có bước phát hành.
- [ ] Mỗi lần lưu tạo một phiên bản. Người lưu sau với số phiên bản cũ bị từ chối và được báo ai vừa sửa.
- [ ] Nhóm con có lịch riêng thì thay trọn lịch của cha. Bỏ lịch riêng thì trở lại kế thừa.
- [ ] Đặt được "không quét" ở nhóm con, khác với chưa đặt gì.
- [ ] Nhóm gốc bắt đầu với policy trống.
- [ ] SOC Analyst và Read-only xem được, không sửa được. Mỗi lần lưu có bản ghi kiểm toán.
- [ ] Phép tính policy đích có unit test cho cây 5 tầng.
