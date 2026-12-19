# 14: Nghiệm thu mốc 2A

**What to build:** Nghiệm thu mốc 2A: ba lần đăng nhập thất bại của KT-05 đi từ Agent tới Web Console, gồm gửi lại, loại trùng và phục hồi, chạy lại được trong CI. Xem [spec Phase 2](../spec.md), mục Testing Decisions; Q1, Q48; mục “Nghiệm thu Phase 2” của [kế hoạch](../../../docs/04-ke-hoach-trien-khai-backend-va-console.md).

**Blocked by:** [01 · Agent Management sở hữu mốc nhận](01-agent-management-so-huu-moc-nhan.md), [02 · Ghi lô lên Redpanda trước khi `Ack`](02-ghi-lo-len-redpanda-truoc-khi-ack.md), [03 · Đối chiếu mốc khi mở phiên và từ chối hàng đợi đã nghỉ](03-doi-chieu-moc-va-hang-doi-da-nghi.md), [04 · Giới hạn lô, nhịp thử lại và chống quá tải](04-gioi-han-lo-thu-lai-va-qua-tai.md), [05 · Chuẩn hoá KT-05 sang OCSF bằng Event normalize](05-chuan-hoa-kt05-sang-ocsf.md), [06 · Đưa bản ghi lỗi vào DLQ mà không vượt offset](06-dlq-cho-ban-ghi-loi.md), [07 · Công cụ vận hành DLQ](07-cong-cu-van-hanh-dlq.md), [08 · Ghi kho ClickHouse bằng Event sink](08-ghi-kho-clickhouse-bang-event-sink.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md), [10 · Web Console: ba mốc trên chi tiết Máy và trang Sự kiện](10-web-console-may-va-su-kien.md), [11 · Tình trạng thu thập](11-tinh-trang-thu-thap.md), [12 · TLS và phân quyền cho Redpanda và ClickHouse](12-tls-va-phan-quyen-kho.md), [13 · Khôi phục PostgreSQL có kế hoạch](13-khoi-phuc-postgresql-co-ke-hoach.md), [21 · Kiểm soát rủi ro Vector #24543](21-kiem-soat-vector-24543.md)

**Status:** ready-for-agent

- [ ] `make lab-events` (mới) chạy trên Compose project tạm với cổng riêng: KT-05, mất `Ack`, chia lại lô, DLQ, phục hồi kho, hàng đợi đã nghỉ, hai ca khôi phục PostgreSQL ở mục 4 của kế hoạch, phần thiếu bằng chứng giữ chặn. Đưa vào `make check` và CI.
- [ ] `make lab-console` giữ 12 ca Phase 1 và thêm ca Phase 2 bằng Playwright: KT-05 gửi 1–41, ba lần đăng nhập sai cho 42–44, sáu sự kiện khác cho 45–50; phát lại qua nửa đêm UTC; phân trang khi trùng giờ; đúng ba lần sai trong chín sự kiện của dải.
- [ ] Cũng trong `lab-console`: hai đường mở trang Sự kiện, đổi bản cài, khoảng mất trên chi tiết Máy, ClickHouse dừng mà chi tiết Máy vẫn xem được, dừng Prometheus, ba vai trò qua giao diện và gọi trực tiếp, lỗi ghi kiểm toán, fixture giới hạn nhóm cho cả danh sách và ID ngoài phạm vi.
- [ ] `make lab-upgrade` chạy xanh từ Phase 0 lên 1 rồi lên 2.
- [ ] Ca offset Q15 đạt trên phiên bản Vector ghim, hoặc có quyết định thay thế đã trình 04.3.
- [ ] Ghi kết quả từng ca và giới hạn còn lại vào Comments.
