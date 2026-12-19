-- Luồng dừng để đối soát (kế hoạch Phase 2, Q34; 06.1 "Lỗi và hành vi
-- reconnect"): Gateway trả SEQ_CONFLICT, INVALID_BATCH hoặc
-- UNSUPPORTED_VERSION thì gửi lại cùng dữ liệu không bao giờ qua được.
-- Simulator ghi lại việc dừng cùng tiến độ của luồng, giữ nguyên bản ghi
-- chưa Ack và không gửi luồng đó nữa, kể cả sau khi khởi động lại.

-- +goose Up
-- RejectCode làm luồng dừng (06.1): 0 = đang chạy; 3 = SEQ_CONFLICT; 4 =
-- UNSUPPORTED_VERSION; 5 = INVALID_BATCH. Bỏ dừng cần thao tác có kiểm soát
-- của người vận hành (chưa có lệnh trong lab).
ALTER TABLE stream_progress ADD COLUMN stopped_code INTEGER NOT NULL DEFAULT 0
  CHECK (stopped_code IN (0, 3, 4, 5));
-- first_seq của lô bị từ chối, để đối soát biết bắt đầu từ bản ghi nào;
-- 0 khi luồng đang chạy.
ALTER TABLE stream_progress ADD COLUMN stopped_at_seq INTEGER NOT NULL DEFAULT 0
  CHECK (stopped_at_seq >= 0);

-- +goose Down
ALTER TABLE stream_progress DROP COLUMN stopped_at_seq;
ALTER TABLE stream_progress DROP COLUMN stopped_code;
