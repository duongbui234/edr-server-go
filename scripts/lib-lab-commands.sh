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
