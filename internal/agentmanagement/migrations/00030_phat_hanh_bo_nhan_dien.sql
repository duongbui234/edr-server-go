-- Lược đồ cho phần phát hành bộ nhận diện mã độc: trạng thái chung, từng lần phát hành, từng bản cài đã nạp hay lỗi, tệp bị
-- cách ly trên Máy thử, cảnh báo chờ gửi, và phần bộ nhận diện trong Status của Agent. Thiết kế: 06.20 mục 22, 23, 26 và 32,
-- ADR 0023 (phiếu Phase 6 số 16).
-- Một migration tạo đủ mọi bảng và cột của phần này, để phiếu 17–19 không sửa lược đồ. Phiếu 16 chưa ghi content_trial_file và
-- content_alert, chưa đặt trial_group_id, held_*, paused_*, bad_at, withdraw_*; các cột đó chờ phiếu 17, 18 và 19.
-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá lâu hơn 5 giây; lỗi thì chạy lại migration.

-- Trạng thái chung của việc phát hành bộ nhận diện: đúng một dòng. Mọi nút bấm và lượt quét khoá dòng này trước.
CREATE TABLE content_rollout (
  only_row           boolean PRIMARY KEY DEFAULT true CHECK (only_row), -- Khoá chính chỉ có một giá trị, nên bảng chỉ có một dòng.
  revision           bigint NOT NULL DEFAULT 0, -- Tăng khi trạng thái đổi (mục 23.1). Trang gửi lại số này để không bấm trên dữ liệu cũ.
  last_mark          bigint NOT NULL DEFAULT 0, -- Dấu quyết định lớn nhất đã cấp (mục 23.1).
  withdrawals_content bytea NOT NULL DEFAULT '', -- Mảnh ContentTargetV1.withdrawals, nối vào nội dung của mọi Máy (mục 23.2).
  trial_group_id     uuid REFERENCES agent_group(group_id), -- Nhóm thử cho lần phát hành kế tiếp; NULL là chưa chọn.
  trial_hours        integer NOT NULL DEFAULT 4 CHECK (trial_hours BETWEEN 1 AND 72), -- Thời gian thử cho lần kế tiếp (Q21).
  newest_version     text, -- Phiên bản cao nhất còn dùng được (mục 30); NULL là chưa nhập lần nào.
  newest_imported_at timestamptz, -- Lần nhập gần nhất làm phiên bản đó cao lên; mốc của lời nhắc 7 ngày.
  reminded_at        timestamptz, -- Lần nhắc gần nhất; NULL là chưa nhắc.
  last_sweep_at      timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lượt quét gần nhất, để biết dịch vụ vừa dừng lâu.
  resumed_at         timestamptz NOT NULL DEFAULT statement_timestamp(), -- Lúc quét lại sau một quãng dừng hay đồng hồ nhảy.
  database_ref       text NOT NULL, -- Mã của cụm PostgreSQL và OID của chính bảng này. Nạp bản sao là dựng lại bảng, nên hai số đó khác đi (mục 27.3).
  CHECK ((newest_version IS NULL) = (newest_imported_at IS NULL))
);
INSERT INTO content_rollout (database_ref) SELECT system_identifier || '/' || 'content_rollout'::regclass::oid FROM pg_control_system();

-- Mỗi lần phát hành một phiên bản là một dòng. Phiên bản không có dòng nào chưa kết thúc là "trong kho".
CREATE TABLE content_release (
  release_id      uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- Lần phát hành.
  version         text NOT NULL CHECK (version ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- Ba số, như package_catalog.
  manifest_sha256 bytea NOT NULL CHECK (octet_length(manifest_sha256) = 32), -- Nội dung lúc bấm. Danh mục đổi nội dung thì không gửi nữa.
  origin          text NOT NULL CHECK (origin IN ('release', 'release_now', 'return')), -- Nút đã sinh ra dòng này. Phát hành ngay ở bản đang thử thì ghi lại cột này, reason và ba cột started_ theo lần bấm đó.
  stage           text NOT NULL CHECK (stage IN ('trial', 'released', 'previous', 'ended')), -- Trạng thái (mục 22).
  first_mark      bigint NOT NULL CHECK (first_mark > 0), -- Dấu lúc bấm phát hành, không đổi nữa. Lỗi mang dấu từ đây tới mark đều là lỗi của lần này.
  mark            bigint NOT NULL CHECK (mark >= first_mark), -- Dấu của quyết định đang có hiệu lực với bản này, luôn bằng dấu trong content. Cho đi tiếp, Chạy tiếp và Phát hành ngay cấp dấu mới.
  -- Lệnh rút do lần bấm Bỏ hay Quay lại ở dòng này sinh ra (mục 23.3): mọi bản cao hơn withdraw_above mà Máy dùng theo dấu cũ hơn
  -- withdraw_mark thì phải rời. withdraw_above NULL là mọi bản.
  withdraw_mark   bigint CHECK (withdraw_mark > 0),
  withdraw_above  text,
  content         bytea NOT NULL, -- Mảnh ContentTargetV1: version, manifest_sha256, mark, jitter_seconds.
  trial_group_id  uuid REFERENCES agent_group(group_id), -- Nhóm thử lúc bấm; NULL là không thử.
  trial_hours     integer CHECK (trial_hours BETWEEN 1 AND 72), -- Thời gian thử lúc bấm.
  started_at      timestamptz NOT NULL, -- Lúc bấm.
  started_by      uuid NOT NULL, -- Administrator đã bấm.
  started_by_name text NOT NULL, -- Tên đăng nhập lúc đó.
  reason          text CHECK (char_length(reason) BETWEEN 10 AND 500), -- Lý do của Phát hành ngay hoặc Quay lại, tức là lý do sinh ra dòng này.
  waiting_since   timestamptz, -- Lần bấm gần nhất cho bản này được thử; mốc của "24 giờ chưa Máy nào nạp". Chỉ khi có nhóm thử.
  clock_from      timestamptz, -- Lúc Máy đầu tiên báo đã nạp, dời tới sau mỗi quãng bị giữ hay tạm dừng; NULL là đồng hồ thử chưa chạy.
  held_at         timestamptz, -- Lúc bị giữ lại; NULL là không bị giữ.
  held_reason     text CHECK (held_reason IN ('not_loaded', 'load_failed', 'quarantine', 'silent', 'package_missing', 'restored')),
  paused_at       timestamptz, -- Lúc tạm dừng; NULL là đang chạy.
  paused_reason   text CHECK (paused_reason IN ('manual', 'restored')), -- Người bấm, hoặc database vừa khôi phục.
  released_at     timestamptz, -- Lúc ra mọi Máy; NULL là chưa.
  effective_from  timestamptz, -- Mốc tính "sau 3 ngày chưa lên bản đang phát hành": lúc ra mọi Máy hoặc lần chạy tiếp gần nhất.
  bad_at          timestamptz, -- Lúc bị đánh dấu lỗi; NULL là không.
  ended_at        timestamptz, -- Lúc kết thúc.
  ended_reason    text CHECK (ended_reason IN ('replaced', 'superseded', 'dropped', 'returned', 'stopped')),
  ended_note      text CHECK (char_length(ended_note) <= 500), -- Lời người bấm Bỏ hay Quay lại để lại; NULL là không ghi. Cột riêng, vì reason đang giữ lý do của Phát hành ngay.
  CHECK ((held_at IS NULL) = (held_reason IS NULL)),
  CHECK ((paused_at IS NULL) = (paused_reason IS NULL)),
  CHECK (held_at IS NULL OR stage = 'trial'), -- Chỉ bản đang thử mới bị giữ.
  CHECK (stage <> 'trial' OR (trial_group_id IS NOT NULL AND trial_hours IS NOT NULL AND waiting_since IS NOT NULL)),
  CHECK (stage NOT IN ('released', 'previous') OR released_at IS NOT NULL),
  CHECK ((released_at IS NULL) = (effective_from IS NULL)),
  CHECK ((stage = 'ended') = (ended_at IS NOT NULL) AND (stage = 'ended') = (ended_reason IS NOT NULL)),
  CHECK (bad_at IS NULL OR stage = 'ended'), -- Bản còn mở thì chưa bị đánh dấu lỗi.
  CHECK ((bad_at IS NULL) = (withdraw_mark IS NULL)), -- Đánh dấu lỗi một bản là phải rút nó, và không có đường rút nào khác.
  CHECK (withdraw_above IS NULL OR withdraw_mark IS NOT NULL)
);
CREATE UNIQUE INDEX content_release_open ON content_release (stage) WHERE stage <> 'ended'; -- Mỗi trạng thái đang mở có tối đa một bản.
CREATE UNIQUE INDEX content_release_open_version ON content_release (version) WHERE stage <> 'ended'; -- Một phiên bản không ở hai trạng thái.
CREATE INDEX content_release_version ON content_release (version, mark DESC); -- Lần gần nhất của một phiên bản.
CREATE INDEX content_release_withdraw ON content_release (withdraw_mark) WHERE withdraw_mark IS NOT NULL; -- Trạng thái của 10.000 Máy hỏi từng Máy một: có lệnh rút nào mới hơn dấu của nó không.

-- Một bản cài với một lần phát hành. Có dòng khi server đã cho phép nạp, hoặc Máy trong nhóm thử báo đang chạy bản này.
CREATE TABLE content_load (
  release_id     uuid NOT NULL REFERENCES content_release(release_id) ON DELETE CASCADE, -- Lần phát hành.
  agent_id       uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài.
  state          text NOT NULL CHECK (state IN ('loading', 'loaded', 'failed')),
  mark           bigint NOT NULL, -- Dấu quyết định của lần cho phép gần nhất. Dấu mới thì attempts đếm lại.
  run_id         bytea CHECK (octet_length(run_id) = 16), -- Quãng chạy của Agent đã xin phép (mục 24.1); NULL khi Máy có sẵn bản này.
  attempts       smallint NOT NULL DEFAULT 0, -- Số quãng chạy khác nhau đã xin phép với cùng dấu mà không có kết quả nào.
  first_asked_at timestamptz NOT NULL, -- Lần cho phép đầu tiên; mốc bắt đầu đếm tệp cách ly.
  asked_at       timestamptz NOT NULL, -- Lần cho phép gần nhất.
  loaded_at      timestamptz, -- Lần đầu Máy báo đang chạy bản này.
  failed_at      timestamptz, -- Lúc có lỗi đang ghi ở failure. Lỗi mới (mục 26.2) thì là giờ mới.
  failure        text CHECK (failure IN ('package_invalid', 'storage', 'engine', 'crash', 'no_answer', 'other')),
  detail         text CHECK (char_length(detail) <= 1000), -- Lời của Agent, đã làm sạch.
  acknowledged   boolean NOT NULL DEFAULT false, -- Người đã cho đi tiếp sau lỗi này, nên nó không giữ bản lại lần nữa. Lỗi mới thì về false.
  ran_since_failure boolean NOT NULL DEFAULT false, -- Máy đã báo chạy được bản này sau lần lỗi đang ghi, nên hỏng lần nữa là lỗi mới.
  written_off_at timestamptz, -- Lần bấm Cho đi tiếp gần nhất mà người bấm đã thấy Máy này đã gỡ, cài lại hay rời nhóm lúc chưa ổn (mục 26.4).
  quarantined    integer NOT NULL DEFAULT 0 CHECK (quarantined >= 0), -- Cộng dồn số tệp Agent báo đã cách ly khi chạy bản này, trong lần phát hành này; dừng ở 100.000.
  quarantined_ok integer NOT NULL DEFAULT 0 CHECK (quarantined_ok >= 0), -- Phần đã có người cho đi tiếp.
  PRIMARY KEY (release_id, agent_id),
  CHECK (state <> 'loaded' OR loaded_at IS NOT NULL),
  CHECK (state <> 'failed' OR (failed_at IS NOT NULL AND failure IS NOT NULL))
);
CREATE INDEX content_load_agent ON content_load (agent_id); -- Tìm theo Máy: trang Máy, và lần nạp gần nhất của nó.

-- Tệp bị cách ly trên Máy thử trong thời gian thử. Mỗi tệp của mỗi Máy tính một lần.
CREATE TABLE content_trial_file (
  release_id   uuid NOT NULL REFERENCES content_release(release_id) ON DELETE CASCADE, -- Bản đang thử lúc nhận tin.
  agent_id     uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài đã cách ly.
  item_id      text NOT NULL, -- Mã mục cách ly, như agent_quarantine_item.
  received_at  timestamptz NOT NULL, -- Giờ nhận của lô.
  acknowledged boolean NOT NULL DEFAULT false, -- Người đã cho đi tiếp sau khi thấy tệp này.
  PRIMARY KEY (release_id, agent_id, item_id)
);

-- Cảnh báo chờ gửi. Ghi cùng giao dịch với việc sinh ra nó.
CREATE TABLE content_alert (
  occurrence_id uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- Alert Management loại trùng theo mã này.
  kind          text NOT NULL CHECK (kind IN ('held', 'stale')), -- Bản bị giữ lại, hoặc quá 7 ngày chưa nhập bản mới.
  version       text NOT NULL, -- Bản bị giữ, hoặc bản mới nhất trong kho.
  occurred_at   timestamptz NOT NULL, -- Lúc giữ lại hoặc lúc nhắc.
  published_at  timestamptz -- Broker đã nhận; NULL là còn phải gửi.
);
CREATE INDEX content_alert_unsent ON content_alert (occurred_at) WHERE published_at IS NULL;

ALTER TABLE agent_status_report
  ADD COLUMN content_version text CHECK (content_version = '' OR content_version ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- Bộ nhận diện đang chạy. '' là chưa có; NULL là Agent không báo.
  ADD COLUMN content_mark bigint, -- Dấu mà Máy dùng bản đang chạy theo: so với lệnh rút thì biết nó còn phải rời không.
  ADD COLUMN content_seen bigint, -- Dấu lớn nhất Máy từng thấy trong nội dung. Lớn hơn last_mark nghĩa là database đã cũ.
  ADD COLUMN content_quarantined integer CHECK (content_quarantined >= 0), -- Số tệp Agent đã cách ly từ lúc nạp bản đang chạy.
  ADD COLUMN content_crashes integer CHECK (content_crashes >= 0), -- Số lần chết đột ngột của bản đang chạy, theo sổ của Agent. Lớn hơn 0 thì Máy thử chưa ổn (mục 26.4).
  ADD COLUMN content_at timestamptz, -- Giờ nhận của Status gần nhất có phần này. Tách khỏi received_at: Agent Management bản cũ chỉ cập nhật received_at.
  ADD COLUMN content_steady_from timestamptz; -- Từ lúc này Máy báo đều cùng một bản, không lần nào cách quá 5 phút.

ALTER TABLE agent_policy
  DROP CONSTRAINT agent_policy_section_check,
  ADD CONSTRAINT agent_policy_section_check
    CHECK (section IN ('scan_schedule', 'scan_exclusions', 'app_blocks', 'file_exceptions', 'agent_version', 'content'));

GRANT SELECT, UPDATE ON content_rollout TO agent_management_runtime; -- Không INSERT, DELETE: luôn đúng một dòng.
GRANT SELECT, INSERT, UPDATE, DELETE ON content_load, content_trial_file, content_alert TO agent_management_runtime;
GRANT SELECT, INSERT, UPDATE ON content_release TO agent_management_runtime; -- Không DELETE: lịch sử phát hành giữ lại.
GRANT UPDATE (content_version, content_mark, content_seen, content_quarantined, content_crashes, content_at, content_steady_from) ON agent_status_report TO agent_management_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DELETE FROM agent_policy WHERE section = 'content'; -- Phiên sau Agent khai lại.
ALTER TABLE agent_policy DROP CONSTRAINT agent_policy_section_check,
  ADD CONSTRAINT agent_policy_section_check CHECK (section IN ('scan_schedule', 'scan_exclusions', 'app_blocks', 'file_exceptions', 'agent_version'));
ALTER TABLE agent_status_report DROP COLUMN content_version, DROP COLUMN content_mark, DROP COLUMN content_seen, DROP COLUMN content_quarantined, DROP COLUMN content_crashes,
  DROP COLUMN content_at, DROP COLUMN content_steady_from;
DROP TABLE content_alert, content_trial_file, content_load, content_release, content_rollout; -- Mất lịch sử phát hành. Agent giữ bản đang chạy.
