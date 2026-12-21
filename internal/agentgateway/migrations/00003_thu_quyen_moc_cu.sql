-- Từ Phase 2, mốc nhận thuộc Agent Management (ADR 0010; spec Phase 2,
-- ticket 01): Gateway runtime không đọc hay ghi bảng mốc của mình nữa. Bảng
-- giữ nguyên trong đợt nâng cấp đầu (Q14) để lệnh "receive-cursor export" chép
-- sang Agent Management bằng role migration và để còn đối chiếu khi cần.
-- Thu quyền runtime để một Gateway Phase 1 còn sót không ghi tiếp vào bảng cũ,
-- tạo ra mốc thứ hai lệch với mốc của Agent Management.

-- +goose Up
REVOKE UPDATE (acked_seq) ON agent_receive_cursor FROM agent_gateway_runtime;
REVOKE SELECT, INSERT ON agent_receive_cursor FROM agent_gateway_runtime;

-- +goose Down
GRANT SELECT, INSERT ON agent_receive_cursor TO agent_gateway_runtime;
GRANT UPDATE (acked_seq) ON agent_receive_cursor TO agent_gateway_runtime;
