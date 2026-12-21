-- Giờ xếp hàng của từng bản ghi, để Status báo tuổi bản ghi chờ lâu nhất
-- (06.1 việc mở 14; LLD 9.1 mục 5.2, việc mở 6, đề xuất chưa chốt). Agent
-- thật đo bằng đồng hồ đơn điệu của nó; simulator lưu giờ của đồng hồ tiêm
-- vào State (mặc định đồng hồ hệ thống) để tuổi còn đúng qua restart.
-- +goose Up
-- Mili giây Unix lúc Enqueue ghi bản ghi. NULL với bản ghi xếp trước
-- migration này: tuổi bỏ qua chúng thay vì đoán một giờ không có thật.
ALTER TABLE queue_record ADD COLUMN enqueued_at_ms INTEGER CHECK (enqueued_at_ms IS NULL OR enqueued_at_ms >= 0);
-- +goose Down
ALTER TABLE queue_record DROP COLUMN enqueued_at_ms;
