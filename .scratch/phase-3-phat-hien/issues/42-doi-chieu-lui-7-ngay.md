# 42: Đối chiếu IoC mới với 7 ngày đã qua

**What to build:** Nhập một IoC thì SOC biết ngay 7 ngày qua đã có Máy nào chạm tới nó chưa, bằng cảnh báo thật. Xem [spec Phase 3](../spec.md), nhu cầu 80, và [06.17](../../../docs/06-thiet-ke-chi-tiet/17-ioc.md) mục 3.4, 5.1, 8, 9.

**Blocked by:** [39 · Thu hồi, loại trừ IoC và xoá danh sách](39-thu-hoi-loai-tru-ioc.md), [40 · Sự kiện mới khớp IoC thành cảnh báo](40-su-kien-moi-khop-ioc-thanh-canh-bao.md)

**Status:** resolved

- [x] IoC khớp một sự kiện của 6 ngày trước có một cảnh báo; sự kiện 8 ngày trước thì không.
- [x] Nhập lại cùng tệp không thêm cảnh báo. Chỉ các giá trị trước đó chưa hiệu lực mới được đối chiếu lùi; bỏ loại trừ một giá trị cũng vậy.
- [x] Không hở và không chồng giữa phần lùi và phần quét sự kiện mới, kể cả khi nhập đúng lúc sự kiện đang tới.
- [x] Trang IoC hiện tiến độ từng danh sách, xong thì có liên kết tới các cảnh báo nguồn IoC.
- [x] Dừng Detection engine giữa chừng rồi chạy lại: làm tiếp, không báo lặp.
- [x] Thu hồi hoặc loại trừ một giá trị khi đang đối chiếu lùi: phần còn lại không báo giá trị đó.
- [x] Nhập khi luật đang tạm dừng: việc đối chiếu lùi chờ, chạy khi luật chạy lại.
- [x] Đối chiếu lùi không làm chậm việc quét sự kiện mới, và không tính vào "còn X giờ chưa quét" của trang Luật.

## Comments

24/12/2026, xong. Bằng chứng:

- `test/integration/detection_ioc_test.go`: sự kiện 6 ngày trước ra cảnh báo, 8 ngày trước thì không; nhập đúng lúc sự kiện đang tới thì mỗi sự kiện được đếm đúng một lần; Detection engine khởi động lại thì làm tiếp, không báo lặp.
- `test/integration/detectionengine/ioc_test.go`: chỉ giá trị mới được tìm; thu hồi giữa chừng; luật tạm dừng thì chờ; khoảng `overflow` giữ đúng tập giá trị; khoảng `released` bắt đầu từ 7 ngày trước; tiến độ theo danh sách và số đo `edr_ioc_retro_remaining_seconds`. Nhập lại cùng tệp và bỏ loại trừ đã có test từ ticket 38 và 39.
- `web/console/tests/ioc.spec.ts`: cột "Đối chiếu lùi" và liên kết tới cảnh báo nguồn IoC.

Liên kết "cảnh báo nguồn IoC" lọc theo nguồn, chưa lọc theo danh sách: API cảnh báo không có bộ lọc đó.

Sửa thêm: ở luật Đối chiếu IoC, lời nhắc của đoạn quá nhiều kết quả nay bảo thu hồi hoặc loại trừ IoC gây nhiễu, thay cho "thu hẹp luật" là việc không làm được với luật này.
