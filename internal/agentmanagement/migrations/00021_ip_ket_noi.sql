-- IP kết nối của Máy (06.1 "IP kết nối của Máy", 06.19 việc mở 9): địa chỉ
-- nguồn mà Agent Gateway thấy ở lần kết nối gần nhất, do bên đọc agent.status
-- ghi. Đặt ở bảng agent thay vì agent_session để tra theo lô bằng khoá chính,
-- và còn nguyên sau khi bản cài bị thay.

-- +goose Up
-- ADD COLUMN cho phép NULL chỉ sửa danh mục nhưng cần khoá ACCESS EXCLUSIVE;
-- hạn chờ để migration báo lỗi thay vì chặn việc mở phiên.
SET LOCAL lock_timeout = '5s';
ALTER TABLE agent ADD COLUMN connection_ip inet;
GRANT UPDATE (connection_ip) ON agent TO agent_management_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
REVOKE UPDATE (connection_ip) ON agent FROM agent_management_runtime;
ALTER TABLE agent DROP COLUMN connection_ip;
