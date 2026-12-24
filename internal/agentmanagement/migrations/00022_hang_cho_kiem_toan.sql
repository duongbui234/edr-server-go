-- Hàng chờ gửi bản sao kiểm toán lên topic audit để Identity & Access gom về
-- một chỗ (06.23 mục 8.3; ADR 0014). Trigger chép mọi đường ghi, kể cả câu
-- INSERT viết tay của đường phục hồi bằng chứng thu hồi khẩn cấp, lệnh
-- receive-hold (role agent_management_restore) và binary cũ còn chạy lúc nâng
-- cấp. Bản gốc vẫn ở audit_events.

-- +goose Up
SET LOCAL lock_timeout = '5s'; -- CREATE TRIGGER chặn ghi audit_events; không chờ khoá lâu.

CREATE TABLE audit_outbox (
  audit_id  uuid PRIMARY KEY,                                -- ID của dòng kiểm toán; key bản tin và khoá loại trùng.
  record    jsonb NOT NULL,                                  -- Đủ mọi cột của dòng kiểm toán, là thân bản tin.
  queued_at timestamptz NOT NULL DEFAULT clock_timestamp()   -- Giờ PostgreSQL lúc xếp hàng, cho thứ tự gửi.
);
CREATE INDEX audit_outbox_queued_idx ON audit_outbox (queued_at, audit_id);

-- Chạy bằng quyền chủ bảng (SECURITY DEFINER): mọi role được thêm dòng kiểm
-- toán đều xếp được hàng mà không cần quyền trên audit_outbox, và runtime không
-- tự chèn được bản tin. search_path cố định để hàm không gọi nhầm bảng trùng
-- tên. Xếp hàng lỗi thì câu INSERT kiểm toán lỗi theo, nên thao tác bị huỷ.
-- +goose StatementBegin
CREATE FUNCTION audit_enqueue() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
BEGIN
  INSERT INTO audit_outbox (audit_id, record) VALUES (NEW.id, to_jsonb(NEW));
  RETURN NULL; -- Trigger AFTER bỏ qua giá trị trả về.
END $$;
-- +goose StatementEnd
CREATE TRIGGER audit_events_enqueue AFTER INSERT ON audit_events
  FOR EACH ROW EXECUTE FUNCTION audit_enqueue();

REVOKE ALL ON audit_outbox FROM PUBLIC, agent_management_runtime;
-- UPDATE một cột chỉ để SELECT ... FOR UPDATE; runtime không sửa được thân bản tin.
GRANT SELECT, DELETE, UPDATE (queued_at) ON audit_outbox TO agent_management_runtime;

-- +goose Down
DROP TRIGGER audit_events_enqueue ON audit_events;
DROP FUNCTION audit_enqueue();
DROP TABLE audit_outbox;
