# 28: Dashboard: đối tượng nguy hại và tình hình xử lý

**What to build:** SOC Analyst thấy 10 đối tượng ở nhiều Máy nhất, cảnh báo theo mức độ và trạng thái, và cảnh báo Mới chờ lâu nhất. Xem [spec Phase 6](../spec.md), nhu cầu 65, 66, Q25.

**Blocked by:** [27 · Dashboard: tình trạng bảo vệ và cài đặt Agent](27-dashboard-bao-ve-va-cai-dat.md)

**Status:** ready-for-agent

- [ ] Chọn 24 giờ, 7 ngày, 30 ngày. Cảnh báo đã đánh dấu sai không tính vào đối tượng nguy hại.
- [ ] Bấm vào một đối tượng hay một số thì mở đúng các cảnh báo đó; trang Cảnh báo lọc được theo mọi thứ khối này đếm.
- [ ] 10.000 Máy, 1 triệu cảnh báo: p95 trong 2 giây.
- [ ] Dừng Alert Management: chỉ hai khối này báo lỗi.
