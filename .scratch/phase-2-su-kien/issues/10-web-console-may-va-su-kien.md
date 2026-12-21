# 10: Web Console: ba mốc trên chi tiết Máy và trang Sự kiện

**What to build:** Chi tiết Máy hiện ba mốc, khoảng thiếu dữ liệu và **Xem sự kiện**; trang **Sự kiện** có bộ lọc, danh sách và chi tiết JSON. Xem [spec Phase 2](../spec.md), nhu cầu 37–44, 48–50; Q39–Q41; LLD 9.1 mục 5.1.

**Blocked by:** [03 · Đối chiếu mốc khi mở phiên và từ chối hàng đợi đã nghỉ](03-doi-chieu-moc-va-hang-doi-da-nghi.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md)

**Status:** resolved

- [x] Agent Management trả lần thấy cuối và lần nhận sự kiện cuối (heartbeat, khai báo khoảng và khôi phục mốc không làm mới) cùng các khoảng thiếu. Event Search trả lần ghi kho cuối.
- [x] Khoảng thiếu hiện thời điểm, luồng, lý do và số bản ghi nếu biết: loại 2 báo tạo lại hàng đợi, số mất chưa biết; loại 3 báo “Cần đối soát”. Loại 1 “Dữ liệu đã bị bỏ” có ca thử ở ticket 15.
- [x] **Xem sự kiện** mở trang Sự kiện với đúng `agent_id` của bản cài chọn trong lịch sử. Trang cũng mở trực tiếp từ thanh điều hướng.
- [x] Danh sách và chi tiết hiện tên Máy lúc nhận (“Chưa biết” khi rỗng), loại, kết quả, ID, giờ phát sinh, giờ nhận, giờ ghi kho và phiên bản từ cùng dòng logic. Chi tiết có JSON OCSF đã lọc, kể cả khi mở bằng ID. Lưu UTC, hiển thị theo giờ trình duyệt.
- [x] Tách trạng thái đang tải, rỗng, lỗi và chậm; không suy ra hết hạn lưu từ trang rỗng. Kho dừng thì chỉ phần phụ thuộc kho báo lỗi, hồ sơ và tình trạng kết nối của Máy vẫn xem được.
- [x] Vitest cho quy tắc riêng của frontend. Playwright cho luồng KT-05 → chi tiết Máy → Xem sự kiện → chi tiết sự kiện.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/10-web-console-may-va-su-kien`, merge `624e28e` vào `phase2/integration`. Lượt sửa cuối merge `e2f9d3e`.

Bằng chứng theo tiêu chí:

1. Agent Management: `TestCommitRecordsLastEventTimeForEventStreams`; `TestGapNoticeMovesCursorPastDroppedRecords` (khai báo khoảng không làm mới lần nhận sự kiện cuối); khoảng thiếu qua `GetMachine.receive_gaps`. Event Search: lần ghi kho cuối trong `TestEventSearchReadContract`.
2. Playwright "Mở Sự kiện từ chi tiết Máy, đổi bản cài và khoảng mất" (loại 2 và 3); loại 1 ở `phase1.spec.ts` "Hàng đợi đầy: chi tiết Máy hiện dữ liệu đã bị bỏ 42–1000" (ticket 15).
3. Cùng ca Playwright và "KT-05 qua chi tiết Máy, Xem sự kiện và chi tiết OCSF": nút **Xem sự kiện** mang `agent_id` của bản cài chọn; menu mở trang trực tiếp.
4. Ca KT-05 của `phase2.spec.ts` và `phase1.spec.ts` kiểm các cột và JSON OCSF đã lọc, kể cả khi mở bằng ID; `events.spec.ts` mở chi tiết qua ID khi tải lại.
5. `events.spec.ts` "kho lỗi không hiện thành trang rỗng…" và trạng thái "Ghi kho chậm"; `phase1.spec.ts`: dừng ClickHouse thì chỉ "Lần ghi kho cuối" báo lỗi.
6. Vitest `src/events/contracts.test.ts`, `src/events/class-labels.test.ts`, `src/machines/contracts.test.ts`; Playwright luồng KT-05 → chi tiết Máy → Xem sự kiện → chi tiết sự kiện.

Lượt sửa cuối:

- `c5f1da1`: tên Máy rỗng hiện "Chưa biết"; nhãn khoảng mất dùng chung giữa chi tiết Máy và Tình trạng thu thập.
- `780b2ee`: `last-ingest` không tự làm mới.
- `make lab-console` 11/11 ở `deeb55c`.

Lệch khỏi ticket: không có.

Việc còn mở: hai nguồn của class 2004 chưa tách trên bộ lọc (06.4 việc mở 13).
