# 36: Nối cây tiến trình chắc chắn bằng giờ tạo của tiến trình cha

**What to build:** Agent gửi thêm giờ tạo của tiến trình cha, nên cây nối đúng cha kể cả khi Windows dùng lại PID. Agent cũ không gửi thì cây vẫn chạy và ghi là suy đoán. Xem [spec Phase 3](../spec.md), nhu cầu 74, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 9.1, 9.2, việc mở 2.

**Blocked by:** [35 · Cây tiến trình](35-cay-tien-trinh.md)

**Status:** ready-for-agent

- [ ] Hợp đồng Agent có thêm trường tuỳ chọn; 06.1 và các bản chép của hợp đồng sửa cùng lúc, `make proto-sync` đạt.
- [ ] Trường đi từ Agent giả lập qua chuẩn hoá vào kho; `event_id` của sự kiện không đổi.
- [ ] Có giờ tạo của cha thì liên kết không còn ghi "suy đoán"; thiếu thì vẫn ghi như ticket 35.
- [ ] Hai tiến trình dùng chung một PID ở hai lúc khác nhau: cây chọn đúng cha.
- [ ] Bản tin từ Agent chưa có trường này vẫn được nhận, chuẩn hoá và tìm được như trước.
