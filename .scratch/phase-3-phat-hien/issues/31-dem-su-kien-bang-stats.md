# 31: Đếm sự kiện bằng `stats count by`

**What to build:** SOC Analyst thêm `| stats count by <trường>` vào câu và thấy chuyện này xảy ra bao nhiêu lần, ở những Máy hay người dùng nào. Xem [spec Phase 3](../spec.md), nhu cầu 71 và 75, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 4, 6.

**Blocked by:** [30 · Tìm sự kiện bằng câu truy vấn](30-tim-su-kien-bang-cau-truy-van.md)

**Status:** resolved

- [x] Câu có `stats` hiện bảng đếm thay cho danh sách; thêm `where count > N` thì chỉ còn nhóm vượt ngưỡng.
- [x] Mỗi sự kiện chỉ đếm một lần dù được gửi lại hai lần; tổng khớp với tính tay trên dữ liệu ngẫu nhiên.
- [x] Bảng có tối đa 1.000 nhóm lớn nhất, kèm tổng số nhóm, tổng số sự kiện và số sự kiện không có trường đó.
- [x] Quá 20.000 nhóm trả 400 `EVENT_TOO_MANY_GROUPS` kèm gợi ý. Hết giờ thì báo lỗi, không hiện số nào.
- [x] Chỉ đếm theo giờ phát sinh; đang chọn giờ nhận thì trang nói rõ vì sao không đếm được.
- [x] Bấm một nhóm thì mở danh sách sự kiện của đúng nhóm đó.
- [x] **Sao chép CSV** chép bảng đếm, ô bắt đầu bằng ký tự công thức được chặn.
- [x] **Tạo luật** từ câu có `stats` mà chưa có ngưỡng thì form báo thiếu ngưỡng.

## Comments

**24/12/2026** Đã làm xong trên nhánh `phase3/dot-5-ticket-31`. Bằng chứng:

- `TestTallyMatchesHandComputation`: số đếm khớp tính tay trên dữ liệu ngẫu nhiên có bản sao khác nhóm, bị chặn, hết hạn, chữ hoa thường lẫn lộn; mở từng nhóm ra đúng số sự kiện đã đếm, kể cả nhóm không có trường.
- `TestEventSearchCountsByField`: bảng đếm, ngưỡng, mở nhóm, giờ nhận bị từ chối kèm vị trí, gửi lại vẫn đếm một lần, hết giờ không trả số, 20.001 giá trị trả `EVENT_TOO_MANY_GROUPS`, kiểm toán.
- `internal/eventread`: lát co giãn, hết bộ nhớ thì co lát, hết giờ không trả số dở, trần 20.000 nhóm.
- `events.spec`: bảng đếm, mở nhóm, **Sao chép CSV** chặn công thức, lỗi quá nhiều nhóm không hiện số.
- **Tạo luật** từ câu có `stats` không ngưỡng: form luật kiểm câu và báo thiếu `where count`, như trước.

Chốt lúc viết mã: số sự kiện không có trường đếm nằm ở dòng tóm tắt, không phải một dòng của bảng, để `where count > N` chỉ còn các nhóm vượt ngưỡng. **Sao chép CSV** chép đúng các dòng của bảng.
