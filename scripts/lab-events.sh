#!/usr/bin/env bash
# make lab-events: nghiệm thu luồng sự kiện của mốc 2A và 2B (ticket 14 và 20
# Phase 2, kế hoạch "Nghiệm thu Phase 2" và bảng case mục 4).
#
# Phần 1 chạy trên một project Compose tạm (seam 1 của spec: Agent giả lập
# vào, API Gateway HTTPS ra) với cổng riêng, rồi dọn đúng project đó; lab làm
# việc edr-lab không bị đụng tới. Các ca:
#   1. KT-05 dải 1–50 với mất Ack ở 44: HelloResult 44, Agent chỉ gửi 45–50;
#      chín sự kiện 42–50 qua nửa đêm UTC, đúng ba lần đăng nhập sai, ID theo
#      công thức 06.4 mục 2, phân trang khi trùng giờ.
#   2. Phát lại qua nửa đêm UTC: lùi offset Event normalize; vẫn chín sự kiện,
#      giữ giờ nhận và ID, kho có bản sao vật lý.
#   3. Phục hồi kho: ClickHouse dừng trong khi Agent gửi, mở lại thì đủ 50 ID,
#      mỗi ID một lần.
#   4. Q15 nhánh Event sink (ticket 21): ClickHouse từ chối một bản ghi, log có
#      toạ độ, lùi offset thì ID đó tra cứu thấy đúng một lần qua HTTPS.
#   5. Hàng đợi đã nghỉ sau khôi phục ảnh đĩa (mốc 43 và 30) khi Máy đã đổi
#      nhóm: QUEUE_EPOCH_RETIRED, không ghi gì cho A, 44 chỉ ở nhóm gốc.
#   6. Khôi phục PostgreSQL (Q50) còn bằng chứng: chặn 44, gửi lại nhận
#      RETRY_LATER, không ai thấy 44; đối soát rồi gửi bù 44–50 qua hai nhóm.
#   7. Khôi phục về epoch cũ (Q49): B báo 500 và B báo 0.
#   8. Thiếu bằng chứng: 44 vẫn bị chặn qua khởi động lại, Prometheus thấy.
#   9. Mốc 2B: một cảnh báo tại máy (ALERT) và ba bản ghi lịch sử bảo vệ (SCAN)
#      tra cứu được qua HTTPS theo loại, hạn 90 ngày tính từ giờ nhận đầu,
#      phát lại agent.scan không nhân đôi ID và giữ giờ nhận.
#  10. Cảnh báo (Phase 3, LLD 06.19 mục 13 ca 1, 3 và 5): đăng nhập sai năm lần thì
#      Alert Management có cảnh báo "Tài khoản quản trị bị khoá tạm". Khôi phục
#      PostgreSQL về trước một cảnh báo thì cảnh báo đó xuất hiện lại, một lần có
#      dừng dịch vụ và một lần quên dừng.
#  11. Luật đếm (Phase 3, LLD 06.16 mục 13 ca 6): ba lần đăng nhập sai của kịch bản
#      KT-05 với luật "từ 3 lần" thành đúng một bản tin và một cảnh báo số lần 3.
#  12. Quét bù (Phase 3, LLD 06.16 mục 7): luật tạm dừng trong lúc có đăng nhập
#      sai, chạy lại rồi chọn quét bù thì cảnh báo của đoạn đó vẫn tới.
#  13. Sự kiện gốc của cảnh báo (Phase 3, LLD 06.19 mục 6.4): đặt hạn lưu
#      telemetry 150 giây, sự kiện mẫu "đọc được" rồi thành "đã quá hạn lưu".
#      Ca này đổi hạn lưu của cả kho nên phải đứng cuối, sau ca 14.
#  14. Khôi phục PostgreSQL khi có lệnh quét (Phase 4, LLD 9.3 mục 10.3), một lần
#      keep và một lần cancel: lệnh Agent đã quét về Xong và không quét lại, lệnh
#      đang chờ được giữ hoặc huỷ, lệnh mới chạy được. Thiếu lựa chọn, bản sao bị
#      cụt hoặc của dịch vụ khác thì dịch vụ không bị dừng.
#  15. Thời gian tới Agent (Phase 4, Q32): 200 lệnh cho Agent đang online, p95 không
#      quá 5 giây; mất thông báo trên agent.downlink thì không quá 90 giây. Dừng Alert
#      Management, Vector và ClickHouse thì vẫn quét được; dừng Agent Management thì
#      trang Lệnh báo lỗi tạm thời.
# Các ca nhóm dùng fixture giới hạn nhóm của Identity & Access (06.23 việc mở 10).
#
# Phần 2 chạy các test tích hợp đặt tên trên Redpanda, Vector, ClickHouse ghim
# (seam 2 và 3) cho những lỗi cần điều khiển thời điểm mà lab Compose không
# tạo được: mất phản hồi commit, Gateway dừng sau khi broker xác nhận, DLQ,
# Q15 cả hai nhánh, TTL lịch sử bảo vệ. EDR_LAB_EVENTS_GO_TESTS=0 bỏ phần này;
# make check và CI đặt như vậy, vì "make test" ở đó đã chạy chính các test này.
#
# Biến môi trường:
#   EDR_EVENTS_LAB_PROJECT  tên project Compose tạm (edr-events-<pid>). Project
#                           này bị xoá cả volume khi script kết thúc, nên tên
#                           trùng lab làm việc (COMPOSE_PROJECT_NAME, mặc định
#                           edr-lab) bị từ chối.
#   EDR_EVENTS_LAB_PORT     cổng HTTPS của API Gateway trên 127.0.0.1 (16443).
#
# Mỗi kiểm tra in ✔ hoặc ✘; có ✘ thì thoát mã 1 và in log của project.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
# Project và cổng riêng: override bên dưới bỏ cổng 8443 của Agent Gateway và
# chỉ mở API Gateway ở 127.0.0.1:$port, nên không đụng dữ liệu hay cổng của
# lab làm việc edr-lab. Mạng ingress của compose.yaml dùng dải IP cố định, nên
# vẫn phải dừng lab đang chạy trước (make check dừng bằng lab-down).
# Đổi EDR_EVENTS_LAB_PORT khi cổng mặc định đã có tiến trình khác giữ.
project="${EDR_EVENTS_LAB_PROJECT:-edr-events-$$}"
# cleanup xoá cả volume của project: tên trùng lab làm việc sẽ xoá dữ liệu
# của nó, nên dừng trước khi đụng Docker (review trục D, P1).
if [[ "$project" == "${COMPOSE_PROJECT_NAME:-edr-lab}" || "$project" == edr-lab ]]; then
  echo "EDR_EVENTS_LAB_PROJECT=$project trùng lab làm việc; chọn tên project khác" >&2
  rmdir "$tmp"
  exit 2
fi
port="${EDR_EVENTS_LAB_PORT:-16443}"
base="https://127.0.0.1:$port"
lab_api="$base" # Cho lib-lab-commands.sh.
env_file="$tmp/deploy/compose/.env"
override="$tmp/override.yaml"
sim_log="$tmp/sim.log"
compose=(docker compose -p "$project" --env-file "$env_file" -f "$root/deploy/compose/compose.yaml" -f "$override")
failed=0
failures=() # Mô tả các kiểm tra hỏng, để cleanup in lại ở cuối log.
died_at=""  # Dòng và câu lệnh lỗi gần nhất, cho trường hợp "set -e" dừng script ngoài một kiểm tra.
started=$SECONDS
# ERR ghi lại chỗ lỗi; -E để bẫy chạy cả trong hàm. BASH_COMMAND là câu lệnh chưa thay biến, nên không lộ token hay mật khẩu.
set -E
trap 'died_at="dòng $LINENO: $BASH_COMMAND"' ERR

# cleanup dọn đúng project tạm, kể cả container one-off của compose run và
# volume agent-sim-data mà "down -v" bỏ sót. Lỗi thì in log trước khi dọn.
cleanup() {
  local status=$?
  if [[ -f "$override" && -f "$env_file" ]]; then
    if ((status != 0)); then
      "${compose[@]}" logs --tail 80 --no-color >&2 || true
      [[ -f "$sim_log" ]] && tail -n 40 "$sim_log" >&2
      # In sau mọi log: trang CI và công cụ đọc log chỉ cho xem phần đuôi, mà đuôi là log container ở trên.
      if ((${#failures[@]})); then
        printf 'Kiểm tra hỏng:\n' >&2
        printf '  ✘ %s\n' "${failures[@]}" >&2
      else
        echo "Không kiểm tra nào hỏng; script dừng vì một lệnh lỗi ($died_at)" >&2
      fi
    fi
    local -a oneoffs=()
    mapfile -t oneoffs < <(docker ps -aq --filter "label=com.docker.compose.project=$project" \
      --filter "label=com.docker.compose.oneoff=True")
    if ((${#oneoffs[@]})); then
      docker rm -f "${oneoffs[@]}" >/dev/null 2>&1 || true
    fi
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
    failures+=("$desc")
  fi
}

# require như check nhưng dừng cả bài khi không đạt: các bước sau cần kết quả này.
require() {
  local desc="$1"; shift
  if ! "$@" >/dev/null 2>&1; then
    echo "  ✘ $desc (dừng: các ca sau phụ thuộc bước này)"
    failures+=("$desc (dừng)")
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

# same đạt khi hai chuỗi $1 và $2 bằng nhau (dùng trong check, eventually).
same() { [[ "$1" == "$2" ]]; }

# psql_super chạy câu SQL $2 trên database $1 bằng superuser của lab: chỉ
# dùng cho bước dựng tình huống mà sản phẩm không có API (đổi nhóm Máy, fixture
# phạm vi nhóm, gây lỗi ghi kiểm toán).
psql_super() {
  "${compose[@]}" exec -T -e PGPASSWORD="$EDR_POSTGRES_PASSWORD" postgres \
    psql -h 127.0.0.1 -U postgres -d "$1" -v ON_ERROR_STOP=1 -tAc "$2"
}

# shellcheck source=scripts/lib-lab-commands.sh
source "$root/scripts/lib-lab-commands.sh"

# redpanda_rpk chạy rpk bằng danh tính cấp quyền của lab qua TLS và SCRAM.
redpanda_rpk() {
  timeout 60 "${compose[@]}" exec -T -e RPK_USER=edr_provision -e RPK_PASS="$EDR_KAFKA_PROVISION_PASSWORD" \
    -e RPK_SASL_MECHANISM=SCRAM-SHA-256 -e RPK_TLS_CA=/etc/edr/store-tls/ca.crt \
    -e RPK_ADMIN_TLS_CA=/etc/edr/store-tls/ca.crt -e RPK_ADMIN_HOSTS=127.0.0.1:9644 \
    -e RPK_BROKERS=redpanda:9092 -e RPK_GLOBALS_COMMAND_TIMEOUT=30s redpanda rpk "$@"
}

# topic_offsets in offset các envelope key $2 (agent_id) trên topic $1 (một
# partition trong lab), đọc từ đầu tới offset cuối lúc gọi.
topic_offsets() {
  redpanda_rpk topic consume "$1" --offset :end --format '%k %o\n' | awk -v key="$2" '$1 == key { print $2 }'
}

# raw_offsets in offset các envelope của Agent $1 trên agent.events.raw
# (telemetry và cảnh báo tại máy).
raw_offsets() { topic_offsets agent.events.raw "$1"; }

# clickhouse_sql chạy câu SQL $1 bằng tài khoản quản trị của lab.
clickhouse_sql() {
  "${compose[@]}" exec -T -e CLICKHOUSE_PASSWORD="$EDR_CLICKHOUSE_PASSWORD" clickhouse \
    clickhouse-client --host 127.0.0.1 --user "$EDR_CLICKHOUSE_USER" -q "$1"
}

# store_rows in số dòng vật lý (kể cả bản sao) của Agent $1 trong kho.
store_rows() { clickhouse_sql "SELECT count() FROM edr.events WHERE agent_id = '$1'"; }

# prom_has đạt khi truy vấn PromQL $1 trên Prometheus lab trả ít nhất một chuỗi.
prom_has() {
  local query="${1//=/%3D}"
  query="${query//>/%3E}"
  grep -q '"result":\[{' <<<"$("${compose[@]}" exec -T prometheus \
    wget -qO- "http://127.0.0.1:9090/api/v1/query?query=$query" 2>/dev/null)"
}

# rewind lùi group $1 về toạ độ nguồn $2 bằng job dlq-rewind (có kiểm toán).
# Lệnh chỉ chạy khi group rỗng; consumer vừa dừng có thể chưa rời group ở
# broker, nên thử lại tới 60 giây. In dòng kết quả hoặc lỗi cuối cùng.
rewind() {
  local out deadline=$((SECONDS + 60))
  until out="$(timeout 120 "${compose[@]}" run --rm -T dlq-rewind rewind --group "$1" --source "$2" 2>&1)"; do
    if ((SECONDS >= deadline)); then
      echo "$out"
      return 1
    fi
    sleep 3
  done
  echo "$out"
}

# wait_ready chờ /readyz của các service đọc và nhận dữ liệu, tối đa 90 giây.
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

# am_cli chạy lệnh quản trị của Agent Management trong container.
am_cli() { "${compose[@]}" exec -T agent-management /app/edr-agent-management "$@"; }

# restore_tool chạy job phục hồi (lệnh con receive-hold) khi cần đối soát.
restore_tool() { timeout 180 "${compose[@]}" run --rm -T agent-management-restore "$@" 2>&1; }

# holds_of in phạm vi chặn của Agent $1 dạng "luồng:đầu-cuối", mỗi dòng một khoảng.
holds_of() {
  psql_super edr_agent_management \
    "SELECT stream || ':' || first_seq || '-' || last_seq FROM agent_receive_hold WHERE agent_id = '$1' ORDER BY first_seq"
}

# Tên Máy gửi trong HostInfo và Status của từng tệp trạng thái. Status cập
# nhật tên Máy ở Agent Management, nên mọi lần chạy cùng tệp dùng cùng tên;
# SIM_HOSTNAME ghi đè sau khi đổi tên Máy (ca Q50).
declare -A hostnames=(
  [kt05]=KT-05 [store]=KT-STORE [q15]=KT-Q15 [image]=KT-IMAGE
  [q50]=KT-05 [q50miss]=KT-MISS [q49]=KT-Q49 [q49zero]=KT-Q49-ZERO
  [prot]=KT-PROT [count]=KT-COUNT [gap]=KT-GAP [han]=KT-HAN
  [lenh1]=KT-LENH-1 [lenh2]=KT-LENH-2 [lenh3]=KT-LENH-3 [lenh4]=KT-LENH-4
)

# sim chạy agent giả lập trên mạng Compose. $1 = tệp trạng thái (tên ngắn),
# $2 = lệnh con, phần còn lại = tham số "compose run" (-e …). Token đi qua môi
# trường của lệnh docker, không nằm trong danh sách đối số. stderr (log của
# simulator) ghi vào sim.log để in khi bài lỗi.
sim() {
  local state="$1" cmd="$2"
  shift 2
  EDR_AGENT_SIM_ENROLL_TOKEN="$token" "${compose[@]}" run --rm -T --no-deps \
    -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/$state.db" -e EDR_AGENT_SIM_ENROLL_TOKEN \
    -e EDR_AGENT_SIM_HOSTNAME="${SIM_HOSTNAME:-${hostnames[$state]}}" "$@" agent-sim "$cmd" 2>>"$sim_log"
}

# plan chạy một bước của dải nghiệm thu (kt05-plan): máy $1 xếp tới số $2;
# $3 = drop thì gửi một lô rồi bỏ Ack. In dòng kết quả.
plan() {
  local -a extra=(-e EDR_AGENT_SIM_PLAN_UNTIL="$2")
  if [[ "${3:-}" == drop ]]; then extra+=(-e EDR_AGENT_SIM_DROP_ACK=true); fi
  sim "$1" kt05-plan "${extra[@]}"
}

# plan_err như plan với Ack bỏ, nhưng in stderr: lô bị từ chối thì lỗi nằm ở đó.
plan_err() {
  { EDR_AGENT_SIM_ENROLL_TOKEN="$token" "${compose[@]}" run --rm -T --no-deps \
    -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/$1.db" -e EDR_AGENT_SIM_ENROLL_TOKEN \
    -e EDR_AGENT_SIM_HOSTNAME="${SIM_HOSTNAME:-${hostnames[$1]}}" -e EDR_AGENT_SIM_PLAN_UNTIL="$2" \
    -e EDR_AGENT_SIM_DROP_ACK=true agent-sim kt05-plan >/dev/null || true; } 2>&1
}

# field in giá trị khoá $1 trong dòng kết quả "khoá=giá trị …" $2.
field() { sed -nE "s/.*[ ]$1=([^ ]+).*/\1/p" <<<"$2"; }

# sim_image lưu ($1 = save) hoặc nạp lại ($1 = load) ảnh đĩa: tệp trạng thái
# $2 và ảnh $3 (tên ngắn) trong volume agent-sim-data, gồm cả tệp -wal, -shm
# của SQLite. Xoá đích trước để không còn WAL cũ ghép nhầm vào ảnh.
sim_image() {
  docker run --rm --user 0 --network none -v "${project}_agent-sim-data:/data" --entrypoint bash \
    redpandadata/redpanda:v26.3.1 -c '
      set -e
      from="/data/$2.db"; to="/data/$3.db"
      if [[ "$1" == load ]]; then swap="$from"; from="$to"; to="$swap"; fi
      rm -f "$to" "$to-wal" "$to-shm"
      for suffix in "" -wal -shm; do
        if [[ -e "$from$suffix" ]]; then cp -p "$from$suffix" "$to$suffix"; fi
      done' bash "$@"
}

# console_curl gọi API Gateway như trình duyệt cùng origin (-k: chứng chỉ tự ký của lab).
console_curl() { curl -sk --max-time 30 -H "Origin: $base" "$@"; }

# login đăng nhập tài khoản $1 bằng mật khẩu $2, lưu cookie vào jar $3 và in
# token CSRF. JSON dựng bằng jq từ biến môi trường để mật khẩu không nằm trong
# danh sách tiến trình.
login() {
  USERNAME="$1" PASSWORD="$2" jq -cn '{username: env.USERNAME, password: env.PASSWORD}' |
    console_curl -c "$3" -H 'Content-Type: application/json' --data-binary @- "$base/api/v1/auth/login" |
    jq -r '.csrf_token // empty'
}

# scoped_user tạo tài khoản $1 với vai trò $2 qua API của Administrator, đổi
# mật khẩu tạm như người dùng thật, đăng nhập lại vào jar $3 và in user_id.
scoped_user() {
  local temporary="tam-$(head -c 18 /dev/urandom | base64 | tr -d '/+=')" final user csrf
  final="moi-$(head -c 18 /dev/urandom | base64 | tr -d '/+=')"
  user="$(USERNAME="$1" ROLE="$2" PASSWORD="$temporary" \
    jq -cn '{username: env.USERNAME, role: env.ROLE, temporary_password: env.PASSWORD}' |
    console_curl -b "$admin_jar" -H "X-CSRF-Token: $admin_csrf" -H 'Content-Type: application/json' \
      --data-binary @- "$base/api/v1/users" | jq -r '.user_id // empty')"
  [[ -n "$user" ]] || return 1
  csrf="$(login "$1" "$temporary" "$3")"
  CURRENT="$temporary" NEW="$final" jq -cn '{current_password: env.CURRENT, new_password: env.NEW}' |
    console_curl -b "$3" -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' --data-binary @- \
      -o /dev/null -w '%{http_code}' "$base/api/v1/auth/password/change" | grep -qx 204
  [[ -n "$(login "$1" "$final" "$3")" ]] || return 1
  echo "$user"
}

# event_id tính ID sự kiện theo 06.4 mục 2 (rawcontract.EventID): Agent $1,
# epoch hex $2, số $3 của luồng $4 (giá trị enum Stream: 1 TELEMETRY, mặc
# định; 2 ALERT; 3 SCAN).
event_id() { printf 'edr-uplink-v1:%s:%s:%s:%s' "$1" "$2" "${4:-1}" "$3" | sha256sum | cut -d' ' -f1; }

# ids_for in ID của các số $3–$4, sắp xếp, cho Agent $1 và epoch $2.
ids_for() {
  local seq
  for ((seq = $3; seq <= $4; seq++)); do event_id "$1" "$2" "$seq"; done | sort
}

# Cửa sổ giờ phát sinh của dải nghiệm thu (internal/agentsim/plan.go): 1–41
# từ 23:00:10 ngày 01/12/2026 UTC, 42–44 ba giây cuối trước nửa đêm, 45–50
# đúng nửa đêm, từ 51 mỗi số một giây sau nửa đêm.
window_all="from=2026-12-01T23:00:00.000Z&to=2026-12-02T00:10:00.000Z"
window_nine="from=2026-12-01T23:59:57.000Z&to=2026-12-02T00:00:01.000Z"

# list_items in mọi sự kiện (JSON một dòng mỗi sự kiện) phiên jar $1 thấy với
# query $2, đi hết các trang theo next_cursor. Lỗi HTTP hay body sai thì trả 1.
list_items() {
  local cursor="" body
  while :; do
    body="$(console_curl -b "$1" "$base/api/v1/events?$2${cursor:+&cursor=$cursor}")" || return 1
    jq -ce '.items[]' <<<"$body" 2>/dev/null || jq -e '.items == []' <<<"$body" >/dev/null || return 1
    cursor="$(jq -r '.next_cursor // empty' <<<"$body")"
    [[ -n "$cursor" ]] || return 0
  done
}

# list_ids in ID (sắp xếp) phiên jar $1 thấy của Agent $2 trong cửa sổ $3.
list_ids() { list_items "$1" "agent_id=$2&time_basis=event&$3&limit=200" | jq -r '.event_id' | sort; }

# ids_are đạt khi phiên jar $1 thấy đúng tập ID $4 của Agent $2 trong cửa sổ $3.
ids_are() { same "$(list_ids "$1" "$2" "$3")" "$4"; }

# detail_code in mã HTTP của chi tiết sự kiện $2 với phiên jar $1.
detail_code() { console_curl -b "$1" -o /dev/null -w '%{http_code}' "$base/api/v1/events/$2"; }

# detail_is đạt khi chi tiết sự kiện $2 trả mã HTTP $3 cho phiên jar $1; gọi
# lại mỗi lần để dùng được trong eventually.
detail_is() { same "$(detail_code "$1" "$2")" "$3"; }

# search_ready đạt khi API Gateway trả 200 cho một lượt tra cứu của
# Administrator trên sự kiện của Agent $1: lượt này cần cả ảnh chụp khoảng
# chặn của Agent Management lẫn Event Search. Dùng sau khi các service đó khởi
# động lại mà API Gateway thì không, với hạn search_recovery. DNS nhúng của
# Docker xoá tên container đang dừng; trước khi client nội bộ dùng target
# passthrough (mtls.Identity.Dial), resolver DNS của gRPC trong API Gateway
# nhận 0 địa chỉ và chỉ tra lại theo backoff mũ, nên API Gateway trả 503 thêm
# 10–25 giây sau khi mọi service báo sẵn sàng (đo ngày 20/12/2026).
search_ready() {
  same "$(console_curl -b "$admin_jar" -o /dev/null -w '%{http_code}' \
    "$base/api/v1/events?agent_id=$1&time_basis=event&$window_all&limit=1")" 200
}

# search_recovery: số giây tối đa từ lúc mọi service báo sẵn sàng tới khi
# API Gateway tra cứu lại được. Client nội bộ nối lại sau tối đa khoảng 2,4 s
# (backoff 2 s cộng jitter), cộng bắt tay TLS và một lượt tra cứu. Hồi quy về
# backoff của resolver DNS gRPC (10–25 giây) vượt hạn này.
search_recovery=6

# machine_of in Machine ID của Agent $1 (đọc Agent Management bằng superuser).
machine_of() { psql_super edr_agent_management "SELECT machine_id FROM agent WHERE agent_id = '$1'"; }

# gaps_of in loại và số bản ghi của các khoảng thiếu luồng Telemetry (1) của
# bản cài $2 trên chi tiết Máy $1 qua HTTPS, dạng "kind:record_count" sắp
# xếp, mỗi dòng một khoảng. Khi đổi epoch, server ghi khoảng loại 2 cho cả năm
# luồng của epoch cũ (06.1 "Mở phiên và đối chiếu mốc"); ca Q49 xét Telemetry.
gaps_of() {
  console_curl -b "$admin_jar" "$base/api/v1/machines/$1" |
    jq -r --arg agent "$2" '.installations[] | select(.agent_id == $agent) | .receive_gaps[] | select(.stream == 1) | "\(.kind):\(.record_count // "-")"' | sort
}

for tool in jq curl sha256sum; do
  command -v "$tool" >/dev/null || { echo "lab-events cần $tool" >&2; exit 1; }
done

# Môi trường tạm: .env với mật khẩu ngẫu nhiên và bộ chứng chỉ kho riêng.
mkdir -p "$tmp/scripts" "$tmp/deploy/compose"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
bash "$tmp/scripts/lab-env.sh" >/dev/null
export EDR_STORE_TLS_DIR="$tmp/deploy/compose/store-tls"
: >"$sim_log"

# Agent chỉ chạy từ mạng Compose; HTTPS duy nhất trên loopback với origin
# chính xác để IAM kiểm Origin khi ghi.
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
      # Ca phạm vi nhóm của bài ghi iam_user_group_scope; sản phẩm để tắt
      # (06.23 việc mở 10).
      EDR_IDENTITY_ACCESS_GROUP_SCOPE_FIXTURE: 'true'
YAML

set -a
# shellcheck disable=SC1090 # đường dẫn tính lúc chạy
source "$env_file"
set +a

echo "Dựng lab tạm $project…"
# Build công cụ trước để log build không lẫn vào kết quả của lệnh chạy sau.
"${compose[@]}" build agent-sim dlq >/dev/null
"${compose[@]}" up -d --build --wait --wait-timeout 240 >/dev/null
require "mọi service sẵn sàng" wait_ready

echo "Chuẩn bị nhóm, token, Administrator và fixture giới hạn nhóm"
am_cli group create --name "Kế toán" >/dev/null
am_cli group create --name "Nhân sự" >/dev/null
group_kt="$(psql_super edr_agent_management "SELECT group_id FROM agent_group WHERE name = 'Kế toán'")"
group_ns="$(psql_super edr_agent_management "SELECT group_id FROM agent_group WHERE name = 'Nhân sự'")"
token="$(am_cli token create --group "Kế toán" --max-uses 20 --ttl 2h)"
admin_pw="events-$(head -c 18 /dev/urandom | base64 | tr -d '/+=')"
"${compose[@]}" exec -T identity-access /app/edr-identity-access admin init \
  --username edr-events-admin --password-file /dev/stdin <<<"$admin_pw" >/dev/null
admin_jar="$tmp/admin.jar"
admin_csrf="$(login edr-events-admin "$admin_pw" "$admin_jar")"
require "Administrator đăng nhập qua HTTPS" test -n "$admin_csrf"
kt_jar="$tmp/kt.jar"
ns_jar="$tmp/ns.jar"
kt_user="$(scoped_user ke-toan-viewer read_only "$kt_jar")"
ns_user="$(scoped_user nhan-su-analyst soc_analyst "$ns_jar")"
require "tạo hai tài khoản đọc qua API, đổi mật khẩu tạm" test -n "$kt_user" -a -n "$ns_user"
psql_super edr_identity_access "INSERT INTO iam_user_group_scope (user_id, group_id) VALUES ('$kt_user', '$group_kt'), ('$ns_user', '$group_ns')" >/dev/null
echo "  ✔ fixture: ke-toan-viewer chỉ xem Kế toán, nhan-su-analyst chỉ xem Nhân sự"

echo "1. KT-05 dải 1–50, mất Ack sau khi lưu mốc 44"
out="$(plan kt05 41 || true)"
kt05="$(field agent_id "$out")"
kt05_epoch="$(field queue_epoch "$out")"
require "gửi 1–41, nhận Ack 41 (${out:-không có kết quả})" grep -Eq 'received=0 batches=1 acked=41 acked_seq=41 ack_dropped=0$' <<<"$out"
out="$(plan kt05 44 drop || true)"
check "gửi 42–44, server lưu mốc 44 nhưng Agent mất Ack (${out:-không có kết quả})" \
  grep -Eq 'received=41 batches=1 acked=0 acked_seq=41 ack_dropped=44$' <<<"$out"
out="$(plan kt05 50 || true)"
check "HelloResult báo 44, Agent chỉ gửi 45–50 (${out:-không có kết quả})" \
  grep -Eq 'received=44 batches=1 acked=6 acked_seq=50 ack_dropped=0$' <<<"$out"
check "đúng ba envelope trên agent.events.raw (1–41, 42–44, 45–50)" \
  same "$(raw_offsets "$kt05" | wc -l)" 3
nine="$(ids_for "$kt05" "$kt05_epoch" 42 50)"
check "dải 42–50 qua nửa đêm UTC có đúng chín sự kiện, ID theo công thức 06.4" \
  eventually 90 ids_are "$admin_jar" "$kt05" "$window_nine" "$nine"
check "cả dải 1–50 tra cứu được, mỗi ID một lần" \
  eventually 30 ids_are "$admin_jar" "$kt05" "$window_all" "$(ids_for "$kt05" "$kt05_epoch" 1 50)"
items="$(list_items "$admin_jar" "agent_id=$kt05&time_basis=event&$window_nine&limit=200" || true)"
check "chỉ ba lần đăng nhập sai (Xác thực 3002, Thất bại) trong chín sự kiện" \
  same "$(jq -r 'select(.class_uid == 3002 and .status_id == 2) | .event_id' <<<"$items" | sort | paste -sd' ')" \
  "$(ids_for "$kt05" "$kt05_epoch" 42 44 | paste -sd' ')"
check "sáu sự kiện khác thuộc sáu loại Phase 2 (1001 1005 1006 1007 4001 201004)" \
  same "$(jq -r 'select(.class_uid != 3002) | .class_uid' <<<"$items" | sort -n | paste -sd' ')" "1001 1005 1006 1007 4001 201004"
paged="$(list_items "$admin_jar" "agent_id=$kt05&time_basis=event&$window_nine&limit=2" | jq -r '.event_id' || true)"
check "phân trang hai sự kiện một trang khi sáu sự kiện trùng giờ: đủ chín, không lặp" \
  same "$(sort <<<"$paged")" "$nine"
check "trang có cùng thứ tự với trang 200" \
  same "$paged" "$(jq -r '.event_id' <<<"$items")"
received_before="$(jq -r '"\(.event_id) \(.received_at)"' <<<"$items" | sort)"

echo "2. Phát lại qua nửa đêm UTC (lùi offset Event normalize)"
first_offset="$(raw_offsets "$kt05" | head -1)"
rows_before="$(store_rows "$kt05")"
"${compose[@]}" stop event-normalize >/dev/null 2>&1
rewound="$(rewind edr-event-normalize "agent.events.raw:0:${first_offset:-0}" || true)"
"${compose[@]}" start event-normalize >/dev/null 2>&1
check "lùi group edr-event-normalize về envelope đầu của KT-05 (offset ${first_offset:-?})" \
  grep -q '^rewound .* group=edr-event-normalize ' <<<"$rewound"
# store_doubled đúng khi kho có thêm ít nhất 50 dòng vật lý của KT-05 so với
# trước lần lùi offset: Event sink đã ghi lại bản sao của 1–50.
store_doubled() { (( $(store_rows "$kt05") >= rows_before + 50 )); }
check "Event sink ghi bản sao vật lý của 1–50 sau khi phát lại" eventually 120 store_doubled
after="$(list_items "$admin_jar" "agent_id=$kt05&time_basis=event&$window_nine&limit=200" | jq -r '"\(.event_id) \(.received_at)"' | sort || true)"
check "sau phát lại vẫn đúng chín sự kiện, cùng ID và cùng giờ nhận" same "$after" "$received_before"
check "sau phát lại cả dải 1–50 vẫn mỗi ID một lần" \
  ids_are "$admin_jar" "$kt05" "$window_all" "$(ids_for "$kt05" "$kt05_epoch" 1 50)"
check "fixture Kế toán thấy cả chín sự kiện của nhóm mình" ids_are "$kt_jar" "$kt05" "$window_nine" "$nine"
check "fixture Nhân sự không thấy sự kiện của Kế toán" ids_are "$ns_jar" "$kt05" "$window_nine" ""
check "fixture Nhân sự mở chi tiết theo ID ngoài phạm vi nhận 404" \
  same "$(detail_code "$ns_jar" "$(head -1 <<<"$nine")")" 404

echo "3. Phục hồi kho: ClickHouse dừng trong khi Agent gửi"
"${compose[@]}" stop clickhouse >/dev/null 2>&1
out="$(plan store 50 || true)"
store_agent="$(field agent_id "$out")"
store_epoch="$(field queue_epoch "$out")"
check "ClickHouse dừng: Agent vẫn nhận Ack tới 50 (${out:-không có kết quả})" grep -q 'acked_seq=50 ' <<<"$out"
"${compose[@]}" start clickhouse >/dev/null 2>&1
check "ClickHouse trở lại: đủ 50 sự kiện, mỗi ID một lần" \
  eventually 120 ids_are "$admin_jar" "$store_agent" "$window_all" "$(ids_for "$store_agent" "$store_epoch" 1 50)"

echo "4. Q15 nhánh Event sink: ClickHouse từ chối một bản ghi rồi phục hồi"
out="$(plan q15 1 || true)"
q15="$(field agent_id "$out")"
q15_epoch="$(field queue_epoch "$out")"
check "bản ghi 1 vào kho" eventually 90 ids_are "$admin_jar" "$q15" "$window_all" "$(ids_for "$q15" "$q15_epoch" 1 1)"
clickhouse_sql "RENAME TABLE edr.events_raw TO edr.events_raw_hidden"
plan q15 2 >/dev/null || true
# rejection in toạ độ nguồn của cảnh báo DELIVERY_REJECTED do bản vá Vector
# ghi ở bước xác nhận Kafka (ticket 21); rỗng khi chưa có.
rejection() {
  "${compose[@]}" logs --no-color --no-log-prefix event-sink 2>/dev/null |
    grep -F 'EDR Kafka source record was not delivered' |
    jq -r 'select(.error_code == "DELIVERY_REJECTED") | "\(.topic):\(.partition):\(.offset)"' 2>/dev/null | tail -1
}
# has_rejection đúng khi log Event sink đã có cảnh báo DELIVERY_REJECTED.
has_rejection() { [[ -n "$(rejection)" ]]; }
check "Event sink cảnh báo bản ghi 2 bị từ chối kèm topic, partition, offset" eventually 90 has_rejection
coordinate="$(rejection)"
clickhouse_sql "RENAME TABLE edr.events_raw_hidden TO edr.events_raw"
plan q15 3 >/dev/null || true
check "bản ghi 3 vào kho, bản ghi 2 chưa có" \
  eventually 90 ids_are "$admin_jar" "$q15" "$window_all" "$(printf '%s\n' "$(event_id "$q15" "$q15_epoch" 1)" "$(event_id "$q15" "$q15_epoch" 3)" | sort)"
"${compose[@]}" stop event-sink >/dev/null 2>&1
rewound="$(rewind edr-event-sink "${coordinate:-events.norm:0:0}" || true)"
"${compose[@]}" start event-sink >/dev/null 2>&1
check "lùi group edr-event-sink về toạ độ cảnh báo ${coordinate:-?}" grep -q '^rewound .* group=edr-event-sink ' <<<"$rewound"
check "sau khi lùi offset, 1–3 tra cứu thấy đúng một lần qua HTTPS" \
  eventually 120 ids_are "$admin_jar" "$q15" "$window_all" "$(ids_for "$q15" "$q15_epoch" 1 3)"
check "chi tiết theo ID của bản ghi 2 trả 200" same "$(detail_code "$admin_jar" "$(event_id "$q15" "$q15_epoch" 2)")" 200

echo "5. Hàng đợi đã nghỉ sau khôi phục ảnh đĩa (mốc 43 và 30)"
out="$(plan image 30 || true)"
image="$(field agent_id "$out")"
image_a="$(field queue_epoch "$out")"
require "KT-IMAGE gửi 1–30 trên hàng đợi A" grep -q 'acked_seq=30 ' <<<"$out"
sim_image save image image-30
check "KT-IMAGE gửi 31–43" grep -q 'acked_seq=43 ' <<<"$(plan image 43 || true)"
sim_image save image image-43
check "44 của A lên bus cho Kế toán, Agent mất Ack" grep -q 'ack_dropped=44$' <<<"$(plan image 44 drop || true)"
out="$(sim image new-queue || true)"
image_b="$(field queue_epoch "$out")"
check "Agent chuyển sang hàng đợi B (${out:-không có kết quả})" test -n "$image_b" -a "$image_b" != "$image_a"
check "B gửi 1–3 vào Kế toán" grep -q 'acked_seq=3 ' <<<"$(plan image 3 || true)"
psql_super edr_agent_management "UPDATE agent SET group_id = '$group_ns' WHERE agent_id = '$image'" >/dev/null
envelopes_before="$(raw_offsets "$image" | wc -l)"
# retired_logs đếm dòng log simulator ghi khi nhận QUEUE_EPOCH_RETIRED.
retired_logs() { grep -c 'server báo hàng đợi đã nghỉ' "$sim_log" || true; }
for snapshot in 43 30; do
  sim_image load image "image-$snapshot"
  logged="$(retired_logs)"
  out="$(plan image "$((snapshot + 1))" || true)"
  epoch="$(field queue_epoch "$out")"
  check "ảnh đĩa mốc $snapshot: server báo QUEUE_EPOCH_RETIRED, simulator bỏ A và tạo hàng đợi mới" \
    test "$(retired_logs)" -gt "$logged"
  check "ảnh đĩa mốc $snapshot: hàng đợi mới khác A và B (${epoch:-?})" \
    test -n "$epoch" -a "$epoch" != "$image_a" -a "$epoch" != "$image_b"
  out="$(plan image 2 || true)"
  check "ảnh đĩa mốc $snapshot: hàng đợi mới đánh số từ 1, gửi 1–2 vào Nhân sự" grep -q 'acked_seq=2 ' <<<"$out"
  last_epoch="$(field queue_epoch "$out")"
done
check "không có envelope nào của A sau khi Máy đổi nhóm (chỉ thêm hai lô của hai hàng đợi mới)" \
  same "$(raw_offsets "$image" | wc -l)" "$((envelopes_before + 2))"
id44="$(event_id "$image" "$image_a" 44)"
check "44 của A chỉ thấy ở Kế toán" eventually 60 detail_is "$kt_jar" "$id44" 200
check "44 của A không thấy ở Nhân sự (404)" same "$(detail_code "$ns_jar" "$id44")" 404
check "Nhân sự thấy hai sự kiện của hàng đợi mới cuối cùng" \
  eventually 60 detail_is "$ns_jar" "$(event_id "$image" "$last_epoch" 2)" 200
check "Kế toán không thấy sự kiện của hàng đợi mới (404)" same "$(detail_code "$kt_jar" "$(event_id "$image" "$last_epoch" 2)")" 404

echo "6–8. Khôi phục PostgreSQL có kế hoạch"
out="$(plan q50 43 || true)"
q50="$(field agent_id "$out")"
q50_epoch="$(field queue_epoch "$out")"
require "KT-05 (Q50) gửi 1–43" grep -q 'acked_seq=43 ' <<<"$out"
out="$(plan q50miss 43 || true)"
q50miss="$(field agent_id "$out")"
q50miss_epoch="$(field queue_epoch "$out")"
require "KT-MISS gửi 1–43" grep -q 'acked_seq=43 ' <<<"$out"
out="$(plan q49 3 || true)"
q49="$(field agent_id "$out")"
require "KT-Q49 gửi 1–3 trên A" grep -q 'acked_seq=3 ' <<<"$out"
out="$(plan q49zero 3 || true)"
q49zero="$(field agent_id "$out")"
require "KT-Q49-ZERO gửi 1–3 trên A" grep -q 'acked_seq=3 ' <<<"$out"
backup="$tmp/edr_agent_management.dump"
require "sao lưu Agent Management (mốc 43 của KT-05 và KT-MISS, A của KT-Q49)" \
  "$root/scripts/lab-restore.sh" backup "$backup" "${compose[@]}"

# Sau bản sao: KT-Q49 chuyển sang B và gửi tới 500; KT-Q49-ZERO chỉ tạo B.
sim q49 new-queue >/dev/null
out="$(plan q49 500 || true)"
q49_b="$(field queue_epoch "$out")"
check "KT-Q49 nhận Ack 500 trên B" grep -q 'acked_seq=500 ' <<<"$out"
sim q49zero new-queue >/dev/null
# q49_in_store đúng khi số lớn nhất của KT-Q49 trong kho là 500.
q49_in_store() { same "$(clickhouse_sql "SELECT max(record_seq) FROM edr.events WHERE agent_id = '$q49'")" 500; }
check "kho có 500 của KT-Q49 trước khi khôi phục" eventually 120 q49_in_store
# KT-MISS: 44 lên bus rồi bị cắt khỏi topic nguồn, chỉ còn bản trong kho (thiếu byte gốc).
check "KT-MISS: 44 lên bus, Agent mất Ack" grep -q 'ack_dropped=44$' <<<"$(plan q50miss 44 drop || true)"
# miss_in_store đúng khi số lớn nhất của KT-MISS trong kho là 44.
miss_in_store() { same "$(clickhouse_sql "SELECT max(record_seq) FROM edr.events WHERE agent_id = '$q50miss'")" 44; }
check "kho có 44 của KT-MISS" eventually 90 miss_in_store
miss_offset="$(raw_offsets "$q50miss" | tail -1)"
check "cắt agent.events.raw tới sau envelope 44 của KT-MISS (offset ${miss_offset:-?})" \
  redpanda_rpk topic trim-prefix agent.events.raw -p 0 -o "$((miss_offset + 1))" --no-confirm
# KT-05 (Q50): 44 lên bus cho Kế toán sau lần cắt, còn đủ bằng chứng.
check "KT-05 (Q50): 44 lên bus cho Kế toán, Agent mất Ack" grep -q 'ack_dropped=44$' <<<"$(plan q50 44 drop || true)"
# q50_in_store đúng khi số lớn nhất của KT-05 (Q50) trong kho là 44.
q50_in_store() { same "$(clickhouse_sql "SELECT max(record_seq) FROM edr.events WHERE agent_id = '$q50'")" 44; }
check "kho có 44 của KT-05 (Q50)" eventually 90 q50_in_store
restore_started="$(date -u +%s)"
# Chưa có lệnh nào, nên lựa chọn không đổi gì; ca 14 thử phần lệnh.
restored="$(EDR_RESTORE_COMMANDS=cancel "$root/scripts/lab-restore.sh" restore "$backup" "${compose[@]}" 2>&1 || true)"
require "khôi phục: dừng bốn dịch vụ, lập phạm vi chặn rồi mới mở lại" \
  grep -q '✔ đã khởi động lại agent-gateway agent-management event-search detection-engine' <<<"$restored"
require "mọi service sẵn sàng sau khi khôi phục" wait_ready
require "API Gateway tra cứu lại được trong ${search_recovery} giây sau khi khôi phục" eventually "$search_recovery" search_ready "$q50"
check "phạm vi chặn KT-05 (Q50) là TELEMETRY 44–44" same "$(holds_of "$q50")" "1:44-44"
check "phạm vi chặn KT-MISS là TELEMETRY 44–44" same "$(holds_of "$q50miss")" "1:44-44"
check "phạm vi chặn KT-Q49 là epoch B 1–500 (chưa xác định)" same "$(holds_of "$q49")" "1:1-500"
check "KT-Q49-ZERO không bị chặn (B chưa có gì trong kho)" same "$(holds_of "$q49zero")" ""

echo "6. Q50 còn bằng chứng: gửi bù qua hai nhóm"
psql_super edr_agent_management "UPDATE agent SET group_id = '$group_ns', hostname = 'KT-06' WHERE agent_id = '$q50'" >/dev/null
check "đổi tên KT-06, chuyển Nhân sự rồi gửi lại 44: RETRY_LATER" \
  grep -q 'RETRY_LATER' <<<"$(SIM_HOSTNAME=KT-06 plan_err q50 44)"
id44="$(event_id "$q50" "$q50_epoch" 44)"
check "trong lúc đối soát, Administrator chỉ thấy 1–43" \
  ids_are "$admin_jar" "$q50" "$window_all" "$(ids_for "$q50" "$q50_epoch" 1 43)"
check "trong lúc đối soát, chi tiết 44 trả 404 cho Kế toán và Nhân sự" \
  same "$(detail_code "$kt_jar" "$id44") $(detail_code "$ns_jar" "$id44")" "404 404"
reconciled="$(restore_tool reconcile --agent "$q50" || true)"
check "đối soát gỡ 44, dựng lại chỗ giữ từ byte gốc ($(grep -o 'receive-hold reconcile .*' <<<"$reconciled" || true))" \
  grep -q 'released=1 pending=1 kept=0 failed=0' <<<"$reconciled"
envelopes_before="$(raw_offsets "$q50" | wc -l)"
out="$(SIM_HOSTNAME=KT-06 plan q50 50 || true)"
check "gửi lại 44–50 nhận Ack 50 (${out:-không có kết quả})" grep -Eq 'received=43 batches=1 acked=7 acked_seq=50 ' <<<"$out"
check "lô 44–50 tách hai envelope: 44 theo chỗ giữ, 45–50 theo nhóm mới" \
  same "$(raw_offsets "$q50" | wc -l)" "$((envelopes_before + 2))"
check "Kế toán thấy 1–44" eventually 90 ids_are "$kt_jar" "$q50" "$window_all" "$(ids_for "$q50" "$q50_epoch" 1 44)"
check "Nhân sự chỉ thấy 45–50" eventually 30 ids_are "$ns_jar" "$q50" "$window_all" "$(ids_for "$q50" "$q50_epoch" 45 50)"
event44="$(console_curl -b "$kt_jar" "$base/api/v1/events/$id44")"
check "44 mang tên KT-05 lúc nhận" same "$(jq -r '.hostname' <<<"$event44")" KT-05
check "44 giữ giờ nhận ban đầu (trước lúc khôi phục)" \
  test "$(date -u -d "$(jq -r '.received_at' <<<"$event44")" +%s)" -lt "$restore_started"
check "45 mang tên KT-06" same "$(console_curl -b "$ns_jar" "$base/api/v1/events/$(event_id "$q50" "$q50_epoch" 45)" | jq -r '.hostname')" KT-06

echo "7. Q49: khôi phục về epoch cũ"
check "KT-Q49 mở phiên lần 1 với B báo 500" grep -q 'telemetry=500$' <<<"$(sim q49 hello || true)"
check "KT-Q49 mở phiên lần 2 vẫn 500" grep -q 'telemetry=500$' <<<"$(sim q49 hello || true)"
check "chi tiết Máy, Telemetry: đúng một khoảng loại 2 cho A và một khoảng loại 3 cho 1–500" \
  same "$(gaps_of "$(machine_of "$q49")" "$q49" | paste -sd' ')" "2:- 3:500"
check "KT-Q49 gửi tiếp 501 không gặp SEQ_GAP" grep -Eq 'received=500 batches=1 acked=1 acked_seq=501 ' <<<"$(plan q49 501 || true)"
reconciled="$(restore_tool reconcile --agent "$q49" || true)"
check "đối soát gỡ B 1–500 khi kho có bản ($(grep -o 'receive-hold reconcile .*' <<<"$reconciled" || true))" \
  grep -q 'released=500 pending=0 kept=0 failed=0' <<<"$reconciled"
check "KT-Q49-ZERO mở phiên với B báo 0" grep -q 'telemetry=0$' <<<"$(sim q49zero hello || true)"
check "chi tiết Máy KT-Q49-ZERO, Telemetry: chỉ một khoảng loại 2, không có loại 3" \
  same "$(gaps_of "$(machine_of "$q49zero")" "$q49zero" | paste -sd' ')" "2:-"
check "KT-Q49-ZERO nhận từ 1" grep -q 'acked_seq=1 ' <<<"$(plan q49zero 1 || true)"

echo "8. Thiếu bằng chứng: phạm vi giữ nguyên"
reconciled="$(restore_tool reconcile --agent "$q50miss" || true)"
check "đối soát giữ 44 của KT-MISS vì thiếu byte gốc ($(grep -o 'receive-hold reconcile .*' <<<"$reconciled" || true))" \
  grep -q 'released=0 pending=0 kept=1' <<<"$reconciled"
check "gửi lại 44 vẫn nhận RETRY_LATER" grep -q 'RETRY_LATER' <<<"$(plan_err q50miss 44)"
"${compose[@]}" restart agent-management >/dev/null 2>&1
require "Agent Management sẵn sàng sau khởi động lại" wait_ready
require "API Gateway tra cứu lại được trong ${search_recovery} giây sau khi Agent Management khởi động lại" eventually "$search_recovery" search_ready "$q50miss"
check "phạm vi chặn còn sau khởi động lại" same "$(holds_of "$q50miss")" "1:44-44"
check "Prometheus thấy đúng một khoảng đang chặn" eventually 90 prom_has 'edr_agent_management_receive_holds==1'
check "44 của KT-MISS không hiện ở danh sách và chi tiết" \
  same "$(list_ids "$admin_jar" "$q50miss" "$window_all" | grep -c "$(event_id "$q50miss" "$q50miss_epoch" 44)") $(detail_code "$admin_jar" "$(event_id "$q50miss" "$q50miss_epoch" 44)")" "0 404"

echo "9. Mốc 2B: cảnh báo tại máy và lịch sử bảo vệ qua HTTPS"
out="$(sim prot protection || true)"
prot="$(field agent_id "$out")"
prot_epoch="$(field queue_epoch "$out")"
require "KT-PROT gửi một cảnh báo (ALERT 1) và ba bản ghi lịch sử (SCAN 1–3) (${out:-không có kết quả})" \
  grep -Eq 'alert_acked=1 scan_acked=3$' <<<"$out"
# ID mong đợi theo luồng (06.4 mục 2): ALERT là luồng 2, SCAN là luồng 3; số
# thứ tự theo internal/agentsim/protection.go (S1, Q1, T1).
prot_alert="$(event_id "$prot" "$prot_epoch" 1 2)"
prot_scan="$(event_id "$prot" "$prot_epoch" 1 3)"
prot_quarantine="$(event_id "$prot" "$prot_epoch" 2 3)"
prot_tamper="$(event_id "$prot" "$prot_epoch" 3 3)"
prot_ids="$(printf '%s\n' "$prot_alert" "$prot_scan" "$prot_quarantine" "$prot_tamper" | sort)"
# Mọi bản ghi phát sinh lúc 01:00:00 UTC ngày 02/12/2026, ngoài cửa sổ dải 1–50.
window_prot="from=2026-12-02T00:59:00.000Z&to=2026-12-02T01:01:00.000Z"
check "đúng bốn sự kiện tra cứu được qua HTTPS, ID theo luồng ALERT và SCAN" \
  eventually 90 ids_are "$admin_jar" "$prot" "$window_prot" "$prot_ids"
items="$(list_items "$admin_jar" "agent_id=$prot&time_basis=event&$window_prot&limit=200" || true)"
check "loại sự kiện: hai 2004 (cảnh báo, can thiệp), một 6007 (quét), một 7002 (cách ly)" \
  same "$(jq -r '.class_uid' <<<"$items" | sort -n | paste -sd' ')" "2004 2004 6007 7002"
# by_class in ID (sắp xếp) Administrator thấy của KT-PROT khi lọc class_uid $1.
by_class() { list_items "$admin_jar" "agent_id=$prot&time_basis=event&$window_prot&class_uid=$1&limit=200" | jq -r '.event_id' | sort; }
check "lọc class_uid=6007 chỉ ra báo cáo quét" same "$(by_class 6007)" "$prot_scan"
check "lọc class_uid=7002 chỉ ra lần cách ly" same "$(by_class 7002)" "$prot_quarantine"
check "lọc class_uid=2004 ra cảnh báo tại máy và can thiệp" \
  same "$(by_class 2004)" "$(printf '%s\n' "$prot_alert" "$prot_tamper" | sort)"
# detail_field in giá trị jq $2 trong chi tiết sự kiện $1 mà Administrator thấy.
detail_field() { console_curl -b "$admin_jar" "$base/api/v1/events/$1" | jq -r "$2"; }
check "chi tiết cảnh báo tại máy: is_alert, finding_info.uid A1" \
  same "$(detail_field "$prot_alert" '"\(.ocsf.is_alert) \(.ocsf.finding_info.uid)"')" "true A1"
check "chi tiết báo cáo quét: scan.uid S1, 12 tệp, 1 phát hiện" \
  same "$(detail_field "$prot_scan" '"\(.ocsf.scan.uid) \(.ocsf.num_files) \(.ocsf.num_detections)"')" "S1 12 1"
check "chi tiết cách ly: edr.item_id Q1" same "$(detail_field "$prot_quarantine" '.ocsf.edr.item_id')" Q1
check "chi tiết can thiệp: finding_info.uid T1, edr.tamper_type synthetic" \
  same "$(detail_field "$prot_tamper" '"\(.ocsf.finding_info.uid) \(.ocsf.edr.tamper_type)"')" "T1 synthetic"
# Hai luật đi kèm server đưa chính phát hiện và lần can thiệp đó lên trang Cảnh
# báo (06.16 mục 3.4). forwarded in "tiêu đề|nguồn|mức|số lần" của cảnh báo thuộc
# KT-PROT do luật $1 tạo; thực thể của nó chứa Agent ID.
device_rule=896b78b8-55da-4fc1-8227-80b163c876aa
tamper_rule=2936248d-3caf-4a03-a53f-209002431695
forwarded_alert() {
  console_curl -b "$admin_jar" "$base/api/v1/alerts?rule_id=$1" |
    jq -c --arg agent "$prot" '.items[]? | select(.entity_value | contains($agent))'
}
forwarded_is() {
  same "$(forwarded_alert "$1" | jq -r '"\(.title)|\(.source)|\(.severity_id)|\(.event_count)"')" "$2"
}
check "phát hiện tại máy thành một cảnh báo mức Cao, nguồn lớp bảo vệ trên máy" \
  eventually 90 forwarded_is "$device_rule" "Cảnh báo tại máy|endpoint|4|1"
check "can thiệp Agent thành một cảnh báo mức Cao, nguồn hệ thống" \
  eventually 90 forwarded_is "$tamper_rule" "Can thiệp Agent|system|4|1"
# Sự kiện mẫu nói Agent đã làm gì: 3 là đã cách ly.
prot_device_alert="$(forwarded_alert "$device_rule" | jq -r '.alert_id' || true)"
check "chi tiết cảnh báo nói Agent đã cách ly tệp" \
  same "$(console_curl -b "$admin_jar" "$base/api/v1/alerts/$prot_device_alert" | jq -r '.events[] | "\(.event_id) \(.disposition_id)"' || true)" "$prot_alert 3"
check "fixture Kế toán thấy cả bốn, Nhân sự không thấy" \
  same "$(list_ids "$kt_jar" "$prot" "$window_prot" | paste -sd' ')|$(list_ids "$ns_jar" "$prot" "$window_prot")" \
  "$(paste -sd' ' <<<"$prot_ids")|"
# Hạn lưu (06.4 mục 5): cảnh báo và lịch sử bảo vệ 90 ngày, telemetry 7 ngày,
# đều tính từ giờ nhận đầu tiên (received_at).
retention_of() { clickhouse_sql "SELECT DISTINCT dateDiff('second', received_at, expires_at) FROM edr.events WHERE agent_id = '$1'"; }
check "hạn của cảnh báo và lịch sử bảo vệ là 90 ngày sau giờ nhận" same "$(retention_of "$prot")" 7776000
check "hạn của telemetry KT-05 là 7 ngày sau giờ nhận" same "$(retention_of "$kt05")" 604800
prot_received="$(jq -r '"\(.event_id) \(.received_at)"' <<<"$items" | sort)"
scan_offset="$(topic_offsets agent.scan "$prot" | head -1)"
check "một envelope SCAN của KT-PROT trên agent.scan, cảnh báo nằm trên agent.events.raw" \
  same "$(topic_offsets agent.scan "$prot" | wc -l) $(raw_offsets "$prot" | wc -l)" "1 1"
rows_before="$(store_rows "$prot")"
"${compose[@]}" stop event-normalize >/dev/null 2>&1
rewound="$(rewind edr-event-normalize-scan "agent.scan:0:${scan_offset:-0}" || true)"
"${compose[@]}" start event-normalize >/dev/null 2>&1
check "lùi group edr-event-normalize-scan về envelope SCAN của KT-PROT (offset ${scan_offset:-?})" \
  grep -q '^rewound .* group=edr-event-normalize-scan ' <<<"$rewound"
# scan_doubled đúng khi kho có thêm ít nhất ba dòng vật lý của KT-PROT sau
# lần lùi offset SCAN: Event sink đã ghi lại bản sao của ba bản ghi lịch sử.
scan_doubled() { (( $(store_rows "$prot") >= rows_before + 3 )); }
check "Event sink ghi bản sao vật lý của ba bản ghi lịch sử sau khi phát lại" eventually 120 scan_doubled
after="$(list_items "$admin_jar" "agent_id=$prot&time_basis=event&$window_prot&limit=200" | jq -r '"\(.event_id) \(.received_at)"' | sort || true)"
check "sau phát lại vẫn bốn sự kiện, cùng ID và cùng giờ nhận" same "$after" "$prot_received"
check "sau phát lại hạn vẫn 90 ngày từ giờ nhận đầu" same "$(retention_of "$prot")" 7776000

echo "10. Cảnh báo khoá tạm tài khoản và khôi phục (LLD 06.19 mục 13 ca 1, 3, 5)"
# alerts chạy câu SQL $1 trên database của Alert Management: chỉ cho vị trí đọc và
# tổng số lần, hai thứ API không trả.
alerts() { psql_super edr_alert_management "$1"; }
# alert_of in cảnh báo (JSON một dòng) của tài khoản $2 (user_id) mà phiên jar $1
# thấy trong danh sách "chưa đóng", như trang Cảnh báo gọi. Trống khi không thấy.
alert_of() {
  console_curl -b "$1" "$base/api/v1/alerts?status=new,in_progress" |
    jq -c --arg user "$2" '.items[]? | select(.entity_value == $user)'
}
# alert_code in mã HTTP khi phiên jar $1 mở thẳng chi tiết cảnh báo $2 theo ID.
alert_code() { console_curl -b "$1" -o /dev/null -w '%{http_code}' "$base/api/v1/alerts/$2"; }
# lock_account tạo tài khoản $1, đăng nhập sai năm lần rồi in user_id.
lock_account() {
  scoped_user "$1" read_only "$tmp/locked.jar"
  for _ in 1 2 3 4 5; do login "$1" sai-mat-khau "$tmp/wrong.jar" >/dev/null || true; done
}
# locked_once đạt khi tài khoản $1 (user_id) có đúng một cảnh báo khoá tạm, mức
# Trung bình (3), trạng thái Mới, số lần 1, trên API mà trang Cảnh báo dùng.
locked_once() {
  same "$(alert_of "$admin_jar" "$1" | jq -r '"\(.title)|\(.source)|\(.severity_id)|\(.status)|\(.event_count)"')" \
    "Tài khoản quản trị bị khoá tạm|system|3|new|1"
}
# alert_state in vị trí đọc, số cảnh báo và tổng số lần. Khôi phục rồi đọc bù
# xong phải ra đúng chuỗi trước khi khôi phục.
alert_state() {
  alerts "SELECT (SELECT next_offset FROM alert_position WHERE topic = 'alert') || ':' || count(*) || ':' || sum(event_count) FROM alert"
}
caught_up() { same "$(alert_state)" "$state_before"; }
# alerts_read đạt khi group đọc topic alert không còn bản ghi nào chưa báo offset, tức
# bản tin bị giao lại (nếu có) đã được xử lý xong. Tên group là hằng Group của
# internal/alertmanagement; rpk in dòng TOTAL-LAG cộng độ trễ của mọi partition.
alerts_read() { grep -qE '^TOTAL-LAG +0$' <<<"$(redpanda_rpk group describe edr-alert-management-v1)"; }
locked_first="$(lock_account bi-khoa-1 || true)"
check "sai mật khẩu năm lần: có đúng một cảnh báo khoá tạm (${locked_first:-không tạo được tài khoản})" \
  eventually 30 locked_once "$locked_first"
# Ca 3: tắt đột ngột ngay sau khi cảnh báo vào kho. Lúc này offset thường chưa tới
# Redpanda (client gửi vài giây một lần), nên chạy lại thì bản tin được giao lần nữa
# và sổ bản tin phải chặn nó cộng lần hai. Kết luận nằm sau cảnh báo thứ hai: bản bị
# tắt còn tên trong group tới khi hết hạn phiên (45 giây), trước đó bản mới chưa được
# đọc gì, nên đếm ngay lúc này là đếm khi chưa có gì được giao lại.
"${compose[@]}" kill alert-management
"${compose[@]}" start alert-management
alert_backup="$tmp/edr_alert_management.dump"
position_saved="$(alerts "SELECT next_offset FROM alert_position WHERE topic = 'alert'")"
require "sao lưu Alert Management ở vị trí đọc ${position_saved:-?}" \
  env EDR_RESTORE_SERVICE=alert-management "$root/scripts/lab-restore.sh" backup "$alert_backup" "${compose[@]}"
locked_second="$(lock_account bi-khoa-2 || true)"
check "cảnh báo thứ hai tới sau lúc sao lưu" eventually 120 locked_once "$locked_second"
# Bản mới đã đọc được cảnh báo thứ hai, nên đọc hết topic thì bản giao lại cũng đã xử lý.
check "ca 3: tắt đột ngột rồi chạy lại, group đọc hết topic alert" eventually 30 alerts_read
check "ca 3: số lần của cảnh báo thứ nhất vẫn là 1" locked_once "$locked_first"
# Cảnh báo khoá tạm không gắn với Máy nào, nên chỉ tài khoản xem mọi nhóm thấy
# (LLD 06.19 mục 9.2). Biết ID cũng không mở được: phải là 404, không phải 403.
second_id="$(alert_of "$admin_jar" "$locked_second" | jq -r '.alert_id' || true)"
check "Administrator mở được chi tiết theo ID" same "$(alert_code "$admin_jar" "${second_id:-khong-co}")" 200
check "tài khoản chỉ có nhóm Kế toán không thấy cảnh báo trong danh sách" same "$(alert_of "$kt_jar" "$locked_second")" ""
check "tài khoản chỉ có nhóm Kế toán mở bằng ID nhận 404" same "$(alert_code "$kt_jar" "${second_id:-khong-co}")" 404
state_before="$(alert_state)"
restored="$(EDR_RESTORE_SERVICE=alert-management "$root/scripts/lab-restore.sh" restore "$alert_backup" "${compose[@]}" 2>&1 || true)"
check "khôi phục Alert Management theo quy trình" grep -q 'đã khởi động lại alert-management' <<<"$restored"
check "dịch vụ đọc bù từ vị trí của bản sao" \
  grep -q "\"stored_offset\":$position_saved,.*\"start_offset\":$position_saved" <<<"$("${compose[@]}" logs --no-log-prefix alert-management 2>/dev/null)"
check "vị trí đọc và tổng số lần về như trước, không cộng thừa ($state_before)" eventually 60 caught_up
# second_back đạt khi API lại trả cảnh báo thứ hai với ID cũ. Thử lại vì API Gateway
# phải nối lại tới Alert Management vừa khởi động.
second_back() {
  [[ -n "$second_id" ]] && same "$(alert_of "$admin_jar" "$locked_second" | jq -r '.alert_id')" "$second_id"
}
check "cảnh báo thứ hai xuất hiện lại trên API, cùng ID" eventually 90 second_back
# Người vận hành quên dừng dịch vụ, và topic yên sau khi khôi phục: không có bản
# ghi mới nào kích hoạt bước ghi vị trí, dịch vụ phải tự so lại (30 giây một lần).
# shellcheck disable=SC2016
check "khôi phục khi Alert Management đang chạy" "${compose[@]}" exec -T postgres sh -c \
  'PGPASSWORD="$POSTGRES_PASSWORD" pg_restore -h 127.0.0.1 -U postgres --clean --if-exists --single-transaction --exit-on-error -d "$1"' \
  sh edr_alert_management <"$alert_backup"
check "kho đã lùi về trước cảnh báo thứ hai" same "$(alerts "SELECT count(*) FROM alert WHERE entity_value = '$locked_second'")" 0
check "dịch vụ tự phát hiện và đọc bù khi topic yên" eventually 60 caught_up
check "không có bản ghi cảnh báo hỏng" \
  same "$("${compose[@]}" exec -T alert-management /app/edr-alert-management rejects list)" "total=0"

echo "11. Luật đếm: dò mật khẩu trên KT-05 thành một cảnh báo (LLD 06.16 mục 13 ca 6)"
# Chưa có API tạo luật, nên bài ghi thẳng một luật đếm vào database của Detection
# engine: cửa sổ 10 phút, chu kỳ 5 giây, gộp theo IP nguồn. Điều kiện tên Máy tách nó
# khỏi các lần đăng nhập sai của những ca trước. Mốc đầu lùi một phút để chắc chắn
# không đi trước mốc an toàn của kho; sự kiện của ca này được gửi sau đó.
count_rule="$(psql_super edr_detection_engine "SELECT gen_random_uuid()")"
require "ghi luật đếm vào database của Detection engine" psql_super edr_detection_engine "
  INSERT INTO rule (rule_id, source, name, mode, version) VALUES ('$count_rule', 'soc', 'Ca 6: dò mật khẩu', 'alert', 1);
  INSERT INTO rule_version (rule_id, version, language, query, every_seconds, window_seconds, group_by, entity_fields,
      group_seconds, cooldown_seconds, severity_id, risk_score, created_by)
    VALUES ('$count_rule', 1, 'pipe',
      'class_uid=3002 activity_id=1 status_id=2 device.hostname=KT-COUNT | stats count by src_endpoint.ip | where count >= 3',
      5, 600, 'entity', ARRAY['src_endpoint.ip'], 86400, 300, 3, 50, 'lab-events');
  INSERT INTO scan_task (task_id, rule_id, kind, state, scan_from, live_since, version_since)
    SELECT gen_random_uuid(), '$count_rule', 'live', 'active', t, t, t
    FROM (SELECT date_trunc('second', now()) - interval '1 minute' AS t) AS moc;"
out="$(sim count kt05 || true)"
require "KT-COUNT gửi ba lần đăng nhập sai của kịch bản KT-05 (${out:-không có kết quả})" grep -Eq 'acked=3 acked_seq=3$' <<<"$out"
# count_messages in số lần của từng bản tin của luật trên topic alert, cách nhau một
# dấu cách. "3" là đúng một bản tin ghi ba lần.
count_messages() {
  redpanda_rpk topic consume alert --offset :end --format '%v\n' |
    grep -F "\"uid\":\"$count_rule\"" | grep -o '"count":[0-9]*' | cut -d: -f2 | paste -sd' ' || true
}
# count_once đạt khi có đúng một bản tin số lần 3, một cảnh báo số lần 3, và sổ khớp
# giữ ba kết quả mà không còn phần nào chờ gửi: không có bản tin thứ hai đang nằm chờ
# hết cooldown.
count_once() {
  same "$(count_messages)" 3 &&
    same "$(alerts "SELECT string_agg(event_count::text, ' ') FROM alert WHERE rule_id = '$count_rule'")" 3 &&
    same "$(psql_super edr_detection_engine "SELECT string_agg(stored_count || ':' || pending_count, ' ') FROM alert_group WHERE rule_id = '$count_rule'")" 3:0
}
check "đúng một bản tin số lần 3 trên topic alert và một cảnh báo số lần 3" eventually 90 count_once

echo "12. Quét bù đoạn tạm dừng: đăng nhập sai lúc luật dừng vẫn thành cảnh báo (LLD 06.16 mục 7)"
# rule_api gửi một yêu cầu ghi của Administrator tới trang Luật: $1 = đường dẫn sau
# /api/v1, $2 = thân JSON. In thân trả lời; mã từ 400 trở lên thì lỗi.
rule_api() {
  console_curl -f -b "$admin_jar" -H "X-CSRF-Token: $admin_csrf" -H 'Content-Type: application/json' \
    --data-binary "$2" "$base/api/v1$1"
}
# rule_get đọc $1 (đường dẫn sau /api/v1) bằng phiên Administrator.
rule_get() { console_curl -f -b "$admin_jar" "$base/api/v1$1"; }
# set_mode đổi chế độ luật $1 sang $2 theo change_seq đang lưu.
set_mode() {
  local seq
  seq="$(rule_get "/rules/$1" | jq -r '.change_seq')" || return 1
  rule_api "/rules/$1/mode" "{\"change_seq\":$seq,\"mode\":\"$2\",\"confirm_untrialled\":true}" >/dev/null
}
gap_rule="$(rule_api /rules '{"name":"Ca 12: quét bù đoạn tạm dừng","description":"",
  "query":"class_uid=3002 activity_id=1 status_id=2 device.hostname=KT-GAP","every_seconds":60,"window_seconds":0,
  "alert_per_event":false,"entity_fields":[],"group_seconds":86400,"cooldown_seconds":300,"severity_id":3,
  "risk_score":50,"attack":[]}' | jq -r '.rule_id // empty' || true)"
require "tạo luật lọc qua API" test -n "$gap_rule"
require "bật luật" set_mode "$gap_rule" alert
require "tạm dừng luật" set_mode "$gap_rule" paused
out="$(sim gap kt05 || true)"
require "KT-GAP gửi ba lần đăng nhập sai trong lúc luật dừng (${out:-không có kết quả})" grep -Eq 'acked=3 acked_seq=3$' <<<"$out"
# Chạy lại chỉ sau khi ba sự kiện đã vào kho, để đoạn tạm dừng phủ chúng.
gap_stored() { same "$(clickhouse_sql "SELECT uniqExact(event_id) FROM edr.events WHERE hostname = 'KT-GAP' AND class_uid = 3002")" 3; }
require "ba sự kiện đã vào kho" eventually 60 gap_stored
gap_alerts() { alerts "SELECT coalesce(string_agg(event_count::text, ' '), '') FROM alert WHERE rule_id = '$gap_rule'"; }
check "luật đang dừng nên chưa có cảnh báo" same "$(gap_alerts)" ""
require "chạy lại luật" set_mode "$gap_rule" alert
# paused_gap in (JSON một dòng) đoạn tạm dừng của luật, như mục Khoảng trống phát hiện đọc.
paused_gap() { rule_get "/rules/$gap_rule/scans" | jq -c '.items[] | select(.kind == "gap" and .reason == "paused")'; }
gap="$(paused_gap || true)"
require "trang Luật có một đoạn tạm dừng đang chờ quyết" same "$(jq -r '.state' <<<"$gap")" waiting
require "chọn quét bù" rule_api "/scans/$(jq -r '.scan_id' <<<"$gap")/resolve" "$(jq -c '{scan: true, note: "", from, to}' <<<"$gap")"
backfilled() {
  same "$(paused_gap | jq -r '"\(.state) \(.matches)"')" "done 3" && same "$(gap_alerts)" 3
}
check "quét bù xong: đoạn đã quét và có một cảnh báo số lần 3" eventually 60 backfilled

echo "14. Khôi phục PostgreSQL khi có lệnh quét (LLD 9.3 mục 10.3)"
# lenh in mã lệnh quét vừa tạo cho Agent $1; xong là command_is trên hồ sơ của nó.
lenh() { scan_one "$admin_jar" "$admin_csrf" "$1"; }
xong() { command_is "$admin_jar" "$1" '.state == "succeeded" and .num_files == 48213'; }
la() { command_is "$admin_jar" "$1" ".state == \"$2\""; }
# scans_of in số lần quét khác nhau của Agent $1 mà kho đã nhận (OCSF Scan Activity).
scans_of() { clickhouse_sql "SELECT uniqExact(event_id) FROM edr.events WHERE agent_id = '$1' AND class_uid = 6007"; }
scans_are() { same "$(scans_of "$1")" "$2"; }
am_running() { [[ -n "$("${compose[@]}" ps -q --status running agent-management)" ]]; }
restore_am() { "$root/scripts/lab-restore.sh" restore "$@" "${compose[@]}" 2>&1; }
for name in lenh1 lenh2 lenh3 lenh4; do
  out="$(sim "$name" enroll || true)"
  [[ "$out" =~ ^enrolled\ agent_id=([0-9a-f-]{36})$ ]] || { echo "  ✘ $name không đăng ký được: $out"; exit 1; }
  declare "$name=${BASH_REMATCH[1]}"
  agent_up "$name" -e EDR_AGENT_SIM_HOSTNAME="${hostnames[$name]}"
done
# Agent phải mở phiên một lần để server biết nó nhận được lệnh.
# shellcheck disable=SC2154 # lenh1…lenh4 gán bằng declare ở vòng trên.
ready_for_scan() { same "$(psql_super edr_agent_management "SELECT count(*) FROM agent WHERE agent_id IN ('$lenh1', '$lenh2', '$lenh3', '$lenh4') AND supported_commands <> '{}'")" 4; }
require "bốn Agent mở phiên và khai nhận lệnh quét" eventually 60 ready_for_scan
truoc="$(lenh "$lenh1")"
require "lệnh trước lúc sao lưu chạy xong" eventually 30 xong "$truoc"
agent_down lenh2
agent_down lenh3
agent_down lenh4
cho="$(lenh "$lenh2")"     # Chờ gửi lúc sao lưu, quét xong sau đó.
bi_huy="$(lenh "$lenh3")"  # Chờ gửi lúc sao lưu, bị người dùng huỷ sau đó.
dang_chay="$(lenh "$lenh4")" # Đang chạy lúc sao lưu, quét xong sau đó.
agent_up lenh4 -e EDR_AGENT_SIM_HOSTNAME=KT-LENH-4 -e EDR_AGENT_SIM_SCAN_DURATION=20s
require "lệnh của KT-LENH-4 đang chạy" eventually 20 la "$dang_chay" running
command_backup="$tmp/lenh-1.dump"
require "sao lưu khi có lệnh chờ gửi và lệnh đang chạy" "$root/scripts/lab-restore.sh" backup "$command_backup" "${compose[@]}"

agent_up lenh2 -e EDR_AGENT_SIM_HOSTNAME=KT-LENH-2
check "sau sao lưu: KT-LENH-2 quét xong" eventually 30 xong "$cho"
check "sau sao lưu: người dùng huỷ lệnh của KT-LENH-3" same \
  "$(console_curl -b "$admin_jar" -H "X-CSRF-Token: $admin_csrf" -X POST "$base/api/v1/commands/$bi_huy/cancel" | jq -r '.state')" cancelled
sau="$(lenh "$lenh1")"
check "sau sao lưu: lệnh mới của KT-LENH-1 chạy xong" eventually 30 xong "$sau"
check "sau sao lưu: KT-LENH-4 quét xong" eventually 60 xong "$dang_chay"

restored="$(restore_am "$command_backup" || true)"
check "thiếu EDR_RESTORE_COMMANDS: script nêu hai lựa chọn, dịch vụ còn chạy" \
  test "$(grep -c 'EDR_RESTORE_COMMANDS=cancel' <<<"$restored")" = 1 -a -n "$(am_running && echo co)"
head -c "$(($(stat -c %s "$command_backup") / 2))" "$command_backup" >"$tmp/cut.dump"
restored="$(EDR_RESTORE_COMMANDS=keep restore_am "$tmp/cut.dump" || true)"
check "bản sao bị cụt: script thoát, dịch vụ còn chạy" \
  test "$(grep -c 'không đọc được hết' <<<"$restored")" = 1 -a -n "$(am_running && echo co)"
restored="$(EDR_RESTORE_COMMANDS=keep restore_am "$alert_backup" || true)"
check "bản sao của Alert Management: script thoát, dịch vụ còn chạy" \
  test "$(grep -c 'edr_alert_management, không phải edr_agent_management' <<<"$restored")" = 1 -a -n "$(am_running && echo co)"
check "ba lần từ chối không đổi dữ liệu" la "$bi_huy" cancelled

# Cắt đầu topic: vị trí "về đầu" không còn là 0. Tắt đột ngột Agent Management: tên
# nó còn trong consumer group tới khi hết hạn phiên, script phải chờ.
check "cắt đầu agent.cmdresult" redpanda_rpk topic trim-prefix agent.cmdresult -p 0 -o 1 --no-confirm
"${compose[@]}" kill agent-management >/dev/null 2>&1
restored="$(EDR_RESTORE_COMMANDS=keep restore_am "$command_backup" || true)"
require "khôi phục với keep chạy tới cuối" grep -q '✔ đã khởi động lại agent-gateway agent-management' <<<"$restored"
check "keep in từng lệnh được gửi tiếp" test "$(grep -c "^command_id=.* state=pending$" <<<"$restored")" = 2
require "mọi service sẵn sàng sau khi khôi phục với keep" wait_ready
check "lệnh chờ gửi mà Agent đã quét về Xong" eventually 60 xong "$cho"
check "lệnh đang chạy mà Agent đã quét về Xong" eventually 60 xong "$dang_chay"
check "lệnh xong trước sao lưu giữ nguyên" xong "$truoc"
check "lệnh tạo sau sao lưu không còn (404)" same \
  "$(console_curl -b "$admin_jar" -o /dev/null -w '%{http_code}' "$base/api/v1/commands/$sau")" 404
check "Prometheus đếm kết quả của lệnh không còn" \
  eventually 60 prom_has 'edr_agent_command_records_skipped_total{reason="unknown_command"}>0'
check "keep: lệnh đã huỷ sau sao lưu sống lại" la "$bi_huy" pending
agent_up lenh3 -e EDR_AGENT_SIM_HOSTNAME=KT-LENH-3
check "keep: lệnh sống lại được gửi và chạy xong" eventually 60 xong "$bi_huy"
moi="$(lenh "$lenh1")"
check "lệnh tạo sau khi khôi phục chạy xong" eventually 60 xong "$moi"
check "KT-LENH-1 quét đúng ba lần" eventually 30 scans_are "$lenh1" 3
check "KT-LENH-2 quét đúng một lần" scans_are "$lenh2" 1
check "KT-LENH-4 quét đúng một lần" scans_are "$lenh4" 1

agent_down lenh1
agent_down lenh2
agent_down lenh3
cho="$(lenh "$lenh2")"    # Chờ gửi lúc sao lưu, quét xong sau đó.
bi_bo="$(lenh "$lenh3")"  # Chờ gửi cho tới lúc khôi phục.
bi_huy="$(lenh "$lenh1")" # Chờ gửi lúc sao lưu, bị người dùng huỷ sau đó.
dang_chay="$(lenh "$lenh4")" # Đang chạy lúc sao lưu (KT-LENH-4 còn quét 20 giây một lần), quét xong sau đó.
require "lệnh lần hai của KT-LENH-4 đang chạy" eventually 20 la "$dang_chay" running
command_backup="$tmp/lenh-2.dump"
require "sao lưu lần hai với ba lệnh chờ gửi và một lệnh đang chạy" "$root/scripts/lab-restore.sh" backup "$command_backup" "${compose[@]}"
agent_up lenh2 -e EDR_AGENT_SIM_HOSTNAME=KT-LENH-2
check "sau sao lưu lần hai: KT-LENH-2 quét xong" eventually 30 xong "$cho"
check "sau sao lưu lần hai: KT-LENH-4 quét xong" eventually 60 xong "$dang_chay"
console_curl -b "$admin_jar" -H "X-CSRF-Token: $admin_csrf" -X POST -o /dev/null "$base/api/v1/commands/$bi_huy/cancel"
# Một consumer lạ giữ chỗ trong group của Agent Management: script phải dừng, không mở lại
# dịch vụ, vì group chưa về đầu topic thì kết quả đã nhận sẽ mất. Bỏ consumer rồi chạy lại.
"${compose[@]}" run -d --no-deps --name "$project-chiem-group" --entrypoint rpk redpanda-config \
  topic consume agent.cmdresult -g edr-agent-management-cmdresult-v1 >/dev/null 2>>"$sim_log"
restored="$(EDR_RESTORE_COMMANDS=cancel restore_am "$command_backup" || true)"
check "group còn thành viên: script dừng, dịch vụ chưa mở lại" \
  test "$(grep -c 'không đưa được group edr-agent-management-cmdresult-v1' <<<"$restored")" = 1 -a -z "$(am_running && echo co)"
docker rm -f "$project-chiem-group" >/dev/null
restored="$(EDR_RESTORE_COMMANDS=cancel restore_am "$command_backup" || true)"
require "khôi phục với cancel chạy tới cuối" grep -q '✔ đã khởi động lại agent-gateway agent-management' <<<"$restored"
check "cancel in từng lệnh bị huỷ" test "$(grep -c "^command_id=.* state=cancelled$" <<<"$restored")" = 3
require "mọi service sẵn sàng sau khi khôi phục với cancel" wait_ready
check "cancel: lệnh Agent đã quét vẫn về Xong" eventually 60 xong "$cho"
check "cancel: lệnh đang chạy mà Agent đã quét về Xong" eventually 60 xong "$dang_chay"
for id in "$bi_bo" "$bi_huy"; do
  check "cancel: lệnh chưa gửi là Đã huỷ, lý do khôi phục" \
    command_is "$admin_jar" "$id" '.state == "cancelled" and .cancel_reason == "database_restored"'
done
agent_up lenh3 -e EDR_AGENT_SIM_HOSTNAME=KT-LENH-3
moi="$(lenh "$lenh3")"
check "cancel: lệnh mới của KT-LENH-3 chạy xong" eventually 60 xong "$moi"
check "KT-LENH-3 chỉ quét lệnh sống lại và lệnh mới" eventually 30 scans_are "$lenh3" 2
check "KT-LENH-2 quét đúng hai lần" scans_are "$lenh2" 2
check "kiểm toán ghi lựa chọn của người vận hành" same "$(psql_super edr_agent_management \
  "SELECT count(*) FROM audit_events WHERE actor_type = 'operator' AND action = 'agent_command.cancel' AND details->>'reason' = 'database_restored'")" 3
for name in lenh2 lenh3 lenh4; do agent_down "$name"; done

echo "15. Thời gian từ lúc bấm tới lúc Agent nhận lệnh (Phase 4, Q32)"
# receive_buckets in "số lệnh nhận trong 5 giây" và "tổng số lệnh" từ histogram của
# Agent Management, cách nhau một dấu cách. Số đo bắt đầu lại ở lần khôi phục trên.
receive_buckets() {
  "${compose[@]}" exec -T prometheus wget -qO- 'http://127.0.0.1:9090/api/v1/query?query=edr_agent_command_receive_seconds_bucket' |
    jq -r '[.data.result[] | {le: .metric.le, n: (.value[1] | tonumber)}] | # Prometheus ghi mốc 5 thành "5.0".
      "\(map(select((.le | tonumber?) == 5))[0].n // 0) \(map(select(.le == "+Inf"))[0].n // 0)"'
}
received_all() { local fast total; read -r fast total <<<"$(receive_buckets)" && ((total >= receive_before + 200)); }
for name in lenh1 lenh2 lenh3 lenh4; do
  agent_up "$name" -e EDR_AGENT_SIM_HOSTNAME="${hostnames[$name]}" -e EDR_AGENT_SIM_SCAN_DURATION=0s
done
online() { same "$(console_curl -b "$admin_jar" "$base/api/v1/machines?connection=online&q=KT-LENH" | jq '.items | length')" 4; }
require "bốn Agent online" eventually 60 online
# Prometheus thu 15 giây một lần: chờ một lượt để mốc đầu gồm mọi lệnh trước đó.
sleep 16
read -r fast_before receive_before <<<"$(receive_buckets)"
# Mỗi vòng một đợt bốn Máy: một Máy chỉ có một lệnh quét chưa kết thúc.
rounds=0
for ((round = 1; round <= 50; round++)); do
  batch="$(scan_agents "$admin_jar" "$admin_csrf" "" "$lenh1" "$lenh2" "$lenh3" "$lenh4")"
  same "$(jq -r '[.targets[].result] | unique | join(",")' <<<"$batch")" created || break
  batch_id="$(jq -r '.batch_id' <<<"$batch")"
  batch_done() { same "$(console_curl -b "$admin_jar" "$base/api/v1/commands?batch_id=$batch_id&states=succeeded&limit=100" | jq '.items | length')" 4; }
  deadline=$((SECONDS + 30))
  until batch_done; do ((SECONDS < deadline)) || break 2; sleep 0.2; done
  rounds=$round
done
check "200 lệnh chạy xong ($((rounds * 4)))" same "$rounds" 50
require "Prometheus thu đủ 200 lệnh" eventually 60 received_all
read -r fast total <<<"$(receive_buckets)"
check "p95 không quá 5 giây: $((fast - fast_before))/$((total - receive_before)) lệnh tới Agent trong 5 giây" \
  test $(((fast - fast_before) * 100)) -ge $(((total - receive_before) * 95))
# Chặn Agent Management ghi agent.downlink: lệnh vẫn được tạo, chỉ mất thông báo.
downlink_acl=(--deny-principal User:agent-management --operation write --topic agent.downlink)
require "chặn thông báo trên agent.downlink" redpanda_rpk security acl create "${downlink_acl[@]}"
mat="$(lenh "$lenh1")"
sent_at=$SECONDS
check "mất thông báo: Agent vẫn nhận lệnh và quét xong trong 90 giây" eventually 90 xong "$mat"
echo "    nhận sau tối đa $((SECONDS - sent_at)) giây"
check "thông báo đã mất thật: Agent Management không ghi được agent.downlink" \
  grep -q 'không phát được thông báo Agent' <<<"$("${compose[@]}" logs --since 2m --no-log-prefix agent-management 2>/dev/null)"
redpanda_rpk security acl delete "${downlink_acl[@]}" --no-confirm >/dev/null

# Đường lệnh không đi qua kho sự kiện và cảnh báo (LLD 9.3 mục 10.2).
"${compose[@]}" stop alert-management detection-engine event-normalize event-sink clickhouse >/dev/null 2>&1
khong_kho="$(lenh "$lenh2")"
check "Alert Management, Vector và ClickHouse dừng: lệnh vẫn quét xong" eventually 60 xong "$khong_kho"
"${compose[@]}" up -d --wait clickhouse event-normalize event-sink detection-engine alert-management >/dev/null 2>&1
"${compose[@]}" stop agent-management >/dev/null 2>&1
check "Agent Management dừng: trang Lệnh nhận lỗi tạm thời, không phải danh sách trống" same \
  "$(console_curl -b "$admin_jar" -w ' %{http_code}' "$base/api/v1/commands" | tr -d '\n' | jq -Rr 'capture("\"code\":\"(?<c>[A-Z_]+)\".* (?<h>[0-9]+)$") | "\(.c) \(.h)"')" "TEMPORARILY_UNAVAILABLE 503"
"${compose[@]}" up -d --wait agent-management >/dev/null 2>&1
require "mọi service sẵn sàng sau hai lần dừng" wait_ready
for name in lenh1 lenh2 lenh3 lenh4; do agent_down "$name"; done

echo "13. Sự kiện gốc của cảnh báo: đọc được rồi đã quá hạn lưu (LLD 06.19 mục 6.4)"
# Hạn mới chỉ áp cho dòng ghi sau đó (06.4 mục 4), nên các ca trước không đổi. 150
# giây đủ cho luật quét mỗi 60 giây thấy sự kiện và còn lại một quãng đọc được. Biến
# môi trường của lệnh docker thắng giá trị trong --env-file.
require "đặt hạn lưu telemetry 150 giây" env EDR_EVENT_STORE_RETENTION_TELEMETRY_SECONDS=150 \
  "${compose[@]}" run --rm -T event-store-migrate
han_rule="$(rule_api /rules '{"name":"Ca 13: sự kiện quá hạn","description":"",
  "query":"class_uid=3002 activity_id=1 status_id=2 device.hostname=KT-HAN","every_seconds":60,"window_seconds":0,
  "alert_per_event":false,"entity_fields":[],"group_seconds":86400,"cooldown_seconds":300,"severity_id":3,
  "risk_score":50,"attack":[]}' | jq -r '.rule_id // empty' || true)"
require "tạo luật lọc của ca 13" test -n "$han_rule"
require "bật luật của ca 13" set_mode "$han_rule" alert
out="$(sim han kt05 || true)"
require "KT-HAN gửi ba lần đăng nhập sai (${out:-không có kết quả})" grep -Eq 'acked=3 acked_seq=3$' <<<"$out"
# han_alert in ID cảnh báo của luật ca 13 khi nó đã đủ số lần 3.
han_alert() { alerts "SELECT encode(alert_id, 'hex') FROM alert WHERE rule_id = '$han_rule' AND event_count = 3"; }
han_alerted() { [[ -n "$(han_alert)" ]]; }
require "cảnh báo của KT-HAN tới, số lần 3" eventually 120 han_alerted
han_id="$(han_alert)"
# states in tình trạng đọc của các sự kiện ở tuyến $1 (events: sự kiện mẫu, matches:
# mọi sự kiện lấy từ sổ khớp) của cảnh báo ca 13, cách nhau một dấu cách.
states() { rule_get "/alerts/$han_id/$1" | jq -r '[.items[].state] | join(" ")'; }
states_are() { same "$(states "$1")" "$2"; }
check "ba sự kiện mẫu đọc được khi còn hạn" states_are events "readable readable readable"
check "Xem tất cả đi qua đủ ba sự kiện" states_are matches "readable readable readable"
han_event="$(rule_get "/alerts/$han_id/events" | jq -r '.items[0] | "\(.event_id)?time=\(.time)"' || true)"
check "chi tiết sự kiện mở được và nói luật đã khớp" \
  same "$(rule_get "/events/$han_event" | jq -r '.matched_rules[].rule_id' || true)" "$han_rule"
check "hết hạn thì sự kiện mẫu báo đã quá hạn lưu" eventually 200 states_are events "expired expired expired"
check "sổ khớp còn giữ một ngày và cũng báo đã quá hạn lưu" states_are matches "expired expired expired"
check "chi tiết sự kiện đã quá hạn trả 404" same "$(detail_code "$admin_jar" "$han_event")" 404

for jar in "$admin_jar" "$kt_jar" "$ns_jar"; do
  console_curl -b "$jar" -o /dev/null -X POST -H "X-CSRF-Token: $(console_curl -b "$jar" "$base/api/v1/auth/session" | jq -r '.csrf_token // empty')" \
    "$base/api/v1/auth/logout" || true
done

echo "Phần Compose chạy $((SECONDS - started)) giây."
if ((failed > 0)); then
  echo "$failed kiểm tra KHÔNG đạt"
  exit 1
fi

if [[ "${EDR_LAB_EVENTS_GO_TESTS:-1}" != 0 ]]; then
  echo "Test tích hợp trên kho ghim (seam 2 và 3)"
  # Mỗi test tự dựng container riêng; không dùng project Compose ở trên.
  tests=(
    TestPlanLostAckResendsOnlyUnconfirmed
    TestLostCommitReplyClosesSessionAndAgentSendsOnlyUnconfirmed
    TestGatewayCrashAfterBrokerAckResendKeepsFirstReceivedInfo
    TestBrokerTimeoutKeepsReservationAndResendSplitsByFirstReceivedInfo
    TestPartialBusWriteKeepsCursorAndResendDuplicatesWrittenPart
    TestEventNormalizeSendsRecord43ToDLQWithOriginalEnvelope
    TestDLQToolReplaysAfterMappingFixWhenSourceExpired
    TestEventSinkWritesEverythingAfterClickHouseOutage
    TestEventSinkReplayInDifferentBatchesKeepsLogicalIDs
    TestEventSinkRecoversRecordRejectedByClickHouse
    TestEventNormalizeRecoversRecordRejectedByDLQ
    TestDiskImageWithRetiredQueue
    TestRestoreHoldsWhatStoresSawUntilReconciled
    TestRestoreRetiresIntermediateQueueAndHoldsLatest
    TestRestoreHoldsEveryEpochOfUnreadableAgent
    TestReconcileKeepsHoldWithoutEvidence
    TestOpenSessionWithNewQueueEpoch
    TestEventSearchReadContract
    TestScanHistoryUplink
    TestScanHistoryRetentionReplay
    TestScanHistoryRewindOnlyAllowsSourceGroupPair
    TestVectorPreflightRejectsAnUndersizedScanDLQ
  )
  pattern="^($(IFS='|'; echo "${tests[*]}"))\$"
  (cd "$root" && go test -race -count=1 -timeout 40m -run "$pattern" ./test/integration)
fi
echo "lab-events đạt sau $((SECONDS - started)) giây."
