# 20: Biết lớp bảo vệ trên Máy có đang bật không

**What to build:** Trang Máy ghi lớp bảo vệ đang bật, bị tắt hay lỗi kèm lý do. Tắt quá 15 phút thì SOC có cảnh báo; sự cố tắt hàng loạt chỉ thành một cảnh báo. Xem [spec Phase 6](../spec.md), nhu cầu 44–47, điểm (f).

**Blocked by:** [15 · LLD bộ nhận diện và tình trạng lớp bảo vệ](15-lld-bo-nhan-dien-va-lop-bao-ve.md)

**Status:** ready-for-agent

- [ ] Agent cũ không báo thì hiện "Chưa biết", không hiện là đang bật.
- [ ] Tắt 14 phút không có cảnh báo; 16 phút có một cảnh báo mức Cao. Bật rồi tắt lại không sinh cảnh báo dồn dập.
- [ ] 21 Máy tắt trong một giờ: một cảnh báo chung.
- [ ] Quan hệ với cảnh báo can thiệp đang có đúng như LLD đã chốt.
- [ ] Lọc được trang Máy theo tình trạng này.
