# 11: Tình trạng thu thập

**What to build:** Trang **Tình trạng thu thập** cho biết tồn đọng, lỗi và trạng thái từng chặng, với Prometheus nội bộ làm nguồn số đo. Xem [spec Phase 2](../spec.md), nhu cầu 51–54; Q8–Q9, Q18, Q28–Q29, Q37–Q38; [LLD 9.1](../../../docs/06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md) mục 5.2.

**Blocked by:** [06 · Đưa bản ghi lỗi vào DLQ mà không vượt offset](06-dlq-cho-ban-ghi-loi.md), [08 · Ghi kho ClickHouse bằng Event sink](08-ghi-kho-clickhouse-bang-event-sink.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md)

**Status:** ready-for-agent

- [ ] Prometheus có trong Compose và bộ cài offline, thu mỗi 15 giây, giữ 7 ngày, không công bố cổng. Vector xuất số đo nội bộ thay vì bỏ.
- [ ] Event Search chỉ chạy truy vấn định sẵn và từ chối PromQL do trình duyệt gửi. API Gateway kiểm phiên và quyền; tải nền không gia hạn phiên người dùng.
- [ ] Chặng chuẩn hoá, ghi kho và DLQ lấy số đo theo nguồn ở LLD 9.1 mục 5.2 (đề xuất; đánh dấu việc mở 6 khi chốt). Mỗi chặng giữ đơn vị riêng, không cộng thành một tổng. Ở 2A, chặng Agent hiện “Chưa có số liệu”.
- [ ] Bốn trạng thái theo đúng thứ tự xét. Tuổi chờ trên bus và chuỗi lỗi đích sai tối đa 15 giây. Với đồng hồ điều khiển được: tuổi chờ 59/60/299/300 giây; lỗi 30 và 60 giây; mẫu đúng 90 giây và quá 90 giây; mốc tương lai đúng dung sai và vượt 1 ms.
- [ ] Tài khoản giới hạn nhóm chỉ nhận chặng Agent và khoảng thiếu của nhóm mình; số của bus, kho và DLQ bị bỏ khỏi phản hồi, không chỉ ẩn trên màn hình.
- [ ] Console làm mới mỗi 30 giây khi tab hiển thị và dừng khi tab ẩn. Dừng Prometheus thì màn hình báo “Chưa có số liệu”, còn nhận, ghi và tra cứu sự kiện vẫn chạy.
