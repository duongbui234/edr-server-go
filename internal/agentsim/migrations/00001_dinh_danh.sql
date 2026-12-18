-- Trạng thái của agent giả lập, một tệp SQLite cho mỗi máy giả lập (spec
-- Phase 0, "Agent giả lập"). Migration này giữ định danh; hàng đợi bản ghi
-- và mốc Ack thêm ở ticket 06 và 09.

-- +goose Up
-- Định danh của máy giả lập. Đúng một dòng (id = 1).
CREATE TABLE identity (
  id            INTEGER PRIMARY KEY CHECK (id = 1),
  -- install_id sinh một lần lúc "cài", giữ qua các lần thử Enroll (06.11 bước 1).
  install_id    TEXT NOT NULL,
  -- GUID máy giả lập, gửi trong HostInfo.machine_guid.
  machine_guid  TEXT NOT NULL,
  -- Khoá riêng ECDSA P-384, DER PKCS#8. Sinh tại máy và không rời máy; mất
  -- thì máy phải đăng ký lại thành agent mới.
  private_key   BLOB NOT NULL,
  -- agent_id và chứng chỉ (DER) nhận từ Enroll; NULL khi chưa đăng ký xong.
  agent_id      TEXT,
  certificate   BLOB,
  enrolled_at   TEXT,
  -- Có agent_id thì phải có chứng chỉ và ngược lại; lưu dở một nửa thì lần
  -- chạy sau không biết đã đăng ký hay chưa.
  CHECK ((agent_id IS NULL) = (certificate IS NULL))
);

-- +goose Down
DROP TABLE identity;
