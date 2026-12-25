# 33: Xuất sự kiện ra CSV và JSON chạy nền

**What to build:** SOC Analyst xuất kết quả đang tìm ra tệp để phân tích ở công cụ khác, rời trang trong lúc chờ và tải tệp trong 24 giờ. Xem [spec Phase 3](../spec.md), nhu cầu 73 và 75, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 8, 10, 11.

**Blocked by:** [30 · Tìm sự kiện bằng câu truy vấn](30-tim-su-kien-bang-cau-truy-van.md)

**Status:** resolved

- [x] SQL ở LLD 9.9 mục 8.2 đã chạy trên PostgreSQL thật trước khi viết mã.
- [x] Bấm **Xuất** thì tạo việc chạy nền. Trang Tệp xuất hiện số sự kiện đã lấy, tệp tải được và giờ hết hạn; quá 24 giờ thì không tải được nữa.
- [x] CSV có BOM, đúng các cột của LLD, ô công thức được chặn. JSON là mỗi dòng một sự kiện, đã bỏ trường nội bộ.
- [x] Tệp có đúng các sự kiện mà câu đó tìm ra, mới nhất trước; sự kiện vào kho sau lúc tạo việc không có trong tệp.
- [x] 100.000 sự kiện thì xuất xong; 100.001 thì việc hỏng với `EXPORT_TOO_LARGE`, không còn mảnh tệp nào.
- [x] Event Search tự hỏi Agent Management phạm vi đang bị chặn, bằng chứng chỉ client riêng. Dữ liệu đang bị chặn không có trong tệp; không hỏi được thì việc chờ, không xuất thiếu kiểm tra.
- [x] Dừng Event Search giữa chừng: bản khác làm tiếp, tệp đủ và không lặp dòng. Hai bản chạy cùng lúc không cùng làm một việc.
- [x] Mỗi người một việc chưa xong, việc thứ hai trả 409 `EXPORT_IN_PROGRESS`. Read-only nhận 403; tải tệp của người khác nhận 404.
- [x] Tạo việc và mỗi lần tải ghi `events.export`, `events.export_download` trước khi trả; ghi lỗi thì không trả.

## Comments

24/12/2026, xong trên nhánh `phase3/dot-5-ticket-33`. Bằng chứng theo từng dòng:

1. SQL mục 8.2 chạy trên PostgreSQL 16.16 dùng một lần trước khi viết mã: hai bảng, ba index, quyền của role runtime, việc thứ hai của cùng người bị từ chối, nhận việc và nhận lại khi thẻ hết hạn.
2. `events.spec` "Xuất tạo việc chạy nền…"; `TestExportRefusesWhoAndWhatItShould` (quá hạn thì `NotFound`).
3. `TestExportWritesWhatTheSearchFinds`, `TestExportJSONLinesDropInternalFields`.
4. `TestExportWritesWhatTheSearchFinds`, `TestSearchStopsAtTheIngestMark`.
5. `TestExportAtTheRealRowLimit` (100.000 xong, 100.001 hỏng, 0 mảnh), `TestExportStopsPastTheRowLimit`.
6. `TestExportWaitsAndResumesWithoutRepeating`, `TestEventSearchClientPairOnlyReadsUplinkHolds`, `TestProvisionInternalCAAddsClientPairForEventSearch`.
7. `TestExportWaitsAndResumesWithoutRepeating`, `TestExportIsDoneByOneInstanceAtATime`.
8. `TestExportRefusesWhoAndWhatItShould`, `TestExportRoutesMapErrors`, `TestExportRoutePermissions`.
9. `TestExportRefusesWhoAndWhatItShould`.

Đo trên lab test: xuất 100.000 sự kiện mất khoảng 6 giây, 26 giây khi bật `-race`. Cột `holds` đã lưu nhưng chưa được so lại; đó là việc của ticket 34.
