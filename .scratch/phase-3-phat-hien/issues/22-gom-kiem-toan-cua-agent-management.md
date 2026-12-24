# 22: Gom kiểm toán của Agent Management qua topic `audit`

**What to build:** Thao tác ở Agent Management, ví dụ tạo token, hiện trên trang Kiểm toán sau vài giây. Redpanda dừng thì thao tác vẫn thành công và bản ghi tới sau. Đây là đường gom dùng chung cho các nơi còn lại. Xem [spec Phase 3](../spec.md), nhu cầu 64 và 69, và [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 8.1–8.4, 8.6, 8.9.

**Blocked by:** [21 · Trang Kiểm toán với bản ghi của Identity & Access](21-trang-kiem-toan-voi-ban-ghi-identity-access.md)

**Status:** resolved

- [x] Topic `audit` (1 partition, giữ 7 ngày) và ACL theo mục 8.9; khuôn bản tin ở `internal/contract/auditcontract`.
- [x] Trigger, `audit_outbox` và migration chép bản cũ; bản ghi của lệnh phục hồi sau khôi phục cũng được xếp hàng.
- [x] Vòng gửi dùng chung ở `internal/platform/audit`, có số đo tuổi dòng chờ cũ nhất và số dòng không gửi được.
- [x] Identity & Access đọc bằng group `edr-identity-access-audit-v1`, báo offset sau khi commit; gửi hai lần ra một dòng.
- [x] JSON sai hoặc `service` giả mạo `identity-access` vào `audit_archive_reject`; bản đúng sau nó vẫn vào; trang hiện số bản bị từ chối.
- [x] Dừng Redpanda, tạo token, bật lại: thao tác thành công ngay, bản sao tới sau, không trùng.
- [x] Ghi kiểm toán lỗi thì thao tác bị huỷ và hàng chờ không có dòng.
- [x] Hạn tắt của vòng gửi và bên đọc suy từ `EDR_SHUTDOWN_TIMEOUT` theo `CODING_STANDARDS.md`.

## Comments

**24/12/2026** Chờ người dùng duyệt 06.23 mục 8. Duyệt xong đổi `Status` sang `ready-for-agent`.

**24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt 06.23 mục 8, bắt đầu viết mã.

**24/12/2026** Xong trên nhánh `phase3/dot-4-ticket-22`.

| Tiêu chí | Bằng chứng |
| --- | --- |
| Topic, ACL, khuôn bản tin | `deploy/compose/redpanda/provision.sh`; `internal/contract/auditcontract` và `go test` của gói đó |
| Trigger, hàng chờ, chép bản cũ, lệnh phục hồi | `TestAuditOutboxFollowsAuditWrites`, `TestAuditBackfillQueuesOldRecords` |
| Vòng gửi và hai số đo | `TestAuditCopyWaitsForTheBusAndArrivesOnce`, `TestAuditSenderKeepsOversizedRow`, `TestAgentManagementRunSendsAuditCopies` |
| Group, offset sau commit, gửi hai lần | `TestAuditIntakeStoresEachRecordOnce`, `TestAuditIntakeDoesNotCommitUnstoredRecords` |
| Bản bị từ chối và con số trên trang | `TestAuditIntakeKeepsRejectedMessages`; `tests/audit.spec.ts` |
| Ghi kiểm toán lỗi | `TestAuditOutboxFollowsAuditWrites` |
| Hạn tắt | `TestAuditSenderStopsWhileBrokerIsSilent`; bên đọc dùng `cfg.DrainTimeout()` làm hạn rời group |

Thử trên lab Compose tạm (đã xoá): token tạo ra tới kho gom qua SCRAM và ACL; dừng Redpanda rồi tạo token thì thao tác vẫn thành công, bật lại sau khoảng 8 giây có đúng một bản; dừng hai service mã thoát 0 và vẫn ghi `audit.disable`.

Kiểm ACL của topic `audit` trong `lab-smoke` để ở ticket 28.
