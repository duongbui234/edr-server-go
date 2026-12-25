# 06: Máy đang tắt, lệnh hết hạn và Không rõ kết quả

**What to build:** Người dùng ra lệnh cho Máy đang tắt. Máy bật lại trong hạn thì quét; quá hạn thì lệnh ghi Hết hạn và không chạy. Lệnh đã gửi mà Agent im lặng quá lâu thì ghi Không rõ kết quả; kết quả tới muộn vẫn được ghi vào. Xem [spec Phase 4](../spec.md), nhu cầu 9, 16, 17, 21, 22. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 1.2 (Đ4, Đ5, Đ7, Đ10), 4.1, 5.3, 7, và bước 5 ở mục 14.

**Blocked by:** [04 · Kết quả quét hiện trên Console](04-ket-qua-quet-tren-console.md)

**Status:** ready-for-agent

- [ ] Chọn được hạn từ 1 giờ tới 7 ngày, mặc định 24 giờ. Ngoài khoảng này thì server từ chối.
- [ ] Lệnh hạn 1 giờ: bật lại sau 30 phút thì chạy, bật lại sau 2 giờ thì Hết hạn và không chạy.
- [ ] Hạn chỉ tính theo giờ server. Chỉnh sai đồng hồ của Máy không đổi kết quả.
- [ ] Chỉ lệnh ở Chờ gửi mới thành Hết hạn.
- [ ] Agent đã nhận mà quá hạn trước khi kịp quét (Máy tắt, hoặc phải chờ lần quét khác) thì không quét, báo Bị gián đoạn, lý do quá hạn trước khi chạy.
- [ ] Lệnh Đã gửi chưa có xác nhận: còn hạn thì gửi lại cùng ID. Quá hạn thì thành Không rõ kết quả ngay khi có người tạo lệnh mới, hoặc sau 24 giờ im lặng.
- [ ] Lệnh Đã nhận hoặc Đang chạy thành Không rõ kết quả khi im lặng 24 giờ, hoặc khi quá 7 ngày dù Agent vẫn báo tin. Lần quét dài 30 giờ mà Agent báo lại đều thì vẫn là Đang chạy.
- [ ] Lúc server ngừng không tính là Agent im lặng: Agent Management ngừng 25 giờ rồi mở lại thì lệnh đang chạy không thành Không rõ kết quả trong giờ đầu.
- [ ] Kết quả tới sau khi đã ghi Không rõ kết quả thì lệnh chuyển sang kết quả thật.
- [ ] Lệnh ở Không rõ kết quả không chặn việc tạo lệnh quét mới.
- [ ] Lệnh đã kết thúc và đợt lệnh bị xoá sau 365 ngày kể từ lúc tạo. Lệnh chưa kết thúc thì giữ.
- [ ] Test dùng đồng hồ tiêm vào, không chờ thời gian thật.
