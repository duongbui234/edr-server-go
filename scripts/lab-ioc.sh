#!/usr/bin/env bash
# make lab-ioc: nguồn IoC cỡ thật, và khôi phục ba database khi SIEM, email và nguồn IoC đều đang chạy (LLD 06.22
# mục 35–45, 06.17 mục 20–29, ticket 27 Phase 5).
#
# Bài chạy trên một project Compose tạm rồi dọn đúng project đó; lab làm việc edr-lab không bị đụng tới. Ca đầu cuối
# cỡ nhỏ (lỗi TLS, địa chỉ bị chặn, thu hồi, quét bí mật) ở lab-smoke. Các ca:
#   1. Nguồn 20.000 IoC: từ lúc bấm Bật tới lúc cả danh sách có hiệu lực không quá 5 phút (ngưỡng Q40). Tệp chạy
#      trước khi bật ra cảnh báo nhờ đối chiếu lùi, tới SIEM và hộp thư. Trong lúc giao, sự kiện mới khớp danh sách
#      nhập tay vẫn thành cảnh báo trong 10 giây kể từ lúc vào kho (ngưỡng Phase 3).
#   2. Nguồn trả về ít hơn một nửa: danh sách cũ còn nguyên, có cảnh báo hệ thống, Administrator áp thì mới gỡ.
#   3. Khôi phục Integration Service một mình: cấu hình lùi lại, danh sách của nguồn khai sau bản sao gỡ được bằng
#      lệnh vận hành. Rồi khôi phục cả Detection engine, Alert Management, Integration Service (đúng thứ tự đó) về
#      cùng một bản sao: nguồn tự kéo lại IoC phát hành sau bản sao, cảnh báo sau bản sao trở lại với đúng ID và
#      SIEM nhận lại nó với cùng ID bản tin.
#   4. Tắt nguồn thì IoC đã nhận còn được đối chiếu; xoá nguồn thì danh sách mất, cảnh báo cũ vẫn mở được.
#   5. Nguồn 37.000 IoC cạnh 9.000 IoC nhập tay: nguồn giữ 20.000 chỉ dấu mới nhất, trang Tích hợp ghi đã bỏ 17.000, và
#      nhập tay vẫn được (ngưỡng Q40, ticket 25).
#
# Biến môi trường:
#   EDR_IOC_LAB_PROJECT  tên project Compose tạm (edr-ioc-<pid>). Project này bị xoá cả volume khi script kết thúc,
#                        nên tên trùng lab làm việc (COMPOSE_PROJECT_NAME, mặc định edr-lab) bị từ chối.
#   EDR_IOC_LAB_PORT     cổng HTTPS của API Gateway trên 127.0.0.1 (13443).
#
# Mỗi kiểm tra in ✔ hoặc ✘; có ✘ thì thoát mã 1 và in log của project.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)" # Gốc repo.
tmp="$(mktemp -d)"                       # .env, chứng chỉ, cookie và bản sao lưu của riêng lần chạy này.
project="${EDR_IOC_LAB_PROJECT:-edr-ioc-$$}"
# cleanup xoá cả volume của project: tên trùng lab làm việc sẽ xoá dữ liệu của nó, nên dừng trước khi đụng Docker.
if [[ "$project" == "${COMPOSE_PROJECT_NAME:-edr-lab}" || "$project" == edr-lab ]]; then
  echo "EDR_IOC_LAB_PROJECT=$project trùng lab làm việc; chọn tên project khác" >&2
  rmdir "$tmp"
  exit 2
fi
port="${EDR_IOC_LAB_PORT:-13443}"
base="https://127.0.0.1:$port"
lab_api="$base" # Cho lib-lab-ioc.sh.
env_file="$tmp/deploy/compose/.env"
override="$tmp/override.yaml"
sim_log="$tmp/sim.log" # stderr của Agent giả lập, in ra khi bài lỗi.
compose=(docker compose -p "$project" --env-file "$env_file" -f "$root/deploy/compose/compose.yaml" -f "$override")
wave=20000 # Số IoC của nguồn lớn: ngưỡng Q40, cũng là trần mặc định của một nguồn.
failed=0
started=$SECONDS

# cleanup dọn đúng project tạm, kể cả container một lần của "compose run". Lỗi thì in log trước khi dọn.
cleanup() {
  local status=$?
  if [[ -f "$override" && -f "$env_file" ]]; then
    if ((status != 0)); then
      "${compose[@]}" logs --tail 80 --no-color integration-service detection-engine alert-management api-gateway >&2 || true
      [[ -f "$sim_log" ]] && tail -n 40 "$sim_log" >&2
    fi
    docker ps -aq --filter "label=com.docker.compose.project=$project" --filter "label=com.docker.compose.oneoff=True" |
      xargs -r docker rm -f >/dev/null 2>&1 || true
    "${compose[@]}" --profile tools down -v --remove-orphans >/dev/null 2>&1 || true
    docker volume ls -q --filter "label=com.docker.compose.project=$project" | xargs -r docker volume rm >/dev/null 2>&1 || true
  fi
  rm -rf "$tmp"
}
trap cleanup EXIT

# check in kết quả một kiểm tra: $1 = mô tả, phần còn lại = lệnh thoát 0 khi đạt.
check() {
  local desc="$1"; shift
  if "$@" >/dev/null 2>&1; then
    echo "  ✔ $desc"
  else
    echo "  ✘ $desc"
    failed=$((failed + 1))
  fi
}

# require như check nhưng dừng cả bài khi không đạt: các bước sau cần kết quả này.
require() {
  local desc="$1"; shift
  if ! "$@" >/dev/null 2>&1; then
    echo "  ✘ $desc (dừng: các bước sau phụ thuộc bước này)"
    exit 1
  fi
  echo "  ✔ $desc"
}

# eventually chạy lệnh (phần sau $1) mỗi giây tới khi đạt, tối đa $1 giây.
eventually() {
  local deadline=$((SECONDS + $1))
  shift
  until "$@"; do
    ((SECONDS < deadline)) || return 1
    sleep 1
  done
}

# fails đạt khi lệnh thất bại.
fails() { ! "$@"; }

# psql_super chạy câu SQL $2 trên database $1 bằng superuser của lab, in kết quả không kèm khung.
psql_super() {
  "${compose[@]}" exec -T -e PGPASSWORD="$EDR_POSTGRES_PASSWORD" postgres \
    psql -h 127.0.0.1 -U postgres -d "$1" -v ON_ERROR_STOP=1 -tAc "$2"
}
# integration_sql cho lib-lab-ioc.sh: đổi giờ kéo của nguồn.
integration_sql() { psql_super edr_integration_service "$1"; }

# clickhouse_sql chạy câu SQL $1 bằng tài khoản quản trị của lab.
clickhouse_sql() {
  "${compose[@]}" exec -T -e CLICKHOUSE_PASSWORD="$EDR_CLICKHOUSE_PASSWORD" clickhouse \
    clickhouse-client --host 127.0.0.1 --user "$EDR_CLICKHOUSE_USER" -q "$1"
}

# alert_topic in "<AlertID> <giờ lên topic, mili giây>" của mọi bản tin đang có trên topic alert.
alert_topic() {
  timeout 60 "${compose[@]}" exec -T -e RPK_USER=edr_provision -e RPK_PASS="$EDR_KAFKA_PROVISION_PASSWORD" \
    -e RPK_SASL_MECHANISM=SCRAM-SHA-256 -e RPK_TLS_CA=/etc/edr/store-tls/ca.crt -e RPK_BROKERS=redpanda:9092 \
    redpanda rpk topic consume alert --offset :end --format '%k %d\n'
}

# console_curl gọi API Gateway như trình duyệt cùng origin (-k: chứng chỉ tự ký của lab).
console_curl() { curl -sk --max-time 30 -H "Origin: $base" "$@"; }

# api_send gửi thân JSON từ stdin tới $2 (đường dẫn sau /api/v1) bằng phương thức $1, và in thân trả lời.
api_send() {
  console_curl -b "$jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' -X "$1" --data-binary @- "$base/api/v1$2"
}
# api_get đọc $1 (đường dẫn sau /api/v1).
api_get() { console_curl -b "$jar" "$base/api/v1$1"; }

# wait_ready chờ /readyz của các dịch vụ nhận và đọc dữ liệu, tối đa 90 giây.
wait_ready() {
  local deadline=$((SECONDS + 90)) svc
  for svc in agent-management agent-gateway identity-access event-search alert-management detection-engine \
    integration-service update-service api-gateway; do
    until "${compose[@]}" exec -T "$svc" "/app/edr-$svc" healthcheck >/dev/null 2>&1; do
      ((SECONDS < deadline)) || return 1
      sleep 1
    done
  done
}

# file_hash in SHA-256 của tệp mà kịch bản run-file chạy với seed $1 (internal/agentsim.RunFileSHA256), để khai nó
# làm IoC trước khi có Máy nào chạy.
file_hash() { printf 'tệp thử run-file của EDR Agent giả lập, seed=%d' "$1" | sha256sum | cut -d' ' -f1; }

# ran_file cho Máy tên $1 chạy tệp của seed $2 và in agent_id; Máy chưa có thì đăng ký trước. Không in gì khi server
# không xác nhận sự kiện, hoặc mã băm khác với file_hash.
ran_file() {
  local out
  out="$(EDR_AGENT_SIM_ENROLL_TOKEN="$token" "${compose[@]}" run --rm -T --no-deps -e EDR_AGENT_SIM_ENROLL_TOKEN \
    -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/$1.db" -e EDR_AGENT_SIM_HOSTNAME="$1" -e EDR_AGENT_SIM_SEED="$2" \
    agent-sim run-file 2>>"$sim_log")" || return 0
  sed -nE "s/^run-file agent_id=([0-9a-f-]{36}) sha256=$(file_hash "$2") batches=1 acked=1 .*/\1/p" <<<"$out"
}

# scanned_past đạt khi sự kiện của bản cài $1 đã vào kho và mốc của luật "Đối chiếu IoC" đã qua giờ ghi kho của nó:
# từ lúc đó chỉ đối chiếu lùi mới tìm ra nó.
ioc_rule=b3f1c8a2-6d4e-4f59-8a17-2c9e5d0b6f84 # ledger.IocRuleID, do seed tạo.
scanned_past() {
  local stored mark
  stored="$(clickhouse_sql "SELECT toUnixTimestamp64Milli(max(ingest_time)) FROM edr.events WHERE agent_id = '$1' HAVING count() > 0")"
  mark="$(psql_super edr_detection_engine \
    "SELECT floor(extract(epoch FROM scan_from) * 1000)::bigint FROM scan_task WHERE rule_id = '$ioc_rule' AND kind = 'live'")"
  [[ -n "$stored" && -n "$mark" ]] && ((mark > stored))
}

# alert_id in ID cảnh báo IoC của giá trị $1 trên bản cài $2; rỗng khi chưa có.
alert_id() {
  psql_super edr_alert_management "SELECT encode(a.alert_id, 'hex') FROM alert a JOIN alert_agent g USING (alert_id)
    WHERE a.source = 'ioc' AND a.ioc_value = '$1' AND g.agent_id = '$2'"
}
# alerted đạt khi có cảnh báo đó và API chi tiết trả đúng giá trị cùng tên danh sách $3.
alerted() {
  local id
  id="$(alert_id "$1" "$2")"
  [[ "$id" =~ ^[0-9a-f]{64}$ ]] &&
    api_get "/alerts/$id" | jq -e --arg value "$1" --arg list "$3" '.ioc.value == $value and .ioc.lists == [$list]' >/dev/null
}

# siem_ids in ID bản tin của từng dòng mà SIEM đã nhận cho cảnh báo $1, mỗi dòng một ID.
siem_ids() {
  "${compose[@]}" exec -T siem-receiver bash -c 'cat /usr/share/filebeat/data/siem/events*' |
    jq -r --arg id "$1" 'select(.cef.extensions.deviceCustomString1 == $id) | .cef.extensions.externalId'
}
# siem_has đạt khi SIEM đã nhận ít nhất $2 dòng của cảnh báo $1, tất cả cùng một ID bản tin.
siem_has() {
  local ids
  ids="$(siem_ids "$1")"
  (($(grep -c . <<<"$ids") >= $2)) && [[ "$(sort -u <<<"$ids" | wc -l)" == 1 ]]
}

# mail_bodies in thân của mọi thư mà máy chủ thư giả giữ và có liên kết tới cảnh báo $1.
mail_bodies() {
  local id
  "${compose[@]}" exec -T mail-receiver wget -qO- 'http://127.0.0.1:8025/api/v1/messages?limit=1000' | jq -r '.messages[].ID' |
    while read -r id; do
      # </dev/null: "compose exec" đọc stdin và sẽ nuốt các dòng còn lại của vòng.
      "${compose[@]}" exec -T mail-receiver wget -qO- "http://127.0.0.1:8025/api/v1/message/$id" </dev/null |
        jq -r --arg link "/alerts/$1" 'select(.Text | contains($link)) | .Text'
    done
}
# mailed đạt khi có thư về cảnh báo $1.
mailed() { grep -q . <<<"$(mail_bodies "$1")"; }

# active_values in số IoC đang hiệu lực của danh sách tên $1; rỗng khi không có danh sách.
active_values() { api_get /ioc/lists | jq -r --arg name "$1" '.items[] | select(.name == $name) | .active'; }
# active_is đạt khi con số đó là $2.
active_is() { [[ "$(active_values "$1")" == "$2" ]]; }

for tool in jq curl openssl sha256sum join awk; do
  command -v "$tool" >/dev/null || { echo "lab-ioc cần $tool" >&2; exit 1; }
done

# Môi trường tạm: .env với mật khẩu ngẫu nhiên và chứng chỉ riêng của kho, SIEM, máy chủ thư và server TAXII.
mkdir -p "$tmp/scripts" "$tmp/deploy/compose"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
bash "$tmp/scripts/lab-env.sh" >/dev/null
export EDR_STORE_TLS_DIR="$tmp/deploy/compose/store-tls"
receiver_tls="$tmp/deploy/compose/receiver-tls"
mail_tls="$tmp/deploy/compose/mail-tls"
taxii_ca="$tmp/deploy/compose/taxii-tls/ca.crt"

# Agent chỉ chạy từ mạng Compose; HTTPS duy nhất trên loopback với origin chính xác để IAM kiểm Origin khi ghi, và để
# thư dựng được liên kết.
cat >"$override" <<YAML
services:
  agent-gateway:
    ports: !reset []
  api-gateway:
    environment:
      EDR_API_GATEWAY_ORIGIN: '$base'
    ports: !override ['127.0.0.1:$port:8443']
  identity-access:
    environment:
      EDR_IDENTITY_ACCESS_CONSOLE_ORIGIN: '$base'
  integration-service:
    environment:
      EDR_API_GATEWAY_ORIGIN: '$base'
YAML

set -a
# shellcheck disable=SC1090 # đường dẫn tính lúc chạy
source "$env_file"
set +a
# shellcheck source=scripts/lib-lab-ioc.sh
source "$root/scripts/lib-lab-ioc.sh"

echo "Dựng lab tạm $project…"
"${compose[@]}" build agent-sim >/dev/null # Trước, để log build không lẫn vào kết quả của lệnh chạy sau.
"${compose[@]}" up -d --build --wait --wait-timeout 300 >/dev/null
require "mọi dịch vụ sẵn sàng" wait_ready

admin_pw="ioc-$(head -c 18 /dev/urandom | base64 | tr -d '/+=')"
"${compose[@]}" exec -T identity-access /app/edr-identity-access admin init \
  --username edr-ioc-admin --password-file /dev/stdin <<<"$admin_pw" >/dev/null
jar="$tmp/admin.jar"
# Mật khẩu đi qua biến môi trường và stdin nên không nằm trong danh sách tiến trình.
csrf="$(PASSWORD="$admin_pw" jq -cn '{username: "edr-ioc-admin", password: env.PASSWORD}' |
  console_curl -c "$jar" -H 'Content-Type: application/json' --data-binary @- "$base/api/v1/auth/login" |
  jq -r '.csrf_token // empty')"
require "Administrator đăng nhập qua HTTPS" test -n "$csrf"
"${compose[@]}" exec -T agent-management /app/edr-agent-management group create --name lab-ioc >/dev/null
token="$("${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group lab-ioc --max-uses 50 --ttl 2h)"

# SIEM và email bật từ đầu, để cảnh báo IoC đi hết ba kết nối và bản sao lưu có đủ cả ba.
siem_connected() { api_get /integrations | jq -e '.siem.state == "connected"' >/dev/null; }
require "khai SIEM và bật gửi" grep -q '"version":1' <(jq -n --rawfile ca "$receiver_tls/ca.crt" \
  --rawfile cert "$receiver_tls/edr-client.crt" --rawfile key "$receiver_tls/edr-client.key" \
  '{version: 0, host: "siem.lab", port: 6514, min_severity: 2, enabled: true, ca_pem: $ca,
    client_certificate: {remove: false, cert_pem: $cert, key_pem: $key}}' | api_send PUT /integrations/siem)
require "SIEM thành Đang gửi" eventually 90 siem_connected
require "khai máy chủ thư và bật gửi" grep -q '"version":1' <(jq -n --rawfile ca "$mail_tls/ca.crt" \
  --rawfile auth "$mail_tls/auth" '($auth | rtrimstr("\n") | split(":")) as $account
    | {version: 0, host: "mail.lab", port: 587, tls_mode: "starttls", ca_pem: $ca, username: $account[0],
       password: ($account[1:] | join(":")), from_address: "edr-server@example.test", enabled: true}' |
  api_send PUT /integrations/smtp)
require "tạo quy tắc email cho cảnh báo IoC từ mức Cao" jq -e '.rule_id != null' <(api_send POST /email-rules <<<'{"name":"IoC",
  "min_severity":4,"group_id":"","sources":["ioc"],"recipients":["soc@example.test"],"digest_minutes":1,"enabled":true}')

echo "1. Nguồn $wave IoC: có hiệu lực trong 5 phút, sự kiện mới không phải chờ"
# Seed của các tệp: 1 đã chạy trước khi nguồn có mã băm của nó; 2 nằm ở danh sách nhập tay; 3 chỉ nguồn phát hành sau
# bản sao lưu mới có; 4 nằm trong nguồn nhưng chưa Máy nào chạy.
known="$(file_hash 1)" manual="$(file_hash 2)" later="$(file_hash 3)" quiet="$(file_hash 4)"
old_agent="$(ran_file KT-CU 1)"
require "KT-CU chạy một tệp trước khi có IoC" test -n "$old_agent"
require "nhập tay một IoC" grep -q '"committed":true' <(printf 'type,value,severity\nsha256,%s,high\n' "$manual" |
  console_curl -b "$jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: text/csv' --data-binary @- \
    "$base/api/v1/ioc/imports?list=nhap-tay&file=tay.csv&revision=0&dry_run=false")
# Giờ tạo của mọi chỉ dấu: hôm qua, tính một lần để hai lần nạp ra cùng nội dung. Ghi cứng một ngày thì sau 90 ngày chỉ
# dấu hết hạn sống và lab hỏng.
fed_at="$(date -u -d '1 day ago' +%Y-%m-%dT00:00:00.000000Z)"
# feed in $1 chỉ dấu của nguồn: số 1 và 2 là mã băm của tệp 1 và 4, còn lại là mã băm dựng từ số thứ tự.
feed() {
  local at="$fed_at"
  printf "%d\t$at\t[file:hashes.'SHA-256' = '%s']\n" 1 "$known" 2 "$quiet"
  seq 3 "$1" | awk -v at="$at" '{ printf "%d\t%s\t[file:hashes.\x27SHA-256\x27 = \x27%064x\x27]\n", $1, at, $1 }'
}
feed "$wave" >"$tmp/feed.tsv"
require "server TAXII giả lập có $wave chỉ dấu, 1.000 một trang" taxii_publish 1000 <"$tmp/feed.tsv"
require "khai nguồn" source_saved "Nguồn lớn" taxii.lab "$taxii_ca" "$taxii_password"
require "kéo thử được" source_test_is '.error_code == "" and .accepted > 0'
require "sự kiện của KT-CU đã vào kho và đối chiếu sự kiện mới đã đi qua nó" eventually 60 scanned_past "$old_agent"
# Mười Máy lần lượt chạy tệp có trong danh sách nhập tay, trải ra trước, trong và sau lúc giao 20.000 IoC.
fresh=10
for number in $(seq 1 "$fresh"); do ran_file "KT-MOI-$number" 2; done >"$tmp/fresh.agents" &
fresh_job=$!
sleep 3
began="$(date +%s%3N)"
require "bật nguồn" source_toggled enable
require "danh sách có đủ $wave IoC trong 5 phút" eventually 300 source_is ".last_error_code == \"\" and .in_list == $wave"
effective=$(($(date +%s%3N) - began))
echo "  đo: từ lúc bấm Bật tới lúc $wave IoC có hiệu lực: $effective ms, gồm tối đa 5 giây chờ vòng kéo (hạn Q40: 300000 ms)"
check "$wave IoC có hiệu lực trong 5 phút" test "$effective" -le 300000
check "đối chiếu lùi: tệp KT-CU đã chạy thành cảnh báo mang tên nguồn" eventually 120 alerted "$known" "$old_agent" "Nguồn lớn"
echo "  đo: từ lúc bấm Bật tới lúc có cảnh báo của lần chạy cũ: $(($(date +%s%3N) - began)) ms"
known_alert="$(alert_id "$known" "$old_agent")"
check "SIEM nhận cảnh báo đó" eventually 60 siem_has "${known_alert:-khong-co}" 1
check "hộp thư nhận thư về cảnh báo đó" eventually 120 mailed "${known_alert:-khong-co}"
check "thư không có giá trị IoC" fails grep -qF "$known" <<<"$(mail_bodies "${known_alert:-khong-co}")"
wait "$fresh_job"
require "cả $fresh Máy chạy tệp ở danh sách nhập tay đều được xác nhận" test "$(grep -c . "$tmp/fresh.agents")" -eq "$fresh"
# fresh_alerts in "<AlertID> <agent_id>" của cảnh báo từ danh sách nhập tay.
fresh_alerts() {
  psql_super edr_alert_management "SELECT encode(a.alert_id, 'hex') || ' ' || g.agent_id FROM alert a
    JOIN alert_agent g USING (alert_id) WHERE a.source = 'ioc' AND a.ioc_value = '$manual'"
}
fresh_all() { [[ "$(fresh_alerts | grep -c .)" == "$fresh" ]]; }
require "cả $fresh lần chạy thành cảnh báo" eventually 60 fresh_all
# Độ trễ: từ lúc sự kiện ghi vào kho (giờ của ClickHouse) tới lúc bản tin lên topic alert (giờ của Redpanda). Hai
# container cùng một máy nên cùng một đồng hồ. Một AlertID có thể có nhiều bản tin: lấy bản đầu.
clickhouse_sql "SELECT agent_id, toUnixTimestamp64Milli(min(ingest_time)) FROM edr.events WHERE class_uid = 1007 GROUP BY agent_id" |
  tr '\t' ' ' | sort >"$tmp/stored"
join <(fresh_alerts | sort) <(alert_topic | sort -k1,1 -k2,2n | awk '!seen[$1]++') | awk '{ print $2, $3 }' | sort |
  join "$tmp/stored" - | awk '{ print $3 - $2 }' | sort -n >"$tmp/latency.ms"
slowest="$(tail -1 "$tmp/latency.ms")"
# Số đo trên chỉ nói được điều gì khi có lần chạy rơi đúng vào lúc đang giao. Đếm số Máy của loạt này có sự kiện vào kho
# trong khoảng từ lúc bấm Bật (began) tới lúc danh sách đủ (began + effective). Giờ của ClickHouse và của shell này là một
# đồng hồ vì cùng một máy.
overlapped="$(fresh_alerts | awk '{ print $2 }' | sort -u | join - "$tmp/stored" |
  awk -v from="$began" -v to="$((began + effective))" '$2 >= from && $2 <= to' | wc -l)"
echo "  đo: $overlapped trong $fresh lần chạy vào kho đúng lúc đang giao $wave IoC"
check "có lần chạy rơi vào lúc đang giao $wave IoC" test "$overlapped" -ge 1
echo "  đo: sự kiện mới trong lúc giao $wave IoC, từ lúc vào kho tới lúc cảnh báo lên topic, $(wc -l <"$tmp/latency.ms") lần:" \
  "p50 $(sed -n "$(((fresh + 1) / 2))p" "$tmp/latency.ms") ms, lớn nhất ${slowest:-?} ms (hạn Phase 3: 10000 ms)"
check "sự kiện mới thành cảnh báo trong 10 giây" test "$(wc -l <"$tmp/latency.ms")" -eq "$fresh" -a "${slowest:-999999}" -le 10000

echo "2. Nguồn trả về ít hơn một nửa: giữ danh sách cũ và hỏi Administrator"
kept=9000
feed "$kept" >"$tmp/feed.tsv"
require "nguồn chỉ còn $kept chỉ dấu" taxii_publish 1000 <"$tmp/feed.tsv"
require "kéo toàn bộ như mỗi đêm xong" source_pull nightly
check "bản kéo chờ xác nhận nêu sẽ mất $((wave - kept)) IoC, danh sách cũ còn nguyên" \
  source_is ".held.current == $wave and .held.would_remove == $((wave - kept)) and .in_list == $wave"
# held_alerted đạt khi API có cảnh báo hệ thống "bản kéo chờ xác nhận" (alertcontract.KindIocPullHeld).
held_alerted() {
  api_get '/alerts?status=new,in_progress&rule_id=e9dfecf3-5680-4874-b00d-5572d16deb33' |
    jq -e '.items | length == 1 and .[0].entity_value == "ioc:Nguồn lớn"' >/dev/null
}
check "có cảnh báo hệ thống cho bản kéo đó" eventually 90 held_alerted
held="$(source_status | jq -c '.held | {pull_id, would_remove, accept: true}')"
check "áp bản kéo: gỡ đúng $((wave - kept)) IoC" jq -e ".removed_values == $((wave - kept))" <(source_api POST "/$source_id/pull" "$held")
check "danh sách còn $kept IoC, hết bản chờ" eventually 60 source_is ".held == null and .in_list == $kept"

echo "3. Khôi phục Integration Service một mình, rồi cả ba database về cùng một bản sao"
# lab_restore chạy thủ tục khôi phục của dịch vụ $1; phần còn lại là lệnh con và tệp của lab-restore.sh.
lab_restore() {
  local service="$1"
  shift
  EDR_RESTORE_SERVICE="$service" "$root/scripts/lab-restore.sh" "$@" "${compose[@]}"
}
# Thứ tự khôi phục cả ba, đúng lab-restore.sh: Integration Service sau cùng, để lần kéo lại toàn bộ mà nó bắt buộc
# được giao vào Detection engine đã lùi.
databases=(detection-engine alert-management integration-service)
for service in "${databases[@]}"; do
  require "sao lưu database của $service" lab_restore "$service" backup "$tmp/$service.dump"
done
# Sau bản sao: nguồn phát hành thêm một IoC và một Máy chạy đúng tệp đó; có thêm một nguồn; SIEM bị đổi mức.
{ cat "$tmp/feed.tsv"; printf "%d\t%s\t[file:hashes.'SHA-256' = '%s']\n" "$((wave + 1))" "$(stix_now)" "$later"; } >"$tmp/feed-later.tsv"
require "nguồn phát hành thêm một IoC sau bản sao" taxii_publish 1000 <"$tmp/feed-later.tsv"
require "kéo phần mới xong" source_pull hourly
require "IoC đó đã có hiệu lực" ioc_state_is "$later" active
late_agent="$(ran_file KT-SAU 3)"
require "KT-SAU chạy tệp đó" test -n "$late_agent"
require "lần chạy đó thành cảnh báo" eventually 60 alerted "$later" "$late_agent" "Nguồn lớn"
late_alert="$(alert_id "$later" "$late_agent")"
require "SIEM nhận cảnh báo đó" eventually 60 siem_has "$late_alert" 1
require "hộp thư nhận thư về cảnh báo đó" eventually 120 mailed "$late_alert"
kept_source="$source_id" kept_version="$source_version"
source_id="" source_version=0
require "khai thêm một nguồn sau bản sao" source_saved "Nguồn sau bản sao" taxii.lab "$taxii_ca" "$taxii_password"
require "kéo thử nguồn đó" source_test_is '.error_code == ""'
require "bật nguồn đó" source_toggled enable
require "nguồn đó có danh sách" eventually 90 source_is ".in_list == $((kept + 1))"
orphan="$source_id"
source_id="$kept_source" source_version="$kept_version"

require "khôi phục Integration Service" lab_restore integration-service restore "$tmp/integration-service.dump"
# orphan_listed đạt khi Detection engine còn giữ danh sách của nguồn $orphan.
orphan_listed() { "${compose[@]}" exec -T detection-engine /app/edr-detection-engine ioc-source list | grep -qF "$orphan"; }
# orphan_gone đạt khi lệnh liệt kê chạy được và không còn nêu $orphan. Không dùng "fails orphan_listed": lệnh exec hỏng
# (container đang dừng) cũng làm orphan_listed lỗi, và phép thử sẽ đạt dù danh sách vẫn còn.
orphan_gone() {
  local listed
  listed="$("${compose[@]}" exec -T detection-engine /app/edr-detection-engine ioc-source list)" || return 1
  ! grep -qF "$orphan" <<<"$listed"
}
integration_back() { api_get /integrations | jq -e '.ioc_sources | length > 0' >/dev/null; }
require "trang Tích hợp đọc lại được tình trạng nguồn" eventually 90 integration_back
check "nguồn khai sau bản sao mất cấu hình nhưng danh sách của nó còn" test \
  "$(api_get /integrations/ioc-sources | jq -r --arg id "$orphan" 'any(.sources[]; .source_id == $id)')" = false \
  -a "$(orphan_listed && echo co)" = co
check "gỡ danh sách mồ côi bằng lệnh vận hành" \
  "${compose[@]}" exec -T detection-engine /app/edr-detection-engine ioc-source delete "$orphan"
check "danh sách mồ côi đã hết" orphan_gone
# Cả ba về cùng bản sao, theo đúng thứ tự của databases. Integration Service được khôi phục lại lần nữa: lượt kéo
# toàn bộ sau lần trên đã giao vào Detection engine chưa lùi.
for service in "${databases[@]}"; do
  require "cả ba: khôi phục $service" lab_restore "$service" restore "$tmp/$service.dump"
done
require "mọi dịch vụ sẵn sàng sau khi khôi phục" wait_ready
# Bản sao chưa có IoC phát hành sau nó: lab-restore.sh buộc kéo lại toàn bộ nên nó về mà không ai phải bấm gì.
check "nguồn tự kéo lại: có đủ $((kept + 1)) IoC" eventually 180 source_is ".last_error_code == \"\" and .in_list == $((kept + 1))"
check "IoC phát hành sau bản sao có hiệu lực lại" eventually 60 ioc_state_is "$later" active
check "cảnh báo sau bản sao trở lại với đúng ID" eventually 120 alerted "$later" "$late_agent" "Nguồn lớn"
check "ID của nó không đổi" test "$(alert_id "$later" "$late_agent")" = "$late_alert"
check "SIEM nối lại và nhận lại dòng của cảnh báo đó, cùng ID bản tin" eventually 120 siem_has "$late_alert" 2
check "cảnh báo trước bản sao còn nguyên" alerted "$known" "$old_agent" "Nguồn lớn"
check "danh sách nhập tay còn nguyên" active_is nhap-tay 1
again_agent="$(ran_file KT-LAI 3)"
check "sau khi khôi phục: KT-LAI chạy tệp đó thì ra cảnh báo" eventually 90 alerted "$later" "${again_agent:-khong-co}" "Nguồn lớn"
again_alert="$(alert_id "$later" "${again_agent:-khong-co}" || true)"
check "sau khi khôi phục: cảnh báo mới tới SIEM" eventually 60 siem_has "${again_alert:-khong-co}" 1
check "sau khi khôi phục: cảnh báo mới tới hộp thư" eventually 120 mailed "${again_alert:-khong-co}"
echo "  đo: thư về cảnh báo phát sau bản sao: $(grep -c "/alerts/$late_alert" <<<"$(mail_bodies "$late_alert")") (từ 1; thư thêm là gửi lại sau khôi phục)"

echo "4. Tắt rồi xoá nguồn"
source_version="$(api_get /integrations/ioc-sources | jq -r --arg id "$source_id" '.sources[] | select(.source_id == $id) | .version')"
check "tắt nguồn" source_toggled disable
check "nguồn tắt: IoC đã nhận vẫn trong danh sách" test "$(active_values "Nguồn lớn")" = "$((kept + 1))"
off_agent="$(ran_file KT-TAT 4)"
check "nguồn tắt: Máy chạy tệp có trong danh sách vẫn ra cảnh báo" eventually 60 alerted "$quiet" "${off_agent:-khong-co}" "Nguồn lớn"
check "xoá nguồn gỡ cả $((kept + 1)) IoC" jq -e ".removed_values == $((kept + 1)) and (.list_removal_pending | not)" \
  <(source_api DELETE "/$source_id?version=$source_version")
check "danh sách của nguồn không còn" test -z "$(active_values "Nguồn lớn")"
check "danh sách nhập tay không bị đụng tới" active_is nhap-tay 1
check "cảnh báo cũ từ nguồn đã xoá vẫn mở được" alerted "$known" "$old_agent" "Nguồn lớn"

echo "5. Nguồn 37.000 IoC cạnh 9.000 IoC nhập tay"
hand=9000 large=37000
# import_csv nhập tệp CSV ở stdin vào danh sách mới tên $1, và in thân trả lời.
import_csv() {
  console_curl --max-time 120 -b "$jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: text/csv' --data-binary @- \
    "$base/api/v1/ioc/imports?list=$1&file=$1.csv&revision=0&dry_run=false"
}
# hand_rows in tệp nhập tay: mã băm dựng từ 1.000.000 cộng số thứ tự, không trùng giá trị nào của nguồn.
hand_rows() { printf 'type,value,severity\n'; seq 1 "$hand" | awk '{ printf "sha256,%064x,high\n", 1000000 + $1 }'; }
require "nhập tay $hand IoC" grep -q '"committed":true' <(hand_rows | import_csv tay-lon)
# Chỉ dấu số i có "modified" là 00:00:00 hôm qua cộng i giây, nên số lớn hơn là mới hơn.
seq 1 "$large" | awk -v day="${fed_at%T*}" \
  '{ at = sprintf("%sT%02d:%02d:%02d.000000Z", day, $1 / 3600, ($1 / 60) % 60, $1 % 60)
     printf "%d\t%s\t[file:hashes.\x27SHA-256\x27 = \x27%064x\x27]\n", $1, at, 2000000 + $1 }' >"$tmp/feed.tsv"
require "server TAXII giả lập có $large chỉ dấu" taxii_publish 1000 <"$tmp/feed.tsv"
source_id="" source_version=0 # Nguồn mới: source_saved gọi POST.
require "khai nguồn" source_saved "Nguồn quá trần" taxii.lab "$taxii_ca" "$taxii_password"
require "kéo thử được" source_test_is '.error_code == "" and .accepted > 0'
require "bật nguồn" source_toggled enable
check "trang Tích hợp: nhận $large, trong danh sách $wave, bỏ vì trần $((large - wave))" eventually 300 source_is \
  ".last_error_code == \"\" and .accepted == $large and .in_list == $wave and .dropped == $((large - wave))"
check "danh sách của nguồn có đúng $wave giá trị đang hiệu lực" eventually 60 active_is "Nguồn quá trần" "$wave"
check "chỉ dấu mới nhất được giữ" ioc_state_is "$(printf '%064x' $((2000000 + large)))" active
check "chỉ dấu cũ nhất bị bỏ" test -z "$(ioc_entry "$(printf '%064x' 2000001)")"
check "danh sách nhập tay còn đủ $hand IoC" active_is tay-lon "$hand"
check "nhập tay thêm một IoC khẩn cấp vẫn được" grep -q '"committed":true' \
  <(printf 'type,value,severity\nsha256,%064x,high\n' 3000000 | import_csv tay-khan)

echo "lab-ioc chạy trong $((SECONDS - started)) giây"
if ((failed > 0)); then
  echo "lab-ioc: $failed kiểm tra không đạt" >&2
  exit 1
fi
