-- +goose Up
-- Chạy thử trên dữ liệu cũ (06.16 mục 3.2, 5): hai cột của việc loại preview mà bản
-- 00001 chưa có. Đề xuất của người viết, chưa chốt. Bảng scan_task đã có dữ liệu nên
-- ALTER phải chờ khoá độc quyền; quá 5 giây thì bỏ, không chặn mọi lượt quét đang chờ
-- sau nó.
SET LOCAL lock_timeout = '5s';
ALTER TABLE scan_task
  -- Đầu khoảng người dùng chọn, theo ingest_time. scan_from dời dần về scan_to, nên
  -- không giữ cột này thì không tính được tiến độ. Câu đếm cũng cần nó để biết phần
  -- nào của khoảng đã được trả về.
  ADD COLUMN range_from timestamptz,
  -- Số cảnh báo dự kiến: số ID cảnh báo khác nhau trong sổ khớp của lượt thử. Ghi ở
  -- đây vì dòng sổ khớp của lượt thử bị dọn sau 7 ngày, còn việc quét được giữ 90 ngày.
  ADD COLUMN alerts bigint NOT NULL DEFAULT 0 CHECK (alerts >= 0),
  -- Bản cũ của dịch vụ không tạo việc preview, nên ràng buộc này không chặn câu ghi nào
  -- của nó khi phải lùi bản.
  ADD CONSTRAINT scan_task_preview_range CHECK ((kind = 'preview') = (range_from IS NOT NULL));

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE scan_task
  DROP CONSTRAINT scan_task_preview_range,
  DROP COLUMN alerts,
  DROP COLUMN range_from;
