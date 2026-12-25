# 36: Nối cây tiến trình chắc chắn bằng giờ tạo của tiến trình cha

**What to build:** Agent gửi thêm giờ tạo của tiến trình cha, nên cây nối đúng cha kể cả khi Windows dùng lại PID. Agent cũ không gửi thì cây vẫn chạy và ghi là suy đoán. Xem [spec Phase 3](../spec.md), nhu cầu 74, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 9.1, 9.2, việc mở 2.

**Blocked by:** [35 · Cây tiến trình](35-cay-tien-trinh.md)

**Status:** resolved

- [x] Hợp đồng Agent có thêm trường tuỳ chọn; 06.1 và các bản chép của hợp đồng sửa cùng lúc, `make proto-sync` đạt.
- [x] Trường đi từ Agent giả lập qua chuẩn hoá vào kho; `event_id` của sự kiện không đổi.
- [x] Có giờ tạo của cha thì liên kết không còn ghi "suy đoán"; thiếu thì vẫn ghi như ticket 35.
- [x] Hai tiến trình dùng chung một PID ở hai lúc khác nhau: cây chọn đúng cha.
- [x] Bản tin từ Agent chưa có trường này vẫn được nhận, chuẩn hoá và tìm được như trước.

## Comments

**24/12/2026** Bằng chứng theo từng ô:

1. `proto/`, `gen/`, LLD 06.1, `lab/mtls/uplink.proto` cùng sửa; `make proto-sync` đạt.
2. **Chưa tick.** Đã kiểm từng khúc: Agent giả lập gửi trường này (`TestCertutilParentsLeadToCertutil`); `vector test` chuẩn hoá nó vào `process.parent_process.created_time` với `event_id` bằng ID mẫu; `TestProcessTree` đọc nó từ kho. Đi trọn một đường từ Agent tới kho chưa chạy trên lab, làm ở ticket 37.
3. `TestProcessTree`: có giờ tạo thì liên kết `exact`; không có thì `inferred` như các bài của ticket 35.
4. `TestProcessTree`: hai lần khởi chạy cùng PID, mỗi con nối đúng cha; mất sự kiện khởi chạy của lần dùng lại PID thì ghi thiếu, không nối sang lần cũ.
5. `vector test` (bản ghi không có trường) và 84 bài tích hợp của Vector, Event sink, tra cứu, xuất, cây tiến trình đạt.

**24/12/2026** (ticket 37) Ô 2: `make lab-smoke` đạt, trong đó cây tiến trình của `certutil` từ Agent giả lập có ba liên kết `exact`, tức trường đã đi từ Agent qua chuẩn hoá vào kho; `event_id` giữ nguyên theo `vector test` (ID mẫu).
