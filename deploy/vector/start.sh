#!/bin/sh
# Kiểm topic, quyền, kích thước và schema trước khi Vector vào group.
set -eu
stage="${1:?thiếu tên pipeline Vector}"
shift
/usr/bin/edr-vector-preflight "$stage"

# Nhật ký retry ClickHouse có thể chứa response body. Tắt riêng nguồn log
# này, giữ cảnh báo finalizer có toạ độ và giữ các bộ đếm lỗi nội bộ.
export VECTOR_LOG="${VECTOR_LOG:-info},vector::sinks::util::retries=off,edr_vector_delivery=error"
if [ "$#" -eq 0 ]; then
    set -- --config "/etc/edr/vector/$stage.yaml"
fi
exec /usr/bin/vector --log-format json "$@"
