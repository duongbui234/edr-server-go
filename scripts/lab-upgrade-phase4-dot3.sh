#!/usr/bin/env bash
# Nâng cấp lab cuối Đợt 2 của Phase 4 lên code hiện tại (Đợt 3, LLD 9.4 mục 12), thay từng
# service đúng thứ tự triển khai, rồi thử đường lùi của cùng mục:
#   1. Lịch quét đang có không đổi, không Máy nào đổi trạng thái áp dụng (Đ8). Agent bản cũ gửi
#      sự kiện được sau từng bước, và sự kiện cách ly thiếu đường dẫn của nó vẫn hiện.
#   2. Đặt loại trừ và chặn: Agent bản cũ là "chưa hỗ trợ", nâng Agent thì áp dụng được.
#   3. Đường lùi: Agent mới với Agent Gateway cũ vẫn gửi được sự kiện bảo vệ (mục 8.1). Agent
#      Management cũ lưu lịch và tạo nhóm; lên lại thì danh sách còn nguyên (mục 4.4).
#   4. Bản sao PostgreSQL chụp ở Đợt 2 vẫn khôi phục được.
#
# Biến môi trường:
#   EDR_CONSOLE_UPGRADE_PORT  cổng HTTPS của Console trên 127.0.0.1 (15443).
set -euo pipefail

project="edr-upgrade-p4d3-$$"
# Commit cuối của Đợt 2.
old_commit=7b358c3482a87ea392003398e4c9ea8d859eaf87
old_phase=dot2 # Nhãn image của lab cũ.
new_phase=dot3 # Nhãn image sau nâng cấp.
# shellcheck source=scripts/lib-lab-upgrade-p3.sh
source "$(dirname "$0")/lib-lab-upgrade-p3.sh"
# shellcheck source=scripts/lib-lab-commands.sh
source "$(dirname "$0")/lib-lab-commands.sh"
lab_api="$upgrade_origin"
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

# with_phase chạy lệnh $2 trở đi với cấu hình và image của bản $1 (old hoặc new), cho các hàm
# dùng biến compose trong lib-lab-commands.sh.
with_phase() {
  local phase="$1"
  shift
  if [[ "$phase" == old ]]; then
    compose=("${old[@]}")
    UPGRADE_PHASE="$old_phase" "$@"
  else
    compose=("${new[@]}")
    UPGRADE_PHASE="$new_phase" "$@"
  fi
}

# schedule_of in chuỗi băm lịch đích của nhóm $1 và giờ nó đổi, để so trước và sau.
schedule_of() { am "SELECT encode(digest, 'hex') || ' ' || changed_at FROM agent_group_policy_target WHERE group_id = '$1' AND section = 'scan_schedule'"; }
# lists_of in số mục riêng của nhóm $1 ở hai danh sách, như trang Nhóm nhận; "null" khi phản hồi thiếu danh sách.
lists_of() { api_get "/agent-groups/$1/policy" | jq -r '[.scan_exclusions.entries, .app_blocks.entries | if type == "array" then length else "null" end | tostring] | join(" ")'; }
# policy_version_of in phiên bản policy hiện hành của nhóm $1.
policy_version_of() { api_get "/agent-groups/$1/policy" | jq -r .version; }
# quarantined in tên, chỗ cũ và mã băm của các tệp đang cách ly trên bản cài $1.
quarantined() { quarantine_of "$tmp/jar" "$1" | jq -r '[.items[] | "\(.file_name) \(.path) \(.sha256 != null)"] | sort | join("|")'; }
# command_state in trạng thái của lệnh $1.
command_state() { command_get "$tmp/jar" "$1" | jq -r .state; }

echo "Dựng lab cuối Đợt 2"
start_old_lab
"${old[@]}" --profile tools build agent-sim
"${old[@]}" exec -T agent-management /app/edr-agent-management group create --name upgrade >/dev/null
cu="$(enroll_sim cu)"   # Giữ Agent bản cũ tới cuối bài.
bv="$(enroll_sim bv)"   # Agent bản cũ gửi lịch sử bảo vệ sau khi server đã lên.
giu="$(enroll_sim giu)" # Nâng Agent sau khi server đã lên bản mới.
login
group="$(am "SELECT group_id FROM agent_group WHERE name = 'upgrade'")"
assert_equal 'Đặt lịch quét ở Đợt 2' "$(save_schedule "$tmp/jar" "$csrf" "$group" 0 '{"mode":"quick","days":[1,2,3,4,5,6,7],"time":"03:00"}')" 200
with_phase old agent_up upgrade-giu
assert_eventually 'Agent Đợt 2 đã áp dụng lịch' applied 60 machine_policy "$tmp/jar" "$giu"
old_sends "trước khi nâng"
"$root/scripts/lab-restore.sh" backup "$tmp/dot2.dump" "${old[@]}"
scheduled="$(schedule_of "$group")"

cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
"$tmp/scripts/lab-env.sh"
load_env
active=new # Từ đây lỗi thì in log theo cấu hình mới.
UPGRADE_PHASE="$new_phase" "${new[@]}" build
UPGRADE_PHASE="$new_phase" "${new[@]}" --profile tools build agent-sim

# server_up nâng mọi service của server theo thứ tự ở LLD 9.4 mục 12; $1 nói lượt nào.
server_up() {
  # 1. Event normalize: hiểu bản kê và lần chạy bị chặn trước khi Agent gửi.
  new_up event-normalize
  old_sends "$1, Event normalize mới"
  # 2. Agent Management, Identity & Access, Event Search.
  new_job agent-management-migrate >/dev/null
  new_job identity-access-migrate >/dev/null
  new_job event-search-migrate >/dev/null
  new_up agent-management
  new_up identity-access event-search
  old_sends "$1, Agent Management mới với Gateway cũ"
  # 3. Agent Gateway.
  new_up agent-gateway
  old_sends "$1, Gateway mới"
  # 4. API Gateway và Console.
  new_up api-gateway
}

echo "Nâng cấp theo thứ tự triển khai của LLD 9.4 mục 12"
server_up "lượt đầu"
UPGRADE_PHASE="$new_phase" "${new[@]}" up -d --wait --wait-timeout 240 --remove-orphans
login
assert_equal 'Lịch quét của nhóm không đổi' "$(schedule_of "$group")" "$scheduled"
assert_eventually 'Agent Đợt 2 vẫn là đã áp dụng khi hai danh sách còn trống' applied 90 machine_policy "$tmp/jar" "$giu"
assert_equal 'Agent Đợt 2 không phải nhận lại lịch' "$(docker logs "$project-upgrade-giu" 2>/dev/null | grep -c '^policy .* result=applied ')" 1
assert_equal 'Chưa nhóm nào có danh sách' "$(lists_of "$group")" "0 0"
sent="$(old_run -e EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/upgrade-bv.db agent-sim protection || true)"
assert_equal 'Agent bản cũ gửi lịch sử bảo vệ được Ack' "${sent##* }" scan_acked=3
assert_eventually 'Tệp cách ly của Agent bản cũ hiện ra, thiếu chỗ cũ và mã băm' "a.txt null false" 60 quarantined "$bv"
assert_equal 'Đặt loại trừ và chặn cho nhóm' "$(save_lists "$tmp/jar" "$csrf" "$group" 1 \
  '[{"kind":"folder","value":"D:\\SaoLuu","note":"sao lưu đêm"}]' '[{"kind":"file","value":"C:\\CongCu\\psexec.exe","note":"cấm"}]')" 200
assert_eventually 'Có mục rồi thì Agent Đợt 2 là chưa hỗ trợ' unsupported 60 machine_policy "$tmp/jar" "$giu"
# 5. Agent: cùng tệp trạng thái, tức cùng danh tính và hàng đợi.
agent_down upgrade-giu
with_phase new put_file upgrade-giu 'C:\KeToan\bin\hoadon.dll' "hoa don $project" LabTrojan >/dev/null
with_phase new agent_up upgrade-giu
assert_eventually 'Agent lên bản mới áp dụng cả bốn mục' applied 60 machine_policy "$tmp/jar" "$giu"
scan="$(scan_one "$tmp/jar" "$csrf" "$giu")"
assert_eventually 'Quét xong' succeeded 60 command_state "$scan"
assert_eventually 'Agent mới gửi đủ chỗ cũ và mã băm' 'hoadon.dll C:\KeToan\bin\hoadon.dll true' 60 quarantined "$giu"
old_sends "sau khi có danh sách"

echo "Đường lùi, theo thứ tự ngược lại"
old_up api-gateway
old_up agent-gateway
old_sends "Agent Gateway đã lùi"
# Agent mới mở lại phiên với Gateway cũ: tới lúc gửi bản kê, nhưng Gateway không nói nhận được nên
# Agent không gửi, và luồng SCAN vẫn chạy.
agent_down upgrade-giu
with_phase new agent_up upgrade-giu
assert_eventually 'Agent mới mở phiên với Gateway cũ' applied 90 machine_policy "$tmp/jar" "$giu"
scan="$(scan_one "$tmp/jar" "$csrf" "$giu")"
assert_eventually 'Quét với Gateway cũ xong' succeeded 60 command_state "$scan"
assert_eventually 'Báo cáo quét vẫn tới: luồng SCAN không đứng' "$scan" 60 \
  am "SELECT command_id FROM agent_last_scan WHERE agent_id = '$giu'"
old_up agent-management
old_up identity-access event-search
old_up event-normalize
# Phiên đăng nhập nằm trong PostgreSQL nên sống qua các lần thay service. Đăng nhập lại mỗi lượt thì
# chạm trần ba phiên của một tài khoản.
old_sends "cả server đã lùi, lược đồ vẫn mới"
assert_equal 'Bản cũ lưu lịch mới cho nhóm đang có danh sách' "$(save_schedule "$tmp/jar" "$csrf" "$group" 2 '{"mode":"full","days":[7],"time":"02:00"}')" 200
later="$(api_post /agent-groups '{"name":"Lúc lùi"}' | jq -r .group_id)"

server_up "lên lại"
assert_equal 'Lên lại: danh sách còn nguyên dù bản cũ đã lưu lịch' "$(lists_of "$group")" "1 1"
assert_equal 'Lên lại: lịch là bản vừa lưu' "$(policy_version_of "$group")" 3
assert_equal 'Lên lại: nhóm tạo lúc lùi có đủ policy đích của hai danh sách' \
  "$(am "SELECT count(*) FROM agent_group_list_target WHERE group_id = '$later'")" 2
assert_eventually 'Lên lại: Agent áp dụng cả bốn mục' applied 120 machine_policy "$tmp/jar" "$giu"
assert_equal 'Lên lại: danh sách tệp cách ly còn nguyên' "$(quarantined "$giu")" 'hoadon.dll C:\KeToan\bin\hoadon.dll true'
old_sends "sau khi lên lại bản mới"

echo "Khôi phục bản sao chụp ở Đợt 2, chưa có danh sách nào"
restored="$(UPGRADE_PHASE="$new_phase" EDR_RESTORE_COMMANDS=cancel "$root/scripts/lab-restore.sh" restore "$tmp/dot2.dump" "${new[@]}" 2>&1)" || {
  echo "$restored" >&2
  exit 1
}
assert_equal 'Bản sao cũ: chưa nhóm nào có danh sách' "$(am 'SELECT count(*) FROM agent_group_policy_list')" 0
old_sends "sau khi khôi phục bản sao Đợt 2"
assert_eventually 'Agent đang giữ danh sách về đúng bản trống của server' applied 120 machine_policy "$tmp/jar" "$giu"
assert_eventually 'Tệp cách ly hiện lại nhờ sự kiện và bản kê' 'hoadon.dll C:\KeToan\bin\hoadon.dll true' 120 quarantined "$giu"
agent_down upgrade-giu
echo "Nâng cấp và lùi giữa Đợt 2 và Đợt 3 đạt"
