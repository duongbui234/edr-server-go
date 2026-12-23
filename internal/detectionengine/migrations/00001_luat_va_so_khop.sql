-- +goose Up
-- Kho luật và sổ khớp của Detection engine theo LLD 06.16 mục 5 (đã duyệt 22/12/2026).
-- Database edr_detection_engine chỉ dịch vụ này đọc và ghi (ADR 0002).

-- Luật: phần thay đổi được. Nội dung nằm ở rule_version, không sửa sau khi tạo.
CREATE TABLE rule (
  rule_id uuid PRIMARY KEY, -- ID ổn định, giữ nguyên qua mọi phiên bản. Là thành phần của khoá bỏ trùng và alert_id.
  source text NOT NULL CHECK (source IN ('system', 'vendor', 'soc')), -- system: đi kèm server; vendor: gói luật đã ký; soc: tạo trên console.
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 200), -- Tên hiện ở danh sách luật và trong cảnh báo.
  mode text NOT NULL CHECK (mode IN ('draft', 'trial', 'alert', 'paused')), -- Nháp, Chạy thử, Bật cảnh báo, Tạm dừng.
  resume_mode text CHECK (resume_mode IN ('trial', 'alert')), -- Chế độ quay về khi hết tạm dừng.
  version integer NOT NULL CHECK (version > 0), -- Phiên bản đang chạy.
  change_seq bigint NOT NULL DEFAULT 1, -- Tăng mỗi lần đổi chế độ hoặc phiên bản. Lượt chạy mang số cũ thì bị bỏ kết quả.
  created_at timestamptz NOT NULL DEFAULT now(),
  trialled_at timestamptz, -- Lần đầu vào Chạy thử, hoặc xong một lượt chạy thử trên dữ liệu cũ. NULL: chưa từng thử, bật phải xác nhận (mục 3.2).
  deleted_at timestamptz, -- Xoá mềm, để cảnh báo cũ vẫn tra được tên luật. Luật đã xoá không được nhận việc nữa.
  CHECK ((mode = 'paused') = (resume_mode IS NOT NULL)) -- Tạm dừng mà không nhớ chế độ cũ thì không biết quay về đâu.
);

-- Nội dung của một phiên bản luật. Chỉ thêm, không sửa: cảnh báo cũ dẫn về đúng nội dung đã sinh ra nó.
CREATE TABLE rule_version (
  rule_id uuid NOT NULL REFERENCES rule,
  version integer NOT NULL CHECK (version > 0),
  language text NOT NULL CHECK (language IN ('pipe', 'sql', 'none')), -- sql: chỉ cho nguồn vendor (việc mở 4). none: luật "Tình trạng phát hiện", không quét kho.
  query text NOT NULL CHECK (length(query) <= 8192), -- Văn bản người dùng gõ. Mỗi lần chạy dịch lại từ đây.
  every_seconds integer NOT NULL CHECK (every_seconds = 1 OR every_seconds BETWEEN 5 AND 86400), -- 1: tức thời. Từ 5: theo lịch.
  window_seconds integer NOT NULL CHECK (window_seconds BETWEEN 0 AND 86400), -- Cửa sổ đếm theo giờ phát sinh. 0: luật lọc.
  group_by text NOT NULL CHECK (group_by IN ('entity', 'event')), -- Gộp theo thực thể, hay mỗi sự kiện một cảnh báo.
  entity_fields text[] NOT NULL DEFAULT '{}', -- Trường tạo nên thực thể. Rỗng: bản cài gửi sự kiện.
  group_seconds integer NOT NULL CHECK (group_seconds BETWEEN 3600 AND 604800), -- Độ dài cửa sổ gộp.
  cooldown_seconds integer NOT NULL CHECK (cooldown_seconds BETWEEN 0 AND 86400), -- Khoảng cách tối thiểu giữa hai bản tin của một cảnh báo.
  severity_id smallint CHECK (severity_id BETWEEN 2 AND 5), -- OCSF: 2 thấp, 3 trung bình, 4 cao, 5 nghiêm trọng. NULL: lấy từ sự kiện.
  risk_score smallint NOT NULL CHECK (risk_score BETWEEN 0 AND 100), -- Điểm rủi ro.
  attack text[] NOT NULL DEFAULT '{}', -- Mã kỹ thuật MITRE ATT&CK, ví dụ T1110.
  description text NOT NULL DEFAULT '' CHECK (length(description) <= 2000), -- Giải thích cho người xử lý cảnh báo. Trần bằng trần của finding_info.desc (06.19 mục 3.1).
  created_by text NOT NULL, -- user_id người tạo phiên bản, hoặc 'system'.
  created_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (rule_id, version),
  CHECK ((language = 'none') = (query = '')), -- Luật có quét kho thì phải có truy vấn.
  CHECK (window_seconds = 0 OR severity_id IS NOT NULL), -- Luật đếm gộp nhiều sự kiện nên không có mức độ của sự kiện để lấy.
  CHECK (window_seconds = 0 OR every_seconds >= 5) -- Luật đếm đọc nhiều hơn, không chạy mỗi giây.
);

-- Phạm vi bị chặn của lượt đọc gần nhất. Có đúng một dòng. Mọi lượt ghi kết quả so seq để không ghi kết quả đọc bằng phạm vi cũ.
CREATE TABLE hold_snapshot (
  only_row boolean PRIMARY KEY DEFAULT true CHECK (only_row), -- Khoá chính chỉ nhận true, nên bảng không thể có dòng thứ hai.
  seq bigint NOT NULL, -- Tăng khi phạm vi đổi.
  ranges jsonb NOT NULL, -- Danh sách khoảng đã sắp thứ tự, để so hai ảnh chụp bằng phép bằng.
  changed_at timestamptz NOT NULL DEFAULT now()
);

-- Việc quét. live: mốc của luật đang chạy. gap: khoảng trống phát hiện. preview: chạy thử trên dữ liệu cũ.
-- Dòng live bị cập nhật mỗi giây. fillfactor chừa chỗ trong trang để cập nhật tại chỗ, và không cột nào thay đổi mỗi lượt có chỉ mục.
CREATE TABLE scan_task (
  task_id uuid PRIMARY KEY,
  rule_id uuid NOT NULL REFERENCES rule,
  kind text NOT NULL CHECK (kind IN ('live', 'gap', 'preview')),
  reason text CHECK (reason IN ('failed', 'overflow', 'released', 'paused', 'expired', 'manual', 'ioc')), -- Chỉ gap: vì sao có khoảng trống (mục 7).
  state text NOT NULL CHECK (state IN ('active', 'stopped', 'waiting', 'done', 'skipped', 'lost')), -- stopped: luật tạm dừng. waiting: chờ người quyết. skipped: người dùng chọn bỏ qua. lost: dữ liệu đã hết hạn lưu.
  scan_from timestamptz NOT NULL, -- Đầu phần chưa quét, theo ingest_time (đồng hồ ClickHouse). Với live đây là mốc.
  scan_to timestamptz, -- Cuối phần cần quét. NULL với live: đọc tới mốc an toàn hiện tại.
  live_since timestamptz, -- Chỉ live: mốc lúc luật rời Nháp lần đầu. Giữ nguyên khi tạm dừng rồi chạy lại. Gỡ chặn thì xét lại từ đây.
  version_since timestamptz, -- Chỉ live: mốc lúc phiên bản và chế độ hiện tại bắt đầu chạy. Câu đếm dùng để biết cửa sổ nào đã được trả về.
  only_ranges jsonb, -- Có giá trị: chỉ dòng thuộc các khoảng vừa gỡ chặn được coi là mới (mục 4.6).
  context_to timestamptz, -- Đi cùng only_ranges: cận ngữ cảnh của luật đếm. NULL: cuối lát.
  matches bigint NOT NULL DEFAULT 0 CHECK (matches >= 0), -- Chỉ gap và preview: số kết quả mới đã ghi, để so với trần mà không ăn vào trần ngày của luật.
  partial boolean NOT NULL DEFAULT false, -- Chỉ preview: có lát đọc gọn hoặc đã chạm trần 10.000 kết quả.
  rule_version integer, -- Chỉ preview: phiên bản được thử. NULL: phiên bản đang chạy.
  slice_seconds integer NOT NULL DEFAULT 300 CHECK (slice_seconds BETWEEN 1 AND 21600), -- Độ dài lát kế tiếp. Lát quá nặng thì giảm nửa, đọc nhanh thì tăng đôi. Lưu lại để lần nhận việc sau không dò lại từ đầu.
  next_run_at timestamptz NOT NULL DEFAULT now(), -- Giờ đến hạn (đồng hồ PostgreSQL).
  claim_id uuid, -- Thẻ của lần nhận việc hiện tại. Mỗi lần nhận sinh thẻ mới.
  claimed_until timestamptz, -- Quá giờ này bản khác được nhận lại việc.
  failures integer NOT NULL DEFAULT 0, -- Số lần lỗi liên tiếp, chỉ về 0 khi đọc thành công. Khác 0 thì luật chạy riêng, không vào lô.
  last_error text, -- Mã lỗi, không có nội dung sự kiện.
  last_ok_at timestamptz, -- Lần chạy xong gần nhất.
  created_at timestamptz NOT NULL DEFAULT now(),
  finished_at timestamptz,
  CHECK ((kind = 'gap') = (reason IS NOT NULL)),
  CHECK ((kind = 'live') = (scan_to IS NULL)),
  CHECK ((kind = 'live') = (live_since IS NOT NULL)),
  CHECK ((kind = 'live') = (version_since IS NOT NULL)),
  CHECK (scan_to IS NULL OR scan_from <= scan_to),
  CHECK ((only_ranges IS NULL) = (context_to IS NULL)),
  CHECK ((claim_id IS NULL) = (claimed_until IS NULL))
) WITH (fillfactor = 50);
CREATE UNIQUE INDEX scan_task_one_live ON scan_task (rule_id) WHERE kind = 'live'; -- Một luật chỉ có một mốc.

-- Sổ khớp: khoá chính bảo đảm một sự kiện chỉ được tính một lần cho mỗi luật và chế độ.
CREATE TABLE rule_match (
  rule_id uuid NOT NULL REFERENCES rule,
  scope text NOT NULL, -- 'alert', 'trial' hoặc 'preview:<task_id>'.
  event_id bytea NOT NULL CHECK (octet_length(event_id) = 32), -- SHA-256 của 06.4 mục 2, lưu dạng byte thay vì 64 ký tự hex.
  rule_version integer NOT NULL, -- Phiên bản đã khớp. Không nằm trong khoá: sửa luật không báo lại sự kiện cũ.
  entity text NOT NULL,
  agent_id uuid NOT NULL,
  group_id uuid NOT NULL, -- Nhóm lúc nhận sự kiện. ListMatches lọc theo cột này để người của nhóm A không thấy bản cài của nhóm B.
  event_time timestamptz NOT NULL, -- Giờ phát sinh.
  alert_id bytea CHECK (octet_length(alert_id) = 32), -- Cảnh báo chứa sự kiện này. NULL khi chạy thử.
  matched_at timestamptz NOT NULL DEFAULT now(),
  event_expires_at timestamptz NOT NULL, -- Hạn lưu của sự kiện. Quá hạn thì sự kiện không đọc được nữa nên dòng này xoá được.
  PRIMARY KEY (rule_id, scope, event_id)
);
CREATE INDEX rule_match_recent ON rule_match (rule_id, scope, matched_at DESC); -- Trang "Kết quả khớp" của luật.
CREATE INDEX rule_match_event ON rule_match (event_id); -- Chi tiết sự kiện: những luật nào đã khớp.
CREATE INDEX rule_match_alert ON rule_match (alert_id) WHERE alert_id IS NOT NULL; -- Mọi sự kiện của một cảnh báo.
CREATE INDEX rule_match_expiry ON rule_match (event_expires_at); -- Việc dọn dẹp.

-- Số kết quả theo ngày của luật đang chạy, không gồm quét bù: hiện trên danh sách luật và tính trần ngày.
CREATE TABLE rule_day (
  rule_id uuid NOT NULL REFERENCES rule,
  scope text NOT NULL,
  day date NOT NULL, -- Ngày phát hiện của lúc khớp, ghi bằng ngày UTC mà nó bắt đầu (mục 4.2).
  matches bigint NOT NULL CHECK (matches >= 0),
  PRIMARY KEY (rule_id, scope, day)
);

-- Cảnh báo đang gộp: phần đã khớp nhưng chưa gửi vì còn cooldown.
CREATE TABLE alert_group (
  alert_id bytea PRIMARY KEY CHECK (octet_length(alert_id) = 32), -- SHA-256 của (luật, thực thể, đầu cửa sổ gộp).
  rule_id uuid NOT NULL REFERENCES rule,
  rule_version integer NOT NULL, -- Phiên bản của lần khớp mới nhất. Bản tin lấy tên, mức độ, MITRE từ đây.
  entity text NOT NULL,
  window_start timestamptz NOT NULL, -- Đầu cửa sổ gộp.
  stored_count bigint NOT NULL DEFAULT 0 CHECK (stored_count >= 0), -- Số dòng sổ khớp của cảnh báo, để so với trần mỗi cảnh báo.
  partial boolean NOT NULL DEFAULT false, -- true: số lần thật có thể lớn hơn (chạm trần, hoặc có lát đọc gọn).
  pending_count bigint NOT NULL DEFAULT 0 CHECK (pending_count >= 0), -- Số sự kiện khớp chưa gửi. Bằng 0 khi chỉ báo cuộc tấn công còn tiếp diễn.
  pending_first timestamptz, -- Giờ phát sinh nhỏ nhất của phần chưa gửi.
  pending_last timestamptz, -- Giờ phát sinh lớn nhất của phần chưa gửi. NULL: không còn gì chờ.
  pending_severity smallint, -- Mức độ cao nhất của phần chưa gửi.
  pending_evidence jsonb[] NOT NULL DEFAULT '{}', -- Tối đa 20 sự kiện làm bằng chứng.
  pending_agents jsonb[] NOT NULL DEFAULT '{}', -- Tối đa 1.000 bản cài có kết quả chưa gửi, kèm nhóm, tên Máy và giờ muộn nhất. Đầy thì giữ bản cài mới nhất của mỗi nhóm trước, theo 06.19 mục 3.1. Vẫn cộng khi cảnh báo đã chạm trần, để Máy mới bị tấn công vẫn hiện ra.
  pending_observables jsonb[] NOT NULL DEFAULT '{}', -- Tối đa 50 đối tượng của phần chưa gửi: IP, tài khoản, tệp, hash.
  last_sent_at timestamptz, -- Lần gửi gần nhất, mốc tính cooldown.
  send_after timestamptz, -- Giờ được gửi. NULL: không còn gì chờ.
  CHECK (pending_count = 0 OR pending_last IS NOT NULL),
  CHECK ((pending_last IS NULL) = (send_after IS NULL)) -- Có phần chờ thì phải có giờ gửi, nên không thể bị quên.
);
CREATE INDEX alert_group_due ON alert_group (send_after) WHERE send_after IS NOT NULL;

-- Outbox (ADR 0005). payload giữ nguyên byte để lần gửi lại giống hệt lần đầu.
CREATE TABLE alert_outbox (
  occurrence_id uuid PRIMARY KEY, -- ID của bản tin. Alert Management bỏ bản tin có ID đã thấy.
  alert_id bytea NOT NULL, -- Khoá Kafka, để các bản tin của một cảnh báo vào cùng partition.
  payload bytea NOT NULL, -- JSON OCSF 2004 (mục 8).
  created_at timestamptz NOT NULL DEFAULT now(),
  published_at timestamptz -- NULL: chưa có ACK của Redpanda.
);
CREATE INDEX alert_outbox_waiting ON alert_outbox (created_at) WHERE published_at IS NULL;

-- Dòng duy nhất, bắt đầu bằng "không chặn gì". Lần chạy đầu so với Agent Management
-- rồi tự cập nhật, nên giá trị này không bao giờ được dùng để đọc kho.
INSERT INTO hold_snapshot (seq, ranges) VALUES (1, '[]');

-- Bằng chứng kiểm toán theo 06.23 mục 4, cùng khuôn với các dịch vụ khác. Bước 7
-- của LLD ghi việc tạo, sửa, đổi chế độ và xoá luật.
CREATE TABLE audit_events (
  id           uuid PRIMARY KEY, -- UUID bằng chứng của đúng một lần thao tác.
  occurred_at  timestamptz(0) NOT NULL, -- Giờ thao tác theo đồng hồ dịch vụ, tới giây.
  service      text NOT NULL, -- Danh tính dịch vụ, luôn là detection-engine.
  event_type   text NOT NULL, -- Nhóm sự kiện, ví dụ rule_change.
  actor_type   text NOT NULL CHECK (actor_type IN ('user', 'operator', 'system', 'agent', 'anonymous')), -- Loại người thực hiện.
  actor_id     text, -- ID người dùng, "cli:<UID>" của người vận hành, hoặc tên dịch vụ.
  actor_ip     inet, -- IP người dùng do API Gateway quan sát. NULL khi không có kết nối của người dùng.
  agent_id     uuid, -- Chỉ có khi Agent là bên gọi. Không dùng ở dịch vụ này.
  action       text NOT NULL, -- Việc đã làm, ví dụ rule.pause.
  object_type  text NOT NULL, -- Loại đối tượng bị tác động.
  object_id    text, -- ID đối tượng. NULL khi một dòng ghi cho cả đợt.
  outcome      text NOT NULL CHECK (outcome IN ('success', 'failure')), -- Kết quả.
  reason_code  text, -- Mã lỗi cố định, chỉ có khi thất bại.
  operation_reason text, -- Lý do người vận hành ghi. Giữ để cùng khuôn với bảng kiểm toán của các dịch vụ khác.
  request_id   uuid NOT NULL, -- Nối các dòng của cùng một lần gọi.
  details      jsonb, -- Bằng chứng riêng của từng việc, ví dụ phiên bản cũ và mới của luật.
  CHECK ((actor_type = 'anonymous') = (actor_id IS NULL)),
  CHECK ((actor_type = 'agent') = (agent_id IS NOT NULL)),
  CHECK ((outcome = 'failure') = (reason_code IS NOT NULL))
);

-- Quyền của role runtime (ADR 0009). USAGE trên schema public do
-- deploy/compose/postgres/service.sql cấp.
GRANT SELECT, INSERT, UPDATE ON rule, scan_task, hold_snapshot, rule_day, alert_group TO detection_engine_runtime;
GRANT SELECT, INSERT ON rule_version TO detection_engine_runtime; -- Không UPDATE: phiên bản đã tạo thì không sửa.
GRANT SELECT, INSERT, DELETE ON rule_match TO detection_engine_runtime; -- Không UPDATE: đã khớp là sự thật đã ghi.
GRANT SELECT, INSERT, DELETE, UPDATE (published_at) ON alert_outbox TO detection_engine_runtime; -- Không sửa được payload đã lưu.
GRANT DELETE ON alert_group, rule_day, scan_task TO detection_engine_runtime; -- Dọn cửa sổ gộp cũ, thống kê cũ và việc đã xong.
-- Kiểm toán chỉ thêm: dịch vụ bị chiếm quyền cũng không xoá được dấu vết.
REVOKE ALL ON audit_events FROM PUBLIC, detection_engine_runtime;
GRANT INSERT ON audit_events TO detection_engine_runtime;

-- +goose Down
DROP TABLE audit_events;
DROP TABLE alert_outbox;
DROP TABLE alert_group;
DROP TABLE rule_day;
DROP TABLE rule_match;
DROP TABLE scan_task;
DROP TABLE hold_snapshot;
DROP TABLE rule_version;
DROP TABLE rule;
