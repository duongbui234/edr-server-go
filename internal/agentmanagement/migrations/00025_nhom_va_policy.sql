-- Cây nhóm và policy (LLD 9.3 mục 20.1, ticket 14 Phase 4).
--
-- Chép nguyên văn từ LLD. Đổi lược đồ thì đổi LLD cùng lúc và thêm migration mới, vì goose không chạy
-- lại tệp này trên database đã có.
--
-- Đổi lược đồ và dữ liệu nằm chung một tệp: ràng buộc "chỉ nhóm gốc không có cha" chỉ đúng sau khi mọi
-- nhóm cũ đã có cha. Bảng nhóm chỉ có vài chục tới vài nghìn dòng.

-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá lâu hơn 5 giây; lỗi thì chạy lại migration.

ALTER TABLE agent_group
  ADD COLUMN parent_id uuid REFERENCES agent_group(group_id), -- Nhóm cha; NULL chỉ ở nhóm gốc.
  ADD COLUMN revision integer NOT NULL DEFAULT 1, -- Tăng khi đổi tên hoặc dời, để người sửa sau biết dữ liệu đang xem đã cũ.
  ADD COLUMN policy_version integer NOT NULL DEFAULT 0, -- Phiên bản policy hiện hành của nhóm; 0 là chưa từng đặt gì.
  ADD COLUMN deleted_at timestamptz; -- Khác NULL là đã xoá. Giữ dòng để dữ liệu cũ còn tên nhóm.

-- Nhóm có sẵn trùng tên nhóm gốc thì thêm đuôi, để không phải gộp hai nhóm khác nhau.
UPDATE agent_group SET name = left(name, 180) || ' (' || left(group_id::text, 8) || ')'
WHERE name = 'Toàn tổ chức' AND group_id <> '00000000-0000-4000-8000-000000000001';
-- ID cố định: nạp một bản sao cũ hơn migration này rồi nâng cấp lại vẫn ra cùng nhóm gốc,
-- nên sự kiện của Máy nằm thẳng trong nhóm gốc không mất tên nhóm.
INSERT INTO agent_group (group_id, name, parent_id) VALUES ('00000000-0000-4000-8000-000000000001', 'Toàn tổ chức', NULL)
ON CONFLICT (group_id) DO NOTHING; -- Có sẵn khi chạy Up lại sau Down.
UPDATE agent_group SET parent_id = '00000000-0000-4000-8000-000000000001'
WHERE group_id <> '00000000-0000-4000-8000-000000000001';

ALTER TABLE agent_group
  ADD CONSTRAINT agent_group_one_root CHECK ((parent_id IS NULL) = (group_id = '00000000-0000-4000-8000-000000000001')),
  ADD CONSTRAINT agent_group_root_kept CHECK (group_id <> '00000000-0000-4000-8000-000000000001' OR deleted_at IS NULL),
  ADD CONSTRAINT agent_group_not_own_parent CHECK (parent_id <> group_id), -- Vòng dài hơn do khoá cây chặn (mục 20.2).
  DROP CONSTRAINT agent_group_name_key, -- UNIQUE cũ tính cả nhóm đã xoá.
  -- Câu thêm nhóm không nêu nhóm cha thì vào thẳng dưới nhóm gốc. Đặt sau khi đã có nhóm gốc, vì lúc
  -- thêm cột thì khoá ngoại chưa có gì để trỏ tới.
  ALTER COLUMN parent_id SET DEFAULT '00000000-0000-4000-8000-000000000001';
CREATE UNIQUE INDEX agent_group_live_name ON agent_group (name) WHERE deleted_at IS NULL; -- Đ15.
CREATE INDEX agent_group_children ON agent_group (parent_id); -- Tìm nhóm con khi lọc theo nhóm cha.

ALTER TABLE agent
  -- Giờ PostgreSQL lần chuyển nhóm gần nhất; NULL là chưa chuyển từ lúc đăng ký. Một mốc tính Máy chậm.
  ADD COLUMN group_changed_at timestamptz;

-- Mỗi lần lưu policy của một nhóm là một dòng, không sửa lại.
CREATE TABLE agent_group_policy (
  group_id        uuid NOT NULL REFERENCES agent_group(group_id), -- Nhóm sở hữu policy.
  version         integer NOT NULL CHECK (version >= 1), -- Đếm riêng cho từng nhóm. Agent không thấy số này (Đ11).
  scan_mode       text CHECK (scan_mode IN ('off', 'quick', 'full')), -- NULL: kế thừa nhóm cha. off: không quét.
  scan_days       smallint[], -- 1 là thứ Hai … 7 là Chủ nhật, tăng dần, không trùng.
  scan_minute     smallint CHECK (scan_minute BETWEEN 0 AND 1439), -- Phút trong ngày theo giờ của Máy.
  scan_locked     boolean NOT NULL DEFAULT false, -- true: nhóm bên dưới không đặt riêng được.
  origin          text NOT NULL CHECK (origin IN ('save', 'restore', 'parent_lock', 'group_move', 'group_delete')), -- Vì sao có bản này.
  restored_from   integer, -- Phiên bản được quay về; chỉ có khi origin là restore.
  cause_group_id  uuid REFERENCES agent_group(group_id), -- Nhóm đang khoá, khiến giá trị riêng bị xoá.
  created_at      timestamptz NOT NULL DEFAULT statement_timestamp(), -- Giờ lưu.
  created_by      uuid NOT NULL, -- Administrator đã bấm lưu, khoá hoặc dời.
  created_by_name text NOT NULL, -- Tên đăng nhập lúc đó, để trang lịch sử không phải hỏi Identity & Access.
  PRIMARY KEY (group_id, version),
  CHECK ((scan_mode IN ('quick', 'full')) IS TRUE = (scan_days IS NOT NULL)), -- Chỉ lịch thật mới có ngày.
  CHECK ((scan_days IS NULL) = (scan_minute IS NULL)), -- Ngày và giờ đi cùng nhau.
  CHECK (cardinality(scan_days) BETWEEN 1 AND 7 AND scan_days <@ ARRAY[1,2,3,4,5,6,7]::smallint[]),
  CHECK ((origin = 'restore') = (restored_from IS NOT NULL)),
  CHECK ((origin IN ('parent_lock', 'group_move')) = (cause_group_id IS NOT NULL))
);
CREATE INDEX agent_group_policy_age ON agent_group_policy (created_at); -- Xoá theo hạn lưu.

-- Policy đích đã tính sẵn: đúng một dòng cho mỗi nhóm đang dùng và mỗi mục.
CREATE TABLE agent_group_policy_target (
  group_id        uuid NOT NULL REFERENCES agent_group(group_id), -- Nhóm chứa Máy.
  section         text NOT NULL CHECK (section IN ('scan_schedule')), -- Đợt 3 thêm hai mục.
  content         bytea NOT NULL CHECK (octet_length(content) <= 1048576), -- Protobuf đẩy nguyên xuống Agent. Rỗng là không có lịch.
  digest          bytea NOT NULL GENERATED ALWAYS AS (sha256(content)) STORED, -- Phiên bản Agent báo lại (Đ11).
  source_group_id uuid REFERENCES agent_group(group_id), -- Nhóm đã đặt giá trị này; NULL khi chưa nhóm nào đặt.
  locked_by       uuid REFERENCES agent_group(group_id), -- Nhóm đang khoá mục này, có thể là chính nó; NULL khi không khoá.
  changed_at      timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lần gần nhất content đổi. Một mốc tính Máy chậm.
  PRIMARY KEY (group_id, section)
);
INSERT INTO agent_group_policy_target (group_id, section, content)
SELECT group_id, 'scan_schedule', '' FROM agent_group; -- Policy trống: không Máy nào đổi hành vi (Q31).

-- Mỗi mục policy trên mỗi bản cài, theo báo cáo gần nhất của Agent.
CREATE TABLE agent_policy (
  agent_id       uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài đã báo.
  section        text NOT NULL CHECK (section IN ('scan_schedule')),
  supported      boolean NOT NULL, -- Phiên gần nhất có khai mục này không.
  applied_digest bytea CHECK (octet_length(applied_digest) = 32), -- Bản Agent đang dùng; NULL khi chưa áp bản nào.
  failed_digest  bytea CHECK (octet_length(failed_digest) = 32), -- Bản áp không được gần nhất; NULL khi không lỗi.
  failure        text, -- Mã lỗi (mục 23.1).
  detail         text CHECK (char_length(detail) <= 1000), -- Lời giải thích của Agent, đã làm sạch như mục 5.2.
  reported_at    timestamptz NOT NULL, -- Giờ PostgreSQL lúc nhận báo cáo gần nhất.
  PRIMARY KEY (agent_id, section),
  CHECK ((failed_digest IS NULL) = (failure IS NULL))
);

GRANT UPDATE (name, parent_id, revision, policy_version, deleted_at) ON agent_group TO agent_management_runtime;
GRANT UPDATE (group_id, group_changed_at) ON agent TO agent_management_runtime;
GRANT UPDATE (target_group_id) ON enrollment_request TO agent_management_runtime; -- Mục 22.4.
GRANT SELECT, INSERT, DELETE ON agent_group_policy TO agent_management_runtime; -- Không UPDATE: lịch sử không sửa được.
GRANT SELECT, INSERT, DELETE ON agent_group_policy_target TO agent_management_runtime;
GRANT UPDATE (content, source_group_id, locked_by, changed_at) ON agent_group_policy_target TO agent_management_runtime;
GRANT SELECT, INSERT, UPDATE ON agent_policy TO agent_management_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TABLE agent_policy, agent_group_policy_target, agent_group_policy; -- Mất policy và lịch sử. Agent giữ lịch cuối cùng.
REVOKE UPDATE (target_group_id) ON enrollment_request FROM agent_management_runtime;
REVOKE UPDATE (group_id, group_changed_at) ON agent FROM agent_management_runtime;
REVOKE UPDATE (name, parent_id, revision, policy_version, deleted_at) ON agent_group FROM agent_management_runtime;
ALTER TABLE agent DROP COLUMN group_changed_at;
-- Bản cũ không biết nhóm đã xoá: chúng trở lại thành nhóm thường, thêm đuôi để không trùng tên.
UPDATE agent_group SET name = left(name, 170) || ' (đã xoá ' || left(group_id::text, 8) || ')' WHERE deleted_at IS NOT NULL;
DROP INDEX agent_group_live_name, agent_group_children;
ALTER TABLE agent_group
  DROP CONSTRAINT agent_group_one_root, DROP CONSTRAINT agent_group_root_kept, DROP CONSTRAINT agent_group_not_own_parent,
  DROP COLUMN parent_id, DROP COLUMN revision, DROP COLUMN policy_version, DROP COLUMN deleted_at,
  ADD CONSTRAINT agent_group_name_key UNIQUE (name);
