# 20: Khoá một mục ở nhóm cha

**What to build:** Administrator khoá lịch quét ở nhóm cha để mọi nhóm bên dưới dùng đúng lịch đó. Trước khi khoá, Console liệt kê các nhóm sẽ mất giá trị riêng. Xem [spec Phase 4](../spec.md), nhu cầu 45, 46.

**Blocked by:** [16 · Lịch quét tới Agent, trang Máy cho biết đã áp chưa](16-lich-toi-agent-va-trang-thai-ap-dung.md)

**Status:** ready-for-agent

- [ ] Hai nhóm con đang có lịch riêng: Console liệt kê cả hai; khoá xong thì Máy của chúng nhận lịch của nhóm cha.
- [ ] Khoá và xoá giá trị riêng nằm trong một giao dịch. Một nhóm lỗi thì không nhóm nào đổi.
- [ ] Danh sách nhóm mất giá trị thay đổi sau khi xem thì phải xác nhận lại.
- [ ] Nhóm con không đặt được giá trị ở mục đã khoá, kể cả khi gọi thẳng API. Console nói nhóm nào đang khoá.
- [ ] Mở khoá thì nhóm con đặt lại được; giá trị cũ không tự trở về nhưng còn trong lịch sử.
