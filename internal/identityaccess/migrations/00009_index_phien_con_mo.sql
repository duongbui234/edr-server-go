-- +goose NO TRANSACTION
-- Index cho lượt dọn phiên hết hạn (06.23 mục 8.8; người dùng, 24/12/2026):
-- lọc phiên còn mở đã quá hạn mà không quét cả bảng, mỗi phút một lần.
-- iam_sessions đã có dữ liệu nên index dựng bằng CONCURRENTLY, không chặn
-- đăng nhập và Check. Câu này không chạy được trong transaction (dòng đầu).

-- +goose Up
-- Lần dựng trước bị ngắt giữa chừng để lại index không dùng được; bỏ rồi dựng lại.
DROP INDEX CONCURRENTLY IF EXISTS iam_sessions_open_idx;
CREATE INDEX CONCURRENTLY iam_sessions_open_idx
  ON iam_sessions (least(idle_deadline, absolute_deadline)) WHERE ended_at IS NULL;

-- +goose Down
DROP INDEX CONCURRENTLY IF EXISTS iam_sessions_open_idx;
