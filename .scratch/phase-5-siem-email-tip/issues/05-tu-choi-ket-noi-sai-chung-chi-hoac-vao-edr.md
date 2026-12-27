# 05: Từ chối kết nối sai chứng chỉ hoặc trỏ vào EDR Server

**What to build:** Administrator khai một SIEM có chứng chỉ sai thì kết nối bị từ chối và Console nói đúng sai ở đâu. Địa chỉ trỏ vào chính EDR Server cũng bị từ chối, kể cả khi tên miền đổi IP sau lúc lưu. Xem [spec Phase 5](../spec.md), nhu cầu 4, 8, mục Kết nối ra ngoài.

**Blocked by:** [04 · Khai SIEM và gửi bản thử](04-khai-siem-va-gui-ban-thu.md)

**Status:** ready-for-agent

- [ ] CA sai, tên máy sai, chứng chỉ hết hạn: mỗi ca bị từ chối với một lý do riêng trên Console.
- [ ] Không có lựa chọn nào bỏ kiểm chứng chỉ, trên Console, API hay biến môi trường.
- [ ] `127.0.0.1`, `169.254.169.254`, `postgres` và dạng IPv6 của loopback, link-local, IPv4 lồng trong IPv6 đều bị từ chối.
- [ ] Tên miền đổi sang các IP đó sau khi lưu: không có kết nối nào tới đích. Bài thử xem ở phía đích, không chỉ xem lỗi trả về.
- [ ] Tên miền trả về nhiều IP, trong đó có một IP bị chặn: không nối tới IP bị chặn.
- [ ] IP nội bộ của tổ chức vẫn nối được.
- [ ] Phần kiểm này nằm ở một chỗ, để SMTP và TAXII dùng lại mà không viết thêm luật.
- [ ] Địa chỉ IPv6 có vùng (`::1%lo`, `::ffff:127.0.0.1%lo`) bị từ chối cả lúc lưu lẫn lúc nối (06.22 mục 4.2).
