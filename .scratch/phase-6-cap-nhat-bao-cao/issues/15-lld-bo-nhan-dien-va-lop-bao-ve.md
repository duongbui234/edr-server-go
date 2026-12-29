# 15: LLD bộ nhận diện và tình trạng lớp bảo vệ

**What to build:** Phần thiết kế nối vào 06.20: vòng đời một bản bộ nhận diện từ lúc phát hành tới lúc bị thay, và cách Agent báo lớp bảo vệ có đang bật không. LLD được duyệt trước khi viết mã của ticket 16–20. Xem [spec Phase 6](../spec.md), nhu cầu 32–47, mục Bộ nhận diện, Cảnh báo hệ thống.

**Blocked by:** [08 · LLD nâng cấp Agent](08-lld-nang-cap-agent.md)

**Status:** ready-for-agent

- [ ] Có bảng trạng thái: trong kho, đang thử, đang phát hành, bản trước, bị giữ lại, bị đánh dấu lỗi. Ai chuyển, theo đồng hồ nào.
- [ ] Có hợp đồng Agent cho bản đang nạp, lỗi nạp và tình trạng lớp bảo vệ, kèm cách xử lý Agent cũ.
- [ ] Chốt điểm (d), (f) và phần bộ nhận diện của điểm (j) ở mục Further Notes của spec.
- [ ] Nêu khi nào Agent Management trả lời một gói đang được dùng hoặc đã bị thay, cho việc xoá ở 06.20 mục 7.2 và 8.1.
- [ ] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [ ] LLD đã duyệt. Ticket 16–20 sửa lại nếu LLD đổi yêu cầu.
