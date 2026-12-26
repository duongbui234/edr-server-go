# 25: Nghiệm thu Đợt 2

**What to build:** Đợt 2 chạy được trên lab từ đầu tới cuối và nâng cấp được từ Đợt 1. Xem [spec Phase 4](../spec.md), mục Testing Decisions. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 27.3, 28, 29, và bước 12 ở mục 31.

**Blocked by:** [17 · Agent quét theo lịch](17-agent-quet-theo-lich.md), [18 · Tìm Máy chậm hoặc lỗi áp policy](18-tim-may-cham-hoac-loi-ap-policy.md), [19 · Lịch sử policy và quay về bản cũ](19-lich-su-policy-va-quay-ve.md), [20 · Khoá một mục ở nhóm cha](20-khoa-muc-o-nhom-cha.md), [21 · Dời và xoá nhóm](21-doi-va-xoa-nhom.md), [22 · Chuyển Máy sang nhóm khác](22-chuyen-may-sang-nhom-khac.md), [23 · Lọc nhóm cha gồm cả nhóm con](23-loc-nhom-cha-gom-nhom-con.md), [24 · Thử tải 100 Agent đổi policy](24-thu-tai-100-agent-doi-policy.md)

**Status:** resolved

- [x] `make lab-smoke` có ca đặt lịch cho nhóm, Máy báo đã áp dụng, tới kỳ thì quét và "Lần quét gần nhất" ghi nguồn là lịch.
- [x] `make lab-console` có ca cây nhóm, lịch kế thừa, khoá, quay về bản cũ, chuyển Máy, hai người cùng sửa, Read-only và bàn phím. Thanh điều hướng có thêm mục Nhóm mà vẫn một dòng từ màn 1280px.
- [x] `make lab-upgrade` nâng từ Đợt 1 với nhiều nhóm phẳng: nhóm nằm dưới nhóm gốc, không Máy nào đổi hành vi. Có một nhóm cũ trùng tên nhóm gốc. Đã thử đường lùi: sau khi lùi, Agent vẫn gửi sự kiện.
- [x] `scripts/lab-upgrade.sh` so mọi dòng `agent_group` trước và sau khi nâng. Migration thêm nhóm gốc nên phép so phải bỏ dòng này ra, còn các nhóm cũ vẫn phải giữ nguyên.
- [x] Khôi phục database của Agent Management về trước lần lưu policy, lần chuyển Máy và lần tạo nhóm gần nhất: Agent về policy của bản sao và báo Đã áp dụng. Nạp được bản sao chụp trước migration `00025`.
- [x] 04.3 mục 9.3 cập nhật dòng `Hiện trạng`, và sơ đồ nếu có khung nét đứt thành thật. Mục 12.2 thêm dòng hạn lưu của lịch sử policy (365 ngày). Các chỗ còn ghi "chưa có mã" cho phần nhóm và policy ở 04.3, 06.1, 06.11, 06.19, 06.23, LLD 9.9, LLD 9.3 và [danh mục LLD](../../../docs/06-thiet-ke-chi-tiet/README.md) được sửa theo mã.
- [x] Code review cả đợt theo `CODING_STANDARDS.md`; điểm phát hiện được sửa hoặc ghi lý do.
- [x] `make check` đạt.

## Kết quả nghiệm thu, 26/12/2026

Mọi bước của `make check` đạt trên CI của PR #20, commit `5f9e48c` (16/16 việc). Trên máy của người dùng chạy riêng từng bước:

| Bước | Kết quả |
| --- | --- |
| `make check-fast`, `secrets` | Đạt |
| `test` | Chia năm phần, có `-race`. Một bài đỏ lúc máy quá tải, `TestEngineRecoversWhenAStoreComesBack/PostgreSQL` của Detection engine, dịch vụ đợt này không sửa; chạy riêng thì đạt, trên CI cũng đạt |
| Console | 221 bài Vitest và 246 bài trình duyệt đạt trên bản đã sửa theo review; bài thứ 247 thêm sau, đạt cùng các bài trang Nhóm |
| `lab-smoke` | Đạt, có ca quét theo lịch và ca khôi phục database về trước lần đổi lịch, tạo nhóm và chuyển Máy |
| `lab-console` | Lượt đầu 13 ca đạt, 3 ca đỏ vì bài thử tìm nhầm phần tử, 5 ca chưa chạy tới. Sửa bài thử, chạy lại Phase 2 và Phase 4: 9/9 |
| `lab-upgrade` | Bài mới nâng từ cuối Đợt 1, lùi lại, nạp bản sao chưa có cây nhóm: đạt. `lab-upgrade.sh` bỏ nhóm gốc khỏi phép so: đạt |
| `lab-load`, bài `policy` | Đạt, số đo ở [ticket 24](24-thu-tai-100-agent-doi-policy.md) |

**Review cả đợt** (bốn agent: Agent Management và Agent Gateway; API Gateway và các dịch vụ khác; Console; Agent giả lập và script lab), theo `CODING_STANDARDS.md` và theo LLD 9.3. Đã sửa, đáng kể nhất:

- **Nặng:** đọc danh sách nhóm giữ một kết nối database trong lúc xin thêm một kết nối, nên vài lời gọi cùng lúc làm Agent Management đứng 5 giây.
- Khoá một mục ở nhóm lớn ghi từng nhóm một, có thể vượt hạn 5 giây khi database ở xa.
- Chín tuyến nhóm, policy và chuyển Máy chưa có bài thử nào với bảng quyền thật.
- Agent giả lập bỏ mất một kỳ quét khi lịch mới tới lúc lần quét theo lịch cũ còn chạy trong cùng ngày.
- Console: rời trang lúc đang sửa dở lịch mà không hỏi; thao tác đã lưu nhưng mất câu trả lời thì báo sai là chưa làm; trang Cảnh báo bị từ chối vẫn tự hỏi lại, mỗi lần thêm một dòng kiểm toán.

Để lại, chưa sửa:

1. Nhóm đã xoá được nhớ 400 ngày mà cảnh báo có thể sống tới ngày 455. **Đã sửa**: người dùng chốt 460 ngày (26/12/2026), LLD 9.3 việc mở 7.
2. Nút Quay lại của trình duyệt không hỏi khi đang sửa dở lịch. Chặn được thì phải đổi sang data router của React Router.
3. Hai nút **Thử lại** (một phiên bản trong lịch sử, lịch của nhóm ở trang Máy) làm mất tiêu điểm bàn phím sau khi bấm.
4. Khoá nhóm lớn vẫn ghi một câu kiểm toán cho mỗi nhóm mất giá trị; phần còn lại đã ghi theo lô.
