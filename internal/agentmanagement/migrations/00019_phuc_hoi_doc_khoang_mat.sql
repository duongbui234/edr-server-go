-- Lệnh đối soát thay khoảng chặn mọi epoch (khoảng NULL của Agent không đọc
-- được kho lúc lập phạm vi) bằng khoảng theo epoch khi kho đọc lại được
-- (quyết định của người dùng 20/12/2026; 06.1 Q50 "Cận chặn"; lượt sửa cuối
-- Phase 2). Trong lúc bị chặn, mốc của Agent chỉ dời được bằng Hello và mỗi
-- lần dời ghi một khoảng loại 3 ("mốc server lùi"); lệnh đọc các khoảng đó để
-- tính lại cận dưới bằng mốc lúc lập phạm vi.

-- +goose Up
-- Chỉ các cột lệnh cần: khoá tìm (agent_id, stream, queue_epoch, kind), số
-- đầu và giờ ghi. Không đọc lý do hay số bản ghi Agent khai báo, và không ghi
-- gì vào bảng khoảng mất.
GRANT SELECT (agent_id, stream, queue_epoch, kind, first_seq, recorded_at)
  ON agent_receive_gap TO agent_management_restore;

-- +goose Down
REVOKE SELECT (agent_id, stream, queue_epoch, kind, first_seq, recorded_at)
  ON agent_receive_gap FROM agent_management_restore;
