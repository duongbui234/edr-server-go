-- Kho của Update Service theo LLD 06.20 mục 11.1: gói đang có trong kho và kiểm toán.
-- Database edr_update_service chỉ dịch vụ này đọc và ghi (ADR 0002). Bảng lượt tải lên
-- (package_upload) và bảng lần báo gần nhất (package_sync) đến cùng phần dùng chúng.

-- +goose Up
-- Một dòng cho mỗi lần nhập. Dòng đã xoá giữ lại để biết phiên bản nào đã dùng cho nội dung nào.
CREATE TABLE package (
  package_id         uuid PRIMARY KEY, -- Sinh ở mỗi lần nhập, cũng là tên thư mục trong .locked và .trash. Agent Management không biết mã này.
  kind               text NOT NULL CHECK (kind IN ('agent', 'content', 'rules')), -- Loại gói, cũng là tên thư mục trong kho.
  name               text NOT NULL, -- Tên gói luật; rỗng ở hai loại kia.
  title              text NOT NULL, -- Tên gói luật cho người đọc; rỗng ở hai loại kia.
  version            text NOT NULL CHECK (version ~ '^(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5})){2}$'), -- Ba số.
  manifest_sha256    bytea NOT NULL CHECK (octet_length(manifest_sha256) = 32), -- Mã nội dung.
  key_ids            text[] NOT NULL CHECK (cardinality(key_ids) BETWEEN 1 AND 4), -- Mã khoá của các chữ ký số đã kiểm đúng. Giữ cả khi khoá bị gỡ, để biết gói cần khoá nào khi mất package.manifest.
  min_server_version text NOT NULL, -- Để hiện trên trang.
  released_at        timestamptz NOT NULL, -- Giờ phát hành trong manifest.
  file_count         integer NOT NULL CHECK (file_count BETWEEN 1 AND 1000),
  total_bytes        bigint NOT NULL CHECK (total_bytes > 0), -- Tổng cỡ các tệp, không tính phần đầu.
  file_name          text NOT NULL, -- Tên tệp người dùng chọn; rỗng khi nhận lại từ kho.
  imported_by        uuid, -- NULL: dịch vụ nhận lại từ kho.
  imported_by_name   text NOT NULL, -- Tên lúc nhập, để trang không phải hỏi Identity & Access.
  imported_at        timestamptz NOT NULL, -- Giờ Update Service lúc vào kho.
  state              text NOT NULL CHECK (state IN ('available', 'missing', 'locked', 'removing', 'removed')),
  state_before       text CHECK (state_before IN ('available', 'missing', 'locked')), -- Trạng thái trở về khi không xoá được.
  removed_by         uuid, -- Người bấm Xoá, hoặc người nhập bản thay nó; NULL khi hệ thống tự xoá.
  removed_by_ip      inet, -- IP của người đó, cho kiểm toán ghi sau khi yêu cầu HTTP đã xong.
  remove_request_id  uuid, -- Nối kiểm toán của việc xoá với lượt HTTP, kể cả khi làm nốt sau khởi động lại.
  remove_error       text CHECK (remove_error IN ('PACKAGE_IN_USE', 'CATALOG_REJECTED', 'PACKAGE_REMOVE_UNSUPPORTED')), -- Vì sao lần xoá gần nhất không được; bấm Xoá lại thì về NULL.
  uses               text[] NOT NULL DEFAULT '{}', -- Agent Management đang dùng vào việc gì, theo lần báo gần nhất.
  was_used           boolean NOT NULL DEFAULT false, -- Lần nhập này từng được báo là đang dùng; chưa từng thì không tự xoá.
  superseded_since   timestamptz, -- Bộ nhận diện bị thay thế liên tục từ lúc nào; đủ 1 giờ thì tự xoá.
  rule_review        text CHECK (rule_review IN ('waiting', 'pending', 'rejected', 'applied')), -- Chỉ có ở gói luật.
  rule_problems      jsonb, -- Các luật sai khi bị từ chối, đã cắt ở 100 dòng và 32 KiB. Có khi rule_review là waiting nếu Detection engine không nhận gói.
  rule_problem_count integer NOT NULL DEFAULT 0, -- Tổng số luật sai trước khi cắt.
  CHECK ((kind = 'rules') = (name <> '')),
  CHECK ((kind = 'rules') = (rule_review IS NOT NULL)),
  CHECK ((state = 'removing') = (state_before IS NOT NULL)),
  CHECK (state NOT IN ('removing', 'removed') OR remove_request_id IS NOT NULL)
);
-- Mỗi phiên bản nhiều nhất một gói đang sống, vì nó là tên thư mục trong kho.
CREATE UNIQUE INDEX package_live ON package (kind, name, version) WHERE state <> 'removed';
CREATE INDEX package_version_seen ON package (kind, name, version); -- Tìm cả bản đã xoá (Đ4).

-- Kiểm toán, cùng khuôn với Alert Management (06.19 mục 4).
CREATE TABLE audit_events (
  id uuid PRIMARY KEY, -- UUID bằng chứng của đúng một lần thao tác.
  occurred_at timestamptz(0) NOT NULL, -- Giờ thao tác theo đồng hồ dịch vụ, tới giây.
  service text NOT NULL, -- Luôn là update-service.
  event_type text NOT NULL, -- Nhóm sự kiện.
  actor_type text NOT NULL CHECK (actor_type IN ('user', 'operator', 'system', 'agent', 'anonymous')), -- Loại người thực hiện.
  actor_id text, -- ID người dùng hoặc tên dịch vụ.
  actor_ip inet, -- IP người dùng do API Gateway quan sát; NULL khi không có kết nối của người dùng.
  agent_id uuid, -- Chỉ có khi Agent là bên gọi. Không dùng ở dịch vụ này.
  action text NOT NULL, -- Việc đã làm, ví dụ package.import.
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

GRANT SELECT, INSERT, UPDATE ON package TO update_service_runtime; -- Không DELETE: dòng đã xoá giữ mãi.
REVOKE ALL ON audit_events FROM PUBLIC, update_service_runtime;
GRANT INSERT ON audit_events TO update_service_runtime; -- Chỉ thêm: chiếm được service cũng không xoá được dấu vết.
REVOKE ALL ON audit_outbox FROM PUBLIC, update_service_runtime;
GRANT SELECT, DELETE, UPDATE (queued_at) ON audit_outbox TO update_service_runtime;

-- +goose Down
DROP TRIGGER audit_events_enqueue ON audit_events;
DROP FUNCTION audit_enqueue();
DROP TABLE audit_outbox;
DROP TABLE audit_events;
DROP TABLE package;
