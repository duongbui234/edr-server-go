# 04: Bản nháp LLD 06.11 — đăng ký agent

**What to build:** Một bản nháp LLD 06.11 đủ để code Enroll ở Phase 0 và để Techlead duyệt trước khi code, theo 04.3 mục 18. Tài liệu đặc tả cách **agent** mới cài xin chứng chỉ, ai kiểm gì, lưu gì, trả lỗi gì. Spec: [Phase 0](../spec.md), mục "Hợp đồng" (Enroll) và "CA lab".

**Blocked by:** None (can start immediately)

**Status:** resolved

- [ ] Tệp mới trong `docs/06-thiet-ke-chi-tiet/`, theo quy ước đặt tên và cấu trúc của các LLD hiện có (HLD cha, phạm vi, hợp đồng, bảng dữ liệu, lỗi, ca kiểm thử, đối chiếu, Việc còn mở); README của thư mục có thêm dòng cho 06.11.
- [ ] Protobuf: message yêu cầu (token, CSR, `install_id`), kết quả (`agent_id`, chứng chỉ, chứng chỉ CA), RPC unary `AgentEnrollment/Enroll` trên cùng cổng với phiên; mã lỗi `TOKEN_INVALID`, `TOKEN_EXHAUSTED`, `INVALID_CSR`, `CERT_REVOKED`.
- [ ] Hợp đồng nội bộ `edr.internal.agentmanagement.v1` giữa Gateway và Agent Management: chuyển Enroll, lấy danh sách số sê-ri đã thu hồi, mở phiên.
- [ ] DDL PostgreSQL của Agent Management: token (số lượt), **agent**, chứng chỉ (số sê-ri, trạng thái thu hồi); chạy thử được trên PostgreSQL 16 như các LLD khác.
- [ ] Quy tắc: Gateway không kiểm token và không giữ khoá CA (04.3 mục 9.2); `agent_id` do Agent Management chọn và ghi vào URI `urn:edr:agent:<id>`; hạn chứng chỉ theo 04.3 mục 9.7; kiểm chữ ký CSR; trừ lượt token và ký chứng chỉ không làm mất lượt khi CSR hỏng.
- [ ] "Việc còn mở" ghi: idempotent theo `install_id` và cùng CSR (kế hoạch việc mở 11), mã gỡ, giới hạn Enroll theo IP và qua proxy, nhóm máy.
- [ ] Mọi quyết định ghi "Đề xuất của người viết, chưa chốt"; trích dẫn mục 04.3 đúng số.
- [ ] Proto và SQL trong LLD được kiểm như hướng dẫn "Kiểm tra bản nháp" trong README của thư mục; liên kết tương đối không gãy; bảng giữ đúng số cột.

## Comments

**27/12/2026 (dọn trạng thái).** Đóng ticket theo phase: mã của Phase 0 vào `main` ngày 18/12/2026, các phase sau xây tiếp trên đó, và cách chạy lại bài kiểm nằm ở [hướng dẫn Phase 0, mục 5](../../../docs/phase/00-lab-va-hop-dong-gia-lap.md#5-chạy-thử-và-đối-chiếu). Các ô tiêu chí ở trên để nguyên vì chưa đối chiếu lại từng ô.
