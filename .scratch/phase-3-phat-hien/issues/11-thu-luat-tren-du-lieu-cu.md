# 11: Thử luật trên 1–7 ngày dữ liệu cũ

**What to build:** SOC Analyst biết luật sẽ báo bao nhiêu lần trước khi bật. Xem [spec Phase 3](../spec.md), nhu cầu 32, và [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) mục 7, 10, 13.

**Blocked by:** [10 · Bật, chạy thử trên sự kiện mới và tạm dừng luật](10-bat-chay-thu-va-tam-dung-luat.md)

**Status:** ready-for-agent

- [ ] Chọn khoảng 1–7 ngày, thấy tiến độ, số cảnh báo dự kiến và vài kết quả mẫu. Không có cảnh báo thật nào được tạo.
- [ ] Lượt thử chạy riêng, không làm chậm luật đang chạy; huỷ được giữa chừng.
- [ ] Đã chạy thử, kể cả không khớp gì, thì lần bật sau không hỏi xác nhận nữa.
- [ ] Lượt thử bị cắt vì quá nhiều kết quả thì ghi rõ là chưa đủ.
- [ ] Dừng Detection engine giữa lượt thử rồi chạy lại: lượt thử làm tiếp.
