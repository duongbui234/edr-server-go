-- Danh sách IoC (LLD 06.17 mục 3.3; người dùng duyệt 24/12/2026, Đ1: danh sách ở
-- PostgreSQL của Detection engine và đi kèm câu truy vấn khi đối chiếu).

-- +goose Up
-- ALTER phải chờ khoá độc quyền; quá 5 giây thì bỏ, không chặn mọi lượt quét đang chờ sau nó.
SET LOCAL lock_timeout = '5s';

-- Một danh sách có tên. Nhập lại cùng tên thì thay trọn nội dung.
CREATE TABLE ioc_list (
  list_id          uuid PRIMARY KEY,
  name             text NOT NULL CHECK (length(name) BETWEEN 1 AND 100), -- Tên người dùng đặt, hiện trong cảnh báo.
  revision         integer NOT NULL CHECK (revision > 0),                -- Tăng mỗi lần nhập. Nhập kèm số cũ thì bị từ chối, để hai người không đè nhau.
  file_name        text NOT NULL CHECK (length(file_name) <= 255),       -- Tên tệp của lần nhập gần nhất.
  file_sha256      bytea NOT NULL CHECK (octet_length(file_sha256) = 32),-- Để biết tệp đang dùng là tệp nào.
  imported_by      uuid NOT NULL,                                        -- User ID người nhập gần nhất.
  imported_by_name text NOT NULL,                                        -- Tên đăng nhập lúc nhập.
  imported_at      timestamptz NOT NULL DEFAULT now(),
  created_at       timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX ioc_list_name ON ioc_list (lower(name));             -- "Chiến dịch X" và "chiến dịch x" là một.

-- Một giá trị trong một danh sách. Độ dài và khuôn đủ để phân biệt loại, nên value một mình là khoá.
CREATE TABLE ioc_entry (
  list_id       uuid NOT NULL REFERENCES ioc_list ON DELETE CASCADE,
  value         text NOT NULL CHECK (length(value) BETWEEN 2 AND 64),    -- Đã chuẩn hoá: hex thường, hoặc IP dạng chuẩn.
  kind          text NOT NULL CHECK (kind IN ('sha256', 'sha1', 'md5', 'ip')),
  severity_id   smallint NOT NULL CHECK (severity_id BETWEEN 2 AND 5),   -- Mức độ cảnh báo, theo OCSF.
  description   text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
  expires_at    timestamptz NOT NULL,                                    -- Sự kiện vào kho sau giờ này không được đối chiếu nữa.
  added_at      timestamptz NOT NULL DEFAULT now(),                      -- Lần đầu có trong danh sách này.
  revoked_at    timestamptz,                                             -- Có giá trị: đã thu hồi.
  revoked_by    text,                                                    -- Tên đăng nhập người thu hồi.
  revoke_reason text CHECK (length(revoke_reason) BETWEEN 1 AND 500),
  PRIMARY KEY (list_id, value),
  CHECK ((revoked_at IS NULL) = (revoked_by IS NULL) AND (revoked_at IS NULL) = (revoke_reason IS NULL))
);
CREATE INDEX ioc_entry_value ON ioc_entry (value);                       -- Tìm và thu hồi theo giá trị trên mọi danh sách.
CREATE INDEX ioc_entry_expiry ON ioc_entry (expires_at);                 -- Lượt dọn.

-- Giá trị không bao giờ được đối chiếu, dù danh sách nào có nó.
CREATE TABLE ioc_exclusion (
  value           text PRIMARY KEY CHECK (length(value) BETWEEN 2 AND 64),
  kind            text NOT NULL CHECK (kind IN ('sha256', 'sha1', 'md5', 'ip')),
  reason          text NOT NULL CHECK (length(reason) BETWEEN 1 AND 500), -- Bắt buộc: người sau cần biết vì sao nó bị bỏ qua.
  created_by      uuid NOT NULL,
  created_by_name text NOT NULL,
  created_at      timestamptz NOT NULL DEFAULT now()
);

-- Các giá trị mà một việc đối chiếu lùi phải tìm.
CREATE TABLE ioc_retro (
  task_id uuid NOT NULL REFERENCES scan_task ON DELETE CASCADE,          -- Việc loại gap, lý do ioc (06.16 mục 7).
  value   text NOT NULL,
  PRIMARY KEY (task_id, value)
);

-- Tên, mô tả và nguồn của IoC trong cảnh báo đang gộp. IoC có thể đã bị xoá khi
-- tới giờ gửi bản tin, nên chép lại lúc khớp. NULL với cảnh báo của luật thường.
ALTER TABLE alert_group ADD COLUMN ioc jsonb;

-- Luật hệ thống "Đối chiếu IoC" có ngôn ngữ riêng và không có câu truy vấn.
-- NOT VALID rồi VALIDATE: không giữ khoá chặn ghi trong lúc kiểm dòng cũ. Tên ràng
-- buộc cũ là tên thật trên PostgreSQL: tên rule_version_check đã thuộc CHECK cột
-- version của bảng rule, nên CHECK "language = 'none'" của rule_version mang hậu tố 1.
ALTER TABLE rule_version DROP CONSTRAINT rule_version_language_check;
ALTER TABLE rule_version ADD CONSTRAINT rule_version_language_check CHECK (language IN ('pipe', 'sql', 'none', 'ioc')) NOT VALID;
ALTER TABLE rule_version VALIDATE CONSTRAINT rule_version_language_check;
ALTER TABLE rule_version DROP CONSTRAINT rule_version_check1;
ALTER TABLE rule_version ADD CONSTRAINT rule_version_language_query_check CHECK ((language IN ('none', 'ioc')) = (query = '')) NOT VALID;
ALTER TABLE rule_version VALIDATE CONSTRAINT rule_version_language_query_check;

REVOKE ALL ON ioc_list, ioc_entry, ioc_exclusion, ioc_retro FROM PUBLIC, detection_engine_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON ioc_list, ioc_entry, ioc_exclusion TO detection_engine_runtime;
GRANT SELECT, INSERT, DELETE ON ioc_retro TO detection_engine_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TABLE ioc_retro, ioc_exclusion, ioc_entry, ioc_list;
-- Luật IoC và mọi thứ của nó phải đi trước, không thì ràng buộc cũ không đặt lại được.
-- Cảnh báo đã gửi nằm ở Alert Management và giữ nguyên.
DELETE FROM rule_match WHERE rule_id IN (SELECT rule_id FROM rule_version WHERE language = 'ioc');
DELETE FROM rule_day WHERE rule_id IN (SELECT rule_id FROM rule_version WHERE language = 'ioc');
DELETE FROM rule_day_group WHERE rule_id IN (SELECT rule_id FROM rule_version WHERE language = 'ioc');
DELETE FROM alert_group WHERE rule_id IN (SELECT rule_id FROM rule_version WHERE language = 'ioc');
DELETE FROM scan_task WHERE rule_id IN (SELECT rule_id FROM rule_version WHERE language = 'ioc');
WITH gone AS (DELETE FROM rule_version WHERE language = 'ioc' RETURNING rule_id)
DELETE FROM rule WHERE rule_id IN (SELECT rule_id FROM gone);
ALTER TABLE rule_version DROP CONSTRAINT rule_version_language_query_check;
ALTER TABLE rule_version ADD CONSTRAINT rule_version_check1 CHECK ((language = 'none') = (query = ''));
ALTER TABLE rule_version DROP CONSTRAINT rule_version_language_check;
ALTER TABLE rule_version ADD CONSTRAINT rule_version_language_check CHECK (language IN ('pipe', 'sql', 'none'));
ALTER TABLE alert_group DROP COLUMN ioc;
