# 07: Công cụ vận hành DLQ

**What to build:** Người vận hành có công cụ dòng lệnh để thống kê, xem, chạy thử và phát lại DLQ có kiểm toán, kể cả khi topic nguồn đã hết hạn. Xem [spec Phase 2](../spec.md), nhu cầu 29–30; Q23–Q24; LLD 9.1 mục 3.1.

**Blocked by:** [06 · Đưa bản ghi lỗi vào DLQ mà không vượt offset](06-dlq-cho-ban-ghi-loi.md)

**Status:** resolved

**Quyết định 20/12/2026 (người dùng):** bản ghi DLQ của sự kiện giữ nguyên envelope và index gốc (xem ticket 06). Công cụ cắt đúng byte phần tử từ payload gốc khi xem và phát lại, không mã hoá lại.

- [x] Thống kê theo nguồn và mã lỗi; xem một bản ghi theo toạ độ. Công cụ dùng quyền riêng; không có đường nào qua Web Console.
- [x] Chạy thử không tạo sự kiện. Phát lại một phạm vi đã chọn sau khi sửa quy tắc ánh xạ, với thời hạn lưu rút ngắn để topic nguồn đã hết hạn: sự kiện giữ đúng ID, nhóm, tên Máy và giờ nhận.
- [x] Ghi kiểm toán thao tác phát lại: người thực hiện, phạm vi, kết quả. Không tự phát lại, không tạo vòng lặp; bản ghi DLQ giữ tới hạn lưu kể cả khi đã xử lý thành công.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/07-cong-cu-van-hanh-dlq`, merge `97743f6` vào `phase2/integration`. Lượt sửa cuối merge `2669743`.

Bằng chứng theo tiêu chí:

1. Binary `cmd/edr-dlq` có luật depguard riêng; `stats` theo nguồn và mã lỗi, `show` theo toạ độ DLQ hoặc nguồn. Công cụ dùng danh tính Redpanda `dlq` riêng (ticket 12) và database kiểm toán `edr_dlq` (role runtime chỉ INSERT); không có tuyến nào qua API Gateway hay Web Console. `TestDLQToolReplaysAfterMappingFixWhenSourceExpired` chạy `stats` và `show`.
2. Cùng test: `replay --dry-run` không tạo sự kiện; `replay` sau khi sửa ánh xạ, với thời hạn lưu rút ngắn để topic nguồn đã hết hạn, giữ đúng ID, nhóm, tên Máy và giờ nhận. Unit `TestPlanCutsFailedElementWithOriginalContext` kiểm cắt byte phần tử từ envelope gốc.
3. Kiểm toán dòng start, một dòng mỗi bản ghi, dòng finish, người thực hiện `cli:<UID>`: `TestDLQToolWritesNothingWhenAuditFails`. Không vòng lặp: `TestDLQToolReplayOfStillFailingRecordDoesNotLoop`. Công cụ không xoá bản ghi DLQ; topic giữ tới hạn lưu.

Lượt sửa cuối:

- `526943b`: `stats` và `show` đọc `events.norm.dlq`; `replay` từ chối rõ cho topic này (kiểm trong `TestEventSinkSendsInvalidRecordsToDLQAndStoresTheRest`).
- `48e0be9`: dòng finish của phát lại có hạn như lệnh lùi offset.

Lệch khỏi ticket: không có.

Việc còn mở: đích phát lại của `events.norm.dlq` (06.4 việc mở 12). Tên header `edr-replay-of`, `edr-replay-request-id` là đề xuất của người viết.
