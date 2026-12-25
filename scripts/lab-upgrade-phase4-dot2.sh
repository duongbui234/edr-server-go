#!/usr/bin/env bash
# Nâng cấp lab cuối Đợt 1 của Phase 4 lên code hiện tại (Đợt 2, LLD 9.3 mục 28), thay từng
# service đúng thứ tự triển khai, rồi thử đường lùi của cùng mục:
#   1. Nhóm phẳng nằm dưới nhóm gốc, nhóm trùng tên nhóm gốc được đổi đuôi, không Máy nào
#      đổi nhóm hay đổi hành vi. Agent bản cũ gửi sự kiện được sau từng bước.
#   2. Đặt lịch cho nhóm: Agent bản cũ là "chưa hỗ trợ", nâng Agent thì áp dụng được.
#   3. Đường lùi: Agent giữ lịch; Máy đăng ký vào nhóm đã xoá trong lúc lùi vẫn có trong danh
#      sách và nhận policy sau khi lên lại (mục 20.2).
#   4. Bản sao PostgreSQL chụp ở Đợt 1, trước khi có cây nhóm, vẫn khôi phục được.
#
# Biến môi trường:
#   EDR_CONSOLE_UPGRADE_PORT  cổng HTTPS của Console trên 127.0.0.1 (15443).
set -euo pipefail

project="edr-upgrade-p4d2-$$"
# Commit cuối của Đợt 1.
old_commit=fd5b7f85e21a2c9fc750575a43b58e8810bf6aac
old_phase=dot1 # Nhãn image của lab cũ.
new_phase=dot2 # Nhãn image sau nâng cấp.
# shellcheck source=scripts/lib-lab-upgrade-p3.sh
source "$(dirname "$0")/lib-lab-upgrade-p3.sh"
# shellcheck source=scripts/lib-lab-commands.sh
source "$(dirname "$0")/lib-lab-commands.sh"
lab_api="$upgrade_origin"
root_group=00000000-0000-4000-8000-000000000001
console_curl() { curl -sk --max-time 30 -H "Origin: $upgrade_origin" "$@"; }
api_get() { console_curl -b "$tmp/jar" "$upgrade_origin/api/v1$1"; }
am() { psql_admin edr_agent_management "$1"; }

# old_sends cho Agent bản cũ gửi thêm ba sự kiện và đòi đủ Ack. $1 mô tả lúc gửi.
acked=0
old_sends() {
  local got
  acked=$((acked + 3))
  got="$(old_run -e EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/upgrade-cu.db agent-sim kt05 || true)"
  assert_equal "Agent bản cũ gửi sự kiện: $1" "$got" "kt05 agent_id=$cu batches=1 acked=3 acked_seq=$acked"
}

# session_up mở phiên lâu dài cho Máy $2 bằng Agent giả lập của bản $1 (old hoặc new); phần
# còn lại là tham số "compose run".
session_up() {
  local phase="$1" name="$2"
  shift 2
  if [[ "$phase" == old ]]; then
    compose=("${old[@]}")
    UPGRADE_PHASE="$old_phase" agent_up "upgrade-$name" "$@"
  else
    compose=("${new[@]}")
    UPGRADE_PHASE="$new_phase" agent_up "upgrade-$name" "$@"
  fi
}

# groups_flat in số nhóm là con trực tiếp của nhóm gốc, và số nhóm gốc.
groups_flat() { am "SELECT count(*) FILTER (WHERE parent_id = '$root_group') || ' ' || count(*) FILTER (WHERE parent_id IS NULL) FROM agent_group WHERE deleted_at IS NULL"; }
# placement in cặp Máy và nhóm của mọi Agent, để so trước và sau.
placement() { am "SELECT string_agg(agent_id || ':' || group_id, ' ' ORDER BY agent_id) FROM agent"; }
# machine_policy in trạng thái áp dụng của bản cài $1 như API trả; rỗng khi Máy không có trong danh sách.
machine_policy() { api_get "/machines?limit=100" | jq -r --arg id "$1" '.items[] | select(.agent_id == $id) | .policy_state'; }
# group_id_of in ID của nhóm đang dùng có tên $1.
group_id_of() { am "SELECT group_id FROM agent_group WHERE name = '$1' AND deleted_at IS NULL"; }
# save_schedule lưu lịch $3 (JSON của value) cho nhóm $1 đang ở phiên bản $2, in mã HTTP.
save_schedule() {
  console_curl -b "$tmp/jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' -o /dev/null -w '%{http_code}' -X PUT \
    --data-binary "{\"expected_version\":$2,\"scan_schedule\":{\"value\":$3,\"locked\":false},\"dry_run\":false,\"confirmed_losses\":null}" \
    "$upgrade_origin/api/v1/agent-groups/$1/policy"
}

echo "Dựng lab cuối Đợt 1"
start_old_lab
"${old[@]}" --profile tools build agent-sim
for name in upgrade "Nhân sự" "Toàn tổ chức"; do
  "${old[@]}" exec -T agent-management /app/edr-agent-management group create --name "$name" >/dev/null
done
cu="$(enroll_sim cu)"   # Giữ Agent bản cũ tới cuối bài.
giu="$(enroll_sim giu)" # Nâng Agent sau khi server đã lên bản mới.
old_sends "trước khi nâng"
"$root/scripts/lab-restore.sh" backup "$tmp/dot1.dump" "${old[@]}"
flat_groups="$(am 'SELECT count(*) FROM agent_group')"
placed="$(placement)"

cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
"$tmp/scripts/lab-env.sh"
load_env
active=new # Từ đây lỗi thì in log theo cấu hình mới.
UPGRADE_PHASE="$new_phase" "${new[@]}" build
UPGRADE_PHASE="$new_phase" "${new[@]}" --profile tools build agent-sim

echo "Nâng cấp theo thứ tự triển khai của LLD 9.3 mục 28"
# 1. Agent Management.
new_job agent-management-migrate >/dev/null
new_up agent-management
assert_equal 'Mọi nhóm cũ là con trực tiếp của đúng một nhóm gốc' "$(groups_flat)" "$flat_groups 1"
assert_equal 'Nhóm trùng tên nhóm gốc được đổi đuôi' "$(am "SELECT count(*) FROM agent_group WHERE name LIKE 'Toàn tổ chức (________)'")" 1
assert_equal 'Không Máy nào đổi nhóm' "$(placement)" "$placed"
assert_equal 'Mọi nhóm có policy đích trống' \
  "$(am "SELECT count(*) || ' ' || max(octet_length(content)) FROM agent_group_policy_target")" "$((flat_groups + 1)) 0"
old_sends "sau bước 1, Agent Management mới với Gateway cũ"
# 2. Ba dịch vụ phải lên trước API Gateway.
new_job event-search-migrate >/dev/null
new_job alert-management-migrate >/dev/null
new_job identity-access-migrate >/dev/null
new_up alert-management event-search identity-access
old_sends "sau bước 2"
# 3. Agent Gateway.
new_up agent-gateway
old_sends "sau bước 3, Gateway mới"
# 4. API Gateway và Console; rồi phần còn lại của hệ thống.
new_up api-gateway
UPGRADE_PHASE="$new_phase" "${new[@]}" up -d --wait --wait-timeout 240 --remove-orphans
old_sends "sau bước 4, cả server mới"
login

group="$(group_id_of upgrade)"
session_up old giu
assert_eventually 'Agent bản cũ: chưa hỗ trợ policy' unsupported 60 machine_policy "$giu"
assert_equal 'Đặt lịch cho nhóm' "$(save_schedule "$group" 0 '{"mode":"quick","days":[1,2,3,4,5,6,7],"time":"03:00"}')" 200
assert_equal 'Đặt lịch xong, Agent bản cũ vẫn là chưa hỗ trợ' "$(machine_policy "$giu")" unsupported
# 5. Agent: cùng tệp trạng thái, tức cùng danh tính và hàng đợi.
agent_down upgrade-giu
session_up new giu
assert_eventually 'Agent lên bản mới nhận lịch và báo đã áp dụng' applied 60 machine_policy "$giu"
old_sends "sau khi có lịch"

echo "Đường lùi, theo thứ tự ngược lại"
gone="$(api_post /agent-groups '{"name":"Sẽ xoá"}' | jq -r .group_id)"
assert_equal 'Xoá nhóm trống' "$(console_curl -b "$tmp/jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' -o /dev/null -w '%{http_code}' \
  --data-binary '{"expected_revision":1}' "$upgrade_origin/api/v1/agent-groups/$gone/delete")" 204
old_up api-gateway
old_up alert-management event-search identity-access
old_up agent-gateway
old_sends "Agent Gateway đã lùi"
old_up agent-management
old_sends "Agent Management đã lùi, lược đồ vẫn mới"
# Bản cũ hiện lại nhóm đã xoá, nên có người cấp được token vào đó và một Máy đăng ký.
token="$("${old[@]}" exec -T agent-management /app/edr-agent-management token create --group "Sẽ xoá" --max-uses 1 --ttl 1h)"
lac="$(old_run -e EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/upgrade-lac.db -e EDR_AGENT_SIM_ENROLL_TOKEN="$token" agent-sim enroll)"
lac="${lac#enrolled agent_id=}"
new_up agent-management
new_up agent-gateway
new_up alert-management event-search identity-access
new_up api-gateway
assert_equal 'Lên lại: nhóm có Máy mới được khôi phục dưới nhóm gốc' "$(am "SELECT parent_id FROM agent_group WHERE group_id = '$gone' AND deleted_at IS NULL")" "$root_group"
session_up new lac
assert_eventually 'Máy đăng ký trong lúc lùi có trong danh sách và nhận policy' applied 60 machine_policy "$lac"
assert_eventually 'Agent đã nâng vẫn áp dụng đúng lịch của nhóm' applied 90 machine_policy "$giu"
old_sends "sau khi lên lại bản mới"

echo "Khôi phục bản sao chụp ở Đợt 1, chưa có cây nhóm"
restored="$(UPGRADE_PHASE="$new_phase" EDR_RESTORE_COMMANDS=cancel "$root/scripts/lab-restore.sh" restore "$tmp/dot1.dump" "${new[@]}" 2>&1)" || {
  echo "$restored" >&2
  exit 1
}
assert_equal 'Bản sao cũ: nhóm lại phẳng dưới nhóm gốc' "$(groups_flat)" "$flat_groups 1"
assert_equal 'Bản sao cũ: chưa nhóm nào có policy' "$(am 'SELECT count(*) FROM agent_group_policy')" 0
old_sends "sau khi khôi phục bản sao Đợt 1"
assert_eventually 'Agent đang giữ lịch về đúng policy trống của server' applied 90 machine_policy "$giu"
agent_down upgrade-giu
agent_down upgrade-lac
