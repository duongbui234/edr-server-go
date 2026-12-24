# 31: Đếm sự kiện bằng `stats count by`

**What to build:** SOC Analyst thêm `| stats count by <trường>` vào câu và thấy chuyện này xảy ra bao nhiêu lần, ở những Máy hay người dùng nào. Xem [spec Phase 3](../spec.md), nhu cầu 71 và 75, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 4, 6.

**Blocked by:** [30 · Tìm sự kiện bằng câu truy vấn](30-tim-su-kien-bang-cau-truy-van.md)

**Status:** ready-for-agent

- [ ] Câu có `stats` hiện bảng đếm thay cho danh sách; thêm `where count > N` thì chỉ còn nhóm vượt ngưỡng.
- [ ] Mỗi sự kiện chỉ đếm một lần dù được gửi lại hai lần; tổng khớp với tính tay trên dữ liệu ngẫu nhiên.
- [ ] Bảng có tối đa 1.000 nhóm lớn nhất, kèm tổng số nhóm, tổng số sự kiện và số sự kiện không có trường đó.
- [ ] Quá 20.000 nhóm trả 400 `EVENT_TOO_MANY_GROUPS` kèm gợi ý. Hết giờ thì báo lỗi, không hiện số nào.
- [ ] Chỉ đếm theo giờ phát sinh; đang chọn giờ nhận thì trang nói rõ vì sao không đếm được.
- [ ] Bấm một nhóm thì mở danh sách sự kiện của đúng nhóm đó.
- [ ] **Sao chép CSV** chép bảng đếm, ô bắt đầu bằng ký tự công thức được chặn.
- [ ] **Tạo luật** từ câu có `stats` mà chưa có ngưỡng thì form báo thiếu ngưỡng.
