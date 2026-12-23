-- Cảnh báo khoá tạm tài khoản chuyển sang khuôn bản tin chung (06.19 mục 3.2,
-- 14 bước 5). Tên đăng nhập được chốt ngay trong giao dịch khoá.
--
-- Cột cho phép NULL. Dòng do bản cũ ghi và còn chờ gửi lúc nâng cấp có NULL, và
-- được gửi theo khuôn cũ. identity_access_runtime đã có SELECT, INSERT ở mức
-- bảng nên không cần cấp thêm; quyền UPDATE vẫn chỉ trên published_at.

-- +goose Up
-- ADD COLUMN chỉ sửa danh mục, không viết lại bảng, nhưng cần khoá ACCESS
-- EXCLUSIVE. Hạn chờ để migration báo lỗi thay vì chặn các lượt đăng nhập.
SET LOCAL lock_timeout = '5s';
ALTER TABLE iam_alert_outbox ADD COLUMN username text;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE iam_alert_outbox DROP COLUMN username;
