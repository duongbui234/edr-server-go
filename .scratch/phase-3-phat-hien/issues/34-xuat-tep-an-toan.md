# 34: Xuất tệp an toàn

**What to build:** Tệp xuất không để lộ dữ liệu vừa bị chặn hoặc nằm ngoài quyền hiện tại của người tải, và không làm đầy kho lưu trữ. Người dùng huỷ được việc mình đã tạo. Xem [spec Phase 3](../spec.md), nhu cầu 73 và 75, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 8.4.

**Blocked by:** [33 · Xuất sự kiện ra CSV và JSON chạy nền](33-xuat-su-kien-chay-nen.md)

**Status:** resolved

- [x] Huỷ được việc đang chạy và xoá được tệp đã xong; có bản ghi `events.export_cancel`.
- [x] Có thêm phạm vi bị chặn khi đang xuất: phần đã ghi bị xoá, việc đọc lại từ đầu.
- [x] Có thêm phạm vi bị chặn sau khi xuất xong: tải nhận 409 `EXPORT_STALE`, tệp bị xoá.
- [x] Người tạo bị thu hẹp nhóm Máy hoặc mất quyền xuất thì không tải được tệp cũ.
- [x] Tổng tệp của mọi người quá trần thì không nhận việc mới, trả 503 `EXPORT_STORAGE_FULL`.
- [x] Đọc quá 30 phút thì việc hỏng với `EXPORT_TIMEOUT`. Kho hoặc Agent Management dừng thì thử lại giãn dần; quá 20 lần liên tiếp thì hỏng với `EXPORT_UNAVAILABLE`.
- [x] Lượt dọn xoá việc và tệp quá 24 giờ. Số đo có số việc theo trạng thái và dung lượng đang giữ.
- [x] Mỗi lý do hỏng hiện trên trang bằng một câu tiếng Việt nói phải làm gì tiếp.

## Comments

Bằng chứng theo thứ tự các dòng ở trên (`test/integration/export_test.go`, trừ chỗ ghi khác):

1. `TestExportCancelStopsAJobAndDeletesAFinishedFile`, `TestExportRoutes` (gateway), `events.spec` "Tệp xuất huỷ được việc đang chạy…".
2. `TestExportStartsOverWhenHoldsChangeMidway`.
3. `TestExportIsStaleWhenSomethingNewIsHeld`, `TestHoldsCovers` (`internal/eventread`).
4. `TestExportNeedsTheScopeItWasMadeWith`, `TestExportRoutePermissions`.
5. `TestExportStopsWhenStorageIsFull`, `TestExportRoutesMapErrors`.
6. `TestExportTimesOut`, `TestExportRetriesLaterAndLaterThenGivesUp`.
7. `TestExportPurgeRemovesExpiredJobs`, `TestExportMetricsShowJobsByStateAndBytesKept`, `TestRunRejectsBadExportLimits`.
8. `exports.test.ts` "mỗi lý do hỏng có một câu nói phải làm gì tiếp".

Chưa chạy trên lab: job scrape `event-search` mới ở `deploy/prometheus/prometheus.yaml`, kiểm ở ticket 37.

