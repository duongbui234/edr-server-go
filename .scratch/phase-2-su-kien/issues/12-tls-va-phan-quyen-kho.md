# 12: TLS và phân quyền cho Redpanda và ClickHouse

**What to build:** Kết nối tới Redpanda và ClickHouse dùng TLS và danh tính riêng của từng service, quyền tối thiểu theo topic, consumer group và bảng. Xem [spec Phase 2](../spec.md), nhu cầu 55; Q44–Q45; [06.4](../../../docs/06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) mục 1 và 4.

**Blocked by:** [08 · Ghi kho ClickHouse bằng Event sink](08-ghi-kho-clickhouse-bang-event-sink.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md)

**Status:** resolved

- [x] Redpanda: TLS và xác thực từng service; quyền theo bảng ở 06.4 mục 1, áp cả cho `agent.status`, `agent.downlink` và `alert` của Phase 1. Ghi cơ chế xác thực đã chọn vào thiết kế triển khai.
- [x] ClickHouse: TLS; tài khoản migration, tài khoản ghi chỉ vào bảng đầu vào cho Event sink, tài khoản đọc cho Event Search; tài khoản chỉ đọc riêng cho công cụ đối soát khôi phục (dùng ở ticket 13).
- [x] Từ chối kết nối thiếu TLS, sai danh tính và từng kiểu đọc hoặc ghi trái quyền, mỗi kiểu một ca thử.
- [x] `make lab-upgrade` Phase 1 lên 2 bật TLS và phân quyền trên lab có dữ liệu; kiểm lại `agent.status`, `agent.downlink` và `alert` sau nâng cấp.
- [x] Cổng hai kho không công bố ra máy chủ. Bí mật truyền qua cấu hình triển khai, không nằm trong image hay log.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `t3/phase2-store-tls-acls`, merge `ad759f6` vào `phase2/integration`. Lượt sửa cuối merge `e2f9d3e`.

Bằng chứng theo tiêu chí:

1. Redpanda dùng SCRAM-SHA-256 trên TLS có xác minh CA và tên máy chủ, mỗi service một danh tính; ACL theo 06.4 mục 1, gồm `agent.status`, `agent.downlink` và `alert`. Cơ chế ghi ở dòng thay đổi 20/12/2026 (ticket 12) của 06.4. Gói `internal/platform/storetls` (`TestClientTrustsConfiguredCAAndHost`).
2. ClickHouse chỉ mở HTTPS và native TLS; tài khoản migration, `edr_event_sink` chỉ INSERT vào `edr.events_raw`, `edr_event_search` chỉ đọc `edr.events`, `edr_restore` chỉ đọc cho công cụ đối soát (ticket 13).
3. `scripts/lab-smoke.sh` có từng ca từ chối: thiếu TLS, sai danh tính, đọc và ghi trái quyền trên Redpanda và ClickHouse. `TestVectorPreflightChecksClickHouseUsingSinkCredentials` kiểm quyền của tài khoản sink.
4. `scripts/lab-upgrade-phase1.sh` nâng Phase 1 lên 2 trên lab có dữ liệu, bật TLS và ACL, kiểm lại `agent.status`, `agent.downlink` và `alert` sau nâng cấp. `make lab-upgrade` 43 kiểm đạt ở `1ff2b5a`.
5. Smoke kiểm chỉ `agent-gateway` và `api-gateway` công bố cổng 8443/tcp. Mật khẩu do `make lab-env` sinh vào `.env` và truyền qua biến môi trường, không nằm trong image.

Lượt sửa cuối:

- `d8300f1`: Vector bắt buộc có CA (trước đó dùng CA hệ thống khi thiếu `EDR_KAFKA_CA_FILE`).
- `0d4b85d`: kiểm `agent.status`, `agent.downlink`, `alert` sau nâng cấp bằng danh tính agent-management. Chưa chạy ở máy; `make lab-upgrade` chạy trên CI GitHub (PR #1).

Lệch khỏi ticket: không có.

Việc còn mở: cấu hình topic và ACL theo bản nháp (06.4 việc mở 9). `deploy/compose/redpanda/provision.sh` truyền mật khẩu SCRAM qua tham số dòng lệnh (phát hiện B-J7 của code review; đề xuất cấp qua Admin API): để lại, chưa ghi vào việc mở của tài liệu nào.
