# 16: Phát hành bộ nhận diện mã độc

**What to build:** Administrator bấm Phát hành, mọi Máy lên bản mới và chỉ tải những tệp đã đổi. Ở ticket này chưa có nhóm thử nên Console nhắc là đang phát hành thẳng. Xem [spec Phase 6](../spec.md), nhu cầu 32, 37, 41, 43, ngưỡng Q35.

**Blocked by:** [10 · KT-05 tự lên phiên bản mới](10-kt-05-len-phien-ban-moi.md), [15 · LLD bộ nhận diện và tình trạng lớp bảo vệ](15-lld-bo-nhan-dien-va-lop-bao-ve.md)

**Status:** ready-for-agent

- [ ] Nhập xong chưa Máy nào nhận; bấm Phát hành mới bắt đầu.
- [ ] Bản 300 MB đổi 2 trong 100 tệp: Agent chỉ tải 2 tệp. 100 Agent lên bản mới trong 10 phút.
- [ ] Agent chỉ thay bản cũ khi đã đủ tệp và kiểm xong. Đứt giữa chừng thì vẫn dùng bản cũ.
- [ ] Trang Máy ghi bản đang nạp, và lọc được Máy còn dùng bản cũ.
- [ ] Bản đang phát hành và bản trước không xoá được. Bản không còn ai cần tự rời kho.

**Thêm theo [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện), đã duyệt (tự duyệt, 30/12/2026).** Phần của ticket này ở mục 38.

- [ ] Agent tải xong thì hỏi server ngay trước khi thay; không được trả lời thì giữ bản đang chạy (mục 24.4, 26.1).
- [ ] Phía Agent là ba bảng: sổ (mục 24.1), thứ tự ưu tiên (mục 24.2), định nghĩa lần chết (mục 24.4). Thứ tự ưu tiên là một hàm thuần, test đi hết các dòng bằng dữ liệu (mục 24.5). Năm điều ở mục 20.4 luôn đúng.
- [ ] Windows, Agent hay công cụ quét chết đột ngột ba lần trước khi bản mới chạy yên đủ 8 giờ cộng dồn thì Máy tự về bản cũ và báo lỗi (ca 63, 83, 121). Tắt mở bình thường bao nhiêu lần, ở lúc nào, cũng không tính (ca 115, 119), kể cả khi Windows tắt công cụ quét trước Agent (ca 134). Máy chết quá sớm để tự báo: sau ba quãng chạy server ghi lỗi.
- [ ] Gói đã hỏng trên một Máy chỉ được thử lại khi Máy đó không còn bản nào dùng được, 24 giờ một lần (ca 116, 138).
- [ ] Công cụ quét nạp quá 10 phút chưa xong: Agent khởi động lại nó với bản cũ và báo lỗi. Không tính lúc Máy ngủ (ca 133).
- [ ] Mỗi `Status` mang số lần chết của bản đang chạy, từ tin đầu tiên sau khi bật lại (mục 25.1).
- [ ] Đĩa hết sạch chỗ thì Agent vẫn ghi được sổ và rời được bản đã rút (ca 136).
- [ ] Mọi nội dung kèm tối đa 16 lệnh rút. Agent chép vào sổ và dùng một phép so để biết phải rời, được về, được nạp bản nào (mục 23.3). Phải rời thì về bản trước trên đĩa ngay, không cần mạng (ca 127, thử bằng nội dung dựng sẵn). Còn lần lỗi chưa báo được thì chưa xin nạp gì thêm.
- [ ] Nội dung đổi giữa lúc nạp thì nạp xong là xét lại ngay (ca 123).
- [ ] Agent chết giữa lúc nạp thì chạy bản cũ và xin phép lại, không tải lại; đã đổi xong thì chạy tiếp bản mới (ca 104).
- [ ] Máy đã chết ba lần vì một bản mà còn bản khác dùng được thì không thử lại bản đó, dù có dấu mới (ca 106).
- [ ] Đăng ký lại với cùng server thì Agent giữ nguyên sổ (ca 108). Một lần nạp hỏng không chặn nâng cấp Agent (ca 110).
- [ ] Các đường phát hành chạy đúng câu lệnh và thứ tự ở bảng của mục 26.5; dấu trong nội dung luôn bằng cột `mark` (ca 99, 111).
- [ ] Agent cũ hiện "Agent chưa hỗ trợ" ngay từ phiên đầu, không phải "Chưa biết" (mục 25.4).
- [ ] Trang Máy lọc được theo tám trạng thái ở mục 28, không chỉ "bản cũ".
- [ ] Phát hành đua với xoá gói: đúng một bên thắng.
- [ ] Bản đang phát hành thành bản trước khi có bản mới; bản trước nữa tự rời kho sau một giờ.
- [ ] Hợp đồng ghi rõ Agent phải gửi `Status` mỗi phút, kèm số tệp đã cách ly từ lúc nạp bản đang chạy và dấu lớn nhất từng thấy. Số quá lớn không chặn bên đọc (ca 109).
