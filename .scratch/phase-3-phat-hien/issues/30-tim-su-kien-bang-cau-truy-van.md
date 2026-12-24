# 30: Tìm sự kiện bằng câu truy vấn

**What to build:** SOC Analyst gõ câu cùng cú pháp với luật trên trang Sự kiện, thấy kết quả từ mới tới cũ, gửi được link cho đồng nghiệp và biến câu đó thành luật. Tìm quá 30 giây thì vẫn thấy phần đã tìm và bấm **Tìm tiếp**. Xem [spec Phase 3](../spec.md), nhu cầu 71 và 75, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 4, 5, 10, 11.

**Blocked by:** [29 · Cột tìm kiếm trong kho sự kiện](29-cot-tim-kiem-trong-kho.md)

**Status:** ready-for-agent

- [ ] Đã thử huỷ câu ở kho khi hết giờ bằng đúng tài khoản của Event Search, trước khi viết phần hết giờ. Không huỷ được thì theo cách dự phòng ở LLD 9.9 mục 17; việc mở 3 được đóng.
- [ ] `POST /api/v1/events/search` có CSRF, cho cả ba vai trò. Để trống câu thì ra mọi sự kiện trong khoảng. `GET /events` giữ nguyên.
- [ ] Kết quả đúng tập và đúng thứ tự ở mọi cỡ trang khi đối chiếu ngẫu nhiên với tính tay, có bản sao khác nhóm, dữ liệu bị chặn và dữ liệu hết hạn. Bản sao khớp mà lần ghi đầu không khớp thì không trả.
- [ ] Kho chậm, hết giờ giữa khoảng: trang ghi đã tìm tới đâu; **Tìm tiếp** ghép đủ, không thiếu không lặp. Danh sách rỗng mà chưa tìm hết thì không hiện "Không có sự kiện".
- [ ] Câu sai trả 400 `EVENT_QUERY_INVALID` kèm vị trí và lý do; ô nhập chỉ đúng chỗ và trình đọc màn hình đọc được lỗi. Khoảng quá 30 ngày bị từ chối kèm gợi ý thu hẹp.
- [ ] Dùng cursor với câu hoặc bộ lọc khác trả 400.
- [ ] Một người dùng hết 2 lượt của mình thì người khác vẫn tìm được; toàn instance không quá 8 lượt cùng lúc.
- [ ] Mỗi lượt tìm ghi `events.search` kèm câu, khoảng giờ và số dòng trước khi trả; ghi lỗi thì không trả dòng nào.
- [ ] Câu và khoảng giờ nằm trên URL; mở link ở phiên khác ra đúng câu đó, theo quyền của người mở.
- [ ] **Tạo luật** mở form luật với câu đã điền, chỉ hiện với người được sửa luật.
