#!/usr/bin/env bash
# Chạy "buf breaking": so hợp đồng hiện tại với bản trên nhánh main, báo đỏ khi
# một thay đổi phá tương thích với agent hay service đang chạy bản cũ (đổi số
# hay kiểu trường, xoá trường không reserved, đổi tên…). Quy tắc ở buf.yaml.
#
# Tham số qua biến môi trường:
#   BUF                   lệnh chạy buf. Makefile truyền vào; chạy riêng thì
#                         mặc định "go tool -modfile=tools/go.mod buf".
#   BUF_BREAKING_AGAINST  bản để so. Mặc định: nhánh main của repo này
#                         (".git#ref=main"). CI đặt
#                         ".git#ref=refs/remotes/origin/main". Nhận mọi input
#                         của buf, ví dụ một thư mục.
#
# Thoát 0 khi không có thay đổi phá tương thích, hoặc khi ref để so có thật mà
# chưa có buf.yaml (PR đầu tiên thêm hợp đồng). Thoát khác 0 khi có thay đổi
# phá tương thích, hoặc khi ref để so không tồn tại.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root"
# BUF là một chuỗi lệnh nhiều từ; tách thành mảng để chạy đúng cả trong bash.
read -r -a buf <<< "${BUF:-go tool -modfile=tools/go.mod buf}"
against="${BUF_BREAKING_AGAINST:-.git#ref=main}"

if [[ "$against" == .git#ref=* ]]; then
  ref="${against#.git#ref=}"
  # Ref không tồn tại (gõ sai, clone nông, thiếu origin/main) là lỗi cấu hình:
  # báo đỏ, không được coi là "chưa có gì để so", nếu không CI xanh mà không kiểm.
  if ! git rev-parse --verify --quiet "$ref^{commit}" > /dev/null; then
    echo "proto-breaking: không tìm thấy ref '$ref' để so. Trong CI cần checkout với fetch-depth: 0." >&2
    exit 1
  fi
  # Ref có thật nhưng chưa có hợp đồng: chưa có gì để so.
  if ! git cat-file -e "$ref:buf.yaml" 2> /dev/null; then
    echo "proto-breaking: $ref chưa có buf.yaml, chưa có hợp đồng để so; bỏ qua"
    exit 0
  fi
fi

"${buf[@]}" breaking --against "$against"
echo "proto-breaking: không có thay đổi phá tương thích so với $against"
