-- Tám cột tách riêng cho trang Sự kiện, luật và cây tiến trình (LLD 9.9 mục 3).
-- Không có cột thì tìm một dòng lệnh phải đọc và phân tích JSON của mọi sự
-- kiện; 24 giờ dữ liệu mất hơn 10 giây, 7 ngày thì quá hạn 30 giây.
--
-- migrate.sh chạy tệp này bằng tài khoản migration với --database edr. Mọi
-- câu chạy lại được, như 00001: ClickHouse không có giao dịch cho DDL, nên
-- lỗi giữa chừng thì lần chạy sau làm nốt.
--
-- Cột MATERIALIZED: kho tự tính từ raw lúc ghi, nên events_raw, view, VRL và
-- Event sink không đổi. Biểu thức giống hệt cách internal/pipe đọc JSON trước
-- khi có cột, kể cả NULL khi trường vắng mặt: "không có trường" và "trường
-- rỗng" là hai kết quả khác nhau của phép so (06.16 mục 3.3), nên cột phải là
-- Nullable. JSON cụt hay sai kiểu cho NULL chứ không làm lỗi lần ghi.
--
-- Dữ liệu ghi trước migration không có cột; kho tính lại từ raw khi đọc, chậm
-- như trước và không phải chạy lại gì. Sau thời hạn lưu của telemetry (7 ngày)
-- thì telemetry nào cũng có cột.
--
-- SELECT * không gồm cột MATERIALIZED: câu nào cần phải ghi tên cột
-- (internal/eventread, eligibleSQL và carried).
ALTER TABLE events
  -- process.name: tên tệp chạy của tiến trình.
  ADD COLUMN IF NOT EXISTS process_name Nullable(String) MATERIALIZED JSONExtract(raw, 'process', 'name', 'Nullable(String)'),
  -- process.cmd_line: dòng lệnh, thứ người trực hay tìm nhất.
  ADD COLUMN IF NOT EXISTS process_cmd_line Nullable(String) MATERIALIZED JSONExtract(raw, 'process', 'cmd_line', 'Nullable(String)'),
  -- process.file.path: đường dẫn đầy đủ của tệp chạy.
  ADD COLUMN IF NOT EXISTS process_file_path Nullable(String) MATERIALIZED JSONExtract(raw, 'process', 'file', 'path', 'Nullable(String)'),
  -- file.path: đường dẫn của tệp bị tạo, sửa, xoá hay quét.
  ADD COLUMN IF NOT EXISTS file_path Nullable(String) MATERIALIZED JSONExtract(raw, 'file', 'path', 'Nullable(String)'),
  -- dst_endpoint.ip: nơi máy kết nối tới. IPv4 thành ::ffff:a.b.c.d như cột src_ip, để
  -- so dải CIDR cùng một cách; chữ không phải IP cho NULL.
  ADD COLUMN IF NOT EXISTS dst_ip Nullable(IPv6) MATERIALIZED toIPv6OrNull(JSONExtractString(raw, 'dst_endpoint', 'ip')),
  -- process.pid: số hiệu tiến trình, để nối cha con trong cây tiến trình.
  ADD COLUMN IF NOT EXISTS process_pid Nullable(Int64) MATERIALIZED JSONExtract(raw, 'process', 'pid', 'Nullable(Int64)'),
  -- process.parent_process.pid: PID của tiến trình cha.
  ADD COLUMN IF NOT EXISTS parent_pid Nullable(Int64) MATERIALIZED JSONExtract(raw, 'process', 'parent_process', 'pid', 'Nullable(Int64)'),
  -- actor.process.pid: PID của tiến trình làm ra sự kiện (sửa tệp, mở kết nối…).
  ADD COLUMN IF NOT EXISTS actor_pid Nullable(Int64) MATERIALIZED JSONExtract(raw, 'actor', 'process', 'pid', 'Nullable(Int64)');
