-- +goose Up
-- Phạm vi bị chặn theo 06.1, tách khỏi cursor để giữ qua đổi epoch.
CREATE TABLE agent_receive_hold (
  hold_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, -- Định danh cố định để khoá khi tách khoảng.
  agent_id uuid NOT NULL, -- Giữ khoảng ngay cả khi bản sao không có bản cài này.
  stream smallint NOT NULL CHECK (stream BETWEEN 1 AND 5), -- Chỉ chặn đúng luồng.
  queue_epoch bytea CHECK (octet_length(queue_epoch) = 16), -- NULL chặn mọi epoch.
  first_seq bigint NOT NULL CHECK (first_seq >= 1), -- Cận dưới đóng.
  last_seq bigint NOT NULL CHECK (last_seq >= first_seq) -- Cận trên đóng.
);
CREATE INDEX agent_receive_hold_stream ON agent_receive_hold (agent_id, stream);

-- Runtime chỉ đọc. Việc lập và thu hẹp khoảng do công cụ phục hồi quản lý.
GRANT SELECT ON agent_receive_hold TO agent_management_runtime;

-- +goose Down
DROP TABLE agent_receive_hold;
