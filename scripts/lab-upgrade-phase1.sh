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
phase1_commit=4e83c3b738c1ad44928a7c0f56b30ed4c9e3a98a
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
    # --profile tools: volume chỉ công cụ dùng (agent-sim-data) mới bị xoá
    # cùng project. Sau đó xoá nốt mọi volume còn nhãn của project (tệp
    # compose cũ có thể khai báo volume khác), để lượt chạy không để sót gì.
    "${compose[@]}" --profile tools down -v --remove-orphans >/dev/null 2>&1 || true
    docker volume ls -q --filter "label=com.docker.compose.project=$project" | xargs -r docker volume rm >/dev/null 2>&1 || true
    for phase in phase1 phase2; do
      for svc in agent-management agent-gateway agent-sim alert-management; do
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
  alert-management-migrate:
    image: ${UPGRADE_IMAGE_PREFIX}/alert-management:${UPGRADE_PHASE}
  alert-management:
    image: ${UPGRADE_IMAGE_PREFIX}/alert-management:${UPGRADE_PHASE}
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
# Ghi marker vào đúng ba topic Phase 1. Lưu offset tuyệt đối để phân biệt
# marker cũ với dữ liệu mà các service có thể phát trong lúc nâng cấp.
declare -A phase1_offsets
for topic in agent.status agent.downlink alert; do
  phase1_offsets["$topic"]="$(printf 'phase1-%s\n' "$topic" |
    "${old[@]}" exec -T redpanda rpk topic produce "$topic" -o '%o\n')"
done
# Phase 1 chưa có bảng sự kiện nhưng đã có volume ClickHouse. Một bảng thử
# xác nhận đổi listener không làm mất dữ liệu sẵn có trong kho.
"${old[@]}" up -d --wait --wait-timeout 120 clickhouse
# clickhouse-client không tương tác đọc stdin làm dữ liệu cho INSERT, kể cả
# khi câu đã có VALUES: stdin là pipe còn mở (chạy nền, CI) thì treo mãi.
# </dev/null đóng stdin; timeout biến một lần kẹt khác thành lỗi rõ ràng.
timeout 60 "${old[@]}" exec -T clickhouse clickhouse-client --host 127.0.0.1 --multiquery -q \
  "CREATE TABLE default.upgrade_marker (id UInt8) ENGINE = MergeTree ORDER BY id; INSERT INTO default.upgrade_marker VALUES (12)" </dev/null
# Một cảnh báo còn nằm trong outbox lúc nâng cấp (06.19 mục 3.2): dừng worker
# gửi rồi ghi dòng đúng như Phase 1 ghi. Cảnh báo "đăng ký mới" ở trên đã được
# Phase 1 gửi lên topic bằng khuôn cũ, và Phase 1 chưa có bên đọc.
"${old[@]}" stop agent-management
psql_admin edr_agent_management "
  INSERT INTO agent_alert_outbox (occurrence_id, kind, machine_id, agent_id, occurred_at)
  SELECT gen_random_uuid(), 'agent.clone_suspected', machine_id, agent_id, now() FROM agent" >/dev/null
# Dừng mọi Gateway cũ cùng phần còn lại; volume giữ nguyên.
"${old[@]}" down

# Thêm bí mật và CA của Phase 2 sau khi dừng toàn bộ client cũ.
cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
"$tmp/scripts/lab-env.sh"
set -a
# shellcheck disable=SC1090
source "$env_file"
set +a
export EDR_STORE_TLS_DIR="$tmp/deploy/compose/store-tls"
active=new
export UPGRADE_PHASE=phase2
"${new[@]}" build agent-sim agent-management agent-gateway

echo "Chép đứt giữa chừng"
# Lần đầu: tài liệu chỉ tới được một nửa (mất kết nối giữa hai lệnh). Import
# từ chối cả tài liệu, Agent Management không có hàng nào.
# --remove-orphans: gỡ container của service mã cũ có mà mã mới không còn.
"${new[@]}" up -d --wait --wait-timeout 120 --remove-orphans postgres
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
# store_rpk chạy rpk ($3...) trong container redpanda qua TLS/SCRAM bằng user
# ($1) và mật khẩu ($2) lấy từ tệp env của lab. Trần 30 giây để broker treo
# làm bài thử đỏ thay vì chờ mãi.
store_rpk() {
  local user="$1" pass="$2"
  shift 2
  timeout 30 "${new[@]}" exec -T -e RPK_USER="$user" -e RPK_PASS="$pass" \
    -e RPK_SASL_MECHANISM=SCRAM-SHA-256 -e RPK_TLS_CA=/etc/edr/store-tls/ca.crt \
    -e RPK_BROKERS=redpanda:9092 redpanda rpk "$@"
}
# Cùng bản ghi và offset phải dùng được qua TLS/SCRAM sau khi bật ACL, bằng
# danh tính của service thật trên volume đã nâng cấp. edr_provision chỉ dùng
# cho job cấu hình và kiểm lab (06.4), nên đọc bằng nó không chứng minh ACL
# của Agent Management. Agent Management đọc agent.status: đọc marker Phase 1
# bằng chính danh tính agent-management.
assert_equal 'Agent Management đọc dữ liệu Phase 1 trên agent.status qua TLS và ACL' \
  "$(store_rpk agent-management "$EDR_KAFKA_AGENT_MANAGEMENT_PASSWORD" topic consume agent.status \
      --offset "${phase1_offsets[agent.status]}" --num 1 --format '%v\n')" 'phase1-agent.status'
# Agent Management chỉ có quyền ghi agent.downlink và alert. Marker Phase 1
# đọc bằng tài khoản kiểm lab; rồi agent-management ghi một marker mới và đọc
# lại đúng offset đó để chứng minh quyền ghi trên volume nâng cấp. Gateway bỏ
# qua bản tin agent.downlink không giải mã được, nên marker không đổi phiên nào.
for topic in agent.downlink alert; do
  assert_equal "Giữ dữ liệu Phase 1 trên $topic qua TLS và ACL" \
    "$(store_rpk edr_provision "$EDR_KAFKA_PROVISION_PASSWORD" topic consume "$topic" \
        --offset "${phase1_offsets[$topic]}" --num 1 --format '%v\n')" "phase1-$topic"
  written="$(printf 'phase2-%s\n' "$topic" |
    store_rpk agent-management "$EDR_KAFKA_AGENT_MANAGEMENT_PASSWORD" topic produce "$topic" -o '%o\n')"
  assert_equal "Agent Management ghi $topic bằng danh tính của nó" \
    "$(store_rpk edr_provision "$EDR_KAFKA_PROVISION_PASSWORD" topic consume "$topic" \
        --offset "$written" --num 1 --format '%v\n')" "phase2-$topic"
done
"${new[@]}" up -d --wait --wait-timeout 120 clickhouse
assert_equal 'Giữ dữ liệu ClickHouse Phase 1 qua TLS' \
  "$(timeout 60 "${new[@]}" exec -T clickhouse clickhouse-client --host 127.0.0.1 -q 'SELECT id FROM default.upgrade_marker' </dev/null)" 12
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

echo "Cảnh báo khuôn cũ còn trong topic và outbox"
"${new[@]}" up -d --build --wait --wait-timeout 180 alert-management
# phase1_alerts in "tên:số lần" của mọi cảnh báo, xếp theo tên. Hai chuỗi marker
# trên topic không phải bản tin nên chỉ vào alert_reject, không thành cảnh báo.
phase1_alerts() {
  psql_admin edr_alert_management \
    "SELECT string_agg(title || ':' || event_count, ', ' ORDER BY title COLLATE \"C\") FROM alert"
}
# Hai cảnh báo: một đã nằm sẵn trên topic, một do Agent Management mới gửi từ
# dòng outbox cũ.
want='Agent mới đăng ký:1, Nghi Agent bị nhân bản:1'
for _ in $(seq 60); do
  [[ "$(phase1_alerts)" == "$want" ]] && break
  sleep 1
done
assert_equal 'Bản tin khuôn cũ trên topic và trong outbox đều thành cảnh báo, mỗi cái đếm một lần' \
  "$(phase1_alerts)" "$want"
assert_equal 'Dòng outbox cũ đã được đánh dấu gửi' \
  "$(psql_admin edr_agent_management 'SELECT count(*) FROM agent_alert_outbox WHERE published_at IS NULL')" 0
