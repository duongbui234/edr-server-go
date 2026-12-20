-- +goose Up
-- Fixture giới hạn nhóm cho nghiệm thu Phase 2 (06.23 mục 7). M1 cấp toàn bộ
-- nhóm cho mọi tài khoản: tài khoản không có dòng nào ở đây vẫn có all_groups.
-- Khi có dòng, Check trả đúng các nhóm này để API Gateway, Agent Management và
-- Event Search lọc theo nhóm như khi có quản lý phạm vi thật.
-- Không có API hay màn hình nào ghi bảng: chỉ lab (superuser hoặc role
-- migration) chèn dòng khi dựng fixture.
CREATE TABLE iam_user_group_scope (
  user_id  uuid NOT NULL REFERENCES iam_users (id), -- Tài khoản bị giới hạn.
  group_id uuid NOT NULL,                           -- Nhóm Máy được xem; ID nhóm của Agent Management, không có khoá ngoại vì khác database.
  PRIMARY KEY (user_id, group_id)
);

-- Runtime chỉ đọc khi kiểm phiên. Không cấp quyền ghi để một lỗi ở service
-- không mở rộng được phạm vi của tài khoản.
REVOKE ALL ON iam_user_group_scope FROM PUBLIC, identity_access_runtime;
GRANT SELECT ON iam_user_group_scope TO identity_access_runtime;

-- +goose Down
DROP TABLE iam_user_group_scope;
