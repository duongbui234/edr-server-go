# Prometheus 3.17.0. Đóng gói cấu hình cùng image để nạp lại trong lab offline.
FROM prom/prometheus@sha256:a6f2ddb4d32d78318cb4b13444db5bc15121785be19b74599ae1067a9a20761c
COPY prometheus.yaml /etc/prometheus/prometheus.yml
# Kiểm cú pháp, scrape và regex relabel lúc build. --syntax-only bỏ qua tệp
# cấu hình trỏ tới: CA, chứng chỉ và khoá client scrape Redpanda chỉ được
# Compose mount lúc chạy (ticket 12), không nằm trong image. Healthcheck và
# lab-smoke kiểm phần mTLS khi container chạy thật.
RUN /bin/promtool check config --syntax-only /etc/prometheus/prometheus.yml
