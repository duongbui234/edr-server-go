# 02: Đủ kho dữ liệu của lab

**What to build:** Lab dựng thêm Redpanda, ClickHouse và Vector bên cạnh PostgreSQL, đúng danh sách của việc 0.2, để các phase sau có sẵn chỗ chạy. Smoke test chứng minh các kho khoẻ, giữ dữ liệu qua restart và không mở cổng quản trị ra ngoài. Code Phase 0 chưa ghi vào các kho này. Spec: [Phase 0](../spec.md), mục "Môi trường lab", "Dữ liệu".

**Blocked by:** 01 (Agent Management chạy trong lab)

**Status:** ready-for-agent

- [ ] Compose có Redpanda, ClickHouse, Vector, mỗi cái ghim phiên bản cụ thể, có healthcheck và volume.
- [ ] Vector chạy cấu hình tối thiểu, đủ để healthcheck (chuẩn hoá thật là Phase 2).
- [ ] Chỉ mạng nội bộ Compose thấy được cổng của Redpanda, ClickHouse, Vector; không cổng nào công bố ra ngoài máy.
- [ ] Mật khẩu ClickHouse trong tệp cục bộ không commit, có trong tệp mẫu.
- [ ] Smoke test kiểm thêm: ba kho khoẻ; một topic và một bảng thử tạo trước restart vẫn còn sau restart; không cổng quản trị kho nào lắng nghe ngoài mạng Compose.
- [ ] Smoke test vẫn chạy trong CI và thời gian chạy hợp lý.
