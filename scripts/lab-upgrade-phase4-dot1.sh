#!/usr/bin/env bash
# Nâng cấp thẳng lab cuối Phase 3 có dữ liệu lên code hiện tại, tức cả Phase 4 trong một lần
# (LLD 9.3 mục 11, ticket 40), thay từng service đúng thứ tự triển khai, rồi thử đường lùi:
#   1. Agent bản cũ gửi sự kiện được sau từng bước, cả lúc nâng lẫn lúc lùi, và bị từ
#      chối đúng lý do khi có người bấm quét nó.
#   2. Máy nâng Agent lên bản mới thì giữ danh tính và quét được theo lệnh.
#   3. Bản sao PostgreSQL chụp ở Phase 3, trước khi có bảng lệnh, vẫn khôi phục được.
#   4. Đường lùi: Agent giữ kết quả quét khi Gateway và Agent Management đã lùi, và kết
#      quả tới khi hai service lên lại.
#   5. Nhóm nằm dưới nhóm gốc, không Máy nào đổi nhóm hay vòng đời. Luật giữ chế độ, cảnh báo cũ
#      còn nguyên và luật certutil vẫn ra cảnh báo cho sự kiện mới.
#   6. Bí mật mã gỡ Agent lưu từ Phase 3 lấy được mã và gỡ được Máy sau khi nâng Agent.
#
# Biến môi trường:
#   EDR_CONSOLE_UPGRADE_PORT  cổng HTTPS của Console trên 127.0.0.1 (15443).
set -euo pipefail

project="edr-upgrade-p4d1-$$"
# Commit cuối của Phase 3 có đổi mã, trước mọi thay đổi code của Phase 4.
old_commit=c7914335dbab3ebaa81fd805c3fe043f26895bbe
old_phase=p3  # Nhãn image của lab cũ.
new_phase=new # Nhãn image sau nâng cấp.
# shellcheck source=scripts/lib-lab-upgrade-p3.sh
source "$(dirname "$0")/lib-lab-upgrade-p3.sh"
# shellcheck source=scripts/lib-lab-commands.sh
source "$(dirname "$0")/lib-lab-commands.sh"
lab_api="$upgrade_origin"
console_curl() { curl -sk --max-time 30 -H "Origin: $upgrade_origin" "$@"; }

# old_sends cho Agent bản cũ gửi thêm ba sự kiện và đòi đủ Ack. $1 mô tả lúc gửi.
acked=0
old_sends() {
  local got
  acked=$((acked + 3))
  got="$(old_run -e EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/upgrade-cu.db agent-sim kt05 || true)"
  assert_equal "Agent bản cũ gửi sự kiện: $1" "$got" "kt05 agent_id=$cu batches=1 acked=3 acked_seq=$acked"
}

# session_up mở phiên lâu dài cho Máy $2 bằng Agent giả lập của bản $1 (old hoặc new);
# phần còn lại là tham số "compose run".
session_up() {
  local phase="$1" name="$2"
  shift 2
  if [[ "$phase" == old ]]; then compose=("${old[@]}"); else compose=("${new[@]}"); fi
  if [[ "$phase" == old ]]; then phase="$old_phase"; else phase="$new_phase"; fi
  UPGRADE_PHASE="$phase" agent_up "upgrade-$name" "$@"
}

# scannable in t khi server biết bản cài $1 nhận được lệnh. command_state in trạng thái
# của lệnh $1. online in số Máy đang online.
scannable() { psql_admin edr_agent_management "SELECT supported_commands <> '{}' FROM agent WHERE agent_id = '$1'"; }
command_state() { psql_admin edr_agent_management "SELECT state FROM agent_command WHERE command_id = '$1'"; }
online() { console_curl -b "$tmp/jar" "$upgrade_origin/api/v1/machines?connection=online" | grep -o '"machine_id"' | wc -l; }

# scan ra lệnh quét bản cài $1 qua API và in "kết quả mã_lệnh" của nó.
scan() { scan_agents "$tmp/jar" "$csrf" "" "$1" | jq -r '.targets[0] | "\(.result) \(.command_id // "-")"'; }

# placement in bản cài, nhóm và vòng đời của mọi Máy. rule_modes in chế độ của mọi luật. Để so trước và sau.
placement() { psql_admin edr_agent_management "SELECT string_agg(agent_id || ':' || group_id || ':' || lifecycle, ' ' ORDER BY agent_id) FROM agent"; }
rule_modes() { psql_admin edr_detection_engine "SELECT string_agg(rule_id || ':' || source || ':' || mode, ' ' ORDER BY rule_id) FROM rule"; }
# certutil_alert in tên và số lần của cảnh báo certutil về bản cài $1. Ba lần certutil trong một lô là một cảnh báo.
certutil_alert() {
  psql_admin edr_alert_management "SELECT title || ':' || event_count FROM alert WHERE entity_value = '$1' AND rule_id = '6f1c2b7e-0d5a-4e39-9b64-2c8d71a5e301'"
}
# certutil_run cho Agent bản cũ của Máy $1 gửi chuỗi explorer → Word → cmd → certutil.
certutil_run() { old_run -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/upgrade-$1.db" agent-sim certutil >/dev/null; }

echo "Dựng lab cuối Phase 3"
start_old_lab
"${old[@]}" --profile tools build agent-sim
"${old[@]}" exec -T agent-management /app/edr-agent-management group create --name upgrade >/dev/null
cu="$(enroll_sim cu)"   # Giữ Agent bản cũ tới cuối bài.
giu="$(enroll_sim giu)" # Nâng Agent sau khi server đã lên bản mới.
truoc="$(enroll_sim truoc)" # Có cảnh báo certutil từ Phase 3.
sau="$(enroll_sim sau)"     # Chạy certutil sau khi nâng.
old_sends "trước khi nâng"
certutil_run truoc
certutil_known() { [[ -n "$(certutil_alert "$truoc")" ]] && echo có; }
assert_eventually 'Phase 3 có một cảnh báo certutil' có 90 certutil_known
old_alert="$(certutil_alert "$truoc")"
old_placement="$(placement)"
old_rules="$(rule_modes)"
"$root/scripts/lab-restore.sh" backup "$tmp/p3.dump" "${old[@]}"

cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
"$tmp/scripts/lab-env.sh"
load_env
active=new # Từ đây lỗi thì in log theo cấu hình mới.
UPGRADE_PHASE="$new_phase" "${new[@]}" build
UPGRADE_PHASE="$new_phase" "${new[@]}" --profile tools build agent-sim

echo "Nâng cấp theo thứ tự triển khai của LLD 9.3 mục 11"
# 1. Topic, quyền Redpanda và hạn giao dịch của role runtime.
new_job redpanda-config >/dev/null
new_job postgres-provision >/dev/null
old_sends "sau bước 1, topic và quyền"
# 2. Agent Management và Event normalize.
new_job agent-management-migrate >/dev/null
new_up agent-management event-normalize
old_sends "sau bước 2, Agent Management mới với Gateway cũ"
# 3. Agent Gateway.
new_up agent-gateway
old_sends "sau bước 3, Gateway mới"
# 4. Identity & Access, API Gateway và Console; rồi phần còn lại của hệ thống.
new_job identity-access-migrate >/dev/null
new_up identity-access
new_up api-gateway
UPGRADE_PHASE="$new_phase" "${new[@]}" up -d --wait --wait-timeout 240 --remove-orphans
old_sends "sau bước 4, cả server mới"
login
assert_equal 'Không Máy nào đổi nhóm hay vòng đời' "$(placement)" "$old_placement"
assert_equal 'Mọi nhóm cũ nằm ngay dưới nhóm gốc' "$(psql_admin edr_agent_management \
  "SELECT count(*) FROM agent_group WHERE parent_id IS DISTINCT FROM '00000000-0000-4000-8000-000000000001' AND parent_id IS NOT NULL")" 0
assert_equal 'Nhóm upgrade vẫn dùng được' "$(psql_admin edr_agent_management \
  "SELECT parent_id FROM agent_group WHERE name = 'upgrade' AND deleted_at IS NULL")" 00000000-0000-4000-8000-000000000001
assert_equal 'Mọi luật giữ nguyên chế độ' "$(rule_modes)" "$old_rules"
assert_equal 'Cảnh báo của Phase 3 còn nguyên' "$(certutil_alert "$truoc")" "$old_alert"
certutil_run sau
assert_eventually 'Luật certutil vẫn ra cảnh báo sau khi nâng' "$old_alert" 90 certutil_alert "$sau"
# Agent giả lập của Phase 3 chỉ giữ một phiên rồi thoát khi mất kết nối, nên mở phiên sau
# khi không còn service nào phải thay.
session_up old giu
assert_eventually 'Agent bản cũ giữ được phiên với server mới' 1 60 online
assert_equal 'Quét Máy có Agent bản cũ: chưa hỗ trợ' "$(scan "$giu")" "unsupported -"
# 5. Agent: cùng tệp trạng thái, tức cùng danh tính và hàng đợi.
agent_down upgrade-giu
session_up new giu
assert_eventually 'Agent lên bản mới khai nhận lệnh, giữ danh tính' t 60 scannable "$giu"
read -r result command <<<"$(scan "$giu")"
assert_equal 'Quét Máy vừa nâng Agent' "$result" created
assert_eventually 'Lệnh quét chạy xong' succeeded 60 command_state "$command"

echo "Khôi phục bản sao chụp ở Phase 3, chưa có bảng lệnh"
restored="$(UPGRADE_PHASE="$new_phase" EDR_RESTORE_COMMANDS=cancel "$root/scripts/lab-restore.sh" restore "$tmp/p3.dump" "${new[@]}" 2>&1)" || {
  echo "$restored" >&2
  exit 1
}
assert_equal 'Bảng lệnh có lại sau migration, chưa có lệnh nào' "$(psql_admin edr_agent_management 'SELECT count(*) FROM agent_command')" 0
old_sends "sau khi khôi phục bản sao Phase 3"
assert_eventually 'Agent bản mới nối lại và khai nhận lệnh' t 90 scannable "$giu"
read -r result command <<<"$(scan "$giu")"
assert_eventually 'Lệnh tạo sau khi khôi phục chạy xong' succeeded 60 command_state "$command"

echo "Đường lùi, theo thứ tự ngược lại"
agent_down upgrade-giu
scan_seconds=120 # Dài hơn hai bước lùi Agent Gateway, để kết quả chỉ có sau khi Gateway đã lùi.
session_up new giu -e EDR_AGENT_SIM_SCAN_DURATION="${scan_seconds}s"
read -r result command <<<"$(scan "$giu")"
scan_started=$SECONDS
assert_eventually 'Một lệnh đang chạy lúc bắt đầu lùi' running 60 command_state "$command"
old_up api-gateway
old_up identity-access
old_up agent-gateway
old_sends "Agent Gateway đã lùi"
old_up event-normalize agent-management
old_sends "Agent Management đã lùi, lược đồ vẫn mới"
# Chờ lần quét chắc chắn đã xong; Agent giữ kết quả.
while ((SECONDS < scan_started + scan_seconds + 5)); do sleep 1; done
assert_equal 'Bản cũ không áp kết quả lệnh' "$(command_state "$command")" running
new_up event-normalize agent-management
new_up agent-gateway
new_up identity-access
new_up api-gateway
assert_eventually 'Lên lại bản mới: kết quả Agent đã giữ tới nơi' succeeded 90 command_state "$command"
old_sends "sau khi lên lại bản mới"
agent_down upgrade-giu

echo "Gỡ Máy bằng bí mật mã gỡ đã lưu từ Phase 3"
login
session_up new giu
giu_machine="$(psql_admin edr_agent_management "SELECT machine_id FROM agent WHERE agent_id = '$giu'")"
code_ready() { installation_is "$tmp/jar" "$giu_machine" "$giu" '.uninstall.code_availability == "available"' && echo có; }
assert_eventually 'Lấy được mã gỡ theo bí mật cũ' có 60 code_ready
code="$(uninstall_code "$tmp/jar" "$csrf" "$giu_machine" "$giu" "hết dùng")"
compose=("${new[@]}")
gone="$(UPGRADE_PHASE="$new_phase" sim_uninstall upgrade-giu "$code" || true)"
assert_equal 'Mã gỡ được Máy đăng ký từ Phase 3' "${gone% report=*}" "uninstalled agent_id=$giu"
lifecycle() { psql_admin edr_agent_management "SELECT lifecycle FROM agent WHERE agent_id = '$giu'"; }
assert_eventually 'Server hiện Đã gỡ' uninstalled 60 lifecycle
agent_down upgrade-giu
echo "Nâng cấp và lùi giữa Phase 3 và bản hiện tại đạt"
