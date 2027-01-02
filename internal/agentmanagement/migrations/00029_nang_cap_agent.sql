-- Lược đồ cho phần nâng cấp Agent: phiên bản đích của nhóm, tiến độ của từng Agent, việc server tự ngừng một phiên bản,
-- và khoá nâng cấp sau khi khôi phục database. Thiết kế: 06.21 mục 4, 5, 9, 10.1 và 14 (phiếu Phase 6 số 09).
-- Một migration tạo đủ mọi bảng và cột của phần nâng cấp, để ticket 10–14 không sửa lược đồ. Phiếu 09 chỉ đọc đích của
-- nhóm, gói còn hay không và việc ngừng; agent_upgrade_lock và agent_restore_mark.upgrades_locked chưa ai đọc (06.21 mục 20).
-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá lâu hơn 5 giây; lỗi thì chạy lại migration.

ALTER TABLE agent_group
  -- Phiên bản policy đang giữ thiết đặt đích của nhóm; 0 là kế thừa, không khoá. Tách khỏi policy_version như
  -- list_version: Agent Management bản cũ lưu lịch quét thì chỉ tăng policy_version, và thiết đặt đích không mất.
  ADD COLUMN agent_version_rev integer NOT NULL DEFAULT 0;

-- Thiết đặt đích của từng phiên bản policy. Không sửa lại. Thiếu dòng: phiên bản do bản cũ lưu, không nói gì về đích.
CREATE TABLE agent_group_policy_agent_version (
  group_id            uuid NOT NULL REFERENCES agent_group(group_id), -- Nhóm sở hữu.
  version             integer NOT NULL CHECK (version >= 1), -- Phiên bản policy, cùng số với agent_group_policy.
  target              text CHECK (target = 'keep' OR target ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- NULL: kế thừa. keep: giữ nguyên bản đang chạy.
  locked              boolean NOT NULL DEFAULT false, -- Nhóm bên dưới không đặt riêng được.
  downgrade_confirmed boolean NOT NULL DEFAULT false, -- Lần lưu đó có kèm xác nhận hạ. Chỉ để xem lại, không bao giờ được dùng lại.
  PRIMARY KEY (group_id, version),
  CHECK (NOT downgrade_confirmed OR (target IS NOT NULL AND target <> 'keep')) -- Chỉ xác nhận hạ về một phiên bản cụ thể.
);

-- Đích đã tính sẵn: đúng một dòng cho mỗi nhóm đang dùng.
CREATE TABLE agent_group_version_target (
  group_id               uuid PRIMARY KEY REFERENCES agent_group(group_id), -- Nhóm chứa Máy.
  target                 text CHECK (target ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- NULL: không có đích.
  decided_at             timestamptz, -- Lúc có đích này hoặc bỏ đích (mục 4.1); NULL khi chưa từng có quyết định nào.
  decided_content        bytea NOT NULL DEFAULT '', -- Mảnh AgentVersionV1: decided_at. Gửi cả khi không có đích.
  target_content         bytea NOT NULL DEFAULT '', -- Mảnh AgentVersionV1: version, jitter_seconds.
  downgrade_confirmed_at timestamptz, -- Lần xác nhận hạ về đúng đích này; NULL khi chưa có.
  downgrade_content      bytea NOT NULL DEFAULT '', -- Mảnh AgentVersionV1: downgrade_confirmed_at.
  source_group_id        uuid REFERENCES agent_group(group_id), -- Nhóm đã đặt; NULL khi chưa nhóm nào đặt.
  locked_by              uuid REFERENCES agent_group(group_id), -- Nhóm đang khoá mục này; NULL khi không khoá.
  CHECK (target IS NULL OR decided_at IS NOT NULL), -- Có đích thì phải biết có từ lúc nào.
  CHECK ((decided_at IS NULL) = (decided_content = '')), -- Mảnh và cột gốc luôn đi cùng nhau.
  CHECK ((target IS NULL) = (target_content = '')),
  CHECK ((downgrade_confirmed_at IS NULL) = (downgrade_content = '')),
  CHECK (downgrade_confirmed_at IS NULL OR target IS NOT NULL)
);
CREATE INDEX agent_group_version_target_in_use ON agent_group_version_target (target) WHERE target IS NOT NULL; -- Xoá gói, tự ngừng.
INSERT INTO agent_group_version_target (group_id) SELECT group_id FROM agent_group WHERE deleted_at IS NULL; -- Chưa nhóm nào có đích.

-- Tiến độ của từng bản cài với từng phiên bản (mục 5.1).
CREATE TABLE agent_upgrade (
  agent_id      uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài.
  version       text NOT NULL CHECK (version ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- Phiên bản đang lên hoặc đang hạ tới.
  state         text NOT NULL CHECK (state IN ('waiting', 'downloading', 'restarting', 'upgraded', 'failed', 'held')),
  reason        text CHECK (reason IN ('package_invalid', 'storage', 'install_failed', 'start_failed', 'silent', 'other')), -- Chỉ khi failed.
  detail        text CHECK (char_length(detail) <= 1000), -- Lời của Agent, đã làm sạch.
  from_version  text CHECK (char_length(from_version) <= 64), -- Bản đang chạy khi được phép tải; để trang nói "từ 1.0.0".
  retry_at      timestamptz, -- Lần Thử lại gần nhất; NULL là chưa có. Cũng là số thứ tự của lần thử.
  retry_content bytea NOT NULL DEFAULT '', -- Mảnh AgentVersionV1: retry_at. Rỗng khi chưa thử lại.
  reported_at   timestamptz NOT NULL DEFAULT statement_timestamp(), -- Báo cáo gần nhất; mốc tính im lặng.
  finished_at   timestamptz, -- Lúc có kết quả; mốc đếm của tự ngừng.
  counted       boolean NOT NULL DEFAULT false, -- Kết quả của một lần thử server đã cho phép; chỉ những dòng này vào bộ đếm tự ngừng.
  changed_at    timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lần đổi trạng thái gần nhất.
  PRIMARY KEY (agent_id, version),
  CHECK ((state IN ('upgraded', 'failed')) = (finished_at IS NOT NULL)),
  CHECK (NOT counted OR finished_at IS NOT NULL), -- Chưa có kết quả thì không có gì để đếm.
  CHECK ((state = 'failed') = (reason IS NOT NULL)),
  CHECK ((retry_at IS NULL) = (retry_content = ''))
);
CREATE INDEX agent_upgrade_finished ON agent_upgrade (finished_at) WHERE counted; -- Đếm kết quả 24 giờ.
CREATE INDEX agent_upgrade_restarting ON agent_upgrade (reported_at) WHERE state = 'restarting'; -- Tìm Máy im lặng.
CREATE INDEX agent_upgrade_failed ON agent_upgrade (version, finished_at DESC, agent_id) WHERE state = 'failed'; -- Danh sách Máy lỗi.

-- Mỗi lần server ngừng một phiên bản. Dòng này cũng là cảnh báo chờ gửi và là lịch sử.
CREATE TABLE agent_version_halt (
  halt_id            uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- Cũng là occurrence_id của cảnh báo.
  version            text NOT NULL CHECK (version ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- Phiên bản bị ngừng.
  halted_at          timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lúc ngừng.
  failed             integer NOT NULL CHECK (failed >= 5), -- Số Máy lỗi lúc đó.
  tried              integer NOT NULL CHECK (tried >= failed), -- Số Máy đã có kết quả lúc đó.
  alert_published_at timestamptz, -- Broker đã nhận cảnh báo; NULL là còn phải gửi.
  resumed_at         timestamptz, -- Lúc cho chạy tiếp; NULL là đang ngừng. Chỉ để xem, không dùng để so giờ.
  resumed_by         uuid, -- Administrator cho chạy tiếp.
  resumed_by_name    text, -- Tên đăng nhập lúc đó.
  CHECK ((resumed_at IS NULL) = (resumed_by IS NULL) AND (resumed_at IS NULL) = (resumed_by_name IS NULL))
);
CREATE UNIQUE INDEX agent_version_halt_open ON agent_version_halt (version) WHERE resumed_at IS NULL; -- Mỗi phiên bản chỉ ngừng một lần cùng lúc.
CREATE INDEX agent_version_halt_unsent ON agent_version_halt (halted_at) WHERE alert_published_at IS NULL;

-- Lần khôi phục nào đã được khoá nâng cấp (mục 10.1). Bảng của LLD 9.7.
ALTER TABLE agent_restore_mark ADD COLUMN upgrades_locked boolean NOT NULL DEFAULT true; -- Các lần khôi phục trước migration này: chưa có đích nào, không phải khoá.
ALTER TABLE agent_restore_mark ALTER COLUMN upgrades_locked SET DEFAULT false; -- Lệnh của bản cũ không ghi cột này, nên dòng của nó là chưa khoá.

-- Khoá mọi việc nâng cấp sau khi khôi phục database (mục 10.1). Còn dòng chưa mở là đang khoá.
CREATE TABLE agent_upgrade_lock (
  lock_id          uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- Console gửi lại khi mở, để trang cũ không mở nhầm khoá của lần khôi phục sau.
  locked_at        timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lúc chạy command restored, kể cả khi bản mới làm nốt cho lệnh của bản cũ. Chỉ để xem, và để biết Máy nào đã nối lại.
  released_at      timestamptz, -- Lúc mở; NULL là đang khoá.
  released_by      uuid, -- Administrator đã mở.
  released_by_name text, -- Tên đăng nhập lúc đó.
  CHECK ((released_at IS NULL) = (released_by IS NULL) AND (released_at IS NULL) = (released_by_name IS NULL))
);
CREATE UNIQUE INDEX agent_upgrade_lock_open ON agent_upgrade_lock ((true)) WHERE released_at IS NULL; -- Nhiều nhất một khoá: câu ở mục 4.2 không bị nhân dòng.

ALTER TABLE agent_policy
  DROP CONSTRAINT agent_policy_section_check,
  ADD CONSTRAINT agent_policy_section_check
    CHECK (section IN ('scan_schedule', 'scan_exclusions', 'app_blocks', 'file_exceptions', 'agent_version'));

GRANT UPDATE (agent_version_rev) ON agent_group TO agent_management_runtime;
GRANT SELECT, INSERT, DELETE ON agent_group_policy_agent_version TO agent_management_runtime; -- Không UPDATE: lịch sử không sửa được.
GRANT SELECT, INSERT, UPDATE, DELETE ON agent_group_version_target, agent_upgrade TO agent_management_runtime;
GRANT SELECT, INSERT, DELETE ON agent_version_halt TO agent_management_runtime;
GRANT UPDATE (alert_published_at, resumed_at, resumed_by, resumed_by_name) ON agent_version_halt TO agent_management_runtime;
GRANT SELECT, INSERT, DELETE ON agent_upgrade_lock TO agent_management_runtime; -- command restored cũng chạy bằng role này.
GRANT UPDATE (released_at, released_by, released_by_name) ON agent_upgrade_lock TO agent_management_runtime;
GRANT UPDATE (upgrades_locked) ON agent_restore_mark TO agent_management_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DELETE FROM agent_policy WHERE section = 'agent_version'; -- Phiên sau Agent khai lại.
ALTER TABLE agent_policy DROP CONSTRAINT agent_policy_section_check,
  ADD CONSTRAINT agent_policy_section_check CHECK (section IN ('scan_schedule', 'scan_exclusions', 'app_blocks', 'file_exceptions'));
DROP TABLE agent_upgrade_lock, agent_version_halt, agent_upgrade, agent_group_version_target, agent_group_policy_agent_version; -- Mất đích và tiến độ. Agent giữ bản đang chạy.
ALTER TABLE agent_restore_mark DROP COLUMN upgrades_locked; -- Quyền trên cột mất theo.
REVOKE UPDATE (agent_version_rev) ON agent_group FROM agent_management_runtime;
ALTER TABLE agent_group DROP COLUMN agent_version_rev;
