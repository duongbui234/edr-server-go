-- Hàng đợi gửi của agent giả lập (spec Phase 0, "Agent giả lập"; 06.1, "Hợp
-- đồng gửi và mở lại phiên"): queue_epoch, số thứ tự theo từng bản ghi, mốc
-- đã nhận Ack.

-- +goose Up
-- queue_epoch của hàng đợi. Đúng một dòng (id = 1). Sinh ngẫu nhiên lần đầu
-- và giữ nguyên tới khi hàng đợi bị tạo lại; epoch mới báo server rằng số
-- thứ tự bắt đầu lại từ 1 (06.1).
CREATE TABLE queue (
  id           INTEGER PRIMARY KEY CHECK (id = 1),
  queue_epoch  BLOB NOT NULL CHECK (length(queue_epoch) = 16)
);

-- Tiến độ của từng luồng (enum Stream của 06.1).
CREATE TABLE stream_progress (
  stream     INTEGER PRIMARY KEY CHECK (stream BETWEEN 1 AND 5),
  -- Số đã cấp cho bản ghi gần nhất; bản ghi kế tiếp nhận last_seq + 1.
  -- Giữ riêng vì bản ghi đã nhận Ack bị xoá khỏi queue_record.
  last_seq   INTEGER NOT NULL DEFAULT 0 CHECK (last_seq >= 0),
  -- Mốc server đã nhận (Ack, HelloResult); bản ghi tới mốc này đã bị xoá.
  acked_seq  INTEGER NOT NULL DEFAULT 0 CHECK (acked_seq >= 0 AND acked_seq <= last_seq)
);

-- Bản ghi chờ gửi. Giữ nguyên byte và số tới khi có Ack (06.1).
CREATE TABLE queue_record (
  stream   INTEGER NOT NULL REFERENCES stream_progress (stream),
  seq      INTEGER NOT NULL CHECK (seq >= 1),
  -- Một TelemetryItemV1 đã mã hoá protobuf; lô ghép các byte này nguyên văn.
  item     BLOB NOT NULL,
  PRIMARY KEY (stream, seq)
);

-- +goose Down
DROP TABLE queue_record;
DROP TABLE stream_progress;
DROP TABLE queue;
