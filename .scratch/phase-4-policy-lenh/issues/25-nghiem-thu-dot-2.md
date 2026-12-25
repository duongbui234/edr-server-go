# 25: Nghiệm thu Đợt 2

**What to build:** Đợt 2 chạy được trên lab từ đầu tới cuối và nâng cấp được từ Đợt 1. Xem [spec Phase 4](../spec.md), mục Testing Decisions. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 27.3, 28, 29, và bước 12 ở mục 31.

**Blocked by:** [17 · Agent quét theo lịch](17-agent-quet-theo-lich.md), [18 · Tìm Máy chậm hoặc lỗi áp policy](18-tim-may-cham-hoac-loi-ap-policy.md), [19 · Lịch sử policy và quay về bản cũ](19-lich-su-policy-va-quay-ve.md), [20 · Khoá một mục ở nhóm cha](20-khoa-muc-o-nhom-cha.md), [21 · Dời và xoá nhóm](21-doi-va-xoa-nhom.md), [22 · Chuyển Máy sang nhóm khác](22-chuyen-may-sang-nhom-khac.md), [23 · Lọc nhóm cha gồm cả nhóm con](23-loc-nhom-cha-gom-nhom-con.md), [24 · Thử tải 100 Agent đổi policy](24-thu-tai-100-agent-doi-policy.md)

**Status:** ready-for-agent

- [ ] `make lab-smoke` có ca đặt lịch cho nhóm, Máy báo đã áp dụng, tới kỳ thì quét và "Lần quét gần nhất" ghi nguồn là lịch.
- [ ] `make lab-console` có ca cây nhóm, lịch kế thừa, khoá, quay về bản cũ, chuyển Máy, hai người cùng sửa, Read-only và bàn phím. Thanh điều hướng có thêm mục Nhóm mà vẫn một dòng từ màn 1280px.
- [ ] `make lab-upgrade` nâng từ Đợt 1 với nhiều nhóm phẳng: nhóm nằm dưới nhóm gốc, không Máy nào đổi hành vi. Có một nhóm cũ trùng tên nhóm gốc. Đã thử đường lùi: sau khi lùi, Agent vẫn gửi sự kiện.
- [ ] `scripts/lab-upgrade.sh` so mọi dòng `agent_group` trước và sau khi nâng. Migration thêm nhóm gốc nên phép so phải bỏ dòng này ra, còn các nhóm cũ vẫn phải giữ nguyên.
- [ ] Khôi phục database của Agent Management về trước lần lưu policy, lần chuyển Máy và lần tạo nhóm gần nhất: Agent về policy của bản sao và báo Đã áp dụng. Nạp được bản sao chụp trước migration `00025`.
- [ ] 04.3 mục 9.3 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. Mục 12.2 thêm dòng hạn lưu của lịch sử policy (365 ngày). Các chỗ còn ghi "chưa có mã" cho phần nhóm và policy ở 04.3, 06.1, 06.11, 06.19, 06.23, LLD 9.9, LLD 9.3 và [danh mục LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) được sửa theo mã.
- [ ] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [ ] `make check` đạt.
