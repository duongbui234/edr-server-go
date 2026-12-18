-- Agent giả lập ghi lại việc chứng chỉ bị thu hồi (spec Phase 0, ticket thu
-- hồi chứng chỉ): lần chạy sau dừng ngay, không nối lại Gateway.

-- +goose Up
-- Thời điểm agent nhận CERT_REVOKED (RFC 3339). Khác NULL thì agent không mở
-- phiên, không tải gói nữa; agent thật xử lý như lệnh huỷ đăng ký (04.3 mục
-- 9.7 bước 4), tức phải cài lại để đăng ký thành agent mới.
ALTER TABLE identity ADD COLUMN revoked_at TEXT;

-- +goose Down
ALTER TABLE identity DROP COLUMN revoked_at;
