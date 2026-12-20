-- Hàng đợi đầy (kế hoạch Phase 2, Q20–Q21; 06.1 "Hàng đợi simulator" và
-- "Khai báo khoảng đã bỏ"): simulator giữ tối đa một trần byte payload chờ
-- gửi cho mọi luồng, bỏ telemetry cũ nhất khi đầy và nhớ khoảng đã bỏ để
-- khai báo bằng GapNotice khi nối lại. Trần là cấu hình của tiến trình
-- (State.SetQueueLimit), không lưu trong tệp.

-- +goose Up
-- Số byte bản ghi chiếm trong payload của lô: tag trường 1 (1 byte), độ dài
-- varint của bản ghi và byte bản ghi, đúng như telemetryPayload ghép
-- (elementPayloadSize trong Go). length() của BLOB đếm byte. VIRTUAL: tính
-- khi đọc nên không tốn chỗ và không lệch được với item.
ALTER TABLE queue_record ADD COLUMN payload_bytes INTEGER GENERATED ALWAYS AS (
  1 + CASE
        WHEN length(item) < 128 THEN 1
        WHEN length(item) < 16384 THEN 2
        WHEN length(item) < 2097152 THEN 3
        WHEN length(item) < 268435456 THEN 4
        ELSE 5
      END + length(item)) VIRTUAL;

-- Tổng payload đang chờ gửi của mọi luồng, đúng một dòng. Ba trigger dưới
-- đây giữ tổng khớp mọi lần thêm, sửa, xoá bản ghi (xếp hàng, Ack, bỏ khi
-- đầy, hàng đợi mới), nên Enqueue đọc một dòng thay vì cộng lại cả bảng.
CREATE TABLE queue_usage (
  id             INTEGER PRIMARY KEY CHECK (id = 1),
  payload_bytes  INTEGER NOT NULL CHECK (payload_bytes >= 0)
);
-- Tệp có từ trước: tính tổng của các bản ghi đang chờ.
INSERT INTO queue_usage (id, payload_bytes)
  SELECT 1, coalesce(sum(payload_bytes), 0) FROM queue_record;

-- +goose StatementBegin
CREATE TRIGGER queue_record_usage_insert AFTER INSERT ON queue_record
BEGIN
  UPDATE queue_usage SET payload_bytes = payload_bytes + NEW.payload_bytes WHERE id = 1;
END;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TRIGGER queue_record_usage_delete AFTER DELETE ON queue_record
BEGIN
  UPDATE queue_usage SET payload_bytes = payload_bytes - OLD.payload_bytes WHERE id = 1;
END;
-- +goose StatementEnd

-- Bản ghi giữ nguyên byte tới khi có Ack (06.1) nên không code nào sửa item;
-- trigger này chỉ để tổng không lệch nếu sau này có.
-- +goose StatementBegin
CREATE TRIGGER queue_record_usage_update AFTER UPDATE OF item ON queue_record
BEGIN
  UPDATE queue_usage SET payload_bytes = payload_bytes - OLD.payload_bytes + NEW.payload_bytes WHERE id = 1;
END;
-- +goose StatementEnd

-- Khoảng simulator đã bỏ mà server chưa xác nhận (06.1 "Khai báo khoảng đã
-- bỏ"). Tối đa một khoảng mỗi luồng: Agent bỏ bản ghi cũ nhất, tức bản ngay
-- sau mốc hoặc ngay sau khoảng đang có, nên lần bỏ sau nối dài khoảng đó.
-- Ghi cùng giao dịch xoá bản ghi: tiến trình bị giết ngay sau khi bỏ thì lần
-- chạy sau vẫn khai báo đủ. Ack hay HelloResult cắt phần server đã nhận; hàng
-- đợi mới xoá khoảng cùng bản ghi.
CREATE TABLE queue_gap (
  stream     INTEGER PRIMARY KEY REFERENCES stream_progress (stream),
  -- Số đầu của khoảng: luôn bằng mốc đã lưu + 1.
  first_seq  INTEGER NOT NULL CHECK (first_seq >= 1),
  -- Số cuối của khoảng; bản ghi còn chờ của luồng bắt đầu từ last_seq + 1.
  last_seq   INTEGER NOT NULL CHECK (last_seq >= first_seq),
  -- GapReason của 06.1; simulator chỉ bỏ khi hàng đợi đầy (1 = QUEUE_FULL).
  reason     INTEGER NOT NULL CHECK (reason = 1)
);

-- +goose Down
DROP TABLE queue_gap;
DROP TRIGGER queue_record_usage_update;
DROP TRIGGER queue_record_usage_delete;
DROP TRIGGER queue_record_usage_insert;
DROP TABLE queue_usage;
ALTER TABLE queue_record DROP COLUMN payload_bytes;
