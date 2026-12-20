# 19: Thử tải mốc 2B

**What to build:** Agent giả lập có chế độ sinh tải và lab chạy ba bài thử tải với 100 Agent để có số đo R6, R7, R9. Xem [spec Phase 2](../spec.md), nhu cầu 8, 58; Q30–Q33; mục “Thử tải Phase 2B” của kế hoạch.

**Blocked by:** [04 · Giới hạn lô, nhịp thử lại và chống quá tải](04-gioi-han-lo-thu-lai-va-qua-tai.md), [14 · Nghiệm thu mốc 2A](14-nghiem-thu-2a.md)

**Status:** resolved

- [x] Chế độ tải dùng lại đăng ký, mở phiên, hàng đợi và gửi lô; mỗi Agent có danh tính, chứng chỉ và tệp SQLite riêng; nội dung theo seed, giờ phát sinh lấy lúc chạy; gom tối đa một giây. Fixture KT-05 giữ thời gian cố định cho bài đúng đắn.
- [x] `make lab-load` (mới) chạy riêng ba bài độc lập trên Compose project tạm: tải đều 15 phút; ngắt mạng 99 Agent trong 5 phút, giữ một Agent gửi đều; dừng ClickHouse 5 phút.
- [x] Đo `Ack` bằng đồng hồ đơn điệu của simulator. Với ID lấy mẫu, hỏi Event Search mỗi giây tới khi thấy. Đối chiếu ID thực gửi với ID logic trong kho; tách dữ liệu phát sinh khi ngắt khỏi dữ liệu mới.
- [ ] Ngưỡng Q31–Q32: `Ack` p95 ≤ 500 ms, p99 ≤ 2 giây; phát sinh tới tra được p95 ≤ 10 giây; trang 50 dòng trong 24 giờ p95 ≤ 3 giây; bắt kịp trong 5 phút; Máy gửi đều nhận hai `Ack` liên tiếp cách nhau tối đa 5 giây; không mất sự kiện hợp lệ khi còn dung lượng.
- [x] Báo cáo p50, p95, p99, độ trễ tới kho và tới khi tra được, tốc độ bắt kịp, CPU, RAM, đĩa, số bản sao vật lý và số ID logic. Ghi số đo về 06.4 việc mở 1, 9 và LLD 9.1.

## Comments

**21/12/2026.** Nhánh `phase2/19-thu-tai-2b`, merge `17a1dd8` vào `phase2/integration`. Lượt sửa cuối merge `e2f9d3e`. **Chờ quyết định ngưỡng Ack p95.**

Bằng chứng theo tiêu chí:

1. `agent-sim` có `load-enroll`, `load`, `load-report`, dùng lại đăng ký, mở phiên, hàng đợi và gửi lô; mỗi Agent có danh tính, chứng chỉ và tệp SQLite riêng (`TestRunLoadSendsEveryAgentOnItsOwnSession`). Nội dung theo seed, giờ phát sinh lấy lúc chạy (`TestLoadContentIsSeededAndUsesRunTime`); KT-05 giữ thời gian cố định (`TestKT05RecordsAreFixedBySeed`).
2. `make lab-load` chạy ba bài độc lập, mỗi bài một Compose project tạm; không nằm trong `make check`.
3. `Ack` đo bằng đồng hồ đơn điệu, từ lần gửi đầu (`TestLoadReportAckThresholdsCountFromFirstSend`, `TestDeliverReconnectsWhenReplyTimesOut`); lấy mẫu ID và hỏi mỗi giây (`TestSampleProberPollsUntilVisible`); đối chiếu ID thực gửi với ID logic, tách dữ liệu lúc ngắt (`TestLoadReportFindsMissingAndWrongIDs`).
4. **Để trống.** Lượt đo của ticket 19 (`74b405c`, `c15c418`) chỉ tính lần gửi được `Ack`: p95/p99 66/79 ms. Lượt sửa cuối đo lại theo Q33, từ lần gửi đầu của lô (`bc26df1`, `dae48bf`):
   - Tải đều 15 phút: `Ack` p50/p95/p99/lớn nhất 43/1.061/1.186/3.439 ms; lần gửi cuối p95/p99 72/88 ms; 6.952 lần thử lại trên 65.534 lô; khoảng `Ack` lớn nhất 4,9 giây; tra được p95 2,7 giây; trang 50 dòng p95 267 ms (một lần 503 trong 175 lần đọc).
   - Ngắt mạng 99 Agent 5 phút: Agent gửi đều 14/56/84/1.055 ms; khoảng `Ack` lớn nhất 2,0 giây; tra được p95 46,9 giây sau phục hồi; trang p95 231 ms; bắt kịp 65,2 giây.
   - Dừng ClickHouse 5 phút: 38/1.044/1.176/3.431 ms; bắt kịp 13,6 giây.
   - p95 1.061 ms **chưa đạt** ngưỡng 500 ms; p99 đạt; mọi ngưỡng khác đạt, không mất hay trùng ID logic. Theo quyết định điều phối 20/12/2026, giữ trần 64 lô của Gateway và ghi đúng số đo.
5. Báo cáo `report.md` trong `.lab-load/` có p50/p95/p99, tới kho, tới khi tra được, bắt kịp, CPU, RAM, đĩa, bản sao vật lý và ID logic. Số đo ghi ở LLD 9.1 mục 6 (hai bảng), 06.4 việc mở 1 (277 byte mỗi dòng) và 9 (dung lượng topic).

Cách quy R9 đã sửa: 5.771 lần thử lại (lần đo lại 6.952) và khoảng `Ack` 4,9 giây thuộc bài tải đều, do 100 Agent khởi động cùng mốc vượt 64 lô đồng thời, không phải lúc 99 Agent gửi bù. Ở bài ngắt mạng, Agent gửi đều có khoảng `Ack` lớn nhất 2,2 giây (lần đo đầu) và 2,0 giây (lần đo lại).

ClickHouse ngoài `edr.events` (khoảng 440 MiB): part đã gộp chờ xoá (`old_parts_lifetime` 480 giây) và bảng log hệ thống không có TTL, không phải dữ liệu sự kiện. Đề xuất TTL cho bảng log hệ thống ở LLD 9.1 mục 6, chưa chốt.

Lệch khỏi ticket: tiêu chí 4 chưa đạt, chưa có quyết định.

Việc còn mở: R9 (trần lô đồng thời, `retry_after_ms`, lệch pha khởi động; Techlead chọn) ở kế hoạch việc mở 23, LLD 9.1 mục 6 và 04.3 việc mở 1; R9 với EDR Agent thật. Event Search chưa log lý do lỗi kho, nên chưa rõ nguồn lần 503 của bài tải đều.

**21/12/2026.** Đóng ticket với một lệch đã duyệt. **Quyết định người dùng (21/12/2026): ghi `Ack` p95 chưa đạt, làm sau** ([spec](../spec.md), Further Notes). Tiêu chí 4 vẫn `[ ]`: bài tải đều đo `Ack` từ lần gửi đầu p95 1.061 ms so với ngưỡng 500 ms (Q31); p99 1.186 ms và mọi ngưỡng khác đạt, không mất hay trùng ID logic. Ngưỡng Q31 không đổi. Việc giảm độ trễ chuyển sang đợt tối ưu hiệu năng: [ticket 22](22-giam-do-tre-ack-p95.md), kế hoạch việc mở 29, R9 ở kế hoạch việc mở 23 và LLD 9.1 mục 6.
