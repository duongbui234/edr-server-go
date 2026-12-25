-- Sổ lệnh của Agent (LLD 9.3 mục 7). Sổ là gốc: Agent ghi mã lệnh ở đây trước
-- khi xác nhận và trước khi quét, nên nhận lại cùng mã không quét lần hai. Bản
-- ghi trên hàng đợi luồng COMMAND_RESULT chỉ là ảnh chụp của dòng này.
-- +goose Up
CREATE TABLE command (
  ordinal        INTEGER PRIMARY KEY AUTOINCREMENT, -- Thứ tự nhận: lệnh tới trước làm trước, và chọn lệnh cũ nhất để xoá.
  command_id     TEXT NOT NULL UNIQUE, -- Mã lệnh từ server, khoá bỏ trùng.
  scan_mode      INTEGER NOT NULL, -- Số của ScanMode, giữ cả số lạ để báo Lỗi sau khi khởi động lại.
  expires_at_ms  INTEGER NOT NULL, -- Hạn theo giờ server, mili giây Unix.
  state          INTEGER NOT NULL CHECK (state BETWEEN 1 AND 5), -- Số của CommandState.
  started_at_ms  INTEGER NOT NULL DEFAULT 0, -- Giờ Máy lúc bắt đầu quét; 0 khi chưa.
  finished_at_ms INTEGER NOT NULL DEFAULT 0, -- Giờ Máy lúc xong hoặc dừng; 0 khi chưa.
  reason         INTEGER NOT NULL DEFAULT 0, -- Số của CommandResultReason.
  detail         BLOB NOT NULL DEFAULT x'', -- Lời giải thích UTF-8, tối đa 1.000 ký tự.
  scan_id        TEXT NOT NULL DEFAULT '', -- Mã lần quét khi xong.
  num_files      INTEGER NOT NULL DEFAULT 0, -- Số tệp đã quét.
  num_detections INTEGER NOT NULL DEFAULT 0, -- Số phát hiện.
  queued_state   INTEGER NOT NULL DEFAULT 0, -- Trạng thái của ảnh chụp cuối đã xếp hàng; khác state nghĩa là còn nợ một ảnh chụp.
  queued_seq     INTEGER NOT NULL DEFAULT 0 -- Số của ảnh chụp đó trên luồng COMMAND_RESULT, so với mốc Ack để biết nó còn chờ gửi không.
);
-- +goose Down
DROP TABLE command;
