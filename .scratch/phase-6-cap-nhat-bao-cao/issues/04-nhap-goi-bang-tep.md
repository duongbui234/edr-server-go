# 04: Nhập gói bằng tệp

**What to build:** Administrator chọn một tệp gói, thấy tiến độ, và vài giây sau gói nằm trong kho. Gói không đúng thì bị từ chối kèm lý do ngay sau phần đầu tiên. Agent giả lập tải gói vừa nhập qua cổng Agent và kiểm được. Xem [spec Phase 6](../spec.md), nhu cầu 1–6, 8, 13, 14, mục Gói và chữ ký số.

**Blocked by:** [02 · Công cụ đóng gói và ký](02-cong-cu-ky-goi.md), [03 · Trang Gói cập nhật](03-trang-goi-cap-nhat.md)

**Status:** ready-for-agent

- [ ] Trước khi gửi hết tệp đã thấy loại gói, phiên bản, giờ phát hành, cỡ. Huỷ được giữa chừng.
- [ ] Gói bị sửa, ký bằng khoá lạ, sai loại, sai cỡ, cần server mới hơn: mỗi ca một lý do riêng trên Console, có kiểm toán, kho không đổi.
- [ ] Nhập lại đúng gói đang có thì báo đã có và không sinh bản thứ hai.
- [ ] Cùng số phiên bản mà nội dung khác thì bị từ chối, kể cả khi bản cũ đã xoá.
- [ ] Quá số gói cho phép của một loại thì được nhắc xoá bớt.
- [ ] Gói chỉ tải được từ phía Agent sau khi đã kiểm xong toàn bộ.
- [ ] API Gateway không giữ trọn tệp trong bộ nhớ và không ghi ra đĩa. Có số đo bộ nhớ khi nhập gói 1 GB.
- [ ] Update Service dừng thì Agent vẫn tải được gói đã có.
- [ ] SOC Analyst, Read-only và Administrator bị giới hạn nhóm gọi thẳng API thì bị từ chối, có kiểm toán.
- [ ] `lab-smoke` chuyển sang gói tự ký, bỏ gói giả `0.0.0-lab`.
