# 04: Khai SIEM và gửi bản thử

**What to build:** Administrator khai địa chỉ, cổng, CA tin cậy và mức độ tối thiểu của SIEM, rồi bấm gửi bản thử. Console nói "đã gửi lên kết nối" kèm mã `EDR-TEST-…`, và tìm đúng mã đó thấy ở bộ nhận của lab. Xem [spec Phase 5](../spec.md), nhu cầu 1–3, 5–7, mục Kết nối ra ngoài.

**Blocked by:** [03 · Trang Tích hợp](03-trang-tich-hop.md)

**Status:** ready-for-agent

- [ ] Lab có Filebeat nhận syslog TLS và tự đọc CEF. Bản thử hiện ở đó với các trường đọc đúng.
- [ ] Console không dùng chữ "thành công" cho bản thử.
- [ ] Khai được CA hệ thống hoặc nạp CA nội bộ. Ô nhập sai thì báo ngay tại ô đó.
- [ ] Bộ nhận đòi chứng chỉ phía EDR: nạp chứng chỉ và khoá thì gửi được, thiếu thì bị từ chối kèm lý do.
- [ ] Bí mật đã lưu chỉ hiện là đã có. Sửa trường khác thì bí mật giữ nguyên.
- [ ] Mất tệp khoá: dịch vụ vẫn chạy, Console báo phải nhập lại bí mật.
- [ ] Phần mã hoá bằng tệp khoá chuyển sang gói dùng chung. Bí mật mã gỡ đã lưu từ trước vẫn mở được.
- [ ] Cấu hình và bản ghi kiểm toán nằm trong một giao dịch. Kiểm toán lỗi thì cấu hình không đổi.
- [ ] Hai Administrator cùng sửa: người lưu sau, dựa trên dữ liệu đã cũ, bị từ chối.
- [ ] SOC Analyst và Read-only gọi thẳng API ghi thì bị từ chối, có bản ghi kiểm toán.
- [ ] Tìm bí mật trong log, bus, kiểm toán, lỗi và phản hồi API: không có.
- [ ] Đổi địa chỉ, cổng hay CA mà không nạp lại chứng chỉ và khoá phía EDR thì bị từ chối ([06.22](../../../docs/06-thiet-ke-chi-tiet/22-integration-service.md) Đ1).
- [ ] Dán tệp gộp chứng chỉ và khoá vào ô chứng chỉ hay ô CA thì bị từ chối (06.22 mục 4.4).
- [ ] Bản thử được ghi kiểm toán trước khi nối; huỷ yêu cầu giữa chừng vẫn còn dấu vết (06.22 mục 10).
