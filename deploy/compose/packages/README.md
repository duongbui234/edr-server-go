# Gói lab giả (sắp bỏ)

Từ ticket 37 của Phase 6, Compose không gắn thư mục này nữa: Agent Gateway đọc kho gói ở volume `package-store`, do Update Service ghi ([06.20 mục 3](../../../docs/06-thiet-ke-chi-tiet/20-update-service.md#3-thành-phần-và-ranh-giới-mã)).

`agent/0.0.0-lab/edr-agent-lab.bin` là tệp văn bản giả của Phase 0, không ký. Chỉ `scripts/lab-smoke.sh` còn nhắc tới nó; thư mục này bị xoá khi bài đó chuyển sang gói tự ký.
