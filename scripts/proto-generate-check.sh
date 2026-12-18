#!/usr/bin/env bash
# Sinh lại code Go từ proto/ vào thư mục tạm rồi so với gen/: khác nhau tức là
# ai đó sửa .proto mà quên chạy "make proto-generate", hoặc sửa tay code sinh.
# So với cây làm việc (không qua git) nên chạy được cả trước khi commit; trong
# CI cây làm việc chính là commit đang kiểm.
#
# Tham số qua biến môi trường:
#   BUF  lệnh chạy buf. Makefile truyền vào; mặc định
#        "go tool -modfile=tools/go.mod buf".
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
read -r -a buf <<< "${BUF:-go tool -modfile=tools/go.mod buf}"
work="$(mktemp -d)"
trap 'rm -r "$work"' EXIT
# --output: đặt thư mục gốc cho "out: gen" của buf.gen.yaml, nên code sinh nằm ở $work/gen.
"${buf[@]}" generate --output "$work"
if ! diff -r gen "$work/gen"; then
  echo "proto-generate-check: gen/ khác với proto/. Chạy 'make proto-generate' rồi commit." >&2
  exit 1
fi
echo "proto-generate-check: gen/ khớp với proto/"
