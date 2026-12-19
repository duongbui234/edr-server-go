# 12: TLS và phân quyền cho Redpanda và ClickHouse

**What to build:** Kết nối tới Redpanda và ClickHouse dùng TLS và danh tính riêng của từng service, quyền tối thiểu theo topic, consumer group và bảng. Xem [spec Phase 2](../spec.md), nhu cầu 55; Q44–Q45; [06.4](../../../docs/06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) mục 1 và 4.

**Blocked by:** [08 · Ghi kho ClickHouse bằng Event sink](08-ghi-kho-clickhouse-bang-event-sink.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md)

**Status:** ready-for-agent

- [ ] Redpanda: TLS và xác thực từng service; quyền theo bảng ở 06.4 mục 1, áp cả cho `agent.status`, `agent.downlink` và `alert` của Phase 1. Ghi cơ chế xác thực đã chọn vào thiết kế triển khai.
- [ ] ClickHouse: TLS; tài khoản migration, tài khoản ghi chỉ vào bảng đầu vào cho Event sink, tài khoản đọc cho Event Search; tài khoản chỉ đọc riêng cho công cụ đối soát khôi phục (dùng ở ticket 13).
- [ ] Từ chối kết nối thiếu TLS, sai danh tính và từng kiểu đọc hoặc ghi trái quyền, mỗi kiểu một ca thử.
- [ ] `make lab-upgrade` Phase 1 lên 2 bật TLS và phân quyền trên lab có dữ liệu; kiểm lại `agent.status`, `agent.downlink` và `alert` sau nâng cấp.
- [ ] Cổng hai kho không công bố ra máy chủ. Bí mật truyền qua cấu hình triển khai, không nằm trong image hay log.
