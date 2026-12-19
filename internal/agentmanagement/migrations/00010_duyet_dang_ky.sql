-- +goose Up
-- Một bộ đếm khoá tới commit để Gateway đọc theo after_seq mà không bỏ
-- sót thu hồi ở giao dịch lấy số trước nhưng commit sau.
CREATE TABLE certificate_revocation_clock (
  singleton boolean PRIMARY KEY CHECK (singleton), -- Chỉ một hàng cho cả danh sách.
  last_seq bigint NOT NULL CHECK (last_seq >= 0) -- Số cao nhất đã cấp và commit.
);
INSERT INTO certificate_revocation_clock (singleton, last_seq)
SELECT true, COALESCE(max(revocation_seq), 0) FROM agent_certificate;
GRANT SELECT ON certificate_revocation_clock TO agent_management_runtime;
GRANT UPDATE (last_seq) ON certificate_revocation_clock TO agent_management_runtime;
REVOKE USAGE ON SEQUENCE certificate_revocation_seq FROM agent_management_runtime;

-- Cho phép nối lịch sử và ghi kết quả duyệt, không sửa dữ kiện của hồ sơ gốc.
GRANT UPDATE (replaced_by) ON agent TO agent_management_runtime;
GRANT UPDATE (issued_agent_id, token_failure_reason) ON enrollment_request TO agent_management_runtime;

-- +goose Down
REVOKE UPDATE (issued_agent_id, token_failure_reason) ON enrollment_request FROM agent_management_runtime;
REVOKE UPDATE (replaced_by) ON agent FROM agent_management_runtime;
-- Nếu quay về CLI cũ, sequence tiếp tục sau mốc lớn nhất đã cấp.
SELECT setval('certificate_revocation_seq', GREATEST(last_seq, 1), last_seq > 0)
FROM certificate_revocation_clock WHERE singleton;
GRANT USAGE ON SEQUENCE certificate_revocation_seq TO agent_management_runtime;
DROP TABLE certificate_revocation_clock;
