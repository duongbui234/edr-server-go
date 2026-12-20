# 20: Nghiệm thu Phase 2 và hướng dẫn đọc

**What to build:** Nghiệm thu mốc 2B, đóng Phase 2 và bàn giao hướng dẫn đọc cho người mới. Xem [spec Phase 2](../spec.md); Q1, Q48.

**Blocked by:** [14 · Nghiệm thu mốc 2A](14-nghiem-thu-2a.md), [15 · Hàng đợi đầy và khai báo khoảng đã bỏ](15-hang-doi-day-va-khai-bao-khoang.md), [16 · Thông tin Máy qua `Status` và chặng Agent](16-thong-tin-may-qua-status.md), [17 · Thêm loại telemetry và cảnh báo tại máy](17-them-loai-telemetry-va-canh-bao-tai-may.md), [18 · Lịch sử bảo vệ qua `agent.scan`](18-lich-su-bao-ve-qua-agent-scan.md), [19 · Thử tải mốc 2B](19-thu-tai-2b.md)

**Status:** resolved

- [x] `make check`, `lab-events`, `lab-console` và `lab-upgrade` xanh trên CI với các ca 2B. `lab-load` đạt ngưỡng hoặc có quyết định ghi lại kèm số đo.
- [x] Rà spec, 04.3 và bộ LLD: mục “Đề xuất, chưa chốt” đã triển khai được đánh dấu theo kết quả; việc mở được đóng hoặc chuyển phase, có nguồn.
- [x] Tạo bản tóm tắt và hướng dẫn đọc `docs/phase/02-…` theo hướng dẫn phase guide, thêm liên kết vào README.
- [x] Ghi kết quả từng ca và giới hạn còn lại vào Comments.

## Comments

**20/12/2026 · Kết quả nghiệm thu Phase 2 (nhánh `phase2/20-nghiem-thu-phase-2`).**

Trước ticket này, cảnh báo tại máy (ALERT) và lịch sử bảo vệ (SCAN) chưa có ca nào đi qua Compose và HTTPS: ticket 18 giao kiểm này cho ticket 14 và 20, ticket 14 để lại. Ticket này thêm ba phần:

- Lệnh `protection` của Agent giả lập (`internal/agentsim/protection.go`). Lệnh gửi một cảnh báo tại máy trên luồng ALERT và ba bản ghi SCAN (báo cáo quét S1, cách ly Q1, can thiệp T1) trong cùng phiên uplink với telemetry. Giờ phát sinh là 01:00 UTC ngày 02/12/2026, ngoài dải 1–50. Test tích hợp `TestProtectionCommandSendsAlertAndScanHistory` (seam 2) kiểm `Ack` theo từng luồng, envelope trên đúng topic và việc chạy lại không gửi thêm.
- Ca 9 của `make lab-events`: 18 kiểm.
- Ca Playwright “Mốc 2B” trong `web/console/tests/phase2.spec.ts`.

| Ca 2B | Kết quả |
| --- | --- |
| Agent giả lập gửi 1 ALERT và 3 SCAN, nhận `alert_acked=1 scan_acked=3` | Đạt |
| ID theo 06.4 mục 2 với luồng 2 và 3; bốn sự kiện tra được qua API Gateway, loại 2004 ×2, 6007, 7002; lọc `class_uid` từng loại | Đạt |
| Chi tiết OCSF: `is_alert` và `finding_info.uid` A1; `scan.uid` S1, 12 tệp, 1 phát hiện; `edr.item_id` Q1; T1 `synthetic` | Đạt |
| Phạm vi nhóm: fixture Kế toán thấy cả bốn, Nhân sự không thấy | Đạt |
| Hạn lưu tính từ giờ nhận: ALERT và SCAN 90 ngày, telemetry KT-05 7 ngày | Đạt. Lần đầu kiểm trên Compose; TTL rút ngắn vẫn chỉ ở test tích hợp phần 2. |
| SCAN nằm trên `agent.scan`, ALERT trên `agent.events.raw` | Đạt |
| Lùi group `edr-event-normalize-scan` về envelope SCAN: kho có bản sao vật lý của ba bản ghi, tra cứu vẫn bốn ID, cùng giờ nhận, hạn vẫn 90 ngày từ giờ nhận đầu | Đạt |
| Console: bốn dòng (2 “Phát hiện”, 1 “Quét”, 1 “Cách ly tệp”), lọc “Quét”, chi tiết có JSON OCSF `"uid": "S1"`, `"num_files": 12` | Đạt |

**Các lượt chạy.**

- `make check` lượt 1, tại 17a1dd8, trước mọi thay đổi của ticket này; dưới lock, 1515 giây. Kết quả từng bước:
  - Đạt tới hết `lab-upgrade`: lab-mtls 16, smoke 186, `lab-events` 88 kiểm cộng phần tích hợp, `lab-upgrade` 43 kiểm cộng ca Playwright.
  - `lab-console` trượt ca Phase 2 “KT-05 1–50… phân trang trùng giờ” ở bước so ID sau phát lại: kết quả rỗng thay vì chín ID. Ảnh trang lúc trượt cho thấy “Đang tải sự kiện…”.
  - Nguyên nhân: bấm “Tra cứu” lại với cùng bộ lọc gọi `resetQueries`, và bảng cũ chỉ bị xoá ở nhịp render sau. Hai kiểm ngay sau click (số dòng, giờ nhận) đạt trên bảng cũ vì dữ liệu phát lại giống hệt; kiểm thứ ba đọc trúng trạng thái đang tải.
  - Tái hiện bằng spec tạm với API giả lập, trên cả bản dev và bản build: 29/30 lượt đọc ngay sau click gặp bảng cũ.
  - Sửa ở 51afbb4: hàm `search` chờ phản hồi `GET /api/v1/events` của lần bấm và chờ hết trạng thái đang tải. Với cùng spec tạm, 30/30 lượt đọc đúng kết quả mới, ở độ trễ phản hồi 300 ms và 0 ms. Mọi chỗ bấm “Tra cứu” trong `phase2.spec.ts` dùng hàm này.
- `make lab-events` riêng, sau thay đổi: 106/106 kiểm Compose (88 của ca 1–8 và 18 của ca 9), phần tích hợp đạt; 352 giây.
- `make lab-console` riêng, sau thay đổi: 11/11 test Playwright đạt (bốn của Phase 1, bảy của Phase 2), 5,6 phút.
- `go test -race` cho `./internal/agentsim/...` và `TestProtectionCommandSendsAlertAndScanHistory`, `make lint`, `tsc --noEmit`: đạt.
- `make check` lượt 2, tại 1eaa9f4, trên project `edr-p2-t20` đã dọn sạch; 1142 giây tới lúc trượt. Kết quả từng bước:
  - Đạt tới hết `lab-events`: lab-mtls 16, smoke 186, `lab-events` 106 kiểm cộng phần tích hợp.
  - `lab-upgrade` trượt ở bước 12, sau khi 28 kiểm đầu đạt: trang Máy báo “Chưa thể kết nối với EDR Server” ngay lượt gọi đầu tiên. API Gateway, Agent Management và Identity & Access đều không ghi lỗi.
  - Chẩn đoán: chạy riêng `scripts/lab-upgrade.sh` ba lần với log gRPC và log phản hồi `/api/v1` (thay đổi tạm, đã gỡ). Cả ba lượt đạt, nhưng log cho thấy kênh gRPC mới chờ 200–300 ms ở bước phân giải DNS.
  - Đo bằng resolver Go trong container trên mạng Docker: tra A/AAAA tên dịch vụ khoảng 0 ms; tra TXT `_grpc_config.<tên>` bị DNS nhúng của Docker chuyển ra resolver máy chủ (router, Tailscale), mất 13–302 ms mỗi lượt. Resolver DNS của gRPC chờ lượt tra TXT này rồi mới dùng địa chỉ. Một gói mất ở đó làm resolver Go chờ 5 giây, bằng hạn RPC 5 giây của API Gateway, nên lượt gọi đầu tới Agent Management trả 503.
  - Log Docker của lượt trượt đã mất, nên đây là cơ chế đã đo và tái hiện được bằng test, không phải điều quan sát trực tiếp trong lượt đó.
  - Sửa ở a77c0ad: client gRPC nội bộ của API Gateway (tới Identity & Access, Agent Management, Event Search) và của Agent Gateway (tới Agent Management) bỏ tra service config qua DNS (`grpc.WithDisableServiceConfig`). Test `TestInternalClientsDoNotWaitForDNSServiceConfig` dùng DNS giả không bao giờ trả lời TXT: trước khi sửa cả hai client hết hạn với DeadlineExceeded, sau khi sửa RPC đầu xong trong 0,16 giây.
  - Agent giả lập vẫn tra TXT khi nối Agent Gateway; nó đóng vai Agent bên ngoài nên không đổi ở đây.
- `make check` lượt 3, tại 1ff2b5a, trên project `edr-p2-t20` đã dọn sạch; dưới lock, 1536 giây: xanh toàn bộ.
  - proto, lint, secrets đạt; `go test -race ./...` đạt, gồm `test/integration` (275 giây) và `TestInternalClientsDoNotWaitForDNSServiceConfig`.
  - `console-check`: Vitest 15, Playwright với API giả lập 27.
  - lab-mtls 16, smoke 186, `lab-events` 106 kiểm cộng phần tích hợp.
  - `lab-upgrade` 43 kiểm (28 từ Phase 0, 15 từ Phase 1) và ca Playwright nâng cấp.
  - `lab-console` 11/11.

**Rà spec, 04.3 và bộ LLD.**

- Mỗi việc mở đã triển khai hoặc đã chuyển phase được ghi “Cuối Phase 2 (ticket 20, 20/12/2026)” ngay trong hàng, có nguồn. Mục nào chưa có quyết định của PO hay Techlead vẫn để mở và ghi “vẫn chờ chốt”. Các hàng đã ghi:
  - 06.1 việc mở 1, 7, 12, 13, 14, 15, 16;
  - 06.4 việc mở 1, 2, 4, 5, 9, 10, 11;
  - LLD 9.1 việc mở 1, 2, 4, 5, 6, 7;
  - 06.23 việc mở 9, 10;
  - kế hoạch việc mở 22, 23, 27.
- 04.3 không còn mục “đề xuất, chưa chốt” nào của Phase 2. Việc mở 1 (R9) và 2 (R7) vẫn mở, có số đo của ticket 19; không sửa trang, để khỏi nâng phiên bản.
- Các dòng “chờ Techlead duyệt” ở đầu LLD để cho lượt rà cuối của người điều phối.
- Sửa thêm hai lỗi cũ trong tài liệu:
  - 06.1 việc mở 15 có dấu `|` chưa thoát làm lệch cột;
  - kế hoạch liên kết tới `deploy/compose/vector/vector.yaml` đã bị xoá.
- README thay câu cũ “Kafka chấp nhận client không xác thực” bằng mô tả danh tính TLS+SCRAM của Redpanda và tài khoản TLS của ClickHouse.

**Hướng dẫn đọc.** `docs/phase/02-nhan-chuan-hoa-va-luu-su-kien.md` có bảy hình SVG và đã được liên kết từ README.

**Giới hạn còn lại.**

- Không chạy server qua nửa đêm thật: lab dùng giờ phát sinh cố định và lùi offset.
- Q15 nhánh Event normalize chỉ có ở test tích hợp.
- Fixture phạm vi nhóm ghi bằng SQL; chưa có API gán nhóm.
- R9 sát ngưỡng: khoảng cách `Ack` lớn nhất 4,9 giây; 5 771 `RETRY_LATER` khi 99 Agent gửi bù.
- ClickHouse tăng khoảng 440 MiB ngoài `edr.events` trong thử tải, chưa phân tích.
- Chưa có EDR Agent Windows thật và chưa chạy CI trên GitHub.
- Tên trường, số enum, `maxClockSkew`, tên DLQ và nguồn số đo vẫn theo bản nháp, chưa chốt.

**21/12/2026.** Nhánh `phase2/20-nghiem-thu-phase-2`, merge `5e4bebd` vào `phase2/integration`. Lượt sửa cuối (`phase2/final-review-fixes`, đầu `1784e84`) merge `e2f9d3e`. **CI GitHub: PR #1 chưa xanh** (https://github.com/duongbui234/edr-server-go/pull/1, `phase2/integration` → `main`, không merge). Run 50664850875 đỏ ở `test`, `console` và `lab-smoke` vì mỗi job tự biên dịch Vector đã vá của ticket 21 (`docker build` bị dừng sau 900 giây, hết đĩa, hết hạn 20 phút), đã huỷ. Đã sửa bằng ảnh binary Vector trên GHCR ghim theo digest (nhánh `phase2/ci-vector-image`, [ADR 0012](../../../docs/adr/0012-binary-vector-da-va-qua-ghcr-ghim-digest.md)). GitHub Actions bị chặn tới 01/01/2027 nên CI chưa chạy lại; việc còn lại ở kế hoạch việc mở 30.

Đối chiếu tiêu chí:

1. **Để trống.** `make check` xanh ở máy tại `1ff2b5a`. Lượt sửa cuối không chạy lại `make check` đầy đủ ở máy (quyết định người dùng 21/12/2026); CI GitHub chạy. `lab-load` chưa đạt `Ack` p95 (1.061 ms) và đang chờ quyết định ngưỡng (ticket 19).
2. Mỗi việc mở đã triển khai hoặc chuyển phase ghi "Cuối Phase 2 (ticket 20, 20/12/2026)" có nguồn. Lượt sửa cuối sửa các dòng "chờ Techlead duyệt" thành đã duyệt (`bc8e14c`, `c86ea1a`), thêm 06.1 việc mở 17, 06.4 việc mở 12–14, LLD 9.1 việc mở 8, kế hoạch việc mở 28, và nâng 04.3 lên v0.13 (`10e5905`).
3. `docs/phase/02-nhan-chuan-hoa-va-luu-su-kien.md` có bảy SVG, liên kết từ README; lượt sửa cuối cập nhật mục 4.9 (số đo `Ack` từ lần gửi đầu) và thêm kết quả chạy ngày 21/12/2026.
4. **Để trống.** CI GitHub chưa xanh: run 50664850875 đỏ vì biên dịch Vector và đã huỷ; bản sửa (ảnh GHCR) chờ Actions chạy lại từ 01/01/2027.

Kết quả lượt sửa cuối:

- `make check` lần 1 và 2 đỏ ở `test`: Redpanda trong testcontainers dùng reactor linux-aio, hết slot AIO của máy. `fd5b691` chuyển sang epoll.
- Lần 3 (`fd5b691`): `test`, `lab-mtls`, `lab-smoke` xanh; đỏ ở `lab-events` ca 6 (503 do backoff DNS của client gRPC nội bộ). Sửa ở `deeb55c`.
- Sau bản sửa: `make lab-events` xanh (108 kiểm Compose, 22 test tích hợp, 359 giây), `make lab-console` 11/11 (5,7 phút), `go test -race -count=1 ./...` xanh (431 test, 46 gói), `make lint` 0 issue.
- Ca ClickHouse dừng 15 phút: đạt, 942 giây (ticket 08).
- Kiểm sau merge ở `e2f9d3e`: `go build`, `go vet`, `go test -race ./internal/... ./cmd/...`, `make proto`, `make lint`, `npm test` xanh.

Sửa các câu ở đoạn 20/12/2026:

- "5 771 `RETRY_LATER` khi 99 Agent gửi bù" sai: 5.771 lần thử lại và khoảng `Ack` 4,9 giây thuộc bài tải đều, do 100 Agent khởi động cùng mốc vượt 64 lô đồng thời. Ở bài ngắt mạng, Agent gửi đều có khoảng `Ack` lớn nhất 2,2 giây (lần đo đầu) và 2,0 giây (lần đo lại).
- "Chưa chạy CI trên GitHub": PR #1 đã chạy một lượt (run 50664850875), đỏ vì biên dịch Vector và đã huỷ; chạy lại từ 01/01/2027.
- 440 MiB ClickHouse ngoài `edr.events` đã phân tích: part chờ xoá và bảng log hệ thống không có TTL (LLD 9.1 mục 6).
- Agent giả lập không còn tra TXT `_grpc_config` (`5c69dfd`).
- Các dòng "chờ Techlead duyệt" đã sửa ở lượt sửa cuối.

Việc còn mở: ngưỡng `Ack` p95 và R9 (ticket 19; kế hoạch việc mở 23; 04.3 việc mở 1); EDR Agent Windows thật; các đề xuất chưa chốt trong bảng việc mở của 06.1, 06.4, 06.23, LLD 9.1 và kế hoạch.

**21/12/2026.** Đóng ticket. **CI GitHub xanh** trên cây trùng với merge `0cdea0a` của nhánh `phase2/ci-green` (đầu `69041a2`) vào `phase2/integration`; `git diff 69041a2 0cdea0a` rỗng.

Diễn tiến CI:

- Run 50664850875 của PR #1 đỏ ở `test`, `console` và `lab-smoke` vì mỗi job tự biên dịch Vector đã vá của ticket 21; đã huỷ.
- Sửa bằng ảnh binary Vector trên GHCR ghim theo digest ([ADR 0012](../../../docs/adr/0012-binary-vector-da-va-qua-ghcr-ghim-digest.md)).
- GitHub Actions của tài khoản bị chặn vì tháng 12 đã dùng hết phút miễn phí, nên CI chưa chạy lại được.
- Người dùng mở public repo `edr-server-go` và package `edr-vector-bin` ngày 21/12/2026 ([spec](../spec.md), Further Notes). Run 50673923068 của workflow `vector-image` build ảnh `0.54.0-ee2ddf238640@sha256:f080ba7862567bd1ed5dab84b2cfd12634395731392615494271942d26f5df79`, ghim thay bản build ở máy. CI kéo ảnh không cần đăng nhập GHCR.
- PR nháp #2 (`phase2/ci-green` → `phase2/integration`, chỉ để chạy CI), run 50676965361 trên đầu `69041a2`: mười job xanh. Số kiểm đếm từ log của run.

| Job | Lệnh | Thời gian | Kết quả |
| --- | --- | --- | --- |
| `vector-pin` | `make vector-bin-check` | 0m07s | Ảnh ghim khớp công thức, không còn cảnh báo ảnh build ở máy. |
| `proto` | `make proto` | 0m26s | Đạt. |
| `lint` | `make lint` | 1m53s | Đạt. |
| `test` | `make test` | 15m35s | Đạt, gồm `test/integration` (856 giây) và `test/integration/identityaccess`. |
| `console` | `make console-check lab-console` | 12m30s | Vitest 17, Playwright với API giả lập 30; `lab-console` 11/11, gồm ca “Mốc 2B”. |
| `secrets` | `make secrets` | 0m09s | Đạt. |
| `lab-mtls` | `make lab-mtls` | 0m15s | 16 kiểm. |
| `images` | `make images` | 5m17s | Đạt. |
| `lab-events` | `make lab-events` | 10m54s | 108 kiểm Compose của chín ca, gồm ca 9 (Mốc 2B), rồi phần tích hợp đạt. |
| `lab-smoke` | `make lab-smoke`, `lab-down`, `lab-upgrade` | 15m16s | Smoke 186 kiểm; `lab-upgrade` 43 kiểm và ca Playwright nâng cấp. |

Sau merge, ở máy: `go build ./...` và `make lint` (0 issue) đạt; `make vector-bin-check` với `DOCKER_CONFIG` trỏ tới thư mục rỗng (không có thông tin đăng nhập GHCR) đạt, không cảnh báo ảnh build ở máy.

Đối chiếu tiêu chí:

1. **Đạt.** Mười job trên chạy đủ các target của đích `check` trong Makefile, gồm `lab-events`, `lab-console` và `lab-upgrade`; ca 2B là ca 9 của `lab-events` và ca Playwright “Mốc 2B”. `lab-load` đạt theo nhánh “có quyết định ghi lại kèm số đo”: quyết định người dùng 21/12/2026 ghi `Ack` p95 chưa đạt (1.061 ms so với ngưỡng 500 ms; p99 1.186 ms đạt), làm sau ([ticket 19](19-thu-tai-2b.md), [ticket 22](22-giam-do-tre-ack-p95.md), kế hoạch việc mở 29).
2. Đạt từ trước, không đổi.
3. Đạt từ trước. Lượt này sửa mục 5.2 của hướng dẫn đọc theo kết quả CI.
4. **Đạt.** Kết quả từng ca ở đoạn 20/12/2026, lượt sửa cuối ở đoạn 21/12/2026 trước, CI ở đoạn này. Giới hạn còn lại ở dưới.

Sửa câu ở các đoạn trước: “chưa chạy CI trên GitHub” và “PR #1 chưa xanh” nay là CI xanh trên cây trùng với `0cdea0a`. CI của PR #1 (`phase2/integration` → `main`) sẽ chạy lại trên đầu cuối sau khi đẩy; kết quả ghi ở PR #1, không ở ticket này.

Giới hạn còn lại: chưa có EDR Agent Windows thật; `Ack` p95 bài tải đều chưa đạt ngưỡng; tên trường, số enum, `maxClockSkew`, tên DLQ và nguồn số đo vẫn theo bản nháp.

Việc còn mở: ngưỡng `Ack` p95 và R9 ([ticket 22](22-giam-do-tre-ack-p95.md); kế hoạch việc mở 29, 23; 04.3 việc mở 1); EDR Agent Windows thật; các đề xuất chưa chốt trong bảng việc mở của 06.1, 06.4, 06.23, LLD 9.1 và kế hoạch. Kế hoạch việc mở 30 và LLD 9.1 việc mở 9 vẫn ghi CI xanh là việc chờ; chưa sửa ở lượt này.
