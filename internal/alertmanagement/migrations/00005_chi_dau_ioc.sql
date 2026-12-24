-- Chỉ dấu IoC của cảnh báo (LLD 06.17 mục 6, người dùng duyệt 24/12/2026; 06.19 mục 3.1 trường edr.ioc).
-- Alert Management chép từ bản tin vì IoC có thể đã bị xoá khỏi danh sách khi người trực mở cảnh báo.

-- +goose Up
-- ALTER phải chờ khoá độc quyền; quá 5 giây thì bỏ, không chặn mọi lượt đọc đang chờ sau nó.
SET LOCAL lock_timeout = '5s';

-- NULL cả ba với cảnh báo không phải của IoC. Cột mới không có mặc định nên không ghi lại bảng.
-- Quyền của role runtime cấp theo cả bảng alert ở 00001 nên không cần GRANT thêm.
-- Mọi ràng buộc đặt NOT VALID: PostgreSQL không quét bảng alert khi đang giữ khoá độc quyền. Dòng
-- cũ đều NULL ở ba cột nên đã đúng sẵn, còn dòng ghi từ nay vẫn bị kiểm.
ALTER TABLE alert
  ADD COLUMN ioc_kind text,     -- sha256, sha1, md5 hoặc ip.
  ADD COLUMN ioc_value text,    -- Giá trị đã khớp.
  ADD COLUMN ioc_lists text[],  -- Tên các danh sách có nó lúc khớp.
  ADD CONSTRAINT alert_ioc_kind_check CHECK (length(ioc_kind) BETWEEN 1 AND 16) NOT VALID,
  ADD CONSTRAINT alert_ioc_value_check CHECK (length(ioc_value) BETWEEN 1 AND 64) NOT VALID,
  ADD CONSTRAINT alert_ioc_lists_check CHECK (cardinality(ioc_lists) <= 5) NOT VALID,
  ADD CONSTRAINT alert_ioc_whole CHECK ((ioc_kind IS NULL) = (ioc_value IS NULL) AND (ioc_kind IS NULL) = (ioc_lists IS NULL)) NOT VALID;

-- +goose Down
SET LOCAL lock_timeout = '5s';
-- Mất tên danh sách của các cảnh báo đã nhận; phần còn lại của cảnh báo giữ nguyên.
ALTER TABLE alert DROP COLUMN ioc_kind, DROP COLUMN ioc_value, DROP COLUMN ioc_lists;
