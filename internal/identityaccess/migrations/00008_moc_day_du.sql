-- Mốc đầy đủ của từng nơi gửi qua topic audit (06.23 mục 8.5, ADR 0014;
-- người dùng, 24/12/2026). Trang Kiểm toán dùng nó để nói dữ liệu đầy đủ tới
-- lúc nào và nơi nào đang trễ, cho "chưa tới" khỏi bị hiểu là "không có".

-- +goose Up
CREATE TABLE audit_source (
  service        text PRIMARY KEY,     -- Nơi gửi; mỗi nơi một dòng, mốc mới thay mốc cũ.
  complete_until timestamptz NOT NULL, -- Giờ database nguồn: bản ghi xếp hàng trước mốc đã lên topic.
  as_of          timestamptz NOT NULL, -- Giờ database nguồn lúc tính mốc; so với complete_until ra độ tụt.
  received_at    timestamptz NOT NULL  -- Giờ lúc nhận theo đồng hồ của Identity & Access; xét nơi im.
);

REVOKE ALL ON audit_source FROM PUBLIC, identity_access_runtime;
GRANT SELECT, INSERT, UPDATE ON audit_source TO identity_access_runtime; -- Thay mốc mỗi lần nhận.

-- +goose Down
DROP TABLE audit_source;
