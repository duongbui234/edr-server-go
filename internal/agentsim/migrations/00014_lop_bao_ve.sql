-- Lớp bảo vệ của Máy giả lập (LLD 9.4 mục 21.1; ticket 20 Phase 6): công cụ quét đang chạy, bị tắt hay lỗi, và các
-- lúc Agent thật đổi cách báo (đang tắt, sắp ngủ, vừa thức dậy). Số 00013 để trống cho ticket 16 làm cùng lúc.
-- +goose Up

-- Đúng một dòng. Nằm trong tệp trạng thái để lệnh protection-* của tiến trình khác đổi được khi lệnh session đang chạy.
CREATE TABLE protection_layer (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  -- Trạng thái và lý do khi công cụ quét đang chạy như đã đặt: số của enum ProtectionState (1 bật, 2 tắt, 3 lỗi) và
  -- ProtectionReason (0 không có). Mặc định là đang bật, như một Máy vừa cài Agent.
  state  INTEGER NOT NULL DEFAULT 1,
  reason INTEGER NOT NULL DEFAULT 0,
  detail BLOB, -- Lời giải thích gửi nguyên byte, để thử phần server làm sạch.
  omit   INTEGER NOT NULL DEFAULT 0 CHECK (omit IN (0, 1)), -- 1: Agent bản cũ, Status không có trường này.
  -- Dấu dừng: giờ Máy (Unix ms) lúc Windows bắt đầu tắt hay ngủ, hoặc Agent được yêu cầu dừng; NULL khi không dừng.
  stopped_at_ms INTEGER,
  -- Vừa thức dậy: công cụ quét chạy lại từ giờ Máy này (Unix ms); NULL khi không trong lúc thức dậy.
  ready_at_ms INTEGER,
  wrong INTEGER NOT NULL DEFAULT 0 CHECK (wrong IN (0, 1)) -- 1: lần dừng hay thức dậy này làm sai Đ22.
);
INSERT INTO protection_layer (id) VALUES (1);

-- +goose Down
DROP TABLE protection_layer;
