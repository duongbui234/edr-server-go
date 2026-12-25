#!/usr/bin/env bash
# Nâng cấp lab cuối Đợt 3 của Phase 3 có dữ liệu lên code hiện tại (Đợt 4,
# 06.23 mục 8.9): mỗi nơi ghi kiểm toán làm một thao tác trên bản cũ, nâng cấp,
# rồi kiểm mọi bản ghi cũ của sáu nơi đều có trên trang Kiểm toán, mỗi ID một
# dòng. Bài thử cũng kiểm lab cũ nâng được mà không mất dữ liệu: biến mật khẩu
# mới, topic, ACL và migration đi vào volume đã có.
#
# Biến môi trường:
#   EDR_CONSOLE_UPGRADE_PORT  cổng HTTPS của Console trên 127.0.0.1 (15443).
set -euo pipefail

project="edr-upgrade-p3-$$"
# Commit cuối của Đợt 3 trên main, trước mọi thay đổi code của Đợt 4.
old_commit=cc39d8bed72516fb134b261452d196ba5e6db21a
old_phase=dot3 # Nhãn image của lab cũ.
new_phase=new  # Nhãn image sau nâng cấp.
# shellcheck source=scripts/lib-lab-upgrade-p3.sh
source "$(dirname "$0")/lib-lab-upgrade-p3.sh"

# Sáu database có audit_events, tức sáu nơi ghi.
audit_databases=(edr_identity_access edr_agent_management edr_detection_engine edr_alert_management edr_event_search edr_dlq)

echo "Dựng lab cuối Đợt 3"
start_old_lab

# Một thao tác ở mỗi nơi ghi. Identity & Access: đăng nhập. Event Search: xem
# sự kiện. Alert Management: mở một cảnh báo không có (vẫn ghi alert.read).
# Agent Management: tạo token đăng ký bằng lệnh tại máy chủ. Detection engine:
# luật "Tình trạng phát hiện" tự ghi rule.seed lúc khởi động. Công cụ DLQ: phát
# lại một bản ghi hỏng, bị bỏ qua nhưng vẫn ghi ba dòng.
login
assert_equal 'Bản cũ: xem sự kiện' "$(get_status /events)" 200
assert_equal 'Bản cũ: mở cảnh báo không có' "$(get_status "/alerts/$(printf '0%.0s' {1..64})")" 404
"${old[@]}" exec -T agent-management /app/edr-agent-management group create --name upgrade >/dev/null
"${old[@]}" exec -T agent-management /app/edr-agent-management token create --group upgrade --max-uses 1 >/dev/null
produced="$(printf 'khong phai envelope\n' | "${old[@]}" exec -T -e RPK_USER=edr_provision \
  -e RPK_PASS="$EDR_KAFKA_PROVISION_PASSWORD" -e RPK_SASL_MECHANISM=SCRAM-SHA-256 \
  -e RPK_TLS_CA=/etc/edr/store-tls/ca.crt -e RPK_BROKERS=redpanda:9092 redpanda rpk topic produce events.raw.dlq)"
offset="$(sed -nE 's/.*at offset ([0-9]+).*/\1/p' <<<"$produced")"
replayed="$("${old[@]}" run --rm --build -T dlq replay --partition 0 --from "$offset" --to "$offset")"
grep -q '^replay request_id=' <<<"$replayed"

: >"$tmp/old-ids"
for db in "${audit_databases[@]}"; do
  ids="$(psql_admin "$db" 'SELECT id FROM audit_events')"
  if [[ -z "$ids" ]]; then
    echo "✘ bản cũ: $db chưa có bản ghi kiểm toán nào, bài thử không kiểm được nơi này" >&2
    exit 1
  fi
  echo "$ids" >>"$tmp/old-ids"
done
echo "✔ Bản cũ: cả sáu nơi có bản ghi ($(wc -l <"$tmp/old-ids") bản)"

echo "Nâng cấp lên mã hiện tại"
upgrade_lab
# Công cụ DLQ không chạy nền: lệnh này migrate database của nó rồi gửi bù.
"${new[@]}" run --rm --build -T dlq audit-flush

# missing in số ID cũ chưa có trong kho gom.
missing() {
  psql_admin edr_identity_access 'SELECT id FROM audit_archive' | sort >"$tmp/archive-ids"
  sort "$tmp/old-ids" | comm -23 - "$tmp/archive-ids" | wc -l
}
for _ in $(seq 1 60); do
  [[ "$(missing)" == 0 ]] && break
  sleep 2
done
assert_equal 'Mọi bản ghi cũ đã vào kho gom' "$(missing)" 0
assert_equal 'Kho gom không từ chối bản tin nào' \
  "$(psql_admin edr_identity_access 'SELECT count(*) FROM audit_archive_reject')" 0

# "Có trên trang": đọc qua API đúng như trang Kiểm toán, hết mọi trang.
login
python3 -I - "$upgrade_origin" "$tmp/jar" "$tmp/old-ids" <<'PY'
import collections, datetime, http.cookiejar, json, ssl, sys, urllib.parse, urllib.request

origin, jar_path, ids_path = sys.argv[1:]
jar = http.cookiejar.MozillaCookieJar()
# curl ghi cookie HttpOnly với tiền tố "#HttpOnly_" mà MozillaCookieJar bỏ qua.
cookies = []
for line in open(jar_path, encoding="utf-8"):
    fields = line.rstrip("\n").removeprefix("#HttpOnly_").split("\t")
    if len(fields) == 7:
        cookies.append(fields[5] + "=" + fields[6])
context = ssl.create_default_context()
context.check_hostname = False
context.verify_mode = ssl.CERT_NONE  # Chứng chỉ tự ký của lab, chỉ gọi 127.0.0.1.

since = (datetime.datetime.now(datetime.timezone.utc) - datetime.timedelta(days=1)).strftime("%Y-%m-%dT%H:%M:%SZ")
seen = collections.Counter()
services = {}
cursor = None
while True:
    query = {"from": since, "limit": "200"}
    if cursor:
        query["cursor"] = cursor
    request = urllib.request.Request(origin + "/api/v1/audit?" + urllib.parse.urlencode(query),
                                     headers={"Cookie": "; ".join(cookies)})
    with urllib.request.urlopen(request, context=context, timeout=15) as response:
        page = json.load(response)
    for item in page["items"]:
        seen[item["id"]] += 1
        services[item["id"]] = item["service"]
    cursor = page["next_cursor"]
    if not cursor:
        break

old = [line.strip() for line in open(ids_path, encoding="utf-8") if line.strip()]
wrong = [i for i in old if seen[i] != 1]
if wrong:
    sys.exit("✘ %d bản ghi cũ không hiện đúng một dòng trên trang, ví dụ %s (%d dòng)" % (len(wrong), wrong[0], seen[wrong[0]]))
writers = sorted({services[i] for i in old})
expected = ["agent-management", "alert-management", "detection-engine", "edr-dlq", "event-search", "identity-access"]
if writers != expected:
    sys.exit("✘ nơi ghi của bản ghi cũ trên trang: %s" % writers)
print("✔ Trang Kiểm toán hiện %d bản ghi cũ của sáu nơi, mỗi ID một dòng" % len(old))
PY
