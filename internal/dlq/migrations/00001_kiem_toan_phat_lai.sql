-- +goose Up
-- Bằng chứng TS-AUD-02 của công cụ DLQ (ticket 07 Phase 2; 06.4 mục 3: ghi
-- kiểm toán thao tác phát lại). Cùng cột và ràng buộc với audit_events của
-- Agent Management và Identity & Access, để platform/audit ghi được và Identity
-- & Access đọc chung một khuôn ở việc 3.5. Công cụ ghi mỗi lần phát lại một
-- dòng bắt đầu (phạm vi), một dòng mỗi bản ghi DLQ (kết quả) và một dòng kết
-- thúc, cùng request_id.
CREATE TABLE audit_events (
  id           uuid PRIMARY KEY,                 -- UUID bằng chứng của đúng một lần thao tác.
  occurred_at  timestamptz(0) NOT NULL,           -- Giờ quyết định theo đồng hồ của công cụ, tới giây.
  service      text NOT NULL,                     -- Luôn "edr-dlq": thành phần ghi bằng chứng.
  event_type   text NOT NULL,                     -- Loại sự kiện, ở đây "dlq_replay".
  actor_type   text NOT NULL CHECK (actor_type IN ('user', 'operator', 'system', 'agent', 'anonymous')),
  actor_id     text,                              -- Người thực hiện; công cụ ghi "cli:<UID>" do hệ điều hành xác định.
  actor_ip     inet,                              -- Không dùng: công cụ chạy cục bộ, không có kết nối vào.
  agent_id     uuid,                              -- Không dùng: chỉ đặt khi Agent là bên gọi.
  action       text NOT NULL,                     -- dlq.replay.start, dlq.replay.record hoặc dlq.replay.finish.
  object_type  text NOT NULL,                     -- dlq_range (phạm vi đã chọn) hoặc dlq_record (một bản ghi DLQ).
  object_id    text,                              -- Toạ độ "<topic>:<partition>:<offset>" hoặc phạm vi "<topic>:<partition>:<từ>-<tới>".
  outcome      text NOT NULL CHECK (outcome IN ('success', 'failure')),
  reason_code  text,                              -- Mã lý do cố định khi không phát lại được, không chứa nội dung bản ghi.
  operation_reason text,                          -- Không dùng ở công cụ DLQ; giữ để cùng khuôn bảng.
  request_id   uuid NOT NULL,                     -- Một lần chạy lệnh phát lại; cũng ghi vào header bản ghi phát lại.
  CHECK ((actor_type = 'anonymous') = (actor_id IS NULL)),
  CHECK ((actor_type = 'agent') = (agent_id IS NOT NULL)),
  CHECK ((outcome = 'failure') = (reason_code IS NOT NULL))
);

-- Role runtime (công cụ khi phát lại) chỉ thêm bằng chứng: không đọc, sửa,
-- xoá hay làm trống được bảng kiểm toán (ADR 0009). Không cấp gì cho PUBLIC.
REVOKE ALL ON audit_events FROM PUBLIC, dlq_runtime;
GRANT INSERT ON audit_events TO dlq_runtime;
