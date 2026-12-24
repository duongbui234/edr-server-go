#!/usr/bin/env bash
# Nâng cấp lab cuối Đợt 4 của Phase 3 có dữ liệu lên code hiện tại (Đợt 5,
# LLD 9.9 mục 13), kiểm hai điều người vận hành cần:
#   1. Sự kiện ghi trước khi nâng tìm được và đếm được bằng câu truy vấn mới.
#      Bản cũ chưa có các cột tìm kiếm, nên kho phải tính chúng khi đọc.
#   2. Luật đang chạy không sót cảnh báo: sự kiện tới lúc Detection engine đã
#      dừng để nâng cấp vẫn thành cảnh báo sau khi nâng, và cảnh báo đã có
#      không bị nhân đôi.
#
# Biến môi trường:
#   EDR_CONSOLE_UPGRADE_PORT  cổng HTTPS của Console trên 127.0.0.1 (15443).
set -euo pipefail

project="edr-upgrade-p3s-$$"
# Commit cuối của Đợt 4 trên main, trước mọi thay đổi code của Đợt 5.
old_commit=241a594e982e9be1f471be185b82b83405131212
old_phase=dot4 # Nhãn image của lab cũ.
new_phase=new  # Nhãn image sau nâng cấp.
# shellcheck source=scripts/lib-lab-upgrade-p3.sh
source "$(dirname "$0")/lib-lab-upgrade-p3.sh"

# Luật mẫu certutil do job detection-engine-seed tạo, ID cố định.
certutil_rule="6f1c2b7e-0d5a-4e39-9b64-2c8d71a5e301"

# sim_certutil đăng ký một bản cài mới có tệp trạng thái tên $1 trên lab cũ, gửi
# ba sự kiện certutil -urlcache từ bản cài đó và in agent_id. Lỗi khi đăng ký
# hay gửi không đủ ba Ack.
sim_certutil() {
  local state="/var/lib/edr-agent-sim/upgrade-$1.db" token enrolled agent sent
  token="$("${old[@]}" exec -T agent-management /app/edr-agent-management token create --group upgrade --max-uses 1 --ttl 10m)"
  enrolled="$("${old[@]}" run --rm -T -e EDR_AGENT_SIM_STATE_FILE="$state" \
    -e EDR_AGENT_SIM_ENROLL_TOKEN="$token" agent-sim enroll)"
  agent="${enrolled#enrolled agent_id=}"
  sent="$("${old[@]}" run --rm -T -e EDR_AGENT_SIM_STATE_FILE="$state" agent-sim certutil)"
  if [[ "$sent" != "certutil agent_id=$agent batches=1 acked=3 acked_seq=3" ]]; then
    echo "✘ Agent giả lập của bản cũ không gửi đủ: $sent" >&2
    return 1
  fi
  echo "$agent"
}

# alert_counts in số lần của từng cảnh báo certutil của bản cài $1, cách nhau một
# dấu cách. "3" là đúng một cảnh báo gộp ba sự kiện.
alert_counts() {
  psql_admin edr_alert_management \
    "SELECT string_agg(event_count::text, ' ') FROM alert WHERE rule_id = '$certutil_rule' AND entity_value = '$1'"
}

# stored_events in số sự kiện khác nhau của bản cài $1 trong kho.
stored_events() {
  clickhouse_admin "SELECT uniqExact(event_id) FROM edr.events WHERE agent_id = '$1'"
}

# search_columns in số cột tìm kiếm process_cmd_line của bảng sự kiện: 0 ở bản
# cũ, 1 sau migration của Đợt 5.
search_columns() {
  clickhouse_admin "SELECT count() FROM system.columns WHERE database = 'edr' AND table = 'events' AND name = 'process_cmd_line'"
}

# search gửi câu truy vấn $1 (đã thoát dấu nháy cho JSON) qua API của bản mới, trong
# khoảng giờ cố định của Agent giả lập, và in phản hồi.
search() {
  curl -sk --max-time 30 -b "$tmp/jar" -H "Origin: $upgrade_origin" -H "X-CSRF-Token: $csrf" \
    -H 'Content-Type: application/json' \
    --data-binary "{\"query\":\"$1\",\"from\":\"2026-12-01T07:00:00Z\",\"to\":\"2026-12-01T09:00:00Z\"}" \
    "$upgrade_origin/api/v1/events/search"
}

echo "Dựng lab cuối Đợt 4"
start_old_lab
"${old[@]}" --profile tools build agent-sim
"${old[@]}" exec -T agent-management /app/edr-agent-management group create --name upgrade >/dev/null
assert_equal 'Bản cũ: kho chưa có cột tìm kiếm' "$(search_columns)" 0

# Luật đang chạy và đã ra cảnh báo trước khi nâng.
before="$(sim_certutil before)"
assert_eventually 'Bản cũ: luật certutil ra một cảnh báo số lần 3' 3 90 alert_counts "$before"

# Detection engine dừng trước để nâng cấp, trong khi Agent vẫn gửi: sự kiện của
# bản cài thứ hai nằm trong kho mà chưa luật nào đọc.
"${old[@]}" stop detection-engine
pending="$(sim_certutil pending)"
assert_eventually 'Bản cũ: ba sự kiện mới đã vào kho' 3 90 stored_events "$pending"
assert_equal 'Bản cũ: chưa có cảnh báo cho sự kiện gửi lúc luật dừng' "$(alert_counts "$pending")" ""

echo "Nâng cấp lên mã hiện tại"
upgrade_lab

assert_equal 'Sau nâng cấp: kho đã có cột tìm kiếm' "$(search_columns)" 1
assert_eventually 'Sau nâng cấp: sự kiện chờ luật thành một cảnh báo số lần 3' 3 180 alert_counts "$pending"
assert_equal 'Sau nâng cấp: cảnh báo cũ không bị nhân đôi hay đếm lại' "$(alert_counts "$before")" 3

# Sự kiện cũ tìm và đếm được bằng câu mới: ba sự kiện của mỗi bản cài.
login
found="$(search 'process.cmd_line=\"*urlcache*\"')"
assert_equal 'Sau nâng cấp: tìm thấy đủ sáu sự kiện cũ bằng dòng lệnh' \
  "$(grep -oE '"event_id":"[a-f0-9]{64}"' <<<"$found" | sort -u | wc -l)" 6
counted="$(search 'process.name=\"certutil.exe\" | stats count by process.name')"
assert_equal 'Sau nâng cấp: đếm theo tên tiến trình trên sự kiện cũ' \
  "$(grep -oF '"items":[{"value":"certutil.exe","count":6}]' <<<"$counted")" \
  '"items":[{"value":"certutil.exe","count":6}]'
