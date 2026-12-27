# 05: Từ chối kết nối sai chứng chỉ hoặc trỏ vào EDR Server

**What to build:** Administrator khai một SIEM có chứng chỉ sai thì kết nối bị từ chối và Console nói đúng sai ở đâu. Địa chỉ trỏ vào chính EDR Server cũng bị từ chối, kể cả khi tên miền đổi IP sau lúc lưu. Xem [spec Phase 5](../spec.md), nhu cầu 4, 8, mục Kết nối ra ngoài.

**Blocked by:** [04 · Khai SIEM và gửi bản thử](04-khai-siem-va-gui-ban-thu.md)

**Status:** ready-for-agent

- [x] CA sai, tên máy sai, chứng chỉ hết hạn: mỗi ca bị từ chối với một lý do riêng trên Console.
- [x] Không có lựa chọn nào bỏ kiểm chứng chỉ, trên Console, API hay biến môi trường.
- [x] `127.0.0.1`, `169.254.169.254`, `postgres` và dạng IPv6 của loopback, link-local, IPv4 lồng trong IPv6 đều bị từ chối.
- [x] Tên miền đổi sang các IP đó sau khi lưu: không có kết nối nào tới đích. Bài thử xem ở phía đích, không chỉ xem lỗi trả về.
- [x] Tên miền trả về nhiều IP, trong đó có một IP bị chặn: không nối tới IP bị chặn.
- [x] IP nội bộ của tổ chức vẫn nối được.
- [x] Phần kiểm này nằm ở một chỗ, để SMTP và TAXII dùng lại mà không viết thêm luật.
- [x] Địa chỉ IPv6 có vùng (`::1%lo`, `::ffff:127.0.0.1%lo`) bị từ chối cả lúc lưu lẫn lúc nối (06.22 mục 4.2).

**Kết quả (28/12/2026):** Đã thêm `outbound.EDRPolicy` (mạng container EDR, máy chủ EDR, `EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS`, `POLICY_UNREADY`), từ chối địa chỉ có vùng lúc nối, câu của `POLICY_UNREADY` trên Console và phần kiểm trong `lab-smoke`. Phần TLS đã có từ ticket 04, nay thêm test ba lý do qua biên gRPC. Kiểm bằng `make check-fast`, test tích hợp `test/integration/integrationservice/` (có `-race`) và `make console-check`; chỗ khác với 06.22 ghi ở dòng "Thay đổi" của nó. Các ca địa chỉ kiểm bằng card mạng và DNS giả; ở ô thứ tư, đích link-local và địa chỉ siêu dữ liệu không mở được bộ nhận trên máy test nên chỉ xem mã lỗi. Ô thứ ba để trống, **chờ CI xác nhận**: logic chặn đã kiểm, nhưng việc nhận ra đúng mạng của `postgres` thật trong Compose chỉ lab chứng minh được (`lab-smoke` trỏ đích vào `postgres`, `redpanda`, `api-gateway`, loopback, `169.254.169.254` và `.1` của `ingress`), chưa chạy ở máy viết mã.

**Kết quả CI (28/12/2026, PR #30 tại `aa8b03a`):** `lab-smoke` đạt trên mạng Compose thật, gồm các bước từ chối `postgres`, `redpanda`, `api-gateway`, loopback, địa chỉ siêu dữ liệu, IPv4 lồng trong IPv6 và đầu `.1` của mạng ingress, nên ô thứ ba đã đánh dấu.
