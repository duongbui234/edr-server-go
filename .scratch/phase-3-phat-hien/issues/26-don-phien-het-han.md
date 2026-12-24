# 26: Đóng phiên hết hạn chạy nền

**What to build:** Phiên bỏ không quá hạn được đóng và có bản ghi `session.expire`, không cần ai dùng lại nó. Xem [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 8.8 và việc mở 8.

**Blocked by:** Không

**Status:** ready-for-agent

- [ ] Lượt dọn mỗi phút, tối đa 100 phiên một lô, lý do chọn như `Check`.
- [ ] Một `Check` chạy cùng lúc với lượt dọn chỉ tạo đúng một `session.expire` cho phiên.
- [ ] Ghi kiểm toán lỗi thì lô rollback và lượt sau làm lại; phiên vẫn bị từ chối.
- [ ] Đồng hồ được tiêm vào test; tiến trình dừng êm trong ngân sách tắt.

## Comments

**24/12/2026** Chờ người dùng duyệt 06.23 mục 8. Duyệt xong đổi `Status` sang `ready-for-agent`.

**24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt 06.23 mục 8, bắt đầu viết mã.
