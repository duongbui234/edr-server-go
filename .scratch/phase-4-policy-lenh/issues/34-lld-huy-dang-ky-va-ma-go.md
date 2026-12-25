# 34: LLD huỷ đăng ký và mã gỡ

**What to build:** Bản thiết kế chi tiết của luồng 9.7, theo [ADR 0015](../../../docs/adr/0015-huy-dang-ky-co-hieu-luc-ngay-o-server.md) và [ADR 0016](../../../docs/adr/0016-ma-go-tu-mang-gio-het-han.md), để người dùng duyệt trước khi viết mã Đợt 4. Xem [spec Phase 4](../spec.md), nhu cầu 72–88, mục Vòng đời và mã gỡ.

**Blocked by:** [01 · LLD đường gửi xuống và lệnh](01-lld-duong-gui-xuong-va-lenh.md)

**Status:** ready-for-agent

- [ ] Có bảng chuyển vòng đời của Agent, gồm huỷ đăng ký, thu hồi khẩn cấp, thay thế, đã gỡ, và cài lại sau từng trường hợp.
- [ ] Có định dạng mã gỡ, thuật toán bảo vệ, cách Agent kiểm khi không có mạng và ví dụ kiểm được bằng tay. Dùng thư viện mật mã chuẩn, so khớp trong thời gian không đổi.
- [ ] Chốt điểm (d) ở mục Further Notes của spec: độ dài mã đủ an toàn mà người ta gõ tay được, và giới hạn số lần thử ở Agent.
- [ ] Nêu đường đi của tin gỡ khi chứng chỉ của Agent đã bị thu hồi.
- [ ] Nêu cách tránh cảnh báo mức Cao sai khi khôi phục database làm mất hồ sơ cấp mã.
- [ ] Chốt tên các quyền về huỷ đăng ký và mã gỡ đang là đề xuất ở [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 1.2.
- [ ] LLD cần container, topic hay luồng khác [04.3](../../../docs/03-kien-truc-backend.md) thì 04.3 sửa trước, kèm ADR nếu quyết định khó đảo ngược.
- [ ] SQL và Protobuf trong bản nháp đã chạy thử; phần đã chạy và chưa chạy ghi trong LLD.
- [ ] Có mục kiểm thử, thứ tự triển khai, đường lùi, việc xảy ra khi khôi phục PostgreSQL, và bảng Việc còn mở. [README của LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) có dòng cho LLD này.
- [ ] Một agent độc lập đã review bản nháp; điểm nêu ra được sửa hoặc ghi lý do.
- [ ] Người dùng đã duyệt. Ticket 35–40 sửa lại nếu LLD đổi yêu cầu.
