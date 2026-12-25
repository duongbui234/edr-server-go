# 42: Đối chiếu IoC mới với 7 ngày đã qua

**What to build:** Nhập một IoC thì SOC biết ngay 7 ngày qua đã có Máy nào chạm tới nó chưa, bằng cảnh báo thật. Xem [spec Phase 3](../spec.md), nhu cầu 80, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 3.4, 5.1, 8, 9.

**Blocked by:** [39 · Thu hồi, loại trừ IoC và xoá danh sách](39-thu-hoi-loai-tru-ioc.md), [40 · Sự kiện mới khớp IoC thành cảnh báo](40-su-kien-moi-khop-ioc-thanh-canh-bao.md)

**Status:** ready-for-agent

- [ ] IoC khớp một sự kiện của 6 ngày trước có một cảnh báo; sự kiện 8 ngày trước thì không.
- [ ] Nhập lại cùng tệp không thêm cảnh báo. Chỉ các giá trị trước đó chưa hiệu lực mới được đối chiếu lùi; bỏ loại trừ một giá trị cũng vậy.
- [ ] Không hở và không chồng giữa phần lùi và phần quét sự kiện mới, kể cả khi nhập đúng lúc sự kiện đang tới.
- [ ] Trang IoC hiện tiến độ từng danh sách, xong thì có liên kết tới các cảnh báo nguồn IoC.
- [ ] Dừng Detection engine giữa chừng rồi chạy lại: làm tiếp, không báo lặp.
- [ ] Thu hồi hoặc loại trừ một giá trị khi đang đối chiếu lùi: phần còn lại không báo giá trị đó.
- [ ] Nhập khi luật đang tạm dừng: việc đối chiếu lùi chờ, chạy khi luật chạy lại.
- [ ] Đối chiếu lùi không làm chậm việc quét sự kiện mới, và không tính vào "còn X giờ chưa quét" của trang Luật.
