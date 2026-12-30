# 18: Giữ lại bản bất thường và nhắc khi quá lâu không có bản mới

**What to build:** Nhóm thử có dấu hiệu xấu thì bản mới dừng ở đó và SOC được báo. Quá 7 ngày không ai nhập bản mới cũng được báo. Xem [spec Phase 6](../spec.md), nhu cầu 36, 42, ca bắt buộc của bộ nhận diện.

**Blocked by:** [17 · Nhóm thử nhận trước, ổn thì tự ra mọi Máy](17-nhom-thu-truoc.md)

**Status:** ready-for-agent

- [ ] Giữ lại khi 24 giờ chưa Máy nào nạp, có Máy nạp lỗi, hoặc nhóm thử có quá 10 tệp bị cách ly trong thời gian thử. Trang nói rõ lý do.
- [ ] Không Máy nào ngoài nhóm thử nhận bản bị giữ. Administrator cho đi tiếp hoặc bỏ.
- [ ] Một cảnh báo hệ thống cho mỗi lần giữ, mức Trung bình.
- [ ] Nhắc 7 ngày chỉ tính sau lần nhập đầu tiên, không nhắc lặp mỗi giờ.

**Thêm theo [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện), đã duyệt (tự duyệt, 30/12/2026).** Phần của ticket này ở mục 38.

- [ ] Hết giờ thử mà Máy thử im lặng hoặc chưa chạy được bản này: đợi thêm tối đa 24 giờ rồi giữ lại và báo. Đã chốt (người dùng, 30/12/2026, Q39).
- [ ] Còn hai lý do giữ nữa: gói không còn trong kho, database vừa khôi phục (mục 26.4).
- [ ] Đường sự kiện cách ly kẹt thì số tệp Agent tự đếm trong `Status` vẫn làm bản bị giữ khi quá 10 tệp (mục 26.3).
- [ ] Cho đi tiếp thì không bị giữ lại vì đúng lỗi và đúng tệp đã xem. Máy khác lỗi hay thêm hơn 10 tệp mới thì giữ lại lần nữa, là một cảnh báo mới. Tình hình xấu đi trong lúc người bấm đang xem thì phải xem lại, không cho qua.
- [ ] Ba con số trên trang, kết luận của lượt quét và nút Cho đi tiếp đọc từ cùng câu lệnh (mục 26.3, 26.4). Máy báo lỗi hay im lặng rồi bị gỡ, cài lại, rời nhóm thì vẫn tính, tới khi có người thấy con số đó và bấm Cho đi tiếp (ca 100, 117, 118).
- [ ] Máy đã được cho qua mà hỏng vì lý do khác, hoặc chạy được rồi mới hỏng, thì giữ bản lại lần nữa (ca 101, 122).
- [ ] Cho đi tiếp không xoá số lần chết: Máy đã chết vì bản này vẫn là chưa ổn tới khi chạy yên đủ 8 giờ (ca 129). Nút này không áp vào một bản chỉ bị tạm dừng (ca 137).
- [ ] Hộp Cho đi tiếp nêu số Máy sẽ không thử lại vì đã chết hoặc không trả lời ba lần (mục 26.5, 33).
- [ ] Bỏ bản này sinh một lệnh rút: Máy thử đã nạp phải rời nó, kể cả Máy đang tắt, Máy vừa được phép nạp đúng lúc đó, và Máy từng chết vì bản đang phát hành (ca 57, 114).
- [ ] Bản kê tệp cách ly cũ không làm bản mới bị giữ.
- [ ] Lời nhắc 7 ngày lặp tối đa mỗi 7 ngày.
