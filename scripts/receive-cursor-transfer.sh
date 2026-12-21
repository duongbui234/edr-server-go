#!/usr/bin/env bash
# Chép mốc nhận Phase 1 từ database của Agent Gateway sang Agent Management
# khi nâng cấp lên Phase 2 (Q14, ADR 0010; 06.1 "Tiến độ nhận PostgreSQL").
#
# Dùng: scripts/receive-cursor-transfer.sh <thư-mục-sao-lưu> [lệnh compose…]
# Lệnh compose mặc định là scripts/compose.sh (lab của người phát triển); bài
# thử nâng cấp truyền lệnh compose của project tạm. Ví dụ với lab đang chạy:
#   scripts/compose.sh stop agent-gateway
#   scripts/receive-cursor-transfer.sh "$HOME/edr-sao-luu"
#   scripts/compose.sh up -d --build --wait
#
# Các bước, theo đúng thứ tự:
#   1. Dừng nếu còn Gateway nào chạy: Gateway cũ và Agent Management không
#      được cùng dời mốc trong lúc chép.
#   2. Sao lưu edr_agent_gateway và edr_agent_management bằng pg_dump.
#   3. Chạy migration của Agent Management (tạo bảng tiến độ) và của Gateway
#      (thu quyền runtime trên bảng mốc cũ; bảng giữ nguyên trong đợt này).
#   4. Export bằng role migration của Gateway, import bằng role migration của
#      Agent Management, nối qua tệp trong thư mục sao lưu. Không role nào đọc
#      database của service kia (ADR 0002, ADR 0009).
#   5. Import đối chiếu từng Agent, luồng, epoch và mốc trong một giao dịch:
#      lệch thì thoát mã khác 0 và không ghi gì; chạy lại giữ mốc đã tiến.
# Chỉ mở Gateway mới sau khi script thoát 0.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
if (($# < 1)); then
  echo "dùng: $0 <thư-mục-sao-lưu> [lệnh compose…]" >&2
  exit 2
fi
dir="$1"
shift
if (($# == 0)); then
  set -- "$root/scripts/compose.sh"
fi
compose=("$@")
mkdir -p "$dir"
# Một dấu thời gian cho mọi tệp của lần chạy, để lần chạy lại không ghi đè.
stamp="$(date -u +%Y%m%dT%H%M%SZ)"

if [[ -n "$("${compose[@]}" ps -q agent-gateway)" ]]; then
  echo "✘ Agent Gateway còn chạy: dừng mọi Gateway cũ trước khi chép mốc" >&2
  exit 1
fi

"${compose[@]}" up -d --wait postgres
for db in edr_agent_gateway edr_agent_management; do
  # Mật khẩu superuser lấy trong container postgres, không qua đối số.
  # shellcheck disable=SC2016
  "${compose[@]}" exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" pg_dump -h 127.0.0.1 -U postgres -Fc "$1"' \
    sh "$db" >"$dir/$db-$stamp.dump"
done
echo "✔ đã sao lưu hai database vào $dir"

"${compose[@]}" run --rm -T agent-management-migrate
"${compose[@]}" run --rm -T agent-gateway-migrate
document="$dir/receive-cursors-$stamp.json"
"${compose[@]}" run --rm -T agent-gateway-migrate receive-cursor export >"$document"
"${compose[@]}" run --rm -T agent-management-migrate receive-cursor import <"$document"
