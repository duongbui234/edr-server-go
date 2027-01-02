# 25: LLD dashboard, tiêu chí và số liệu theo ngày

**What to build:** Bản thiết kế chi tiết của sáu tiêu chí Máy không đạt, bốn khối dashboard và số liệu ghi mỗi ngày. LLD được duyệt trước khi viết mã của ticket 26–29. Xem [spec Phase 6](../spec.md), nhu cầu 57–67, mục Máy không đạt và số liệu theo ngày, Dashboard.

**Blocked by:** [08 · LLD nâng cấp Agent](08-lld-nang-cap-agent.md), [15 · LLD bộ nhận diện và tình trạng lớp bảo vệ](15-lld-bo-nhan-dien-va-lop-bao-ve.md)

**Status:** resolved

- [x] Có đúng một chỗ định nghĩa sáu tiêu chí, dùng cho dashboard, bộ lọc, số liệu theo ngày và báo cáo.
- [x] Có câu đếm chạy thử trên 10.000 Máy và 1 triệu cảnh báo, kèm số đo.
- [x] Có cách ghi số liệu 03:00 đúng một lần khi nhiều tiến trình, khi service dừng, khi đồng hồ lùi (phần còn lại của điểm (j)).
- [x] Có bảng: mỗi con số dẫn tới danh sách nào, với bộ lọc nào.
- [x] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [x] LLD đã duyệt. Ticket 26–29 sửa lại nếu LLD đổi yêu cầu.

**Đầu vào từ ticket 15, đã duyệt (tự duyệt, 30/12/2026).** Bộ nhận diện của từng Máy đọc bằng một câu ở [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện) mục 28; lớp bảo vệ đọc theo bảng ở [LLD 9.4](../../../docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#phần-hai--tình-trạng-lớp-bảo-vệ) mục 24. Không viết lại phép so ở chỗ khác.

- [x] Xét việc phát hành bộ nhận diện mỗi ngày làm mốc 3 ngày dời mỗi ngày (06.20 việc mở 8).

**Ghi chú 30/12/2026.** Bản nháp xong bước 1–3: [LLD 9.14](../../../docs/06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md). Đã sửa theo review độc lập vòng 1 tới 4 (bảng ở mục 18.4 tới 18.7 của LLD). Đ3 đã chốt ở Q45: hạn đếm từ lúc Máy bắt đầu đi sau, tới lần cuối server thấy Máy (mục 3.5 tới 3.7; gồm cả 06.20 việc mở 8). Chưa duyệt được: chờ người dùng trả lời việc mở 7 (bị chặn rồi mở lại) và 8 (chuyển nhóm) ở mục 17 của LLD.

**Ghi chú 02/01/2027.** Việc mở 7 và 8 đã có câu trả lời (Q47, Q48), LLD đã viết lại mục 3.5 tới 3.7 và chạy thử lại (mục 18). Chưa duyệt: chờ review độc lập vòng 5. Một đề xuất mới chờ người dùng: việc mở 9 (Máy lên bản trước trong lúc bộ nhận diện đang tạm dừng).

**Kết quả (02/01/2027):** [LLD 9.14](../../../docs/06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md), tự duyệt 02/01/2027 sau năm vòng review độc lập. Chưa có mã. Đoạn này giải quyết "chưa duyệt" và việc mở 9 của hai ghi chú trên.

- Sáu tiêu chí nằm trong một chuỗi phép nối SQL (mục 3). Dashboard, trang Máy, số liệu theo ngày và báo cáo cùng dùng nó.
- Hạn của policy, bộ nhận diện và phiên bản Agent đếm từ lúc Máy bắt đầu đi sau (Q45), đứng lại lúc server chặn cập nhật (Q47), không đếm lại khi chuyển nhóm (Q48). Cần một bảng `agent_behind` và một vòng quét mỗi phút.
- Việc mở 9 đã chốt (tự duyệt): Máy lên bản trước trong lúc bộ nhận diện tạm dừng thì Chạy tiếp vẫn đếm tiếp, không có lại đủ 3 ngày.
- Đã chạy thử trên PostgreSQL 16 với 10.000 Máy và 1 triệu cảnh báo (mục 18): 53 kịch bản theo thời gian, 31 lỗi cố ý đều bị bắt, hai bài mô phỏng ngẫu nhiên tổng 120 lượt chạy không lệch lần nào. p95 của câu đếm Máy là 0,37 giây, ngưỡng là 2 giây.
- Chưa chạy: mã Go, REST, trang web, vì chưa có. Phần cảnh báo (mục 6) và 157 ca đầu tiên của sáu tiêu chí không chạy lại sau lần sửa cuối, vì các câu đó không đổi (mục 18.3).
- Ticket 26 tới 30 có thêm tiêu chí. Ticket 26 sửa luôn một lỗi đang có: trang Máy có thể ghi "Không nạp được bản mới" cho Máy khoẻ.
- Không còn câu hỏi nào chặn ticket 26. Năm việc mở còn lại ở mục 17 (2 tới 6) đợi số liệu thật hoặc ticket 30.
