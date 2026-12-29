#!/bin/sh
# Cấp danh tính, topic và ACL Redpanda (06.4 mục 1). Job nhận các mật khẩu
# từ Compose và gọi Admin API HTTPS chỉ ở loopback của broker.
# Chạy lại cập nhật mật khẩu, không xoá topic, bản ghi hay consumer offset.
# Thoát khác 0 khi broker từ chối cấu hình, cấp danh tính, topic hoặc ACL.
set -eu

# write_caching_default=false: ghi bền trước khi xác nhận (06.1 "Trình tự
#   ghi lô" bước 3).
# auto_create_topics_enabled=false: chỉ tạo topic có chủ đích.
# kafka_enable_authorization=true: bật kiểm ACL trên cổng Kafka. Tắt thì mọi
#   danh tính đã xác thực SCRAM đọc ghi được mọi topic, ACL bên dưới vô dụng.
rpk cluster config set write_caching_default=false auto_create_topics_enabled=false kafka_enable_authorization=true
# Chỉ danh tính cấp quyền là superuser (bỏ qua ACL), để job này tạo topic và
# ACL; danh tính runtime chỉ có đúng quyền ACL cấp dưới đây.
rpk cluster config set superusers '["edr_provision"]'
# Prometheus cần số đo offset của từng partition và consumer group.
rpk cluster config set enable_consumer_group_metrics '["group","partition"]'

# provision_user nhận tên ($1) và mật khẩu ($2) của một danh tính từ biến
# triển khai. Cập nhật nếu có, tạo nếu chưa có. Không in đầu ra có thể chứa
# mật khẩu; nếu cả hai thất bại thì báo tên và để Compose chặn service.
provision_user() {
  if ! rpk security user update "$1" --new-password "$2" >/dev/null 2>&1 &&
     ! rpk security user create "$1" --new-password "$2" >/dev/null 2>&1; then
    echo "không cấp được danh tính Redpanda $1" >&2
    exit 1
  fi
}
provision_user edr_provision "$RPK_PASS"
# Bật kiểm quyền HTTP trước khi Compose mở Prometheus. Chứng chỉ client của
# Prometheus chỉ qua lớp mTLS, không cấp quyền Admin API cho nó.
rpk cluster config set admin_api_require_auth true
provision_user agent-gateway "$EDR_KAFKA_AGENT_GATEWAY_PASSWORD"
provision_user agent-management "$EDR_KAFKA_AGENT_MANAGEMENT_PASSWORD"
provision_user identity-access "$EDR_KAFKA_IDENTITY_ACCESS_PASSWORD"
provision_user event-normalize "$EDR_KAFKA_EVENT_NORMALIZE_PASSWORD"
provision_user event-sink "$EDR_KAFKA_EVENT_SINK_PASSWORD"
provision_user dlq "$EDR_KAFKA_DLQ_PASSWORD"
provision_user dlq-rewind "$EDR_KAFKA_DLQ_REWIND_PASSWORD"
provision_user restore "$EDR_KAFKA_RESTORE_PASSWORD"
provision_user alert-management "$EDR_KAFKA_ALERT_MANAGEMENT_PASSWORD"
provision_user detection-engine "$EDR_KAFKA_DETECTION_ENGINE_PASSWORD"
provision_user event-search "$EDR_KAFKA_EVENT_SEARCH_PASSWORD"
provision_user integration-service "$EDR_KAFKA_INTEGRATION_SERVICE_PASSWORD"
provision_user update-service "$EDR_KAFKA_UPDATE_SERVICE_PASSWORD"

# Topic alert (LLD 06.19 mục 3.1): bản tin cảnh báo của Agent Management,
# Identity & Access và Detection engine, Alert Management đọc. Giữ 7 ngày =
# 604800000 ms: Alert Management dừng tới mức đó vẫn đọc tiếp được, và một
# bản sao PostgreSQL cũ tới mức đó còn đọc lại được phần thiếu. segment.ms
# 1 ngày = 86400000 ms: broker chỉ xoá theo hạn từng segment đã đóng, mà
# topic ít bản tin có thể giữ một segment mở nhiều tuần. --if-not-exists
# không đổi cấu hình topic có sẵn trên volume cũ, nên alter-config đặt lại
# cả hai mỗi lần dựng. message.timestamp.type=LogAppendTime: bản ghi mang giờ
# broker nhận thay cho giờ của bên gửi (LLD 06.22 Đ8), để chọn khoảng giờ gửi lại
# SIEM không sót bản tin vì đồng hồ các bên gửi lệch nhau.
rpk topic create --if-not-exists --partitions 1 --replicas 1 -c retention.ms=604800000 -c segment.ms=86400000 alert
rpk topic alter-config alert --set retention.ms=604800000 --set segment.ms=86400000 --set message.timestamp.type=LogAppendTime
# Topic audit (06.23 mục 8.2): bản sao bản ghi kiểm toán của các service,
# Identity & Access gom về một chỗ. Một partition để bản tin đi đúng thứ tự
# gửi. Giữ 7 ngày và segment 1 ngày như alert, cùng lý do.
rpk topic create --if-not-exists --partitions 1 --replicas 1 -c retention.ms=604800000 -c segment.ms=86400000 audit
rpk topic alter-config audit --set retention.ms=604800000 --set segment.ms=86400000
# Topic trạng thái và lệnh của Phase 1, giữ dữ liệu trên volume cũ.
rpk topic create --if-not-exists --partitions 1 --replicas 1 agent.status
rpk topic create --if-not-exists --partitions 1 --replicas 1 agent.downlink
# Kết quả lệnh (LLD 9.3 mục 6.4), key agent_id: Agent Gateway ghi, Agent
# Management đọc. Giữ 7 ngày và segment 1 ngày như alert, cùng lý do: Agent
# Management dừng hoặc database được khôi phục trong mức đó vẫn đọc lại được.
rpk topic create --if-not-exists --partitions 1 --replicas 1 -c retention.ms=604800000 -c segment.ms=86400000 agent.cmdresult
rpk topic alter-config agent.cmdresult --set retention.ms=604800000 --set segment.ms=86400000
# Lô sự kiện Gateway ghi trước khi trả Ack (06.1 "Trình tự ghi lô"
# bước 3), key agent_id, giữ 72 giờ = 259200000 ms (06.4 mục 1;
# rawcontract.Retention). --if-not-exists không đổi cấu hình của topic
# đã có trên volume cũ, nên alter-config đặt lại thời hạn mỗi lần dựng.
rpk topic create --if-not-exists --partitions 1 --replicas 1 -c retention.ms=259200000 agent.events.raw
rpk topic alter-config agent.events.raw --set retention.ms=259200000
# SCAN giữ cùng hạn với lô telemetry trên topic riêng của lịch sử bảo vệ.
rpk topic create --if-not-exists --partitions 1 --replicas 1 -c retention.ms=259200000 agent.scan
rpk topic alter-config agent.scan --set retention.ms=259200000
# Sự kiện OCSF Event normalize ghi, key agent_id, Event sink đọc; giữ
# 72 giờ để Event sink bắt kịp khi ClickHouse dừng lâu (06.4 mục 1;
# normcontract.Retention). Đặt lại thời hạn mỗi lần dựng như trên.
rpk topic create --if-not-exists --partitions 1 --replicas 1 -c retention.ms=259200000 events.norm
rpk topic alter-config events.norm --set retention.ms=259200000
# DLQ của Event normalize cho agent.events.raw (06.4 mục 1, 3;
# normcontract.DLQTopic): giá trị là nguyên byte envelope lỗi, giữ 7
# ngày = 604800000 ms để còn phát lại sau khi nguồn hết hạn 72 giờ.
# max.message.bytes 2 MiB = 2097152 (normcontract.DLQMaxMessageBytes):
# gấp đôi giới hạn mặc định của nguồn, để broker không từ chối bản ghi
# DLQ vì kích thước. Đặt lại cả hai mỗi lần dựng như trên.
rpk topic create --if-not-exists --partitions 1 --replicas 1 -c retention.ms=604800000 -c max.message.bytes=2097152 events.raw.dlq
rpk topic alter-config events.raw.dlq --set retention.ms=604800000 --set max.message.bytes=2097152
# DLQ SCAN giữ nguyên envelope, thời hạn và giới hạn như DLQ sự kiện thô.
rpk topic create --if-not-exists --partitions 1 --replicas 1 -c retention.ms=604800000 -c max.message.bytes=2097152 agent.scan.dlq
rpk topic alter-config agent.scan.dlq --set retention.ms=604800000 --set max.message.bytes=2097152
# DLQ của Event sink cho events.norm (06.4 mục 1, 3; sinkcontract.DLQTopic):
# bản ghi sai lược đồ đích, giá trị là nguyên byte events.norm. Cùng
# thời hạn và giới hạn kích thước với events.raw.dlq, đặt lại mỗi lần dựng.
rpk topic create --if-not-exists --partitions 1 --replicas 1 -c retention.ms=604800000 -c max.message.bytes=2097152 events.norm.dlq
rpk topic alter-config events.norm.dlq --set retention.ms=604800000 --set max.message.bytes=2097152

# grant nhận principal ($1), thao tác ($2) và tài nguyên chính xác (các
# tham số còn lại). Kafka suy DESCRIBE từ READ/WRITE. Thất bại dừng cả job.
grant() {
  principal="$1"; operation="$2"; shift 2
  rpk security acl create --allow-principal "User:$principal" --operation "$operation" "$@" >/dev/null
}

# Quyền idempotence chỉ cấp cho producer; quyền ghi vẫn kiểm từng topic.
for producer in agent-gateway agent-management identity-access detection-engine event-normalize event-sink dlq \
  dlq-rewind alert-management event-search integration-service update-service; do
  grant "$producer" idempotentwrite --cluster
done
grant agent-gateway write --topic agent.status,agent.events.raw,agent.scan,agent.cmdresult
grant agent-gateway read --topic agent.downlink
grant agent-management write --topic alert,agent.downlink
# agent.cmdresult để cập nhật lệnh, agent.scan để biết lần quét gần nhất của
# Máy (LLD 9.3 mục 6.4). Mỗi topic một group riêng, tách với Event normalize.
grant agent-management read --topic agent.status,agent.cmdresult,agent.scan
grant agent-management read --group edr-agent-management-presence-v1,edr-agent-management-cmdresult-v1,edr-agent-management-scan-v1
grant identity-access write --topic alert
# Kho gom kiểm toán: chỉ đọc topic audit. Bản ghi của chính Identity & Access
# vào kho bằng trigger, nên nó không có quyền ghi topic này.
grant identity-access read --topic audit
grant identity-access read --group edr-identity-access-audit-v1
# Bản sao kiểm toán của các nơi ghi (06.23 mục 8). dlq và dlq-rewind là hai danh
# tính của công cụ DLQ: lệnh nào ghi kiểm toán thì gửi luôn hàng chờ.
# Update Service chỉ có đúng quyền này trên bus (LLD 06.20 mục 3).
for writer in agent-management detection-engine alert-management event-search integration-service update-service dlq dlq-rewind; do
  grant "$writer" write --topic audit
done
# Detection engine chỉ ghi cảnh báo. Sự kiện nó đọc từ ClickHouse, không từ topic
# (LLD 06.16 mục 4), nên không có quyền đọc nào ở đây.
grant detection-engine write --topic alert
# Alert Management chỉ đọc topic alert: ngoài bản sao kiểm toán ở trên nó không
# ghi topic nào, kể cả DLQ (bản ghi hỏng vào bảng alert_reject của nó, LLD 06.19
# mục 3.5).
grant alert-management read --topic alert
grant alert-management read --group edr-alert-management-v1
# Integration Service đọc topic alert để gửi SIEM; group riêng chỉ để xem độ trễ,
# vị trí thật nằm trong PostgreSQL. Quyền ghi topic alert để báo sự cố của chính
# kết nối (LLD 06.22 mục 8 và 13). Bản sao kiểm toán của nó đã gửi qua
# vòng ở trên.
grant integration-service read --topic alert
grant integration-service write --topic alert
grant integration-service read --group edr-integration-service-siem-v1
grant event-normalize read --topic agent.events.raw,agent.scan
grant event-normalize read --group edr-event-normalize,edr-event-normalize-scan
grant event-normalize write --topic events.norm,events.raw.dlq,agent.scan.dlq
grant event-sink read --topic events.norm
grant event-sink read --group edr-event-sink
grant event-sink write --topic events.norm.dlq
grant dlq read --topic events.raw.dlq,events.norm.dlq,agent.scan.dlq
grant dlq write --topic agent.events.raw,agent.scan
# Lệnh phục hồi đọc hai topic nguồn và ba DLQ (recoveryTopics của Agent
# Management). events.norm.dlq giữ 7 ngày, lâu hơn topic nguồn, nên một số
# Event sink từ chối có thể chỉ còn ở đó.
grant restore read --topic agent.events.raw,agent.scan,events.raw.dlq,agent.scan.dlq,events.norm.dlq

# Preflight chỉ xem trần của đúng topic nó kiểm. Danh tính vận hành rewind
# dùng OffsetCommit và kiểm vị trí trên các cặp group/topic nguồn đã duyệt.
grant event-normalize describeconfigs --topic agent.events.raw,events.raw.dlq,agent.scan,agent.scan.dlq,events.norm
grant event-sink describeconfigs --topic events.norm,events.norm.dlq
grant dlq-rewind read --topic agent.events.raw,agent.scan,events.norm
grant dlq-rewind read,describe --group edr-event-normalize,edr-event-normalize-scan,edr-event-sink
