-- psql kết nối bằng superuser lab. Tên database và role do provision.sh đặt.
-- Lock ở database quản trị chặn hai lần cùng kiểm tra thiếu rồi tạo trùng.
SELECT pg_advisory_lock(hashtextextended(:'db', 0));
\getenv migration_pw MIGRATION_PASSWORD
\getenv runtime_pw RUNTIME_PASSWORD

SELECT format('CREATE ROLE %I', :'migration') WHERE NOT EXISTS
  (SELECT FROM pg_roles WHERE rolname = :'migration') \gexec
SELECT format('CREATE ROLE %I', :'runtime') WHERE NOT EXISTS
  (SELECT FROM pg_roles WHERE rolname = :'runtime') \gexec
ALTER ROLE :"migration" LOGIN PASSWORD :'migration_pw';
ALTER ROLE :"runtime" LOGIN PASSWORD :'runtime_pw';

-- Chặn kết nối tới database mới cho đến khi đã thu quyền mặc định của PUBLIC.
SELECT format('CREATE DATABASE %I OWNER %I ALLOW_CONNECTIONS false', :'db', :'migration')
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = :'db') \gexec
BEGIN;
ALTER DATABASE :"db" OWNER TO :"migration";
REVOKE ALL ON DATABASE :"db" FROM PUBLIC;
GRANT CONNECT ON DATABASE :"db" TO :"runtime";
ALTER DATABASE :"db" ALLOW_CONNECTIONS true;
COMMIT;

-- Đổi kết nối để chuyển các đối tượng bên trong database, gồm cả sổ phiên
-- bản goose, bảng, sequence và kiểu dữ liệu. Kết nối cũ nhả lock cấp database.
\connect :db
BEGIN;
SELECT EXISTS (SELECT FROM pg_roles WHERE rolname = :'legacy') AS has_legacy \gset
\if :has_legacy
  REASSIGN OWNED BY :"legacy" TO :"migration";
  REVOKE ALL ON DATABASE :"db" FROM :"legacy";
  ALTER ROLE :"legacy" NOLOGIN;
\endif
-- pg_database_owner sở hữu schema public trong PostgreSQL 16. Quyền trên
-- từng bảng do migration của service cấp, vì quyền ghi còn tuỳ bảng.
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO :"runtime";
COMMIT;
