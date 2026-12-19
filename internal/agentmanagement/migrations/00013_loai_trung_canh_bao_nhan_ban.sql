-- +goose Up
-- Mở phiên sai bản cài chỉ ghi cảnh báo nghi nhân bản khi Agent chưa có cảnh
-- báo cùng loại trong một giờ qua. Index phục vụ phép kiểm đó theo Agent, để
-- bảng outbox (không xoá dòng đã gửi) lớn dần mà phép kiểm vẫn không quét cả bảng.
CREATE INDEX agent_alert_outbox_by_agent ON agent_alert_outbox (agent_id, kind, occurred_at);

-- +goose Down
DROP INDEX agent_alert_outbox_by_agent;
