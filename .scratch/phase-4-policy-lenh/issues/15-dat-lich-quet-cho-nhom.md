# 15: Đặt lịch quét cho một nhóm

**What to build:** Administrator đặt lịch quét cho nhóm Kế toán gồm loại quét, ngày trong tuần và giờ. Nhóm con kế thừa hoặc thay bằng lịch riêng, và Console cho biết giá trị đang có hiệu lực đến từ nhóm nào. Ticket này chưa gửi lịch xuống Agent. Xem [spec Phase 4](../spec.md), nhu cầu 40, 43, 44, 47, 48, 50, 55, 56. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 20.3, 23.2, 23.3, 25, 26, và bước 2 ở mục 31.

**Blocked by:** [14 · Cây nhóm](14-cay-nhom.md)

**Status:** ready-for-agent

- [ ] Trước khi lưu, Console hỏi xác nhận kèm số nhóm, số Máy bị ảnh hưởng và số Máy có Agent chưa hỗ trợ. Lưu xong là có hiệu lực ngay, không có bước phát hành.
- [ ] Xem trước (`dry_run`) không ghi gì, kể cả kiểm toán. Có thêm Máy đăng ký giữa lúc xem và lúc lưu thì vẫn lưu được.
- [ ] Mỗi lần lưu tạo một phiên bản. Người lưu sau với số phiên bản cũ bị từ chối và được báo ai vừa sửa; phần đang nhập còn nguyên. Lưu mà không đổi gì thì không tạo phiên bản.
- [ ] Nhóm con có lịch riêng thì thay trọn lịch của cha. Bỏ lịch riêng thì trở lại kế thừa.
- [ ] Đặt được "không quét" ở nhóm con, khác với chưa đặt gì.
- [ ] Nhóm gốc bắt đầu với policy trống.
- [ ] SOC Analyst và Read-only xem được, không sửa được. Administrator giới hạn nhóm cũng không sửa được (Đ13). Mỗi lần lưu có bản ghi kiểm toán; không ghi được kiểm toán thì không lưu.
- [ ] Giá trị lấy từ một nhóm ngoài phạm vi người xem thì vẫn hiện, còn nguồn chỉ ghi là một nhóm phía trên ngoài phạm vi, không lộ tên.
- [ ] Phép tính policy đích có unit test cho cây 5 tầng, và cho cây ngẫu nhiên qua nhiều lần lưu. "Không quét" và chưa nhóm nào đặt ra cùng một chuỗi băm.
