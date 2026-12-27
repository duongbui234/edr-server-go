# 25: Nguồn lớn không chiếm hết chỗ

**What to build:** Một nguồn có 37.000 IoC không đẩy danh sách nhập tay ra ngoài trần. SOC Analyst vẫn thêm được IoC khẩn cấp. Xem [spec Phase 5](../spec.md), nhu cầu 46, mục Nguồn IoC và STIX, ngưỡng Q40.

**Blocked by:** [22 · Bật nguồn, IoC tự về mỗi giờ](22-bat-nguon-ioc-tu-ve-moi-gio.md)

**Status:** ready-for-agent

- [ ] Nguồn 37.000 IoC và danh sách tay 9.000: giữ 20.000 IoC có `modified` mới nhất, Console ghi đã bỏ 17.000. Nhập tay vẫn được.
- [ ] Nhiều nguồn cộng lại không quá 40.000 IoC. Phần bị bỏ hiện ở đúng nguồn.
- [ ] Sửa được trần của từng nguồn. Hạ trần thì lần kéo sau áp dụng.
- [ ] Trần làm danh sách ngắn đi không bị hiểu nhầm là nguồn đã gỡ IoC.
- [ ] Nguồn 20.000 IoC có hiệu lực trong 5 phút, tính từ lúc bắt đầu kéo, có số đo. Không đạt thì báo số thật cho người dùng quyết, không tự nới.
- [ ] Trong lúc nạp 20.000 IoC, việc phát hiện trên sự kiện mới không chậm quá ngưỡng đang có.
