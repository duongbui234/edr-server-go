-- Loại trừ quét, chặn ứng dụng, tệp cách ly và ngoại lệ tệp (LLD 9.4 mục 4.1, ticket 27–32 Phase 4).
--
-- Chép nguyên văn từ LLD. Đổi lược đồ thì đổi LLD cùng lúc và thêm migration mới, vì goose không chạy
-- lại tệp này trên database đã có.

-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá lâu hơn 5 giây; lỗi thì chạy lại migration.

ALTER TABLE agent_group
  -- Phiên bản đang giữ hai danh sách hiện hành của nhóm; 0 là chưa từng đặt. Tách khỏi policy_version vì bản cũ lưu lịch
  -- thì tăng policy_version mà không biết danh sách: con trỏ này đứng yên nên không mất gì (mục 4.4).
  ADD COLUMN list_version integer NOT NULL DEFAULT 0;

-- Danh sách riêng của một nhóm ở một phiên bản. Bản mới luôn ghi đủ hai dòng cho mỗi phiên bản, kể cả khi trống;
-- không có dòng nghĩa là phiên bản đó do bản cũ lưu và không nói gì về danh sách.
CREATE TABLE agent_group_policy_list (
  group_id uuid NOT NULL REFERENCES agent_group(group_id), -- Nhóm sở hữu.
  version  integer NOT NULL, -- Phiên bản policy của nhóm.
  section  text NOT NULL CHECK (section IN ('scan_exclusions', 'app_blocks')), -- Loại trừ quét hoặc chặn ứng dụng.
  entries  jsonb NOT NULL DEFAULT '[]' -- Mảng {kind, value, note}, đã chuẩn hoá, theo thứ tự người dùng nhập.
           CHECK (jsonb_typeof(entries) = 'array' AND jsonb_array_length(entries) <= 500),
  locked   boolean NOT NULL DEFAULT false, -- true: nhóm bên dưới không thêm được.
  -- Không có khoá ngoại tới agent_group_policy: bản cũ xoá lịch sử quá 365 ngày sẽ kéo theo danh sách đang hiện hành.
  PRIMARY KEY (group_id, version, section)
);

-- Nội dung gửi xuống Agent, lưu một lần cho mọi nhóm dùng chung. Nhóm không thêm mục nào thì có cùng nội dung với nhóm cha.
CREATE TABLE agent_policy_content (
  digest  bytea PRIMARY KEY CHECK (octet_length(digest) = 32), -- Phiên bản Agent báo lại (LLD 9.3 Đ11).
  content bytea NOT NULL CHECK (octet_length(content) <= 1048576), -- Protobuf của mục.
  used_at timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lần gần nhất một policy đích trỏ tới; để dọn nội dung không ai dùng.
  CHECK (digest = sha256(content))
);
INSERT INTO agent_policy_content (digest, content) VALUES (sha256(''), ''); -- Danh sách trống, luôn có.

-- Policy đích của hai danh sách, một dòng cho mỗi nhóm đang dùng và mỗi mục. Tách khỏi agent_group_policy_target để
-- Agent Management bản cũ không bao giờ thấy mục nó không biết.
CREATE TABLE agent_group_list_target (
  group_id   uuid NOT NULL REFERENCES agent_group(group_id), -- Nhóm chứa Máy.
  section    text NOT NULL CHECK (section IN ('scan_exclusions', 'app_blocks')),
  digest     bytea NOT NULL REFERENCES agent_policy_content(digest), -- Nội dung sau khi cộng dồn.
  entries    integer NOT NULL CHECK (entries BETWEEN 0 AND 500), -- Số mục sau khi cộng dồn và bỏ trùng.
  locked_by  uuid REFERENCES agent_group(group_id), -- Nhóm đang khoá mục này; NULL khi không khoá.
  changed_at timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lần gần nhất digest đổi. Một mốc tính Máy chậm.
  over_limit boolean NOT NULL DEFAULT false, -- true: nhóm vượt trần nên dòng này còn là bản cũ (mục 4.4). Máy ở đó không được hiện Đã áp dụng.
  PRIMARY KEY (group_id, section)
);
CREATE INDEX agent_group_list_target_digest ON agent_group_list_target (digest); -- Tìm nội dung không còn ai dùng.
INSERT INTO agent_group_list_target (group_id, section, digest, entries)
SELECT g.group_id, s.section, sha256(''), 0
FROM agent_group g CROSS JOIN (VALUES ('scan_exclusions'), ('app_blocks')) AS s(section)
WHERE g.deleted_at IS NULL;

-- Agent báo thêm hai danh sách và ngoại lệ tệp (mục 6).
ALTER TABLE agent_policy
  DROP CONSTRAINT agent_policy_section_check,
  ADD CONSTRAINT agent_policy_section_check CHECK (section IN ('scan_schedule', 'scan_exclusions', 'app_blocks', 'file_exceptions'));

-- Lệnh khôi phục đi cùng bảng với lệnh quét, nên dùng lại mười trạng thái, hạn, huỷ và trang Lệnh.
ALTER TABLE agent_command
  -- Mã mục cách ly; chỉ có ở lệnh khôi phục. Bản cũ đọc scan_mode vào chuỗi và NULL làm cả trang Lệnh lỗi sau khi lùi,
  -- nên lệnh khôi phục ghi 'quick' cho có; cột đó chỉ có nghĩa khi kind là scan.
  ADD COLUMN item_id text CHECK (char_length(item_id) BETWEEN 1 AND 128),
  DROP CONSTRAINT agent_command_kind_check,
  ADD CONSTRAINT agent_command_kind_check CHECK (kind IN ('scan', 'restore')),
  ADD CONSTRAINT agent_command_item_check CHECK ((kind = 'restore') = (item_id IS NOT NULL));
-- Hai người cùng khôi phục một tệp chỉ có một lệnh, kể cả khi mã có lỗi.
CREATE UNIQUE INDEX agent_command_one_open_restore ON agent_command (agent_id, item_id)
  WHERE kind = 'restore' AND state IN ('pending', 'sent', 'received', 'running');

-- Mỗi lệnh khôi phục có đúng một dòng. Một SHA-256 được phép khi còn ít nhất một dòng chưa gỡ.
CREATE TABLE agent_file_exception (
  command_id      uuid PRIMARY KEY, -- Lệnh đã sinh ra nó. Không có khoá ngoại vì lệnh bị xoá sau 365 ngày còn ngoại lệ thì không.
  agent_id        uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài được phép; cài lại là bản cài khác nên không theo sang (Q28).
  item_id         text NOT NULL, -- Mục cách ly được khôi phục.
  sha256          bytea NOT NULL CHECK (octet_length(sha256) = 32), -- Nội dung được phép.
  file_name       text NOT NULL, -- Tên tệp lúc khôi phục, để trang còn hiện khi mục đã rời khu cách ly.
  path            text, -- Chỗ cũ của tệp.
  created_at      timestamptz NOT NULL, -- Giờ tạo.
  created_by      uuid NOT NULL, -- Người khôi phục.
  created_by_name text NOT NULL, -- Tên đăng nhập lúc đó.
  removed_at      timestamptz, -- NULL khi còn hiệu lực.
  removed_reason  text CHECK (removed_reason IN ('user', 'restore_not_done')), -- Người gỡ, hoặc lệnh khôi phục không thành.
  removed_by_name text, -- Người gỡ; NULL khi hệ thống gỡ.
  CHECK ((removed_at IS NULL) = (removed_reason IS NULL))
);
CREATE INDEX agent_file_exception_live ON agent_file_exception (agent_id, sha256) WHERE removed_at IS NULL;
CREATE INDEX agent_file_exception_agent ON agent_file_exception (agent_id); -- Tìm cả dòng đã gỡ mà còn bật lại được; thiếu nó thì mỗi lần gỡ quét cả bảng.
CREATE INDEX agent_file_exception_removed ON agent_file_exception (removed_at) WHERE removed_at IS NOT NULL; -- Xoá theo hạn lưu.

-- Danh sách ngoại lệ gửi xuống từng bản cài. Không có dòng nghĩa là chưa từng có ngoại lệ.
CREATE TABLE agent_exception_target (
  agent_id   uuid PRIMARY KEY REFERENCES agent(agent_id),
  content    bytea NOT NULL CHECK (octet_length(content) <= 65536), -- FileExceptionsV1; rỗng khi mọi ngoại lệ đã gỡ.
  digest     bytea NOT NULL GENERATED ALWAYS AS (sha256(content)) STORED, -- Phiên bản Agent báo lại.
  changed_at timestamptz NOT NULL DEFAULT statement_timestamp() -- Lần gần nhất content đổi.
);

-- Tệp cách ly theo tin mới nhất về từng mục (mục 5). Dòng của tệp đã rời khu cách ly được giữ 30 ngày, để một tin cũ
-- tới muộn không làm nó hiện lại.
CREATE TABLE agent_quarantine_item (
  agent_id       uuid NOT NULL REFERENCES agent(agent_id),
  item_id        text COLLATE "C" NOT NULL CHECK (char_length(item_id) BETWEEN 1 AND 128), -- So theo byte, đúng thứ tự Agent chia bản kê.
  present        boolean NOT NULL, -- true: đang trong khu cách ly.
  received_at    timestamptz NOT NULL, -- Giờ giữ chỗ của tin mới nhất về mục này.
  record_seq     bigint NOT NULL, -- Số bản ghi trên luồng SCAN của tin đó; phân thứ tự khi cùng giờ.
  file_name      text NOT NULL CHECK (char_length(file_name) <= 255), -- Đã cắt và bỏ ký tự điều khiển.
  path           text CHECK (char_length(path) <= 2048), -- Chỗ cũ; NULL khi Agent bản cũ không gửi.
  sha256         bytea CHECK (octet_length(sha256) = 32), -- NULL khi không có hoặc sai dạng; khi đó không khôi phục được (Q20).
  detection_type text CHECK (char_length(detection_type) <= 128), -- Vì sao bị cách ly; NULL khi Agent bản cũ không gửi.
  size_bytes     bigint CHECK (size_bytes >= 0), -- NULL khi không biết.
  quarantined_at timestamptz NOT NULL, -- Giờ cách ly theo Máy, kẹp không vượt received_at.
  PRIMARY KEY (agent_id, item_id)
);
CREATE INDEX agent_quarantine_item_list ON agent_quarantine_item (agent_id, quarantined_at DESC, item_id) WHERE present; -- Trang Máy.
CREATE INDEX agent_quarantine_item_gone ON agent_quarantine_item (received_at) WHERE NOT present; -- Xoá theo hạn lưu.

-- Bản kê của mỗi bản cài: phần nào đã tới, lần gần nhất tới đủ, và có mục nào bị bỏ không.
CREATE TABLE agent_quarantine_inventory (
  agent_id     uuid PRIMARY KEY REFERENCES agent(agent_id),
  inventory_id uuid, -- Bản kê đang nhận; NULL khi chưa có bản nào mà đã phải bỏ mục.
  received_at  timestamptz NOT NULL DEFAULT '-infinity', -- Vị trí của phần mới nhất đã tới, để bản kê cũ phát lại không thay bản đang nhận.
  record_seq   bigint NOT NULL DEFAULT 0,
  parts        integer[] NOT NULL DEFAULT '{}', -- Các phần đã tới, tăng dần, không trùng.
  part_count   integer NOT NULL DEFAULT 1 CHECK (part_count BETWEEN 1 AND 1000), -- Tổng số phần.
  dirty        boolean NOT NULL DEFAULT false, -- Bản kê đang nhận có mục bị bỏ.
  complete_id  uuid, -- Bản kê đủ phần gần nhất.
  complete_at  timestamptz, -- Giờ nhận của nó; NULL khi chưa có.
  skipped      boolean NOT NULL DEFAULT false -- true: có mục bị bỏ, nên danh sách đang thiếu. Chỉ một bản kê đủ và sạch mới xoá dấu này.
);

GRANT UPDATE (list_version) ON agent_group TO agent_management_runtime;
GRANT SELECT, INSERT, DELETE ON agent_group_policy_list, agent_policy_content TO agent_management_runtime; -- Lịch sử không sửa được.
GRANT UPDATE (used_at) ON agent_policy_content TO agent_management_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON agent_group_list_target TO agent_management_runtime;
GRANT SELECT, INSERT, DELETE ON agent_file_exception TO agent_management_runtime;
GRANT UPDATE (removed_at, removed_reason, removed_by_name) ON agent_file_exception TO agent_management_runtime;
GRANT SELECT, INSERT, UPDATE ON agent_exception_target, agent_quarantine_inventory TO agent_management_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON agent_quarantine_item TO agent_management_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DELETE FROM agent_command WHERE kind = 'restore'; -- Mất lịch sử khôi phục; bản cũ không hiểu loại này.
DROP INDEX agent_command_one_open_restore;
ALTER TABLE agent_command
  DROP CONSTRAINT agent_command_item_check, DROP CONSTRAINT agent_command_kind_check, DROP COLUMN item_id,
  ADD CONSTRAINT agent_command_kind_check CHECK (kind IN ('scan'));
DELETE FROM agent_policy WHERE section <> 'scan_schedule'; -- Phiên sau Agent khai lại.
ALTER TABLE agent_policy DROP CONSTRAINT agent_policy_section_check,
  ADD CONSTRAINT agent_policy_section_check CHECK (section IN ('scan_schedule'));
DROP TABLE agent_quarantine_inventory, agent_quarantine_item, agent_exception_target, agent_file_exception,
  agent_group_list_target, agent_policy_content, agent_group_policy_list; -- Mất danh sách, ngoại lệ và lịch sử của chúng.
ALTER TABLE agent_group DROP COLUMN list_version;
