# 06: Cảnh báo của KT-05 hiện ở SIEM

**What to build:** Administrator bật SIEM. KT-05 gây cảnh báo và vài giây sau SOC Analyst tìm thấy dòng đó ở bộ nhận, có `AlertID` để mở đúng cảnh báo trên Console. Xem [spec Phase 5](../spec.md), nhu cầu 9–16, 22, mục SIEM.

**Blocked by:** [02 · Dòng CEF có tên Máy và giá trị IoC](02-dong-cef-co-ten-may-va-gia-tri-ioc.md), [04 · Khai SIEM và gửi bản thử](04-khai-siem-va-gui-ban-thu.md)

**Status:** ready-for-agent

- [x] Mỗi bản tin của topic `alert` thành một dòng, đúng thứ tự trên topic, đóng khung theo RFC 5425.
- [x] Các dòng của một cảnh báo có cùng `AlertID`, mỗi dòng một ID bản tin riêng. `cnt` là phần tăng thêm của bản tin đó.
- [x] Tên luật có tiếng Việt, gạch đứng và xuống dòng: Filebeat đọc đúng mọi trường.
- [x] Cảnh báo không gắn Máy, như cảnh báo hệ thống, cũng thành một dòng đọc được.
- [x] Bản tin dưới mức độ tối thiểu không được gửi. Đổi mức độ có hiệu lực mà không phải khởi động lại.
- [x] Bật thì chỉ gửi từ lúc bật.
- [x] Offset chỉ dời sau khi dòng đã ghi lên kết nối.
- [x] Bản tin sai hợp đồng không làm nghẽn các bản tin sau và có số đo.
- [x] SIEM chậm hoặc ngừng: Alert Management vẫn nhận cảnh báo và Console vẫn xem được.

**Kết quả (28/12/2026):** Đã viết luồng gửi (`internal/integrationservice/siem`), công tắc Bật ở trang Tích hợp, tình trạng và số đo, `LogAppendTime` cho topic `alert`. Kiểm bằng `make check-fast`, test tích hợp `test/integration/integrationservice` (PostgreSQL, Redpanda và máy chủ TLS thật) và `make console-check`; chỗ khác với 06.22 và phần chưa làm ghi ở dòng "Thay đổi" của nó. Ô thứ ba và thứ tư còn được chạy tay qua Filebeat 9.5.9 với processor của lab (container không mạng, không TLS, CI không lặp lại): tên luật có tiếng Việt, gạch đứng, gạch chéo ngược, dấu bằng và tên tệp có xuống dòng đều đọc đúng; tên luật không tới SIEM kèm xuống dòng vì hợp đồng đổi nó thành dấu cách. Ô cuối để trống, **chờ CI xác nhận**: `lab-smoke` đã có bước dừng bộ nhận rồi kiểm Alert Management, Console và dòng tới sau, nhưng chưa chạy ở máy viết mã; các bước mới khác của `lab-smoke` cũng vậy. **Còn mất được cảnh báo** cho tới ticket 07: dòng đã ghi mà kết nối đứt hay SIEM treo trước khi đọc; topic bị cắt theo hạn hay tạo lại mới chỉ được ghi log và đếm. Bản tin phát lúc SIEM tắt chưa gửi lại được (ticket 08), SIEM hỏng chưa có cảnh báo (ticket 09).

**Kết quả CI (28/12/2026, PR #30 tại `aa8b03a`):** `lab-smoke` đạt, gồm cảnh báo KT-05 hiện ở bộ nhận và bước dừng bộ nhận (Alert Management vẫn ghi, Console vẫn mở), nên ô còn lại đã đánh dấu.
