-- +goose Up
-- Tin ngắt đến sau khi quá hạn không dời mốc offline dù có giờ quan sát mới.
ALTER TABLE agent_session ADD COLUMN offline_since timestamptz;
GRANT UPDATE (offline_since) ON agent_session TO agent_management_runtime;

-- +goose Down
ALTER TABLE agent_session DROP COLUMN offline_since;
