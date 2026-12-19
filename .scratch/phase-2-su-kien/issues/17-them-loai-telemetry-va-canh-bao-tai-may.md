# 17: Thêm loại telemetry và cảnh báo tại máy

**What to build:** Thêm fixture, phiên bản payload và ánh xạ OCSF cho tiến trình, DLL, mạng, tệp, tạo dịch vụ Windows (7045), tác vụ theo lịch (4698) và cảnh báo tại máy (class 2004). Xem [spec Phase 2](../spec.md), nhu cầu 27, 32; Q43; [06.4](../../../docs/06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) mục 1, 3, 6 và việc mở 10.

**Blocked by:** [08 · Ghi kho ClickHouse bằng Event sink](08-ghi-kho-clickhouse-bang-event-sink.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md)

**Status:** ready-for-agent

- [ ] Mỗi loại có bảng ánh xạ trong 06.4, fixture đầu vào và kết quả chuẩn hoá mong đợi, kiểm theo schema OCSF v1.4.0. Ưu tiên trường chuẩn, trường riêng đặt dưới `edr.*`; khi không có trường phù hợp thì ghi quyết định vào 06.4.
- [ ] 4698: `job.user` là người tạo tác vụ, `edr.run_as` là tài khoản chạy. Lần sau bỏ Subject thì không có `job.user` nhưng vẫn giữ `edr.run_as`. 7045 giữ tên dịch vụ, đường dẫn thực thi và tài khoản.
- [ ] Cảnh báo tại máy đi luồng ALERT, chuẩn hoá thành class 2004, hạn lưu 90 ngày.
- [ ] Trang Sự kiện lọc được theo từng loại mới.
- [ ] Đánh dấu 06.4 việc mở 10 cho từng ánh xạ đã kiểm.
