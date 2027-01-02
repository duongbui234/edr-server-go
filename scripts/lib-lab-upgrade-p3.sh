# shellcheck shell=bash
# Phần dùng chung của các bài thử nâng cấp lab từ Phase 3: dựng lab ở một
# commit cũ thành project Compose riêng, rồi nâng lên mã hiện tại trên cùng
# volume. Được nạp bằng "source", không chạy trực tiếp.
#
# Script gọi đặt trước khi nạp:
#   project      tên project Compose của bài thử; cũng là tiền tố tên image.
#   old_commit   commit trên main mà lab cũ được dựng từ đó.
#   old_phase    nhãn image của lab cũ (ví dụ dot4).
#   new_phase    nhãn image sau nâng cấp (ví dụ dot5).
#
# Biến môi trường:
#   EDR_CONSOLE_UPGRADE_PORT  cổng HTTPS của Console trên 127.0.0.1 (15443).

# Thư mục gốc của repo, tính từ vị trí của tệp này.
root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# Mã cũ được giải nén vào đây, cùng .env và tệp override của bài thử.
tmp="$(mktemp -d)"
env_file="$tmp/deploy/compose/.env"
base=(docker compose -p "$project" --env-file "$env_file")
old=("${base[@]}" -f "$tmp/deploy/compose/compose.yaml" -f "$tmp/override.yaml")
new=("${base[@]}" -f "$root/deploy/compose/compose.yaml" -f "$tmp/override.yaml")

# cleanup dọn đúng project này và image do bài thử đặt tên riêng. Khi hỏng,
# in log của cấu hình đang chạy để CI thấy bước nào lỗi.
#
# Log container dài hàng nghìn dòng, còn trang CI thường chỉ cho đọc phần cuối, nên chỗ hỏng được in lại sau cùng:
# câu của assert_equal, login hay logout nếu có (biến failure), không thì lệnh làm script dừng. BASH_COMMAND là chữ của
# lệnh trước khi thay biến, nên không lộ mật khẩu.
active=old
failure=""
cleanup() {
  local status=$? stopped_at="$BASH_COMMAND"
  if [[ -f "$env_file" && -f "$tmp/override.yaml" ]]; then
    local -n compose="$active"
    if ((status != 0)); then
      "${compose[@]}" logs --tail 200 --no-color >&2 || true
    fi
    "${compose[@]}" --profile tools down -v --remove-orphans >/dev/null 2>&1 || true
    docker volume ls -q --filter "label=com.docker.compose.project=$project" | xargs -r docker volume rm >/dev/null 2>&1 || true
    docker image ls --format '{{.Repository}}:{{.Tag}}' --filter "reference=$project/*" |
      xargs -r docker image rm >/dev/null 2>&1 || true
  fi
  rm -rf "$tmp"
  if ((status != 0)); then
    echo "✘ $(basename "$0") hỏng: ${failure:-lệnh dừng: $stopped_at}" >&2
  fi
}
trap cleanup EXIT

# assert_equal so kết quả ($2) với giá trị mong đợi ($3). $1 mô tả điểm kiểm.
assert_equal() {
  if [[ "$2" != "$3" ]]; then
    failure="$1: nhận '$2', cần '$3'"
    echo "✘ $failure" >&2
    exit 1
  fi
  echo "✔ $1"
}

# assert_eventually chạy lại lệnh ($4 trở đi) tới khi nó in đúng $2, nhiều nhất
# $3 giây; hết hạn thì báo lỗi với giá trị cuối cùng. $1 mô tả điểm kiểm. Lệnh
# lỗi tính là chưa đạt, vì service vừa khởi động lại có thể chưa trả lời.
assert_eventually() {
  local name="$1" want="$2" deadline=$((SECONDS + $3)) got=""
  shift 3
  while :; do
    got="$("$@" 2>/dev/null || true)"
    [[ "$got" == "$want" ]] && break
    ((SECONDS >= deadline)) && break
    sleep 2
  done
  assert_equal "$name" "$got" "$want"
}

# load_env nạp mật khẩu của project thử, đè biến cùng tên mà máy chạy đã export.
load_env() {
  set -a
  # shellcheck disable=SC1090
  source "$env_file"
  set +a
}

# psql_admin chạy SQL ($2) trên database ($1) qua cấu hình đang hoạt động.
psql_admin() {
  local -n compose="$active"
  "${compose[@]}" exec -T -e PGPASSWORD="$EDR_POSTGRES_PASSWORD" postgres \
    psql -X -h 127.0.0.1 -U postgres -d "$1" -v ON_ERROR_STOP=1 -tAc "$2"
}

# clickhouse_admin chạy SQL ($1) trên kho sự kiện bằng tài khoản quản trị của lab.
clickhouse_admin() {
  local -n compose="$active"
  "${compose[@]}" exec -T -e CLICKHOUSE_PASSWORD="$EDR_CLICKHOUSE_PASSWORD" clickhouse \
    clickhouse-client --host 127.0.0.1 --user "$EDR_CLICKHOUSE_USER" -q "$1"
}

upgrade_port="${EDR_CONSOLE_UPGRADE_PORT:-15443}"
upgrade_origin="https://127.0.0.1:$upgrade_port"
admin_password="upgrade-Aa1!-$(head -c 18 /dev/urandom | base64 | tr '/+' 'xy')"

# login đăng nhập Administrator của bài thử, lưu cookie vào $tmp/jar và token
# CSRF vào biến csrf. Chứng chỉ của lab tự ký nên curl dùng -k trên loopback.
login() {
  local reply
  reply="$(curl -sk --max-time 15 -H "Origin: $upgrade_origin" -H 'Content-Type: application/json' -c "$tmp/jar" \
    --data-binary @- "$upgrade_origin/api/v1/auth/login" <<<"{\"username\":\"upgrade-admin\",\"password\":\"$admin_password\"}")"
  csrf="$(sed -nE 's/.*"csrf_token":"([A-Za-z0-9_-]{43})".*/\1/p' <<<"$reply")"
  if [[ -z "$csrf" ]]; then
    failure="đăng nhập Administrator của bài thử: $reply"
    echo "✘ $failure" >&2
    exit 1
  fi
}

# logout đóng phiên đang giữ. Một tài khoản chỉ được 3 phiên cùng lúc (mặc định của Identity & Access) và
# đăng nhập lại không đóng phiên cũ, nên bài đăng nhập quá ba lần phải đóng phiên trước khi đăng nhập tiếp,
# không thì lần thứ tư bị từ chối bằng LOGIN_DENIED chung chung.
logout() {
  local status
  status="$(curl -sk --max-time 15 -b "$tmp/jar" -o /dev/null -w '%{http_code}' -X POST \
    -H "Origin: $upgrade_origin" -H "X-CSRF-Token: $csrf" "$upgrade_origin/api/v1/auth/logout")"
  if [[ "$status" != 204 ]]; then
    failure="đăng xuất Administrator của bài thử: HTTP $status"
    echo "✘ $failure" >&2
    exit 1
  fi
}

# get_status in mã HTTP của GET $1 bằng phiên đang giữ.
get_status() {
  curl -sk --max-time 15 -b "$tmp/jar" -o /dev/null -w '%{http_code}' "$upgrade_origin/api/v1$1"
}

# start_old_lab giải nén mã ở old_commit, dựng lab từ mã đó và tạo Administrator.
# Image mang tên riêng để không đè image edr-*:dev của lab làm việc; cổng và
# origin riêng để không đụng lab làm việc.
start_old_lab() {
  git -C "$root" archive "$old_commit" | tar -x -C "$tmp"
  "$tmp/scripts/lab-env.sh"
  load_env
  export EDR_STORE_TLS_DIR="$tmp/deploy/compose/store-tls"
  export UPGRADE_IMAGE_PREFIX="$project" UPGRADE_PHASE="$old_phase"

  # Danh sách service lấy từ chính compose cũ, gồm cả profile tools.
  printf 'services:\n' >"$tmp/override.yaml"
  "${base[@]}" -f "$tmp/deploy/compose/compose.yaml" --profile tools config --format json |
    python3 -I -c '
import json, sys
for name, service in json.load(sys.stdin)["services"].items():
    image = service.get("image", "")
    if image.startswith("edr-"):
        print("  %s:\n    image: ${UPGRADE_IMAGE_PREFIX}/%s:${UPGRADE_PHASE}" % (name, image.split(":")[0]))
' >"$tmp/images.yaml"
  python3 -I - "$tmp/images.yaml" "$upgrade_origin" "$upgrade_port" >>"$tmp/override.yaml" <<'PY'
import sys
path, origin, port = sys.argv[1:]
extra = {
    "identity-access": ["    environment:", "      EDR_IDENTITY_ACCESS_CONSOLE_ORIGIN: '%s'" % origin],
    "api-gateway": ["    environment:", "      EDR_API_GATEWAY_ORIGIN: '%s'" % origin,
                    "    ports: !override ['127.0.0.1:%s:8443']" % port],
    "agent-gateway": ["    ports: !reset []"],
}
for line in open(path, encoding="utf-8"):
    print(line.rstrip("\n"))
    name = line.strip().rstrip(":")
    if line.startswith("  ") and not line.startswith("    "):
        current = name
    elif current in extra:
        print("\n".join(extra.pop(current)))
assert not extra, "service không còn trong compose: %s" % ", ".join(extra)
PY

  "${old[@]}" up -d --build --wait --wait-timeout 240
  "${old[@]}" exec -T identity-access /app/edr-identity-access admin init \
    --username upgrade-admin --password-file /dev/stdin <<<"$admin_password" >/dev/null
}

# upgrade_lab dừng lab cũ (giữ volume) rồi dựng mã hiện tại trên cùng volume,
# như người vận hành làm: chạy lab-env để thêm biến mật khẩu mới, giữ biến cũ.
upgrade_lab() {
  "${old[@]}" down
  cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
  cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
  "$tmp/scripts/lab-env.sh"
  load_env
  export UPGRADE_PHASE="$new_phase"
  active=new
  "${new[@]}" up -d --build --wait --wait-timeout 240 --remove-orphans
}

# Image chọn theo biến UPGRADE_PHASE chứ không theo tệp compose, nên mỗi lệnh dựng lại
# hay chạy container đặt biến đó của bản mình muốn.
#
# old_run chạy một job của bản cũ. new_job chạy một job một lần của bản mới. new_up và
# old_up dựng lại đúng các service được nêu bằng bản đó, không đụng service khác.
old_run() { UPGRADE_PHASE="$old_phase" "${old[@]}" run --rm -T --no-deps "$@"; }
new_job() { UPGRADE_PHASE="$new_phase" "${new[@]}" run --rm -T --no-deps "$@"; }
new_up() { UPGRADE_PHASE="$new_phase" "${new[@]}" up -d --no-deps --wait --wait-timeout 240 "$@"; }
old_up() { UPGRADE_PHASE="$old_phase" "${old[@]}" up -d --no-deps --wait --wait-timeout 240 "$@"; }

# enroll_sim đăng ký một bản cài mới có tệp trạng thái tên $1 bằng Agent giả lập của bản
# cũ và in agent_id. Nhóm "upgrade" phải có sẵn.
enroll_sim() {
  local token enrolled
  token="$("${old[@]}" exec -T agent-management /app/edr-agent-management token create --group upgrade --max-uses 1 --ttl 10m)"
  enrolled="$(old_run -e EDR_AGENT_SIM_STATE_FILE="/var/lib/edr-agent-sim/upgrade-$1.db" \
    -e EDR_AGENT_SIM_ENROLL_TOKEN="$token" agent-sim enroll)"
  echo "${enrolled#enrolled agent_id=}"
}

# api_post gửi JSON ($2) tới tuyến $1 bằng phiên đang giữ.
api_post() {
  curl -sk --max-time 30 -b "$tmp/jar" -H "Origin: $upgrade_origin" -H "X-CSRF-Token: $csrf" \
    -H 'Content-Type: application/json' --data-binary "$2" "$upgrade_origin/api/v1$1"
}
