-- +goose Up
ALTER TABLE agent
  ADD COLUMN uninstall_secret_supported boolean NOT NULL DEFAULT false, -- Đã từng mở phiên hỗ trợ.
  ADD COLUMN uninstall_secret_version bigint NOT NULL DEFAULT 1 CHECK (uninstall_secret_version > 0), -- Độc lập với phiên bản khoá.
  ADD COLUMN uninstall_secret_stored_at timestamptz, -- Server đã commit báo cáo lưu.
  ADD COLUMN uninstall_secret_lost_at timestamptz, -- Mất sau khi đã xác nhận lưu.
  ADD CHECK (uninstall_secret_stored_at IS NULL OR (uninstall_secret_supported AND uninstall_secret_enc IS NOT NULL)),
  ADD CHECK (uninstall_secret_lost_at IS NULL OR uninstall_secret_stored_at IS NOT NULL);

ALTER TABLE agent_session
  ADD COLUMN supports_uninstall_secret boolean NOT NULL DEFAULT false, -- Khai báo trong Hello của chính phiên.
  ADD COLUMN uninstall_secret_offered_version bigint, -- Đã kiểm toán và chuẩn bị giao trên phiên này.
  ADD CHECK (uninstall_secret_offered_version IS NULL OR (supports_uninstall_secret AND uninstall_secret_offered_version > 0));

GRANT UPDATE (uninstall_secret_supported, uninstall_secret_enc, uninstall_secret_key_version,
              uninstall_secret_stored_at, uninstall_secret_lost_at) ON agent TO agent_management_runtime;
GRANT UPDATE (uninstall_secret_offered_version) ON agent_session TO agent_management_runtime;

-- +goose Down
ALTER TABLE agent_session DROP COLUMN uninstall_secret_offered_version, DROP COLUMN supports_uninstall_secret;
ALTER TABLE agent DROP COLUMN uninstall_secret_lost_at, DROP COLUMN uninstall_secret_stored_at,
  DROP COLUMN uninstall_secret_version, DROP COLUMN uninstall_secret_supported;
REVOKE UPDATE (uninstall_secret_enc, uninstall_secret_key_version) ON agent FROM agent_management_runtime;
