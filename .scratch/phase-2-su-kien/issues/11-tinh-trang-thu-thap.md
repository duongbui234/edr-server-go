# 11: Tình trạng thu thập

**What to build:** Trang **Tình trạng thu thập** cho biết tồn đọng, lỗi và trạng thái từng chặng, với Prometheus nội bộ làm nguồn số đo. Xem [spec Phase 2](../spec.md), nhu cầu 51–54; Q8–Q9, Q18, Q28–Q29, Q37–Q38; [LLD 9.1](../../../docs/06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md) mục 5.2.

**Blocked by:** [06 · Đưa bản ghi lỗi vào DLQ mà không vượt offset](06-dlq-cho-ban-ghi-loi.md), [08 · Ghi kho ClickHouse bằng Event sink](08-ghi-kho-clickhouse-bang-event-sink.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md)

**Status:** resolved

- [ ] Prometheus có trong Compose và bộ cài offline, thu mỗi 15 giây, giữ 7 ngày, không công bố cổng. Vector xuất số đo nội bộ thay vì bỏ.
- [x] Event Search chỉ chạy truy vấn định sẵn và từ chối PromQL do trình duyệt gửi. API Gateway kiểm phiên và quyền; tải nền không gia hạn phiên người dùng.
- [x] Chặng chuẩn hoá, ghi kho và DLQ lấy số đo theo nguồn ở LLD 9.1 mục 5.2 (đề xuất; đánh dấu việc mở 6 khi chốt). Mỗi chặng giữ đơn vị riêng, không cộng thành một tổng. Ở 2A, chặng Agent hiện “Chưa có số liệu”.
- [x] Bốn trạng thái theo đúng thứ tự xét. Tuổi chờ trên bus và chuỗi lỗi đích sai tối đa 15 giây. Với đồng hồ điều khiển được: tuổi chờ 59/60/299/300 giây; lỗi 30 và 60 giây; mẫu đúng 90 giây và quá 90 giây; mốc tương lai đúng dung sai và vượt 1 ms.
- [x] Tài khoản giới hạn nhóm chỉ nhận chặng Agent và khoảng thiếu của nhóm mình; số của bus, kho và DLQ bị bỏ khỏi phản hồi, không chỉ ẩn trên màn hình.
- [x] Console làm mới mỗi 30 giây khi tab hiển thị và dừng khi tab ẩn. Dừng Prometheus thì màn hình báo “Chưa có số liệu”, còn nhận, ghi và tra cứu sự kiện vẫn chạy.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/11-tinh-trang-thu-thap`, merge `3e07197` vào `phase2/integration`. Lượt sửa cuối merge `e2f9d3e`.

Bằng chứng theo tiêu chí:

1. **Để trống.** Compose có `edr-prometheus` (thu 15 giây, giữ 7 ngày, không công bố cổng; `deploy/prometheus/prometheus.yaml`). Vector xuất `internal_metrics` tại `event-normalize:9598` và `event-sink:9598`. Chưa có bộ cài offline: theo quyết định điều phối 20/12/2026, Phase 2 chỉ ghi việc mở (kế hoạch việc mở 28, làm cùng việc 7.2).
2. Event Search chỉ chạy truy vấn định sẵn; API Gateway từ chối yêu cầu có PromQL hay body: `TestCollectionKeepsGlobalMetricsOutOfScopedResponse`; kiểm phiên: `TestCollectionRequiresSession`. Tải nền không gia hạn phiên: `collection.spec.ts` "Tình trạng thu thập chỉ làm mới khi tab hiển thị…" đếm lời gọi `/api/v1/auth/session/activity`.
3. `TestCollectionFromPrometheus`, `TestCollectionDLQScanCodes`: số đo theo LLD 9.1 mục 5.2, mỗi chặng một đơn vị. Ở 2A chặng Agent hiện "Chưa có số liệu"; từ 2B có số liệu (ticket 16). LLD 9.1 việc mở 6 chưa chốt nên chưa đánh dấu.
4. `TestCollectionState`: tuổi chờ 59/60/299/300 giây; lỗi 30 và 60 giây; mẫu đúng 90 giây và quá 90 giây; mốc tương lai đúng dung sai 5 giây và vượt 1 ms. Ticket 14 sửa ca mất một lượt scrape làm chặng Ghi kho biến mất.
5. `TestCollectionKeepsGlobalMetricsOutOfScopedResponse`: phản hồi cho phiên giới hạn nhóm không có số bus, kho, DLQ; `collection.spec.ts` ca chặng Agent cho phiên giới hạn nhóm.
6. `collection.spec.ts` (30 giây, dừng khi tab ẩn); Playwright "Prometheus dừng…" của `phase2.spec.ts`: bốn chặng "Chưa có số liệu", vẫn gửi và tra cứu được.

Lượt sửa cuối:

- `9af2099`: chờ chỗ đọc thay vì trả lỗi ngay (`TestCollectionWaitsForBusySlot`).
- `4648af9`: chặng Agent bỏ bản cài quá 90 giây khỏi tổng và báo số (ticket 16).
- `bc8e14c`: OpenAPI có `/api/v1/collection/status`.

Lệch khỏi ticket: tiêu chí 1, phần bộ cài offline, theo quyết định điều phối 20/12/2026.

Việc còn mở: kế hoạch việc mở 28; nguồn số đo (LLD 9.1 việc mở 6); nơi thu số liệu vận hành và cảnh báo hệ thống (LLD 9.1 việc mở 2, Phase 7). Ngân sách đọc theo người dùng cho Tình trạng thu thập (phát hiện C-P2 của code review): để Techlead, chưa ghi vào việc mở của tài liệu nào.
