# 14: Cây nhóm

**What to build:** Administrator thấy các nhóm Máy thành một cây dưới nhóm gốc "Toàn tổ chức", tạo được nhóm con và đổi tên nhóm. Các nhóm phẳng đang có tự nằm dưới nhóm gốc sau khi nâng cấp. Xem [spec Phase 4](../spec.md), nhu cầu 29, 30, 34.

**Blocked by:** [12 · Nghiệm thu Đợt 1](12-nghiem-thu-dot-1.md), [13 · LLD nhóm và policy](13-lld-nhom-va-policy.md)

**Status:** ready-for-agent

- [ ] Sau nâng cấp có đúng một nhóm gốc, mọi nhóm cũ là con trực tiếp của nó, và mỗi Máy vẫn ở nhóm cũ.
- [ ] Tạo nhóm ở tầng thứ 6 thì bị từ chối kèm lý do.
- [ ] Nhóm gốc không xoá, không dời được.
- [ ] Đổi tên nhóm thì sự kiện, cảnh báo và token cũ hiện tên mới. Trùng tên bị từ chối theo quy tắc ở LLD.
- [ ] Trang nhóm cho thấy số Máy của từng nhóm. SOC Analyst và Read-only xem được, không sửa được.
- [ ] Tạo token đăng ký chọn được nhóm trong cây.
