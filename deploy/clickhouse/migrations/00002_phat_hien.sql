-- Chuẩn bị kho sự kiện cho Detection engine (06.16 mục 4.1 và 4.3): chỉ mục
-- để một lượt quét chỉ mở phần kho vừa ghi, và view trả mốc đọc an toàn.
--
-- migrate.sh chạy tệp này bằng tài khoản migration với --database edr. Mọi
-- câu chạy lại được, như 00001: ClickHouse không có giao dịch cho DDL, nên
-- lỗi giữa chừng thì lần chạy sau làm nốt.

-- Luật quét theo giờ ghi kho, còn events sắp theo nhóm rồi giờ phát sinh, nên
-- không có chỉ mục thì mỗi lượt quét đọc cả thời hạn lưu. minmax giữ giờ ghi
-- kho nhỏ nhất và lớn nhất của từng khối 8.192 dòng (GRANULARITY 1); khối nằm
-- ngoài lát quét thì không cần mở.
ALTER TABLE events ADD INDEX IF NOT EXISTS ix_ingest ingest_time TYPE minmax GRANULARITY 1;

-- ADD INDEX chỉ áp cho phần ghi sau đó; câu này dựng chỉ mục cho dữ liệu đã
-- có. Chạy nền và không chặn ghi: chưa xong thì lượt quét chậm hơn, kết quả
-- vẫn đúng. Chạy lại chỉ dựng lại chỉ mục.
ALTER TABLE events MATERIALIZE INDEX ix_ingest;

-- Mốc đọc an toàn (06.16 mục 4.1): mọi dòng có ingest_time nhỏ hơn horizon
-- đều đã đọc được. ingest_time là lúc view ghi chạy, còn dòng chỉ hiện ra khi
-- cả INSERT xong. Luật dời mốc theo giờ hiện tại sẽ đi qua các dòng chưa hiện
-- và bỏ sót chúng, không có lỗi nào báo. Vì vậy mốc dừng ở giờ bắt đầu của
-- INSERT cũ nhất còn chạy; không có INSERT nào thì bằng giờ hiện tại của kho.
--
-- horizon không bao giờ vượt giờ bắt đầu thật của INSERT: store_now lấy trước
-- khi đọc system.processes, và ceil làm tròn thời gian đã chạy lên mili giây.
-- Vì thế hai lần đọc liền nhau trong lúc một INSERT đang chạy có thể lệch
-- nhau vài mili giây, luôn về phía sớm hơn.
-- horizon tính từ store_now, không gọi now64 lần nữa: hai lần gọi trong một câu
-- có thể lệch nhau 1 ms, khi đó mốc muộn hơn cả giờ kho.
--
-- SQL SECURITY DEFINER: đọc system.processes và event_retention bằng quyền
-- của tài khoản migration, nên Detection engine chỉ cần SELECT trên view này.
CREATE VIEW IF NOT EXISTS ingest_horizon
DEFINER = CURRENT_USER SQL SECURITY DEFINER
AS SELECT
  now64(3, 'UTC') AS store_now, -- Giờ của kho, để đo mốc đang chậm bao xa.
  count() AS running_inserts, -- Số INSERT đang chạy; 0 thì horizon bằng store_now.
  store_now - toIntervalMillisecond(toInt64(ceil(maxOrDefault(elapsed) * 1000))) AS horizon, -- elapsed là số giây đã chạy; lấy INSERT chạy lâu nhất.
  (SELECT min(retention_seconds) FROM event_retention) AS shortest_retention, -- Mốc cũ hơn số giây này thì có thể đã mất một phần dữ liệu (06.16 mục 7).
  (SELECT max(retention_seconds) FROM event_retention) AS longest_retention -- Cũ hơn số giây này thì không còn gì để quét.
FROM system.processes
-- Chỉ Event sink ghi sự kiện. Thêm đường ghi mới vào events_raw thì phải thêm
-- tài khoản của nó ở đây, nếu không mốc không chờ INSERT của đường đó.
WHERE query_kind = 'Insert' AND user = 'edr_event_sink';
