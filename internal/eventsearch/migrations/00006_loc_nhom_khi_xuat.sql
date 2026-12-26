-- Nhóm đã chọn lúc xuất sự kiện (LLD 9.3 mục 23.4, ticket 23 Phase 4). Quyền trên bảng đã cấp ở 00005
-- gồm cả cột thêm sau.

-- +goose Up
SET LOCAL lock_timeout = '5s';
ALTER TABLE export_job ADD COLUMN filter_group_id uuid; -- Nhóm đã chọn lúc bấm Xuất, chỉ để hiện tên; NULL là không lọc. Quyền đọc vẫn theo all_groups và group_ids.
-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE export_job DROP COLUMN filter_group_id; -- Tệp đã xuất không đổi, chỉ mất dòng ghi nhóm.
