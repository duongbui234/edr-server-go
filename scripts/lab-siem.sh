#!/usr/bin/env bash
# make lab-siem: dòng cảnh báo tới SIEM đủ nhanh, và SIEM hỏng rồi chạy lại thì không sót dòng
# nào, với 10.000 bản tin (LLD 06.22 mục 14, ticket 07 và 10 Phase 5).
#
# Bài chạy trên một project Compose tạm (chỉ API Gateway, Integration Service, bộ nhận SIEM giả
# và kho của chúng) rồi dọn đúng project đó; lab làm việc edr-lab không bị đụng tới. Bản tin là
# bản tổng hợp từ bản mẫu của hợp đồng, ghi lên topic alert bằng danh tính detection-engine.
# Các ca:
#   0. SIEM đang khoẻ: 600 bản tin ghi rải đều trong khoảng một phút, đo từ giờ bản tin lên topic
#      tới giờ bộ nhận đọc được dòng CEF; p95 không quá 5 giây (ngưỡng Q40). Một bản mang tiếng
#      Việt, dấu gạch đứng, dấu bằng, gạch chéo ngược và xuống dòng, để thấy bộ đọc CEF của SIEM
#      lấy lại đúng từng trường.
#   1. SIEM ngừng tới khi tồn 10.000 bản tin rồi chạy lại: SIEM nhận đủ từng ID, và phần tồn
#      hết trong 5 phút (ngưỡng Q40).
#   2. Giết bộ nhận rồi giết Integration Service giữa lúc gửi: dòng đã ghi lên kết nối mà bộ
#      nhận chưa đọc tới phải được gửi lại; SIEM vẫn nhận đủ từng ID.
# Hai ca sau so tập ID ở bộ nhận với tập ID đã ghi lên topic, không tin vào số đếm của EDR.
# Gửi trùng là đúng thiết kế (cùng ID, SIEM bỏ trùng theo externalId), nên bài chỉ in số dòng
# trùng chứ không coi là lỗi.
#
# Biến môi trường:
#   EDR_SIEM_LAB_PROJECT  tên project Compose tạm (edr-siem-<pid>). Project này bị xoá cả
#                         volume khi script kết thúc, nên tên trùng lab làm việc
#                         (COMPOSE_PROJECT_NAME, mặc định edr-lab) bị từ chối.
#   EDR_SIEM_LAB_PORT     cổng HTTPS của API Gateway trên 127.0.0.1 (14443).
#
# Mỗi kiểm tra in ✔ hoặc ✘; có ✘ thì thoát mã 1 và in log của project.
set -euo pipefail
export LC_ALL=C # sort và comm so từng byte, giống nhau trên mọi máy.

root="$(cd "$(dirname "$0")/.." && pwd)" # Gốc repo.
tmp="$(mktemp -d)"                       # .env, chứng chỉ và cookie của riêng lần chạy này.
project="${EDR_SIEM_LAB_PROJECT:-edr-siem-$$}"
# cleanup xoá cả volume của project: tên trùng lab làm việc sẽ xoá dữ liệu của nó, nên dừng
# trước khi đụng Docker.
if [[ "$project" == "${COMPOSE_PROJECT_NAME:-edr-lab}" || "$project" == edr-lab ]]; then
  echo "EDR_SIEM_LAB_PROJECT=$project trùng lab làm việc; chọn tên project khác" >&2
  rmdir "$tmp"
  exit 2
fi
port="${EDR_SIEM_LAB_PORT:-14443}"
base="https://127.0.0.1:$port"
env_file="$tmp/deploy/compose/.env"
override="$tmp/override.yaml"
compose=(docker compose -p "$project" --env-file "$env_file" -f "$root/deploy/compose/compose.yaml" -f "$override")
# wave là số bản tin của mỗi ca: phần tồn mà Q40 đòi hết trong 5 phút.
wave=10000
# latency là số bản tin của ca đo độ trễ. Đánh số sau hai lô trên, ghi cách nhau 0,1 giây nên cả đợt
# dài hơn một nhịp đóng sạch 45 giây: số đo gồm cả lúc kết nối được đóng và mở lại.
latency=600
failed=0
started=$SECONDS

# cleanup dọn đúng project tạm. Lỗi thì in log trước khi dọn.
cleanup() {
  local status=$?
  if [[ -f "$override" && -f "$env_file" ]]; then
    if ((status != 0)); then
      "${compose[@]}" logs --tail 100 --no-color integration-service siem-receiver >&2 || true
    fi
    "${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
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

# psql_super chạy câu SQL $2 trên database $1 bằng superuser của lab, in kết quả không kèm khung.
psql_super() {
  "${compose[@]}" exec -T -e PGPASSWORD="$EDR_POSTGRES_PASSWORD" postgres \
    psql -h 127.0.0.1 -U postgres -d "$1" -v ON_ERROR_STOP=1 -tAc "$2"
}

# redpanda_as chạy rpk bằng danh tính $1 và mật khẩu $2 qua TLS và SCRAM; phần còn lại là tham số
# rpk. Hạn 300 giây đủ cho việc ghi hay đọc 20.000 bản tin; quá hạn là treo.
redpanda_as() {
  local user="$1" password="$2"
  shift 2
  timeout 300 "${compose[@]}" exec -T -e RPK_USER="$user" -e RPK_PASS="$password" \
    -e RPK_SASL_MECHANISM=SCRAM-SHA-256 -e RPK_TLS_CA=/etc/edr/store-tls/ca.crt \
    -e RPK_ADMIN_TLS_CA=/etc/edr/store-tls/ca.crt -e RPK_ADMIN_HOSTS=127.0.0.1:9644 \
    -e RPK_BROKERS=redpanda:9092 -e RPK_GLOBALS_COMMAND_TIMEOUT=60s redpanda rpk "$@"
}

# records in $2 bản tin cảnh báo, đánh số từ $1, mỗi dòng "<key> <value>" đúng khuôn rpk đọc. $3 (không
# bắt buộc) là số của bản mang ký tự đặc biệt: tên luật, tài khoản, tệp và tên Máy có tiếng Việt, |, =, \
# và, ở tên tệp, xuống dòng (hợp đồng không nhận xuống dòng ở tên luật).
# Bản mẫu là bản tin của hợp đồng topic alert (test của gói alertcontract cũng đọc nó); mỗi bản
# chỉ khác AlertID (key và finding_info.uid) và ID bản tin (metadata.uid, thành externalId ở
# SIEM). Số thứ tự viết bằng chữ số thập phân, cũng là chữ số hex hợp lệ.
records() {
  jq -r --argjson first "$1" --argjson count "$2" --argjson special "${3:-0}" '
    . as $template
    | range($first; $first + $count) as $number
    | (("0" * 64) + ($number | tostring))[-64:] as $alert
    | (("0" * 12) + ($number | tostring))[-12:] as $tail
    | $template
    | .finding_info.uid = $alert
    | .metadata.uid = "00000000-0000-4000-8000-" + $tail
    | if $number == $special then
        .finding_info.title = "Tải tệp | thử \\ dấu = và nối"
        | .finding_info.analytic.name = .finding_info.title
        | .observables = [
            {name: "user.name", type_id: 4, value: "nguyễn văn a|b=c\\d"},
            {name: "file.name", type_id: 7, value: "bản|kê=khai\n2.exe"},
            {name: "file.path", type_id: 99, type: "File Path", value: "C:\\Users\\Kế Toán\\a=b|c.exe"}]
        | .edr.agents[0].hostname = "KT-05 | phòng=Kế \\ Toán"
      else . end
    | "\($alert) \(tojson)"' "$root/internal/contract/alertcontract/testdata/message-v1.json"
}

# produce_alerts ghi các bản tin số $1 tới $1+$2-1 lên topic alert bằng danh tính
# detection-engine. Header cho bên đọc biết khuôn của value.
produce_alerts() {
  records "$1" "$2" |
    redpanda_as detection-engine "$EDR_KAFKA_DETECTION_ENGINE_PASSWORD" topic produce alert \
      -f '%k %v\n' -H edr-type:ocsf-2004 -H edr-version:1 >/dev/null
}

# topic_count in số bản tin đang có trên topic alert (đọc từ đầu tới offset cuối lúc gọi).
topic_count() {
  redpanda_as edr_provision "$EDR_KAFKA_PROVISION_PASSWORD" topic consume alert --offset :end -f '%o\n' | wc -l
}

# position in offset kế tiếp mà Integration Service đã lưu: mọi bản ghi trước nó đã ghi lên kết nối.
position() { psql_super edr_integration_service "SELECT next_offset FROM siem_position WHERE partition = 0"; }

# position_above đạt khi vị trí đã lưu lớn hơn $1.
position_above() {
  local now
  now="$(position)" || return 1
  [[ -n "$now" ]] && ((now > $1))
}

# expected_ids in ID (externalId) của các bản tin số $1 tới $1+$2-1, đã sắp xếp.
expected_ids() { seq "$1" "$(($1 + $2 - 1))" | awk '{ printf "00000000-0000-4000-8000-%012d\n", $1 }'; }

# received_events in mọi sự kiện mà bộ nhận đã ghi ra tệp, mỗi dòng một JSON.
received_events() { "${compose[@]}" exec -T siem-receiver bash -c 'cat /usr/share/filebeat/data/siem/events*'; }

# received_ids in externalId của mọi dòng mà bộ nhận đã ghi ra tệp, kể cả dòng trùng. Bộ nhận bị
# giết giữa chừng có thể để lại một dòng JSON ghi dở: fromjson? bỏ dòng đó.
received_ids() { received_events | jq -rR 'fromjson? | .cef.extensions.externalId // empty'; }

# topic_times in "<externalId> <giờ lên topic, mili giây>" của mọi bản đang có trên topic alert. Giờ là
# LogAppendTime do Redpanda đặt. ID suy ra từ key: key là số thứ tự viết đệm 0, như records tạo.
topic_times() {
  redpanda_as edr_provision "$EDR_KAFKA_PROVISION_PASSWORD" topic consume alert --offset :end -f '%d %k\n' |
    awk '{ printf "00000000-0000-4000-8000-%012d %s\n", $2, $1 }' | sort -k1,1
}

# read_times in "<externalId> <giờ bộ nhận đọc dòng, mili giây>", mỗi ID một dòng: lần đọc đầu tiên. Giờ
# do processor script của Filebeat ghi. Redpanda và Filebeat chạy cùng một máy nên cùng một đồng hồ.
read_times() {
  received_events |
    jq -rR 'fromjson? | select(.lab.read_at_ms != null) | "\(.cef.extensions.externalId) \(.lab.read_at_ms)"' |
    sort -k1,1 -k2,2n | awk '!seen[$1]++'
}

# percentile in phân vị $1 (1 tới 100) của tệp $2, mỗi dòng một số, đã sắp tăng dần: số đứng ở vị trí
# làm tròn lên của $1 phần trăm số dòng.
percentile() { sed -n "$((($1 * $(wc -l <"$2") + 99) / 100))p" "$2"; }

# special_read đạt khi bộ nhận đã đọc bản có ID $1 và lấy lại đúng từng trường mang ký tự đặc biệt.
special_read() {
  received_events | jq -eRn --arg id "$1" '
    [inputs | fromjson? | .cef | select(.extensions.externalId == $id)]
    | length > 0 and all(.[];
        .name == "Tải tệp | thử \\ dấu = và nối"
        and .extensions.sourceUserName == "nguyễn văn a|b=c\\d"
        and .extensions.filename == "bản|kê=khai\n2.exe"
        and .extensions.filePath == "C:\\Users\\Kế Toán\\a=b|c.exe"
        and .extensions.destinationHostName == "KT-05 | phòng=Kế \\ Toán")'
}

# missing_count in số ID của các bản tin số $1 tới $1+$2-1 mà bộ nhận chưa có. Đọc bộ nhận lỗi thì
# coi như chưa nhận gì, tức là nghiêng về phía báo thiếu.
missing_count() { comm -23 <(expected_ids "$1" "$2") <(received_ids 2>/dev/null | sort -u) | wc -l; }

# all_received đạt khi bộ nhận đã có đủ từng ID của các bản tin số $1 tới $1+$2-1.
all_received() { [[ "$(missing_count "$1" "$2")" -eq 0 ]]; }

# console_curl gọi API Gateway như trình duyệt cùng origin (-k: chứng chỉ tự ký của lab).
console_curl() { curl -sk --max-time 30 -H "Origin: $base" "$@"; }

# siem_connected đạt khi trang Tích hợp báo SIEM đang gửi.
siem_connected() { console_curl -b "$jar" "$base/api/v1/integrations" | grep -q '"siem":{"state":"connected"'; }

# siem_not_connected đạt khi Integration Service đã biết kết nối không còn.
siem_not_connected() {
  local body
  body="$(console_curl -b "$jar" "$base/api/v1/integrations")" || return 1
  grep -q '"siem":{"state":"' <<<"$body" && ! grep -q '"siem":{"state":"connected"' <<<"$body"
}

# last_close in giờ đóng sạch gần nhất của luồng gửi (giây Unix), 0 khi chưa đóng lần nào.
last_close() {
  psql_super edr_integration_service "SELECT COALESCE(extract(epoch FROM last_clean_close_at), 0) FROM siem_status"
}

# closed_since đạt khi đã có một lần đóng sạch mới hơn giá trị $1 của last_close.
closed_since() { [[ "$(last_close)" != "$1" ]]; }

# receiver_up đạt khi bộ nhận đã chạy lại đủ để đọc được tệp của nó.
receiver_up() { "${compose[@]}" exec -T siem-receiver bash -c 'ls /usr/share/filebeat/data/siem/events*'; }

# ready đạt khi service $1 trả lời healthcheck của chính nó.
ready() { "${compose[@]}" exec -T "$1" "/app/edr-$1" healthcheck; }

for tool in jq curl comm seq awk join sed; do
  command -v "$tool" >/dev/null || { echo "lab-siem cần $tool" >&2; exit 1; }
done

# Môi trường tạm: .env với mật khẩu ngẫu nhiên, chứng chỉ kho và chứng chỉ của bộ nhận riêng.
mkdir -p "$tmp/scripts" "$tmp/deploy/compose"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
bash "$tmp/scripts/lab-env.sh" >/dev/null
export EDR_STORE_TLS_DIR="$tmp/deploy/compose/store-tls"
receiver_tls="$tmp/deploy/compose/receiver-tls"

# API Gateway chỉ mở ở loopback với origin chính xác để IAM kiểm Origin khi ghi. Bộ nhận của lab
# thường chỉ giữ hai tệp 10 MiB; bài này đọc lại hơn 20.000 sự kiện nên phải giữ hết.
cat >"$override" <<YAML
services:
  api-gateway:
    environment:
      EDR_API_GATEWAY_ORIGIN: '$base'
    ports: !override ['127.0.0.1:$port:8443']
  identity-access:
    environment:
      EDR_IDENTITY_ACCESS_CONSOLE_ORIGIN: '$base'
  siem-receiver:
    command: ['--environment', 'container', '--strict.perms=false', '-E', 'output.file.number_of_files=200']
YAML

set -a
# shellcheck disable=SC1090 # đường dẫn tính lúc chạy
source "$env_file"
set +a

echo "Dựng lab tạm $project…"
# Chỉ các service bài này dùng và những gì chúng phụ thuộc: không có Alert Management, nên
# 20.000 bản tin tổng hợp không đi đâu khác ngoài SIEM.
"${compose[@]}" up -d --build --wait --wait-timeout 300 api-gateway integration-service siem-receiver >/dev/null
require "Integration Service sẵn sàng" eventually 90 ready integration-service
require "API Gateway sẵn sàng" eventually 90 ready api-gateway

admin_pw="siem-$(head -c 18 /dev/urandom | base64 | tr -d '/+=')"
"${compose[@]}" exec -T identity-access /app/edr-identity-access admin init \
  --username edr-siem-admin --password-file /dev/stdin <<<"$admin_pw" >/dev/null
jar="$tmp/admin.jar"
# Mật khẩu đi qua biến môi trường và stdin nên không nằm trong danh sách tiến trình.
csrf="$(PASSWORD="$admin_pw" jq -cn '{username: "edr-siem-admin", password: env.PASSWORD}' |
  console_curl -c "$jar" -H 'Content-Type: application/json' --data-binary @- "$base/api/v1/auth/login" |
  jq -r '.csrf_token // empty')"
require "Administrator đăng nhập qua HTTPS" test -n "$csrf"

# Khai bộ nhận của lab và bật gửi qua đúng API của trang Tích hợp. Khoá đi qua --rawfile và stdin.
saved="$(jq -n --rawfile ca "$receiver_tls/ca.crt" --rawfile cert "$receiver_tls/edr-client.crt" \
  --rawfile key "$receiver_tls/edr-client.key" \
  '{version: 0, host: "siem.lab", port: 6514, min_severity: 2, enabled: true, ca_pem: $ca,
    client_certificate: {remove: false, cert_pem: $cert, key_pem: $key}}' |
  console_curl -b "$jar" -X PUT -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
    --data-binary @- "$base/api/v1/integrations/siem")"
require "lưu đích SIEM là bộ nhận của lab và bật gửi" grep -q '"version":1' <<<"$saved"
require "tình trạng SIEM thành Đang gửi" eventually 90 siem_connected
start="$(psql_super edr_integration_service "SELECT start_offsets->>'0' FROM siem_config")" # Offset đầu của lần bật.

echo "0. SIEM đang khoẻ: $latency bản tin rải đều, đo từ lúc lên topic tới lúc SIEM đọc"
special=$((2 * wave + latency)) # Bản cuối của đợt đo mang ký tự đặc biệt.
before="$(last_close)"
records "$((2 * wave + 1))" "$latency" "$special" |
  while IFS= read -r line; do
    printf '%s\n' "$line"
    sleep 0.1
  done |
  redpanda_as detection-engine "$EDR_KAFKA_DETECTION_ENGINE_PASSWORD" topic produce alert \
    -f '%k %v\n' -H edr-type:ocsf-2004 -H edr-version:1 >/dev/null
require "SIEM nhận đủ $latency dòng của đợt đo" eventually 60 all_received "$((2 * wave + 1))" "$latency"
check "đợt đo đi qua ít nhất một lần đóng sạch theo nhịp" closed_since "$before"
join <(topic_times) <(read_times) | awk '{ print $3 - $2 }' | sort -n >"$tmp/latency.ms"
measured="$(wc -l <"$tmp/latency.ms")"
require "đo được đủ $latency dòng" test "$measured" -eq "$latency"
p95="$(percentile 95 "$tmp/latency.ms")"
echo "  đo: từ lúc lên topic tới lúc SIEM đọc, $measured dòng: p50 $(percentile 50 "$tmp/latency.ms") ms," \
  "p95 $p95 ms, lớn nhất $(percentile 100 "$tmp/latency.ms") ms (hạn Q40: p95 5000 ms)"
check "p95 không quá 5 giây" test "$p95" -le 5000
check "SIEM đọc đúng mọi trường của dòng có tiếng Việt, |, =, \\ và xuống dòng" \
  special_read "$(printf '00000000-0000-4000-8000-%012d' "$special")"
require "vị trí đã lưu qua hết đợt đo" eventually 30 position_above "$((start + latency - 1))"

echo "1. SIEM ngừng tới khi tồn $wave bản tin, rồi chạy lại"
"${compose[@]}" stop siem-receiver >/dev/null 2>&1
require "Integration Service biết SIEM đã ngừng" eventually 90 siem_not_connected
produce_alerts 1 "$wave"
require "topic alert có thêm đủ $wave bản tin" test "$(topic_count)" -eq "$((latency + wave))"
check "tồn đúng $wave bản tin: vị trí đã lưu không nhích khi SIEM ngừng" test "$(position)" -eq "$((start + latency))"
begin=$SECONDS
"${compose[@]}" start siem-receiver >/dev/null 2>&1
if eventually 300 all_received 1 "$wave"; then
  elapsed=$((SECONDS - begin))
  echo "  đo: tồn $wave bản tin hết sau $elapsed giây kể từ lúc SIEM chạy lại (hạn Q40: 300 giây)"
  check "phần tồn hết trong 5 phút, SIEM có đủ từng ID" test "$elapsed" -le 300
else
  echo "  đo: sau $((SECONDS - begin)) giây SIEM còn thiếu $(missing_count 1 "$wave") trên $wave ID"
  check "phần tồn hết trong 5 phút, SIEM có đủ từng ID" false
fi

echo "2. Giết bộ nhận rồi giết Integration Service giữa lúc gửi"
# Chờ một lần đóng sạch theo nhịp rồi mới làm: kết nối vừa mở lại, lần đóng theo nhịp kế tiếp còn
# cách hơn 40 giây nên không chen vào giữa ca.
before="$(last_close)"
require "luồng gửi vừa đóng sạch và nối lại" eventually 120 closed_since "$before"
sleep 2 # Bắt tay TLS của kết nối mới.
require "đang gửi trước khi dừng bộ nhận" eventually 30 siem_connected
# pause: tiến trình của bộ nhận đứng yên, kết nối vẫn mở, dòng ghi ra nằm lại trong đệm mạng.
"${compose[@]}" pause siem-receiver >/dev/null
produce_alerts "$((wave + 1))" "$wave"
require "Integration Service đã ghi một phần lô thứ hai lên kết nối" eventually 60 position_above "$((start + latency + wave))"
# kill: bộ nhận mất mọi thứ trong đệm, bản gửi mất mọi thứ trong bộ nhớ.
"${compose[@]}" kill siem-receiver >/dev/null
"${compose[@]}" kill integration-service >/dev/null
written=$(($(position) - start - latency - wave))
"${compose[@]}" start siem-receiver >/dev/null 2>&1
require "bộ nhận chạy lại" eventually 60 receiver_up
got=$((wave - $(missing_count "$((wave + 1))" "$wave")))
echo "  đo: lúc bị giết, vị trí đã lưu báo ghi $written dòng của lô thứ hai, bộ nhận mới có $got"
# Nếu bộ nhận đã có đủ mọi dòng đã ghi thì ca này không thử được gì.
check "có dòng đã ghi lên kết nối mà bộ nhận chưa nhận" test "$got" -lt "$written"
begin=$SECONDS
"${compose[@]}" start integration-service >/dev/null 2>&1
if eventually 300 all_received "$((wave + 1))" "$wave"; then
  echo "  đo: đủ lô thứ hai sau $((SECONDS - begin)) giây kể từ lúc Integration Service chạy lại"
  check "SIEM có đủ từng ID sau khi cả hai bị giết" true
else
  echo "  đo: còn thiếu $(missing_count "$((wave + 1))" "$wave") trên $wave ID"
  check "SIEM có đủ từng ID sau khi cả hai bị giết" false
fi

# So cả hai chiều trên toàn bộ bài: không thiếu ID nào đã gửi, không có ID nào lạ.
all="$tmp/received.ids"
received_ids >"$all"
total=$((2 * wave + latency)) # Hai lô của ca 1, 2 và đợt đo của ca 0, đánh số liền nhau từ 1.
extra="$(comm -13 <(expected_ids 1 "$total") <(sort -u "$all") | wc -l)"
missing="$(comm -23 <(expected_ids 1 "$total") <(sort -u "$all") | wc -l)"
echo "  đo: bộ nhận có $(wc -l <"$all") dòng, $(sort -u "$all" | wc -l) ID khác nhau, trên $total bản tin đã gửi"
check "tập ID ở SIEM đúng bằng tập ID đã gửi (thiếu $missing, lạ $extra)" test "$missing" -eq 0 -a "$extra" -eq 0

echo "lab-siem chạy trong $((SECONDS - started)) giây"
if ((failed > 0)); then
  echo "lab-siem: $failed kiểm tra không đạt" >&2
  exit 1
fi
