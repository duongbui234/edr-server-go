# Phase 2 — Nhận, chuẩn hoá và lưu sự kiện

## 1. Phase này đóng vai trò gì?

Sau [Phase 1](01-danh-tinh-va-quan-tri.md), KT-05 đã có danh tính, mở được phiên mTLS và nhận `Ack` cho lô gửi lên, nhưng dữ liệu dừng ở Agent Gateway. Phase 2 đưa từng bản ghi đi hết đường: Agent Gateway ghi lô lên Redpanda rồi mới trả `Ack`, Vector chuẩn hoá sang OCSF v1.4.0, ClickHouse lưu theo thời hạn của luồng, Event Search trả đúng một sự kiện logic cho mỗi định danh, và Web Console cho SOC Analyst tra cứu. Phase còn trả lời các câu hỏi vận hành: dữ liệu đang tắc ở chặng nào, bản ghi lỗi đi đâu, và server làm gì khi hàng đợi Agent đầy, khi Agent đổi hàng đợi hay khi PostgreSQL được khôi phục.

Phase có hai mốc (Q1). **Mốc 2A** hoàn thành đường đi của ba lần đăng nhập thất bại trên KT-05, gồm gửi lại, loại trùng và phục hồi. **Mốc 2B** thêm hàng đợi đầy, thông tin Máy qua `Status`, các loại telemetry khác, cảnh báo tại máy, lịch sử bảo vệ và thử tải.

Ví dụ xuyên suốt là **dải nghiệm thu 1–50** của KT-05 trong nhóm **Kế toán** ([`PlanRecord`](../../internal/agentsim/plan.go)). Số 1–41 phát sinh từ 23:00:10 ngày 01/12/2026 UTC. Số 42–44 là ba lần đăng nhập sai ở ba giây cuối trước nửa đêm UTC. Số 45–50 là sáu sự kiện khác (tiến trình, nạp DLL, kết nối mạng, tạo tệp, tạo dịch vụ, tác vụ theo lịch) đúng 00:00:00 ngày 02/12. Khi đọc code, ghi lại sáu giá trị. **Agent ID** định danh bản cài. **`queue_epoch`** là 16 byte định danh hàng đợi gửi của Agent; tạo hàng đợi mới thì epoch đổi và số đếm lại từ 1. **Luồng** là TELEMETRY (1), ALERT (2), SCAN (3) hoặc STATUS. **`record_seq`** là số thứ tự trong luồng. **`event_id`** là SHA-256 của `edr-uplink-v1:<agent_id>:<epoch hex>:<luồng>:<số>` ([`EventID`](../../internal/contract/rawcontract/eventid.go)), nên không phụ thuộc cách chia lô. **Giờ nhận đầu** (`received_at`) cùng nhóm và tên Máy lúc giữ chỗ đi theo bản ghi tới kho; gửi lại hay phát lại không đổi chúng. [Thuật ngữ EDR Server](../../GLOSSARY.md)

Phạm vi gồm việc 2.1–2.4 và Q1–Q51 của [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md#phase-2--nhận-chuẩn-hoá-và-lưu-sự-kiện), thống nhất ngày 19/12/2026. Thiết kế nguồn là [04.3](../03-kien-truc-backend-ban-01-04.html) mục 8.1, 9 và 11–12, [06.1](../06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) cho mốc nhận và khôi phục, [06.4](../06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) cho envelope, OCSF, ClickHouse và hợp đồng đọc, [LLD 9.1](../06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md) cho Vector, Web Console và Tình trạng thu thập. [Spec Phase 2](../../.scratch/phase-2-su-kien/spec.md)

**Nếu chỉ có 20 phút**, xem sơ đồ ở mục 2, đọc ca 1–2 của [`scripts/lab-events.sh`](../../scripts/lab-events.sh) rồi mở ba hàm theo thứ tự: [`handleBatch`](../../internal/agentgateway/session.go), [`ReserveUplink` và `CommitUplink`](../../internal/agentmanagement/uplink_receive.go), [`ReadEvents`](../../internal/eventsearch/read.go). Bảng dưới theo bản ghi 44, lần đăng nhập sai cuối cùng.

| Mốc quan sát bản ghi 44 | SQLite của Agent | Agent Management | Redpanda | ClickHouse | Web Console |
| --- | --- | --- | --- | --- | --- |
| Agent xếp 42–44 vào hàng đợi | 44 chờ gửi | Mốc TELEMETRY 41 | Chưa có | Chưa có | Chưa thấy |
| Gateway giữ chỗ 42–44 | 44 chờ gửi | Chỗ giữ: fingerprint, Kế toán, KT-05, giờ nhận T | Chưa có | Chưa có | Chưa thấy |
| Broker xác nhận, Agent Management dời mốc, `Ack` bị mất | 44 vẫn chờ | Mốc 44, xoá chỗ giữ | Envelope 42–44 trên `agent.events.raw` | Chưa có | Chưa thấy |
| Event normalize và Event sink chạy | 44 vẫn chờ | Mốc 44 | Thêm ba bản ghi trên `events.norm` | Một dòng 44, hạn T + 7 ngày | Thấy 44 |
| Agent mở phiên lại | `HelloResult` báo 44, xoá 42–44 | Mốc 44 | Không đổi | Không đổi | Thấy 44 |
| Người vận hành lùi offset Event normalize | Không đổi | Không đổi | Đọc lại envelope | Thêm bản sao vật lý của 44 | Vẫn một 44, giờ nhận T |

## 2. Những thành phần tham gia

![Kiến trúc Phase 2: Agent Gateway giữ chỗ ở Agent Management và ghi Redpanda, Vector chuẩn hoá và ghi ClickHouse, API Gateway đọc qua Event Search.](02-kien-truc.svg)

| Việc | Kết quả cần quan sát | Điểm giữ trạng thái |
| --- | --- | --- |
| 2.1 Nhận lô và phát `Ack` | `Ack` chỉ đến sau khi broker giữ đủ bản sao và mốc đã dời. Mất `Ack` thì `HelloResult` báo mốc, Agent chỉ gửi phần chưa xác nhận. Phiên bị thay không xác nhận được nữa. | Agent Management giữ epoch, mốc từng luồng, chỗ giữ và khoảng mất trong PostgreSQL ([ADR 0010](../adr/0010-agent-management-so-huu-moc-nhan.md)). SQLite của Agent giữ hàng đợi. |
| Khôi phục PostgreSQL | Phần server đã nhận sau bản sao không lộ ra và không bị nhận chồng cho tới khi đối soát. | Bảng phạm vi chặn (**phạm vi bị chặn sau khôi phục** trong [GLOSSARY](../../GLOSSARY.md)) của Agent Management ([ADR 0011](../adr/0011-chan-nhan-va-doc-sau-khoi-phuc.md)). |
| 2.2 Chuẩn hoá bằng Vector | Mỗi phần tử thành một bản ghi OCSF có `event_id`. Bản ghi lỗi vào DLQ cùng byte envelope gốc, index phần tử và toạ độ nguồn. | Offset consumer group của Event normalize trên Redpanda. |
| 2.3 Ghi kho và Event Search | Một `event_id` hiện đúng một lần dù kho có nhiều bản sao. Hạn lưu tính từ giờ nhận đầu. | ClickHouse `edr.events`; Event Search không giữ trạng thái ngoài kiểm toán tra cứu. |
| Web Console và Tình trạng thu thập | Chi tiết Máy có ba mốc và khoảng thiếu. Trang **Sự kiện** lọc, phân trang, mở chi tiết. Trang **Tình trạng thu thập** báo bốn chặng. | Prometheus nội bộ (15 giây, giữ 7 ngày). |
| Kho và bảo mật | Redpanda và ClickHouse dùng TLS, mỗi service một danh tính, quyền theo topic, group và bảng. | Cấu hình cấp quyền trong `deploy/`. |
| 2.4 Hàng đợi đầy, `Status`, loại dữ liệu mới | Khoảng bỏ được khai báo trước phần còn lại. Thông tin Máy cập nhật qua `agent.status`. Cảnh báo tại máy và lịch sử bảo vệ tra cứu được, giữ 90 ngày. | Agent Management giữ khoảng loại 1 và thông tin Máy. |

Lab chạy trên Docker Compose. Agent Gateway nghe **8443**, API Gateway nghe **127.0.0.1:443**. Redpanda, ClickHouse và Vector nằm trên mạng nội bộ `data`; service chỉ vào mạng này ở phase đầu tiên dùng kho. Topic nguồn và `events.norm` giữ 72 giờ, các DLQ giữ 7 ngày. Event normalize đọc `agent.events.raw` bằng group `edr-event-normalize` và `agent.scan` bằng group `edr-event-normalize-scan`; Event sink đọc `events.norm` bằng group `edr-event-sink`. Event normalize và Event sink chạy Vector 0.54 có bản vá nhỏ ghi toạ độ bản ghi bị đích từ chối (Vector #24543, chấp nhận có kiểm soát ngày 20/12/2026). [Docker Compose](../../deploy/compose/compose.yaml) · [04.3 mục 9](../03-kien-truc-backend-ban-01-04.html)

### 2.1. Hai mươi mốt ticket

| Nhóm công việc | Ticket |
| --- | --- |
| Kiến trúc | [Đề xuất sửa 04.3](../../.scratch/phase-2-su-kien/de-xuat-thay-doi-04-3.md) |
| 2A · Nhận lô (2.1) | [01 · Agent Management sở hữu mốc nhận](../../.scratch/phase-2-su-kien/issues/01-agent-management-so-huu-moc-nhan.md), [02 · Ghi Redpanda trước khi `Ack`](../../.scratch/phase-2-su-kien/issues/02-ghi-lo-len-redpanda-truoc-khi-ack.md), [03 · Đối chiếu mốc và hàng đợi đã nghỉ](../../.scratch/phase-2-su-kien/issues/03-doi-chieu-moc-va-hang-doi-da-nghi.md), [04 · Giới hạn lô và quá tải](../../.scratch/phase-2-su-kien/issues/04-gioi-han-lo-thu-lai-va-qua-tai.md) |
| 2A · Chuẩn hoá (2.2) | [05 · KT-05 sang OCSF](../../.scratch/phase-2-su-kien/issues/05-chuan-hoa-kt05-sang-ocsf.md), [06 · DLQ](../../.scratch/phase-2-su-kien/issues/06-dlq-cho-ban-ghi-loi.md), [07 · Công cụ DLQ](../../.scratch/phase-2-su-kien/issues/07-cong-cu-van-hanh-dlq.md), [21 · Kiểm soát Vector #24543](../../.scratch/phase-2-su-kien/issues/21-kiem-soat-vector-24543.md) |
| 2A · Kho và tra cứu (2.3) | [08 · Event sink](../../.scratch/phase-2-su-kien/issues/08-ghi-kho-clickhouse-bang-event-sink.md), [09 · Event Search và API](../../.scratch/phase-2-su-kien/issues/09-event-search-va-api-tra-cuu.md), [10 · Web Console](../../.scratch/phase-2-su-kien/issues/10-web-console-may-va-su-kien.md) |
| 2A · Vận hành | [11 · Tình trạng thu thập](../../.scratch/phase-2-su-kien/issues/11-tinh-trang-thu-thap.md), [12 · TLS và phân quyền kho](../../.scratch/phase-2-su-kien/issues/12-tls-va-phan-quyen-kho.md), [13 · Khôi phục PostgreSQL](../../.scratch/phase-2-su-kien/issues/13-khoi-phuc-postgresql-co-ke-hoach.md), [14 · Nghiệm thu 2A](../../.scratch/phase-2-su-kien/issues/14-nghiem-thu-2a.md) |
| 2B (2.4) | [15 · Hàng đợi đầy](../../.scratch/phase-2-su-kien/issues/15-hang-doi-day-va-khai-bao-khoang.md), [16 · `Status`](../../.scratch/phase-2-su-kien/issues/16-thong-tin-may-qua-status.md), [17 · Loại telemetry và cảnh báo tại máy](../../.scratch/phase-2-su-kien/issues/17-them-loai-telemetry-va-canh-bao-tai-may.md), [18 · Lịch sử bảo vệ](../../.scratch/phase-2-su-kien/issues/18-lich-su-bao-ve-qua-agent-scan.md) |
| 2B · Thử tải và nghiệm thu | [19 · Thử tải 2B](../../.scratch/phase-2-su-kien/issues/19-thu-tai-2b.md), [20 · Nghiệm thu Phase 2](../../.scratch/phase-2-su-kien/issues/20-nghiem-thu-phase-2.md) |

## 3. Thứ tự đọc từng tệp

Mở mã theo số thứ tự. Ở mỗi ranh giới, tìm ai giữ trạng thái, ghi gì trước khi trả lời và lỗi nào làm phía bên kia gửi lại. Mục 4 ghép các lời gọi theo thứ tự thực thi. Nếu đang tìm nguyên nhân của một hiện tượng cụ thể, bắt đầu từ bảng dưới.

| Hiện tượng | Bắt đầu ở bước | Điều cần tìm |
| --- | --- | --- |
| Agent nhận `Ack` nhưng Console chưa thấy sự kiện | 33–45, 54, 60 | Chặng nào trên **Tình trạng thu thập** đang chậm hay suy giảm? Bản ghi có trong DLQ không? |
| Agent nhận `RETRY_LATER` liên tục | 27, 29, 31, 84 | Gateway hết 64 lô đồng thời, broker hết hạn chờ hay lô giao phạm vi chặn? |
| Một `event_id` có hai bản sao trong kho | 48–50 | Đây là bình thường. Hợp đồng đọc có chọn lần ghi đầu trên mọi nhóm trước khi lọc nhóm không? |
| Bản ghi vào `events.raw.dlq` | 34–36, 43–45 | Mã lỗi trong header là gì? Sửa ánh xạ rồi phát lại bằng `edr-dlq`. |
| Sau khôi phục PostgreSQL không thấy bản ghi 44 | 62–67 | Phạm vi chặn của Agent và kết quả `receive-hold reconcile`. |
| Chi tiết Máy báo khoảng thiếu | 28, 69–72 | Khoảng loại 1 (Agent bỏ), loại 2 (đổi epoch) hay loại 3 (mốc server lùi, **khoảng cần đối soát** trong GLOSSARY)? |

### 3.1. Phạm vi, hợp đồng và lab

1. [Kế hoạch Phase 2](../04-ke-hoach-trien-khai-backend-va-console.md) đọc việc 2.1–2.4, bảng Q, mục "Nghiệm thu Phase 2" và "Thử tải Phase 2B".
2. [Spec Phase 2](../../.scratch/phase-2-su-kien/spec.md) đọc Implementation Decisions, ba seam kiểm thử và hai gạch đầu dòng Vector #24543 ở Further Notes.
3. [ADR 0010](../adr/0010-agent-management-so-huu-moc-nhan.md) đọc vì sao mốc nhận chuyển từ Gateway sang Agent Management.
4. [ADR 0011](../adr/0011-chan-nhan-va-doc-sau-khoi-phuc.md) đọc phạm vi chặn nhận và đọc sau khôi phục.
5. [06.1](../06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) đọc "Tiến độ nhận PostgreSQL", "Mở phiên và đối chiếu mốc", "Trình tự ghi lô", "Khai báo khoảng đã bỏ" và "Mất dữ liệu giữ chỗ sau khôi phục".
6. [06.4](../06-thiet-ke-chi-tiet/04-luoc-do-su-kien.md) đọc mục 1 (topic, quyền, thời hạn), mục 2 (envelope và `event_id`), mục 4 (DDL ClickHouse) và mục 5 (hợp đồng đọc).
7. [LLD 9.1](../06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md) đọc mục 2 (trình tự và quyền ghi), mục 4 (hành vi khi lỗi) và mục 5.2 (bốn trạng thái của Tình trạng thu thập).
8. [Hợp đồng uplink](../../proto/edr/lab/uplink/v1/uplink.proto) tìm `UplinkBatch`, `GapNotice`, `Ack`, `Reject`, `HelloResult` và lý do `QUEUE_EPOCH_RETIRED`.
9. [Envelope trên bus](../../proto/edr/lab/raw/v1/raw.proto) đọc `RawUplinkBatch`: các trường gắn nhóm, tên Máy và giờ nhận đầu vào lô.
10. [Lịch sử bảo vệ](../../proto/edr/lab/scan/v1/scan.proto) đọc `ScanItemV1` với `ScanReport`, `QuarantineEvent`, `TamperEvent`.
11. [RPC của Agent Management](../../proto/edr/internal/agentmanagement/v1/agent_management.proto) tìm `ReserveUplinkRequest`, `UplinkRun`, `CommitUplinkRequest`, `DeclareGapRequest` và phần epoch trong `OpenSessionRequest`.
12. [RPC đọc phạm vi chặn](../../proto/edr/internal/agentmanagement/v1/agent_administration.proto) tìm `GetUplinkHolds` và cờ hoàn tất.
13. [RPC Event Search](../../proto/edr/internal/eventsearch/v1/event_search.proto) đọc `ReadEvents`, `EventFilters` và `ReadCollection`.
14. [Phần tử và fingerprint](../../internal/contract/uplinkcontract/fingerprint.go) đọc `SplitElements` và `Fingerprint`: Gateway băm từng phần tử trên phiên bản payload và byte gốc.
15. [Định danh sự kiện](../../internal/contract/rawcontract/eventid.go) đọc `EventID` cùng fixture vàng ở test cạnh nó.
16. [Tên topic, group và header](../../internal/contract/normcontract/normcontract.go) đọc group của hai nguồn và header DLQ mang toạ độ nguồn.
17. [Docker Compose](../../deploy/compose/compose.yaml) đọc các service `event-normalize`, `event-sink`, `event-search`, `prometheus`, `redpanda-config` và công cụ trong profile `tools`.
18. [Cấp quyền Redpanda](../../deploy/compose/redpanda/provision.sh) đọc topic, thời hạn, người dùng SCRAM và ACL theo service.
19. [Lược đồ ClickHouse](../../deploy/clickhouse/migrations/00001_kho_su_kien.sql) đọc bảng `events_raw` kiểu Null, materialized view, bảng `event_retention` và TTL.
20. [Tài khoản ClickHouse](../../deploy/clickhouse/users.d/edr-users.xml) đối chiếu tài khoản migration, ghi, đọc và đối soát.
21. [Migration Agent Management](../../internal/agentmanagement/migrations/00014_tien_do_nhan.sql) đọc bảng epoch, mốc và chỗ giữ; xem tiếp [00015](../../internal/agentmanagement/migrations/00015_khoang_mat.sql) cho khoảng mất và [00016](../../internal/agentmanagement/migrations/00016_pham_vi_chan_khoi_phuc.sql) cho phạm vi chặn.

### 3.2. Nhận lô và phát `Ack`

22. [Hàng đợi của Agent giả lập](../../internal/agentsim/queue.go) đọc `Enqueue`, `pending`, `ack`, `Progress` và `NewQueue`.
23. [Phiên Agent](../../internal/agentsim/session.go) đọc `flushStream`: chia lô 256 bản ghi, 256 KiB, chờ `Ack` từng lô, dừng luồng khi `SEQ_CONFLICT` hay `INVALID_BATCH`.
24. [Lịch thử lại Q34](../../internal/agentsim/retry.go) đọc `retrySchedule`: bắt đầu 1 giây, gấp đôi, jitter ±20 %, trần 60 giây, nghỉ 5 phút sau 10 lần.
25. [Gửi và nối lại](../../internal/agentsim/reconnect.go) đọc `Deliver`, `uplinkSender.send` và `replaceRetiredQueue`.
26. [Dải nghiệm thu](../../internal/agentsim/plan.go) đọc `PlanRecord`, `RunPlan` và `dropFirstAck` (ca mất `Ack`).
27. [Vòng phiên của Gateway](../../internal/agentgateway/session.go) đọc `Connect`, `openSession` rồi `handleBatch` từ chỗ lấy slot tới `ackFrame`.
28. [Đối chiếu mốc khi mở phiên](../../internal/agentmanagement/receive_cursor.go) đọc `admitQueueEpoch` và `reconcileReceiveCursors`: epoch mới, epoch đã nghỉ, mốc server lùi.
29. [Giữ chỗ và xác nhận](../../internal/agentmanagement/uplink_receive.go) đọc `ReserveUplink`, `CommitUplink`, `lockUplink` và `uplinkRuns`.
30. [Ghi bus](../../internal/agentgateway/raw_bus.go) đọc `WriteRawBatches` và `rawEnvelopes`: mỗi khoảng cùng nhóm, tên Máy, giờ nhận thành một envelope.
31. [Kiểm phạm vi chặn khi nhận](../../internal/agentmanagement/receive_hold.go) đọc `checkReceiveHold`: lô giao với phạm vi chặn thì bị từ chối trước khi giữ chỗ.
32. [Chuyển mốc từ Phase 1](../../internal/agentgateway/receive_cursor_export.go) đọc `ExportReceiveCursors`, rồi [nhập mốc](../../internal/agentmanagement/receive_cursor_import.go) `ImportReceiveCursors` và [script chuyển](../../scripts/receive-cursor-transfer.sh).

### 3.3. Chuẩn hoá, DLQ và ghi kho

33. [Cấu hình Event normalize](../../deploy/vector/event-normalize.yaml) đọc hai source Kafka, acknowledgements và các sink `events.norm`, DLQ.
34. [Ánh xạ telemetry](../../deploy/vector/event-normalize.vrl) theo đường giải mã envelope, tách phần tử, `record_seq = first_seq + index`, tính `event_id`, rồi ánh xạ 3002 và chín lớp Phase 2.
35. [Ánh xạ lịch sử bảo vệ](../../deploy/vector/event-normalize-scan.vrl) đọc ba nhánh 6007, 7002 và 2004 có `edr.tamper_type`.
36. [Bản ghi DLQ của Event normalize](../../deploy/vector/event-normalize-dlq.vrl) đọc header toạ độ nguồn, mã lỗi và byte gốc.
37. [Cấu hình Event sink](../../deploy/vector/event-sink.yaml) đọc source `events.norm`, sink ClickHouse và thử lại.
38. [Kiểm bản ghi trước kho](../../deploy/vector/event-sink.vrl) đọc các điều kiện đưa bản ghi sang `events.norm.dlq`.
39. [Bản ghi DLQ của Event sink](../../deploy/vector/event-sink-dlq.vrl) đối chiếu với bước 36.
40. [Bản vá Vector](../../deploy/vector/kafka-source-delivery.patch) đọc chỗ Kafka source ghi `topic`, `partition`, `offset` khi đích từ chối hẳn.
41. [Kiểm trước khi chạy](../../cmd/edr-vector-preflight/main.go) đọc `checkKafka` và `checkClickHouse`: DLQ không nhỏ hơn nguồn, ACL và schema đúng.
42. [Unit test Vector](../../deploy/vector/tests/event-normalize.test.yaml) xem fixture KT-05 và kết quả OCSF mong đợi.
43. [Lệnh `edr-dlq`](../../internal/dlq/command.go) đọc `Command` và các lệnh con.
44. [Xem DLQ](../../internal/dlq/inspect.go) đọc `statsCommand` và `showCommand`.
45. [Phát lại và lùi offset](../../internal/dlq/replay.go) đọc `Plan`, rồi [lùi offset](../../internal/dlq/rewind.go) `rewindPlan` và `commitRewind` có kiểm toán.

### 3.4. Đọc sự kiện, Máy và Tình trạng thu thập

46. [Khởi động Event Search](../../internal/eventsearch/eventsearch.go) đọc cấu hình `MaxClockSkew`, đồng hồ tiêm vào và kiểm toán.
47. [Lượt đọc](../../internal/eventsearch/read.go) đọc `ReadEvents`, `take` và `release` (2 lượt mỗi người, 8 toàn lab) và `recordRead`.
48. [Bộ lọc](../../internal/eventsearch/filter.go) đọc `newReadQuery`: cửa sổ 30 ngày, trang 50 đến 200, cursor theo giờ đã chọn và `event_id`.
49. [SQL cố định](../../internal/eventread/view.go) đọc `chosenSQL` và `readNewest`: loại phạm vi chặn, loại dòng hết hạn, chọn lần ghi đầu trên mọi nhóm rồi mới lọc nhóm. Từ Phase 3, phần này nằm ở gói `eventread` dùng chung với Detection engine.
50. [Chiếu JSON](../../internal/eventsearch/ocsf.go) đọc `projectOCSF` và danh sách `ocsfDetail`: trường nào được ra HTTP.
51. [Phạm vi chặn cho lượt đọc](../../internal/agentmanagement/uplink_holds.go) đọc `GetUplinkHolds`: trả cả tập cùng cờ hoàn tất, hoặc lỗi khi vượt trần 1024 khoảng.
52. [API sự kiện](../../internal/apigateway/events.go) đọc `readEvents`, `eventFilters` và `writeEventError`.
53. [Ba mốc của bản cài](../../internal/agentmanagement/machines.go) đọc `machineInstallations` (lần thấy cuối, lần nhận sự kiện cuối) và `installationGaps` (khoảng thiếu của từng bản cài).
54. [Số đo thu thập](../../internal/eventsearch/collection.go) đọc `ReadCollection` và `collectionState`: bốn trạng thái theo LLD 9.1 mục 5.2.
55. [Prometheus](../../deploy/prometheus/prometheus.yaml) đọc các đích thu và thời hạn giữ.
56. [Hợp đồng dữ liệu Console](../../web/console/src/events/contracts.ts) đọc schema danh sách và chi tiết.
57. [Bộ lọc Console](../../web/console/src/events/filters.tsx) đọc cách giữ bộ lọc trên URL.
58. [Trang Sự kiện](../../web/console/src/pages/events.tsx) đọc danh sách, `Tải thêm` và `EventDetail`.
59. [Chi tiết Máy](../../web/console/src/machines/detail.tsx) đọc ba mốc, khoảng thiếu và **Xem sự kiện**.
60. [Tình trạng thu thập](../../web/console/src/pages/collection.tsx) đọc bốn chặng và nhịp làm mới 30 giây.
61. [Fixture phạm vi nhóm](../../internal/identityaccess/migrations/00003_pham_vi_nhom_fixture.sql) đọc bảng `iam_user_group_scope` dùng trong kiểm thử nhóm. `Check` chỉ đọc bảng khi `EDR_IDENTITY_ACCESS_GROUP_SCOPE_FIXTURE=true`; chỉ `lab-events` và `lab-console` bật.

### 3.5. Khôi phục PostgreSQL có kế hoạch

62. [Script khôi phục lab](../../scripts/lab-restore.sh) đọc thứ tự: sao lưu, dừng các dịch vụ, restore, lập phạm vi chặn rồi mới khởi động lại.
63. [Lệnh `receive-hold`](../../internal/agentmanagement/receive_hold_cli.go) đọc kiểm "không còn phiên runtime" trước khi chạy.
64. [Lập phạm vi chặn](../../internal/agentmanagement/receive_hold_restore.go) đọc `RestoreReceiveHolds`, `restoreEpochs` và `verifyHolds`.
65. [Đọc ba kho](../../internal/agentmanagement/receive_hold_stores.go) đọc `summarizeStores`, `scanBus` và `clickhouseRows` bằng danh tính chỉ đọc.
66. [Đối soát](../../internal/agentmanagement/receive_hold_reconcile.go) đọc `ReconcileReceiveHolds` và `decideSeq`: gỡ, dựng lại chỗ giữ hay giữ chặn.
67. [Số đo phạm vi chặn](../../internal/agentmanagement/receive_hold_metrics.go) đọc `receiveHoldCollector.Collect`: số khoảng đang chặn và tuổi khoảng lâu nhất, tính ở mỗi lượt scrape.
68. [Role phục hồi](../../deploy/compose/postgres/restore-role.sql) đọc quyền của role chỉ dùng cho lệnh phục hồi.

### 3.6. Mốc 2B

69. [Hàng đợi đầy](../../internal/agentsim/queue_full.go) đọc `makeRoom`, `recordDroppedRange` và `queueLevel`.
70. [Kịch bản hàng đợi đầy](../../internal/agentsim/queue_full_scenario.go) đọc `RunQueueFull`: gửi tới 41, bỏ 42–1000, khai báo rồi gửi 1001.
71. [Khai báo khoảng](../../internal/agentmanagement/uplink_gap.go) đọc `DeclareGap` và `checkGap`.
72. [Gateway nhận `GapNotice`](../../internal/agentgateway/session.go) đọc `handleGapNotice` và `gapRejectFrame`.
73. [`Status` của Agent](../../internal/agentsim/status.go) đọc `ReportStatus` và `statusSnapshot`.
74. [Gateway ghi `Status`](../../internal/agentgateway/status_bus.go) đọc `WriteAgentStatuses` và hai header loại, phiên bản ở [hợp đồng header](../../internal/contract/agentpresencecontract/headers.go).
75. [Agent Management đọc `Status`](../../internal/agentmanagement/status_consumer.go) đọc `applyStatusRecord` và `applyStatus`.
76. [Chặng Agent](../../internal/agentmanagement/agent_stage.go) đọc `AgentStageCollector.Collect`: số đo Prometheus của chặng Agent, bỏ bản cài có `Status` quá 90 giây khỏi tổng.
77. [Fixture chín loại](../../test/integration/testdata/event-types.json) đối chiếu với nhánh ánh xạ ở bước 34.
78. [Cảnh báo tại máy và lịch sử bảo vệ](../../internal/agentsim/protection.go) đọc `RunProtection`: một ALERT và ba SCAN cùng phiên với telemetry.
79. [Bài thử tải](../../internal/agentsim/load.go) đọc `RunLoad`, rồi [báo cáo](../../internal/agentsim/load_report.go) và [script](../../scripts/lab-load.sh).

### 3.7. Đọc bằng chứng và cách chạy

80. [Giữ chỗ và mốc](../../test/integration/receive_cursor_test.go) đọc `TestReservationKeepsFirstReceivedInfo` và `TestReplacedSessionCannotCommit`.
81. [Đối chiếu khi mở phiên](../../test/integration/receive_reconcile_test.go) đọc `TestOpenSessionWithNewQueueEpoch` và `TestHelloResultAfterServerCursorWentBack`.
82. [Bus trước `Ack`](../../test/integration/raw_bus_test.go) đọc `TestKT05BatchesAreOnRawTopicBeforeAck`, `TestLostCommitReplyClosesSessionAndAgentSendsOnlyUnconfirmed` và `TestGatewayCrashAfterBrokerAckResendKeepsFirstReceivedInfo`.
83. [Giới hạn lô](../../test/integration/batch_limits_test.go) đọc `TestGatewayChecksBatchLimitsBeforeDecoding`.
84. [Quá tải và lịch thử lại](../../test/integration/gateway_overload_test.go) đọc `TestGatewayOverloadAnswersRetryLaterAndKeepsServingSessions`, rồi [lịch Q34](../../test/integration/retry_schedule_test.go).
85. [Chuẩn hoá KT-05](../../test/integration/event_normalize_test.go) đọc `TestEventNormalizeMapsKT05GoldenFixtureToOCSF`.
86. [DLQ của Event normalize](../../test/integration/event_normalize_dlq_test.go) đọc `TestEventNormalizeSendsRecord43ToDLQWithOriginalEnvelope` và `TestEventNormalizeRecoversRecordRejectedByDLQ`.
87. [Event sink](../../test/integration/event_sink_test.go) đọc `TestEventSinkWritesEverythingAfterClickHouseOutage` và `TestEventSinkRecoversRecordRejectedByClickHouse`.
88. [Hạn lưu](../../test/integration/event_store_test.go) đọc `TestEventStoreMigrationSetsRetentionFromFirstReceipt`.
89. [Hợp đồng đọc](../../test/integration/event_search_test.go) đọc `TestEventSearchReadContract`, `TestEventSearchAuditCommit` và `TestEventSearchQueryBudget`.
90. [Công cụ DLQ](../../test/integration/dlq_tool_test.go) đọc `TestDLQToolReplaysAfterMappingFixWhenSourceExpired`, rồi [lùi offset](../../test/integration/dlq_rewind_test.go).
91. [Khôi phục PostgreSQL](../../test/integration/receive_hold_restore_test.go) đọc `TestRestoreHoldsWhatStoresSawUntilReconciled` và `TestReconcileKeepsHoldWithoutEvidence`.
92. [Hàng đợi đầy](../../test/integration/sim_queue_full_test.go) đọc `TestSimulatorQueueFullScenario`, rồi [khai báo khoảng](../../test/integration/gap_notice_test.go).
93. [`Status`](../../test/integration/agent_status_consumer_test.go) đọc `TestStatusConsumerAppliesStatus` và `TestAgentStageGauges`.
94. [Chín loại qua uplink](../../test/integration/event_types_test.go) đọc `TestEventTypesThroughUplink`.
95. [Lịch sử bảo vệ](../../test/integration/scan_history_test.go) đọc `TestScanHistoryUplink` và `TestScanHistoryRetentionReplay`, rồi [lệnh `protection`](../../test/integration/protection_test.go).
96. [Lab sự kiện](../../scripts/lab-events.sh) đọc chín ca Compose và danh sách test tích hợp của phần 2.
97. [Playwright Phase 2](../../web/console/tests/phase2.spec.ts) đọc các ca trên HTTPS thật, chạy nối tiếp sau `phase1.spec.ts`.
98. [Smoke lab](../../scripts/lab-smoke.sh) đọc các kiểm TLS, ACL, topic và "ClickHouse dừng".
99. [Nâng cấp Phase 1 lên 2](../../scripts/lab-upgrade-phase1.sh) đọc bước chuyển mốc và bật TLS cho kho.
100. [Lệnh kiểm tra](../../Makefile) đọc `check`, `lab-events`, `lab-console`, `lab-upgrade` và `lab-load`, rồi đối chiếu với [CI](../../.github/workflows/ci.yml).

### 3.8. Đọc thêm theo nhánh lỗi

101. [Phiên bị thay sau khi broker đã xác nhận](../../test/integration/raw_bus_test.go) không dời được mốc. Xem `TestReplacedSessionCannotAckAfterBrokerAck`.
102. [Ghi bus một phần](../../test/integration/raw_bus_test.go) giữ mốc, lần gửi lại tạo bản sao phần đã ghi. Xem `TestPartialBusWriteKeepsCursorAndResendDuplicatesWrittenPart`.
103. [Bản ghi đã giữ chỗ đổi nội dung](../../test/integration/seq_conflict_test.go) dừng luồng bằng `SEQ_CONFLICT`. Xem `TestChangedReservedRecordStopsStreamWithSeqConflict`.
104. [Ảnh đĩa với hàng đợi đã nghỉ](../../test/integration/retired_queue_test.go). Xem `TestDiskImageWithRetiredQueue`.
105. [Không đọc được kho cho một Agent](../../test/integration/receive_hold_restore_test.go) thì chặn mọi epoch của Agent đó. Xem `TestRestoreHoldsEveryEpochOfUnreadableAgent`.
106. [Event sink dừng khi thiếu bảng và chạy tiếp khi sửa](../../test/integration/event_sink_test.go). Xem `TestEventSinkHaltsOnMissingTableAndResumesAfterFix`.
107. [DLQ nhỏ hơn nguồn](../../test/integration/vector_preflight_test.go) bị chặn trước khi Vector chạy. Xem `TestVectorPreflightRejectsAnUndersizedDLQ`.
108. [Agent khai báo lại khoảng sai](../../test/integration/sim_queue_full_test.go) sau `INVALID_GAP`. Xem `TestSimulatorCorrectsDroppedRangeFromInvalidGap`.
109. [Nâng mốc từ Phase 1](../../test/integration/receive_cursor_upgrade_test.go) không ghi đè mốc đã tiến. Xem `TestPhase1ReceiveCursorUpgrade`.

## 4. Theo dấu dải nghiệm thu của KT-05

### 4.1. Gửi 42–44, mất `Ack`, rồi gửi 45–50

![Agent Gateway giữ chỗ, ghi Redpanda với acks=all rồi dời mốc trước khi trả Ack; Ack bị mất nên HelloResult báo 44 và Agent chỉ gửi 45–50.](02-gui-lo.svg)

Lệnh `kt05-plan` xếp số theo [`PlanRecord`](../../internal/agentsim/plan.go) rồi gọi [`Deliver`](../../internal/agentsim/reconnect.go). Lần đầu với `EDR_AGENT_SIM_PLAN_UNTIL=41`, Agent gửi 1–41 và nhận `Ack 41`. Lần thứ hai với `EDR_AGENT_SIM_DROP_ACK=true`, [`dropFirstAck`](../../internal/agentsim/plan.go) gửi lô 42–44, nhận `Ack` nhưng bỏ nó như khi mạng đứt sau khi server đã lưu mốc. SQLite vẫn giữ 42–44.

Ở Gateway, [`handleBatch`](../../internal/agentgateway/session.go) lấy một trong 64 slot lô đồng thời. Hết slot thì trả `RETRY_LATER` với thời gian chờ tối thiểu 1 giây. `checkBatch` kiểm 256 bản ghi và 256 KiB payload trước khi giải mã, rồi phiên bản payload, số phần tử và khoảng số không tràn. Sai cấu trúc từ chối cả lô. [`SplitElements`](../../internal/contract/uplinkcontract/fingerprint.go) tách phần tử, `Fingerprint` băm từng phần tử trên phiên bản payload nối byte gốc.

[`ReserveUplink`](../../internal/agentmanagement/uplink_receive.go) chạy trong một giao dịch PostgreSQL. Hàm khoá theo thứ tự cố định của 06.1, kiểm phiên còn là phiên hiện hành, epoch đang dùng và lô không giao phạm vi chặn. Số chưa có chỗ giữ nhận fingerprint, nhóm, tên Máy và giờ nhận của lần này. Số đã có chỗ giữ phải có cùng fingerprint; khác thì dừng luồng bằng `SEQ_CONFLICT`. `uplinkRuns` gom các khoảng liên tiếp cùng nhóm, tên Máy, giờ nhận. Gateway ghi mỗi khoảng thành một envelope trên `agent.events.raw` bằng [`WriteRawBatches`](../../internal/agentgateway/raw_bus.go) với `acks=all`, key là Agent ID.

Khi broker đã nhận đủ mọi envelope, Gateway gọi `CommitUplink`. Giao dịch thứ hai kiểm phiên một lần nữa, dời mốc tới 44 và xoá chỗ giữ. Gateway trả `Ack` mang mốc Agent Management trả về. Nếu broker hết hạn chờ, Gateway trả `RETRY_LATER` và giữ nguyên chỗ giữ, nên lần gửi lại mang cùng giờ nhận. Nếu mất phản hồi của `CommitUplink`, Gateway không biết mốc đã dời hay chưa, nên đóng phiên với `SERVER_UNAVAILABLE`. Phiên bị Gateway khác thay thế không commit được, kể cả khi broker đã xác nhận. [`TestKT05BatchesAreOnRawTopicBeforeAck`](../../test/integration/raw_bus_test.go) · [`TestReplacedSessionCannotAckAfterBrokerAck`](../../test/integration/raw_bus_test.go)

Lần chạy thứ ba mở phiên mới. `OpenSession` gọi [`admitQueueEpoch`](../../internal/agentmanagement/receive_cursor.go) với epoch và mốc Agent báo. Server trả `HelloResult` báo TELEMETRY = 44. Agent xoá 42–44 khỏi hàng đợi và chỉ gửi 45–50, nhận `Ack 50`. Trên bus có đúng ba envelope: 1–41, 42–44 và 45–50. Ca 1 của `lab-events` kiểm đúng các dòng kết quả `received=41 … ack_dropped=44` và `received=44 batches=1 acked=6 acked_seq=50`.

**Nếu Máy đổi nhóm giữa hai lần gửi.** Chỗ giữ đã lưu nhóm lúc nhận, nên lần gửi lại của số đã giữ chỗ mang nhóm cũ, còn số mới mang nhóm mới; Gateway tách hai envelope. Ca giữ chỗ 42–44, xác nhận 43, đổi nhóm rồi gửi lại nằm ở [`TestBrokerTimeoutKeepsReservationAndResendSplitsByFirstReceivedInfo`](../../test/integration/raw_bus_test.go): 44 vẫn ở Kế toán, số mới ở Nhân sự. Ca 6 của `lab-events` là ca khôi phục PostgreSQL (mục 4.6); ở đó chỗ giữ của 44 được dựng lại từ byte gốc, không phải ca đổi nhóm.

### 4.2. Chuẩn hoá, DLQ và ghi kho

![Event normalize đọc envelope, ghi OCSF lên events.norm hoặc phần tử hỏng vào DLQ rồi commit offset; Event sink ghi ClickHouse, lỗi 4xx được log kèm toạ độ.](02-chuan-hoa.svg)

Event normalize là một tiến trình Vector đọc `agent.events.raw` và `agent.scan` ([cấu hình](../../deploy/vector/event-normalize.yaml)). [VRL telemetry](../../deploy/vector/event-normalize.vrl) giải mã `RawUplinkBatch` bằng descriptor set sinh từ hợp đồng lab, tách phần tử, đánh số `record_seq = first_seq + index` trước mọi bộ lọc, tính `event_id` và ánh xạ sang OCSF v1.4.0. Ba lần đăng nhập sai thành class 3002 với `status_id` 2. Bản ghi ra `events.norm` mang nhóm, tên Máy và giờ nhận của envelope, key là Agent ID.

Phần tử không ánh xạ được vào `events.raw.dlq` cùng byte envelope gốc và index của phần tử, toạ độ nguồn, phiên bản, mã lỗi và thông tin dựng lại định danh ([VRL DLQ](../../deploy/vector/event-normalize-dlq.vrl)). Envelope không giải mã được giữ nguyên byte với key `<topic>:<partition>:<offset>`. Log không chứa nội dung bản ghi. Acknowledgements bật nên offset nguồn chỉ được commit khi `events.norm` hoặc DLQ đã nhận. [`TestEventNormalizeSendsRecord43ToDLQWithOriginalEnvelope`](../../test/integration/event_normalize_dlq_test.go)

Event sink đọc `events.norm` ([cấu hình](../../deploy/vector/event-sink.yaml)). [VRL kiểm bản ghi](../../deploy/vector/event-sink.vrl) đưa bản sai sang `events.norm.dlq` trước sink. Bản đúng được INSERT đồng bộ vào bảng `edr.events_raw` kiểu Null bằng tài khoản chỉ ghi. [Materialized view](../../deploy/clickhouse/migrations/00001_kho_su_kien.sql) chép sang `edr.events`, đặt `ingest_time`, `ingest_attempt_id` và `expires_at = received_at + thời hạn của luồng` lấy từ bảng `event_retention`. Telemetry giữ 7 ngày, cảnh báo tại máy và lịch sử bảo vệ giữ 90 ngày. TTL xoá dòng khi qua `expires_at`, làm tròn lên giây. ClickHouse dừng thì Vector thử lại không giới hạn cho lỗi tạm thời; đây là ngoại lệ có chủ đích so với [CODING_STANDARDS](../../CODING_STANDARDS.md). Khi ClickHouse trở lại, Event sink ghi tiếp mà không cần khởi động lại. [`TestEventSinkWritesEverythingAfterClickHouseOutage`](../../test/integration/event_sink_test.go)

**Vector #24543.** Khi đích từ chối hẳn (DLQ từ chối, ClickHouse trả 4xx), Vector 0.54 vẫn commit offset vượt bản ghi đó. Người dùng chấp nhận có kiểm soát ngày 20/12/2026: [bản vá](../../deploy/vector/kafka-source-delivery.patch) ở bước xác nhận của Kafka source ghi log `topic`, `partition`, `offset` của đúng bản ghi bị từ chối, [`edr-vector-preflight`](../../cmd/edr-vector-preflight/main.go) chặn các nguyên nhân cấu hình trước khi chạy, và [`edr-dlq rewind`](../../internal/dlq/rewind.go) lùi offset của consumer group về toạ độ đó có kiểm toán. Bản ghi xử lý lại trùng `event_id` nên lần đọc vẫn thấy một lần. Ca 4 của `lab-events` dựng nhánh Event sink trên Compose bằng cách đổi tên bảng `edr.events_raw` trong lúc Agent gửi.

### 4.3. Tra cứu chín sự kiện

![API Gateway kiểm phiên, lấy phạm vi chặn rồi gọi Event Search; Event Search áp hợp đồng đọc trên ClickHouse và ghi kiểm toán trước khi trả.](02-doc-su-kien.svg)

SOC Analyst mở **Sự kiện**, chọn Máy KT-05 và bản cài, chọn **Mốc thời gian** là giờ phát sinh, nhập 23:59:57 đến 00:00:01 UTC rồi bấm **Tra cứu**. [Trang Sự kiện](../../web/console/src/pages/events.tsx) gọi `GET /api/v1/events` với `agent_id`, `time_basis=event`, `from`, `to`. [`eventFilters`](../../internal/apigateway/events.go) từ chối tên tham số lạ, trường lặp và giá trị rỗng. API Gateway kiểm phiên và quyền qua `Check`, lấy vai trò và phạm vi nhóm từ `CheckedIdentity`. Sau đó gọi `GetUplinkHolds`; thiếu cờ hoàn tất hay quá số khoảng tối đa thì trả 503, vì đọc khi không biết phạm vi chặn có thể lộ dữ liệu.

[`ReadEvents`](../../internal/eventsearch/read.go) giữ tối đa 2 lượt đồng thời mỗi người và 8 lượt toàn lab, hạn 30 giây. [`newReadQuery`](../../internal/eventsearch/filter.go) kiểm cửa sổ tối đa 30 ngày và cỡ trang (mặc định 50, tối đa 200). [`View.Page` và `View.ByID`](../../internal/eventread/view.go) chạy SQL cố định theo thứ tự của 06.4 mục 5: loại phạm vi bị chặn; loại dòng có `expires_at ≤ now + maxClockSkew` với `now` từ đồng hồ tiêm vào và `maxClockSkew = 5s`; tìm ID ứng viên; với mỗi ID chọn lần ghi đầu theo `(received_at, ingest_time, ingest_attempt_id)` trên mọi nhóm; rồi mới lọc theo nhóm của người đọc và phân trang. Thứ tự này làm cho một bản sao muộn mang nhóm khác không bao giờ hiện cho nhóm kia. Danh sách và lần ghi kho cuối đọc theo cửa sổ từ mới tới cũ (`readNewest`, cùng tệp), để bộ nhớ của kho không tăng theo số sự kiện trong khoảng giờ. [`TestEventSearchReadsBusyStoreWithinMemoryLimit`](../../test/integration/event_search_test.go) Khi bật kiểm toán, Event Search ghi bằng chứng trước khi trả dữ liệu; ghi lỗi thì trả lỗi tạm thời. [`TestEventSearchReadContract`](../../test/integration/event_search_test.go)

Kết quả là chín sự kiện 42–50, trong đó đúng ba dòng 3002 có trạng thái **Thất bại**. Sáu sự kiện trùng giờ 00:00:00 vẫn phân trang ổn định vì cursor gồm giờ đã chọn và `event_id`. Chi tiết theo ID trả JSON OCSF đã chiếu qua [`projectOCSF`](../../internal/eventsearch/ocsf.go); không vai trò nào đọc được protobuf gốc hay DLQ. Tài khoản chỉ được xem nhóm Nhân sự nhận danh sách rỗng và 404 khi mở ID của Kế toán.

### 4.4. Phát lại qua nửa đêm UTC

Ca 2 của `lab-events` dừng Event normalize, dùng `edr-dlq rewind` lùi group `edr-event-normalize` về envelope đầu của KT-05, rồi khởi động lại. Cả dải 1–50 được chuẩn hoá và ghi kho lần nữa, đôi khi trong khối INSERT khác lần đầu. Kho có thêm 50 dòng vật lý, nhưng API vẫn trả chín ID của cửa sổ nửa đêm với cùng `received_at`, và `expires_at` vẫn tính từ giờ nhận đầu. Lab không đổi được đồng hồ dịch vụ, nên "qua nửa đêm" ở đây là giờ phát sinh cố định quanh 00:00 UTC chứ không phải server chạy qua nửa đêm thật. [`TestEventSinkReplayInDifferentBatchesKeepsLogicalIDs`](../../test/integration/event_sink_test.go)

### 4.5. Hàng đợi đã nghỉ sau khi Máy khôi phục ảnh đĩa

Ca 5 cho KT-IMAGE gửi 1–43 trên hàng đợi A và chụp ảnh đĩa ở mốc 43 và 30. Agent gửi 44 cho Kế toán rồi tạo hàng đợi B. Máy chuyển sang Nhân sự. Khi nạp lại ảnh đĩa, Agent mở phiên với epoch A. [`admitQueueEpoch`](../../internal/agentmanagement/receive_cursor.go) thấy A đã nghỉ và từ chối trước khi thay phiên, Gateway đóng phiên với `QUEUE_EPOCH_RETIRED`. Simulator ([`replaceRetiredQueue`](../../internal/agentsim/reconnect.go)) bỏ A, tạo hàng đợi mới đánh số từ 1 và nối lại theo lịch Q34. Không có chỗ giữ hay envelope nào của A sau khi đổi nhóm; 44 chỉ hiện ở Kế toán. [`TestDiskImageWithRetiredQueue`](../../test/integration/retired_queue_test.go)

Khi Agent đổi epoch hợp lệ, server ghi khoảng loại 2 cho mọi luồng của epoch cũ. Khi mốc server thấp hơn mốc Agent báo (sau khôi phục), server ghi khoảng loại 3. Chi tiết Máy hiện các khoảng này cho từng bản cài.

### 4.6. Khôi phục PostgreSQL về bản sao có mốc 43

![Người vận hành dừng dịch vụ, nạp bản sao, receive-hold restore đọc bus và kho rồi ghi phạm vi chặn; Agent gửi lại nhận RETRY_LATER cho tới khi đối soát gỡ chặn.](02-khoi-phuc.svg)

[`lab-restore.sh restore`](../../scripts/lab-restore.sh) dừng Agent Gateway, Agent Management và Event Search (từ Phase 3 cả Detection engine), nạp bản sao, rồi chạy `receive-hold restore` bằng quyền phục hồi riêng. [`RestoreReceiveHolds`](../../internal/agentmanagement/receive_hold_restore.go) liệt kê epoch của từng Agent trên topic nguồn, DLQ và ClickHouse qua danh tính chỉ đọc ([`summarizeStores`](../../internal/agentmanagement/receive_hold_stores.go)). Epoch nhận muộn nhất mà bản sao không biết thành "chưa xác định", các epoch khác thành "đã nghỉ". Với epoch hiện hành và chưa xác định, lệnh lập phạm vi chặn từ mốc trong bản sao + 1 tới số lớn nhất còn thấy trong ba kho. Không đọc được kho cho một Agent thì chặn mọi epoch của Agent đó; không đọc được cả một kho thì không mở dịch vụ.

Khi dịch vụ chạy lại, `ReserveUplink`, `CommitUplink` và `DeclareGap` giao với phạm vi chặn sẽ rollback và trả `RETRY_LATER`. Mỗi lượt đọc cũng loại phạm vi chặn, nên không nhóm nào thấy 44. `receive-hold reconcile` ([`ReconcileReceiveHolds`](../../internal/agentmanagement/receive_hold_reconcile.go)) so byte gốc trên topic nguồn với kho: đủ bằng chứng thì gỡ chặn, và số còn chờ xác nhận được dựng lại chỗ giữ từ byte gốc cùng giờ nhận đầu; thiếu bằng chứng (topic nguồn đã bị cắt) thì giữ chặn qua cả khởi động lại. Prometheus thấy `edr_agent_management_receive_holds`. Ca 6–8 của `lab-events` kiểm cả ba nhánh, cùng ca Q49 (khôi phục về epoch cũ, B báo 500 và B báo 0).

### 4.7. Hàng đợi đầy và khai báo khoảng

![Agent gửi tới 41, hàng đợi đầy bỏ 42–1000 và ghi khoảng, rồi gửi GapNotice trước, Agent Management ghi khoảng loại 1 và dời mốc.](02-hang-doi.svg)

Trần payload chờ gửi mặc định 64 MiB mỗi Agent, cảnh báo ở 80 % và nghiêm trọng ở 95 %; ca thử dùng 64 KiB. Khi đầy, [`makeRoom`](../../internal/agentsim/queue_full.go) bỏ telemetry cũ nhất, giữ dữ liệu ưu tiên (cảnh báo tại máy trên luồng ALERT và lịch sử bảo vệ trên luồng SCAN); chỉ còn dữ liệu ưu tiên thì từ chối bản ghi mới. Khoảng bị bỏ được ghi cùng giao dịch xoá. Khi nối lại, Agent gửi `GapNotice 42–1000` trước mọi bản ghi sau khoảng. [`DeclareGap`](../../internal/agentmanagement/uplink_gap.go) kiểm lý do, điểm đầu, điểm cuối, số lượng và phiên, ghi khoảng loại 1 và dời mốc trong cùng giao dịch. Sai điểm đầu trả `INVALID_GAP` kèm số server cần nhận, và Agent khai báo lại phần chưa xác nhận. [`TestSimulatorQueueFullScenario`](../../test/integration/sim_queue_full_test.go)

### 4.8. Cảnh báo tại máy, lịch sử bảo vệ và `Status`

![Cùng phiên mTLS, ALERT lên agent.events.raw, SCAN lên agent.scan, Status lên agent.status; Event normalize đọc agent.scan bằng group riêng.](02-bao-ve.svg)

Lệnh `protection` của simulator ([`RunProtection`](../../internal/agentsim/protection.go)) gửi một cảnh báo tại máy trên luồng ALERT và ba bản ghi lịch sử bảo vệ trên luồng SCAN: báo cáo quét S1, cách ly Q1 và can thiệp T1, cùng giờ phát sinh 01:00 UTC ngày 02/12/2026. ALERT đi chung đường với telemetry tới `agent.events.raw` và thành class 2004 có `is_alert`. SCAN đi `agent.scan`; [VRL lịch sử bảo vệ](../../deploy/vector/event-normalize-scan.vrl) ánh xạ thành 6007, 7002 và 2004 có `edr.tamper_type`. Vì ID có luồng trong công thức, `event_id` của ALERT 1 khác TELEMETRY 1. Ca 9 của `lab-events` tra bốn sự kiện qua HTTPS, lọc theo `class_uid`, kiểm `expires_at − received_at` là 90 ngày, rồi lùi group `edr-event-normalize-scan` và kiểm không có ID trùng. Ca Playwright cuối của `phase2.spec.ts` kiểm cùng dữ liệu trên giao diện.

`Status` mang tên Máy, mức dùng hàng đợi và bộ đếm bản ghi bị từ chối. Gateway ghi lên `agent.status` với header loại và phiên bản ([`WriteAgentStatuses`](../../internal/agentgateway/status_bus.go)); thiếu cả hai header là tin kết nối của Phase 1. [`applyStatus`](../../internal/agentmanagement/status_consumer.go) cập nhật Máy, và [chặng Agent](../../internal/agentmanagement/agent_stage.go) xuất số đo cho Tình trạng thu thập. Tuổi số đo chặng Agent tính từ giờ Agent Management nhận `Status`, không theo đồng hồ của Máy.

### 4.9. Thử tải 2B

`make lab-load` chạy ba bài với 100 Agent, mỗi Agent 2 sự kiện/giây: tải đều 15 phút, ngắt mạng 99 Agent 5 phút, dừng ClickHouse 5 phút. Kết quả của [ticket 19](../../.scratch/phase-2-su-kien/issues/19-thu-tai-2b.md) ghi ở [LLD 9.1 mục 6](../06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md#6-tiêu-chí-xem-xét-trước-khi-viết-mã): `Ack` p95 66 ms và p99 79 ms (ngưỡng 500 ms và 2 giây), phát sinh tới tra được p95 2,7 giây (ngưỡng 10 giây), trang 50 dòng p95 218 ms (ngưỡng 3 giây), bắt kịp 25,1 giây sau khi nối lại 99 Agent và 10,5 giây sau khi ClickHouse trở lại (ngưỡng 5 phút). Số `Ack` này chỉ tính lần gửi được `Ack`. Ở bài tải đều, 100 Agent bắt đầu cùng mốc nên vượt 64 lô đồng thời của Gateway: 5 771 lần thử lại theo Q34 và khoảng cách lớn nhất giữa hai `Ack` của một Agent là 4,9 giây, sát ngưỡng 5 giây (R9). Ở bài ngắt mạng, Agent gửi đều có hai `Ack` cách nhau tối đa 2,2 giây.

**Đo lại ở lượt sửa cuối.** Kế hoạch (Q33) tính `Ack` từ lần gửi đầu của lô, gồm cả thời gian chờ thử lại sau `RETRY_LATER`. Đo theo định nghĩa này ([LLD 9.1 mục 6](../06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md#6-tiêu-chí-xem-xét-trước-khi-viết-mã), “Đo lại ở lượt sửa cuối”), bài tải đều có `Ack` p95 1 061 ms và p99 1 186 ms: **chưa đạt** ngưỡng p95 500 ms, đạt ngưỡng p99 2 giây. Khoảng 10 % lô nhận `RETRY_LATER` kèm 1 giây; lần gửi cuối vẫn p95 72 ms. Trần 64 lô giữ nguyên theo quyết định của điều phối; cách xử lý thuộc R9. Các ngưỡng khác của ba bài đạt: bắt kịp 65,2 giây (ngắt mạng) và 13,6 giây (dừng ClickHouse), Agent gửi đều có hai `Ack` cách nhau tối đa 2,0 giây, không mất hay trùng ID logic.

## 5. Chạy thử và đối chiếu

### 5.1. Chạy tay trên lab mới

Cần `make`, Docker có Compose v2, `jq`, trình duyệt và hai cổng trống 8443, 443. Chạy từ gốc repo trong cùng cửa sổ Bash. Lệnh dưới dùng project riêng để không chạm vào volume của lab đang làm việc. [Hướng dẫn lab](../../README.md)

```sh
export COMPOSE_PROJECT_NAME="edr-doc-phase2-$$"
make lab-up
scripts/compose.sh exec identity-access /app/edr-identity-access admin init --username admin
scripts/compose.sh exec -T agent-management /app/edr-agent-management group create --name "Kế toán"
token=$(scripts/compose.sh exec -T agent-management /app/edr-agent-management token create --group "Kế toán" --max-uses 1)
```

Gửi dải nghiệm thu theo ba bước như ca 1. Mỗi lệnh in một dòng kết quả có `agent_id`, `queue_epoch` và `acked_seq`.

```sh
scripts/compose.sh run --rm -e EDR_AGENT_SIM_ENROLL_TOKEN="$token" -e EDR_AGENT_SIM_PLAN_UNTIL=41 agent-sim kt05-plan
scripts/compose.sh run --rm -e EDR_AGENT_SIM_PLAN_UNTIL=44 -e EDR_AGENT_SIM_DROP_ACK=true agent-sim kt05-plan
scripts/compose.sh run --rm -e EDR_AGENT_SIM_PLAN_UNTIL=50 agent-sim kt05-plan
scripts/compose.sh run --rm agent-sim protection
```

Lệnh thứ hai in `ack_dropped=44`, lệnh thứ ba in `received=44 batches=1 acked=6 acked_seq=50`, lệnh cuối in `alert_acked=1 scan_acked=3`. Mở <https://localhost>, đăng nhập, vào **Máy**, chọn KT-05 và bấm **Xem sự kiện**. Chọn giờ phát sinh 01/12/2026 23:59:57 đến 02/12/2026 00:00:01 theo múi giờ của trình duyệt (UTC trong ví dụ) để thấy chín sự kiện; chọn 00:59–01:01 để thấy cảnh báo tại máy và lịch sử bảo vệ. Mở **Tình trạng thu thập** để xem bốn chặng. Xem DLQ bằng `scripts/compose.sh run --rm dlq stats`.

Khi học xong, kiểm `echo "$COMPOSE_PROJECT_NAME"` vẫn in tên project tạm, rồi chạy `make lab-clean` và `unset COMPOSE_PROJECT_NAME token`.

### 5.2. Bộ kiểm thử có thể chạy lại

Cần Go theo [go.mod](../../go.mod), Node 24 và npm cho Console, Docker cho kiểm thử tích hợp và lab. Image `edr-vector` chép binary Vector đã vá từ package public `ghcr.io/duongbui234/edr-vector-bin`, do workflow `vector-image` build và ghim theo digest ([ADR 0012](../adr/0012-binary-vector-da-va-qua-ghcr-ghim-digest.md)); kéo ảnh không cần đăng nhập GHCR, chỉ cần mạng tới `ghcr.io`. Máy offline hoặc arm64 tự build công thức theo [README](../../README.md). Các script lab tự dựng project Compose tạm và dọn khi kết thúc; chỉ một lab chạy được tại một thời điểm vì mạng `ingress` dùng dải IP cố định.

| Lệnh | Kiểm điều gì | Kết quả mong đợi |
| --- | --- | --- |
| `make test` | Unit, hợp đồng và tích hợp với PostgreSQL, Redpanda, Vector, ClickHouse ghim | Các tệp ở mục 3.7 và 3.8 đạt, gồm seam 2 (uplink và bus) và seam 3 (Event Search trên ClickHouse thật). |
| `make lab-events` | Chín ca Compose qua HTTPS (seam 1), rồi 22 test tích hợp đặt tên | Mỗi kiểm in ✔. Cổng mặc định `127.0.0.1:16443`, đổi bằng `EDR_EVENTS_LAB_PORT`. |
| `make lab-console` | Playwright trên image API Gateway thật: 12 ca Phase 1 và các ca Phase 2 | Đăng nhập, KT-05 1–50, chi tiết Máy, Prometheus dừng, ba vai trò, lỗi kiểm toán, fixture nhóm, cảnh báo tại máy và lịch sử bảo vệ. |
| `make lab-upgrade` | Phase 0 lên bản hiện tại (hai lượt) và Phase 1 lên bản hiện tại, có dữ liệu. Không có chuỗi Phase 0 → Phase 1 (`1da2040`) → bản hiện tại | Giữ danh tính, chuyển mốc sang Agent Management, bật TLS và phân quyền kho. |
| `make lab-smoke` | Dựng lab, kiểm TLS, ACL, topic, preflight, "ClickHouse dừng" | Mọi kiểm in ✔. Ghi dữ liệu thử vào project đang chọn. |
| `make lab-load` | Ba bài thử tải 2B | Báo cáo so với ngưỡng Q30–Q33 ở mục 4.9. |
| `make check` | Toàn bộ CI | Chạy theo thứ tự của đích `check` trong Makefile. |

**Kết quả nghiệm thu do [ticket 20](../../.scratch/phase-2-su-kien/issues/20-nghiem-thu-phase-2.md) ghi ngày 20/12/2026** trên máy Linux có Docker, Go theo `go.mod` và Chromium do Playwright cài.

| Lệnh | Kết quả |
| --- | --- |
| `make proto`, `make lint`, `make secrets` | Đạt. |
| `go test -race -count=1 ./...` | Đạt, gồm `test/integration` và `test/integration/identityaccess`. |
| `make console-check` | Vitest 15 ca, Playwright với API giả lập 27 ca. |
| `make lab-mtls` | 16 kiểm đạt. |
| `make lab-smoke` | 186 kiểm đạt. |
| `make lab-events` | Phần Compose 106 kiểm của chín ca, rồi 22 test tích hợp đặt tên đạt. |
| `make lab-upgrade` | 43 kiểm và ca Playwright nâng cấp đạt. |
| `make lab-console` | 11 test Playwright đạt: bốn test Phase 1 và bảy test Phase 2, gồm ca cảnh báo tại máy và lịch sử bảo vệ. |
| `make lab-load` | Ba bài đạt ngưỡng khi tính `Ack` theo lần gửi được nhận (ticket 19). Lượt sửa cuối tính từ lần gửi đầu: bài tải đều chưa đạt `Ack` p95 (mục 4.9). |
| `make check` | Lượt cuối xanh toàn bộ trên project vừa dọn sạch, 1536 giây. |

**Lượt sửa cuối, chạy ở máy ngày 21/12/2026.** Lượt `make check` cuối ở máy (đầu `fd5b691`) xanh từ `proto` tới `lab-smoke`, gồm `lint`, `go test -race` và `console-check`, rồi đỏ ở `lab-events` ca 6. Nguyên nhân: sau bước khôi phục, API Gateway trả 503 thêm 10–25 giây vì client gRPC nội bộ chờ backoff của resolver DNS, không phải vì khoảng chặn sai. Bản sửa [`mtls.Identity.Dial`](../../internal/platform/mtls/dial.go) có test [`TestInternalClientsRecoverWhenServiceNameReturns`](../../test/integration/internal_dns_test.go). Sau bản sửa, các lệnh sau xanh: `make lint`, `go test -race -count=1 ./...`, `make lab-events` (108 kiểm Compose và 22 test tích hợp đặt tên, 359 giây) và `make lab-console` (11 test Playwright). Không chạy lại ở máy sau bản sửa: `make lab-upgrade`, `make lab-smoke`, `make lab-mtls` và `make check` đầy đủ; các lệnh này chạy trên CI GitHub (đoạn dưới). Ca dừng ClickHouse 15 phút chạy tay một lần và đạt; kết quả ở [LLD 9.1 mục 4](../06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md).

**CI GitHub ngày 21/12/2026.** Run 50676965361 của PR nháp #2 chạy trên cây trùng với `phase2/integration` sau merge `0cdea0a`. Mười job của [CI](../../.github/workflows/ci.yml) xanh, tức mọi target của đích `check`. Run đầu tiên (50664850875) đỏ vì mỗi job tự biên dịch Vector đã vá. Ảnh binary Vector ghim theo digest sửa việc này: run 50673923068 của workflow `vector-image` build ảnh, CI kéo ảnh từ package public mà không đăng nhập. Thời gian từng job ở Comments của [ticket 20](../../.scratch/phase-2-su-kien/issues/20-nghiem-thu-phase-2.md).

| Job CI | Lệnh | Kết quả |
| --- | --- | --- |
| `vector-pin`, `proto`, `lint`, `secrets`, `images` | `make vector-bin-check`, `make proto`, `make lint`, `make secrets`, `make images` | Đạt; ảnh Vector ghim khớp công thức. |
| `test` | `make test` | Đạt, gồm `test/integration` và `test/integration/identityaccess`. |
| `console` | `make console-check lab-console` | Vitest 17 ca, Playwright với API giả lập 30 ca; `lab-console` 11 test Playwright đạt, gồm ca cảnh báo tại máy và lịch sử bảo vệ. |
| `lab-mtls` | `make lab-mtls` | 16 kiểm đạt. |
| `lab-events` | `make lab-events` | Phần Compose 108 kiểm của chín ca, rồi phần tích hợp đạt. |
| `lab-smoke` | `make lab-smoke`, `make lab-upgrade` | Smoke 186 kiểm; `lab-upgrade` 43 kiểm và ca Playwright nâng cấp đạt. |

Chưa kiểm: EDR Agent Windows thật và hợp đồng sản phẩm với đội Agent. Test chứng minh từng hành vi được dẫn ở mục 3.7–3.8. Mỗi [ticket 01–21](../../.scratch/phase-2-su-kien/issues/) ghi trong Comments (đoạn 21/12/2026) bằng chứng theo từng tiêu chí, phần lệch và việc còn mở; kết quả từng lượt chạy nằm trong Comments của [ticket 14](../../.scratch/phase-2-su-kien/issues/14-nghiem-thu-2a.md) và [ticket 20](../../.scratch/phase-2-su-kien/issues/20-nghiem-thu-phase-2.md).

**Giới hạn của bằng chứng.** Vài hành vi chỉ được kiểm ở test tích hợp, chưa chạy trên Compose:

- DLQ và lần thử lại Q15 ở nhánh Event normalize: [`TestEventNormalizeSendsRecord43ToDLQWithOriginalEnvelope`](../../test/integration/event_normalize_dlq_test.go), `TestEventNormalizeRecoversRecordRejectedByDLQ`. Smoke chỉ kiểm `edr-dlq` với một bản ghi không danh tính.
- TTL rút ngắn của lịch sử bảo vệ: [`TestScanHistoryRetentionReplay`](../../test/integration/scan_history_test.go).
- Bản sao nhận trước nửa đêm UTC mà ghi kho sau nửa đêm: [`TestEventSearchReadsReplayAcrossUTCMidnight`](../../test/integration/event_search_test.go). Hai bản sao cùng partition của ngày nhận, hạn tính từ giờ nhận đầu, Event Search trả một dòng với giờ ghi kho của bản đầu.

Số đo `Ack` của ticket 19 chỉ tính lần gửi được `Ack`. Lượt sửa cuối đo lại từ lần gửi đầu và bài tải đều chưa đạt p95 (mục 4.9).

## 6. Phần nào chuyển sang phase sau?

- Detection engine, luật theo lịch, IoC và đối chiếu lùi thuộc Phase 3. Các đường đọc Phase 3 phải dùng cùng hợp đồng đọc của 06.4 mục 5 (06.4 việc mở 11). Ngôn ngữ pipe, tác vụ xuất, cây tiến trình (việc 3.3) và chuyển sự kiện can thiệp thành cảnh báo (việc 3.4) cũng thuộc Phase 3.
- Agent Management đọc `agent.scan`, danh sách tệp đang cách ly, lần quét gần nhất và sự kiện gỡ cài đặt thuộc Phase 4.
- Phát hiện restore tự động, cờ bảo trì ngoài PostgreSQL, chụp bằng chứng trước khi topic nguồn hết hạn, giám sát toàn hệ thống, Grafana và Alertmanager thuộc Phase 7 ([ADR 0011](../adr/0011-chan-nhan-va-doc-sau-khoi-phuc.md)).
- Thời hạn lưu theo gói EPP/EDR (04.3 mục 12.2, 06.4 việc mở 1); lab chỉ dùng thời hạn Q16, Q27, Q36, Q51.
- Vector #24543 vẫn được bù bằng bản vá, preflight và lệnh lùi offset. Khi bản upstream đáp ứng cùng tiêu chí ở cả hai sink, nâng Vector và bỏ bản vá.
- Fixture phạm vi nhóm ghi bằng SQL, chỉ bật bằng cấu hình lab, chưa có API hay màn hình gán nhóm (06.23 việc mở 10). Tên trường và số enum hợp đồng Phase 2, `maxClockSkew`, tên DLQ, ánh xạ ngoài Authentication và nguồn số đo của Tình trạng thu thập đã triển khai theo bản nháp nhưng chưa chốt (06.1 việc mở 15, LLD 9.1 việc mở 4 và 6, 06.4 việc mở 9 và 10).
- R9 còn mở: ở bài tải đều, 64 lô đồng thời mỗi Gateway làm khoảng 10 % lô nhận `RETRY_LATER`, `Ack` p95 tính từ lần gửi đầu chưa đạt 500 ms, và khoảng cách `Ack` lớn nhất sát ngưỡng 5 giây. EDR Agent Windows thật, cách Agent phát hiện ảnh đĩa cũ (06.1 việc mở 16) và chính sách bỏ dữ liệu khi đầy chờ đội Agent. [Spec Phase 2](../../.scratch/phase-2-su-kien/spec.md#out-of-scope)

## 7. Tự kiểm tra

1. Vì sao Agent Gateway giữ chỗ ở Agent Management trước khi ghi bus, thay vì ghi bus rồi mới hỏi?
2. Broker hết hạn chờ sau khi đã nhận một phần lô. Agent nhận gì, server còn giữ gì, và lần gửi lại tạo ra bao nhiêu envelope?
3. Mất phản hồi của `CommitUplink`. Vì sao Gateway đóng phiên thay vì trả `RETRY_LATER`?
4. Tính `event_id` của ALERT số 1 khi biết Agent ID và epoch. Vì sao nó khác TELEMETRY số 1 của cùng Agent?
5. Bản ghi 44 có hai bản sao vật lý, một ở Kế toán nhận lúc T, một ở Nhân sự nhận lúc T + 1 giây. Người đọc nhóm Nhân sự thấy gì, và bước nào của hợp đồng đọc quyết định điều đó?
6. Telemetry nhận 8 ngày trước được phát lại hôm nay. Vì sao nó không hiện, và vì sao Event Search cộng `maxClockSkew` vào `now`?
7. Vector #24543 làm gì với offset khi ClickHouse trả 4xx? Người vận hành dựa vào đâu để xử lý lại đúng bản ghi?
8. Sau khôi phục, epoch nào thành "chưa xác định" và phạm vi chặn được lập từ đâu tới đâu? Khi nào phạm vi chặn được thu hẹp?
9. Hàng đợi đầy bỏ 42–1000. Server biết điều đó qua bản tin nào, ghi khoảng loại mấy, và mốc sau đó là bao nhiêu?
10. Ảnh đĩa cũ gửi lại epoch A đã nghỉ sau khi Máy đổi nhóm. Server từ chối ở bước nào, và vì sao việc từ chối phải xảy ra trước khi thay phiên?
