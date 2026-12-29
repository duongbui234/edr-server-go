# 20: Nhập tệp STIX bằng tay

**What to build:** SOC Analyst ở nơi không có Internet chọn một tệp STIX 2.1 do đơn vị bạn gửi, xem bao nhiêu IoC nhận được và bao nhiêu bị bỏ qua vì sao, rồi mới bấm Nhập. Xem [spec Phase 5](../spec.md), nhu cầu 49–51, mục Nguồn IoC và STIX.

**Blocked by:** [19 · LLD nguồn IoC và tệp STIX](19-lld-nguon-ioc-va-tep-stix.md)

**Status:** resolved

- [x] Bước kiểm trước cho thấy số nhận và số bỏ qua theo từng lý do. Chưa bấm Nhập thì chưa có gì thay đổi.
- [x] Bấm Nhập thì IoC vào danh sách có tên, có hiệu lực và được đối chiếu lùi như khi nhập CSV.
- [x] Mẫu có nhiều giá trị nối bằng "hoặc" thành nhiều IoC.
- [x] Mẫu có "và" (như IP kèm cổng), tên miền, IP nội bộ, mã băm tệp rỗng, mẫu sai cú pháp: bỏ qua và đếm đúng lý do. Phần còn lại vẫn vào.
- [x] Tệp không phải STIX 2.1, JSON hỏng hoặc quá trần thì bị từ chối cả tệp kèm lý do.
- [x] IoC đã thu hồi theo quy tắc của danh sách nhập từ tệp. Nhập CSV không đổi hành vi.
- [x] Bộ đọc mẫu có bài fuzz. Tệp lồng rất sâu hoặc có mẫu rất dài không làm cạn bộ nhớ.
- [x] SOC Analyst và Administrator nhập được, Read-only thì không. Mỗi lần nhập có kiểm toán.

## Comments

28/12/2026. Làm theo 06.17 mục 18, 19, phần tệp của mục 25 và mục 29; các điểm mã làm khác bản nháp đã sửa vào 06.17 (dòng **Thay đổi** nêu ticket 20).

- Đã chạy, đạt: `make check-fast`; test tích hợp `test/integration/detectionengine/` và các bài IoC, Detection engine của `test/integration/`; `make console-check`; fuzz `FuzzRead` và `FuzzParseStixFile` mỗi bài 45 giây.
- Chưa chạy: `make check`, lab Compose và `lab-console`. Code review làm riêng.
- Thứ tự nâng cấp: Detection engine trước, API Gateway và Console sau. Engine bản cũ đọc tệp STIX như CSV nên từ chối, không ghi gì.
- Còn ngỏ: tệp mà mọi chỉ dấu đều bị bỏ qua bị từ chối với `STIX_NO_VALUES` (đúng 06.17), không kèm số đếm theo lý do, nên người nhập không biết vì sao.
