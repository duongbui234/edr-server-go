-- Nguồn IoC của Integration Service (LLD 06.22 mục 36, ticket 21 của Phase 5): cấu hình nguồn
-- TAXII, tình trạng kéo, bản chép đối tượng nguồn đang có và nguồn đã xoá. Ticket 21 chỉ
-- dùng ioc_source và ioc_source_state (khai, kéo thử, bật); hai bảng còn lại do vòng kéo
-- (ticket 22) và việc xoá nguồn (ticket 26) dùng. Chỉ thêm bảng, không đổi bảng đã có.
-- secret_key_version là text như key_version của 00001 và 00002: phiên bản khoá là tên tệp.

-- +goose Up
SET LOCAL lock_timeout = '5s';

-- Cấu hình một nguồn. Chỉ API của Administrator ghi.
CREATE TABLE ioc_source (
  source_id          uuid PRIMARY KEY,                                        -- Cũng là khoá của danh sách ở Detection engine.
  name               text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),    -- Tên trên trang và tên danh sách IoC.
  url                text NOT NULL CHECK (length(url) BETWEEN 10 AND 2048),   -- URL collection, https, kết thúc bằng "/".
  auth_kind          text NOT NULL CHECK (auth_kind IN ('none', 'basic', 'bearer')),
  username           text NOT NULL DEFAULT '' CHECK (length(username) <= 256),-- Chỉ với basic.
  secret_sealed      bytea,                                                   -- Mật khẩu hoặc token, AES-256-GCM (mục 37.2).
  secret_key_version text,                                                    -- Tệp khoá đã mã hoá, ví dụ "v1".
  ca_pem             text NOT NULL DEFAULT '',                                -- Rỗng: CA của hệ điều hành.
  interval_seconds   integer NOT NULL DEFAULT 3600 CHECK (interval_seconds BETWEEN 900 AND 86400),
  validity_days      integer NOT NULL DEFAULT 90 CHECK (validity_days BETWEEN 1 AND 365),
  severity_sha256    smallint NOT NULL DEFAULT 4 CHECK (severity_sha256 BETWEEN 2 AND 5),
  severity_sha1      smallint NOT NULL DEFAULT 4 CHECK (severity_sha1 BETWEEN 2 AND 5),
  severity_md5       smallint NOT NULL DEFAULT 4 CHECK (severity_md5 BETWEEN 2 AND 5),
  severity_ip        smallint NOT NULL DEFAULT 3 CHECK (severity_ip BETWEEN 2 AND 5),
  max_iocs           integer NOT NULL DEFAULT 20000 CHECK (max_iocs BETWEEN 1 AND 40000),
  enabled            boolean NOT NULL DEFAULT false,
  content_version    integer NOT NULL DEFAULT 1,  -- Tăng khi URL đổi: kéo thử cũ không còn nói về nguồn này.
  tested_version     integer,                     -- content_version của lần kéo thử thành công gần nhất.
  version            bigint NOT NULL DEFAULT 1,   -- Khoá lạc quan: hai người sửa thì người sau nhận xung đột.
  updated_at         timestamptz NOT NULL DEFAULT now(),
  CHECK ((auth_kind = 'none') = (secret_sealed IS NULL)),
  CHECK ((secret_sealed IS NULL) = (secret_key_version IS NULL)),
  -- IS NOT DISTINCT FROM: tested_version NULL phải làm điều kiện sai, không thành "không rõ" rồi lọt.
  CHECK (NOT enabled OR tested_version IS NOT DISTINCT FROM content_version)
);
CREATE UNIQUE INDEX ioc_source_name ON ioc_source (lower(name));

-- Tình trạng kéo, một dòng mỗi nguồn. Vòng kéo và vòng theo dõi ghi.
CREATE TABLE ioc_source_state (
  source_id         uuid PRIMARY KEY REFERENCES ioc_source ON DELETE CASCADE,
  enabled_at        timestamptz,                        -- Lần bật hay khôi phục gần nhất; mốc cho cảnh báo đang hỏng.
  next_pull_at      timestamptz NOT NULL DEFAULT now(), -- Đến hạn kéo phần mới.
  next_full_at      timestamptz NOT NULL DEFAULT now(), -- Đến hạn kéo toàn bộ.
  claim_id          uuid,                               -- Bản Integration Service đang kéo nguồn này.
  claimed_until     timestamptz,                        -- Quá giờ này bản khác được nhận.
  added_mark        text NOT NULL DEFAULT '' CHECK (length(added_mark) <= 64), -- X-TAXII-Date-Added-Last, nguyên văn.
  full_id           uuid,                               -- ID của lần kéo toàn bộ gần nhất đã vào bản chép.
  mirror_version    integer,                            -- content_version của lần đó: khác thì bản chép thuộc URL cũ.
  listed_values     text[] NOT NULL DEFAULT '{}',       -- Giá trị danh sách có thể đang giữ: luôn giao lại khi nguồn còn có.
  last_attempt_at   timestamptz,
  last_ok_at        timestamptz,                        -- Lần gần nhất Detection engine đã nhận.
  last_full_ok_at   timestamptz,                        -- Như trên, với lần kéo toàn bộ.
  failing_since     timestamptz,                        -- Lần hỏng đầu tiên sau lần ổn gần nhất.
  failures          integer NOT NULL DEFAULT 0,         -- Số lần hỏng liền, để giãn lần thử.
  last_error_code   text NOT NULL DEFAULT '',           -- Mã ở mục 37.5, không có nội dung server trả.
  last_error_at     timestamptz,
  indicators        integer NOT NULL DEFAULT 0,         -- Số chỉ dấu trong bản chép.
  accepted          integer NOT NULL DEFAULT 0,         -- Số giá trị chưa hết hạn đã giao.
  in_list           integer NOT NULL DEFAULT 0,         -- Số dòng chưa hết hạn của danh sách sau lần giao.
  dropped           integer NOT NULL DEFAULT 0,         -- Bị bỏ vì trần.
  bad_objects       integer NOT NULL DEFAULT 0,         -- Đối tượng hỏng: kéo toàn bộ đặt lại, kéo phần mới chỉ nâng.
  skipped           jsonb NOT NULL DEFAULT '{}',        -- Mã lý do → số.
  held_since        timestamptz,                        -- Có giá trị: đang chờ xác nhận.
  held_current      integer,                            -- Số đang được đối chiếu lúc bị giữ.
  held_removing     integer,                            -- Số sẽ mất nếu xác nhận.
  held_full_id      uuid,                               -- full_id lúc bị giữ.
  held_stale        boolean NOT NULL DEFAULT false,     -- Bản chép đã áp thêm sau lần tính held_* mà chưa giao được.
  discarded_full_id uuid,                               -- Administrator đã bỏ bản của lần kéo toàn bộ này.
  alerted_failing   boolean NOT NULL DEFAULT false,
  alerted_held      boolean NOT NULL DEFAULT false,
  CHECK ((claim_id IS NULL) = (claimed_until IS NULL)),
  CHECK ((held_since IS NULL) = (held_removing IS NULL) AND (held_since IS NULL) = (held_current IS NULL))
);

-- Bản chép: mỗi đối tượng indicator nguồn đang có, đã đọc bằng internal/iocread. Không giữ
-- chuỗi pattern hay JSON gốc.
CREATE TABLE ioc_source_object (
  source_id     uuid NOT NULL REFERENCES ioc_source ON DELETE CASCADE,
  object_id     text NOT NULL CHECK (length(object_id) BETWEEN 1 AND 100), -- id của STIX.
  modified      timestamptz NOT NULL,                  -- Phiên bản của đối tượng, giờ của nguồn.
  first_seen_at timestamptz NOT NULL DEFAULT now(),    -- Lần đầu thấy phiên bản này; chặn modified ở tương lai.
  revoked       boolean NOT NULL DEFAULT false,        -- Nguồn đã thu hồi: không góp giá trị nào.
  valid_until   timestamptz,
  vals          text[] NOT NULL DEFAULT '{}' CHECK (cardinality(vals) <= 1000), -- Giá trị đã chuẩn hoá.
  skipped       text[] NOT NULL DEFAULT '{}',          -- Một mã cho mỗi chỉ dấu hay giá trị bị bỏ.
  description   text NOT NULL DEFAULT '' CHECK (length(description) <= 500),
  PRIMARY KEY (source_id, object_id)
);

-- Nguồn đã xoá, để gọi Detection engine gỡ danh sách (Đ45). Không xoá dòng nào.
CREATE TABLE ioc_source_deleted (
  source_id    uuid PRIMARY KEY,
  -- Giờ ghi dòng chứ không phải giờ mở giao dịch: lời xoá có thể đã đợi khoá nguồn tới 30 giây, mà vòng xoá lại
  -- tính khoảng chừa cho người bấm từ mốc này.
  deleted_at   timestamptz NOT NULL DEFAULT clock_timestamp(),
  confirmed_at timestamptz                  -- Lần Detection engine trả lời đã gỡ; NULL: còn phải gọi.
);

REVOKE ALL ON ioc_source, ioc_source_state, ioc_source_object, ioc_source_deleted FROM PUBLIC, integration_service_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON ioc_source, ioc_source_state, ioc_source_object TO integration_service_runtime;
GRANT SELECT, INSERT ON ioc_source_deleted TO integration_service_runtime;
GRANT UPDATE (confirmed_at) ON ioc_source_deleted TO integration_service_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TABLE ioc_source_deleted, ioc_source_object, ioc_source_state, ioc_source;
