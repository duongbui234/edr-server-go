-- Lược đồ cho tình trạng lớp bảo vệ: công cụ quét và phần chặn tệp độc trên Máy có đang chạy không, đã tắt bao lâu, và
-- cảnh báo chờ gửi. Thiết kế: LLD 9.4 mục 23 (phiếu Phase 6 số 20). Một migration tạo đủ cả ba bảng, để cảnh báo riêng
-- (bước 2 của phiếu) và cảnh báo chung (bước 3) không phải sửa lược đồ.
-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá lâu hơn 5 giây; lỗi thì chạy lại migration.

-- Lớp bảo vệ của từng bản cài, theo Status gần nhất. Không có dòng: Agent chưa từng báo, trang hiện "Chưa biết".
CREATE TABLE agent_protection (
  agent_id    uuid PRIMARY KEY REFERENCES agent(agent_id), -- Bản cài.
  state       text NOT NULL CHECK (state IN ('on', 'off', 'error')), -- Trạng thái đã biết gần nhất.
  blank       boolean NOT NULL DEFAULT false, -- Status gần nhất không có trường này: trang hiện "Chưa biết", nhưng server vẫn nhớ trạng thái ở trên.
  reason      text CHECK (reason IN ('turned_off', 'service_stopped', 'engine', 'no_content', 'driver', 'other')), -- Chỉ có khi tắt hoặc lỗi.
  detail      text CHECK (char_length(detail) <= 1000), -- Lời của Agent, đã làm sạch.
  state_since timestamptz NOT NULL, -- Giờ nhận Status đầu tiên mang trạng thái này.
  was_on      boolean NOT NULL DEFAULT false, -- Bản cài này từng báo đang bật. Chưa từng thì thiếu bộ nhận diện được đếm riêng, ở missing_ms.
  counted     boolean NOT NULL GENERATED ALWAYS AS (state IN ('off', 'error') AND (reason <> 'no_content' OR was_on)) STORED, -- Trạng thái này có tính vào 15 phút không.
  bad_ms      bigint NOT NULL DEFAULT 0 CHECK (bad_ms >= 0), -- Đã tắt hoặc lỗi bao lâu trong đợt này.
  missing_ms  bigint NOT NULL DEFAULT 0 CHECK (missing_ms >= 0), -- Chưa từng bật, server có bản để giao, mà nối bao lâu rồi vẫn thiếu bộ nhận diện.
  good_ms     bigint NOT NULL DEFAULT 0 CHECK (good_ms >= 0), -- Đã bật bao lâu kể từ lần tắt gần nhất; đủ 5 phút thì đợt kết thúc.
  bad_from    timestamptz, -- Status đầu tiên nói tắt trong phiên này, kể từ lần bật gần nhất; NULL là không có.
  sure        boolean NOT NULL DEFAULT false, -- Đã chắc là đang tắt: nói vậy đủ 45 giây trong một phiên, hoặc ở ba phiên liền nhau, mà chưa lần nào nói bật.
  away_ms     bigint NOT NULL DEFAULT 0 CHECK (away_ms >= 0), -- Quãng mất kết nối ngay trước phiên này, còn tạm giữ: hai đầu đều nói tắt, nhưng lời sau có thể là lời cũ gửi lại.
  alerted_at  timestamptz, -- Đã cảnh báo cho đợt này; NULL là chưa.
  reported_at timestamptz NOT NULL, -- Giờ nhận của Status gần nhất, để tính quãng kế tiếp.
  session_id  uuid NOT NULL, -- Phiên đã nhận Status đó, theo câu ở LLD 9.4 mục 20. Hai Status cùng phiên nghĩa là Máy vẫn nối suốt quãng giữa.
  CHECK ((state IN ('off', 'error')) = (reason IS NOT NULL))
);
-- Máy đang tắt mà chưa cảnh báo. Không đưa reported_at vào chỉ mục: cột đó đổi mỗi phút, và PostgreSQL chỉ ghi tại chỗ được khi không cột nào
-- có mặt trong chỉ mục bị đổi.
CREATE INDEX agent_protection_waiting ON agent_protection (agent_id) WHERE state IN ('off', 'error') AND alerted_at IS NULL;

-- Một đợt nhiều Máy cùng tắt lớp bảo vệ: mọi Máy của đợt nằm trong một cảnh báo.
CREATE TABLE agent_protection_burst (
  burst_id   uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- Khoá gộp của cảnh báo chung.
  started_at timestamptz NOT NULL -- Giờ gộp của cảnh báo chung, để qua mốc đổi ngày vẫn là một cảnh báo.
);

-- Cảnh báo chờ gửi, và là lịch sử để đếm Máy trong một giờ. Một dòng là một Máy trong một cảnh báo.
CREATE TABLE agent_protection_alert (
  occurrence_id uuid PRIMARY KEY DEFAULT gen_random_uuid(), -- Mã của dòng.
  agent_id      uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài.
  -- Bốn cột dưới chép từ hồ sơ Agent lúc quyết định: đổi nhóm hay đổi tên sau đó không đổi người được xem cảnh báo.
  machine_id    uuid NOT NULL, -- Máy. Đếm theo cột này, vì cài lại Agent vẫn là một Máy.
  group_id      uuid NOT NULL, -- Người của nhóm này thấy được cảnh báo.
  hostname      text NOT NULL, -- Tên Máy.
  state         text NOT NULL CHECK (state IN ('off', 'error')), -- Bị tắt hay lỗi.
  reason        text NOT NULL, -- Vì sao, cùng các giá trị với agent_protection.
  bad_ms        bigint, -- Đã tắt, lỗi hoặc thiếu bộ nhận diện bao lâu. NULL: Máy im lặng, không ai biết đúng bao lâu (LLD 9.4 mục 20.1).
  burst_id      uuid REFERENCES agent_protection_burst(burst_id), -- NULL: cảnh báo riêng của Máy.
  occurred_at   timestamptz NOT NULL, -- Lúc đủ 15 phút.
  created_at    timestamptz NOT NULL DEFAULT clock_timestamp(), -- Lúc ghi dòng, để đợi 90 giây rồi mới gom lô.
  batch_id      uuid, -- Mã của bản tin chứa dòng này. Alert Management loại trùng theo mã này. NULL: chưa vào lô nào.
  published_at  timestamptz, -- Broker đã nhận; NULL là còn phải gửi.
  CHECK (burst_id IS NOT NULL OR batch_id IS NOT NULL) -- Cảnh báo riêng luôn có lô của nó.
);
CREATE INDEX agent_protection_alert_unsent ON agent_protection_alert (occurred_at) WHERE published_at IS NULL;
CREATE INDEX agent_protection_alert_batch ON agent_protection_alert (batch_id); -- Đọc cả lô để gửi.
CREATE INDEX agent_protection_alert_burst ON agent_protection_alert (burst_id, machine_id); -- Máy này đã ở trong đợt chưa, và mọi Máy của một đợt.
CREATE INDEX agent_protection_alert_alone ON agent_protection_alert (occurred_at) WHERE burst_id IS NULL; -- Cảnh báo riêng trong một giờ, để chép vào đợt.
CREATE INDEX agent_protection_alert_recent ON agent_protection_alert (occurred_at); -- Đếm Máy trong một giờ, và dọn.

GRANT SELECT, INSERT, UPDATE, DELETE ON agent_protection, agent_protection_burst, agent_protection_alert TO agent_management_runtime;

-- +goose Down
DROP TABLE agent_protection_alert, agent_protection_burst, agent_protection; -- Mất trạng thái; Status kế tiếp ghi lại khi nâng cấp lần nữa.
