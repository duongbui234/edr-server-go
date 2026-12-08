# Repository Guidelines

## Project Structure

This repository is a snapshot of part of the EDR Server document set, written in Vietnamese.

- `docs/` is folder 04. Pages are cited by code, not filename, and sections as "04.3 mục 9.6". Each page embeds its CSS, SVG diagrams and nhà phát hành logo.
  - `01-kien-truc-tong-the.html` = 04.1, the logical architecture: system components and data flows.
  - `02-kien-truc-agent-windows-ban-01-04.html` = 04.2, the Windows agent for the 01/04 release.
  - `03-kien-truc-backend-ban-01-04.html` = 04.3, the backend (EDR Server) for the same release.
  - `04-ke-hoach-trien-khai-backend-va-console.md` is a Markdown plan for building the backend and Web Console, phase by phase. The official M1 implementation plan is `05-roadmap-estimate/04-implementation-plan-m1.html`, absent here.
  - `06-thiet-ke-chi-tiet/` holds draft low-level designs (LLD) in Markdown for the EDR Server; its README lists them. It is not the official folder 06: 04.2 and 04.3 cite 06.1 and 06.4 with other content (see each file's `Việc còn mở`).
- `GLOSSARY.md` defines the EDR Server terms (Máy, Agent, Telemetry, Sự kiện, Cảnh báo, Policy đích…). Use them.
- `.archify/` and `.playwright-mcp/` hold generated diagrams and browser-check output, not documentation.
- Other `../` links point to sibling folders absent from this snapshot: 00 (method), 02 (existing resources), 03 (technical requirements; 03c risks), 05 (roadmap, estimate, M1 implementation plan), 06 (the official LLDs; the pages' `../06-thiet-ke-chi-tiet/` links mean that folder, not `docs/06-thiet-ke-chi-tiet/`). Leave them as they are.
- `lab/` holds small runnable learning labs in Go, not product code. `lab/mtls/` demonstrates enrollment, mTLS and protobuf framing on one port, and is the "bắt tay mTLS mẫu" of plan task 0.2. Its `uplink.proto` is a copy of the proto in 06.1: when that proto changes, copy it again and run `go run .` in `lab/mtls/`.
- The agent and backend implementation and their tests are outside this snapshot.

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

## Local Preview

Open the HTML files directly in a browser. To preview over HTTP, run `python3 -m http.server 8000 --bind 127.0.0.1 --directory docs` from the repository root and visit `http://127.0.0.1:8000/`. The pages load as static HTML without a build step.

## Verification

Use browser checks for HTML changes. Follow changed links and section anchors, and check tables and diagrams in print preview when their layout changes. For overview changes, exercise the flow tabs and a direct link such as `#luong-L1`. Some references point to companion documents outside this snapshot.

For Markdown documents, check that relative links resolve and every table row keeps its column count. Run the SQL, protobuf and VRL snippets of an LLD as listed under "Kiểm tra bản nháp" in `docs/06-thiet-ke-chi-tiet/README.md`.

## Commits and Pull Requests

Git history is unavailable in this snapshot. Prefer a short commit subject that names the affected document and change, such as `Clarify Windows agent enrollment`. In a pull request, list the affected sections and preview checks, link the related issue or decision when available, and include screenshots for visual changes.
