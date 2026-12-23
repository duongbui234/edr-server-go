# 06: Đổi trạng thái cảnh báo và nghiệm thu Đợt 1

**What to build:** SOC Analyst nhận xử lý, đóng, đánh dấu báo nhầm hoặc mở lại tối đa 100 cảnh báo một lần, và xem được ai đã đổi. Ticket này nghiệm thu cả Đợt 1. Xem [spec Phase 3](../spec.md), nhu cầu 14–22, và [06.19](../../../docs/06-thiet-ke-chi-tiet/19-alert-management.md) mục 5, 10, 13.

**Blocked by:** [03 · `certutil -urlcache` trên KT-05 thành một cảnh báo](03-certutil-thanh-canh-bao.md), [04 · Trang Cảnh báo: danh sách và chi tiết](04-trang-canh-bao-danh-sach-va-chi-tiet.md)

**Status:** resolved

- [x] Đủ 16 cặp trạng thái trước và sau: chỉ các bước chuyển hợp lệ được nhận.
- [x] "Cảnh báo sai" thiếu lý do hoặc lý do chỉ có khoảng trắng bị từ chối ở API và ở database. "Đã xử lý" thì lý do để trống được.
- [x] Hai người cùng đổi: người sau nhận thông báo xung đột. Một trong 100 cảnh báo vừa bị đổi thì không cảnh báo nào trong lô bị đổi.
- [x] Lịch sử, trạng thái và kiểm toán ghi cùng nhau; kiểm toán lỗi thì không đổi gì. Read-only bị từ chối và có dòng kiểm toán.
- [x] Lần khớp mới không mở lại cảnh báo đã đóng. Đầu trang luôn hiện số cảnh báo đã xử lý còn tiếp diễn, kể cả khi bằng 0.
- [x] **Nghiệm thu Đợt 1 trong lab:** KT-05 chạy `certutil` ba lần, trang Cảnh báo có một cảnh báo số lần 3, phát lại vẫn 3, SOC Analyst đổi được trạng thái.

## Comments

**23/12/2026.** Đủ các tầng: `SetAlertStatus` và `CountAlerts` trên gRPC mTLS, `POST /api/v1/alerts/status` và `GET /api/v1/alerts/summary`, migration `00002`, phần ghi của trang `/alerts` và trang chi tiết. Quyền được kiểm ở Identity & Access (hành động `alerts.write`, CSRF) và lại ở Alert Management (vai trò, phạm vi nhóm).

Tiêu chí cuối **chờ CI chạy lab**, chưa chạy lab nào trên máy này:

- KT-05 chạy `certutil` ba lần thành một cảnh báo số lần 3, phát lại vẫn 3: `make lab-smoke`, mục "Luật certutil", ca 1–3 (đã có từ ticket 03).
- Trang Cảnh báo hiện cảnh báo đó và SOC Analyst đổi được trạng thái: `make lab-console`, `phase3.spec.ts`. Cùng bài kiểm thêm ca 4 của 06.19: phiên đổi sau thấy thông báo, Read-only bị 403 và có dòng kiểm toán. `lab-console.sh` nay chạy thêm Detection engine. Bài này mới được kiểm kiểu (`tsc`) và `bash -n`, chưa chạy với lab thật.

Bằng chứng của các tiêu chí đã đánh dấu (PostgreSQL thật, `-race`):

- 16 cặp trạng thái: `TestSetAlertStatusAllowsOnlyListedTransitions`.
- Lý do: `TestSetAlertStatusRequiresReasonForFalsePositive` (API), `TestStatusHistoryRefusesBlankReasonInDatabase` (database), `TestConsoleChangesAlertStatus` (REST), `contracts.test.ts` và `alert-status.spec.ts` (trang).
- Xung đột và được cả hoặc không: `TestSetAlertStatusRefusesStaleViews` (gồm lô 100), `TestConsoleChangesAlertStatus` (409), `alert-status.spec.ts`.
- Kiểm toán và quyền: `TestSetAlertStatusRecordsWhoChanged`, `TestSetAlertStatusNeedsAuditEvidence`, `TestSetAlertStatusRefusesReadOnly`, `TestSetAlertStatusStaysInsideGroupScope`, `TestSetAlertStatusRefusesBadRequests`.
- Không tự mở lại, số còn tiếp diễn: `TestStillActiveAlerts`, `alert-status.spec.ts` (đầu trang, cả số 0 và lúc chưa đếm được).

Thêm theo yêu cầu, **đề xuất của người viết, chưa chốt** (06.19 việc mở 11): cảnh báo tài khoản hiện tên đăng nhập thay cho UUID. Identity & Access gửi `username` kèm bản tin khoá tạm, đọc từ bảng tài khoản lúc gửi; không có migration, không có lời gọi mới giữa các service. Kiểm bằng `TestDecodePhase1KeepsUsername`, `TestAccountLockOutbox`, `TestAccountAlertShowsLoginName`, `TestConsoleShowsAccountName`. Cảnh báo ghi từ trước còn hiện UUID tới khi nhận thêm bản tin.

Đã thử bằng cách phá mã: đổi thứ tự phép kiểm `status_seq` và bỏ phạm vi nhóm ở câu khoá dòng thì `TestSetAlertStatusRefusesStaleViews` và `TestSetAlertStatusStaysInsideGroupScope` hỏng.

Ngoài ticket: vài bài của `alerts.spec.ts` hỏng khi chạy Playwright với Vite dev server (StrictMode gọi API hai lần), kể cả trên `phase3/dot-1` không có thay đổi của ticket này. `make console-check` và CI chạy trên bản build, nên không bị.

**23/12/2026, sau khi review.** Khi các ô ở trên được đánh dấu, đổi trạng thái và đếm cảnh báo **không chạy được trên dịch vụ thật**: danh sách RPC được phép gọi của Alert Management chỉ có `ListAlerts` và `GetAlert`, nên `SetAlertStatus` và `CountAlerts` luôn bị `PermissionDenied`, còn `POST /api/v1/alerts/status` và `GET /api/v1/alerts/summary` trả 503. Test không thấy vì dựng server gRPC trơ, không có policy. Các bằng chứng liệt kê ở trên vì thế chỉ chứng minh tầng kho, handler và trang riêng rẽ, chưa chứng minh đường đi qua dịch vụ.

Đã sửa: policy có đủ bốn RPC; `Run` và test dùng chung một hàm dựng server gRPC, nên test đi qua policy; `TestRPCPolicyAllowsAPIGatewayOnEveryMethod` hỏng khi một RPC mới thiếu trong policy; `TestServiceServesOnlyAPIGateway` gọi thêm hai RPC này. Cũng bổ sung bài thử tranh chấp của 06.19 mục 13 (`TestIntakeStatusChangesAndPurgeUnderContention`) và cờ `still_active`, để cảnh báo đã chạm trần đếm mà vẫn còn bản tin không trông như đã yên.

Tiêu chí nghiệm thu trong lab được để trống tới khi `make lab-console` của CI đạt, vì đó là chỗ đầu tiên đường đi này chạy với các dịch vụ thật. CI của `d2877d8` đạt cả `lab-console` (13 bài, gồm `certutil` ba lần thành số lần 3 và SOC Analyst đổi trạng thái) và `lab-smoke` (mục "Luật certutil", ca 1–3), nên ô đã được đánh dấu.

Ra thêm một thiếu sót mà review không nêu: ca lab 3 của 06.19 mục 13 (tắt đột ngột Alert Management, chạy lại thì số lần không tăng) chưa có trong lab nào và không ticket nào nhận. Đã thêm vào `make lab-events`, mục 10.
