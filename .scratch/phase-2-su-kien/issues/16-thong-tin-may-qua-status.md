# 16: Thông tin Máy qua `Status` và chặng Agent

**What to build:** Thông tin Máy đi qua `Status` trên `agent.status`, tách khỏi tin kết nối của Phase 1; chặng Agent của Tình trạng thu thập có số liệu từ mốc 2B. Xem [spec Phase 2](../spec.md), nhu cầu 51, 57; Q19, Q37; 06.1 việc mở 14; LLD 9.1 mục 5.2.

**Blocked by:** [11 · Tình trạng thu thập](11-tinh-trang-thu-thap.md), [15 · Hàng đợi đầy và khai báo khoảng đã bỏ](15-hang-doi-day-va-khai-bao-khoang.md)

**Status:** resolved

- [x] Phân loại tin bằng hai header loại và phiên bản theo 06.1; tin thiếu cả hai là tin kết nối Phase 1. Thử thiếu một header, sai phiên bản, key sai và tin trùng. Nâng bên đọc trước bên phát.
- [x] Tên Máy trong `Status` là trường optional để phân biệt thiếu hẳn với chuỗi rỗng. Cập nhật hồ sơ Máy không đổi tên Máy lúc nhận của sự kiện cũ.
- [x] Xen kẽ nối, ngắt, bản gộp Phase 1 và `Status` mới: tin cũ không làm phiên đã đóng thành online. Cập nhật thông tin Máy và tình trạng kết nối độc lập.
- [ ] `Status` mang số bản ghi và byte payload chờ gửi cùng tuổi bản ghi chờ lâu nhất. Agent Management giữ bản mới nhất của bản cài hiện hành cùng giờ nhận `Status`, xuất gauge có nhãn nhóm kèm giờ nhận. Tuổi số đo tính từ giờ nhận `Status`; quá 90 giây là “Chưa có số liệu”.
- [x] Ghi ba trường hàng đợi là đề xuất chờ đội Agent xác nhận (LLD 9.1 việc mở 6).

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/16-thong-tin-may-qua-status`, merge `8530629` vào `phase2/integration`. Lượt sửa cuối merge `2669743`.

Bằng chứng theo tiêu chí:

1. `TestStatusConsumerAppliesStatus`: thiếu một header, sai phiên bản, loại lạ, header lặp, protobuf hỏng, key sai, tin trùng hoặc cũ hơn, tin Phase 1 không có header. Nâng bên đọc trước: 06.1 ghi thứ tự; Gateway chưa bật đường ghi `Status` thì trả `UNSUPPORTED_VERSION`. `TestStatusUplinkPublishesAgentStatus`, `TestGatewayChecksStatusBatch`.
2. Cùng test: tên Máy optional; tên Máy lúc nhận của lô đã giữ chỗ giữ nguyên khi hồ sơ đổi tên.
3. Cùng test: tin cũ và `Status` không làm phiên đã đóng thành online; thông tin Máy và tình trạng kết nối cập nhật độc lập.
4. **Để trống.** `Status` mang số bản ghi, byte và tuổi bản ghi chờ lâu nhất; Agent Management giữ bản mới nhất cùng giờ nhận và xuất gauge theo nhóm (`TestAgentStageGauges`). Phần "quá 90 giây là Chưa có số liệu" đã đổi theo quyết định người dùng 20/12/2026 (spec Further Notes, "Chặng Agent của Tình trạng thu thập"): bản cài quá 90 giây ra khỏi tổng của nhóm, Agent Management xuất số bản cài bị bỏ, Console hiện số này, Agent Management và Event Search tính tuổi cùng một cách. Lượt sửa cuối `a686306`: `TestCollectionAgentStage` (ca biên 85 giây lúc scrape, đọc ở scrape + 10 giây), `TestAgentStageGauges`, Playwright `collection.spec.ts` "Chặng Agent hiện số bản cài ngừng gửi Status…".
5. LLD 9.1 việc mở 6 ghi ba trường hàng đợi chờ đội Agent xác nhận.

Lượt sửa cuối: `a686306` (tiêu chí 4), `ea61f44` (tên Máy rỗng hiện "Chưa biết").

Lệch khỏi ticket: tiêu chí 4 theo quyết định người dùng 20/12/2026; LLD 9.1 mục 5.2 ghi **Đã chốt**.

Việc còn mở: ba trường hàng đợi và nhịp gửi `Status` của EDR Agent thật (LLD 9.1 việc mở 6, 04.2 mục 11); tên và giá trị hai header, schema `Status` (06.1 việc mở 14, bản nháp).
