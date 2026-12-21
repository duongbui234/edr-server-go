#!/usr/bin/env bash
# make lab-load: ba bài thử tải mốc 2B (ticket 19 Phase 2, kế hoạch "Thử tải
# Phase 2B", Q30–Q33), mỗi bài trên một project Compose tạm riêng:
#   steady      100 Agent, 2 sự kiện/giây mỗi Agent, 15 phút.
#   network     99 Agent bị ngắt mạng 5 phút (docker network disconnect khỏi
#               mạng backend), một Agent ở container khác gửi đều suốt bài.
#   clickhouse  100 Agent gửi đều, ClickHouse dừng 5 phút rồi chạy lại.
# Bài có sự cố phát 1 phút trước, 5 phút trong và 5 phút sau sự cố, để thấy
# hệ thống bắt kịp trong 5 phút khi Agent vẫn phát.
#
# Agent giả lập chạy lệnh "load" (internal/agentsim/load.go) trong container
# trên mạng Compose: đo Ack bằng đồng hồ đơn điệu, hỏi Event Search qua API
# Gateway mỗi giây cho ID lấy mẫu tới khi thấy, đọc trang 50 dòng trong 24
# giờ mỗi 5 giây. Script ghi CPU, RAM của từng container và tải máy chủ mỗi
# 10 giây, dung lượng kho mỗi 30 giây, xuất mọi ID trong kho, đối chiếu tập
# ID qua API cho hai Agent, rồi chạy lệnh "load-report" để tính số đo và
# điều kiện đạt Q31–Q32. Kết quả ở EDR_LOAD_OUT_DIR (mặc định
# .lab-load/<giờ UTC>/<bài>/report.md); tệp trạng thái Agent (có khoá riêng)
# bị xoá sau bài.
#
# Biến môi trường (mặc định theo kế hoạch):
#   EDR_LOAD_TESTS            các bài, cách nhau bằng dấu cách ("steady network clickhouse")
#   EDR_LOAD_AGENTS           số Agent (100)
#   EDR_LOAD_RATE             sự kiện/giây mỗi Agent (2)
#   EDR_LOAD_STEADY_SECONDS   thời gian bài steady (900)
#   EDR_LOAD_BEFORE_SECONDS, EDR_LOAD_FAULT_SECONDS, EDR_LOAD_AFTER_SECONDS
#                             trước, trong, sau sự cố (60, 300, 300)
#   EDR_LOAD_LAB_PROJECT      tiền tố project Compose (edr-load-<pid>); project
#                             của một bài là <tiền tố>-<bài>
#   EDR_LOAD_LAB_PORT         cổng HTTPS của API Gateway trên 127.0.0.1 (17443)
#   EDR_LOAD_OUT_DIR          thư mục kết quả
# Các bài dùng chung dải IP cố định của mạng ingress với mọi lab khác, nên
# phải dừng lab đang chạy trước. Bài nào không đạt thì thoát mã 1 sau khi
# chạy hết các bài.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
read -r -a tests <<<"${EDR_LOAD_TESTS:-steady network clickhouse}"
agents="${EDR_LOAD_AGENTS:-100}"
rate="${EDR_LOAD_RATE:-2}"
steady_seconds="${EDR_LOAD_STEADY_SECONDS:-900}"
before_seconds="${EDR_LOAD_BEFORE_SECONDS:-60}"
fault_seconds="${EDR_LOAD_FAULT_SECONDS:-300}"
after_seconds="${EDR_LOAD_AFTER_SECONDS:-300}"
project_base="${EDR_LOAD_LAB_PROJECT:-edr-load-$$}"
# Mỗi bài xoá cả volume của project <tiền tố>-<bài> khi kết thúc: tên trùng
# lab làm việc sẽ xoá dữ liệu của nó, nên dừng trước khi đụng Docker (review
# trục D, P1).
for name in "$project_base" "${tests[@]/#/$project_base-}"; do
  if [[ "$name" == "${COMPOSE_PROJECT_NAME:-edr-lab}" || "$name" == edr-lab ]]; then
    echo "EDR_LOAD_LAB_PROJECT=$project_base cho project $name trùng lab làm việc; chọn tiền tố khác" >&2
    exit 2
  fi
done
port="${EDR_LOAD_LAB_PORT:-17443}"
out_root="${EDR_LOAD_OUT_DIR:-$root/.lab-load/$(date -u +%Y%m%dT%H%M%SZ)}"
base="https://127.0.0.1:$port"
# Mỗi Agent lấy mẫu một trong agents×rate bản ghi: cả bài khoảng một mẫu
# mỗi giây, đủ cho p95 mà không thêm tải đáng kể lên Event Search.
sample_every="${EDR_LOAD_SAMPLE_EVERY:-$((agents * rate))}"
# Container Agent chạy bằng uid của người chạy script để ghi được thư mục
# kết quả bind mount; tệp kết quả thuộc người chạy, không thuộc uid 65532.
user="$(id -u):$(id -g)"

for tool in jq curl docker flock; do
  command -v "$tool" >/dev/null || { echo "lab-load cần $tool" >&2; exit 1; }
done
for t in "${tests[@]}"; do
  [[ "$t" == steady || "$t" == network || "$t" == clickhouse ]] ||
    { echo "bài không có: $t (steady, network, clickhouse)" >&2; exit 1; }
done
((agents >= 2)) || { echo "EDR_LOAD_AGENTS phải từ 2 (bài network cần một Agent gửi đều)" >&2; exit 1; }
mkdir -p "$out_root"

# now_ms in giờ hiện tại theo mili giây Unix (đồng hồ máy chủ, cũng là đồng
# hồ của mọi container trong lab).
now_ms() { date +%s%3N; }

# sleep_until chờ tới giờ Unix $1 (giây).
sleep_until() {
  local left=$(($1 - $(date +%s)))
  if ((left > 0)); then sleep "$left"; fi
}

# run_test chạy một bài $1 trên project riêng, trong subshell để trap dọn
# đúng project của bài khi bài lỗi giữa chừng. Trả 0 khi Agent chạy hết
# không lỗi và load-report báo đạt.
run_test() (
  # Bật lại -e trong subshell: vòng gọi bên dưới tắt -e để chạy tiếp bài sau.
  set -euo pipefail
  local test="$1"
  local project="$project_base-$test"
  local dir="$out_root/$test"
  local tmp
  tmp="$(mktemp -d)"
  local env_file="$tmp/deploy/compose/.env" override="$tmp/override.yaml"
  local -a compose=(docker compose -p "$project" --env-file "$env_file" -f "$root/deploy/compose/compose.yaml" -f "$override")
  local stop_file="$tmp/stop" sampler_pid=""
  mkdir -p "$dir"

  # cleanup dừng bộ lấy mẫu, gỡ container one-off (kể cả Agent đang chạy),
  # dọn project và volume của bài, xoá tệp trạng thái Agent.
  cleanup() {
    local status=$?
    touch "$stop_file"
    if [[ -n "$sampler_pid" ]]; then wait "$sampler_pid" 2>/dev/null || true; fi
    if [[ -f "$override" && -f "$env_file" ]]; then
      if ((status != 0)); then
        "${compose[@]}" logs --tail 60 --no-color >"$dir/compose-tail.log" 2>&1 || true
        echo "  (log cuối của project ở $dir/compose-tail.log)" >&2
      fi
      local -a oneoffs=()
      mapfile -t oneoffs < <(docker ps -aq --filter "label=com.docker.compose.project=$project" \
        --filter "label=com.docker.compose.oneoff=True")
      if ((${#oneoffs[@]})); then docker rm -f "${oneoffs[@]}" >/dev/null 2>&1 || true; fi
      "${compose[@]}" --profile tools down -v --remove-orphans >/dev/null 2>&1 || true
      docker volume ls -q --filter "label=com.docker.compose.project=$project" | xargs -r docker volume rm >/dev/null 2>&1 || true
    fi
    # Tệp trạng thái chứa khoá riêng của Agent: không để lại trong kết quả.
    find "$dir" -name 'agent-*.db*' -delete 2>/dev/null || true
    rm -rf "$tmp"
  }
  trap cleanup EXIT

  # am_cli chạy lệnh quản trị của Agent Management trong container.
  am_cli() { "${compose[@]}" exec -T agent-management /app/edr-agent-management "$@"; }

  # clickhouse_sql chạy câu SQL $1 bằng tài khoản quản trị của lab.
  clickhouse_sql() {
    "${compose[@]}" exec -T -e CLICKHOUSE_PASSWORD="$EDR_CLICKHOUSE_PASSWORD" clickhouse \
      clickhouse-client --host 127.0.0.1 --user "$EDR_CLICKHOUSE_USER" -q "$1"
  }

  # redpanda_rpk chạy rpk bằng danh tính cấp quyền của lab qua TLS và SCRAM
  # (như lab-events), để đọc dung lượng thật của từng topic cuối bài.
  redpanda_rpk() {
    timeout 60 "${compose[@]}" exec -T -e RPK_USER=edr_provision -e RPK_PASS="$EDR_KAFKA_PROVISION_PASSWORD" \
      -e RPK_SASL_MECHANISM=SCRAM-SHA-256 -e RPK_TLS_CA=/etc/edr/store-tls/ca.crt \
      -e RPK_ADMIN_TLS_CA=/etc/edr/store-tls/ca.crt -e RPK_ADMIN_HOSTS=127.0.0.1:9644 \
      -e RPK_BROKERS=redpanda:9092 -e RPK_GLOBALS_COMMAND_TIMEOUT=30s redpanda rpk "$@"
  }

  # console_curl gọi API Gateway như trình duyệt cùng origin (-k: chứng chỉ tự ký của lab).
  console_curl() { curl -sk --max-time 60 -H "Origin: $base" "$@"; }

  # login đăng nhập $1 bằng mật khẩu $2 vào jar $3, in token CSRF. JSON dựng
  # bằng jq từ biến môi trường để mật khẩu không nằm trong danh sách tiến trình.
  login() {
    USERNAME="$1" PASSWORD="$2" jq -cn '{username: env.USERNAME, password: env.PASSWORD}' |
      console_curl -c "$3" -H 'Content-Type: application/json' --data-binary @- "$base/api/v1/auth/login" |
      jq -r '.csrf_token // empty'
  }

  # make_reader tạo tài khoản read_only $1 qua API của Administrator, đổi mật
  # khẩu tạm như người dùng thật và in mật khẩu mới. Mỗi tiến trình tải một
  # tài khoản, vì Event Search giới hạn hai truy vấn đồng thời mỗi người dùng.
  # Chạy trong $(…) nên -e không áp: mỗi bước tự trả 1 khi lỗi.
  make_reader() {
    local temporary final jar="$tmp/$1.jar" csrf
    temporary="tam-$(head -c 18 /dev/urandom | base64 | tr -d '/+=')"
    final="tai-$(head -c 18 /dev/urandom | base64 | tr -d '/+=')"
    USERNAME="$1" PASSWORD="$temporary" jq -cn '{username: env.USERNAME, role: "read_only", temporary_password: env.PASSWORD}' |
      console_curl -b "$admin_jar" -H "X-CSRF-Token: $admin_csrf" -H 'Content-Type: application/json' \
        --data-binary @- "$base/api/v1/users" | jq -e '.user_id' >/dev/null || return 1
    csrf="$(login "$1" "$temporary" "$jar")"
    [[ -n "$csrf" ]] || return 1
    CURRENT="$temporary" NEW="$final" jq -cn '{current_password: env.CURRENT, new_password: env.NEW}' |
      console_curl -b "$jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' --data-binary @- \
        -o /dev/null -w '%{http_code}' "$base/api/v1/auth/password/change" | grep -qx 204 || return 1
    echo "$final"
  }

  # sim_run chạy agent-sim trên mạng Compose với thư mục kết quả $2 mount ở
  # /load. $1 = tên container ("-" để chạy một lần rồi xoá), $3 = lệnh con,
  # phần còn lại = tham số "compose run" (-e …). Token và mật khẩu đi qua
  # môi trường của lệnh docker, không nằm trong danh sách đối số.
  sim_run() {
    local name="$1" run_dir="$2" cmd="$3"
    shift 3
    local -a mode=(--rm -T)
    if [[ "$name" != - ]]; then mode=(-d --name "$name"); fi
    EDR_AGENT_SIM_ENROLL_TOKEN="$token" "${compose[@]}" run "${mode[@]}" --no-deps --user "$user" \
      -v "$run_dir:/load" -e EDR_AGENT_SIM_LOAD_DIR=/load -e EDR_AGENT_SIM_ENROLL_TOKEN \
      -e EDR_AGENT_SIM_LOAD_RATE="$rate" "$@" agent-sim "$cmd"
  }

  # sample_resources ghi CPU, RAM từng container của project (stats.tsv), tải
  # và CPU máy chủ (host.tsv) mỗi 10 giây, dung lượng kho và tệp Agent
  # (disk.tsv, KiB) mỗi 30 giây, tới khi có tệp $stop_file.
  sample_resources() {
    # Lỗi một lần đo (container đang dừng) không được dừng bộ lấy mẫu.
    set +e
    local i=0 ts spent load1 _rest _cpu us ni sy id io irq sirq st _x memavail
    while [[ ! -e "$stop_file" ]]; do
      ts="$(now_ms)"
      mapfile -t ids < <(docker ps -q --filter "label=com.docker.compose.project=$project")
      if ((${#ids[@]})); then
        docker stats --no-stream --format '{{.Name}}\t{{.CPUPerc}}\t{{.MemUsage}}' "${ids[@]}" 2>/dev/null |
          sed "s/^/$ts\t/" >>"$dir/stats.tsv" || true
      fi
      read -r load1 _rest </proc/loadavg
      # Dòng "cpu" tổng của /proc/stat: jiffies tích luỹ; load-report lấy
      # hiệu hai lần đo để ra phần trăm CPU bận của máy chủ.
      read -r _cpu us ni sy id io irq sirq st _x </proc/stat
      memavail="$(awk '/^MemAvailable:/ {print $2}' /proc/meminfo)"
      printf '%s\t%s\t%s\t%s\t%s\n' "$ts" "$load1" "$((us + ni + sy + id + io + irq + sirq + st))" \
        "$((id + io))" "$memavail" >>"$dir/host.tsv"
      if ((i % 3 == 0)); then
        local kib
        kib="$("${compose[@]}" exec -T redpanda du -sk /var/lib/redpanda/data 2>/dev/null | cut -f1)" &&
          printf '%s\tredpanda\t%s\n' "$ts" "$kib" >>"$dir/disk.tsv" || true
        kib="$("${compose[@]}" exec -T clickhouse du -sk /var/lib/clickhouse 2>/dev/null | cut -f1)" &&
          printf '%s\tclickhouse\t%s\n' "$ts" "$kib" >>"$dir/disk.tsv" || true
        kib="$(du -sk "$dir" 2>/dev/null | cut -f1)" && printf '%s\tagent-sim\t%s\n' "$ts" "$kib" >>"$dir/disk.tsv" || true
      fi
      i=$((i + 1))
      spent=$((($(now_ms) - ts) / 1000))
      sleep "$((spent < 10 ? 10 - spent : 1))"
    done
  }

  # list_items in mọi sự kiện (JSON mỗi dòng) jar $1 thấy với query $2, đi hết
  # các trang theo next_cursor.
  list_items() {
    local cursor="" body
    while :; do
      body="$(console_curl -b "$1" "$base/api/v1/events?$2${cursor:+&cursor=$cursor}")" || return 1
      jq -ce '.items[]' <<<"$body" 2>/dev/null || jq -e '.items == []' <<<"$body" >/dev/null || return 1
      cursor="$(jq -r '.next_cursor // empty' <<<"$body")"
      [[ -n "$cursor" ]] || return 0
    done
  }

  # Môi trường tạm: .env với mật khẩu ngẫu nhiên và bộ chứng chỉ kho riêng.
  mkdir -p "$tmp/scripts" "$tmp/deploy/compose"
  cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
  cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
  bash "$tmp/scripts/lab-env.sh" >/dev/null
  export EDR_STORE_TLS_DIR="$tmp/deploy/compose/store-tls"
  # Agent chỉ chạy từ mạng Compose; HTTPS duy nhất trên loopback với origin
  # chính xác. Trần đăng ký theo IP nâng lên cho bài thử: 100 Agent giả lập
  # chung một IP container, khác Máy thật mỗi Máy một IP; trần tổng giữ nguyên.
  cat >"$override" <<YAML
services:
  agent-gateway:
    ports: !reset []
    environment:
      EDR_AGENT_GATEWAY_ENROLL_PER_IP_PER_MINUTE: '1000'
  api-gateway:
    environment:
      EDR_API_GATEWAY_ORIGIN: '$base'
    ports: !override ['127.0.0.1:$port:8443']
  identity-access:
    environment:
      EDR_IDENTITY_ACCESS_CONSOLE_ORIGIN: '$base'
YAML
  set -a
  # shellcheck disable=SC1090 # đường dẫn tính lúc chạy
  source "$env_file"
  set +a

  echo "[$test] dựng lab tạm $project"
  # Log dựng lab và chạy container vào setup.log để màn hình chỉ còn kết quả.
  "${compose[@]}" build agent-sim >>"$dir/setup.log" 2>&1
  "${compose[@]}" up -d --build --wait --wait-timeout 300 >>"$dir/setup.log" 2>&1
  local svc deadline=$((SECONDS + 120))
  for svc in agent-management agent-gateway identity-access event-search api-gateway; do
    until "${compose[@]}" exec -T "$svc" "/app/edr-$svc" healthcheck >/dev/null 2>&1; do
      ((SECONDS < deadline)) || { echo "[$test] $svc chưa sẵn sàng" >&2; return 1; }
      sleep 1
    done
  done

  am_cli group create --name "Thử tải" >/dev/null
  local token
  token="$(am_cli token create --group "Thử tải" --max-uses "$agents" --ttl 2h)"
  local admin_pw admin_jar="$tmp/admin.jar" admin_csrf
  admin_pw="load-$(head -c 18 /dev/urandom | base64 | tr -d '/+=')"
  "${compose[@]}" exec -T identity-access /app/edr-identity-access admin init \
    --username edr-load-admin --password-file /dev/stdin <<<"$admin_pw" >/dev/null
  admin_csrf="$(login edr-load-admin "$admin_pw" "$admin_jar")"
  [[ -n "$admin_csrf" ]] || { echo "[$test] Administrator không đăng nhập được" >&2; return 1; }
  # Identity & Access chỉ cho đăng nhập từ các dải trong chính sách bảo mật
  # (allowed_admin_cidrs, mặc định chỉ loopback qua ingress). Bộ đo chạy trên
  # mạng backend của project, dải do Docker cấp, nên Administrator thêm dải
  # đó qua API chính sách, như người vận hành thêm dải IP của máy họ dùng.
  local backend_subnet policy
  backend_subnet="$(docker network inspect -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' "${project}_backend" | awk '{print $1}')"
  policy="$(console_curl -b "$admin_jar" "$base/api/v1/security-policy" |
    jq -ce --arg cidr "$backend_subnet" '.allowed_admin_cidrs += [$cidr]')"
  [[ "$(console_curl -b "$admin_jar" -H "X-CSRF-Token: $admin_csrf" -H 'Content-Type: application/json' -X PUT \
    --data-binary "$policy" -o /dev/null -w '%{http_code}' "$base/api/v1/security-policy")" == 200 ]] ||
    { echo "[$test] không thêm được dải $backend_subnet vào chính sách đăng nhập" >&2; return 1; }
  "${compose[@]}" cp api-gateway:/etc/edr/console-tls/tls.crt "$dir/console.crt" >/dev/null 2>&1

  # Hai nhóm Agent của bài: network tách 99 Agent bị ngắt (cut) và một Agent
  # gửi đều (steady) vào hai container; bài khác một container (all).
  local -a runs firsts counts
  if [[ "$test" == network ]]; then
    runs=(cut steady); firsts=(1 "$agents"); counts=($((agents - 1)) 1)
  else
    runs=(all); firsts=(1); counts=("$agents")
  fi
  local duration=$((before_seconds + fault_seconds + after_seconds))
  if [[ "$test" == steady ]]; then duration="$steady_seconds"; fi

  local i reader_pw
  echo "[$test] đăng ký $agents Agent"
  for i in "${!runs[@]}"; do
    mkdir -p "$dir/${runs[$i]}"
    sim_run - "$dir/${runs[$i]}" load-enroll -e EDR_AGENT_SIM_LOAD_AGENTS="${counts[$i]}" \
      -e EDR_AGENT_SIM_LOAD_FIRST_INDEX="${firsts[$i]}" >>"$dir/setup.log" 2>&1
  done

  # Giờ bắt đầu chung cho mọi container, đủ xa để mọi Agent mở xong phiên.
  local start=$(($(date +%s) + 45)) start_at
  start_at="$(date -u -d "@$start" +%Y-%m-%dT%H:%M:%SZ)"
  for i in "${!runs[@]}"; do
    cp "$dir/console.crt" "$dir/${runs[$i]}/console.crt"
    reader_pw="$(make_reader "load-${runs[$i]}")" ||
      { echo "[$test] không tạo được tài khoản đọc load-${runs[$i]}" >&2; return 1; }
    # Chỉ container không bị ngắt mạng đọc trang 24 giờ: trang đọc khi mạng
    # của chính bộ đo bị cắt không nói gì về Event Search.
    local page_interval=5s
    if [[ "${runs[$i]}" == cut ]]; then page_interval=0s; fi
    EDR_AGENT_SIM_LOAD_API_PASSWORD="$reader_pw" sim_run "$project-load-${runs[$i]}" "$dir/${runs[$i]}" load \
      -e EDR_AGENT_SIM_LOAD_AGENTS="${counts[$i]}" -e EDR_AGENT_SIM_LOAD_FIRST_INDEX="${firsts[$i]}" \
      -e EDR_AGENT_SIM_LOAD_DURATION="${duration}s" -e EDR_AGENT_SIM_LOAD_START_AT="$start_at" \
      -e EDR_AGENT_SIM_LOAD_API_URL=https://api-gateway:8443 -e EDR_AGENT_SIM_LOAD_API_ORIGIN="$base" \
      -e EDR_AGENT_SIM_LOAD_API_CA_FILE=/load/console.crt -e EDR_AGENT_SIM_LOAD_API_USER="load-${runs[$i]}" \
      -e EDR_AGENT_SIM_LOAD_API_PASSWORD -e EDR_AGENT_SIM_LOAD_SAMPLE_EVERY="$sample_every" \
      -e EDR_AGENT_SIM_LOAD_PAGE_INTERVAL="$page_interval" >>"$dir/setup.log" 2>&1
  done
  sample_resources &
  sampler_pid=$!

  local fault_start=0 fault_end=0
  {
    echo "TEST=$test"
    echo "PROJECT=$project"
    echo "AGENTS=$agents"
    echo "RATE=$rate"
    echo "START_MS=$((start * 1000))"
    echo "END_MS=$(((start + duration) * 1000))"
    echo "HOST_CPUS=$(nproc)"
    echo "HOST_MEM_KB=$(awk '/^MemTotal:/ {print $2}' /proc/meminfo)"
    echo "HOST_LOAD_BEFORE=$(cut -d' ' -f1-3 /proc/loadavg)"
    echo "COMMIT=$(git -C "$root" rev-parse --short HEAD 2>/dev/null || echo unknown)"
  } >"$dir/meta.env"
  echo "[$test] phát từ $start_at trong $duration giây"
  if [[ "$test" != steady ]]; then
    sleep_until $((start + before_seconds))
    fault_start="$(now_ms)"
    if [[ "$test" == network ]]; then
      docker network disconnect "${project}_backend" "$project-load-cut"
      echo "[$test] đã ngắt mạng 99 Agent"
    else
      "${compose[@]}" stop clickhouse >/dev/null 2>&1
      echo "[$test] đã dừng ClickHouse"
    fi
    sleep_until $((start + before_seconds + fault_seconds))
    if [[ "$test" == network ]]; then
      docker network connect "${project}_backend" "$project-load-cut"
    else
      "${compose[@]}" start clickhouse >/dev/null 2>&1
    fi
    # Mốc phục hồi lấy sau khi lệnh xong: thời gian ClickHouse khởi động
    # tính vào thời gian bắt kịp, không được bỏ ra.
    fault_end="$(now_ms)"
    echo "[$test] đã phục hồi"
    {
      echo "FAULT_START_MS=$fault_start"
      echo "FAULT_END_MS=$fault_end"
      if [[ "$test" == network ]]; then echo "FAULT_RUN=cut"; echo "STEADY_RUN=steady"; fi
    } >>"$dir/meta.env"
  fi

  local rc sim_failed=0 name
  for i in "${!runs[@]}"; do
    name="$project-load-${runs[$i]}"
    # Trần chờ (review trục D, P7): hết giờ phát, hạn gửi nốt và hỏi tiếp
    # mẫu của simulator (mỗi thứ 2 phút), cộng biên; quá trần thì coi
    # container treo, dừng nó và tính là lỗi thay vì treo cả lượt.
    local wait_left=$((start + duration + 600 - $(date +%s)))
    if ! rc="$(timeout "$((wait_left > 60 ? wait_left : 60))" docker wait "$name")"; then
      echo "[$test] ${runs[$i]}: container không dừng trong hạn" >&2
      docker stop "$name" >/dev/null 2>&1 || true
      rc=124
    fi
    docker logs "$name" >"$dir/${runs[$i]}/sim.log" 2>&1 || true
    grep -E '^load agents=' "$dir/${runs[$i]}/sim.log" | sed "s/^/[$test] ${runs[$i]}: /" || true
    docker rm "$name" >/dev/null
    if ((rc != 0)); then
      echo "[$test] ${runs[$i]} thoát mã $rc: $(tail -n 1 "$dir/${runs[$i]}/sim.log")" >&2
      sim_failed=1
    fi
  done

  # Kho ghi sau Ack vài giây: chờ số ID logic bằng tổng mốc đã Ack, tối đa 3 phút.
  local acked logical
  acked="$(awk -F, 'FNR > 1 { s += $6 } END { print s + 0 }' "$dir"/*/agents.csv)"
  deadline=$((SECONDS + 180))
  until logical="$(clickhouse_sql "SELECT uniqExact(event_id) FROM edr.events" 2>/dev/null)" && ((logical >= acked)); do
    ((SECONDS < deadline)) || break
    sleep 2
  done
  echo "[$test] kho có ${logical:-?} ID logic, Agent đã nhận Ack $acked bản ghi"
  touch "$stop_file"
  wait "$sampler_pid" 2>/dev/null || true
  sampler_pid=""
  clickhouse_sql "SELECT event_id, agent_id, queue_epoch, record_seq, toUnixTimestamp64Milli(min(time)),
      toUnixTimestamp64Milli(min(ingest_time)), toUnixTimestamp64Milli(min(received_at)), count()
    FROM edr.events GROUP BY event_id, agent_id, queue_epoch, record_seq FORMAT TSV" >"$dir/store.tsv"
  clickhouse_sql "SELECT sum(rows), sum(bytes_on_disk) FROM system.parts
    WHERE active AND database = 'edr' AND table = 'events' FORMAT TSV" >"$dir/parts.tsv"
  # Byte thật của log từng topic (R6: dung lượng bus cần cho phần tồn). "du"
  # ở disk.tsv gồm cả phần Redpanda cấp trước cho segment nên không dùng
  # được để tính byte mỗi sự kiện.
  redpanda_rpk cluster logdirs describe --aggregate-into topic >"$dir/topics.txt" 2>>"$dir/setup.log" ||
    echo "[$test] không đọc được dung lượng topic" >&2

  # "Không đếm trùng sự kiện logic": tập ID Event Search trả cho Agent đầu
  # và Agent cuối (Agent gửi đều của bài network) phải đúng bằng tập ID logic
  # trong kho, mỗi ID một lần.
  local from to agent_id index
  from="$(date -u -d "@$((start - 300))" +%Y-%m-%dT%H:%M:%S.000Z)"
  to="$(date -u -d "@$((start + duration + 300))" +%Y-%m-%dT%H:%M:%S.000Z)"
  : >"$dir/api-check.tsv"
  for index in 1 "$agents"; do
    agent_id="$(awk -F, -v want="$index" 'FNR > 1 && $1 == want { print $3 }' "$dir"/*/agents.csv)"
    [[ -n "$agent_id" ]] || continue
    list_items "$admin_jar" "agent_id=$agent_id&time_basis=event&from=$from&to=$to&limit=200" |
      jq -r '.event_id' | sort >"$tmp/api-ids" || true
    awk -F'\t' -v a="$agent_id" '$2 == a { print $1 }' "$dir/store.tsv" | sort -u >"$tmp/store-ids"
    printf '%s\t%s\t%s\t%s\t%s\n' "$index" "$agent_id" "$(wc -l <"$tmp/api-ids")" "$(sort -u "$tmp/api-ids" | wc -l)" \
      "$(comm -3 "$tmp/api-ids" "$tmp/store-ids" | wc -l)" >>"$dir/api-check.tsv"
  done
  echo "HOST_LOAD_AFTER=$(cut -d' ' -f1-3 /proc/loadavg)" >>"$dir/meta.env"

  # Tính số đo và điều kiện đạt bằng lệnh load-report trong image agent-sim,
  # không cần mạng.
  local report_rc=0
  docker run --rm --network none --user "$user" -v "$dir:/report" -e EDR_AGENT_SIM_LOAD_REPORT_DIR=/report \
    edr-agent-sim:dev load-report || report_rc=$?
  ((sim_failed == 0 && report_rc == 0))
)

failed=0
for test in "${tests[@]}"; do
  # Tắt -e quanh lời gọi để một bài lỗi không bỏ các bài sau; trong
  # run_test -e được bật lại (bash bỏ qua -e của hàm gọi trong "if" hay "||").
  set +e
  run_test "$test"
  rc=$?
  set -e
  if ((rc != 0)); then
    failed=$((failed + 1))
  fi
done
echo "Kết quả ở $out_root"
if ((failed > 0)); then
  echo "$failed bài KHÔNG đạt"
  exit 1
fi
