# 29: Xu hướng 30 ngày

**What to build:** Mỗi ngày lúc 03:00 server ghi số Máy theo từng tình trạng của mỗi nhóm. Dashboard vẽ xu hướng từ số liệu đó. Xem [spec Phase 6](../spec.md), nhu cầu 60, 61, 72, Q11, Q29.

**Blocked by:** [27 · Dashboard: tình trạng bảo vệ và cài đặt Agent](27-dashboard-bao-ve-va-cai-dat.md)

**Status:** ready-for-agent

- [ ] Ghi số riêng của từng nhóm kèm đường đi từ gốc tới nhóm trong đúng ngày đó; đọc ra được cả số riêng và số gồm nhóm con. Dời hay xoá nhóm không đổi số cũ.
- [ ] Service dừng lúc 03:00 thì ghi bù trong ngày; hết ngày chưa ghi thì để trống, và biểu đồ hiện chỗ trống chứ không phải số 0.
- [ ] Nhiều tiến trình chạy cùng lúc thì mỗi ngày vẫn chỉ một bản số liệu.
- [ ] Giữ 365 ngày rồi xoá.
- [ ] Biểu đồ đọc được bằng trình đọc màn hình và không chỉ phân biệt bằng màu.

**Thêm theo ticket 25, đã duyệt (tự duyệt, 02/01/2027).** Thiết kế ở [LLD 9.14](../../../docs/06-thiet-ke-chi-tiet/09-14-dashboard-va-so-lieu-theo-ngay.md) mục 5, 9.3, 11, 13. Dòng đầu của danh sách trên đổi theo điểm duyệt Đ4: lưu hai số thì người chỉ được cấp vài nhóm con sẽ thấy tổng sai.

- [ ] Một migration, số kế tiếp của Agent Management: hai bảng `compliance_day` và `compliance_day_group` theo mục 5.1, gồm cột `clock_suspect`.
- [ ] Mỗi lượt ghi chạy câu 0 trước, để đánh dấu ngày còn ở tương lai. Chỉ xoá một ngày khi ghi lại được ngay. Ca 10 tới 12.
- [ ] Đồng hồ nhảy tới, lùi về, hay dấu khôi phục nằm ở tương lai thì không ngày đã có số nào thành trống. Câu 1 chặn 365 ngày. Ca 15, 47.
- [ ] `GetComplianceTrend` trả đủ mọi ngày của khoảng, ngày thiếu thì không có số. Ca 13, 14.
- [ ] Biểu đồ ghi dấu ngày ghi muộn và ngày đổi mốc đánh giá, có nút **Xem dạng bảng**.
- [ ] Ba số đo `compliance_day_*` ở mục 13. OpenAPI nháp, 06.23 mục 3, và dòng Hiện trạng của 04.3 mục 9.14.
