# 30: Tìm sự kiện bằng câu truy vấn

**What to build:** SOC Analyst gõ câu cùng cú pháp với luật trên trang Sự kiện, thấy kết quả từ mới tới cũ, gửi được link cho đồng nghiệp và biến câu đó thành luật. Tìm quá 30 giây thì vẫn thấy phần đã tìm và bấm **Tìm tiếp**. Xem [spec Phase 3](../spec.md), nhu cầu 71 và 75, và [LLD 9.9](../../../docs/06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) mục 4, 5, 10, 11.

**Blocked by:** [29 · Cột tìm kiếm trong kho sự kiện](29-cot-tim-kiem-trong-kho.md)

**Status:** resolved

- [x] Đã thử huỷ câu ở kho khi hết giờ bằng đúng tài khoản của Event Search, trước khi viết phần hết giờ. Không huỷ được thì theo cách dự phòng ở LLD 9.9 mục 17; việc mở 3 được đóng.
- [x] `POST /api/v1/events/search` có CSRF, cho cả ba vai trò. Để trống câu thì ra mọi sự kiện trong khoảng. `GET /events` giữ nguyên.
- [x] Kết quả đúng tập và đúng thứ tự ở mọi cỡ trang khi đối chiếu ngẫu nhiên với tính tay, có bản sao khác nhóm, dữ liệu bị chặn và dữ liệu hết hạn. Bản sao khớp mà lần ghi đầu không khớp thì không trả.
- [x] Kho chậm, hết giờ giữa khoảng: trang ghi đã tìm tới đâu; **Tìm tiếp** ghép đủ, không thiếu không lặp. Danh sách rỗng mà chưa tìm hết thì không hiện "Không có sự kiện".
- [x] Câu sai trả 400 `EVENT_QUERY_INVALID` kèm vị trí và lý do; ô nhập chỉ đúng chỗ và trình đọc màn hình đọc được lỗi. Khoảng quá 30 ngày bị từ chối kèm gợi ý thu hẹp.
- [x] Dùng cursor với câu hoặc bộ lọc khác trả 400.
- [x] Một người dùng hết 2 lượt của mình thì người khác vẫn tìm được; toàn instance không quá 8 lượt cùng lúc.
- [x] Mỗi lượt tìm ghi `events.search` kèm câu, khoảng giờ và số dòng trước khi trả; ghi lỗi thì không trả dòng nào.
- [x] Câu và khoảng giờ nằm trên URL; mở link ở phiên khác ra đúng câu đó, theo quyền của người mở.
- [x] **Tạo luật** mở form luật với câu đã điền, chỉ hiện với người được sửa luật.

## Comments

**24/12/2026** Đã làm xong trên nhánh `phase3/dot-5-ticket-30`. Bằng chứng:

- Huỷ câu: đóng kết nối HTTPS không dừng được câu trên kho (LLD 9.9 mục 17), nên mỗi câu gửi kèm `max_execution_time` là số giây còn lại của lượt. `TestEventSearchAccountShortensItsQueryTime` kiểm bằng đúng tài khoản `edr_event_search`.
- CSRF và vai trò: tuyến mới dùng quyền `events.read` của cả ba vai trò; Identity & Access đòi CSRF ở mọi tuyến không phải GET; `events.spec` kiểm Console gửi `X-CSRF-Token`.
- `TestSearchMatchesHandComputation` đối chiếu với tính tay theo cả hai loại giờ, nhiều cỡ trang và cỡ lô, có bản sao khác nhóm, dữ liệu bị chặn, hết hạn và bản sao khớp mà lần ghi đầu không khớp. `TestSearchReadsEveryEventAtTheLowerBound` bắt một lỗi ở cận dưới của khoảng (đã sửa).
- Hết giờ giữa khoảng: `TestSearchResumesAfterRunningOutOfTime`, `TestEventSearchSearchesByQuery` và `events.spec` (không hiện "Không có sự kiện" khi chưa tìm hết).
- Câu sai, vị trí tính bằng byte, khoảng quá 30 ngày, cursor của câu khác, kiểm toán ghi lỗi thì không trả dòng: `TestEventSearchSearchesByQuery`, `TestEventSearchRoute`, `events.spec`.
- Giới hạn 2 lượt mỗi người, 8 lượt cả instance: `TestEventSearchQueryBudget`.
- `make check-fast` đạt; 124 test tích hợp của kho, tìm kiếm và phát hiện đạt; 111 test Playwright trên bản build đạt.

Còn lại:

- Khoảng giờ mặc định (24 giờ gần nhất) không ghi vào URL, nên link mở sau vẫn là 24 giờ tính từ lúc mở; khoảng đã chọn tay thì nằm trên URL.
- Ca lab `phase1.spec` và `phase2.spec` đã sửa theo nút **Tìm** nhưng chưa chạy ở máy này; CI của PR Đợt 5 và ticket 37 chạy.
- Câu có `stats` bị báo "trang này chưa đếm được" cho tới ticket 31.
