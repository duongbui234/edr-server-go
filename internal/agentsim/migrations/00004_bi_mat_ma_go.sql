-- +goose Up
-- Vùng dữ liệu lab do tiến trình Agent sở hữu. Ghi cùng giao dịch để sau
-- khi khởi động lại biết chính xác phiên bản đã lưu trước khi báo STORED.
ALTER TABLE identity ADD COLUMN uninstall_secret_version INTEGER;
ALTER TABLE identity ADD COLUMN uninstall_secret BLOB
  CHECK ((uninstall_secret IS NULL AND uninstall_secret_version IS NULL) OR
         (uninstall_secret IS NOT NULL AND length(uninstall_secret) = 32 AND uninstall_secret_version IS NOT NULL AND uninstall_secret_version > 0));

-- +goose Down
ALTER TABLE identity DROP COLUMN uninstall_secret;
ALTER TABLE identity DROP COLUMN uninstall_secret_version;
