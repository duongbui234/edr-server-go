# 21: Khai nguồn TAXII và kéo thử

**What to build:** Administrator khai một collection TAXII 2.1 rồi bấm kéo thử. Console cho thấy nguồn trả về bao nhiêu IoC và bỏ qua bao nhiêu vì sao, trước khi nó tạo ra cảnh báo nào. Xem [spec Phase 5](../spec.md), nhu cầu 38, 39, mục Nguồn IoC và STIX.

**Blocked by:** [10 · Nghiệm thu Đợt 1](10-nghiem-thu-dot-1.md), [20 · Nhập tệp STIX bằng tay](20-nhap-tep-stix-bang-tay.md)

**Status:** resolved

- [x] Lab có máy chủ TAXII giả lập, điều khiển được nội dung, phân trang và lỗi.
- [x] Khai được Basic, token Bearer hoặc không đăng nhập, và CA nội bộ.
- [x] Kéo thử hiện số nhận và số bỏ qua theo từng lý do, theo cùng quy tắc đọc với ticket 20. Chưa có IoC nào có hiệu lực.
- [x] Nguồn chưa kéo thử được thì không bật được.
- [x] Sai mật khẩu, không có collection, máy chủ không nói TAXII 2.1: mỗi ca một lý do riêng.
- [x] CA sai, tên máy sai, chứng chỉ hết hạn và địa chỉ bị chặn xử lý như ở ticket 05, kể cả khi máy chủ chuyển hướng tới địa chỉ bị chặn.
- [x] Máy chủ trả phản hồi rất lớn hoặc phân trang không hết thì lần kéo dừng ở giới hạn, không làm cạn bộ nhớ.
- [x] Đổi địa chỉ nguồn thì mật khẩu và token đã lưu được xử lý theo LLD của ticket 01.
- [x] Chỉ Administrator khai và kéo thử được, có kiểm toán. Mật khẩu và token không có trong log, kiểm toán, lỗi hay phản hồi API.
- [x] Theo LLD (Đ41): không theo chuyển hướng HTTP nào, kể cả tới địa chỉ được phép.

## Comments

28/12/2026. Làm theo 06.22 mục 33–48, phần của ticket 21; chỗ mã làm khác đã sửa vào 06.22 (dòng **Thay đổi** nêu ticket 21).

- Đã chạy, đạt: `make check-fast`; `go test -race -count=1 -p 1 -parallel 4` cho `test/integration/integrationservice/` và `test/integration/identityaccess/`; `make console-check`; fuzz `FuzzParseEnvelope` 60 giây; `docker compose config --no-interpolate`; `bash -n scripts/lab-env.sh`.
- Ô 1: server giả điều khiển được nội dung, phân trang và lỗi (test tích hợp dùng nó; lệnh `set` có test) và đã khai trong Compose, nhưng **chưa build image, chưa chạy lab Compose và chưa chạy khối sinh chứng chỉ mới của `scripts/lab-env.sh`**. Ticket 27 chạy.
- Chưa chạy: `make check`, lab, `make lab-upgrade`. Code review làm riêng.
- Thứ tự nâng cấp: Integration Service và Identity & Access trước, API Gateway và Console sau (06.22 mục 44.2).
- Ticket sau làm: vòng kéo, bản chép, giao sang Detection engine, `Retry-After`, chặn mốc nằm ở tương lai, số đo mục 44.1 (ticket 22 trở đi), xác nhận bản kéo (23), xoá nguồn (26). Đ53 còn chờ người dùng, không thuộc ticket này.
