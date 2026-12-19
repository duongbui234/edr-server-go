-- +goose Up
CREATE TABLE enrollment_request (
  request_id uuid PRIMARY KEY, -- ID cho Console và nhịp hỏi.
  machine_id uuid NOT NULL REFERENCES machine, -- Máy mà hai bản cài thuộc về.
  target_agent_id uuid NOT NULL REFERENCES agent, -- Chính xác bản cài được xem để thay.
  target_group_id uuid NOT NULL REFERENCES agent_group, -- Nhóm cũ tại lúc tạo yêu cầu.
  incoming_group_id uuid NOT NULL REFERENCES agent_group, -- Nhóm đích từ token.
  token_id uuid NOT NULL REFERENCES enrollment_token, -- Nguồn kiểm token ban đầu.
  install_id uuid NOT NULL, -- Agent giữ qua các lần hỏi.
  public_key_sha256 bytea NOT NULL CHECK (length(public_key_sha256) = 32), -- So khoá khi hỏi lại.
  public_key_der bytea NOT NULL, -- Khoá công khai đã kiểm, dùng khi ký chứng chỉ.
  hostname text NOT NULL, -- Tên do bản cài mới khai.
  os_version text NOT NULL, -- Thông tin OS hiển thị cho người duyệt.
  agent_version text NOT NULL, -- Phiên bản bản cài mới hiển thị cho người duyệt.
  status text NOT NULL DEFAULT 'pending', -- Kết quả quyết định để Agent tra lại.
  created_at timestamptz NOT NULL, -- Giờ database, gốc tính nhịp hỏi.
  expires_at timestamptz NOT NULL, -- Hạn do server đặt đúng một lần.
  next_poll_at timestamptz NOT NULL, -- Mốc cho lượt hỏi hợp lệ ở bất kỳ Gateway nào.
  decided_at timestamptz, -- Giờ ra quyết định, kể cả hết hạn hay lỗi thời.
  decided_by uuid, -- ID Administrator, NULL khi do hệ thống.
  issued_agent_id uuid REFERENCES agent, -- Bản cài đã cấp nếu duyệt thành công.
  token_failure_reason text, -- Lý do token mất hiệu lực khi duyệt.
  UNIQUE (install_id, public_key_sha256, token_id),
  CHECK (expires_at > created_at),
  CHECK (status IN ('pending', 'approved', 'rejected', 'expired', 'stale', 'token_unusable')),
  CHECK ((status = 'approved') = (issued_agent_id IS NOT NULL)),
  CHECK ((status = 'pending') = (decided_at IS NULL)),
  CHECK ((status = 'token_unusable') = (token_failure_reason IS NOT NULL)),
  CHECK (token_failure_reason IN ('TOKEN_INVALID', 'TOKEN_EXPIRED', 'TOKEN_EXHAUSTED'))
);
-- Một install_id chỉ có một hồ sơ chờ tại một thời điểm.
CREATE UNIQUE INDEX enrollment_request_one_pending ON enrollment_request (install_id)
  WHERE status = 'pending';

-- Tra một trang toàn bộ hồ sơ hoặc một trang giới hạn theo Máy.
CREATE INDEX enrollment_request_admin_page ON enrollment_request (created_at DESC, request_id);
CREATE INDEX enrollment_request_machine_page ON enrollment_request (machine_id, created_at DESC, request_id);

-- Enroll tạo và đọc hồ sơ. Chỉ các trường quyết định và nhịp hỏi được sửa.
GRANT SELECT, INSERT ON enrollment_request TO agent_management_runtime;
GRANT UPDATE (status, next_poll_at, decided_at, decided_by) ON enrollment_request TO agent_management_runtime;

-- +goose Down
DROP TABLE enrollment_request;
