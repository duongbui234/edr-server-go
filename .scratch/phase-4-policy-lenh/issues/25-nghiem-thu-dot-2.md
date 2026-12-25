# 25: Nghiệm thu Đợt 2

**What to build:** Đợt 2 chạy được trên lab từ đầu tới cuối và nâng cấp được từ Đợt 1. Xem [spec Phase 4](../spec.md), mục Testing Decisions.

**Blocked by:** [17 · Agent quét theo lịch](17-agent-quet-theo-lich.md), [18 · Tìm Máy chậm hoặc lỗi áp policy](18-tim-may-cham-hoac-loi-ap-policy.md), [19 · Lịch sử policy và quay về bản cũ](19-lich-su-policy-va-quay-ve.md), [20 · Khoá một mục ở nhóm cha](20-khoa-muc-o-nhom-cha.md), [21 · Dời và xoá nhóm](21-doi-va-xoa-nhom.md), [22 · Chuyển Máy sang nhóm khác](22-chuyen-may-sang-nhom-khac.md), [23 · Lọc nhóm cha gồm cả nhóm con](23-loc-nhom-cha-gom-nhom-con.md), [24 · Thử tải 100 Agent đổi policy](24-thu-tai-100-agent-doi-policy.md)

**Status:** ready-for-agent

- [ ] `make lab-smoke` có ca đặt lịch cho nhóm và Máy báo đã áp dụng.
- [ ] `make lab-console` có ca cây nhóm, lịch kế thừa, khoá, quay về bản cũ, chuyển Máy, hai người cùng sửa và Read-only.
- [ ] `make lab-upgrade` nâng từ Đợt 1 với nhiều nhóm phẳng: nhóm nằm dưới nhóm gốc, không Máy nào đổi hành vi. Đã thử đường lùi.
- [ ] 04.3 mục 9.3 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật.
- [ ] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [ ] `make check` đạt.
