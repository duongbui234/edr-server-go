# 03: Trang Gói cập nhật

**What to build:** Người dùng ở cả ba vai trò mở trang Gói cập nhật từ menu và thấy kho trống, phiên bản EDR Server, chỗ trống và loại gói nào chưa có khoá. Dữ liệu đi từ database của Update Service qua API Gateway, nên ticket mở cả đường của container mới. Xem [spec Phase 6](../spec.md), nhu cầu 9, 11, 13, mục Ranh giới, Quyền.

**Blocked by:** [01 · LLD Update Service và dạng gói](01-lld-update-service.md)

**Status:** resolved

- [x] Update Service chạy trong lab với database, role, danh tính mTLS và tài khoản bus riêng. Role của nó không đọc được database của service khác, tài khoản bus chỉ ghi được topic `audit`.
- [x] Chỉ API Gateway gọi được nó.
- [x] Lab tự sinh khoá riêng, không commit. Khoá bí mật không gắn vào container nào của server.
- [x] Khoá công khai đọc từ tệp trên máy chủ. Khoá hỏng, hoặc một khoá nằm ở hai loại, thì service vẫn chạy nhưng không tin khoá đó; log và trang nêu tên tệp. Không có thư mục khoá thì service không khởi động. Không tuyến nào thêm được khoá.
- [x] Dựng trên lab cuối Phase 5 đang có dữ liệu thì không phải xoá volume nào.
- [x] Update Service dừng: trang này báo tạm thời không dùng được, các trang khác vẫn chạy.
- [x] Có kiểm sức khoẻ, số đo ở Prometheus và luật ranh giới của linter cho container mới.
- [x] Thanh điều hướng thêm một mục mà vẫn một dòng từ màn 1280px. Trang dùng được bằng bàn phím.

**Kết quả (30/12/2026):** Update Service chạy trong lab và trang Gói cập nhật đọc được kho trống qua API Gateway. Mã ở `internal/updateservice`, hợp đồng ở `package_admin.proto` (chỉ có `ListPackages`), test ở `test/integration/updateservice`, `web/console/tests/packages.spec.ts` và `phase6.spec.ts`.

- `lab-smoke` trên lab trống: 542 kiểm tra đạt, không cái nào hỏng. Trong đó có role và tài khoản bus, khoá bí mật không gắn vào container nào, thiếu thư mục khoá thì không khởi động, dừng Update Service thì chỉ trang này trả 503.
- Nâng lab cuối Phase 5 (4f08c2b) có dữ liệu lên bản này: 23 volume cũ giữ nguyên, checksum của Agent, nhóm, tài khoản, luật, cảnh báo và sự kiện không đổi, Agent cũ gửi tiếp được.
- Khoá hỏng và khoá nằm ở hai loại, thử trên lab thật: service vẫn chạy, log và phản hồi nêu đúng tên tệp; bỏ hai tệp đó đi thì cả ba khoá lại được tin.
- Ba bài `lab-upgrade-phase5-dot1` đến `dot3` (đã sửa vì có thêm container) đều đạt.
- `lab-console`: ca nào cũng đã đạt trên mã này, nhưng chưa có lần chạy nào đạt trọn cả 27 ca. Lần thứ hai đạt 26, hỏng ca Phase 6; lần thứ ba đạt 23, hỏng ba ca của Phase 2, 3 và 5, một ca không chạy. Container của project khác trên cùng máy bật hay dừng làm Chromium huỷ yêu cầu đang chạy (`net::ERR_NETWORK_CHANGED`). Với ca Phase 6 đã dựng lại được lỗi này và cho bài test tự thử lại; với ba ca kia mới chỉ thấy khớp thời điểm, và chưa sửa.
- `lab-console` trên CI, bản gộp ea9af00 (cùng mã): 27/27 ca đạt trong một lần chạy, nên không còn ca nào chưa được xác nhận.

Để lại cho ticket khác: `package_upload` và nhập gói (04), `package_sync`, chứng chỉ gọi ra và địa chỉ hai bên nhận (07, 22). Thanh điều hướng của Administrator có 13 mục đã kín ở 1280px, nên mục Báo cáo (31) phải đổi cách xếp.
