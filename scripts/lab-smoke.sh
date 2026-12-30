#!/usr/bin/env bash
# Smoke test của lab Compose (seam phụ 1 trong spec Phase 0).
#
# Dựng lab (build image nếu cần), rồi kiểm các điều kiện của việc 0.2 mà
# test Go không chạm tới. Lab được giữ lại sau khi chạy để xem tiếp; CI tự
# dọn bằng make lab-clean.
#
# Mỗi kiểm tra in ✔ hoặc ✘; có ✘ thì thoát mã 1.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
env_file="$root/deploy/compose/.env"
compose=("$root/scripts/compose.sh")
project="${COMPOSE_PROJECT_NAME:-edr-lab}"
failed=0
# smoke_report là tệp ghi lại các kiểm không đạt và các kiểm chậm, để CI in lại ở cuối log: log của smoke dài, và
# khi job bị cắt vì quá hạn thì dòng ✘ nằm ở đoạn đầu, không còn trong phần cuối đọc được. CI đặt
# EDR_SMOKE_REPORT; để trống (chạy ở máy) thì không ghi.
smoke_report="${EDR_SMOKE_REPORT:-}"

# smoke_note ghi một dòng vào smoke_report, kèm số giây kể từ lúc smoke bắt đầu (biến started). $1 = nội dung.
smoke_note() {
  if [[ -n $smoke_report ]]; then
    echo "giây $((SECONDS - started)): $1" >>"$smoke_report"
  fi
}

# check in kết quả của một kiểm tra. $1 = mô tả, phần còn lại = lệnh;
# lệnh thoát 0 là đạt.
check() {
  local desc="$1"; shift
  # Hai biến mang tiền tố check_ vì lệnh được kiểm thấy biến local của hàm này (bash cấp phạm vi theo lời gọi).
  local check_began=$SECONDS check_mark="✔"
  if "$@" >/dev/null 2>&1; then
    echo "  ✔ $desc"
  else
    check_mark="✘"
    echo "  ✘ $desc"
    failed=$((failed + 1))
  fi
  # Kiểm không đạt làm smoke đỏ; kiểm phải chờ từ 20 giây kéo smoke tới gần hạn của job CI.
  if [[ $check_mark == "✘" ]] || ((SECONDS - check_began >= 20)); then
    smoke_note "$check_mark sau $((SECONDS - check_began)) giây: $desc"
  fi
}

# fails đạt khi lệnh THẤT BẠI (dùng cho kiểm tra "không được phép").
fails() { ! "$@"; }

# psql_as chạy một câu SQL trong container postgres.
# $1 = role, $2 = mật khẩu, $3 = database, $4 = câu SQL. Kết nối qua TCP
# localhost để đi qua đúng luật xác thực mật khẩu như service.
psql_as() {
  "${compose[@]}" exec -T -e PGPASSWORD="$2" postgres \
    psql -h 127.0.0.1 -U "$1" -d "$3" -v ON_ERROR_STOP=1 -tAc "$4"
}

# fails_with đạt khi lệnh thất bại ĐÚNG lý do mong đợi, không vì lý do khác
# (container chết, sai tên service): lỗi phải khớp thông điệp của kho.
# $1 = mẫu grep -E (không phân biệt hoa thường), phần còn lại = lệnh.
fails_with() {
  local pattern="$1"; shift
  local out
  if out="$("$@" 2>&1)"; then
    return 1
  fi
  grep -Eqi "$pattern" <<<"$out"
}
# Thông điệp khi PostgreSQL từ chối role vào database không được CONNECT.
pg_connect_denied='permission denied for database'
# Thông điệp khi ClickHouse từ chối đăng nhập (mã 516 AUTHENTICATION_FAILED).
ch_auth_failed='Authentication failed'
# Thông điệp khi ClickHouse từ chối truy vấn vì thiếu quyền (mã 497).
ch_access_denied='ACCESS_DENIED'

# locked_alert_counts đạt khi Alert Management có đúng một cảnh báo khoá tạm
# của tài khoản $1 (user_id) với số lần $2 (LLD 06.19 mục 13, ca 1). Đọc thẳng
# bảng: lần gọi sau khi dựng lại lab không còn phiên Administrator để gọi API.
locked_alert_counts() {
  test "$(psql_as alert_management_migration "$EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_alert_management \
    "SELECT title || ':' || event_count FROM alert WHERE entity_value = '$1'")" = "Tài khoản quản trị bị khoá tạm:$2"
}

# container_id in ID container của service $1 trong lab.
container_id() { "${compose[@]}" ps -q "$1"; }
# shellcheck source=scripts/lib-lab-commands.sh
source "$root/scripts/lib-lab-commands.sh"

# health in trạng thái healthcheck Docker của service $1 (healthy, unhealthy…).
health() { docker inspect --format '{{.State.Health.Status}}' "$(container_id "$1")"; }

# redpanda_as chạy rpk bằng danh tính $1 và mật khẩu $2; phần còn lại là
# tham số rpk. Hạn chờ nằm trong rpk để hàm cũng dùng được trong pipeline.
redpanda_as() {
  local user="$1" password="$2"
  shift 2
  timeout 30 "${compose[@]}" exec -T -e RPK_USER="$user" -e RPK_PASS="$password" \
    -e RPK_SASL_MECHANISM=SCRAM-SHA-256 -e RPK_TLS_CA=/etc/edr/store-tls/ca.crt \
    -e RPK_ADMIN_TLS_CA=/etc/edr/store-tls/ca.crt -e RPK_ADMIN_HOSTS=127.0.0.1:9644 \
    -e RPK_BROKERS=redpanda:9092 -e RPK_GLOBALS_COMMAND_TIMEOUT=30s redpanda rpk "$@"
}
# redpanda_rpk dùng danh tính cấp quyền của lab để cài và đọc fixture.
redpanda_rpk() { redpanda_as edr_provision "$EDR_KAFKA_PROVISION_PASSWORD" "$@"; }

# raw_records in số bản ghi trên agent.events.raw có key $1 (agent_id), đọc từ
# đầu tới offset cuối lúc gọi (--offset :end) rồi thoát. Gateway chỉ trả Ack
# sau khi broker xác nhận, nên mỗi lô đã Ack là một bản ghi ở đây. timeout:
# rpk treo thì báo ✘ thay vì treo smoke.
raw_records() {
  redpanda_rpk topic consume agent.events.raw --offset :end --format '%k\n' |
    grep -cxF "$1" || true
}

# norm_seqs in các record_seq của sự kiện luồng TELEMETRY trên events.norm có
# key $1 (agent_id), tăng dần, cách nhau một dấu cách; đọc từ đầu tới offset
# cuối lúc gọi. Mỗi bản ghi Event normalize ghi là một sự kiện; số lặp lại
# nghĩa là Event normalize đã xử lý lại envelope cũ. Phải lọc luồng: mỗi luồng
# đánh số riêng từ 1, và Agent từng giữ phiên (lệnh session) còn gửi bản kê
# cách ly ở luồng SCAN, cũng vào topic này. Vector ghi JSON gọn nên so được
# bằng chuỗi.
norm_seqs() {
  redpanda_rpk topic consume events.norm --offset :end --format '%k %v\n' |
    awk -v key="$1" '$1 == key' | grep -F '"stream":"TELEMETRY"' | grep -o '"record_seq":"[0-9]*"' | grep -o '[0-9][0-9]*' | sort -n | paste -sd' ' || true
}

# norm_failed_logons in số sự kiện Authentication (class 3002) đăng nhập thất
# bại (status 2) trên events.norm có key $1. Vector ghi JSON gọn, khoá theo
# thứ tự chữ cái, nên so được bằng chuỗi.
norm_failed_logons() {
  redpanda_rpk topic consume events.norm --offset :end --format '%k %v\n' |
    awk -v key="$1" '$1 == key' | grep '"class_uid":3002' | grep -c '"status_id":2' || true
}

# eventually chạy lệnh (phần sau $1) mỗi giây tới khi đạt, tối đa $1 giây:
# Event normalize xử lý bất đồng bộ sau khi Gateway trả Ack.
eventually() {
  local deadline=$((SECONDS + $1))
  shift
  until "$@"; do
    ((SECONDS < deadline)) || return 1
    sleep 1
  done
}

# norm_seqs_are đạt khi norm_seqs $1 in đúng $2.
norm_seqs_are() { test "$(norm_seqs "$1")" = "$2"; }

# dlq_has_key đạt khi events.raw.dlq có bản ghi key $1, đọc từ đầu tới offset
# cuối lúc gọi. Chỉ in key, không in giá trị (byte envelope lỗi). Đếm bằng
# grep -c thay vì grep -q: -q thoát sớm làm rpk nhận SIGPIPE, và pipefail
# biến lần khớp thành thất bại.
dlq_has_key() {
  local found
  found="$(redpanda_rpk topic consume events.raw.dlq --offset :end --format '%k\n' |
    grep -cxF "$1" || true)"
  ((found > 0))
}

# clickhouse_sql_as chạy một câu SQL trên ClickHouse trong container
# clickhouse. $1 = user, $2 = mật khẩu, $3 = câu SQL. Mật khẩu đi qua biến
# môi trường (clickhouse-client đọc CLICKHOUSE_PASSWORD), không qua tham số
# dòng lệnh để không lộ trong danh sách tiến trình.
clickhouse_sql_as() {
  "${compose[@]}" exec -T -e CLICKHOUSE_PASSWORD="$2" clickhouse \
    clickhouse-client --host 127.0.0.1 --user "$1" -q "$3"
}
# clickhouse_sql chạy câu SQL $1 bằng user quản trị của lab (EDR_CLICKHOUSE_USER
# và EDR_CLICKHOUSE_PASSWORD trong .env).
clickhouse_sql() { clickhouse_sql_as "$EDR_CLICKHOUSE_USER" "$EDR_CLICKHOUSE_PASSWORD" "$1"; }

# store_seqs in các record_seq của dòng vật lý trong edr.events có agent_id
# $1, tăng dần, cách nhau một dấu cách. Số lặp lại nghĩa là Event sink đã ghi
# lại bản ghi cũ (bản sao vật lý, 06.4 mục 5).
store_seqs() {
  clickhouse_sql "SELECT record_seq FROM edr.events WHERE agent_id = '$1' ORDER BY record_seq" | paste -sd' ' || true
}

# store_seqs_are đạt khi store_seqs $1 in đúng $2.
store_seqs_are() { test "$(store_seqs "$1")" = "$2"; }

# event_store_migrations in số phiên bản migration kho sự kiện đã ghi.
event_store_migrations() { clickhouse_sql "SELECT count() FROM edr.schema_migrations"; }

# Mỗi kho có một cặp hàm cho kiểm tra "dữ liệu còn sau khi dựng lại lab":
# mark_<kho> ghi dấu $1 (xoá bản sót của lần smoke trước dừng giữa chừng),
# verify_<kho> đạt khi đọc lại đúng dấu $1, unmark_<kho> dọn.
mark_postgres() {
  psql_as postgres "$EDR_POSTGRES_PASSWORD" postgres "DROP DATABASE IF EXISTS edr_smoke" >/dev/null
  psql_as postgres "$EDR_POSTGRES_PASSWORD" postgres "CREATE DATABASE edr_smoke" >/dev/null
  psql_as postgres "$EDR_POSTGRES_PASSWORD" edr_smoke "CREATE TABLE marker(v text); INSERT INTO marker VALUES ('$1')" >/dev/null
}
verify_postgres() { test "$(psql_as postgres "$EDR_POSTGRES_PASSWORD" edr_smoke "SELECT v FROM marker")" = "$1"; }
unmark_postgres() { psql_as postgres "$EDR_POSTGRES_PASSWORD" postgres "DROP DATABASE edr_smoke" >/dev/null; }

mark_redpanda() {
  redpanda_rpk topic delete edr-smoke >/dev/null 2>&1 || true
  redpanda_rpk topic create edr-smoke >/dev/null
  echo "$1" | redpanda_rpk topic produce edr-smoke >/dev/null
}
# Topic chỉ có một bản ghi; --num 1 cho rpk thoát sau khi đọc nó. timeout:
# mất bản ghi thì rpk chờ mãi, nên báo ✘ sau 30 giây thay vì treo smoke.
verify_redpanda() {
  test "$(redpanda_rpk topic consume edr-smoke --offset start --num 1 --format '%v\n')" = "$1"
}
unmark_redpanda() { redpanda_rpk topic delete edr-smoke >/dev/null; }

mark_clickhouse() {
  clickhouse_sql "DROP DATABASE IF EXISTS edr_smoke" >/dev/null
  clickhouse_sql "CREATE DATABASE edr_smoke" >/dev/null
  clickhouse_sql "CREATE TABLE edr_smoke.marker (v String) ENGINE = MergeTree ORDER BY v" >/dev/null
  clickhouse_sql "INSERT INTO edr_smoke.marker VALUES ('$1')" >/dev/null
}
verify_clickhouse() { test "$(clickhouse_sql "SELECT v FROM edr_smoke.marker")" = "$1"; }
unmark_clickhouse() { clickhouse_sql "DROP DATABASE edr_smoke" >/dev/null; }

# stores: các kho có cặp hàm trên; thêm kho mới chỉ cần thêm tên ở đây.
stores=(postgres redpanda clickhouse)

# wait_ready chờ /readyz của mọi service của repo đạt, tối đa 60 giây.
# "up --wait" chỉ chờ trạng thái healthcheck Docker, có thể còn "healthy" từ
# trước khi Compose dựng lại service mà nó phụ thuộc (Gateway nối lại Agent
# Management mất vài giây). Trả mã khác 0 khi quá hạn.
wait_ready() {
  local deadline=$((SECONDS + 60))
  until "${compose[@]}" exec -T agent-management /app/edr-agent-management healthcheck >/dev/null 2>&1 &&
    "${compose[@]}" exec -T agent-gateway /app/edr-agent-gateway healthcheck >/dev/null 2>&1 &&
    "${compose[@]}" exec -T identity-access /app/edr-identity-access healthcheck >/dev/null 2>&1 &&
    "${compose[@]}" exec -T event-search /app/edr-event-search healthcheck >/dev/null 2>&1 &&
    "${compose[@]}" exec -T alert-management /app/edr-alert-management healthcheck >/dev/null 2>&1 &&
    "${compose[@]}" exec -T detection-engine /app/edr-detection-engine healthcheck >/dev/null 2>&1 &&
    "${compose[@]}" exec -T integration-service /app/edr-integration-service healthcheck >/dev/null 2>&1 &&
    "${compose[@]}" exec -T update-service /app/edr-update-service healthcheck >/dev/null 2>&1 &&
    "${compose[@]}" exec -T api-gateway /app/edr-api-gateway healthcheck >/dev/null 2>&1; do
    ((SECONDS < deadline)) || return 1
    sleep 1
  done
}

# Tổng thời gian smoke, in ở cuối để thấy smoke còn chạy nhanh trong CI.
started=$SECONDS

# Đọc mật khẩu từ .env (đã tạo bằng make lab-env).
set -a
# shellcheck disable=SC1090 # đường dẫn tính lúc chạy, shellcheck không theo được
source "$env_file"
set +a

echo "Dựng lab…"
# Profile tools không chạy khi up. Build trước để log build không lẫn vào kết
# quả Enroll và kết quả của công cụ DLQ (dlq-migrate dùng cùng image edr-dlq).
"${compose[@]}" build agent-sim dlq package-tool
# --remove-orphans: lab làm việc dựng từ mã cũ còn container của service đã
# đổi tên (vector → event-normalize); gỡ để nó không đọc cùng topic.
"${compose[@]}" up -d --build --wait --wait-timeout 180 --remove-orphans
# Phần dựng lab (kéo image, build) thường chiếm nhiều thời gian nhất và đổi theo máy chạy.
smoke_note "dựng lab xong"

echo "Service"
check "mọi service sẵn sàng trong 60 giây sau khi dựng" wait_ready
check "agent-management /readyz đạt (gồm ping database riêng)" \
  "${compose[@]}" exec -T agent-management /app/edr-agent-management healthcheck
check "agent-gateway /readyz đạt (gồm gọi được Agent Management)" \
  "${compose[@]}" exec -T agent-gateway /app/edr-agent-gateway healthcheck
check "identity-access /readyz đạt (gồm ping database riêng)" \
  "${compose[@]}" exec -T identity-access /app/edr-identity-access healthcheck
check "api-gateway /readyz đạt (gồm gọi được Identity & Access qua mTLS)" \
  "${compose[@]}" exec -T api-gateway /app/edr-api-gateway healthcheck

check "Event Search /readyz đạt (gồm ping database kiểm toán)" \
  "${compose[@]}" exec -T event-search /app/edr-event-search healthcheck
check "Alert Management /readyz đạt (gồm ping database riêng và việc nhận cảnh báo)" \
  "${compose[@]}" exec -T alert-management /app/edr-alert-management healthcheck
check "Detection engine /readyz đạt (gồm đọc được mốc của kho và phạm vi chặn của Agent Management)" \
  "${compose[@]}" exec -T detection-engine /app/edr-detection-engine healthcheck
check "Integration Service /readyz đạt (gồm ping database riêng)" \
  "${compose[@]}" exec -T integration-service /app/edr-integration-service healthcheck
check "Update Service /readyz đạt (gồm ping database riêng)" \
  "${compose[@]}" exec -T update-service /app/edr-update-service healthcheck

echo "Kho dữ liệu (việc 0.2)"
for svc in redpanda clickhouse event-normalize event-sink; do
  check "$svc khoẻ theo healthcheck" test "$(health "$svc")" = healthy
done
# Dùng chính danh tính và cấu hình của pipeline, kiểm lại điều kiện đã chặn
# trước khi Vector vào group. Các truy vấn preflight không ghi dữ liệu.
for svc in event-normalize event-sink; do
  check "$svc đủ topic, quyền, trần kích thước và lược đồ đích" \
    "${compose[@]}" exec -T "$svc" /usr/bin/edr-vector-preflight "$svc"
done
# Cam kết ghi bền của 06.1 ("Trình tự ghi lô" bước 3); redpanda-config đặt.
check "Redpanda tắt write caching mặc định" \
  test "$(redpanda_rpk cluster config get write_caching_default)" = '"false"'
check "Redpanda không tự tạo topic" \
  test "$(redpanda_rpk cluster config get auto_create_topics_enabled)" = false
# Topic lô sự kiện do redpanda-config tạo, giữ 72 giờ (06.4 mục 1).
check "topic agent.events.raw có sẵn và giữ 72 giờ (retention.ms=259200000)" \
  test "$(redpanda_rpk topic describe agent.events.raw -c | awk '$1 == "retention.ms" { print $2 }')" = 259200000
# Topic Event normalize ghi, cũng giữ 72 giờ (06.4 mục 1).
check "topic events.norm có sẵn và giữ 72 giờ (retention.ms=259200000)" \
  test "$(redpanda_rpk topic describe events.norm -c | awk '$1 == "retention.ms" { print $2 }')" = 259200000
# DLQ của Event normalize giữ 7 ngày và nhận bản ghi tới 2 MiB (06.4 mục 1;
# normcontract.DLQRetention, DLQMaxMessageBytes).
check "topic events.raw.dlq có sẵn và giữ 7 ngày (retention.ms=604800000)" \
  test "$(redpanda_rpk topic describe events.raw.dlq -c | awk '$1 == "retention.ms" { print $2 }')" = 604800000
check "topic events.raw.dlq nhận bản ghi tới 2 MiB (max.message.bytes=2097152)" \
  test "$(redpanda_rpk topic describe events.raw.dlq -c | awk '$1 == "max.message.bytes" { print $2 }')" = 2097152
check "topic agent.scan có sẵn và giữ 72 giờ" \
  test "$(redpanda_rpk topic describe agent.scan -c | awk '$1 == "retention.ms" { print $2 }')" = 259200000
check "topic agent.scan.dlq giữ 7 ngày và nhận bản ghi tới 2 MiB" \
  test "$(redpanda_rpk topic describe agent.scan.dlq -c | awk '$1 == "retention.ms" || $1 == "max.message.bytes" { print $2 }' | sort | paste -sd:)" = 2097152:604800000
# DLQ của Event sink, cùng thời hạn và giới hạn (sinkcontract.DLQRetention,
# DLQMaxMessageBytes).
check "topic events.norm.dlq có sẵn và giữ 7 ngày (retention.ms=604800000)" \
  test "$(redpanda_rpk topic describe events.norm.dlq -c | awk '$1 == "retention.ms" { print $2 }')" = 604800000
check "topic events.norm.dlq nhận bản ghi tới 2 MiB (max.message.bytes=2097152)" \
  test "$(redpanda_rpk topic describe events.norm.dlq -c | awk '$1 == "max.message.bytes" { print $2 }')" = 2097152
# Topic audit (06.23 mục 8.2): một partition để bản tin đi đúng thứ tự gửi, giữ 7 ngày.
check "topic audit có sẵn, một partition" \
  test "$(redpanda_rpk topic describe audit -s | awk '$1 == "PARTITIONS" { print $2 }')" = 1
check "topic audit giữ 7 ngày (retention.ms=604800000)" \
  test "$(redpanda_rpk topic describe audit -c | awk '$1 == "retention.ms" { print $2 }')" = 604800000
check "ClickHouse nhận truy vấn của $EDR_CLICKHOUSE_USER bằng mật khẩu trong .env" \
  test "$(clickhouse_sql "SELECT 1")" = 1
check "ClickHouse từ chối $EDR_CLICKHOUSE_USER sai mật khẩu" \
  fails_with "$ch_auth_failed" clickhouse_sql_as "$EDR_CLICKHOUSE_USER" "sai-$EDR_CLICKHOUSE_PASSWORD" "SELECT 1"
check "ClickHouse không còn user default không mật khẩu" \
  fails_with "$ch_auth_failed" clickhouse_sql_as default "" "SELECT 1"
# Kho sự kiện (06.4 mục 4): event-store-migrate chạy đủ migration của repo
# bằng tài khoản migration; Event sink chỉ ghi được bảng đầu vào, không đọc.
ch_migrations="$(find "$root/deploy/clickhouse/migrations" -name '*.sql' | wc -l)"
check "event-store-migrate chạy đủ $ch_migrations migration kho sự kiện" \
  test "$(event_store_migrations)" = "$ch_migrations"
check "ClickHouse có bảng edr.events_raw (Null), edr.events và view ghi" \
  test "$(clickhouse_sql "SELECT count() FROM system.tables WHERE database = 'edr' AND name IN ('events_raw', 'events', 'events_raw_to_events')")" = 3
check "tài khoản Event sink KHÔNG đọc được edr.events" \
  fails_with "$ch_access_denied" clickhouse_sql_as edr_event_sink "$EDR_CLICKHOUSE_EVENT_SINK_PASSWORD" "SELECT count() FROM edr.events"
check "tài khoản Event sink KHÔNG tạo được bảng" \
  fails_with "$ch_access_denied" clickhouse_sql_as edr_event_sink "$EDR_CLICKHOUSE_EVENT_SINK_PASSWORD" "CREATE TABLE edr.smoke_denied (v UInt8) ENGINE = Memory"

# probe gọi URL $2 từ mạng $1. Chỉ CA công khai vào container tạm.
probe() {
  docker run --rm --network "${project}_$1" \
    -v "${EDR_STORE_TLS_DIR:-$root/deploy/compose/store-tls}/ca.crt:/ca.crt:ro" \
    --entrypoint curl redpandadata/redpanda:v26.3.1 -sf --cacert /ca.crt --max-time 5 -o /dev/null "$2"
}
check "ClickHouse dùng HTTPS trong mạng data" probe data https://clickhouse:8443/ping
check "ClickHouse không có cổng HTTP thường" fails probe data http://clickhouse:8123/ping
check "ClickHouse từ chối HTTP thường trên cổng TLS" fails probe data http://clickhouse:8443/ping
check "ClickHouse tách khỏi mạng backend" fails probe backend https://clickhouse:8443/ping
check "Admin API Redpanda chỉ ở loopback" fails probe data https://redpanda:9644/v1/status/ready
check "Redpanda không phục vụ số đo qua HTTP thường" fails probe data http://redpanda:9645/public_metrics
check "Redpanda không phục vụ số đo cho client thiếu chứng chỉ" fails probe data https://redpanda:9645/public_metrics
# Mô phỏng client scrape có cert nhưng không có mật khẩu quản trị (HTTP 401/403).
check "Danh tính Prometheus không đọc được cấu hình quản trị Redpanda" bash -c '
  tls_dir="$1"; network="$2"
  code="$(docker run --rm --network "$network" --entrypoint curl     -v "$tls_dir/ca.crt:/ca.crt:ro" -v "$tls_dir/prometheus.crt:/client.crt:ro"     -v "$tls_dir/prometheus.key:/client.key:ro" redpandadata/redpanda:v26.3.1     -sS --max-time 5 --cacert /ca.crt --cert /client.crt --key /client.key     -o /dev/null -w "%{http_code}" https://redpanda:9645/v1/cluster_config)" || exit
  [[ "$code" == 401 || "$code" == 403 ]]
' bash "${EDR_STORE_TLS_DIR:-$root/deploy/compose/store-tls}" "${project}_data"

# Pandaproxy (8082) và Schema Registry (8081) của Redpanda tắt hẳn: cùng
# mạng data, cùng container dò như lần đối chứng ở trên mà không gọi được.
check "Redpanda không chạy Pandaproxy (8082)" fails probe data http://redpanda:8082/topics
check "Redpanda không chạy Schema Registry (8081)" fails probe data http://redpanda:8081/subjects

echo "Danh tính và quyền kho"
check "Redpanda từ chối danh tính sai" fails_with 'SASL_AUTHENTICATION_FAILED|authentication failed|invalid credentials' \
  redpanda_as restore sai topic describe agent.events.raw
check "Redpanda từ chối client thiếu SCRAM" fails \
  redpanda_as "" "" -X globals.command_timeout=5s topic describe agent.events.raw
check "Redpanda từ chối client thiếu TLS" fails \
  redpanda_as restore "$EDR_KAFKA_RESTORE_PASSWORD" -X tls.enabled=false -X tls.ca= -X globals.command_timeout=5s topic describe agent.events.raw
check "Đối soát không đọc được alert" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as restore "$EDR_KAFKA_RESTORE_PASSWORD" topic consume alert -n 1
check "Gateway không đọc được topic nó ghi" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as agent-gateway "$EDR_KAFKA_AGENT_GATEWAY_PASSWORD" topic consume agent.events.raw -n 1
check "Gateway không tạo được topic" fails_with 'CLUSTER_AUTHORIZATION_FAILED|TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as agent-gateway "$EDR_KAFKA_AGENT_GATEWAY_PASSWORD" topic create edr-smoke-denied
check "Event sink không được ghi topic alert" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as event-sink "$EDR_KAFKA_EVENT_SINK_PASSWORD" topic produce alert <<<"edr-smoke"
check "Alert Management không được ghi topic nó đọc" fails_with 'TOPIC_AUTHORIZATION_FAILED|CLUSTER_AUTHORIZATION_FAILED' \
  redpanda_as alert-management "$EDR_KAFKA_ALERT_MANAGEMENT_PASSWORD" topic produce alert <<<"edr-smoke"
check "Alert Management không đọc được sự kiện thô" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as alert-management "$EDR_KAFKA_ALERT_MANAGEMENT_PASSWORD" topic consume agent.events.raw -n 1
check "Detection engine không đọc được topic nó ghi" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as detection-engine "$EDR_KAFKA_DETECTION_ENGINE_PASSWORD" topic consume alert -n 1
check "Detection engine không đọc được sự kiện thô" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as detection-engine "$EDR_KAFKA_DETECTION_ENGINE_PASSWORD" topic consume agent.events.raw -n 1
check "Detection engine không được ghi sự kiện" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as detection-engine "$EDR_KAFKA_DETECTION_ENGINE_PASSWORD" topic produce events.norm <<<"edr-smoke"
# Integration Service (LLD 06.22 mục 13): tài khoản có thật (đăng nhập được) nhưng ngoài topic alert không đọc
# gì. Sai mật khẩu hay chưa tạo tài khoản thì lỗi là SASL chứ không phải quyền topic, nên bước này đỏ.
check "Integration Service không đọc được sự kiện thô" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as integration-service "$EDR_KAFKA_INTEGRATION_SERVICE_PASSWORD" topic consume agent.events.raw -n 1
# Update Service (LLD 06.20 mục 14) chỉ được ghi topic audit: không ghi topic nào khác, và không đọc gì, kể cả audit.
check "Update Service không được ghi topic alert" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as update-service "$EDR_KAFKA_UPDATE_SERVICE_PASSWORD" topic produce alert <<<"edr-smoke"
check "Update Service không đọc được topic nó ghi" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as update-service "$EDR_KAFKA_UPDATE_SERVICE_PASSWORD" topic consume audit -n 1
# 06.22 Đ8: giờ của bản ghi trên alert là giờ broker nhận, để tuổi bản chờ không theo đồng hồ của bên phát.
check "topic alert ghi giờ của broker (LogAppendTime)" \
  grep -Eq '^message\.timestamp\.type[[:space:]]+LogAppendTime' <(redpanda_rpk topic describe alert -c)
check "Đối soát không được ghi topic nguồn" fails_with 'TOPIC_AUTHORIZATION_FAILED|CLUSTER_AUTHORIZATION_FAILED' \
  redpanda_as restore "$EDR_KAFKA_RESTORE_PASSWORD" topic produce agent.events.raw <<<"edr-smoke"
check "Đối soát không được xem tiến độ consumer group" fails_with 'GROUP_AUTHORIZATION_FAILED|group authorization failed' \
  redpanda_as restore "$EDR_KAFKA_RESTORE_PASSWORD" group describe edr-event-normalize
check "Danh tính phát lại không được xem tiến độ consumer group" fails_with 'GROUP_AUTHORIZATION_FAILED|group authorization failed' \
  redpanda_as dlq "$EDR_KAFKA_DLQ_PASSWORD" group describe edr-event-normalize
check "Danh tính lùi offset không được xem group Phase 1" fails_with 'GROUP_AUTHORIZATION_FAILED|group authorization failed' \
  redpanda_as dlq-rewind "$EDR_KAFKA_DLQ_REWIND_PASSWORD" group describe edr-agent-management-presence-v1
check "Danh tính lùi offset không được ghi sự kiện" fails_with 'TOPIC_AUTHORIZATION_FAILED|CLUSTER_AUTHORIZATION_FAILED' \
  redpanda_as dlq-rewind "$EDR_KAFKA_DLQ_REWIND_PASSWORD" topic produce agent.events.raw <<<"edr-smoke"
# Topic audit: nơi ghi chỉ ghi, Identity & Access chỉ đọc bằng đúng group của
# nó, ngoài ra không ai đụng được (06.23 mục 8.9).
check "Identity & Access không được ghi topic audit" fails_with 'TOPIC_AUTHORIZATION_FAILED|CLUSTER_AUTHORIZATION_FAILED' \
  redpanda_as identity-access "$EDR_KAFKA_IDENTITY_ACCESS_PASSWORD" topic produce audit <<<"edr-smoke"
check "Identity & Access xem được tiến độ group đọc kiểm toán" \
  redpanda_as identity-access "$EDR_KAFKA_IDENTITY_ACCESS_PASSWORD" group describe edr-identity-access-audit-v1
check "Gateway không được ghi topic audit" fails_with 'TOPIC_AUTHORIZATION_FAILED|CLUSTER_AUTHORIZATION_FAILED' \
  redpanda_as agent-gateway "$EDR_KAFKA_AGENT_GATEWAY_PASSWORD" topic produce audit <<<"edr-smoke"
check "Event sink không được ghi topic audit" fails_with 'TOPIC_AUTHORIZATION_FAILED|CLUSTER_AUTHORIZATION_FAILED' \
  redpanda_as event-sink "$EDR_KAFKA_EVENT_SINK_PASSWORD" topic produce audit <<<"edr-smoke"
check "Agent Management không đọc được topic audit" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as agent-management "$EDR_KAFKA_AGENT_MANAGEMENT_PASSWORD" topic consume audit -n 1
check "Event Search không đọc được topic audit" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as event-search "$EDR_KAFKA_EVENT_SEARCH_PASSWORD" topic consume audit -n 1
check "Event Search không được ghi topic alert" fails_with 'TOPIC_AUTHORIZATION_FAILED|CLUSTER_AUTHORIZATION_FAILED' \
  redpanda_as event-search "$EDR_KAFKA_EVENT_SEARCH_PASSWORD" topic produce alert <<<"edr-smoke"
check "Nơi ghi không xem được tiến độ group đọc kiểm toán" fails_with 'GROUP_AUTHORIZATION_FAILED|group authorization failed' \
  redpanda_as agent-management "$EDR_KAFKA_AGENT_MANAGEMENT_PASSWORD" group describe edr-identity-access-audit-v1
check "Event Search chỉ đọc bảng lịch sử" clickhouse_sql_as edr_event_search "$EDR_CLICKHOUSE_EVENT_SEARCH_PASSWORD" "SELECT count() FROM edr.events"
check "Event Search không đọc bảng đầu vào" fails_with "$ch_access_denied" \
  clickhouse_sql_as edr_event_search "$EDR_CLICKHOUSE_EVENT_SEARCH_PASSWORD" "SELECT count() FROM edr.events_raw"
check "Đối soát đọc được cả hai bảng sự kiện" clickhouse_sql_as edr_restore "$EDR_CLICKHOUSE_RESTORE_PASSWORD" \
  "SELECT (SELECT count() FROM edr.events_raw) + (SELECT count() FROM edr.events)"
check "Đối soát không đọc bảng cấu hình hạn lưu" fails_with "$ch_access_denied" \
  clickhouse_sql_as edr_restore "$EDR_CLICKHOUSE_RESTORE_PASSWORD" "SELECT count() FROM edr.event_retention"
check "Detection engine đọc được bảng lịch sử và mốc đọc an toàn" clickhouse_sql_as edr_detection "$EDR_CLICKHOUSE_DETECTION_PASSWORD" \
  "SELECT (SELECT count() FROM edr.events), horizon FROM edr.ingest_horizon"
check "Detection engine không đọc bảng cấu hình hạn lưu" fails_with "$ch_access_denied" \
  clickhouse_sql_as edr_detection "$EDR_CLICKHOUSE_DETECTION_PASSWORD" "SELECT count() FROM edr.event_retention"
for identity in edr_event_search edr_restore edr_detection; do
  case "$identity" in
    edr_event_search) password="$EDR_CLICKHOUSE_EVENT_SEARCH_PASSWORD" ;;
    edr_restore) password="$EDR_CLICKHOUSE_RESTORE_PASSWORD" ;;
    edr_detection) password="$EDR_CLICKHOUSE_DETECTION_PASSWORD" ;;
  esac
  check "$identity không được ghi bảng đầu vào" fails_with "$ch_access_denied|READONLY" \
    clickhouse_sql_as "$identity" "$password" "INSERT INTO edr.events_raw (record_seq) VALUES (1)"
done
check "Event sink không được ghi trực tiếp bảng lịch sử" fails_with "$ch_access_denied" \
  clickhouse_sql_as edr_event_sink "$EDR_CLICKHOUSE_EVENT_SINK_PASSWORD" "INSERT INTO edr.events (record_seq) VALUES (1)"

echo "Khoá CA"
# mounts in đích của các volume container đang mount, mỗi dòng một volume.
mounts() { docker inspect --format '{{range .Mounts}}{{.Name}}{{"\n"}}{{end}}' "$(container_id "$1")"; }
check "agent-management mount volume khoá CA" grep -qx "${project}_ca-key" <(mounts agent-management)
check "agent-gateway KHÔNG mount volume khoá CA" fails grep -qx "${project}_ca-key" <(mounts agent-gateway)
# Khoá ký Internal CA chỉ ở one-shot internal-ca-init; mọi service chạy lâu
# chỉ có volume chứng chỉ nội bộ riêng của mình (ADR 0007, 0008).
for svc in agent-management agent-gateway identity-access api-gateway event-search alert-management detection-engine \
  integration-service update-service; do
  check "$svc KHÔNG mount volume khoá Internal CA" fails grep -qx "${project}_internal-ca-key" <(mounts "$svc")
done
for svc in identity-access api-gateway event-search alert-management detection-engine integration-service update-service; do
  check "$svc KHÔNG mount volume khoá Agent CA" fails grep -qx "${project}_ca-key" <(mounts "$svc")
done
# Detection engine vừa gọi vừa nhận nên có hai cặp khoá (06.16 việc mở 12). docker
# cp đọc được cả container không có shell.
check "detection-engine có cặp khoá nhận lời gọi riêng trong volume của nó" \
  docker cp "$(container_id detection-engine):/etc/edr/internal-tls/server/tls.crt" -
# Event Search ngược lại: nhận lời gọi bằng cặp ở gốc volume, và việc xuất tệp tự gọi
# Agent Management lấy phạm vi bị chặn bằng cặp client/ (LLD 9.9 mục 8.1).
check "event-search có cặp khoá gọi Agent Management riêng trong volume của nó" \
  docker cp "$(container_id event-search):/etc/edr/internal-tls/client/tls.crt" -
# Alert Management cũng vậy: giao cảnh báo khớp quy tắc email sang Integration Service (LLD 06.19 mục 23).
check "alert-management có cặp khoá gọi Integration Service riêng trong volume của nó" \
  docker cp "$(container_id alert-management):/etc/edr/internal-tls/client/tls.crt" -
# Update Service cũng vậy: báo danh mục gói và xin xoá gói ở Agent Management (LLD 06.20 mục 8).
check "update-service có cặp khoá gọi Agent Management riêng trong volume của nó" \
  docker cp "$(container_id update-service):/etc/edr/internal-tls/client/tls.crt" -

echo "Khoá ký gói cập nhật (LLD 06.20 mục 5 và 14, ADR 0018)"
package_keys="$(realpath "${EDR_STORE_TLS_DIR:-$root/deploy/compose/store-tls}/../package-keys")"
# private_key_mounts in mọi thư mục trên máy mà một container của lab đang mount và từ đó đọc được khoá bí mật: chính
# thư mục private, thứ gì bên trong nó, hoặc một thư mục cha của nó. Không in gì là không container nào thấy khoá.
private_key_mounts() {
  local source
  "${compose[@]}" ps -aq | xargs docker inspect --format '{{range .Mounts}}{{.Source}}{{"\n"}}{{end}}' | sort -u |
    while read -r source; do
      if [[ -n "$source" && ("$package_keys/private/" == "${source%/}/"* || "$source" == "$package_keys/private/"*) ]]; then
        echo "$source"
      fi
    done
}
check "lab có khoá bí mật để ký gói, và chỉ người chạy lab đọc được thư mục đó" \
  test "$(stat -c %a "$package_keys/private")" = 700
check "không container nào mount khoá bí mật ký gói" test -z "$(private_key_mounts)"
check "update-service mount thư mục khoá công khai" grep -qx "$package_keys/public" \
  <(docker inspect --format '{{range .Mounts}}{{.Source}}{{"\n"}}{{end}}' "$(container_id update-service)")
check "khoá của lab không lọt vào git" git -C "$root" check-ignore -q "$root/deploy/compose/package-keys/private/agent.key"
check "Update Service không khởi động khi thiếu thư mục khoá, và nêu đường dẫn" \
  fails_with 'EDR_UPDATE_SERVICE_TRUSTED_KEYS_DIR.*/khong-co' \
    "${compose[@]}" run --rm -T --no-deps -e EDR_UPDATE_SERVICE_TRUSTED_KEYS_DIR=/khong-co update-service

# Agent giả lập dùng tệp trạng thái riêng cho mỗi lần smoke, để lần chạy
# trước (volume còn giữ) không làm lần này thành "dùng lại".
sim_state="/var/lib/edr-agent-sim/smoke-$(date +%s).db"
# sim chạy agent giả lập trên mạng Compose. $1 = lệnh con (enroll, kt05),
# phần còn lại = biến môi trường thêm (-e …).
sim() {
  local cmd="$1"; shift
  "${compose[@]}" run --rm -T -e EDR_AGENT_SIM_STATE_FILE="$sim_state" "$@" agent-sim "$cmd" 2>/dev/null
}
# sim_err như sim nhưng chỉ in stderr, nơi agent giả lập ghi lỗi; dùng cho ca mà lệnh phải thất bại.
sim_err() {
  local cmd="$1"; shift
  { "${compose[@]}" run --rm -T -e EDR_AGENT_SIM_STATE_FILE="$sim_state" "$@" agent-sim "$cmd" >/dev/null || true; } 2>&1
}
echo "Agent giả lập"
check "CLI từ chối cấp token cho nhóm chưa tồn tại" \
  fails_with 'Không tìm thấy đối tượng' "${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group "smoke-missing-$RANDOM-$RANDOM"
"${compose[@]}" exec -T agent-management /app/edr-agent-management group create --name smoke >/dev/null
token="$("${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group smoke --max-uses 1 --ttl 10m)"
if ! first="$(sim enroll -e EDR_AGENT_SIM_ENROLL_TOKEN="$token")"; then
  echo "  ✘ Lệnh Enroll của agent giả lập thất bại" >&2
  exit 1
fi
# Chỉ dùng UUID đã kiểm tra cho so khớp đầu ra và lệnh thu hồi ở các bước sau.
if [[ ! "$first" =~ ^enrolled\ agent_id=([0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12})$ ]]; then
  echo "  ✘ Agent giả lập không trả đúng định dạng enrolled agent_id=<UUID>" >&2
  exit 1
fi
agent_id="${BASH_REMATCH[1]}"
echo "  ✔ agent giả lập Enroll được qua cổng agent ($first)"
check "chạy lần hai dùng lại định danh, không Enroll" \
  test "$(sim enroll || true)" = "reused agent_id=$agent_id"
kt05="$(sim kt05 || true)"
check "kịch bản KT-05 gửi một lô ba bản ghi và nhận Ack (${kt05:-không có kết quả})" \
  test "$kt05" = "kt05 agent_id=$agent_id batches=1 acked=3 acked_seq=3"
# Mốc thuộc Agent Management (ADR 0010): đọc qua HelloResult của một phiên
# mới như Agent thật, không đọc database.
check "HelloResult báo mốc telemetry 3 cho agent $agent_id" \
  test "$(sim hello || true)" = "hello agent_id=$agent_id telemetry=3"
# Lô đã Ack nằm trên bus (06.1 "Trình tự ghi lô" bước 3): một envelope.
check "lô KT-05 đã Ack có đúng một envelope key $agent_id trên agent.events.raw" \
  test "$(raw_records "$agent_id")" = 1
# Đối soát đọc thật bản ghi đã Ack bằng danh tính riêng, không vào group.
check "Đối soát đọc được envelope trên topic nguồn" \
  grep -Fxq "$agent_id" <(redpanda_as restore "$EDR_KAFKA_RESTORE_PASSWORD" topic consume agent.events.raw --offset :end --format '%k\n')
# Event normalize tách envelope thành từng sự kiện OCSF (06.4 mục 2–3).
check "Event normalize ghi bản ghi 1–3 của KT-05 lên events.norm, key $agent_id" \
  eventually 60 norm_seqs_are "$agent_id" "1 2 3"
check "Danh tính lùi offset xem được tiến độ group Event normalize" \
  redpanda_as dlq-rewind "$EDR_KAFKA_DLQ_REWIND_PASSWORD" group describe edr-event-normalize
# Nhánh SCAN (ticket 18): đúng cặp group/topic đã duyệt, không rộng hơn.
check "Danh tính lùi offset xem được tiến độ group SCAN" \
  redpanda_as dlq-rewind "$EDR_KAFKA_DLQ_REWIND_PASSWORD" group describe edr-event-normalize-scan
check "Danh tính lùi offset không đọc được DLQ SCAN" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as dlq-rewind "$EDR_KAFKA_DLQ_REWIND_PASSWORD" topic consume agent.scan.dlq -n 1
check "Event normalize không được ghi topic nguồn SCAN" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as event-normalize "$EDR_KAFKA_EVENT_NORMALIZE_PASSWORD" topic produce agent.scan <<<"edr-smoke"
check "Danh tính phát lại không được ghi events.norm" fails_with 'TOPIC_AUTHORIZATION_FAILED' \
  redpanda_as dlq "$EDR_KAFKA_DLQ_PASSWORD" topic produce events.norm <<<"edr-smoke"
check "ba sự kiện là Authentication 3002 đăng nhập thất bại" \
  test "$(norm_failed_logons "$agent_id")" = 3
# Event sink ghi ba sự kiện vào kho (06.4 mục 4), hạn lưu 7 ngày tính từ giờ
# nhận lần đầu (luồng TELEMETRY).
check "Event sink ghi bản ghi 1–3 của KT-05 vào edr.events" \
  eventually 60 store_seqs_are "$agent_id" "1 2 3"
check "ba dòng KT-05 hết hạn đúng 7 ngày sau giờ nhận lần đầu" \
  test "$(clickhouse_sql "SELECT countIf(expires_at = received_at + INTERVAL 7 DAY) FROM edr.events WHERE agent_id = '$agent_id'")" = 3
# Bản ghi không phải envelope trên agent.events.raw vào events.raw.dlq, key là
# toạ độ nguồn "<topic>:<partition>:<offset>" (06.4 mục 3 và 6). Byte đầu
# 0x6e là trường 13 với kiểu wire 6 không tồn tại, nên chắc chắn không giải
# mã được. rpk in "<partition>:<offset>" của bản ghi vừa ghi.
broken_at="$(printf 'edr-smoke-not-an-envelope\n' |
  redpanda_rpk topic produce agent.events.raw -k edr-smoke -o '%p:%o\n' || true)"
check "Event normalize đưa bản ghi không phải envelope vào events.raw.dlq, key agent.events.raw:${broken_at:-?}" \
  eventually 60 dlq_has_key "agent.events.raw:$broken_at"

echo "Luật certutil (LLD 06.16 mục 13, ca 1–3)"
# Luật mẫu do job detection-engine-seed tạo (internal/detectionengine/seed.go).
certutil_rule="6f1c2b7e-0d5a-4e39-9b64-2c8d71a5e301"

# certutil_agent đăng ký một bản cài mới có tệp trạng thái riêng tên $1 và in
# agent_id. Mỗi ca dùng một bản cài: cảnh báo gộp theo bản cài, và trong 5 phút sau
# bản tin đầu (cooldown) luật chỉ cộng dồn chứ chưa gửi tiếp.
certutil_agent() {
  local token enrolled
  token="$("${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group smoke --max-uses 1 --ttl 10m)"
  enrolled="$(sim_state="${sim_state%.db}-$1.db" sim enroll -e EDR_AGENT_SIM_ENROLL_TOKEN="$token")"
  echo "${enrolled#enrolled agent_id=}"
}

# certutil_sent gửi chuỗi cha explorer → Word → cmd và ba sự kiện certutil -urlcache
# trong một lô từ bản cài $2 (tệp trạng thái $1); đạt khi Agent nhận Ack cho cả sáu.
certutil_sent() {
  test "$(sim_state="${sim_state%.db}-$1.db" sim certutil || true)" = "certutil agent_id=$2 batches=1 acked=6 acked_seq=6"
}

# certutil_messages in số lần của từng bản tin certutil về bản cài $1 trên topic
# alert, cách nhau một dấu cách. "3" là đúng một bản tin ghi ba lần.
certutil_messages() {
  redpanda_rpk topic consume alert --offset :end --format '%v\n' |
    grep -F "\"uid\":\"$certutil_rule\"" | grep -F "\"agent_id\":\"$1\"" |
    grep -o '"count":[0-9]*' | cut -d: -f2 | paste -sd' ' || true
}

# certutil_once đạt khi bản cài $1 có đúng một bản tin số lần 3, Alert Management có
# đúng một cảnh báo số lần 3, và sổ khớp giữ ba kết quả mà không còn phần nào chờ gửi.
# Thiếu vế cuối thì một lần đếm trùng sẽ lọt, vì nó nằm chờ hết cooldown mới gửi.
certutil_once() {
  test "$(certutil_messages "$1")" = 3 &&
    test "$(psql_as alert_management_migration "$EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_alert_management \
      "SELECT string_agg(event_count::text, ' ') FROM alert WHERE rule_id = '$certutil_rule' AND entity_value = '$1'")" = 3 &&
    test "$(psql_as detection_engine_migration "$EDR_DETECTION_ENGINE_DB_MIGRATION_PASSWORD" edr_detection_engine \
      "SELECT string_agg(stored_count || ':' || pending_count, ' ') FROM alert_group WHERE rule_id = '$certutil_rule' AND entity = '$1'")" = 3:0
}

certutil_first="$(certutil_agent certutil)"
check "ca 1: Agent gửi ba sự kiện certutil -urlcache cùng chuỗi cha trong một lô" certutil_sent certutil "$certutil_first"
check "ca 1: đúng một bản tin số lần 3 trên topic alert và một cảnh báo số lần 3" \
  eventually 60 certutil_once "$certutil_first"

# Ca 2: ghi lại nguyên byte envelope lên topic nguồn, như khi Gateway hay Vector gửi
# lại. Hex vì envelope là protobuf nhị phân.
certutil_raw="$(redpanda_rpk topic consume agent.events.raw --offset :end --format '%k %v{hex}\n' |
  awk -v key="$certutil_first" '$1 == key { print $2 }')"
check "ca 2: ghi lại envelope certutil lên agent.events.raw" \
  redpanda_rpk topic produce agent.events.raw -k "$certutil_first" -f '%v{hex}\n' <<<"$certutil_raw"
check "ca 2: kho sự kiện có bản sao vật lý của cả sáu sự kiện" \
  eventually 60 store_seqs_are "$certutil_first" "1 1 2 2 3 3 4 4 5 5 6 6"

# Ca 3: sự kiện tới lúc Detection engine dừng. Cảnh báo của nó cũng chứng minh luật đã
# đọc qua các bản sao ở ca 2, nên ca 2 kết luận sau ca này thay vì chờ một khoảng cố định.
"${compose[@]}" stop detection-engine
certutil_second="$(certutil_agent certutil-stopped)"
check "ca 3: Detection engine dừng, Agent vẫn gửi được và nhận Ack" certutil_sent certutil-stopped "$certutil_second"
check "ca 3: sáu sự kiện nằm trong kho khi chưa có luật nào đọc" \
  eventually 60 store_seqs_are "$certutil_second" "1 2 3 4 5 6"
"${compose[@]}" start detection-engine
check "ca 3: chạy lại thì đủ một bản tin số lần 3 và một cảnh báo số lần 3" \
  eventually 60 certutil_once "$certutil_second"
check "ca 2: envelope ghi lại không sinh bản tin mới, số lần vẫn là 3" certutil_once "$certutil_first"

echo "Công cụ vận hành DLQ (ticket 07 Phase 2)"
# Chạy công cụ qua Compose như người vận hành: kiểm mạng (data tới Redpanda,
# backend tới PostgreSQL), job dlq-migrate và quyền runtime của edr_dlq. Luồng
# phát lại đầy đủ (rút ngắn hạn lưu, sửa ánh xạ, đúng ID sự kiện) nằm ở test
# tích hợp TestDLQTool*. dlq_tool chạy một lệnh của công cụ; lần đầu Compose
# chạy job dlq-migrate trước. timeout: broker treo thì báo ✘ thay vì treo smoke.
dlq_tool() { timeout 120 "${compose[@]}" run --rm -T dlq "$@" 2>/dev/null; }
dlq_shown="$(dlq_tool show --source "agent.events.raw:${broken_at:-0:0}" || true)"
# Dòng đầu của mỗi bản ghi "show" in là "dlq=<topic>:<partition>:<offset>".
dlq_at="$(sed -nE 's/^dlq=(events\.raw\.dlq:[0-9]+:[0-9]+)$/\1/p' <<<"$dlq_shown" | head -1)"
check "công cụ DLQ tìm bản ghi theo toạ độ nguồn agent.events.raw:${broken_at:-?} (${dlq_at:-không thấy})" \
  test -n "$dlq_at"
check "công cụ DLQ đánh giá bản ghi không có danh tính là không phát lại được (NO_IDENTITY)" \
  grep -q '^replay=refused reason=NO_IDENTITY ' <<<"$dlq_shown"
check "công cụ DLQ thống kê mã INVALID_RAW_ENVELOPE theo nguồn agent.events.raw" \
  grep -q '^source_topic=agent.events.raw error_code=INVALID_RAW_ENVELOPE ' <(dlq_tool stats || true)
# Phát lại đúng bản ghi đó: công cụ bỏ qua nó (không có gì để ghi lại) nhưng
# vẫn ghi đủ ba loại dòng kiểm toán bằng role runtime.
dlq_offset="${dlq_at##*:}"
dlq_partition="${dlq_at%:*}"
dlq_partition="${dlq_partition##*:}"
dlq_replayed="$(dlq_tool replay --partition "${dlq_partition:-0}" --from "${dlq_offset:-0}" --to "${dlq_offset:-0}" || true)"
check "phát lại bản ghi đó bỏ qua nó, không ghi gì lên agent.events.raw (replayed=0 skipped=1)" \
  grep -qE '^replay request_id=[0-9a-f-]{36} replayed=0 skipped=1 failed=0 filtered=0$' <<<"$dlq_replayed"
dlq_request="$(sed -nE 's/^replay request_id=([0-9a-f-]{36}) .*/\1/p' <<<"$dlq_replayed")"
# Đọc bằng role migration: role runtime chỉ được INSERT (ADR 0009).
dlq_audit() {
  psql_as dlq_migration "$EDR_DLQ_DB_MIGRATION_PASSWORD" edr_dlq \
    "SELECT string_agg(action || ' ' || outcome || ' ' || coalesce(reason_code, '-'), ',' ORDER BY CASE action WHEN 'dlq.replay.start' THEN 0 WHEN 'dlq.replay.record' THEN 1 ELSE 2 END) FROM audit_events WHERE request_id = '${dlq_request:-00000000-0000-0000-0000-000000000000}'"
}
check "kiểm toán phát lại trong edr_dlq: start, bản ghi bị từ chối NO_IDENTITY, finish" \
  test "$(dlq_audit)" = "dlq.replay.start success -,dlq.replay.record failure NO_IDENTITY,dlq.replay.finish success -"
# Bản ghi DLQ giữ tới hạn lưu kể cả sau khi đã xử lý (ticket 07).
check "bản ghi DLQ vẫn còn sau khi phát lại" dlq_has_key "agent.events.raw:$broken_at"
dlq_runtime=(psql_as dlq_runtime "$EDR_DLQ_DB_RUNTIME_PASSWORD" edr_dlq)
for sql in "SELECT count(*) FROM audit_events" "UPDATE audit_events SET outcome = outcome" \
  "DELETE FROM audit_events" "TRUNCATE audit_events"; do
  check "dlq_runtime bị chặn: $sql" fails_with 'permission denied' "${dlq_runtime[@]}" "$sql"
done

echo "Tải gói trên cùng cổng"
# Phần này chạy trên mọi lab; tải một gói thật cần nhập gói trước, ở mục "Gói cập nhật" bên dưới.
# Đọc cổng công bố của lab đang chạy, kể cả khi smoke dùng override riêng.
agent_addr="$(docker port "$(container_id agent-gateway)" 8443/tcp | head -1)"
agent_port="${agent_addr##*:}"
# package_code in mã HTTP khi máy chủ, không có chứng chỉ agent, GET /pkg/$1. -k: chỉ kiểm Gateway từ chối, không gửi gì
# nhạy cảm; chứng chỉ Gateway cấp cho tên trong mạng Compose nên không khớp 127.0.0.1. --path-as-is: curl không tự rút gọn
# đường dẫn trước khi gửi.
package_code() { curl -sk --path-as-is -o /dev/null -w '%{http_code}' "https://127.0.0.1:$agent_port/pkg/$1"; }
for kind in agent content; do
  check "tải gói loại $kind không chứng chỉ từ máy chủ bị từ chối 401" test "$(package_code "$kind/1.0.0/package.manifest")" = 401
done

echo "Cô lập dữ liệu giữa các service và quyền runtime"
for db in agent_management agent_gateway identity_access dlq integration_service update_service; do
  pw_var="EDR_${db^^}_DB_RUNTIME_PASSWORD"
  psql_runtime=(psql_as "${db}_runtime" "${!pw_var}" "edr_$db")
  check "${db}_runtime kết nối được database của mình" "${psql_runtime[@]}" "SELECT 1"
  check "${db}_runtime bị chặn tạo bảng" \
    fails_with 'permission denied for schema public' "${psql_runtime[@]}" 'CREATE TABLE forbidden_ddl(id int)'
  check "${db}_runtime bị chặn đổi sang role migration" \
    fails_with 'permission denied to set role' "${psql_runtime[@]}" "SET ROLE ${db}_migration"
  for other in agent_management agent_gateway identity_access dlq integration_service update_service; do
    [[ "$db" != "$other" ]] || continue
    check "${db}_runtime bị chặn kết nối edr_$other" \
      fails_with "$pg_connect_denied" psql_as "${db}_runtime" "${!pw_var}" "edr_$other" 'SELECT 1'
  done
done
check "agent_management_runtime bị chặn đổi cấu trúc bảng token hiện có" \
  fails_with 'must be owner of table' psql_as agent_management_runtime "$EDR_AGENT_MANAGEMENT_DB_RUNTIME_PASSWORD" \
    edr_agent_management 'ALTER TABLE enrollment_token ADD COLUMN forbidden_ddl int'

echo "Web Console và Identity & Access"
# Gateway công bố HTTPS theo EDR_API_GATEWAY_PUBLISH (mặc định 127.0.0.1:443).
# Đọc địa chỉ thật từ Docker để smoke chạy được với mọi giá trị trong .env.
console_addr="$(docker port "$(container_id api-gateway)" 8443/tcp | head -1)"
console_url="https://${console_addr/0.0.0.0/127.0.0.1}"
# console_curl gọi Gateway như trình duyệt cùng origin. -k vì lab dùng chứng
# chỉ tự ký của api-gateway-tls; --resolve giữ Host đúng tên trong ORIGIN.
origin_host="${EDR_API_GATEWAY_ORIGIN#https://}"
console_curl() {
  curl -sk --max-time 10 --resolve "${origin_host}:${console_addr##*:}:${console_addr%:*}" \
    -H "Origin: $EDR_API_GATEWAY_ORIGIN" "$@"
}
console_base="https://${origin_host}:${console_addr##*:}"
check "Gateway trả trang Web Console tại $console_url" \
  grep -qi '<!doctype html>' <(console_curl "$console_base/")
check "API cần phiên trả 401 SESSION_INVALID khi không có cookie" \
  grep -q '"code":"SESSION_INVALID"' <(console_curl "$console_base/api/v1/users")
check "tình trạng tích hợp cũng đòi phiên" \
  grep -q '"code":"SESSION_INVALID"' <(console_curl "$console_base/api/v1/integrations")
check "kho gói cập nhật cũng đòi phiên" \
  grep -q '"code":"SESSION_INVALID"' <(console_curl "$console_base/api/v1/packages")
check "đăng nhập sai trả 401 LOGIN_DENIED với thông báo chung" \
  grep -q '"code":"LOGIN_DENIED"' <(console_curl -H 'Content-Type: application/json' \
    -d '{"username":"edr-smoke-khong-ton-tai","password":"sai-mat-khau"}' "$console_base/api/v1/auth/login")

# Bảng kiểm toán chỉ nhận INSERT từ role runtime (ADR 0009). INSERT đã được
# chứng minh bằng chính các lần đăng nhập trên; ở đây chỉ thử các quyền bị cấm.
iam_runtime=(psql_as identity_access_runtime "$EDR_IDENTITY_ACCESS_DB_RUNTIME_PASSWORD" edr_identity_access)
for sql in "SELECT count(*) FROM audit_events" "UPDATE audit_events SET outcome = outcome" \
  "DELETE FROM audit_events" "TRUNCATE audit_events"; do
  check "identity_access_runtime bị chặn: $sql" fails_with 'permission denied' "${iam_runtime[@]}" "$sql"
done
check "identity_access_runtime bị chặn ALTER bảng kiểm toán" \
  fails_with 'must be owner of table' "${iam_runtime[@]}" 'ALTER TABLE audit_events ADD COLUMN forbidden_ddl int'

# Mật khẩu của edr-smoke-admin, tài khoản do chính smoke tạo. Suy ra từ một mật khẩu ngẫu nhiên trong .env thay vì sinh mới
# mỗi lần, để lần chạy sau trên cùng lab vẫn nhập được gói; ai đọc được .env thì vốn đã vào được mọi database của lab.
admin_pw="smoke-$(printf 'edr-smoke-admin:%s' "$EDR_POSTGRES_PASSWORD" | sha256sum | cut -c1-32)"
# admin_login mở một phiên của edr-smoke-admin: tệp cookie ở jar, token CSRF ở csrf (rỗng khi không đăng nhập được).
admin_login() {
  local login
  jar="$(mktemp)"
  login="$(console_curl -c "$jar" -H 'Content-Type: application/json' \
    -d "{\"username\":\"edr-smoke-admin\",\"password\":\"$admin_pw\"}" "$console_base/api/v1/auth/login")"
  csrf="$(sed -nE 's/.*"csrf_token":"([A-Za-z0-9_-]{43})".*/\1/p' <<<"$login")"
}
# admin_logout đóng phiên đó và in mã HTTP. IAM giữ tối đa 3 phiên mỗi tài khoản.
admin_logout() {
  console_curl -o /dev/null -w '%{http_code}' -b "$jar" -X POST -H "X-CSRF-Token: $csrf" "$console_base/api/v1/auth/logout"
  rm -f "$jar"
}

# packages_page in thân GET /api/v1/packages, trang Gói cập nhật.
packages_page() { console_curl -b "$jar" "$console_base/api/v1/packages"; }

# upgrade_lock in khoá nâng cấp đang mở như trang Gói cập nhật nhận (LLD 06.21 mục 10.1), rỗng khi không khoá. Cần phiên
# Administrator ở jar. Thoát khác 0 khi không đọc được trang, để lỗi không bị hiểu là không khoá.
upgrade_lock() {
  local page
  page="$(console_curl -b "$jar" "$console_base/api/v1/agent-versions")" && jq -e '.versions' <<<"$page" >/dev/null || return
  jq -c '.lock // empty' <<<"$page"
}
# unlock_upgrades mở khoá đó nếu đang khoá, như Administrator xem hộp mở khoá rồi bấm Mở khoá. Đạt khi vốn không khoá hoặc
# mở được. Cần phiên ở jar và token ở csrf, và lab_api.
unlock_upgrades() {
  local lock
  lock="$(upgrade_lock)" || return
  test -z "$lock" ||
    test "$(api_status "$jar" "$csrf" POST /agent-upgrades/unlock "$(jq -c '{lock_id, targets_digest}' <<<"$lock")")" = 204
}

# Luồng có Administrator chỉ chạy trên lab chưa khởi tạo (như CI sau
# lab-clean): nhiều kiểm của nó cần dữ liệu còn trống, và smoke không
# đụng tới Administrator mà người dùng đã tạo.
if [[ "$("${compose[@]}" exec -T identity-access /app/edr-identity-access admin list | wc -l)" -le 1 ]]; then
  check "admin init tạo Administrator đầu tiên (mật khẩu qua stdin)" \
    "${compose[@]}" exec -T identity-access /app/edr-identity-access admin init --username edr-smoke-admin --password-file /dev/stdin <<<"$admin_pw"
  check "admin init lần hai bị từ chối" \
    fails "${compose[@]}" exec -T identity-access /app/edr-identity-access admin init --username other --password-file /dev/stdin <<<"$admin_pw"
  admin_login
  check "đăng nhập Administrator qua HTTPS nhận cookie __Host-edr_session và token CSRF" \
    test -n "$csrf" -a -n "$(grep -F __Host-edr_session "$jar")"
  # Đường của trang Tích hợp trong lab thật: Gateway → mTLS → Integration Service → PostgreSQL.
  check "tình trạng tích hợp qua HTTPS báo chưa khai SIEM" \
    grep -q '"siem":{"state":"not_configured"' <(console_curl -b "$jar" "$console_base/api/v1/integrations")
  # Đường của trang Gói cập nhật: Gateway → mTLS → Update Service → PostgreSQL và volume kho gói. Lab tự sinh một khoá
  # cho mỗi loại gói, tên tệp là mã khoá.
  # package_page_code in mã HTTP của GET /api/v1/$1.
  package_page_code() { console_curl -o /dev/null -w '%{http_code}' -b "$jar" "$console_base/api/v1/$1"; }
  # package_store_empty đạt khi trang thấy kho trống, còn chỗ, và mỗi loại tin đúng khoá công khai của lab.
  package_store_empty() {
    local expected
    expected="$(for kind in agent content rules; do
      echo "$kind=$(basename "$(find "$package_keys/public/$kind" -name '*.pem')" .pem)"
    done | paste -sd' ' -)"
    packages_page | jq -e --arg keys "$expected" '.packages == [] and .free_bytes > 0 and .min_free_bytes > 0
      and (.server_version | test("^[0-9]+[.][0-9]+[.][0-9]+$"))
      and ([.trusted_keys[] | .kind + "=" + (.key_ids | join(","))] | join(" ")) == $keys
      and all(.trusted_keys[]; .rejected_files == [])'
  }
  check "kho gói cập nhật qua HTTPS trống, tin đúng ba khoá của lab" package_store_empty
  # Update Service dừng chỉ làm hỏng trang của nó (LLD 06.20 mục 13).
  "${compose[@]}" stop update-service
  check "Update Service dừng: trang Gói cập nhật trả 503" test "$(package_page_code packages)" = 503
  for page in users integrations machines rules; do
    check "Update Service dừng: /api/v1/$page vẫn trả 200" test "$(package_page_code "$page")" = 200
  done
  "${compose[@]}" start update-service
  check "Update Service chạy lại: trang Gói cập nhật dùng được, không phải khởi động lại API Gateway" \
    eventually 60 package_store_empty

  # Bản thử SIEM đi hết đường (LLD 06.22 mục 7.4 và 13): khai bộ nhận Filebeat của lab qua đúng API mà trang
  # Tích hợp dùng, gửi bản thử, rồi tìm nó trong thứ Filebeat đã nhận và tự đọc.
  receiver_tls="${EDR_STORE_TLS_DIR:-$root/deploy/compose/store-tls}/../receiver-tls"
  # siem_save lưu cấu hình SIEM. $1 = version đang có (0 khi khai lần đầu); $2 = biểu thức jq thêm trường vào
  # thân, được dùng $cert và $key. Khoá đi qua --rawfile và stdin nên không nằm trên dòng lệnh.
  siem_save() {
    jq -n --argjson version "$1" --rawfile ca "$receiver_tls/ca.crt" --rawfile cert "$receiver_tls/edr-client.crt" \
      --rawfile key "$receiver_tls/edr-client.key" \
      "{version: \$version, host: \"siem.lab\", port: 6514, min_severity: 2, enabled: false, ca_pem: \$ca} $2" |
      console_curl -b "$jar" -X PUT -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
        --data-binary @- "$console_base/api/v1/integrations/siem"
  }
  # siem_test gửi một bản thử và in thân trả về. --max-time dài hơn mặc định của console_curl: gửi có thể mất
  # hàng chục giây khi bên nhận chậm.
  siem_test() {
    console_curl --max-time 60 -b "$jar" -X POST -H "X-CSRF-Token: $csrf" "$console_base/api/v1/integrations/siem/test"
  }
  # siem_refused đạt khi bộ nhận từ chối vì thiếu chứng chỉ phía EDR.
  siem_refused() { siem_test | grep -q '"written":false,"code":"","error_code":"TLS_CLIENT_CERT_REQUIRED"'; }
  # siem_received đạt khi Filebeat đã đọc được bản thử mã $1 với đúng đầu syslog và các trường CEF.
  siem_received() {
    "${compose[@]}" exec -T siem-receiver bash -c 'cat /usr/share/filebeat/data/siem/events*' |
      jq -e --arg code "$1" 'select(.cef.extensions.externalId == $code)
        | .cef.name == "Bản thử kết nối" and .cef.device.vendor == "EDR Server"
          and .cef.device.event_class_id == "edr-test" and .cef.extensions.message == "Gửi từ trang Tích hợp"
          and .log.syslog.hostname == "edr-server" and .log.syslog.msgid == "test"'
  }
  check "lưu đích SIEM là bộ nhận của lab, tin CA của nó" grep -q '"version":1' <(siem_save 0 '')
  check "bản thử thiếu chứng chỉ phía EDR bị bộ nhận từ chối kèm lý do" eventually 60 siem_refused
  check "nạp chứng chỉ và khoá phía EDR" grep -q '"version":2' \
    <(siem_save 1 '+ {client_certificate: {remove: false, cert_pem: $cert, key_pem: $key}}')
  sent="$(siem_test || true)"
  siem_code="$(sed -nE 's/.*"written":true,"code":"(EDR-TEST-[0-9A-Z]{8})","error_code":"".*/\1/p' <<<"$sent")"
  check "gửi bản thử ghi được lên kết nối và đóng sạch: ${sent:-không có phản hồi}" test -n "$siem_code"
  # Filebeat gom sự kiện vài giây rồi mới ghi ra tệp.
  check "Filebeat nhận bản thử ${siem_code:-?} và đọc đúng các trường CEF" eventually 60 siem_received "${siem_code:-khong-co-ma}"
  check "đọc lại cấu hình chỉ thấy tên chứng chỉ, không thấy khoá" \
    grep -q '"client_certificate":{"subject":"CN=edr-server"' <(console_curl -b "$jar" "$console_base/api/v1/integrations/siem")
  # Dòng thứ hai của tệp PEM là phần đầu của khoá.
  key_line="$(sed -n 2p "$receiver_tls/edr-client.key")"
  check "khoá phía EDR không vào log của Integration Service và API Gateway" \
    fails grep -qF -- "$key_line" <("${compose[@]}" logs --no-color integration-service api-gateway)
  # Kết nối ra ngoài không vào được EDR (LLD 06.22 mục 4.2), thử trên mạng Compose thật: tên service,
  # loopback, địa chỉ siêu dữ liệu của máy đám mây, IPv4 lồng trong IPv6 và đầu .1 của mạng ingress.
  # Đổi đích phải bỏ chứng chỉ phía EDR. Mỗi lần lưu tăng version một; kiểm cả lời lưu, vì lưu trượt thì
  # bản thử vẫn đi tới đích trước đó.
  siem_blocked() { siem_test | grep -q '"written":false,"code":"","error_code":"ADDRESS_BLOCKED"'; }
  siem_version=2
  for target in postgres redpanda api-gateway 127.0.0.1 169.254.169.254 ::ffff:127.0.0.1 172.30.243.1; do
    check "lưu đích $target" grep -q "\"version\":$((siem_version + 1))[^0-9]" \
      <(siem_save "$siem_version" "+ {host: \"$target\", client_certificate: {remove: true}}")
    siem_version=$((siem_version + 1))
    check "bản thử tới $target bị từ chối vì địa chỉ bị chặn" siem_blocked
  done
  # Bộ nhận của lab nằm trên địa chỉ nội bộ của "tổ chức" (mạng external) nên vẫn nối được.
  siem_written() { siem_test | grep -q '"written":true'; }
  check "lưu lại đích là bộ nhận của lab" grep -q "\"version\":$((siem_version + 1))[^0-9]" \
    <(siem_save "$siem_version" '+ {client_certificate: {remove: false, cert_pem: $cert, key_pem: $key}}')
  check "sau các lần bị chặn, bộ nhận của lab vẫn nối được" eventually 60 siem_written

  # Cảnh báo của KT-05 hiện ở SIEM (LLD 06.22 mục 6 và 14): bật công tắc qua đúng API của trang Tích hợp,
  # gây một cảnh báo certutil trên một bản cài mới, rồi đọc dòng đó trong thứ Filebeat đã nhận và tự đọc.
  # certutil_alert_id in AlertID (hex) của cảnh báo certutil thuộc bản cài $1, rỗng khi chưa có. Đây là ID mà
  # Console dùng, và dòng ở SIEM phải mang đúng nó ở cs1.
  certutil_alert_id() {
    psql_as alert_management_migration "$EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_alert_management \
      "SELECT encode(alert_id, 'hex') FROM alert WHERE rule_id = '$certutil_rule' AND entity_value = '$1'"
  }
  # siem_events in các sự kiện Filebeat của những dòng cảnh báo có AlertID $1, mỗi sự kiện một dòng JSON.
  siem_events() {
    "${compose[@]}" exec -T siem-receiver bash -c 'cat /usr/share/filebeat/data/siem/events*' |
      jq -c --arg id "$1" 'select(.cef.extensions.deviceCustomString1 == $id)'
  }
  # siem_certutil đạt khi SIEM có đúng một dòng của cảnh báo certutil thuộc bản cài $1, với đúng đầu syslog và
  # các trường CEF. Filebeat đổi tên trường CEF: cnt thành baseEventCount, dhost thành destinationHostName,
  # cs1, cs4 thành deviceCustomString1, deviceCustomString4.
  siem_certutil() {
    local id
    id="$(certutil_alert_id "$1")"
    test -n "$id" && siem_events "$id" | jq -es --arg rule "$certutil_rule" '
      length == 1 and (.[0]
        | .log.syslog.hostname == "edr-server" and .log.syslog.msgid == "alert"
          and .cef.device.event_class_id == $rule and .cef.name == "Tải tệp bằng certutil -urlcache"
          and .cef.severity == "8" and .cef.extensions.deviceCustomString1Label == "AlertID"
          and .cef.extensions.baseEventCount == 3 and .cef.extensions.destinationHostName == "KT-05"
          and .cef.extensions.deviceCustomString4 == "KT-05"
          and (.cef.extensions.externalId | test("^[0-9a-f-]{36}$")))' >/dev/null
  }
  siem_version=$((siem_version + 1)) # Lần lưu lại bộ nhận ở trên.
  check "bật gửi cảnh báo tới bộ nhận" grep -q "\"version\":$((siem_version + 1))[^0-9]" \
    <(siem_save "$siem_version" '+ {enabled: true}')
  siem_connected() {
    console_curl -b "$jar" "$console_base/api/v1/integrations" | grep -q '"siem":{"state":"connected"'
  }
  check "tình trạng SIEM thành Đang gửi" eventually 60 siem_connected
  certutil_siem="$(certutil_agent siem)"
  check "KT-05 gửi ba sự kiện certutil sau khi bật SIEM" certutil_sent siem "$certutil_siem"
  check "SIEM nhận đúng một dòng của cảnh báo đó, đọc đúng các trường" eventually 90 siem_certutil "$certutil_siem"
  siem_alert_id="$(certutil_alert_id "$certutil_siem")"
  check "AlertID trên SIEM mở đúng cảnh báo qua API của Console" grep -qF "\"alert_id\":\"$siem_alert_id\"" \
    <(console_curl -b "$jar" "$console_base/api/v1/alerts/${siem_alert_id:-khong-co}")
  # Cảnh báo của ca 1 đã lên topic trước khi bật, và dòng phát sau đã tới: nên nó không được gửi nữa.
  old_alert_id="$(certutil_alert_id "$certutil_first")"
  check "SIEM không nhận cảnh báo phát trước khi bật" \
    test -n "$old_alert_id" -a -z "$(siem_events "${old_alert_id:-khong-co}")"
  # siem_overview in thân GET /api/v1/integrations.
  siem_overview() { console_curl -b "$jar" "$console_base/api/v1/integrations"; }
  # SIEM ngừng: cảnh báo vẫn vào Alert Management và Console; dòng của nó chờ trên topic rồi tới khi SIEM chạy lại.
  "${compose[@]}" stop siem-receiver
  certutil_down="$(certutil_agent siem-down)"
  check "SIEM ngừng: Agent vẫn gửi được ba sự kiện certutil" certutil_sent siem-down "$certutil_down"
  check "SIEM ngừng: Alert Management vẫn ghi cảnh báo" eventually 60 certutil_once "$certutil_down"
  down_alert_id="$(certutil_alert_id "$certutil_down")"
  check "SIEM ngừng: Console vẫn mở được cảnh báo đó" grep -qF "\"alert_id\":\"$down_alert_id\"" \
    <(console_curl -b "$jar" "$console_base/api/v1/alerts/${down_alert_id:-khong-co}")
  # Trang Tích hợp không được báo đang gửi trong lúc đó (LLD 06.22 mục 8 và 11, phiếu 09 Phase 5): giờ bắt đầu
  # hỏng, số bản chờ và tuổi bản chờ đi từ vòng theo dõi của Integration Service qua gRPC và API Gateway tới
  # đúng API mà trang đọc. Hai mốc 15 phút và 5 ngày của cảnh báo hệ thống do test tích hợp thử bằng đồng hồ
  # tiêm vào; lab không chờ thật.
  siem_broken() {
    siem_overview | jq -e '.siem | .state == "reconnecting" and .down_since != null and .pending_messages > 0
      and .oldest_pending_at != null and (.stale | not)' >/dev/null
  }
  check "SIEM ngừng: trang Tích hợp nói hỏng từ lúc nào và còn bản chờ" eventually 90 siem_broken
  # Cảnh báo hệ thống chỉ phát sau 15 phút hỏng. Lab không chờ mà đẩy giờ bắt đầu hỏng lùi lại, rồi kiểm đoạn
  # đường test tích hợp không có: quyền ghi topic alert của tài khoản integration-service trên Redpanda thật,
  # Alert Management nhận nó, và API cảnh báo trả nó.
  psql_as integration_service_migration "$EDR_INTEGRATION_SERVICE_DB_MIGRATION_PASSWORD" edr_integration_service \
    "UPDATE siem_status SET down_since = clock_timestamp() - interval '16 minutes'" >/dev/null
  # siem_system_alert đạt khi danh sách cảnh báo chưa đóng có cảnh báo của luật "không gửi được" (06.19 mục 3.2).
  siem_system_alert() {
    console_curl -b "$jar" \
      "$console_base/api/v1/alerts?status=new,in_progress&rule_id=7ecaae7f-df4a-43cb-a468-6777ddcd695b" |
      grep -qF '"title":"Không gửi được cảnh báo tới SIEM"'
  }
  check "SIEM hỏng quá 15 phút: cảnh báo hệ thống tới được API cảnh báo" eventually 90 siem_system_alert
  "${compose[@]}" start siem-receiver
  check "SIEM chạy lại thì nhận dòng của cảnh báo phát lúc nó ngừng" eventually 90 siem_certutil "$certutil_down"
  siem_drained() { siem_overview | jq -e '.siem.pending_messages == 0 and .siem.oldest_pending_at == null' >/dev/null; }
  check "SIEM chạy lại thì trang hết bản chờ" eventually 90 siem_drained

  # Tắt, bật lại và gửi lại đúng khoảng chưa gửi (LLD 06.22 mục 6.3 và 6.4, phiếu 08 Phase 5). Cảnh báo phát
  # lúc tắt không tự gửi; trang nêu khoảng đó, và nút "Gửi lại" (API mà Console gọi) đưa nó tới SIEM.
  siem_version=$((siem_version + 1)) # Lần bật ở trên.
  check "tắt gửi cảnh báo" grep -q "\"version\":$((siem_version + 1))[^0-9]" \
    <(siem_save "$siem_version" '+ {enabled: false}')
  siem_version=$((siem_version + 1))
  # siem_gap_open đạt khi luồng gửi đã áp lần tắt: khoảng mới nhất chưa có điểm cuối.
  siem_gap_open() { siem_overview | jq -e '.siem.gaps[0] | . != null and .to == null' >/dev/null; }
  check "tắt rồi thì trang thấy một khoảng chưa gửi đang mở" eventually 60 siem_gap_open
  certutil_off="$(certutil_agent siem-off)"
  check "SIEM tắt: Agent vẫn gửi được ba sự kiện certutil" certutil_sent siem-off "$certutil_off"
  check "SIEM tắt: Alert Management vẫn ghi cảnh báo" eventually 60 certutil_once "$certutil_off"
  check "bật lại gửi cảnh báo" grep -q "\"version\":$((siem_version + 1))[^0-9]" \
    <(siem_save "$siem_version" '+ {enabled: true}')
  siem_version=$((siem_version + 1))
  # siem_gap_id in ID của khoảng mới nhất khi nó đã đóng, rỗng khi chưa.
  siem_gap_id() { siem_overview | jq -r '.siem.gaps[0] | select(.to != null) | .id'; }
  siem_gap_closed() { test -n "$(siem_gap_id)"; }
  check "bật lại thì khoảng chưa gửi có điểm cuối" eventually 60 siem_gap_closed
  gap_id="$(siem_gap_id || true)"
  check "gửi lại đúng khoảng chưa gửi được nhận" grep -qE '"id":"[0-9a-f-]{36}"' \
    <(console_curl -b "$jar" -X POST -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
      -d "{\"gap_id\":\"$gap_id\"}" "$console_base/api/v1/integrations/siem/resends")
  # siem_resent đạt khi lần gửi lại đã xong và khoảng được đánh dấu đã gửi lại.
  siem_resent() {
    siem_overview | jq -e --arg gap "$gap_id" \
      '.siem.resend.state == "done" and any(.siem.gaps[]; .id == $gap and .resent)' >/dev/null
  }
  check "lần gửi lại xong và khoảng được đánh dấu đã gửi lại" eventually 90 siem_resent
  # siem_certutil đòi đúng một dòng mang AlertID của cảnh báo, nên cũng bắt được lần gửi hai lần.
  check "SIEM nhận dòng của cảnh báo phát lúc tắt, cùng AlertID" eventually 60 siem_certutil "$certutil_off"

  # Khôi phục database của Integration Service về bản cũ (LLD 06.22 mục 6.6, phiếu 10 Phase 5), bằng đúng script
  # người vận hành dùng: cấu hình và vị trí đọc topic cùng lùi về bản sao, nên SIEM nhận lại từ lúc sao lưu với
  # cùng ID bản tin.
  # siem_restore chạy lab-restore.sh cho Integration Service. $1 = backup hoặc restore, $2 = tệp bản sao.
  siem_restore() { EDR_RESTORE_SERVICE=integration-service "$root/scripts/lab-restore.sh" "$@" "${compose[@]}"; }
  siem_dump="$(mktemp)"
  check "sao lưu database của Integration Service" siem_restore backup "$siem_dump"
  certutil_restore="$(certutil_agent siem-restore)"
  check "sau bản sao: Agent gửi được ba sự kiện certutil" certutil_sent siem-restore "$certutil_restore"
  check "sau bản sao: SIEM nhận dòng của cảnh báo đó" eventually 90 siem_certutil "$certutil_restore"
  # Một lần đổi cấu hình sau bản sao, để thấy nó mất khi khôi phục.
  check "sau bản sao: tắt gửi cảnh báo" grep -q "\"version\":$((siem_version + 1))[^0-9]" \
    <(siem_save "$siem_version" '+ {enabled: false}')
  check "khôi phục database của Integration Service" siem_restore restore "$siem_dump"
  rm -f "$siem_dump"
  # siem_config_is đạt khi cấu hình đang lưu đúng version $1 và đang bật.
  siem_config_is() {
    console_curl -b "$jar" "$console_base/api/v1/integrations/siem" |
      jq -e --argjson version "$1" '.version == $version and .enabled' >/dev/null
  }
  check "cấu hình quay về bản sao: version lúc sao lưu, đang bật" eventually 60 siem_config_is "$siem_version"
  check "khôi phục xong thì việc gửi chạy lại" eventually 90 siem_connected
  # siem_again đạt khi SIEM có từ hai dòng của cảnh báo certutil thuộc bản cài $1, tất cả cùng một ID bản tin.
  siem_again() {
    local id
    id="$(certutil_alert_id "$1")"
    test -n "$id" && siem_events "$id" |
      jq -es 'length >= 2 and ([.[].cef.extensions.externalId] | unique | length) == 1' >/dev/null
  }
  check "SIEM nhận lại dòng phát sau bản sao, cùng ID bản tin" eventually 90 siem_again "$certutil_restore"

  # Cảnh báo qua email (LLD 06.22 mục 22, 23 và 28; phiếu 18 Phase 5): khai máy chủ thư giả qua đúng API mà trang
  # Tích hợp dùng, tạo quy tắc, gây một cảnh báo Nghiêm trọng bằng KT-05, đọc thư trong hộp thư giả và đo độ trễ.
  mail_tls="${EDR_STORE_TLS_DIR:-$root/deploy/compose/store-tls}/../mail-tls"
  # smtp_save lưu cấu hình máy chủ thư với tài khoản trong mail-tls/auth. $1 = version đang có (0 khi khai lần đầu);
  # $2 = máy chủ; $3 = cổng; $4 = starttls hay implicit; $5 = tệp CA. Mật khẩu đi qua tệp và stdin nên không nằm
  # trên dòng lệnh. Phải gửi mật khẩu mỗi lần: đổi máy chủ mà giữ mật khẩu cũ thì bị từ chối.
  smtp_save() {
    jq -n --argjson version "$1" --arg host "$2" --argjson port "$3" --arg mode "$4" --rawfile ca "$5" \
      --rawfile auth "$mail_tls/auth" '($auth | rtrimstr("\n") | split(":")) as $account
        | {version: $version, host: $host, port: $port, tls_mode: $mode, ca_pem: $ca, username: $account[0],
           password: ($account[1:] | join(":")), from_address: "edr-server@example.test", enabled: true}' |
      console_curl -b "$jar" -X PUT -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
        --data-binary @- "$console_base/api/v1/integrations/smtp"
  }
  # smtp_saved lưu cấu hình và đạt khi version tăng đúng một. Tham số như smtp_save, trừ version lấy ở smtp_version.
  smtp_saved() {
    smtp_save "$smtp_version" "$@" | grep -q "\"version\":$((smtp_version + 1))[^0-9]" || return 1
    smtp_version=$((smtp_version + 1))
  }
  # smtp_test gửi một thư thử bằng cấu hình đã lưu và in thân trả về.
  smtp_test() {
    console_curl --max-time 60 -b "$jar" -X POST -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
      -d '{"recipient":"thu@example.test"}' "$console_base/api/v1/integrations/smtp/test"
  }
  # smtp_refused đạt khi thư thử không được nhận và lỗi đúng mã $1.
  smtp_refused() { smtp_test | jq -e --arg code "$1" '.accepted == false and .error_code == $code' >/dev/null; }
  # mail_api in trả lời của API Mailpit tại đường dẫn $2 của máy chủ thư giả $1, đọc ngay trong container của nó.
  mail_api() { "${compose[@]}" exec -T "$1" wget -qO- "http://127.0.0.1:8025/api/v1/$2"; }
  # smtp_delivered gửi một thư thử và đạt khi máy chủ thư giả $1 giữ đúng thư mang mã của lần thử đó.
  smtp_delivered() {
    local code
    code="$(smtp_test | jq -r 'select(.accepted) | .code')"
    test -n "$code" && mail_api "$1" 'messages?limit=1000' |
      jq -e --arg subject "[EDR] Thư thử $code" 'any(.messages[]; .Subject == $subject)' >/dev/null
  }
  smtp_version=0
  check "lưu máy chủ thư của lab (STARTTLS), tin CA của nó" smtp_saved mail.lab 587 starttls "$mail_tls/ca.crt"
  check "thư thử qua STARTTLS tới hộp thư giả" smtp_delivered mail-receiver
  check "lưu máy chủ thư TLS ngay" smtp_saved smtps.lab 465 implicit "$mail_tls/ca.crt"
  check "thư thử qua TLS ngay tới hộp thư giả" smtp_delivered mail-receiver-tls
  # Cùng máy chủ, ba cách sai. Chứng chỉ hết hạn do test của gói gửi thư thử: lab không cấp chứng chỉ quá hạn.
  check "lưu CA sai" smtp_saved mail.lab 587 starttls "$receiver_tls/ca.crt"
  check "CA sai: thư thử bị từ chối đúng lý do" smtp_refused TLS_UNKNOWN_CA
  check "lưu tên máy không có trong chứng chỉ" smtp_saved mail-receiver 587 starttls "$mail_tls/ca.crt"
  check "sai tên máy: thư thử bị từ chối đúng lý do" smtp_refused TLS_HOSTNAME_MISMATCH
  # Máy chủ thư cũng là kết nối ra ngoài: không nối được vào EDR (LLD 06.22 mục 4.2).
  for target in postgres redpanda api-gateway 127.0.0.1 169.254.169.254; do
    check "lưu máy chủ thư $target" smtp_saved "$target" 587 starttls "$mail_tls/ca.crt"
    check "thư thử tới $target bị từ chối vì địa chỉ bị chặn" smtp_refused ADDRESS_BLOCKED
  done
  check "lưu lại máy chủ thư của lab" smtp_saved mail.lab 587 starttls "$mail_tls/ca.crt"

  # email_rule_create tạo quy tắc email tên $1, nguồn $2 (mảng JSON), người nhận $3 (mảng JSON), từ mức Nghiêm trọng,
  # mọi nhóm. Đạt khi API trả quy tắc đã tạo.
  email_rule_create() {
    console_curl -b "$jar" -X POST -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
      -d "{\"name\":\"$1\",\"min_severity\":5,\"group_id\":\"\",\"sources\":$2,\"recipients\":$3,\"digest_minutes\":1,\"enabled\":true}" \
      "$console_base/api/v1/email-rules" | jq -e '.rule_id != null' >/dev/null
  }
  check "tạo quy tắc email cho cảnh báo Nghiêm trọng từ luật" \
    email_rule_create "Smoke: Nghiêm trọng" '["rule"]' '["soc@example.test"]'
  # Luật phát hiện mức Nghiêm trọng cho ba lần đăng nhập sai của KT-05.
  critical_rule="$(console_curl -b "$jar" -X POST -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
    -d '{"name":"Smoke: đăng nhập sai","description":"","query":"class_uid=3002 status_id=2","every_seconds":60,"window_seconds":0,"alert_per_event":false,"entity_fields":[],"group_seconds":86400,"cooldown_seconds":300,"severity_id":5,"risk_score":90,"attack":[]}' \
    "$console_base/api/v1/rules")"
  critical_rule_id="$(jq -r '.rule_id // empty' <<<"$critical_rule")"
  # critical_mode đổi chế độ luật đó sang $1, theo change_seq đang có. Đạt khi API nhận.
  critical_mode() {
    local seq
    seq="$(console_curl -b "$jar" "$console_base/api/v1/rules/$critical_rule_id" | jq -r '.change_seq')"
    console_curl -b "$jar" -X POST -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
      -d "{\"change_seq\":$seq,\"mode\":\"$1\",\"confirm_untrialled\":true}" \
      "$console_base/api/v1/rules/$critical_rule_id/mode" | jq -e --arg mode "$1" '.mode == $mode' >/dev/null
  }
  check "bật luật phát hiện mức Nghiêm trọng" critical_mode alert
  mail_token="$("${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group smoke --max-uses 1 --ttl 10m)"
  mail_agent="$(sim_state="${sim_state%.db}-mail.db" sim enroll -e EDR_AGENT_SIM_ENROLL_TOKEN="$mail_token")"
  mail_agent="${mail_agent#enrolled agent_id=}"
  check "KT-05 của bản cài thử email gửi ba lần đăng nhập sai" \
    test "$(sim_state="${sim_state%.db}-mail.db" sim kt05 || true)" = "kt05 agent_id=$mail_agent batches=1 acked=3 acked_seq=3"
  # critical_alert_id in AlertID (hex) của cảnh báo do luật trên tạo cho bản cài này, rỗng khi chưa có.
  critical_alert_id() {
    psql_as alert_management_migration "$EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_alert_management \
      "SELECT encode(a.alert_id, 'hex') FROM alert a JOIN alert_agent g USING (alert_id)
       WHERE a.rule_id = '$critical_rule_id' AND g.agent_id = '$mail_agent' AND a.severity_id = 5"
  }
  critical_raised() { test -n "$(critical_alert_id)"; }
  check "KT-05 gây cảnh báo Nghiêm trọng" eventually 180 critical_raised
  critical_alert="$(critical_alert_id || true)"
  # mail_texts in "<giờ nhận><TAB><người nhận><TAB><thân thư dạng JSON>" cho mỗi thư cảnh báo mà máy chủ thư giả
  # STARTTLS giữ, gửi tới địa chỉ khớp biểu thức $1.
  mail_texts() {
    local id created to
    mail_api mail-receiver 'messages?limit=1000' |
      jq -r --arg to "$1" '.messages[] | select(.To[0].Address | test($to)) | [.ID, .Created, .To[0].Address] | @tsv' |
      while IFS=$'\t' read -r id created to; do
        # </dev/null: "compose exec" trong mail_api đọc stdin và sẽ nuốt các dòng còn lại của vòng.
        printf '%s\t%s\t%s\n' "$created" "$to" "$(mail_api mail-receiver "message/$id" </dev/null | jq -c .Text)"
      done
  }
  critical_mailed() { [[ -n "$critical_alert" ]] && grep -qF "/alerts/$critical_alert" <(mail_texts '^soc@'); }
  check "thư của cảnh báo đó tới hộp thư giả, mang liên kết mở đúng nó" eventually 90 critical_mailed
  check "liên kết trong thư mở đúng cảnh báo qua API của Console" grep -qF "\"alert_id\":\"$critical_alert\"" \
    <(console_curl -b "$jar" "$console_base/api/v1/alerts/${critical_alert:-khong-co}")
  # Ba sự kiện mang tài khoản KT05\… và địa chỉ nguồn trong dải tài liệu (agentsim/kt05.go); không thứ nào được vào thư.
  critical_mail="$(mail_texts '^soc@' || true)"
  check "thư không có IP, tài khoản hay SID của sự kiện" test -n "$critical_mail" -a \
    -z "$(grep -E '192\.0\.2\.|198\.51\.100\.|KT05\\|administrator|ketoan01|guest|S-1-0-0' <<<"$critical_mail" || true)"
  check "tạm dừng luật phát hiện mức Nghiêm trọng" critical_mode paused

  # Ngưỡng Q40: cảnh báo Nghiêm trọng tới máy chủ thư giả p95 ≤ 60 giây, đo từ giờ bản tin lên topic alert
  # (LogAppendTime) tới giờ máy chủ thư nhận thư. 10 bản tin cách nhau 2 giây, 5 người nhận: 50 thư. Không quá 10
  # cảnh báo, vì quá trần gửi ngay thì phần sau đi theo cửa sổ gom (Q7).
  check "tạo quy tắc email để đo độ trễ" email_rule_create "Smoke: đo độ trễ" '["endpoint"]' \
    '["lat1@example.test","lat2@example.test","lat3@example.test","lat4@example.test","lat5@example.test"]'
  # publish_critical ghi một bản tin Nghiêm trọng mới lên topic alert bằng danh tính Detection engine, theo khuôn của
  # hợp đồng. Bản mẫu có đường dẫn, tên tệp và mã băm để kiểm thư không mang chúng.
  publish_critical() {
    jq -r --arg alert "$(openssl rand -hex 32)" --arg uid "$(cat /proc/sys/kernel/random/uuid)" \
      --argjson now "$(date +%s%3N)" '.finding_info.uid = $alert | .metadata.uid = $uid | .severity_id = 5
        | .time = $now | "\($alert) \(tojson)"' "$root/internal/contract/alertcontract/testdata/message-v1.json" |
      redpanda_as detection-engine "$EDR_KAFKA_DETECTION_ENGINE_PASSWORD" topic produce alert \
        -f '%k %v\n' -H edr-type:ocsf-2004 -H edr-version:1 >/dev/null
  }
  for _ in $(seq 1 10); do
    publish_critical || true # Ghi hỏng thì số thư thiếu và ca dưới báo ✘.
    sleep 2
  done
  latency_mailed() {
    mail_api mail-receiver 'messages?limit=1000' |
      jq -e '[.messages[] | select(.To[0].Address | test("^lat"))] | length == 50' >/dev/null
  }
  check "50 thư của 10 cảnh báo tới hộp thư giả" eventually 120 latency_mailed
  latency_mails="$(mktemp)" latency_ms="$(mktemp)" topic_ms="$(mktemp)"
  mail_texts '^lat' >"$latency_mails" || true
  redpanda_rpk topic consume alert --offset :end -f '%d %k\n' >"$topic_ms" || true
  while IFS=$'\t' read -r created _ text; do
    alert="$(grep -oE '/alerts/[0-9a-f]{64}' <<<"$text" | head -1 | cut -d/ -f3)"
    at="$(awk -v key="${alert:-khong-co}" '$2 == key { print $1; exit }' "$topic_ms")"
    [[ -z "$at" ]] || echo "$(($(date -d "$created" +%s%3N) - at))" >>"$latency_ms"
  done <"$latency_mails"
  sort -n -o "$latency_ms" "$latency_ms"
  latency_count="$(wc -l <"$latency_ms")"
  # Phân vị: số đứng ở vị trí làm tròn lên của phần trăm số dòng.
  latency_at() { sed -n "$((($1 * latency_count + 99) / 100))p" "$latency_ms"; }
  latency_p95="$(latency_at 95)"
  echo "  – email Nghiêm trọng, từ topic alert tới hộp thư giả: $latency_count thư, p50 $(latency_at 50) ms," \
    "p95 ${latency_p95:-?} ms, lớn nhất $(tail -1 "$latency_ms") ms (ngưỡng Q40: p95 ≤ 60000 ms)"
  check "email Nghiêm trọng tới hộp thư giả p95 ≤ 60 giây, đo trên đủ 50 thư" \
    test "$latency_count" = 50 -a "${latency_p95:-999999}" -le 60000
  check "thư của bản tin mẫu không có đường dẫn, tên tệp hay mã băm" test -s "$latency_mails" -a \
    -z "$(grep -E 'Users|a\.exe|b\.exe|275a021bbfb6489e' "$latency_mails" || true)"
  rm -f "$latency_mails" "$latency_ms" "$topic_ms"

  # Trang Lịch sử gửi đọc đúng thứ vừa gửi.
  check "lịch sử gửi ghi thư của KT-05 là đã gửi" jq -e --arg to soc@example.test \
    'any(.entries[]; .recipient == $to and .result == "sent" and .rule_name == "Smoke: Nghiêm trọng")' \
    <(console_curl -b "$jar" -X POST -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
      -d '{"recipient":"soc@example.test"}' "$console_base/api/v1/email-history/search")
  # Mật khẩu kết nối không ra khỏi Integration Service: không ở log, topic, bản gom kiểm toán hay phản hồi API.
  # audited đạt khi kho gom kiểm toán của Identity & Access đã nhận bản ghi của hành động $1: bản ghi đã đi qua topic
  # audit, nên phần quét dưới đây có dữ liệu thật của Integration Service.
  audited() {
    test "$(psql_as identity_access_migration "$EDR_IDENTITY_ACCESS_DB_MIGRATION_PASSWORD" edr_identity_access \
      "SELECT count(*) > 0 FROM audit_archive WHERE action = '$1'")" = t
  }
  # secret_absent tìm một bí mật ở bốn nơi, mỗi nơi một kiểm. $1 = tên gọi; $2 = tệp chứa đúng bí mật, một dòng, để nó
  # không nằm trên dòng lệnh; phần còn lại = các đường dẫn API trả cấu hình hay tình trạng của kết nối đó.
  secret_absent() {
    local name="$1" pattern="$2" dir path place
    shift 2
    dir="$(mktemp -d)"
    # Chỉ log của dịch vụ EDR: máy chủ thư giả và server TAXII giả là phần mềm ngoài.
    "${compose[@]}" logs --no-color agent-management agent-gateway identity-access api-gateway event-search \
      alert-management detection-engine integration-service update-service event-normalize event-sink >"$dir/log" 2>&1
    redpanda_rpk topic consume audit --offset :end --format '%v\n' >"$dir/bus" || true
    redpanda_rpk topic consume alert --offset :end --format '%v\n' >>"$dir/bus" || true
    "${compose[@]}" exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" pg_dump -h 127.0.0.1 -U postgres edr_identity_access' \
      >"$dir/audit" || true
    for path in "$@"; do console_curl -b "$jar" "$console_base$path"; done >"$dir/api"
    for place in log bus audit api; do
      check "$name không có trong $place" test -s "$pattern" -a -s "$dir/$place" -a \
        "$(grep -cFf "$pattern" "$dir/$place")" = 0
    done
    rm -rf "$dir"
  }
  check "kiểm toán lưu máy chủ thư tới kho gom" eventually 60 audited integration.smtp.save
  mail_secret="$(mktemp)"
  cut -d: -f2- "$mail_tls/auth" >"$mail_secret"
  secret_absent "mật khẩu máy chủ thư" "$mail_secret" /api/v1/integrations/smtp /api/v1/integrations
  rm -f "$mail_secret"

  # Dùng phiên thật và ba sự kiện KT-05 vừa gửi qua lab. Dùng giờ nhận
  # để chọn dữ liệu thử kể cả khi fixture có giờ phát sinh cố định.
  event_url="$console_base/api/v1/events?agent_id=$agent_id&time_basis=received"
  page="$(console_curl -b "$jar" "$event_url&limit=2")"
  event_id="$(grep -oE '"event_id":"[a-f0-9]{64}"' <<<"$page" | head -1 | cut -d'"' -f4 || true)"
  cursor="$(sed -nE 's/.*"next_cursor":"([A-Za-z0-9_-]+)".*/\1/p' <<<"$page")"
  check "tra cứu KT-05 qua HTTPS trả trang đầu hai sự kiện và cursor" \
    test "$(grep -oc '"items":' <<<"$page")" = 1 -a "$(grep -o '"event_id":' <<<"$page" | wc -l)" = 2 -a -n "$cursor"
  page2="$(console_curl -b "$jar" "$event_url&limit=2&cursor=$cursor")"
  check "trang kế tiếp của KT-05 trả sự kiện còn lại" \
    test "$(grep -o '"event_id":' <<<"$page2" | wc -l)" = 1 -a "$(grep -c '"next_cursor":null' <<<"$page2")" = 1
  detail="$(console_curl -b "$jar" "$console_base/api/v1/events/$event_id")"
  check "mở chi tiết KT-05 trả JSON OCSF" grep -q '"ocsf":{' <<<"$detail"
  # Lấy đúng Máy của bản cài KT-05. Không lấy dòng đầu danh sách Máy: phần luật
  # certutil đăng ký thêm hai bản cài cùng tên KT-05, và các Máy trùng tên được xếp
  # theo machine_id ngẫu nhiên nên dòng đầu có thể là Máy khác.
  machine_id="$(psql_as agent_management_migration "$EDR_AGENT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_agent_management \
    "SELECT machine_id FROM agent WHERE agent_id = '$agent_id'")"
  check "chi tiết bản cài có lần ghi kho cuối qua HTTPS" \
    grep -q '"last_ingest_at":"[0-9]' <(console_curl -b "$jar" "$console_base/api/v1/machines/$machine_id/installations/$agent_id/last-ingest")
  # Chờ Prometheus thu đúng offset và bộ đếm Vector trước khi thử mất nguồn.
  collection_url="$console_base/api/v1/collection/status"
  # Kiểm theo tên chặng: chặng Agent bình thường hay thiếu số liệu tuỳ
  # Status gần nhất còn trong 90 giây hay không.
  collection_ready() {
    local body
    body="$(console_curl -b "$jar" "$collection_url")"
    grep -q '"normalize":{"status":"normal"' <<<"$body" &&
      grep -q '"storage":{"status":"normal"' <<<"$body" &&
      grep -q '"dlq":{"status":"normal"' <<<"$body" &&
      grep -q '"error_code":"INVALID_RAW_ENVELOPE","count":"1"' <<<"$body" &&
      grep -q '"error_code":"DELIVERY_REJECTED","count":"0"' <<<"$body"
  }
  check "Tình trạng thu thập đọc được offset và DLQ qua HTTPS" eventually 45 collection_ready
  check "Tình trạng thu thập từ chối PromQL" \
    test "$(console_curl -o /dev/null -w '%{http_code}' -b "$jar" "$collection_url?query=up")" = 400
  # Chặng Agent (ticket 16): KT-05 của một bản cài riêng gửi Status sau khi
  # gửi hết sự kiện; Agent Management xuất gauge, Prometheus scrape, chặng
  # Agent có số đo trong vòng 90 giây. Bản cài riêng để số lô của các bản
  # cài khác giữ nguyên.
  stage_token="$("${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group smoke --max-uses 1 --ttl 10m)"
  stage_agent="$(sim_state="${sim_state%.db}-agent-stage.db" sim enroll -e EDR_AGENT_SIM_ENROLL_TOKEN="$stage_token")"
  stage_agent="${stage_agent#enrolled agent_id=}"
  check "KT-05 của bản cài đo chặng Agent được Ack" \
    test "$(sim_state="${sim_state%.db}-agent-stage.db" sim kt05 || true)" = "kt05 agent_id=$stage_agent batches=1 acked=3 acked_seq=3"
  # agent_stage_measured đúng khi chặng Agent của trang Tình trạng thu thập
  # đã Bình thường, không còn bản ghi hay byte chờ và có mốc lấy mẫu: Agent
  # Management đã nhận Status của bản cài và Prometheus đã scrape.
  agent_stage_measured() {
    local agent
    agent="$(console_curl -b "$jar" "$collection_url" | sed -nE 's/.*"agent":\{([^}]*)\}.*/\1/p')"
    grep -q '"status":"normal"' <<<"$agent" &&
      grep -q '"pending":"0"' <<<"$agent" &&
      grep -q '"pending_payload_bytes":"0"' <<<"$agent" &&
      grep -q '"sampled_at":"' <<<"$agent"
  }
  check "Chặng Agent có số đo từ Status: không còn bản ghi chờ gửi" eventually 45 agent_stage_measured

  "${compose[@]}" stop prometheus
  metrics_off="$(console_curl -b "$jar" "$collection_url")"
  check "Prometheus dừng: các chặng báo Chưa có số liệu" \
    test "$(grep -o '"status":"no_data"' <<<"$metrics_off" | wc -l)" = 4
  # Dùng bản cài riêng để các ca đếm lô của bản cài chính sau restart giữ nguyên.
  outage_token="$("${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group smoke --max-uses 1 --ttl 10m)"
  outage_agent="$(sim_state="${sim_state%.db}-prometheus.db" sim enroll -e EDR_AGENT_SIM_ENROLL_TOKEN="$outage_token")"
  outage_agent="${outage_agent#enrolled agent_id=}"
  check "Prometheus dừng: KT-05 mới vẫn được Ack" \
    test "$(sim_state="${sim_state%.db}-prometheus.db" sim kt05 || true)" = "kt05 agent_id=$outage_agent batches=1 acked=3 acked_seq=3"
  # outage_events đúng khi Event Search trả đúng $1 sự kiện của bản cài
  # gửi lúc Prometheus dừng (lọc theo giờ nhận).
  outage_events() {
    local body
    body="$(console_curl -b "$jar" "$console_base/api/v1/events?agent_id=$outage_agent&time_basis=received")"
    [[ "$(grep -o '"event_id":' <<<"$body" | wc -l)" = "$1" ]]
  }
  check "Prometheus dừng: ghi kho và tra cứu đủ ba sự kiện mới" eventually 60 outage_events 3
  # collection_fresh_since đạt khi chặng Ghi kho bình thường và mẫu nó dùng
  # (lượt scrape Redpanda và Event sink cũ hơn) có sau mốc $1, giây Unix.
  # collection_ready còn nhận mẫu tới 90 giây tuổi từ trước khi Prometheus
  # dừng; dừng ClickHouse lúc ấy làm mốc commit rơi vào khoảng trống scrape,
  # và API báo Chưa có số liệu thay vì Suy giảm.
  collection_fresh_since() {
    local sampled
    sampled="$(console_curl -b "$jar" "$collection_url" |
      sed -nE 's/.*"storage":\{[^}]*"sampled_at":"([^"]+)".*/\1/p')"
    [[ -n "$sampled" ]] && (( $(date -u -d "$sampled" +%s) >= $1 )) && collection_ready
  }
  # Khởi động lại cũng chạy lại redpanda-config (Prometheus phụ thuộc nó), nên
  # tính mốc trước lệnh start.
  prometheus_started="$(date -u +%s)"
  "${compose[@]}" start prometheus
  check "Prometheus thu lại được số đo sau khi khởi động" eventually 75 collection_fresh_since "$prometheus_started"

  # Dừng riêng kho sau khi đã có offset làm mốc. Chờ chuỗi thử lại dài đủ
  # 60 giây theo số đo, rồi cho sink tiếp tục mà không khởi động lại.
  "${compose[@]}" stop clickhouse
  check "ClickHouse dừng: Agent vẫn nhận Ack tới số 6" \
    test "$(sim_state="${sim_state%.db}-prometheus.db" sim kt05 || true)" = "kt05 agent_id=$outage_agent batches=1 acked=3 acked_seq=6"
  # collection_degraded giữ phản hồi cuối trong collection_last để in khi trượt.
  collection_degraded() {
    collection_last="$(console_curl -b "$jar" "$collection_url")"
    grep -Eq '"storage":\{"status":"degraded","pending":"3","oldest_age_ms":"[0-9]+","destination_error_ms":"[0-9]+"' \
      <<<"$collection_last"
  }
  failed_before=$failed
  check "ClickHouse dừng: Ghi kho báo Suy giảm, còn ba sự kiện chờ" eventually 105 collection_degraded
  # Trượt thì in phản hồi cuối (chỉ số đo tổng hợp, không có bí mật): phân biệt
  # chặng Ghi kho thiếu hẳn, còn Chậm hay đích chưa lỗi đủ 60 giây.
  ((failed == failed_before)) || echo "    Tình trạng thu thập cuối: ${collection_last:-}" >&2
  "${compose[@]}" start clickhouse
  check "ClickHouse trở lại: đủ sáu sự kiện tra cứu được" eventually 90 outage_events 6
  check "ClickHouse trở lại: Ghi kho về Bình thường" eventually 45 collection_ready
  # Tạo tài khoản thử rồi đăng nhập sai 5 lần: lần thứ 5 khoá tạm và ghi một
  # dòng outbox; worker phát lên topic alert của Redpanda.
  smoke_user="$(console_curl -b "$jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' \
    -d '{"username":"edr-smoke-user","role":"read_only","temporary_password":"smoke-temporary-password"}' \
    "$console_base/api/v1/users" | sed -nE 's/.*"user_id":"([0-9a-f-]{36})".*/\1/p')"
  check "Administrator tạo được tài khoản qua API (${smoke_user:-không có ID})" test -n "$smoke_user"
  for _ in 1 2 3 4 5; do
    console_curl -o /dev/null -H 'Content-Type: application/json' \
      -d '{"username":"edr-smoke-user","password":"sai-mat-khau"}' "$console_base/api/v1/auth/login"
  done
  # Topic alert còn nhận cảnh báo của Agent Management (agent.enrolled khi
  # agent giả lập đăng ký ở trên), nên đọc từ đầu topic và tìm đúng bản ghi của
  # tài khoản thử thay vì chỉ lấy bản ghi đầu. grep -q dừng ở dòng khớp đầu
  # tiên; timeout giới hạn thời gian chờ khi worker chưa gửi.
  check "khoá tạm sau lần sai thứ 5 phát cảnh báo lên topic alert" \
    grep -qF "\"fields\":[\"user.uid\"],\"value\":\"$smoke_user\"" <(redpanda_rpk topic consume alert --offset start --format '%v\n')
  check "Alert Management ghi thành một cảnh báo khoá tạm, số lần 1" eventually 30 locked_alert_counts "$smoke_user" 1
  # Cùng cảnh báo đó phải ra tới trình duyệt: API Gateway → IAM → Alert Management
  # qua mTLS, với đúng bộ lọc "chưa đóng" mà trang Cảnh báo gửi. Mỗi cảnh báo trong
  # JSON không chứa object con, nên tách theo dấu { là được một dòng mỗi cảnh báo.
  locked_alert="$(console_curl -b "$jar" "$console_base/api/v1/alerts?status=new,in_progress" | tr '{' '\n' |
    grep -F "\"entity_value\":\"$smoke_user\"" || true)"
  check "API cảnh báo trả cảnh báo khoá tạm trong danh sách chưa đóng" \
    grep -qF '"title":"Tài khoản quản trị bị khoá tạm"' <<<"$locked_alert"
  locked_alert_id="$(grep -oE '"alert_id":"[a-f0-9]{64}"' <<<"$locked_alert" | cut -d'"' -f4 || true)"
  check "mở chi tiết cảnh báo khoá tạm theo ID" \
    grep -qF "\"alert_id\":\"$locked_alert_id\"" <(console_curl -b "$jar" "$console_base/api/v1/alerts/${locked_alert_id:-khong-co}")
  # Cảnh báo hệ thống không gắn Máy nào, phát khi SIEM đã bật: cũng phải thành một dòng Filebeat đọc được.
  siem_locked() {
    test -n "$locked_alert_id" && siem_events "$locked_alert_id" | jq -es '
      length == 1 and (.[0]
        | .cef.name == "Tài khoản quản trị bị khoá tạm" and .log.syslog.msgid == "alert"
          and (.cef.extensions | has("destinationHostName") | not))' >/dev/null
  }
  check "SIEM nhận cảnh báo hệ thống không gắn Máy thành một dòng đọc được" eventually 60 siem_locked
  # Trang Luật: API Gateway → IAM → Detection engine qua mTLS, tới cặp khoá nhận
  # lời gọi. Luật certutil là luật mẫu của lab, ID cố định.
  check "API luật trả luật mẫu certutil trong danh sách" \
    grep -qF "\"rule_id\":\"$certutil_rule\"" <(console_curl -b "$jar" "$console_base/api/v1/rules")
  # certutil_running đạt khi hồ sơ luật certutil cho biết nó đang bật, không lỗi,
  # không chậm lịch và có phiên bản do seed tạo. Mở theo ID như khi đi từ cảnh báo.
  certutil_running() {
    local detail
    detail="$(console_curl -b "$jar" "$console_base/api/v1/rules/$certutil_rule")"
    grep -qF '"mode":"alert"' <<<"$detail" && grep -qF '"failures":0' <<<"$detail" &&
      grep -qF '"behind":false' <<<"$detail" && grep -qF '"created_by":"system"' <<<"$detail"
  }
  check "mở luật certutil theo ID: đang bật, không lỗi, không chậm lịch" eventually 60 certutil_running
  # Tra cứu nâng cao (LLD 9.9 mục 13): certutil của ca 1 phải được thấy ở cả bốn chỗ. Ca 2 đã
  # ghi bản sao vật lý thứ hai của từng sự kiện, nên đây cũng là phép thử bỏ trùng.
  # certutil_post gửi JSON ($2) tới tuyến $1 bằng phiên Administrator.
  certutil_post() {
    console_curl -b "$jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' -d "$2" "$console_base/api/v1/$1"
  }
  certutil_window='"from":"2026-12-01T07:00:00Z","to":"2026-12-01T09:00:00Z"' # Giờ cố định của agent giả lập.
  certutil_filter='process.cmd_line=\"*urlcache*\" edr.agent_id='"$certutil_first"
  certutil_found="$(certutil_post events/search "{\"query\":\"$certutil_filter\",$certutil_window}")"
  check "tìm bằng câu truy vấn: đúng ba sự kiện certutil, không lặp bản sao" \
    test "$(grep -oE '"event_id":"[a-f0-9]{64}"' <<<"$certutil_found" | wc -l)" = 3 \
    -a "$(grep -oE '"event_id":"[a-f0-9]{64}"' <<<"$certutil_found" | sort -u | wc -l)" = 3
  check "đếm bằng stats count by process.name: certutil.exe là 3" \
    grep -qF '"items":[{"value":"certutil.exe","count":3}]' \
    <(certutil_post events/search "{\"query\":\"$certutil_filter | stats count by process.name\",$certutil_window}")
  certutil_event="$(grep -oE '"event_id":"[a-f0-9]{64}"' <<<"$certutil_found" | head -1 | cut -d'"' -f4 || true)"
  certutil_time="$(grep -oE '"time":"[0-9TZ:.-]+"' <<<"$certutil_found" | head -1 | cut -d'"' -f4 || true)"
  certutil_tree="$(console_curl -b "$jar" "$console_base/api/v1/events/$certutil_event/process-tree?event_time=$certutil_time")"
  # Agent giả lập gửi giờ tạo của cha (ticket 36): ba liên kết chắc chắn, không liên kết suy đoán.
  # Cha của explorer.exe không được gửi nên nút trên cùng chỉ có PID.
  check "cây tiến trình: explorer → Word → cmd → certutil, nối chắc chắn bằng giờ tạo của cha" \
    test "$(grep -o '"node_id":' <<<"$certutil_tree" | wc -l)" = 5 \
    -a "$(grep -o '"parent_link":"exact"' <<<"$certutil_tree" | wc -l)" = 3 \
    -a "$(grep -o '"parent_link":"missing"' <<<"$certutil_tree" | wc -l)" = 1 \
    -a "$(grep -oE '"name":"(explorer\.exe|WINWORD\.EXE|cmd\.exe|certutil\.exe)"' <<<"$certutil_tree" | wc -l)" = 4
  certutil_job="$(certutil_post events/exports "{\"query\":\"$certutil_filter\",$certutil_window,\"format\":\"jsonl\"}" |
    sed -nE 's/.*"job_id":"([0-9a-f-]{36})".*/\1/p')"
  # certutil_exported đạt khi tệp xuất tải được và có đúng ba dòng certutil.exe; việc chưa xong
  # thì API trả 409 nên hàm chờ được.
  certutil_exported() {
    local file
    file="$(console_curl -b "$jar" "$console_base/api/v1/events/exports/$certutil_job/file")"
    [[ "$(wc -l <<<"$file")" = 3 && "$(grep -c '"name":"certutil.exe"' <<<"$file")" = 3 ]]
  }
  check "tệp xuất JSON Lines có đúng ba sự kiện certutil (${certutil_job:-không tạo được việc})" eventually 60 certutil_exported

  # Đối chiếu IoC (LLD 06.17 mục 11): Agent giả lập chạy một tệp, sau đó mã băm của tệp được
  # nhập làm IoC. Đối chiếu lùi phải ra cảnh báo cho lần chạy cũ; một Máy khác chạy cùng tệp
  # sau đó thì đối chiếu sự kiện mới ra cảnh báo.
  ioc_rule="b3f1c8a2-6d4e-4f59-8a17-2c9e5d0b6f84" # ledger.IocRuleID: luật "Đối chiếu IoC" do seed tạo.
  ioc_seed="$(date +%s)"                            # Mỗi lần smoke một mã băm mới.
  # ioc_ran đăng ký một bản cài mới có tệp trạng thái tên $1, chạy tệp và in "agent_id mã_băm".
  # Không in gì khi Agent không nhận Ack.
  ioc_ran() {
    local agent out
    agent="$(certutil_agent "$1")" # Đăng ký bản cài như các ca certutil.
    out="$(sim_state="${sim_state%.db}-$1.db" sim run-file -e EDR_AGENT_SIM_SEED="$ioc_seed" || true)"
    if [[ "$out" =~ ^run-file\ agent_id=$agent\ sha256=([0-9a-f]{64})\ batches=1\ acked=1\ acked_seq=1$ ]]; then
      echo "$agent ${BASH_REMATCH[1]}"
    fi
  }
  # ioc_scanned_past đạt khi mốc của luật "Đối chiếu IoC" đã qua giờ ghi kho của sự kiện thuộc bản
  # cài $1. Từ lúc đó lượt đối chiếu sự kiện mới không đọc lại nó, nên cảnh báo cho nó chỉ đến
  # được từ đối chiếu lùi.
  ioc_scanned_past() {
    local stored mark
    stored="$(clickhouse_sql "SELECT toUnixTimestamp64Milli(max(ingest_time)) FROM edr.events WHERE agent_id = '$1' HAVING count() > 0")"
    mark="$(psql_as detection_engine_migration "$EDR_DETECTION_ENGINE_DB_MIGRATION_PASSWORD" edr_detection_engine \
      "SELECT floor(extract(epoch FROM scan_from) * 1000)::bigint FROM scan_task WHERE rule_id = '$ioc_rule' AND kind = 'live'")"
    [[ -n "$stored" && -n "$mark" ]] && ((mark > stored))
  }
  # ioc_alert_id in ID cảnh báo IoC của mã $ioc_hash trên bản cài $1; rỗng khi chưa có.
  ioc_alert_id() {
    psql_as alert_management_migration "$EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_alert_management \
      "SELECT encode(alert_id, 'hex') FROM alert WHERE source = 'ioc' AND ioc_value = '$ioc_hash' AND entity_value LIKE '%$1%'"
  }
  # ioc_alerted đạt khi bản cài $1 có cảnh báo IoC, và API chi tiết trả đúng loại, giá trị cùng tên
  # danh sách $ioc_list của nó.
  ioc_alerted() {
    local id
    id="$(ioc_alert_id "$1")"
    [[ "$id" =~ ^[0-9a-f]{64}$ ]] &&
      console_curl -b "$jar" "$console_base/api/v1/alerts/$id" |
      grep -qF "\"ioc\":{\"kind\":\"sha256\",\"value\":\"$ioc_hash\",\"lists\":[\"$ioc_list\"]}"
  }

  ioc_old="" ioc_hash="" ioc_list="smoke-$ioc_seed"
  read -r ioc_old ioc_hash <<<"$(ioc_ran ioc-old)" || true
  check "Agent giả lập chạy một tệp có mã băm và nhận Ack" test -n "$ioc_hash"
  check "sự kiện đã vào kho và đối chiếu sự kiện mới đã đi qua nó" eventually 60 ioc_scanned_past "$ioc_old"
  check "trước khi nhập: chưa có cảnh báo IoC cho mã này" test -z "$(ioc_alert_id "$ioc_old")"
  check "nhập mã băm của tệp thành danh sách IoC qua HTTPS" grep -q '"committed":true' \
    <(printf 'type,value,severity\nsha256,%s,high\n' "$ioc_hash" |
      console_curl -b "$jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: text/csv' --data-binary @- \
        "$console_base/api/v1/ioc/imports?list=$ioc_list&file=smoke.csv&revision=0&dry_run=false")
  check "đối chiếu lùi: lần chạy cũ thành cảnh báo IoC mang tên danh sách" eventually 90 ioc_alerted "$ioc_old"
  ioc_new="" ioc_new_hash=""
  read -r ioc_new ioc_new_hash <<<"$(ioc_ran ioc-new)" || true
  check "Máy khác chạy cùng tệp và nhận Ack" test "$ioc_new_hash" = "$ioc_hash"
  check "đối chiếu sự kiện mới: lần chạy sau cũng thành cảnh báo IoC" eventually 60 ioc_alerted "$ioc_new"
  check "trang IoC cho thấy lần khớp gần nhất của mã" grep -qE '"last_match_at":"[0-9]' \
    <(console_curl -b "$jar" "$console_base/api/v1/ioc/entries?value=$ioc_hash")

  # Nguồn IoC qua TAXII 2.1 (LLD 06.22 mục 35–42, phiếu 27 Phase 5): khai server TAXII giả lập qua đúng API mà trang
  # Tích hợp dùng, kéo mã băm của một tệp đã chạy trên KT-05 về, rồi theo cảnh báo của nó tới tận SIEM. Nguồn 20.000
  # IoC, bản kéo chờ xác nhận, khôi phục, tắt và xoá nguồn ở scripts/lab-ioc.sh.
  lab_api="$console_base" # Cho lib-lab-ioc.sh.
  taxii_ca="${EDR_STORE_TLS_DIR:-$root/deploy/compose/store-tls}/../taxii-tls/ca.crt"
  # integration_sql chạy câu SQL $1 bằng role migration của Integration Service, cho lib-lab-ioc.sh.
  integration_sql() {
    psql_as integration_service_migration "$EDR_INTEGRATION_SERVICE_DB_MIGRATION_PASSWORD" edr_integration_service "$1"
  }
  # shellcheck source=scripts/lib-lab-ioc.sh
  source "$root/scripts/lib-lab-ioc.sh"
  ioc_seed=$((ioc_seed + 1)) # Tệp khác với ca trên: mã băm của ca đó đã nằm trong một danh sách.
  ioc_list="Smoke TAXII"     # Tên nguồn cũng là tên danh sách IoC của nó.
  taxii_old="" ioc_hash=""
  read -r taxii_old ioc_hash <<<"$(ioc_ran taxii-old)" || true
  check "KT-05 chạy một tệp chưa có trong danh sách nào và nhận Ack" test -n "$ioc_hash"
  # Giờ của các chỉ dấu không đổi trong suốt ca: hôm qua, tính một lần. Ghi cứng một ngày thì sau 90 ngày chỉ dấu hết
  # hạn sống và lab hỏng.
  taxii_at="$(date -u -d '1 day ago' +%Y-%m-%dT00:00:00.000000Z)"
  # taxii_indicators in các chỉ dấu của nguồn: bốn giá trị nhận được và bốn chỉ dấu phải bỏ, mỗi cái một lý do. $1 =
  # "modified" của chỉ dấu số 1, mang mã băm của tệp KT-05 đã chạy; các chỉ dấu khác giữ giờ $taxii_at.
  taxii_indicators() {
    local at="$taxii_at"
    printf '%s\t%s\t%s\n' \
      1 "$1" "[file:hashes.'SHA-256' = '$ioc_hash']" \
      2 "$at" "[file:hashes.'SHA-1' = 'a94a8fe5ccb19ba61c4c0873d391e987982fbbd3'] OR [file:hashes.MD5 = '098f6bcd4621d373cade4e832627b4f6']" \
      3 "$at" "[ipv4-addr:value = '203.0.113.7']" \
      4 "$at" "[ipv4-addr:value = '10.0.0.1']" \
      5 "$at" "[domain-name:value = 'xau.example.test']" \
      6 "$at" "[ipv4-addr:value = '203.0.113.8' AND network-traffic:dst_port = 443]" \
      7 "$at" "[file:hashes.MD5 = "
  }
  check "server TAXII giả lập nhận bảy chỉ dấu, hai chỉ dấu một trang, đòi đăng nhập" \
    taxii_publish 2 <<<"$(taxii_indicators "$(stix_now)")"
  check "khai nguồn IoC với CA sai" source_saved "$ioc_list" taxii.lab "$receiver_tls/ca.crt" "$taxii_password"
  check "CA sai: kéo thử bị từ chối đúng lý do" source_test_is '.error_code == "TLS_UNKNOWN_CA"'
  check "sửa sang tên máy không có trong chứng chỉ" source_saved "$ioc_list" taxii-server "$taxii_ca" "$taxii_password"
  check "sai tên máy: kéo thử bị từ chối đúng lý do" source_test_is '.error_code == "TLS_HOSTNAME_MISMATCH"'
  # Server TAXII cũng là kết nối ra ngoài: địa chỉ vào chính EDR bị từ chối ngay lúc lưu, không đợi tới lúc nối (LLD 06.22
  # mục 4.2 và 37.1). Tên đổi sang địa chỉ đó sau khi lưu do test tích hợp kiểm (ioc_source_test.go).
  # source_refused đạt khi lưu nguồn với máy chủ $1 bị trả 422 ADDRESS_BLOCKED ở ô URL.
  source_refused() {
    source_save "$ioc_list" "$1" "$taxii_ca" "$taxii_password" | jq -e '.fields.url == "ADDRESS_BLOCKED"' >/dev/null
  }
  for target in postgres redpanda api-gateway 127.0.0.1 169.254.169.254; do
    check "lưu nguồn trỏ tới $target bị từ chối vì địa chỉ bị chặn" source_refused "$target"
  done
  check "sửa nguồn về server của lab với mật khẩu sai" source_saved "$ioc_list" taxii.lab "$taxii_ca" sai-mat-khau
  check "sai mật khẩu: kéo thử bị từ chối đúng lý do" source_test_is '.error_code == "TAXII_AUTH_FAILED"'
  check "nguồn chưa kéo thử được thì không bật được" fails source_toggled enable
  check "sửa sang mật khẩu đúng" source_saved "$ioc_list" taxii.lab "$taxii_ca" "$taxii_password"
  check "kéo thử đọc đủ mọi trang, nhận bốn giá trị và nêu đúng lý do của từng chỉ dấu bị bỏ" source_test_is '
    .error_code == "" and .indicators == 7 and .accepted == 4 and (.partial | not)
    and ([.skipped[] | {(.code): .count}] | add)
      == {IP_INTERNAL: 1, VALUE_TYPE_UNSUPPORTED: 1, PATTERN_CONDITION: 1, PATTERN_SYNTAX: 1}'
  check "sự kiện của tệp đã vào kho và đối chiếu sự kiện mới đã đi qua nó" eventually 60 ioc_scanned_past "$taxii_old"
  check "trước khi bật nguồn: chưa có cảnh báo cho mã băm đó" test -z "$(ioc_alert_id "$taxii_old")"
  check "bật nguồn" source_toggled enable
  check "danh sách của nguồn có bốn IoC" eventually 90 source_is '.state == "enabled" and .last_error_code == "" and .in_list == 4'
  check "đối chiếu lùi: lần chạy cũ trên KT-05 thành cảnh báo mang tên nguồn" eventually 90 ioc_alerted "$taxii_old"
  # siem_ioc đạt khi SIEM có đúng một dòng của cảnh báo đó, mang giá trị IoC đầy đủ ở cs5 (Q31).
  siem_ioc() {
    siem_events "$(ioc_alert_id "$taxii_old")" | jq -es --arg value "$ioc_hash" \
      'length == 1 and .[0].cef.extensions.deviceCustomString5 == $value' >/dev/null
  }
  check "SIEM nhận cảnh báo đó, mang giá trị IoC" eventually 60 siem_ioc
  taxii_new="" taxii_new_hash=""
  read -r taxii_new taxii_new_hash <<<"$(ioc_ran taxii-new)" || true
  check "Máy khác chạy cùng tệp và nhận Ack" test "$taxii_new_hash" = "$ioc_hash"
  check "đối chiếu sự kiện mới: lần chạy sau cũng thành cảnh báo mang tên nguồn" eventually 60 ioc_alerted "$taxii_new"
  # Thu hồi (Q10, Đ53 của 06.17): kéo lại cùng phiên bản không làm IoC sống lại, phiên bản mới hơn thì có.
  check "thu hồi mã băm ở danh sách của nguồn" ioc_revoked "$ioc_hash"
  check "kéo phần mới xong" source_pull hourly
  check "kéo toàn bộ như mỗi đêm xong" source_pull nightly
  check "nguồn vẫn phát hành bản cũ: mã băm vẫn bị thu hồi" ioc_state_is "$ioc_hash" revoked
  check "nguồn phát hành phiên bản mới của chỉ dấu đó" taxii_publish 2 <<<"$(taxii_indicators "$(stix_now)")"
  check "kéo phần mới sau khi có phiên bản mới xong" source_pull hourly
  check "phiên bản mới hơn làm mã băm có hiệu lực lại" ioc_state_is "$ioc_hash" active
  check "kiểm toán khai nguồn tới kho gom" eventually 60 audited ioc_source.create
  taxii_secret="$(mktemp)"
  printf '%s\n' "$taxii_password" >"$taxii_secret"
  # Header Basic mang mật khẩu dưới dạng base64, nên tìm cả dạng đó.
  printf 'edr:%s' "$taxii_password" | base64 -w0 >>"$taxii_secret"
  secret_absent "mật khẩu nguồn IoC" "$taxii_secret" /api/v1/integrations/ioc-sources /api/v1/integrations
  rm -f "$taxii_secret"

  # Quét theo lệnh (LLD 9.3): từ lúc bấm tới lúc có kết quả. Bản cài riêng, tên Máy vẫn là
  # KT-05, để các ca đếm số thứ tự của bản cài chính giữ nguyên.
  lab_api="$console_base" # Cho lib-lab-commands.sh.
  scan_state="smoke-quet-$(date +%s)"
  scan_token="$("${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group smoke --max-uses 1 --ttl 10m)"
  scan_agent="$(sim_state="/var/lib/edr-agent-sim/$scan_state.db" sim enroll -e EDR_AGENT_SIM_ENROLL_TOKEN="$scan_token" || true)"
  scan_agent="${scan_agent#enrolled agent_id=}"
  scan_ready() {
    test "$(psql_as agent_management_migration "$EDR_AGENT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_agent_management \
      "SELECT supported_commands <> '{}' FROM agent WHERE agent_id = '$scan_agent'")" = t
  }
  # scan_stored đạt khi kho có đúng một báo cáo quét của bản cài, nguồn là lệnh (type_id 1)
  # và mang mã lệnh.
  scan_stored() {
    test "$(clickhouse_sql "SELECT uniqExact(event_id), any(JSONExtractInt(raw, 'scan', 'type_id')), any(JSONExtractString(raw, 'command_uid'))
      FROM edr.events WHERE agent_id = '$scan_agent' AND class_uid = 6007 FORMAT CSV")" = "1,1,\"$scan_command\""
  }
  # scan_alerted đạt khi phát hiện của lần quét thành đúng một cảnh báo "Cảnh báo tại máy".
  scan_alerted() {
    test "$(psql_as alert_management_migration "$EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_alert_management \
      "SELECT string_agg(title || ':' || source || ':' || event_count, ' ') FROM alert WHERE entity_value LIKE '%$scan_agent%'")" = "Cảnh báo tại máy:endpoint:1"
  }
  agent_up "$scan_state"
  check "KT-05 giữ phiên và khai nhận lệnh quét" eventually 30 scan_ready
  scan_command="$(scan_one "$jar" "$csrf" "$scan_agent" || true)"
  check "bấm quét KT-05 qua HTTPS tạo một lệnh" test -n "$scan_command"
  check "lệnh quét xong, đủ các mốc, 48.213 tệp và 1 phát hiện" eventually 30 command_is "$jar" "${scan_command:-khong-co}" \
    '.state == "succeeded" and .sent_at and .received_at and .started_at and .finished_at and .num_files == 48213 and .num_detections == 1'
  check "báo cáo quét trong kho ghi nguồn là lệnh và mã lệnh" eventually 60 scan_stored
  check "phát hiện của lần quét thành một cảnh báo" eventually 90 scan_alerted
  check "chi tiết Máy có lần quét gần nhất, nguồn là lệnh" grep -q '"last_scan":{[^}]*"source":"command"' \
    <(console_curl -b "$jar" "$console_base/api/v1/machines/$(psql_as agent_management_migration "$EDR_AGENT_MANAGEMENT_DB_MIGRATION_PASSWORD" \
      edr_agent_management "SELECT machine_id FROM agent WHERE agent_id = '$scan_agent'")")
  # Lệnh cho Máy đang tắt: chờ tới bước khôi phục PostgreSQL ở cuối bài, nơi lựa chọn cancel huỷ nó.
  agent_down "$scan_state"
  waiting_command="$(scan_one "$jar" "$csrf" "$scan_agent" || true)"
  check "lệnh cho Máy đang tắt ở Chờ gửi" command_is "$jar" "${waiting_command:-khong-co}" '.state == "pending"'

  # Lớp bảo vệ của Máy (LLD 9.4 ca 25 và 36). Bản cài riêng, để không đổi số thứ tự của bản cài chính.
  protect_state="smoke-bao-ve-$(date +%s)"
  protect_token="$("${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group smoke --max-uses 1 --ttl 10m || true)"
  # protect_sim như sim, trên tệp trạng thái của Máy này. Các lệnh protection-* chạy được cả khi Agent đang giữ phiên.
  protect_sim() { sim_state="/var/lib/edr-agent-sim/$protect_state.db" sim "$@"; }
  protect_agent="$(protect_sim enroll -e EDR_AGENT_SIM_ENROLL_TOKEN="$protect_token" || true)"
  protect_agent="${protect_agent#enrolled agent_id=}"
  protect_machine="$(psql_as agent_management_migration "$EDR_AGENT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_agent_management \
    "SELECT machine_id FROM agent WHERE agent_id = '$protect_agent'" || true)"
  # protect_page in giá trị của biểu thức jq $1 trên chi tiết Máy, như trang Máy nhận.
  protect_page() { console_curl -b "$jar" "$console_base/api/v1/machines/$protect_machine" | jq -r "$1"; }
  # protect_is đạt khi trạng thái hiện của lớp bảo vệ là $1 và lời cuối Agent báo là $2.
  protect_is() { test "$(protect_page '.protection | "\(.state) \(.last_state)"')" = "$1 $2"; }
  # Ca 10, "can thiệp rồi tắt": lệnh protection gửi một lần can thiệp (cùng cảnh báo tại máy và lịch sử bảo vệ) trước khi
  # Agent giữ phiên. Cảnh báo can thiệp đi qua Detection engine, cảnh báo lớp bảo vệ ở dưới thì không: phải có cả hai.
  protect_sim protection >/dev/null || true
  agent_up "$protect_state"
  check "Máy mới báo lớp bảo vệ đang bật" eventually 30 protect_is on on
  protect_sim protection-set -e EDR_AGENT_SIM_PROTECTION=off -e EDR_AGENT_SIM_PROTECTION_REASON=turned_off >/dev/null || true
  check "tắt lớp bảo vệ: trang Máy thấy ngay, kèm lý do" eventually 30 protect_is off off
  check "lý do là tắt trong phần cài đặt" test "$(protect_page .protection.reason)" = turned_off
  # Cảnh báo một Máy (ca 2 và 3, rút ngắn). Ghi thẳng số đã cộng thành đủ 15 phút để không đợi thật; Status kế tiếp của
  # Agent (bản bật lại ngay dưới) làm đợt đủ giờ, nên cảnh báo phải ra dù Status đó đã báo bật.
  psql_as agent_management_migration "$EDR_AGENT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_agent_management \
    "UPDATE agent_protection SET bad_ms = 900000 WHERE agent_id = '$protect_agent'" >/dev/null || true
  protect_sim protection-set >/dev/null || true # Mặc định là bật lại.
  check "bật lại: trang Máy thấy ngay" eventually 30 protect_is on on
  # protect_alerted đạt khi Máy này có đúng một cảnh báo hệ thống về lớp bảo vệ, lời mở đầu nói lý do và số phút của đợt.
  protect_alerted() {
    test "$(psql_as alert_management_migration "$EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_alert_management \
      "SELECT string_agg(title || ':' || source || ':' || event_count || ':' || (description LIKE 'Bị tắt: tắt trong phần cài đặt. Đã 15 phút %')::text, ' ')
       FROM alert WHERE entity_value LIKE '%$protect_machine%'")" = "Lớp bảo vệ bị tắt hoặc lỗi quá 15 phút:system:1:true"
  }
  check "đợt đủ 15 phút thành đúng một cảnh báo của Máy, qua outbox và Alert Management" eventually 60 protect_alerted
  # protect_tampered đạt khi Máy này cũng có cảnh báo của luật Can thiệp Agent, không bị cảnh báo lớp bảo vệ thay thế.
  protect_tampered() {
    test "$(psql_as alert_management_migration "$EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_alert_management \
      "SELECT count(*) FROM alert WHERE rule_id = '2936248d-3caf-4a03-a53f-209002431695' AND entity_value LIKE '%$protect_agent%'")" = 1
  }
  check "can thiệp rồi tắt: Máy có cả cảnh báo can thiệp" eventually 90 protect_tampered
  # Cảnh báo chung (ca 46, rút ngắn). Ghi thẳng một đợt đã đủ 90 giây thay vì dựng 21 Máy: kiểm role runtime gom được lô,
  # đọc được đợt, và bản tin tới Alert Management thành một cảnh báo một lần.
  psql_as agent_management_migration "$EDR_AGENT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_agent_management \
    "WITH burst AS (INSERT INTO agent_protection_burst (started_at) VALUES (clock_timestamp()) RETURNING burst_id)
     INSERT INTO agent_protection_alert (agent_id, machine_id, group_id, hostname, state, reason, bad_ms, burst_id, occurred_at, created_at)
     SELECT agent_id, machine_id, group_id, hostname, 'error', 'driver', 900000, burst_id, clock_timestamp(), clock_timestamp() - interval '2 minutes'
     FROM agent, burst WHERE agent_id = '$protect_agent'" >/dev/null || true
  # protect_burst đạt khi đợt đó là đúng một cảnh báo chung, số lần 1, câu mở đầu đếm Máy và lý do.
  protect_burst() {
    test "$(psql_as alert_management_migration "$EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_alert_management \
      "SELECT string_agg(event_count || ':' || (description LIKE 'Bản tin đầu có 1 Máy: 1 lỗi vì driver không nạp được. %')::text, ' ')
       FROM alert WHERE title = 'Nhiều Máy cùng mất lớp bảo vệ'")" = "1:true"
  }
  check "đợt nhiều Máy thành một cảnh báo chung, qua lô và Alert Management" eventually 60 protect_burst
  # Ca 36: tắt máy, Agent làm đúng Đ22 còn gửi trạng thái trước đó.
  protect_sim protection-stop >/dev/null || true
  sleep 12 # Quá nhịp gửi ngay 10 giây: nếu Agent báo gì khác thì đã tới.
  agent_down "$protect_state"
  check "tắt máy bình thường: vẫn đang bật" protect_is on on
  # Cờ làm sai: Agent báo "bị tắt" lúc dừng. Máy mất kết nối trước khi đủ 45 giây nên trang giữ "đang bật".
  agent_up "$protect_state"
  check "khởi động lại: đang bật" eventually 30 protect_is on on
  protect_sim protection-stop -e EDR_AGENT_SIM_PROTECTION_WRONG=true >/dev/null || true
  check "Agent làm sai gửi OFF lúc tắt: đang nối thì trang hiện ngay" eventually 30 protect_is off off
  agent_down "$protect_state"
  check "rồi mất kết nối: trang giữ đang bật, nhớ lời cuối là bị tắt" eventually 30 protect_is on off
  # Ca 25: nối lại với hàng đợi dài (3.000 sự kiện, khoảng nửa phút gửi bù). Status phải tới trong vài giây đầu, không đợi
  # gửi bù xong.
  protect_sim kt05-plan -e EDR_AGENT_SIM_PLAN_UNTIL=3000 -e EDR_AGENT_SIM_DROP_ACK=true >/dev/null || true
  protect_restart="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  # protect_reported đạt khi trang đã nhận một Status sau lúc nối lại.
  protect_reported() { [[ "$(protect_page '.protection.reported_at // ""')" > "$protect_restart" ]]; }
  agent_up "$protect_state"
  check "nối lại với hàng đợi dài: Status tới trong 15 giây" eventually 15 protect_reported
  check "trang không ở Chưa biết" protect_is on on
  agent_down "$protect_state"

  # Quét theo lịch của nhóm (LLD 9.3 phần hai). Nhóm riêng để không Máy nào khác của lab đổi
  # lịch. Máy nhận lịch, tắt, rồi mở lại khi đồng hồ của nó sắp tới giờ hẹn.
  schedule_state="smoke-lich-$(date +%s)"
  schedule_group="$(api_send "$jar" "$csrf" POST /agent-groups "{\"name\":\"$schedule_state\"}" | jq -r '.group_id // empty' || true)"
  check "tạo nhóm qua HTTPS và đặt lịch quét cho nhóm" test "$(save_schedule "$jar" "$csrf" "$schedule_group" 0 \
    '{"mode":"quick","days":[1,2,3,4,5,6,7],"time":"12:30"}')" = 200
  schedule_token="$("${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group "$schedule_state" --max-uses 1 --ttl 10m || true)"
  schedule_agent="$(sim_state="/var/lib/edr-agent-sim/$schedule_state.db" sim enroll -e EDR_AGENT_SIM_ENROLL_TOKEN="$schedule_token" || true)"
  schedule_agent="${schedule_agent#enrolled agent_id=}"
  # schedule_stored đạt khi kho có đúng một báo cáo quét của Máy, nguồn là lịch (type_id 2) và
  # không mang mã lệnh nào.
  schedule_stored() {
    test "$(clickhouse_sql "SELECT uniqExact(event_id), any(JSONExtractInt(raw, 'scan', 'type_id')), any(JSONHas(raw, 'command_uid'))
      FROM edr.events WHERE agent_id = '$schedule_agent' AND class_uid = 6007 FORMAT CSV")" = "1,2,0"
  }
  agent_up "$schedule_state"
  check "Máy nhận lịch của nhóm và báo đã áp dụng" eventually 60 machine_policy_is "$jar" "$schedule_agent" applied
  agent_down "$schedule_state"
  agent_up "$schedule_state" -e EDR_AGENT_SIM_TIMEZONE="$(zone_before 12 30 5)"
  check "tới giờ hẹn thì Máy tự quét, báo cáo ghi nguồn là lịch" eventually 90 schedule_stored
  check "chi tiết Máy có lần quét gần nhất, nguồn là lịch" grep -q '"last_scan":{[^}]*"source":"schedule"' \
    <(console_curl -b "$jar" "$console_base/api/v1/machines/$(psql_as agent_management_migration "$EDR_AGENT_MANAGEMENT_DB_MIGRATION_PASSWORD" \
      edr_agent_management "SELECT machine_id FROM agent WHERE agent_id = '$schedule_agent'")")
  agent_down "$schedule_state" # Lab sắp dựng lại; bước khôi phục PostgreSQL mở lại Máy này.

  # inventory_seen đạt khi server đã nhận đủ một bản kê của bản cài $1.
  inventory_seen() { quarantine_of "$jar" "$1" | jq -e '.inventory_at != null and .incomplete == false' >/dev/null; }
  # blocked_attempts_are đạt khi số lần thử của các sự kiện bị chặn trên KT-05, xếp tăng dần, là $1.
  blocked_attempts_are() {
    test "$(clickhouse_sql "SELECT arrayStringConcat(arrayMap(n -> toString(n), arraySort(groupArray(attempts))), ' ') FROM (
      SELECT event_id, any(JSONExtractInt(raw, 'edr', 'app_block', 'attempts')) AS attempts FROM edr.events
      WHERE agent_id = '$files_agent' AND class_uid = 1007 AND JSONExtractInt(raw, 'disposition_id') = 2 GROUP BY event_id)")" = "$1"
  }
  # Loại trừ quét, chặn ứng dụng, cách ly và khôi phục (LLD 9.4 mục 2). Hai Máy cùng nhóm có
  # cùng một tệp bị coi là mã độc; khôi phục trên KT-05 không được phép nó trên KT-09.
  files_state="smoke-tep-$(date +%s)"
  peer_state="$files_state-kt09"
  dll='C:\KeToan\bin\hoadon.dll' report='C:\KeToan\bin\baocao.dll' tax='C:\KeToan\bin\thue.dll'
  files_group="$(api_send "$jar" "$csrf" POST /agent-groups "{\"name\":\"$files_state\"}" | jq -r '.group_id // empty' || true)"
  files_token="$("${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group "$files_state" --max-uses 2 --ttl 10m || true)"
  # files_enroll đăng ký bản cài có tệp trạng thái $1, tên Máy $2, và in agent_id.
  files_enroll() {
    local enrolled
    enrolled="$(sim_state="/var/lib/edr-agent-sim/$1.db" sim enroll -e EDR_AGENT_SIM_ENROLL_TOKEN="$files_token" -e EDR_AGENT_SIM_HOSTNAME="$2" || true)"
    echo "${enrolled#enrolled agent_id=}"
  }
  files_agent="$(files_enroll "$files_state" KT-05)"
  peer_agent="$(files_enroll "$peer_state" KT-09)"
  dll_hash="$(put_file "$files_state" "$dll" "hoa don $files_state" LabTrojan)"
  put_file "$files_state" 'D:\SaoLuu\hoadon.dll' "hoa don $files_state" LabTrojan >/dev/null
  put_file "$files_state" "$report" "bao cao $files_state" LabTrojan >/dev/null
  put_file "$files_state" "$tax" "thue $files_state" LabTrojan >/dev/null
  put_file "$peer_state" "$dll" "hoa don $files_state" LabTrojan >/dev/null
  tool_hash="$(put_file "$files_state" 'C:\CongCu\psexec.exe' "psexec $files_state")"
  check "loại trừ cả ổ đĩa bị từ chối, policy giữ nguyên" test "$(save_lists "$jar" "$csrf" "$files_group" 0 \
    '[{"kind":"folder","value":"D:\\","note":"cả ổ"}]' '[]')" = 400
  check "đặt loại trừ D:\\SaoLuu và chặn psexec.exe cho nhóm" test "$(save_lists "$jar" "$csrf" "$files_group" 0 \
    '[{"kind":"folder","value":"D:\\SaoLuu","note":"sao lưu đêm"}]' \
    "[{\"kind\":\"sha256\",\"value\":\"$tool_hash\",\"note\":\"cấm công cụ quản trị từ xa\"}]")" = 200
  # Script thoát giữa chừng thì gỡ hai Agent này, không để lại trong lab.
  trap 'docker rm -f "$project-$files_state" "$project-$peer_state" >/dev/null 2>&1' EXIT
  agent_up "$files_state" -e EDR_AGENT_SIM_HOSTNAME=KT-05
  agent_up "$peer_state" -e EDR_AGENT_SIM_HOSTNAME=KT-09
  check "KT-05 nhận hai danh sách và báo đã áp dụng" eventually 60 machine_policy_is "$jar" "$files_agent" applied
  check "KT-09 cũng vậy" eventually 60 machine_policy_is "$jar" "$peer_agent" applied
  check "KT-05 gửi bản kê cách ly ngay sau khi mở phiên" eventually 60 inventory_seen "$files_agent"
  check "khu cách ly của KT-05 đang trống" quarantined_are "$jar" "$files_agent" ""
  # Lần chạy bị chặn: lần đầu gửi ngay, bốn lần sau gộp lại sau một phút (Đ5). Kiểm ở cuối phần này.
  blocked_run="$(sim_files "$files_state" run-program -e EDR_AGENT_SIM_FILE_PATH='C:\CongCu\psexec.exe' -e EDR_AGENT_SIM_RUN_TIMES=5 || true)"
  check "chương trình bị chặn cả năm lần chạy" test "$(jq -s '[.. | .result? // empty] | length' <<<"$blocked_run")" = 5 \
    -a "$(jq -rs '[.. | .result? // empty] | unique | join(" ")' <<<"$blocked_run")" = blocked

  scan_agents "$jar" "$csrf" "" "$files_agent" "$peer_agent" >/dev/null
  check "KT-05 cách ly ba tệp, bỏ qua bản trong D:\\SaoLuu" eventually 60 quarantined_are "$jar" "$files_agent" "$report|$dll|$tax"
  check "tệp trong thư mục loại trừ còn nguyên" on_disk "$files_state" 'D:\SaoLuu\hoadon.dll'
  check "KT-09 cũng cách ly tệp đó" eventually 60 quarantined_are "$jar" "$peer_agent" "$dll"
  check "trang Máy có đủ chỗ cũ, mã băm và lý do" test "$(quarantine_of "$jar" "$files_agent" |
    jq -r --arg path "$dll" '.items[] | select(.path == $path) | "\(.file_name) \(.sha256) \(.detection_type) \(.gone)"')" = "hoadon.dll $dll_hash LabTrojan false"
  dll_command="$(restore_file "$jar" "$csrf" "$files_agent" "$dll" || true)"
  check "khôi phục hoadon.dll trên KT-05 tạo một lệnh" test -n "$dll_command"
  check "lệnh khôi phục xong" eventually 60 command_is "$jar" "${dll_command:-khong-co}" '.state == "succeeded" and .kind == "restore" and .restore.file_name == "hoadon.dll"'
  check "tệp về đúng chỗ cũ" on_disk "$files_state" "$dll"
  rescan="$(scan_one "$jar" "$csrf" "$files_agent" || true)"
  check "quét lại KT-05 xong" eventually 60 command_is "$jar" "${rescan:-khong-co}" '.state == "succeeded"'
  check "quét lại không cách ly tệp đã khôi phục" quarantined_are "$jar" "$files_agent" "$report|$tax"
  check "tệp vẫn ở chỗ cũ sau khi quét lại" on_disk "$files_state" "$dll"
  check "KT-05 có một ngoại lệ" exceptions_are "$jar" "$files_agent" hoadon.dll
  check "KT-09 vẫn giữ tệp trong khu cách ly" quarantined_are "$jar" "$peer_agent" "$dll"
  check "KT-09 không có ngoại lệ nào" exceptions_are "$jar" "$peer_agent" ""
  check "năm lần chạy bị chặn thành hai sự kiện, số lần 1 và 4" eventually 120 blocked_attempts_are "1 4"
  check "lần chạy bị chặn không thành cảnh báo" test "$(psql_as alert_management_migration "$EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_alert_management \
    "SELECT count(*) FROM alert WHERE entity_value LIKE '%$files_agent%' AND source <> 'endpoint'")" = 0
  agent_down "$peer_state"
  agent_down "$files_state" # Lab sắp dựng lại; bước khôi phục PostgreSQL mở lại KT-05.
  trap - EXIT

  # Huỷ đăng ký và gỡ bằng mã (LLD 9.7 mục 2). KT-30 được cấp lại bí mật rồi gỡ hẳn để thanh lý; KT-12 bị huỷ
  # đăng ký lúc đang online rồi cài lại. Ba Máy KT-12, KT-31, KT-32 còn dùng ở bước khôi phục PostgreSQL. Nhóm riêng
  # để đếm đúng cảnh báo: hai loại mức Thấp gộp theo nhóm.
  life_group="smoke-vongdoi-$(date +%s)"
  "${compose[@]}" exec -T agent-management /app/edr-agent-management group create --name "$life_group" >/dev/null
  life_token="$("${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group "$life_group" --max-uses 5 --ttl 20m || true)"
  # life_enroll đăng ký bản cài có tệp trạng thái $life_group-$1, tên Máy $1, và in agent_id.
  life_enroll() {
    local enrolled
    enrolled="$(sim_state="/var/lib/edr-agent-sim/$life_group-$1.db" sim enroll -e EDR_AGENT_SIM_ENROLL_TOKEN="$life_token" -e EDR_AGENT_SIM_HOSTNAME="$1" || true)"
    echo "${enrolled#enrolled agent_id=}"
  }
  # life_up cho Máy $1 giữ phiên trong nền. life_machine in Machine ID của bản cài $1.
  life_up() { agent_up "$life_group-$1" -e EDR_AGENT_SIM_HOSTNAME="$1"; }
  life_machine() {
    psql_as agent_management_migration "$EDR_AGENT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_agent_management "SELECT machine_id FROM agent WHERE agent_id = '$1'"
  }
  # life_alerts in các cảnh báo huỷ, gỡ có bản cài $1, dạng "tên:mức độ:số lần", cách nhau dấu "|". Mức 2 là Thấp.
  life_alerts() {
    psql_as alert_management_migration "$EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_alert_management \
      "SELECT string_agg(title || ':' || severity_id || ':' || event_count, '|' ORDER BY title) FROM alert JOIN alert_agent USING (alert_id)
       WHERE agent_id = '$1' AND (title LIKE '%huỷ đăng ký%' OR title LIKE '%gỡ%')"
  }
  life_alerts_are() { test "$(life_alerts "$1")" = "$2"; }
  # machine_listed đạt khi danh sách Máy có Máy $1; $2 là giá trị lọc Vòng đời, vắng là danh sách mặc định.
  machine_listed() {
    console_curl -b "$jar" "$console_base/api/v1/machines?limit=100&q=$1${2:+&lifecycle=$2}" | jq -e --arg id "$1" 'any(.items[]; .machine_id == $id)' >/dev/null
  }
  # machine_unlisted đạt khi danh sách mặc định đọc được mà không có Máy $1. Phản hồi lỗi không có items nên hỏng.
  machine_unlisted() {
    console_curl -b "$jar" "$console_base/api/v1/machines?limit=100&q=$1" | jq -e --arg id "$1" '.items | type == "array" and all(.machine_id != $id)' >/dev/null
  }
  # state_is đạt khi biểu thức jq $2 đúng trên tình trạng bản cài lưu ở đĩa của Máy $1.
  state_is() { install_state "$life_group-$1" | jq -e "$2" >/dev/null; }
  life_dir="$(mktemp -d)"
  # Script thoát giữa chừng thì gỡ các Agent này, không để lại trong lab. Thư mục tạm giữ khoá riêng, bí mật dạng rõ và bản
  # dump, nên lúc nào cũng phải xoá.
  trap 'rm -rf "$life_dir"; docker rm -f "$project-$life_group-KT-30" "$project-$life_group-KT-12" "$project-$life_group-KT-31" "$project-$life_group-KT-32" >/dev/null 2>&1' EXIT
  sim_log="$life_dir/log" # Lỗi mà các lệnh ngắn của Agent in ra cũng là chỗ phải tìm bí mật.
  scrap_agent="$(life_enroll KT-30)" leave_agent="$(life_enroll KT-12)"
  rotate_agent="$(life_enroll KT-31)" late_agent="$(life_enroll KT-32)"
  scrap_machine="$(life_machine "$scrap_agent" || true)" leave_machine="$(life_machine "$leave_agent" || true)"
  life_up KT-30
  life_up KT-12
  check "KT-30 đã lưu bí mật và biết kiểm mã" eventually 60 installation_is "$jar" "$scrap_machine" "$scrap_agent" '.uninstall.code_availability == "available"'
  voided_code="$(uninstall_code "$jar" "$csrf" "$scrap_machine" "$scrap_agent" "thanh lý $life_group" || true)"
  check "mã gỡ có 16 ký tự, chia bốn nhóm" grep -qE '^[0-9A-HJKMNP-TV-Z]{4}(-[0-9A-HJKMNP-TV-Z]{4}){3}$' <<<"$voided_code"
  check "trang Máy ghi đã cấp một mã còn dùng được" installation_is "$jar" "$scrap_machine" "$scrap_agent" \
    '.uninstall.usable_codes == 1 and .uninstall.last_code.status == "usable" and .uninstall.uninstalled_at == null'
  # life_disk chép tệp trạng thái của KT-30 về $life_dir/$1, để lát nữa biết bí mật mà tìm. SQLite có thể còn phần mới ở tệp -wal.
  life_disk() {
    mkdir -p "$life_dir/$1"
    docker cp "$project-$life_group-KT-30:/var/lib/edr-agent-sim/$life_group-KT-30.db" "$life_dir/$1/agent.db" >/dev/null 2>&1
    docker cp "$project-$life_group-KT-30:/var/lib/edr-agent-sim/$life_group-KT-30.db-wal" "$life_dir/$1/agent.db-wal" >/dev/null 2>&1 || true
  }
  life_disk first
  check "Cấp lại bí mật cho KT-30 vì nghi lộ mã" test "$(lifecycle_send "$jar" "$csrf" "$scrap_machine" "$scrap_agent" uninstall-secret/rotate "nghi lộ mã" |
    jq -r .existing)" = false
  check "KT-30 nhận bí mật mới mà không phải nối lại" eventually 90 installation_is "$jar" "$scrap_machine" "$scrap_agent" \
    '.uninstall.rotation == null and .uninstall.usable_codes == 0 and .uninstall.last_code.status == "superseded"'
  check "KT-30 thôi giữ bí mật cũ" eventually 60 state_is KT-30 '.secret_versions | length == 1'
  life_disk second
  check "mã cấp trước lần Cấp lại không gỡ được nữa" test "$(sim_uninstall "$life_group-KT-30" "$voided_code" || true)" = "Mã không đúng cho Máy này"
  scrap_code="$(uninstall_code "$jar" "$csrf" "$scrap_machine" "$scrap_agent" "thanh lý $life_group" || true)"
  scrapped="$(sim_uninstall "$life_group-KT-30" "$scrap_code" || true)"
  check "mã mới gỡ được KT-30 và server nhận tin (${scrapped:-không có kết quả})" grep -qE "^uninstalled agent_id=$scrap_agent report=(acked|session-ended)$" <<<"$scrapped"
  docker logs "$project-$life_group-KT-30" >>"$life_dir/log" 2>&1 || true
  agent_down "$life_group-KT-30"
  check "trang Máy hiện Đã gỡ bằng đúng mã đã cấp" eventually 60 installation_is "$jar" "$scrap_machine" "$scrap_agent" \
    '.lifecycle == "uninstalled" and .uninstall.uninstalled_at != null and .uninstall.verdict == "valid"'
  check "KT-30 không còn Agent nào trên đĩa" test "$(sim_files "$life_group-KT-30" uninstall </dev/null || true)" = not-installed
  check "KT-30 rời danh sách Máy, có trong Đã kết thúc" eventually 10 machine_listed "$scrap_machine" ended
  check "danh sách mặc định không còn KT-30" machine_unlisted "$scrap_machine"
  # Tin gỡ đi hết đường sự kiện (Event normalize, ClickHouse, Event Search), và sự kiện của Máy đã gỡ vẫn tra được.
  scrap_events() {
    console_curl -b "$jar" "$console_base/api/v1/events?agent_id=$scrap_agent&time_basis=received&limit=50" | jq -e 'any(.items[]; .class_uid == 6002)' >/dev/null
  }
  check "tra được tin gỡ của KT-30 trên trang Sự kiện" eventually 60 scrap_events
  check "gỡ bằng mã còn hạn là một cảnh báo mức Thấp" eventually 60 life_alerts_are "$scrap_agent" "Agent đã gỡ bằng mã:2:1"

  check "KT-12 đã lưu bí mật" eventually 60 installation_is "$jar" "$leave_machine" "$leave_agent" '.uninstall.code_availability == "available"'
  check "huỷ đăng ký KT-12 lúc đang online" test "$(lifecycle_send "$jar" "$csrf" "$leave_machine" "$leave_agent" unenroll "chuyển phòng Kinh doanh" |
    jq -r '"\(.existing) \(.closed_requests)"')" = "false 0"
  check "KT-12 nghe UNENROLLED rồi xoá khoá và hàng đợi, giữ bí mật mã gỡ" eventually 60 state_is KT-12 \
    '.state == "unenrolled" and .has_key == false and .queued_records == 0 and (.secret_versions | length) == 1'
  check "trang Máy ghi ai huỷ và vì sao" installation_is "$jar" "$leave_machine" "$leave_agent" \
    '.lifecycle == "unenrolled" and .unenrollment.reason == "chuyển phòng Kinh doanh" and .unenrollment.unenrolled_by_name == "edr-smoke-admin"'
  check "bản cài đã huỷ vẫn lấy được mã gỡ" test -n "$(uninstall_code "$jar" "$csrf" "$leave_machine" "$leave_agent" "gỡ sau khi huỷ" || true)"
  check "huỷ đăng ký là một cảnh báo mức Thấp" eventually 60 life_alerts_are "$leave_agent" "Agent đã bị huỷ đăng ký:2:1"
  agent_down "$life_group-KT-12"
  again_agent="$(life_enroll KT-12)"
  check "cài lại KT-12 vào thẳng, không chờ duyệt, vẫn là Máy cũ" test -n "$again_agent" -a "$again_agent" != "$leave_agent" \
    -a "$(life_machine "$again_agent")" = "$leave_machine"

  # Bí mật và mã không được có mặt ở log, bus, database hay bản gom kiểm toán (LLD 9.7 mục 13). Gom hết vào một tệp
  # rồi tìm mọi cách viết của chúng. Tìm được ID của KT-30 trong từng phần là bằng chứng phần đó gom được dữ liệu thật.
  # life_patterns in các mẫu cần tìm: hai mã (có và không có dấu gạch) và các bí mật trong hai tệp trạng thái đã chép, mỗi thứ ở
  # dạng chữ, hex và base64; topic in ra hex nên mỗi dạng chữ còn có bản hex của nó. Mã đọc từ stdin.
  life_patterns() {
    python3 -I -c '
import base64, sqlite3, sys
text = set()
for code in sys.stdin.read().split():
    text |= {code, code.replace("-", "")}
secrets = {row[0] for path in sys.argv[1:] for row in sqlite3.connect(path).execute("SELECT secret FROM uninstall_secret")}
assert len(secrets) == 2, "cần hai bí mật, trước và sau lần Cấp lại, thấy %d" % len(secrets)
for secret in secrets:
    text |= {secret.hex(), base64.b64encode(secret).decode().rstrip("="), base64.urlsafe_b64encode(secret).decode().rstrip("=")}
print("\n".join(sorted(text | {t.encode().hex() for t in text})))' "$@"
  }
  # life_haystack gom bốn nơi vào $life_dir: log của mọi container, thêm vào log của Agent đã có ở đó; mọi topic dạng hex; hai
  # database.
  life_haystack() {
    local topic
    "${compose[@]}" logs --no-color >>"$life_dir/log" 2>&1
    for topic in $(redpanda_rpk topic list --format json | jq -r '.[].name | select(startswith("__") or startswith("_") | not)'); do
      redpanda_rpk topic consume "$topic" --offset :end --format '%k{hex} %h{%k{hex} %v{hex} }%v{hex}\n' || return 1
    done >"$life_dir/bus"
    for topic in edr_agent_management edr_identity_access; do
      # shellcheck disable=SC2016 # Biến của container postgres.
      "${compose[@]}" exec -T postgres sh -c 'PGPASSWORD="$POSTGRES_PASSWORD" pg_dump -h 127.0.0.1 -U postgres "$1"' sh "$topic" >"$life_dir/$topic" || return 1
    done
  }
  check "gom log, mọi topic và hai database để tìm bí mật" life_haystack
  life_patterns "$life_dir/first/agent.db" "$life_dir/second/agent.db" >"$life_dir/patterns" <<<"$voided_code $scrap_code" || true
  # Bốn cách viết mã và sáu cách viết bí mật, mỗi cách thêm một bản hex. Tệp rỗng thì grep không tìm gì mà vẫn trông như đạt.
  check "có hai mã và hai bí mật để tìm" test "$(wc -l <"$life_dir/patterns")" -ge 16
  scrap_hex="$(printf %s "$scrap_agent" | od -An -tx1 | tr -d ' \n')"
  check "phần gom có dữ liệu của KT-30 ở cả bốn nơi" test "$(grep -cF "$scrap_agent" "$life_dir/log")" -gt 0 -a "$(grep -cF "$scrap_hex" "$life_dir/bus")" -gt 0 \
    -a "$(grep -cF "$scrap_agent" "$life_dir/edr_agent_management")" -gt 0 -a "$(grep -cF "$scrap_agent" "$life_dir/edr_identity_access")" -gt 0
  for place in log bus edr_agent_management edr_identity_access; do
    check "không có bí mật hay mã gỡ trong $place" test "$(grep -ciFf "$life_dir/patterns" "$life_dir/$place")" = 0
  done
  # Khoá phía EDR của SIEM (06.22 mục 4.4) cũng không được ra khỏi Integration Service: không ở log, không trên
  # topic nào (topic audit mang bản sao kiểm toán) và không ở bản gom kiểm toán. Database của chính dịch vụ giữ
  # nó ở dạng mã hoá; test tích hợp soát database đó. Thấy được hành động lưu trên bus là bằng chứng phần gom
  # có bản tin của Integration Service.
  siem_key_hex="$(printf %s "$key_line" | od -An -tx1 | tr -d ' \n')"
  check "phần gom có bản ghi kiểm toán của Integration Service trên bus" \
    test "$(grep -cF "$(printf %s integration.siem.save | od -An -tx1 | tr -d ' \n')" "$life_dir/bus")" -gt 0
  check "không có khoá phía EDR của SIEM trong log, topic hay hai database" test -n "$siem_key_hex" \
    -a "$(cat "$life_dir/log" "$life_dir/edr_agent_management" "$life_dir/edr_identity_access" | grep -cF -e "$key_line")" = 0 \
    -a "$(grep -cF -e "$siem_key_hex" "$life_dir/bus")" = 0
  rm -rf "$life_dir"
  sim_log="" # Trở lại bỏ đi.
  trap - EXIT

  # Kho gom (06.23 mục 8): thao tác thật của cả sáu nơi ghi phải hiện trên trang
  # Kiểm toán. Bản sao đi qua topic audit nên chờ. Alert Management chỉ ghi khi
  # đổi hay từ chối, nên mở một cảnh báo không có (404, ghi alert.read).
  console_curl -o /dev/null -b "$jar" "$console_base/api/v1/alerts/$(printf '0%.0s' {1..64})"
  # audit_has đạt khi trang Kiểm toán có ít nhất một bản ghi của nơi ghi $1.
  # Phải gửi from: thiếu nó API chỉ tra 24 giờ, mà Detection engine chỉ ghi
  # rule.seed ở lần dựng lab đầu tiên.
  audit_has() {
    console_curl -b "$jar" "$console_base/api/v1/audit?service=$1&limit=1&from=2020-01-01T00:00:00Z" |
      grep -qF "\"service\":\"$1\""
  }
  for service in identity-access agent-management detection-engine alert-management event-search integration-service \
    edr-dlq; do
    check "trang Kiểm toán có bản ghi của $service" eventually 60 audit_has "$service"
  done
  # Update Service chưa có thao tác nào để ghi kiểm toán, nhưng đã gửi mốc đầy đủ qua cùng topic audit: có mốc nghĩa là
  # tài khoản bus của nó ghi được và Identity & Access nhận nó là một nơi ghi.
  update_service_watermark() {
    console_curl -b "$jar" "$console_base/api/v1/audit?limit=1" |
      jq -e 'any(.sources[]; .service == "update-service" and .complete_until != null)'
  }
  check "trang Kiểm toán nhận mốc đầy đủ của update-service" eventually 60 update_service_watermark
  check "đăng xuất trả 204" test "$(admin_logout)" = 204
else
  echo "  – bỏ qua luồng Administrator: lab đã có Administrator (chạy make lab-clean để thử từ đầu)"
fi

echo "Gói cập nhật: đóng, ký, nhập, Agent tải (LLD 06.20 mục 15, ca 26 và 28)"
# Khác luồng Administrator ở trên, phần này chạy lại được trên lab đã dùng: mỗi lần một phiên bản mới, và cuối bài xoá nó.
# Lần chạy bị ngắt giữa chừng thì để lại gói của nó; kho nhận tối đa 10 gói Agent, xoá bớt ở trang Gói cập nhật.
if ! "${compose[@]}" exec -T identity-access /app/edr-identity-access admin list | grep -F '"edr-smoke-admin"' >/dev/null; then
  echo "  – bỏ qua nhập và tải gói: Administrator của lab không do smoke tạo (chạy make lab-clean để thử từ đầu)"
else
  admin_login
  check "đăng nhập được bằng tài khoản của smoke (lab do bản smoke cũ tạo thì chạy make lab-clean)" test -n "$csrf"
  pkg_dir="$(mktemp -d)"
  # Tên container của ba lần tải; xoá cả khi set -e thoát giữa chừng, vì mỗi container giữ 100 MB trong volume ẩn danh.
  pkg_downloads=("$project-tai-goi" "$project-tai-goi-dung-us" "$project-tai-goi-dut")
  trap 'rm -rf "$pkg_dir"; docker rm -fv "${pkg_downloads[@]}" >/dev/null 2>&1' EXIT
  # Phiên bản lấy từ giờ chạy (số ngày, rồi số giây trong ngày) nên không trùng gói của lần trước.
  pkg_time="$(date +%s)"
  pkg_version="1.$((pkg_time / 86400)).$((pkg_time % 86400))"
  head -c 100000000 /dev/urandom >"$pkg_dir/edr-agent.msi" # 100 MB, cỡ của ca 28.
  echo "gói thử $pkg_version" >"$pkg_dir/notes.txt"
  pkg_sha="$(sha256sum "$pkg_dir/edr-agent.msi" | cut -d' ' -f1)"
  pkg_built="$("${compose[@]}" run --rm -T --no-deps -u "$(id -u):$(id -g)" -v "$pkg_dir:/work" package-tool \
    build --kind agent --version "$pkg_version" --min-server 0.6.0 --key /keys/agent.key --out goi.edrpkg edr-agent.msi notes.txt 2>/dev/null || true)"
  pkg_content="$(sed -n 's/^manifest_sha256=//p' <<<"$pkg_built")" # Mã nội dung: SHA-256 của danh sách tệp đã ký.
  pkg_bytes="$(sed -n 's/^content_bytes=//p' <<<"$pkg_built")"
  check "package-tool đóng và ký gói Agent $pkg_version" test -n "$pkg_content"

  # upload_api gọi một tuyến của lượt nhập gói như trang Gói cập nhật. $1 = phương thức, $2 = phần đường dẫn sau
  # /api/v1/package-uploads, phần còn lại = tham số curl.
  upload_api() {
    local method="$1" path="$2"; shift 2
    console_curl -b "$jar" -H "X-CSRF-Token: $csrf" -X "$method" "$@" "$console_base/api/v1/package-uploads$path"
  }
  # upload_parts gửi các phần từ số $1 tới trước số $2, đếm từ 0. Đạt khi server nhận hết mà chưa từ chối gói.
  upload_parts() {
    local n
    for ((n = $1; n < $2; n++)); do
      dd if="$pkg_dir/goi.edrpkg" bs="$pkg_part" skip="$n" count=1 status=none |
        upload_api PUT "/$upload_id/content?offset=$((n * pkg_part))" -H 'Content-Type: application/octet-stream' --data-binary @- |
        jq -e '.upload.state == "receiving" or .upload.state == "verifying" or .upload.state == "done"' || return 1
    done
  }
  # upload_state in tình trạng của lượt, kèm mã từ chối nếu có.
  upload_state() { upload_api GET "/$upload_id" | jq -r '.upload | .state + (if .error_code == "" then "" else " " + .error_code end)'; }
  # upload_settled đạt khi server đã kết luận, nhận hay từ chối.
  upload_settled() { [[ "$(upload_state)" =~ ^(done|failed|cancelled|expired) ]]; }

  pkg_size="$(stat -c %s "$pkg_dir/goi.edrpkg" 2>/dev/null || echo 0)"
  upload="$(jq -cn --argjson size "$pkg_size" '{file_name: "goi.edrpkg", size_bytes: $size}' |
    upload_api POST "" -H 'Content-Type: application/json' --data-binary @- || true)"
  upload_id="$(jq -r '.upload.id // empty' <<<"$upload" 2>/dev/null || true)"
  pkg_part="$(jq -r '.part_bytes // empty' <<<"$upload" 2>/dev/null || true)"
  pkg_part="${pkg_part:-4194304}"
  pkg_parts=$(((pkg_size + pkg_part - 1) / pkg_part))
  check "mở lượt nhập gói qua API (${upload_id:-$upload})" test -n "$upload_id"
  check "gửi $((pkg_parts - 1)) trên $pkg_parts phần" upload_parts 0 $((pkg_parts - 1))
  # Chữ ký số đã kiểm đúng từ phần đầu và gần đủ byte, nhưng mã băm chưa kiểm nên Agent chưa được thấy gói.
  check "gói chưa nhận xong: Agent nhận 404" \
    grep -q "không có gói này trên Gateway" <<<"$(sim_err fetch-package -e EDR_AGENT_SIM_PACKAGE_VERSION="$pkg_version")"
  # Lúc này thư mục đầu tiên có thật trong kho. Không tuyến nào khớp nên 404 cho mọi người gọi, có chứng chỉ hay không.
  for hidden in ".staging/$upload_id/package.manifest" ".locked/$upload_id/package.manifest" ".trash/$upload_id/package.manifest" \
    rules/windows-co-ban/1.0.0/rules.json; do
    check "cổng Agent trả 404 cho /pkg/$hidden" test "$(package_code "$hidden")" = 404
  done
  check "gửi phần cuối" upload_parts $((pkg_parts - 1)) "$pkg_parts"
  eventually 60 upload_settled || true
  upload_end="$(upload_state || true)"
  check "server kiểm xong và nhận gói (${upload_end:-không có phản hồi}; PACKAGE_LIMIT là kho đủ gói, xoá bớt ở trang Gói cập nhật)" \
    test "$upload_end" = "done"
  admin_logout >/dev/null

  # download_start cho Agent giả lập tải gói $pkg_version trong nền, bằng container tên $1. /home/nonroot trong image thuộc
  # đúng user chạy, nên gắn volume ẩn danh vào đó là có chỗ ghi, trống ở mỗi lần tải, và docker rm -v xoá được.
  download_start() {
    "${compose[@]}" run -d -T --no-deps --name "$1" -v /home/nonroot -e EDR_AGENT_SIM_STATE_FILE="$sim_state" \
      -e EDR_AGENT_SIM_PACKAGE_VERSION="$pkg_version" -e EDR_AGENT_SIM_DOWNLOAD_DIR=/home/nonroot agent-sim fetch-package >/dev/null 2>&1
  }
  # downloaded_file ghi tệp $2 trong thư mục gói của container $1 ra stdout dưới dạng tar; chạy được khi container còn
  # đang tải và cả khi đã dừng.
  downloaded_file() { docker cp "$1:/home/nonroot/agent/$pkg_version/$2" - 2>/dev/null; }
  # download_end chờ container $1 dừng, xoá nó, rồi in hai dòng: kết quả Agent in ra, và SHA-256 của tệp chính trên đĩa
  # của Agent.
  download_end() {
    timeout 150 docker wait "$1" >/dev/null || true
    docker logs "$1" 2>/dev/null
    downloaded_file "$1" edr-agent.msi | tar -xOf - 2>/dev/null | sha256sum | cut -d' ' -f1
    docker rm -fv "$1" >/dev/null
  }
  # download_whole tải một lượt không bị ngắt. Đạt khi mọi byte đi qua mạng đúng một lần, mã nội dung đúng như công cụ ký
  # đã in, và tệp giống hệt tệp gốc trên máy này.
  download_whole() {
    download_start "$1" &&
      test "$(download_end "$1")" = "package kind=agent version=$pkg_version content=$pkg_content files=2 bytes=$pkg_bytes downloaded=$pkg_bytes resumed=0 dir=/home/nonroot/agent/$pkg_version
$pkg_sha"
  }
  check "Agent tải gói vừa nhập, đúng chữ ký số và mã băm" download_whole "${pkg_downloads[0]}"
  check "gói đang tải được vẫn đòi chứng chỉ (401)" test "$(package_code "agent/$pkg_version/package.manifest")" = 401
  "${compose[@]}" stop update-service
  check "Update Service dừng: Agent vẫn tải được gói" download_whole "${pkg_downloads[1]}"
  "${compose[@]}" start update-service

  # Ca 28: giết Gateway giữa lúc tải. Trong lab 100 MB qua mạng chỉ mất khoảng 0,1 giây, nên hãm CPU của Gateway còn 1% cho
  # lượt tải kéo dài gần 10 giây; gỡ hãm ngay sau khi giết.
  pkg_gateway="$(container_id agent-gateway)"
  docker update --cpu-period 100000 --cpu-quota 1000 "$pkg_gateway" >/dev/null
  # partly_downloaded đạt khi Agent đã ghi ít nhất 1 MB của tệp chính. Tệp tải dở tên ".<tên>.part"; cột 3 của "tar -tv"
  # là cỡ tệp.
  partly_downloaded() {
    local size
    size="$(downloaded_file "${pkg_downloads[2]}" .edr-agent.msi.part | tar -tvf - 2>/dev/null | awk '{ print $3 }')"
    ((${size:-0} >= 1000000))
  }
  download_start "${pkg_downloads[2]}" || true
  check "Agent đang tải dở gói 100 MB" eventually 60 partly_downloaded
  docker kill "$pkg_gateway" >/dev/null # SIGKILL: không kịp đóng kết nối hay gửi hết phần đang gửi.
  docker update --cpu-quota -1 "$pkg_gateway" >/dev/null
  "${compose[@]}" start agent-gateway
  resumed="$(download_end "${pkg_downloads[2]}" || true)"
  # downloaded bằng đúng cỡ gói: phần đã có trước lúc Gateway chết không phải tải lại.
  check "Gateway bị giết giữa lúc tải: Agent tải tiếp phần còn lại (${resumed%%$'\n'*})" \
    grep -qE " downloaded=$pkg_bytes resumed=[1-9][0-9]* " <<<"$resumed"
  check "tệp ghép từ hai lần tải đúng mã băm" test "${resumed##*$'\n'}" = "$pkg_sha"
  check "mọi service sẵn sàng lại sau ca giết Gateway" wait_ready

  echo "Nâng cấp Agent từ trang Nhóm (LLD 06.21 mục 18, ca 9, 11, 12 và 19)"
  # KT-05 chạy 1.0.0 (mặc định của agent-sim) và lên $pkg_version, gói 100 MB vừa nhập. Nhóm riêng, để không Máy nào khác
  # của lab bị nâng cấp.
  admin_login
  check "đăng nhập lại để đặt phiên bản đích" test -n "$csrf"
  # Lab từng khôi phục database bằng bản chưa biết khoá, hay lần smoke trước dừng giữa chừng, thì đang khoá sẵn và không
  # Máy nào nâng được.
  check "mở khoá nâng cấp nếu lab đang khoá sẵn" unlock_upgrades
  up_state="smoke-nang-cap-$pkg_time"
  pkg_downloads+=("$project-$up_state") # Container giữ phiên của Agent cũng được dọn khi thoát giữa chừng.
  up_group="$(api_send "$jar" "$csrf" POST /agent-groups "{\"name\":\"$up_state\"}" | jq -r '.group_id // empty' || true)"
  up_token="$("${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group "$up_state" --max-uses 1 --ttl 10m || true)"
  # up_sim như sim, trên tệp trạng thái của Máy này. Các lệnh trừ upgrade-state chỉ chạy khi Agent không giữ phiên.
  up_sim() { sim_state="/var/lib/edr-agent-sim/$up_state.db" sim "$@"; }
  up_agent="$(up_sim enroll -e EDR_AGENT_SIM_ENROLL_TOKEN="$up_token" || true)"
  up_agent="${up_agent#enrolled agent_id=}"
  up_machine="$(psql_as agent_management_migration "$EDR_AGENT_MANAGEMENT_DB_MIGRATION_PASSWORD" edr_agent_management \
    "SELECT machine_id FROM agent WHERE agent_id = '$up_agent'" || true)"
  # up_page in giá trị của biểu thức jq $1 trên chi tiết Máy, như trang Máy nhận.
  up_page() { console_curl -b "$jar" "$console_base/api/v1/machines/$up_machine" | jq -r "$1"; }
  # up_page_is đạt khi giá trị đó là $2.
  up_page_is() { test "$(up_page "$1")" = "$2"; }
  # save_target lưu thiết đặt phiên bản đích $2 (JSON) cho nhóm đang ở phiên bản policy $1. Đạt khi server nhận.
  save_target() {
    test "$(api_status "$jar" "$csrf" PUT "/agent-groups/$up_group/policy" \
      "{\"expected_version\":$1,\"agent_version\":$2,\"dry_run\":false,\"confirmed_losses\":null}")" = 200
  }
  # target_json in thiết đặt "chạy đúng phiên bản $1".
  target_json() { printf '{"mode":"version","version":"%s","locked":false}' "$1"; }
  # up_disk in giá trị của biểu thức jq $1 trên ngăn chương trình và việc dở trong volume của Máy. $v là phiên bản đích.
  up_disk() { up_sim upgrade-state | jq -r --arg v "$pkg_version" "$1"; }
  # downloaded_past đạt khi Máy đã giữ nhiều hơn $1 byte của gói.
  downloaded_past() {
    local size
    size="$(up_disk '.downloads[$v] // 0')"
    ((${size:-0} > $1))
  }

  # Update Service báo gói mới cho Agent Management theo nhịp; trước lúc đó server từ chối phiên bản này.
  check "đặt $pkg_version làm phiên bản Agent của nhóm" eventually 90 save_target 0 "$(target_json "$pkg_version")"
  check "trang Máy: Đang chờ" up_page_is .upgrade.state waiting
  # Sau bước trên, vì lệnh kt05 không nhận policy: phiên của nó làm trang Máy ghi "Agent chưa hỗ trợ" tới khi lệnh session
  # mở phiên.
  check "KT-05 chạy 1.0.0, gửi ba sự kiện đầu" \
    test "$(up_sim kt05 || true)" = "kt05 agent_id=$up_agent batches=1 acked=3 acked_seq=3"

  # Hãm CPU của Gateway như ca trên, chặt gấp đôi để kịp đứt hai lần giữa lúc tải.
  docker update --cpu-period 200000 --cpu-quota 1000 "$pkg_gateway" >/dev/null
  # Bản mới ở trong phiên đủ lâu mới được chốt. Mặc định 10 phút như Agent thật; ở đây 20 giây, để ca này không dài thêm 10 phút.
  agent_up "$up_state" -e EDR_AGENT_SIM_TRIAL_PERIOD=20s
  check "Agent đang tải dở bản mới" eventually 60 downloaded_past 1000000
  docker network disconnect "${project}_backend" "$project-$up_state" || true # Agent đã tắt thì các kiểm ở dưới nói rõ hơn.
  up_held="$(up_disk '.downloads[$v] // 0' || true)"
  docker network connect "${project}_backend" "$project-$up_state" || true
  # Kết nối cũ có thể đã chết mà không đầu nào biết; Agent chịu im lặng 30 giây rồi nối lại.
  check "đứt mạng rồi có lại: Agent tải tiếp (đã có ${up_held:-0} byte)" eventually 120 downloaded_past "${up_held:-0}"
  docker kill "$pkg_gateway" >/dev/null
  # Đọc lúc Gateway đang chết, nên trạng thái không thể đổi giữa chừng.
  check "trang Máy: Đang tải" up_page_is .upgrade.state downloading
  docker update --cpu-period 100000 --cpu-quota -1 "$pkg_gateway" >/dev/null
  "${compose[@]}" start agent-gateway
  check "Gateway bị giết giữa lúc tải: Agent tự lên $pkg_version, trang Máy: Đã lên" \
    eventually 120 up_page_is '.upgrade.state + " " + .agent_version' "on_target $pkg_version"
  up_log="$(docker logs "$project-$up_state" 2>/dev/null || true)"
  # "Chờ khởi động lại" chỉ kéo dài khoảng 0,2 giây trên trang Máy, đọc lặp thì lúc thấy lúc không. Server ghi trạng thái đó
  # rồi mới trả lời proceed (06.21 mục 7.2), nên dòng Agent in ra là bằng chứng; test tích hợp đọc trang Máy đúng lúc này.
  check "server ghi Chờ khởi động lại rồi mới cho Agent cài" \
    grep -q "^upgrade version=$pkg_version state=restarting failure=none answer=proceed " <<<"$up_log"
  # Lượt tải cuối chỉ tải phần còn thiếu. Agent đã kiểm mã băm của cả tệp trước khi cài.
  up_download="$(grep '^upgrade-download ' <<<"$up_log" | tail -n 1 || true)"
  up_fetched="$(sed -nE 's/.* downloaded=([0-9]+) resumed=[1-9][0-9]* err=""$/\1/p' <<<"$up_download")"
  check "sau hai lần đứt, Agent chỉ tải phần còn thiếu (${up_download:-không có lượt tải nào})" \
    test "${up_fetched:-$pkg_bytes}" -lt "$pkg_bytes"
  # up_settled đạt khi Máy đang chạy bản $pkg_version đã chốt, và không giữ lại gói đã cài.
  up_settled() { test "$(up_disk '[.version, .on_trial, (.downloads | length)] | join(" ")')" = "$pkg_version false 0"; }
  check "Máy chốt ngăn mới và xoá gói đã cài" eventually 60 up_settled

  # small_package đóng, ký và nhập một gói Agent phiên bản $1 có tệp chính 1 MB. Phần còn lại là các tệp đi kèm, đã có trong
  # $pkg_dir. Hỏng ở bước nào thì kiểm của bước đó báo.
  small_package() {
    local version="$1"; shift
    rm -f "$pkg_dir/goi.edrpkg"
    head -c 1000000 /dev/urandom >"$pkg_dir/edr-agent.msi"
    "${compose[@]}" run --rm -T --no-deps -u "$(id -u):$(id -g)" -v "$pkg_dir:/work" package-tool build --kind agent \
      --version "$version" --min-server 0.6.0 --key /keys/agent.key --out goi.edrpkg edr-agent.msi "$@" >/dev/null 2>&1 || true
    upload="$(jq -cn --argjson size "$(stat -c %s "$pkg_dir/goi.edrpkg" 2>/dev/null || echo 0)" '{file_name: "goi.edrpkg", size_bytes: $size}' |
      upload_api POST "" -H 'Content-Type: application/json' --data-binary @- || true)"
    upload_id="$(jq -r '.upload.id // empty' <<<"$upload" 2>/dev/null || true)"
    check "gửi gói $version (${upload_id:-$upload})" upload_parts 0 1 # 1 MB nằm gọn trong một phần.
    eventually 60 upload_settled || true
    check "server nhận gói $version" test "$(upload_state || true)" = "done"
  }

  # Ca 12: một gói đúng chữ ký số, nhưng tệp trong kho bị tráo sau khi server đã nhận.
  bad_version="1.$((pkg_time / 86400)).$((pkg_time % 86400 + 1))"
  small_package "$bad_version"
  head -c 1000000 /dev/urandom >"$pkg_dir/edr-agent.msi" # Cùng cỡ, khác nội dung.
  chmod 644 "$pkg_dir/edr-agent.msi"                     # Gateway phải đọc được, nếu không thì lỗi là lỗi khác.
  check "tráo tệp chính của $bad_version trong kho" \
    docker cp "$pkg_dir/edr-agent.msi" "$(container_id update-service):/srv/edr/packages/agent/$bad_version/edr-agent.msi"
  check "đặt $bad_version làm phiên bản Agent của nhóm" eventually 90 save_target 1 "$(target_json "$bad_version")"
  check "Agent từ chối gói bị tráo, trang Máy ghi Lỗi kèm lý do" eventually 90 up_page_is \
    '[.upgrade.state, .upgrade.reason, .agent_version] | join(" ")' "failed package_invalid $pkg_version"
  check "bản đang chạy còn nguyên" up_settled

  # Ca 19: gói crash là một bản ký đúng mà chương trình tắt ngay mỗi lần khởi động, với mã thoát 3. Container không tự bật lại,
  # nên script bật lại nó như Windows bật lại dịch vụ. Sau ba lần tắt, lần bật thứ tư chạy bản cũ.
  crash_version="1.$((pkg_time / 86400)).$((pkg_time % 86400 + 2))"
  echo '{"behavior":"crash"}' >"$pkg_dir/behavior.json"
  small_package "$crash_version" behavior.json
  # up_died đạt khi container của Máy đã dừng với mã 3. Dừng vì lý do khác thì mã khác, và kiểm này đỏ.
  up_died() { test "$(docker inspect --format '{{.State.Status}} {{.State.ExitCode}}' "$project-$up_state")" = "exited 3"; }
  # up_failed_since đạt khi từ giờ $1 Agent đã nói với server rằng bản crash không chạy được. Agent xét lại đích mỗi lần khởi
  # động, nên dòng này còn cho biết nó đã xét xong mà không cài lại.
  up_failed_since() {
    docker logs --since "$1" "$project-$up_state" 2>/dev/null |
      grep "^upgrade version=$crash_version state=failed failure=start " >/dev/null
  }
  # up_rolled_back đạt khi Máy chạy lại bản $pkg_version đã chốt và nhớ bản crash đã lỗi.
  up_rolled_back() {
    test "$(up_disk "[.version, .on_trial, any(.failed[]; .version == \"$crash_version\")] | join(\" \")")" = "$pkg_version false true"
  }
  check "đặt $crash_version làm phiên bản Agent của nhóm" eventually 90 save_target 2 "$(target_json "$crash_version")"
  check "bản $crash_version tắt ngay lần chạy đầu" eventually 90 up_died
  for up_start in 2 3; do
    docker start "$project-$up_state" >/dev/null || true
    check "bật lại, bản $crash_version tắt lần thứ $up_start" eventually 30 up_died
  done
  docker start "$project-$up_state" >/dev/null || true
  check "lần bật thứ tư chạy bản cũ, trang Máy ghi Lỗi kèm lý do" eventually 60 up_page_is \
    '[.upgrade.state, .upgrade.reason, .agent_version] | join(" ")' "failed start_failed $pkg_version"
  check "bản cũ đã chốt lại và nhớ bản lỗi" up_rolled_back
  up_restarted="$(date -u +%Y-%m-%dT%H:%M:%S.%NZ)"
  docker restart --time 20 "$project-$up_state" >/dev/null || true
  check "khởi động lại Agent: bản cũ vẫn nhớ và báo lại bản lỗi" eventually 60 up_failed_since "$up_restarted"
  check "Agent chỉ tải $crash_version một lần" test "$(docker logs "$project-$up_state" 2>/dev/null |
    grep -c "^upgrade version=$crash_version state=downloading .* answer=proceed " || true)" = 1

  check "đặt lại $pkg_version: Máy đã ở đúng phiên bản" save_target 3 "$(target_json "$pkg_version")"
  check "trang Máy hết ghi Lỗi" eventually 60 up_page_is .upgrade.state on_target
  # Bỏ đích, để hai gói không còn nhóm nào dùng và xoá được ở cuối bài.
  check "nhóm thôi đặt phiên bản đích" save_target 4 '{"mode":"inherit","version":null,"locked":false}'
  check "trang Máy không còn nói về nâng cấp" up_page_is .upgrade null
  # package_gone bấm Xoá gói Agent phiên bản $1; đạt khi trang Gói cập nhật không còn nó.
  package_gone() {
    local id
    id="$(packages_page | jq -r --arg v "$1" '.packages[] | select(.kind == "agent" and .version == $v) | .id')" || return 1
    test -n "$id" || return 0
    console_curl -o /dev/null -b "$jar" -H "X-CSRF-Token: $csrf" -X DELETE "$console_base/api/v1/packages/$id"
    return 1
  }
  check "xoá gói bị tráo" eventually 60 package_gone "$bad_version"
  check "xoá gói crash" eventually 60 package_gone "$crash_version"
  agent_down "$up_state"

  # Danh tính, hàng đợi gửi và mốc đã nhận đi cùng Máy qua lần nâng cấp và lần quay về: vẫn bản cài đó, và ba sự kiện mới mang
  # số 4 tới 6. Hàng đợi bị tạo lại thì số bắt đầu lại từ 1.
  check "KT-05 vẫn là bản cài cũ và gửi tiếp từ sự kiện thứ tư" \
    test "$(up_sim kt05 || true)" = "kt05 agent_id=$up_agent batches=1 acked=3 acked_seq=6"
  check "Máy có đúng một bản cài" up_page_is '.installations | length' 1
  check "đủ sáu sự kiện, không mất, không trùng" eventually 60 norm_seqs_are "$up_agent" "1 2 3 4 5 6"
  admin_logout >/dev/null
  check "mọi service sẵn sàng lại sau ca nâng cấp" wait_ready

  echo "Phát hành bộ nhận diện mã độc (LLD 06.20 mục 35)"
  # Hai bản cỡ nhỏ, phát hành lần lượt. Lab chưa chọn nhóm thử nên bản nào cũng ra thẳng mọi Máy, sau tối đa 5 giây chờ ngẫu
  # nhiên. Máy của ca nâng cấp ở trên nhận cả hai. Hai gói ở lại kho: bản đang phát hành và bản trước không xoá được, bản cũ
  # hơn của những lần smoke trước thì Update Service tự xoá sau một giờ.
  admin_login
  check "đăng nhập lại để phát hành bộ nhận diện" test -n "$csrf"
  content_first="1.$((pkg_time / 86400)).$((pkg_time % 86400))"
  content_second="1.$((pkg_time / 86400)).$((pkg_time % 86400 + 1))"
  echo '{"behavior":"ok"}' >"$pkg_dir/behavior.json" # Công cụ quét giả nạp gói này bình thường.
  head -c 1000000 /dev/urandom >"$pkg_dir/base.dat"  # Giống nhau ở hai bản, nên bản sau không phải tải lại.
  # content_import đóng, ký và nhập bản bộ nhận diện $1; nội dung của tệp khác nhau giữa hai bản là số của chính bản đó.
  content_import() {
    rm -f "$pkg_dir/goi.edrpkg"
    echo "$1" >"$pkg_dir/new.dat"
    "${compose[@]}" run --rm -T --no-deps -u "$(id -u):$(id -g)" -v "$pkg_dir:/work" package-tool \
      build --kind content --version "$1" --min-server 0.6.0 --key /keys/content.key --out goi.edrpkg \
      behavior.json base.dat new.dat >/dev/null 2>&1 || return 1
    upload="$(jq -cn --argjson size "$(stat -c %s "$pkg_dir/goi.edrpkg")" '{file_name: "goi.edrpkg", size_bytes: $size}' |
      upload_api POST "" -H 'Content-Type: application/json' --data-binary @- || true)"
    upload_id="$(jq -r '.upload.id // empty' <<<"$upload" 2>/dev/null || true)"
    upload_parts 0 1 || return 1 # Khoảng 1 MB nằm gọn trong một phần.
    eventually 60 upload_settled || true
    test "$(upload_state || true)" = "done"
  }
  # content_page in giá trị của biểu thức jq $1 trên tình hình phát hành, như trang Gói cập nhật nhận.
  content_page() { console_curl -b "$jar" "$console_base/api/v1/content-rollout" | jq -r "$1"; }
  # content_press bấm một nút phát hành: $1 = "release" hay "release-now", $2 = phiên bản, $3 = biểu thức jq thêm trường vào thân.
  # Đạt khi server nhận. Server chỉ nhận sau khi Update Service đã báo gói cho Agent Management, nên gọi qua eventually.
  content_press() {
    local body
    body="$(jq -cn --arg v "$2" --argjson revision "$(content_page .revision)" "{version: \$v, revision: \$revision} $3")"
    test "$(api_status "$jar" "$csrf" POST "/content-rollout/$1" "$body")" = 200
  }
  # content_shows đạt khi trang Máy ghi Máy đang dùng đúng bản $1.
  content_shows() { up_page_is '.content.state + " " + .content.version' "current $1"; }

  check "nhập bộ nhận diện $content_first" content_import "$content_first"
  agent_up "$up_state"
  check "bấm Phát hành ngay $content_first" eventually 90 content_press release-now "$content_first" '+ {reason: "kiểm thử khói của lab"}'
  check "Máy tải, được phép rồi nạp $content_first; trang Máy ghi Đang dùng" eventually 120 content_shows "$content_first"
  check "nhập bộ nhận diện $content_second" content_import "$content_second"
  check "bấm Phát hành $content_second" eventually 90 content_press release "$content_second" ''
  check "Máy lên $content_second" eventually 120 content_shows "$content_second"
  content_log="$(docker logs "$project-$up_state" 2>/dev/null || true)"
  check "bản sau chỉ tải tệp đã đổi" grep -q "^content-download version=$content_second files=1 " <<<"$content_log"
  check "Máy giữ $content_first để tự quay về" \
    test "$(up_sim content-state | jq -r '[.loaded, .previous] | join(" ")' || true)" = "$content_second $content_first"
  check "trang Gói cập nhật ghi bản đang phát hành, bản trước và số Máy đã nạp" \
    test "$(content_page '[.released.version, .previous.version, (.released.loaded >= 1 | tostring)] | join(" ")' || true)" = \
    "$content_second $content_first true"
  agent_down "$up_state"
  admin_logout >/dev/null
  rm -rf "$pkg_dir"
  trap - EXIT
fi

echo "Chỉ công bố cổng agent và cổng Web Console (không cổng kho dữ liệu hay RPC nội bộ nào)"
# docker port in mỗi cổng đã công bố một dòng "8443/tcp -> 0.0.0.0:8443";
# gom tên service và cổng trong container của mọi dòng như vậy.
published="$(for svc in $("${compose[@]}" ps --services); do
  docker port "$(container_id "$svc")" | sed -E "s|^([0-9]+/[a-z]+) -> .*|$svc \1|"
done | sort -u | paste -sd, -)"
check "chỉ cổng agent và cổng HTTPS của Web Console được công bố (${published:-không có})" \
  test "$published" = "agent-gateway 8443/tcp,api-gateway 8443/tcp"

echo "Dữ liệu còn sau khi dựng lại lab"
# Ghi một dấu vào mỗi kho (database, topic, bảng riêng của smoke), hạ toàn
# bộ container (giữ volume), dựng lại, rồi đọc lại dấu.
marker="smoke-$(date +%s)"
for store in "${stores[@]}"; do
  "mark_$store" "$marker"
done
"${compose[@]}" down
"${compose[@]}" up -d --wait --wait-timeout 180
for store in "${stores[@]}"; do
  check "dấu $marker còn trong $store" "verify_$store" "$marker"
done
if [[ -n "${pkg_version:-}" ]]; then # Chỉ có khi đã nhập được gói ở trên.
  check "gói đã nhập còn trong kho sau khi dựng lại, Agent tải được" download_whole "${pkg_downloads[0]}"
fi
# Mỗi migration ghi đúng một dòng vào goose_db_version; chạy lại thì có dòng
# trùng. Mỗi dòng của vòng: thư mục code, role, biến mật khẩu, database.
# Vòng đọc từ fd 3 vì "compose exec" trong psql_as đọc stdin và sẽ nuốt các
# dòng còn lại nếu chúng nằm ở stdin.
while read -r pkg role pw_var db <&3; do
  migrations="$(find "$root/internal/$pkg/migrations" -name '*.sql' | wc -l)"
  check "migration của $pkg không chạy lại (đúng $migrations phiên bản)" \
    test "$(psql_as "$role" "${!pw_var}" "$db" "SELECT count(*) FROM goose_db_version WHERE version_id > 0")" = "$migrations"
done 3<<'EOS'
agentmanagement agent_management_migration EDR_AGENT_MANAGEMENT_DB_MIGRATION_PASSWORD edr_agent_management
agentgateway agent_gateway_migration EDR_AGENT_GATEWAY_DB_MIGRATION_PASSWORD edr_agent_gateway
identityaccess identity_access_migration EDR_IDENTITY_ACCESS_DB_MIGRATION_PASSWORD edr_identity_access
dlq dlq_migration EDR_DLQ_DB_MIGRATION_PASSWORD edr_dlq
eventsearch event_search_migration EDR_EVENT_SEARCH_DB_MIGRATION_PASSWORD edr_event_search
alertmanagement alert_management_migration EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD edr_alert_management
detectionengine detection_engine_migration EDR_DETECTION_ENGINE_DB_MIGRATION_PASSWORD edr_detection_engine
integrationservice integration_service_migration EDR_INTEGRATION_SERVICE_DB_MIGRATION_PASSWORD edr_integration_service
updateservice update_service_migration EDR_UPDATE_SERVICE_DB_MIGRATION_PASSWORD edr_update_service
EOS
check "mọi service sẵn sàng sau khi dựng lại (CA và chứng chỉ Gateway còn)" wait_ready
check "agent giả lập vẫn là agent $agent_id sau khi dựng lại" \
  test "$(sim enroll || true)" = "reused agent_id=$agent_id"
# Mốc còn trong database của Agent Management và hàng đợi của agent giả lập
# còn trong volume: lần KT-05 thứ hai gửi tiếp từ số 4.
check "KT-05 sau khi dựng lại gửi tiếp từ số 4, nhận Ack tới 6" \
  test "$(sim kt05 || true)" = "kt05 agent_id=$agent_id batches=1 acked=3 acked_seq=6"
# Envelope của lô đầu còn qua dựng lại (volume redpanda-data), thêm đúng
# envelope của lô 4–6, không gửi lại 1–3.
check "agent.events.raw có đúng hai envelope key $agent_id sau khi dựng lại" \
  test "$(raw_records "$agent_id")" = 2
# Consumer group ổn định (normcontract.ConsumerGroup): sau khi dựng lại, Event
# normalize đọc tiếp từ offset đã commit, chỉ chuẩn hoá lô 4–6. Đọc lại từ đầu
# thì 1–3 xuất hiện hai lần.
check "Event normalize chỉ thêm 4–6 sau khi dựng lại, không xử lý lại 1–3" \
  eventually 60 norm_seqs_are "$agent_id" "1 2 3 4 5 6"
# Consumer group ổn định của Event sink (sinkcontract.ConsumerGroup): chỉ ghi
# 4–6; ghi lại 1–3 thì kho có bản sao vật lý của 1–3.
check "Event sink chỉ ghi thêm 4–6 sau khi dựng lại, không ghi lại 1–3" \
  eventually 60 store_seqs_are "$agent_id" "1 2 3 4 5 6"
# Alert Management đọc tiếp từ vị trí đã lưu, không cộng lại bản tin cũ, và mọi
# bản ghi trên topic alert của lab đều đọc được.
if [[ -n "${smoke_user:-}" ]]; then
  check "cảnh báo khoá tạm vẫn có số lần 1 sau khi dựng lại" locked_alert_counts "$smoke_user" 1
fi
# Detection engine đọc tiếp từ mốc đã lưu: dựng lại không làm bản tin nào gửi lần hai.
check "cảnh báo certutil vẫn có một bản tin số lần 3 sau khi dựng lại" certutil_once "$certutil_first"
check "Alert Management không có bản ghi cảnh báo hỏng" \
  test "$("${compose[@]}" exec -T alert-management /app/edr-alert-management rejects list)" = "total=0"
check "migration kho sự kiện không chạy lại (đúng $ch_migrations phiên bản)" \
  test "$(event_store_migrations)" = "$ch_migrations"
for store in "${stores[@]}"; do
  "unmark_$store"
done

echo "Khôi phục PostgreSQL có kế hoạch (ticket 13 Phase 2)"
# Quy trình của scripts/lab-restore.sh (06.1 Q50; ADR 0011): sao lưu lúc mốc
# 6, gửi thêm 7–9, khôi phục bản sao. Lệnh phục hồi chạy khi bốn dịch vụ còn
# dừng, lập khoảng chặn 7–9 (mốc trong bản sao + 1 tới số lớn nhất kho thấy)
# rồi mới mở lại dịch vụ. Đối soát đủ bằng chứng thì gỡ chặn.
# restore_tool chạy lệnh phục hồi của Agent Management (service một lần
# agent-management-restore) với các đối số $@, trần 180 giây; in cả stderr.
restore_tool() { timeout 180 "${compose[@]}" run --rm -T agent-management-restore "$@" 2>&1; }
# holds_of in các khoảng chặn của Agent $1 dạng "luồng:đầu-cuối", mỗi khoảng
# một dòng theo thứ tự lập, đọc thẳng bảng agent_receive_hold.
holds_of() {
  psql_as postgres "$EDR_POSTGRES_PASSWORD" edr_agent_management \
    "SELECT stream || ':' || first_seq || '-' || last_seq FROM agent_receive_hold WHERE agent_id = '$1' ORDER BY hold_id"
}
# prom_has đạt khi truy vấn PromQL $1 trên Prometheus lab trả ít nhất một
# chuỗi. Job agent-management giữ hai số đo phạm vi chặn (06.1 Q50 bước 5);
# Prometheus scrape 15 giây một lần nên ca dùng hàm này chờ bằng eventually.
# Truy vấn được mã hoá "=", ">", "<", "{", "}" và dấu nháy kép để đi được
# trong query string.
prom_has() {
  local query="${1//=/%3D}"
  query="${query//>/%3E}"
  query="${query//</%3C}"
  query="${query//\{/%7B}"
  query="${query//\}/%7D}"
  query="${query//\"/%22}"
  grep -q '"result":\[{' <<<"$("${compose[@]}" exec -T prometheus \
    wget -qO- "http://127.0.0.1:9090/api/v1/query?query=$query" 2>/dev/null)"
}
check "Prometheus scrape số đo xuất tệp của Event Search" eventually 60 prom_has edr_event_export_stored_bytes
# "up" do chính Prometheus sinh ra cho mỗi đích: bằng 1 khi lần thu gần nhất
# thành công. Đây là bằng chứng Prometheus gọi được cổng quản trị của
# Integration Service (LLD 06.22 mục 13) trước khi service có số đo riêng.
check "Prometheus thu được số đo của Integration Service" \
  eventually 60 prom_has 'up{job="integration-service"}==1'
check "Prometheus thu được chỗ trống của kho gói cập nhật" eventually 60 prom_has 'edr_update_store_free_bytes>0'
backup_dir="$(mktemp -d)"
# Bản dump chứa toàn bộ database Agent Management của lab làm việc: xoá cả khi
# set -e thoát giữa chừng (review trục D, P2). Bỏ trap sau khi đã tự xoá.
trap 'rm -rf "$backup_dir"' EXIT
backup="$backup_dir/edr_agent_management.dump"
if [[ -n "${files_agent:-}" ]]; then
  # Lệnh khôi phục còn Chờ gửi lúc sao lưu, rồi Agent làm xong sau đó (LLD 9.4 mục 11).
  admin_login
  report_command="$(restore_file "$jar" "$csrf" "$files_agent" "$report" || true)"
  check "lệnh khôi phục cho Máy đang tắt ở Chờ gửi" command_is "$jar" "${report_command:-khong-co}" '.state == "pending" and .kind == "restore"'
  # Vòng đời quanh bản sao (LLD 9.7 mục 11): mã của KT-12 có trong bản sao, mã của KT-32 thì không, KT-31 được cấp lại bí mật
  # và KT-09 bị huỷ đăng ký sau bản sao.
  rotate_machine="$(life_machine "$rotate_agent" || true)" late_machine="$(life_machine "$late_agent" || true)" peer_machine="$(life_machine "$peer_agent" || true)"
  trap 'rm -rf "$backup_dir"; docker rm -f "$project-$life_group-KT-12" "$project-$life_group-KT-31" "$project-$life_group-KT-32" >/dev/null 2>&1' EXIT
  life_up KT-12
  life_up KT-31
  life_up KT-32
  for pair in "$leave_machine $again_agent KT-12" "$rotate_machine $rotate_agent KT-31" "$late_machine $late_agent KT-32"; do
    read -r pair_machine pair_agent pair_name <<<"$pair"
    check "$pair_name đã lưu bí mật trước khi sao lưu" eventually 60 installation_is "$jar" "$pair_machine" "$pair_agent" '.uninstall.code_availability == "available"'
  done
  known_code="$(uninstall_code "$jar" "$csrf" "$leave_machine" "$again_agent" "mã có trong bản sao" || true)"
fi
check "sao lưu database Agent Management lúc mốc 6" "$root/scripts/lab-restore.sh" backup "$backup" "${compose[@]}"
check "KT-05 gửi tiếp 7–9 sau khi sao lưu" \
  test "$(sim kt05 || true)" = "kt05 agent_id=$agent_id batches=1 acked=3 acked_seq=9"
check "Event sink ghi 7–9 vào kho trước khi khôi phục" \
  eventually 60 store_seqs_are "$agent_id" "1 2 3 4 5 6 7 8 9"
if [[ -n "${schedule_agent:-}" ]]; then # Chỉ có khi luồng Administrator ở trên đã chạy.
  # Sau bản sao: đổi lịch của nhóm, tạo thêm một nhóm rồi chuyển Máy sang đó. Khôi phục phải đưa
  # cả ba về như cũ, và Agent đang giữ policy mới hơn phải nhận lại bản cũ (LLD 9.3 mục 27.3).
  # agent_schedule_is đạt khi bản policy Agent áp gần nhất là policy đích đang lưu của nhóm $1:
  # đọc từ chính Agent, vì báo cáo trong bản sao có thể nói đúng mà Agent đã đổi.
  agent_schedule_is() {
    local target
    target="$(psql_as postgres "$EDR_POSTGRES_PASSWORD" edr_agent_management "SELECT encode(digest, 'hex') FROM agent_group_policy_target WHERE group_id = '$1'")"
    test -n "$target" -a "$target" = \
      "$(docker logs "$project-$schedule_state" 2>/dev/null | sed -nE 's/^policy section=scan_schedule digest=([0-9a-f]+) result=applied .*/\1/p' | tail -1)"
  }
  # Agent này sống qua nhiều bước: script thoát giữa chừng thì gỡ nó, không để lại trong lab.
  trap 'rm -rf "$backup_dir"; docker rm -f "$project-$schedule_state" "$project-$files_state" "$project-$peer_state" \
    "$project-$life_group-KT-12" "$project-$life_group-KT-31" "$project-$life_group-KT-32" >/dev/null 2>&1' EXIT
  agent_up "$files_state" -e EDR_AGENT_SIM_HOSTNAME=KT-05
  check "Máy bật lại thì nhận ngoại lệ rồi khôi phục tệp đang chờ" eventually 90 command_is "$jar" "${report_command:-khong-co}" '.state == "succeeded"'
  tax_command="$(restore_file "$jar" "$csrf" "$files_agent" "$tax" || true)"
  check "khôi phục thêm một tệp sau khi sao lưu" eventually 60 command_is "$jar" "${tax_command:-khong-co}" '.state == "succeeded"'
  check "khu cách ly của KT-05 trống" eventually 60 quarantined_are "$jar" "$files_agent" ""
  agent_up "$schedule_state"
  check "đổi lịch của nhóm sau khi sao lưu" test "$(save_schedule "$jar" "$csrf" "$schedule_group" 1 \
    '{"mode":"full","days":[7],"time":"02:00"}')" = 200
  check "Agent đang giữ phiên nhận lịch mới" eventually 60 agent_schedule_is "$schedule_group"
  later_group="$(api_send "$jar" "$csrf" POST /agent-groups "{\"name\":\"$schedule_state-sau\"}" | jq -r '.group_id // empty' || true)"
  moved="$(api_send "$jar" "$csrf" POST /machines/move "{\"target_group_id\":\"$later_group\",
    \"machines\":[{\"agent_id\":\"$schedule_agent\",\"from_group_id\":\"$schedule_group\"}]}" | jq -r '.items[0].result // empty' || true)"
  check "chuyển Máy sang nhóm tạo sau bản sao (${moved:-không có kết quả})" test "$moved" = moved
  check "Agent nhận policy trống của nhóm mới" eventually 60 agent_schedule_is "$later_group"
  check "gỡ KT-12 bằng mã có trong bản sao" grep -q '^uninstalled .* report=' <<<"$(sim_uninstall "$life_group-KT-12" "$known_code" || true)"
  late_code="$(uninstall_code "$jar" "$csrf" "$late_machine" "$late_agent" "mã cấp sau bản sao" || true)"
  check "gỡ KT-32 bằng mã cấp sau bản sao" grep -q '^uninstalled .* report=' <<<"$(sim_uninstall "$life_group-KT-32" "$late_code" || true)"
  agent_down "$life_group-KT-12"
  agent_down "$life_group-KT-32"
  # Mã còn trong bản sao và mã không còn đều là mã đúng ở lần nhận đầu tiên.
  check "server nhận cả hai tin gỡ, mã đều đúng" eventually 60 installation_is "$jar" "$leave_machine" "$again_agent" '.uninstall.verdict == "valid"'
  check "KT-32 cũng vậy" eventually 60 installation_is "$jar" "$late_machine" "$late_agent" '.uninstall.verdict == "valid"'
  lifecycle_send "$jar" "$csrf" "$rotate_machine" "$rotate_agent" uninstall-secret/rotate "cấp lại sau bản sao" >/dev/null
  check "KT-31 nhận bí mật mới sau bản sao" eventually 90 installation_is "$jar" "$rotate_machine" "$rotate_agent" '.uninstall.rotation == null'
  check "KT-31 đã bỏ bí mật có trong bản sao" eventually 60 state_is KT-31 '.secret_versions | length == 1'
  agent_down "$life_group-KT-31"
  check "huỷ đăng ký KT-09 đang tắt, sau bản sao" test "$(lifecycle_send "$jar" "$csrf" "$peer_machine" "$peer_agent" unenroll "huỷ sau bản sao" | jq -r .existing)" = false
fi
check "role phục hồi không đọc được hồ sơ Agent" fails_with 'permission denied' \
  psql_as agent_management_restore "$EDR_AGENT_MANAGEMENT_DB_RESTORE_PASSWORD" edr_agent_management "SELECT hostname FROM agent LIMIT 1"
check "lệnh lập phạm vi từ chối khi Agent Management đang chạy" fails_with 'agent_management_runtime' \
  restore_tool restore
restored="$(EDR_RESTORE_COMMANDS=cancel "$root/scripts/lab-restore.sh" restore "$backup" "${compose[@]}" 2>&1 || true)"
check "khôi phục dừng bốn dịch vụ, lập phạm vi chặn rồi mới mở lại" \
  grep -q '✔ đã khởi động lại agent-gateway agent-management event-search detection-engine' <<<"$restored"
check "khôi phục báo việc nâng cấp Agent đang khoá" grep -q 'Việc nâng cấp Agent đang khoá' <<<"$restored"
restore_line="$(grep -o 'receive-hold restore .*' <<<"$restored" || true)"
check "khoảng chặn của agent $agent_id là TELEMETRY 7–9 (${restore_line:-không có kết quả})" \
  test "$(holds_of "$agent_id")" = "1:7-9"
check "mọi service sẵn sàng sau khi khôi phục" wait_ready
if [[ -n "${waiting_command:-}" ]]; then # Chỉ có khi luồng Administrator ở trên đã chạy.
  check "khôi phục với cancel huỷ lệnh đang chờ, lý do khôi phục" \
    test "$(psql_as postgres "$EDR_POSTGRES_PASSWORD" edr_agent_management \
      "SELECT state || ':' || cancel_reason FROM agent_command WHERE command_id = '$waiting_command'")" = cancelled:database_restored
fi
if [[ -n "${schedule_agent:-}" ]]; then
  # Khôi phục khoá mọi việc nâng cấp Agent cho tới khi một Administrator xem lại rồi mở (LLD 06.21 mục 10.1).
  check "trang Gói cập nhật báo đang khoá sau khi khôi phục" test -n "$(upgrade_lock || true)"
  check "mở khoá nâng cấp sau khi khôi phục" unlock_upgrades
  check "trang Gói cập nhật hết báo khoá" test -z "$(upgrade_lock || echo "không đọc được")"
  check "sau khi khôi phục: nhóm mới biến mất, Máy về nhóm cũ, lịch về phiên bản 1" \
    test "$(psql_as postgres "$EDR_POSTGRES_PASSWORD" edr_agent_management "SELECT a.group_id || ':' || g.policy_version || ':' ||
      (SELECT count(*) FROM agent_group WHERE group_id = '$later_group') FROM agent a JOIN agent_group g USING (group_id) WHERE a.agent_id = '$schedule_agent'")" = \
    "$schedule_group:1:0"
  check "Agent về policy của bản sao" eventually 120 agent_schedule_is "$schedule_group"
  check "Máy hiện đã áp dụng sau khi khôi phục" eventually 30 machine_policy_is "$jar" "$schedule_agent" applied
  # Bản sao có ngoại lệ của hai tệp đầu, không có của tệp khôi phục sau đó. Lệnh giữa bị cancel huỷ, nhưng
  # kết quả đọc lại nói Agent đã làm xong, nên ngoại lệ của nó sống lại.
  check "lệnh Agent đã làm xong về lại Xong dù bị cancel" eventually 120 command_is "$jar" "${report_command:-khong-co}" '.state == "succeeded"'
  check "ngoại lệ có trong bản sao còn, ngoại lệ tạo sau thì mất" eventually 90 exceptions_are "$jar" "$files_agent" "baocao.dll|hoadon.dll"
  check "Agent về danh sách ngoại lệ của bản sao" eventually 120 machine_policy_is "$jar" "$files_agent" applied
  after_scan="$(scan_one "$jar" "$csrf" "$files_agent" || true)"
  check "quét lại KT-05 sau khi khôi phục" eventually 60 command_is "$jar" "${after_scan:-khong-co}" '.state == "succeeded"'
  check "chỉ tệp mất ngoại lệ bị cách ly lại" eventually 60 quarantined_are "$jar" "$files_agent" "$tax"
  check "tệp có ngoại lệ sống lại từ kết quả lệnh còn nguyên" on_disk "$files_state" "$report"
  check "tệp có ngoại lệ trong bản sao còn nguyên" on_disk "$files_state" "$dll"
  agent_down "$files_state"
  agent_down "$schedule_state"
  # Tin gỡ được đọc lại từ topic. Mã mất hồ sơ thì chỉ là chưa đối chiếu được, không phải mức Cao, và không có cảnh báo thứ hai.
  check "KT-12 tự về Đã gỡ, mã trong bản sao vẫn đối chiếu được" eventually 120 installation_is "$jar" "$leave_machine" "$again_agent" \
    '.lifecycle == "uninstalled" and .uninstall.verdict == "valid"'
  check "KT-32 tự về Đã gỡ, mã mất hồ sơ là chưa đối chiếu được" eventually 60 installation_is "$jar" "$late_machine" "$late_agent" \
    '.lifecycle == "uninstalled" and .uninstall.verdict == "unverified"'
  # Server lùi về bí mật mà KT-31 đã xoá: trang nói trước là mã có thể sai, Agent nối vào thì báo mất, cấp lại lần nữa là xong.
  check "trang báo KT-31 chưa nối lại từ lúc khôi phục" installation_is "$jar" "$rotate_machine" "$rotate_agent" '.uninstall.secret_doubtful_since != null'
  life_up KT-31
  check "KT-31 nối lại và báo mất bí mật" eventually 90 installation_is "$jar" "$rotate_machine" "$rotate_agent" '.uninstall.code_availability == "lost"'
  lifecycle_send "$jar" "$csrf" "$rotate_machine" "$rotate_agent" uninstall-secret/rotate "database vừa khôi phục" >/dev/null
  check "cấp lại lần nữa thì lấy được mã" eventually 90 installation_is "$jar" "$rotate_machine" "$rotate_agent" \
    '.uninstall.rotation == null and .uninstall.code_availability == "available"'
  rotated_code="$(uninstall_code "$jar" "$csrf" "$rotate_machine" "$rotate_agent" "thử sau khi khôi phục" || true)"
  check "mã theo bí mật mới gỡ được KT-31" grep -qE '^uninstalled .* report=(acked|session-ended)$' <<<"$(sim_uninstall "$life_group-KT-31" "$rotated_code" || true)"
  agent_down "$life_group-KT-31"
  # Bốn Máy của nhóm đã gỡ: KT-30, KT-12, KT-32, KT-31. Tin đọc lại mà thành cảnh báo mới thì số lần là 5 trở lên, hoặc KT-32 có
  # thêm cảnh báo "chưa đối chiếu được mã".
  check "đọc lại tin gỡ không sinh cảnh báo thứ hai" eventually 60 life_alerts_are "$late_agent" "Agent đã gỡ bằng mã:2:4"
  # Lần huỷ đăng ký sau bản sao đã mất theo database: KT-09 nối lại được cho tới khi có người huỷ lại, như bảng việc phải làm lại.
  check "KT-09 trở lại Đang hoạt động" installation_is "$jar" "$peer_machine" "$peer_agent" '.lifecycle == "active" and .unenrollment == null'
  agent_up "$peer_state" -e EDR_AGENT_SIM_HOSTNAME=KT-09
  check "KT-09 nối lại được" eventually 60 machine_policy_is "$jar" "$peer_agent" applied
  check "huỷ đăng ký KT-09 lần nữa" test "$(lifecycle_send "$jar" "$csrf" "$peer_machine" "$peer_agent" unenroll "làm lại sau khôi phục" | jq -r .existing)" = false
  peer_ended() { install_state "$peer_state" | jq -e '.state == "unenrolled" and .has_key == false' >/dev/null; }
  check "KT-09 nghe UNENROLLED và xoá khoá" eventually 60 peer_ended
  agent_down "$peer_state"
  # Huỷ trước rồi mới gỡ (LLD 9.7 Đ3): mã vẫn gỡ được, nhưng Agent không còn chứng chỉ để báo và server không tự suy ra.
  peer_code="$(uninstall_code "$jar" "$csrf" "$peer_machine" "$peer_agent" "gỡ sau khi huỷ" || true)"
  check "mã của bản cài đã huỷ vẫn gỡ được KT-09, không báo về" \
    test "$(sim_uninstall "$peer_state" "$peer_code" || true)" = "uninstalled agent_id=$peer_agent report=no-certificate"
  check "trang KT-09 vẫn là Đã huỷ đăng ký, chưa có xác nhận đã gỡ" installation_is "$jar" "$peer_machine" "$peer_agent" \
    '.lifecycle == "unenrolled" and .uninstall.uninstalled_at == null'
  trap 'rm -rf "$backup_dir"' EXIT
  rm -f "$jar"
fi
# Agent báo mốc 9 còn bản sao có 6: Hello ghi khoảng loại 3 và nhận mốc 9,
# không gỡ chặn; lô 10–12 không giao khoảng chặn nên nhận bình thường.
check "KT-05 sau khi khôi phục nhận Ack tới 12 (10–12 không giao khoảng chặn)" \
  test "$(sim kt05 || true)" = "kt05 agent_id=$agent_id batches=1 acked=3 acked_seq=12"
check "mở phiên không gỡ chặn" test "$(holds_of "$agent_id")" = "1:7-9"
# Mọi Máy gửi sự kiện sau lúc sao lưu đều có khoảng chặn: Máy vừa kiểm ở trên, và Máy có tệp khôi phục khi
# luồng Administrator đã chạy.
held_ranges="$(psql_as postgres "$EDR_POSTGRES_PASSWORD" edr_agent_management 'SELECT count(*) FROM agent_receive_hold')"
check "Prometheus thấy đúng $held_ranges khoảng đang chặn" \
  eventually 60 prom_has "edr_agent_management_receive_holds==$held_ranges"
check "Prometheus thấy tuổi của khoảng lâu nhất" \
  prom_has 'edr_agent_management_receive_hold_oldest_age_seconds>0'
reconciled="$(restore_tool reconcile --agent "$agent_id" || true)"
reconcile_line="$(grep -o 'receive-hold reconcile .*' <<<"$reconciled" || true)"
check "đối soát gỡ 7–9 khi topic nguồn và kho khớp (${reconcile_line:-không có kết quả})" \
  grep -q 'receive-hold reconcile agents=1 released=3 pending=0 kept=0 failed=0' <<<"$reconciled"
check "agent $agent_id không còn khoảng chặn" test -z "$(holds_of "$agent_id")"
# Phần còn lại là của Máy có tệp khôi phục: sự kiện cách ly, khôi phục và bản kê cũng phải gỡ được chặn.
reconciled="$(restore_tool reconcile || true)"
reconcile_line="$(grep -o 'receive-hold reconcile .*' <<<"$reconciled" || true)"
check "đối soát gỡ hết khoảng của các Máy khác (${reconcile_line:-không có kết quả})" \
  grep -q 'receive-hold reconcile .* kept=0 failed=0' <<<"$reconciled"
check "Prometheus thấy số bản ghi cảnh báo hỏng là 0" \
  eventually 60 prom_has 'edr_alert_rejects_waiting==0'
check "Prometheus thấy mốc đọc an toàn không chậm quá 30 giây" \
  eventually 60 prom_has 'edr_detection_horizon_lag_seconds<30'
check "Prometheus thấy luật đang chạy không trễ quá 30 giây" \
  eventually 60 prom_has 'edr_detection_scan_lag_seconds<30'
check "Prometheus thấy không có bản tin cảnh báo nào chờ gửi" \
  eventually 60 prom_has 'edr_detection_outbox_waiting==0'
check "Prometheus thấy không còn khoảng chặn" \
  eventually 60 prom_has 'edr_agent_management_receive_holds==0'
rm -rf "$backup_dir"
trap - EXIT

# Sau mọi bước còn cần gói, trước bước thu hồi chứng chỉ của Agent đang dùng để tải.
if [[ -n "${pkg_version:-}" ]]; then
  echo "Xoá gói vừa nhập (LLD 06.20 mục 15, ca 19 và 29)"
  admin_login
  check "đăng nhập lại để xoá gói" test -n "$csrf"
  # pkg_row in dòng của gói vừa nhập ở trang Gói cập nhật; rỗng khi gói không còn trong kho.
  pkg_row() { packages_page | jq -c --arg v "$pkg_version" '.packages[] | select(.kind == "agent" and .version == $v)'; }
  # pkg_gone đạt khi trang đọc được mà không còn dòng đó. Trang lỗi thì jq thoát khác 0, không tính là đã xoá.
  # Phải xét cả loại gói: bộ nhận diện của ca phát hành ở trên trùng số phiên bản này và còn nằm trong kho.
  pkg_gone() { packages_page | jq -e --arg v "$pkg_version" '.packages | all(.kind != "agent" or .version != $v)'; }
  # pkg_catalogued đạt khi danh mục của Agent Management có đúng $1 dòng của phiên bản đó.
  pkg_catalogued() {
    test "$(psql_as agent_management_runtime "$EDR_AGENT_MANAGEMENT_DB_RUNTIME_PASSWORD" edr_agent_management \
      "SELECT count(*) FROM package_catalog WHERE kind = 'agent' AND version = '$pkg_version'")" = "$1"
  }
  # pkg_remove bấm Xoá như trang Gói cập nhật và in mã HTTP. API Gateway chờ kết quả tối đa 8 giây.
  pkg_remove() {
    console_curl -o /dev/null -w '%{http_code}' -b "$jar" -H "X-CSRF-Token: $csrf" -X DELETE "$console_base/api/v1/packages/$pkg_id"
  }
  # pkg_files_left in mọi thứ còn trong kho mà thuộc gói đó, hoặc nằm ở .trash. docker cp đọc được volume của container
  # không có shell. Đọc kho lỗi thì in một dòng, để không bị hiểu là đã sạch.
  pkg_files_left() {
    local listing
    listing="$(docker cp "$(container_id update-service):/srv/edr/packages" - | tar -tf -)" || { echo "không đọc được kho"; return; }
    grep -E "/agent/$pkg_version(/|$)|/\.trash/." <<<"$listing" || true
  }
  pkg_clean() { test -z "$(pkg_files_left)"; }
  pkg_id="$(pkg_row | jq -r .id || true)"
  check "gói vừa nhập còn trên trang (${pkg_id:-không thấy})" test -n "$pkg_id"
  check "danh mục của Agent Management có gói đó" eventually 90 pkg_catalogued 1
  check "Prometheus thấy Update Service báo danh mục đều đặn" \
    eventually 60 prom_has 'edr_update_sync_age_seconds{receiver="agent_management"}<120'
  # Ca 19: không có câu trả lời thì gói đứng ở "Đang xoá", và tự xoá nốt khi Agent Management chạy lại.
  "${compose[@]}" stop agent-management
  removed="$(pkg_remove || true)"
  check "Agent Management dừng: bấm Xoá trả 202 (${removed:-không có phản hồi})" test "$removed" = 202
  check "gói đang xoá, còn đủ trong kho" test "$(pkg_row | jq -r .state || true)" = removing -a -n "$(pkg_files_left)"
  "${compose[@]}" start agent-management
  check "Agent Management chạy lại: gói tự xoá nốt" eventually 90 pkg_gone
  check "bấm Xoá gói đã xoá trả 404" test "$(pkg_remove || true)" = 404
  # Dòng của gói mất trước, ngay sau đó server mới xoá 100 MB khỏi đĩa.
  check "không còn tệp nào của gói trên đĩa, kể cả ở .trash" eventually 30 pkg_clean
  check "danh mục của Agent Management không còn gói đó" eventually 90 pkg_catalogued 0
  check "mọi service sẵn sàng lại sau ca dừng Agent Management" wait_ready
  check "Agent không tải được gói đã xoá (404)" \
    grep -q "không có gói này trên Gateway" <<<"$(sim_err fetch-package -e EDR_AGENT_SIM_PACKAGE_VERSION="$pkg_version")"
  admin_logout >/dev/null
fi

echo "Thu hồi chứng chỉ"
# Admin thu hồi bằng lệnh con của Agent Management. Phiên mới bị từ chối ngay
# (Agent Management kiểm trong OpenSession), không phải chờ Gateway hỏi lại
# danh sách thu hồi.
revoked="$("${compose[@]}" exec -T agent-management /app/edr-agent-management cert revoke --agent-id "$agent_id" || true)"
check "cert revoke thu hồi chứng chỉ của agent $agent_id (${revoked:-không có kết quả})" \
  grep -q "^revoked serial=[0-9a-f]* agent_id=$agent_id " <<<"$revoked"
check "KT-05 sau khi thu hồi nhận SessionClosed CERT_REVOKED" \
  grep -q "CERT_REVOKED" <<<"$(sim_err kt05)"
check "lần chạy sau agent giả lập dừng ngay, không nối lại" \
  grep -q "đã bị thu hồi" <<<"$(sim_err fetch-package -e EDR_AGENT_SIM_PACKAGE_VERSION="${pkg_version:-1.0.0}")"

echo
echo "Smoke chạy $((SECONDS - started)) giây."
smoke_note "smoke chạy hết, $failed kiểm không đạt"
if ((failed > 0)); then
  echo "$failed kiểm tra KHÔNG đạt"
  exit 1
fi
echo "Mọi kiểm tra smoke đều đạt."
