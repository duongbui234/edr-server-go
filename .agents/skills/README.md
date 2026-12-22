# Skill dùng trong repo

Mỗi thư mục là một skill cho agent AI (Claude Code, Codex…). Claude Code đọc qua symlink ở `.claude/skills/`; Codex đọc thẳng thư mục này. Khi nào dùng skill nào: mục "Skills by code area" trong [`AGENTS.md`](../../AGENTS.md).

## Nguồn

Nội dung chép từ repo công khai ở đúng commit dưới đây rồi sửa cho hợp dự án. Giấy phép gốc nằm trong từng thư mục (`LICENSE`, thêm `NOTICE` với ClickHouse).

| Skill | Nguồn | Commit | Giấy phép |
|---|---|---|---|
| `golang-concurrency`, `golang-database`, `golang-error-handling`, `golang-grpc`, `golang-observability`, `golang-security`, `golang-testing` | [samber/cc-skills-golang](https://github.com/samber/cc-skills-golang) | `545e9d9aaf00df6a5ac8ff6c7bb3f977a6621bbf` | MIT |
| `clickhouse-best-practices` | [ClickHouse/agent-skills](https://github.com/ClickHouse/agent-skills) | `2ffc33593fe04ea9325a8e537b3839f6ebb7ad11` | Apache-2.0 |
| `change-impact`, `database-migrations`, `frontend-a11y` | [affaan-m/ECC](https://github.com/affaan-m/ECC) | `2cf567c031dc11b42375b90924b6bbeed6bed43e` | MIT |

## Đã sửa so với bản gốc

- Mọi skill: viết lại `description` bằng tiếng Việt, mở đầu bằng lúc cần dùng; thêm mục "Quy ước của repo này"; bỏ `allowed-tools` (tự cấp quyền chạy lệnh), `paths`, lệnh cài đặt, phần điều phối subagent và liên kết tới skill không có ở đây.
- Skill Go: bỏ phần nói về thư viện repo không dùng (sqlx, `samber/*`, `testify/mock`, sqlmock, clockwork, goleak), build tag cho test tích hợp, và nhánh cho Go cũ hơn bản trong `go.mod`. Ví dụ truy vấn viết lại bằng `database/sql`.
- `golang-security`: sửa dòng ghi `text/template` chống được XSS (gói này không escape). Bỏ `references/secrets.md`, `architecture.md`, `third-party.md`.
- `golang-database`: bỏ quy tắc cấm agent viết schema và index; sửa thứ tự cột của index ghép (cột so bằng trước, cột khoảng hoặc sắp xếp sau).
- `clickhouse-best-practices`: bỏ các rule `agent-*` (kết nối MCP tới ClickHouse Cloud) và bản gộp `AGENTS.md`, vì agent sẽ nhầm nó với hướng dẫn của repo.
- `database-migrations`: chỉ giữ PostgreSQL, bỏ Prisma, Drizzle, Kysely, Django, golang-migrate; thêm cách làm với goose.
- `change-impact`: chỉ giữ hai danh sách kiểm trước và sau khi sửa; phần đầu liệt kê các nơi dùng hợp đồng của repo này.
- `frontend-a11y`: bỏ menu và modal tự viết, vì Console dùng Radix và `<dialog>`.

## Thêm, sửa, cập nhật

- Quy ước dự án đổi thì sửa mục "Quy ước của repo này" của skill liên quan. Quy tắc bắt buộc khi review vẫn thuộc `CODING_STANDARDS.md`.
- Thêm skill: tạo thư mục ở đây, tạo symlink `.claude/skills/<tên>` trỏ tới `../../.agents/skills/<tên>`, thêm dòng vào `RULES` trong `.claude/hooks/skill_trigger.py` và vào bảng trong `AGENTS.md`, rồi chạy `python3 .claude/hooks/skill_trigger_test.py`.
- Lấy bản mới từ nguồn: đọc diff giữa commit trên và commit mới, chép tay phần cần, rồi cập nhật bảng "Nguồn". Đọc hết nội dung trước khi đưa vào: skill là chỉ dẫn mà agent sẽ làm theo.
