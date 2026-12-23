-- +goose Up
-- Hai quyết định của đợt 2 (người dùng, 23/12/2026; 06.16 việc mở 17 và 18).
--
-- (1) alert_only: khoảng trống sinh ra khi luật đang Bật cảnh báo chỉ được quét khi
--     luật đang Bật. Không có cột này thì người chuyển luật sang Chạy thử để sửa làm đoạn
--     đó được quét mà không sinh cảnh báo. Dòng có từ trước giữ false.
-- (2) rule_day_group: số khớp trong ngày theo từng nhóm Máy, để người chỉ được xem một
--     số nhóm không đọc được số của nhóm khác. rule_day giữ nguyên, nên bản cũ của dịch
--     vụ vẫn ghi được khi phải lùi bản.
--
-- ALTER phải chờ khoá độc quyền; quá 5 giây thì bỏ, không chặn mọi lượt quét đang chờ sau nó.
SET LOCAL lock_timeout = '5s';
ALTER TABLE scan_task ADD COLUMN alert_only boolean NOT NULL DEFAULT false;

CREATE TABLE rule_day_group (
  rule_id uuid NOT NULL REFERENCES rule,
  scope text NOT NULL, -- Sổ khớp như rule_day: 'alert' hoặc 'trial'.
  day date NOT NULL, -- Ngày phát hiện, tính như rule_day.
  group_id uuid NOT NULL, -- Nhóm Máy lúc nhận sự kiện, như rule_match.group_id.
  matches bigint NOT NULL CHECK (matches >= 0),
  PRIMARY KEY (rule_id, scope, day, group_id)
);
-- UPDATE để cộng dồn, DELETE để dọn dòng cũ.
GRANT SELECT, INSERT, UPDATE, DELETE ON rule_day_group TO detection_engine_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s';
DROP TABLE rule_day_group;
ALTER TABLE scan_task DROP COLUMN alert_only;
