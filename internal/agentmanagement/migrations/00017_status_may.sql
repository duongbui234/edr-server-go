-- +goose Up
-- Status mới nhất của mỗi bản cài (06.1 "Phân loại trên bus", việc mở 14,
-- đề xuất chưa chốt; LLD 9.1 mục 5.2). Agent là một bản cài, nên khoá
-- agent_id giữ đúng một Status cho bản cài; bản cài thay thế có agent_id
-- mới và hàng riêng. Chặng Agent của tình trạng thu thập đọc bảng này.
CREATE TABLE agent_status_report (
  agent_id uuid PRIMARY KEY REFERENCES agent, -- Bản cài đã gửi Status, từ key bus và chứng chỉ.
  queue_epoch bytea NOT NULL CHECK (octet_length(queue_epoch) = 16), -- Hàng đợi của Status đã áp.
  record_seq bigint NOT NULL CHECK (record_seq >= 1), -- Số gốc trên luồng STATUS; chỉ số lớn hơn trong cùng epoch được áp.
  received_at timestamptz NOT NULL, -- Giờ Agent Management giữ chỗ Status, theo đồng hồ của nó; tuổi số đo tính từ đây.
  pending_records bigint CHECK (pending_records >= 0), -- Bản ghi chờ gửi; NULL khi Agent chưa đo được hàng đợi.
  pending_payload_bytes bigint CHECK (pending_payload_bytes >= 0), -- Byte payload của các bản ghi đó.
  oldest_pending_age_ms bigint CHECK (oldest_pending_age_ms >= 0), -- Tuổi bản ghi chờ lâu nhất theo đồng hồ Agent.
  -- Ba số đo đi cùng nhau: có cả ba hoặc không có số nào.
  CHECK ((pending_records IS NULL) = (pending_payload_bytes IS NULL)
     AND (pending_records IS NULL) = (oldest_pending_age_ms IS NULL))
);

-- Runtime thêm và thay Status; không xoá vì hàng đi theo bản cài.
GRANT SELECT, INSERT ON agent_status_report TO agent_management_runtime;
GRANT UPDATE (queue_epoch, record_seq, received_at, pending_records, pending_payload_bytes, oldest_pending_age_ms)
  ON agent_status_report TO agent_management_runtime;
-- Status đổi tên Máy trong hồ sơ (Q41). Tên lúc nhận của sự kiện đã giữ chỗ
-- nằm ở agent_receive_pending và không đổi.
GRANT UPDATE (hostname) ON agent TO agent_management_runtime;

-- +goose Down
REVOKE UPDATE (hostname) ON agent FROM agent_management_runtime;
DROP TABLE agent_status_report;
