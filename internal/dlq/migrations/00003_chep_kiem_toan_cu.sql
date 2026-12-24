-- Chép bản ghi kiểm toán có trước nâng cấp vào hàng chờ (người dùng,
-- 24/12/2026; 06.23 mục 8.3). Tách khỏi migration trước để khoá chặn ghi lúc
-- tạo trigger không kéo dài suốt thời gian chép.

-- +goose Up
-- queued_at lấy giờ của bản ghi, không phải giờ chép. Mốc đầy đủ không vượt giờ
-- xếp hàng của dòng chờ cũ nhất (06.23 mục 8.5), nên trong lúc gửi bù, trang
-- Kiểm toán không báo đầy đủ tới lúc nâng cấp khi bản ghi cũ còn chưa tới.
INSERT INTO audit_outbox (audit_id, record, queued_at)
SELECT a.id, to_jsonb(a), a.occurred_at FROM audit_events AS a
ON CONFLICT (audit_id) DO NOTHING; -- Dòng vừa được trigger xếp thì giữ nguyên.

-- +goose Down
-- Không xoá: dòng đã chép không tách được khỏi dòng trigger xếp, và lùi
-- migration trước sẽ bỏ cả bảng.
SELECT 1;
