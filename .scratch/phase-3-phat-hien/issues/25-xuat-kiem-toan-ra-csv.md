# 25: Xuất kết quả kiểm toán ra CSV

**What to build:** Administrator xuất đúng bộ lọc đang xem ra tệp CSV, và việc xuất cũng được ghi lại. Xem [spec Phase 3](../spec.md), nhu cầu 67, và [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 8.7.

**Blocked by:** [21 · Trang Kiểm toán với bản ghi của Identity & Access](21-trang-kiem-toan-voi-ban-ghi-identity-access.md)

**Status:** resolved

- [x] `POST /api/v1/audit/export` có CSRF, chỉ Administrator; RPC trả theo lô.
- [x] Tệp UTF-8 có BOM, có dòng tiêu đề, `Cache-Control: no-store`; ô bắt đầu bằng ký tự công thức có `'` phía trước.
- [x] Quá 10.000 dòng trả 422 `EXPORT_TOO_LARGE`, không ra tệp cắt bớt.
- [x] Mỗi lượt xuất ghi `audit.export` kèm bộ lọc và số dòng trước khi trả; ghi lỗi thì 503.
- [x] Lỗi giữa luồng không ra tệp dở.

## Comments

**24/12/2026** Chờ người dùng duyệt 06.23 mục 8. Duyệt xong đổi `Status` sang `ready-for-agent`.

**24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt 06.23 mục 8, bắt đầu viết mã.

**24/12/2026** Xong trên nhánh `phase3/dot-4-ticket-25`.

| Tiêu chí | Bằng chứng |
| --- | --- |
| `POST /api/v1/audit/export`, CSRF, chỉ Administrator, RPC theo lô | `TestAuditExportChecksCallerAndRecordsFirst`, `TestAuditExportRefusesTooMuch` (10.000 dòng qua nhiều lô), `TestGatewayPolicyCoversEveryRPC` |
| BOM, tiêu đề, `no-store`, chặn công thức | `TestAuditExportWritesFilteredCSV` |
| Quá 10.000 dòng | `TestAuditExportRefusesTooMuch` |
| Ghi `audit.export` trước khi trả; ghi lỗi thì 503 | `TestAuditExportWritesFilteredCSV`, `TestAuditExportChecksCallerAndRecordsFirst` |
| Lỗi giữa luồng | `TestAuditExportNeverSendsHalfAFile` |
| Nút **Xuất CSV** | `tests/audit.spec.ts` |

Thêm ngoài bản duyệt, chưa chốt (06.23 mục 8.7): trần tổng cỡ `details` 64 MiB, cùng trả `EXPORT_TOO_LARGE`.

