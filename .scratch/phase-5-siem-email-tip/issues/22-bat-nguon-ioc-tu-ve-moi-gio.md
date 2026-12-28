# 22: Bật nguồn, IoC tự về mỗi giờ

**What to build:** Administrator bật nguồn. IoC của nó có hiệu lực, được đối chiếu với 7 ngày sự kiện đã lưu, và IoC mới tự về mỗi giờ mà không ai phải nhập. Xem [spec Phase 5](../spec.md), nhu cầu 40, 41, 44, mục Nguồn IoC và STIX.

**Blocked by:** [21 · Khai nguồn TAXII và kéo thử](21-khai-nguon-taxii-va-keo-thu.md)

**Status:** ready-for-agent

- [ ] Bật nguồn thì trang IoC có một danh sách mang tên nguồn. Một sự kiện từ 6 ngày trước khớp thì ra cảnh báo.
- [ ] Nguồn thêm IoC thì IoC đó có hiệu lực ở lần kéo kế tiếp và cũng được đối chiếu lùi. Nhịp kéo chỉnh được từ 15 phút tới 24 giờ.
- [ ] Ngắt ở từng trang, và giết Integration Service giữa lần kéo: danh sách cũ còn nguyên, mốc không dời, lần sau kéo xong.
- [ ] Mặc định mã băm mức Cao, IP mức Trung bình. Đổi được cho từng nguồn. Không suy mức độ từ `confidence`.
- [ ] Hạn lấy theo `valid_until`; thiếu thì tính từ `modified` cộng số ngày hiệu lực của nguồn, mặc định 90, chỉnh được từ 1 tới 365.
- [ ] Đối tượng có `revoked: true` thì IoC của nó hết hiệu lực.
- [ ] Không nhập đè danh sách của nguồn bằng tệp được. SOC Analyst vẫn loại trừ được từng IoC.
- [ ] Trang Tích hợp có lần kéo gần nhất, số nhận, số bỏ qua và lỗi gần nhất, cho cả ba vai trò.
- [ ] Nhiều nguồn cùng có IoC mới thì việc đối chiếu lùi không xếp chồng quá mức LLD đã chốt, và không làm chậm việc phát hiện trên sự kiện mới.
- [ ] Nguồn treo hoặc chậm không làm chậm việc gửi SIEM và email.
- [ ] Theo LLD (06.22 mục 44.3): `scripts/lab-restore.sh` chạy `mark_ioc_restored` khi khôi phục database của Integration Service.
