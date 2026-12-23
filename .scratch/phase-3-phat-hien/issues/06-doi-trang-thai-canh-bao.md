# 06: Đổi trạng thái cảnh báo và nghiệm thu Đợt 1

**What to build:** SOC Analyst nhận xử lý, đóng, đánh dấu báo nhầm hoặc mở lại tối đa 100 cảnh báo một lần, và xem được ai đã đổi. Ticket này nghiệm thu cả Đợt 1. Xem [spec Phase 3](../spec.md), nhu cầu 14–22, và [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 5, 10, 13.

**Blocked by:** [03 · `certutil -urlcache` trên KT-05 thành một cảnh báo](03-certutil-thanh-canh-bao.md), [04 · Trang Cảnh báo: danh sách và chi tiết](04-trang-canh-bao-danh-sach-va-chi-tiet.md)

**Status:** ready-for-agent

- [ ] Đủ 16 cặp trạng thái trước và sau: chỉ các bước chuyển hợp lệ được nhận.
- [ ] "Cảnh báo sai" thiếu lý do hoặc lý do chỉ có khoảng trắng bị từ chối ở API và ở database. "Đã xử lý" thì lý do để trống được.
- [ ] Hai người cùng đổi: người sau nhận thông báo xung đột. Một trong 100 cảnh báo vừa bị đổi thì không cảnh báo nào trong lô bị đổi.
- [ ] Lịch sử, trạng thái và kiểm toán ghi cùng nhau; kiểm toán lỗi thì không đổi gì. Read-only bị từ chối và có dòng kiểm toán.
- [ ] Lần khớp mới không mở lại cảnh báo đã đóng. Đầu trang luôn hiện số cảnh báo đã xử lý còn tiếp diễn, kể cả khi bằng 0.
- [ ] **Nghiệm thu Đợt 1 trong lab:** KT-05 chạy `certutil` ba lần, trang Cảnh báo có một cảnh báo số lần 3, phát lại vẫn 3, SOC Analyst đổi được trạng thái.
