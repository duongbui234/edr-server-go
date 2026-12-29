# 07: Xoá gói không dùng nữa

**What to build:** Administrator xoá một gói Agent để lấy lại chỗ. Agent Management giữ danh mục phiên bản có trong kho và là bên quyết có được xoá không. Ca bị chặn vì đang là đích của một nhóm kiểm đủ ở ticket 09. Xem [spec Phase 6](../spec.md), nhu cầu 7, điểm (a).

**Blocked by:** [05 · Đứt giữa chừng không để lại gói dở](05-dut-giua-chung-khong-de-lai-goi-do.md), [37 · Agent tải gói từ kho](37-agent-tai-goi-tu-kho.md)

**Status:** ready-for-agent

- [ ] Gói mới nhập có trong danh mục của Agent Management trong vòng một phút, kể cả khi trước đó Agent Management đang dừng.
- [ ] Xoá xong thì Agent tải nhận 404 và chỗ trên đĩa được trả lại.
- [ ] Agent Management dừng lúc bấm Xoá, hoặc câu trả lời bị mất: gói ở trạng thái "Đang xoá" rồi tự xong, hai bên không lệch nhau.
- [ ] Xoá đua với giao dịch chọn phiên bản đó: đúng một bên thắng, không kẹt.
- [ ] Khôi phục database của từng bên: danh mục và kho khớp lại sau một phút, và không gói nào bị xoá mà không ai yêu cầu.
- [ ] Một gói không xoá được không làm gói mới nhập phải chờ.
- [ ] `lab-smoke` xoá gói nó vừa nhập ở cuối bài, để chạy nhiều lần trên cùng một lab không đầy kho.
