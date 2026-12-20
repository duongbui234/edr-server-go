-- Role phục hồi của Agent Management (06.1 "Mất dữ liệu giữ chỗ sau khôi
-- phục (Q50)"; ticket 13 Phase 2). Chỉ lệnh "edr-agent-management
-- receive-hold restore|reconcile" dùng role này để lập và thu hẹp phạm vi
-- chặn; không service chạy lâu nào có mật khẩu của nó, kể cả hai Gateway.
-- Role không sở hữu bảng nào: quyền trên từng bảng do migration 00018 của
-- Agent Management cấp, nên migration phải chạy sau bước này.
--
-- psql kết nối bằng superuser lab vào database của Agent Management (cần cho
-- quyền trên schema); tên database và role do provision.sh đặt.
-- Lock chặn hai lần cấp quyền cùng thấy thiếu role rồi tạo trùng.
SELECT pg_advisory_lock(hashtextextended(:'restore', 0));
\getenv restore_pw RESTORE_PASSWORD

SELECT format('CREATE ROLE %I', :'restore') WHERE NOT EXISTS
  (SELECT FROM pg_roles WHERE rolname = :'restore') \gexec
-- Đặt lại mật khẩu mỗi lần chạy, như role migration và runtime.
ALTER ROLE :"restore" LOGIN PASSWORD :'restore_pw';
-- Chỉ kết nối được database này; PUBLIC đã bị thu quyền ở service.sql.
GRANT CONNECT ON DATABASE :"db" TO :"restore";
-- Thấy tên bảng trong schema public; quyền đọc, ghi từng bảng ở migration.
GRANT USAGE ON SCHEMA public TO :"restore";
