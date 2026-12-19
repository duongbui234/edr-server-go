-- Tiến độ nhận thuộc Agent Management từ Phase 2 (ADR 0010; spec Phase 2,
-- ticket 01). Ba bảng chép theo DDL của LLD 06.1
-- (docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md), mục "Tiến độ nhận
-- PostgreSQL", giữ đủ chú thích; thêm khoá ngoại tới agent như 06.1 ghi
-- ("Migration cuối gắn khóa ngoại theo schema Agent Management được duyệt").
-- Bảng khoảng mất (agent_receive_gap) và phạm vi chặn (agent_receive_hold)
-- thuộc ticket 03 và 13, tạo ở migration của ticket dùng chúng.
--
-- Bảng mốc cũ trong database của Agent Gateway giữ nguyên trong đợt nâng
-- cấp đầu (Q14); lệnh "receive-cursor import" chép mốc cũ sang đây bằng role
-- migration, không cấp quyền đọc chéo database (ADR 0002, ADR 0009).

-- +goose Up
-- Mọi hàng đợi gửi đã thấy của một Agent. Hàng đợi đã nghỉ không được mở lại,
-- để bản sao ảnh đĩa cũ của Agent không giữ chỗ lại các số đã nhận.
CREATE TABLE agent_queue_epoch (
  agent_id uuid NOT NULL REFERENCES agent,      -- Agent từ chứng chỉ đã xác thực.
  queue_epoch bytea NOT NULL CHECK (octet_length(queue_epoch) = 16), -- Epoch Agent gửi trong Hello.
  state smallint NOT NULL CHECK (state BETWEEN 1 AND 3), -- 1 hiện hành, 2 đã nghỉ, 3 chưa xác định: epoch mới nhất thấy trong kho sau restore.
  first_seen_at timestamptz NOT NULL,           -- Lần đầu server thấy epoch, dùng khi đối soát.
  retired_at timestamptz,                       -- Giờ chuyển sang đã nghỉ, NULL khi chưa nghỉ.
  PRIMARY KEY (agent_id, queue_epoch),        -- Một hàng cho mỗi hàng đợi; tạo lại hàng đợi chỉ thêm hàng mới.
  CHECK ((state = 2) = (retired_at IS NOT NULL)) -- Chỉ hàng đã nghỉ mới có giờ nghỉ.
);
-- Mỗi Agent có tối đa một hàng đợi hiện hành; giao dịch đổi epoch phải nghỉ hàng cũ trước.
CREATE UNIQUE INDEX agent_queue_epoch_current ON agent_queue_epoch (agent_id) WHERE state = 1;

-- Mỗi luồng chỉ có một mốc hiện hành, kể cả sau khi Agent đổi hàng đợi.
CREATE TABLE agent_receive_cursor (
  agent_id uuid NOT NULL REFERENCES agent,      -- Agent từ chứng chỉ đã xác thực.
  stream smallint NOT NULL CHECK (stream BETWEEN 1 AND 5), -- Dãy số riêng của luồng.
  queue_epoch bytea NOT NULL CHECK (octet_length(queue_epoch) = 16), -- Hàng đợi của Hello.
  acked_seq bigint NOT NULL DEFAULT 0 CHECK (acked_seq >= 0), -- Số liên tục cuối, 0 khi chưa nhận.
  last_event_received_at timestamptz,           -- Giờ nhận của phần sự kiện đã commit, không đổi do gap hay phục hồi.
  PRIMARY KEY (agent_id, stream),              -- Mỗi luồng một mốc; đổi epoch là cập nhật hàng này, không thêm hàng.
  UNIQUE (agent_id, stream, queue_epoch)       -- Đích của khoá ngoại từ chỗ giữ, ràng buộc chỗ giữ vào đúng hàng đợi.
);

-- Một hàng mỗi số chưa xác nhận để chia lại lô mà vẫn kiểm được nội dung.
CREATE TABLE agent_receive_pending (
  agent_id uuid NOT NULL,                       -- Cùng Agent với mốc, không lấy từ payload.
  stream smallint NOT NULL,                     -- Luồng phải trùng hàng tiến độ.
  queue_epoch bytea NOT NULL,                   -- Ngăn tái dùng chỗ giữ của epoch trước.
  record_seq bigint NOT NULL CHECK (record_seq >= 1), -- Số của phần tử trước khi lọc.
  fingerprint bytea NOT NULL CHECK (octet_length(fingerprint) = 32), -- SHA-256 của một phần tử.
  group_id uuid NOT NULL,                       -- Phạm vi đọc tại lần nhận đầu.
  hostname text NOT NULL CHECK (hostname = btrim(hostname, -- Rỗng nếu chưa biết lúc nhận, không tra lại khi gửi bù.
    U&'\0009\000A\000B\000C\000D\0020\0085\00A0\1680\2000\2001\2002\2003\2004\2005\2006\2007\2008\2009\200A\2028\2029\202F\205F\3000')), -- Cùng tập ký tự trắng của strings.TrimSpace như internal/agentmanagement/migrations/00004_may_va_ket_qua_dang_ky.sql.
  received_at timestamptz NOT NULL,             -- Giữ giờ nhận và hạn lưu khi gửi lại.
  PRIMARY KEY (agent_id, stream, queue_epoch, record_seq), -- Mỗi số giữ chỗ một lần trong một hàng đợi.
  -- Chỗ giữ chỉ tồn tại cho epoch đang nằm trong mốc của luồng. Vì vậy phải xoá chỗ giữ
  -- trước khi đổi epoch của mốc; epoch chưa có mốc chưa thể có chỗ giữ.
  FOREIGN KEY (agent_id, stream, queue_epoch)
    REFERENCES agent_receive_cursor (agent_id, stream, queue_epoch)
);

-- Quyền runtime của ticket 01: mở phiên tạo epoch và mốc của Agent mới; giữ
-- chỗ thêm hàng pending; xác nhận dời mốc, ghi giờ nhận sự kiện cuối và xoá
-- phần đã xác nhận. Đổi epoch của mốc (ticket 03) cấp ở migration của ticket
-- đó, để runtime không có quyền thừa.
GRANT SELECT, INSERT ON agent_queue_epoch TO agent_management_runtime;
-- PostgreSQL đòi quyền UPDATE trên ít nhất một cột để SELECT ... FOR UPDATE.
-- Khoá các hàng epoch theo thứ tự khoá của 06.1 cần quyền này; chỉ hai cột
-- trạng thái, cũng là hai cột ticket 03 đổi khi cho epoch cũ nghỉ.
GRANT UPDATE (state, retired_at) ON agent_queue_epoch TO agent_management_runtime;
GRANT SELECT, INSERT ON agent_receive_cursor TO agent_management_runtime;
GRANT UPDATE (acked_seq, last_event_received_at) ON agent_receive_cursor TO agent_management_runtime;
GRANT SELECT, INSERT, DELETE ON agent_receive_pending TO agent_management_runtime;

-- +goose Down
DROP TABLE agent_receive_pending;
DROP TABLE agent_receive_cursor;
DROP TABLE agent_queue_epoch;
