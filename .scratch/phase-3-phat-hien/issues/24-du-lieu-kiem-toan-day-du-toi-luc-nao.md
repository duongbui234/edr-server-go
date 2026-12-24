# 24: Dữ liệu kiểm toán đầy đủ tới lúc nào

**What to build:** Trang Kiểm toán cho biết dữ liệu đầy đủ tới lúc nào và nơi nào đang trễ, để Administrator không hiểu "chưa tới" là "không có". Xem [spec Phase 3](../spec.md), nhu cầu 68, và [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 8.5.

**Blocked by:** [23 · Gom kiểm toán của các nơi còn lại](23-gom-kiem-toan-cua-cac-noi-con-lai.md)

**Status:** resolved

- [x] Bốn service gửi bản tin `watermark` mỗi 10 giây; Identity & Access giữ mốc ở `audit_source`.
- [x] Một giao dịch ghi còn mở giữ `complete_until` không vượt giờ nó bắt đầu.
- [x] Nơi im quá 60 giây hoặc mốc tụt quá 60 giây hiện đang trễ; thử bằng đồng hồ tiêm vào. Nơi chưa gửi mốc nào hiện "chưa nhận".
- [x] Trang hiện dòng **Đầy đủ tới** và ghi rõ bản ghi của công cụ DLQ tới sau mỗi lần chạy lệnh.

## Comments

**24/12/2026** Chờ người dùng duyệt 06.23 mục 8. Duyệt xong đổi `Status` sang `ready-for-agent`.

**24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt 06.23 mục 8, bắt đầu viết mã.

**24/12/2026** Xong trên nhánh `phase3/dot-4-ticket-24`.

| Tiêu chí | Bằng chứng |
| --- | --- |
| Bốn service gửi mốc mỗi 10 giây; `audit_source` | `TestAuditSenderWatermarkStopsAtOpenTransaction` (nhịp), `TestAgentManagementRunSendsAuditCopies`, `TestDetectionEngineSendsAuditCopies`, `TestEventSearchRunSendsAuditCopies`, `TestServiceServesOnlyAPIGateway` (gói alertmanagement) |
| Giao dịch ghi còn mở giữ mốc | `TestAuditSenderWatermarkStopsAtOpenTransaction`; bỏ cận này khỏi mã thì ca đỏ. Dòng kẹt trong hàng chờ: `TestAuditSenderKeepsOversizedRow` |
| Đang trễ, "chưa nhận", đồng hồ tiêm vào | `TestAuditSourcesShowLagAndMissing` |
| Dòng **Đầy đủ tới** và ghi chú DLQ | `tests/audit.spec.ts` |

Khác với bản duyệt: mốc tính bằng ba câu theo thứ tự thay cho một câu (06.23 mục 8.5). Một câu thì giao dịch commit đúng lúc tính lọt khỏi cả hai câu con. Khe này không có ca tái hiện được, lý do nằm ở chú thích của `sendMark`.

