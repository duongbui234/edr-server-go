# 13: Server tự ngừng một phiên bản lỗi

**What to build:** Một bản hỏng làm lỗi 5 trên 20 Máy lúc nửa đêm. Server ngừng đưa bản đó xuống và báo SOC; sáng ra Administrator xem Máy nào lỗi vì sao rồi mới cho chạy tiếp. Xem [spec Phase 6](../spec.md), nhu cầu 26, 27, ngưỡng Q35, và [06.21](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md) mục 5.3, 9.2, 9.3.

**Blocked by:** [12 · Bản lỗi tự quay về bản cũ](12-ban-loi-tu-quay-ve.md)

**Status:** resolved

- [x] Từ 5 Máy lỗi và quá 20% số Máy đã có kết quả trong 24 giờ, tính theo phiên bản trên mọi nhóm: ngừng trong 1 phút. Chỉ đếm lần thử mà server đã cho phép; lỗi cũ Agent nhắc lại thì không đếm.
- [x] Máy chưa nâng thì không nhận bản đó nữa, kể cả Máy đã nhận policy mà chưa tải.
- [x] Có một cảnh báo hệ thống mức Cao, không lặp lại khi thêm Máy lỗi. Chạy tiếp rồi bị ngừng lần nữa trong ngày thì là cảnh báo mới. Tài khoản chỉ có phạm vi một nhóm cũng xem được.
- [x] Trang liệt kê Máy lỗi kèm lý do. Cho chạy tiếp thì đếm lại từ đầu, kể cả khi bấm đúng lúc server đang đếm; Máy đã lỗi không tự thử lại, kể cả Máy lỗi vì im lặng trước hay sau lúc ngừng; có kiểm toán. Cần `packages.write` phạm vi toàn bộ.
- [x] Đang ngừng thì không chọn mới phiên bản đó cho nhóm nào được, nhưng vẫn Thử lại được cho từng Máy.
- [x] Hai bản Agent Management chạy cùng lúc, hoặc service bị giết giữa chừng: chỉ ngừng một lần, chỉ một cảnh báo.
- [x] Khôi phục database của Agent Management xong thì không Máy nào nâng hay hạ, kể cả Máy vừa bấm Thử lại hay vừa được xác nhận hạ, cho tới khi Administrator mở khoá ([06.21 mục 10.1](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md#101-khoá-nâng-cấp-sau-khi-khôi-phục-database), Q37). Lệnh `command restored` khoá, và câu tính đích ở 06.21 mục 4.2 đọc khoá đó; trong lúc khoá vẫn đặt đích, xác nhận hạ và cho chạy tiếp được.
- [x] Trang Gói cập nhật và trang Nhóm báo đang khoá. Trước khi mở, hộp mở khoá cho thấy từng đích, số Máy sẽ nâng, sẽ hạ, chưa nối lại và đã lỗi. Đích, xác nhận hạ hay việc ngừng đã khác với lúc xem thì server từ chối và hộp tải lại. Cần `packages.write` phạm vi toàn bộ; có kiểm toán lúc khoá và lúc mở.
- [x] Khôi phục thêm lần nữa thì trang mở từ trước không mở được khoá mới. Hai người cùng mở thì chỉ một lần có hiệu lực.
- [x] Khôi phục bằng lệnh của Agent Management bản cũ trong lúc đang lùi: bản mới chạy lại thì khoá trước khi mở cổng. Bước này lỗi thì cây nhóm vẫn được sửa, Agent vẫn bị chặn, và vòng quét làm lại.
- [x] `lab-smoke` mở khoá trước bước nâng cấp đầu tiên nếu lab đang khoá sẵn, và sau bước khôi phục Agent Management. Lab từng khôi phục trong lúc làm ticket 09–12 thì bị khoá ngay khi bản của ticket này chạy lên.
- [x] Vòng quét dọn mỗi ngày theo [06.21 mục 9.5](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md): dòng tiến độ quá 365 ngày mà phiên bản không còn là đích, lần ngừng đã chạy tiếp và khoá đã mở quá 365 ngày, và phiên bản policy của mục phiên bản Agent đi cùng phiên bản policy của nó (việc mở 6 của 06.21, tự duyệt, 30/12/2026).

**Đã chốt** (người dùng, 30/12/2026): 06.21 Đ4 (Q38) và mục 7.2 (Q36) theo đề xuất, làm ở ticket 12; tiêu chí ở trên không đổi.

**Kết quả (30/12/2026):** Agent Management tự ngừng một phiên bản khi đủ ngưỡng và gửi một cảnh báo hệ thống mức Cao; Administrator xem Máy lỗi ở trang Gói cập nhật rồi Cho chạy tiếp; khôi phục database thì việc nâng cấp bị khoá tới khi mở; vòng quét dọn mỗi ngày. Phần server ở `internal/agentmanagement/upgrade_halt.go`, `upgrade_lock.go`, `upgrade_failures.go`, `upgrade_purge.go`, `upgrade_sweep.go` và `command_restore.go`; tuyến REST ở `internal/apigateway/agent_upgrades.go`; trang ở `web/console/src/upgrades/`. Bài thử ở `test/integration/agent_upgrade_halt_test.go`, `agent_upgrade_lock_test.go`, `agent_upgrade_retry_test.go`, `internal/contract/alertcontract/system_test.go`, `internal/identityaccess/routes_test.go` và `web/console/tests/agent-upgrades.spec.ts`. Migration `00029` không phải sửa.

`make lab-smoke` chạy hết trên một project tạm ngày 30/12/2026 với 0 kiểm không đạt, khi đắp tạm hai commit sửa ca 19 của `phase6/dot-1` (`d71e01b5`, `a80e154b`); nhánh của ticket này không chứa hai commit đó.

Hai điều ở tiêu chí chỉ được kiểm bằng đọc mã: lúc khởi động, Agent Management làm nốt khoá trước khi mở cổng và trong một giao dịch riêng với việc sửa cây (bài thử gọi thẳng `CompleteRestoreLock` và vòng quét, không khởi động cả service); và "ngừng trong 1 phút" dựa vào nhịp 15 giây của vòng quét (bài thử gọi thẳng `Sweep`).

**Để lại cho [ticket 14](14-ha-phien-ban-co-xac-nhan.md):**

- `command restored` đã xoá dấu xác nhận hạ, cùng giao dịch với việc khoá (06.21 mục 10), nên chỉ còn bài thử với dấu do server ghi. Bài của ticket 13 ghi dấu thẳng vào `agent_group_version_target`.
- Vòng quét vẫn chưa sửa các mốc ở tương lai (mục 10).
- Cột "Sẽ hạ" ở hộp mở khoá đã có và đã đếm theo dấu xác nhận.

**Để lại cho [ticket 35](35-nang-cap-va-khoi-phuc.md):**

- Khôi phục database của Agent Management xong thì lab bị khoá: mở ở trang Gói cập nhật, hoặc như hàm `unlock_upgrades` của `scripts/lab-smoke.sh`. Lab đã khôi phục trong lúc làm ticket 09–12 thì bị khoá ngay khi bản này chạy lên.
- Diễn tập cả lab còn phải làm ca 31, 31h, 31i và 31n của 06.21 mục 18.
