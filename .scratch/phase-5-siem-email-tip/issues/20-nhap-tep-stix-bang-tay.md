# 20: Nhập tệp STIX bằng tay

**What to build:** SOC Analyst ở nơi không có Internet chọn một tệp STIX 2.1 do đơn vị bạn gửi, xem bao nhiêu IoC nhận được và bao nhiêu bị bỏ qua vì sao, rồi mới bấm Nhập. Xem [spec Phase 5](../spec.md), nhu cầu 49–51, mục Nguồn IoC và STIX.

**Blocked by:** [19 · LLD nguồn IoC và tệp STIX](19-lld-nguon-ioc-va-tep-stix.md)

**Status:** ready-for-agent

- [ ] Bước kiểm trước cho thấy số nhận và số bỏ qua theo từng lý do. Chưa bấm Nhập thì chưa có gì thay đổi.
- [ ] Bấm Nhập thì IoC vào danh sách có tên, có hiệu lực và được đối chiếu lùi như khi nhập CSV.
- [ ] Mẫu có nhiều giá trị nối bằng "hoặc" thành nhiều IoC.
- [ ] Mẫu có "và" (như IP kèm cổng), tên miền, IP nội bộ, mã băm tệp rỗng, mẫu sai cú pháp: bỏ qua và đếm đúng lý do. Phần còn lại vẫn vào.
- [ ] Tệp không phải STIX 2.1, JSON hỏng hoặc quá trần thì bị từ chối cả tệp kèm lý do.
- [ ] IoC đã thu hồi theo quy tắc của danh sách nhập từ tệp. Nhập CSV không đổi hành vi.
- [ ] Bộ đọc mẫu có bài fuzz. Tệp lồng rất sâu hoặc có mẫu rất dài không làm cạn bộ nhớ.
- [ ] SOC Analyst và Administrator nhập được, Read-only thì không. Mỗi lần nhập có kiểm toán.
