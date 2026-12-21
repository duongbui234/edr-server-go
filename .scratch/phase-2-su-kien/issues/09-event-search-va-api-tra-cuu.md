# 09: Event Search và API tra cứu sự kiện

**What to build:** Container `edr-event-search` và tuyến API Gateway cho danh sách và chi tiết sự kiện, áp hợp đồng đọc của 06.4 mục 5. Xem [spec Phase 2](../spec.md), nhu cầu 10, 14, 36–47; Q4, Q7, Q8, Q17, Q25–Q26, Q28; [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 3; 06.4 mục 5–6.

**Blocked by:** [08 · Ghi kho ClickHouse bằng Event sink](08-ghi-kho-clickhouse-bang-event-sink.md)

**Status:** resolved

- [ ] Container mới có quy tắc ranh giới riêng trong linter (ADR 0001), tài khoản ClickHouse chỉ đọc có giới hạn tài nguyên riêng, có mặt trong Compose và bộ cài.
- [x] `GET /api/v1/events` và `GET /api/v1/events/{event_id}` qua API Gateway: kiểm phiên, CSRF, vai trò và phạm vi nhóm như việc 1.1; OpenAPI theo 06.23.
- [x] Bảng phạm vi bị chặn sau khôi phục theo DDL 06.1 và RPC `GetUplinkHolds` (chỉ danh tính API Gateway được gọi) trả ảnh chụp đầy đủ kèm dấu hoàn tất, kể cả tập rỗng. API Gateway gọi RPC mỗi lượt đọc; lỗi hoặc thiếu dấu hoàn tất trả 503, không lộ số đếm.
- [x] Hợp đồng đọc bốn bước: loại phạm vi chặn; lọc hạn lưu với `now` từ đồng hồ tiêm vào, truyền làm tham số, cộng `maxClockSkew` cấu hình được (đề xuất 5 giây); tìm ID ứng viên; chọn lần ghi đầu theo `(received_at, ingest_time, ingest_attempt_id)` trên mọi nhóm rồi mới lọc nhóm. Không gọi hàm giờ của ClickHouse trong truy vấn đọc. Các ca của 06.4 mục 6 đạt trên ClickHouse thật, gồm hai bản sao khác nhóm trong cùng khối INSERT.
- [x] Lọc theo bản cài, loại, giờ phát sinh hoặc giờ nhận; mặc định 24 giờ theo giờ phát sinh; cursor theo giờ đã chọn và `event_id`. Giới hạn 30 ngày, trang 50 (tối đa 200), 30 giây, 2 truy vấn đồng thời mỗi người và 8 toàn lab; vượt thì báo lý do.
- [x] Trả lần ghi kho cuối của một bản cài theo cùng hợp đồng đọc, rỗng khi không có dòng.
- [x] Khi bật kiểm toán: ghi người tra cứu, bộ lọc hoặc ID, khoảng thời gian và số dòng trước khi trả dữ liệu; lỗi ghi trả lỗi tạm thời và không trả dữ liệu. Không chép nội dung sự kiện vào kiểm toán.
- [x] Ba vai trò đọc được trong phạm vi nhóm. Không đường nào trả protobuf gốc hay nội dung DLQ. Yêu cầu ngoài phạm vi, kể cả bằng ID, bị chặn theo 06.23.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/09-event-search-va-api-tra-cuu`, merge `f4c0e97` vào `phase2/integration`. Lượt sửa cuối merge `e2f9d3e`.

Bằng chứng theo tiêu chí:

1. **Để trống.** Container `edr-event-search` có luật depguard riêng (ADR 0001), tài khoản ClickHouse `edr_event_search` chỉ SELECT trên `edr.events` với giới hạn tài nguyên riêng (`deploy/clickhouse/users.d/edr-users.xml`), có trong Compose. Chưa có bộ cài offline: repo chưa có bộ cài offline cho service nào. Theo quyết định điều phối 20/12/2026, Phase 2 chỉ ghi việc mở (kế hoạch việc mở 28, làm cùng việc 7.2).
2. `GET /api/v1/events` và `GET /api/v1/events/{event_id}` qua API Gateway: `TestEventReadsRequireFreshCompleteHolds` (ba vai trò, phiên sai trả 401, CSRF sai trả 403); Playwright "Ba vai trò qua giao diện và gọi trực tiếp". OpenAPI ở `.scratch/phase-1-danh-tinh/06-23-openapi.yaml`.
3. `TestUplinkHoldSnapshot` (ảnh chụp đầy đủ, dấu hoàn tất, kể cả tập rỗng); `TestEventReadsRequireFreshCompleteHolds` (lỗi hoặc thiếu dấu hoàn tất trả 503).
4. `TestEventSearchReadContract`: các ca của 06.4 mục 6 trên ClickHouse thật, gồm hai bản sao khác nhóm trong cùng khối INSERT; `now` từ đồng hồ tiêm, `maxClockSkew` qua `EDR_EVENT_SEARCH_MAX_CLOCK_SKEW` (mặc định 5 giây).
5. `TestEventSearchReadContract` (lọc, cursor, giới hạn), `TestEventSearchQueryBudget` (truy vấn đồng thời mỗi người và toàn lab, báo lý do).
6. `TestEventSearchReadContract`: lần ghi kho cuối theo cùng hợp đồng đọc, rỗng khi không có dòng, ẩn tại `expires_at − maxClockSkew`.
7. `TestEventSearchAuditCommit`; Playwright "Lỗi ghi kiểm toán…" (danh sách và chi tiết trả 503, không lộ dữ liệu).
8. Playwright "Ba vai trò…" và "Fixture giới hạn nhóm…" (ID ngoài phạm vi trả 404). Lượt sửa cuối thêm kiểm JSON chi tiết không có `"payload"` và `/api/v1/events/{id}/raw` trả 404.

Lượt sửa cuối:

- `8f0d9e5`: bật kiểm toán thì bắt buộc database kiểm toán (`TestRunRequiresDatabaseWhenAuditEnabled`).
- `9341e2d`: `TestEventSearchReadsReplayAcrossUTCMidnight`.
- `bc26df1`: nguyên nhân gốc ca "Ba vai trò" trượt ở ticket 14 là GET khoá hàng phiên `FOR UPDATE` ở Identity & Access; đổi sang `FOR SHARE` (`TestReadChecksOfOneSessionRunTogether`; 06.23 mục 2.3, đề xuất chưa chốt).
- `37f80ba`: fixture phạm vi nhóm chỉ bật bằng `EDR_IDENTITY_ACCESS_GROUP_SCOPE_FIXTURE`, mặc định tắt.
- `deeb55c`: client gRPC nội bộ dùng `passthrough:///` và backoff tối đa 2 giây (`TestInternalClientsRecoverWhenServiceNameReturns`).

Lệch khỏi ticket: tiêu chí 1, phần bộ cài offline, theo quyết định điều phối 20/12/2026.

Việc còn mở: kế hoạch việc mở 28 (bộ cài offline); `maxClockSkew` (LLD 9.1 việc mở 4); tuyến và RPC Phase 2 (06.23 việc mở 9); fixture nhóm (06.23 việc mở 10); trần `MaxUplinkHolds` 1024 (06.1 việc mở 17). Event Search và API Gateway chưa log lý do trả 503 (phát hiện C-P10 của code review): để Techlead, ghi ở LLD 9.1 việc mở 10 (21/12/2026).
