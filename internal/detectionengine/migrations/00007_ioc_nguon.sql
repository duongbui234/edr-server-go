-- Danh sách IoC của nguồn tin (06.17 mục 20, ticket 22 của Phase 5). Một nguồn TAXII ở Integration Service sở hữu đúng
-- một danh sách ở đây: thêm cột source_id, phiên bản của từng giá trị, cờ giữ "mất quá nửa", trí nhớ thu hồi và bia mộ
-- của nguồn đã xoá. Gồm cả bảng thu hồi của ticket 24 vì migration đã phát hành thì không sửa.

-- +goose Up
-- ALTER chờ khoá độc quyền; quá 5 giây thì bỏ, không chặn các lượt quét đang xếp hàng sau.
SET LOCAL lock_timeout = '5s';

-- source_id: nguồn IoC sở hữu danh sách, do Integration Service sinh. NULL: danh sách nhập từ tệp.
-- Không có khoá ngoại: nguồn nằm ở database của service khác.
ALTER TABLE ioc_list ADD COLUMN source_id uuid;
-- Mỗi nguồn đúng một danh sách (Q11). Chỉ mục một phần để danh sách tệp (NULL) không bị tính.
CREATE UNIQUE INDEX ioc_list_source ON ioc_list (source_id) WHERE source_id IS NOT NULL;

-- source_version: `modified` lớn nhất của các đối tượng STIX mang giá trị này, do nguồn đặt.
-- NULL với danh sách tệp. Dùng để biết một lần giao sau có phải phiên bản mới hơn lúc thu hồi.
ALTER TABLE ioc_entry ADD COLUMN source_version timestamptz;

-- held: danh sách đang bị chốt "mất quá nửa" giữ (mục 21.3). Đã giữ thì chỉ thả khi bản giao
-- không gỡ giá trị nào đang được đối chiếu, hoặc Administrator xác nhận. DEFAULT hằng số nên
-- PostgreSQL không ghi lại bảng.
ALTER TABLE ioc_list ADD COLUMN held boolean NOT NULL DEFAULT false;

-- Trí nhớ thu hồi của danh sách nguồn (Q10). Tách khỏi ioc_entry vì lần kéo đêm có thể bỏ
-- giá trị rồi đêm sau đưa lại: dấu thu hồi phải còn đó.
CREATE TABLE ioc_source_revocation (
  list_id         uuid NOT NULL REFERENCES ioc_list ON DELETE CASCADE,          -- Danh sách của nguồn.
  value           text NOT NULL CHECK (length(value) BETWEEN 2 AND 64),         -- Giá trị đã chuẩn hoá.
  revoked_version timestamptz NOT NULL,                                         -- source_version lúc thu hồi.
  revoked_at      timestamptz NOT NULL,                                         -- Để chép lại vào dòng khi giá trị được thêm lại.
  revoked_by      text NOT NULL,                                                -- Tên đăng nhập người thu hồi.
  revoke_reason   text NOT NULL CHECK (length(revoke_reason) BETWEEN 1 AND 500),
  PRIMARY KEY (list_id, value)
);

-- Nguồn đã xoá. Một lần giao cũ tới muộn, hay Integration Service khôi phục về bản cũ, không
-- được tạo lại danh sách mà không ai còn quản.
CREATE TABLE ioc_source_tombstone (
  source_id  uuid PRIMARY KEY,                    -- ID nguồn không bao giờ dùng lại.
  deleted_at timestamptz NOT NULL DEFAULT now()
);

REVOKE ALL ON ioc_source_revocation, ioc_source_tombstone FROM PUBLIC, detection_engine_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON ioc_source_revocation TO detection_engine_runtime;
GRANT SELECT, INSERT ON ioc_source_tombstone TO detection_engine_runtime; -- Không sửa, không xoá.

-- +goose Down
SET LOCAL lock_timeout = '5s';
-- Danh sách của nguồn thành danh sách thường thì SOC xoá được nhưng không ai cập nhật: xoá luôn.
DELETE FROM ioc_list WHERE source_id IS NOT NULL;
DROP TABLE ioc_source_tombstone, ioc_source_revocation;
ALTER TABLE ioc_entry DROP COLUMN source_version;
ALTER TABLE ioc_list DROP COLUMN held, DROP COLUMN source_id;
