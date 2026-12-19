-- Bộ đếm bản ghi agent giả lập từ chối trước khi cấp số (kế hoạch Phase 2,
-- Q47; 06.1 "Hàng đợi simulator"). Agent thật báo các bộ đếm này trong
-- Status (04.2 mục 11); simulator giữ chúng qua các lần chạy như vùng dữ liệu
-- của Agent.

-- +goose Up
-- Một dòng cho mỗi cặp (luồng, lý do), tạo khi bản ghi đầu tiên bị từ chối.
CREATE TABLE record_rejection (
  -- Loại dữ liệu theo enum Stream của 06.1 (1 = TELEMETRY … 5 = COMMAND_RESULT).
  stream  INTEGER NOT NULL CHECK (stream BETWEEN 1 AND 5),
  -- Vì sao từ chối: 'too_large' = lô chỉ chứa bản ghi đó đã vượt 256 KiB
  -- (Q47). Hàng đợi đầy (Q21, ticket 15 của Phase 2) thêm lý do riêng.
  reason  TEXT NOT NULL CHECK (reason <> ''),
  -- Số bản ghi đã từ chối, chỉ tăng; bản ghi bị từ chối chưa có số nên
  -- không tạo khoảng trống và không có GapNotice.
  count   INTEGER NOT NULL CHECK (count >= 0),
  PRIMARY KEY (stream, reason)
);

-- +goose Down
DROP TABLE record_rejection;
