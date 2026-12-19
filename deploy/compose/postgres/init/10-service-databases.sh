#!/bin/sh
# Tạo database và role riêng cho từng service (ADR 0002).
# Tệp lịch sử Phase 0. Từ Phase 1, Compose dùng postgres-provision để xử lý
# cả volume mới lẫn volume đã có dữ liệu (xem ../provision.sh và ADR 0009).
#
# Image postgres chạy các tệp trong /docker-entrypoint-initdb.d MỘT LẦN, khi
# volume dữ liệu còn trống. Đổi tệp này sau khi đã có dữ liệu thì phải xoá
# volume (make lab-clean) để chạy lại, hoặc viết migration tương ứng.
#
# Mỗi role chỉ là chủ database của mình. REVOKE CONNECT FROM PUBLIC để role
# khác (kể cả service khác) không mở được kết nối vào database đó.
set -eu

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname postgres \
  -v am_pw="$EDR_AGENT_MANAGEMENT_DB_PASSWORD" \
  -v gw_pw="$EDR_AGENT_GATEWAY_DB_PASSWORD" <<'SQL'
-- Agent Management: token đăng ký, agent, chứng chỉ (04.3 mục 9.2).
CREATE ROLE agent_management LOGIN PASSWORD :'am_pw';
CREATE DATABASE edr_agent_management OWNER agent_management;
REVOKE ALL ON DATABASE edr_agent_management FROM PUBLIC;

-- Agent Gateway: mốc đã nhận của từng luồng (06.1).
CREATE ROLE agent_gateway LOGIN PASSWORD :'gw_pw';
CREATE DATABASE edr_agent_gateway OWNER agent_gateway;
REVOKE ALL ON DATABASE edr_agent_gateway FROM PUBLIC;
SQL
