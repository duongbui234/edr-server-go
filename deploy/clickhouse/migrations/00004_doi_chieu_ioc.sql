-- Cột đối chiếu IoC (LLD 06.17 mục 4): mã băm và IP đích chỉ có trong JSON, đọc JSON
-- của 7 ngày để đối chiếu lùi thì quá chậm.
--
-- migrate.sh chạy tệp này bằng tài khoản migration với --database edr. Câu chạy lại
-- được, như các tệp trước: ClickHouse không có giao dịch cho DDL.
--
-- ioc_keys giữ khoá 64 bit (halfMD5) của mọi giá trị có thể là IoC trong sự kiện: mã
-- băm của tệp ở process.file (class 1007), module.file (1005), job.file (1006), file
-- (1001 và loại khác), evidences[1].file (2004; mảng SQL đếm từ 1), cùng IP nguồn và
-- IP đích. Khoá chỉ để tìm nhanh, giá trị đầy đủ được so lại ở Detection engine, nên
-- hai giá trị trùng khoá không sinh cảnh báo sai. Giữ nguyên chuỗi mã băm làm kho lớn
-- thêm 32%, giữ khoá thêm 4,8%.
--
-- Mã băm đổi về chữ thường và IPv4 viết trong IPv6 đổi về IPv4, đúng dạng chuẩn mà
-- danh sách IoC lưu. Biểu thức trước halfMD5 phải giống iocValuesSQL ở
-- internal/eventread: lệch thì kho tìm ra sự kiện mà bên đọc không thấy giá trị.
--
-- Cột MATERIALIZED nên events_raw, view, VRL và Event sink không đổi. SELECT * không
-- gồm cột này. Sự kiện ghi trước migration được tính lại từ raw mỗi lần đọc.
ALTER TABLE events
  ADD COLUMN IF NOT EXISTS ioc_keys Array(UInt64) MATERIALIZED arrayMap(v -> halfMD5(v), arrayDistinct(arrayFilter(v -> v != '', arrayConcat(
    arrayMap(h -> lower(JSONExtractString(h, 'value')), arrayFlatten(arrayMap(f -> JSONExtractArrayRaw(f, 'hashes'), [
      JSONExtractRaw(raw, 'process', 'file'), JSONExtractRaw(raw, 'module', 'file'), JSONExtractRaw(raw, 'job', 'file'),
      JSONExtractRaw(raw, 'file'), JSONExtractRaw(raw, 'evidences', 1, 'file')]))),
    [ifNull(replaceRegexpOne(toString(src_ip), '^::ffff:([0-9.]+)$', '\\1'), ''),
     ifNull(replaceRegexpOne(toString(toIPv6OrNull(JSONExtractString(raw, 'dst_endpoint', 'ip'))), '^::ffff:([0-9.]+)$', '\\1'), '')]))));
