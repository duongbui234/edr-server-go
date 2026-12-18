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
failed=0

# check in kết quả của một kiểm tra. $1 = mô tả, phần còn lại = lệnh;
# lệnh thoát 0 là đạt.
check() {
  local desc="$1"; shift
  if "$@" >/dev/null 2>&1; then
    echo "  ✔ $desc"
  else
    echo "  ✘ $desc"
    failed=$((failed + 1))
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

# container_id in ID container của service $1 trong lab.
container_id() { "${compose[@]}" ps -q "$1"; }

# health in trạng thái healthcheck Docker của service $1 (healthy, unhealthy…).
health() { docker inspect --format '{{.State.Health.Status}}' "$(container_id "$1")"; }

# redpanda_rpk chạy rpk (client của Redpanda) trong container redpanda;
# tham số chuyển nguyên cho rpk, ví dụ "topic create edr-smoke".
redpanda_rpk() { "${compose[@]}" exec -T redpanda rpk "$@"; }

# clickhouse_sql_as chạy một câu SQL trên ClickHouse trong container
# clickhouse. $1 = user, $2 = mật khẩu, $3 = câu SQL. Mật khẩu đi qua biến
# môi trường (clickhouse-client đọc CLICKHOUSE_PASSWORD), không qua tham số
# dòng lệnh để không lộ trong danh sách tiến trình.
clickhouse_sql_as() {
  "${compose[@]}" exec -T -e CLICKHOUSE_PASSWORD="$2" clickhouse \
    clickhouse-client --user "$1" -q "$3"
}
# clickhouse_sql chạy câu SQL $1 bằng user quản trị của lab (EDR_CLICKHOUSE_USER
# và EDR_CLICKHOUSE_PASSWORD trong .env).
clickhouse_sql() { clickhouse_sql_as "$EDR_CLICKHOUSE_USER" "$EDR_CLICKHOUSE_PASSWORD" "$1"; }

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
  test "$(timeout 30 "${compose[@]}" exec -T redpanda rpk topic consume edr-smoke --offset start --num 1 --format '%v\n')" = "$1"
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
    "${compose[@]}" exec -T agent-gateway /app/edr-agent-gateway healthcheck >/dev/null 2>&1; do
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
# Profile tools không chạy khi up. Build trước để log build không lẫn vào kết quả Enroll.
"${compose[@]}" build agent-sim
"${compose[@]}" up -d --build --wait --wait-timeout 180

echo "Service"
check "mọi service sẵn sàng trong 60 giây sau khi dựng" wait_ready
check "agent-management /readyz đạt (gồm ping database riêng)" \
  "${compose[@]}" exec -T agent-management /app/edr-agent-management healthcheck
check "agent-gateway /readyz đạt (gồm gọi được Agent Management)" \
  "${compose[@]}" exec -T agent-gateway /app/edr-agent-gateway healthcheck

echo "Kho dữ liệu (việc 0.2)"
for svc in redpanda clickhouse vector; do
  check "$svc khoẻ theo healthcheck" test "$(health "$svc")" = healthy
done
# Cam kết ghi bền của 06.1 ("Trình tự ghi lô" bước 3); redpanda-config đặt.
check "Redpanda tắt write caching mặc định" \
  test "$(redpanda_rpk cluster config get write_caching_default)" = '"false"'
check "Redpanda không tự tạo topic" \
  test "$(redpanda_rpk cluster config get auto_create_topics_enabled)" = false
check "ClickHouse nhận truy vấn của $EDR_CLICKHOUSE_USER bằng mật khẩu trong .env" \
  test "$(clickhouse_sql "SELECT 1")" = 1
check "ClickHouse từ chối $EDR_CLICKHOUSE_USER sai mật khẩu" \
  fails_with "$ch_auth_failed" clickhouse_sql_as "$EDR_CLICKHOUSE_USER" "sai-$EDR_CLICKHOUSE_PASSWORD" "SELECT 1"
check "ClickHouse không còn user default không mật khẩu" \
  fails_with "$ch_auth_failed" clickhouse_sql_as default "" "SELECT 1"

# Kho chỉ nằm trong mạng data. Dò từ một container tạm trên từng mạng, dùng
# image Redpanda có sẵn (có curl): trên backend (nơi service và agent giả lập
# chạy) không gọi được kho, trên data thì gọi được (đối chứng, để biết lần
# dò đầu thất bại vì cô lập chứ không vì curl hỏng).
# probe chạy curl tới URL $2 từ mạng $1 của lab; đạt khi trả HTTP 2xx.
probe() {
  docker run --rm --network "edr-lab_$1" --entrypoint curl redpandadata/redpanda:v26.3.1 \
    -sf --max-time 5 -o /dev/null "$2"
}
for target in redpanda:9644/v1/status/ready clickhouse:8123/ping; do
  check "từ mạng data gọi được http://$target (đối chứng)" probe data "http://$target"
  check "từ mạng backend KHÔNG gọi được http://$target" fails probe backend "http://$target"
done
# Pandaproxy (8082) và Schema Registry (8081) của Redpanda tắt hẳn: cùng
# mạng data, cùng container dò như lần đối chứng ở trên mà không gọi được.
check "Redpanda không chạy Pandaproxy (8082)" fails probe data http://redpanda:8082/topics
check "Redpanda không chạy Schema Registry (8081)" fails probe data http://redpanda:8081/subjects

echo "Khoá CA"
# mounts in đích của các volume container đang mount, mỗi dòng một volume.
mounts() { docker inspect --format '{{range .Mounts}}{{.Name}}{{"\n"}}{{end}}' "$(container_id "$1")"; }
check "agent-management mount volume khoá CA" grep -qx edr-lab_ca-key <(mounts agent-management)
check "agent-gateway KHÔNG mount volume khoá CA" fails grep -qx edr-lab_ca-key <(mounts agent-gateway)

# Agent giả lập dùng tệp trạng thái riêng cho mỗi lần smoke, để lần chạy
# trước (volume còn giữ) không làm lần này thành "dùng lại".
sim_state="/var/lib/edr-agent-sim/smoke-$(date +%s).db"
# sim chạy agent giả lập trên mạng Compose. $1 = lệnh con (enroll, kt05),
# phần còn lại = biến môi trường thêm (-e …).
sim() {
  local cmd="$1"; shift
  "${compose[@]}" run --rm -T -e EDR_AGENT_SIM_STATE_FILE="$sim_state" "$@" agent-sim "$cmd" 2>/dev/null
}
# gateway_cursor đọc mốc telemetry Gateway lưu cho agent $1. stream = 1 là
# STREAM_TELEMETRY của enum Stream trong proto/edr/lab/uplink/v1 (06.1);
# script không import được hằng Go nên ghi số kèm nguồn ở đây.
gateway_cursor() {
  psql_as agent_gateway "$EDR_AGENT_GATEWAY_DB_PASSWORD" edr_agent_gateway \
    "SELECT acked_seq FROM agent_receive_cursor WHERE agent_id = '$1' AND stream = 1"
}
echo "Agent giả lập"
token="$("${compose[@]}" exec -T agent-management /app/edr-agent-management token create --group smoke --max-uses 1 --ttl 10m)"
if ! first="$(sim enroll -e EDR_AGENT_SIM_ENROLL_TOKEN="$token")"; then
  echo "  ✘ Lệnh Enroll của agent giả lập thất bại" >&2
  exit 1
fi
# Chỉ dùng UUID đã kiểm tra cho truy vấn mốc và lệnh thu hồi ở các bước sau.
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
check "Gateway lưu mốc 3 cho agent $agent_id" \
  test "$(gateway_cursor "$agent_id")" = 3

echo "Tải gói trên cùng cổng"
# Gói lab Compose mount chỉ đọc vào Gateway; agent giả lập in sha256 của tệp
# đã tải, so với băm của chính tệp đó trên máy.
pkg_sha="$(sha256sum "$root/deploy/compose/packages/agent/0.0.0-lab/edr-agent-lab.bin" | cut -d' ' -f1)"
fetched="$(sim fetch-package || true)"
check "agent giả lập tải gói lab qua GET /pkg/… đúng băm (${fetched:-không có kết quả})" \
  test "${fetched##*sha256=}" = "$pkg_sha"
# -k: chỉ kiểm Gateway từ chối, không gửi gì nhạy cảm; chứng chỉ Gateway cấp
# cho tên trong mạng Compose nên không khớp 127.0.0.1.
check "tải gói không chứng chỉ từ máy chủ bị từ chối 401" \
  test "$(curl -sk -o /dev/null -w '%{http_code}' https://127.0.0.1:8443/pkg/agent/0.0.0-lab/edr-agent-lab.bin)" = 401

echo "Cô lập dữ liệu giữa các service"
check "agent_management kết nối được database của mình" \
  psql_as agent_management "$EDR_AGENT_MANAGEMENT_DB_PASSWORD" edr_agent_management "SELECT 1"
check "agent_gateway kết nối được database của mình" \
  psql_as agent_gateway "$EDR_AGENT_GATEWAY_DB_PASSWORD" edr_agent_gateway "SELECT 1"
check "agent_gateway KHÔNG vào được database của Agent Management" \
  fails_with "$pg_connect_denied" psql_as agent_gateway "$EDR_AGENT_GATEWAY_DB_PASSWORD" edr_agent_management "SELECT 1"
check "agent_management KHÔNG vào được database của Agent Gateway" \
  fails_with "$pg_connect_denied" psql_as agent_management "$EDR_AGENT_MANAGEMENT_DB_PASSWORD" edr_agent_gateway "SELECT 1"

echo "Chỉ công bố cổng agent ra ngoài máy (không cổng kho dữ liệu hay quản trị nào)"
# docker port in mỗi cổng đã công bố một dòng "8443/tcp -> 0.0.0.0:8443";
# gom tên service và cổng trong container của mọi dòng như vậy.
published="$(for svc in $("${compose[@]}" ps --services); do
  docker port "$(container_id "$svc")" | sed -E "s|^([0-9]+/[a-z]+) -> .*|$svc \1|"
done | sort -u | paste -sd, -)"
check "chỉ agent-gateway 8443/tcp được công bố (${published:-không có})" \
  test "$published" = "agent-gateway 8443/tcp"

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
# Mỗi migration ghi đúng một dòng vào goose_db_version; chạy lại thì có dòng
# trùng. Mỗi dòng của vòng: thư mục code, role, biến mật khẩu, database.
# Vòng đọc từ fd 3 vì "compose exec" trong psql_as đọc stdin và sẽ nuốt các
# dòng còn lại nếu chúng nằm ở stdin.
while read -r pkg role pw_var db <&3; do
  migrations="$(find "$root/internal/$pkg/migrations" -name '*.sql' | wc -l)"
  check "migration của $pkg không chạy lại (đúng $migrations phiên bản)" \
    test "$(psql_as "$role" "${!pw_var}" "$db" "SELECT count(*) FROM goose_db_version WHERE version_id > 0")" = "$migrations"
done 3<<'EOS'
agentmanagement agent_management EDR_AGENT_MANAGEMENT_DB_PASSWORD edr_agent_management
agentgateway agent_gateway EDR_AGENT_GATEWAY_DB_PASSWORD edr_agent_gateway
EOS
check "mọi service sẵn sàng sau khi dựng lại (CA và chứng chỉ Gateway còn)" wait_ready
check "agent giả lập vẫn là agent $agent_id sau khi dựng lại" \
  test "$(sim enroll || true)" = "reused agent_id=$agent_id"
# Mốc còn trong database của Gateway và hàng đợi của agent giả lập còn trong
# volume: lần KT-05 thứ hai gửi tiếp từ số 4.
check "KT-05 sau khi dựng lại gửi tiếp từ số 4, nhận Ack tới 6" \
  test "$(sim kt05 || true)" = "kt05 agent_id=$agent_id batches=1 acked=3 acked_seq=6"
for store in "${stores[@]}"; do
  "unmark_$store"
done

echo "Thu hồi chứng chỉ"
# Admin thu hồi bằng lệnh con của Agent Management. Phiên mới bị từ chối ngay
# (Agent Management kiểm trong OpenSession), không phải chờ Gateway hỏi lại
# danh sách thu hồi.
revoked="$("${compose[@]}" exec -T agent-management /app/edr-agent-management cert revoke --agent-id "$agent_id" || true)"
check "cert revoke thu hồi chứng chỉ của agent $agent_id (${revoked:-không có kết quả})" \
  grep -q "^revoked serial=[0-9a-f]* agent_id=$agent_id " <<<"$revoked"
# sim_err chạy agent giả lập và chỉ giữ stderr, nơi lệnh in lỗi.
sim_err() {
  { "${compose[@]}" run --rm -T -e EDR_AGENT_SIM_STATE_FILE="$sim_state" agent-sim "$1" >/dev/null || true; } 2>&1
}
check "KT-05 sau khi thu hồi nhận SessionClosed CERT_REVOKED" \
  grep -q "CERT_REVOKED" <<<"$(sim_err kt05)"
check "lần chạy sau agent giả lập dừng ngay, không nối lại" \
  grep -q "đã bị thu hồi" <<<"$(sim_err fetch-package)"

echo
echo "Smoke chạy $((SECONDS - started)) giây."
if ((failed > 0)); then
  echo "$failed kiểm tra KHÔNG đạt"
  exit 1
fi
echo "Mọi kiểm tra smoke đều đạt."
