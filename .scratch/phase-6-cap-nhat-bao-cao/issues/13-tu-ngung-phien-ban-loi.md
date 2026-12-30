# 13: Server tự ngừng một phiên bản lỗi

**What to build:** Một bản hỏng làm lỗi 5 trên 20 Máy lúc nửa đêm. Server ngừng đưa bản đó xuống và báo SOC; sáng ra Administrator xem Máy nào lỗi vì sao rồi mới cho chạy tiếp. Xem [spec Phase 6](../spec.md), nhu cầu 26, 27, ngưỡng Q35, và [06.21](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md) mục 5.3, 9.2, 9.3.

**Blocked by:** [12 · Bản lỗi tự quay về bản cũ](12-ban-loi-tu-quay-ve.md)

**Status:** ready-for-agent

- [ ] Từ 5 Máy lỗi và quá 20% số Máy đã có kết quả trong 24 giờ, tính theo phiên bản trên mọi nhóm: ngừng trong 1 phút. Chỉ đếm lần thử mà server đã cho phép; lỗi cũ Agent nhắc lại thì không đếm.
- [ ] Máy chưa nâng thì không nhận bản đó nữa, kể cả Máy đã nhận policy mà chưa tải.
- [ ] Có một cảnh báo hệ thống mức Cao, không lặp lại khi thêm Máy lỗi. Chạy tiếp rồi bị ngừng lần nữa trong ngày thì là cảnh báo mới. Tài khoản chỉ có phạm vi một nhóm cũng xem được.
- [ ] Trang liệt kê Máy lỗi kèm lý do. Cho chạy tiếp thì đếm lại từ đầu, kể cả khi bấm đúng lúc server đang đếm; Máy đã lỗi không tự thử lại, kể cả Máy lỗi vì im lặng trước hay sau lúc ngừng; có kiểm toán. Cần `packages.write` phạm vi toàn bộ.
- [ ] Đang ngừng thì không chọn mới phiên bản đó cho nhóm nào được, nhưng vẫn Thử lại được cho từng Máy.
- [ ] Hai bản Agent Management chạy cùng lúc, hoặc service bị giết giữa chừng: chỉ ngừng một lần, chỉ một cảnh báo.
- [ ] Khôi phục database của Agent Management xong thì không Máy nào nâng hay hạ, kể cả Máy vừa bấm Thử lại hay vừa được xác nhận hạ, cho tới khi Administrator mở khoá ([06.21 mục 10.1](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md#101-khoá-nâng-cấp-sau-khi-khôi-phục-database), Q37). Lệnh `command restored` khoá, và câu tính đích ở 06.21 mục 4.2 đọc khoá đó; trong lúc khoá vẫn đặt đích, xác nhận hạ và cho chạy tiếp được.
- [ ] Trang Gói cập nhật và trang Nhóm báo đang khoá. Trước khi mở, hộp mở khoá cho thấy từng đích, số Máy sẽ nâng, sẽ hạ, chưa nối lại và đã lỗi. Đích, xác nhận hạ hay việc ngừng đã khác với lúc xem thì server từ chối và hộp tải lại. Cần `packages.write` phạm vi toàn bộ; có kiểm toán lúc khoá và lúc mở.
- [ ] Khôi phục thêm lần nữa thì trang mở từ trước không mở được khoá mới. Hai người cùng mở thì chỉ một lần có hiệu lực.
- [ ] Khôi phục bằng lệnh của Agent Management bản cũ trong lúc đang lùi: bản mới chạy lại thì khoá trước khi mở cổng. Bước này lỗi thì cây nhóm vẫn được sửa, Agent vẫn bị chặn, và vòng quét làm lại.
- [ ] `lab-smoke` mở khoá trước bước nâng cấp đầu tiên nếu lab đang khoá sẵn, và sau bước khôi phục Agent Management. Lab từng khôi phục trong lúc làm ticket 09–12 thì bị khoá ngay khi bản của ticket này chạy lên.
- [ ] Vòng quét dọn mỗi ngày theo [06.21 mục 9.5](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md): dòng tiến độ quá 365 ngày mà phiên bản không còn là đích, lần ngừng đã chạy tiếp và khoá đã mở quá 365 ngày, và phiên bản policy của mục phiên bản Agent đi cùng phiên bản policy của nó (việc mở 6 của 06.21, tự duyệt, 30/12/2026).

**Đã chốt** (người dùng, 30/12/2026): 06.21 Đ4 (Q38) và mục 7.2 (Q36) theo đề xuất, làm ở ticket 12; tiêu chí ở trên không đổi.
