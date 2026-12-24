-- Truy vấn đã lưu của Event Search (LLD 9.9 mục 7; Q30, người dùng,
-- 24/12/2026). Người dùng lưu một câu tìm để chạy lại; truy vấn chia sẻ thì
-- cả đội thấy và chạy được bằng quyền của chính họ.

-- +goose Up
CREATE TABLE saved_query (
  query_id      uuid PRIMARY KEY,                                                      -- Do server cấp.
  owner_id      uuid NOT NULL,                                                         -- Người lưu, theo User ID của Identity & Access.
  owner_name    text NOT NULL,                                                         -- Tên đăng nhập lúc lưu, để hiện "của ai". Tên không cấp lại.
  name          text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),                  -- Tên người dùng đặt.
  query         text NOT NULL CHECK (length(query) BETWEEN 1 AND 8192),                -- Câu pipe nguyên văn. Mỗi lần chạy dịch lại.
  range_seconds integer NOT NULL CHECK (range_seconds BETWEEN 60 AND 2592000),         -- Độ dài khoảng giờ tính lùi từ lúc chạy, tối đa 30 ngày. Lưu giờ tuyệt đối thì tuần sau mở ra không còn gì.
  time_basis    text NOT NULL CHECK (time_basis IN ('event', 'received')),             -- Lọc theo giờ phát sinh hay giờ nhận.
  shared        boolean NOT NULL DEFAULT false,                                        -- true: cả đội thấy và chạy được.
  version       integer NOT NULL DEFAULT 1 CHECK (version > 0),                        -- Tăng mỗi lần sửa; sửa kèm số cũ thì bị từ chối.
  created_at    timestamptz NOT NULL DEFAULT now(),                                    -- Giờ PostgreSQL lúc tạo, chỉ để hiển thị.
  updated_at    timestamptz NOT NULL DEFAULT now()                                     -- Giờ PostgreSQL lúc sửa gần nhất, chỉ để hiển thị.
);
CREATE UNIQUE INDEX saved_query_owner_name ON saved_query (owner_id, lower(name));     -- Một người không có hai truy vấn cùng tên.
CREATE INDEX saved_query_shared ON saved_query (lower(name), query_id) WHERE shared;   -- Danh sách chia sẻ.

-- Role runtime đọc và ghi từng dòng; không đổi được khuôn bảng (ADR 0009).
REVOKE ALL ON saved_query FROM PUBLIC, event_search_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON saved_query TO event_search_runtime;

-- +goose Down
DROP TABLE saved_query;
