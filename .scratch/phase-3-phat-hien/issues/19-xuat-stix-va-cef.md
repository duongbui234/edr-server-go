# 19: Xuất cảnh báo ra STIX và CEF

**What to build:** SOC Analyst xuất tối đa 100 cảnh báo để chia sẻ hoặc nạp vào hệ thống khác. Xem [spec Phase 3](../spec.md), nhu cầu 60–62, và [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 7.

**Blocked by:** [06 · Đổi trạng thái cảnh báo và nghiệm thu Đợt 1](06-doi-trang-thai-canh-bao.md)

**Status:** resolved

- [x] STIX 2.1 qua được kiểm bằng JSON Schema. Xuất hai lần cho cùng định danh.
- [x] Tên luật chứa dấu gạch đứng và xuống dòng vẫn cho đúng một dòng CEF. Có bộ mẫu CEF dùng chung cho Phase 5.
- [x] Có cảnh báo ngoài phạm vi thì từ chối cả yêu cầu. Quá 8 MiB thì báo rõ và đề nghị chọn ít hơn.
- [x] Xuất phải ghi được kiểm toán: khuôn, số lượng, danh sách cảnh báo. Read-only bị từ chối.

## Comments

**24/12/2026** Đã làm xong. Người dùng duyệt trước thay đổi LLD nên nhánh được merge vào `phase3/dot-3`, không chờ duyệt riêng.

| Tiêu chí | Bằng chứng |
| --- | --- |
| Bundle qua JSON Schema, xuất hai lần cùng ID | `TestBuildSTIXPassesSchema` (schema của OASIS chép vào repo), `TestBuildSTIXStableIdentifiers`, `TestExportAlertsBuildsFilesAndAudits` |
| Một dòng CEF, bộ mẫu chung | `internal/contract/alertcontract/testdata/cef/`, `TestBuildCEFMatchesSharedSamples`, `FuzzBuildCEFOneLinePerAlert` |
| Ngoài phạm vi từ chối cả yêu cầu; quá 8 MiB báo rõ | `TestExportAlertsStaysInsideGroupScope`, `TestExportAlertsCapsMachinesAndSize`, `TestConsoleExportsAlerts`, `alert-status.spec.ts` "Tệp quá cỡ…" |
| Kiểm toán, Read-only bị từ chối | `TestExportAlertsBuildsFilesAndAudits`, `TestExportAlertsRefusesReadOnly`, `TestExportAlertsNeedsAuditEvidence`, `TestConsoleExportsAlerts` |

Chốt lúc làm, **đề xuất của người viết, chưa chốt:** quy tắc lấy giá trị của CEF và cách dựng đối tượng STIX ([06.19 mục 7](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md)). Read-only bị chặn ở Identity & Access nên dòng kiểm toán của lần đó chỉ mang hành động `alerts.export`, không mang danh sách cảnh báo.

Còn lại: chưa nạp thử tệp STIX vào TIP thật (06.19 việc mở 5).
