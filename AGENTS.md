# Repository Guidelines

## Project Structure

edr-server-go is a personal project: the backend (EDR Server) of an endpoint detection and response system, written in Go, with its design documents in Vietnamese. One person owns every decision; "người dùng" in a document means that owner.

- `docs/` holds the design documents.
  - `03-kien-truc-backend.md` = 04.3, the backend architecture: containers, topics, flows, data stores. Its diagrams are the SVG files in `images/kien-truc/`.
  - `04-ke-hoach-trien-khai-backend-va-console.md` is the plan for building the backend and Web Console, phase by phase.
  - `06-thiet-ke-chi-tiet/` holds the low-level designs (LLD) of the EDR Server; its README lists them.
  - `adr/` holds the architecture decisions, `phase/` the reading guide of each finished phase.
- "04.3 mục 9.6" cites section 9.6 of `docs/03-kien-truc-backend.md`. "04.3 v0.N" names a version of the page it replaced, which is not in this repository.
- Citations of 00–03, 04.1, 04.2 and 05 point to earlier documents that are not part of this repository. They stay as a record of where a decision came from; the appendix of 04.3 says what to read instead. Do not add new citations of those documents; explain the reason in place, or write an ADR.
- Backend code is one Go module. ADR 0001 gives its layout and the container boundaries `depguard` enforces; a new container needs its own rule in `.golangci.yml`. Contracts are one buf module in `proto/`. ADR 0003 gives its rules, including the hand-written contract parts in `internal/contract/` and the Go version pinned in three places that move together. After editing a `.proto`, run `make proto-generate` and commit `gen/` too.
- `lab/` holds small Go learning labs, not product code. `lab/mtls/uplink.proto` is a copy of the 06.1 proto; `make proto-sync` fails when they drift apart.
- `cmd/edr-package` is the publisher's tool that generates signing keys and builds, signs, inspects and verifies `.edrpkg` update packages (06.20 mục 4.5). It runs on the publisher's machine, never on the server; run `go run ./cmd/edr-package` for its usage. Never commit the `private.pem` it writes.
- There is no real Windows agent. `internal/agentsim/` simulates one through the public contract only.

## How the Documents Fit Together

- 04.3 is the overview; the LLDs hold the detail of each part and the ADRs the reasons for the decisions. An LLD that needs a different container, topic or flow changes 04.3 first, with an ADR when the decision is hard to reverse. The owner decides while being grilled and does not read LLDs: the LLD's author approves it before coding, by step 5 of `docs/agents/lld-guide.md`.
- Each flow in 04.3 mục 9 opens with a `Hiện trạng` line saying what runs on `main`. A change that finishes or adds part of a flow updates that line, and the matching diagram when a dashed box becomes real.
- "bản 01/04" and M1 in older text name the first planned release.
- When pages disagree, the newest dated decision governs. Bringing another page in line is a separate change.

## Identifiers

These are cited across documents and code.

- S1–S8 (server blocks) are defined in 04.3 mục 1. A1–A8 (agent blocks), L0–L5 (flows) and `R#` have a one-line meaning in the appendix of 04.3. `TS-XXX-NN` survives only in comments of released migrations; do not add new ones.
- Sections of 04.3 (and the steps inside its flows) and of the LLDs are cited by number from code comments. Keep the numbering stable; a retired number stays vacant. If renumbering is unavoidable, record the old→new mapping in the change log.
- Rows of the "Việc còn mở" tables are cited by number ("việc mở 13"). Mark a resolved row in place with `**Đã chốt**` and its source; keep the row. A row whose proposal is written into the draft but not yet decided says so in place (`**Đã đưa vào bản nháp, chưa chốt**`) and stays open.

## Naming

- The product is EDR Server and the agent is EDR Agent. Components and binaries use the `edr` prefix (`edr-agent-gateway`, `edr-agent-sim`).
- Containers are named by domain (Agent Gateway, Agent Management, API Gateway, …), not by service name.

## Editing Conventions

Write content in Vietnamese. When a shared interface changes, check the LLDs, ADRs and phase guides for matching terminology, diagrams and references.

For Markdown documents, check that relative links resolve and every table row keeps its column count. A formatter may re-pad tables after saving, so re-read a file before editing it by exact substring. Run an LLD's SQL, protobuf and VRL snippets as listed under "Kiểm tra bản nháp" in `docs/06-thiet-ke-chi-tiet/README.md`.

### Code comments

Code here, in `lab/` and in LLD snippets (Go, SQL, proto, VRL), is read by a backend developer who is new to security. Comment it in Vietnamese down to the smallest unit:

- Each function: what it is for, which step of the flow it serves (enrollment, mTLS session, uplink…), and what it returns, including each error case.
- Each parameter: its role and where its value comes from.
- Each field set in a struct or config literal: what it controls and what goes wrong without it. For example, in an `x509.Certificate` template, `Subject` is the name written into the certificate, `IsCA` lets this certificate sign other certificates, `KeyUsage` lists what the key may be used for.
- Each non-obvious line: why it is there, not only what it does.

When you edit code, comment the lines you touch to this standard.

### Change log

Note a substantive revision of the plan or an LLD in a `**Thay đổi dd/mm/yyyy**` line under the title block: the decision source as `(người dùng, dd/mm/yyyy)`, then numbered items (1), (2), … In each item, list the sections already updated under `Sửa theo:` and those still inconsistent under `Chưa sửa theo:`. A later line that resolves those says so explicitly. Older lines are history: keep their wording. Track open items in the document's `Việc còn mở` table.

Decisions in the body follow the same split: `Đã chốt (người dùng, dd/mm/yyyy)` for what the owner decided, `Đã chốt (tự duyệt, dd/mm/yyyy)` for what an LLD's author settled, "Đề xuất của người viết, chưa chốt" for author proposals. "PO" and "Techlead" in older lines are historical roles; the owner now decides both.

## Build, Test and Lab

Before each push, run `make check-fast` (protobuf contract, lint, unit tests; about 20 seconds with a warm cache) and leave the rest to CI. `make check` runs every CI step in about 25 minutes; run it when you change the lab, Compose or a migration and want the failure before CI does. The `check` target in `Makefile` lists the steps, and `.github/workflows/ci.yml` runs the same ones, with `test` split over several machines by `scripts/test-shard.sh`. `check-fast` (for the outbox test of `internal/identityaccess`), `test`, `secrets` and the `lab-*`/`images` targets need Docker.

A pull request that touches only documents (`*.md`, `docs/**/*.svg`, `.scratch/`) runs only `changes`, `proto`, `vector-pin` and `secrets`; the other jobs show as skipped, which counts as passed. `scripts/ci-scope.sh` decides this. When a build, test or lab starts reading a file it lists as a document, change the script and its selftest in the same commit. A push to `main` always runs every job.

The `edr-vector` image copies a patched Vector binary from the package `ghcr.io/duongbui234/edr-vector-bin`, pinned by digest in `ARG EDR_VECTOR_BIN_IMAGE` of `deploy/docker/service.Dockerfile` (ADR 0012); every target that builds it (`images`, `test`, `lab-*`, `check`) pulls it anonymously, so the package must stay public. Offline, or on arm64, run `make vector-bin` and export the `EDR_VECTOR_BIN_IMAGE` it prints; Makefile, Compose and `test/integration` pass it as a build arg, and `VECTOR_BIN_CHECK_FLAGS=--offline` keeps `make vector-bin-check` off the registry. The recipe is `deploy/docker/vector-bin.Dockerfile` plus `deploy/vector/kafka-source-delivery.patch`; changing a byte of either, comments included, means running the `vector-image` workflow and pinning the digest from its job summary, or `make vector-bin-check` fails in CI.

`make lab-smoke` builds the images, starts the Compose lab and checks it; `scripts/lab-smoke.sh` is the list of what it checks. Run any other compose command against the lab with `scripts/compose.sh <args>`. Gotchas the scripts do not explain: stores (Redpanda, ClickHouse, Vector) sit on an internal `data` network apart from `backend`, and a service joins `data` only in the phase that first uses a store. Redpanda reads cluster properties from a file only when the cluster is first created, so the one-shot `redpanda-config` service sets them on every `up`. The PostgreSQL init script runs only on an empty volume. Run the simulated agent with `scripts/compose.sh run --rm -e EDR_AGENT_SIM_ENROLL_TOKEN=<token> agent-sim enroll` (or `kt05`, `certutil`, `fetch-package`; `session` also upgrades itself and loads released malware definitions, and `content-state` prints what it holds), after `scripts/compose.sh exec agent-management /app/edr-agent-management token create`. `siem-receiver` stands in for the organisation's SIEM on the `external` network; its certificates are made by `scripts/lab-env.sh` into `deploy/compose/receiver-tls/`, and `lab-smoke`, `lab-console`, `lab-siem`, `lab-ioc` and `lab-upgrade` point the Integration Service at it. The same script makes the lab's package signing keys in `deploy/compose/package-keys/`: only `public/` is mounted into a server container, and existing keys are kept. `package-tool` (profile `tools`) runs `edr-package` with the private keys; its usage is above the service in `compose.yaml`. `taxii-server` stands in for an IoC source the same way; `scripts/lib-lab-ioc.sh` holds the functions that feed and drive it. `scripts/lab-restore.sh` backs up and restores one service database, chosen by `EDR_RESTORE_SERVICE` (`agent-management` by default, `alert-management`, `integration-service`, `detection-engine` or `update-service`).

`make lab-smoke`, `make lab-down`, `make lab-clean` and `scripts/compose.sh` act on the Compose project named by `COMPOSE_PROJECT_NAME`, default `edr-lab`: the developer's working lab from `make lab-up`. A smoke run rebuilds that lab, writes test data into its stores, restores its Agent Management and Integration Service databases from dumps taken mid-run, and restarts it. To keep the working lab as it is, run `COMPOSE_PROJECT_NAME=<name> make lab-smoke` and clean up with `COMPOSE_PROJECT_NAME=<name> make lab-clean`. Every such project publishes host ports 8443 and 127.0.0.1:443, so stop the running one first. `make lab-console`, `make lab-events`, `make lab-siem`, `make lab-ioc`, `make lab-upgrade` and `make lab-load` start and remove temporary projects of their own; `lab-console` still binds 127.0.0.1:443 unless `EDR_CONSOLE_LAB_PORT` moves it, `lab-events` binds 127.0.0.1:16443 (`EDR_EVENTS_LAB_PORT`), `lab-siem` binds 127.0.0.1:14443 (`EDR_SIEM_LAB_PORT`), `lab-ioc` binds 127.0.0.1:13443 (`EDR_IOC_LAB_PORT`), `lab-upgrade` binds 127.0.0.1:15443 (`EDR_CONSOLE_UPGRADE_PORT`), and `lab-load` binds 127.0.0.1:17443 (`EDR_LOAD_LAB_PORT`), names its projects `<EDR_LOAD_LAB_PROJECT>-<test>` and runs about an hour, so it is not part of `make check`. Its `download` test (every agent downloads a package while still sending events) runs only when named: `EDR_LOAD_TESTS=download make lab-load`. Run it after changing the download limit, how the Gateway sends package files, or the event write path; it needs an otherwise idle machine. Its `content` test also runs only when named (100 agents move to a released 300 MB content package with 2 of 100 files changed; `EDR_LOAD_TESTS=content make lab-load`), to run after changing how content is released, downloaded or loaded. All lab projects share the fixed subnet of the `ingress` network, so only one runs at a time.

## Khi người dùng yêu cầu giải thích code

Khi người dùng yêu cầu giải thích một đoạn code, một hàm hay cả một luồng, giảng theo `docs/agents/code-walkthrough.md`.

## Viết LLD

Trước khi viết, sửa hay review một LLD trong `docs/06-thiet-ke-chi-tiet/`, đọc `docs/agents/lld-guide.md`: các bước tới lúc tự duyệt, khuôn các mục và câu hỏi soát lỗi.

## Hoàn thành một phase

Trước khi báo hoàn thành một phase, tạo hoặc cập nhật bản tóm tắt và hướng dẫn đọc `docs/phase/NN-ten-phase.md` và thêm liên kết vào `README.md`, theo `docs/agents/phase-guide.md`.

## Commits and Pull Requests

Work is trunk-based: one ticket per branch and PR, merged to `main` when CI is green. Phases 3 to 6 group their tickets by batch ("đợt") instead, Phase 6 as one single batch: each ticket branch merges into the integration branch `phase<P>/dot-N` once `make check-fast` and the tests of the area it touches pass, without waiting for CI. CI runs in the background on that branch's draft PR, and the owner reviews the PR at the end of the batch before it merges to `main`. Prefer a short commit subject that names the affected document and change, such as `Clarify agent enrollment`. In a pull request, list the affected sections, link the related issue or decision when available, and include screenshots for visual changes.

## Agent skills

### Issue tracker

Issues and specs live as local Markdown files under `.scratch/<feature>/`. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default triage roles, recorded as a `Status:` line in each issue file. See `docs/agents/triage-labels.md`.

### Skills by code area

Before editing or reviewing code in an area below, load its skill and work to it: the Skill tool in Claude Code, `.agents/skills/<name>/SKILL.md` elsewhere. Once per session is enough. One change often sits in several areas. Within a skill, the section "Quy ước của repo này" wins over the general part; `CODING_STANDARDS.md` and the ADRs win over both.

| Code being touched | Skill |
|---|---|
| Go: returning, wrapping, matching or logging errors | `golang-error-handling` |
| Go: goroutines, channels, locks, timers, consumer loops | `golang-concurrency` |
| Go: PostgreSQL queries and transactions | `golang-database` |
| Go: gRPC servers, clients, status codes; `.proto` files | `golang-grpc` |
| Go: TLS, certificates, keys, tokens, passwords, cookies, authorization, input from an Agent or browser | `golang-security` |
| Go: metrics, traces, logger setup; `deploy/prometheus/` | `golang-observability` |
| `*_test.go` | `golang-testing` |
| `internal/*/migrations/*.sql` | `database-migrations` |
| `deploy/clickhouse/`; Go code that queries ClickHouse | `clickhouse-best-practices` |
| `proto/`, `internal/contract/`, `deploy/vector/`, `deploy/clickhouse/migrations/`, a topic, an envelope or an `EDR_*` variable | `change-impact` |
| `web/console/src/**/*.tsx` | `frontend-a11y` |

In Claude Code, the hook `.claude/hooks/skill_trigger.py` names any skill an edit needed but the session has not loaded. Its `RULES` and this table change together; run `python3 .claude/hooks/skill_trigger_test.py` after editing either. `.agents/skills/README.md` records where each skill came from and what was changed.

### Code review

Reviewing a diff: check it against every rule in `CODING_STANDARDS.md` (rate limits, cross-host clocks, retries, alert dedup, secrets in memory, config checks).

### Domain docs

Single-context: `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.
