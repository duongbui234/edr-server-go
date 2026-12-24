-- +goose Up
-- Chép bản ghi kiểm toán có trước nâng cấp vào kho gom (06.23 mục 8.6; người
-- dùng, 24/12/2026). Tách khỏi migration 00005 để khoá chặn ghi lúc tạo trigger
-- không kéo dài suốt thời gian chép. Dòng ghi giữa hai migration đã do trigger
-- đưa vào, nên trùng ID thì bỏ.
INSERT INTO audit_archive (id, occurred_at, service, event_type, actor_type, actor_id, actor_ip, agent_id,
  action, object_type, object_id, outcome, reason_code, operation_reason, request_id, details)
SELECT id, occurred_at, service, event_type, actor_type, actor_id, actor_ip, agent_id,
  action, object_type, object_id, outcome, reason_code, operation_reason, request_id, details
FROM audit_events
ON CONFLICT (id) DO NOTHING;

-- +goose Down
-- Bản gốc vẫn ở audit_events; bản chép bỏ cùng bảng ở migration 00005.
SELECT 1;
