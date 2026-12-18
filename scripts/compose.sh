#!/usr/bin/env bash
# Gọi docker compose cho lab EDR Server với đúng tệp compose và tệp .env.
# Mọi nơi cần compose (Makefile, smoke test, CI) dùng script này, để đường dẫn
# chỉ ghi ở một chỗ. Ví dụ: scripts/compose.sh ps, scripts/compose.sh logs postgres.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
exec docker compose -f "$root/deploy/compose/compose.yaml" --env-file "$root/deploy/compose/.env" "$@"
