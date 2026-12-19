-- +goose Up
-- Tạo nhóm và cấp token là hai thao tác tách biệt. Bỏ quyền đổi tên cũ.
REVOKE UPDATE (name) ON agent_group FROM agent_management_runtime;
-- Thu hồi token chỉ ghi mốc thu hồi, ngoài cột lượt dùng đã cấp cho Enroll.
GRANT UPDATE (revoked_at) ON enrollment_token TO agent_management_runtime;
-- Khoá sắp xếp của API danh sách để PostgreSQL dừng khi đủ một trang.
CREATE INDEX agent_group_admin_page ON agent_group (created_at DESC, group_id);
CREATE INDEX enrollment_token_admin_page ON enrollment_token (created_at DESC, token_id);
CREATE INDEX enrollment_token_admin_group_page ON enrollment_token (group_id, created_at DESC, token_id);

-- +goose Down
DROP INDEX enrollment_token_admin_group_page;
DROP INDEX enrollment_token_admin_page;
DROP INDEX agent_group_admin_page;
REVOKE UPDATE (revoked_at) ON enrollment_token FROM agent_management_runtime;
GRANT UPDATE (name) ON agent_group TO agent_management_runtime;
