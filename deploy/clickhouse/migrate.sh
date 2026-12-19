#!/bin/sh
# Chạy migration của kho sự kiện ClickHouse (06.4 mục 4) và đặt thời hạn lưu.
#
# Dùng: migrate.sh <thư mục migration>
#
# Service event-store-migrate của Compose chạy script này một lần mỗi lần
# dựng lab, bằng image ClickHouse đã ghim (có sẵn clickhouse-client) và tài
# khoản migration (deploy/clickhouse/users.d/edr-users.xml). Như
# redpanda-config với topic: dịch vụ chạy lâu (Event sink, Event Search) không
# nhận mật khẩu migration (ADR 0009 áp cho kho sự kiện).
#
# Kết nối: clickhouse-client đọc CLICKHOUSE_HOST, CLICKHOUSE_USER và
# CLICKHOUSE_PASSWORD từ môi trường; mật khẩu không đi qua tham số dòng lệnh
# nên không lộ trong danh sách tiến trình.
#
# Migration có phiên bản: mỗi tệp NNNNN_<tên>.sql chạy đúng một lần, theo thứ
# tự số; phiên bản đã chạy ghi trong edr.schema_migrations. ClickHouse không có
# giao dịch cho DDL, nên một tệp lỗi giữa chừng có thể đã tạo một phần đối
# tượng mà chưa được ghi phiên bản: mọi câu trong tệp phải chạy lại được (IF
# NOT EXISTS, INSERT có điều kiện) để lần chạy sau làm nốt. Chỉ một
# event-store-migrate chạy tại một thời điểm (Compose chạy một lần mỗi "up").
#
# Thời hạn lưu (06.4 mục 4; Q16, Q27, Q36, Q51): migration điền mặc định 7 ngày
# cho TELEMETRY, 90 ngày cho ALERT và SCAN vào edr.event_retention. Biến
# EDR_EVENT_STORE_RETENTION_<LUỒNG>_SECONDS (TELEMETRY, ALERT, SCAN) có giá trị
# thì đặt lại thời hạn của luồng đó, tính bằng giây; vắng hoặc rỗng thì giữ
# giá trị đang có. Thời hạn mới chỉ áp cho dòng ghi sau đó: hạn của dòng đã
# ghi giữ nguyên, phát lại không kéo dài thời hạn.
#
# Mã thoát: 0 khi xong; 2 khi cấu hình sai (thiếu tham số hay biến, thời hạn
# không phải số nguyên dương, tên tệp migration sai dạng), trước khi đụng tới
# kho; khác 0 khi clickhouse-client báo lỗi (lỗi in ra stderr, không có nội
# dung sự kiện).
set -eu

dir="${1:-}"
if [ -z "$dir" ] || [ ! -d "$dir" ]; then
  echo "dùng: migrate.sh <thư mục migration>" >&2
  exit 2
fi
# clickhouse-client tự đọc hai biến này; kiểm trước để báo rõ thay vì lỗi
# đăng nhập bằng user "default".
if [ -z "${CLICKHOUSE_USER:-}" ] || [ -z "${CLICKHOUSE_PASSWORD:-}" ]; then
  echo "đặt CLICKHOUSE_USER và CLICKHOUSE_PASSWORD của tài khoản migration" >&2
  exit 2
fi

# retention_override in thời hạn (giây) mà biến EDR_EVENT_STORE_RETENTION_$1_SECONDS
# yêu cầu, rỗng khi biến vắng hoặc rỗng. Giá trị phải là số nguyên dương vừa
# cột UInt32 (tối đa 4294967295 giây, khoảng 136 năm); sai thì thoát mã 2,
# đúng như thông báo (CODING_STANDARDS "Kiểm đúng như thông báo lỗi nói").
retention_override() {
  name="EDR_EVENT_STORE_RETENTION_$1_SECONDS"
  eval "value=\${$name:-}"
  [ -n "$value" ] || return 0
  case "$value" in
    # Chỉ chữ số, không bắt đầu bằng 0: loại "", "0", "-1", "1.5", "7d", "010".
    *[!0-9]* | 0*)
      echo "$name phải là số nguyên dương (giây), nhận '$value'" >&2
      exit 2
      ;;
  esac
  # Quá 10 chữ số hoặc lớn hơn UInt32 thì cột không chứa được.
  if [ "${#value}" -gt 10 ] || [ "$value" -gt 4294967295 ]; then
    echo "$name không được vượt 4294967295 giây, nhận '$value'" >&2
    exit 2
  fi
  echo "$value"
}

# Kiểm mọi cấu hình trước khi đụng tới kho: sai một biến thì không chạy gì.
telemetry_retention="$(retention_override TELEMETRY)"
alert_retention="$(retention_override ALERT)"
scan_retention="$(retention_override SCAN)"
for file in "$dir"/*.sql; do
  [ -e "$file" ] || { echo "không có tệp migration nào trong $dir" >&2; exit 2; }
  case "$(basename "$file")" in
    [0-9][0-9][0-9][0-9][0-9]_*.sql) ;;
    *) echo "tên tệp migration phải dạng NNNNN_<tên>.sql: $file" >&2; exit 2 ;;
  esac
done

# ch chạy một câu SQL ($1) và in kết quả dạng TSV. Mọi lời gọi dùng cùng
# tài khoản migration của môi trường.
ch() { clickhouse-client --query "$1"; }

# Database và bảng ghi phiên bản; tạo ở mọi lần chạy, IF NOT EXISTS nên vô hại.
ch "CREATE DATABASE IF NOT EXISTS edr"
ch "CREATE TABLE IF NOT EXISTS edr.schema_migrations (
  version UInt32, -- Số NNNNN ở đầu tên tệp.
  name String, -- Tên tệp, để đọc lịch sử.
  applied_at DateTime64(3, 'UTC') DEFAULT now64(3, 'UTC') -- Lúc chạy xong.
) ENGINE = MergeTree ORDER BY version"

applied=0
skipped=0
for file in "$dir"/*.sql; do
  name="$(basename "$file")"
  # Bỏ số 0 đầu để shell và ClickHouse không đọc thành số bát phân.
  version="$(echo "${name%%_*}" | sed 's/^0*//')"
  if [ "$(ch "SELECT count() FROM edr.schema_migrations WHERE version = $version")" -gt 0 ]; then
    skipped=$((skipped + 1))
    continue
  fi
  # --database edr: câu trong tệp viết tên bảng không kèm database, như 06.4.
  clickhouse-client --database edr --multiquery --queries-file "$file"
  # Chỉ ghi phiên bản sau khi cả tệp chạy xong.
  ch "INSERT INTO edr.schema_migrations (version, name) VALUES ($version, '$name')"
  echo "đã chạy migration $name"
  applied=$((applied + 1))
done
echo "migration kho sự kiện: chạy $applied, đã có $skipped"

# set_retention đặt thời hạn của luồng $1 thành $2 giây khi $2 khác rỗng và
# khác giá trị đang có. mutations_sync = 2: chờ sửa xong trên bảng rồi mới
# trả, nên INSERT sau lệnh này đã dùng thời hạn mới. Không sửa khi giá trị
# không đổi, để mỗi lần dựng lab không sinh thêm một mutation.
set_retention() {
  [ -n "$2" ] || return 0
  current="$(ch "SELECT retention_seconds FROM edr.event_retention WHERE stream = '$1'")"
  if [ "$current" != "$2" ]; then
    ch "ALTER TABLE edr.event_retention UPDATE retention_seconds = $2 WHERE stream = '$1' SETTINGS mutations_sync = 2"
    echo "thời hạn lưu $1: $2 giây (trước đó: ${current:-chưa có})"
  fi
}
set_retention TELEMETRY "$telemetry_retention"
set_retention ALERT "$alert_retention"
set_retention SCAN "$scan_retention"
