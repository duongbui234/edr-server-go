-- Kho của Integration Service theo LLD 06.22 mục 5: cấu hình và tình trạng gửi SIEM,
-- hàng chờ cảnh báo hệ thống và kiểm toán. Database edr_integration_service chỉ dịch
-- vụ này đọc và ghi (ADR 0002). Cả lược đồ có ngay từ 00001 vì chưa bản nào phát hành;
-- các bảng gửi SIEM được dùng ở những ticket sau của Phase 5.

-- +goose Up
-- Cấu hình đích SIEM, đúng một dòng. Chỉ API ghi; luồng gửi chỉ đọc.
CREATE TABLE siem_config (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1), -- Một đích SIEM (Q17); CHECK chặn dòng thứ hai.
  version bigint NOT NULL CHECK (version >= 1), -- Tăng mỗi lần lưu; người lưu dựa trên bản cũ bị từ chối.
  host text NOT NULL CHECK (char_length(host) BETWEEN 1 AND 253), -- Tên máy hoặc IP, không kèm cổng.
  port integer NOT NULL CHECK (port BETWEEN 1 AND 65535), -- Cổng syslog TLS; mặc định trên Console là 6514.
  min_severity smallint NOT NULL CHECK (min_severity BETWEEN 2 AND 5), -- Dưới mức này không gửi.
  ca_pem text, -- CA nội bộ của SIEM; NULL thì tin CA hệ thống.
  client_cert_pem text, -- Chứng chỉ phía EDR; công khai nên không mã hoá.
  client_key_sealed bytea, -- Khoá riêng của chứng chỉ trên, đã mã hoá (mục 4.4).
  key_version text, -- Tệp khoá đã dùng để mã hoá.
  enabled boolean NOT NULL DEFAULT false, -- true thì luồng gửi chạy.
  enable_seq bigint NOT NULL DEFAULT 0, -- Tăng mỗi lần bật; luồng gửi so để biết có lần bật mới.
  start_topic_id uuid, -- ID của topic alert lúc bật.
  start_offsets jsonb, -- {"0": 512}: offset đầu tiên được gửi của lần bật đó, theo partition.
  enabled_at timestamptz, -- Giờ bật gần nhất; điểm cuối của khoảng chưa gửi.
  disabled_at timestamptz, -- Giờ tắt gần nhất; dùng khi không có bản tin chờ lúc tắt.
  updated_at timestamptz NOT NULL, -- Giờ lưu lần cuối.
  updated_by uuid NOT NULL, -- Người lưu lần cuối.
  CHECK ((client_cert_pem IS NULL) = (client_key_sealed IS NULL)), -- Chứng chỉ và khoá luôn đi cặp.
  CHECK ((client_key_sealed IS NULL) = (key_version IS NULL)),
  CHECK (NOT enabled OR (enable_seq > 0 AND start_topic_id IS NOT NULL AND start_offsets IS NOT NULL AND enabled_at IS NOT NULL))
);

-- Vị trí của luồng chính, mỗi partition một dòng. Chỉ luồng gửi ghi.
CREATE TABLE siem_position (
  partition integer PRIMARY KEY,
  topic_id uuid NOT NULL, -- Khác ID hiện tại của topic nghĩa là topic đã bị tạo lại.
  next_offset bigint NOT NULL CHECK (next_offset >= 0) -- Offset nhỏ nhất chưa từng ghi lên kết nối.
);

-- Dòng đã ghi lên kết nối mà còn có thể phải gửi lại (mục 6.3): SIEM chưa xác nhận
-- bằng cách đóng sạch, hoặc ghi chưa đủ 5 phút.
CREATE TABLE siem_sent (
  stream uuid NOT NULL, -- 00000000-0000-0000-0000-000000000000: luồng chính; còn lại: ID lần gửi lại.
  partition integer NOT NULL,
  written_at timestamptz NOT NULL, -- Giờ ghi, làm tròn xuống giây, nên mỗi luồng tối đa một dòng một giây.
  from_offset bigint NOT NULL CHECK (from_offset >= 0), -- Offset đầu tiên đã ghi trong giây đó.
  to_offset bigint NOT NULL, -- Offset ngay sau bản ghi cuối đã ghi trong giây đó.
  first_at timestamptz NOT NULL, -- Giờ trên topic của bản ghi ở from_offset: tuổi phần chờ, đầu khoảng chưa gửi.
  confirmed boolean NOT NULL DEFAULT false, -- true: một lần đóng sạch đã phủ tới to_offset.
  PRIMARY KEY (stream, partition, written_at),
  CHECK (to_offset > from_offset)
);

-- Tình trạng của luồng gửi, một dòng. Luồng gửi ghi, API đọc để hiện cho người dùng.
CREATE TABLE siem_status (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1),
  applied_enable_seq bigint NOT NULL DEFAULT 0, -- Lần bật luồng đã áp dụng.
  active boolean NOT NULL DEFAULT false, -- true: luồng đang chạy, chưa làm xong việc tắt.
  connected boolean NOT NULL DEFAULT false, -- Đang có kết nối tới SIEM.
  up_since timestamptz, -- Nối liền không lỗi từ lúc nào; đóng sạch rồi nối lại không tính là đứt.
  down_since timestamptz, -- Hỏng từ lúc nào; NULL khi khoẻ.
  last_sent_at timestamptz, -- Lần gần nhất ghi được một dòng lên kết nối.
  last_clean_close_at timestamptz, -- Lần gần nhất đóng sạch được; so với last_error_at để biết đã khoẻ.
  last_error_code text, -- Mã ở mục 4.3; giữ lại sau khi đã khoẻ, kèm giờ.
  last_error_at timestamptz,
  pending_messages bigint NOT NULL DEFAULT 0, -- Số bản tin trên topic chưa xử lý.
  oldest_pending_at timestamptz, -- Giờ trên topic của bản tin chờ cũ nhất.
  alerted_unreachable boolean NOT NULL DEFAULT false, -- Đã báo "không gửi được" cho đợt hỏng này.
  alerted_backlog boolean NOT NULL DEFAULT false, -- Đã báo "sắp mất" cho đợt tồn này.
  fault text, -- Vòng theo dõi thấy kẹt dù kết nối còn mở (TOPIC_UNREADABLE, SENDER_STALLED); NULL: không.
  updated_at timestamptz NOT NULL -- Luồng gửi ghi lần cuối lúc nào; cũ quá 1 phút thì số liệu đã cũ.
);

-- Khoảng không được gửi, theo offset: vì SIEM tắt (gửi lại được) hoặc vì topic đã xoá theo hạn (mất).
CREATE TABLE siem_gap (
  id uuid PRIMARY KEY,
  topic_id uuid NOT NULL, -- Topic của các offset; topic tạo lại thì khoảng không gửi lại được.
  from_offsets jsonb NOT NULL, -- {"0": 100}: offset đầu tiên không được gửi, theo partition.
  to_offsets jsonb, -- Offset ngay sau khoảng; NULL: SIEM còn đang tắt.
  from_time timestamptz NOT NULL, -- Chỉ để hiện: giờ trên topic của bản ghi đầu, hoặc giờ tắt.
  to_time timestamptz, -- Chỉ để hiện: giờ bật lại. Đồng hồ nhảy có thể làm nó nhỏ hơn from_time.
  lost boolean NOT NULL DEFAULT false, -- true: bản ghi đã bị topic xoá, không gửi lại được.
  resent boolean NOT NULL DEFAULT false -- true: một lần gửi lại đúng khoảng này đã xong.
);
CREATE UNIQUE INDEX siem_gap_open ON siem_gap ((true)) WHERE to_offsets IS NULL; -- Chỉ một khoảng đang mở.

-- Lần gửi lại bằng tay: theo khoảng giờ, hoặc đúng một khoảng chưa gửi.
CREATE TABLE siem_resend (
  id uuid PRIMARY KEY, -- Cũng là stream của siem_sent.
  gap_id uuid, -- Khoảng chưa gửi được gửi lại; NULL: theo khoảng giờ.
  topic_id uuid NOT NULL, -- Topic lúc tạo; khác đi thì offset bên dưới vô nghĩa.
  from_time timestamptz NOT NULL, -- Theo giờ: khoảng [from_time, to_time) trên topic. Theo gap: chỉ để hiện.
  to_time timestamptz NOT NULL,
  state text NOT NULL CHECK (state IN ('running', 'done', 'cancelled', 'failed')),
  error_code text, -- Vì sao cancelled hoặc failed.
  start_offsets jsonb NOT NULL, -- Offset bắt đầu đọc.
  end_offsets jsonb NOT NULL, -- Điểm dừng.
  next_offsets jsonb NOT NULL, -- Đã xử lý tới đâu; lúc tạo bằng start_offsets.
  -- true: theo giờ, lúc tạo topic đã xoá hết bản cũ hơn from_time, nên đầu khoảng có thể thiếu.
  -- Lần đó gửi phần còn lại rồi kết thúc failed, không bao giờ done.
  truncated boolean NOT NULL DEFAULT false,
  sent_count bigint NOT NULL DEFAULT 0, -- Số dòng đã ghi, hiện làm tiến độ.
  sent_until timestamptz, -- Giờ trên topic của bản tin cuối đã ghi.
  requested_by uuid NOT NULL, -- Administrator tạo lần gửi lại.
  requested_at timestamptz NOT NULL, -- Giờ tạo.
  finished_at timestamptz, -- NULL: còn đang chạy.
  CHECK (gap_id IS NOT NULL OR to_time > from_time)
);
CREATE UNIQUE INDEX siem_resend_one_running ON siem_resend ((true)) WHERE state = 'running'; -- Đ7.

-- Cảnh báo hệ thống chờ gửi lên topic alert, ghi cùng giao dịch đổi tình trạng.
CREATE TABLE alert_outbox (
  id uuid PRIMARY KEY, -- OccurrenceID của bản tin; gửi lại giữ nguyên.
  kind text NOT NULL, -- Loại ở mục 8.
  connection text NOT NULL, -- "siem"; Đợt 2, 3 thêm "smtp" và nguồn IoC.
  occurred_at timestamptz NOT NULL
);

-- Kiểm toán, cùng khuôn với Alert Management (06.19 mục 4).
CREATE TABLE audit_events (
  id uuid PRIMARY KEY, -- UUID bằng chứng của đúng một lần thao tác.
  occurred_at timestamptz(0) NOT NULL, -- Giờ thao tác theo đồng hồ dịch vụ, tới giây.
  service text NOT NULL, -- Luôn là integration-service.
  event_type text NOT NULL, -- Nhóm sự kiện.
  actor_type text NOT NULL CHECK (actor_type IN ('user', 'operator', 'system', 'agent', 'anonymous')), -- Loại người thực hiện.
  actor_id text, -- ID người dùng hoặc tên dịch vụ.
  actor_ip inet, -- IP người dùng do API Gateway quan sát; NULL khi không có kết nối của người dùng.
  agent_id uuid, -- Chỉ có khi Agent là bên gọi. Không dùng ở dịch vụ này.
  action text NOT NULL, -- Việc đã làm, ví dụ integration.siem.save.
  object_type text NOT NULL, -- Loại đối tượng bị tác động.
  object_id text, -- ID đối tượng; NULL khi không có đối tượng riêng.
  outcome text NOT NULL CHECK (outcome IN ('success', 'failure')), -- Kết quả.
  reason_code text, -- Mã lỗi cố định, chỉ có khi thất bại.
  operation_reason text, -- Giữ để cùng khuôn bảng kiểm toán của các dịch vụ khác.
  request_id uuid NOT NULL, -- Nối các dòng của cùng một lần gọi.
  details jsonb, -- Bằng chứng riêng của từng việc; không bao giờ có bí mật.
  CHECK ((actor_type = 'anonymous') = (actor_id IS NULL)),
  CHECK ((actor_type = 'agent') = (agent_id IS NOT NULL)),
  CHECK ((outcome = 'failure') = (reason_code IS NOT NULL))
);

-- Hàng chờ gửi bản sao kiểm toán lên topic audit (06.23 mục 8.3).
CREATE TABLE audit_outbox (
  audit_id uuid PRIMARY KEY, -- ID của dòng kiểm toán; key bản tin và khoá loại trùng.
  record jsonb NOT NULL, -- Đủ mọi cột của dòng kiểm toán, là thân bản tin.
  queued_at timestamptz NOT NULL DEFAULT clock_timestamp() -- Giờ PostgreSQL lúc xếp hàng, cho thứ tự gửi.
);
CREATE INDEX audit_outbox_queued_idx ON audit_outbox (queued_at, audit_id);

-- Chạy bằng quyền chủ bảng (SECURITY DEFINER): role runtime thêm được dòng kiểm toán
-- là xếp được hàng mà không cần quyền INSERT trên audit_outbox, nên không tự chèn được
-- bản tin giả. search_path cố định để hàm không gọi nhầm bảng trùng tên. Xếp hàng lỗi
-- thì câu INSERT kiểm toán lỗi theo, nên thao tác bị huỷ.
-- +goose StatementBegin
CREATE FUNCTION audit_enqueue() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
BEGIN
  INSERT INTO audit_outbox (audit_id, record) VALUES (NEW.id, to_jsonb(NEW));
  RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER audit_events_enqueue AFTER INSERT ON audit_events
  FOR EACH ROW EXECUTE FUNCTION audit_enqueue();

GRANT SELECT, INSERT, UPDATE ON siem_config, siem_position, siem_status TO integration_service_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON siem_sent, siem_gap, siem_resend TO integration_service_runtime;
GRANT SELECT, INSERT, DELETE ON alert_outbox TO integration_service_runtime; -- Xoá dòng đã gửi.
REVOKE ALL ON audit_events FROM PUBLIC, integration_service_runtime;
GRANT INSERT ON audit_events TO integration_service_runtime; -- Chỉ thêm: chiếm được service cũng không xoá được dấu vết.
REVOKE ALL ON audit_outbox FROM PUBLIC, integration_service_runtime;
GRANT SELECT, DELETE, UPDATE (queued_at) ON audit_outbox TO integration_service_runtime;

-- +goose Down
DROP TRIGGER audit_events_enqueue ON audit_events;
DROP FUNCTION audit_enqueue();
DROP TABLE audit_outbox;
DROP TABLE audit_events;
DROP TABLE alert_outbox;
DROP TABLE siem_resend;
DROP TABLE siem_gap;
DROP TABLE siem_status;
DROP TABLE siem_sent;
DROP TABLE siem_position;
DROP TABLE siem_config;
