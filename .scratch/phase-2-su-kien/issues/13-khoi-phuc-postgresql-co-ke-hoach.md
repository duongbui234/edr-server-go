# 13: Khôi phục PostgreSQL có kế hoạch

**What to build:** Khôi phục PostgreSQL của Agent Management là bảo trì có kế hoạch: lệnh phục hồi lập phạm vi bị chặn sau khôi phục khi dịch vụ còn dừng; nhận và đọc tôn trọng phạm vi; đối soát chỉ thu hẹp phạm vi khi đủ bằng chứng. Xem [spec Phase 2](../spec.md), nhu cầu 22–25; Q50; [ADR 0011](../../../docs/adr/0011-chan-nhan-va-doc-sau-khoi-phuc.md); [06.1](../../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) mục “Mất dữ liệu giữ chỗ sau khôi phục”.

**Blocked by:** [03 · Đối chiếu mốc khi mở phiên và từ chối hàng đợi đã nghỉ](03-doi-chieu-moc-va-hang-doi-da-nghi.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md), [12 · TLS và phân quyền cho Redpanda và ClickHouse](12-tls-va-phan-quyen-kho.md)

**Status:** resolved

- [x] Quy trình lab: dừng Agent Gateway, Agent Management và Event Search; restore; chạy lệnh phục hồi bằng quyền phục hồi riêng khi dịch vụ còn dừng; chỉ khởi động lại khi phạm vi đã được ghi và kiểm.
- [x] Lệnh phục hồi liệt kê epoch của từng Agent trong topic nguồn, DLQ và ClickHouse bằng danh tính chỉ đọc, đọc thẳng partition, không vào consumer group. Epoch nhận muộn nhất mà bản sao không có thành “chưa xác định”, các epoch còn lại thành “đã nghỉ”.
- [x] Khoảng chặn cho epoch hiện hành và epoch chưa xác định đi từ mốc trong bản sao + 1 (hoặc 1 khi không có mốc) tới số lớn nhất còn thấy trong ba kho. Không đọc được kho cho một Agent thì chặn mọi epoch của Agent đó từ 1 đến MaxInt64; không đọc được cả một kho thì không mở dịch vụ.
- [x] Giữ chỗ, xác nhận và khai báo khoảng giao với phạm vi chặn thì rollback và trả `RETRY_LATER`; luồng khác vẫn chạy. Đọc sự kiện loại phạm vi qua `GetUplinkHolds` (ticket 09).
- [x] Đối soát xác minh nhóm, tên Máy, giờ nhận và fingerprint; dựng lại chỗ giữ, thu hẹp phạm vi và ghi kiểm toán trong cùng giao dịch. Epoch chưa xác định chỉ dựng lại chỗ giữ sau khi Agent mở phiên với epoch đó. Thiếu bằng chứng hoặc bản sao mâu thuẫn thì giữ chặn, kể cả qua khởi động lại.
- [x] Số đo vận hành: số khoảng đang chặn và tuổi của khoảng lâu nhất.
- [x] Ca bản sao có mốc 43, kho có 44–47, Máy đã đổi nhóm: không nhóm nào thấy 44–47; gửi lại 44 nhận `RETRY_LATER`; đủ bằng chứng thì chỉ nhóm gốc thấy 44 với tên và ba mốc giờ đúng. Chạy thêm các ca khôi phục của 06.1: epoch B đã nghỉ, C chưa xác định, ảnh đĩa B bị từ chối, C mở phiên thì A nghỉ.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/13-khoi-phuc-postgresql-co-ke-hoach`, merge `8f75ea4` vào `phase2/integration`. Lượt sửa cuối merge `2669743`.

Bằng chứng theo tiêu chí:

1. `scripts/lab-restore.sh` dừng Agent Gateway, Agent Management và Event Search, restore bằng `pg_restore --clean --single-transaction`, chạy `edr-agent-management receive-hold restore` bằng role `agent_management_restore` (migration `00018`), chỉ khởi động lại khi phạm vi đã được ghi và kiểm. `TestReceiveHoldRestoreRefusesWhileServing`; `make lab-events` ca 6 và 8.
2. Lệnh đọc thẳng partition bằng danh tính Redpanda `restore` và ClickHouse `edr_restore`, không vào consumer group. `TestRestoreRetiresIntermediateQueueAndHoldsLatest`: epoch nhận muộn nhất mà bản sao không có thành "chưa xác định", còn lại "đã nghỉ".
3. `TestRestoreHoldsWhatStoresSawUntilReconciled` (từ mốc 43 + 1 tới 47); `TestRestoreHoldsEveryEpochOfUnreadableAgent` (Agent không đọc được kho bị chặn 1..MaxInt64; ẩn cả một kho thì lệnh báo lỗi, không ghi gì).
4. `TestReceiveHoldRejectsOverlappingBatch`, `TestReceiveHoldChecksWholeUnconfirmedPart`, `TestGapNoticeInsideReceiveHoldIsRetriedLater` (`RETRY_LATER`, luồng khác vẫn chạy). Đọc: `TestUplinkHoldSnapshot`, `TestEventReadsRequireFreshCompleteHolds`.
5. `TestRestoreHoldsWhatStoresSawUntilReconciled` (xác minh, dựng lại chỗ giữ, thu hẹp, kiểm toán trong cùng giao dịch), `TestReconcileKeepsHoldWithoutEvidence`, `TestRestoreRetiresIntermediateQueueAndHoldsLatest` (epoch chưa xác định chỉ dựng lại sau khi mở phiên). `make lab-events` ca 8: thiếu bằng chứng giữ chặn qua khởi động lại.
6. `TestReceiveHoldMetrics`: `edr_agent_management_receive_holds` và `edr_agent_management_receive_hold_oldest_age_seconds`; `make lab-events` ca 8 đọc qua Prometheus.
7. `TestRestoreHoldsWhatStoresSawUntilReconciled` và `make lab-events` ca 6 (mốc 43, kho 44–47, Máy đổi nhóm); `TestRestoreRetiresIntermediateQueueAndHoldsLatest` (B nghỉ, C chưa xác định, ảnh đĩa B bị từ chối, C mở phiên thì A nghỉ).

Lượt sửa cuối:

- `f2d021e`: khoảng chặn 1..MaxInt64 được thay bằng các khoảng theo epoch khi `receive-hold reconcile` đọc lại được kho, trong cùng giao dịch có khoá và kiểm toán (quyết định người dùng 20/12/2026; `TestReconcileReplacesUnboundedHoldOnceStoresAreReadable`).
- `170aafe`: restore đọc thêm `events.norm.dlq` (`TestRestoreReadsEventSinkDLQ`).
- `cc6966d`: đối soát khoảng dài theo cửa sổ 2^20 số mỗi lần chạy (`TestReconcileNarrowsLongHoldOneWindowPerRun`).
- `make lab-events` ca 6 đỏ ở `make check` lần 3 (`e158788`): API Gateway trả 503 thêm 10–25 giây sau khôi phục vì client gRPC nội bộ chờ backoff của resolver DNS, không phải khoảng chặn sai. Sửa ở `0708c95`; sau đó `make lab-events` xanh (108 kiểm Compose, 22 test tích hợp, 359 giây).

Lệch khỏi ticket: không có.

Việc còn mở: trần `MaxUplinkHolds` 1024 (06.1 việc mở 17); lý do `RECEIVE_HELD` và thời gian chờ 60 giây theo bản nháp (06.1 việc mở 15); phát hiện restore tự động và chụp bằng chứng trước khi topic nguồn hết hạn thuộc Phase 7 (ADR 0011).
