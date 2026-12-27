# 04: Khai SIEM và gửi bản thử

**What to build:** Administrator khai địa chỉ, cổng, CA tin cậy và mức độ tối thiểu của SIEM, rồi bấm gửi bản thử. Console nói "đã gửi lên kết nối" kèm mã `EDR-TEST-…`, và tìm đúng mã đó thấy ở bộ nhận của lab. Xem [spec Phase 5](../spec.md), nhu cầu 1–3, 5–7, mục Kết nối ra ngoài.

**Blocked by:** [03 · Trang Tích hợp](03-trang-tich-hop.md)

**Status:** ready-for-agent

- [x] Lab có Filebeat nhận syslog TLS và tự đọc CEF. Bản thử hiện ở đó với các trường đọc đúng.
- [x] Console không dùng chữ "thành công" cho bản thử.
- [x] Khai được CA hệ thống hoặc nạp CA nội bộ. Ô nhập sai thì báo ngay tại ô đó.
- [x] Bộ nhận đòi chứng chỉ phía EDR: nạp chứng chỉ và khoá thì gửi được, thiếu thì bị từ chối kèm lý do.
- [x] Bí mật đã lưu chỉ hiện là đã có. Sửa trường khác thì bí mật giữ nguyên.
- [x] Mất tệp khoá: dịch vụ vẫn chạy, Console báo phải nhập lại bí mật.
- [x] Phần mã hoá bằng tệp khoá chuyển sang gói dùng chung. Bí mật mã gỡ đã lưu từ trước vẫn mở được.
- [x] Cấu hình và bản ghi kiểm toán nằm trong một giao dịch. Kiểm toán lỗi thì cấu hình không đổi.
- [x] Hai Administrator cùng sửa: người lưu sau, dựa trên dữ liệu đã cũ, bị từ chối.
- [x] SOC Analyst và Read-only gọi thẳng API ghi thì bị từ chối, có bản ghi kiểm toán.
- [x] Tìm bí mật trong log, bus, kiểm toán, lỗi và phản hồi API: không có.
- [x] Đổi địa chỉ, cổng hay CA mà không nạp lại chứng chỉ và khoá phía EDR thì bị từ chối ([06.22](../../../docs/06-thiet-ke-chi-tiet/22-integration-service.md) Đ1).
- [x] Dán tệp gộp chứng chỉ và khoá vào ô chứng chỉ hay ô CA thì bị từ chối (06.22 mục 4.4).
- [x] Bản thử được ghi kiểm toán trước khi nối; huỷ yêu cầu giữa chừng vẫn còn dấu vết (06.22 mục 10).

**Kết quả (28/12/2026):** Đã viết phần khai SIEM, bản thử, gói `internal/platform/secretbox`, ba tuyến REST, form ở trang Tích hợp và bộ nhận Filebeat của lab. Kiểm bằng `make check-fast`, test tích hợp `test/integration/...` và `make console-check`; chỗ khác với 06.22 ghi ở dòng "Thay đổi" của nó. Các ô đã đánh dấu kiểm bằng test với máy chủ TLS và PostgreSQL thật. Ô đầu để trống, **chờ CI xác nhận**: cấu hình Filebeat đã chạy thử trong container không mạng với bộ gửi thật và đọc đúng các trường CEF, còn đường qua Compose (`lab-env.sh` sinh chứng chỉ, `integration-key-init`, mạng `external`, `lab-smoke`) chưa chạy ở máy viết mã. Còn thiếu tới ticket 05: dịch vụ mới chặn các dải cố định, chưa chặn mạng container và địa chỉ của máy chủ EDR.

**Kết quả CI (28/12/2026, PR #30 tại `2c1b493`):** `lab-smoke` đạt, nên ô đầu đã đánh dấu. Lượt trước tại `faf3ee3` hỏng ở `lab-smoke`, `lab-console` và `lab-events` vì image của Integration Service không có thư mục khoá, `integration-key-init` bị từ chối ghi; `2c1b493` sửa việc đó.
