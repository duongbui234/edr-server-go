# 20: Biết lớp bảo vệ trên Máy có đang bật không

**What to build:** Trang Máy ghi lớp bảo vệ đang bật, bị tắt hay lỗi kèm lý do. Tắt quá 15 phút thì SOC có cảnh báo; sự cố tắt hàng loạt chỉ thành một cảnh báo. Xem [spec Phase 6](../spec.md), nhu cầu 44–47, điểm (f).

**Blocked by:** [15 · LLD bộ nhận diện và tình trạng lớp bảo vệ](15-lld-bo-nhan-dien-va-lop-bao-ve.md)

**Status:** ready-for-agent

- [ ] Agent cũ không báo thì hiện "Chưa biết", không hiện là đang bật.
- [ ] Tắt 14 phút không có cảnh báo; 16 phút có một cảnh báo mức Cao. Bật rồi tắt lại không sinh cảnh báo dồn dập.
- [ ] 21 Máy tắt trong một giờ: một cảnh báo chung.
- [ ] Quan hệ với cảnh báo can thiệp đang có đúng như LLD đã chốt.
- [ ] Lọc được trang Máy theo tình trạng này.

**Thêm theo [LLD 9.4](../../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ), bản nháp, chưa duyệt.** Thứ tự làm ở mục 28.

- [ ] 15 phút là tổng thời gian Máy có kết nối mà lớp bảo vệ không chạy, theo giờ của server. Quãng mất kết nối không tính; nối lại thì đếm tiếp (mục 20).
- [ ] 21 Máy tắt cùng lúc: đúng một cảnh báo chung, không cảnh báo riêng nào. 21 Máy rải trong một giờ: các Máy đầu có cảnh báo riêng, tới Máy thứ 21 thì mở một cảnh báo chung có đủ 21 Máy (mục 22.1).
- [ ] Đúng như vậy khi tin tồn được đọc bù sau một giờ.
- [ ] Không gộp với cảnh báo can thiệp; hai cảnh báo dẫn tới nhau qua trang Máy (mục 22.3).
- [ ] Tài khoản chỉ có một nhóm thấy cảnh báo chung khi có Máy của nhóm mình trong đó, và chỉ thấy tên các Máy ấy.
