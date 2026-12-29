# 02: Công cụ đóng gói và ký

**What to build:** Bên phát hành chạy một lệnh để sinh khoá, đóng gói, ký và xem lại một gói bất kỳ trong ba loại. Server và Agent giả lập dùng đúng phần mã này để kiểm gói. Theo [06.20](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md) mục 4. Xem [spec Phase 6](../spec.md), nhu cầu 2, 12, mục Gói và chữ ký số.

**Blocked by:** [01 · LLD Update Service và dạng gói](01-lld-update-service.md)

**Status:** resolved

- [x] Sinh khoá không ghi đè tệp đã có, và khoá bí mật chỉ chủ tệp đọc được.
- [x] Đóng gói từ chối ngay những gì server sẽ từ chối: tên tệp lạ, phiên bản sai khuôn, quá cỡ.
- [x] Ký thêm bằng khoá thứ hai mà không phải đóng gói lại. Chỉ tin một trong hai khoá thì gói vẫn đạt.
- [x] Sửa một bit bất kỳ ở phần đầu, hoặc cắt cụt ở bất kỳ độ dài nào, thì gói bị từ chối. Bộ đọc có bài fuzz và không panic.
- [x] Gói ký bằng khoá của loại khác bị từ chối với lý do riêng.
- [x] Khoá do OpenSSL sinh và khoá do `edr-package keygen` sinh được đọc như nhau, vì lab sinh khoá bằng OpenSSL (06.20 mục 14).

**Kết quả (30/12/2026):** Định dạng gói, kiểm chữ ký số, luật của manifest và phần ký nằm ở `internal/contract/packagecontract`; công cụ là `cmd/edr-package` với năm lệnh `keygen`, `build`, `sign`, `inspect`, `verify`. Ca 1–3 của 06.20 mục 15 đạt. Test sửa từng bit của phần đầu và cắt gói ở mọi độ dài, với cả tệp `.edrpkg` lẫn `package.manifest` đứng riêng. Bộ đọc phần đầu chạy fuzz 3 phút (14 triệu lượt), bộ đọc manifest 45 giây (3,3 triệu lượt), không lỗi. Khoá của OpenSSL (PKCS #8, SEC 1) và của `keygen` ký, kiểm như nhau; OpenSSL cũng tự kiểm được chữ ký số của gói. Đã chạy thử lệnh thật với gói 96 MB: sinh khoá, đóng gói, ký thêm, kiểm.

Những chỗ mã phải chọn thêm ghi ở dòng Thay đổi của 06.20. Để lại cho ticket khác: Update Service (03) đổi hằng phiên bản server riêng sang `packagecontract.ServerVersion`; Update Service (04) và Agent giả lập (37) gọi `Header.Verify` cùng các hàm kiểm đi kèm, hiện chưa bên nào dùng.
