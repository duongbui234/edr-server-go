# 21: Khai nguồn TAXII và kéo thử

**What to build:** Administrator khai một collection TAXII 2.1 rồi bấm kéo thử. Console cho thấy nguồn trả về bao nhiêu IoC và bỏ qua bao nhiêu vì sao, trước khi nó tạo ra cảnh báo nào. Xem [spec Phase 5](../spec.md), nhu cầu 38, 39, mục Nguồn IoC và STIX.

**Blocked by:** [10 · Nghiệm thu Đợt 1](10-nghiem-thu-dot-1.md), [20 · Nhập tệp STIX bằng tay](20-nhap-tep-stix-bang-tay.md)

**Status:** ready-for-agent

- [ ] Lab có máy chủ TAXII giả lập, điều khiển được nội dung, phân trang và lỗi.
- [ ] Khai được Basic, token Bearer hoặc không đăng nhập, và CA nội bộ.
- [ ] Kéo thử hiện số nhận và số bỏ qua theo từng lý do, theo cùng quy tắc đọc với ticket 20. Chưa có IoC nào có hiệu lực.
- [ ] Nguồn chưa kéo thử được thì không bật được.
- [ ] Sai mật khẩu, không có collection, máy chủ không nói TAXII 2.1: mỗi ca một lý do riêng.
- [ ] CA sai, tên máy sai, chứng chỉ hết hạn và địa chỉ bị chặn xử lý như ở ticket 05, kể cả khi máy chủ chuyển hướng tới địa chỉ bị chặn.
- [ ] Máy chủ trả phản hồi rất lớn hoặc phân trang không hết thì lần kéo dừng ở giới hạn, không làm cạn bộ nhớ.
- [ ] Đổi địa chỉ nguồn thì mật khẩu và token đã lưu được xử lý theo LLD của ticket 01.
- [ ] Chỉ Administrator khai và kéo thử được, có kiểm toán. Mật khẩu và token không có trong log, kiểm toán, lỗi hay phản hồi API.
- [ ] Theo LLD (Đ41): không theo chuyển hướng HTTP nào, kể cả tới địa chỉ được phép.
