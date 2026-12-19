-- +goose Up
CREATE TABLE agent_session (
  session_id uuid PRIMARY KEY, -- ID mới chỉ do OpenSession cấp.
  agent_id uuid NOT NULL REFERENCES agent, -- Agent lấy từ chứng chỉ mTLS.
  certificate_serial_hex text NOT NULL REFERENCES agent_certificate (serial_hex), -- Chứng chỉ của đúng kết nối.
  gateway_service text NOT NULL, -- Dịch vụ đã được chính sách mTLS kiểm lúc mở.
  gateway_instance_id text NOT NULL CHECK (octet_length(gateway_instance_id) BETWEEN 1 AND 256), -- Tiến trình giữ stream.
  is_current boolean NOT NULL DEFAULT true, -- Bản ghi mới nhất của Agent, giữ cả khi đã ngắt.
  opened_at timestamptz NOT NULL, -- Đồng hồ Agent Management ở lần chấp nhận.
  last_seen_at timestamptz, -- Giờ Gateway nhận frame hợp lệ gần nhất.
  ended_at timestamptz, -- Giờ Agent Management áp dụng ngắt hoặc thay phiên.
  ended_reason text CHECK (ended_reason IN ('disconnected', 'replaced')),
  CHECK ((ended_at IS NULL) = (ended_reason IS NULL)),
  CHECK (is_current OR ended_at IS NOT NULL)
);

-- Một nguồn đọc cho danh sách, bộ lọc và chi tiết Máy.
CREATE UNIQUE INDEX agent_session_current ON agent_session (agent_id) WHERE is_current;

GRANT SELECT, INSERT ON agent_session TO agent_management_runtime;
GRANT UPDATE (is_current, last_seen_at, ended_at, ended_reason) ON agent_session TO agent_management_runtime;
-- Phiên hợp lệ cập nhật phiên bản đang chạy dùng trên Console.
GRANT UPDATE (agent_version) ON agent TO agent_management_runtime;

-- +goose Down
REVOKE UPDATE (agent_version) ON agent FROM agent_management_runtime;
DROP TABLE agent_session;
