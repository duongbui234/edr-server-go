#!/usr/bin/env bash
# Chạy Playwright trên image Console, IAM và pipeline sự kiện của cùng cây mã.
# Project và tệp môi trường tạm bảo vệ lab sẵn có trên máy chạy kiểm thử.
#
# Biến môi trường:
#   EDR_CONSOLE_LAB_PROJECT  tên project Compose tạm (edr-console-<pid>); bị
#                            dọn khi script kết thúc, nên tên trùng lab làm
#                            việc (COMPOSE_PROJECT_NAME, mặc định edr-lab) bị
#                            từ chối.
#   EDR_CONSOLE_LAB_PORT     cổng HTTPS của Console trên 127.0.0.1 (443).
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
port="${EDR_CONSOLE_LAB_PORT:-443}"
export EDR_CONSOLE_BASE_URL="https://127.0.0.1:$port"
export EDR_CONSOLE_TEST_SELF_SIGNED=1
export EDR_PHASE1_COMPOSE_FILE="$root/deploy/compose/compose.yaml"
export EDR_PHASE1_COMPOSE_OVERRIDE="$tmp/override.yaml"
export EDR_PHASE1_COMPOSE_ENV="$tmp/deploy/compose/.env"
export EDR_PHASE1_COMPOSE_PROJECT="${EDR_CONSOLE_LAB_PROJECT:-edr-console-$$}"
# cleanup dọn project này: tên trùng lab làm việc sẽ xoá dữ liệu của nó, nên
# dừng trước khi đụng Docker (review trục D, P1).
if [[ "$EDR_PHASE1_COMPOSE_PROJECT" == "${COMPOSE_PROJECT_NAME:-edr-lab}" || "$EDR_PHASE1_COMPOSE_PROJECT" == edr-lab ]]; then
  echo "EDR_CONSOLE_LAB_PROJECT=$EDR_PHASE1_COMPOSE_PROJECT trùng lab làm việc; chọn tên project khác" >&2
  rmdir "$tmp"
  exit 2
fi
compose=(docker compose -p "$EDR_PHASE1_COMPOSE_PROJECT" --env-file "$EDR_PHASE1_COMPOSE_ENV"
  -f "$EDR_PHASE1_COMPOSE_FILE" -f "$EDR_PHASE1_COMPOSE_OVERRIDE")

# cleanup chỉ dọn project do lần chạy này tạo. Log từ các service không
# in mật khẩu, token đăng ký hoặc phiên Console.
cleanup() {
  local status=$?
  if [[ -f "$EDR_PHASE1_COMPOSE_OVERRIDE" && -f "$EDR_PHASE1_COMPOSE_ENV" ]]; then
    if ((status != 0)); then
      "${compose[@]}" logs --tail 80 --no-color >&2 || true
    fi
    # Phiên Agent chạy bằng compose run có thể còn giữ volume sau compose down.
    local -a oneoffs=()
    mapfile -t oneoffs < <(docker ps -aq --filter "label=com.docker.compose.project=$EDR_PHASE1_COMPOSE_PROJECT" \
      --filter "label=com.docker.compose.oneoff=True")
    if ((${#oneoffs[@]})); then
      docker rm -f "${oneoffs[@]}" >/dev/null 2>&1 || true
    fi
    "${compose[@]}" --profile tools down -v --remove-orphans >/dev/null 2>&1 || true
  fi
  # Log của các service dài hàng nghìn dòng và nằm sau kết quả Playwright, nên nhắc lại ca nào hỏng và vì sao ở cuối: trang
  # CI chỉ giữ phần đuôi.
  if ((status != 0)) && [[ -f "$tmp/playwright.log" ]]; then
    echo "Các ca Playwright hỏng:" >&2
    sed -nE '/^  [0-9]+\) /,$p' "$tmp/playwright.log" | head -200 >&2
  fi
  rm -rf "$tmp"
}
trap cleanup EXIT

mkdir -p "$tmp/scripts" "$tmp/deploy/compose"
cp "$root/scripts/lab-env.sh" "$tmp/scripts/lab-env.sh"
cp "$root/deploy/compose/.env.example" "$tmp/deploy/compose/.env.example"
bash "$tmp/scripts/lab-env.sh"
export EDR_STORE_TLS_DIR="$tmp/deploy/compose/store-tls"

# Agent chỉ chạy từ mạng Compose. HTTPS duy nhất được mở trên loopback,
# dùng origin chính xác để IAM kiểm Origin khi ghi.
cat >"$EDR_PHASE1_COMPOSE_OVERRIDE" <<YAML
services:
  agent-gateway:
    ports: !reset []
  api-gateway:
    environment:
      EDR_API_GATEWAY_ORIGIN: '${EDR_CONSOLE_BASE_URL%:443}'
    ports: !override ['127.0.0.1:$port:8443']
  identity-access:
    environment:
      EDR_IDENTITY_ACCESS_CONSOLE_ORIGIN: '${EDR_CONSOLE_BASE_URL%:443}'
      # Ca "Fixture giới hạn nhóm" của phase2.spec.ts ghi iam_user_group_scope;
      # sản phẩm để tắt (06.23 việc mở 10).
      EDR_IDENTITY_ACCESS_GROUP_SCOPE_FIXTURE: 'true'
  integration-service:
    environment:
      # Liên kết trong email dựng từ địa chỉ này: phải đúng địa chỉ mà trình duyệt của bài thử mở.
      EDR_API_GATEWAY_ORIGIN: '${EDR_CONSOLE_BASE_URL%:443}'
  agent-sim-proxy:
    extends:
      file: '$EDR_PHASE1_COMPOSE_FILE'
      service: agent-sim
    environment:
      EDR_AGENT_SIM_PROXY_URL: 'http://console-connect-proxy:3128'
    networks: !override [proxy-client]
  console-connect-proxy:
    image: node:24.22.1-bookworm-slim@sha256:be8204d4bd327363357f532187b752ff62759c31bedf98e9e18fc08c9cbd605c
    command: [node, /test/connect-proxy.mjs]
    volumes:
      - '$root/web/console/tests/connect-proxy.mjs:/test/connect-proxy.mjs:ro'
    read_only: true
    cap_drop: [ALL]
    networks: [proxy-client, backend]
networks:
  proxy-client:
    internal: true
YAML

# dlq: ca phát lại Phase 2 lùi offset Event normalize bằng job dlq-rewind. package-tool: đóng và ký gói cho ca nhập gói
# của Phase 6.
"${compose[@]}" build agent-sim dlq package-tool
# API Gateway vẫn khởi động độc lập với kho; bài duyệt sự kiện cần đủ pipeline.
# Prometheus cho Tình trạng thu thập và ca dừng Prometheus của Phase 2.
# Alert Management cho trang Cảnh báo của Phase 3, Detection engine để certutil của agent giả lập thành
# cảnh báo. Integration Service cho trang Tích hợp của Phase 5, siem-receiver đóng vai SIEM của tổ chức, hai
# mail-receiver đóng vai máy chủ thư của tổ chức (STARTTLS và TLS ngay), taxii-server đóng vai server tin tình báo.
# Update Service cho trang Gói cập nhật của Phase 6.
"${compose[@]}" up -d --build --wait --wait-timeout 180 api-gateway agent-gateway event-normalize event-sink event-search \
  alert-management detection-engine integration-service update-service siem-receiver mail-receiver mail-receiver-tls taxii-server prometheus
export EDR_CONSOLE_TEST_USERNAME=edr-console-admin
export EDR_CONSOLE_TEST_PASSWORD="console-$(head -c 24 /dev/urandom | base64)"
"${compose[@]}" exec -T identity-access /app/edr-identity-access admin init \
  --username "$EDR_CONSOLE_TEST_USERNAME" --password-file /dev/stdin <<<"$EDR_CONSOLE_TEST_PASSWORD"

cd "$root/web/console"
if [[ ! -x node_modules/.bin/playwright ]]; then npm ci; fi
npx playwright install chromium
# Tham số của script đi tiếp tới Playwright, ví dụ --grep 'Phase 2' để chạy
# riêng một nhóm ca khi sửa; make lab-console không truyền gì.
PLAYWRIGHT_LIST_PRINT_STEPS=1 npm run test:e2e -- --reporter=list --workers=1 --grep-invert '12. Nâng cấp' "$@" | tee "$tmp/playwright.log"
