-- +goose Up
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
REVOKE ALL ON audit_events FROM PUBLIC, agent_management_runtime;
GRANT INSERT ON audit_events TO agent_management_runtime;

-- Máy có định danh ổn định qua nhiều bản cài. GUID chỉ duy nhất sau xác minh.
CREATE TABLE machine (
  machine_id uuid PRIMARY KEY,
  guid_key text,
  identity_status text NOT NULL CHECK (identity_status IN ('verified', 'legacy_missing_guid', 'legacy_duplicate_guid')),
  CHECK ((guid_key IS NULL) = (identity_status = 'legacy_missing_guid')),
  CHECK (guid_key <> '')
);
CREATE UNIQUE INDEX machine_verified_guid ON machine (guid_key) WHERE identity_status = 'verified';
-- Tìm cả hồ sơ GUID trùng cần xác minh trước khi cấp cho bản cài mới.
CREATE INDEX machine_guid_lookup ON machine (guid_key) WHERE guid_key IS NOT NULL;

-- Mỗi Agent cũ giữ Máy riêng, kể cả khi nhiều bản cài khai cùng GUID.
-- Danh sách ký tự trống khớp unicode.IsSpace của strings.TrimSpace trong Go.
WITH legacy AS (
  SELECT agent_id, NULLIF(lower(btrim(machine_guid, U&'\0009\000A\000B\000C\000D\0020\0085\00A0\1680\2000\2001\2002\2003\2004\2005\2006\2007\2008\2009\200A\2028\2029\202F\205F\3000')), '') AS guid_key
  FROM agent
), classified AS (
  SELECT agent_id, guid_key, count(*) OVER (PARTITION BY guid_key) AS guid_count
  FROM legacy
)
INSERT INTO machine (machine_id, guid_key, identity_status)
SELECT agent_id, guid_key, CASE
  WHEN guid_key IS NULL THEN 'legacy_missing_guid'
  WHEN guid_count > 1 THEN 'legacy_duplicate_guid'
  ELSE 'verified'
END
FROM classified;

ALTER TABLE agent ADD COLUMN machine_id uuid REFERENCES machine;
UPDATE agent SET machine_id = agent_id;
ALTER TABLE agent ALTER COLUMN machine_id SET NOT NULL;
CREATE UNIQUE INDEX agent_one_current_per_machine ON agent (machine_id) WHERE lifecycle IN ('active', 'lost');
-- Phát lại tìm cả bản cài đã kết thúc, chi tiết Máy đọc được toàn bộ lịch sử.
CREATE INDEX agent_install_history ON agent (install_id, enrolled_at DESC, agent_id);
CREATE INDEX agent_machine_history ON agent (machine_id, enrolled_at DESC, agent_id);
-- Sau này khi duyệt thay thế, bản cũ phải rời chỉ mục Agent hiện hành trước.
ALTER TABLE agent ALTER CONSTRAINT agent_replaced_by_fkey DEFERRABLE;

-- Một cặp ciphertext và phiên bản để chọn đúng khoá ngoài PostgreSQL.
ALTER TABLE agent ADD COLUMN uninstall_secret_key_version text;
-- Phase 0 luôn để trống bí mật. Không ghi đè dữ liệu nếu triển khai từng
-- dùng cột này ngoài hợp đồng; migration báo lỗi để vận hành xác minh.
ALTER TABLE agent ADD CONSTRAINT agent_uninstall_secret_key_pair
  CHECK ((uninstall_secret_enc IS NULL) = (uninstall_secret_key_version IS NULL));

-- Cảnh báo phát sinh từ Agent Management, lưu chung giao dịch quyết định.
CREATE TABLE agent_alert_outbox (
  occurrence_id uuid PRIMARY KEY,             -- Giữ nguyên khi gửi bù sau restart.
  kind text NOT NULL,                         -- Loại cảnh báo do server chọn.
  machine_id uuid NOT NULL REFERENCES machine, -- Máy liên quan tới cảnh báo.
  agent_id uuid NOT NULL REFERENCES agent,     -- Agent liên quan tới cảnh báo.
  occurred_at timestamptz NOT NULL,             -- Giờ quyết định nghiệp vụ.
  published_at timestamptz                     -- Chỉ ghi sau khi Redpanda xác nhận.
);
CREATE INDEX agent_alert_outbox_pending ON agent_alert_outbox (occurred_at, occurrence_id)
  WHERE published_at IS NULL;

GRANT SELECT, INSERT ON machine, agent_alert_outbox TO agent_management_runtime;
GRANT UPDATE (published_at) ON agent_alert_outbox TO agent_management_runtime;

-- +goose Down
DROP TABLE agent_alert_outbox;
ALTER TABLE agent DROP CONSTRAINT agent_uninstall_secret_key_pair, DROP COLUMN uninstall_secret_key_version;
ALTER TABLE agent ALTER CONSTRAINT agent_replaced_by_fkey NOT DEFERRABLE;
DROP INDEX agent_machine_history;
DROP INDEX agent_install_history;
DROP INDEX agent_one_current_per_machine;
ALTER TABLE agent DROP COLUMN machine_id;
DROP TABLE machine;
DROP TABLE audit_events;
