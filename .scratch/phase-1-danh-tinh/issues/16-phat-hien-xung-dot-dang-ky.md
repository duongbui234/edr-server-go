# 16: Phát hiện xung đột đăng ký

**What to build:** Khi KT-05 cài lại, Administrator thấy một yêu cầu trong Máy → Chờ xác nhận. Agent hỏi lại đúng hồ sơ và báo người cài khi bị từ chối hoặc quá hạn. Xem [spec Phase 1](../spec.md), nhu cầu 12–13, Q14, Q19–Q23, Q28, Q39 và ca 7.

**Blocked by:** [15 · Danh sách và chi tiết Máy](15-danh-sach-va-chi-tiet-may.md)

**Status:** resolved

- [x] Sau khi loại yêu cầu gửi lại, mọi bản cài mới hợp lệ trùng GUID với Agent hiện hành đều chờ duyệt, kể cả offline cùng nhóm, khác nhóm và mất liên lạc lâu. Trùng hostname đơn thuần không tạo xung đột.
- [x] Lưu đúng Agent ID cần thay, hạn mặc định 24 giờ. Hiện hai bản cài, hai nhóm và lý do cho Administrator. Người thiếu quyền bị chặn ở API. Giữ nhóm và chứng chỉ cũ, chưa cấp danh tính mới, không giữ hoặc trừ lượt.
- [x] Agent gọi lại Enroll với đúng install_id, khoá công khai và token. Hai lần gửi đồng thời vẫn chỉ có một hồ sơ và một hạn ban đầu. Thử CSR mới hợp lệ cùng khoá.
- [x] Server trả RetryInfo. Agent đợi tối thiểu 10 giây trong phút đầu, 30 giây từ phút 1 đến trước phút 5, rồi 60 giây, cộng khoảng ngẫu nhiên nhỏ. Kiểm các mốc bằng đồng hồ điều khiển được.
- [x] Administrator từ chối có kiểm toán. Bị từ chối thì dừng và báo người cài. Hết hạn thì dừng và yêu cầu đăng ký mới. Hỏi lại không kéo dài hạn, không tự tạo hồ sơ thay thế và không làm mất lượt.
- [x] Kiểm qua console, API và Agent giả lập. Giữ mã kết quả theo 06.11 đã duyệt, đồng bộ hợp đồng lab và kiểm tương thích bằng Buf.
- [x] Từ ngăn chi tiết KT-05, Administrator mở đúng yêu cầu trong Chờ xác nhận, đối chiếu hai bản cài rồi quay về bảng đã lọc. Người thiếu quyền không thấy thao tác hay dữ liệu yêu cầu.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestEnrollmentConflictWaits`, `TestEnrollmentConflictDecision` (cùng nhóm, khác nhóm, đang online; trùng hostname khác GUID không xung đột; lưu Agent cần thay, hạn 24 giờ, không trừ lượt; hai lần gửi đồng thời chỉ một hồ sơ) và `TestEnrollmentConflictWhenOfflineOrLost` (offline sau phiên, mất liên lạc lâu theo đồng hồ và theo vòng đời `lost`) đạt. Nhịp hỏi: `TestEnrollmentPollAcrossGateways` kiểm RetryInfo 10/30/60 giây phía server và hạn không bị kéo dài; `TestEnrollPendingCadenceAndJitter` kiểm Agent giả lập chờ đủ ba bậc cộng nhiễu khác 0 trong [0, 1 giây). Từ chối: `checkEnrollmentRejectHTTPS` (SOC Analyst/Read-only 403, thiếu CSRF 403, một bản ghi audit, Enroll sau đó nhận APPROVAL_REJECTED) và `TestEnrollStopsOnFinalApprovalOutcome`, `TestCLIStopsOnFinalApprovalOutcome` (Agent dừng và báo người cài khi bị từ chối hoặc hết hạn). Console: `machines.spec.ts` kiểm từ chối từ ngăn KT-05 và vai trò thiếu quyền không thấy thao tác; `phase1.spec.ts` bước 07. Hợp đồng qua `make proto`.
