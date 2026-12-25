# 26: LLD loại trừ quét, chặn ứng dụng và tệp cách ly

**What to build:** Bản thiết kế chi tiết của luồng 9.4 và hai mục policy còn lại, để người dùng duyệt trước khi viết mã Đợt 3. Xem [spec Phase 4](../spec.md), nhu cầu 57–71, mục Tệp cách ly.

**Blocked by:** [13 · LLD nhóm và policy](13-lld-nhom-va-policy.md)

**Status:** ready-for-agent

- [ ] Có quy tắc so đường dẫn Windows: hoa thường, dấu gạch chéo, tên ngắn 8.3, đường dẫn mạng, và thư mục có bao gồm thư mục con hay không.
- [ ] Có hợp đồng của sự kiện cách ly thêm trường, bản kê, lệnh khôi phục và ngoại lệ tệp; Agent bản cũ vẫn gửi được.
- [ ] Chốt điểm (c) ở mục Further Notes của spec: bản kê lớn hơn trần của một bản ghi thì chia thế nào, và mất một phần thì xử lý ra sao.
- [ ] Nêu rõ thứ tự ưu tiên giữa loại trừ quét, ngoại lệ tệp và chặn ứng dụng.
- [ ] Chốt tên các quyền về tệp cách ly đang là đề xuất ở [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 1.2.
- [ ] LLD cần container, topic hay luồng khác [04.3](../../../docs/03-kien-truc-backend.md) thì 04.3 sửa trước, kèm ADR nếu quyết định khó đảo ngược.
- [ ] SQL và Protobuf trong bản nháp đã chạy thử; phần đã chạy và chưa chạy ghi trong LLD.
- [ ] Có mục kiểm thử, thứ tự triển khai, đường lùi, việc xảy ra khi khôi phục PostgreSQL, và bảng Việc còn mở. [README của LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) có dòng cho LLD này.
- [ ] Một agent độc lập đã review bản nháp; điểm nêu ra được sửa hoặc ghi lý do.
- [ ] Người dùng đã duyệt. Ticket 27–33 sửa lại nếu LLD đổi yêu cầu.
