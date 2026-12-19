-- +goose Up
-- Chỉ đường thu hồi khẩn cấp dùng bảng này khi INSERT kiểm toán thất bại.
CREATE TABLE emergency_revocation_evidence (
  id uuid PRIMARY KEY,                        -- Dùng lại nguyên ID khi bổ sung kiểm toán.
  occurred_at timestamptz(0) NOT NULL,        -- Giờ server đã quyết định thu hồi.
  actor_id uuid NOT NULL,                      -- Administrator đã qua Check.
  actor_ip inet NOT NULL,                      -- IP Gateway quan sát được.
  machine_id uuid NOT NULL,                    -- Máy đã đối chiếu với Agent đích.
  agent_id uuid NOT NULL,                      -- Bản cài sở hữu chứng chỉ bị thu hồi.
  serial_hex text NOT NULL,                    -- Số sê-ri đã xác nhận, dùng làm ID đối tượng audit.
  reason text NOT NULL CHECK (reason IN ('suspected_key_exposure', 'confirmed_key_exposure', 'other_security_incident')),
  outcome text NOT NULL CHECK (outcome = 'success'), -- Cùng giao dịch với quyết định đã ghi.
  request_id uuid NOT NULL,                    -- ID Gateway cấp để đối chiếu log.
  recovered_at timestamptz                      -- Chỉ đặt sau khi tái lập kiểm toán.
);
CREATE INDEX emergency_revocation_evidence_pending ON emergency_revocation_evidence (occurred_at, id)
  WHERE recovered_at IS NULL;
REVOKE ALL ON emergency_revocation_evidence FROM PUBLIC, agent_management_runtime;
GRANT INSERT (id, occurred_at, actor_id, actor_ip, machine_id, agent_id, serial_hex, reason, outcome, request_id),
      SELECT, UPDATE (recovered_at) ON emergency_revocation_evidence TO agent_management_runtime;

-- +goose Down
DROP TABLE emergency_revocation_evidence;
