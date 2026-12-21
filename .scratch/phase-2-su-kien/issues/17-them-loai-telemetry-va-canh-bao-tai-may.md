# 17: Thêm loại telemetry và cảnh báo tại máy

**What to build:** Thêm fixture, phiên bản payload và ánh xạ OCSF cho tiến trình, DLL, mạng, tệp, tạo dịch vụ Windows (7045), tác vụ theo lịch (4698) và cảnh báo tại máy (class 2004). Xem [spec Phase 2](../spec.md), nhu cầu 27, 32; Q43; [06.4](../../../docs/06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) mục 1, 3, 6 và việc mở 10.

**Blocked by:** [08 · Ghi kho ClickHouse bằng Event sink](08-ghi-kho-clickhouse-bang-event-sink.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md)

**Status:** resolved

- [ ] Mỗi loại có bảng ánh xạ trong 06.4, fixture đầu vào và kết quả chuẩn hoá mong đợi, kiểm theo schema OCSF v1.4.0. Ưu tiên trường chuẩn, trường riêng đặt dưới `edr.*`; khi không có trường phù hợp thì ghi quyết định vào 06.4.
- [x] 4698: `job.user` là người tạo tác vụ, `edr.run_as` là tài khoản chạy. Lần sau bỏ Subject thì không có `job.user` nhưng vẫn giữ `edr.run_as`. 7045 giữ tên dịch vụ, đường dẫn thực thi và tài khoản.
- [x] Cảnh báo tại máy đi luồng ALERT, chuẩn hoá thành class 2004, hạn lưu 90 ngày.
- [x] Trang Sự kiện lọc được theo từng loại mới.
- [x] Đánh dấu 06.4 việc mở 10 cho từng ánh xạ đã kiểm.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/17-them-loai-telemetry-va-canh-bao-tai-may`, merge `bae4528` vào `phase2/integration`. Lượt sửa cuối merge `e2f9d3e`.

Bằng chứng theo tiêu chí:

1. **Để trống.** Bảng ánh xạ cho từng loại có trong 06.4 mục 3; fixture đầu vào và kết quả mong đợi ở `test/integration/testdata/event-types.json`; `TestEventTypesThroughUplink` đưa chín fixture qua mTLS, Vector, ClickHouse và Event Search. Kết quả mới được so với JSON mong đợi viết tay, chưa kiểm theo schema OCSF v1.4.0 (tên trường, kiểu, trường bắt buộc). Lượt sửa cuối không làm vì ghim schema và thêm phụ thuộc cần Techlead duyệt; ghi thành 06.4 việc mở 14 (`ca34515`).
2. `TestEventTypesThroughUplink`: 4698 có `job.user` là người tạo và `edr.run_as`; bản thiếu Subject không có `job.user` nhưng giữ `edr.run_as`; 7045 giữ tên dịch vụ, đường dẫn thực thi và tài khoản.
3. `TestEventTypesThroughUplink` (ALERT thành class 2004, hạn 90 ngày; ALERT lỗi vào DLQ nguyên byte); `TestProtectionCommandSendsAlertAndScanHistory` và `make lab-events` ca 9 qua HTTPS.
4. Vitest `src/events/class-labels.test.ts`; Playwright "KT-05 1–50…" của `phase2.spec.ts` kiểm qua HTTPS tên "Loại" của 3002 và chín loại Phase 2 trên bộ lọc.
5. 06.4 việc mở 10 ghi "Đã kiểm trong lab (ticket 17, 20/12/2026)" cho từng ánh xạ.

Lượt sửa cuối: `ca34515` đổi nhãn 7002 thành "Khắc phục tệp", ghi 06.4 việc mở 13 và 14.

Lệch khỏi ticket: tiêu chí 1, phần kiểm theo schema OCSF v1.4.0, chưa làm; đã thành 06.4 việc mở 14.

Việc còn mở: 06.4 việc mở 14 (kiểm theo schema, cần Techlead); 06.4 việc mở 13 (tách hai nguồn của class 2004 trên bộ lọc); 06.4 việc mở 10 (ánh xạ ngoài Authentication đã kiểm trong lab, chưa chốt).
