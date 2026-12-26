# shellcheck shell=bash disable=SC2154 # Các biến dưới đây do script gọi đặt.
# Phần dùng chung của các bài lab có lệnh quét, nhóm và policy (LLD 9.3): Agent giả lập
# giữ phiên trong nền, và gọi API như Console. Được nạp bằng "source", không chạy trực tiếp.
#
# Script gọi phải có sẵn:
#   compose        mảng lệnh compose của lab.
#   project        tên project Compose; tiền tố tên container của Agent.
#   lab_api        địa chỉ API Gateway, ví dụ https://127.0.0.1:16443.
#   console_curl   hàm gọi curl như trình duyệt cùng origin.
#   sim_log        tệp nhận stderr của docker; không đặt thì bỏ.

# agent_up chạy Agent giả lập giữ phiên lâu dài trong nền, nhận lệnh như EDR Agent
# thật, rồi trả về ngay. $1 = tên ngắn, cũng là tên tệp trạng thái; phần còn lại là
# tham số "compose run" (-e …). Máy phải đã đăng ký, trừ khi truyền token qua -e.
agent_up() {
  local name="$1"
  shift
  "${compose[@]}" run -d --no-deps --name "$project-$name" \
    -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/$name.db" "$@" agent-sim session >/dev/null 2>>"${sim_log:-/dev/null}"
}

# agent_down tắt êm Agent $1 do agent_up chạy và gỡ container.
agent_down() {
  docker stop --time 20 "$project-$1" >/dev/null
  docker rm "$project-$1" >/dev/null
}

# scan_agents tạo một đợt quét nhanh hạn 1 giờ. $1 = tệp cookie, $2 = token CSRF,
# $3 = mã cảnh báo hoặc chuỗi rỗng, phần còn lại = các agent_id. In phản hồi JSON.
scan_agents() {
  local jar="$1" csrf="$2" alert="$3"
  shift 3
  jq -cn --arg batch "$(cat /proc/sys/kernel/random/uuid)" --arg alert "$alert" '{
      batch_id: $batch, kind: "scan", agent_ids: $ARGS.positional, scan_mode: "quick", expires_in_seconds: 3600,
      alert_id: (if $alert == "" then null else $alert end)}' --args "$@" |
    console_curl -b "$jar" -H "X-CSRF-Token: $csrf" -H 'Content-Type: application/json' --data-binary @- "$lab_api/api/v1/commands"
}

# scan_one như scan_agents cho một bản cài $3, không từ cảnh báo; in mã lệnh vừa tạo,
# rỗng khi không tạo được.
scan_one() { scan_agents "$1" "$2" "" "$3" | jq -r '.targets[] | select(.result == "created") | .command_id'; }

# command_get in hồ sơ JSON của lệnh $2 mà phiên có tệp cookie $1 thấy.
command_get() { console_curl -b "$1" "$lab_api/api/v1/commands/$2"; }

# command_is đạt khi biểu thức jq $3 trên hồ sơ lệnh $2 là đúng. Ví dụ '.state == "succeeded"'.
command_is() { command_get "$1" "$2" | jq -e "$3" >/dev/null; }

# api_send gửi thân JSON $5 tới $4 (đường dẫn sau /api/v1) bằng phương thức $3, với tệp
# cookie $1 và token CSRF $2. In thân phản hồi; muốn mã HTTP thì gọi api_status.
api_send() {
  console_curl -b "$1" -H "X-CSRF-Token: $2" -H 'Content-Type: application/json' -X "$3" --data-binary "$5" "$lab_api/api/v1$4"
}
# api_status như api_send nhưng chỉ in mã HTTP.
api_status() {
  console_curl -o /dev/null -w '%{http_code}' -b "$1" -H "X-CSRF-Token: $2" -H 'Content-Type: application/json' -X "$3" \
    --data-binary "$5" "$lab_api/api/v1$4"
}

# save_schedule lưu lịch quét cho nhóm $3 đang ở phiên bản $4, không khoá, và in mã HTTP.
# $1 = tệp cookie, $2 = token CSRF, $5 = JSON của "value" ở LLD 9.3 mục 23.3; null là kế thừa.
save_schedule() {
  api_status "$1" "$2" PUT "/agent-groups/$3/policy" \
    "{\"expected_version\":$4,\"scan_schedule\":{\"value\":$5,\"locked\":false},\"dry_run\":false,\"confirmed_losses\":null}"
}

# machine_policy in trạng thái áp dụng policy của bản cài $2 như trang Máy nhận, bằng tệp
# cookie $1. Chỉ tìm trong các Máy đang giữ phiên: lab làm việc tích lại nhiều Máy cũ cùng
# tên, và Máy vừa tạo có thể rơi khỏi trang đầu 100 dòng. Rỗng khi không thấy.
machine_policy() { console_curl -b "$1" "$lab_api/api/v1/machines?connection=online&limit=100" | jq -r --arg id "$2" '.items[] | select(.agent_id == $id) | .policy_state'; }
# machine_policy_is đạt khi trạng thái đó là $3.
machine_policy_is() { test "$(machine_policy "$1" "$2")" = "$3"; }

# zone_before in độ lệch múi giờ để đồng hồ của Máy là $3 giây trước $1 giờ $2 phút ngày
# mai, dùng cho EDR_AGENT_SIM_TIMEZONE: lịch tới giờ ngay mà không phải chờ. Agent phải nhận
# lịch từ lần chạy trước: kỳ đã qua lúc nhận lịch thì không quét bù (LLD 9.3 Đ14), còn lịch đã
# có trên đĩa thì mở lên muộn vẫn quét kỳ lỡ.
zone_before() {
  local now
  now="$(date -u +%s)"
  echo "$(((now / 86400 + 1) * 86400 + 10#$1 * 3600 + 10#$2 * 60 - $3 - now))s"
}

# sim_files chạy lệnh $2 (disk-put, disk-list, quarantine-list, open-file, run-program…) trên
# đĩa giả của Agent $1; phần còn lại là tham số "compose run". In JSON của Agent giả lập.
sim_files() {
  local name="$1" cmd="$2"
  shift 2
  "${compose[@]}" run --rm -T --no-deps -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/$name.db" "$@" \
    agent-sim "$cmd" 2>>"${sim_log:-/dev/null}"
}
# put_file đặt tệp $2 có nội dung $3 lên đĩa giả của Agent $1. $4 = loại mã độc mà bộ quét
# giả sẽ thấy ở tệp này; vắng là tệp sạch. In mã SHA-256 của tệp.
put_file() {
  sim_files "$1" disk-put -e EDR_AGENT_SIM_FILE_PATH="$2" -e EDR_AGENT_SIM_FILE_CONTENT="$3" -e EDR_AGENT_SIM_FILE_DETECTION="${4:-}" | jq -r .sha256
}
# on_disk đạt khi đĩa giả của Agent $1 có tệp $2.
on_disk() { sim_files "$1" disk-list | jq -se --arg path "$2" 'flatten | any(.path == $path and .kind == "file")' >/dev/null; }

# save_lists lưu hai danh sách policy cho nhóm $3 đang ở phiên bản $4, không khoá, và in mã
# HTTP. $1 = tệp cookie, $2 = token CSRF, $5 và $6 = mảng JSON các mục {kind, value, note} của
# loại trừ quét và chặn ứng dụng (LLD 9.4 mục 8.4). Lịch quét giữ nguyên.
save_lists() {
  api_status "$1" "$2" PUT "/agent-groups/$3/policy" "$(jq -cn --argjson version "$4" --argjson exclusions "$5" --argjson blocks "$6" \
    '{expected_version: $version, scan_exclusions: {entries: $exclusions, locked: false}, app_blocks: {entries: $blocks, locked: false},
      dry_run: false, confirmed_losses: null}')"
}

# quarantine_of in phản hồi JSON của tệp cách ly trên bản cài $2 mà phiên có tệp cookie $1 thấy.
quarantine_of() { console_curl -b "$1" "$lab_api/api/v1/quarantine?agent_id=$2&limit=100"; }
# quarantined_are đạt khi các chỗ cũ của tệp đang cách ly, xếp theo chữ và cách nhau dấu "|", là $3. So
# ngay trong jq: phản hồi lỗi không có items nên hỏng, thay vì trông như danh sách trống.
quarantined_are() { quarantine_of "$1" "$2" | jq -e --arg want "$3" '([.items[].path] | sort | join("|")) == $want' >/dev/null; }
# exceptions_are như trên với tên tệp của các ngoại lệ còn hiệu lực trên bản cài $2.
exceptions_are() {
  console_curl -b "$1" "$lab_api/api/v1/file-exceptions?agent_id=$2&limit=100" |
    jq -e --arg want "$3" '([.items[].file_name] | sort | join("|")) == $want' >/dev/null
}

# restore_file tạo lệnh khôi phục cho tệp có chỗ cũ $4 trên bản cài $3, hạn 1 giờ, và in mã
# lệnh; rỗng khi không tạo được. $1 = tệp cookie, $2 = token CSRF.
restore_file() {
  local item
  item="$(quarantine_of "$1" "$3" | jq -r --arg path "$4" '.items[] | select(.path == $path) | .item_id')"
  api_send "$1" "$2" POST /quarantine/restore "$(jq -cn --arg batch "$(cat /proc/sys/kernel/random/uuid)" --arg agent "$3" --arg item "$item" \
    '{batch_id: $batch, agent_id: $agent, item_id: $item, expires_in_seconds: 3600, alert_id: null}')" | jq -r '.command_id // empty'
}

# lifecycle_send gọi một thao tác vòng đời của LLD 9.7 mục 8.4 và in phản hồi JSON.
# $1 = tệp cookie, $2 = token CSRF, $3 = Machine ID, $4 = agent_id, $5 = unenroll,
# uninstall-codes hoặc uninstall-secret/rotate, $6 = lý do. Mã gỡ có hạn 24 giờ, hoặc $7 giây.
lifecycle_send() {
  api_send "$1" "$2" POST "/machines/$3/agents/$4/$5" "$(jq -cn --arg reason "$6" --arg action "$5" --argjson ttl "${7:-86400}" \
    '{reason: $reason} + (if $action == "uninstall-codes" then {expires_in_seconds: $ttl} else {} end)')"
}
# uninstall_code lấy một mã gỡ (tham số như lifecycle_send, bỏ $5) và in mã; rỗng khi không
# cấp được. Mã là bí mật có hạn: giữ trong biến, không in ra log và không đưa vào tham số lệnh.
uninstall_code() { lifecycle_send "$1" "$2" "$3" "$4" uninstall-codes "${@:5}" | jq -r '.code // empty'; }

# installation_is đạt khi biểu thức jq $4 đúng trên bản cài $3, đọc ở chi tiết Máy $2 bằng tệp
# cookie $1. Ví dụ '.uninstall.code_availability == "available"'.
installation_is() {
  console_curl -b "$1" "$lab_api/api/v1/machines/$2" | jq -e --arg id "$3" "[.installations[] | select(.agent_id == \$id) | $4] == [true]" >/dev/null
}

# sim_uninstall gỡ Agent $1 như người ngồi ở Máy: gõ mã $2 rồi in câu trả lời của Agent, hoặc
# "uninstalled agent_id=… report=…". Mã đi qua stdin vì tham số và biến môi trường của container
# ai chạy được docker inspect cũng đọc được. Phần còn lại là tham số "compose run". Trả mã khác 0
# khi Agent không nhận mã.
sim_uninstall() {
  local name="$1" code="$2"
  shift 2
  sim_files "$name" uninstall "$@" <<<"$code"
}
# install_state in tình trạng bản cài trên đĩa của Agent $1 dạng JSON: còn khoá không, giữ các
# bí mật phiên bản nào, còn bao nhiêu bản ghi chờ gửi.
install_state() { sim_files "$1" install-state; }
