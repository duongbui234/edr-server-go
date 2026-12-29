# 29: Xu hướng 30 ngày

**What to build:** Mỗi ngày lúc 03:00 server ghi số Máy theo từng tình trạng của mỗi nhóm. Dashboard vẽ xu hướng từ số liệu đó. Xem [spec Phase 6](../spec.md), nhu cầu 60, 61, 72, Q11, Q29.

**Blocked by:** [27 · Dashboard: tình trạng bảo vệ và cài đặt Agent](27-dashboard-bao-ve-va-cai-dat.md)

**Status:** ready-for-agent

- [ ] Ghi cả số riêng và số gồm nhóm con, theo cây nhóm của đúng ngày đó. Dời hay xoá nhóm không đổi số cũ.
- [ ] Service dừng lúc 03:00 thì ghi bù trong ngày; hết ngày chưa ghi thì để trống, và biểu đồ hiện chỗ trống chứ không phải số 0.
- [ ] Nhiều tiến trình chạy cùng lúc thì mỗi ngày vẫn chỉ một bản số liệu.
- [ ] Giữ 365 ngày rồi xoá.
- [ ] Biểu đồ đọc được bằng trình đọc màn hình và không chỉ phân biệt bằng màu.
