-- Lập và thu hẹp phạm vi chặn sau khôi phục PostgreSQL (06.1 "Mất dữ liệu
-- giữ chỗ sau khôi phục (Q50)"; ADR 0011; ticket 13 Phase 2).
--
-- Role agent_management_restore do bước cấp quyền tạo
-- (deploy/compose/postgres/restore-role.sql) trước migration. Chỉ lệnh
-- "edr-agent-management receive-hold restore|reconcile" dùng role này; hai
-- Gateway và tiến trình phục vụ không có quyền ghi bảng chặn (06.1 "Tiến độ
-- nhận PostgreSQL").

-- +goose Up
-- Giờ lập khoảng chặn, cho số đo tuổi của khoảng lâu nhất (06.1 Q50 bước 5;
-- LLD 9.1 mục 5.2). Khi đối soát tách một khoảng, phần còn lại giữ giờ lập
-- của khoảng gốc để tuổi không bị đặt lại. Hàng có trước migration nhận giờ
-- chạy migration.
ALTER TABLE agent_receive_hold ADD COLUMN created_at timestamptz NOT NULL DEFAULT now();

-- Bằng chứng mở rộng của kiểm toán: khoảng đã lập, đã mở hay còn giữ, epoch
-- đã thêm. Chỉ chứa Agent, luồng, epoch và số; không chứa nội dung sự kiện.
-- NULL với hàng cũ và các thao tác không cần.
ALTER TABLE audit_events ADD COLUMN details jsonb;

-- Lệnh phục hồi chỉ cần biết Agent nào có trong bản sao, không đọc hồ sơ.
GRANT SELECT (agent_id) ON agent TO agent_management_restore;
-- Thêm epoch thấy trong kho mà bản sao không có (chưa xác định hoặc đã nghỉ).
GRANT SELECT, INSERT ON agent_queue_epoch TO agent_management_restore;
-- PostgreSQL đòi quyền UPDATE trên ít nhất một cột để SELECT ... FOR UPDATE.
-- Đối soát khoá các hàng epoch theo thứ tự khoá của 06.1 để tuần tự với mở
-- phiên, giữ chỗ và xác nhận. Chỉ cột giờ nghỉ: CHECK của bảng buộc cột này
-- đi cùng state = 2, nên role không đổi được trạng thái epoch nào.
GRANT UPDATE (retired_at) ON agent_queue_epoch TO agent_management_restore;
-- Đọc mốc để tính cận dưới và kiểm lại khi mở; không dời mốc.
GRANT SELECT ON agent_receive_cursor TO agent_management_restore;
-- Dựng lại chỗ giữ cho số đã nhận còn cần gửi lại (06.1 Q50 bước 5); không
-- xoá chỗ giữ.
GRANT SELECT, INSERT ON agent_receive_pending TO agent_management_restore;
-- Lập, tách, thu hẹp và xoá khoảng chặn.
GRANT SELECT, INSERT, UPDATE, DELETE ON agent_receive_hold TO agent_management_restore;
-- Chỉ thêm bằng chứng, như role runtime.
GRANT INSERT ON audit_events TO agent_management_restore;

-- +goose Down
REVOKE ALL ON audit_events, agent_receive_hold, agent_receive_pending, agent_receive_cursor,
  agent_queue_epoch, agent FROM agent_management_restore;
ALTER TABLE audit_events DROP COLUMN details;
ALTER TABLE agent_receive_hold DROP COLUMN created_at;
