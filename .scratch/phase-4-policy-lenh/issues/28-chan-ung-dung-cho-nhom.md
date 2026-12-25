# 28: Chặn ứng dụng cho nhóm

**What to build:** Administrator cấm một chương trình theo SHA-256 hoặc đường dẫn tệp. Agent giả lập từ chối chạy chương trình đó và gửi sự kiện về. Xem [spec Phase 4](../spec.md), nhu cầu 59–62.

**Blocked by:** [27 · Loại trừ quét cho nhóm](27-loai-tru-quet-cho-nhom.md)

**Status:** ready-for-agent

- [ ] Chặn theo SHA-256 vẫn có tác dụng khi đổi tên tệp. Chặn theo đường dẫn chỉ áp với đúng đường dẫn đó.
- [ ] Chỉ nhập tên tệp, không có đường dẫn, thì bị từ chối kèm hướng dẫn.
- [ ] Mỗi mục có ghi chú; tổng số mục tính chung vào trần 500 theo quy tắc ở LLD.
- [ ] SOC tra được lần chạy bị chặn trên trang Sự kiện.
- [ ] Cộng dồn, khoá, lịch sử và trạng thái áp dụng dùng được như hai mục kia.
- [ ] Agent báo lỗi một trong ba mục: hai mục kia vẫn lên bản mới, Console chỉ ra mục lỗi. Ca bắt buộc này của spec chuyển từ Đợt 2 sang đây, vì Đợt 2 chỉ có một mục.
