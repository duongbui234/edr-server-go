-- Gateway đọc và cập nhật mốc nhận khi nhận Hello và trước khi trả Ack (06.1).
-- Phase 0 chưa ghi khoảng mất, nên quyền trên agent_receive_gap được cấp ở
-- migration của phase bắt đầu sử dụng bảng đó.

-- +goose Up
GRANT SELECT, INSERT ON agent_receive_cursor TO agent_gateway_runtime;
GRANT UPDATE (acked_seq) ON agent_receive_cursor TO agent_gateway_runtime;

-- +goose Down
REVOKE UPDATE (acked_seq) ON agent_receive_cursor FROM agent_gateway_runtime;
REVOKE SELECT, INSERT ON agent_receive_cursor FROM agent_gateway_runtime;
