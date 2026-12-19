# 15: Hàng đợi đầy và khai báo khoảng đã bỏ

**What to build:** Agent giả lập giới hạn hàng đợi, bỏ telemetry cũ nhất khi đầy và khai báo bằng `GapNotice`; Agent Management ghi khoảng loại 1 và dời mốc qua khoảng đó. Xem [spec Phase 2](../spec.md), nhu cầu 15–17; Q20–Q21; 06.1 mục “Khai báo khoảng đã bỏ”.

**Blocked by:** [03 · Đối chiếu mốc khi mở phiên và từ chối hàng đợi đã nghỉ](03-doi-chieu-moc-va-hang-doi-da-nghi.md), [10 · Web Console: ba mốc trên chi tiết Máy và trang Sự kiện](10-web-console-may-va-su-kien.md)

**Status:** ready-for-agent

- [ ] Simulator giới hạn 64 MiB payload chờ gửi mỗi Agent, cảnh báo từ 80%, nghiêm trọng từ 95%; đo riêng dung lượng SQLite thực tế. Ca thử đầy dùng 64 KiB.
- [ ] Khi đầy: bỏ telemetry cũ nhất trước, giữ cảnh báo tại máy và lịch sử bảo vệ. Nếu chỉ còn dữ liệu ưu tiên mà vẫn thiếu chỗ: từ chối bản ghi mới, báo lỗi, tăng bộ đếm, giữ nguyên dữ liệu đã xếp hàng.
- [ ] Khoảng bỏ được ghi bền trong cùng giao dịch xoá. Khi nối lại, trừ phần server đã xác nhận, gửi `GapNotice` trước, chờ xác nhận rồi mới gửi phần còn lại. Thử khởi động lại ngay sau khi bỏ dữ liệu và ngay sau khi server ghi khoảng.
- [ ] RPC `DeclareGap` kiểm phiên, epoch, luồng, lý do và số lượng; ghi khoảng loại 1, xoá chỗ giữ trong khoảng, dời mốc trong cùng giao dịch; không phát sự kiện giả lên bus. Khai từ 50 khi mốc còn 41 trả `INVALID_GAP` kèm số cần nhận 42. `GapNotice` tính vào giới hạn một lô chờ `Ack` của luồng.
- [ ] Ca mốc 41, Agent bỏ 42–1000: chi tiết Máy hiện “Dữ liệu đã bị bỏ” với luồng, giờ và 959 bản ghi; server nhận tiếp 1001; lần nhận sự kiện cuối không đổi vì khai báo khoảng.
