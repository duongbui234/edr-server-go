-- Quy tắc email và hàng chờ giao sang Integration Service (LLD 06.19 mục 18; ticket 13 của Phase 5; người dùng,
-- 28/12/2026). Chỉ thêm bảng, không sửa bảng đang có dữ liệu. email_rule, email_match và email_recheck phục vụ xét quy tắc
-- ngay trong giao dịch nhận cảnh báo (Đ14, Đ17); group_node và group_sync là bản chép cây nhóm của quy tắc theo nhóm
-- (ticket 14 mới ghi vào); email_link theo dõi hai đường gọi để báo khi hỏng (Đ18).

-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Khoá ngoại tới alert chặn ghi trong chốc lát; chờ lâu hơn thì migration dừng, chạy lại sau.

-- Bộ đếm phiên bản của toàn bộ quy tắc, đúng một dòng. Chỉ database này đọc nó; bên gửi không so phiên bản (Đ32).
CREATE TABLE email_rules_state (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1), -- Một dòng duy nhất; CHECK chặn dòng thứ hai.
  version bigint NOT NULL DEFAULT 0, -- Tăng trong giao dịch của mỗi lần tạo, sửa, xoá quy tắc (Q34); khoá dòng này cũng xếp hàng các lần lưu.
  delivered_version bigint NOT NULL DEFAULT 0 -- version của ảnh quy tắc gần nhất bên gửi đã nhận; khác version là còn thay đổi chưa tới.
);
INSERT INTO email_rules_state (id) VALUES (1); -- Dòng duy nhất có sẵn: service chỉ SELECT và UPDATE nó.

-- Quy tắc email. Xoá là đánh dấu deleted_at: dòng đã khớp và lịch sử gửi còn trỏ tới rule_id.
CREATE TABLE email_rule (
  rule_id uuid PRIMARY KEY, -- Do Alert Management sinh; Integration Service dùng nó để loại trùng.
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100), -- Tên hiện trên trang và trong thư.
  min_severity smallint NOT NULL CHECK (min_severity BETWEEN 2 AND 5), -- Mức tối thiểu của cảnh báo; 5 là Nghiêm trọng.
  group_id uuid, -- Nhóm áp dụng, gồm nhóm con; NULL: "Mọi nhóm", gồm cả cảnh báo không gắn Máy.
  sources text[] NOT NULL -- Nguồn cảnh báo được lấy (Đ16).
    CHECK (cardinality(sources) BETWEEN 1 AND 4 AND sources <@ ARRAY['rule', 'ioc', 'endpoint', 'system']),
  recipients text[] NOT NULL CHECK (cardinality(recipients) BETWEEN 1 AND 20), -- Địa chỉ chữ thường, đã kiểm ở dịch vụ (Q8).
  digest_minutes smallint NOT NULL CHECK (digest_minutes BETWEEN 1 AND 5), -- Độ dài cửa sổ gom (Q7).
  enabled boolean NOT NULL, -- false: không xét; email đã xếp vẫn gửi.
  revision bigint NOT NULL CHECK (revision >= 1), -- Tăng mỗi lần lưu; người lưu dựa trên bản cũ bị từ chối.
  effective_version bigint NOT NULL, -- version lúc điều kiện khớp đổi lần cuối (tạo, bật, đổi mức, nhóm, nguồn); xét lại dùng nó (Q34).
  created_at timestamptz NOT NULL, -- Giờ tạo.
  updated_at timestamptz NOT NULL, -- Giờ lưu gần nhất, chỉ để hiển thị.
  updated_by uuid NOT NULL, -- Administrator lưu gần nhất.
  deleted_at timestamptz, -- NULL: đang dùng.
  group_gone_at timestamptz, -- Lúc thấy nhóm của quy tắc không còn (Đ15); NULL: nhóm còn.
  notice_pending boolean NOT NULL DEFAULT false -- true: email báo nhóm không còn chưa được Integration Service nhận.
);
CREATE UNIQUE INDEX email_rule_name ON email_rule (lower(name)) WHERE deleted_at IS NULL; -- Đ16: tên không trùng, không phân biệt hoa thường.

-- Cảnh báo đã khớp quy tắc, một dòng cho mỗi cặp. Cũng là hàng chờ giao sang Integration Service (Đ14).
-- Việc "đã gửi email cho cặp này chưa" (Q6) do Integration Service quyết; dòng ở đây chỉ nói đã hỏi nó.
CREATE TABLE email_match (
  rule_id uuid NOT NULL REFERENCES email_rule, -- Quy tắc đã khớp.
  alert_id bytea NOT NULL REFERENCES alert ON DELETE CASCADE, -- Cảnh báo; bị xoá theo hạn lưu thì dòng này đi theo.
  matched_at timestamptz NOT NULL, -- Lúc khớp gần nhất theo đồng hồ service; tuổi gửi kèm và hạn 7 ngày tính từ đây.
  detection_name text NOT NULL CHECK (length(detection_name) BETWEEN 1 AND 200), -- Tên luật phát hiện, không phải tiêu đề cảnh báo (Q9).
  severity_id smallint NOT NULL CHECK (severity_id BETWEEN 2 AND 5), -- Mức của cảnh báo; tăng theo bản tin sau.
  machine_count integer NOT NULL CHECK (machine_count >= 0), -- Số bản cài trong cảnh báo lúc khớp.
  hostnames text[] NOT NULL CHECK (cardinality(hostnames) <= 10), -- Tên tối đa 10 Máy, Máy của bản tin làm khớp đứng trước.
  group_ids uuid[] NOT NULL CHECK (cardinality(group_ids) <= 10), -- Nhóm của các Máy trên; tên đổi ra lúc giao.
  event_count bigint NOT NULL CHECK (event_count >= 0), -- "Số lần" lúc khớp.
  first_seen_at timestamptz NOT NULL, -- Giờ phát sinh đầu, theo đồng hồ của Máy.
  last_seen_at timestamptz NOT NULL, -- Giờ phát sinh cuối lúc khớp.
  topic_at timestamptz, -- Giờ broker nhận bản tin làm khớp (topic alert dùng LogAppendTime), để đo độ trễ; NULL: bản tin không qua topic.
  closed boolean NOT NULL, -- Cảnh báo đang đóng: email gom bỏ nó ra (Q36).
  too_old boolean NOT NULL, -- Bản tin tạo quá 24 giờ trước: chỉ ghi lịch sử, không gửi (Q35).
  delivery text NOT NULL DEFAULT 'pending' -- pending: chờ giao; delivered: đã nhận; rejected: bên nhận từ chối hẳn; expired: chờ quá 7 ngày.
    CHECK (delivery IN ('pending', 'delivered', 'rejected', 'expired')),
  dirty boolean NOT NULL DEFAULT false, -- true: closed hay severity_id đổi và Integration Service chưa nhận đổi đó.
  change_seq bigint NOT NULL DEFAULT 0, -- Tăng mỗi lần đổi closed hay severity_id; để xác nhận cập nhật không xoá đổi mới hơn.
  reopened boolean NOT NULL DEFAULT false, -- true: cảnh báo vừa được mở lại; bản tin kế tiếp hỏi lại Integration Service (Đ33).
  queued_at timestamptz NOT NULL, -- Lần gần nhất vào pending; tính "chờ bao lâu", kể cả sau đối soát.
  redelivery boolean NOT NULL DEFAULT false, -- true: đối soát thấy bên nhận không có; email đó có thể trùng.
  failed_at timestamptz, -- Lần gần nhất lỗi vĩnh viễn khi đi một mình; xếp sau các dòng chưa lỗi. NULL: chưa lỗi.
  PRIMARY KEY (rule_id, alert_id) -- Một cặp chỉ có một dòng, nên bản tin tới lại không xếp email thứ hai.
);
CREATE INDEX email_match_alert ON email_match (alert_id); -- Đổi trạng thái, tăng mức, xoá theo cảnh báo.
CREATE INDEX email_match_pending ON email_match (failed_at NULLS FIRST, severity_id DESC, matched_at)
  WHERE delivery = 'pending'; -- Chưa lỗi trước, rồi mức cao, cũ trước.
CREATE INDEX email_match_dirty ON email_match (failed_at NULLS FIRST, severity_id DESC, matched_at)
  WHERE dirty AND delivery = 'delivered'; -- Cập nhật cần gửi.
CREATE INDEX email_match_recent ON email_match (matched_at, rule_id, alert_id) WHERE delivery = 'delivered'; -- Đối soát theo trang.
CREATE INDEX email_match_undelivered ON email_match (matched_at) WHERE delivery IN ('rejected', 'expired'); -- Số đếm trên trang quy tắc.

CREATE SEQUENCE email_recheck_seq; -- Thứ tự đến, thay cho giờ: đồng hồ PostgreSQL bị chỉnh lùi không làm dòng nào bị bỏ sót.

-- Cảnh báo phải xét lại sau lần đồng bộ cây nhóm kế tiếp, hoặc vì lần xét đầu lỗi (Đ13, Đ17).
-- Một dòng cho mỗi cảnh báo và không dòng nào sống quá 24 giờ, nên cây không đồng bộ được lâu cũng không làm bảng phình.
CREATE TABLE email_recheck (
  alert_id bytea PRIMARY KEY REFERENCES alert ON DELETE CASCADE, -- Cảnh báo; bản tin sau của nó dồn vào dòng này.
  agent_ids uuid[] NOT NULL CHECK (cardinality(agent_ids) <= 1000), -- Máy của các bản tin, để đặt tên chúng lên đầu.
  group_ids uuid[] NOT NULL CHECK (cardinality(group_ids) <= 1000), -- Nhóm của các Máy đó lúc nhận sự kiện.
  detection_name text NOT NULL CHECK (length(detection_name) BETWEEN 1 AND 200), -- Như cột cùng tên của email_match.
  too_old boolean NOT NULL, -- true: mọi bản tin đã dồn vào đều tạo quá 24 giờ trước lúc nhận (Q35). Xét lại không so giờ lần nữa.
  topic_at timestamptz, -- Giờ broker nhận bản tin mới nhất.
  rules_version bigint NOT NULL, -- version quy tắc lúc nhận bản tin mới nhất; quy tắc đặt sau đó không áp (Q34).
  from_error boolean NOT NULL, -- true: lần xét đầu lỗi và quy tắc "Mọi nhóm" chưa được xét; không cần chờ cây.
  first_seq bigint NOT NULL DEFAULT nextval('email_recheck_seq'), -- Thứ tự của bản tin đầu; xét khi cây mới hơn nó.
  last_seq bigint NOT NULL DEFAULT nextval('email_recheck_seq'), -- Thứ tự của bản tin mới nhất; còn mới hơn cây thì giữ dòng.
  received_at timestamptz NOT NULL, -- Lúc nhận bản tin đầu theo đồng hồ service; quá 24 giờ thì xét lần cuối rồi xoá.
  attempts smallint NOT NULL DEFAULT 0, -- Số lần xét lại bị lỗi.
  next_try_at timestamptz -- Sau lỗi: sớm nhất được xét lại; NULL: ngay vòng tới.
);

-- Bản chép cây nhóm của Agent Management (Đ13). Không xoá dòng: sự kiện cũ còn mang nhóm đã xoá.
CREATE TABLE group_node (
  group_id uuid PRIMARY KEY, -- ID nhóm.
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 200), -- Tên để ghi trong thư.
  parent_id uuid, -- Nhóm cha; NULL ở nhóm gốc. Nhóm đã xoá giữ cha cuối cùng.
  deleted boolean NOT NULL, -- true: đã xoá ở Agent Management.
  missing boolean NOT NULL DEFAULT false -- true: không còn trong cây Agent Management trả về, ví dụ sau khi nó khôi phục về bản cũ.
);

-- Lần đồng bộ gần nhất, đúng một dòng.
CREATE TABLE group_sync (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1), -- Một dòng duy nhất.
  fingerprint text NOT NULL DEFAULT '', -- Dấu của cây đã chép; gửi lại để Agent Management khỏi trả khi không đổi.
  synced_at timestamptz -- Lần gần nhất hỏi được; NULL khi chưa lần nào.
);
INSERT INTO group_sync (id) VALUES (1); -- Dòng duy nhất có sẵn.

-- Tình trạng hai đường gọi của phần email, để báo khi hỏng (Đ18).
CREATE TABLE email_link (
  peer text PRIMARY KEY CHECK (peer IN ('integration-service', 'agent-management')), -- Dịch vụ được gọi.
  failing_since timestamptz, -- Lần gọi hỏng đầu tiên chưa được lần thành công nào xoá; NULL: đang khoẻ.
  healthy_since timestamptz, -- Khoẻ liền từ lúc nào.
  alerted boolean NOT NULL DEFAULT false -- true: đã tạo cảnh báo hệ thống cho đợt hỏng này.
);
INSERT INTO email_link (peer) VALUES ('integration-service'), ('agent-management'); -- Hai dòng có sẵn: service chỉ UPDATE.

GRANT SELECT, UPDATE ON email_rules_state, group_sync, email_link TO alert_management_runtime; -- Dòng đã có sẵn từ migration.
GRANT SELECT, INSERT, UPDATE ON email_rule, email_match, group_node TO alert_management_runtime; -- Không xoá: xoá quy tắc là đánh dấu.
GRANT SELECT, INSERT, UPDATE, DELETE ON email_recheck TO alert_management_runtime; -- UPDATE để khoá và dồn dòng.
GRANT USAGE ON SEQUENCE email_recheck_seq TO alert_management_runtime; -- Cho DEFAULT nextval khi chèn.

-- +goose Down
-- Chỉ dùng khi phát triển. Không chạy để lùi phiên bản ở môi trường đang chạy: xoá email_match là mất dấu đã hỏi bên gửi
-- (06.19 mục 25). DROP TABLE gỡ luôn quyền đã GRANT, nên không cần REVOKE riêng.
DROP TABLE email_link;
DROP TABLE group_sync;
DROP TABLE group_node;
DROP TABLE email_recheck;
DROP TABLE email_match;
DROP TABLE email_rule;
DROP TABLE email_rules_state;
DROP SEQUENCE email_recheck_seq;
