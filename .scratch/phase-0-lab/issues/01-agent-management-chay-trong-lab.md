# 01: Agent Management chạy trong lab

**What to build:** Người triển khai backend dựng lab bằng một lệnh và thấy service Agent Management chạy trong Compose, kết nối được database PostgreSQL riêng của nó, trả `/readyz` OK, xuất metric và log JSON, tắt êm khi bị dừng. Mọi PR từ đây chạy qua CI. Đây là lát cắt đầu xuyên qua mọi tầng: code → nền tảng chung → image → Compose → smoke test → CI. Spec: [Phase 0](../spec.md), mục "Nền tảng chung", "Dữ liệu", "CI và quy trình".

**Blocked by:** None (can start immediately)

**Status:** resolved

- [ ] Một Go module ở gốc repo; `lab/mtls` vẫn là module riêng và vẫn chạy được.
- [ ] Nền tảng chung dùng cho mọi service: cấu hình từ biến môi trường (thiếu biến bắt buộc thì không khởi động), log JSON bằng `slog` có tên service, cổng quản trị riêng có `/healthz`, `/readyz`, `/metrics`, trace OpenTelemetry bật khi có endpoint OTLP, tắt êm khi nhận SIGTERM/SIGINT trong hạn cấu hình được. Gói trace không đặt tên `telemetry`.
- [ ] Binary `edr-agent-management` chỉ chạy nền tảng chung; `/readyz` kiểm ping được database của nó và chạy migration `goose` (migration đầu có thể rỗng nghiệp vụ).
- [ ] Image build nhiều tầng, tầng chạy distroless static, user nonroot.
- [ ] Compose: PostgreSQL ghim phiên bản, healthcheck, volume; script khởi tạo tạo database và role riêng cho Agent Management và Agent Gateway; mật khẩu trong tệp cục bộ không commit, có tệp mẫu; không công bố cổng PostgreSQL ra ngoài máy.
- [ ] Smoke test: `/readyz` của Agent Management OK; dữ liệu PostgreSQL còn sau restart lab; role của Agent Gateway không đọc được database của Agent Management và ngược lại.
- [ ] Linter có luật depguard: code của một container chỉ import chính nó, nền tảng chung và code sinh. Có một ca vi phạm thử để thấy linter báo đỏ (rồi bỏ đi).
- [ ] GitHub Actions: `golangci-lint`, `go test -race`, `gitleaks`, build image, smoke test trên Compose, job chạy `lab/mtls`. `make check` chạy cùng các bước trên máy.
- [ ] Unit test cho đọc cấu hình, tổng hợp `/readyz`, trình tự tắt êm.
- [ ] ADR 0001 (một Go module, ranh giới container do linter ép) và ADR 0002 (database và role riêng cho từng service trên một instance PostgreSQL) trong `docs/adr/`.
- [ ] AGENTS.md mô tả repo đã có code, cách build, test, chạy lab; README ở gốc repo có hướng dẫn nhanh và quy ước (đặt tên binary, trunk-based, commit không có `Co-Authored-By`).
- [ ] Kế hoạch có dòng `**Thay đổi dd/mm/yyyy**` cho: Web Console hoãn sang đầu Phase 1 (Q3); ranh giới Phase 0 với việc 1.3 và 2.1 (Q10).
- [ ] Comment tiếng Việt theo luật trong AGENTS.md.

## Comments

**27/12/2026 (dọn trạng thái).** Đóng ticket theo phase: mã của Phase 0 vào `main` ngày 18/12/2026, các phase sau xây tiếp trên đó, và cách chạy lại bài kiểm nằm ở [hướng dẫn Phase 0, mục 5](../../../docs/phase/00-lab-va-hop-dong-gia-lap.md#5-chạy-thử-và-đối-chiếu). Các ô tiêu chí ở trên để nguyên vì chưa đối chiếu lại từng ô.
