# 20: Biết lớp bảo vệ trên Máy có đang bật không

**What to build:** Trang Máy ghi lớp bảo vệ đang bật, bị tắt hay lỗi kèm lý do. Tắt quá 15 phút thì SOC có cảnh báo; sự cố tắt hàng loạt chỉ thành một cảnh báo. Xem [spec Phase 6](../spec.md), nhu cầu 44–47, điểm (f).

**Blocked by:** [15 · LLD bộ nhận diện và tình trạng lớp bảo vệ](15-lld-bo-nhan-dien-va-lop-bao-ve.md)

**Status:** ready-for-agent

- [ ] Agent cũ không báo thì hiện "Chưa biết", không hiện là đang bật.
- [ ] Tắt 14 phút không có cảnh báo; 16 phút có một cảnh báo mức Cao. Bật rồi tắt lại không sinh cảnh báo dồn dập.
- [ ] 21 Máy tắt trong một giờ: một cảnh báo chung.
- [ ] Quan hệ với cảnh báo can thiệp đang có đúng như LLD đã chốt.
- [ ] Lọc được trang Máy theo tình trạng này.

**Thêm theo [LLD 9.4](../../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ), bản nháp, chưa duyệt.** Thứ tự làm ở mục 28. Đ14, Đ15, Đ17 đã chốt (người dùng, 30/12/2026, Q40–Q42). Còn một câu chờ người dùng: Máy chưa từng có bộ nhận diện thì sau bao lâu mới báo (mục 18.3). Câu đó chỉ chặn bước 4, và bước 4 còn đợi [ticket 16](16-phat-hanh-bo-nhan-dien.md).

- [ ] 15 phút là tổng thời gian lớp bảo vệ không chạy, theo giờ của server. Bật liền đủ 5 phút mới tính lại từ đầu (mục 20, Đ15, Q42).
- [ ] Agent khởi động lại mỗi 14 phút vẫn ra cảnh báo; khởi động lại mỗi ngày trong lúc vẫn tắt thì không có cảnh báo mới. `Status` không có trường này chỉ đổi trang sang "Chưa biết" (mục 19).
- [ ] Phiên vẫn sống mà `Status` cách nhau hơn 3 phút: vẫn được cộng và vẫn cảnh báo (mục 20).
- [ ] Máy đang nối mà quá 3 phút không có `Status`: cột, bộ lọc và ngăn chi tiết đều ghi "Chưa biết" (mục 24).
- [ ] **Tắt máy bình thường và khởi động lại không sinh cảnh báo nào**, kể cả khi Agent làm sai và gửi `OFF` vài giây trước khi mất kết nối. Trang vẫn ghi trạng thái trước đó (mục 20, 24, Đ21).
- [ ] `agent-sim` lúc dừng thì giữ trạng thái trước đó, nhiều nhất 5 phút; có cờ để làm sai luật này. Ngủ thì xử như dừng, thức dậy xử như khởi động: Máy đang bật, ngủ cả đêm và tự thức vài lần thì không có cảnh báo (mục 21.1, Đ22).
- [ ] Lớp bảo vệ tắt suốt mà Máy chỉ nối vài giây mỗi 14 phút: vẫn có cảnh báo (mục 20).
- [ ] **Tin "bị tắt" cũ gửi lại sau khi mất kết nối không sinh cảnh báo** khi lớp bảo vệ đã bật lại trong lúc đó, với 1 và 25 Máy, đứt ở bất kỳ bước nào giữa hàng đợi của Agent và Ack. Vẫn tắt thật thì có cảnh báo trong 2 phút sau khi nối lại (mục 20, ca 48).
- [ ] `Status` giữ chỗ ở phiên cũ mà lên bus ở phiên mới không làm một tin lẻ thành "đã chắc" (mục 20, ca 49).
- [ ] `agent-sim` giữ nhiều nhất một `Status` chưa được Ack; nối lại thì gửi nốt nó rồi gửi ngay một `Status` mới (mục 21.1).
- [ ] Máy đã nói đang tắt được khoảng 1 phút rồi im lặng: cảnh báo khi đủ 15 phút tính cả lúc im lặng, dù tin cuối cùng không có trường này. Agent Management, Redpanda dừng hay đồng hồ nhảy thì không báo giả (mục 20.1, Đ14, Q40).
- [ ] 21 Máy tắt cùng lúc: đúng một cảnh báo chung, không cảnh báo riêng nào. 21 Máy rải trong một giờ: các Máy đầu có cảnh báo riêng, tới Máy thứ 21 thì mở một cảnh báo chung có đủ 21 Máy, cảnh báo riêng đã gửi thì giữ (mục 22.1, Đ17, Q41). Đúng như vậy khi tin tồn được đọc bù sau một giờ.
- [ ] Đợt chung đã nguội không nhận thêm Máy lẻ: Máy tắt sau đó có cảnh báo riêng. Đợt chung chỉ nhận Máy trong một giờ kể từ lúc mở. Máy được chép vào đợt vẫn đếm theo giờ của chính nó (mục 22.1, Đ18, ca 50).
- [ ] Cảnh báo riêng được gửi ngay, kể cả khi một cảnh báo chung còn đang đợi 90 giây (mục 22.4).
- [ ] 200 Máy cùng tắt: bản tin đầu tiên và email có đủ 200 Máy. Bị giết rồi gửi lại không tăng số lần (mục 22.4).
- [ ] Chưa phát hành bộ nhận diện nào thì `NO_CONTENT` không sinh cảnh báo. Máy đã từng bật rồi mất bộ nhận diện thì có, ở phút 15 (mục 20).
- [ ] Bước 4: đã phát hành mà Máy nối mạng đủ 4 giờ vẫn chưa có bộ nhận diện thì có cảnh báo (mục 20, Đ19). Con số 4 giờ **chờ người dùng**.
- [ ] Cảnh báo ghi trạng thái, lý do và số phút, không chép lời của Agent. Máy đã im lặng thì không nêu số phút (mục 22.2). Trang Cảnh báo có nhãn cho `edr.protection_burst`.
- [ ] `command restored` quên các đợt chưa cảnh báo của bản sao, trong cùng giao dịch với các việc đang có của lệnh (mục 20, ca 53).
- [ ] Một `Status` có phần bảo vệ sai dạng vẫn cập nhật được tên Máy và số đo hàng đợi (mục 21.3).
- [ ] Không gộp với cảnh báo can thiệp; hai cảnh báo dẫn tới nhau qua trang Máy (mục 22.3).
- [ ] Tài khoản chỉ có một nhóm thấy cảnh báo chung khi có Máy của nhóm mình trong đó, và chỉ thấy tên các Máy ấy.
- [ ] `agent-sim` không để `Status` xếp sau telemetry: nối lại với hàng đợi một giờ thì `Status` vẫn tới trong vài giây, rồi mỗi phút một lần (mục 21.1).
- [ ] 10.000 Máy, một kết nối: ngày thường áp kịp 167 `Status` mỗi giây; phút mọi Máy cùng đủ 15 phút thì đọc xong trong 2 phút (mục 26).
