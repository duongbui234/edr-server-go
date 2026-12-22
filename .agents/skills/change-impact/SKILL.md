---
name: change-impact
description: Dùng trước khi sửa thứ nhiều container cùng dùng (tệp .proto, internal/contract, topic Redpanda, envelope, cột của kho sự kiện, biến EDR_*). Tìm hết bên đọc và bên ghi, thứ tự nâng cấp, đường lùi.
license: MIT
metadata:
  upstream: affaan-m/ECC@2cf567c031dc11b42375b90924b6bbeed6bed43e
---

# Change Impact Analysis

## Quy ước của repo này

Phần này thắng khi khác với phần chung bên dưới. `CODING_STANDARDS.md` và ADR thắng cả hai.

Bên dùng một hợp đồng ở repo này không chỉ là code Go. Với mỗi tên trường, reason, topic, header hay cột bị đổi, tìm bằng `git grep` ở đủ các nơi sau:

- `gen/` (sinh lại bằng `make proto-generate`), `internal/contract/`, và mọi container import gói hợp đồng đó.
- `internal/agentsim`: agent giả lập đóng vai EDR Agent. Agent thật là code của đội khác, nên thay đổi ở `edr.lab.*` phá tương thích với bên không nhìn thấy trong repo.
- `deploy/vector/*.vrl`, `*.yaml` và `deploy/vector/tests/`: Vector đọc và ghi envelope bằng tên trường dạng chữ, trình biên dịch Go không báo khi lệch.
- `deploy/clickhouse/` (bảng, view, quyền), `deploy/prometheus/prometheus.yaml` (tên metric), `deploy/compose/` (biến `EDR_*`, topic, quyền).
- `scripts/lab-*.sh` và `test/integration/`.
- `web/console/src/**/contracts.ts`: khuôn zod của phản hồi API Gateway.
- LLD trong `docs/06-thiet-ke-chi-tiet/`, `lab/mtls/uplink.proto` (`make proto-sync` so ba bản), 04.2 và 04.3. LLD cần container, topic hay luồng khác thì đề xuất sửa 04.3 trước.

Dữ liệu đã ghi cũng là bên dùng: bản ghi đang nằm trong Redpanda, hàng đợi của Agent và outbox có khuôn dạng cũ khi bản mới bắt đầu chạy.

## Overview

Read-only by default. Prove the impact surface from real dependencies and existing documentation before implementation. Mark unknowns explicitly as `unverified`.

## Before the Change

Answer in order:

1. **Code**: Which entry points, direct callers, downstream consumers, generated artifacts, and compatibility layers are affected?
2. **Data**: Do schemas, migrations, historical data, serialization, caches, or idempotency keys change?
3. **Interfaces**: Do APIs, messages, file formats, or CLIs change? Who are the consumers and providers?
4. **Tests**: Which acceptance criteria, contract tests, and regression commands should prove the change correct?
5. **Documentation**: Which LLD, ADR, HTML page, glossary term or phase guide describes the old behavior?
6. **Release**: What are the deployment order, compatibility window, data recovery steps, rollback command, and irreversible effects?

Prefer evidence from real imports and calls, routes, schemas, configuration, generators, `git grep`, `git diff`, and executable tests. Do not infer dependencies from directory names.

## Output

For small changes, report affected objects, evidence, required verification, documentation updates, and unknowns in the response. For cross-module or high-risk work, record the same list in the ticket under `.scratch/<feature>/`.

## Post-Implementation Alignment

After implementation, check:

1. Whether the implementation solves the original problem in the Spec/Issue.
2. Whether the actual diff exceeds the declared scope, and whether any excess was authorized and added to the impact analysis.
3. Whether automated and manual evidence covers the success criteria rather than merely proving that a command ran.
4. Whether every document found in step 5 was updated, or listed under `Chưa sửa theo:`.
5. Whether temporary code, compatibility logic, unfinished migration work, or follow-up Issues remain.
