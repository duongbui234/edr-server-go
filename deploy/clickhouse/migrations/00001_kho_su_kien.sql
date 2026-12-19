-- Kho sự kiện của lab (06.4 mục 4; LLD 9.1 mục 3.2): Event sink INSERT vào
-- bảng đầu vào events_raw (engine Null, không giữ dòng), materialized view
-- events_raw_to_events chuyển từng khối sang bảng lịch sử events, đặt giờ ghi
-- kho, mã lần ghi và hạn lưu tính từ giờ nhận lần đầu. Event Search (ticket
-- 09) đọc events theo hợp đồng đọc của 06.4 mục 5.
--
-- migrate.sh chạy tệp này bằng tài khoản migration với --database edr. Mọi
-- câu chạy lại được (IF NOT EXISTS, INSERT có điều kiện), vì ClickHouse không
-- có giao dịch cho DDL: lỗi giữa chừng thì lần chạy sau làm nốt.

-- Thời hạn lưu theo luồng (Q16, Q27, Q36, Q51). View đọc bảng này ở mỗi khối
-- INSERT, nên đổi thời hạn không cần đổi DDL: migrate.sh đặt lại theo biến
-- EDR_EVENT_STORE_RETENTION_<LUỒNG>_SECONDS. Đổi thời hạn chỉ áp cho dòng ghi
-- sau đó. Đề xuất của người viết, chưa chốt (06.4 mục 4 ghi thời hạn cố định
-- trong view; ticket 08 cần thời hạn cấu hình được và rút ngắn được khi thử).
CREATE TABLE IF NOT EXISTS event_retention (
  stream Enum8('TELEMETRY' = 1, 'ALERT' = 2, 'SCAN' = 3), -- Luồng nguồn, cùng Enum với events.stream.
  retention_seconds UInt32 -- Số giây giữ dòng, tính từ received_at. 0 là lỗi cấu hình (view từ chối ghi).
) ENGINE = MergeTree
ORDER BY stream;

-- Mặc định của lab: telemetry 7 ngày, cảnh báo tại máy và lịch sử bảo vệ 90
-- ngày. Chỉ điền khi luồng chưa có dòng, để chạy lại không sinh dòng trùng
-- và không ghi đè thời hạn vận hành đã đặt.
INSERT INTO event_retention
SELECT stream, retention_seconds
FROM values('stream String, retention_seconds UInt32',
  ('TELEMETRY', 604800), ('ALERT', 7776000), ('SCAN', 7776000))
WHERE stream NOT IN (SELECT toString(stream) FROM event_retention);

-- Bảng đầu vào: Event sink chỉ có quyền INSERT vào đây. Engine Null không lưu
-- dòng nào; materialized view nhận từng khối và ghi sang events.
CREATE TABLE IF NOT EXISTS events_raw (
  event_id FixedString(64), -- ID theo 06.4 mục 2, hex SHA-256; Event sink kiểm khớp công thức trước khi ghi.
  agent_id UUID, -- Bản cài gửi sự kiện.
  group_id UUID, -- Nhóm lúc Agent Management giữ chỗ lần đầu.
  hostname String, -- Tên lúc giữ chỗ, chuỗi rỗng nghĩa là chưa biết.
  queue_epoch FixedString(32), -- Hex của epoch nguồn để chặn đúng hàng đợi khi restore.
  record_seq Int64, -- Số gốc trước khi lọc, dùng để loại cả khoảng bị chặn.
  stream Enum8('TELEMETRY' = 1, 'ALERT' = 2, 'SCAN' = 3), -- Chọn TTL theo nguồn đáng tin cậy.
  time DateTime64(3, 'UTC'), -- Giờ phát sinh trên Máy (OCSF time).
  received_at DateTime64(3, 'UTC'), -- Giờ nhận lần đầu, gốc của hạn lưu.
  class_uid UInt32, -- Extension Windows có mã 201004 vượt miền UInt16.
  activity_id UInt16, -- OCSF activity_id.
  status_id UInt16, -- OCSF status_id.
  severity_id UInt8, -- OCSF severity_id.
  ocsf_version LowCardinality(String), -- metadata.version, hiện là 1.4.0.
  user_name Nullable(String), -- user.name khi có; NULL là chưa quan sát được.
  src_ip Nullable(IPv6), -- src_endpoint.ip; IPv4 ở dạng IPv4-mapped IPv6.
  raw String -- JSON sự kiện đã chuẩn hoá, nguyên byte bản ghi events.norm.
) ENGINE = Null;

-- Bảng lịch sử: cùng cột với events_raw, sắp theo nhóm, giờ, Agent và ID như
-- 06.4 mục 4; mỗi ngày nhận một partition.
CREATE TABLE IF NOT EXISTS events AS events_raw
ENGINE = MergeTree
PARTITION BY toDate(received_at)
ORDER BY (group_id, time, agent_id, event_id);

-- Ba cột materialized view đặt cho mỗi lần ghi và cột nhãn IoC (06.17).
ALTER TABLE events
  ADD COLUMN IF NOT EXISTS ingest_time DateTime64(3, 'UTC'), -- Giờ ghi kho, đồng hồ ClickHouse; cả khối INSERT cùng giá trị.
  ADD COLUMN IF NOT EXISTS ingest_attempt_id UUID, -- Mã ngẫu nhiên từng dòng, phân biệt bản sao vật lý.
  ADD COLUMN IF NOT EXISTS expires_at DateTime64(3, 'UTC'), -- received_at + thời hạn của luồng lúc ghi.
  ADD COLUMN IF NOT EXISTS ioc_ids Array(String); -- Nhãn IoC, rỗng cho tới 06.17.

-- Làm tròn lên giây để TTL vật lý không xoá sớm phần mili giây cuối: TTL so
-- theo giây, toDateTime cắt mili giây, nên dòng hết hạn lúc x.999 sẽ bị xoá
-- từ giây x nếu không cộng 999 ms. Hợp đồng đọc lọc hạn lưu đủ mili giây.
ALTER TABLE events MODIFY TTL toDateTime(expires_at + INTERVAL 999 MILLISECOND) DELETE;

-- View ghi: mỗi khối INSERT vào events_raw thành các dòng events.
--
-- SQL SECURITY DEFINER với DEFINER là tài khoản migration tạo view: view đọc
-- event_retention và ghi events bằng quyền của tài khoản đó, nên Event sink
-- chỉ cần INSERT trên events_raw. Không ghi rõ thì ClickHouse 26.3 chạy view
-- bằng quyền của người INSERT.
--
-- Hạn lưu: LEFT JOIN thời hạn theo luồng. Luồng chưa có thời hạn (0) là lỗi
-- cấu hình: throwIf làm cả INSERT lỗi (HTTP 500, Event sink thử lại và
-- partition đứng tới khi sửa) thay vì ghi dòng hết hạn ngay hoặc lặng lẽ bỏ
-- dòng như INNER JOIN.
CREATE MATERIALIZED VIEW IF NOT EXISTS events_raw_to_events TO events
DEFINER = CURRENT_USER SQL SECURITY DEFINER
AS SELECT
  r.event_id AS event_id,
  r.agent_id AS agent_id,
  r.group_id AS group_id,
  r.hostname AS hostname, -- Giữ nguyên bối cảnh lần nhận đầu.
  r.queue_epoch AS queue_epoch, -- Giữ khoá nguồn để chặn cả bản sao khác nhóm.
  r.record_seq AS record_seq,
  r.stream AS stream,
  r.time AS time,
  r.received_at AS received_at,
  r.class_uid AS class_uid,
  r.activity_id AS activity_id,
  r.status_id AS status_id,
  r.severity_id AS severity_id,
  r.ocsf_version AS ocsf_version,
  r.user_name AS user_name,
  r.src_ip AS src_ip,
  r.raw AS raw,
  now64(3, 'UTC') AS ingest_time,
  generateUUIDv4() AS ingest_attempt_id,
  -- Ghi lại cùng ID vẫn dùng giờ nhận đầu tiên, kể cả khi qua nửa đêm.
  r.received_at + toIntervalSecond(
    p.retention_seconds + throwIf(p.retention_seconds = 0, 'event_retention chưa có thời hạn cho luồng của dòng')
  ) AS expires_at,
  CAST([], 'Array(String)') AS ioc_ids
FROM events_raw AS r
LEFT ANY JOIN event_retention AS p ON p.stream = r.stream;
