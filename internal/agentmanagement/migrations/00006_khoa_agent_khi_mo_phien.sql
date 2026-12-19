-- +goose Up
-- PostgreSQL cần quyền UPDATE ít nhất một cột để lấy khoá dòng Agent.
-- Chỉ cấp trên vòng đời, là trường các giao dịch vòng đời sẽ cập nhật.
GRANT UPDATE (lifecycle) ON agent TO agent_management_runtime;

-- +goose Down
REVOKE UPDATE (lifecycle) ON agent FROM agent_management_runtime;
