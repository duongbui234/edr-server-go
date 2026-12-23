# 17: IP kết nối của Máy trong chi tiết cảnh báo

**What to build:** SOC Analyst thấy IP mà Máy dùng để nối tới server. Xem [spec Phase 3](../spec.md), nhu cầu 59, [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 6.4 và việc mở 9. **PR này sửa thiết kế [06.1](../../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) nên chờ người dùng duyệt, không tự merge.**

**Blocked by:** [04 · Trang Cảnh báo: danh sách và chi tiết](04-trang-canh-bao-danh-sach-va-chi-tiet.md)

**Status:** ready-for-agent

- [ ] 06.1 mô tả IP lấy ở đâu, đi qua hợp đồng nào và thứ tự nâng cấp, trước khi có mã.
- [ ] IP do Agent Gateway ghi từ kết nối, không lấy từ dữ liệu Agent tự khai.
- [ ] Chi tiết cảnh báo và chi tiết Máy ghi rõ đây là "IP kết nối", vì sau NAT nó là IP của NAT.
- [ ] Agent Management nhận được bản tin trạng thái cũ chưa có trường này.
