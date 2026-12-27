# 08: Tắt, bật lại và gửi lại một khoảng giờ

**What to build:** Administrator tắt SIEM một giờ để bảo trì. Lúc bật lại, Console chỉ đúng khoảng chưa gửi và dẫn tới nút gửi lại khoảng đó. Xem [spec Phase 5](../spec.md), nhu cầu 19, 22, mục SIEM.

**Blocked by:** [06 · Cảnh báo của KT-05 hiện ở SIEM](06-canh-bao-hien-o-siem.md)

**Status:** ready-for-agent

- [x] Tắt thì bản tin mới không được gửi. Bật lại thì không tự gửi bù, Console nêu đúng khoảng chưa gửi, gồm cả dòng đã ghi mà SIEM chưa xác nhận. Nút Gửi lại gửi đúng khoảng đó theo offset (06.22 mục 6.1, 6.4).
- [x] Gửi lại được một khoảng giờ bất kỳ trong 7 ngày gần nhất, tính theo giờ bản tin lên topic. Khoảng cũ hơn thì bị từ chối kèm lý do.
- [x] Dòng gửi lại giữ nguyên ID bản tin và vẫn lọc theo mức độ tối thiểu.
- [x] Trong lúc gửi lại, cảnh báo mới tới SIEM không chậm hơn.
- [x] Console cho thấy lần gửi lại đang tới đâu. Giết Integration Service giữa chừng thì lần đó tiếp tục hoặc dừng đúng theo LLD, không treo.
- [x] Đổi địa chỉ SIEM thì phần đang chờ sang đích mới.
- [x] Mỗi lần gửi lại có đúng một bản ghi kiểm toán. SOC Analyst và Read-only bị từ chối.
- [x] Đổi đích khi đang gửi lại thì lần đó dừng, đích cũ không nhận thêm. Khoảng hết hạn lưu giữa chừng thì lần gửi lại hỏng, không báo xong (06.22 mục 6.4).

**Kết quả (28/12/2026):** Đã viết khoảng chưa gửi khi tắt, goroutine gửi lại (kết nối riêng, tối đa 500 dòng/giây), hai RPC, hai tuyến REST và phần khoảng chưa gửi, gửi lại trên trang Tích hợp. Migration `00001` của service này được sửa tại chỗ (thêm `siem_resend.truncated`, `next_offsets NOT NULL`) vì chưa có trên `main`. Các ô đã tick kiểm bằng test tích hợp `test/integration/integrationservice` (PostgreSQL, Redpanda và máy chủ TLS chạy trong test, xét theo ID bản tin bộ nhận có so với topic; ca giết dùng SIGKILL lên một tiến trình gửi riêng, không phải container) và test vitest, Playwright của Console với API giả. **Chưa chạy `lab-smoke`:** phần mới của nó (tắt, sinh một cảnh báo, bật lại, gửi lại đúng khoảng, sự kiện tới Filebeat đúng một dòng) mới kiểm `bash -n` và các biểu thức `jq`; CI chạy.

**Còn gửi lại mà không tới được:** SIEM đọc vào bộ nhớ, đóng sạch rồi chết, với dòng cũ hơn 5 phút; lô đang ghi dở (tối đa 50 dòng) lúc lời lưu đổi đích commit vẫn có thể sang đích cũ; bản ghi sai hợp đồng `alert` bị bỏ qua và lần đó vẫn `done`; khoảng chưa gửi được gửi lại theo mức tối thiểu lúc gửi lại, và nâng mức giữa một lần gửi lại thì dòng của kết nối đã đứt dưới mức mới không được ghi lại; theo giờ, bản ghi mang giờ lệch thứ tự quá 10 phút (chỉ có thể trước khi topic dùng `LogAppendTime`) có thể bị sót. **Báo hỏng dù có thể không thiếu:** theo giờ, topic thưa gần hạn 7 ngày; khoảng chưa gửi mới hết hạn một phần vẫn giữ nút "Gửi lại" và lần nào bấm cũng hỏng (gửi lại theo giờ lấy được phần còn). Topic bị tạo lại trong lúc tắt thì khoảng cũ thành `lost` mà chưa sinh cảnh báo hệ thống (ticket 09).
