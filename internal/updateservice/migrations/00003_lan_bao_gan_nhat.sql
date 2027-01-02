-- Lần gần nhất báo được danh sách gói cho từng bên nhận (LLD 06.20 mục 8.4 và 11.1, ticket 07 Phase 6).

-- +goose Up
-- Thêm sẵn hai dòng để vòng báo chỉ cần UPDATE.
CREATE TABLE package_sync (
  receiver  text PRIMARY KEY CHECK (receiver IN ('agent_management', 'detection_engine')), -- Bên nhận.
  synced_at timestamptz -- Giờ Update Service lúc nhận được câu trả lời; NULL: chưa lần nào.
);
INSERT INTO package_sync (receiver) VALUES ('agent_management'), ('detection_engine');

GRANT SELECT, UPDATE (synced_at) ON package_sync TO update_service_runtime;

-- +goose Down
DROP TABLE package_sync; -- Quyền mất theo bảng. Up lại thì trang ghi "chưa lần nào" cho tới lượt báo kế tiếp.
