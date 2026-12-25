# 19: Lịch sử policy và quay về bản cũ

**What to build:** Administrator xem ai đã đổi gì trong policy của một nhóm và quay về một bản cũ khi thay đổi sai. Xem [spec Phase 4](../spec.md), nhu cầu 49.

**Blocked by:** [15 · Đặt lịch quét cho một nhóm](15-dat-lich-quet-cho-nhom.md)

**Status:** ready-for-agent

- [ ] Mỗi phiên bản có người sửa, giờ sửa và phần khác với bản trước.
- [ ] Quay về tạo phiên bản mới, có bước xác nhận số nhóm và số Máy như khi lưu.
- [ ] Quay về cũng bị từ chối khi có người vừa sửa.
- [ ] Quay về một bản không còn hợp lệ, ví dụ mục đã bị nhóm cha khoá, thì bị từ chối kèm lý do.
- [ ] SOC Analyst và Read-only xem được lịch sử, không quay về được.
