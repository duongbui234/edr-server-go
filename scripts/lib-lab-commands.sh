# shellcheck shell=bash disable=SC2154 # Các biến dưới đây do script gọi đặt.
# Phần dùng chung của các bài lab có lệnh quét (LLD 9.3): Agent giả lập giữ phiên
# trong nền, và gọi API lệnh như Console. Được nạp bằng "source", không chạy trực tiếp.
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
