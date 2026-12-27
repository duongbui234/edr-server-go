# 05: Agent giả lập đăng ký được

**What to build:** Một **agent** giả lập mới chạy lần đầu sinh khoá riêng, gọi Enroll qua cổng Agent Gateway bằng TLS chỉ xác thực server, nhận `agent_id` và chứng chỉ do CA lab ký, và lưu lại để dùng các lần sau. Gateway không kiểm token mà chuyển yêu cầu sang Agent Management. Đây là lát cắt đầu xuyên qua cả hai service, hợp đồng, PostgreSQL, Compose và agent giả lập. Spec: [Phase 0](../spec.md), mục "Cổng agent", "CA lab", "Agent giả lập".

**Blocked by:** 01 (Agent Management chạy trong lab), 03 (Hợp đồng uplink được CI bảo vệ), 04 (Bản nháp LLD 06.11)

**Status:** resolved

- [ ] Agent Management có lệnh con khởi tạo CA, ghi khoá vào volume chỉ Agent Management mount; chứng chỉ CA công khai được phát cho Gateway và agent giả lập. Thư mục khoá nằm trong `.gitignore`.
- [ ] Agent Management xử lý Enroll theo 06.11: kiểm token và số lượt, kiểm chữ ký CSR, chọn `agent_id`, ký chứng chỉ, lưu **agent** và chứng chỉ vào database của nó (migration `goose`). Có cách tạo token lab (lệnh con hoặc seed).
- [ ] Binary `edr-agent-gateway`: một listener TLS 1.3 `VerifyClientCertIfGiven`, chứng chỉ server do CA lab cấp; kết nối không chứng chỉ chỉ gọi được Enroll; Enroll chuyển sang Agent Management qua gRPC nội bộ theo `edr.internal.agentmanagement.v1`. Gateway không giữ khoá CA.
- [ ] `/readyz` của Gateway kiểm gọi được Agent Management.
- [ ] Binary `edr-agent-sim`: sinh khoá, Enroll, lưu khoá, chứng chỉ, `agent_id` vào SQLite (`modernc.org/sqlite`); chạy lần hai thì dùng lại, không Enroll nữa. Agent giả lập chỉ import hợp đồng và nền tảng chung, không import code server.
- [ ] Compose thêm Gateway, Agent Management, bước khởi tạo CA; chỉ cổng agent của Gateway được công bố.
- [ ] Test integration qua seam chính (hai service thật, PostgreSQL thật bằng testcontainers-go, client của agent giả lập): Enroll thành công; token không tồn tại → `TOKEN_INVALID`; token hết lượt → `TOKEN_EXHAUSTED`; CSR hỏng hoặc chữ ký sai → `INVALID_CSR`; kết nối không chứng chỉ gọi `Connect` bị từ chối.
- [ ] Smoke test: agent giả lập Enroll được trên Compose.
- [ ] Comment tiếng Việt theo luật trong AGENTS.md.

## Comments

**27/12/2026 (dọn trạng thái).** Đóng ticket theo phase: mã của Phase 0 vào `main` ngày 18/12/2026, các phase sau xây tiếp trên đó, và cách chạy lại bài kiểm nằm ở [hướng dẫn Phase 0, mục 5](../../../docs/phase/00-lab-va-hop-dong-gia-lap.md#5-chạy-thử-và-đối-chiếu). Các ô tiêu chí ở trên để nguyên vì chưa đối chiếu lại từng ô.
