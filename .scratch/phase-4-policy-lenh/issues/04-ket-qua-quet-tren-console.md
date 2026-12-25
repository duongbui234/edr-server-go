# 04: Kết quả quét hiện trên Console

**What to build:** Lệnh quét đi tiếp từ Đã nhận sang Đang chạy rồi Xong hoặc Lỗi. SOC Analyst thấy số tệp đã quét, số phát hiện, giờ bắt đầu và giờ xong trên trang Máy. Xem [spec Phase 4](../spec.md), nhu cầu 12, 13.

**Blocked by:** [03 · Bấm quét trên trang Máy, Agent nhận lệnh](03-bam-quet-agent-nhan-lenh.md)

**Status:** ready-for-agent

- [ ] Kết quả lệnh đi trên luồng riêng của nó, dùng cùng quy tắc giữ chỗ, mốc và `Ack` với các luồng khác. Topic `agent.cmdresult` được tạo và phân quyền như các topic đang có.
- [ ] Kết quả lệnh và báo cáo quét tới theo thứ tự nào cũng ra cùng một hồ sơ. Bản tin trùng không đổi kết quả.
- [ ] Bản tin sai hợp đồng không làm nghẽn việc đọc các bản tin sau và có số đo.
- [ ] Báo cáo quét ghi nguồn là lệnh kèm mã lệnh. Báo cáo của Agent bản cũ, không có trường mới, vẫn được nhận.
- [ ] Agent báo lỗi thì Console hiện lý do.
- [ ] Phát hiện trong lần quét vẫn thành cảnh báo như ở Phase 3.
