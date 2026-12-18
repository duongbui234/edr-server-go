# 07: Tải gói có Range trên cùng cổng

**What to build:** **Agent** đã đăng ký tải gói bằng `GET /pkg/…` trên cùng cổng và cùng chứng chỉ với phiên, và tải tiếp được từ chỗ đứt nhờ `Range`. Kết nối không chứng chỉ không tải được. Đây là điều kiện 5 của việc 0.2; gói ở Phase 0 là tệp lab, chưa có ký và phiên bản thật. Spec: [Phase 0](../spec.md), mục "Cổng agent".

**Blocked by:** 05 (Agent giả lập đăng ký được)

**Status:** ready-for-agent

- [ ] Gateway phục vụ `GET /pkg/agent/{version}/{file}` bằng `http.ServeContent` trên cùng listener; nguồn gói lab cấu hình được (thư mục mount vào Gateway).
- [ ] Không chứng chỉ → `401`; có chứng chỉ → `200` cả tệp hoặc `206` khi có `Range`.
- [ ] Đường dẫn không thoát ra khỏi thư mục gói (chặn `..`), tệp không có → `404`.
- [ ] Agent giả lập có lệnh tải gói, tải tiếp từ phần đã có khi bị đứt.
- [ ] Test qua seam chính: không chứng chỉ bị từ chối; `Range: bytes=100-199` trả đúng 100 byte với `206`; tải đứt giữa chừng rồi tải tiếp cho tệp giống hệt bản gốc.
- [ ] Comment tiếng Việt theo luật trong AGENTS.md.
