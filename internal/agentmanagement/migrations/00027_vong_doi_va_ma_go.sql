-- +goose Up
-- Huỷ đăng ký, mã gỡ và cấp lại bí mật (LLD 9.7 mục 7).
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá bảng agent lâu hơn 5 giây; lỗi thì chạy lại migration.

ALTER TABLE agent
  -- Phiên bản mã gỡ Agent khai biết kiểm ở phiên gần nhất. 0 là chưa biết, server không cấp mã. Gateway bản cũ không
  -- chuyển trường này: khi đó giữ giá trị cũ, nếu không thì lùi Gateway là mọi Máy thôi lấy được mã.
  ADD COLUMN uninstall_code_version smallint NOT NULL DEFAULT 0
    CONSTRAINT agent_uninstall_code_version_range CHECK (uninstall_code_version BETWEEN 0 AND 31),
  -- Lúc bấm Cấp lại gần nhất, kể cả khi đang có một lần chờ. Mã cấp trước giờ này là đã bị huỷ, dù Agent có thể chưa biết. NULL là chưa cấp lại lần nào.
  ADD COLUMN uninstall_codes_valid_from timestamptz;
ALTER TABLE agent_session
  -- Khai trong Hello của chính phiên này: chỉ phiên biết kiểm mã mới được giao bí mật thay thế.
  ADD COLUMN uninstall_code_version smallint NOT NULL DEFAULT 0
    CONSTRAINT agent_session_uninstall_code_version_range CHECK (uninstall_code_version BETWEEN 0 AND 31),
  ADD COLUMN uninstall_secret_offered_at timestamptz; -- Đi cùng uninstall_secret_offered_version: quá một giờ chưa lưu thì giao lại.

-- Hai lý do mới khi lệnh bị huỷ theo bản cài.
ALTER TABLE agent_command DROP CONSTRAINT agent_command_cancel_reason_check,
  ADD CONSTRAINT agent_command_cancel_reason_check CHECK (cancel_reason IN
    ('user', 'agent_replaced', 'certificate_revoked', 'database_restored', 'agent_unenrolled', 'agent_uninstalled'));

-- Một dòng cho mỗi bản cài đã huỷ đăng ký.
CREATE TABLE agent_unenrollment (
  agent_id           uuid PRIMARY KEY REFERENCES agent, -- Mỗi bản cài chỉ huỷ được một lần.
  unenrolled_at      timestamptz NOT NULL, -- Giờ PostgreSQL trong giao dịch huỷ.
  reason             text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500), -- Một dòng do Administrator nhập.
  unenrolled_by      uuid NOT NULL, -- Người huỷ.
  unenrolled_by_name text NOT NULL, -- Tên đăng nhập lúc huỷ, để trang không phải hỏi Identity & Access.
  closed_requests    int NOT NULL CHECK (closed_requests >= 0) -- Số yêu cầu cài lại bị đóng theo.
);

-- Mỗi lần lấy mã là một dòng. Không có cột nào chứa mã hay phần xác thực của nó.
CREATE TABLE agent_uninstall_code (
  code_id        uuid PRIMARY KEY, -- Hai người lấy mã trong cùng một phút có cùng mã nhưng khác dòng.
  agent_id       uuid NOT NULL REFERENCES agent, -- Bản cài mà mã dùng được.
  issued_at      timestamptz NOT NULL, -- Giờ PostgreSQL.
  expires_at     timestamptz NOT NULL CHECK (date_trunc('minute', expires_at) = expires_at), -- Đúng giờ ghi trong mã, chẵn phút.
  secret_version bigint NOT NULL CHECK (secret_version > 0), -- Bí mật đã dùng; nhỏ hơn bí mật hiện tại là mã không còn dùng được.
  reason         text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500), -- Một dòng do Administrator nhập.
  issued_by      uuid NOT NULL, -- Người lấy mã.
  issued_by_name text NOT NULL, -- Tên đăng nhập lúc lấy mã.
  CHECK (expires_at > issued_at AND expires_at <= issued_at + interval '7 days 1 minute') -- Dài nhất 7 ngày, làm tròn lên phút.
);
-- Trang Máy đọc lần cấp mới nhất; bước đối chiếu mã tìm theo bản cài rồi so giờ hết hạn.
CREATE INDEX agent_uninstall_code_by_agent ON agent_uninstall_code (agent_id, issued_at DESC, code_id);

-- Bí mật mới đang chờ Agent nhận, tối đa một cho mỗi bản cài.
CREATE TABLE agent_secret_rotation (
  agent_id          uuid PRIMARY KEY REFERENCES agent, -- Bản cài được cấp lại.
  secret_version    bigint NOT NULL CHECK (secret_version > 1), -- Lớn hơn phiên bản hiện tại, không dùng lại số cũ (mục 6.2).
  secret_enc        bytea NOT NULL, -- Mã hoá như agent.uninstall_secret_enc.
  key_version       text NOT NULL, -- Khoá đã mã hoá secret_enc.
  reason            text NOT NULL CHECK (char_length(reason) BETWEEN 1 AND 500), -- Một dòng do Administrator nhập.
  requested_at      timestamptz NOT NULL, -- Giờ PostgreSQL.
  requested_by      uuid NOT NULL, -- Người yêu cầu.
  requested_by_name text NOT NULL -- Tên đăng nhập lúc yêu cầu.
);

-- Tin gỡ đầu tiên của mỗi bản cài. Khoá chính cũng là chỗ loại trùng.
CREATE TABLE agent_uninstall (
  agent_id        uuid PRIMARY KEY REFERENCES agent, -- Bản cài đã gỡ.
  received_at     timestamptz NOT NULL, -- Giờ server nhận bản ghi lần đầu.
  code_expires_at timestamptz, -- Giờ hết hạn của mã Agent nói đã dùng; NULL khi vắng hoặc vô lý.
  verdict         text NOT NULL CHECK (verdict IN ('valid', 'expired', 'voided', 'unknown', 'unverified')) -- Mục 5.3.
);

-- Mỗi lần khôi phục database là một dòng, để biết hồ sơ cấp mã có thể thiếu từ lúc nào.
CREATE TABLE agent_restore_mark (
  restored_at timestamptz PRIMARY KEY -- Lúc lệnh "command restored" chạy, khi dịch vụ còn dừng.
);

-- Danh sách Máy đã kết thúc tìm bản cài mới nhất của từng Máy.
CREATE INDEX agent_ended ON agent (machine_id) WHERE lifecycle IN ('unenrolled', 'uninstalled');

-- Hồ sơ huỷ, cấp mã, gỡ và khôi phục chỉ được thêm, runtime không sửa và không xoá được.
GRANT SELECT, INSERT ON agent_unenrollment, agent_uninstall_code, agent_uninstall, agent_restore_mark TO agent_management_runtime;
GRANT SELECT, INSERT, DELETE ON agent_secret_rotation TO agent_management_runtime;
GRANT UPDATE (uninstall_secret_version, uninstall_code_version, uninstall_codes_valid_from) ON agent TO agent_management_runtime;
GRANT UPDATE (uninstall_secret_offered_at) ON agent_session TO agent_management_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP INDEX agent_ended;
DROP TABLE agent_restore_mark, agent_uninstall, agent_secret_rotation, agent_uninstall_code, agent_unenrollment;
-- Ràng buộc cũ không biết hai lý do mới. Đổi sang lý do gần nhất: chứng chỉ của các bản cài này đúng là đã bị thu hồi.
UPDATE agent_command SET cancel_reason = 'certificate_revoked' WHERE cancel_reason IN ('agent_unenrolled', 'agent_uninstalled');
ALTER TABLE agent_command DROP CONSTRAINT agent_command_cancel_reason_check,
  ADD CONSTRAINT agent_command_cancel_reason_check CHECK (cancel_reason IN ('user', 'agent_replaced', 'certificate_revoked', 'database_restored'));
REVOKE UPDATE (uninstall_secret_version) ON agent FROM agent_management_runtime;
ALTER TABLE agent_session DROP COLUMN uninstall_secret_offered_at, DROP COLUMN uninstall_code_version;
ALTER TABLE agent DROP COLUMN uninstall_codes_valid_from, DROP COLUMN uninstall_code_version;
