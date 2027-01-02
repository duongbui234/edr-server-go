#!/usr/bin/env bash
# Nâng cấp thẳng lab cuối Phase 4 có dữ liệu lên cuối Phase 5 (đủ SIEM, email và nguồn IoC), theo thứ tự gộp ở LLD
# 06.22 mục 44.2, rồi thử đường lùi của cùng mục. Hai bài dot1 và dot2 đi từng đợt; bài này là đường mà một hệ thống
# đang chạy bản Phase 4 sẽ đi:
#   1. Sau nâng cấp, cả ba loại kết nối đều chưa khai; luật, cảnh báo và danh sách IoC cũ còn nguyên và vẫn chạy.
#   2. Khai nguồn IoC, kéo thử, bật: tệp đã chạy từ trước ra cảnh báo mang tên nguồn.
#   3. Đường lùi: tắt nguồn trước, hạ từng service theo thứ tự ngược, không chạy "goose down". Bản cũ coi danh sách của
#      nguồn là danh sách thường nên IoC đã nhận vẫn được đối chiếu.
#   4. Lên lại: cấu hình nguồn còn nguyên, bật lại thì nguồn kéo tiếp.
# Agent không đổi trong Phase 5, nên Agent giả lập của bản cũ đóng vai cả đội Máy từ đầu tới cuối.
#
# Biến môi trường:
#   EDR_CONSOLE_UPGRADE_PORT  cổng HTTPS của Console trên 127.0.0.1 (15443).
set -euo pipefail

project="edr-upgrade-p5d3-$$"
# Commit cuối của Phase 4 trên main, như bài dot1.
old_commit=be4e9927d1ebb7e052532e16b840a721fbea8993
old_phase=p4   # Nhãn image của lab cũ.
new_phase=p5d3 # Nhãn image sau nâng cấp.
# shellcheck source=scripts/lib-lab-upgrade-p3.sh
source "$(dirname "$0")/lib-lab-upgrade-p3.sh"

# Service mà lab cũ chưa có thì tệp override của thư viện không đổi tên image cho: không khai riêng thì bài thử ghi đè
# image :dev của lab làm việc và không dọn nó. Tệp này chỉ đi với compose mới.
printf 'services:\n' >"$tmp/override-new.yaml"
for name in integration-service integration-service-migrate integration-key-init taxii-server update-service update-service-migrate; do
  image=edr-integration-service
  if [[ "$name" == update-service* ]]; then image=edr-update-service; fi
  if [[ "$name" == taxii-server ]]; then image=edr-taxii-sim; fi
  # shellcheck disable=SC2016 # Compose thay biến, không phải bash.
  printf '  %s:\n    image: ${UPGRADE_IMAGE_PREFIX}/%s:${UPGRADE_PHASE}\n' "$name" "$image"
done >>"$tmp/override-new.yaml"
new+=(-f "$tmp/override-new.yaml")

certutil_rule="6f1c2b7e-0d5a-4e39-9b64-2c8d71a5e301" # Luật mẫu certutil, ID cố định.
source_name="Nguồn sau nâng cấp"                     # Cũng là tên danh sách IoC của nguồn.

# console_curl gọi API Gateway như trình duyệt cùng origin (-k: chứng chỉ tự ký của lab).
console_curl() { curl -sk --max-time 30 -H "Origin: $upgrade_origin" "$@"; }
# api in thân của GET $1 bằng phiên đang giữ.
api() { console_curl -b "$tmp/jar" "$upgrade_origin/api/v1$1"; }

# Phần mà lib-lab-ioc.sh cần. Bài này không gọi source_pull nên không khai integration_sql.
compose=("${new[@]}") jar="$tmp/jar" lab_api="$upgrade_origin" taxii_ca="$tmp/deploy/compose/taxii-tls/ca.crt"
# shellcheck source=scripts/lib-lab-ioc.sh
source "$(dirname "$0")/lib-lab-ioc.sh"

# ran_file cho bản cài mới tên $1 chạy tệp của seed $2, rồi đặt file_agent (agent_id) và file_hash (SHA-256 của tệp).
ran_file() {
  local ran
  file_agent="$(enroll_sim "$1")"
  ran="$(old_run -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/upgrade-$1.db" -e EDR_AGENT_SIM_SEED="$2" agent-sim run-file)"
  file_hash="$(sed -nE "s/^run-file agent_id=$file_agent sha256=([0-9a-f]{64}) batches=1 acked=1 acked_seq=1$/\1/p" <<<"$ran")"
  if [[ -z "$file_hash" ]]; then
    echo "✘ Agent giả lập không gửi được lần chạy tệp: $ran" >&2
    exit 1
  fi
}

# sent_certutil đăng ký bản cài mới tên $1, gửi ba lần chạy certutil và in agent_id. Lỗi khi không đủ sáu Ack.
sent_certutil() {
  local agent sent
  agent="$(enroll_sim "$1")"
  sent="$(old_run -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/upgrade-$1.db" agent-sim certutil)"
  if [[ "$sent" != "certutil agent_id=$agent batches=1 acked=6 acked_seq=6" ]]; then
    echo "✘ Agent giả lập không gửi đủ: $sent" >&2
    return 1
  fi
  echo "$agent"
}

# certutil_counts in số lần của từng cảnh báo certutil của bản cài $1; "3" là đúng một cảnh báo gộp ba sự kiện.
certutil_counts() {
  psql_admin edr_alert_management \
    "SELECT string_agg(event_count::text, ' ') FROM alert WHERE rule_id = '$certutil_rule' AND entity_value = '$1'"
}
# ioc_lists_of in tên các danh sách trong cảnh báo IoC của mã băm $1 trên bản cài $2; rỗng khi chưa có cảnh báo.
ioc_lists_of() {
  psql_admin edr_alert_management \
    "SELECT array_to_string(ioc_lists, ',') FROM alert WHERE source = 'ioc' AND ioc_value = '$1' AND entity_value LIKE '%$2%'"
}
# old_rows in từng cảnh báo có trước khi nâng (biến old_ids) thành "id:trạng thái:số lần", theo thứ tự ID.
old_rows() {
  psql_admin edr_alert_management \
    "SELECT string_agg(encode(alert_id, 'hex') || ':' || status || ':' || event_count, ' ' ORDER BY alert_id)
     FROM alert WHERE encode(alert_id, 'hex') IN ($old_ids)"
}
# rule_modes in "rule_id:chế độ:phiên bản" của mọi luật, theo ID.
rule_modes() { psql_admin edr_detection_engine "SELECT string_agg(rule_id || ':' || mode || ':' || version, ' ' ORDER BY rule_id) FROM rule"; }
# list_row in "số lần nhập:số đang hiệu lực" của danh sách IoC tên $1 qua API; rỗng khi không có.
list_row() { api /ioc/lists | jq -r --arg name "$1" '.items[] | select(.name == $name) | "\(.revision):\(.active)"'; }
# source_state in "trạng thái:số IoC trong danh sách:mã lỗi" của nguồn trên trang Tích hợp.
source_state() { source_status | jq -r '"\(.state):\(.in_list):\(.last_error_code)"'; }
# import_file nhập tệp CSV có một mã băm $3 thành danh sách $1, đè lên lần nhập $2. In "true" khi đã ghi.
import_file() {
  printf 'value\n%s\n' "$3" | console_curl -b "$tmp/jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: text/csv' --data-binary @- \
    "$upgrade_origin/api/v1/ioc/imports?list=$1&file=upgrade.csv&revision=$2&dry_run=false" | jq -r .committed
}

echo "Dựng lab cuối Phase 4"
start_old_lab
"${old[@]}" --profile tools build agent-sim
"${old[@]}" exec -T agent-management /app/edr-agent-management group create --name upgrade >/dev/null
login
assert_equal 'Bản cũ: chưa có trang Tích hợp' "$(get_status /integrations)" 404

# Dữ liệu cũ: một cảnh báo của luật certutil, một danh sách IoC nhập tay và cảnh báo của nó, và một tệp đã chạy mà
# chưa IoC nào biết.
before="$(sent_certutil truoc)"
ran_file tep-truoc 1
old_hash="$file_hash" old_file_agent="$file_agent"
ran_file tep-nguon 2
feed_hash="$file_hash" feed_agent="$file_agent"
assert_equal 'Bản cũ: nhập mã băm làm IoC' "$(import_file nhap-tay 0 "$old_hash")" true
assert_eventually 'Bản cũ: luật certutil ra một cảnh báo số lần 3' 3 120 certutil_counts "$before"
assert_eventually 'Bản cũ: danh sách IoC ra một cảnh báo' nhap-tay 120 ioc_lists_of "$old_hash" "$old_file_agent"
old_ids="$(psql_admin edr_alert_management "SELECT string_agg(quote_literal(encode(alert_id, 'hex')), ',') FROM alert")"
rows_before="$(old_rows)" modes_before="$(rule_modes)" list_before="$(list_row nhap-tay)"

# Lab cũ cần thêm mật khẩu mới và chứng chỉ của SIEM, máy chủ thư, server TAXII giả trước khi dùng compose mới.
cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
"$tmp/scripts/lab-env.sh"
load_env
active=new # Từ đây lỗi thì in log theo cấu hình mới.
UPGRADE_PHASE="$new_phase" "${new[@]}" build

# server_up nâng server theo thứ tự nâng thẳng từ Phase 4 ở LLD 06.22 mục 44.2. Service không đổi trong Phase 5 đi ở
# lệnh up cuối.
server_up() {
  # 1. Job của PostgreSQL, Redpanda, Internal CA và khoá mã hoá bí mật.
  new_job postgres-provision >/dev/null
  new_job redpanda-config >/dev/null
  new_job internal-ca-init >/dev/null
  new_job integration-key-init >/dev/null
  # 2. Agent Management: RPC chép cây nhóm cho quy tắc email.
  # Lúc bài này được viết, Agent Management chưa có migration mới. Bản hiện tại (Phase 6) thì có, và dừng ngay khi khởi
  # động nếu thiếu bảng; new_up chạy --no-deps nên job migration phải gọi ở đây.
  new_job agent-management-migrate >/dev/null
  new_up agent-management
  # 3. Identity & Access: nhận bản ghi kiểm toán của Integration Service và các tuyến mới.
  new_job identity-access-migrate >/dev/null
  new_up identity-access
  # 4. Alert Management: quy tắc email, hai Rule ID của nguồn IoC.
  new_job alert-management-migrate >/dev/null
  new_up alert-management
  # 5. Detection engine: danh sách của nguồn và hai RPC giao, xoá.
  new_job detection-engine-migrate >/dev/null
  new_up detection-engine
  # 6. Integration Service: chưa khai gì nên chưa nối đi đâu.
  new_job integration-service-migrate >/dev/null
  new_up integration-service
  # 7. API Gateway và Console.
  new_up api-gateway
}

echo "Nâng thẳng lên cuối Phase 5"
server_up
UPGRADE_PHASE="$new_phase" "${new[@]}" up -d --wait --wait-timeout 240 --remove-orphans
logout
login
assert_equal 'Sau nâng cấp: SIEM, email chưa khai và chưa có nguồn IoC nào' \
  "$(api /integrations | jq -r '"\(.siem.state) \(.smtp.state) \(.ioc_sources | length)"')" "not_configured not_configured 0"
assert_equal 'Sau nâng cấp: chưa có quy tắc email' "$(api /email-rules | jq -r '.rules | length')" 0
assert_equal 'Sau nâng cấp: cảnh báo cũ giữ nguyên trạng thái và số lần' "$(old_rows)" "$rows_before"
assert_equal 'Sau nâng cấp: luật cũ giữ nguyên chế độ và phiên bản' "$(rule_modes)" "$modes_before"
assert_equal 'Sau nâng cấp: danh sách IoC cũ còn nguyên' "$(list_row nhap-tay)" "$list_before"
after="$(sent_certutil sau)"
ran_file tep-sau 1
assert_eventually 'Sau nâng cấp: luật cũ ra cảnh báo số lần 3' 3 120 certutil_counts "$after"
assert_eventually 'Sau nâng cấp: danh sách IoC cũ vẫn khớp' nhap-tay 120 ioc_lists_of "$old_hash" "$file_agent"
assert_equal 'Sau nâng cấp: nhập đè danh sách cũ vẫn được' "$(import_file nhap-tay "${list_before%%:*}" "$old_hash")" true

taxii_publish 10 <<<"$(printf "%d\t%s\t%s\n" 1 "$(stix_now)" "[file:hashes.'SHA-256' = '$feed_hash']" \
  2 "$(stix_now)" "[ipv4-addr:value = '203.0.113.7']")"
source_saved "$source_name" taxii.lab "$taxii_ca" "$taxii_password"
assert_equal 'Khai nguồn IoC và kéo thử được' "$(source_test | jq -r '"\(.error_code):\(.accepted)"')" ":2"
source_toggled enable
assert_eventually 'Bật nguồn: danh sách có hai IoC' "enabled:2:" 90 source_state
assert_eventually 'Tệp đã chạy từ trước khi nâng cấp ra cảnh báo mang tên nguồn' "$source_name" 120 ioc_lists_of "$feed_hash" "$feed_agent"

echo "Đường lùi của LLD 06.22 mục 44.2: tắt nguồn, thứ tự ngược, không chạy goose down"
source_toggled disable
rows_before="$(old_rows)"
old_up api-gateway
"${new[@]}" stop integration-service
old_up detection-engine
old_up alert-management
old_up identity-access
old_up agent-management
logout
login
assert_equal 'Lùi: không còn trang Tích hợp' "$(get_status /integrations)" 404
assert_equal 'Lùi: cảnh báo cũ còn nguyên' "$(old_rows)" "$rows_before"
assert_equal 'Lùi: bản cũ thấy danh sách của nguồn như danh sách thường' "$(list_row "$source_name")" "1:2"
ran_file tep-lui 2
rolled="$(sent_certutil lui)"
assert_eventually 'Lùi: IoC của nguồn vẫn được đối chiếu' "$source_name" 120 ioc_lists_of "$feed_hash" "$file_agent"
assert_eventually 'Lùi: luật cũ vẫn ra cảnh báo' 3 120 certutil_counts "$rolled"

echo "Lên lại bản mới"
server_up
logout
login
assert_equal 'Lên lại: nguồn còn nguyên và đang tắt' "$(source_state)" "disabled:2:"
taxii_publish 10 <<<"$(printf "%d\t%s\t%s\n" 1 "$(stix_now)" "[file:hashes.'SHA-256' = '$feed_hash']" \
  2 "$(stix_now)" "[ipv4-addr:value = '203.0.113.7']" 3 "$(stix_now)" "[ipv4-addr:value = '203.0.113.8']")"
source_toggled enable
assert_eventually 'Lên lại: bật thì nguồn kéo tiếp phần mới' "enabled:3:" 90 source_state
assert_equal 'Lên lại: danh sách nhập tay còn nguyên' "$(list_row nhap-tay | cut -d: -f2)" 1
echo "Nâng thẳng từ Phase 4 lên cuối Phase 5 và lùi đạt"
