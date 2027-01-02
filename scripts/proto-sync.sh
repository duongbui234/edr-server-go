#!/usr/bin/env bash
# Kiểm hợp đồng protobuf trong repo còn khớp bản thiết kế trong LLD:
#   - proto/edr/lab/uplink/v1/uplink.proto         ↔ 06.1, mục "Protobuf tối thiểu cho lab"
#   - proto/edr/lab/enroll/v1/enroll.proto         ↔ 06.11, mục "Protobuf: agent ↔ Agent Gateway"
#   - proto/edr/internal/agentmanagement/v1/agent_management.proto
#                                                  ↔ 06.11, mục "Protobuf: Agent Gateway ↔ Agent Management"
#   - agent_administration.proto trong cùng package ↔ 06.11, mục "Protobuf: quản trị Agent"
#   - agent_presence.proto trong cùng package        ↔ 06.1, mục "Protobuf: trạng thái kết nối Agent"
#   - proto/edr/lab/raw/v1/raw.proto               ↔ 06.4, mục "2. Envelope nội bộ và định danh"
#   - proto/edr/lab/updatepackage/v1/update_package.proto
#                                                  ↔ 06.20, mục "9.1 Manifest"
#   - proto/edr/internal/identityaccess/v1/auth.proto
#                                                  ↔ 06.23, mục "Protobuf: API Gateway ↔ Identity & Access"
#   - proto/edr/internal/alertmanagement/v1/alert_management.proto
#                                                  ↔ 06.19, mục "9.1 gRPC", khối đầu tiên
#   - proto/edr/internal/detectionengine/v1/detection_engine.proto
#                                                  ↔ 06.16, mục "10. Hợp đồng gRPC, quyền và kiểm toán", khối đầu tiên
#   - rule_package_admin.proto trong cùng package    ↔ 06.16, mục "24.1 gRPC cho API Gateway"
#   - rule_package.proto trong cùng package          ↔ 06.20, mục "9.4 Update Service → Detection engine"
#   - agent_command.proto trong cùng package        ↔ LLD 9.3, mục "6.3 Agent Gateway và Agent Management"
#   - agent_policy.proto trong cùng package         ↔ LLD 9.3, mục "23.2 gRPC của Agent Management"
#   - agent_quarantine.proto trong cùng package     ↔ LLD 9.4, mục "8.3 Agent Management"
#   - agent_lifecycle.proto trong cùng package      ↔ LLD 9.7, mục "8.3 Dịch vụ mới"
#   - proto/edr/internal/integrationservice/v1/integration_service.proto
#                                                  ↔ 06.22, mục "9.1 gRPC"
#   - email.proto trong cùng package                 ↔ 06.22, mục "25.2 gRPC: email.proto"
#   - ioc_source.proto trong cùng package            ↔ 06.22, mục "41.2 gRPC: ioc_source.proto"
#   - proto/edr/internal/alertmanagement/v1/email_rule.proto
#                                                  ↔ 06.19, mục "22.1 gRPC của Alert Management"
#   - proto/edr/internal/agentmanagement/v1/group_directory.proto
#                                                  ↔ 06.19, mục "22.2 gRPC của Agent Management"
#   - proto/edr/internal/updateservice/v1/package_admin.proto
#                                                  ↔ 06.20, mục "9.2 API Gateway ↔ Update Service"
#   - proto/edr/internal/agentmanagement/v1/package_catalog.proto
#                                                  ↔ 06.20, mục "9.3 Update Service → Agent Management"
#   - agent_upgrade.proto trong cùng package         ↔ 06.21, mục "12.3 Dịch vụ mới", khối đầu tiên
#   - agent_content.proto trong cùng package         ↔ 06.20, mục "Tệp mới agent_content.proto" trong 25.2, khối đầu tiên
# và bản chép cho bài lab: lab/mtls/uplink.proto ↔ 06.1.
#
# "Khớp" = cùng message, trường, số trường, kiểu, enum và dải reserved; comment
# được phép khác. Dùng "buf breaking" loại PACKAGE theo cả hai chiều: chiều
# này bắt phần bị xoá hay đổi, chiều ngược lại bắt phần được thêm.
# Thoát 0 nếu khớp; khác 0 và in chỗ lệch nếu không.
#
# Tham số qua biến môi trường:
#   BUF  lệnh chạy buf. Makefile truyền vào; mặc định
#        "go tool -modfile=tools/go.mod buf".
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
# go tool cần chạy trong module của repo để tìm tools/go.mod.
cd "$root"
read -r -a buf <<< "${BUF:-go tool -modfile=tools/go.mod buf}"

work="$(mktemp -d)"
trap 'rm -r "$work"' EXIT

# extract_block in khối ```proto đầu tiên trong mục có tiêu đề $2 của tệp $1.
# Gặp tiêu đề kế tiếp (## hoặc ###) mà chưa thấy khối thì dừng, để không lấy
# nhầm khối proto của mục sau khi mục này mất khối. Không thấy khối thì lỗi.
extract_block() {
  local file="$1" heading="$2" out
  out="$(awk -v heading="$heading" '
    $0 == heading { in_section = 1; next }
    in_section && !in_block && /^##/ { exit }
    in_section && /^```proto/ { in_block = 1; next }
    in_block && /^```/ { exit }
    in_block { print }
  ' "$file")"
  if [[ -z "$out" ]]; then
    echo "proto-sync: không tìm thấy khối proto trong mục \"$heading\" của $file" >&2
    return 1
  fi
  printf '%s\n' "$out"
}

lld="$root/docs/06-thiet-ke-chi-tiet"
# doc: cây proto dựng lại từ các LLD, cùng đường dẫn với proto/ để import khớp.
mkdir -p "$work/doc/edr/lab/uplink/v1" "$work/doc/edr/lab/enroll/v1" "$work/doc/edr/internal/agentmanagement/v1"
mkdir -p "$work/doc/edr/internal/identityaccess/v1" "$work/doc/edr/lab/raw/v1"
extract_block "$lld/01-giao-tiep-agent-server.md" "### Protobuf tối thiểu cho lab" \
  > "$work/doc/edr/lab/uplink/v1/uplink.proto"
extract_block "$lld/11-dang-ky-agent.md" "### Protobuf: agent ↔ Agent Gateway" \
  > "$work/doc/edr/lab/enroll/v1/enroll.proto"
extract_block "$lld/11-dang-ky-agent.md" "### Protobuf: Agent Gateway ↔ Agent Management" \
  > "$work/doc/edr/internal/agentmanagement/v1/agent_management.proto"
extract_block "$lld/11-dang-ky-agent.md" "### Protobuf: quản trị Agent" \
  > "$work/doc/edr/internal/agentmanagement/v1/agent_administration.proto"
extract_block "$lld/01-giao-tiep-agent-server.md" "### Protobuf: trạng thái kết nối Agent" \
  > "$work/doc/edr/internal/agentmanagement/v1/agent_presence.proto"
extract_block "$lld/01-giao-tiep-agent-server.md" "### Protobuf: thông báo thay đổi và đối chiếu phiên" \
  > "$work/doc/edr/internal/agentmanagement/v1/agent_downlink.proto"
extract_block "$lld/09-03-gui-xuong-agent.md" "### 6.3 Agent Gateway và Agent Management" \
  > "$work/doc/edr/internal/agentmanagement/v1/agent_command.proto"
extract_block "$lld/09-03-gui-xuong-agent.md" "### 23.2 gRPC của Agent Management" \
  > "$work/doc/edr/internal/agentmanagement/v1/agent_policy.proto"
extract_block "$lld/09-04-ket-qua-bao-ve-tai-may.md" "### 8.3 Agent Management" \
  > "$work/doc/edr/internal/agentmanagement/v1/agent_quarantine.proto"
# Mục này có thêm khối thứ hai, chép từ agent_administration.proto của 06.11 cho dễ đọc; extract_block chỉ lấy khối đầu.
extract_block "$lld/09-07-vong-doi-agent.md" "### 8.3 Dịch vụ mới" \
  > "$work/doc/edr/internal/agentmanagement/v1/agent_lifecycle.proto"
extract_block "$lld/23-danh-tinh-va-quan-tri.md" "### Protobuf: API Gateway ↔ Identity & Access" \
  > "$work/doc/edr/internal/identityaccess/v1/auth.proto"
# Hợp đồng đọc kho nội bộ giữa API Gateway và Event Search.
mkdir -p "$work/doc/edr/internal/eventsearch/v1"
extract_block "$lld/23-danh-tinh-va-quan-tri.md" "### Protobuf: API Gateway ↔ Event Search" \
  > "$work/doc/edr/internal/eventsearch/v1/event_search.proto"
# Hợp đồng đọc cảnh báo giữa API Gateway và Alert Management. Mục này có thêm
# khối thứ hai cho phần chưa làm; extract_block chỉ lấy khối đầu.
mkdir -p "$work/doc/edr/internal/alertmanagement/v1"
extract_block "$lld/19-alert-management.md" "### 9.1 gRPC" \
  > "$work/doc/edr/internal/alertmanagement/v1/alert_management.proto"
# Hợp đồng đọc luật giữa API Gateway và Detection engine. Như 06.19, mục này có
# thêm khối thứ hai cho phần chưa làm; extract_block chỉ lấy khối đầu.
mkdir -p "$work/doc/edr/internal/detectionengine/v1"
extract_block "$lld/16-detection-engine-va-luat.md" "## 10. Hợp đồng gRPC, quyền và kiểm toán" \
  > "$work/doc/edr/internal/detectionengine/v1/detection_engine.proto"
# Gói luật: hợp đồng với API Gateway do 06.16 giữ, hợp đồng với Update Service do 06.20 giữ.
extract_block "$lld/16-detection-engine-va-luat.md" '### 24.1 gRPC cho API Gateway: `rule_package_admin.proto`' \
  > "$work/doc/edr/internal/detectionengine/v1/rule_package_admin.proto"
extract_block "$lld/20-update-service.md" '### 9.4 Update Service → Detection engine: `rule_package.proto`' \
  > "$work/doc/edr/internal/detectionengine/v1/rule_package.proto"
# Hợp đồng cấu hình và tình trạng tích hợp giữa API Gateway và Integration Service.
mkdir -p "$work/doc/edr/internal/integrationservice/v1"
extract_block "$lld/22-integration-service.md" "### 9.1 gRPC" \
  > "$work/doc/edr/internal/integrationservice/v1/integration_service.proto"
extract_block "$lld/22-integration-service.md" "### 25.2 gRPC: \`email.proto\`" \
  > "$work/doc/edr/internal/integrationservice/v1/email.proto"
extract_block "$lld/22-integration-service.md" "### 41.2 gRPC: \`ioc_source.proto\`" \
  > "$work/doc/edr/internal/integrationservice/v1/ioc_source.proto"
# Hợp đồng quy tắc email giữa API Gateway và Alert Management, và cây nhóm Alert Management lấy từ Agent Management.
extract_block "$lld/19-alert-management.md" "### 22.1 gRPC của Alert Management" \
  > "$work/doc/edr/internal/alertmanagement/v1/email_rule.proto"
extract_block "$lld/19-alert-management.md" "### 22.2 gRPC của Agent Management" \
  > "$work/doc/edr/internal/agentmanagement/v1/group_directory.proto"
# Hợp đồng kho gói cập nhật giữa API Gateway và Update Service.
mkdir -p "$work/doc/edr/internal/updateservice/v1"
extract_block "$lld/20-update-service.md" "### 9.2 API Gateway ↔ Update Service: \`package_admin.proto\`" \
  > "$work/doc/edr/internal/updateservice/v1/package_admin.proto"
# Danh mục phiên bản mà Update Service báo cho Agent Management.
extract_block "$lld/20-update-service.md" "### 9.3 Update Service → Agent Management: \`package_catalog.proto\`" \
  > "$work/doc/edr/internal/agentmanagement/v1/package_catalog.proto"
# Hợp đồng phiên bản Agent đích và tiến độ nâng cấp. Mục này có thêm khối thứ hai cho phần chưa làm; extract_block chỉ
# lấy khối đầu.
extract_block "$lld/21-nang-cap-agent.md" '### 12.3 Dịch vụ mới: `agent_upgrade.proto`' \
  > "$work/doc/edr/internal/agentmanagement/v1/agent_upgrade.proto"
# Hợp đồng phát hành bộ nhận diện mã độc. Mục này có thêm khối thứ hai cho phần chưa làm; extract_block chỉ lấy khối đầu.
extract_block "$lld/20-update-service.md" '#### Tệp mới `agent_content.proto`' \
  > "$work/doc/edr/internal/agentmanagement/v1/agent_content.proto"
# Envelope trên agent.events.raw (06.4): mục cấp "##", khối proto nằm trước
# mọi tiêu đề con nên extract_block dừng đúng chỗ.
extract_block "$lld/04-luoc-do-su-kien.md" "## 2. Envelope nội bộ và định danh" \
  > "$work/doc/edr/lab/raw/v1/raw.proto"
# Payload của luồng SCAN dùng package riêng với uplink.
mkdir -p "$work/doc/edr/lab/scan/v1"
extract_block "$lld/04-luoc-do-su-kien.md" "### Protobuf: lịch sử bảo vệ SCAN" \
  > "$work/doc/edr/lab/scan/v1/scan.proto"
# Manifest của gói cập nhật (06.20). Tiêu đề có dấu backtick nên phải đặt trong
# nháy đơn: trong nháy kép bash sẽ chạy phần giữa hai dấu đó như một lệnh.
mkdir -p "$work/doc/edr/lab/updatepackage/v1"
extract_block "$lld/20-update-service.md" '### 9.1 Manifest: `update_package.proto`' \
  > "$work/doc/edr/lab/updatepackage/v1/update_package.proto"
# repo: bản dùng để sinh code. Chép ra ngoài vì thư mục proto/ thuộc workspace
# ở gốc repo, buf không nhận nó làm input riêng.
cp -R "$root/proto" "$work/repo"
# lab: bản chép cho lab/mtls; chỉ có uplink nên so với một mình 06.1 uplink.
mkdir "$work/lab" "$work/doc-uplink"
cp "$root/lab/mtls/uplink.proto" "$work/lab/uplink.proto"
cp "$work/doc/edr/lab/uplink/v1/uplink.proto" "$work/doc-uplink/uplink.proto"

config='{"version":"v2","breaking":{"use":["PACKAGE"]}}'
status=0
# Mỗi cặp "a:b" = chạy buf breaking cho bản a so với bản b. Mỗi cặp bản chạy
# cả hai chiều: chiều a:b bắt phần b có mà a mất hoặc đổi; chiều b:a bắt phần
# a thêm mà b không có. Bản trong LLD (doc) là gốc.
for pair in repo:doc doc:repo lab:doc-uplink doc-uplink:lab; do
  # ${pair%%:*} = phần trước dấu ":", ${pair#*:} = phần sau.
  a="${pair%%:*}" b="${pair#*:}"
  if ! "${buf[@]}" breaking "$work/$a" --against "$work/$b" --config "$config"; then
    echo "proto-sync: bản $a lệch so với bản $b (doc = LLD 06.1, 06.4, 06.11, 06.16, 06.19, 06.20, 06.21, 06.22, 06.23, 9.3, 9.4 và 9.7)" >&2
    status=1
  fi
done
[[ $status -eq 0 ]] && echo "proto-sync: proto của repo khớp LLD 06.1, 06.4, 06.11, 06.16, 06.19, 06.20, 06.21, 06.22, 06.23, 9.3, 9.4, 9.7; lab/mtls khớp 06.1"
exit $status
