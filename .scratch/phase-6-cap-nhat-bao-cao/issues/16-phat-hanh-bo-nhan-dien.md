# 16: Phát hành bộ nhận diện mã độc

**What to build:** Administrator bấm Phát hành, mọi Máy lên bản mới và chỉ tải những tệp đã đổi. Ở ticket này chưa có nhóm thử nên Console nhắc là đang phát hành thẳng. Xem [spec Phase 6](../spec.md), nhu cầu 32, 37, 41, 43, ngưỡng Q35.

**Blocked by:** [10 · KT-05 tự lên phiên bản mới](10-kt-05-len-phien-ban-moi.md), [15 · LLD bộ nhận diện và tình trạng lớp bảo vệ](15-lld-bo-nhan-dien-va-lop-bao-ve.md)

**Status:** ready-for-agent

- [ ] Nhập xong chưa Máy nào nhận; bấm Phát hành mới bắt đầu.
- [ ] Bản 300 MB đổi 2 trong 100 tệp: Agent chỉ tải 2 tệp. 100 Agent lên bản mới trong 10 phút.
- [ ] Agent chỉ thay bản cũ khi đã đủ tệp và kiểm xong. Đứt giữa chừng thì vẫn dùng bản cũ.
- [ ] Trang Máy ghi bản đang nạp, và lọc được Máy còn dùng bản cũ.
- [ ] Bản đang phát hành và bản trước không xoá được. Bản không còn ai cần tự rời kho.

**Thêm theo [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện), bản nháp, chưa duyệt.** Phần của ticket này ở mục 38.

- [ ] Agent tải xong thì hỏi server ngay trước khi thay; không được trả lời thì giữ bản đang chạy (mục 24.4, 26.1).
- [ ] Trong 24 giờ sau khi nạp mà Windows, Agent hay công cụ quét chết đột ngột ba lần thì Máy tự về bản cũ và báo lỗi. Tắt mở bình thường bao nhiêu lần cũng không tính. Máy chết quá sớm để tự báo: sau ba lần xin nạp server ghi lỗi.
- [ ] Công cụ quét nạp quá 10 phút chưa xong: Agent khởi động lại nó với bản cũ và báo lỗi.
- [ ] Agent nhớ 16 bản đã rời theo lệnh người, và không bao giờ tự về một bản trong đó. Còn lần lỗi chưa báo được thì chưa xin nạp gì thêm.
- [ ] Agent cũ hiện "Agent chưa hỗ trợ" ngay từ phiên đầu, không phải "Chưa biết" (mục 25.4).
- [ ] Trang Máy lọc được theo tám trạng thái ở mục 28, không chỉ "bản cũ".
- [ ] Phát hành đua với xoá gói: đúng một bên thắng.
- [ ] Bản đang phát hành thành bản trước khi có bản mới; bản trước nữa tự rời kho sau một giờ.
- [ ] Hợp đồng ghi rõ Agent phải gửi `Status` mỗi phút, kèm số tệp đã cách ly từ lúc nạp bản đang chạy.
