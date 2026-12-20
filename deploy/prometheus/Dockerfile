# Prometheus 3.17.0. Đóng gói cấu hình cùng image để nạp lại trong lab offline.
FROM prom/prometheus@sha256:a6f2ddb4d32d78318cb4b13444db5bc15121785be19b74599ae1067a9a20761c
COPY prometheus.yaml /etc/prometheus/prometheus.yml
RUN /bin/promtool check config /etc/prometheus/prometheus.yml
