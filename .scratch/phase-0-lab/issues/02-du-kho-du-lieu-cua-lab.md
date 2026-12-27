# 02: Đủ kho dữ liệu của lab

**What to build:** Lab dựng thêm Redpanda, ClickHouse và Vector bên cạnh PostgreSQL, đúng danh sách của việc 0.2, để các phase sau có sẵn chỗ chạy. Smoke test chứng minh các kho khoẻ, giữ dữ liệu qua restart và không mở cổng quản trị ra ngoài. Code Phase 0 chưa ghi vào các kho này. Spec: [Phase 0](../spec.md), mục "Môi trường lab", "Dữ liệu".

**Blocked by:** 01 (Agent Management chạy trong lab)

**Status:** resolved

- [ ] Compose có Redpanda, ClickHouse, Vector, mỗi cái ghim phiên bản cụ thể, có healthcheck và volume.
- [ ] Vector chạy cấu hình tối thiểu, đủ để healthcheck (chuẩn hoá thật là Phase 2).
- [ ] Chỉ mạng nội bộ Compose thấy được cổng của Redpanda, ClickHouse, Vector; không cổng nào công bố ra ngoài máy.
- [ ] Mật khẩu ClickHouse trong tệp cục bộ không commit, có trong tệp mẫu.
- [ ] Smoke test kiểm thêm: ba kho khoẻ; một topic và một bảng thử tạo trước restart vẫn còn sau restart; không cổng quản trị kho nào lắng nghe ngoài mạng Compose.
- [ ] Smoke test vẫn chạy trong CI và thời gian chạy hợp lý.

## Comments

**27/12/2026 (dọn trạng thái).** Đóng ticket theo phase: mã của Phase 0 vào `main` ngày 18/12/2026, các phase sau xây tiếp trên đó, và cách chạy lại bài kiểm nằm ở [hướng dẫn Phase 0, mục 5](../../../docs/phase/00-lab-va-hop-dong-gia-lap.md#5-chạy-thử-và-đối-chiếu). Các ô tiêu chí ở trên để nguyên vì chưa đối chiếu lại từng ô.
