# 19: Xuất cảnh báo ra STIX và CEF

**What to build:** SOC Analyst xuất tối đa 100 cảnh báo để chia sẻ hoặc nạp vào hệ thống khác. Xem [spec Phase 3](../spec.md), nhu cầu 60–62, và [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 7.

**Blocked by:** [06 · Đổi trạng thái cảnh báo và nghiệm thu Đợt 1](06-doi-trang-thai-canh-bao.md)

**Status:** ready-for-agent

- [ ] STIX 2.1 qua được kiểm bằng JSON Schema. Xuất hai lần cho cùng định danh.
- [ ] Tên luật chứa dấu gạch đứng và xuống dòng vẫn cho đúng một dòng CEF. Có bộ mẫu CEF dùng chung cho Phase 5.
- [ ] Có cảnh báo ngoài phạm vi thì từ chối cả yêu cầu. Quá 8 MiB thì báo rõ và đề nghị chọn ít hơn.
- [ ] Xuất phải ghi được kiểm toán: khuôn, số lượng, danh sách cảnh báo. Read-only bị từ chối.
