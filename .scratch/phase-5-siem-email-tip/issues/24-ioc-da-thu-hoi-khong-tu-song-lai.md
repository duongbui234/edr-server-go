# 24: IoC đã thu hồi không tự sống lại

**What to build:** SOC Analyst thu hồi một IoC báo nhầm của nguồn. Các lần kéo sau không đưa nó trở lại, trừ khi nguồn phát hành phiên bản mới hơn. Xem [spec Phase 5](../spec.md), nhu cầu 43, mục Nguồn IoC và STIX.

**Blocked by:** [23 · Kéo đêm và bản kéo chờ xác nhận](23-keo-dem-va-ban-keo-cho-xac-nhan.md)

**Status:** ready-for-agent

- [ ] Thu hồi, rồi kéo mỗi giờ và kéo đêm: IoC vẫn bị thu hồi.
- [ ] Nguồn phát hành phiên bản có `modified` muộn hơn: IoC có hiệu lực lại.
- [ ] Nguồn phát lại phiên bản cũ hoặc đúng phiên bản đã thu hồi: vẫn bị thu hồi.
- [ ] Hai đối tượng STIX của cùng một nguồn mang cùng giá trị: thu hồi có tác dụng với cả hai, theo LLD.
- [ ] Thu hồi ở danh sách của nguồn không đụng tới cùng giá trị ở danh sách nhập tay.
- [ ] Danh sách nhập từ tệp giữ quy tắc thu hồi cũ.
- [ ] Thu hồi đúng lúc một lần kéo đang ghi: kết quả cuối là đã thu hồi.
