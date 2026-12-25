# 14: Cây nhóm

**What to build:** Administrator thấy các nhóm Máy thành một cây dưới nhóm gốc "Toàn tổ chức", tạo được nhóm con và đổi tên nhóm. Các nhóm phẳng đang có tự nằm dưới nhóm gốc sau khi nâng cấp. Xem [spec Phase 4](../spec.md), nhu cầu 29, 30, 34. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 20.1, 20.2, 22.1, 23.2, 23.3, 25, 26, và bước 1 ở mục 31.

**Blocked by:** [12 · Nghiệm thu Đợt 1](12-nghiem-thu-dot-1.md), [13 · LLD nhóm và policy](13-lld-nhom-va-policy.md)

**Status:** ready-for-agent

- [ ] Sau nâng cấp có đúng một nhóm gốc, mọi nhóm cũ là con trực tiếp của nó, và mỗi Máy vẫn ở nhóm cũ. Nhóm cũ trùng tên "Toàn tổ chức" thì được thêm đuôi, không bị gộp.
- [ ] Tạo nhóm ở tầng thứ 6 thì bị từ chối kèm lý do.
- [ ] Đã có 1.000 nhóm đang dùng, hoặc 2.000 nhóm tính cả nhóm xoá trong 400 ngày gần nhất, thì không tạo được nhóm mới, kèm lý do (Đ18).
- [ ] Nhóm gốc không xoá, không dời, không đổi tên được.
- [ ] Đổi tên nhóm thì sự kiện, cảnh báo và token cũ hiện tên mới. Tên là duy nhất trong cả cây; tên của nhóm đã xoá thì dùng lại được (Đ15). Người đổi tên sau, dựa trên dữ liệu đã cũ, thì bị từ chối.
- [ ] Trang nhóm cho thấy số Máy của từng nhóm. SOC Analyst và Read-only xem được, không sửa được: `groups.read` mở cho cả ba vai trò (Đ12), kể cả ở `GET /agent-groups` đang có.
- [ ] Người được cấp "Kế toán" không tự thấy "Kế toán kho". Tài khoản giới hạn nhóm không tạo, không đổi tên nhóm được (Đ13).
- [ ] Tạo token đăng ký chọn được nhóm trong cây.
- [ ] Danh sách nhóm, danh sách Máy và hai lệnh CLI tra nhóm theo tên chỉ thấy nhóm đang dùng.
- [ ] Lúc khởi động, nhóm đã xoá mà còn Máy hiện hành hoặc token còn hiệu lực (do lùi bản) được khôi phục thẳng dưới nhóm gốc, có bản ghi kiểm toán; nhóm thiếu dòng policy đích được thêm. Bước này lỗi thì dịch vụ vẫn khởi động.
- [ ] Đổi cùng mã: khối Protobuf của nhóm ở [06.11](../../../docs/06-thiet-ke-chi-tiet/11-dang-ky-agent.md), `agent_policy.proto` mới (LLD 9.3 giữ bản chép) và `scripts/proto-sync.sh`, OpenAPI nháp, bảng RPC ở [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 1.1. Phần chữ của các tài liệu này đã sửa sau khi duyệt LLD.
