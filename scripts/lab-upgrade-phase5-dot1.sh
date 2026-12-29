#!/usr/bin/env bash
# Nâng cấp lab cuối Phase 4 có dữ liệu lên code hiện tại (Phase 5 Đợt 1, LLD 06.22 mục 13), thay từng
# service đúng thứ tự triển khai, rồi thử đường lùi của cùng mục:
#   1. Sau nâng cấp, SIEM ở trạng thái chưa khai; cảnh báo cũ giữ nguyên và đổi trạng thái được; luật và
#      danh sách IoC cũ vẫn ra cảnh báo.
#   2. Khai và bật SIEM: cảnh báo mới tới bộ nhận, cảnh báo đã có từ trước thì không.
#   3. Đường lùi: dừng Integration Service, hạ API Gateway, Alert Management, Identity & Access; database
#      giữ nguyên. Identity & Access cũ cất bản ghi kiểm toán của service vào audit_archive_reject.
#   4. Lên lại: cấu hình SIEM còn nguyên, và cảnh báo phát trong lúc lùi được gửi bù.
# Agent không đổi ở đợt này, nên Agent giả lập của bản cũ đóng vai cả đội Máy từ đầu tới cuối.
#
# Biến môi trường:
#   EDR_CONSOLE_UPGRADE_PORT  cổng HTTPS của Console trên 127.0.0.1 (15443).
set -euo pipefail

project="edr-upgrade-p5d1-$$"
# Commit cuối của Phase 4 trên main.
old_commit=be4e9927d1ebb7e052532e16b840a721fbea8993
old_phase=p4   # Nhãn image của lab cũ.
new_phase=p5d1 # Nhãn image sau nâng cấp.
# shellcheck source=scripts/lib-lab-upgrade-p3.sh
source "$(dirname "$0")/lib-lab-upgrade-p3.sh"

# Service mà lab cũ chưa có thì tệp override của thư viện không đổi tên image cho: không khai riêng thì bài thử
# ghi đè image :dev của lab làm việc và không dọn nó. Tệp này chỉ đi với compose mới.
printf 'services:\n' >"$tmp/override-new.yaml"
for name in integration-service integration-service-migrate integration-key-init update-service update-service-migrate; do
  image=edr-integration-service
  if [[ "$name" == update-service* ]]; then image=edr-update-service; fi
  # shellcheck disable=SC2016 # Compose thay biến, không phải bash.
  printf '  %s:\n    image: ${UPGRADE_IMAGE_PREFIX}/%s:${UPGRADE_PHASE}\n' "$name" "$image"
done >>"$tmp/override-new.yaml"
new+=(-f "$tmp/override-new.yaml")

certutil_rule="6f1c2b7e-0d5a-4e39-9b64-2c8d71a5e301" # Luật mẫu certutil, ID cố định.

# api in thân của GET $1 bằng phiên đang giữ.
api() { curl -sk --max-time 30 -b "$tmp/jar" "$upgrade_origin/api/v1$1"; }

# sim_certutil đăng ký một bản cài mới tên $1, gửi ba lần chạy certutil cùng chuỗi cha và in agent_id. Lỗi khi
# không đủ sáu Ack.
sim_certutil() {
  local agent sent
  agent="$(enroll_sim "$1")"
  sent="$(old_run -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/upgrade-$1.db" agent-sim certutil)"
  if [[ "$sent" != "certutil agent_id=$agent batches=1 acked=6 acked_seq=6" ]]; then
    echo "✘ Agent giả lập không gửi đủ: $sent" >&2
    return 1
  fi
  echo "$agent"
}

# sim_run_file đăng ký một bản cài mới tên $1, gửi một lần chạy tệp và đặt hai biến: file_agent (agent_id) và
# file_hash (SHA-256 của tệp, giống nhau ở mọi lần vì cùng seed).
sim_run_file() {
  local ran
  file_agent="$(enroll_sim "$1")"
  ran="$(old_run -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/upgrade-$1.db" agent-sim run-file)"
  file_hash="$(sed -nE "s/^run-file agent_id=$file_agent sha256=([0-9a-f]{64}) batches=1 acked=1 acked_seq=1$/\1/p" <<<"$ran")"
  if [[ -z "$file_hash" ]]; then
    echo "✘ Agent giả lập không gửi được lần chạy tệp: $ran" >&2
    exit 1
  fi
}

# alert_counts in số lần của từng cảnh báo certutil của bản cài $1; "3" là đúng một cảnh báo gộp ba sự kiện.
alert_counts() {
  psql_admin edr_alert_management \
    "SELECT string_agg(event_count::text, ' ') FROM alert WHERE rule_id = '$certutil_rule' AND entity_value = '$1'"
}

# alert_id_of in AlertID (hex) của cảnh báo certutil thuộc bản cài $1.
alert_id_of() {
  psql_admin edr_alert_management \
    "SELECT encode(alert_id, 'hex') FROM alert WHERE rule_id = '$certutil_rule' AND entity_value = '$1'"
}

# ioc_alerts in số cảnh báo IoC của mã băm $file_hash trên bản cài $1.
ioc_alerts() {
  psql_admin edr_alert_management \
    "SELECT count(*) FROM alert WHERE source = 'ioc' AND ioc_value = '$file_hash' AND entity_value LIKE '%$1%'"
}

# old_rows in từng cảnh báo có trước khi nâng (biến old_ids) thành "id:trạng thái:số lần", theo thứ tự ID.
old_rows() {
  psql_admin edr_alert_management \
    "SELECT string_agg(encode(alert_id, 'hex') || ':' || status || ':' || event_count, ' ' ORDER BY alert_id)
     FROM alert WHERE encode(alert_id, 'hex') IN ($old_ids)"
}

# siem_events in mọi sự kiện bộ nhận đã đọc, mỗi dòng một JSON; chưa nhận gì thì không in gì.
siem_events() {
  "${new[@]}" exec -T siem-receiver bash -c 'cat /usr/share/filebeat/data/siem/events* 2>/dev/null || true'
}
# siem_has in "có" khi bộ nhận đã đọc ít nhất một dòng của cảnh báo AlertID $1, ngược lại "không". Không đếm
# đúng một: dịch vụ khởi động lại được gửi lại phần cửa sổ chưa chắc đã tới (LLD 06.22 mục 6.3).
siem_has() {
  local ids
  ids="$(siem_events | jq -r '.cef.extensions.deviceCustomString1 // empty')"
  if grep -qx -- "$1" <<<"$ids"; then echo có; else echo không; fi
}
# siem_state in tình trạng SIEM ở trang Tích hợp.
siem_state() { api /integrations | jq -r .siem.state; }
# siem_config in "version bật host" của cấu hình SIEM đã lưu.
siem_config() { api /integrations/siem | jq -r '"\(.version) \(.enabled) \(.host)"'; }

# rejected_integration in "có" khi Identity & Access đã cất một bản ghi integration.siem.save vào
# audit_archive_reject vì không nhận service gửi nó (AUDIT_SERVICE).
rejected_integration() {
  psql_admin edr_identity_access "SELECT CASE WHEN count(*) > 0 THEN 'có' ELSE 'không' END FROM audit_archive_reject
    WHERE error_code = 'AUDIT_SERVICE' AND convert_from(payload, 'UTF8') LIKE '%integration.siem.save%'"
}

# rewind đưa consumer group $1 về đầu topic $2 bằng danh tính cấp quyền của redpanda-config. Chờ tối đa 60 giây
# cho group hết thành viên. rpk thoát 0 kể cả khi broker từ chối, nên phải đọc lại vị trí (như lab-restore.sh).
rewind() {
  UPGRADE_PHASE="$new_phase" "${new[@]}" run --rm -T --no-deps --entrypoint /bin/sh redpanda-config -s "$1" "$2" <<'SH'
deadline=$(($(date +%s) + 60))
while :; do
  if rpk group describe "$1" | grep -Eq '^MEMBERS +0$'; then
    rpk group seek "$1" --to start --topics "$2" --allow-new-topics
    # Mọi partition phải có CURRENT-OFFSET (cột 3) bằng LOG-START-OFFSET (cột 4).
    rpk group describe "$1" | awk -v topic="$2" '
      $1 == topic { n++; if ($3 != $4) bad = 1 }
      END { exit !(n > 0 && !bad) }' && exit 0
  fi
  if [ "$(date +%s)" -ge "$deadline" ]; then
    echo "✘ không đưa được group $1 về đầu topic $2 trong 60 giây" >&2
    rpk group describe "$1" >&2
    exit 1
  fi
  sleep 1
done
SH
}

echo "Dựng lab cuối Phase 4"
start_old_lab
"${old[@]}" --profile tools build agent-sim
"${old[@]}" exec -T agent-management /app/edr-agent-management group create --name upgrade >/dev/null
login
assert_equal 'Bản cũ: chưa có trang Tích hợp' "$(get_status /integrations)" 404

# Dữ liệu cũ: một cảnh báo của luật certutil, một danh sách IoC và cảnh báo IoC của nó.
before="$(sim_certutil truoc)"
assert_eventually 'Bản cũ: luật certutil ra một cảnh báo số lần 3' 3 120 alert_counts "$before"
sim_run_file tep-truoc
before_file="$file_agent"
imported="$(printf 'value\n%s\n' "$file_hash" | curl -sk --max-time 30 -b "$tmp/jar" -H "Origin: $upgrade_origin" \
  -H "X-CSRF-Token: $csrf" -H 'Content-Type: text/csv' --data-binary @- \
  "$upgrade_origin/api/v1/ioc/imports?list=upgrade&file=upgrade.csv&revision=0&dry_run=false")"
assert_equal 'Bản cũ: nhập mã băm làm IoC' "$(grep -o '"committed":true' <<<"$imported")" '"committed":true'
assert_eventually 'Bản cũ: danh sách IoC ra một cảnh báo' 1 120 ioc_alerts "$before_file"
old_ids="$(psql_admin edr_alert_management "SELECT string_agg(quote_literal(encode(alert_id, 'hex')), ',') FROM alert")"
rows_before="$(old_rows)"
before_id="$(alert_id_of "$before")"

# Lab cũ cần thêm biến mật khẩu mới và chứng chỉ của bộ nhận SIEM trước khi dùng compose mới.
cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
"$tmp/scripts/lab-env.sh"
load_env
active=new # Từ đây lỗi thì in log theo cấu hình mới.
UPGRADE_PHASE="$new_phase" "${new[@]}" build

# server_up nâng server theo thứ tự ở LLD 06.22 mục 13. Agent Management, Gateway và các service khác không
# đổi theo tính năng này nên đi ở lệnh up cuối.
server_up() {
  # 1. Job của PostgreSQL, Redpanda, Internal CA và khoá.
  new_job postgres-provision >/dev/null
  new_job redpanda-config >/dev/null
  new_job internal-ca-init >/dev/null
  new_job integration-key-init >/dev/null
  # 2. Identity & Access.
  new_job identity-access-migrate >/dev/null
  new_up identity-access
  # 3. Alert Management.
  new_job alert-management-migrate >/dev/null
  new_up alert-management
  # 4. Integration Service: chưa khai SIEM nên chưa gửi gì.
  new_job integration-service-migrate >/dev/null
  new_up integration-service
  # 5. API Gateway và Console.
  new_up api-gateway
}

echo "Nâng cấp theo thứ tự triển khai của LLD 06.22 mục 13"
server_up
UPGRADE_PHASE="$new_phase" "${new[@]}" up -d --wait --wait-timeout 240 --remove-orphans
logout
login
assert_equal 'Sau nâng cấp: SIEM chưa khai' "$(siem_state)" not_configured
assert_equal 'Sau nâng cấp: cảnh báo cũ giữ nguyên trạng thái và số lần' "$(old_rows)" "$rows_before"
changed="$(api_post /alerts/status "{\"alerts\":[{\"alert_id\":\"$before_id\",\"status_seq\":1}],\"status\":\"in_progress\",\"reason\":\"\"}")"
assert_equal 'Sau nâng cấp: cảnh báo cũ đổi trạng thái được' "$(jq -r '.alerts[0].status' <<<"$changed")" in_progress
after="$(sim_certutil sau)"
assert_eventually 'Sau nâng cấp: luật cũ ra cảnh báo số lần 3' 3 120 alert_counts "$after"
sim_run_file tep-sau
assert_eventually 'Sau nâng cấp: danh sách IoC cũ vẫn khớp' 1 120 ioc_alerts "$file_agent"
assert_equal 'Sau nâng cấp: chưa khai thì bộ nhận không có gì' "$(siem_events | wc -l)" 0

# Khai bộ nhận của lab và bật gửi qua API của trang Tích hợp. Khoá đi qua --rawfile và stdin.
receiver_tls="$tmp/deploy/compose/receiver-tls"
saved="$(jq -n --rawfile ca "$receiver_tls/ca.crt" --rawfile cert "$receiver_tls/edr-client.crt" \
  --rawfile key "$receiver_tls/edr-client.key" \
  '{version: 0, host: "siem.lab", port: 6514, min_severity: 2, enabled: true, ca_pem: $ca,
    client_certificate: {remove: false, cert_pem: $cert, key_pem: $key}}' |
  curl -sk --max-time 30 -b "$tmp/jar" -X PUT -H "Origin: $upgrade_origin" -H "X-CSRF-Token: $csrf" \
    -H 'Content-Type: application/json' --data-binary @- "$upgrade_origin/api/v1/integrations/siem")"
assert_equal 'Khai bộ nhận của lab và bật gửi' "$(jq -r .version <<<"$saved")" 1
assert_eventually 'SIEM thành Đang gửi' connected 90 siem_state
sent="$(sim_certutil siem)"
assert_eventually 'Cảnh báo mới ra sau nâng cấp' 3 120 alert_counts "$sent"
sent_id="$(alert_id_of "$sent")"
assert_eventually 'SIEM nhận cảnh báo mới' có 90 siem_has "$sent_id"
assert_equal 'SIEM không nhận cảnh báo có từ trước khi nâng' "$(siem_has "$before_id")" không
assert_eventually 'Identity & Access mới đã lưu bản ghi kiểm toán của Integration Service' 1 90 \
  psql_admin edr_identity_access "SELECT count(*) FROM audit_archive WHERE action = 'integration.siem.save'"

echo "Đường lùi của LLD 06.22 mục 13"
rows_before="$(old_rows)" # Giờ có một cảnh báo ở Đang xử lý.
"${new[@]}" stop integration-service
# Identity & Access cũ đọc lại topic audit từ đầu, để gặp bản ghi của service mà nó không biết. Group chỉ đổi vị
# trí được khi không còn ai trong đó.
"${new[@]}" stop identity-access
rewind edr-identity-access-audit-v1 audit
old_up identity-access alert-management
old_up api-gateway
logout
login
assert_equal 'Lùi: không còn trang Tích hợp' "$(get_status /integrations)" 404
grep -qF '"service":"integration-service"' <<<"$(api '/audit?action=integration.siem.save&from=2020-01-01T00:00:00Z')" ||
  { echo "✘ Lùi: trang Kiểm toán của bản cũ không đọc được bản ghi của service" >&2; exit 1; }
echo "✔ Lùi: trang Kiểm toán của bản cũ vẫn hiện bản ghi Integration Service đã gom"
assert_eventually 'Lùi: Identity & Access cũ cất bản ghi của service vào audit_archive_reject' có 90 rejected_integration
assert_equal 'Lùi: bản gốc còn trong database của service' \
  "$(psql_admin edr_integration_service "SELECT count(*) FROM audit_events WHERE action = 'integration.siem.save'")" 1
assert_equal 'Lùi: cảnh báo cũ còn nguyên' "$(old_rows)" "$rows_before"
rolled="$(sim_certutil lui)"
assert_eventually 'Lùi: Alert Management cũ vẫn nhận cảnh báo mới' 3 120 alert_counts "$rolled"
rolled_id="$(alert_id_of "$rolled")"
assert_equal 'Lùi: cảnh báo mới xem được qua API' "$(api "/alerts/$rolled_id" | jq -r .alert_id)" "$rolled_id"
assert_equal 'Lùi: Integration Service dừng nên SIEM chưa có nó' "$(siem_has "$rolled_id")" không

echo "Lên lại bản mới"
server_up
logout
login
assert_equal 'Lên lại: cấu hình SIEM còn nguyên' "$(siem_config)" "1 true siem.lab"
assert_eventually 'Lên lại: cảnh báo phát trong lúc lùi được gửi tới SIEM' có 120 siem_has "$rolled_id"
assert_eventually 'Lên lại: SIEM Đang gửi' connected 90 siem_state
echo "Nâng cấp và lùi giữa Phase 4 và Phase 5 Đợt 1 đạt"
