# 25: LLD dashboard, tiêu chí và số liệu theo ngày

**What to build:** Bản thiết kế chi tiết của sáu tiêu chí Máy không đạt, bốn khối dashboard và số liệu ghi mỗi ngày. LLD được duyệt trước khi viết mã của ticket 26–29. Xem [spec Phase 6](../spec.md), nhu cầu 57–67, mục Máy không đạt và số liệu theo ngày, Dashboard.

**Blocked by:** [08 · LLD nâng cấp Agent](08-lld-nang-cap-agent.md), [15 · LLD bộ nhận diện và tình trạng lớp bảo vệ](15-lld-bo-nhan-dien-va-lop-bao-ve.md)

**Status:** ready-for-agent

- [x] Có đúng một chỗ định nghĩa sáu tiêu chí, dùng cho dashboard, bộ lọc, số liệu theo ngày và báo cáo.
- [x] Có câu đếm chạy thử trên 10.000 Máy và 1 triệu cảnh báo, kèm số đo.
- [x] Có cách ghi số liệu 03:00 đúng một lần khi nhiều tiến trình, khi service dừng, khi đồng hồ lùi (phần còn lại của điểm (j)).
- [x] Có bảng: mỗi con số dẫn tới danh sách nào, với bộ lọc nào.
- [ ] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [ ] LLD đã duyệt. Ticket 26–29 sửa lại nếu LLD đổi yêu cầu.

**Đầu vào từ ticket 15, đã duyệt (tự duyệt, 30/12/2026).** Bộ nhận diện của từng Máy đọc bằng một câu ở [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện) mục 28; lớp bảo vệ đọc theo bảng ở [LLD 9.4](../../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ) mục 24. Không viết lại phép so ở chỗ khác.

- [x] Xét việc phát hành bộ nhận diện mỗi ngày làm mốc 3 ngày dời mỗi ngày (06.20 việc mở 8).

**Ghi chú 30/12/2026.** Bản nháp xong bước 1–3: [LLD 9.14](../../../docs/06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md). Đã sửa theo review độc lập vòng 1 tới 4 (bảng ở mục 18.4 tới 18.7 của LLD). Đ3 đã chốt ở Q45: hạn đếm từ lúc Máy bắt đầu đi sau, tới lần cuối server thấy Máy (mục 3.5 tới 3.7; gồm cả 06.20 việc mở 8). Chưa duyệt được: chờ người dùng trả lời việc mở 7 (bị chặn rồi mở lại) và 8 (chuyển nhóm) ở mục 17 của LLD.

**Ghi chú 02/01/2027.** Việc mở 7 và 8 đã có câu trả lời (Q47, Q48), LLD đã viết lại mục 3.5 tới 3.7 và chạy thử lại (mục 18). Chưa duyệt: chờ review độc lập vòng 5. Một đề xuất mới chờ người dùng: việc mở 9 (Máy lên bản trước trong lúc bộ nhận diện đang tạm dừng).
