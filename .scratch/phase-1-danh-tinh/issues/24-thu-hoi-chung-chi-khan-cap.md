# 24: Thu hồi chứng chỉ khẩn cấp

**What to build:** Administrator thu hồi chứng chỉ của một Agent khi nghi lộ khoá, kể cả khi nơi ghi kiểm toán gặp lỗi, với điều kiện giữ được bằng chứng bền theo ngoại lệ đã duyệt trong 06.23. Xem [spec Phase 1](../spec.md), nhu cầu 24–25, Q34, Q44.

**Blocked by:** [15 · Danh sách và chi tiết Máy](15-danh-sach-va-chi-tiet-may.md)

**Status:** resolved

- [x] Kiểm qua đường quản trị đã duyệt. Chỉ Administrator có phiên hợp lệ, quyền trên đối tượng, CSRF và lý do mới được thu hồi. Thử thiếu lý do, sai quyền, giả danh tính và không gọi được Check.
- [x] Khi kiểm toán hoạt động, ghi cùng giao dịch thu hồi. Khi kiểm toán lỗi, lưu bằng chứng dự phòng gồm người thực hiện, thời điểm, chứng chỉ, lý do và kết quả trong chính giao dịch đó.
- [x] Nếu cả bằng chứng dự phòng cũng không lưu được, huỷ giao dịch và trả lỗi. Kiểm chứng chỉ vẫn dùng được. Báo sự cố qua log và metric, không lộ thông tin xác thực.
- [x] Khi phục hồi, bổ sung kiểm toán theo bằng chứng. Chạy phục hồi hai lần vẫn chỉ thêm một bản ghi cho cùng lần thu hồi. Không dùng ngoại lệ cho duyệt thay thế Agent.
- [x] Dùng Agent giả lập để kiểm sau thu hồi. Phiên đang chạy đóng khi Gateway nhận tin, mở lại bị chặn với CERT_REVOKED và tải gói bị từ chối. Giữ lịch sử bản cài.
- [x] Từ mục Danh tính trong ngăn chi tiết, mở hộp xác nhận ghi rõ tên Máy, Agent ID, số sê-ri và ô lý do. Huỷ thì không gửi yêu cầu. Kiểm chỉ chứng chỉ đã xác nhận bị thu hồi.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `checkEmergencyRevokeHTTPS` (thiếu phiên 401, thiếu CSRF 403, vai trò thiếu quyền 403, thiếu lý do 400, Identity & Access không gọi được 503), `TestEmergencyRevocation` (sai mTLS, sai nhóm, sai Máy, sai sê-ri bị chặn; phiên đang chạy đóng, mở lại nhận CERT_REVOKED, tải gói 403, giữ lịch sử), `TestEmergencyRevocationAuditEvidence` (bằng chứng dự phòng đủ trường khi audit lỗi, phục hồi chạy hai lần chỉ thêm một bản ghi) và `TestEmergencyRevocationEvidenceFailureReported` (cả hai đường ghi lỗi: huỷ giao dịch, chứng chỉ vẫn dùng được, metric `edr_emergency_revocation_evidence_total{result="failed"}` tăng một, log không chứa mật khẩu, token hay khoá) đạt. Duyệt thay thế không dùng ngoại lệ (`checkEnrollmentApprovalHTTPS`). Console: `machines.spec.ts` kiểm hộp xác nhận ghi tên Máy, Agent ID, sê-ri, huỷ không gửi và chỉ thu hồi chứng chỉ đã xác nhận.
