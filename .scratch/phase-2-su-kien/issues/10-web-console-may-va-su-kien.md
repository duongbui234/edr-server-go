# 10: Web Console: ba mốc trên chi tiết Máy và trang Sự kiện

**What to build:** Chi tiết Máy hiện ba mốc, khoảng thiếu dữ liệu và **Xem sự kiện**; trang **Sự kiện** có bộ lọc, danh sách và chi tiết JSON. Xem [spec Phase 2](../spec.md), nhu cầu 37–44, 48–50; Q39–Q41; LLD 9.1 mục 5.1.

**Blocked by:** [03 · Đối chiếu mốc khi mở phiên và từ chối hàng đợi đã nghỉ](03-doi-chieu-moc-va-hang-doi-da-nghi.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md)

**Status:** ready-for-agent

- [ ] Agent Management trả lần thấy cuối và lần nhận sự kiện cuối (heartbeat, khai báo khoảng và khôi phục mốc không làm mới) cùng các khoảng thiếu. Event Search trả lần ghi kho cuối.
- [ ] Khoảng thiếu hiện thời điểm, luồng, lý do và số bản ghi nếu biết: loại 2 báo tạo lại hàng đợi, số mất chưa biết; loại 3 báo “Cần đối soát”. Loại 1 “Dữ liệu đã bị bỏ” có ca thử ở ticket 15.
- [ ] **Xem sự kiện** mở trang Sự kiện với đúng `agent_id` của bản cài chọn trong lịch sử. Trang cũng mở trực tiếp từ thanh điều hướng.
- [ ] Danh sách và chi tiết hiện tên Máy lúc nhận (“Chưa biết” khi rỗng), loại, kết quả, ID, giờ phát sinh, giờ nhận, giờ ghi kho và phiên bản từ cùng dòng logic. Chi tiết có JSON OCSF đã lọc, kể cả khi mở bằng ID. Lưu UTC, hiển thị theo giờ trình duyệt.
- [ ] Tách trạng thái đang tải, rỗng, lỗi và chậm; không suy ra hết hạn lưu từ trang rỗng. Kho dừng thì chỉ phần phụ thuộc kho báo lỗi, hồ sơ và tình trạng kết nối của Máy vẫn xem được.
- [ ] Vitest cho quy tắc riêng của frontend. Playwright cho luồng KT-05 → chi tiết Máy → Xem sự kiện → chi tiết sự kiện.
