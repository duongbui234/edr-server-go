-- Chép bản ghi kiểm toán có trước nâng cấp vào hàng chờ (người dùng,
-- 24/12/2026; 06.23 mục 8.3). Tách khỏi migration trước để khoá chặn ghi lúc
-- tạo trigger không kéo dài suốt thời gian chép.

-- +goose Up
INSERT INTO audit_outbox (audit_id, record)
SELECT a.id, to_jsonb(a) FROM audit_events AS a
ON CONFLICT (audit_id) DO NOTHING; -- Dòng vừa được trigger xếp thì giữ nguyên.

-- +goose Down
-- Không xoá: dòng đã chép không tách được khỏi dòng trigger xếp, và lùi
-- migration trước sẽ bỏ cả bảng.
SELECT 1;
