-- Gói luật có ký của Phase 6 (LLD 06.16 mục 16 tới 31): gói đang giữ, khoá đang tin, và luật nào thuộc gói nào.
-- +goose Up
-- ALTER chờ khoá độc quyền; quá 5 giây thì bỏ, không chặn các lượt quét đang xếp hàng sau.
SET LOCAL lock_timeout = '5s';

-- Gói luật Detection engine đang giữ. Một dòng cho mỗi nội dung: tên, phiên bản và mã nội dung cùng định danh.
CREATE TABLE rule_package (
  name             text NOT NULL CHECK (name ~ '^[a-z0-9][a-z0-9-]{0,63}$'), -- Tên gói, ví dụ windows-co-ban.
  version          integer[] NOT NULL CHECK (cardinality(version) = 3 AND 0 <= ALL (version) AND 999999 >= ALL (version)), -- Ba số. Dạng mảng thì PostgreSQL so 3.10.0 lớn hơn 3.9.0; dạng chữ thì ngược lại.
  manifest_sha256  bytea NOT NULL CHECK (octet_length(manifest_sha256) = 32), -- Mã nội dung.
  package_id       uuid NOT NULL UNIQUE, -- Lần nhập gần nhất ở Update Service. Đổi khi gói được nhập lại, nên không làm khoá chính.
  key_ids          text[] NOT NULL CHECK (cardinality(key_ids) > 0), -- Mã khoá đã ký gói, theo lần báo gần nhất.
  title            text NOT NULL, -- Tên cho người đọc.
  released_at      timestamptz NOT NULL, -- Giờ phát hành trong manifest.
  imported_by_name text NOT NULL, -- Người nhập ở lần giao nội dung; rỗng khi Update Service nhận lại gói từ kho.
  received_at      timestamptz NOT NULL DEFAULT now(), -- Lúc Detection engine nhận nội dung.
  state            text NOT NULL CHECK (state IN ('pending', 'rejected', 'applied')), -- Chờ xem trước, bị từ chối, đang dùng.
  rules_json       bytea, -- Nguyên tệp rules.json. Chỉ giữ khi chờ xem trước: áp dụng xong thì nội dung nằm ở rule_version.
  rule_count       integer NOT NULL CHECK (rule_count >= 0), -- Số luật trong tệp; 0 khi không đọc được tệp.
  problems         jsonb NOT NULL DEFAULT '[]', -- Mảng {rule_key, code, detail} của các luật sai, đã cắt ở 100 dòng và 32 KiB.
  problem_count    integer NOT NULL DEFAULT 0, -- Tổng số luật sai trước khi cắt.
  applied_at       timestamptz, -- Lúc áp dụng.
  applied_by_name  text, -- Người áp dụng, để hiện trên trang. ID người đó nằm ở kiểm toán.
  PRIMARY KEY (name, version, manifest_sha256),
  CHECK ((state = 'pending') = (rules_json IS NOT NULL)),
  CHECK ((state = 'rejected') = (problem_count > 0)),
  CHECK ((state = 'applied') = (applied_at IS NOT NULL)),
  CHECK ((applied_at IS NULL) = (applied_by_name IS NULL))
);
-- Mỗi tên nhiều nhất một phiên bản đang dùng.
CREATE UNIQUE INDEX rule_package_one_applied ON rule_package (name) WHERE state = 'applied';

-- Các lần nhập đã bị gỡ hoặc bị bản khác thay. Update Service hỏi tới thì trả REMOVED để nó xoá tệp.
CREATE TABLE rule_package_removed (
  package_id uuid PRIMARY KEY, -- Nhập lại là một mã mới. Mã cũ vẫn có thể tới lần nữa khi database Update Service bị lùi, nên mọi câu ghi vào đây dùng ON CONFLICT DO NOTHING.
  removed_at timestamptz NOT NULL DEFAULT now()
);

-- Các khoá gói luật đang tin, theo lần báo gần nhất. Đúng một dòng. Mọi giao dịch ghi về gói luật khoá dòng này,
-- nên nhận, áp dụng, gỡ và báo tình trạng không chạy chồng nhau.
CREATE TABLE rule_package_trust (
  only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row), -- Khoá chính chỉ nhận true, nên không có dòng thứ hai.
  key_ids  text[] NOT NULL DEFAULT '{}' -- Rỗng: chưa lần báo nào, hoặc server không còn khoá nào. Cả hai đều không cho áp dụng.
);
INSERT INTO rule_package_trust DEFAULT VALUES;

ALTER TABLE rule
  ADD COLUMN package_name      text, -- Gói sinh ra luật; NULL với luật SOC và luật hệ thống. Giữ nguyên khi gói bị gỡ.
  ADD COLUMN package_key       text, -- Mã luật trong gói.
  ADD COLUMN package_version   text, -- Phiên bản gói gần nhất có luật này.
  ADD COLUMN package_present   boolean NOT NULL DEFAULT false, -- Phiên bản đang áp dụng còn luật này. false: đã bị bỏ, hoặc gói đã gỡ.
  ADD COLUMN package_pause     text CHECK (package_pause IN ('no_slot', 'left')), -- Vì sao hệ thống tạm dừng luật. no_slot: đổi loại mà hết chỗ. left: bị bỏ khỏi gói, hoặc gói bị gỡ.
  ADD COLUMN package_pause_seq bigint, -- change_seq ngay sau lần tạm dừng đó. Còn bằng change_seq nghĩa là từ đó chưa ai đổi luật.
  ADD CONSTRAINT rule_package_columns_check CHECK (
    (package_name IS NULL) = (package_key IS NULL) AND (package_name IS NULL) = (package_version IS NULL)
    AND (package_name IS NULL OR source = 'vendor') AND (package_name IS NOT NULL OR NOT package_present)
    AND (package_pause IS NULL) = (package_pause_seq IS NULL));
-- Đọc mọi luật của một gói, và lọc trang Luật theo gói.
CREATE UNIQUE INDEX rule_in_package ON rule (package_name, package_key) WHERE package_name IS NOT NULL;

-- Trang Luật đếm khoảng trống của từng luật. Không có chỉ mục này thì mỗi luật đọc cả bảng: 10.000 luật mất hơn 2 giây.
CREATE INDEX scan_task_gaps ON scan_task (rule_id) WHERE kind = 'gap';

-- Phiên bản gói đã mang nội dung này tới; NULL với phiên bản do SOC tạo.
ALTER TABLE rule_version ADD COLUMN package_version text;
-- Bỏ giá trị sql (Q7). Chưa mã nào từng ghi giá trị này.
ALTER TABLE rule_version DROP CONSTRAINT rule_version_language_check;
ALTER TABLE rule_version ADD CONSTRAINT rule_version_language_check CHECK (language IN ('pipe', 'none', 'ioc'));

REVOKE ALL ON rule_package, rule_package_removed, rule_package_trust FROM PUBLIC, detection_engine_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON rule_package TO detection_engine_runtime;
GRANT SELECT, INSERT ON rule_package_removed TO detection_engine_runtime; -- Không sửa, không xoá: quên một lần gỡ thì gói đã gỡ quay lại.
GRANT SELECT, UPDATE ON rule_package_trust TO detection_engine_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE rule_version DROP CONSTRAINT rule_version_language_check;
ALTER TABLE rule_version ADD CONSTRAINT rule_version_language_check CHECK (language IN ('pipe', 'sql', 'none', 'ioc'));
ALTER TABLE rule_version DROP COLUMN package_version;
-- Luật của gói ở lại như luật vendor thường và vẫn chạy. Nâng lại rồi áp dụng gói thì chúng được nhận ra theo rule_id.
-- Phải áp dụng lại đúng phiên bản đã dùng trước, rồi mới lên bản mới: luật mà bản mới đã bỏ thì không còn gì cho biết nó
-- từng thuộc gói, nên sẽ chạy mãi. Dấu "hệ thống tạm dừng" cũng mất: luật như vậy đứng Tạm dừng tới khi SOC chạy lại,
-- còn luật Nháp thì vào Chạy thử nếu có chỗ, như luật mới. Vì vậy lùi bản thật thì không chạy Down (mục 27).
ALTER TABLE rule DROP CONSTRAINT rule_package_columns_check;
DROP INDEX rule_in_package;
ALTER TABLE rule DROP COLUMN package_name, DROP COLUMN package_key, DROP COLUMN package_version,
  DROP COLUMN package_present, DROP COLUMN package_pause, DROP COLUMN package_pause_seq;
DROP INDEX scan_task_gaps;
DROP TABLE rule_package_trust, rule_package_removed, rule_package;
