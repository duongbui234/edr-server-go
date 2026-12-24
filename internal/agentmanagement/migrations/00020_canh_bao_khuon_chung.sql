-- Cảnh báo quản trị chuyển sang khuôn bản tin chung (06.19 mục 3.2, 14 bước 5),
-- khuôn có nhóm và tên Máy. Hai giá trị đó được chốt ngay trong giao dịch ra
-- quyết định, không tra lại lúc gửi: Máy đổi nhóm hay đổi tên sau đó không làm
-- cảnh báo cũ đổi người được xem.
--
-- Cả hai cột cho phép NULL. Dòng do bản cũ ghi và còn chờ gửi lúc nâng cấp có
-- NULL, và được gửi theo khuôn cũ. Quyền của agent_management_runtime cấp ở
-- mức bảng (SELECT, INSERT) nên đã bao hai cột này.

-- +goose Up
-- ADD COLUMN chỉ sửa danh mục, không viết lại bảng, nhưng cần khoá ACCESS
-- EXCLUSIVE. Hạn chờ để migration báo lỗi thay vì đứng sau một giao dịch dài
-- và chặn mọi lượt ghi cảnh báo phía sau nó.
SET LOCAL lock_timeout = '5s';
ALTER TABLE agent_alert_outbox ADD COLUMN group_id uuid, ADD COLUMN hostname text;

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE agent_alert_outbox DROP COLUMN group_id, DROP COLUMN hostname;
