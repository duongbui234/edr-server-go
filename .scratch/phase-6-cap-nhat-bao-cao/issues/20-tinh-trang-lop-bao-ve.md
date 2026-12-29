# 20: Biết lớp bảo vệ trên Máy có đang bật không

**What to build:** Trang Máy ghi lớp bảo vệ đang bật, bị tắt hay lỗi kèm lý do. Tắt quá 15 phút thì SOC có cảnh báo; sự cố tắt hàng loạt chỉ thành một cảnh báo. Xem [spec Phase 6](../spec.md), nhu cầu 44–47, điểm (f).

**Blocked by:** [15 · LLD bộ nhận diện và tình trạng lớp bảo vệ](15-lld-bo-nhan-dien-va-lop-bao-ve.md)

**Status:** ready-for-agent

- [ ] Agent cũ không báo thì hiện "Chưa biết", không hiện là đang bật.
- [ ] Tắt 14 phút không có cảnh báo; 16 phút có một cảnh báo mức Cao. Bật rồi tắt lại không sinh cảnh báo dồn dập.
- [ ] 21 Máy tắt trong một giờ: một cảnh báo chung.
- [ ] Quan hệ với cảnh báo can thiệp đang có đúng như LLD đã chốt.
- [ ] Lọc được trang Máy theo tình trạng này.

**Thêm theo [LLD 9.4](../../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ), bản nháp, chưa duyệt.** Thứ tự làm ở mục 28. Ba điểm Đ14, Đ15, Đ17 đang chờ người dùng (mục 18.3); chưa có trả lời thì chỉ làm bước 1. Các tiêu chí dưới viết theo đề xuất.

- [ ] 15 phút là tổng thời gian lớp bảo vệ không chạy, theo giờ của server. Bật đủ 5 phút mới tính lại từ đầu (mục 20, Đ15).
- [ ] Agent khởi động lại mỗi 14 phút vẫn ra cảnh báo; khởi động lại mỗi ngày trong lúc vẫn tắt thì không có cảnh báo mới. `Status` không có trường này chỉ đổi trang sang "Chưa biết" (mục 19).
- [ ] Phiên vẫn sống mà `Status` cách nhau hơn 3 phút: vẫn được cộng và vẫn cảnh báo (mục 20).
- [ ] Máy đang nối mà quá 3 phút không có `Status`: cột, bộ lọc và ngăn chi tiết đều ghi "Chưa biết" (mục 24).
- [ ] Máy im lặng khi tin cuối nói đang tắt: cảnh báo khi đủ 15 phút tính cả lúc im lặng. Agent Management, Redpanda dừng hay đồng hồ nhảy thì không báo giả (mục 20.1, Đ14).
- [ ] 21 Máy tắt cùng lúc: đúng một cảnh báo chung, không cảnh báo riêng nào. 21 Máy rải trong một giờ: các Máy đầu có cảnh báo riêng, tới Máy thứ 21 thì mở một cảnh báo chung có đủ 21 Máy (mục 22.1, Đ17). Đúng như vậy khi tin tồn được đọc bù sau một giờ.
- [ ] Đợt chung đã nguội không nhận thêm Máy lẻ: Máy tắt sau đó có cảnh báo riêng (mục 22.1).
- [ ] 200 Máy cùng tắt: bản tin đầu tiên và email có đủ 200 Máy. Bị giết rồi gửi lại không tăng số lần (mục 22.4).
- [ ] Chưa phát hành bộ nhận diện nào thì `NO_CONTENT` không sinh cảnh báo. Máy đã từng bật rồi mất bộ nhận diện thì có (mục 20).
- [ ] Cảnh báo ghi trạng thái, lý do và số phút, không chép lời của Agent (mục 22.2). Trang Cảnh báo có nhãn cho `edr.protection_burst`.
- [ ] Một `Status` có phần bảo vệ sai dạng vẫn cập nhật được tên Máy và số đo hàng đợi (mục 21.3).
- [ ] Không gộp với cảnh báo can thiệp; hai cảnh báo dẫn tới nhau qua trang Máy (mục 22.3).
- [ ] Tài khoản chỉ có một nhóm thấy cảnh báo chung khi có Máy của nhóm mình trong đó, và chỉ thấy tên các Máy ấy.
- [ ] `agent-sim` không để `Status` xếp sau telemetry: nối lại với hàng đợi một giờ thì `Status` vẫn tới trong vài giây, rồi mỗi phút một lần (mục 21.1).
- [ ] 10.000 Máy, một kết nối: ngày thường áp kịp 167 `Status` mỗi giây; phút mọi Máy cùng đủ 15 phút thì đọc xong trong 2 phút (mục 26).
