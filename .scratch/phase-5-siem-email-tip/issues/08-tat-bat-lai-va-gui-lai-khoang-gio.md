# 08: Tắt, bật lại và gửi lại một khoảng giờ

**What to build:** Administrator tắt SIEM một giờ để bảo trì. Lúc bật lại, Console chỉ đúng khoảng chưa gửi và dẫn tới nút gửi lại khoảng đó. Xem [spec Phase 5](../spec.md), nhu cầu 19, 22, mục SIEM.

**Blocked by:** [06 · Cảnh báo của KT-05 hiện ở SIEM](06-canh-bao-hien-o-siem.md)

**Status:** ready-for-agent

- [ ] Tắt thì bản tin mới không được gửi. Bật lại thì không tự gửi bù, Console nêu đúng khoảng chưa gửi, gồm cả dòng đã ghi mà SIEM chưa xác nhận. Nút Gửi lại gửi đúng khoảng đó theo offset (06.22 mục 6.1, 6.4).
- [ ] Gửi lại được một khoảng giờ bất kỳ trong 7 ngày gần nhất, tính theo giờ bản tin lên topic. Khoảng cũ hơn thì bị từ chối kèm lý do.
- [ ] Dòng gửi lại giữ nguyên ID bản tin và vẫn lọc theo mức độ tối thiểu.
- [ ] Trong lúc gửi lại, cảnh báo mới tới SIEM không chậm hơn.
- [ ] Console cho thấy lần gửi lại đang tới đâu. Giết Integration Service giữa chừng thì lần đó tiếp tục hoặc dừng đúng theo LLD, không treo.
- [ ] Đổi địa chỉ SIEM thì phần đang chờ sang đích mới.
- [ ] Mỗi lần gửi lại có đúng một bản ghi kiểm toán. SOC Analyst và Read-only bị từ chối.
- [ ] Đổi đích khi đang gửi lại thì lần đó dừng, đích cũ không nhận thêm. Khoảng hết hạn lưu giữa chừng thì lần gửi lại hỏng, không báo xong (06.22 mục 6.4).
