-- +goose Up
-- Bằng chứng TS-AUD-02 theo 06.23 mục 4. Dùng cùng schema nền với các dịch
-- vụ khác; details chỉ chứa bộ lọc tra cứu đã kiểm và số dòng công khai.
CREATE TABLE audit_events (
  id           uuid PRIMARY KEY,                 -- UUID bằng chứng của đúng một lần thao tác.
  occurred_at  timestamptz(0) NOT NULL,           -- Giờ đọc do Event Search chụp, tới giây.
  service      text NOT NULL,                     -- Danh tính service Event Search.
  event_type   text NOT NULL,                     -- Lượt đọc hoặc mốc vòng đời kiểm toán.
  actor_type   text NOT NULL CHECK (actor_type IN ('user', 'operator', 'system', 'agent', 'anonymous')),
  actor_id     text,                              -- Người dùng đã kiểm hoặc danh tính hệ thống.
  actor_ip     inet,                              -- IP người dùng do API Gateway quan sát.
  agent_id     uuid,                              -- Không dùng: chỉ đặt khi Agent là bên gọi.
  action       text NOT NULL,                     -- events.read hoặc hành động vòng đời kiểm toán.
  object_type  text NOT NULL,                     -- event hoặc audit.
  object_id    text,                              -- Event ID khi đọc chi tiết hoặc tên hệ thống kiểm toán.
  outcome      text NOT NULL CHECK (outcome IN ('success', 'failure')),
  reason_code  text,                              -- Mã cố định cho kết quả không tìm thấy.
  operation_reason text,                          -- Giữ để cùng khuôn bảng TS-AUD-02.
  request_id   uuid NOT NULL,                     -- ID của đúng lượt HTTP do API Gateway cấp.
  details      jsonb,                             -- Bộ lọc, khoảng giờ và số dòng; không chứa nội dung.
  CHECK ((actor_type = 'anonymous') = (actor_id IS NULL)),
  CHECK ((actor_type = 'agent') = (agent_id IS NOT NULL)),
  CHECK ((outcome = 'failure') = (reason_code IS NOT NULL))
);

-- Role runtime của Event Search chỉ thêm bằng chứng: không đọc, sửa,
-- xoá hay làm trống được bảng kiểm toán (ADR 0009). Không cấp gì cho PUBLIC.
REVOKE ALL ON audit_events FROM PUBLIC, event_search_runtime;
GRANT INSERT ON audit_events TO event_search_runtime;

-- +goose Down
DROP TABLE audit_events;
