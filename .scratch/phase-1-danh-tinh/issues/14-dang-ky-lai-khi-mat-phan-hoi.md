# 14: Đăng ký Agent an toàn khi mất phản hồi

**What to build:** Người cài KT-05 dùng lượt cuối, mất phản hồi sau commit và lấy lại đúng chứng chỉ đã cấp bằng cùng bản cài. Có thể dùng token lab tạo từ CLI để kiểm độc lập với màn hình quản trị. Xem [spec Phase 1](../spec.md), nhu cầu 11, 16, 25–26, Q9, Q15, Q23, Q29–Q30.

**Blocked by:** [07 · Khởi tạo Administrator và ghi kiểm toán](07-khoi-tao-administrator-va-kiem-toan.md)

**Status:** resolved

- [x] Agent giả lập giữ khoá và install_id trước lần gọi đầu. Gateway kiểm khuôn dạng. Agent Management kiểm chữ ký CSR, từ chối GUID thiếu hoặc trống khi cài mới. CSR hỏng không mất lượt.
- [x] Với lần cài mới không xung đột, cùng giao dịch kiểm và trừ lượt, cấp Agent ID, ký chứng chỉ, sinh và bảo vệ bí mật mã gỡ theo 06.11, lưu kết quả, kiểm toán và cảnh báo chờ gửi. Lỗi kiểm toán huỷ toàn bộ. Không chứa bí mật mã gỡ trong kết quả lưu hay phản hồi.
- [x] Xét gửi lại trước khi xét lượt. CSR mới hợp lệ cùng install_id, khoá công khai và token ban đầu nhận lại đúng kết quả còn hiệu lực kể cả khi token hết lượt, quá hạn hoặc bị thu hồi sau commit. Kiểm cả hai yêu cầu đồng thời, chỉ một lần cấp và một lần phát sinh cảnh báo.
- [x] Cùng install_id hiện hành nhưng khác khoá trả INSTALL_ID_CONFLICT. Sai token ban đầu không lấy được kết quả cũ. Từ chối trả lại khi chứng chỉ hết hạn, bị thu hồi hoặc Agent đã kết thúc vòng đời.
- [x] Hai lần cài khác nhau tranh lượt cuối chỉ một lần thành công. Kiểm TOKEN_EXHAUSTED, TOKEN_INVALID và TOKEN_EXPIRED. Phân biệt với lỗi gửi lại của cùng bản cài.
- [x] Dùng PostgreSQL và Redpanda thật để thử dừng sau commit và sau khi broker nhận. Agent Management gửi bù trên alert theo ADR 0005, giữ ID lần phát sinh khi gửi trùng. Không phụ thuộc tiến trình Identity & Access để gửi.
- [x] Giữ dữ liệu cũ khi nâng cấp, đánh dấu hồ sơ cũ thiếu hoặc trùng GUID để xử lý theo Q43. Không tự gộp Máy hay thu hồi chứng chỉ cũ.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestEnrollKeepsInstallAcrossRuns` (Agent giả lập lưu khoá và install_id trước lần Enroll đầu, lần chạy sau dùng lại), `TestEnrollFormatRejectedAtGateway` (Gateway chặn install_id, token, CSR sai khuôn dạng trước khi gọi Agent Management, không mất lượt), `TestEnrollRequiresMachineGUID`, `TestEnrollRejectsInvalidCSRWithoutUsingToken`, `TestConcurrentEnrollRetriesIssueOnce`, `TestEnrollRollsBackWhenAuditFails`, `TestEnrollRetriesAfterLostResponse`, `TestEnrollRefusesUnsafeReplay`, `TestConcurrentEnrollsShareLastTokenUse`, `TestEnrollRejects{Unknown,Exhausted,Expired}Token`, `TestEnrollOutboxResumesAfterBrokerAck` (PostgreSQL và Redpanda thật, dừng sau commit và sau ACK, gửi lại cùng khoá và nội dung) và `TestEnrollMigrationPreservesLegacyGUIDs` đạt. `make lab-upgrade` nâng cấp hai lượt từ dữ liệu Phase 0.
