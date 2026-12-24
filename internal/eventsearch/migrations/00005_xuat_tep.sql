-- Xuất tệp chạy nền của Event Search (LLD 9.9 mục 8; Đ4–Đ6, người dùng,
-- 24/12/2026). Mỗi việc đọc kho theo lô, ghi từng mảnh nén vào PostgreSQL cùng
-- vị trí đã đọc trong một giao dịch, nên bản khác làm tiếp được khi bản đang làm
-- chết. Tệp nằm trong PostgreSQL vì container chạy với ổ đĩa chỉ đọc và có thể
-- có nhiều bản.

-- +goose Up
-- Một lượt xuất. Giữ 24 giờ sau khi xong rồi xoá cả dòng lẫn tệp.
CREATE TABLE export_job (
  job_id        uuid PRIMARY KEY,
  owner_id      uuid NOT NULL,                                                           -- Chỉ người này tải được.
  all_groups    boolean NOT NULL,                                                        -- Phạm vi nhóm lúc tạo. Worker đọc bằng phạm vi này.
  group_ids     uuid[] NOT NULL DEFAULT '{}',                                              -- Các nhóm được xem khi không phải mọi nhóm.
  query         text NOT NULL CHECK (length(query) <= 8192),                             -- Câu pipe, đã ghép các ô lọc. Rỗng: mọi sự kiện trong khoảng.
  time_basis    text NOT NULL CHECK (time_basis IN ('event', 'received')),
  range_from    timestamptz NOT NULL,                                                    -- Khoảng đã chốt lúc tạo.
  range_to      timestamptz NOT NULL,                                                      -- Cận trên, không tính chính nó.
  format        text NOT NULL CHECK (format IN ('csv', 'jsonl')),                          -- Định dạng tệp người dùng chọn.
  state         text NOT NULL CHECK (state IN ('queued', 'running', 'done', 'failed', 'cancelled')), -- Trạng thái của việc; ba trạng thái cuối không đổi nữa.
  reason        text,                                                                    -- Mã lý do khi failed, ví dụ EXPORT_TOO_LARGE.
  row_count     bigint NOT NULL DEFAULT 0 CHECK (row_count BETWEEN 0 AND 100000),        -- Số sự kiện đã ghi vào tệp.
  byte_count    bigint NOT NULL DEFAULT 0 CHECK (byte_count >= 0),                       -- Cỡ sau nén, để so với trần chung.
  chunk_count   integer NOT NULL DEFAULT 0 CHECK (chunk_count >= 0),                       -- Số mảnh trong export_chunk.
  resume_time   timestamptz,                                                             -- Đã đọc xong tới giờ này; NULL khi chưa bắt đầu.
  resume_event  text,                                                                    -- Khoá phá hoà khi cùng giờ.
  holds         jsonb,                                                                   -- Phạm vi bị chặn đã dùng để dựng tệp (mục 8.4).
  failures      integer NOT NULL DEFAULT 0,                                              -- Số lần lỗi hạ tầng liên tiếp.
  claim_id      uuid,                                                                    -- Thẻ của lần nhận việc hiện tại.
  claimed_until timestamptz,                                                             -- Còn giữ hay còn hoãn tới giờ này.
  takeovers     integer NOT NULL DEFAULT 0,                                              -- Số lần nhận lại từ một bản đã chết.
  ingest_before timestamptz NOT NULL,                                                    -- Mốc dữ liệu theo đồng hồ kho, lấy lúc tạo.
  started_at    timestamptz,                                                             -- Lần nhận đầu; hạn 30 phút tính từ đây, không tính lúc xếp hàng.
  created_at    timestamptz NOT NULL DEFAULT now(),                                        -- Lúc bấm Xuất; worker làm việc cũ nhất trước.
  finished_at   timestamptz,                                                               -- Lúc xong, hỏng hay bị huỷ.
  expires_at    timestamptz,                                                               -- finished_at + thời gian giữ (mặc định 24 giờ).
  CHECK (range_from < range_to),
  CHECK (NOT (all_groups AND cardinality(group_ids) > 0)),
  CHECK ((state = 'failed') = (reason IS NOT NULL)),
  CHECK ((state IN ('done', 'failed', 'cancelled')) = (finished_at IS NOT NULL)),
  CHECK ((finished_at IS NULL) = (expires_at IS NULL)),
  CHECK (claim_id IS NULL OR claimed_until IS NOT NULL),                                 -- Có claimed_until mà không có thẻ: đang chờ thử lại.
  CHECK ((resume_time IS NULL) = (resume_event IS NULL))
);
CREATE UNIQUE INDEX export_job_one_open ON export_job (owner_id) WHERE state IN ('queued', 'running'); -- Mỗi người một việc chưa xong.
CREATE INDEX export_job_queue ON export_job (created_at) WHERE state IN ('queued', 'running');         -- Worker lấy việc cũ nhất.
CREATE INDEX export_job_expiry ON export_job (expires_at) WHERE expires_at IS NOT NULL;                -- Lượt dọn.

CREATE TABLE export_chunk (
  job_id uuid NOT NULL REFERENCES export_job ON DELETE CASCADE,                          -- Xoá việc là xoá tệp.
  seq    integer NOT NULL CHECK (seq > 0),                                               -- Thứ tự mảnh, từ 1.
  data   bytea NOT NULL CHECK (octet_length(data) <= 1048576),                           -- Một đoạn gzip độc lập.
  PRIMARY KEY (job_id, seq)
);
ALTER TABLE export_chunk ALTER COLUMN data SET STORAGE EXTERNAL; -- Đã nén, đừng để PostgreSQL nén lần nữa.

REVOKE ALL ON export_job, export_chunk FROM PUBLIC, event_search_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON export_job TO event_search_runtime;
GRANT SELECT, INSERT, DELETE ON export_chunk TO event_search_runtime;

-- +goose Down
DROP TABLE export_chunk;
DROP TABLE export_job;
