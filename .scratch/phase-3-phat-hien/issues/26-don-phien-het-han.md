# 26: Đóng phiên hết hạn chạy nền

**What to build:** Phiên bỏ không quá hạn được đóng và có bản ghi `session.expire`, không cần ai dùng lại nó. Xem [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 8.8 và việc mở 8.

**Blocked by:** Không

**Status:** resolved

- [x] Lượt dọn mỗi phút, tối đa 100 phiên một lô, lý do chọn như `Check`.
- [x] Một `Check` chạy cùng lúc với lượt dọn chỉ tạo đúng một `session.expire` cho phiên.
- [x] Ghi kiểm toán lỗi thì lô rollback và lượt sau làm lại; phiên vẫn bị từ chối.
- [x] Đồng hồ được tiêm vào test; tiến trình dừng êm trong ngân sách tắt.

## Comments

**24/12/2026** Chờ người dùng duyệt 06.23 mục 8. Duyệt xong đổi `Status` sang `ready-for-agent`.

**24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt 06.23 mục 8, bắt đầu viết mã.

**24/12/2026** Đã làm xong. `internal/identityaccess/session_sweep.go`, migration `00009` (index dựng `CONCURRENTLY`), chạy trong `Run` và dừng cùng `ctx`. Bằng chứng (`test/integration/identityaccess/session_sweep_test.go`, `go test -race`):

- `TestSessionSweepClosesExpiredSessions`: 152 phiên quá hạn đóng qua hai giao dịch (100 và 52), đúng lý do, mỗi phiên một bản ghi; phiên còn hạn và phiên đã đăng xuất giữ nguyên.
- `TestSessionSweepAndCheckRecordOnce`: phiên đang bị giữ được bỏ qua, không chờ; 4 lượt dọn và 12 `Check` cùng lúc cho 3 phiên ra đúng 3 bản ghi.
- `TestSessionSweepRollsBackWhenAuditFails`: ghi kiểm toán lỗi thì không phiên nào đóng; lượt sau đóng đủ.
- `TestRunSessionSweep`: dọn lúc khởi động và mỗi nhịp; huỷ `ctx` khi lô đang chờ khoá thì vòng dừng và lô rollback.
