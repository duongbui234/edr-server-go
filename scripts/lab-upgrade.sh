#!/usr/bin/env bash
# Tạo dữ liệu bằng lab Phase 0 thật rồi dựng lại hai lần bằng code hiện tại.
# Một project Compose riêng giữ cùng volume giữa các lần chạy; Gateway của
# project thử nghiệm chỉ cần cổng trong mạng Compose. Trước lần dựng đầu,
# mốc nhận cũ được chép sang Agent Management như mọi lần nâng cấp lên
# Phase 2 (scripts/receive-cursor-transfer.sh); ca Phase 1 lên Phase 2 nằm ở
# scripts/lab-upgrade-phase1.sh.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
project="edr-upgrade-$$"
# Commit cuối của Phase 0, trước các thay đổi về cấp quyền và CA nội bộ.
phase0_commit=daa08cea764a7b4b62a193bcc790a879d72602d1
env_file="$tmp/deploy/compose/.env"
base=(docker compose -p "$project" --env-file "$env_file")
old=("${base[@]}" -f "$tmp/deploy/compose/compose.yaml" -f "$tmp/override.yaml")
new=("${base[@]}" -f "$root/deploy/compose/compose.yaml" -f "$tmp/override.yaml")

# cleanup dọn duy nhất project (và image do bài thử đặt tên riêng). Khi hỏng,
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
    for phase in phase0 phase1; do
      for svc in agent-management agent-gateway agent-sim; do
        docker image rm "$project/$svc:$phase" >/dev/null 2>&1 || true
      done
    done
  fi
  rm -rf "$tmp"
}
trap cleanup EXIT

git -C "$root" archive "$phase0_commit" | tar -x -C "$tmp"
"$tmp/scripts/lab-env.sh"
# Khi source, các mật khẩu riêng của project ghi đè biến tương ứng nếu máy
# chạy bài thử đang có biến .env khác đã export.
set -a
# shellcheck disable=SC1090
source "$env_file"
set +a

cat > "$tmp/override.yaml" <<'YAML'
services:
  ca-init:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-management:${UPGRADE_PHASE}
  ca-gateway-cert:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-management:${UPGRADE_PHASE}
  agent-management:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-management:${UPGRADE_PHASE}
  agent-gateway:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-gateway:${UPGRADE_PHASE}
    ports: !reset []
  agent-sim:
    image: ${UPGRADE_IMAGE_PREFIX}/agent-sim:${UPGRADE_PHASE}
YAML
export UPGRADE_IMAGE_PREFIX="$project" UPGRADE_PHASE=phase0
upgrade_port="${EDR_CONSOLE_UPGRADE_PORT:-15443}"
upgrade_origin="https://127.0.0.1:$upgrade_port"

# assert_equal so kết quả ($2) với giá trị mong đợi ($3). $1 mô tả điểm kiểm.
assert_equal() {
  if [[ "$2" != "$3" ]]; then
    echo "✘ $1: nhận '$2', cần '$3'" >&2
    exit 1
  fi
  echo "✔ $1"
}

# psql_admin chạy SQL ($2) trên database ($1) qua cấu hình đang hoạt động.
# Chỉ bài thử đọc toàn bộ các hàng để so dữ liệu trước và sau khi nâng cấp.
psql_admin() {
  local -n compose="$active"
  "${compose[@]}" exec -T -e PGPASSWORD="$EDR_POSTGRES_PASSWORD" postgres \
    psql -X -h 127.0.0.1 -U postgres -d "$1" -v ON_ERROR_STOP=1 -tAc "$2"
}

# Ghép đúng cột của Phase 0 khi so hàng qua hai phiên bản lược đồ.
declare -A phase0_columns
for table in agent_group enrollment_token agent agent_certificate; do
  phase0_columns["$table"]="$(sed -nE "/^CREATE TABLE $table \\(/,/^\\);/s/^  ([a-z][a-z0-9_]*) +[a-z].*/\\1/p" \
    "$tmp/internal/agentmanagement/migrations/00002_dang_ky_agent.sql" | paste -sd, -)"
  test -n "${phase0_columns[$table]}"
done

# snapshot băm giá trị của từng cột Phase 0. Dữ liệu nhóm, token, Agent,
# chứng chỉ và bảng mốc cũ của Gateway giữ nguyên khi migration thêm cột và
# bảng mới; từ Phase 2 Gateway không ghi bảng mốc cũ nữa (Q14).
snapshot() {
  local table where
  for table in agent_group enrollment_token agent agent_certificate; do
    # Nhóm gốc do migration 00025 thêm (LLD 9.3 mục 20.1), không phải dữ liệu của lab cũ.
    where=""
    if [[ "$table" == agent_group ]]; then where="WHERE group_id <> '00000000-0000-4000-8000-000000000001'"; fi
    psql_admin edr_agent_management "SELECT md5(string_agg(t::text, E'\n' ORDER BY t::text)) FROM (SELECT ${phase0_columns[$table]} FROM $table $where) t"
  done
  psql_admin edr_agent_gateway "SELECT md5(string_agg(t::text, E'\n' ORDER BY stream)) FROM agent_receive_cursor t"
}

"${old[@]}" build agent-sim
"${old[@]}" up -d --build --wait --wait-timeout 120 agent-gateway
token="$("${old[@]}" exec -T agent-management /app/edr-agent-management token create --group upgrade --max-uses 3)"
enrolled="$("${old[@]}" run --rm -T -e EDR_AGENT_SIM_ENROLL_TOKEN="$token" agent-sim enroll)"
[[ "$enrolled" =~ ^enrolled\ agent_id=([0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12})$ ]]
agent_id="${BASH_REMATCH[1]}"
assert_equal 'Phase 0 nhận lô và lưu danh tính' "$("${old[@]}" run --rm -T agent-sim kt05)" \
  "kt05 agent_id=$agent_id batches=1 acked=3 acked_seq=3"
assert_equal 'Token Phase 0 đã dùng đúng một lượt' \
  "$(psql_admin edr_agent_management 'SELECT used_count FROM enrollment_token')" 1
before="$(snapshot)"
"${old[@]}" down

# Thêm biến mật khẩu như người vận hành chạy make lab-env, giữ mật khẩu
# superuser ban đầu để postgres-provision vào được volume đã có dữ liệu.
cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
"$tmp/scripts/lab-env.sh"
set -a
# shellcheck disable=SC1090
source "$env_file"
set +a
cat >> "$tmp/override.yaml" <<YAML
  internal-ca-init:
    image: \${UPGRADE_IMAGE_PREFIX}/agent-management:\${UPGRADE_PHASE}
  agent-management-migrate:
    image: \${UPGRADE_IMAGE_PREFIX}/agent-management:\${UPGRADE_PHASE}
  agent-gateway-migrate:
    image: \${UPGRADE_IMAGE_PREFIX}/agent-gateway:\${UPGRADE_PHASE}
  identity-access:
    environment:
      EDR_IDENTITY_ACCESS_CONSOLE_ORIGIN: '$upgrade_origin'
  api-gateway:
    environment:
      EDR_API_GATEWAY_ORIGIN: '$upgrade_origin'
    ports: !override ['127.0.0.1:$upgrade_port:8443']
YAML
export EDR_STORE_TLS_DIR="$tmp/deploy/compose/store-tls"
active=new
export UPGRADE_PHASE=phase1

"${new[@]}" build agent-sim agent-management agent-gateway
# Gateway Phase 0 đã dừng (down ở trên): chép mốc trước khi mở Gateway mới.
"$root/scripts/receive-cursor-transfer.sh" "$tmp/transfer" "${new[@]}"
# stream = 1 là STREAM_TELEMETRY của enum Stream (proto/edr/lab/uplink/v1).
assert_equal 'Mốc Phase 0 đã chép sang Agent Management' \
  "$(psql_admin edr_agent_management "SELECT acked_seq FROM agent_receive_cursor WHERE agent_id = '$agent_id' AND stream = 1")" 3
for pass in 1 2; do
  # --remove-orphans: gỡ container của service mã cũ có mà mã mới không còn.
  "${new[@]}" up -d --build --wait --wait-timeout 120 --remove-orphans agent-gateway identity-access
  # Lab được nâng cấp giữ volume cũ, nên cặp khoá nhận lời gọi của Detection
  # engine (06.16 việc mở 12) phải do lần chạy internal-ca-init này thêm vào.
  # docker cp đọc được volume qua container one-shot đã thoát.
  assert_equal "Lượt $pass có cặp khoá nhận lời gọi của Detection engine" \
    "$(docker cp "$("${new[@]}" ps -aq internal-ca-init):/etc/edr/internal/detection-engine/server/tls.crt" - | tar -tf -)" tls.crt
  assert_equal "Lượt $pass giữ nguyên dữ liệu PostgreSQL Phase 0" "$(snapshot)" "$before"
  for db in agent_management agent_gateway identity_access; do
    assert_equal "Lượt $pass có database edr_$db do role migration sở hữu" \
      "$(psql_admin postgres "SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname = 'edr_$db'")" "${db}_migration"
  done
  for db in agent_management agent_gateway; do
    assert_equal "Lượt $pass đã chuyển cả chủ bảng và sequence của edr_$db" \
      "$(psql_admin "edr_$db" "SELECT DISTINCT pg_get_userbyid(relowner) FROM pg_class WHERE relnamespace = 'public'::regnamespace AND relkind IN ('r', 'S')")" \
      "${db}_migration"
    assert_equal "Lượt $pass khoá đăng nhập role cũ $db" \
      "$(psql_admin postgres "SELECT rolcanlogin FROM pg_roles WHERE rolname = '$db'")" f
  done
  assert_equal "Lượt $pass đã chuyển chủ kiểu vòng đời Agent" \
    "$(psql_admin edr_agent_management "SELECT pg_get_userbyid(typowner) FROM pg_type WHERE oid = 'agent_lifecycle'::regtype")" \
    agent_management_migration
  if [[ "$pass" == 1 ]]; then
    admin_password="upgrade-$(head -c 18 /dev/urandom | base64)"
    "${new[@]}" exec -T identity-access /app/edr-identity-access admin init \
      --username upgrade-admin --password-file /dev/stdin <<<"$admin_password"
    admin_before="$("${new[@]}" exec -T identity-access /app/edr-identity-access admin list)"
    grep -Fq upgrade-admin <<<"$admin_before"
    "${new[@]}" down
  else
    assert_equal 'Lượt 2 giữ Administrator đã khởi tạo' \
      "$("${new[@]}" exec -T identity-access /app/edr-identity-access admin list)" "$admin_before"
  fi
done

# Chạy binary cũ trên cùng tệp SQLite trước để kiểm tương thích Hello và Ack.
assert_equal 'Agent Phase 0 vẫn nhận Ack sau nâng cấp backend' \
  "$(UPGRADE_PHASE=phase0 "${new[@]}" run --rm --no-deps -T agent-sim kt05)" "kt05 agent_id=$agent_id batches=1 acked=3 acked_seq=6"
assert_equal 'Chưa cấp mã gỡ khi Agent chưa hỗ trợ' \
  "$(psql_admin edr_agent_management 'SELECT uninstall_secret_stored_at IS NULL FROM agent')" t
assert_equal 'Phase 1 dùng lại Agent ID đã lưu' "$("${new[@]}" run --rm -T agent-sim enroll)" "reused agent_id=$agent_id"
assert_equal 'Nâng cấp cùng bản cài nhận mã gỡ và gửi tiếp từ mốc 6' \
  "$("${new[@]}" run --rm -T agent-sim kt05)" "kt05 agent_id=$agent_id batches=1 acked=3 acked_seq=9"
assert_equal 'Agent đã xác nhận lưu mã gỡ, token cũ giữ một lượt' \
  "$(psql_admin edr_agent_management 'SELECT (uninstall_secret_stored_at IS NOT NULL)::int || $$:$$ || used_count FROM agent JOIN enrollment_token ON enrolled_with_token_id = token_id')" 1:1

"${new[@]}" up -d --build --wait --wait-timeout 120 api-gateway
cd "$root/web/console"
if [[ ! -x node_modules/.bin/playwright ]]; then npm ci; fi
npx playwright install chromium
EDR_CONSOLE_BASE_URL="$upgrade_origin" EDR_CONSOLE_TEST_SELF_SIGNED=1 \
  EDR_CONSOLE_TEST_USERNAME=upgrade-admin EDR_CONSOLE_TEST_PASSWORD="$admin_password" \
  EDR_CONSOLE_UPGRADE_AGENT_ID="$agent_id" npm run test:e2e -- --grep '12. Nâng cấp'
