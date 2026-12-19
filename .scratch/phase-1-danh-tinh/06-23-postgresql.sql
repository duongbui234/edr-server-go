-- Mẫu PostgreSQL 16 cho 06.23, chưa dùng làm migration.
-- Chạy trong database của từng service đã thu hồi CONNECT khỏi PUBLIC.
-- Biến psql migration_role và runtime_role nhận tên role của database.
-- Biến identity_access là true cho Identity & Access, false cho Agent Management.
-- Role migration sở hữu schema và bảng, role runtime không là thành viên của migration.
BEGIN;
SET LOCAL ROLE :"migration_role";

-- Bằng chứng TS-AUD-02. Service cấp UUID trước giao dịch để dùng lại khi phục hồi.
CREATE TABLE audit_events (
  id           uuid PRIMARY KEY,                 -- UUID bằng chứng của đúng một lần thao tác.
  occurred_at  timestamptz(0) NOT NULL,           -- Giờ quyết định theo server, tới giây.
  service      text NOT NULL,                     -- Service sở hữu dữ liệu và ghi bằng chứng.
  event_type   text NOT NULL,                     -- Loại sự kiện thuộc danh sách của thư viện ghi.
  actor_type   text NOT NULL CHECK (actor_type IN ('user', 'operator', 'system', 'agent', 'anonymous')),
  actor_id     text,                              -- ID đã xác thực; để trống khi chưa xác thực.
  actor_ip     inet,                              -- IP quan sát từ kết nối tin cậy.
  agent_id     uuid,                              -- Danh tính Agent đã xác thực khi Agent là bên gọi.
  action       text NOT NULL,                     -- Hành động đã đăng ký trên server.
  object_type  text NOT NULL,                     -- Loại đối tượng nghiệp vụ.
  object_id    text,                              -- ID đối tượng nếu đã xác định.
  outcome      text NOT NULL CHECK (outcome IN ('success', 'failure')),
  reason_code  text,                              -- Mã lý do từ chối hoặc lỗi, không dùng thông báo lỗi thô.
  operation_reason text,                          -- Lý do quản trị đã kiểm theo tập giá trị cho phép.
  request_id   uuid NOT NULL,                     -- ID server cấp cho lần gọi tương ứng.
  CHECK ((actor_type = 'anonymous') = (actor_id IS NULL)),
  CHECK ((actor_type = 'agent') = (agent_id IS NOT NULL)),
  CHECK ((outcome = 'failure') = (reason_code IS NOT NULL))
);

-- Runtime chỉ thêm bằng chứng. Không cấp SELECT, ACL cho sequence hay quyền sở hữu.
REVOKE ALL ON audit_events FROM PUBLIC, :"runtime_role";
GRANT INSERT ON audit_events TO :"runtime_role";

\if :identity_access
-- Một hàng cho cấu hình, cờ khởi tạo bền và khoá tuần tự hóa bảo vệ Administrator cuối cùng.
CREATE TABLE iam_security_policy (
  singleton                     boolean PRIMARY KEY DEFAULT true CHECK (singleton),
  version                       bigint NOT NULL DEFAULT 1 CHECK (version >= 1),
  initialized_at                timestamptz,       -- Đặt cùng lần tạo Administrator đầu tiên.
  min_password_length           integer NOT NULL DEFAULT 12 CHECK (min_password_length BETWEEN 12 AND 64),
  require_uppercase             boolean NOT NULL DEFAULT false,
  require_lowercase             boolean NOT NULL DEFAULT false,
  require_digit                 boolean NOT NULL DEFAULT false,
  require_special_character     boolean NOT NULL DEFAULT false,
  max_password_age_days         integer NOT NULL DEFAULT 0 CHECK (max_password_age_days >= 0),
  password_history_count        integer NOT NULL DEFAULT 0 CHECK (password_history_count >= 0),
  failed_login_limit            integer NOT NULL DEFAULT 5 CHECK (failed_login_limit > 0),
  temporary_lock_seconds        integer NOT NULL DEFAULT 900 CHECK (temporary_lock_seconds > 0),
  max_concurrent_sessions       integer NOT NULL DEFAULT 3 CHECK (max_concurrent_sessions > 0),
  idle_timeout_seconds          integer NOT NULL DEFAULT 1800 CHECK (idle_timeout_seconds > 0),
  absolute_timeout_seconds      integer NOT NULL DEFAULT 43200 CHECK (absolute_timeout_seconds > 0),
  allowed_admin_cidrs           cidr[] NOT NULL CHECK (
    cardinality(allowed_admin_cidrs) > 0 AND array_position(allowed_admin_cidrs, NULL) IS NULL
  )                                                -- Nhập CIDR do người triển khai chỉ định.
);

CREATE TABLE iam_users (
  id                   uuid PRIMARY KEY,           -- ID cố định cả khi xoá mềm.
  username             text NOT NULL UNIQUE CHECK (length(username) BETWEEN 1 AND 128),
  role                 text NOT NULL CHECK (role IN ('administrator', 'soc_analyst', 'read_only')),
  password_hash        text NOT NULL,               -- Chuỗi Argon2id chứa tham số và salt.
  password_changed_at  timestamptz NOT NULL,        -- Mốc so với tuổi mật khẩu.
  must_change_password boolean NOT NULL,            -- Phiên sau đăng nhập chỉ được đổi mật khẩu nếu true.
  credential_version   bigint NOT NULL DEFAULT 1 CHECK (credential_version >= 1),
  failed_logins        integer NOT NULL DEFAULT 0 CHECK (failed_logins >= 0),
  locked_until         timestamptz,                 -- Khoá tạm do sai mật khẩu.
  manually_locked      boolean NOT NULL DEFAULT false,
  created_at           timestamptz NOT NULL,
  deleted_at           timestamptz                  -- Giữ hàng để đối chiếu kiểm toán.
);

CREATE TABLE iam_password_history (
  user_id            uuid NOT NULL REFERENCES iam_users(id),
  credential_version bigint NOT NULL,               -- Thế hệ hash đã được thay thế.
  password_hash      text NOT NULL,                 -- Dùng để kiểm lịch sử theo chính sách.
  PRIMARY KEY (user_id, credential_version)
);

CREATE TABLE iam_sessions (
  token_digest          bytea PRIMARY KEY CHECK (octet_length(token_digest) = 32),
  user_id               uuid NOT NULL REFERENCES iam_users(id),
  credential_version    bigint NOT NULL CHECK (credential_version >= 1),
  csrf_token            bytea NOT NULL CHECK (octet_length(csrf_token) = 32),
  ip                    inet NOT NULL,              -- Địa chỉ IP tại lần Login đã qua chính sách.
  restricted            boolean NOT NULL,           -- Phiên do mật khẩu tạm hoặc hết hạn.
  created_at            timestamptz NOT NULL,
  last_active_at        timestamptz NOT NULL,
  idle_deadline         timestamptz NOT NULL,
  absolute_deadline     timestamptz NOT NULL,
  ended_at              timestamptz,                 -- Đặt một lần khi hết hạn hoặc bị vô hiệu.
  end_reason            text,                        -- Mã lý do kết thúc phiên do server quyết định.
  CHECK (last_active_at >= created_at),
  CHECK (idle_deadline >= last_active_at AND absolute_deadline >= created_at),
  CHECK ((ended_at IS NULL) = (end_reason IS NULL))
);

-- Đếm các phiên còn hiệu lực theo tài khoản và hai mốc hạn trong giao dịch Login.
CREATE INDEX iam_sessions_open_by_user ON iam_sessions (user_id) WHERE ended_at IS NULL;

CREATE TABLE iam_alert_outbox (
  occurrence_id uuid PRIMARY KEY,                   -- Dùng lại khi gửi bù cùng lần khoá.
  user_id       uuid NOT NULL REFERENCES iam_users(id),
  kind          text NOT NULL CHECK (kind = 'account_temporarily_locked'),
  occurred_at   timestamptz NOT NULL,
  locked_until  timestamptz NOT NULL CHECK (locked_until > occurred_at),
  published_at  timestamptz                         -- Chỉ đặt sau khi nhận xác nhận từ Redpanda.
);

-- Bước chuẩn bị dữ liệu của migration tạo hàng cấu hình với CIDR lab.
GRANT SELECT, UPDATE ON iam_security_policy TO :"runtime_role";
GRANT SELECT, INSERT, UPDATE ON iam_users, iam_sessions, iam_alert_outbox TO :"runtime_role";
GRANT SELECT, INSERT, DELETE ON iam_password_history TO :"runtime_role";
\else
-- Bằng chứng Agent Management lưu cùng hàng thu hồi trong giao dịch nghiệp vụ.
CREATE TABLE emergency_revocation_evidence (
  audit_id        uuid PRIMARY KEY,                 -- Cùng ID dùng ở đường audit bình thường và phục hồi.
  request_id      uuid NOT NULL,
  occurred_at     timestamptz(0) NOT NULL,
  user_id         uuid NOT NULL,                    -- Administrator đã qua Check.
  actor_ip        inet NOT NULL,
  machine_id      uuid NOT NULL,
  agent_id        uuid NOT NULL,                    -- Bản cài sở hữu chứng chỉ.
  cert_serial_hex text NOT NULL CHECK (cert_serial_hex ~ '^[0-9a-f]+$'),
  reason_code     text NOT NULL CHECK (reason_code IN (
    'suspected_key_exposure', 'confirmed_key_exposure', 'other_security_incident'
  )),
  outcome         text NOT NULL DEFAULT 'success' CHECK (outcome = 'success'),
  restored_at     timestamptz                       -- Chỉ cập nhật cùng lần bổ sung audit.
);

-- Worker runtime được đọc bằng chứng và đánh dấu phục hồi. Các trường bằng chứng bất biến.
GRANT SELECT, INSERT ON emergency_revocation_evidence TO :"runtime_role";
GRANT UPDATE (restored_at) ON emergency_revocation_evidence TO :"runtime_role";
\endif
COMMIT;
