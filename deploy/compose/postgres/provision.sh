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
provision alert_management "$EDR_ALERT_MANAGEMENT_DB_MIGRATION_PASSWORD" "$EDR_ALERT_MANAGEMENT_DB_RUNTIME_PASSWORD"
provision detection_engine "$EDR_DETECTION_ENGINE_DB_MIGRATION_PASSWORD" "$EDR_DETECTION_ENGINE_DB_RUNTIME_PASSWORD"
provision integration_service "$EDR_INTEGRATION_SERVICE_DB_MIGRATION_PASSWORD" "$EDR_INTEGRATION_SERVICE_DB_RUNTIME_PASSWORD"
provision update_service "$EDR_UPDATE_SERVICE_DB_MIGRATION_PASSWORD" "$EDR_UPDATE_SERVICE_DB_RUNTIME_PASSWORD"

# Hạn giao dịch bỏ dở của Agent Management, cho mọi giao dịch của role runtime
# (LLD 9.3 mục 4.3). Máy chạy dịch vụ mất điện giữa giao dịch thì PostgreSQL nhả
# khoá sau 30 giây, thay vì chờ TCP báo chết hơn 2 giờ; không có nó thì một Máy bị
# khoá làm mọi yêu cầu có Máy đó nhận 503. Chỉ áp cho kết nối mở sau lệnh này.
psql -X -v ON_ERROR_STOP=1 --username postgres --dbname postgres \
  --command "ALTER ROLE agent_management_runtime SET idle_in_transaction_session_timeout = '30s'"
# Update Service cũng vậy (06.20 mục 11.1): máy mất điện khi đang giữ khoá kho gói thì
# khoá tự nhả sau 30 giây.
psql -X -v ON_ERROR_STOP=1 --username postgres --dbname postgres \
  --command "ALTER ROLE update_service_runtime SET idle_in_transaction_session_timeout = '30s'"

# Role thứ ba của Agent Management, chỉ cho lệnh phục hồi sau khi khôi phục
# PostgreSQL (06.1 Q50; ticket 13 Phase 2). Chạy sau khi database đã có; mật
# khẩu đi qua môi trường như hai role trên.
RESTORE_PASSWORD="$EDR_AGENT_MANAGEMENT_DB_RESTORE_PASSWORD" psql -X -v ON_ERROR_STOP=1 \
  --username postgres --dbname edr_agent_management --file /etc/edr/postgres/restore-role.sql \
  -v db=edr_agent_management -v restore=agent_management_restore
