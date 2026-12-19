-- +goose Up
-- Worker tra các dòng chưa gửi theo thứ tự thời điểm, bỏ qua lịch sử đã gửi.
CREATE INDEX iam_alert_outbox_pending ON iam_alert_outbox (occurred_at, occurrence_id)
  WHERE published_at IS NULL;

-- Sau INSERT, worker chỉ được đặt mốc đã gửi. ID và nội dung cảnh báo giữ nguyên.
REVOKE UPDATE ON iam_alert_outbox FROM identity_access_runtime;
GRANT UPDATE (published_at) ON iam_alert_outbox TO identity_access_runtime;

-- +goose Down
REVOKE UPDATE (published_at) ON iam_alert_outbox FROM identity_access_runtime;
GRANT UPDATE ON iam_alert_outbox TO identity_access_runtime;
DROP INDEX iam_alert_outbox_pending;
