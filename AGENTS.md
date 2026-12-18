# Repository Guidelines

## Project Structure

This repository holds part of the EDR Server document set, written in Vietnamese, and the EDR Server backend code built from it.

- `docs/` is folder 04. Pages are cited by code, not filename, and sections as "04.3 mục 9.6". Each page embeds its CSS, SVG diagrams and nhà phát hành logo.
  - `01-kien-truc-tong-the.html` = 04.1, the logical architecture: system components and data flows.
  - `02-kien-truc-agent-windows-ban-01-04.html` = 04.2, the Windows agent for the 01/04 release.
  - `03-kien-truc-backend-ban-01-04.html` = 04.3, the backend (EDR Server) for the same release.
  - `04-ke-hoach-trien-khai-backend-va-console.md` is a Markdown plan for building the backend and Web Console, phase by phase. The official M1 implementation plan is `05-roadmap-estimate/04-implementation-plan-m1.html`, absent here.
  - `06-thiet-ke-chi-tiet/` holds draft low-level designs (LLD) in Markdown for the EDR Server; its README lists them. It is not the official folder 06: 04.2 and 04.3 cite 06.1 and 06.4 with other content (see each file's `Việc còn mở`).
- `GLOSSARY.md` defines the EDR Server terms (Máy, Agent, Telemetry, Sự kiện, Cảnh báo, Policy đích…). Use them.
- `.archify/` and `.playwright-mcp/` hold generated diagrams and browser-check output, not documentation.
- Other `../` links point to sibling folders absent from this snapshot: 00 (method), 02 (existing resources), 03 (technical requirements; 03c risks), 05 (roadmap, estimate, M1 implementation plan), 06 (the official LLDs; the pages' `../06-thiet-ke-chi-tiet/` links mean that folder, not `docs/06-thiet-ke-chi-tiet/`). Leave them as they are.
- `lab/` holds small runnable learning labs in Go, not product code. `lab/mtls/` demonstrates enrollment, mTLS and protobuf framing on one port, and is the "bắt tay mTLS mẫu" of plan task 0.2. Its `uplink.proto` is a copy of the proto in 06.1: when that proto changes, copy it again and run `go run .` in `lab/mtls/`. `make proto-sync` fails when it, 06.1 and `proto/` drift apart.
- Backend code is one Go module (ADR 0001): `cmd/edr-<container>` per container of 04.3 (binary, image and Dockerfile target share that name), `internal/<container>/` for its code, `internal/platform/` for what every service shares (`config`, `logging`, `health`, `tracing`, `postgres`, and `app`, which runs a service: admin port with metrics, readiness, graceful shutdown), `gen/` for code generated from protobuf. Containers so far: `agentmanagement` (CA, tokens, Enroll, OpenSession; subcommands `ca init`, `ca issue-gateway-cert`, `token create`, `cert revoke`) and `agentgateway` (the agent port: Enroll proxy, `AgentSession/Connect` and `GET /pkg/agent/{version}/{file}` from a mounted package directory; keeps the revoked-certificate list from Agent Management in memory, polled every `EDR_AGENT_GATEWAY_REVOCATION_POLL_INTERVAL`; its own database holds the receive cursors of 06.1). `internal/contract/<name>contract` holds the hand-written part of a contract that `.proto` cannot express (error domain, token prefix, agent URI prefix, `queue_epoch` length, payload versions, package URL path), shared by every container that speaks it, so containers never redeclare it (ADR 0003). `internal/agentsim` with `cmd/edr-agent-sim` is the simulated agent, a test tool that sees the server only through the contracts. `test/integration/` runs both services in-process against real PostgreSQL (testcontainers-go) and is the only code that imports several containers. `depguard` in `.golangci.yml` forbids one container (or the simulated agent) importing another's code, and keeps `internal/contract` and `internal/platform` free of container code; a new container needs its own rule there.
- Contracts are one buf module in `proto/` (ADR 0003): `edr.lab.*` packages (`edr.lab.uplink.v1` from 06.1, `edr.lab.enroll.v1` from 06.11) are the backend's proposal for the agent contract until Techlead fixes the shared schema; `edr.internal.*` packages (`edr.internal.agentmanagement.v1`, 06.11) are between backend services. Go forbids importing a path containing `internal/` from outside its parent, so each `edr.internal.*` package needs a `go_package` override in `buf.gen.yaml` that generates it under `gen/edr/internalapi/`. `buf.yaml` and `buf.gen.yaml` sit at the root; `buf` and the protoc plugins run through `go tool -modfile=tools/go.mod`, so the backend `go.mod` carries none of their dependencies. Generated Go in `gen/` is committed: after editing a `.proto`, run `make proto-generate` and commit `gen/` too. A lint exception for a name already in an LLD goes in `buf.yaml`, scoped to that contract's directory, plus the `.proto` header comment and that LLD's `Việc còn mở`. The Go toolchain is pinned in three places that move together: the `toolchain` line of `go.mod` and `tools/go.mod`, and the build image in the Dockerfile.
- `deploy/` holds the Dockerfile and the Compose lab; `scripts/` the lab, secret-scan and `proto-*` contract-check scripts; `.github/workflows/ci.yml` the CI, which calls the same `make` targets.
- `.scratch/<feature>/` holds specs and tickets (see Agent skills below); `docs/adr/` the architecture decisions.
- The EDR Agent (Windows, C++) is another team's code and is not here.

## How the Documents Fit Together

- 04.1 is the logical architecture, with no technology choices. 04.2 (agent) and 04.3 (backend) build on 04.1, on doc 03 and on each other. Each page's `Dựa trên` meta row pins the upstream versions it was written against.
- LLDs name 04.3 as their parent (`HLD cha`). 04.3 mục 18: Techlead reviews an LLD before coding, and an LLD that needs different containers, topics or flows proposes a change to 04.3 first.
- "bản 01/04" and M1 both mean the 01/04/2027 release.
- Pages drift. 04.1 v0.3 (27/11/2026) predates the M1 decisions (PO, 29/11/2026) that moved behavioural detection and IoC matching from the agent to the server. When pages disagree, the newest dated PO decision governs. Bringing another page in line is a separate change, with its own version bump on that page.

## Identifiers

These are cited across pages and from folders 05 and 06.

- A1–A8 (agent blocks), S1–S9 (server blocks) and L0–L5 (flows) are defined in 04.1. `TS-XXX-NN` are requirements from doc 03; `R#` are risks from 03c; ①–⑦ are the connections in 04.2 mục 7.3.
- Headings in 04.2 and 04.3 have no `id`, so other documents cite them by section number. Keep the numbering stable. A retired number stays vacant (04.3 has no mục 6). If renumbering is unavoidable, record the old→new mapping in the change log.
- Rows of the "Việc còn mở" tables are cited by number ("việc mở 13"). Mark a resolved row in place with `<b>Đã chốt</b>` (`**Đã chốt**` in Markdown) and its source; keep the row. A row whose proposal is written into the draft but not yet decided says so in place (`**Đã đưa vào bản nháp, chưa chốt**`) and stays open.

## Naming

- The product is EDR Server and the agent is EDR Agent. Components and binaries use the `edr` prefix (`edr-agent.exe`, `edr-scan`, `edr-sus`).
- 04.3 names containers by domain (Agent Gateway, Agent Management, API Gateway, …), not by service name.
- "sự kiện" is a stored record; "telemetry" is a kind of data the agent sends.

## Editing Conventions

Write content in Vietnamese and match the surrounding indentation, typically two spaces in nested blocks. Follow the numbered, lowercase, hyphen-separated filename pattern. Preserve section IDs and identifiers referenced elsewhere. When a shared interface changes, check the overview, agent and backend pages and the LLDs for matching terminology, diagrams and references.

Keep generated `nhà phát hành-BRAND` blocks intact during content edits. Their comments point to the branding workflow, whose `Tools/apply_brand.py` script is outside this snapshot.

### Code comments

Code here, in `lab/` and in LLD snippets (Go, SQL, proto, VRL), is read by a backend developer who is new to security. Comment it in Vietnamese down to the smallest unit:

- Each function: what it is for, which step of the flow it serves (enrollment, mTLS session, uplink…), and what it returns, including each error case.
- Each parameter: its role and where its value comes from.
- Each field set in a struct or config literal: what it controls and what goes wrong without it. For example, in an `x509.Certificate` template, `Subject` is the name written into the certificate, `IsCA` lets this certificate sign other certificates, `KeyUsage` lists what the key may be used for.
- Each non-obvious line: why it is there, not only what it does.

When you edit code, comment the lines you touch to this standard.

### Change log

A substantive revision of an HTML page updates the meta table at the top of the page:

1. Bump `Phiên bản` (`0.N (bản nháp)`) and set `Ngày` (dd/mm/yyyy).
2. Add a `Thay đổi ở 0.N` row: decision source as `(PO, dd/mm/yyyy)`, then numbered items (1), (2), …
3. In each item, list the sections already updated under `Sửa theo:` and the sections or pages still inconsistent under `Chưa sửa theo:`. A later item that resolves those says so explicitly.
4. Older rows are history. Keep their wording and the names in use at the time, even after a rename.

Decisions in the body follow the same split: `Đã chốt (PO, dd/mm/yyyy)` for decided items, "Đề xuất của người viết, chưa chốt" for author proposals.

The Markdown plan and LLDs have no meta table. Note a substantive revision in a `**Thay đổi dd/mm/yyyy**` line under the title block, with the same `Sửa theo:` / `Chưa sửa theo:` split, and track open items in the document's `Việc còn mở` table.

## HTML Gotchas

- Lines are very long. 04.2 and 04.3 put whole tables, including the meta table, on one line, and every page has a base64 logo line. Search with `grep -o` or pipe through `cut -c1-300`, and edit by exact substring.
- Inline SVGs share the page's ID namespace. Give each new diagram its own arrow-marker id, following the page+diagram pattern (`ah-a42l1`, `ah-b43ha`).
- 04.1 flow tabs: each flow needs a tab `button[data-flow]`, a `figure.flowfig[data-flow]` and a TOC link `#luong-Lx`. The tab script accepts only `#luong-L[0-5]`, so a new flow also needs that regex widened. Each flow SVG's `aria-label` repeats the figure's step list; edit both together.
- `/*PHASE-CSS-BEGIN*/…/*PHASE-CSS-END*/` in 04.2 and 04.3 is CSS shared with doc 00; leave it unchanged. The nhà phát hành brand blocks style only the page frame (header, headings, links, table heads, footer), never diagram colours.
- Pages theme through CSS variables with `prefers-color-scheme` and `data-theme`. After colour changes, check light and dark.

Markdown tables in the plan and LLDs may be re-padded by a formatter after saving. Re-read a file before editing it by exact substring.

## Build, Test and Lab

Run from the repository root. `make check` runs every CI step: `proto` (buf lint, `buf breaking` against `main`, a self-test that `buf breaking` still catches a renumbered field, generated code up to date, proto in sync with 06.1, 06.11 and the lab), `lint` (golangci-lint, installed into `./bin`), `test` (`go test -race`), `secrets` (gitleaks), `lab-mtls`, `images` and `lab-smoke`; `test` (for `test/integration/`) and the last four need Docker. One package: `go test -race ./internal/platform/health/`.

`make lab-smoke` builds the images, starts the Compose lab and checks it (readiness, Redpanda, ClickHouse and Vector healthy, Redpanda with write caching and topic auto-creation off and no Pandaproxy or Schema Registry, ClickHouse reachable only with the `.env` user and password, the stores reachable from their `data` network and not from `backend`, the CA key mounted only by Agent Management, the simulated agent enrolling, reusing its identity, running KT-05 to an `Ack` and downloading the lab package from `deploy/compose/packages`, `cert revoke` making the next KT-05 end in `CERT_REVOKED`, database isolation between services, only the Gateway's agent port 8443 published, data kept across restart in PostgreSQL, a Redpanda topic and a ClickHouse table). Redpanda, ClickHouse and Vector are there for later phases: Phase 0 code writes to none of them. They sit on an internal `data` network apart from `backend` (services and the simulated agent); a service that needs a store joins `data` in the phase that uses it. Redpanda's node config is `deploy/compose/redpanda/redpanda.yaml`, its cluster properties are set on every `up` by the one-shot `redpanda-config` service (Redpanda reads them from a file only when the cluster is first created); Vector runs the minimal `deploy/compose/vector/vector.yaml`. The one-shot `ca-init` and `ca-gateway-cert` services create the lab CA and the Gateway certificate in named volumes before the services start. Run the simulated agent with `scripts/compose.sh run --rm -e EDR_AGENT_SIM_ENROLL_TOKEN=<token> agent-sim enroll` (or `kt05` to send the KT-05 batch, `fetch-package` to download the lab package), after `scripts/compose.sh exec agent-management /app/edr-agent-management token create`. `make lab-env` creates `deploy/compose/.env` with random passwords, and adds to an existing `.env` any variable `.env.example` gained since (a new random password for `*_PASSWORD`); `make lab-down` stops the lab, `make lab-clean` also deletes its data; `scripts/compose.sh <args>` runs any other compose command against the lab. The PostgreSQL init script runs only on an empty volume.

Each service reads all its configuration from environment variables (`EDR_*`, documented on its `Config` struct) before opening any port, reports `/readyz` 503 until it calls `Health.MarkReady()`, serves `/healthz`, `/readyz` and `/metrics` on the admin port (`EDR_ADMIN_ADDR`, default `:9090`), and has a `healthcheck` subcommand for the image's HEALTHCHECK.

## Local Preview

Open the HTML files directly in a browser. To preview over HTTP, run `python3 -m http.server 8000 --bind 127.0.0.1 --directory docs` from the repository root and visit `http://127.0.0.1:8000/`. The pages load as static HTML without a build step.

## Verification

Use browser checks for HTML changes. Follow changed links and section anchors, and check tables and diagrams in print preview when their layout changes. For overview changes, exercise the flow tabs and a direct link such as `#luong-L1`. Some references point to companion documents outside this snapshot.

For Markdown documents, check that relative links resolve and every table row keeps its column count. Run the SQL, protobuf and VRL snippets of an LLD as listed under "Kiểm tra bản nháp" in `docs/06-thiet-ke-chi-tiet/README.md`.

## Khi người dùng yêu cầu giải thích code

Mặc định dạy bằng tiếng Việt, dùng văn nói như đang ngồi cạnh người mới học Go và bảo mật, theo mẫu [bài giảng mTLS](lab/mtls/01-doc-luong-mtls.md). Áp dụng cho cả một đoạn code, một hàm hoặc cả luồng trong dự án. Nếu người dùng yêu cầu giải thích ngắn hoặc chỉ tập trung vào một phần, theo đúng phạm vi đó.

- Bắt đầu bằng bài toán và một ví dụ cụ thể. Mở đúng điểm vào của phần cần giải thích, rồi đi theo thứ tự chương trình thực thi đến kết quả cuối. Nói rõ đang ở phía nào, chẳng hạn Agent hay Gateway.
- Khi gặp một hàm, giải thích mục đích và lý do cần nó. Đọc chữ ký hàm thành lời, ghép từng giá trị ở nơi gọi với tên, kiểu và vai trò của tham số bên nhận, kể cả receiver. Chỉ ra dữ liệu thay đổi, giá trị trả về, nhánh lỗi và cách bên gọi xử lý.
- Khi hàm A gọi B, ghi rõ tệp và dòng đang dừng ở A, dẫn link tới định nghĩa B. Khi B trả về, dẫn ngược tới dòng tiếp tục ở A và nói biến nào nhận kết quả. Với HTTP, gRPC, callback hay goroutine, phân biệt bên nào đang chờ, bên nào chạy đồng thời và điều gì kích hoạt phần xử lý tiếp theo.
- Giải thích cú pháp Go, thuật ngữ bảo mật và nghiệp vụ ngay khi gặp lần đầu. Tách biểu thức lồng nhau thành các bước tương đương, thay số hoặc giá trị từ ví dụ vào điều kiện để người học tự dự đoán nhánh chạy. Nêu rõ đâu là mã minh hoạ, đâu là hành vi thực của lab hoặc backend.
- Với luồng dài, vừa giảng trong chat vừa tạo hoặc cập nhật bài Markdown cạnh mã nguồn theo mẫu trên. Giữ đầy đủ phần giải thích và liên kết tới từng vị trí trong code. Cuối bài, gợi ý cách chạy thử, điểm dừng khi debug, biến cần quan sát và câu hỏi tự kiểm tra. Phân biệt kết quả đã chạy với kết quả dự kiến.

## Hoàn thành một phase

Trước khi báo hoàn thành mỗi phase, tạo hoặc cập nhật **một bản tóm tắt và hướng dẫn đọc bằng tiếng Việt** tại `docs/phase/NN-ten-phase.md` (NN là số phase gồm hai chữ số), theo mẫu [Phase 0](docs/phase/00-lab-va-hop-dong-gia-lap.md). Thêm liên kết vào `README.md` ở gốc repo. Áp dụng khi kết thúc cả phase, không cần tạo bản riêng cho từng ticket.

- Giải thích vai trò của phase trong dự án, các đầu việc, kiến trúc và trách nhiệm từng thành phần. Đối chiếu kế hoạch với mã nguồn, phân biệt phần đã làm, giới hạn và việc chuyển sang phase sau.
- Giữ mức chi tiết của phần giải thích trong chat khi viết tài liệu. Liên kết từng ticket, chia tệp theo mục đích và đánh số thứ tự đọc liên tục. Mỗi tệp quan trọng có một dòng riêng với liên kết trực tiếp, hàm hoặc mục cần đọc và điều cần hiểu. Bảng lịch học chỉ là phần bổ sung.
- Vẽ sơ đồ kiến trúc và từng bước của kịch bản chính. Dẫn người mới theo các lời gọi, dữ liệu đầu vào, trạng thái trước và sau, kết quả cụ thể và nhánh lỗi. Chỉ ra bài kiểm thử chứng minh hành vi và giới hạn của bằng chứng đó.
- Dùng **SVG cho mọi sơ đồ** trong hướng dẫn phase, theo mẫu [kiến trúc](docs/phase/00-kien-truc.svg) và [luồng đăng ký](docs/phase/00-dang-ky.svg) của Phase 0. Lưu mỗi sơ đồ tại `docs/phase/NN-ten-so-do.svg` và nhúng vào Markdown bằng đường dẫn tương đối kèm mô tả thay thế. Không căn sơ đồ bằng ký tự và khoảng trắng. Dùng `viewBox` để sơ đồ co giãn, hỗ trợ nền sáng và tối qua `prefers-color-scheme`. Kiểm tra trên cả hai nền để bảo đảm các cột thẳng hàng, mũi tên nối đúng và chữ không chồng lấn hay bị cắt.
- Ghi điều kiện chạy, lệnh thử, kết quả mong đợi và câu hỏi tự kiểm tra. Kiểm tra liên kết và bảng Markdown. Khi báo hoàn thành, tóm tắt kết quả ngay trong câu trả lời, dẫn tới bản hướng dẫn và nói rõ những gì đã kiểm tra hoặc chưa kiểm tra.

## Commits and Pull Requests

Work is trunk-based: one ticket per branch and PR, merged to `main` when CI is green. Prefer a short commit subject that names the affected document and change, such as `Clarify Windows agent enrollment`. In a pull request, list the affected sections and preview checks, link the related issue or decision when available, and include screenshots for visual changes.

## Agent skills

### Issue tracker

Issues and specs live as local Markdown files under `.scratch/<feature>/`. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default triage roles, recorded as a `Status:` line in each issue file. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.
