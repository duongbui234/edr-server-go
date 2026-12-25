# 23: Lọc nhóm cha gồm cả nhóm con

**What to build:** Chọn một nhóm cha ở bộ lọc thì thấy cả dữ liệu của các nhóm con, trên trang Máy, Sự kiện, Cảnh báo và Lệnh. Xem [spec Phase 4](../spec.md), nhu cầu 39.

**Blocked by:** [14 · Cây nhóm](14-cay-nhom.md)

**Status:** ready-for-agent

- [ ] Bốn trang cho cùng nghĩa của bộ lọc. Bộ lọc hiện nhóm theo cây.
- [ ] Sự kiện và cảnh báo lọc theo nhóm lúc nhận; Máy và Lệnh lọc theo nhóm hiện tại. Console nói rõ điều này.
- [ ] Lọc theo nhóm cha không cho SOC Analyst thấy thêm nhóm con ngoài phạm vi của mình.
- [ ] Không lấy được cây nhóm thì báo lỗi, không trả kết quả thiếu mà không nói.
- [ ] Lọc theo nhóm gốc trên trang Sự kiện không chậm hơn đáng kể so với không lọc, có số đo.
