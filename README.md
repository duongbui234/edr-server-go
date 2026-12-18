# EDR Server

Tài liệu thiết kế và mã nguồn EDR Server. Agent Windows (EDR Agent) do đội khác làm và không nằm trong repo này.

- Tài liệu: [`docs/`](docs/) — kiến trúc tổng thể (04.1), agent (04.2), backend (04.3), [kế hoạch triển khai](docs/04-ke-hoach-trien-khai-backend-va-console.md), LLD nháp trong [`docs/06-thiet-ke-chi-tiet/`](docs/06-thiet-ke-chi-tiet/README.md), quyết định kiến trúc trong [`docs/adr/`](docs/adr/).
- Thuật ngữ: [`GLOSSARY.md`](GLOSSARY.md).
- Spec và ticket đang làm: [`.scratch/`](.scratch/).
- Hướng dẫn cho người và agent AI làm việc trong repo: [`AGENTS.md`](AGENTS.md).

## Tóm tắt và hướng dẫn đọc theo phase

- [Phase 0 — Lab và hợp đồng giả lập](docs/phase/00-lab-va-hop-dong-gia-lap.md) — theo dõi máy KT-05 từ lúc đăng ký đến khi nhận `Ack`.
  - [Cùng đọc Agent Management](internal/agentmanagement/01-doc-luong-agent-management.md) — lần theo từng lời gọi Go từ lúc khởi động, cấp danh tính cho KT-05, mở phiên, thu hồi chứng chỉ đến khi tắt service.

## Bắt đầu nhanh

Cần Go (phiên bản trong `go.mod`), Docker có Compose v2, `make`.

```sh
make check       # đủ các bước của CI: hợp đồng protobuf, lint, test, quét bí mật, lab mTLS, image, smoke test
make proto-generate  # sinh lại gen/ sau khi sửa proto/
make lab-smoke   # dựng lab Compose (PostgreSQL, Redpanda, ClickHouse, Vector và các service) và chạy smoke test
make lab-down    # dừng lab, giữ dữ liệu (make lab-clean để xoá cả dữ liệu)
```

Đăng ký một agent giả lập vào lab đang chạy:

```sh
token=$(scripts/compose.sh exec -T agent-management /app/edr-agent-management token create --group lab --max-uses 1)
scripts/compose.sh run --rm -e EDR_AGENT_SIM_ENROLL_TOKEN="$token" agent-sim enroll   # in "enrolled agent_id=…"
scripts/compose.sh run --rm agent-sim enroll                                          # chạy lại: "reused agent_id=…"
scripts/compose.sh run --rm agent-sim kt05                                            # KT-05: gửi ba lần đăng nhập sai, nhận Ack; bị tắt giữa chừng thì lần sau gửi tiếp
scripts/compose.sh run --rm agent-sim fetch-package                                   # tải gói lab qua GET /pkg/…, có Range
```

Tệp trạng thái của agent giả lập (khoá, chứng chỉ, `agent_id`, `queue_epoch`, bản ghi chưa nhận `Ack`) nằm trong volume `agent-sim-data` và còn nguyên khi tiến trình bị tắt hay bị giết giữa chừng. Xoá volume đó là cài mới: phải có token để Enroll lại, ra `agent_id` mới, số thứ tự bắt đầu lại từ 1.

Thu hồi chứng chỉ của agent (vai Admin). Phiên mới bị từ chối ngay, vì Agent Management kiểm thu hồi trong database khi mở phiên. Phiên đang mở, tải gói và Enroll lại bị chặn khi Gateway thấy thu hồi: thường sau một chu kỳ hỏi (mặc định 10 giây), chậm nhất sau một chu kỳ nạp lại toàn bộ (5 phút).

```sh
scripts/compose.sh exec -T agent-management /app/edr-agent-management cert revoke --agent-id <agent_id>   # hoặc --serial <hex>
scripts/compose.sh run --rm agent-sim kt05                                                                  # nhận CERT_REVOKED; các lần sau dừng ngay
```

## Cấu trúc code

| Thư mục | Nội dung |
| --- | --- |
| `cmd/edr-<container>/` | Điểm vào của từng binary; mỗi container của 04.3 một binary |
| `internal/<container>/` | Code của một container; không import code container khác (ADR 0001) |
| `internal/contract/` | Phần hợp đồng `.proto` không ghi được (domain lỗi, tiền tố token, URI agent, độ dài `queue_epoch`, phiên bản payload, đường dẫn gói), dùng chung giữa các container (ADR 0003) |
| `internal/agentsim/` | Agent giả lập (`edr-agent-sim`), công cụ test chỉ dùng hợp đồng, không import code server |
| `internal/platform/` | Phần mọi service dùng chung: cấu hình, log, health, metric, trace, vòng đời, PostgreSQL |
| `proto/` | Hợp đồng protobuf, một buf module (ADR 0003); đội agent lấy `.proto` ở đây |
| `gen/` | Code Go sinh từ `proto/`, được commit; không sửa tay |
| `tools/` | Phiên bản `buf` và plugin sinh code, chạy qua `go tool -modfile=tools/go.mod` |
| `test/integration/` | Test xuyên qua cổng agent: hai service thật, PostgreSQL thật (testcontainers-go), client của agent giả lập |
| `deploy/` | Dockerfile, lab Compose |
| `scripts/` | Gọi compose cho lab, tạo `.env`, smoke test, quét bí mật, kiểm hợp đồng protobuf |
| `lab/` | Bài học chạy được, không phải mã sản phẩm |

## Quy ước

- Binary, image và target trong Dockerfile cùng tên `edr-<container>`, ví dụ `edr-agent-management`; tên service trong Compose bỏ tiền tố `edr-`.
- Mỗi service có database và role PostgreSQL riêng (ADR 0002), cấu hình qua biến môi trường `EDR_*`, cổng quản trị riêng có `/healthz`, `/readyz`, `/metrics`.
- Trunk-based: mỗi ticket một nhánh và một PR, CI xanh mới merge vào `main` (squash). Commit message không có dòng `Co-Authored-By`.
- Comment trong code viết bằng tiếng Việt, giải thích từng hàm, tham số và field (AGENTS.md, mục "Code comments").
