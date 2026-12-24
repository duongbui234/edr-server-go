-- +goose Up
-- Kho gom kiểm toán: một chỗ tra bản ghi của mọi service (06.23 mục 8.6,
-- ADR 0014; người dùng, 24/12/2026). Ticket này đưa vào bản ghi của chính
-- Identity & Access; bản ghi của service khác tới qua topic audit sau.

-- Chờ khoá tối đa 5 giây rồi bỏ cuộc, để một giao dịch đang mở không làm mọi
-- lần ghi kiểm toán phía sau xếp hàng theo. Lỗi thì chạy lại migrate.
SET LOCAL lock_timeout = '5s';

-- Bộ lọc và số dòng của chính lượt xem kiểm toán (audit.read).
ALTER TABLE audit_events ADD COLUMN details jsonb;

-- Cùng cột với audit_events, thêm giờ kho gom nhận. Không CHECK chặt hơn bảng
-- gốc, để dòng hợp lệ ở gốc luôn vào được.
CREATE TABLE audit_archive (
  id               uuid PRIMARY KEY,                               -- ID do nơi ghi cấp; loại bản gửi lại.
  occurred_at      timestamptz(0) NOT NULL,                        -- Giờ thao tác theo nơi ghi, tới giây.
  service          text NOT NULL,                                  -- Thành phần đã ghi.
  event_type       text NOT NULL,                                  -- Nhóm sự kiện của nơi ghi.
  actor_type       text NOT NULL,                                  -- user, operator, system, agent, anonymous.
  actor_id         text,                                           -- Người thực hiện; NULL khi anonymous.
  actor_ip         inet,                                           -- IP quan sát, nếu có kết nối.
  agent_id         uuid,                                           -- Chỉ khi Agent là bên gọi.
  action           text NOT NULL,                                  -- Việc đã làm hoặc đã thử.
  object_type      text NOT NULL,                                  -- Loại đối tượng.
  object_id        text,                                           -- ID đối tượng, nếu xác định được.
  outcome          text NOT NULL,                                  -- success hoặc failure.
  reason_code      text,                                           -- Mã lý do khi thất bại.
  operation_reason text,                                           -- Lý do quản trị.
  request_id       uuid NOT NULL,                                  -- Nối các dòng của cùng một lần gọi.
  details          jsonb,                                          -- Bằng chứng riêng của từng việc.
  received_at      timestamptz NOT NULL DEFAULT clock_timestamp()  -- Giờ vào kho gom.
);
-- Trang mặc định: mới nhất trước, phân trang theo khoá (occurred_at, id).
CREATE INDEX audit_archive_time_idx ON audit_archive (occurred_at DESC, id DESC);
-- Lọc theo người trên khoảng giờ rộng.
CREATE INDEX audit_archive_actor_idx ON audit_archive (actor_id, occurred_at DESC, id DESC);
-- Lọc theo đối tượng, đường của liên kết "Lịch sử kiểm toán".
CREATE INDEX audit_archive_object_idx ON audit_archive (object_type, object_id, occurred_at DESC, id DESC);

-- Bản ghi của chính Identity & Access vào thẳng kho gom, cùng giao dịch. Chạy
-- bằng quyền chủ bảng (SECURITY DEFINER) để bên ghi kiểm toán không cần quyền
-- trên kho; search_path cố định để hàm không gọi nhầm bảng trùng tên.
-- +goose StatementBegin
CREATE FUNCTION audit_archive_own() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
BEGIN
  INSERT INTO audit_archive (id, occurred_at, service, event_type, actor_type, actor_id, actor_ip, agent_id,
    action, object_type, object_id, outcome, reason_code, operation_reason, request_id, details)
  VALUES (NEW.id, NEW.occurred_at, NEW.service, NEW.event_type, NEW.actor_type, NEW.actor_id, NEW.actor_ip,
    NEW.agent_id, NEW.action, NEW.object_type, NEW.object_id, NEW.outcome, NEW.reason_code,
    NEW.operation_reason, NEW.request_id, NEW.details)
  ON CONFLICT (id) DO NOTHING; -- Chạy lại việc chép không tạo dòng thứ hai.
  RETURN NULL; -- Trigger AFTER bỏ qua giá trị trả về.
END $$;
-- +goose StatementEnd
CREATE TRIGGER audit_events_archive AFTER INSERT ON audit_events
  FOR EACH ROW EXECUTE FUNCTION audit_archive_own();

-- Kho gom chỉ cho thêm và đọc (ADR 0014).
REVOKE ALL ON audit_archive FROM PUBLIC, identity_access_runtime;
GRANT SELECT, INSERT ON audit_archive TO identity_access_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TRIGGER audit_events_archive ON audit_events;
DROP FUNCTION audit_archive_own();
DROP TABLE audit_archive;
ALTER TABLE audit_events DROP COLUMN details;
