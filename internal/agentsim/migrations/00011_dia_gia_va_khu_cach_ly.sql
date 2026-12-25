-- Đĩa giả, khu cách ly và sổ cách ly của Agent (LLD 9.4 mục 7; ticket 27–32 Phase 4). Đĩa giả nằm chung tệp với sổ
-- cho gọn, nhưng mỗi thao tác trên đĩa là một giao dịch riêng, đúng như Agent thật: không giao dịch nào gồm được cả
-- việc chuyển tệp lẫn việc ghi sổ, nên bị giết ở giữa là ca phải xử lý được.
-- +goose Up

-- Đĩa của Máy. Gốc ổ đĩa ("C:") không có dòng nào; ổ nào cũng coi như có sẵn.
CREATE TABLE disk_node (
  id       INTEGER PRIMARY KEY AUTOINCREMENT, -- Mã tệp như của NTFS. AUTOINCREMENT để mã không bao giờ dùng lại: tệp bị thay bằng tệp khác cùng tên thì mã khác.
  path     TEXT NOT NULL, -- Đường dẫn thật, giữ nguyên hoa thường lúc tạo.
  path_key TEXT NOT NULL UNIQUE, -- path đã bỏ hoa thường: Windows không cho hai tên chỉ khác hoa thường.
  kind     TEXT NOT NULL CHECK (kind IN ('folder', 'file', 'link')), -- link: thư mục hay tệp thật ra dẫn tới target.
  target   TEXT NOT NULL DEFAULT '', -- Đích của liên kết; rỗng ở hai loại kia.
  content  BLOB NOT NULL DEFAULT x'', -- Nội dung tệp.
  owner    TEXT NOT NULL DEFAULT '', -- Chủ sở hữu, để thử việc trả lại khi khôi phục.
  acl      TEXT NOT NULL DEFAULT '', -- Quyền, dạng chuỗi SDDL của Windows; Agent chỉ chép lại.
  locked   INTEGER NOT NULL DEFAULT 0 CHECK (locked IN (0, 1)) -- 1: chương trình khác đang giữ, không đọc được để tính mã băm.
);

-- Sổ cách ly. Ghi trước khi đụng tới tệp: tệp đã chuyển mà sổ chưa có gì thì không còn ai biết chỗ cũ của nó.
CREATE TABLE quarantine_item (
  item_id           TEXT PRIMARY KEY, -- UUID, không dùng lại.
  state             INTEGER NOT NULL CHECK (state BETWEEN 1 AND 3), -- 1 đang chuyển vào, 2 đang giữ, 3 đã trả.
  file_id           INTEGER NOT NULL, -- Mã tệp trên đĩa (disk_node.id) lúc bị cách ly, để biết chỗ cũ có còn chính tệp đó không.
  path              TEXT NOT NULL, -- Tên thật của tệp lúc bị cách ly; khôi phục về đúng chỗ này.
  sha256            TEXT NOT NULL, -- 64 ký tự hex; rỗng khi tệp bị khoá nên chưa tính được.
  size              INTEGER NOT NULL, -- Cỡ tệp, byte.
  detection_type    TEXT NOT NULL, -- Vì sao bị cách ly.
  owner             TEXT NOT NULL, -- Chủ sở hữu cũ, trả lại khi khôi phục.
  acl               TEXT NOT NULL, -- Quyền cũ, trả lại khi khôi phục.
  quarantined_at_ms INTEGER NOT NULL -- Giờ Máy lúc bắt đầu cách ly, mili giây Unix.
);

-- Khu cách ly: tệp thật sự đang nằm trong thư mục riêng của Agent.
CREATE TABLE quarantine_file (
  item_id  TEXT PRIMARY KEY, -- Mục trong sổ.
  content  BLOB NOT NULL, -- Phần đã chép.
  complete INTEGER NOT NULL CHECK (complete IN (0, 1)) -- 0: bản chép dở, không tính là có tệp.
);

-- Việc các lệnh open-file, run-program giao cho lệnh session đang chạy trên cùng tệp trạng thái: chỉ tiến trình đó
-- giữ được số lần thử trong phút của chặn ứng dụng.
CREATE TABLE file_request (
  id     INTEGER PRIMARY KEY AUTOINCREMENT, -- Thứ tự yêu cầu.
  run    INTEGER NOT NULL CHECK (run IN (0, 1)), -- 1 chạy như một chương trình, 0 chỉ mở để đọc.
  path   TEXT NOT NULL, -- Đường dẫn người dùng mở, có thể đi qua liên kết.
  result TEXT -- FileAccess dạng JSON; NULL khi chưa ai làm.
);

-- Bảng nợ của báo cáo quét theo lịch nay giữ mọi bản ghi phải tới server mà chưa vào được hàng đợi.
ALTER TABLE owed_scan_report RENAME TO owed_record;
ALTER TABLE owed_record ADD COLUMN stream INTEGER NOT NULL DEFAULT 3; -- Luồng của bản ghi; mọi dòng cũ là luồng SCAN.
ALTER TABLE owed_record ADD COLUMN item_id TEXT NOT NULL DEFAULT ''; -- Mục cách ly mà bản ghi nói về; rỗng với báo cáo quét.

-- 0 là phiên bản thường của luồng. Bản kê cách ly ghi 2 và phải đi lô riêng (mục 8.1).
ALTER TABLE queue_record ADD COLUMN payload_version INTEGER NOT NULL DEFAULT 0;

-- Sổ lệnh giữ thêm lệnh khôi phục.
ALTER TABLE command ADD COLUMN kind INTEGER NOT NULL DEFAULT 1; -- Số của CommandKind; mọi dòng cũ là lệnh quét.
ALTER TABLE command ADD COLUMN item_id TEXT NOT NULL DEFAULT ''; -- Mục phải khôi phục.
ALTER TABLE command ADD COLUMN sha256 BLOB NOT NULL DEFAULT x''; -- Nội dung server cho phép khôi phục.

-- +goose Down
ALTER TABLE command DROP COLUMN sha256;
ALTER TABLE command DROP COLUMN item_id;
ALTER TABLE command DROP COLUMN kind;
ALTER TABLE queue_record DROP COLUMN payload_version;
ALTER TABLE owed_record DROP COLUMN item_id;
ALTER TABLE owed_record DROP COLUMN stream;
ALTER TABLE owed_record RENAME TO owed_scan_report;
DROP TABLE file_request;
DROP TABLE quarantine_file;
DROP TABLE quarantine_item;
DROP TABLE disk_node;
