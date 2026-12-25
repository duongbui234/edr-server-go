# 20: Khoá một mục ở nhóm cha

**What to build:** Administrator khoá lịch quét ở nhóm cha để mọi nhóm bên dưới dùng đúng lịch đó. Trước khi khoá, Console liệt kê các nhóm sẽ mất giá trị riêng. Xem [spec Phase 4](../spec.md), nhu cầu 45, 46. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 17.2 (Đ16), 20.3, 25, 26, và bước 7 ở mục 31.

**Blocked by:** [16 · Lịch quét tới Agent, trang Máy cho biết đã áp chưa](16-lich-toi-agent-va-trang-thai-ap-dung.md)

**Status:** ready-for-agent

- [ ] Hai nhóm con đang có lịch riêng: Console liệt kê cả hai; khoá xong thì Máy của chúng nhận lịch của nhóm cha.
- [ ] Khoá được cả khi nhóm đó chưa đặt lịch riêng: lịch đang kế thừa được giữ cố định (Đ16).
- [ ] Nhóm bên dưới mất cả giá trị riêng lẫn khoá riêng, và cả hai có trong danh sách trước khi xác nhận. Sau này mở khoá phía trên thì không nhóm con nào tự khoá lại.
- [ ] Khoá và xoá giá trị riêng nằm trong một giao dịch. Một nhóm lỗi thì không nhóm nào đổi. Mỗi nhóm mất giá trị có một phiên bản mới và một bản ghi kiểm toán.
- [ ] Danh sách nhóm mất giá trị thay đổi sau khi xem thì phải xác nhận lại. Gọi thẳng API mà chưa xác nhận thì cũng bị từ chối.
- [ ] Nhóm con không đặt được giá trị ở mục đã khoá, kể cả khi gọi thẳng API. Console nói nhóm nào đang khoá.
- [ ] Mở khoá thì nhóm con đặt lại được; giá trị cũ không tự trở về nhưng còn trong lịch sử.
