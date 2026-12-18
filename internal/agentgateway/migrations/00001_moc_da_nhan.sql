-- Mốc đã nhận của từng luồng và khoảng mất, trong database của Agent Gateway
-- (spec Phase 0, "Dữ liệu": Gateway sở hữu agent_receive_cursor).
--
-- Nguồn: LLD 06.1 (docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md),
-- mục "Tiến độ nhận PostgreSQL", chép nguyên văn. 06.1 đặt hai bảng ở Agent
-- Management; Phase 0 đặt ở Gateway theo spec Phase 0 ("Dữ liệu"). Phase 0
-- chỉ dùng queue_epoch và acked_seq; cột pending_* (giữ chỗ trước khi ghi
-- Redpanda) dùng từ việc 2.1, bảng agent_receive_gap từ Phase 2 (GapNotice,
-- đối chiếu epoch). Đổi lược đồ thì đổi 06.1 cùng lúc và thêm migration mới,
-- không sửa tệp này.

-- +goose Up
CREATE TABLE agent_receive_cursor (
  agent_id                uuid        NOT NULL,
  stream                  smallint    NOT NULL CHECK (stream BETWEEN 1 AND 5),
  queue_epoch             bytea       NOT NULL CHECK (octet_length(queue_epoch) = 16),
  acked_seq               bigint      NOT NULL DEFAULT 0 CHECK (acked_seq >= 0),
  pending_first_seq       bigint,
  pending_last_seq        bigint,
  pending_fingerprint     bytea,
  pending_group_id        uuid,
  pending_received_at     timestamptz,
  PRIMARY KEY (agent_id, stream),
  CHECK (
    (
      pending_first_seq IS NULL AND pending_last_seq IS NULL
      AND pending_fingerprint IS NULL
      AND pending_group_id IS NULL AND pending_received_at IS NULL
    )
    OR (
      pending_first_seq >= 1
      AND pending_first_seq::numeric <= acked_seq::numeric + 1
      AND pending_last_seq > acked_seq
      AND pending_last_seq >= pending_first_seq
      AND octet_length(pending_fingerprint) = 32
      AND pending_group_id IS NOT NULL AND pending_received_at IS NOT NULL
    )
  )
);

-- kind: 1 agent khai báo bằng GapNotice; 2 agent đổi queue_epoch;
--       3 mốc server thấp hơn mốc agent báo trong Hello.
CREATE TABLE agent_receive_gap (
  gap_id                  bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  agent_id                uuid        NOT NULL,
  stream                  smallint    NOT NULL CHECK (stream BETWEEN 1 AND 5),
  queue_epoch             bytea       NOT NULL CHECK (octet_length(queue_epoch) = 16),
  kind                    smallint    NOT NULL CHECK (kind BETWEEN 1 AND 3),
  first_seq               bigint      NOT NULL CHECK (first_seq >= 1),
  last_seq                bigint      CHECK (last_seq >= first_seq),
  dropped_records         bigint      CHECK (dropped_records >= 0),
  agent_reason            smallint,
  session_id              uuid        NOT NULL,
  recorded_at             timestamptz NOT NULL DEFAULT now(),
  CHECK ((kind = 1) = (agent_reason IS NOT NULL)),
  CHECK (kind = 2 OR last_seq IS NOT NULL)
);

CREATE INDEX agent_receive_gap_agent_time
  ON agent_receive_gap (agent_id, recorded_at DESC);

-- +goose Down
DROP TABLE agent_receive_gap;
DROP TABLE agent_receive_cursor;
