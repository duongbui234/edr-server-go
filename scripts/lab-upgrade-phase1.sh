#!/usr/bin/env bash
# Nâng cấp lab Phase 1 có dữ liệu lên code hiện tại (Phase 2), theo Q14 và
# ADR 0010: Gateway Phase 1 ghi mốc vào database của mình; khi nâng cấp, dừng
# mọi Gateway cũ, sao lưu, chép mốc sang Agent Management và đối chiếu trước
# khi mở Gateway mới. Bài thử có một lần chép đứt giữa chừng rồi chạy lại,
# một lần chạy lại sau khi Gateway mới đã nhận thêm, và một tài liệu lệch.
# Project Compose riêng, dọn khi xong; Gateway không công bố cổng ra máy.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
project="edr-upgrade-p1-$$"
# Commit cuối của Phase 1, trước mọi thay đổi code của Phase 2.
phase1_commit=1da2040ff393f1d1207c0811eaa07aed0cd903fe
env_file="$tmp/deploy/compose/.env"
base=(docker compose -p "$project" --env-file "$env_file")
old=("${base[@]}" -f "$tmp/deploy/compose/compose.yaml" -f "$tmp/override.yaml")
new=("${base[@]}" -f "$root/deploy/compose/compose.yaml" -f "$tmp/override.yaml")

# cleanup dọn đúng project này và image do bài thử đặt tên riêng. Khi hỏng,
# in log của cấu hình đang chạy để CI thấy bước nào lỗi.
active=old
cleanup() {
  local status=$? phase svc
  if [[ -f "$env_file" ]]; then
    local -n compose="$active"
    if ((status != 0)); then
      "${compose[@]}" logs --no-color >&2 || true
    fi
    "${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
    for phase in phase1 phase2; do
      for svc in agent-management agent-gateway agent-sim; do
        docker image rm "$project/$svc:$phase" >/dev/null 2>&1 || true
      done
    done
  fi
  rm -rf "$tmp"
}
trap cleanup EXIT

git -C "$root" archive "$phase1_commit" | tar -x -C "$tmp"
"$tmp/scripts/lab-env.sh"
# Mật khẩu riêng của project ghi đè biến cùng tên máy chạy bài thử đã export.
set -a
# shellcheck disable=SC1090
source "$env_file"
set +a

# Mọi service dựng từ code mang tag riêng của project, để image Phase 1 không
# đè image dev của lab đang làm việc.
cat >"$tmp/override.yaml" <<'YAML'
services:
  ca-init:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-management:${UPGRADE_PHASE}
  ca-gateway-cert:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-management:${UPGRADE_PHASE}
  internal-ca-init:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-management:${UPGRADE_PHASE}
  uninstall-key-init:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-management:${UPGRADE_PHASE}
  agent-management-migrate:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-management:${UPGRADE_PHASE}
  agent-management:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-management:${UPGRADE_PHASE}
  agent-gateway-migrate:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-gateway:${UPGRADE_PHASE}
  agent-gateway:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-gateway:${UPGRADE_PHASE}
    ports: !reset []
  agent-sim:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-sim:${UPGRADE_PHASE}
YAML
export UPGRADE_IMAGE_PREFIX="$project" UPGRADE_PHASE=phase1

# assert_equal so kết quả ($2) với giá trị mong đợi ($3). $1 mô tả điểm kiểm.
assert_equal() {
  if [[ "$2" != "$3" ]]; then
    echo "✘ $1: nhận '$2', cần '$3'" >&2
    exit 1
  fi
  echo "✔ $1"
}

# psql_admin chạy SQL ($2) trên database ($1) bằng superuser của bài thử.
# Chỉ bài thử đọc thẳng bảng để kiểm dữ liệu trước và sau khi chép.
psql_admin() {
  local -n compose="$active"
  "${compose[@]}" exec -T -e PGPASSWORD="$EDR_POSTGRES_PASSWORD" postgres \
    psql -X -h 127.0.0.1 -U postgres -d "$1" -v ON_ERROR_STOP=1 -tAc "$2"
}

# old_cursors băm bảng mốc cũ của Gateway: bảng phải giữ nguyên qua nâng cấp.
old_cursors() {
  psql_admin edr_agent_gateway "SELECT md5(string_agg(t::text, E'\n' ORDER BY agent_id, stream)) FROM agent_receive_cursor t"
}

# progress_rows đếm hàng epoch và mốc ở Agent Management.
progress_rows() {
  psql_admin edr_agent_management "SELECT (SELECT count(*) FROM agent_queue_epoch) + (SELECT count(*) FROM agent_receive_cursor)"
}

echo "Lab Phase 1 ($phase1_commit) nhận dữ liệu"
"${old[@]}" build agent-sim
"${old[@]}" up -d --build --wait --wait-timeout 120 agent-gateway
"${old[@]}" exec -T agent-management /app/edr-agent-management group create --name upgrade >/dev/null
token="$("${old[@]}" exec -T agent-management /app/edr-agent-management token create --group upgrade --max-uses 1)"
enrolled="$("${old[@]}" run --rm -T -e EDR_AGENT_SIM_ENROLL_TOKEN="$token" agent-sim enroll)"
[[ "$enrolled" =~ ^enrolled\ agent_id=([0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12})$ ]]
agent_id="${BASH_REMATCH[1]}"
assert_equal 'Gateway Phase 1 nhận KT-05 và lưu mốc 3' "$("${old[@]}" run --rm -T agent-sim kt05)" \
  "kt05 agent_id=$agent_id batches=1 acked=3 acked_seq=3"
before="$(old_cursors)"
# Dừng mọi Gateway cũ cùng phần còn lại; volume giữ nguyên.
"${old[@]}" down

active=new
export UPGRADE_PHASE=phase2
"${new[@]}" build agent-sim agent-management agent-gateway

echo "Chép đứt giữa chừng"
# Lần đầu: tài liệu chỉ tới được một nửa (mất kết nối giữa hai lệnh). Import
# từ chối cả tài liệu, Agent Management không có hàng nào.
"${new[@]}" up -d --wait postgres
"${new[@]}" run --rm -T agent-management-migrate
"${new[@]}" run --rm -T agent-gateway-migrate
"${new[@]}" run --rm -T agent-gateway-migrate receive-cursor export >"$tmp/full.json"
head -c "$(($(wc -c <"$tmp/full.json") / 2))" "$tmp/full.json" >"$tmp/cut.json"
if "${new[@]}" run --rm -T agent-management-migrate receive-cursor import <"$tmp/cut.json"; then
  echo "✘ import nhận tài liệu bị cắt" >&2
  exit 1
fi
assert_equal 'Lần chép đứt không ghi tiến độ nào' "$(progress_rows)" 0

echo "Chạy lại quy trình chép đủ"
"$root/scripts/receive-cursor-transfer.sh" "$tmp/transfer" "${new[@]}"
# Năm luồng của một Agent và một hàng đợi hiện hành.
assert_equal 'Chép đủ một epoch và năm mốc' "$(progress_rows)" 6
assert_equal 'Bảng mốc cũ của Gateway giữ nguyên' "$(old_cursors)" "$before"
for pair in agent_management:agent_gateway agent_gateway:agent_management; do
  assert_equal "Role migration ${pair%%:*} không có quyền vào edr_${pair##*:}" \
    "$(psql_admin postgres "SELECT has_database_privilege('${pair%%:*}_migration', 'edr_${pair##*:}', 'CONNECT')")" f
done

echo "Gateway Phase 2"
"${new[@]}" up -d --build --wait --wait-timeout 120 agent-gateway
assert_equal 'HelloResult báo mốc 3 chép từ Phase 1' "$("${new[@]}" run --rm -T agent-sim hello)" \
  "hello agent_id=$agent_id telemetry=3"
assert_equal 'Agent gửi tiếp từ số 4 qua Gateway mới' "$("${new[@]}" run --rm -T agent-sim kt05)" \
  "kt05 agent_id=$agent_id batches=1 acked=3 acked_seq=6"

echo "Chạy lại sau khi Gateway mới đã nhận thêm"
"${new[@]}" stop agent-gateway
"$root/scripts/receive-cursor-transfer.sh" "$tmp/transfer" "${new[@]}"
# Tài liệu lệch (mốc cao hơn mốc đang có): dừng, không ghi gì.
sed 's/"acked_seq":3/"acked_seq":99/' "$tmp/full.json" >"$tmp/skewed.json"
if "${new[@]}" run --rm -T agent-management-migrate receive-cursor import <"$tmp/skewed.json"; then
  echo "✘ import nhận tài liệu lệch" >&2
  exit 1
fi
"${new[@]}" up -d --wait --wait-timeout 120 agent-gateway
assert_equal 'Chạy lại giữ mốc 6 đã tiến' "$("${new[@]}" run --rm -T agent-sim hello)" \
  "hello agent_id=$agent_id telemetry=6"
