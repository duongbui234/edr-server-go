#!/usr/bin/env bash
# Nâng cấp lab cuối Phase 5 Đợt 1 (SIEM đang bật, có cảnh báo cũ) lên code hiện tại (Đợt 2, cảnh báo qua email),
# thay từng service đúng thứ tự của LLD 06.19 mục 25, rồi thử đường lùi của cùng mục:
#   1. Sau nâng cấp, SIEM vẫn gửi mà không phải khai lại; chưa có quy tắc email và chưa khai máy chủ thư; tạo quy
#      tắc bắt mọi mức rồi thì cảnh báo cũ vẫn không sinh thư, cảnh báo mới thì có.
#   2. Đường lùi: hạ từng service theo thứ tự ngược, không chạy "goose down". SIEM vẫn gửi; trong lúc lùi không có
#      email.
#   3. Lên lại: quy tắc email còn nguyên, cảnh báo mới có thư, cảnh báo phát trong lúc lùi không được gửi bù.
# Agent không đổi ở đợt này, nên Agent giả lập của bản cũ đóng vai cả đội Máy từ đầu tới cuối.
#
# Biến môi trường:
#   EDR_CONSOLE_UPGRADE_PORT  cổng HTTPS của Console trên 127.0.0.1 (15443).
set -euo pipefail

project="edr-upgrade-p5d2-$$"
# Commit cuối của Phase 5 Đợt 1 (đầu nhánh phase5/dot-1). CI lấy đủ lịch sử mọi nhánh nên git archive thấy nó.
old_commit=c2a699e0df9761af30d316ec3fb3056f6669d082
old_phase=p5d1 # Nhãn image của lab cũ.
new_phase=p5d2 # Nhãn image sau nâng cấp.
# shellcheck source=scripts/lib-lab-upgrade-p3.sh
source "$(dirname "$0")/lib-lab-upgrade-p3.sh"

# Update Service (Phase 6) chưa có ở lab cũ, nên tệp override của thư viện không đổi tên image cho: không khai riêng thì
# bài thử ghi đè image edr-update-service:dev của lab làm việc và không dọn nó. Tệp này chỉ đi với compose mới.
printf 'services:\n' >"$tmp/override-new.yaml"
for name in update-service update-service-migrate; do
  # shellcheck disable=SC2016 # Compose thay biến, không phải bash.
  printf '  %s:\n    image: ${UPGRADE_IMAGE_PREFIX}/edr-update-service:${UPGRADE_PHASE}\n' "$name"
done >>"$tmp/override-new.yaml"
new+=(-f "$tmp/override-new.yaml")

certutil_rule="6f1c2b7e-0d5a-4e39-9b64-2c8d71a5e301" # Luật mẫu certutil, ID cố định.

# api in thân của GET $1 bằng phiên đang giữ.
api() { curl -sk --max-time 30 -b "$tmp/jar" "$upgrade_origin/api/v1$1"; }

# api_put gửi JSON đọc từ stdin bằng PUT tới tuyến $1. Qua stdin để bí mật không nằm trên dòng lệnh.
api_put() {
  curl -sk --max-time 30 -b "$tmp/jar" -X PUT -H "Origin: $upgrade_origin" -H "X-CSRF-Token: $csrf" \
    -H 'Content-Type: application/json' --data-binary @- "$upgrade_origin/api/v1$1"
}

# new_certutil_alert đăng ký một bản cài mới tên $1, gửi ba lần chạy certutil, chờ luật mẫu ra cảnh báo số lần 3
# rồi in AlertID (hex) của nó. Lỗi khi Agent không đủ Ack hay quá 120 giây chưa có cảnh báo.
new_certutil_alert() {
  local agent sent count="" deadline
  agent="$(enroll_sim "$1")"
  sent="$(old_run -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/upgrade-$1.db" agent-sim certutil)"
  if [[ "$sent" != "certutil agent_id=$agent batches=1 acked=6 acked_seq=6" ]]; then
    echo "✘ Agent giả lập không gửi đủ: $sent" >&2
    return 1
  fi
  deadline=$((SECONDS + 120))
  until [[ "$count" == 3 ]]; do
    if ((SECONDS >= deadline)); then
      echo "✘ bản cài $1 chưa ra cảnh báo số lần 3 (đang '$count')" >&2
      return 1
    fi
    sleep 2
    count="$(psql_admin edr_alert_management \
      "SELECT string_agg(event_count::text, ' ') FROM alert WHERE rule_id = '$certutil_rule' AND entity_value = '$agent'")"
  done
  psql_admin edr_alert_management \
    "SELECT encode(alert_id, 'hex') FROM alert WHERE rule_id = '$certutil_rule' AND entity_value = '$agent'"
}

# siem_has in "có" khi bộ nhận SIEM đã đọc ít nhất một dòng của cảnh báo AlertID $1, ngược lại "không".
siem_has() {
  local ids
  ids="$("${new[@]}" exec -T siem-receiver bash -c 'cat /usr/share/filebeat/data/siem/events* 2>/dev/null || true' |
    jq -r '.cef.extensions.deviceCustomString1 // empty')"
  if grep -qx -- "$1" <<<"$ids"; then echo có; else echo không; fi
}
# siem_state in tình trạng SIEM ở trang Tích hợp.
siem_state() { api /integrations | jq -r .siem.state; }
# siem_config in "version bật host" của cấu hình SIEM đã lưu.
siem_config() { api /integrations/siem | jq -r '"\(.version) \(.enabled) \(.host)"'; }

# mail_api in trả lời của API máy chủ thư giả tại đường dẫn $1, đọc ngay trong container của nó.
mail_api() { "${new[@]}" exec -T mail-receiver wget -qO- "http://127.0.0.1:8025/api/v1/$1" </dev/null; }

# mailed_alerts in AlertID (hex) của mọi cảnh báo có liên kết trong một thư mà máy chủ thư giả đang giữ, mỗi ID một
# dòng. Chưa có thư thì không in gì.
mailed_alerts() {
  local ids id
  ids="$(mail_api 'messages?limit=500' | jq -r '.messages[].ID')"
  for id in $ids; do
    mail_api "message/$id" | jq -r .Text
  done | grep -oE '/alerts/[0-9a-f]{64}' | cut -d/ -f3 | sort -u || true
}
# mailed in "có" khi có thư mang liên kết tới cảnh báo AlertID $1, ngược lại "không".
mailed() {
  local ids
  ids="$(mailed_alerts)"
  if grep -qx -- "$1" <<<"$ids"; then echo có; else echo không; fi
}
# mail_total in số thư máy chủ thư giả đang giữ.
mail_total() { mail_api 'messages?limit=500' | jq -r '.messages | length'; }

# rule_names in tên mọi quy tắc email, cách nhau dấu phẩy.
rule_names() { api /email-rules | jq -r '[.rules[].name] | join(",")'; }

echo "Dựng lab cuối Phase 5 Đợt 1"
start_old_lab
"${old[@]}" --profile tools build agent-sim
"${old[@]}" exec -T agent-management /app/edr-agent-management group create --name upgrade >/dev/null
login
assert_equal 'Bản cũ: chưa có tuyến quy tắc email' "$(get_status /email-rules)" 404

# SIEM của bản cũ: khai bộ nhận của lab và bật gửi.
receiver_tls="$tmp/deploy/compose/receiver-tls"
saved="$(jq -n --rawfile ca "$receiver_tls/ca.crt" --rawfile cert "$receiver_tls/edr-client.crt" \
  --rawfile key "$receiver_tls/edr-client.key" \
  '{version: 0, host: "siem.lab", port: 6514, min_severity: 2, enabled: true, ca_pem: $ca,
    client_certificate: {remove: false, cert_pem: $cert, key_pem: $key}}' | api_put /integrations/siem)"
assert_equal 'Bản cũ: khai SIEM và bật gửi' "$(jq -r .version <<<"$saved")" 1
# Bản cũ dùng tệp compose cũ, nhưng cùng project nên siem_has đọc đúng container.
assert_eventually 'Bản cũ: SIEM Đang gửi' connected 90 siem_state

# Lab cũ cần thêm biến và chứng chỉ của máy chủ thư giả trước khi dùng compose mới.
cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
"$tmp/scripts/lab-env.sh"
load_env

# Hai cảnh báo có từ trước khi nâng. Đọc SIEM và cơ sở dữ liệu bằng cấu hình cũ cho tới khi dựng bản mới.
before="$(new_certutil_alert truoc)"
before_second="$(new_certutil_alert truoc-hai)"
assert_eventually 'Bản cũ: SIEM nhận cảnh báo cũ' có 90 siem_has "$before"

active=new # Từ đây lỗi thì in log theo cấu hình mới.
UPGRADE_PHASE="$new_phase" "${new[@]}" build

# server_up nâng server theo thứ tự ở LLD 06.19 mục 25. Các service không đổi theo tính năng này đi ở lệnh up cuối.
server_up() {
  # 1. Internal CA cấp cặp khoá gọi của Alert Management. new_up chạy --no-deps nên job này phải gọi ở đây.
  new_job internal-ca-init >/dev/null
  # 2. Agent Management: RPC chép cây nhóm.
  # Lúc bài này được viết, Agent Management chưa có migration mới. Bản hiện tại (Phase 6) thì có, và dừng ngay khi khởi
  # động nếu thiếu bảng; new_up chạy --no-deps nên job migration phải gọi ở đây.
  new_job agent-management-migrate >/dev/null
  new_up agent-management
  # 3. Integration Service: migration 00002.
  new_job integration-service-migrate >/dev/null
  new_up integration-service
  # 4. Alert Management: migration 00006.
  new_job alert-management-migrate >/dev/null
  new_up alert-management
  # 5. Identity & Access: bảng tuyến nhận các tuyến email.
  new_up identity-access
  # 6. API Gateway và Console.
  new_up api-gateway
}

echo "Nâng cấp theo thứ tự triển khai của LLD 06.19 mục 25"
server_up
# Lượt up cuối dựng phần còn lại, gồm hai máy chủ thư giả mà lab cũ chưa có.
UPGRADE_PHASE="$new_phase" "${new[@]}" up -d --wait --wait-timeout 240 --remove-orphans
logout
login
assert_equal 'Sau nâng cấp: cấu hình SIEM còn nguyên' "$(siem_config)" "1 true siem.lab"
assert_eventually 'Sau nâng cấp: SIEM vẫn Đang gửi' connected 90 siem_state
assert_equal 'Sau nâng cấp: chưa khai máy chủ thư' "$(api /integrations | jq -r .smtp.state)" not_configured
# Kiểm mã 200 trước: rule_names in rỗng cả khi tuyến trả lỗi, nên một mình nó không chứng minh là chưa có quy tắc.
assert_equal 'Sau nâng cấp: tuyến quy tắc email trả lời' "$(get_status /email-rules)" 200
assert_equal 'Sau nâng cấp: chưa có quy tắc email nào' "$(rule_names)" ""

# Khai máy chủ thư của lab rồi tạo quy tắc bắt mọi mức, mọi nguồn: rộng nhất, để thấy cảnh báo cũ vẫn không sinh thư.
mail_tls="$tmp/deploy/compose/mail-tls"
saved="$(jq -n --rawfile ca "$mail_tls/ca.crt" --rawfile auth "$mail_tls/auth" \
  '($auth | rtrimstr("\n") | split(":")) as $account
   | {version: 0, host: "mail.lab", port: 587, tls_mode: "starttls", ca_pem: $ca, username: $account[0],
      password: ($account[1:] | join(":")), from_address: "edr-server@example.test", enabled: true}' |
  api_put /integrations/smtp)"
assert_equal 'Khai máy chủ thư của lab' "$(jq -r .version <<<"$saved")" 1
created="$(api_post /email-rules '{"name":"Nâng cấp","min_severity":2,"group_id":"","sources":["rule","ioc","endpoint","system"],"recipients":["soc@example.test"],"digest_minutes":1,"enabled":true}')"
assert_equal 'Tạo quy tắc email' "$(jq -r .name <<<"$created")" "Nâng cấp"

after="$(new_certutil_alert sau)"
assert_eventually 'Sau nâng cấp: cảnh báo mới có email' có 150 mailed "$after"
assert_eventually 'Sau nâng cấp: cảnh báo mới tới SIEM' có 90 siem_has "$after"
assert_equal 'Sau nâng cấp: cảnh báo có từ trước không sinh email' "$(mailed "$before") $(mailed "$before_second")" "không không"

echo "Đường lùi của LLD 06.19 mục 25: thứ tự ngược, không chạy goose down"
old_up api-gateway
old_up identity-access
old_up alert-management
old_up integration-service
old_up agent-management
logout
login
assert_equal 'Lùi: không còn tuyến quy tắc email' "$(get_status /email-rules)" 404
assert_eventually 'Lùi: SIEM vẫn Đang gửi' connected 90 siem_state
mails_before="$(mail_total)"
rolled="$(new_certutil_alert lui)"
assert_eventually 'Lùi: cảnh báo mới vẫn tới SIEM' có 90 siem_has "$rolled"
# Quá cửa sổ gom 1 phút của quy tắc: nếu còn đường gửi nào thì thư đã tới.
sleep 90
assert_equal 'Lùi: không có email nào' "$(mail_total)" "$mails_before"

echo "Lên lại bản mới"
server_up
logout
login
assert_equal 'Lên lại: quy tắc email còn nguyên' "$(rule_names)" "Nâng cấp"
again="$(new_certutil_alert lai)"
assert_eventually 'Lên lại: cảnh báo mới có email' có 150 mailed "$again"
# Thư của cảnh báo phát sau đã tới, nên phần phát trong lúc lùi không còn đang chờ đâu đó.
assert_equal 'Lên lại: cảnh báo phát trong lúc lùi không được gửi bù' "$(mailed "$rolled")" không
assert_equal 'Lên lại: cảnh báo có từ trước vẫn không sinh email' "$(mailed "$before") $(mailed "$before_second")" "không không"
echo "Nâng cấp và lùi giữa Phase 5 Đợt 1 và Đợt 2 đạt"
