# edr-server-go

Dự án cá nhân: phần server của một hệ thống phát hiện và ứng phó trên máy trạm (EDR), viết bằng Go, kèm tài liệu thiết kế tiếng Việt. Chưa có agent Windows thật; agent giả lập (`edr-agent-sim`) đóng vai này qua đúng hợp đồng công khai.

- Tài liệu: [`docs/`](docs/) — [kiến trúc backend](docs/03-kien-truc-backend.md) (đọc trước), [kế hoạch triển khai](docs/04-ke-hoach-trien-khai-backend-va-console.md), LLD nháp trong [`docs/06-thiet-ke-chi-tiet/`](docs/06-thiet-ke-chi-tiet/README.md), quyết định kiến trúc trong [`docs/adr/`](docs/adr/).
- Thuật ngữ: [`GLOSSARY.md`](GLOSSARY.md).
- Trích dẫn dạng "04.3 mục 9.6" trỏ tới mục 9.6 của [trang kiến trúc backend](docs/03-kien-truc-backend.md). "04.1" hay "04.2" là mã của tài liệu cũ không nằm trong repo; [phụ lục của trang đó](docs/03-kien-truc-backend.md#phụ-lục-các-mã-cũ-còn-được-dẫn) cho biết đọc gì thay.
- Spec và ticket đang làm: [`.scratch/`](.scratch/).
- Hướng dẫn cho người và agent AI làm việc trong repo: [`AGENTS.md`](AGENTS.md).

## Tóm tắt và hướng dẫn đọc theo phase

- [Phase 0 — Lab và hợp đồng giả lập](docs/phase/00-lab-va-hop-dong-gia-lap.md) — theo dõi máy KT-05 từ lúc đăng ký đến khi nhận `Ack`.
  - [Cùng đọc Agent Management](internal/agentmanagement/01-doc-luong-agent-management.md) — lần theo từng lời gọi Go từ lúc khởi động, cấp danh tính cho KT-05, mở phiên, thu hồi chứng chỉ đến khi tắt service.
- [Phase 1 — Danh tính, phiên và quản trị cơ bản](docs/phase/01-danh-tinh-va-quan-tri.md) — theo dõi KT-05 từ đăng ký đến nối lại, duyệt cài lại và thu hồi chứng chỉ. Có hướng dẫn thử gửi bù qua proxy và nâng cấp từ Phase 0.
- [Phase 2 — Nhận, chuẩn hoá và lưu sự kiện](docs/phase/02-nhan-chuan-hoa-va-luu-su-kien.md) — theo dõi dải nghiệm thu 1–50 của KT-05 từ lô gửi lên, qua Redpanda, Vector và ClickHouse tới trang **Sự kiện**. Có mất `Ack`, phát lại, khôi phục PostgreSQL, hàng đợi đầy, cảnh báo tại máy, lịch sử bảo vệ và kết quả thử tải.
- [Phase 3 — Phát hiện, cảnh báo và điều tra](docs/phase/03-phat-hien-canh-bao-va-dieu-tra.md) — theo dõi KT-05 chạy `certutil -urlcache` thành một cảnh báo, rồi viết và thử luật, mở sự kiện gốc, tra kiểm toán, tìm và xuất sự kiện, xem cây tiến trình và nhập danh sách IoC.
- [Phase 4 — Policy, lệnh và vòng đời Agent](docs/phase/04-policy-lenh-va-vong-doi-agent.md) — theo dõi một lệnh quét KT-05 từ lúc bấm tới lúc có kết quả, rồi đổi lịch quét của một nhóm, trả lại tệp bị cách ly nhầm, huỷ đăng ký và gỡ Agent bằng mã.
- [Phase 5 — SIEM, email và nguồn IoC](docs/phase/05-siem-email-va-nguon-ioc.md) — theo dõi một cảnh báo của KT-05 tới SIEM và hộp thư, rồi một lượt kéo nguồn IoC, thu hồi và khôi phục database.

## Bắt đầu nhanh

Cần Go (phiên bản trong `go.mod`), Docker có Compose v2, `make`.

**Ảnh binary Vector đã vá.** Image `edr-vector` chép binary Vector đã vá từ package `ghcr.io/duongbui234/edr-vector-bin`, ghim theo digest ([ADR 0012](docs/adr/0012-binary-vector-da-va-qua-ghcr-ghim-digest.md)). `make images`, `make test`, `make check` và các lab `make lab-*` đều build image này và kéo ảnh mà không cần đăng nhập GHCR, chỉ cần mạng tới `ghcr.io`.

Máy arm64 hoặc làm việc offline: build công thức ở máy (lần đầu vài chục phút), rồi đặt biến mà lệnh in ra trước các lệnh trên. Makefile, Compose và `test/integration` dùng ảnh đó thay ảnh ghim. Với `make check`, thêm `VECTOR_BIN_CHECK_FLAGS=--offline` để bước kiểm ảnh ghim không hỏi GHCR.

```sh
make vector-bin
export EDR_VECTOR_BIN_IMAGE=edr-vector-bin:<tag lệnh trên in ra>
```

```sh
make check-fast  # trước mỗi lần đẩy code: hợp đồng protobuf, lint, unit test; khoảng 20 giây khi đã có cache
make check       # đủ các bước của CI, khoảng 25 phút: thêm ảnh Vector ghim, test tích hợp, quét bí mật, kiểm Console, lab mTLS, smoke test, lab-events, lab-siem, lab-ioc, lab-upgrade, lab-console
make proto-generate  # sinh lại gen/ sau khi sửa proto/
make lab-smoke   # dựng lab Compose (PostgreSQL, Redpanda, ClickHouse, Vector và các service) và chạy smoke test
make lab-upgrade # thử nâng cấp dữ liệu và danh tính KT-05 từ Phase 0 trong project Compose tạm
make lab-events  # nghiệm thu luồng sự kiện Phase 2 (KT-05, phát lại, khôi phục, lịch sử bảo vệ) và nhận cảnh báo Phase 3 trong project Compose tạm
make lab-siem    # đo độ trễ tới SIEM, rồi SIEM hỏng rồi chạy lại không sót dòng nào: 10.000 cảnh báo tồn, giết bộ nhận và Integration Service, trong project Compose tạm
make lab-ioc     # một nguồn TAXII 20.000 IoC có hiệu lực trong 5 phút, bản kéo mất hơn một nửa phải chờ xác nhận, khôi phục ba database rồi nguồn tự kéo lại, trong project Compose tạm
make lab-load    # thử tải 100 Agent: mốc 2B (tải đều, ngắt mạng, dừng ClickHouse) và phát hiện với 60 luật, khoảng một giờ, không nằm trong make check; EDR_LOAD_TESTS=download để đo lúc cả nhóm tải gói
make lab-down    # dừng lab, giữ dữ liệu (make lab-clean để xoá cả dữ liệu)
```

Để nâng cấp lab Phase 0, giữ `deploy/compose/.env` và các volume hiện có. Chạy `make lab-env` để bổ sung mật khẩu cho các role mới, `make lab-down` để dừng lab cũ, rồi `make lab-up`. Bước `postgres-provision` chuyển quyền sở hữu các đối tượng PostgreSQL cũ sang role migration. Compose chờ các lệnh `migrate` thành công rồi mới khởi động dịch vụ bằng role runtime. [ADR 0009](docs/adr/0009-tach-role-migration-va-runtime.md)

Đăng ký một agent giả lập vào lab đang chạy:

```sh
scripts/compose.sh exec -T agent-management /app/edr-agent-management group create --name lab
token=$(scripts/compose.sh exec -T agent-management /app/edr-agent-management token create --group lab --max-uses 1)
scripts/compose.sh run --rm -e EDR_AGENT_SIM_ENROLL_TOKEN="$token" agent-sim enroll   # in "enrolled agent_id=…"
scripts/compose.sh run --rm agent-sim enroll                                          # chạy lại: "reused agent_id=…"
scripts/compose.sh run --rm agent-sim kt05                                            # KT-05: gửi ba lần đăng nhập sai, nhận Ack; bị tắt giữa chừng thì lần sau gửi tiếp
scripts/compose.sh run --rm agent-sim certutil                                        # Word → cmd → ba lần certutil -urlcache: một cảnh báo số lần 3, mở được cây tiến trình
scripts/compose.sh run --rm -e EDR_AGENT_SIM_PACKAGE_VERSION=<phiên bản> agent-sim fetch-package   # tải một gói trong kho qua GET /pkg/…, kiểm chữ ký số và mã băm; đứt thì tải tiếp
```

Tệp trạng thái của agent giả lập (khoá, chứng chỉ, `agent_id`, `queue_epoch`, bản ghi chưa nhận `Ack`) nằm trong volume `agent-sim-data` và còn nguyên khi tiến trình bị tắt hay bị giết giữa chừng. Xoá volume đó là cài mới: phải có token để Enroll lại, ra `agent_id` mới, số thứ tự bắt đầu lại từ 1.

Agent Gateway ghi quan sát phiên lên `agent.status`, và Agent Management cập nhật trạng thái trên trang **Máy**. Redpanda của Compose chỉ lắng nghe trong mạng `data` và bắt client dùng TLS cùng SCRAM; mỗi service có danh tính riêng với quyền theo topic và consumer group, ví dụ Agent Gateway được ghi `agent.status` còn Agent Management chỉ được đọc. ClickHouse cũng dùng TLS với tài khoản riêng cho migration, ghi và đọc.

Để thử qua HTTP proxy lab, truyền `-e EDR_AGENT_SIM_PROXY_URL=http://proxy:3128` cho mỗi lệnh `scripts/compose.sh run`. Proxy phải truy cập được từ Agent giả lập và chuyển `CONNECT` đến `EDR_AGENT_SIM_GATEWAY_ADDR`. Đặt `EDR_AGENT_SIM_SERVER_NAME` theo tên trong chứng chỉ Gateway nếu tên đó khác host đích. Biến proxy để trống thì Agent nối trực tiếp. Khi đã đặt, cả đăng ký, phiên và tải gói đều báo lỗi nếu proxy không dùng được. Chạy `go test -race -count=1 -v ./test/integration -run '^TestAgentThroughHTTPConnect$'` để thử hai đường với proxy và PostgreSQL do bài kiểm thử dựng.

Thu hồi chứng chỉ của agent (vai Admin). Phiên mới bị từ chối ngay, vì Agent Management kiểm thu hồi trong database khi mở phiên. Phiên đang mở, tải gói và Enroll lại bị chặn khi Gateway thấy thu hồi: thường sau một chu kỳ hỏi (mặc định 10 giây), chậm nhất sau một chu kỳ nạp lại toàn bộ (5 phút).

```sh
scripts/compose.sh exec -T agent-management /app/edr-agent-management cert revoke --agent-id <agent_id>   # hoặc --serial <hex>
scripts/compose.sh run --rm agent-sim kt05                                                                  # nhận CERT_REVOKED; các lần sau dừng ngay
```

Web Console chạy trên HTTPS của API Gateway, mặc định chỉ nghe ở `127.0.0.1:443` của máy chủ (đổi bằng `EDR_API_GATEWAY_PUBLISH` trong `.env`; mở cho máy khác thì sửa cả `EDR_API_GATEWAY_ORIGIN` và thêm dải IP vào cấu hình bảo mật). Chứng chỉ lab là chứng chỉ tự ký nên trình duyệt sẽ cảnh báo. Lab mới chưa có tài khoản nào; tạo Administrator đầu tiên một lần rồi mở <https://localhost>:

```sh
scripts/compose.sh exec identity-access /app/edr-identity-access admin init --username admin   # nhập mật khẩu ẩn, tối thiểu 12 ký tự
```

Administrator tạo người dùng, đổi vai trò, khoá, đặt lại mật khẩu, buộc đăng xuất và sửa cấu hình bảo mật trên màn **Người dùng**. Sai mật khẩu 5 lần liên tiếp khoá tạm tài khoản 15 phút và gửi cảnh báo lên topic `alert` của Redpanda. Alert Management đọc topic này và gộp cảnh báo vào PostgreSQL; cả ba vai trò xem được ở trang **Cảnh báo** ([06.19](docs/06-thiet-ke-chi-tiet/19-alert-management.md)). Khi không còn Administrator nào đăng nhập được, người có sudo trên máy chủ khôi phục tại chỗ (có kiểm toán, không tạo tài khoản mới):

```sh
sudo scripts/admin-recover.sh list                                              # in ID các Administrator
sudo scripts/admin-recover.sh recover --user-id <ID> --reason access_lost       # hoặc --reason admin_ip_blocked --rescue-cidr <CIDR>
```

Bản tin cảnh báo sai khuôn, hoặc PostgreSQL không nhận, được giữ nguyên byte trong bảng `alert_reject` 30 ngày. `edr_alert_rejects_waiting` khác 0 nghĩa là có cảnh báo SOC chưa thấy:

```sh
scripts/compose.sh exec -T alert-management /app/edr-alert-management rejects list    # mỗi bản ghi hỏng một dòng, rồi total=N
scripts/compose.sh exec -T alert-management /app/edr-alert-management rejects retry   # xử lý lại sau khi đã sửa mã hoặc nâng cấp
```

Trong **Token đăng ký**, Administrator tạo nhóm Máy, chọn nhóm có sẵn để cấp token và sao chép bí mật ngay khi được cấp. Nút **Làm mới** cập nhật số lượt sau khi Agent đăng ký. Thu hồi theo ID chặn bản cài mới dùng token đó. Chứng chỉ đã cấp giữ hạn sử dụng riêng.

## Cấu trúc code

| Thư mục | Nội dung |
| --- | --- |
| `cmd/edr-<container>/` | Điểm vào của từng binary; mỗi container một binary |
| `internal/<container>/` | Code của một container; không import code container khác (ADR 0001) |
| `internal/contract/` | Phần hợp đồng `.proto` không ghi được (domain lỗi, tiền tố token, URI agent, độ dài `queue_epoch`, phiên bản payload, đường dẫn gói, bản tin cảnh báo), dùng chung giữa các container (ADR 0003) |
| `internal/agentsim/` | Agent giả lập (`edr-agent-sim`), công cụ test chỉ dùng hợp đồng, không import code server |
| `internal/platform/` | Phần mọi service dùng chung: cấu hình, log, health, metric, trace, vòng đời, PostgreSQL |
| `proto/` | Hợp đồng protobuf, một buf module (ADR 0003); bên viết agent lấy `.proto` ở đây |
| `gen/` | Code Go sinh từ `proto/`, được commit; không sửa tay |
| `tools/` | Phiên bản `buf` và plugin sinh code, chạy qua `go tool -modfile=tools/go.mod` |
| `test/integration/` | Test xuyên qua cổng agent: hai service thật, PostgreSQL thật (testcontainers-go), client của agent giả lập; `identityaccess/` đi qua HTTPS của API Gateway tới Identity & Access |
| `deploy/` | Dockerfile, lab Compose |
| `scripts/` | Gọi compose cho lab, tạo `.env`, smoke test, thử nâng cấp, khôi phục quản trị, quét bí mật, kiểm hợp đồng protobuf |
| `web/console/` | Web Console (React, TypeScript, Vite); bản build được đóng gói vào image `edr-api-gateway` |
| `lab/` | Bài học chạy được, không phải mã sản phẩm |

## Quy ước

- Binary, image và target trong Dockerfile cùng tên `edr-<container>`, ví dụ `edr-agent-management`; tên service trong Compose bỏ tiền tố `edr-`.
- Mỗi service có database PostgreSQL riêng với role migration và runtime tách nhau, cấu hình qua biến môi trường `EDR_*`, cổng quản trị riêng có `/healthz`, `/readyz`, `/metrics`.
- Trunk-based: mỗi ticket một nhánh và một PR, CI xanh mới merge vào `main` (squash). Commit message không có dòng `Co-Authored-By`.
- Comment trong code viết bằng tiếng Việt, giải thích từng hàm, tham số và field (AGENTS.md, mục "Code comments").
