-- Bản tin topic audit mà kho gom không ghi được (06.23 mục 8.6, ADR 0014;
-- người dùng, 24/12/2026). Giữ nguyên byte để sửa lỗi rồi đưa lại, và để trang
-- Kiểm toán nói được là có bản ghi đang thiếu.

-- +goose Up
CREATE TABLE audit_archive_reject (
  topic         text NOT NULL,                                   -- Luôn là audit.
  partition     integer NOT NULL,                                -- Vị trí của bản ghi trên bus.
  record_offset bigint NOT NULL,
  error_code    text NOT NULL,                                   -- Mã lý do cố định.
  payload       bytea NOT NULL,                                  -- Thân bản tin như đã nhận.
  rejected_at   timestamptz NOT NULL DEFAULT clock_timestamp(),  -- Topic tạo lại thì offset đếm lại; giờ phân biệt hai bản.
  PRIMARY KEY (topic, partition, record_offset, rejected_at)
);

-- Chỉ thêm và đọc, như kho gom.
REVOKE ALL ON audit_archive_reject FROM PUBLIC, identity_access_runtime;
GRANT SELECT, INSERT ON audit_archive_reject TO identity_access_runtime;

-- +goose Down
DROP TABLE audit_archive_reject;
