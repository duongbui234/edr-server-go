-- Lượt tải gói lên theo LLD 06.20 mục 6.1 và 11.1 (tự duyệt, 30/12/2026; ticket 04).
-- Mỗi dòng là một lượt: gói đang gửi dở tới đâu, đã kiểm được gì, và kết thúc thế nào.

-- +goose Up
CREATE TABLE package_upload (
  upload_id       uuid PRIMARY KEY, -- Cũng là tên thư mục trong .staging.
  file_name       text NOT NULL CHECK (char_length(file_name) BETWEEN 1 AND 255), -- Chỉ để hiện và nhận ra khi gửi tiếp.
  size_bytes      bigint NOT NULL CHECK (size_bytes BETWEEN 1 AND 1074004341), -- 1 GiB cộng phần đầu dài nhất.
  received_bytes  bigint NOT NULL DEFAULT 0, -- Phần kế tiếp bắt đầu ở đây.
  state           text NOT NULL CHECK (state IN ('receiving', 'verifying', 'done', 'failed', 'cancelled', 'expired')),
  kind            text CHECK (kind IN ('agent', 'content', 'rules')), -- Sáu cột này có sau khi chữ ký số và manifest ở phần đầu tiên đã kiểm đúng.
  name            text,
  version         text,
  manifest_sha256 bytea CHECK (octet_length(manifest_sha256) = 32),
  released_at     timestamptz, -- Để trang hiện giờ phát hành khi còn đang gửi.
  file_count      integer,
  package_id      uuid REFERENCES package(package_id), -- Gói trong kho khi done.
  already_stored  boolean NOT NULL DEFAULT false, -- Đang verifying: băm lại tệp trong kho thay vì .staging. Khi done: kho đã có sẵn đúng gói này.
  signatures_added boolean NOT NULL DEFAULT false, -- Gói có sẵn được thêm chữ ký số mới.
  error_code      text, -- Mã ở mục 9.5 khi failed.
  error_detail    text NOT NULL DEFAULT '', -- Tên tệp sai, phiên bản cần có…
  created_by      uuid NOT NULL, -- Chỉ người này gửi tiếp được.
  created_by_name text NOT NULL,
  created_by_ip   inet, -- IP của người đó, cho kiểm toán ghi lúc gói vào kho.
  request_id      uuid NOT NULL, -- Yêu cầu HTTP đã mở lượt; nối kiểm toán.
  created_at      timestamptz NOT NULL, -- Giờ Update Service, như mọi mốc của bảng này.
  updated_at      timestamptz NOT NULL, -- Lần nhận gần nhất; quá 2 giờ thì hết hạn.
  CHECK (received_bytes BETWEEN 0 AND size_bytes),
  CHECK (state <> 'verifying' OR received_bytes = size_bytes OR already_stored), -- Kiểm lại gói đã có thì không cần nhận đủ.
  CHECK ((state = 'failed') = (error_code IS NOT NULL)),
  CHECK ((state = 'done') = (package_id IS NOT NULL)),
  CHECK (state <> 'done' OR received_bytes = size_bytes OR already_stored), -- Không gói nào vào kho khi chưa nhận đủ.
  CHECK (already_stored OR NOT signatures_added)
);
-- Cả hệ thống mỗi lúc một lượt (Đ3); lượt thứ hai vi phạm index này và nhận PACKAGE_UPLOAD_ACTIVE.
CREATE UNIQUE INDEX package_upload_one_active ON package_upload ((true)) WHERE state IN ('receiving', 'verifying');
CREATE INDEX package_upload_recent ON package_upload (created_at DESC); -- 10 lượt gần nhất trên trang.

GRANT SELECT, INSERT, UPDATE, DELETE ON package_upload TO update_service_runtime; -- DELETE: lượt kết thúc quá 30 ngày được dọn, bằng chứng lâu dài nằm ở kiểm toán.

-- +goose Down
DROP TABLE package_upload; -- Gỡ bảng là gỡ luôn quyền đã GRANT.
