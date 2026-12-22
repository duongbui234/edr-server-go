# Repository Guidelines

## Project Structure

This repository holds part of the EDR Server document set, written in Vietnamese, and the EDR Server backend code built from it.

- `docs/` is folder 04. Pages are cited by code, not filename, and sections as "04.3 mục 9.6".
  - `01-kien-truc-tong-the.html` = 04.1, the logical architecture: system components and data flows.
  - `02-kien-truc-agent-windows-ban-01-04.html` = 04.2, the Windows agent for the 01/04 release.
  - `03-kien-truc-backend-ban-01-04.html` = 04.3, the backend (EDR Server) for the same release.
  - `04-ke-hoach-trien-khai-backend-va-console.md` is a Markdown plan for building the backend and Web Console, phase by phase. The official M1 implementation plan is `05-roadmap-estimate/04-implementation-plan-m1.html`, absent here.
  - `06-thiet-ke-chi-tiet/` holds draft low-level designs (LLD) in Markdown for the EDR Server; its README lists them. It is not the official folder 06: 04.2 and 04.3 cite 06.1 and 06.4 with other content (see each file's `Việc còn mở`).
- Other `../` links point to sibling folders absent from this snapshot: 00 (method), 02 (existing resources), 03 (technical requirements; 03c risks), 05 (roadmap, estimate, M1 implementation plan), 06 (the official LLDs; the pages' `../06-thiet-ke-chi-tiet/` links mean that folder, not `docs/06-thiet-ke-chi-tiet/`). Leave them as they are.
- Backend code is one Go module. ADR 0001 gives its layout and the container boundaries `depguard` enforces; a new container needs its own rule in `.golangci.yml`. Contracts are one buf module in `proto/`. ADR 0003 gives its rules, including the hand-written contract parts in `internal/contract/` and the Go version pinned in three places that move together. After editing a `.proto`, run `make proto-generate` and commit `gen/` too.
- `lab/` holds small Go learning labs, not product code. `lab/mtls/uplink.proto` is a copy of the 06.1 proto; `make proto-sync` fails when they drift apart.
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

## Editing Conventions

Write content in Vietnamese. When a shared interface changes, check the overview, agent and backend pages and the LLDs for matching terminology, diagrams and references.

Before editing a `docs/*.html` page, read `docs/agents/html-pages.md`: one-line tables, shared SVG ids, the 04.1 flow tabs, brand blocks, preview and browser checks.

For Markdown documents, check that relative links resolve and every table row keeps its column count. A formatter may re-pad tables after saving, so re-read a file before editing it by exact substring. Run an LLD's SQL, protobuf and VRL snippets as listed under "Kiểm tra bản nháp" in `docs/06-thiet-ke-chi-tiet/README.md`.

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

## Build, Test and Lab

`make check` runs every CI step; the `check` target in `Makefile` lists them, and `.github/workflows/ci.yml` runs the same targets. `test` (for `test/integration/`), `secrets` and the `lab-*`/`images` targets need Docker.

The `edr-vector` image copies a patched Vector binary from the public package `ghcr.io/duongbui234/edr-vector-bin`, pinned by digest in `ARG EDR_VECTOR_BIN_IMAGE` of `deploy/docker/service.Dockerfile` (ADR 0012); every target that builds it (`images`, `test`, `lab-*`, `check`) pulls it anonymously. Offline, or on arm64, run `make vector-bin` and export the `EDR_VECTOR_BIN_IMAGE` it prints; Makefile, Compose and `test/integration` pass it as a build arg, and `VECTOR_BIN_CHECK_FLAGS=--offline` keeps `make vector-bin-check` off the registry. The recipe is `deploy/docker/vector-bin.Dockerfile` plus `deploy/vector/kafka-source-delivery.patch`; changing a byte of either, comments included, means running the `vector-image` workflow and pinning the digest from its job summary, or `make vector-bin-check` fails in CI.

`make lab-smoke` builds the images, starts the Compose lab and checks it; `scripts/lab-smoke.sh` is the list of what it checks. Run any other compose command against the lab with `scripts/compose.sh <args>`. Gotchas the scripts do not explain: stores (Redpanda, ClickHouse, Vector) sit on an internal `data` network apart from `backend`, and a service joins `data` only in the phase that first uses a store. Redpanda reads cluster properties from a file only when the cluster is first created, so the one-shot `redpanda-config` service sets them on every `up`. The PostgreSQL init script runs only on an empty volume. Run the simulated agent with `scripts/compose.sh run --rm -e EDR_AGENT_SIM_ENROLL_TOKEN=<token> agent-sim enroll` (or `kt05`, `fetch-package`), after `scripts/compose.sh exec agent-management /app/edr-agent-management token create`.

`make lab-smoke`, `make lab-down`, `make lab-clean` and `scripts/compose.sh` act on the Compose project named by `COMPOSE_PROJECT_NAME`, default `edr-lab`: the developer's working lab from `make lab-up`. A smoke run rebuilds that lab, writes test data into its stores, restores its Agent Management database from a dump taken mid-run, and restarts it. To keep the working lab as it is, run `COMPOSE_PROJECT_NAME=<name> make lab-smoke` and clean up with `COMPOSE_PROJECT_NAME=<name> make lab-clean`. Every such project publishes host ports 8443 and 127.0.0.1:443, so stop the running one first. `make lab-console`, `make lab-events`, `make lab-upgrade` and `make lab-load` start and remove temporary projects of their own; `lab-console` still binds 127.0.0.1:443 unless `EDR_CONSOLE_LAB_PORT` moves it, `lab-events` binds 127.0.0.1:16443 (`EDR_EVENTS_LAB_PORT`), `lab-upgrade` binds 127.0.0.1:15443 (`EDR_CONSOLE_UPGRADE_PORT`), and `lab-load` binds 127.0.0.1:17443 (`EDR_LOAD_LAB_PORT`), names its projects `<EDR_LOAD_LAB_PROJECT>-<test>` and runs about an hour, so it is not part of `make check`. All lab projects share the fixed subnet of the `ingress` network, so only one runs at a time.

## Khi người dùng yêu cầu giải thích code

Khi người dùng yêu cầu giải thích một đoạn code, một hàm hay cả một luồng, giảng theo `docs/agents/code-walkthrough.md`.

## Hoàn thành một phase

Trước khi báo hoàn thành một phase, tạo hoặc cập nhật bản tóm tắt và hướng dẫn đọc `docs/phase/NN-ten-phase.md` và thêm liên kết vào `README.md`, theo `docs/agents/phase-guide.md`.

## Commits and Pull Requests

Work is trunk-based: one ticket per branch and PR, merged to `main` when CI is green. Prefer a short commit subject that names the affected document and change, such as `Clarify Windows agent enrollment`. In a pull request, list the affected sections and preview checks, link the related issue or decision when available, and include screenshots for visual changes.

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
