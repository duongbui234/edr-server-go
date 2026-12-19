-- Khoảng mất dữ liệu nhận (spec Phase 2, ticket 03). Bảng chép theo DDL của
-- LLD 06.1 (docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md), mục
-- "Tiến độ nhận PostgreSQL", giữ đủ chú thích; thêm khoá ngoại tới agent và
-- agent_session như 06.1 ghi ("Migration cuối gắn khóa ngoại theo schema
-- Agent Management được duyệt"). Ticket 03 ghi loại 2 và 3 khi mở phiên
-- (06.1 "Mở phiên và đối chiếu mốc"); loại 1 do DeclareGap ghi ở ticket 15.

-- +goose Up
-- kind: 1 agent khai báo bằng GapNotice; 2 agent đổi queue_epoch;
--       3 mốc server thấp hơn mốc agent báo trong Hello.
CREATE TABLE agent_receive_gap (
  gap_id                  bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY, -- Định danh nội bộ để Console và kiểm toán trỏ tới.
  agent_id                uuid        NOT NULL REFERENCES agent, -- Bản cài có khoảng mất.
  stream                  smallint    NOT NULL CHECK (stream BETWEEN 1 AND 5), -- Luồng có khoảng mất.
  queue_epoch             bytea       NOT NULL CHECK (octet_length(queue_epoch) = 16), -- Hàng đợi chứa khoảng; loại 2 là hàng đợi cũ.
  kind                    smallint    NOT NULL CHECK (kind BETWEEN 1 AND 3), -- Loại khoảng theo chú thích trên bảng.
  first_seq               bigint      NOT NULL CHECK (first_seq >= 1), -- Số đầu của khoảng, tính cả số này.
  last_seq                bigint      CHECK (last_seq >= first_seq), -- Số cuối; NULL khi chưa biết hàng đợi cũ dừng ở đâu.
  dropped_records         bigint      CHECK (dropped_records >= 0), -- Số bản ghi Agent báo đã bỏ, NULL khi không biết.
  agent_reason            smallint, -- Lý do Agent khai báo trong GapNotice.
  session_id              uuid        NOT NULL REFERENCES agent_session, -- Phiên đã ghi khoảng, để đối chiếu với log phiên.
  recorded_at             timestamptz NOT NULL DEFAULT now(), -- Giờ server ghi khoảng, dùng để sắp trên chi tiết Máy.
  CHECK ((kind = 1) = (agent_reason IS NOT NULL)), -- Chỉ khoảng do Agent khai báo mới có lý do của Agent.
  CHECK (kind = 2 OR last_seq IS NOT NULL) -- Chỉ khoảng đổi epoch không biết số cuối của hàng đợi cũ.
);

-- Chi tiết Máy đọc khoảng của từng bản cài, mới ghi trước.
CREATE INDEX agent_receive_gap_agent_time
  ON agent_receive_gap (agent_id, recorded_at DESC);

-- Quyền runtime của ticket 03. Mở phiên ghi khoảng loại 2 và 3; chi tiết Máy
-- đọc khoảng. Khoảng là dấu vết để kiểm nên runtime không sửa, không xoá.
-- Cột identity không cần quyền trên sequence riêng khi INSERT.
GRANT SELECT, INSERT ON agent_receive_gap TO agent_management_runtime;
-- Agent đổi hàng đợi thì OpenSession chuyển mốc của luồng sang epoch mới
-- (06.1: "đổi epoch là cập nhật hàng này, không thêm hàng"); ticket 01 chưa
-- cấp quyền đổi cột này.
GRANT UPDATE (queue_epoch) ON agent_receive_cursor TO agent_management_runtime;

-- +goose Down
REVOKE UPDATE (queue_epoch) ON agent_receive_cursor FROM agent_management_runtime;
DROP TABLE agent_receive_gap;
