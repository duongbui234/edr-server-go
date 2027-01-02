-- Danh mục phiên bản đang có trong kho gói (LLD 06.20 mục 8.1 và 11.2, ticket 07 Phase 6).
--
-- Agent Management giữ bản chép này để Administrator chọn được phiên bản đích cả khi Update Service đang
-- dừng, và để việc xoá một gói xếp hàng với việc chọn nó làm đích trên cùng một dòng (mục 8.2).

-- +goose Up
-- Danh mục gói Agent và bộ nhận diện dùng được: đúng bằng danh sách Update Service gửi gần nhất.
CREATE TABLE package_catalog (
  kind            text NOT NULL CHECK (kind IN ('agent', 'content')), -- Loại gói mà Agent tải.
  version         text NOT NULL CHECK (version ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- Ba số.
  manifest_sha256 bytea NOT NULL CHECK (octet_length(manifest_sha256) = 32), -- Gửi kèm xuống Agent để đối chiếu.
  total_bytes     bigint NOT NULL CHECK (total_bytes > 0), -- Để Console ước lượng lượng tải.
  released_at     timestamptz NOT NULL, -- Giờ phát hành.
  imported_at     timestamptz NOT NULL, -- Giờ vào kho lần đầu của đúng nội dung này; phần bộ nhận diện dùng để cập nhật mốc của lời nhắc 7 ngày.
  PRIMARY KEY (kind, version) -- Mỗi phiên bản một gói chọn được.
);

GRANT SELECT, INSERT, UPDATE, DELETE ON package_catalog TO agent_management_runtime;

-- +goose Down
DROP TABLE package_catalog; -- Quyền mất theo bảng. Up lại thì lượt báo kế tiếp điền đủ.
