# 05: Lọc và tìm cảnh báo

**What to build:** SOC Analyst thu hẹp danh sách tới đúng việc của mình và tìm được một cảnh báo cụ thể. Xem [spec Phase 3](../spec.md), nhu cầu 12–13, và [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 6.2.

**Blocked by:** [04 · Trang Cảnh báo: danh sách và chi tiết](04-trang-canh-bao-danh-sach-va-chi-tiet.md)

**Status:** resolved

- [x] Lọc theo thời gian, mức độ, trạng thái, nguồn, luật, Máy và nhóm; kết hợp được nhiều bộ lọc.
- [x] Lọc theo Máy hiện cả cảnh báo của bản cài cũ khi Máy đã cài lại Agent.
- [x] Tìm theo một phần tên luật hoặc tên Máy, hoặc đúng cả IP, mã băm, tài khoản. `%` và `_` khớp nghĩa đen.
- [x] Không dò được tên Máy ngoài phạm vi, kể cả trong cảnh báo chạm hai nhóm.
- [x] Đổi quyền giữa lúc lật trang thì trang sau theo quyền mới.
- [x] Trang chi tiết Máy có liên kết "Cảnh báo của Máy này".

## Comments

**23/12/2026.** Đủ các tầng: `AlertFilter` của `ListAlerts` (thêm trường 2–11, không đổi số), tham số lọc của `GET /api/v1/alerts`, bộ lọc trên trang `/alerts` và hai liên kết "Cảnh báo của Máy này", "Cảnh báo cùng luật này". Không cần migration.

Bằng chứng theo từng tiêu chí:

- Lọc và kết hợp: `TestListAlertsFilters`, `TestListAlertsFiltersReceivedTime`, `TestListAlertsFiltersEveryPage`, `TestListAlertsRefusesBadRequests` ở gRPC; `TestConsoleFiltersAlerts`, `TestListAlertsPassesFilters` ở REST; `filter-params.test.ts` và hai bài lọc của `alerts.spec.ts` ở Console.
- Máy đã cài lại Agent: `TestConsoleFiltersAlerts` (API Gateway hỏi Agent Management thật), `TestListAlertsByMachine`.
- Tìm, `%` và `_` khớp nghĩa đen: `TestListAlertsSearch`.
- Không dò được tên Máy ngoài phạm vi: `TestListAlertsFiltersStayInsideGroupScope` ở gRPC, `TestConsoleFiltersAlerts` ở REST.
- Đổi quyền giữa lúc lật trang: `TestConsoleFiltersAlerts`; `TestConsoleAlertsAcrossRolesAndGroups` đã có từ trước cho danh sách không lọc.
- Liên kết ở chi tiết Máy: bài "bảng mặc định có sáu cột…" của `machines.spec.ts`.

**Chờ CI.** Không tiêu chí nào phải chờ lab. Việc đổi trang sau đăng nhập (dưới đây) làm `gateway.spec.ts`, `phase1.spec.ts`, `phase2.spec.ts`, `phase3.spec.ts` phải sửa theo; bốn bài này chỉ chạy trên lab nên mới qua kiểm kiểu, chưa chạy.

**Đề xuất của người viết, chưa chốt:** đăng nhập xong mở trang Cảnh báo thay cho trang Máy. Muốn quay lại: đổi `"/alerts"` thành `"/machines"` ở biến `landing` trong `web/console/src/app.tsx`, rồi bỏ lượt `openMachines` và `toHaveURL("/alerts")` trong `web/console/tests/`.

**Cần người dùng quyết:** 06.19 việc mở 10, lọc theo Máy của người chỉ có nhóm cũ sau khi Máy cài lại Agent sang nhóm khác. Hiện trả danh sách rỗng.

Để lại cho ticket 06: số cảnh báo còn tiếp diễn ở đầu trang. Bộ lọc `still_active=true` đã có, nên số đó chỉ cần liên kết tới `/alerts?still_active=true`.

**Đã chốt** (người dùng, 23/12/2026): giữ trang Cảnh báo là trang mở sau đăng nhập.
