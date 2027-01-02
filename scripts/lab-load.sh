#!/usr/bin/env bash
# make lab-load: ba bài thử tải mốc 2B (ticket 19 Phase 2, kế hoạch "Thử tải
# Phase 2B", Q30–Q33) và một bài thử tải phát hiện (ticket 20 Phase 3; LLD 06.16
# mục 13, ca 5), một bài đổi policy (ticket 24 Phase 4; LLD 9.3 mục 29) và một bài cả
# nhóm cùng tải gói, mỗi bài trên một project Compose tạm riêng:
#   steady      100 Agent, 2 sự kiện/giây mỗi Agent, 15 phút.
#   network     99 Agent bị ngắt mạng 5 phút (docker network disconnect khỏi
#               mạng backend), một Agent ở container khác gửi đều suốt bài.
#   clickhouse  100 Agent gửi đều, ClickHouse dừng 5 phút rồi chạy lại.
#   detection   tải như steady, trong khi 50 luật lọc và 10 luật đếm đang bật.
#               Đạt khi luật chậm nhất trễ dưới 10 giây, không có khoảng trống
#               phát hiện, và Ack, tra cứu vẫn đạt ngưỡng của bài steady.
#   policy      tải như steady qua hai Agent Gateway. Sau một quãng không đổi gì,
#               đổi policy nhóm gốc ba lần cách nhau, rồi hai lần sát nhau. Mỗi lần
#               đổi lịch quét và cả danh sách loại trừ, dài gần hết trần (LLD 9.4). Đạt
#               khi lần nào Agent cuối cũng báo đã áp trong 60 giây, mọi Agent
#               dừng ở bản cuối, và Ack lúc đổi không xấu hơn lúc không đổi.
#   download    tải đều một quãng, rồi mọi Agent cùng tải một gói 100 MB, mỗi Agent chờ
#               ngẫu nhiên trong 1 phút (ticket 11 Phase 6; LLD 06.21 mục 11). Đường ra
#               của cổng Agent bị bóp ở 1 Gbit/s: không bóp thì mạng nội bộ của Docker
#               nhanh tới mức gần như không bao giờ có hai Agent tải cùng lúc. Đạt khi
#               mọi Agent tải xong trong 10 phút và Ack p95 lúc tải không quá 1,2 lần lúc
#               tải đều của chính lượt đó (Q35). Bài này không nằm trong danh sách mặc
#               định: nó đo một trần đã chọn xong, chỉ cần chạy lại khi đổi trần, đổi cách
#               Gateway gửi gói hay đổi đường ghi sự kiện.
#   content     bộ nhận diện 300 MB gồm 100 tệp (ticket 16 Phase 6; 06.20 mục 24; Q35). Mọi Agent chạy bản cũ,
#               tải đều một quãng, rồi Administrator bấm Phát hành bản đổi 2 tệp; Agent tải qua Gateway, xin phép, nạp
#               và báo trong Status. Đạt khi mọi Agent chỉ tải 2 tệp và lên bản mới trong 10 phút. Đường ra của cổng
#               Agent bóp như bài download. Vì 100 Máy giả chung một đĩa, tệp của bản cũ và tệp không đổi được hard
#               link thay vì tải và chép (internal/agentsim/load_rollout.go). Không nằm trong danh sách mặc định.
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
#   EDR_LOAD_TESTS            các bài, cách nhau bằng dấu cách ("steady network clickhouse detection policy")
#   EDR_LOAD_AGENTS           số Agent (100)
#   EDR_LOAD_RATE             sự kiện/giây mỗi Agent (2)
#   EDR_LOAD_STEADY_SECONDS   thời gian bài steady và detection (900)
#   EDR_LOAD_FILTER_RULES     số luật lọc của bài detection (50; trần 200)
#   EDR_LOAD_COUNT_RULES      số luật đếm của bài detection (10; trần 50). Mười luật
#                             đầu chạy mỗi 5 giây, phần còn lại mỗi 60 giây.
#   EDR_LOAD_BEFORE_SECONDS, EDR_LOAD_FAULT_SECONDS, EDR_LOAD_AFTER_SECONDS
#                             trước, trong, sau sự cố (60, 300, 300)
#   EDR_LOAD_POLICY_QUIET_SECONDS, EDR_LOAD_POLICY_STEP_SECONDS
#                             bài policy: quãng không đổi gì ở đầu, và quãng dành cho
#                             mỗi lần đổi (120, 75). Bài dài bằng quãng đầu cộng bốn
#                             lần đổi, tức 420 giây.
#   EDR_LOAD_POLICY_ENTRIES   bài policy: số mục loại trừ quét của nhóm gốc (500, là trần),
#                             mỗi mục là một đường dẫn khoảng 1.000 byte.
#   EDR_LOAD_DOWNLOAD_LIMIT   bài download: EDR_AGENT_GATEWAY_MAX_DOWNLOADS của Gateway (32)
#   EDR_LOAD_DOWNLOAD_MBIT    bài download: đường ra của cổng Agent, Mbit/s (1000; 0 là không
#                             bóp). Cần nhân Linux có sch_prio, sch_tbf và cls_u32.
#   EDR_LOAD_DOWNLOAD_BYTES   bài download: cỡ tệp chính của gói (100000000)
#   EDR_LOAD_DOWNLOAD_QUIET_SECONDS, EDR_LOAD_DOWNLOAD_SPREAD_SECONDS, EDR_LOAD_DOWNLOAD_SECONDS
#                             bài download: quãng tải đều làm nền, khoảng chờ ngẫu nhiên của mỗi
#                             Agent, và thời gian vẫn phát sự kiện tính từ lúc giao gói
#                             (180, 60, 660). Agent nào chưa xong lúc hết bài thì bài không đạt.
#   EDR_LOAD_CONTENT_JITTER   bài content: EDR_AGENT_MANAGEMENT_CONTENT_JITTER (5m, mặc định của sản phẩm; lab thường
#                             đặt 5s)
#   EDR_LOAD_CONTENT_FILE_BYTES  bài content: cỡ mỗi tệp trong 100 tệp (3000000, cả gói 300 MB)
#   EDR_LOAD_CONTENT_QUIET_SECONDS, EDR_LOAD_CONTENT_SECONDS
#                             bài content: từ lúc bắt đầu phát tới lúc bấm Phát hành bản mới, và thời gian vẫn phát
#                             sự kiện sau đó (420, 660). Quãng đầu gồm cả lúc Agent nạp bản cũ.
#   Bài content dùng chung EDR_LOAD_DOWNLOAD_LIMIT và EDR_LOAD_DOWNLOAD_MBIT.
#   EDR_LOAD_LAB_PROJECT      tiền tố project Compose (edr-load-<pid>); project
#                             của một bài là <tiền tố>-<bài>
#   EDR_LOAD_LAB_PORT         cổng HTTPS của API Gateway trên 127.0.0.1 (17443)
#   EDR_LOAD_OUT_DIR          thư mục kết quả
# Các bài dùng chung dải IP cố định của mạng ingress với mọi lab khác, nên
# phải dừng lab đang chạy trước. Bài nào không đạt thì thoát mã 1 sau khi
# chạy hết các bài.
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
read -r -a tests <<<"${EDR_LOAD_TESTS:-steady network clickhouse detection policy}"
agents="${EDR_LOAD_AGENTS:-100}"
rate="${EDR_LOAD_RATE:-2}"
steady_seconds="${EDR_LOAD_STEADY_SECONDS:-900}"
before_seconds="${EDR_LOAD_BEFORE_SECONDS:-60}"
fault_seconds="${EDR_LOAD_FAULT_SECONDS:-300}"
after_seconds="${EDR_LOAD_AFTER_SECONDS:-300}"
filter_rules="${EDR_LOAD_FILTER_RULES:-50}"
count_rules="${EDR_LOAD_COUNT_RULES:-10}"
policy_quiet="${EDR_LOAD_POLICY_QUIET_SECONDS:-120}"
policy_step="${EDR_LOAD_POLICY_STEP_SECONDS:-75}"
policy_entries="${EDR_LOAD_POLICY_ENTRIES:-500}"
download_limit="${EDR_LOAD_DOWNLOAD_LIMIT:-32}"
download_mbit="${EDR_LOAD_DOWNLOAD_MBIT:-1000}"
download_bytes="${EDR_LOAD_DOWNLOAD_BYTES:-100000000}"
download_quiet="${EDR_LOAD_DOWNLOAD_QUIET_SECONDS:-180}"
download_spread="${EDR_LOAD_DOWNLOAD_SPREAD_SECONDS:-60}"
download_seconds="${EDR_LOAD_DOWNLOAD_SECONDS:-660}"
# Phiên bản của gói thử; project nào cũng có kho riêng nên không trùng với ai.
download_version=1.1.0
content_jitter="${EDR_LOAD_CONTENT_JITTER:-5m}"
content_file_bytes="${EDR_LOAD_CONTENT_FILE_BYTES:-3000000}"
content_quiet="${EDR_LOAD_CONTENT_QUIET_SECONDS:-420}"
content_seconds="${EDR_LOAD_CONTENT_SECONDS:-660}"
# Số tệp của gói và số tệp đổi giữa hai bản là số của Q35, không phải tham số.
content_files=100
content_changed=2
content_old=1.1.0
content_new=1.2.0
# Nhóm gốc "Toàn tổ chức", ID cố định do migration 00025 của Agent Management tạo.
root_group=00000000-0000-4000-8000-000000000001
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
  [[ "$t" == steady || "$t" == network || "$t" == clickhouse || "$t" == detection || "$t" == policy || "$t" == download || "$t" == content ]] ||
    { echo "bài không có: $t (steady, network, clickhouse, detection, policy, download, content)" >&2; exit 1; }
done
# Mỗi lần đổi được chờ policy_step trừ 5 giây. Chờ ngắn hơn ngưỡng 60 giây thì một
# lần chậm không có số đo.
((policy_step >= 66)) || { echo "EDR_LOAD_POLICY_STEP_SECONDS phải từ 66" >&2; exit 1; }
((policy_entries >= 1 && policy_entries <= 500)) || { echo "EDR_LOAD_POLICY_ENTRIES phải từ 1 tới 500" >&2; exit 1; }
((agents >= 2)) || { echo "EDR_LOAD_AGENTS phải từ 2 (bài network cần một Agent gửi đều)" >&2; exit 1; }
mkdir -p "$out_root"

# filter_query in truy vấn của luật lọc thứ $1. Năm luật đầu khớp đều đặn với tải
# của bộ sinh (internal/agentsim/load_content.go), để đường ghi kết quả, cooldown và
# outbox cũng chịu tải. Phần còn lại không khớp gì nhưng vẫn phải đọc trường trong
# JSON của từng lớp sự kiện, như đa số luật thật.
filter_query() {
  case "$1" in
  1) echo 'class_uid=3002 activity_id=1 status_id=2 user.name="*administrator"' ;;
  2) echo 'class_uid=3002 activity_id=1 status_id=2 src_endpoint.ip="203.0.113.5"' ;;
  3) echo 'class_uid=1007 activity_id=1 process.cmd_line="*--lab*"' ;;
  4) echo 'class_uid=4001 dst_endpoint.port=443' ;;
  5) echo 'class_uid=1006 job.name="LabJob"' ;;
  *)
    local -a quiet=(
      "class_uid=1007 activity_id=1 process.cmd_line=\"*khong-co-$1*\""
      "class_uid=1007 activity_id=1 process.name=\"khong-co-$1.exe\""
      "class_uid=1001 file.path=\"*khong-co-$1*\""
      "class_uid=1005 module.file.path=\"*khong-co-$1*\""
      "class_uid=4001 dst_endpoint.ip=\"203.0.113.$(($1 % 250))\""
      "class_uid=3002 user.name=\"*khong-co-$1*\""
      "class_uid=201004 win_service.cmd_line=\"*khong-co-$1*\""
      "class_uid=1006 job.cmd_line=\"*khong-co-$1*\""
    )
    echo "${quiet[$(($1 % ${#quiet[@]}))]}"
    ;;
  esac
}

# Truy vấn của luật đếm, cửa sổ 10 phút. Tải có khoảng 25 lần đăng nhập sai mỗi
# giây từ bốn IP, nên phần lớn ngưỡng bị vượt như đang có đợt dò mật khẩu.
count_queries=(
  'class_uid=3002 activity_id=1 status_id=2 | stats count by src_endpoint.ip | where count >= 10'
  'class_uid=3002 activity_id=1 status_id=2 | stats count by src_endpoint.ip | where count >= 100'
  'class_uid=3002 activity_id=1 status_id=2 | stats count by src_endpoint.ip | where count >= 500'
  'class_uid=3002 activity_id=1 status_id=2 | stats count by user.name | where count >= 10'
  'class_uid=3002 activity_id=1 status_id=2 | stats count by user.name | where count >= 100'
  'class_uid=3002 activity_id=1 status_id=2 | stats count by user.name | where count >= 500'
  'class_uid=3002 activity_id=1 status_id=1 | stats count by user.name | where count >= 500'
  'class_uid=3002 activity_id=1 status_id=2 user.name="*administrator" | stats count by src_endpoint.ip | where count >= 50'
  'class_uid=1007 activity_id=1 | stats count by device.hostname | where count >= 100'
  'class_uid=4001 | stats count by dst_endpoint.ip | where count >= 500'
)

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
  local stop_file="$tmp/stop" sampler_pid="" lag_pid="" rollout_pid=""
  mkdir -p "$dir"

  # cleanup dừng bộ lấy mẫu, gỡ container one-off (kể cả Agent đang chạy),
  # dọn project và volume của bài, xoá tệp trạng thái Agent.
  cleanup() {
    local status=$?
    touch "$stop_file"
    if [[ -n "$sampler_pid" ]]; then wait "$sampler_pid" 2>/dev/null || true; fi
    if [[ -n "$lag_pid" ]]; then wait "$lag_pid" 2>/dev/null || true; fi
    if [[ -n "$rollout_pid" ]]; then wait "$rollout_pid" 2>/dev/null || true; fi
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
    # Thư mục bộ nhận diện và tệp mẫu của bài content: hàng trăm MB, không để lại trong kết quả.
    find "$dir" \( -name 'agent-*.db-content' -o -name seed \) -type d -prune -exec rm -rf {} + 2>/dev/null || true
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

  # psql_detection chạy câu SQL $1 trên database của Detection engine bằng tài
  # khoản quản trị của lab; cột cách nhau bằng tab.
  psql_detection() {
    "${compose[@]}" exec -T -e PGPASSWORD="$EDR_POSTGRES_PASSWORD" postgres \
      psql -h 127.0.0.1 -U postgres -d edr_detection_engine -v ON_ERROR_STOP=1 -tA -F $'\t' -c "$1"
  }

  # psql_management như psql_detection, trên database của Agent Management.
  psql_management() {
    "${compose[@]}" exec -T -e PGPASSWORD="$EDR_POSTGRES_PASSWORD" postgres \
      psql -h 127.0.0.1 -U postgres -d edr_agent_management -v ON_ERROR_STOP=1 -tA -F $'\t' -c "$1"
  }

  # detection_metrics in /metrics của Detection engine. Cổng số đo không mở ra máy
  # chủ, và image của service không có công cụ nào, nên hỏi từ container
  # Prometheus trên mạng data.
  detection_metrics() {
    "${compose[@]}" exec -T prometheus wget -qO- -T 5 http://detection-engine:9090/metrics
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

  # rule_call gọi API của trang Luật bằng phiên Administrator: POST $1 với thân
  # JSON $2, in phản hồi.
  rule_call() {
    console_curl -b "$admin_jar" -H "X-CSRF-Token: $admin_csrf" -H 'Content-Type: application/json' \
      --data-binary "$2" "$base$1"
  }

  # enable_rule tạo luật tên $1, truy vấn $2, chu kỳ $3 giây, cửa sổ đếm $4 giây
  # (0 là luật lọc) như người của SOC gõ ở console, rồi bật thẳng sang Bật cảnh
  # báo. Trả 1 khi API từ chối, kèm phản hồi.
  enable_rule() {
    local body out id seq
    body="$(NAME="$1" QUERY="$2" jq -cn --argjson every "$3" --argjson window "$4" \
      '{name: env.NAME, description: "Luật của bài thử tải phát hiện.", query: env.QUERY,
        every_seconds: $every, window_seconds: $window, alert_per_event: false, entity_fields: [],
        group_seconds: 86400, cooldown_seconds: 300, severity_id: 3, risk_score: 50, attack: []}')" || return 1
    out="$(rule_call /api/v1/rules "$body")" || return 1
    id="$(jq -er '.rule_id' <<<"$out")" || { echo "[$test] không tạo được luật $1: $out" >&2; return 1; }
    seq="$(jq -er '.change_seq' <<<"$out")" || return 1
    # confirm_untrialled: luật chưa chạy thử lần nào, API đòi xác nhận.
    out="$(rule_call "/api/v1/rules/$id/mode" "{\"change_seq\":$seq,\"mode\":\"alert\",\"confirm_untrialled\":true}")" || return 1
    jq -e '.mode == "alert"' <<<"$out" >/dev/null || { echo "[$test] không bật được luật $1: $out" >&2; return 1; }
  }

  # save_root_policy lưu cho nhóm gốc lịch quét nhanh hằng ngày lúc $2 (HH:MM) và một danh
  # sách loại trừ mới hoàn toàn mang tên lần đổi $1, như Administrator bấm Lưu ở trang Nhóm.
  # Rồi ghi tên lần đổi, giờ gửi, giờ có phản hồi và chuỗi băm danh sách đích vào biến
  # change. Chuỗi băm đọc từ database vì API không trả nó. Trả 1 khi API từ chối, kèm phản hồi.
  save_root_policy() {
    local version body out sent
    version="$(console_curl -b "$admin_jar" "$base/api/v1/agent-groups/$root_group/policy" | jq -er '.version')" ||
      { echo "[$test] không đọc được policy của nhóm gốc" >&2; return 1; }
    # Bốn thư mục con 200 ký tự và một thư mục 150 ký tự: đường dẫn dài gần trần 1.024 byte.
    body="$(jq -cn --argjson version "$version" --arg time "$2" --arg name "$1" --argjson entries "$policy_entries" \
      '("a" * 200) as $part | {expected_version: $version, dry_run: false, confirmed_losses: null,
        scan_schedule: {value: {mode: "quick", days: [1, 2, 3, 4, 5, 6, 7], time: $time}, locked: false},
        scan_exclusions: {locked: false, entries: [range($entries) |
          {kind: "folder", value: "C:\\ThuTai\\\($name)-\(.)\\\([$part, $part, $part, $part, $part[:150]] | join("\\"))", note: $name}]}}')" || return 1
    sent="$(now_ms)"
    out="$(console_curl -b "$admin_jar" -H "X-CSRF-Token: $admin_csrf" -H 'Content-Type: application/json' -X PUT \
      --data-binary @- "$base/api/v1/agent-groups/$root_group/policy" <<<"$body")" || return 1
    change="$1"$'\t'"$sent"$'\t'"$(now_ms)"
    jq -e --argjson version "$version" '.version == $version + 1' <<<"$out" >/dev/null ||
      { echo "[$test] không lưu được policy lần $1: ${out:0:1000}" >&2; return 1; }
    change+=$'\t'"$(psql_management "SELECT encode(digest, 'hex') FROM agent_group_list_target
      WHERE group_id = '$root_group' AND section = 'scan_exclusions'")"
  }

  # wait_policy_applied chờ tới khi server thấy mọi Agent đang dùng cả lịch lẫn danh sách
  # đích, tối đa $1 giây, rồi in số Agent đã áp và giờ (ms) nhận báo cáo cuối cùng của
  # chúng. Hết hạn thì in số đang có; load-report tính là không đạt.
  wait_policy_applied() {
    local until=$((SECONDS + $1)) row=""
    while :; do
      row="$(psql_management "SELECT count(*), (extract(epoch FROM max(greatest(p.reported_at, q.reported_at))) * 1000)::bigint
        FROM agent a JOIN agent_group_policy_target t ON t.group_id = a.group_id AND t.section = 'scan_schedule'
        JOIN agent_policy p ON p.agent_id = a.agent_id AND p.section = t.section AND p.applied_digest = t.digest
        JOIN agent_group_list_target l ON l.group_id = a.group_id AND l.section = 'scan_exclusions'
        JOIN agent_policy q ON q.agent_id = a.agent_id AND q.section = l.section AND q.applied_digest = l.digest")" || row=$'0\t'
      if [[ "${row%%$'\t'*}" == "$agents" ]] || ((SECONDS >= until)); then break; fi
      sleep 1
    done
    printf '%s' "$row"
  }

  # change_policies chạy năm lần đổi của bài policy và ghi changes.tsv: tên, giờ gửi, giờ
  # có phản hồi, chuỗi băm, số Agent đã áp, giờ nhận báo cáo cuối. $1 là giờ bắt đầu phát
  # (giây Unix). Mỗi lần một giờ hẹn và một danh sách khác để nội dung luôn đổi; Agent của
  # bài tải không quét nên giờ nào cũng được.
  change_policies() {
    local n change applied
    for n in 1 2 3; do
      sleep_until $(($1 + policy_quiet + (n - 1) * policy_step))
      save_root_policy "doi-$n" "01:0$n" || return 1
      # Chờ quá ngưỡng 60 giây một chút, để lần chậm vẫn có số đo thật.
      applied="$(wait_policy_applied $((policy_step - 5)))"
      printf '%s\t%s\n' "$change" "$applied" >>"$dir/changes.tsv"
      echo "[$test] doi-$n: ${applied%%$'\t'*}/$agents Agent đã áp"
    done
    sleep_until $(($1 + policy_quiet + 3 * policy_step))
    save_root_policy sat-1 02:01 || return 1
    printf '%s\t\t\n' "$change" >>"$dir/changes.tsv" # Bị thay ngay nên không chờ.
    save_root_policy sat-2 02:02 || return 1
    applied="$(wait_policy_applied $((policy_step - 5)))"
    printf '%s\t%s\n' "$change" "$applied" >>"$dir/changes.tsv"
    echo "[$test] sat-2: ${applied%%$'\t'*}/$agents Agent đã áp"
  }

  # sample_lag ghi mỗi 2 giây một dòng vào lag.tsv: giờ, độ trễ của luật chậm
  # nhất, độ trễ mốc đọc an toàn, số bản tin chờ gửi, tuổi bản tin chờ lâu nhất.
  # Hỏi không được thì các cột để trống, load-report tính là thiếu số đo. Dừng khi
  # có tệp $stop_file.
  sample_lag() {
    set +e
    local ts body
    while [[ ! -e "$stop_file" ]]; do
      ts="$(now_ms)"
      body="$(detection_metrics 2>/dev/null)"
      awk -v ts="$ts" '
        $1 == "edr_detection_scan_lag_seconds" { scan = $2 }
        $1 == "edr_detection_horizon_lag_seconds" { horizon = $2 }
        $1 == "edr_detection_outbox_waiting" { waiting = $2 }
        $1 == "edr_detection_outbox_oldest_seconds" { oldest = $2 }
        END { printf "%s\t%s\t%s\t%s\t%s\n", ts, scan, horizon, waiting, oldest }' <<<"$body" >>"$dir/lag.tsv"
      sleep 2
    done
  }

  # import_package đóng, ký và nhập gói Agent $download_version có tệp chính $download_bytes byte
  # ngẫu nhiên, qua đúng các tuyến mà trang Gói cập nhật dùng. Trả 1 khi một bước hỏng, kèm phản hồi.
  import_package() {
    local pkg_dir="$tmp/package"
    mkdir -p "$pkg_dir"
    head -c "$download_bytes" /dev/urandom >"$pkg_dir/edr-agent.msi"
    "${compose[@]}" build package-tool >>"$dir/setup.log" 2>&1 || return 1
    "${compose[@]}" run --rm -T --no-deps -u "$user" -v "$pkg_dir:/work" package-tool build --kind agent \
      --version "$download_version" --min-server 0.6.0 --key /keys/agent.key --out goi.edrpkg edr-agent.msi >>"$dir/setup.log" 2>&1 ||
      { echo "[$test] không đóng được gói, xem $dir/setup.log" >&2; return 1; }
    upload_package "$pkg_dir/goi.edrpkg" || return 1
    rm -rf "$pkg_dir"
  }

  # upload_package nhập tệp .edrpkg $1 qua các tuyến mà trang Gói cập nhật dùng, chờ tới khi gói dùng được.
  upload_package() {
    local package="$1" size part n out id state="" until
    size="$(stat -c %s "$package")"
    out="$(rule_call /api/v1/package-uploads "{\"file_name\":\"goi.edrpkg\",\"size_bytes\":$size}")" || return 1
    id="$(jq -er '.upload.id' <<<"$out")" || { echo "[$test] không mở được lượt nhập gói: $out" >&2; return 1; }
    part="$(jq -er '.part_bytes' <<<"$out")" || return 1
    for ((n = 0; n * part < size; n++)); do
      out="$(dd if="$package" bs="$part" skip="$n" count=1 status=none |
        console_curl -b "$admin_jar" -H "X-CSRF-Token: $admin_csrf" -H 'Content-Type: application/octet-stream' -X PUT \
          --data-binary @- "$base/api/v1/package-uploads/$id/content?offset=$((n * part))")" || return 1
      jq -e '.upload.state | IN("receiving", "verifying", "done")' <<<"$out" >/dev/null ||
        { echo "[$test] server không nhận phần $n của gói: $out" >&2; return 1; }
    done
    until=$((SECONDS + 60))
    until [[ "$state" == "done" ]]; do
      ((SECONDS < until)) || { echo "[$test] gói chưa dùng được sau 60 giây: $out" >&2; return 1; }
      sleep 1
      out="$(console_curl -b "$admin_jar" "$base/api/v1/package-uploads/$id")" || return 1
      state="$(jq -r '.upload.state' <<<"$out")"
    done
  }

  # import_content đóng, ký và nhập hai bản bộ nhận diện của bài content: bản cũ gồm $content_files tệp ngẫu nhiên, bản mới
  # đổi $content_changed tệp đầu. Tệp của bản cũ được chép vào $dir/all/seed làm mẫu cho Agent. Trả 1 khi một bước hỏng.
  import_content() {
    local pkg_dir="$tmp/content" n name version
    local -a names=()
    mkdir -p "$pkg_dir" "$dir/all/seed"
    for ((n = 0; n < content_files; n++)); do
      name="$(printf 'f%03d.bin' "$n")"
      names+=("$name")
      head -c "$content_file_bytes" /dev/urandom >"$pkg_dir/$name"
      cp "$pkg_dir/$name" "$dir/all/seed/$name"
    done
    "${compose[@]}" build package-tool >>"$dir/setup.log" 2>&1 || return 1
    for version in "$content_old" "$content_new"; do
      if [[ "$version" == "$content_new" ]]; then
        for ((n = 0; n < content_changed; n++)); do head -c "$content_file_bytes" /dev/urandom >"$pkg_dir/${names[$n]}"; done
      fi
      rm -f "$pkg_dir/goi.edrpkg"
      "${compose[@]}" run --rm -T --no-deps -u "$user" -v "$pkg_dir:/work" package-tool build --kind content \
        --version "$version" --min-server 0.6.0 --key /keys/content.key --out goi.edrpkg "${names[@]}" >>"$dir/setup.log" 2>&1 ||
        { echo "[$test] không đóng được bộ nhận diện $version, xem $dir/setup.log" >&2; return 1; }
      upload_package "$pkg_dir/goi.edrpkg" || return 1
    done
    rm -rf "$pkg_dir"
  }

  # content_page in giá trị của biểu thức jq $1 trên tình hình phát hành, như trang Gói cập nhật nhận.
  content_page() { console_curl -b "$admin_jar" "$base/api/v1/content-rollout" | jq -r "$1"; }

  # release_content bấm Phát hành bản $1. Server chỉ nhận sau khi Update Service đã báo gói cho Agent Management, nên thử
  # lại tới 90 giây. Ghi giờ của lần bấm được nhận vào biến released_at. Trả 1 khi hết hạn, kèm phản hồi cuối.
  release_content() {
    local revision out="" until=$((SECONDS + 90))
    while ((SECONDS < until)); do
      revision="$(content_page .revision)" || revision=""
      released_at="$(now_ms)"
      out="$(rule_call /api/v1/content-rollout/release "{\"version\":\"$1\",\"revision\":${revision:-0}}")" || out=""
      [[ "$(jq -r '.released.version // empty' <<<"$out" 2>/dev/null)" != "$1" ]] || return 0
      sleep 2
    done
    echo "[$test] không bấm Phát hành được $1: ${out:0:1000}" >&2
    return 1
  }

  # sample_rollout ghi mỗi 2 giây một dòng vào content-rollout.tsv: giờ, phiên bản đang phát hành, số Máy đã nạp, số Máy
  # lỗi. Hỏi không được thì các cột số để trống. Dừng khi có tệp $stop_file.
  sample_rollout() {
    set +e
    local ts row
    while [[ ! -e "$stop_file" ]]; do
      ts="$(now_ms)"
      row="$(content_page '[.released.version, .released.loaded, .released.failed] | @tsv' 2>/dev/null)"
      printf '%s\t%s\n' "$ts" "${row:-$'\t\t'}" >>"$dir/content-rollout.tsv"
      sleep 2
    done
  }

  # gateway_tc chạy script $1 trong một container có tc, dùng chung ngăn mạng với Agent Gateway.
  # Image của Gateway không có công cụ nào, còn tc trên máy chủ thì cần quyền root.
  gateway_tc() {
    docker run --rm --network "container:$("${compose[@]}" ps -q agent-gateway)" --cap-drop ALL --cap-add NET_ADMIN \
      edr-load-tc:dev sh -euc "$1"
  }

  # shape_gateway bóp mọi thứ cổng Agent (8443) gửi ra ở $download_mbit Mbit/s, hàng đợi 1 MB như phép
  # đo ở LLD 06.21 mục 11. Ack và gói đi chung hàng đợi đó, như chung một card mạng. Phần Gateway gửi cho
  # Redpanda và Agent Management không bị bóp: chúng ở băng 1, băng mặc định.
  shape_gateway() {
    docker build -q -t edr-load-tc:dev - >/dev/null <<'DOCKERFILE' || return 1
FROM alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e
RUN apk add --no-cache iproute2-tc
DOCKERFILE
    gateway_tc "for dev in /sys/class/net/eth*; do
      dev=\${dev##*/}
      tc qdisc add dev \$dev root handle 1: prio bands 2 priomap 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0 0
      tc qdisc add dev \$dev parent 1:2 handle 20: tbf rate ${download_mbit}mbit burst 256kb limit 1mb
      tc filter add dev \$dev parent 1: protocol ip prio 1 u32 match ip sport 8443 0xffff flowid 1:2
    done"
  }

  # sample_gateway_downloads ghi mỗi 2 giây một dòng vào gateway-downloads.tsv: giờ, số lượt tải đang chạy,
  # số lần từ chối vì đầy, số lần từ chối vì hết 5 phút. Hỏi không được thì các cột để trống. Dừng khi có
  # tệp $stop_file.
  sample_gateway_downloads() {
    set +e
    local ts body
    while [[ ! -e "$stop_file" ]]; do
      ts="$(now_ms)"
      body="$("${compose[@]}" exec -T prometheus wget -qO- -T 5 http://agent-gateway:9090/metrics 2>/dev/null)"
      awk -v ts="$ts" '
        $1 == "edr_agent_gateway_downloads_running" { running = $2 }
        $1 == "edr_agent_gateway_downloads_rejected_total{reason=\"full\"}" { full = $2 }
        $1 == "edr_agent_gateway_downloads_rejected_total{reason=\"turn_over\"}" { over = $2 }
        END { printf "%s\t%s\t%s\t%s\n", ts, running, full, over }' <<<"$body" >>"$dir/gateway-downloads.tsv"
      sleep 2
    done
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
      EDR_AGENT_GATEWAY_MAX_DOWNLOADS: '$download_limit'
  agent-management:
    environment:
      EDR_AGENT_MANAGEMENT_CONTENT_JITTER: '$([[ "$test" == content ]] && echo "$content_jitter" || echo 5s)'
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
  # Bài policy chạy hai Agent Gateway: container thứ hai của cùng service, cùng chứng chỉ.
  local -a scale=() load_env=()
  if [[ "$test" == policy ]]; then
    scale=(--scale agent-gateway=2)
    # Gọi thẳng tên từng container để chia đều phiên. Chứng chỉ chỉ có tên service nên
    # Agent kiểm theo tên đó.
    load_env=(-e EDR_AGENT_SIM_LOAD_POLICY=true -e EDR_AGENT_SIM_SERVER_NAME=agent-gateway
      -e EDR_AGENT_SIM_LOAD_GATEWAY_ADDRS="$project-agent-gateway-1:8443,$project-agent-gateway-2:8443")
  fi
  "${compose[@]}" up -d --build --wait --wait-timeout 300 "${scale[@]}" >>"$dir/setup.log" 2>&1
  local svc deadline=$((SECONDS + 120))
  local -a services=(agent-management agent-gateway identity-access event-search api-gateway)
  if [[ "$test" == detection ]]; then services+=(detection-engine); fi
  for svc in "${services[@]}"; do
    until "${compose[@]}" exec -T "$svc" "/app/edr-$svc" healthcheck >/dev/null 2>&1; do
      ((SECONDS < deadline)) || { echo "[$test] $svc chưa sẵn sàng" >&2; return 1; }
      sleep 1
    done
  done
  if [[ "$test" == policy ]]; then
    until "${compose[@]}" exec -T --index 2 agent-gateway /app/edr-agent-gateway healthcheck >/dev/null 2>&1; do
      ((SECONDS < deadline)) || { echo "[$test] agent-gateway thứ hai chưa sẵn sàng" >&2; return 1; }
      sleep 1
    done
  fi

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

  # Bài detection bật luật trước khi phát, để mọi luật quét từ bản ghi đầu tiên.
  if [[ "$test" == detection ]]; then
    local n every
    echo "[$test] bật $filter_rules luật lọc và $count_rules luật đếm"
    for ((n = 1; n <= filter_rules; n++)); do
      enable_rule "Tải lọc $n" "$(filter_query "$n")" 1 0
    done
    for ((n = 1; n <= count_rules; n++)); do
      # Chỉ 10 luật đếm được chạy dày hơn 60 giây (06.16 mục 4.7).
      every=$((n <= 10 ? 5 : 60))
      enable_rule "Tải đếm $n" "${count_queries[$(((n - 1) % ${#count_queries[@]}))]}" "$every" 600
    done
  fi

  # Bài download nhập gói trước khi phát, để việc nhập không rơi vào quãng làm nền.
  if [[ "$test" == download ]]; then
    echo "[$test] nhập gói $download_version, $download_bytes byte"
    import_package
    if ((download_mbit > 0)); then
      shape_gateway || { echo "[$test] không bóp được đường ra của Gateway (đặt EDR_LOAD_DOWNLOAD_MBIT=0 để bỏ qua)" >&2; return 1; }
    fi
    load_env=(-e EDR_AGENT_SIM_LOAD_DOWNLOAD_VERSION="$download_version" -e EDR_AGENT_SIM_LOAD_DOWNLOAD_AFTER="${download_quiet}s"
      -e EDR_AGENT_SIM_LOAD_DOWNLOAD_SPREAD="${download_spread}s")
  fi

  # Bài content nhập hai bản và phát hành bản cũ trước khi phát: Agent nhận nó ngay khi mở phiên đầu.
  local released_at=0
  if [[ "$test" == content ]]; then
    echo "[$test] nhập bộ nhận diện $content_old và $content_new, $content_files tệp × $content_file_bytes byte"
    import_content
    release_content "$content_old"
    if ((download_mbit > 0)); then
      shape_gateway || { echo "[$test] không bóp được đường ra của Gateway (đặt EDR_LOAD_DOWNLOAD_MBIT=0 để bỏ qua)" >&2; return 1; }
    fi
    load_env=(-e EDR_AGENT_SIM_LOAD_CONTENT_SEED_VERSION="$content_old" -e EDR_AGENT_SIM_LOAD_CONTENT_SEED_DIR=/load/seed)
  fi

  # Hai nhóm Agent của bài: network tách 99 Agent bị ngắt (cut) và một Agent
  # gửi đều (steady) vào hai container; bài khác một container (all).
  local -a runs firsts counts
  if [[ "$test" == network ]]; then
    runs=(cut steady); firsts=(1 "$agents"); counts=($((agents - 1)) 1)
  else
    runs=(all); firsts=(1); counts=("$agents")
  fi
  local duration=$((before_seconds + fault_seconds + after_seconds)) faulty=1
  if [[ "$test" == steady || "$test" == detection ]]; then duration="$steady_seconds" faulty=0; fi
  if [[ "$test" == policy ]]; then duration=$((policy_quiet + 4 * policy_step)) faulty=0; fi
  if [[ "$test" == download ]]; then duration=$((download_quiet + download_seconds)) faulty=0; fi
  if [[ "$test" == content ]]; then duration=$((content_quiet + content_seconds)) faulty=0; fi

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
      -e EDR_AGENT_SIM_LOAD_PAGE_INTERVAL="$page_interval" "${load_env[@]}" >>"$dir/setup.log" 2>&1
  done
  sample_resources &
  sampler_pid=$!
  if [[ "$test" == detection ]]; then
    sample_lag &
    lag_pid=$!
  elif [[ "$test" == download ]]; then
    sample_gateway_downloads &
    lag_pid=$!
  elif [[ "$test" == content ]]; then
    sample_gateway_downloads &
    lag_pid=$!
    sample_rollout &
    rollout_pid=$!
  fi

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
    if [[ "$test" == detection ]]; then
      echo "RULES_FILTER=$filter_rules"
      echo "RULES_COUNT=$count_rules"
    elif [[ "$test" == download ]]; then
      echo "DOWNLOAD_AT_MS=$(((start + download_quiet) * 1000))"
      echo "DOWNLOAD_LIMIT=$download_limit"
      echo "DOWNLOAD_MBIT=$download_mbit"
      echo "DOWNLOAD_BYTES=$download_bytes"
      echo "DOWNLOAD_SPREAD_SECONDS=$download_spread"
    elif [[ "$test" == content ]]; then
      echo "CONTENT_OLD_VERSION=$content_old"
      echo "CONTENT_VERSION=$content_new"
      echo "CONTENT_FILES=$content_files"
      echo "CONTENT_CHANGED=$content_changed"
      echo "CONTENT_FILE_BYTES=$content_file_bytes"
      echo "CONTENT_JITTER=$content_jitter"
      echo "DOWNLOAD_LIMIT=$download_limit"
      echo "DOWNLOAD_MBIT=$download_mbit"
    fi
  } >"$dir/meta.env"
  echo "[$test] phát từ $start_at trong $duration giây"
  if ((faulty)); then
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
  if [[ "$test" == content ]]; then
    sleep_until $((start + content_quiet))
    echo "[$test] server thấy $(content_page .released.loaded)/$agents Máy đang chạy $content_old; bấm Phát hành $content_new"
    release_content "$content_new"
    echo "RELEASE_AT_MS=$released_at" >>"$dir/meta.env"
    local until_loaded=$((SECONDS + 600)) loaded=0
    while ((SECONDS < until_loaded)); do
      loaded="$(content_page .released.loaded)" || loaded=0
      [[ "$loaded" != "$agents" ]] || break
      sleep 2
    done
    echo "[$test] $loaded/$agents Máy đã nạp $content_new sau $((($(now_ms) - released_at) / 1000)) giây"
  fi
  if [[ "$test" == policy ]]; then
    change_policies "$start"
    {
      echo "POLICY_ENTRIES=$policy_entries"
      echo "POLICY_BYTES=$(psql_management "SELECT octet_length(c.content) FROM agent_group_list_target t JOIN agent_policy_content c USING (digest)
        WHERE t.group_id = '$root_group' AND t.section = 'scan_exclusions'")"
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
  if [[ "$test" == download || "$test" == content ]]; then
    wait "$lag_pid" 2>/dev/null || true
    lag_pid=""
    if [[ -n "$rollout_pid" ]]; then wait "$rollout_pid" 2>/dev/null || true; rollout_pid=""; fi
    # Số byte và gói tin rớt của từng hàng đợi, để thấy việc bóp đường ra có tác dụng thật.
    if ((download_mbit > 0)); then gateway_tc 'tc -s qdisc show' >"$dir/tc.txt" 2>&1 || true; fi
  fi
  if [[ "$test" == detection ]]; then
    wait "$lag_pid" 2>/dev/null || true
    lag_pid=""
    # Chờ vòng quét và vòng gửi làm nốt phần cuối, rồi xuất kết quả khớp trước khi
    # xuất kho, để sự kiện nào đã khớp cũng có mặt trong store.tsv.
    sleep 10
    psql_detection "SELECT encode(m.event_id, 'hex'), (extract(epoch FROM m.matched_at) * 1000)::bigint
      FROM rule_match m JOIN rule r USING (rule_id)
      JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
      WHERE m.scope = 'alert' AND v.window_seconds = 0 AND v.every_seconds = 1" >"$dir/matches.tsv"
    detection_metrics >"$dir/detection-metrics.txt"
    local running_filter running_count gaps
    IFS=$'\t' read -r running_filter running_count < <(psql_detection "SELECT
        count(*) FILTER (WHERE v.window_seconds = 0), count(*) FILTER (WHERE v.window_seconds > 0)
      FROM rule r JOIN rule_version v ON v.rule_id = r.rule_id AND v.version = r.version
      WHERE r.deleted_at IS NULL AND r.mode = 'alert' AND v.language NOT IN ('none', 'ioc')")
    gaps="$(psql_detection "SELECT count(*) FROM scan_task WHERE kind = 'gap'")"
    {
      echo "RULES_FILTER_RUNNING=$running_filter"
      echo "RULES_COUNT_RUNNING=$running_count"
      echo "GAPS=$gaps"
    } >>"$dir/meta.env"
  fi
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
