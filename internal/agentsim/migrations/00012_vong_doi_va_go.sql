-- Vòng đời của bản cài và việc gỡ bằng mã (LLD 9.7; ticket 35–39 Phase 4): giữ nhiều bí mật mã gỡ, nhớ bản cài đã kết
-- thúc, đăng ký lại mà chưa bỏ danh tính cũ, đếm số lần gõ sai mã và nhớ việc gỡ đang làm dở.
-- +goose Up

-- Dựng lại identity: bản cài đã kết thúc không còn khoá, và bản cài mới nằm cạnh bản cũ cho tới khi có chứng chỉ.
CREATE TABLE identity_new (
  id            INTEGER PRIMARY KEY CHECK (id IN (1, 2)), -- 1: bản cài hiện tại. 2: bản cài mới đang xin đăng ký.
  install_id    TEXT NOT NULL, -- Sinh một lần cho mỗi bản cài, giữ qua các lần thử Enroll (06.11 bước 1).
  machine_guid  TEXT NOT NULL, -- GUID của Máy; bản cài sau trên cùng Máy dùng lại đúng số này.
  private_key   BLOB, -- Khoá riêng ECDSA P-384, DER PKCS#8. NULL khi bản cài đã kết thúc.
  agent_id      TEXT, -- NULL khi chưa đăng ký xong. Giữ lại sau khi kết thúc: mã gỡ gắn với nó.
  certificate   BLOB, -- Chứng chỉ DER; NULL khi chưa đăng ký xong hoặc đã kết thúc.
  enrolled_at   TEXT, -- Giờ Máy lúc lưu chứng chỉ, RFC 3339.
  stale_retried INTEGER NOT NULL DEFAULT 0 CHECK (stale_retried IN (0, 1)), -- 1: bản cài này sinh ra do nhận APPROVAL_STALE, nên không tự đăng ký lại lần nữa.
  ended_at      TEXT, -- Giờ Máy lúc nghe bản cài đã kết thúc; khác NULL thì Agent không bao giờ nối lại bằng bản cài này.
  ended_reason  INTEGER NOT NULL DEFAULT 0, -- Số của CloseReason đã nghe: 3 CERT_REVOKED, 4 UNENROLLED; 0 khi chưa kết thúc.
  -- Đang dùng: có khoá, agent_id và chứng chỉ có cùng lúc. Đã kết thúc: còn agent_id, không còn khoá và chứng chỉ.
  CHECK (CASE WHEN ended_at IS NULL
    THEN private_key IS NOT NULL AND (agent_id IS NULL) = (certificate IS NULL) AND ended_reason = 0
    ELSE private_key IS NULL AND certificate IS NULL AND agent_id IS NOT NULL AND ended_reason IN (3, 4) END)
);
-- Bản trước chỉ ghi revoked_at mà còn để lại khoá: từ bản này thu hồi cũng dọn khoá (mục 3.3).
INSERT INTO identity_new (id, install_id, machine_guid, private_key, agent_id, certificate, enrolled_at, ended_at, ended_reason)
  SELECT id, install_id, machine_guid, CASE WHEN ended THEN NULL ELSE private_key END, agent_id,
         CASE WHEN ended THEN NULL ELSE certificate END, enrolled_at, CASE WHEN ended THEN revoked_at END, CASE WHEN ended THEN 3 ELSE 0 END
  FROM (SELECT *, revoked_at IS NOT NULL AND agent_id IS NOT NULL AS ended FROM identity);

-- Các bí mật mã gỡ đang giữ. Bình thường một hoặc hai dòng cho một bản cài: cấp lại thì cái cũ còn tới khi server nói đã
-- dùng cái mới (mục 6.1).
CREATE TABLE uninstall_secret (
  agent_id TEXT NOT NULL, -- Bản cài mà bí mật thuộc về; bí mật của bản cài cũ ở lại tới khi bản cài mới có bí mật (mục 3.4).
  version  INTEGER NOT NULL CHECK (version > 0), -- Số server đặt, chỉ tăng.
  secret   BLOB NOT NULL CHECK (length(secret) = 32), -- Dạng rõ. Agent thật giữ ở vùng chỉ hệ điều hành đọc được.
  PRIMARY KEY (agent_id, version)
);
INSERT INTO uninstall_secret (agent_id, version, secret)
  SELECT agent_id, uninstall_secret_version, uninstall_secret FROM identity WHERE uninstall_secret IS NOT NULL AND agent_id IS NOT NULL;

-- Bản cài đã bị thu hồi ở bản trước còn hàng đợi và sổ lệnh: xoá nốt như mục 3.3.
DELETE FROM queue_record WHERE EXISTS (SELECT 1 FROM identity_new WHERE ended_at IS NOT NULL);
DELETE FROM queue_gap WHERE EXISTS (SELECT 1 FROM identity_new WHERE ended_at IS NOT NULL);
DELETE FROM stream_progress WHERE EXISTS (SELECT 1 FROM identity_new WHERE ended_at IS NOT NULL);
DELETE FROM queue WHERE EXISTS (SELECT 1 FROM identity_new WHERE ended_at IS NOT NULL);
DELETE FROM owed_record WHERE EXISTS (SELECT 1 FROM identity_new WHERE ended_at IS NOT NULL);
DELETE FROM command WHERE EXISTS (SELECT 1 FROM identity_new WHERE ended_at IS NOT NULL);

DROP TABLE identity;
ALTER TABLE identity_new RENAME TO identity;

-- Số lần gõ sai mã gỡ liên tiếp, đúng một dòng. Ghi trước khi so mã, nên tắt Agent giữa chừng không được thêm lượt thử.
CREATE TABLE uninstall_attempt (
  id       INTEGER PRIMARY KEY CHECK (id = 1),
  failures INTEGER NOT NULL CHECK (failures BETWEEN 0 AND 5), -- 5 là đang bị khoá. Hết khoá thì về 0.
  lock_seq INTEGER NOT NULL DEFAULT 0 -- Số thứ tự của lần khoá gần nhất, chỉ tăng: tiến trình nào đo xong 15 phút thì chỉ mở được đúng lần khoá nó đã thấy.
);
INSERT INTO uninstall_attempt (id, failures) VALUES (1, 0);

-- Dấu "đang gỡ", tối đa một dòng. Có dòng này thì mọi lần khởi động chỉ làm một việc: gỡ tiếp (mục 5.1).
CREATE TABLE uninstall (
  id                 INTEGER PRIMARY KEY CHECK (id = 1),
  agent_id           TEXT NOT NULL, -- Bản cài đang bị gỡ, để in kết quả sau khi danh tính đã xoá.
  code_expires_at_ms INTEGER NOT NULL, -- Giờ hết hạn ghi trong mã vừa dùng, mili giây Unix. Mã không được lưu.
  event_seq          INTEGER NOT NULL DEFAULT 0, -- Số của tin gỡ trên luồng SCAN; 0 khi chưa xếp.
  outcome            TEXT NOT NULL DEFAULT '' -- Việc báo server kết thúc thế nào (UninstallOutcome); rỗng khi còn phải báo.
);

-- Lệnh session đang chạy trên tệp này, tối đa một dòng. Lệnh uninstall chờ dòng này mất rồi mới gỡ. Tiến trình bị giết
-- thì dòng còn lại, nên bên chờ luôn có hạn.
CREATE TABLE session_holder (
  id    INTEGER PRIMARY KEY CHECK (id = 1),
  token TEXT NOT NULL -- UUID của lần chạy, để lần chạy trước dừng muộn không xoá dấu của lần sau.
);

-- +goose Down
DROP TABLE session_holder;
DROP TABLE uninstall;
DROP TABLE uninstall_attempt;
CREATE TABLE identity_old (
  id            INTEGER PRIMARY KEY CHECK (id = 1),
  install_id    TEXT NOT NULL,
  machine_guid  TEXT NOT NULL,
  private_key   BLOB NOT NULL,
  agent_id      TEXT,
  certificate   BLOB,
  enrolled_at   TEXT,
  revoked_at    TEXT,
  uninstall_secret_version INTEGER,
  uninstall_secret BLOB
    CHECK ((uninstall_secret IS NULL AND uninstall_secret_version IS NULL) OR
           (uninstall_secret IS NOT NULL AND length(uninstall_secret) = 32 AND uninstall_secret_version IS NOT NULL AND uninstall_secret_version > 0)),
  CHECK ((agent_id IS NULL) = (certificate IS NULL))
);
-- Bản cũ không biểu diễn được bản cài đã kết thúc mà không còn khoá: bỏ dòng đó, Máy phải cài lại từ đầu.
INSERT INTO identity_old (id, install_id, machine_guid, private_key, agent_id, certificate, enrolled_at, uninstall_secret_version, uninstall_secret)
  SELECT i.id, i.install_id, i.machine_guid, i.private_key, i.agent_id, i.certificate, i.enrolled_at, s.version, s.secret
  FROM identity i LEFT JOIN uninstall_secret s ON s.agent_id = i.agent_id
    AND s.version = (SELECT max(version) FROM uninstall_secret WHERE agent_id = i.agent_id)
  WHERE i.id = 1 AND i.ended_at IS NULL;
DROP TABLE identity;
ALTER TABLE identity_old RENAME TO identity;
DROP TABLE uninstall_secret;
