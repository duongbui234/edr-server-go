# 12: Bản lỗi tự quay về bản cũ

**What to build:** Bản 1.1 không khởi động được thì Agent tự trở về 1.0, báo lý do và không tự thử lại. Administrator bấm Thử lại khi đã sửa xong. Xem [spec Phase 6](../spec.md), nhu cầu 24, 25, mục Nâng cấp Agent, và [06.21](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md) mục 8.4, 9.1, 9.4.

**Blocked by:** [10 · KT-05 tự lên phiên bản mới](10-kt-05-len-phien-ban-moi.md)

**Status:** resolved

- [x] Agent quay về bản cũ, gửi tiếp sự kiện, trang Máy hiện Lỗi kèm lý do.
- [x] Bản mới bị treo, làm sập hệ điều hành, khai sai phiên bản, hỏng trong 10 phút đầu sau khi nối được, mất phiên rồi không nối lại được, không nói chuyện được với server, hay không còn nhận được phiên bản đích cũng quay về. Tắt máy bình thường, hay server là bản cũ, thì không tính.
- [x] `agent-sim` có `active`, sổ chạy thử và mã lần chạy thử như 06.21 mục 8.1. Mất điện sau bất kỳ lần ghi nào thì kết cục vẫn vậy, mỗi lần chạy thử tính đúng một lần, và kết luận cũ còn trên đĩa không làm hỏng lần sau.
- [x] Mất mạng hay server dừng đúng lúc chạy thử thì Máy thử lại thêm một lần rồi mới báo Lỗi (Q36, 06.21 Đ10).
- [x] Máy bị ghi Lỗi vì im lặng mà nối lại thì được hỏi và cài tiếp, không phải bấm, trừ khi phiên bản đã được Cho chạy tiếp từ lúc đó (Q36, 06.21 mục 7.2).
- [x] Lúc chạy thử, bản mới không đổi khuôn các tệp dùng chung, nên bản cũ nào quay về cũng đọc được danh tính và hàng đợi.
- [x] Agent nhớ phiên bản đã lỗi qua lần khởi động lại, không tự thử lại bản đó.
- [x] Máy bắt đầu cài rồi im lặng 30 phút thì tính là Lỗi. Không chắc Máy khác có nối mới vào được không thì đợi tới 2 giờ (Q38, 06.21 Đ4).
- [x] Máy nối lại thì sửa theo kết quả thật. Server hay database dừng, hoặc chứng chỉ Gateway hết hạn 40 phút, thì không Máy nào bị tính oan. Bản làm im mọi Máy lúc nửa đêm vẫn bị tính.
- [x] Thử lại cho một Máy không làm các Máy khác tải lại. Quyền mới `agents.retry_upgrade`: Administrator có Máy trong phạm vi. Có kiểm toán.
- [x] Lệnh `command restored` đưa các lần nâng cấp đang dở hay đã xong về Đang chờ, và bỏ mọi kết quả cũ khỏi bộ đếm (`counted = false`). Phần khoá sau khôi phục của lệnh này ở ticket 13.

**Kết quả (30/12/2026):** Bản mới chạy thử 10 phút; không tốt thì Agent giả lập tự về bản cũ, gửi tiếp sự kiện và nói lý do. Agent Management tính Máy im lặng là lỗi khi chắc rằng server không hỏng, và Administrator bấm Thử lại được ở trang Máy. Phần Agent ở `internal/agentsim/upgrade_boot.go` và `upgrade_trial.go`; phần server ở `internal/agentmanagement/upgrade_sweep.go`, `agent_upgrade_retry.go` và `command_restore.go`; tuyến REST ở `internal/apigateway/agent_versions.go`; nút ở `web/console/src/machines/upgrade.tsx`. Bài thử ở `internal/agentsim/upgrade_trial_test.go`, `test/integration/agent_upgrade_silence_test.go` và `agent_upgrade_retry_test.go`. Những chỗ thiết kế chưa nói đã ghi ở [06.21](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md) mục 8.4, 8.5, 9.1 và 9.4. Migration `00029` không phải sửa.

**Để lại cho [ticket 13](13-tu-ngung-phien-ban-loi.md):**

- Vòng quét `UpgradeSweeper.Sweep` mới có một việc, và mọi lỗi trong vòng đều làm đếm lại 30 phút. Thêm việc ngừng và gửi cảnh báo thì tách lỗi của từng việc, vì 06.21 mục 9 đòi việc này lỗi không chặn việc sau.
- `forgetRestoredUpgrades` chưa khoá và chưa ghi kiểm toán; bản ghi `agent_upgrade.lock` cần số dòng mà hàm này đưa về "Đang chờ".
- Câu xét Thử lại (`upgradeRetryJoin`) so lý do chặn với `halted`. Khi thêm `restore_locked` thì xem lại câu này.
- `ListVersionFailures` chưa có. Nút Thử lại của trang Máy là component `RetryUpgrade`, dùng lại được cho danh sách Máy lỗi.
- Việc dọn mỗi ngày ở 06.21 mục 9.5 chưa ticket nào nhận (06.21 việc mở 6).

**Để lại cho [ticket 14](14-ha-phien-ban-co-xac-nhan.md):** `forgetRestoredUpgrades` chưa xoá dấu xác nhận hạ, và vòng quét chưa sửa các mốc ở tương lai.

**Chưa chạy trên lab:** ca 19 trong bước "Nâng cấp Agent từ trang Nhóm" của `scripts/lab-smoke.sh` đã viết và qua kiểm cú pháp, nhưng chưa chạy lần nào; bảng quyền của `web/console/tests/phase4.spec.ts` cũng chỉ chạy ở `lab-console`. Job lab của CI trên PR chạy lần đầu.
