# 06: Máy đang tắt, lệnh hết hạn và Không rõ kết quả

**What to build:** Người dùng ra lệnh cho Máy đang tắt. Máy bật lại trong hạn thì quét; quá hạn thì lệnh ghi Hết hạn và không chạy. Lệnh đã gửi mà Agent im lặng 24 giờ thì ghi Không rõ kết quả; kết quả tới muộn vẫn được ghi vào. Xem [spec Phase 4](../spec.md), nhu cầu 9, 16, 17, 21, 22.

**Blocked by:** [04 · Kết quả quét hiện trên Console](04-ket-qua-quet-tren-console.md)

**Status:** ready-for-agent

- [ ] Chọn được hạn từ 1 giờ tới 7 ngày, mặc định 24 giờ. Ngoài khoảng này thì server từ chối.
- [ ] Lệnh hạn 1 giờ: bật lại sau 30 phút thì chạy, bật lại sau 2 giờ thì Hết hạn và không chạy.
- [ ] Hạn chỉ tính theo giờ server. Chỉnh sai đồng hồ của Máy không đổi kết quả.
- [ ] Chỉ lệnh ở Chờ gửi mới thành Hết hạn. Lệnh đã gửi mà không có tin thì thành Không rõ kết quả.
- [ ] Kết quả tới sau khi đã ghi Không rõ kết quả thì lệnh chuyển sang kết quả thật.
- [ ] Lệnh ở Không rõ kết quả không chặn việc tạo lệnh quét mới.
- [ ] Test dùng đồng hồ tiêm vào, không chờ thời gian thật.
