# Phân phối binary Vector đã vá qua GHCR private, ghim theo digest

Status: accepted (người dùng, 21/12/2026).

Ticket 21 của Phase 2 vá bước xác nhận Kafka source của Vector 0.54 để báo toạ độ bản ghi bị từ chối ([LLD 9.1 mục 4](../06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md), Vector #24543). Upstream không phát hành binary này, nên image `edr-vector` từng biên dịch Vector (Rust, rdkafka) ở mỗi lần build. Trên runner GitHub, một lần biên dịch vượt 15 phút: lượt CI 50664850875 (20/12/2026) đỏ ở `test` (`docker build` bị dừng sau 900 giây), `console` (hết đĩa) và `lab-smoke` (hết hạn 20 phút khi đang biên dịch rdkafka).

Công thức gồm [`deploy/docker/vector-bin.Dockerfile`](../../deploy/docker/vector-bin.Dockerfile) (commit Vector, SHA-256 archive, image Rust ghim) và bản vá. Workflow [`vector-image`](../../.github/workflows/vector-image.yml) build công thức **một lần** ra image chỉ chứa `/usr/bin/vector`, đẩy lên `ghcr.io/duongbui234/edr-vector-bin` (private). Tag là `<phiên bản Vector>-<12 ký tự đầu mã băm công thức>`, nhãn `io.github.duongbui234.edr.vector-bin.recipe-sha256` mang mã băm đầy đủ. `service.Dockerfile` chép binary từ ảnh này theo digest ghim ở `ARG EDR_VECTOR_BIN_IMAGE`. `make vector-bin-check` (job `vector-pin` của CI) báo đỏ khi tag hoặc nhãn của ảnh ghim không khớp công thức ở repo. [`scripts/vector-bin.sh`](../../scripts/vector-bin.sh) là nơi duy nhất định nghĩa tên image, tệp công thức và cách tính mã băm. Mỗi dev chạy `docker login ghcr.io` một lần. Máy không có quyền GHCR hoặc làm việc offline chạy `make vector-bin` rồi đặt `EDR_VECTOR_BIN_IMAGE`; Makefile, Compose và `test/integration` đều chuyển biến này vào build.

**Phương án đã cân nhắc.**

- *Biên dịch trong mỗi build* (cách của ticket 21): CI đỏ như trên; mỗi máy dev mất hàng chục phút ở lần build đầu.
- *Cache buildx `type=gha` trong `ci.yml`*: cache mount của cargo không đi theo cache này. Cache bị đẩy ra khi vượt 10 GB của repo, và các job song song cùng biên dịch khi cache chưa có. Mỗi máy dev vẫn phải biên dịch.
- *Commit binary vào repo hoặc Git LFS*: khoảng 160 MB mỗi phiên bản vào lịch sử, và không có nhãn nối binary với công thức để CI kiểm.
- *Ghim theo tag thay vì digest*: tag đẩy lại được, digest thì không. Workflow cũng không đẩy lại tag đã có, trừ khi chạy tay với `rebuild`.

**Hệ quả.**

- Build `edr-vector` cần mạng tới `ghcr.io` và quyền đọc package. Bộ cài offline ([kế hoạch việc mở 28](../04-ke-hoach-trien-khai-backend-va-console.md)) phải mang theo image `edr-vector` đã build.
- Sửa một byte của công thức, kể cả chú thích, là phải chạy workflow và ghim lại digest.
- Package thuộc tài khoản `duongbui234`. Chuyển repo sang tổ chức thì đổi tên image trong `scripts/vector-bin.sh`, build và ghim lại.
- GitHub artifact attestation (`actions/attest-build-provenance`) không dùng được: với repo private, tính năng này cần GitHub Enterprise Cloud. BuildKit gắn provenance SLSA (`mode=max`) vào chính ảnh.
- Ảnh chỉ có `linux/amd64`, như runner CI và máy lab; máy arm64 tự build bằng `make vector-bin`.
