# 21: Dời và xoá nhóm

**What to build:** Administrator dời một nhóm sang nhánh khác khi cơ cấu tổ chức đổi, và xoá nhóm không còn dùng. Xem [spec Phase 4](../spec.md), nhu cầu 34–38.

**Blocked by:** [15 · Đặt lịch quét cho một nhóm](15-dat-lich-quet-cho-nhom.md)

**Status:** ready-for-agent

- [ ] Trước khi dời, Console hiện số nhóm và số Máy bị đổi policy.
- [ ] Dời nhóm vào chính nhánh của nó hoặc làm cây quá 5 tầng thì bị từ chối.
- [ ] Hai Administrator cùng dời hai nhóm sao cho tạo vòng: một thao tác bị từ chối, cây vẫn hợp lệ.
- [ ] Dời vào dưới nhóm đang khoá một mục thì áp dụng quy tắc khoá, và liệt kê giá trị riêng sẽ mất trước khi xác nhận.
- [ ] Nhóm còn Máy, nhóm con hoặc token còn hiệu lực thì không xoá được, kèm lý do. Đăng ký một Máy vào nhóm đúng lúc nhóm bị xoá không để lại Máy không có nhóm.
- [ ] Sự kiện và cảnh báo của nhóm đã xoá vẫn hiện đúng tên nhóm.
