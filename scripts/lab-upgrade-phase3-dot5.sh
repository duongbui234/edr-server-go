#!/usr/bin/env bash
# Nâng cấp lab cuối Đợt 5 của Phase 3 có dữ liệu lên code hiện tại (Đợt 6, LLD 06.17 mục
# 10), thay từng service đúng thứ tự triển khai, rồi thử đường lùi của cùng mục:
#   1. Alert Management bản mới nhận được cảnh báo của Detection engine bản cũ.
#   2. Luật đang chạy không có khoảng trống phát hiện mới, không sót và không lặp cảnh báo,
#      kể cả cho sự kiện gửi lúc Detection engine đang được thay.
#   3. Sự kiện ghi trước khi nâng (kho chưa có cột ioc_keys) được đối chiếu lùi.
#   4. Đường lùi: tạm dừng luật "Đối chiếu IoC" rồi lùi Detection engine thì luật của SOC
#      vẫn chạy.
#
# Biến môi trường:
#   EDR_CONSOLE_UPGRADE_PORT  cổng HTTPS của Console trên 127.0.0.1 (15443).
set -euo pipefail

project="edr-upgrade-p3d5-$$"
# Commit cuối của Đợt 5 (nhánh phase3/dot-5), trước mọi thay đổi code của Đợt 6.
old_commit=ac3286f82c0672a47f59481ede2d25c75aecb850
old_phase=dot5 # Nhãn image của lab cũ.
new_phase=new  # Nhãn image sau nâng cấp.
# shellcheck source=scripts/lib-lab-upgrade-p3.sh
source "$(dirname "$0")/lib-lab-upgrade-p3.sh"

# Hai luật hệ thống do job detection-engine-seed tạo, ID cố định.
certutil_rule="6f1c2b7e-0d5a-4e39-9b64-2c8d71a5e301" # Luật mẫu certutil.
ioc_rule="b3f1c8a2-6d4e-4f59-8a17-2c9e5d0b6f84"      # Luật "Đối chiếu IoC", có từ Đợt 6.

# Image chọn theo biến UPGRADE_PHASE chứ không theo tệp compose, nên mỗi lệnh dựng lại
# hay chạy container đặt biến đó của bản mình muốn.
#
# old_run chạy một job của bản cũ. new_job chạy một job một lần của bản mới. new_up và
# old_up dựng lại đúng các service được nêu bằng bản đó, không đụng service khác.
old_run() { UPGRADE_PHASE="$old_phase" "${old[@]}" run --rm -T --no-deps "$@"; }
new_job() { UPGRADE_PHASE="$new_phase" "${new[@]}" run --rm -T --no-deps "$@"; }
new_up() { UPGRADE_PHASE="$new_phase" "${new[@]}" up -d --no-deps --wait --wait-timeout 240 "$@"; }
old_up() { UPGRADE_PHASE="$old_phase" "${old[@]}" up -d --no-deps --wait --wait-timeout 240 "$@"; }

# enroll_sim đăng ký một bản cài mới có tệp trạng thái tên $1 bằng Agent giả lập của bản
# cũ (hợp đồng công khai không đổi giữa hai đợt) và in agent_id.
enroll_sim() {
  local token enrolled
  token="$("${old[@]}" exec -T agent-management /app/edr-agent-management token create --group upgrade --max-uses 1 --ttl 10m)"
  enrolled="$(old_run -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/upgrade-$1.db" \
    -e EDR_AGENT_SIM_ENROLL_TOKEN="$token" agent-sim enroll)"
  echo "${enrolled#enrolled agent_id=}"
}

# sim_certutil đăng ký một bản cài mới tên $1, gửi ba lần chạy certutil cùng chuỗi cha và
# in agent_id. Lỗi khi không đủ sáu Ack.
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

# alert_counts in số lần của từng cảnh báo certutil của bản cài $1, cách nhau một dấu
# cách. "3" là đúng một cảnh báo gộp ba sự kiện.
alert_counts() {
  psql_admin edr_alert_management \
    "SELECT string_agg(event_count::text, ' ') FROM alert WHERE rule_id = '$certutil_rule' AND entity_value = '$1'"
}

# stored_events in số sự kiện khác nhau của bản cài $1 trong kho.
stored_events() {
  clickhouse_admin "SELECT uniqExact(event_id) FROM edr.events WHERE agent_id = '$1'"
}

# rule_gaps in số khoảng trống phát hiện của mọi luật, không tính việc đối chiếu lùi IoC
# (cũng là việc loại gap, lý do ioc).
rule_gaps() {
  psql_admin edr_detection_engine "SELECT count(*) FROM scan_task WHERE kind = 'gap' AND reason <> 'ioc'"
}

# ioc_column in số cột ioc_keys của bảng sự kiện: 0 ở bản cũ, 1 sau migration của Đợt 6.
ioc_column() {
  clickhouse_admin "SELECT count() FROM system.columns WHERE database = 'edr' AND table = 'events' AND name = 'ioc_keys'"
}

# ioc_task in trạng thái việc quét đang chạy của luật "Đối chiếu IoC": active hay stopped.
ioc_task() {
  psql_admin edr_detection_engine "SELECT state FROM scan_task WHERE rule_id = '$ioc_rule' AND kind = 'live'"
}

# ioc_alerts in số cảnh báo IoC của mã băm $1.
ioc_alerts() {
  psql_admin edr_alert_management "SELECT count(*) FROM alert WHERE source = 'ioc' AND ioc_value = '$1'"
}

# api_post gửi JSON ($2) tới tuyến $1 bằng phiên đang giữ.
api_post() {
  curl -sk --max-time 30 -b "$tmp/jar" -H "Origin: $upgrade_origin" -H "X-CSRF-Token: $csrf" \
    -H 'Content-Type: application/json' --data-binary "$2" "$upgrade_origin/api/v1$1"
}

echo "Dựng lab cuối Đợt 5"
start_old_lab
"${old[@]}" --profile tools build agent-sim
"${old[@]}" exec -T agent-management /app/edr-agent-management group create --name upgrade >/dev/null
assert_equal 'Bản cũ: kho chưa có cột ioc_keys' "$(ioc_column)" 0

# Luật đang chạy và đã ra cảnh báo trước khi nâng.
before="$(sim_certutil before)"
assert_eventually 'Bản cũ: luật certutil ra một cảnh báo số lần 3' 3 90 alert_counts "$before"

# Lab cũ cần thêm biến mật khẩu mới (nếu có) trước khi dùng compose mới.
cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
"$tmp/scripts/lab-env.sh"
load_env
active=new # Từ đây lỗi thì in log theo cấu hình mới.
UPGRADE_PHASE="$new_phase" "${new[@]}" build
UPGRADE_PHASE="$new_phase" "${new[@]}" --profile tools build agent-sim

# Một Máy chạy tệp có mã băm trước khi nâng. Agent giả lập phải là bản mới (bản cũ chưa có
# lệnh run-file), còn sự kiện đi qua đường ghi của Đợt 5.
file_agent="$(enroll_sim file)"
ran="$(new_job -e EDR_AGENT_SIM_STATE_FILE=/var/lib/edr-agent-sim/upgrade-file.db agent-sim run-file)"
file_hash="$(sed -nE "s/^run-file agent_id=$file_agent sha256=([0-9a-f]{64}) batches=1 acked=1 acked_seq=1$/\1/p" <<<"$ran")"
assert_equal 'Máy chạy tệp có mã băm và nhận Ack' "${#file_hash}" 64
assert_eventually 'Bản cũ: sự kiện chạy tệp đã vào kho' 1 90 stored_events "$file_agent"
gaps_before="$(rule_gaps)"

echo "Nâng cấp theo thứ tự triển khai của 06.17 mục 10"
# 1. Alert Management.
new_job alert-management-migrate >/dev/null
new_up alert-management
mixed="$(sim_certutil mixed)"
assert_eventually 'Alert Management mới nhận cảnh báo của Detection engine cũ' 3 120 alert_counts "$mixed"
# 2. users.d mới của ClickHouse (trần 14 câu): dựng lại kho để nạp.
new_up clickhouse
# 3. Migration ClickHouse 00004. 4. Migration PostgreSQL 00006.
new_job event-store-migrate >/dev/null
assert_equal 'Kho đã có cột ioc_keys' "$(ioc_column)" 1
new_job detection-engine-migrate >/dev/null
# 5. Mọi bản Detection engine. Agent vẫn gửi trong lúc nó được thay.
"${old[@]}" stop detection-engine
pending="$(sim_certutil pending)"
assert_eventually 'Lúc thay Detection engine: ba sự kiện certutil đã vào kho' 6 90 stored_events "$pending"
new_up detection-engine
# 6. seed tạo luật "Đối chiếu IoC", sau khi không còn bản Detection engine cũ.
new_job detection-engine-seed >/dev/null
# 7. Identity & Access. 8. API Gateway cùng Console.
new_job identity-access-migrate >/dev/null
new_up identity-access
new_up api-gateway
# Phần còn lại của hệ thống lên bản mới.
UPGRADE_PHASE="$new_phase" "${new[@]}" up -d --wait --wait-timeout 240 --remove-orphans

assert_eventually 'Sau nâng cấp: sự kiện chờ luật thành một cảnh báo số lần 3' 3 180 alert_counts "$pending"
assert_equal 'Sau nâng cấp: cảnh báo cũ không bị nhân đôi hay đếm lại' "$(alert_counts "$before")" 3
assert_equal 'Sau nâng cấp: cảnh báo lúc hai bản lẫn nhau giữ nguyên' "$(alert_counts "$mixed")" 3
assert_equal 'Sau nâng cấp: luật đang chạy không có khoảng trống mới' "$(rule_gaps)" "$gaps_before"
assert_eventually 'Sau nâng cấp: luật "Đối chiếu IoC" đang chạy' active 60 ioc_task

# Sự kiện ghi trước khi có cột ioc_keys được tính lại lúc đọc, nên đối chiếu lùi vẫn thấy.
login
imported="$(printf 'value\n%s\n' "$file_hash" | curl -sk --max-time 30 -b "$tmp/jar" -H "Origin: $upgrade_origin" \
  -H "X-CSRF-Token: $csrf" -H 'Content-Type: text/csv' --data-binary @- \
  "$upgrade_origin/api/v1/ioc/imports?list=upgrade&file=upgrade.csv&revision=0&dry_run=false")"
assert_equal 'Nhập mã băm qua Console mới' "$(grep -o '"committed":true' <<<"$imported")" '"committed":true'
assert_eventually 'Đối chiếu lùi: sự kiện ghi trước khi nâng thành cảnh báo IoC' 1 120 ioc_alerts "$file_hash"

echo "Đường lùi: tạm dừng luật Đối chiếu IoC rồi lùi Detection engine"
change_seq="$(curl -sk --max-time 15 -b "$tmp/jar" "$upgrade_origin/api/v1/rules/$ioc_rule" |
  sed -nE 's/.*"change_seq":([0-9]+).*/\1/p')"
paused="$(api_post "/rules/$ioc_rule/mode" "{\"change_seq\":$change_seq,\"mode\":\"paused\",\"confirm_untrialled\":false}")"
assert_equal 'Tạm dừng luật "Đối chiếu IoC"' "$(grep -o '"mode":"paused"' <<<"$paused" | head -1)" '"mode":"paused"'
old_up detection-engine
rolled="$(sim_certutil rolled)"
assert_eventually 'Detection engine lùi: luật của SOC vẫn ra cảnh báo số lần 3' 3 120 alert_counts "$rolled"
assert_equal 'Detection engine lùi: không có khoảng trống mới' "$(rule_gaps)" "$gaps_before"
assert_equal 'Detection engine lùi: luật "Đối chiếu IoC" vẫn đứng' "$(ioc_task)" stopped
