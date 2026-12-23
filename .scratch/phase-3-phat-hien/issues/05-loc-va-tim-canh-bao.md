# 05: Lọc và tìm cảnh báo

**What to build:** SOC Analyst thu hẹp danh sách tới đúng việc của mình và tìm được một cảnh báo cụ thể. Xem [spec Phase 3](../spec.md), nhu cầu 12–13, và [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 6.2.

**Blocked by:** [04 · Trang Cảnh báo: danh sách và chi tiết](04-trang-canh-bao-danh-sach-va-chi-tiet.md)

**Status:** ready-for-agent

- [ ] Lọc theo thời gian, mức độ, trạng thái, nguồn, luật, Máy và nhóm; kết hợp được nhiều bộ lọc.
- [ ] Lọc theo Máy hiện cả cảnh báo của bản cài cũ khi Máy đã cài lại Agent.
- [ ] Tìm theo một phần tên luật hoặc tên Máy, hoặc đúng cả IP, mã băm, tài khoản. `%` và `_` khớp nghĩa đen.
- [ ] Không dò được tên Máy ngoài phạm vi, kể cả trong cảnh báo chạm hai nhóm.
- [ ] Đổi quyền giữa lúc lật trang thì trang sau theo quyền mới.
- [ ] Trang chi tiết Máy có liên kết "Cảnh báo của Máy này".
