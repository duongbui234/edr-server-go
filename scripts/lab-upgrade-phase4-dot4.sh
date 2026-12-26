#!/usr/bin/env bash
# Nâng cấp lab cuối Đợt 3 của Phase 4 lên code hiện tại (Đợt 4, LLD 9.7 mục 12), thay từng
# service đúng thứ tự triển khai, rồi thử đường lùi của cùng mục:
#   1. Agent bản cũ gửi sự kiện được sau từng bước. Nó chưa biết kiểm mã nên chưa lấy được mã
#      gỡ, và huỷ đăng ký nó thì nó vẫn dọn.
#   2. Nâng Agent: bí mật nó lưu từ bản cũ dùng được ngay, và cấp lại được.
#   3. Đường lùi: bản cài đã huỷ vẫn bị từ chối; Agent mới gỡ qua Gateway cũ thì gỡ được mà
#      không báo; tin gỡ tới lúc Agent Management đã lùi bị bỏ qua; lên lại thì hồ sơ còn nguyên.
#   4. Bản sao PostgreSQL chụp ở Đợt 3 vẫn khôi phục được.
#
# Biến môi trường:
#   EDR_CONSOLE_UPGRADE_PORT  cổng HTTPS của Console trên 127.0.0.1 (15443).
set -euo pipefail

project="edr-upgrade-p4d4-$$"
# Commit cuối của Đợt 3.
old_commit=c44e1cc848519ff9ac24c5cc38c9761e0f5785e3
old_phase=dot3 # Nhãn image của lab cũ.
new_phase=dot4 # Nhãn image sau nâng cấp.
# shellcheck source=scripts/lib-lab-upgrade-p3.sh
source "$(dirname "$0")/lib-lab-upgrade-p3.sh"
# shellcheck source=scripts/lib-lab-commands.sh
source "$(dirname "$0")/lib-lab-commands.sh"
lab_api="$upgrade_origin"
console_curl() { curl -sk --max-time 30 -H "Origin: $upgrade_origin" "$@"; }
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

# machine_of in Machine ID của bản cài $1. lifecycle_of in vòng đời của nó.
machine_of() { am "SELECT machine_id FROM agent WHERE agent_id = '$1'"; }
lifecycle_of() { am "SELECT lifecycle FROM agent WHERE agent_id = '$1'"; }
# installation in giá trị của biểu thức jq $2 trên bản cài $1, đọc ở chi tiết Máy qua API.
installation() {
  console_curl -b "$tmp/jar" "$lab_api/api/v1/machines/$(machine_of "$1")" | jq -r --arg id "$1" ".installations[] | select(.agent_id == \$id) | $2"
}
# act gọi thao tác vòng đời $2 cho bản cài $1 với lý do $3 và in giá trị jq $4 của phản hồi.
act() { lifecycle_send "$tmp/jar" "$csrf" "$(machine_of "$1")" "$1" "$2" "$3" | jq -r "$4"; }
# code_for lấy một mã gỡ cho bản cài $1.
code_for() { uninstall_code "$tmp/jar" "$csrf" "$(machine_of "$1")" "$1" "bài nâng cấp"; }
# closed_with in lý do server đóng phiên khi Agent bản cũ của Máy $1 nối vào; rỗng khi nối được.
closed_with() {
  { old_run -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/upgrade-$1.db" agent-sim hello 2>&1 || true; } |
    sed -nE 's/.*(CERT_REVOKED|UNENROLLED).*/\1/p' | head -1
}
# disk_state in giá trị jq $2 của tình trạng bản cài trên đĩa Máy $1, bằng Agent bản mới.
disk_state() { with_phase new install_state "upgrade-$1" | jq -r "$2"; }

echo "Dựng lab cuối Đợt 3"
start_old_lab
"${old[@]}" --profile tools build agent-sim
"${old[@]}" exec -T agent-management /app/edr-agent-management group create --name upgrade >/dev/null
cu="$(enroll_sim cu)"     # Giữ Agent bản cũ tới cuối bài.
huy="$(enroll_sim huy)"   # Agent bản cũ, bị huỷ đăng ký sau khi server đã lên.
giu="$(enroll_sim giu)"   # Nâng Agent, cấp lại bí mật, gỡ ở cuối bài.
lui="$(enroll_sim lui)"   # Nâng Agent, gỡ lúc Agent Gateway đã lùi.
mat="$(enroll_sim mat)"   # Nâng Agent, tin gỡ tới lúc Agent Management đã lùi.
login
for name in huy giu lui mat; do with_phase old agent_up "upgrade-$name"; done
secrets_stored() { am "SELECT count(*) FROM agent WHERE uninstall_secret_stored_at IS NOT NULL"; }
assert_eventually 'Bốn Agent Đợt 3 đã lưu bí mật mã gỡ' 4 60 secrets_stored
old_sends "trước khi nâng"
"$root/scripts/lab-restore.sh" backup "$tmp/dot3.dump" "${old[@]}"

cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
"$tmp/scripts/lab-env.sh"
load_env
active=new # Từ đây lỗi thì in log theo cấu hình mới.
UPGRADE_PHASE="$new_phase" "${new[@]}" build
UPGRADE_PHASE="$new_phase" "${new[@]}" --profile tools build agent-sim

# server_up nâng mọi service của server theo thứ tự ở LLD 9.7 mục 12; $1 nói lượt nào.
server_up() {
  # 1. Event normalize: hiểu tin gỡ trước khi Agent gửi.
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

echo "Nâng cấp theo thứ tự triển khai của LLD 9.7 mục 12"
server_up "lượt đầu"
UPGRADE_PHASE="$new_phase" "${new[@]}" up -d --wait --wait-timeout 240 --remove-orphans
login
assert_equal 'Không bản cài nào đổi vòng đời' "$(am "SELECT string_agg(DISTINCT lifecycle::text, ' ') FROM agent")" active
assert_equal 'Agent Đợt 3 chưa biết kiểm mã' "$(installation "$giu" .uninstall.code_availability)" unsupported
# "code" vừa là mã lỗi vừa là mã gỡ: cấp nhầm thì chỉ in là đã cấp, không in mã ra log.
assert_equal 'Lấy mã cho nó bị từ chối, nói vì sao' "$(act "$giu" uninstall-codes "thử" 'if .expires_at then "đã cấp mã" else .code end')" AGENT_UNSUPPORTED
assert_equal 'Huỷ đăng ký Agent Đợt 3 đang online' "$(act "$huy" unenroll "thôi dùng" .existing)" false
# Agent Đợt 3 dừng hẳn khi nghe UNENROLLED, nhưng không ghi nhớ: chạy lại thì nó hỏi server lần nữa.
ended_container() { docker inspect -f '{{.State.Status}}' "$project-upgrade-huy"; }
assert_eventually 'Agent Đợt 3 nghe bản cài đã kết thúc và dừng' exited 60 ended_container
agent_down upgrade-huy

# 5. Agent: cùng tệp trạng thái, tức cùng danh tính, hàng đợi và bí mật mã gỡ.
for name in giu lui mat; do
  agent_down "upgrade-$name"
  with_phase new agent_up "upgrade-$name"
done
for agent in "$giu" "$lui" "$mat"; do
  assert_eventually 'Agent lên bản mới thì lấy được mã theo bí mật cũ' available 60 installation "$agent" .uninstall.code_availability
done
old_code="$(code_for "$giu")"
assert_equal 'Cấp lại bí mật' "$(act "$giu" uninstall-secret/rotate "nghi lộ" .existing)" false
assert_eventually 'Agent nhận bí mật mới giữa phiên' null 90 installation "$giu" .uninstall.rotation
assert_eventually 'Agent chỉ còn giữ bí mật mới' 1 60 disk_state giu '.secret_versions | length'
assert_equal 'Mã theo bí mật cũ không gỡ được nữa' "$(with_phase new sim_uninstall upgrade-giu "$old_code" || true)" "Mã không đúng cho Máy này"
mat_code="$(code_for "$mat")"
lui_code="$(code_for "$lui")"
old_sends "sau khi nâng ba Agent"

echo "Đường lùi, theo thứ tự ngược lại"
old_up api-gateway
old_up agent-gateway
old_sends "Agent Gateway đã lùi"
# Agent mới mở lại phiên với Gateway cũ. Gateway không nói nhận được tin gỡ nên Agent không gửi, nhưng mã vẫn gỡ được.
assert_equal 'Gỡ qua Gateway cũ: gỡ được, không báo' "$(with_phase new sim_uninstall upgrade-lui "$lui_code" || true)" "uninstalled agent_id=$lui report=old-gateway"
agent_down upgrade-lui
assert_equal 'Server không tự suy ra là đã gỡ' "$(lifecycle_of "$lui")" active
new_up agent-gateway
# Agent Management bản cũ với Gateway mới: tin gỡ được nhận và Ack, nhưng consumer bản cũ không hiểu.
old_up agent-management
old_sends "Agent Management đã lùi, lược đồ vẫn mới"
# Agent Management bản cũ trả CERT_REVOKED, nhưng Gateway mới có thể đóng phiên trước bằng danh sách thu hồi nó đã nạp.
assert_equal 'Bản cũ vẫn từ chối bản cài đã huỷ' "$(closed_with huy | sed 's/UNENROLLED/CERT_REVOKED/')" CERT_REVOKED
assert_equal 'Gỡ lúc Agent Management đã lùi: Agent nhận Ack' "$(with_phase new sim_uninstall upgrade-mat "$mat_code" || true)" "uninstalled agent_id=$mat report=acked"
agent_down upgrade-mat
old_up agent-gateway
old_up identity-access event-search
old_up event-normalize
old_sends "cả server đã lùi, lược đồ vẫn mới"

server_up "lên lại"
login
assert_equal 'Lên lại: lần huỷ đăng ký còn nguyên lý do' "$(installation "$huy" .unenrollment.reason)" "thôi dùng"
assert_equal 'Lên lại: hồ sơ mã đã cấp còn nguyên' "$(installation "$giu" .uninstall.last_code.status)" superseded
# Bảng đường lùi của LLD 9.7 mục 12: tin gỡ tới lúc lùi bị bỏ qua, người vận hành huỷ đăng ký bằng tay.
assert_equal 'Lên lại: tin gỡ tới lúc lùi đã bị bỏ qua' "$(lifecycle_of "$mat")" active
for agent in "$mat" "$lui"; do
  assert_equal 'Huỷ đăng ký bằng tay Máy đã gỡ mà server không biết' "$(act "$agent" unenroll "đã gỡ lúc lùi bản" .existing)" false
done
assert_eventually 'Lên lại: Agent mới vẫn lấy được mã' available 120 installation "$giu" .uninstall.code_availability
old_sends "sau khi lên lại bản mới"

echo "Khôi phục bản sao chụp ở Đợt 3, chưa có hồ sơ huỷ, mã hay gỡ"
restored="$(UPGRADE_PHASE="$new_phase" EDR_RESTORE_COMMANDS=cancel "$root/scripts/lab-restore.sh" restore "$tmp/dot3.dump" "${new[@]}" 2>&1)" || {
  echo "$restored" >&2
  exit 1
}
old_sends "sau khi khôi phục bản sao Đợt 3"
# Tin gỡ bị bỏ qua lúc lùi còn trên topic, và consumer đọc lại từ đầu.
assert_eventually 'Tin gỡ bị bỏ qua lúc lùi được đọc lại' uninstalled 120 lifecycle_of "$mat"
assert_eventually 'Mã mất hồ sơ là chưa đối chiếu được' unverified 30 installation "$mat" .uninstall.verdict
assert_eventually 'Agent đã bỏ bí mật của bản sao thì báo mất' lost 120 installation "$giu" .uninstall.code_availability
assert_equal 'Cấp lại lần nữa' "$(act "$giu" uninstall-secret/rotate "database vừa khôi phục" .existing)" false
assert_eventually 'Agent nhận bí mật mới' available 90 installation "$giu" .uninstall.code_availability
gone="$(with_phase new sim_uninstall upgrade-giu "$(code_for "$giu")" || true)"
assert_equal 'Mã mới gỡ được Máy' "${gone% report=*}" "uninstalled agent_id=$giu"
assert_eventually 'Server hiện Đã gỡ bằng đúng mã' "uninstalled valid" 60 installation "$giu" '"\(.lifecycle) \(.uninstall.verdict)"'
agent_down upgrade-giu
echo "Nâng cấp và lùi giữa Đợt 3 và Đợt 4 đạt"
