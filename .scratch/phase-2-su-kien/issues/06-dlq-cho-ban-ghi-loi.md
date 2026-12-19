# 06: Đưa bản ghi lỗi vào DLQ mà không vượt offset

**What to build:** Bản ghi hoặc envelope không chuẩn hoá được đi DLQ với đủ thông tin để phát lại; bản ghi hợp lệ cùng lô vẫn đi tiếp; offset nguồn không vượt phần chưa tới đích bền. Xem [spec Phase 2](../spec.md), nhu cầu 28–29, 31; Q15, Q23–Q24; 06.4 mục 3; LLD 9.1 mục 3.1 và 4.

**Blocked by:** [05 · Chuẩn hoá KT-05 sang OCSF bằng Event normalize](05-chuan-hoa-kt05-sang-ocsf.md)

**Status:** ready-for-agent

**Quyết định 20/12/2026 (người dùng):** VRL không cắt được byte gốc của một phần tử. Bản ghi DLQ giữ nguyên byte envelope `RawUplinkBatch` đọc từ Kafka, kèm index gốc, mã lỗi và toạ độ nguồn; không mã hoá lại phần tử. Công cụ DLQ (ticket 07) cắt byte phần tử từ envelope khi xem và phát lại. Sửa 06.4 mục 3 “Lỗi dữ liệu và phát lại” và LLD 9.1 mục 3.1 theo quyết định này, ghi dòng thay đổi theo AGENTS.md.

- [ ] DLQ theo nguồn, bắt đầu với `events.raw.dlq`, giữ 7 ngày. Tên và Kafka key theo đề xuất của 06.4; đánh dấu 06.4 việc mở 9 khi chốt.
- [ ] Bản ghi 43 thiếu kết quả đăng nhập: 42 và 44 giữ nguyên ID. DLQ có topic, partition, offset, index 1, số 43, phiên bản, mã lỗi, giờ phát hiện, byte envelope gốc (để cắt ra byte phần tử) và thông tin dựng lại ID, nhóm, tên Máy, giờ nhận. Không tính 43 là lần đăng nhập thất bại.
- [ ] Envelope hỏng ở partition 2, offset 101: giữ nguyên byte, key `agent.events.raw:2:101`, không gán Agent hay ID giả. Thiếu toạ độ thì dừng partition trước khi xác nhận offset.
- [ ] DLQ không ghi được: offset nguồn đã commit (đọc từ broker) không vượt bản ghi lỗi. **Đổi (người dùng, 20/12/2026):** ca DLQ từ chối hẳn chuyển sang [ticket 21](21-kiem-soat-vector-24543.md) (Vector #24543, chấp nhận có kiểm soát). Lỗi dữ liệu lặp lại không tạo vòng thử lại vô hạn ở Event normalize.
- [ ] Bộ đếm theo mã lỗi (tập cố định, nhãn có giới hạn) cho Tình trạng thu thập. Không ghi nội dung bản ghi vào log.
