# 18: Giữ lại bản bất thường và nhắc khi quá lâu không có bản mới

**What to build:** Nhóm thử có dấu hiệu xấu thì bản mới dừng ở đó và SOC được báo. Quá 7 ngày không ai nhập bản mới cũng được báo. Xem [spec Phase 6](../spec.md), nhu cầu 36, 42, ca bắt buộc của bộ nhận diện.

**Blocked by:** [17 · Nhóm thử nhận trước, ổn thì tự ra mọi Máy](17-nhom-thu-truoc.md)

**Status:** resolved

- [x] Giữ lại khi 24 giờ chưa Máy nào nạp, có Máy nạp lỗi, hoặc nhóm thử có quá 10 tệp bị cách ly trong thời gian thử. Trang nói rõ lý do.
- [x] Không Máy nào ngoài nhóm thử nhận bản bị giữ. Administrator cho đi tiếp hoặc bỏ.
- [x] Một cảnh báo hệ thống cho mỗi lần giữ, mức Trung bình.
- [x] Nhắc 7 ngày chỉ tính sau lần nhập đầu tiên, không nhắc lặp mỗi giờ.

**Thêm theo [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#phần-hai--phát-hành-bộ-nhận-diện), đã duyệt (tự duyệt, 30/12/2026).** Phần của ticket này ở mục 38.

- [x] Hết giờ thử mà Máy thử im lặng hoặc chưa chạy được bản này: đợi thêm tối đa 24 giờ rồi giữ lại và báo. Đã chốt (người dùng, 30/12/2026, Q39).
- [x] Còn hai lý do giữ nữa: gói không còn trong kho, database vừa khôi phục (mục 26.4).
- [x] Đường sự kiện cách ly kẹt thì số tệp Agent tự đếm trong `Status` vẫn làm bản bị giữ khi quá 10 tệp (mục 26.3).
- [x] Cho đi tiếp thì không bị giữ lại vì đúng lỗi và đúng tệp đã xem. Máy khác lỗi hay thêm hơn 10 tệp mới thì giữ lại lần nữa, là một cảnh báo mới. Tình hình xấu đi trong lúc người bấm đang xem thì phải xem lại, không cho qua.
- [x] Ba con số trên trang, kết luận của lượt quét và nút Cho đi tiếp đọc từ cùng câu lệnh (mục 26.3, 26.4). Máy báo lỗi hay im lặng rồi bị gỡ, cài lại, rời nhóm thì vẫn tính, tới khi có người thấy con số đó và bấm Cho đi tiếp (ca 100, 117, 118).
- [x] Máy đã được cho qua mà hỏng vì lý do khác, hoặc chạy được rồi mới hỏng, thì giữ bản lại lần nữa (ca 101, 122).
- [x] Cho đi tiếp không xoá số lần chết: Máy đã chết vì bản này vẫn là chưa ổn tới khi chạy yên đủ 8 giờ (ca 129). Nút này không áp vào một bản chỉ bị tạm dừng (ca 137).
- [x] Hộp Cho đi tiếp nêu số Máy sẽ không thử lại vì đã chết hoặc không trả lời ba lần (mục 26.5, 33).
- [x] Bỏ bản này sinh một lệnh rút: Máy thử đã nạp phải rời nó, kể cả Máy đang tắt, Máy vừa được phép nạp đúng lúc đó, và Máy từng chết vì bản đang phát hành (ca 57, 114).
- [x] Bản kê tệp cách ly cũ không làm bản mới bị giữ.
- [x] Lời nhắc 7 ngày lặp tối đa mỗi 7 ngày.

## Đã làm (30/12/2026)

Mã ở `internal/agentmanagement/content_{hold,decide,alert}.go`, hai tuyến `continue` và `drop`, trang Gói cập nhật và nhãn nhóm thử ở trang Nhóm. Bài thử chính ở `test/integration/content_hold_test.go` và `web/console/tests/content.spec.ts`. Không migration.

Chưa chạy trên lab Compose: cảnh báo đi tới Alert Management và trang Cảnh báo, và bấm Cho đi tiếp, Bỏ qua trình duyệt thật với server thật.

## Để lại cho ticket sau

- **19:** Cho đi tiếp dùng chung câu dời `clock_from` với Chạy tiếp (`contentContinueSQL` và câu update trong `content_decide.go`); Chạy tiếp không được đổi bản đang bị giữ. Bỏ đã sinh lệnh rút; Quay lại sinh thêm theo mục 27.2. Bản đang phát hành đang tạm dừng chưa đếm lại Máy như bản bị giữ (`contentTrialCountsSQL` chỉ cho bản đang thử).
- **35:** OpenAPI nháp đã có `continue` và `drop`; các tuyến đọc và hai nút phát hành vẫn chưa có.
- **36:** bấm thật hai nút mới qua trình duyệt, và xem một cảnh báo `content.trial_held` hiện ở trang Cảnh báo.
