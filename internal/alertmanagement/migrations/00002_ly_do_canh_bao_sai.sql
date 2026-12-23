-- +goose Up
-- "Cảnh báo sai" phải có lý do khác khoảng trắng (06.19 mục 4 và 5.2; người dùng,
-- 23/12/2026, Q16 của Phase 3). API đã kiểm; ràng buộc này giữ cho một lỗi trong
-- Go cũng không ghi được lịch sử thiếu lý do.
--
-- btrim không tham số chỉ cắt dấu cách, nên lý do toàn tab hay xuống dòng vẫn
-- lọt. Danh sách dưới là đúng bộ khoảng trắng mà Go cắt (unicode.IsSpace).
--
-- Bảng chỉ có dòng khi đã có API đổi trạng thái, tức là sau migration này, nên
-- việc kiểm dòng cũ không tốn gì.

-- Không chờ khoá vô hạn: có phiên nào đang giữ bảng thì migration lỗi và chạy lại.
SET LOCAL lock_timeout = '5s';
ALTER TABLE alert_status_change ADD CONSTRAINT alert_status_change_false_positive_reason CHECK (
  to_status <> 'false_positive' OR btrim(reason,
    E' \t\n\u000B\f\r\u0085\u00A0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200A\u2028\u2029\u202F\u205F\u3000') <> '');

-- +goose Down
SET LOCAL lock_timeout = '5s';
ALTER TABLE alert_status_change DROP CONSTRAINT alert_status_change_false_positive_reason;
