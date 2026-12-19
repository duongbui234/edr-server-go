# 17: Duyệt thay thế Agent

**What to build:** Administrator duyệt bản cài mới của KT-05. Bản cài mới lấy kết quả bằng Enroll và kết nối được. Bản cài cũ chuyển vào lịch sử của cùng Máy. Xem [spec Phase 1](../spec.md), nhu cầu 12–15, Q5, Q21–Q22, Q28, Q30, Q44 và ca 8.

**Blocked by:** [16 · Phát hiện xung đột đăng ký](16-phat-hien-xung-dot-dang-ky.md)

**Status:** resolved

- [x] Khi duyệt, kiểm quyền và phạm vi nhóm, trạng thái và hạn yêu cầu, Agent hiện hành đúng ID đã xem, nhóm, hạn, thu hồi và số lượt token ngay trong giao dịch.
- [x] Một lần duyệt hợp lệ trừ một lượt, cấp danh tính và chứng chỉ mới theo ticket 14, thay Agent cũ, thu hồi chứng chỉ cũ, vô hiệu hoá yêu cầu cùng nhắm Agent cũ, ghi kiểm toán và cảnh báo thay thế chờ gửi.
- [x] Duyệt đồng thời B và C thay A. Chỉ một yêu cầu thắng. Yêu cầu còn lại lỗi thời, không thể thay người thắng. Agent nhận kết quả lỗi thời thì dừng và yêu cầu đăng ký mới.
- [x] Thử hết hạn, token bị thu hồi và Máy khác dùng mất lượt cuối. Giữ Agent cũ, yêu cầu token mới khi token không dùng được. Lỗi kiểm toán huỷ cả giao dịch, không áp dụng ngoại lệ khẩn cấp.
- [x] Mất phản hồi sau khi duyệt rồi hỏi lại vẫn nhận cùng chứng chỉ mới. Chứng chỉ cũ bị từ chối, phiên cũ đóng khi nhận thu hồi. Mỗi lần phát sinh cảnh báo có ID ổn định khi gửi bù.
- [x] Cài KT-05 ba lần qua hai lần duyệt. Kiểm một dòng Máy, ba Agent ID với chứng chỉ và lịch sử riêng, chỉ bản cài mới nhất hiện hành.
- [x] Khi trở về bảng sau duyệt, nếu KT-05 còn khớp bộ lọc thì giữ lựa chọn theo Máy. Ngăn bên phải hiện Agent mới và đưa Agent cũ vào lịch sử. Không chuyển thao tác đang dở của bản cài cũ sang Agent mới.

## Comments

**19/12/2026 (triển khai trên `main`, chưa commit).** `TestEnrollmentApprovalRace` (một lần duyệt trừ một lượt, thu hồi chứng chỉ cũ, yêu cầu cùng nhắm Agent cũ thành lỗi thời, duyệt đồng thời chỉ một bên thắng, ba bản cài qua hai lần duyệt còn đúng một dòng trong `ListMachines`, ba Agent ID cùng một Máy), `TestEnrollmentApprovalRechecksValidity` (hết hạn, token bị thu hồi, hết lượt giữ Agent cũ) và `checkEnrollmentApprovalHTTPS` (lỗi audit trả 503, không áp dụng ngoại lệ khẩn cấp, hỏi lại sau duyệt nhận cùng chứng chỉ, chứng chỉ cũ bị chặn) đạt. Agent giả lập dừng khi nhận APPROVAL_STALE (`TestEnrollStopsOnFinalApprovalOutcome`). Console: `machines.spec.ts` kiểm giữ bộ lọc và lựa chọn sau duyệt, hộp thu hồi đang mở dở của Agent cũ không chuyển sang Agent mới; `phase1.spec.ts` bước 08 trên lab thật. Giới hạn: ID lần phát sinh ổn định khi gửi bù được kiểm trên cơ chế outbox dùng chung với `agent.enrolled`, chưa có ca riêng cho `agent.replaced`.
