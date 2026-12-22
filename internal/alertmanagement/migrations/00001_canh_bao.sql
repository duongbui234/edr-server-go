-- +goose Up
-- Kho cảnh báo của Alert Management theo LLD 06.19 mục 4 (đã duyệt 22/12/2026).
-- Database edr_alert_management chỉ dịch vụ này đọc và ghi (ADR 0002).

-- Cảnh báo: một dòng cho mỗi alert_id. Phần đếm do bản tin cập nhật, phần trạng thái do SOC cập nhật.
CREATE TABLE alert (
  alert_id bytea PRIMARY KEY CHECK (octet_length(alert_id) = 32), -- SHA-256 do bên phát tính từ luật, thực thể và đầu cửa sổ gộp.
  source text NOT NULL CHECK (source IN ('rule', 'ioc', 'endpoint', 'system')), -- Bộ lọc "nguồn": luật, IoC, cảnh báo tại máy, hệ thống.
  rule_id uuid NOT NULL, -- Luật sinh ra cảnh báo. Không có khoá ngoại vì luật nằm ở database của Detection engine.
  rule_version integer NOT NULL CHECK (rule_version > 0), -- Phiên bản cao nhất đã góp vào cảnh báo.
  title text NOT NULL CHECK (length(title) BETWEEN 1 AND 200), -- Tên luật, theo rule_version.
  description text NOT NULL CHECK (length(description) <= 2000), -- Mô tả luật cho người xử lý. Chép vào đây để luật bị xoá vẫn đọc được.
  attack text[] NOT NULL, -- Mã kỹ thuật MITRE ATT&CK, ví dụ T1110.
  severity_id smallint NOT NULL CHECK (severity_id BETWEEN 2 AND 5), -- Mức cao nhất đã thấy: 2 thấp, 3 trung bình, 4 cao, 5 nghiêm trọng.
  risk_score smallint NOT NULL CHECK (risk_score BETWEEN 0 AND 100), -- Điểm cao nhất đã thấy (TS-ALT-03).
  entity_fields text[] NOT NULL, -- Trường dùng để gộp, ví dụ {src_endpoint.ip}.
  entity_value text NOT NULL CHECK (length(entity_value) <= 1024), -- Giá trị của các trường đó.
  event_count bigint NOT NULL CHECK (event_count >= 0), -- Tổng count của mọi bản tin khác nhau. Bằng 0 khi mới chỉ nhận bản tin báo tấn công còn tiếp diễn.
  message_count bigint NOT NULL CHECK (message_count > 0), -- Số bản tin đã cộng. Bằng 1 nghĩa là cảnh báo vừa được tạo.
  partial boolean NOT NULL, -- true: số lần thật có thể lớn hơn. Đã true thì giữ true.
  first_seen_at timestamptz NOT NULL, -- Giờ phát sinh sớm nhất, theo đồng hồ của Máy.
  last_seen_at timestamptz NOT NULL, -- Giờ phát sinh muộn nhất, theo đồng hồ của Máy.
  created_at timestamptz NOT NULL, -- Giờ nhận bản tin đầu, theo đồng hồ PostgreSQL.
  last_received_at timestamptz NOT NULL, -- Giờ nhận bản tin gần nhất, theo đồng hồ PostgreSQL. Dùng để sắp danh sách và tính hạn lưu.
  status text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'in_progress', 'resolved', 'false_positive')), -- Mới, Đang xử lý, Đã xử lý, Cảnh báo sai.
  status_seq bigint NOT NULL DEFAULT 1 CHECK (status_seq > 0), -- Chỉ tăng khi đổi trạng thái. Bản tin mới không đụng tới, nên người đang xử lý không bị báo xung đột oan.
  status_changed_at timestamptz, -- NULL: chưa ai xử lý.
  events_at_close bigint, -- event_count lúc đóng, để hiện "còn N lần sau khi đóng".
  messages_at_close bigint, -- message_count lúc đóng. Bản tin count = 0 không làm event_count tăng, nên phải nhớ cả số này.
  CHECK (first_seen_at <= last_seen_at),
  CHECK ((status IN ('resolved', 'false_positive')) = (events_at_close IS NOT NULL)),
  CHECK ((events_at_close IS NULL) = (messages_at_close IS NULL)),
  CHECK ((status_seq = 1) = (status_changed_at IS NULL))
);
CREATE INDEX alert_newest ON alert (last_received_at DESC, alert_id DESC); -- Danh sách mới nhất trước, và việc xoá theo hạn lưu.
CREATE INDEX alert_open ON alert (last_received_at DESC, alert_id DESC) WHERE status IN ('new', 'in_progress'); -- Danh sách mặc định của console: chỉ cảnh báo chưa đóng.
CREATE INDEX alert_still_active ON alert (last_received_at DESC, alert_id DESC) WHERE status = 'resolved' AND message_count > messages_at_close; -- Đã xử lý nhưng còn tiếp diễn (mục 5.3).
CREATE INDEX alert_tally ON alert (status, severity_id); -- Đếm cho dashboard mà không đọc cả dòng.

-- Sổ bản tin: mỗi bản tin chỉ được cộng một lần, dù Redpanda giao lại hay bên phát gửi lại.
CREATE TABLE alert_occurrence (
  occurrence_id uuid PRIMARY KEY, -- metadata.uid của bản tin.
  alert_id bytea NOT NULL REFERENCES alert ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED, -- Kiểm lúc commit, vì sổ được ghi trước khi có dòng alert.
  event_count bigint NOT NULL CHECK (event_count >= 0), -- count của bản tin. Tổng theo alert_id phải bằng alert.event_count.
  received_at timestamptz NOT NULL -- Giờ nhận, để vẽ nhịp xuất hiện ở trang chi tiết.
);
CREATE INDEX alert_occurrence_alert ON alert_occurrence (alert_id, received_at);

-- Các bản cài có trong cảnh báo. Quyết định ai được xem cảnh báo, và phục vụ lọc theo Máy và nhóm.
CREATE TABLE alert_agent (
  alert_id bytea NOT NULL REFERENCES alert ON DELETE CASCADE,
  agent_id uuid NOT NULL, -- Bản cài gửi sự kiện.
  group_id uuid, -- Nhóm lúc nhận sự kiện. NULL: bản tin khuôn cũ không ghi nhóm, chỉ người có toàn bộ nhóm mới thấy.
  hostname text NOT NULL CHECK (length(hostname) <= 255), -- Tên lúc nhận sự kiện, rỗng nếu chưa biết.
  last_seen_at timestamptz NOT NULL, -- Giờ phát sinh muộn nhất trên bản cài này.
  UNIQUE NULLS NOT DISTINCT (alert_id, agent_id, group_id) -- Hai dòng cùng thiếu nhóm được coi là trùng nhau.
);
CREATE INDEX alert_agent_agent ON alert_agent (agent_id, alert_id); -- "Cảnh báo của Máy này".
CREATE INDEX alert_agent_group ON alert_agent (group_id, alert_id); -- Lọc theo nhóm.

-- Sự kiện làm bằng chứng, tối đa 50 cho mỗi cảnh báo, bằng một lượt đọc của Event Search. Danh sách đủ nằm ở sổ khớp của Detection engine.
CREATE TABLE alert_event (
  alert_id bytea NOT NULL REFERENCES alert ON DELETE CASCADE,
  event_id bytea NOT NULL CHECK (octet_length(event_id) = 32), -- Mở nội dung ở Event Search.
  agent_id uuid NOT NULL,
  group_id uuid NOT NULL, -- Nhóm lúc nhận. Người xem thiếu nhóm này thì không thấy dòng.
  event_time timestamptz NOT NULL, -- Giờ phát sinh. Event Search cần nó để không phải tìm ID trong cả kho.
  expires_at timestamptz NOT NULL, -- Hạn lưu của sự kiện. Qua giờ này console ghi "đã quá hạn lưu" thay vì báo lỗi.
  disposition_id smallint, -- Kết quả xử lý tại máy theo OCSF: 2 đã chặn, 3 đã cách ly, 5 đã xoá, 15 chỉ phát hiện. NULL với telemetry.
  PRIMARY KEY (alert_id, event_id)
);

-- Đối tượng tìm được: IP, tài khoản, tệp, hash. Tối đa 100 cho mỗi cảnh báo.
CREATE TABLE alert_observable (
  alert_id bytea NOT NULL REFERENCES alert ON DELETE CASCADE,
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 64), -- Tên trường OCSF, ví dụ file.hash.sha256.
  type_id smallint NOT NULL, -- Loại theo OCSF: 2 IP, 4 tài khoản, 7 tên tệp, 8 hash, 99 khác.
  value text NOT NULL CHECK (length(value) BETWEEN 1 AND 512), -- 512 ký tự để dòng chỉ mục không vượt giới hạn 2.704 byte của PostgreSQL.
  PRIMARY KEY (alert_id, name, value)
);
CREATE INDEX alert_observable_value ON alert_observable (lower(value)); -- Tìm đúng giá trị, không phân biệt hoa thường.

-- Lịch sử trạng thái. Chỉ thêm, không sửa.
CREATE TABLE alert_status_change (
  alert_id bytea NOT NULL REFERENCES alert ON DELETE CASCADE,
  status_seq bigint NOT NULL CHECK (status_seq > 1), -- Giá trị của alert.status_seq sau lần đổi.
  from_status text NOT NULL,
  to_status text NOT NULL,
  reason text NOT NULL CHECK (length(reason) <= 500), -- Lý do một dòng, rỗng khi người đổi không ghi.
  changed_by uuid NOT NULL, -- user_id.
  changed_by_name text NOT NULL, -- Tên đăng nhập lúc đổi, để vẫn đọc được khi tài khoản đã bị xoá.
  changed_at timestamptz NOT NULL,
  PRIMARY KEY (alert_id, status_seq),
  CHECK ((from_status, to_status) IN ( -- Các bước chuyển của 04.3 mục 9.12. Không có đường về Mới.
    ('new', 'in_progress'), ('new', 'resolved'), ('new', 'false_positive'),
    ('in_progress', 'resolved'), ('in_progress', 'false_positive'),
    ('resolved', 'in_progress'), ('false_positive', 'in_progress')))
);

-- Vị trí đọc topic, ghi cùng giao dịch với dữ liệu (mục 3.4).
CREATE TABLE alert_position (
  topic text NOT NULL,
  partition integer NOT NULL,
  next_offset bigint NOT NULL CHECK (next_offset >= 0), -- Offset kế tiếp cần đọc. 0: chưa đọc gì.
  PRIMARY KEY (topic, partition)
);

-- Bản ghi không đọc được. Giữ nguyên byte để sửa lỗi xong thì xử lý lại (mục 3.5).
CREATE TABLE alert_reject (
  topic text NOT NULL,
  partition integer NOT NULL,
  record_offset bigint NOT NULL,
  error_code text NOT NULL, -- Mã trong recordcontract, ví dụ INVALID_PAYLOAD, hoặc DATABASE_REJECTED (mục 3.5).
  record_key bytea, -- NULL: bản ghi không có key.
  headers jsonb NOT NULL, -- Mảng {key, value}, value dạng base64. Cần để giải mã lại đúng khuôn.
  payload bytea NOT NULL,
  payload_sha256 bytea NOT NULL CHECK (octet_length(payload_sha256) = 32), -- Topic bị tạo lại thì offset đếm lại từ 0; mã băm phân biệt bản ghi mới với bản ghi cũ cùng offset.
  rejected_at timestamptz NOT NULL,
  PRIMARY KEY (topic, partition, record_offset, payload_sha256) -- Đọc lại cùng bản ghi thì không tạo dòng thứ hai.
);

-- Bằng chứng TS-AUD-02 theo 06.23 mục 4, cùng khuôn với Event Search. Bước 3
-- của LLD ghi việc xoá theo hạn và việc xử lý lại bản ghi hỏng.
CREATE TABLE audit_events (
  id           uuid PRIMARY KEY, -- UUID bằng chứng của đúng một lần thao tác.
  occurred_at  timestamptz(0) NOT NULL, -- Giờ thao tác theo đồng hồ dịch vụ, tới giây.
  service      text NOT NULL, -- Danh tính dịch vụ, luôn là alert-management.
  event_type   text NOT NULL, -- Nhóm sự kiện, ví dụ alert_retention.
  actor_type   text NOT NULL CHECK (actor_type IN ('user', 'operator', 'system', 'agent', 'anonymous')), -- Loại người thực hiện.
  actor_id     text, -- ID người dùng, "cli:<UID>" của người vận hành, hoặc tên dịch vụ.
  actor_ip     inet, -- IP người dùng do API Gateway quan sát. NULL khi không có kết nối của người dùng.
  agent_id     uuid, -- Chỉ có khi Agent là bên gọi. Không dùng ở dịch vụ này.
  action       text NOT NULL, -- Việc đã làm, ví dụ alert.purge.
  object_type  text NOT NULL, -- Loại đối tượng bị tác động.
  object_id    text, -- ID đối tượng. NULL khi một dòng ghi cho cả đợt.
  outcome      text NOT NULL CHECK (outcome IN ('success', 'failure')), -- Kết quả.
  reason_code  text, -- Mã lỗi cố định, chỉ có khi thất bại.
  operation_reason text, -- Giữ để cùng khuôn bảng TS-AUD-02.
  request_id   uuid NOT NULL, -- Nối các dòng của cùng một lần gọi.
  details      jsonb, -- Bằng chứng riêng của từng việc, ví dụ số dòng đã xoá.
  CHECK ((actor_type = 'anonymous') = (actor_id IS NULL)),
  CHECK ((actor_type = 'agent') = (agent_id IS NOT NULL)),
  CHECK ((outcome = 'failure') = (reason_code IS NOT NULL))
);

-- Quyền của role runtime (ADR 0009). USAGE trên schema public do
-- deploy/compose/postgres/service.sql cấp.
-- DELETE trên alert cho việc xoá theo hạn lưu. Bảng con bị xoá theo bằng khoá
-- ngoại, chạy dưới quyền chủ bảng, nên không cần quyền DELETE riêng.
GRANT SELECT, INSERT, UPDATE, DELETE ON alert TO alert_management_runtime;
GRANT SELECT, INSERT, UPDATE ON alert_agent, alert_position TO alert_management_runtime;
-- Không UPDATE, DELETE: sổ bản tin và lịch sử là sự thật đã ghi.
GRANT SELECT, INSERT ON alert_occurrence, alert_event, alert_observable, alert_status_change TO alert_management_runtime;
-- DELETE sau khi xử lý lại được, hoặc quá 30 ngày.
GRANT SELECT, INSERT, DELETE ON alert_reject TO alert_management_runtime;
-- Kiểm toán chỉ thêm: dịch vụ bị chiếm quyền cũng không xoá được dấu vết.
REVOKE ALL ON audit_events FROM PUBLIC, alert_management_runtime;
GRANT INSERT ON audit_events TO alert_management_runtime;

-- +goose Down
DROP TABLE audit_events;
DROP TABLE alert_reject;
DROP TABLE alert_position;
DROP TABLE alert_status_change;
DROP TABLE alert_observable;
DROP TABLE alert_event;
DROP TABLE alert_agent;
DROP TABLE alert_occurrence;
DROP TABLE alert;
