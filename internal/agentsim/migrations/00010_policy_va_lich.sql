-- Policy và lịch quét của Agent (LLD 9.3 mục 24; ticket 16, 17 Phase 4). Đĩa là gốc: Hello và
-- PolicyReport đọc chuỗi băm từ đây, lịch được đọc lại ở mỗi lần xét. Vì vậy Agent bị giết ở bất kỳ
-- lúc nào thì lần chạy sau dùng trọn bản cũ hoặc trọn bản mới.
-- +goose Up
CREATE TABLE policy_section (
  section INTEGER PRIMARY KEY, -- Số của PolicySection.
  digest  BLOB NOT NULL CHECK (length(digest) = 32), -- SHA-256 của content, cũng là phiên bản báo cho server (Đ11).
  content BLOB NOT NULL -- Nội dung nguyên văn server đã đẩy; rỗng là không cấu hình gì.
);

-- Kỳ quét gần nhất đã xử lý. Ghi cùng giao dịch với lịch mới, để không có lúc nào lịch mới đi với kỳ cũ.
CREATE TABLE scan_period (
  id     INTEGER PRIMARY KEY CHECK (id = 1), -- Đúng một dòng.
  day    INTEGER NOT NULL, -- Ngày địa phương của kỳ, số ngày từ 01/01/1970.
  starts INTEGER NOT NULL CHECK (starts BETWEEN 0 AND 2), -- Đã bắt đầu quét mấy lần; ghi trước khi quét (Đ19).
  done   INTEGER NOT NULL CHECK (done IN (0, 1)) -- 1 là đã xong hoặc đã bỏ, không quét nữa.
);

-- Báo cáo của lần quét theo lịch chưa vào được hàng đợi. Ghi cùng lúc kỳ thành đã xong, nên hàng đợi đầy
-- hay Agent dừng ngay sau đó cũng không mất báo cáo.
CREATE TABLE owed_scan_report (
  ordinal INTEGER PRIMARY KEY AUTOINCREMENT, -- Thứ tự quét xong.
  item    BLOB NOT NULL -- Một ScanItemV1 đã mã hoá.
);

-- Lý do của ảnh chụp cuối đã xếp hàng, đi cùng queued_state: lệnh đang ở Đã nhận mà chuyển sang chờ lịch
-- thì trạng thái không đổi nhưng vẫn phải báo lại.
ALTER TABLE command ADD COLUMN queued_reason INTEGER NOT NULL DEFAULT 0;
UPDATE command SET queued_reason = reason; -- Lệnh đã báo từ trước không bị báo lại.
-- +goose Down
ALTER TABLE command DROP COLUMN queued_reason;
DROP TABLE owed_scan_report;
DROP TABLE scan_period;
DROP TABLE policy_section;
