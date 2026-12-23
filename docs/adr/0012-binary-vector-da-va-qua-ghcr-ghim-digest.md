# Phân phối binary Vector đã vá qua GHCR, ghim theo digest

Status: accepted (người dùng, 21/12/2026). Sửa cùng ngày: repo và package chuyển sang public (người dùng, 21/12/2026), xem đoạn **Repo và package public** ở cuối.

Ticket 21 của Phase 2 vá bước xác nhận Kafka source của Vector 0.54 để báo toạ độ bản ghi bị từ chối ([LLD 9.1 mục 4](../06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md), Vector #24543). Upstream không phát hành binary này, nên image `edr-vector` từng biên dịch Vector (Rust, rdkafka) ở mỗi lần build. Trên runner GitHub, một lần biên dịch vượt 15 phút: lượt CI 50664850875 (20/12/2026) đỏ ở `test` (`docker build` bị dừng sau 900 giây), `console` (hết đĩa) và `lab-smoke` (hết hạn 20 phút khi đang biên dịch rdkafka).

Công thức gồm [`deploy/docker/vector-bin.Dockerfile`](../../deploy/docker/vector-bin.Dockerfile) (commit Vector, SHA-256 archive, image Rust ghim) và bản vá. Workflow [`vector-image`](../../.github/workflows/vector-image.yml) build công thức **một lần** ra image chỉ chứa `/usr/bin/vector`, đẩy lên `ghcr.io/duongbui234/edr-vector-bin` (package public). Tag là `<phiên bản Vector>-<12 ký tự đầu mã băm công thức>`, nhãn `io.github.duongbui234.edr.vector-bin.recipe-sha256` mang mã băm đầy đủ. `service.Dockerfile` chép binary từ ảnh này theo digest ghim ở `ARG EDR_VECTOR_BIN_IMAGE`. `make vector-bin-check` (job `vector-pin` của CI) báo đỏ khi tag hoặc nhãn của ảnh ghim không khớp công thức ở repo. [`scripts/vector-bin.sh`](../../scripts/vector-bin.sh) là nơi duy nhất định nghĩa tên image, tệp công thức và cách tính mã băm. Mọi máy và mọi job CI kéo ảnh mà không cần đăng nhập. Máy làm việc offline hoặc máy arm64 chạy `make vector-bin` rồi đặt `EDR_VECTOR_BIN_IMAGE`; Makefile, Compose và `test/integration` đều chuyển biến này vào build.

**Phương án đã cân nhắc.**

- *Biên dịch trong mỗi build* (cách của ticket 21): CI đỏ như trên; mỗi máy dev mất hàng chục phút ở lần build đầu.
- *Cache buildx `type=gha` trong `ci.yml`*: cache mount của cargo không đi theo cache này. Cache bị đẩy ra khi vượt 10 GB của repo, và các job song song cùng biên dịch khi cache chưa có. Mỗi máy dev vẫn phải biên dịch.
- *Commit binary vào repo hoặc Git LFS*: khoảng 160 MB mỗi phiên bản vào lịch sử, và không có nhãn nối binary với công thức để CI kiểm.
- *Ghim theo tag thay vì digest*: tag đẩy lại được, digest thì không. Workflow cũng không đẩy lại tag đã có, trừ khi chạy tay với `rebuild`.

**Hệ quả.**

- Build `edr-vector` cần mạng tới `ghcr.io`. Bộ cài offline ([kế hoạch việc mở 28](../04-ke-hoach-trien-khai-backend-va-console.md)) phải mang theo image `edr-vector` đã build.
- Sửa một byte của công thức, kể cả chú thích, là phải chạy workflow và ghim lại digest.
- Package thuộc tài khoản `duongbui234`. Chuyển repo sang tổ chức thì đổi tên image trong `scripts/vector-bin.sh`, build và ghim lại.
- BuildKit gắn provenance SLSA (`mode=max`) vào chính ảnh. Lúc quyết định, repo còn private nên GitHub artifact attestation (`actions/attest-build-provenance`) cần GitHub Enterprise Cloud; từ khi repo public thì dùng được (việc còn mở 5).
- Ảnh chỉ có `linux/amd64`, như runner CI và máy lab; máy arm64 tự build bằng `make vector-bin`.

**Lệch khi triển khai (người dùng, 21/12/2026: “Chờ 01/01, đẩy ảnh build ở máy”).** Lượt đầu của workflow `vector-image` (run 50669140585) không chạy được: GitHub Actions của tài khoản bị chặn tới 01/01/2027 vì tháng 12 đã dùng quá 2.000 phút Linux miễn phí và hạn chi tiêu là 0. Ảnh đang ghim vì vậy được build ở máy dev ngày 21/12/2026 bằng `make vector-bin VECTOR_BIN_FLAGS=--push`, cùng công thức, cùng nhãn và provenance `mode=max`:

```
ghcr.io/duongbui234/edr-vector-bin:0.54.0-ee2ddf238640-local-20261220@sha256:081a2775f13469a9941d6bdbfe1b8c1683fd8bf6a6e0a703a2178230f95043c9
```

- *Tag riêng cho bản build ở máy.* Ngày trong tag là ngày UTC lúc đẩy (20/12 UTC là 21/12 giờ Việt Nam). Tag chuẩn `<phiên bản>-<mã băm 12>` để dành cho workflow. Nếu bản build ở máy chiếm tag chuẩn, workflow sẽ bỏ qua vì tag đã có và CI không bao giờ tự build ảnh của mình; chạy `rebuild` thì tag chuẩn bị đẩy đè. Với tag riêng, workflow tạo tag chuẩn mà không chạm tới tag ở máy, digest đang ghim vẫn kéo được cho tới khi ghim lại, và ai đọc tag cũng biết ảnh không do CI build. `scripts/vector-bin.sh build --push` từ chối đẩy khi tag đã có. `make vector-bin-check` chấp nhận hậu tố `-local-YYYYMMDD` nhưng in cảnh báo (`::warning::` trên Actions) ở mỗi lượt kiểm.
- *Package chưa gắn với repo.* Ảnh là OCI index (ảnh `amd64` và manifest provenance); GHCR chỉ đọc `org.opencontainers.image.source` từ annotation của index, không đọc nhãn trong config, nên `gh api /users/duongbui234/packages/container/edr-vector-bin` trả `repository: null`. Workflow nay thêm annotation đó. Package tạo bằng token cá nhân không tự cấp quyền cho `GITHUB_TOKEN` của repo, và GitHub không có REST API để cấp quyền này, nên phải làm tay (việc còn mở 1). **Đã giải quyết** (21/12/2026): sau khi run 50673923068 đẩy ảnh có annotation, `gh api` trả `repository: duongbui234/edr-server-go`.

**Repo và package public (người dùng, 21/12/2026).** Người dùng mở public repo `duongbui234/edr-server-go` (20:18Z ngày 20/12, tức 21/12 giờ Việt Nam) sau khi quét lịch sử bằng gitleaks, và đổi package `edr-vector-bin` sang public. Runner GitHub chuẩn không tính phút với repo public, nên workflow `vector-image` chạy được mà không chờ 01/01/2027. Các job của `ci.yml` bỏ bước đăng nhập `ghcr.io` và quyền `packages: read`; chỉ `vector-image.yml` giữ `packages: write`. Hệ quả đối với bản nháp ở trên: bỏ yêu cầu mỗi dev `docker login ghcr.io`; `make vector-bin` còn dùng cho máy offline và máy arm64.

**Đã chốt** (người dùng, 21/12/2026: mở public repo và package): lệch “ảnh build ở máy” đã giải quyết. Run 50673923068 của workflow `vector-image` build ảnh tag chuẩn, nay ghim ở `service.Dockerfile`; `make vector-bin-check` hết cảnh báo:

```
ghcr.io/duongbui234/edr-vector-bin:0.54.0-ee2ddf238640@sha256:f080ba7862567bd1ed5dab84b2cfd12634395731392615494271942d26f5df79
```

**Đổi tên thành edr-server-go (người dùng, 22/12/2026).** Dự án chuyển sang repo mới, package đổi tên thành `edr-vector-bin`, tiền tố nhãn thành `io.github.duongbui234.edr`. Công thức vì vậy có mã băm mới, nên ảnh được build lại ở máy dev từ cùng commit Vector và cùng bản vá, rồi đẩy với tag `-local-20261222`. Các run và digest kể ở trên thuộc repo trước khi đổi tên. Repo mới được mở public cùng ngày để dùng CI, vì phút GitHub Actions miễn phí của repo private đã hết tới 01/01/2027. `ci.yml` kéo ảnh ẩn danh nên package mới cũng phải public (việc còn mở 6).

Người dùng cấp vai trò Write cho repo ở trang package cùng ngày; run 51085150851 của workflow `vector-image` build và đẩy ảnh tag chuẩn, nay ghim ở `service.Dockerfile`:

```
ghcr.io/duongbui234/edr-vector-bin:0.54.0-d398530ad9ae@sha256:9ebd56073b551f516378a55c78bb9ee1175640f71f5484306ca3c1c0649cf495
```

**Việc còn mở.** Số giữ cố định để dẫn.

1. **Đã chốt** (người dùng, 21/12/2026): repo `edr-server-go` có vai trò Write ở *Manage Actions access* của package; run 50673923068 đẩy được ảnh. Bước gốc: ở trang package (https://github.com/users/duongbui234/packages/container/package/edr-vector-bin), mục *Package settings*: *Manage Actions access* → *Add repository* → `duongbui234/edr-server-go`, vai trò **Write** (workflow `vector-image` đẩy version mới vào package đã có; `ci.yml` kéo ẩn danh vì package public). Có thể *Connect repository* để package hiện ở trang repo.
2. Chạy workflow `vector-image` (*Run workflow*), lấy digest ở tóm tắt job, ghim vào `ARG EDR_VECTOR_BIN_IMAGE` của `service.Dockerfile`; `make vector-bin-check` hết cảnh báo. **Đã chốt** (người dùng, 21/12/2026): làm ở run 50673923068, digest ở trên.
3. Chạy CI trên PR #1 (`phase2/integration` → `main`) tới khi xanh, rồi ghi kết quả vào ticket 20 của Phase 2 ([kế hoạch việc mở 30](../04-ke-hoach-trien-khai-backend-va-console.md)). Ảnh ghim mới chạy qua `ci.yml` trước trên PR nháp #2 (`phase2/ci-green` → `phase2/integration`, chỉ chạy CI); PR #1 và ticket 20 còn chờ.
4. Giữ version `-local-20261220`: các commit đã ghim nó vẫn cần build lại được. Xoá version là quyết định riêng của người dùng.
5. Thêm GitHub artifact attestation (`actions/attest-build-provenance`, quyền `id-token: write` và `attestations: write`) vào `vector-image.yml` cho ảnh build sau. **Đề xuất của người viết, chưa chốt.**
6. **Package `edr-vector-bin` và CI của repo mới.** Package private thì các job kéo ảnh trong `ci.yml` lỗi. Hai cách: mở package public (ảnh chỉ chứa Vector mã nguồn mở, MPL-2.0), hoặc thêm bước đăng nhập và quyền `packages: read`. **Đã chốt** (người dùng, 22/12/2026): mở public repo để dùng CI; package mở public theo, người dùng đổi ở trang package vì GitHub không có API cho việc này. Người dùng cấp vai trò Write cho repo ở *Manage Actions access*; run 51085150851 đẩy ảnh tag chuẩn, digest ghi ở trên.
