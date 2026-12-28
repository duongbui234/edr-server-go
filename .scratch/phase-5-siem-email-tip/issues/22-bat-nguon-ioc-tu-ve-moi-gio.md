# 22: Bật nguồn, IoC tự về mỗi giờ

**What to build:** Administrator bật nguồn. IoC của nó có hiệu lực, được đối chiếu với 7 ngày sự kiện đã lưu, và IoC mới tự về mỗi giờ mà không ai phải nhập. Xem [spec Phase 5](../spec.md), nhu cầu 40, 41, 44, mục Nguồn IoC và STIX.

**Blocked by:** [21 · Khai nguồn TAXII và kéo thử](21-khai-nguon-taxii-va-keo-thu.md)

**Status:** resolved

- [x] Bật nguồn thì trang IoC có một danh sách mang tên nguồn. Một sự kiện từ 6 ngày trước khớp thì ra cảnh báo.
- [x] Nguồn thêm IoC thì IoC đó có hiệu lực ở lần kéo kế tiếp và cũng được đối chiếu lùi. Nhịp kéo chỉnh được từ 15 phút tới 24 giờ.
- [x] Ngắt ở từng trang, và giết Integration Service giữa lần kéo: danh sách cũ còn nguyên, mốc không dời, lần sau kéo xong.
- [x] Mặc định mã băm mức Cao, IP mức Trung bình. Đổi được cho từng nguồn. Không suy mức độ từ `confidence`.
- [x] Hạn lấy theo `valid_until`; thiếu thì tính từ `modified` cộng số ngày hiệu lực của nguồn, mặc định 90, chỉnh được từ 1 tới 365.
- [x] Đối tượng có `revoked: true` thì IoC của nó hết hiệu lực.
- [x] Không nhập đè danh sách của nguồn bằng tệp được. SOC Analyst vẫn loại trừ được từng IoC.
- [x] Trang Tích hợp có lần kéo gần nhất, số nhận, số bỏ qua và lỗi gần nhất, cho cả ba vai trò.
- [x] Nhiều nguồn cùng có IoC mới thì việc đối chiếu lùi không xếp chồng quá mức LLD đã chốt, và không làm chậm việc phát hiện trên sự kiện mới.
- [x] Nguồn treo hoặc chậm không làm chậm việc gửi SIEM và email.
- [x] Theo LLD (06.22 mục 44.3): `scripts/lab-restore.sh` chạy `mark_ioc_restored` khi khôi phục database của Integration Service.

## Comments

28/12/2026. Làm theo 06.22 mục 33–48 (phần của ticket 22) và 06.17 mục 20–22, 25; chỗ mã làm khác hoặc chốt thêm đã ghi ở dòng **Thay đổi** nêu ticket 22 của 06.22, 06.17, 06.16 và 04.3 v1.36.

**Đã chạy.**

- `make check-fast` đạt. `make console-check` đạt (400 test đơn vị, 359 test trình duyệt). `docker compose config --no-interpolate` và `bash -n scripts/lab-restore.sh` đạt.
- `go test -race -count=1 -p 1 -parallel 4 ./test/integration/...`: 1.922 đạt, 1 trượt là `TestDeliverReconnectsWhenReplyTimesOut` (1,004 s so với ngưỡng 1 s). Test này chập chờn theo thời gian, thuộc phần Agent giả lập và Agent Gateway mà ticket không đụng: chạy riêng 3 lần trượt 1, sau đó 6 rồi 40 lần đều đạt; trên commit gốc 6, 12 và 40 lần đều đạt.

Sau lượt chạy đó thêm hai test cho dòng còn thiếu của 06.22 mục 43 và 44.3 (bật lại nguồn thì kéo toàn bộ ngay; mất tệp khoá thì `SECRET_REQUIRED` và không gọi server), rồi chạy lại cả gói `test/integration/integrationservice`: đạt.

**Dòng của 06.22 mục 45 thuộc ticket này chưa có test riêng:** SIEM và email vẫn đi khi nguồn treo; giết tiến trình thật; PostgreSQL của Integration Service dừng giữa chừng.

**Cách kiểm từng ô và giới hạn của nó.**

- Ô 1: kiểm thành hai nửa, chưa chạy liền một đường. Vòng kéo giao vào Detection engine thật (PostgreSQL); danh sách nguồn giao vào Detection engine chạy với ClickHouse thật ra cảnh báo cho sự kiện 6 ngày trước. Ticket 27 chạy liền trên lab.
- Ô 3: đứt ở từng trang trong ba trang; "giết service" được giả bằng lượt giữ việc quá hạn và lần giao hỏng sau khi đã ghi bản chép. Chưa giết tiến trình thật.
- Ô 8: trang hiện lần kéo **được** gần nhất (đúng 06.22 mục 42) và giờ của lỗi gần nhất, không hiện giờ của lượt thử gần nhất khi không có lỗi và chưa thành công.
- Ô 10: vòng kéo là goroutine riêng, nhiều nhất hai nguồn cùng lúc trên pool 10 kết nối, có test. Chưa có test gửi SIEM và email trong lúc nguồn treo.
- Ô 11: câu `mark_ioc_restored` được test đọc thẳng từ script rồi chạy trên PostgreSQL thật; chưa chạy trọn script trên lab.

**Làm trước phần của ticket sau**, vì thiết kế buộc phải có để ticket 22 đúng:

- Kéo toàn bộ theo đêm lúc 01:00 (ticket 23): câu nhận việc ở 06.22 mục 39.1 đã đòi nó.
- Chốt chặn mất quá nửa và trần ở Detection engine (ticket 23, 25).
- Trí nhớ thu hồi của danh sách nguồn khi thu hồi ở trang IoC (ticket 24, không gồm Đ53).

**Còn thiếu, người vận hành cần biết trước ticket 23 và 26.** Khi một lần giao làm mất quá nửa danh sách, phần gỡ bị giữ (phần mới vẫn vào) nhưng trang chưa hiện, chưa có Áp bản kéo hay Bỏ, chưa có cảnh báo; chỉ thấy ở log và số đo `edr_ioc_source_held`. Nguồn hỏng lâu cũng chưa có cảnh báo.

**Chưa chạy:** `make check`, lab Compose, `make lab-upgrade`. Code review độc lập chưa làm.

**Thứ tự nâng cấp:** Detection engine (migration `00007`) → job cấp chứng chỉ nội bộ → Integration Service → API Gateway cùng Console (06.22 mục 44.2). Không có migration mới của Integration Service.
