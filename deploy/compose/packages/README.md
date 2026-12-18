# Gói lab cho Agent Gateway

Compose mount thư mục này chỉ đọc vào Agent Gateway (`EDR_AGENT_GATEWAY_PACKAGE_DIR`). Gateway phục vụ tệp `agent/<version>/<file>` ở `GET /pkg/agent/<version>/<file>` trên cổng agent, chỉ cho kết nối có chứng chỉ agent, có `Range` để tải tiếp.

`agent/0.0.0-lab/edr-agent-lab.bin` là tệp văn bản giả, không phải bộ cài EDR Agent. Phase 0 chưa ký gói và chưa có phiên bản thật (04.3 mục 9.5; gói cập nhật thật ở Phase 6).

Thử bằng agent giả lập:

```sh
scripts/compose.sh run --rm agent-sim fetch-package
```
