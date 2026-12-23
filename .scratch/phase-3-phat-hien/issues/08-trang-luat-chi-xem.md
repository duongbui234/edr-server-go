# 08: Trang Luật: xem hệ thống đang canh những gì

**What to build:** Mọi vai trò mở trang Luật và thấy từng luật cùng chế độ, lần chạy cuối, số lần khớp và lỗi. Xem [spec Phase 3](../spec.md), nhu cầu 27 và 42, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 3.2, 10.

**Blocked by:** [03 · `certutil -urlcache` trên KT-05 thành một cảnh báo](03-certutil-thanh-canh-bao.md)

**Status:** ready-for-agent

- [ ] Detection engine dùng hai cặp khoá nội bộ riêng: một để gọi service khác, một để nhận lời gọi (người dùng, 23/12/2026; [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md), việc mở 12). Khoá phía nhận không dùng được để gọi Agent Management.
- [ ] Trang hiện luật tạo sẵn và luật hệ thống, kèm truy vấn, phiên bản, cách gộp và mức độ.
- [ ] Luật đang lỗi hoặc quét chậm nhìn ra ngay, không lẫn với luật đang chạy tốt.
- [ ] Chỉ API Gateway gọi được API này của Detection engine; service khác bị từ chối.
- [ ] Từ cảnh báo mở được luật đã sinh ra nó.
