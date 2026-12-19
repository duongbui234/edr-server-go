#!/bin/sh
# Cấp database, role và quyền sở hữu cho lab mới hoặc volume Phase 0 (ADR 0009).
set -eu

# provision nhận tên miền database ($1), mật khẩu migration ($2) và runtime
# ($3) từ Compose. psql đọc mật khẩu qua môi trường để chúng không nằm trong
# đối số tiến trình. Lỗi kết nối hoặc SQL làm bước cấp quyền thoát khác 0.
provision() {
  MIGRATION_PASSWORD="$2" RUNTIME_PASSWORD="$3" psql -X -v ON_ERROR_STOP=1 \
    --username postgres --dbname postgres --file /etc/edr/postgres/service.sql \
    -v db="edr_$1" -v migration="${1}_migration" -v runtime="${1}_runtime" -v legacy="$1"
}

provision agent_management "$EDR_AGENT_MANAGEMENT_DB_MIGRATION_PASSWORD" "$EDR_AGENT_MANAGEMENT_DB_RUNTIME_PASSWORD"
provision agent_gateway "$EDR_AGENT_GATEWAY_DB_MIGRATION_PASSWORD" "$EDR_AGENT_GATEWAY_DB_RUNTIME_PASSWORD"
provision identity_access "$EDR_IDENTITY_ACCESS_DB_MIGRATION_PASSWORD" "$EDR_IDENTITY_ACCESS_DB_RUNTIME_PASSWORD"
provision dlq "$EDR_DLQ_DB_MIGRATION_PASSWORD" "$EDR_DLQ_DB_RUNTIME_PASSWORD"
provision event_search "$EDR_EVENT_SEARCH_DB_MIGRATION_PASSWORD" "$EDR_EVENT_SEARCH_DB_RUNTIME_PASSWORD"
