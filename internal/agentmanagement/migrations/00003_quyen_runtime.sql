-- Quyền cho cấp token, đăng ký, mở phiên và thu hồi chứng chỉ (ADR 0009).
-- Khi thêm bảng hoặc thao tác nghiệp vụ, migration tương ứng tự cấp quyền.

-- +goose Up
GRANT SELECT, INSERT ON agent_group, enrollment_token, agent, agent_certificate TO agent_management_runtime;
-- Tạo token lấy lại nhóm có sẵn qua ON CONFLICT DO UPDATE name. Enroll khoá
-- dòng token bằng FOR UPDATE rồi tăng số lượt đã dùng.
GRANT UPDATE (name) ON agent_group TO agent_management_runtime;
GRANT UPDATE (used_count) ON enrollment_token TO agent_management_runtime;
-- CLI thu hồi cập nhật hai cột trong cùng câu lệnh, lấy thứ tự bằng nextval.
GRANT UPDATE (revoked_at, revocation_seq) ON agent_certificate TO agent_management_runtime;
GRANT USAGE ON SEQUENCE certificate_revocation_seq TO agent_management_runtime;

-- +goose Down
REVOKE USAGE ON SEQUENCE certificate_revocation_seq FROM agent_management_runtime;
REVOKE UPDATE (revoked_at, revocation_seq) ON agent_certificate FROM agent_management_runtime;
REVOKE UPDATE (used_count) ON enrollment_token FROM agent_management_runtime;
REVOKE UPDATE (name) ON agent_group FROM agent_management_runtime;
REVOKE SELECT, INSERT ON agent_group, enrollment_token, agent, agent_certificate FROM agent_management_runtime;
