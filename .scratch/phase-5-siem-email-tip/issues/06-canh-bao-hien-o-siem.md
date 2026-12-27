# 06: Cảnh báo của KT-05 hiện ở SIEM

**What to build:** Administrator bật SIEM. KT-05 gây cảnh báo và vài giây sau SOC Analyst tìm thấy dòng đó ở bộ nhận, có `AlertID` để mở đúng cảnh báo trên Console. Xem [spec Phase 5](../spec.md), nhu cầu 9–16, 22, mục SIEM.

**Blocked by:** [02 · Dòng CEF có tên Máy và giá trị IoC](02-dong-cef-co-ten-may-va-gia-tri-ioc.md), [04 · Khai SIEM và gửi bản thử](04-khai-siem-va-gui-ban-thu.md)

**Status:** ready-for-agent

- [ ] Mỗi bản tin của topic `alert` thành một dòng, đúng thứ tự trên topic, đóng khung theo RFC 5425.
- [ ] Các dòng của một cảnh báo có cùng `AlertID`, mỗi dòng một ID bản tin riêng. `cnt` là phần tăng thêm của bản tin đó.
- [ ] Tên luật có tiếng Việt, gạch đứng và xuống dòng: Filebeat đọc đúng mọi trường.
- [ ] Cảnh báo không gắn Máy, như cảnh báo hệ thống, cũng thành một dòng đọc được.
- [ ] Bản tin dưới mức độ tối thiểu không được gửi. Đổi mức độ có hiệu lực mà không phải khởi động lại.
- [ ] Bật thì chỉ gửi từ lúc bật.
- [ ] Offset chỉ dời sau khi dòng đã ghi lên kết nối.
- [ ] Bản tin sai hợp đồng không làm nghẽn các bản tin sau và có số đo.
- [ ] SIEM chậm hoặc ngừng: Alert Management vẫn nhận cảnh báo và Console vẫn xem được.
