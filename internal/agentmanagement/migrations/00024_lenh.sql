-- +goose Up
-- Lệnh gửi xuống Agent (LLD 9.3 mục 4, ticket 03 Phase 4; người dùng duyệt 25/12/2026):
-- khả năng nhận lệnh của Agent, đợt lệnh, lệnh và lần quét gần nhất.
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá lâu hơn 5 giây; lỗi thì chạy lại migration.

ALTER TABLE agent
  -- Số của CommandKind mà Agent khai trong Hello của phiên gần nhất. Rỗng là chưa hỗ trợ lệnh nào.
  -- Lưu cả số server chưa biết, để nâng cấp server xong không phải chờ Agent khai lại.
  ADD COLUMN supported_commands int[] NOT NULL DEFAULT '{}'
    CONSTRAINT agent_supported_commands_size CHECK (cardinality(supported_commands) <= 32);

-- Một dòng cho mỗi yêu cầu tạo lệnh. Khoá chính chặn gửi lặp cùng yêu cầu.
CREATE TABLE agent_command_batch (
  batch_id       uuid PRIMARY KEY, -- Console sinh khi mở hộp thoại, giữ nguyên khi gửi lại.
  created_by     uuid NOT NULL, -- Người dùng, từ phiên Console đã xác thực.
  created_at     timestamptz NOT NULL, -- Giờ Agent Management.
  request_sha256 bytea NOT NULL CHECK (octet_length(request_sha256) = 32), -- Băm nội dung yêu cầu; cùng ID mà khác nội dung thì từ chối.
  results        jsonb NOT NULL DEFAULT '[]' -- Kết quả từng Máy đã trả, để lần gửi lại nhận đúng câu trả lời cũ.
);
CREATE INDEX agent_command_batch_age ON agent_command_batch (created_at); -- Xoá theo hạn lưu.

-- Mỗi dòng là một lệnh cho một bản cài.
CREATE TABLE agent_command (
  command_id        uuid PRIMARY KEY, -- Mã lệnh, cũng là khoá bỏ trùng trên Agent.
  batch_id          uuid NOT NULL, -- Đợt lệnh. Không đặt khoá ngoại để hai lượt xoá theo hạn không phụ thuộc nhau.
  agent_id          uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài nhận lệnh, không đổi.
  kind              text NOT NULL CHECK (kind IN ('scan')), -- Đợt 3 thêm loại khôi phục tệp.
  scan_mode         text NOT NULL CHECK (scan_mode IN ('quick', 'full')), -- Quét nhanh hay toàn bộ.
  alert_id          bytea CHECK (octet_length(alert_id) = 32), -- Cảnh báo đã dẫn tới lệnh; NULL khi tạo từ trang Máy.
  state             text NOT NULL DEFAULT 'pending' CHECK (state IN (
                      'pending', 'sent', 'received', 'running', -- Chưa kết thúc.
                      'succeeded', 'failed', 'interrupted', -- Kết quả thật do Agent báo.
                      'expired', 'cancelled', 'unknown')), -- Server tự kết luận.
  created_at        timestamptz NOT NULL, -- Giờ Agent Management.
  created_by        uuid NOT NULL, -- Người tạo.
  created_by_name   text NOT NULL, -- Tên đăng nhập lúc tạo, để danh sách không phải hỏi Identity & Access.
  agent_online      boolean NOT NULL, -- Agent có đang online lúc tạo không; chỉ dùng cho số đo ở mục 11.
  expires_at        timestamptz NOT NULL, -- Sau giờ này không gửi nữa.
  sent_at           timestamptz, -- Lần đầu giao cho Gateway.
  received_at       timestamptz, -- Server nhận tin đầu tiên của Agent về lệnh; mốc tính trần 7 ngày (Đ10).
  started_at        timestamptz, -- Giờ Agent bắt đầu quét, đã kẹp theo mục 5.2.
  finished_at       timestamptz, -- Giờ Agent quét xong hoặc dừng, đã kẹp.
  last_activity_at  timestamptz NOT NULL, -- Lần gần nhất gửi lệnh hoặc có tin của Agent; lúc tạo bằng created_at. Mốc tính im lặng 24 giờ.
  ended_at          timestamptz, -- Giờ server ghi trạng thái kết thúc.
  scan_id           text CHECK (char_length(scan_id) <= 128), -- Mã lần quét do Agent cấp, để tìm sự kiện của lần quét.
  num_files         bigint CHECK (num_files >= 0), -- Số tệp đã quét; NULL khi Agent không báo.
  num_detections    bigint CHECK (num_detections >= 0), -- Số phát hiện.
  reason            text, -- Mã lý do khi Lỗi, Bị gián đoạn, hoặc khi server kết luận Không rõ kết quả vì thu hồi, thay bản cài, khôi phục.
  detail            text CHECK (char_length(detail) <= 1000), -- Lời giải thích của Agent, đã cắt và bỏ ký tự điều khiển.
  cancel_reason     text CHECK (cancel_reason IN ('user', 'agent_replaced', 'certificate_revoked', 'database_restored')), -- Vì sao bị huỷ.
  cancelled_by      uuid, -- Người huỷ; NULL khi hệ thống tự huỷ.
  cancelled_by_name text, -- Tên đăng nhập của người huỷ.
  CHECK (expires_at > created_at), -- Hạn phải nằm sau lúc tạo.
  CHECK ((state IN ('pending', 'sent', 'received', 'running')) = (ended_at IS NULL)), -- Chưa kết thúc thì chưa có giờ kết thúc.
  CHECK (state <> 'cancelled' OR cancel_reason IS NOT NULL) -- Đã huỷ thì phải có lý do.
);
-- Tối đa một lệnh quét chưa kết thúc cho mỗi bản cài (Q12), kể cả khi mã có lỗi.
CREATE UNIQUE INDEX agent_command_one_open_scan ON agent_command (agent_id)
  WHERE kind = 'scan' AND state IN ('pending', 'sent', 'received', 'running');
CREATE INDEX agent_command_open ON agent_command (state, expires_at)
  WHERE state IN ('pending', 'sent', 'received', 'running'); -- Lượt quét hạn 30 giây một lần chỉ đọc lệnh chưa kết thúc.
CREATE INDEX agent_command_newest ON agent_command (created_at DESC, command_id DESC); -- Trang Lệnh và xoá theo hạn.
CREATE INDEX agent_command_by_agent ON agent_command (agent_id, created_at DESC, command_id DESC); -- Lịch sử lệnh trên trang Máy.
CREATE INDEX agent_command_by_batch ON agent_command (batch_id); -- Trang Lệnh lọc theo đợt vừa tạo.

-- Lần quét gần nhất của mỗi bản cài, lấy từ agent.scan. Gồm cả lần quét của Agent bản cũ và lần quét theo lịch.
CREATE TABLE agent_last_scan (
  agent_id       uuid PRIMARY KEY REFERENCES agent(agent_id), -- Một dòng mỗi bản cài.
  received_at    timestamptz NOT NULL, -- Giờ server giữ chỗ lô, so để biết báo cáo nào mới hơn.
  record_seq     bigint NOT NULL, -- Số bản ghi trên luồng SCAN, phân thứ tự trong cùng một lô.
  finished_at    timestamptz NOT NULL, -- Giờ quét xong theo Máy, kẹp không vượt received_at.
  num_files      bigint NOT NULL, -- Số tệp đã quét.
  num_detections bigint NOT NULL, -- Số phát hiện.
  source         text NOT NULL CHECK (source IN ('unknown', 'command', 'schedule')), -- Agent bản cũ là unknown.
  command_id     uuid -- Lệnh của chính bản cài này đã gây ra lần quét; không có khoá ngoại vì lệnh có thể đã bị xoá theo hạn.
);

GRANT SELECT, INSERT, DELETE ON agent_command, agent_command_batch TO agent_management_runtime;
GRANT UPDATE (state, sent_at, received_at, started_at, finished_at, last_activity_at, ended_at, scan_id,
              num_files, num_detections, reason, detail, cancel_reason, cancelled_by, cancelled_by_name)
  ON agent_command TO agent_management_runtime; -- Người tạo, Máy, loại và hạn không sửa được sau khi tạo.
GRANT UPDATE (results) ON agent_command_batch TO agent_management_runtime;
GRANT SELECT, INSERT, UPDATE ON agent_last_scan TO agent_management_runtime;
GRANT UPDATE (supported_commands) ON agent TO agent_management_runtime;

-- +goose Down
SET LOCAL lock_timeout = '5s'; -- Như phần Up: chờ khoá bảng agent lâu thì mọi lần mở phiên đứng theo.
DROP TABLE agent_last_scan, agent_command, agent_command_batch; -- Mất lịch sử lệnh.
ALTER TABLE agent DROP COLUMN supported_commands; -- Phiên sau sẽ khai lại.
