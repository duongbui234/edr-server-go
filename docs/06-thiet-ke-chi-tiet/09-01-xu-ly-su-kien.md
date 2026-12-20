# LLD luồng 9.1 – Xử lý sự kiện

**HLD cha** [04.3 v0.12, mục 2–3, 8.1, 9.1, 9.3–9.4, 9.8–9.9, 11–12 và 16–18](../03-kien-truc-backend-ban-01-04.html)<br>
**Mã 06.x** Chờ đối chiếu danh mục 06 chính thức.  
**Trạng thái** Thiết kế lab Phase 2 chờ Techlead duyệt. Cấu hình minh hoạ chưa phải pipeline triển khai.<br>
**Thay đổi 07/12/2026** Theo 06.1 và 06.4 bản cùng ngày; đề xuất của người viết, chưa chốt. (1) Số thứ tự theo bản ghi: lô mang `first_seq`, `count`, agent được chia lô lại; ID từng bản ghi không đổi khi chia lô khác. (2) Agent khai báo khoảng đã bỏ bằng `GapNotice`; thêm thao tác `DeclareGap` và đối chiếu mốc khi mở phiên. (3) Hiển thị khoảng mất ở chi tiết máy và metric (việc mở 3). Sửa theo: mục 2, 3, 3.1, 4, 5, 6 và việc mở 3.

**Thay đổi 19/12/2026** Theo 04.3 v0.9 và [kế hoạch Phase 2](../04-ke-hoach-trien-khai-backend-va-console.md) đã chốt với người dùng (Q1–Q51). Sửa theo: mục 1–6 và việc mở 2–3, gồm giữ chỗ từng bản ghi, quyền, DLQ, phục hồi, tra cứu, Prometheus và nghiệm thu 2A/2B. Chưa sửa theo: cấu hình chạy thật, CI, kết quả đo R6/R7/R9, LLD 9.9 cho tra cứu mở rộng và cảnh báo vận hành Phase 7.

**Thay đổi 19/12/2026** Theo yêu cầu của người dùng sau review Phase 2 (S3, F1–F3, F5–F9), 04.3 v0.10. Sửa theo: mục 1–6 và việc mở 4 về nguồn thời gian, trạng thái thu thập, phục hồi, quyền đọc, DLQ và nâng cấp. Chưa sửa theo: cấu hình và kết quả thử xuyên pipeline.

**Thay đổi 19/12/2026** Theo review lần 2 và lần 3 của bộ LLD Phase 2 (người dùng, 19/12/2026: từ chối hàng đợi đã nghỉ; khôi phục PostgreSQL trong lab là bảo trì có kế hoạch; Event sink giữ thử lại không giới hạn), 04.3 v0.11. (1) Mục 4 thêm hàng đợi đã nghỉ và khôi phục PostgreSQL khi dịch vụ đã dừng; phần thiếu bằng chứng giữ chặn. (2) Event sink giữ thử lại không giới hạn mặc định của Vector cho lỗi tạm thời của cả đích, ghi là ngoại lệ với CODING_STANDARDS; bản ghi sai lược đồ đích tách sang DLQ trước sink; mảnh YAML có chú thích. (3) Mục 5.1 và 5.2 dẫn về 06.4 thay vì chép quy tắc đọc, quyền và thời hạn lưu; dùng thuật ngữ “phạm vi bị chặn sau khôi phục”. (4) Mục 5.2 thêm nguồn số đo cho từng chặng của Tình trạng thu thập. (5) Thêm ca thử và việc mở 5–6. (6) Chặng Agent tính tuổi từ giờ nhận `Status`. (7) Các hàng việc mở 2, 3 giữ nội dung gốc, kết luận nối thêm phía sau. Sửa theo: mục 2, 3.2, 4, 5.1, 5.2, 6 và việc mở 2–3, 5–6. Chưa sửa theo: cấu hình Vector chạy thật, tên metric đã kiểm trên phiên bản ghim và kết quả thử xuyên pipeline.

**Thay đổi 20/12/2026** Theo ticket 05 của Phase 2 (Event normalize chuẩn hoá lô KT-05 sang OCSF, thử với Redpanda v26.3.1 và Vector 0.54.0 thật); đề xuất của người viết, chưa chốt. (1) Mục 3.1 ghi cấu hình chạy thật của Event normalize: service Compose riêng, consumer group `edr-event-normalize`, acknowledgements ở sink `events.norm`, descriptor sinh lúc build image `edr-vector`, unit test VRL chạy lúc build. (2) Cho tới ticket 06, phần lỗi được tách khỏi `events.norm` nhưng chưa vào DLQ. Dòng này giải quyết phần "cấu hình Vector chạy thật" của Event normalize ở dòng thay đổi trước. Sửa theo: mục 3.1. Chưa sửa theo: mục 3.1 về DLQ giữ byte envelope theo quyết định 20/12/2026 và mục 4 (ticket 06), Event sink ở mục 3.2 (ticket 08), tên metric (ticket 11), TLS và danh tính trên bus (ticket 12).

**Thay đổi 20/12/2026** Theo ticket 06 của Phase 2 (Event normalize ghi DLQ, thử với Redpanda v26.3.1 và Vector 0.54.0 thật) và quyết định của người dùng cùng ngày. (1) **Đã chốt** (người dùng, 20/12/2026): DLQ giữ nguyên byte envelope kèm index gốc, công cụ DLQ cắt byte phần tử. (2) Đề xuất của người viết, chưa chốt: cấu hình nhánh DLQ, cách dừng partition khi thiếu toạ độ và bộ đếm theo mã lỗi ở mục 3.1. (3) Mục 4 ghi kết quả ca DLQ bị từ chối: Vector 0.54.0 chưa đạt; thêm việc mở 7. Dòng này giải quyết phần "Chưa sửa theo: mục 3.1 về DLQ giữ byte envelope … và mục 4 (ticket 06)" của dòng thay đổi 20/12/2026 trước. Sửa theo: mục 3.1, 4 và việc mở 7. Chưa sửa theo: phương án cho việc mở 7, Event sink ở mục 3.2 (ticket 08), tên metric khác (ticket 11), TLS và danh tính trên bus (ticket 12), `agent.scan.dlq` (ticket 18).

**Thay đổi 20/12/2026** Theo ticket 07 của Phase 2 (công cụ vận hành DLQ, thử với Redpanda v26.3.1, Vector 0.54.0 và PostgreSQL 16.16 thật); đề xuất của người viết, chưa chốt. (1) Mục 3.1 thêm công cụ `edr-dlq`: binary dòng lệnh riêng, không phải container và không có đường qua Web Console; thống kê, xem, chạy thử và phát lại về `agent.events.raw` theo [06.4 mục 3](04-luoc-do-su-kien.md). (2) Kiểm toán phát lại vào database PostgreSQL riêng `edr_dlq` theo ADR 0002 và 0009, khuôn bảng `audit_events` như Agent Management. (3) Mục 3.1 ghi kiểm thử của công cụ, kể cả phát lại khi topic nguồn đã hết hạn nhờ thời hạn lưu rút ngắn. Sửa theo: mục 3.1. Chưa sửa theo: người thực hiện trong kiểm toán mới là UID tiến trình, danh tính riêng trên bus và database của người vận hành (ticket 12), `agent.scan.dlq` (ticket 18), việc mở 7, mục 6 "CI dự kiến" còn ghi `make lab-events` chưa có.

**Thay đổi 20/12/2026** Theo ticket 08 của Phase 2 (Event sink ghi kho ClickHouse, thử với Redpanda v26.3.1, Vector 0.54.0 và ClickHouse 26.3.77.6 thật) và quyết định của người dùng cùng ngày về Vector #24543 (chấp nhận có kiểm soát, ticket 21). Đề xuất của người viết, chưa chốt: (1) mục 3.2 ghi cấu hình chạy thật của Event sink: service Compose riêng cùng image `edr-vector`, remap `checked_events` và nhánh `events.norm.dlq`, tài khoản ClickHouse chỉ ghi, migration kho bằng job một lần `event-store-migrate`. (2) Mục 4 ghi kết quả đo: ClickHouse dừng, thiếu quyền, sai lược đồ, ngắt trước khi commit, gom lô khác và ca Q15 4xx (chưa đạt, như nhánh DLQ). (3) Việc mở 5 ghi kết quả ca 4xx. Dòng này giải quyết phần "Event sink ở mục 3.2 (ticket 08)" của hai dòng thay đổi 20/12/2026 theo ticket 05 và 06 và phần "cấu hình Vector chạy thật … kết quả thử xuyên pipeline" của Event sink ở các dòng 19/12/2026. Sửa theo: mục 3.2, 4 và việc mở 5. Chưa sửa theo: cảnh báo và lùi offset khi sink từ chối (ticket 21), tên metric (ticket 11), TLS, danh tính trên bus và tài khoản đọc ClickHouse (ticket 12).

**Thay đổi 20/12/2026** Ticket 17 bổ sung ánh xạ TELEMETRY và ALERT v1 theo 06.4. Sửa theo: mục 3.1 và mục 6; nhánh SCAN của ticket 18 đi chung bước chọn descriptor. Chưa sửa theo: chuyển tiếp cảnh báo SOC (Phase 3).

**Thay đổi 20/12/2026** Ticket 10 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) gộp ticket 17 và 18. Sửa theo: bảng nhãn `eventClasses` của trang Sự kiện có các loại TELEMETRY, ALERT và SCAN; câu về trang Sự kiện trong “Móc vào nghiệm thu 14/20” ghi việc đã xong.

**Thay đổi 20/12/2026** Theo quyết định chấp nhận có kiểm soát Vector #24543 (người dùng, 20/12/2026, ticket 21). (1) Kiểm cấu hình đích trước khi đọc bus. (2) Giữ Vector 0.54.0 và vá nhỏ ở bước xác nhận Kafka để báo toạ độ thật khi giao thất bại. (3) Bổ sung thao tác lùi một partition có kiểm toán và kiểm phục hồi. Sửa theo: mục 2, 4, 5.2, 6 và việc mở 5, 7; 04.3 mục 9.1, 06.4 mục 3. Chưa sửa theo: kế hoạch Q15/Q35 cũ, nối cảnh báo (11), danh tính TLS và ACL (12), ca tra cứu HTTP sau phục hồi (14).

**Thay đổi 20/12/2026** Ticket 10 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md). Sửa theo: mục 5.1 ghi cách chọn bản cài để tra cứu, hiển thị chậm ghi theo số đo của từng dòng sự kiện và xử lý lỗi đọc lần ghi kho cuối. Chưa sửa theo: Tình trạng thu thập ở mục 5.2 thuộc ticket 11. Ca khai báo khoảng loại 1 thuộc ticket 15.

**Thay đổi 20/12/2026** Ticket 11 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md). Sửa theo: mục 5.2–5.3, nguồn số đo Redpanda và Vector, cách giới hạn theo nhóm, image Prometheus và hợp đồng đọc của 06.23. Chưa sửa theo: ba trường hàng đợi và giờ nhận `Status` của Agent ở mốc 2B (ticket 16), LLD bộ cài M1 đầy đủ và cảnh báo Phase 7.

**Thay đổi 20/12/2026** Theo ticket 18 của Phase 2. Đề xuất của người viết, chưa chốt hợp đồng lab SCAN. Sửa theo: mục 3.1, 5.2 và 6, gồm group `edr-event-normalize-scan`, DLQ riêng và ca thử hạn lưu qua Event Search. Chưa sửa theo: cấu hình danh tính và ACL (ticket 12), tốc độ nhận SCAN trên Tình trạng thu thập, móc vào nghiệm thu `make lab-events` (ticket 14/20). Preflight và lệnh lùi offset của ticket 21 kiểm cả cặp `edr-event-normalize-scan` và `agent.scan`; hai nguồn Kafka dùng chung bản vá báo lỗi giao.

**Thay đổi 20/12/2026** Theo ticket 12 của Phase 2 và Q44–Q45; đề xuất của người viết, chưa chốt. (1) Event normalize, Event sink, preflight và `edr-dlq` nối Redpanda bằng SCRAM-SHA-256 trên TLS và ClickHouse bằng HTTPS, xác minh CA lab; danh tính và quyền theo 06.4 mục 1. (2) Lệnh `rewind` chạy qua service `dlq-rewind` với danh tính riêng, tách khỏi danh tính phát lại `dlq`. Dòng này giải quyết phần "TLS và danh tính trên bus (ticket 12)", "tài khoản đọc ClickHouse (ticket 12)" và "cấu hình danh tính và ACL (ticket 12)" của các dòng thay đổi trước. Sửa theo: mục 3.1, 3.2, 4. Chưa sửa theo: danh tính riêng của từng người vận hành trên bus và database; kiểm toán vẫn ghi UID tiến trình.

## 1. Mục tiêu và ranh giới

Nhận lô sự kiện từ agent đã xác thực, ghi bus trước khi trả `Ack`, chuẩn hoá sang tập con OCSF, ghi kho và làm sự kiện có thể tra cứu. Một lô có thể được giao lại ở mỗi điểm. Kết quả tra cứu và phát hiện cần giữ đúng số sự kiện logic. [06.1](01-giao-tiep-agent-server.md) định nghĩa hợp đồng và tiến độ nhận. [06.4](04-luoc-do-su-kien.md) định nghĩa envelope, ID và schema kho.

```text
Simulator → Agent Gateway ──agent.events.raw / agent.scan──→ Redpanda
                    │                                           │
                    ├─ Agent Management giữ chỗ và lưu mốc      ▼
                    └─ Ack sau ghi bus + commit mốc        Event normalize
                                                        ┌────────┴────────┐
                                                        ▼                 ▼
                                                   events.norm          *.dlq
                                                        │
                                                        ▼
                                                    Event sink
                                                        │
                                         ClickHouse events_raw → view → events
                                                                        │
Web Console → API Gateway ──────────────► Event Search ──────────────────┴─── Detection engine
                 │                              └──► Prometheus (số liệu nội bộ)
                 └──► Agent Management (lấy phạm vi chặn trước khi gọi Event Search)
```

**2A** đi từ ba lần đăng nhập thất bại ở KT-05 đến Web Console, gồm gửi lại, loại trùng và phục hồi. **2B** bổ sung các loại ở [06.4 mục 1 và 3](04-luoc-do-su-kien.md), hàng đợi đầy và thử tải. `Status` cập nhật hồ sơ Máy riêng trên `agent.status`. `agent.scan` ghi lịch sử ba loại bản ghi bảo vệ. Phase 3 mới chuyển `TamperEvent` thành cảnh báo. Phase 4 thêm consumer group của Agent Management cho trạng thái hiện hành, kết quả lệnh và sự kiện gỡ cài đặt. `agent.cmdresult` thuộc luồng lệnh.

## 2. Trình tự xử lý và quyền ghi

| Bước | Module thực hiện | Điều kiện hoàn thành bước |
| --- | --- | --- |
| **1. Nhận lô** | Gateway kiểm phiên, luồng, phiên bản, giới hạn 256 bản ghi và 256 KiB, số phần tử, khoảng số và cấu trúc. Agent Management kiểm lại phiên trong giao dịch giữ chỗ từng số theo 06.1. | Bỏ phần đã xác nhận. Trả các khoảng liên tiếp cùng nhóm, tên Máy và giờ nhận đầu. Đổi nội dung số đang giữ trả `SEQ_CONFLICT` trước khi ghi bus. |
| **2. Ghi topic thô** | Gateway ghi từng khoảng thành một `RawUplinkBatch` với key `agent_id` vào `agent.events.raw` hoặc `agent.scan` ngoài giao dịch PostgreSQL. | Chỉ khi broker xác nhận đủ mọi phần, Agent Management kiểm lại phiên và commit mốc. Gateway trả `Ack` sau commit. Một phần lỗi giữ mốc cũ. |
| **3. Chuẩn hoá** | Event normalize dùng Vector/VRL, đọc envelope, tách theo index, tính `record_seq = first_seq + index` và `event_id` theo 06.4, rồi ánh xạ OCSF v1.4.0. | Mỗi bản ghi hợp lệ tới `events.norm`. Mỗi bản ghi lỗi tới topic `*.dlq` tương ứng có tọa độ để đối soát. Một lô được coi là đã xử lý khi mọi phần đã vào một trong hai đích bền. Nếu đích từ chối hẳn, xem kiểm soát offset ở mục 4. |
| **4. Ghi kho** | Event sink dùng Vector, gom lô và ghi vào ClickHouse `events_raw`. View ghi đồng bộ vào `events`. | Xác nhận khi ghi kho thành công. Vector có thể commit vượt lỗi từ chối hẳn; dùng kiểm soát ở mục 4. |
| **5. Đọc sự kiện** | API Gateway lấy phạm vi chặn qua mTLS từ Agent Management theo 06.23 mục 3. Event Search kiểm quyền và đọc bản ghi logic từ `events` theo 06.4 mục 5. Detection engine dùng cùng định danh nguồn và cùng hợp đồng đọc từ Phase 3 (06.4 việc mở 11). | SOC xem được ba bản ghi của fixture. Khi phát lại cùng lô, truy vấn/trạng thái điều tra giữ đúng số bản ghi. |

Gateway được ghi topic thô. Event normalize đọc topic thô và ghi topic chuẩn hoá/DLQ. Event sink đọc topic chuẩn hoá và ghi bảng nhận INSERT. Event Search dùng tài khoản chỉ đọc. Cấp quyền phục vụ migrate và xử lý DLQ cho các chủ thể riêng theo [06.4 mục 1](04-luoc-do-su-kien.md). Các bên kết nối Redpanda và ClickHouse dùng TLS và danh tính riêng, kể cả client Phase 1. Không công bố cổng kho. Log nghiệp vụ chứa định danh tra cứu và mã lỗi. Bản ghi gốc và DLQ được bảo vệ như dữ liệu sự kiện.

## 3. Module Go và cấu hình thành phần

- **Agent Gateway.** Module kết nối quản lý mTLS, phiên và giới hạn. Hàm `handleBatch` nhận phiên đã xác thực và lô, kiểm lô và điều phối giữ chỗ → ghi broker → xác nhận mốc. Gateway chuyển khai báo khoảng đã bỏ cho Agent Management, không ghi broker. Gọi Agent Management qua interface nội bộ. Handler gRPC lab làm phần đọc/ghi stream và ánh xạ lỗi. Broker adapter chỉ báo thành công sau vòng xác nhận producer và trả topic/partition/offset cho dấu vết chẩn đoán.
- **Agent Management.** Module tiến độ nhận sở hữu giao dịch giữ chỗ/xác nhận. Ba thao tác ghi từ Agent Gateway là `ReserveUplink`, `CommitUplink` và `DeclareGap`. Cả ba kiểm phiên, Agent, luồng, epoch, khoảng số và phạm vi chặn. Hai thao tác đầu kiểm thêm fingerprint của từng bản ghi đang giữ chỗ. Khi mốc còn số kế tiếp, `DeclareGap` kiểm khoảng bắt đầu ở số đó, ghi `agent_receive_gap` và dời mốc. API Gateway chỉ lấy các khoảng chặn qua `GetUplinkHolds` cho đường tra cứu. `OpenSession` đối chiếu `queue_epoch` và mốc agent báo theo 06.1 mục "Mở phiên và đối chiếu mốc". Kiểm tra thông qua hành vi giữ mốc sau crash, retry, chia lô lại và thay thế phiên. PostgreSQL dùng schema 06.1.
- **Thư viện ứng viên cho lab.** Dùng `crypto/tls` và `crypto/x509` cho TLS/CA, gRPC Go và Protobuf Go cho transport lab, `franz-go` cho producer Kafka-compatible, `pgx/v5` cho giao dịch Agent Management. Mỗi thư viện có nhiệm vụ cụ thể. Ghim phiên bản khi triển khai và chạy kiểm thử lỗi với broker/database thật. [gRPC Go](https://pkg.go.dev/google.golang.org/grpc) · [franz-go](https://pkg.go.dev/github.com/twmb/franz-go/pkg/kgo) · [pgx/v5](https://pkg.go.dev/github.com/jackc/pgx/v5)

### 3.1 Event normalize

Dùng source Kafka với codec bytes để VRL kiểm lỗi envelope. Biên dịch files protobuf của 06.1 và 06.4 thành descriptor set có imports rồi đóng gói cùng Vector. Transform đọc source topic, partition và offset; giải mã envelope; chọn parser theo stream/version; tách theo index. Sau ánh xạ, route bản ghi hợp lệ về `events.norm` và bản ghi lỗi về `events.raw.dlq` hoặc `agent.scan.dlq` tùy nguồn. Tên cụ thể cho DLQ là đề xuất trong phạm vi `*.dlq` của HLD. Mỗi record lỗi cần `source_topic`, `source_partition`, `source_offset`, `item_index` và `record_seq` nếu đã tách, version và mã lỗi. Nguồn giữ 72 giờ, DLQ giữ 7 ngày. Trong lab, `edr-event-normalize-scan` theo dõi tiến độ của `agent.scan` riêng khỏi `edr-event-normalize`; cả hai ghi cùng `events.norm`. Công cụ vận hành dùng `--topic agent.scan.dlq` để xem, thống kê hoặc lập kế hoạch phát lại về `agent.scan`. Lưu nguyên byte envelope gốc kèm index gốc và thông tin dựng lại ID, nhóm, tên Máy, giờ nhận theo 06.4 mục 3; công cụ DLQ cắt byte phần tử theo index (**Đã chốt**, người dùng, 20/12/2026, vì VRL không cắt được byte gốc của một phần tử). CLI vận hành thống kê, xem từng lỗi, chạy thử, phát lại có kiểm toán theo phạm vi được cấp. Không tự phát lại hoặc xoá sớm.

Mảnh VRL minh hoạ giải mã envelope. Bước tiếp theo kiểm topic và version rồi mới giải mã payload Authentication thành mảng bản ghi theo 06.4.

```vrl
envelope, decode_error = parse_proto(
  .message,
  "/etc/edr/vector/uplink.desc",
  "edr.lab.raw.v1.RawUplinkBatch"
)
if decode_error != null {
  .validation_error = "INVALID_RAW_ENVELOPE"
} else {
  .raw_batch = envelope
}
```

**Cấu hình lab (ticket 05).** Đề xuất của người viết, chưa chốt. Event normalize chạy thành service Compose `event-normalize` riêng, tách khỏi Event sink (ticket 08) để hai chặng có consumer group và tiến độ độc lập.

- **Tệp.** Cấu hình ở `deploy/vector/event-normalize.yaml`, chương trình VRL ở `deploy/vector/event-normalize.vrl`, unit test ở `deploy/vector/tests/`. Ba tệp được đóng gói trong image, không mount từ máy chủ.
- **Descriptor.** Target `edr-vector` của `deploy/docker/service.Dockerfile` build `buf` theo phiên bản ghim trong `tools/go.mod`, chạy `buf build --as-file-descriptor-set` trên `proto/edr/lab/raw/v1/raw.proto` (có import `uplink.proto`) rồi chép `uplink.desc` vào image Vector ghim digest. Không commit tệp nhị phân. Cùng bước build chạy `vector test`, nên ánh xạ sai làm hỏng build.
- **Nguồn.** Đọc `agent.events.raw` bằng group `edr-event-normalize` (hằng số ở `internal/contract/normcontract`), offset sớm nhất khi group chưa có mốc. Codec bytes và các trường topic, partition, offset, key được đặt tên rõ cho VRL.
- **Tách và route.** TELEMETRY và ALERT dùng cặp luồng/phiên bản để chọn descriptor theo 06.1. Cả hai ghi `events.norm`; ALERT 2004 chỉ lưu lịch sử qua Event sink. VRL trả một mảng: mỗi bản ghi hợp lệ là một sự kiện OCSF, mỗi phần lỗi là `{"edr_failure": {...}}` với mã lỗi theo 06.4 mục 3. Transform `route` đưa sự kiện OCSF tới sink Kafka `events.norm` với key `edr.agent_id`, JSON, `acks=all` và idempotence. Acknowledgements bật ở sink này, nên offset nguồn chỉ được commit khi mọi sự kiện tách từ bản ghi nguồn đã tới đích.
- **DLQ (ticket 06).** Remap `dlq_records` chạy `deploy/vector/event-normalize-dlq.vrl` trên nhánh `edr_failure`. Bản ghi DLQ có giá trị là nguyên byte bản ghi nguồn, key và header theo 06.4 mục 3. Sink Kafka `dead_letters` ghi `events.raw.dlq` bằng codec `raw_message`, `acks=all`, idempotence và acknowledgements, nên offset nguồn chỉ được commit khi cả phần hợp lệ lẫn phần lỗi đã được broker ghi. `message.timeout.ms=0`: DLQ tạm thời không ghi được (broker hay leader chưa sẵn sàng) thì producer giữ bản ghi và gửi lại, offset đứng ở bản ghi đó thay vì báo lỗi sau 5 phút mặc định. Đây là lỗi của cả đích, bản ghi không được xử lý lại, nên không thành vòng thử lại trên một bản ghi hỏng. `message.max.bytes` bằng giới hạn 2 MiB của topic. Đề xuất của người viết, chưa chốt. DLQ từ chối hẳn bản ghi thì chưa đạt, xem mục 4.
- **Dừng partition (ticket 06).** Thiếu toạ độ nguồn, mã lỗi ngoài tập cố định, nhánh route không khớp và lỗi chạy VRL là lỗi cấu hình hoặc lỗi lập trình, không vào DLQ. Vector 0.54.0 không có cách dừng một partition Kafka từ transform, nên các nhánh này đi sink `halt_partition`: socket Unix trong thư mục chỉ đọc của image, không bao giờ nối được. Sink giữ sự kiện mãi; xác nhận của Kafka source đi theo thứ tự offset, nên không offset nào từ bản ghi đó trở đi được commit. Bản ghi hợp lệ sau đó vẫn lên `events.norm` cho tới khi bộ đệm 500 sự kiện của sink đầy; khởi động lại sau khi sửa cấu hình thì đọc lại từ bản ghi đó và ghi lặp phần hợp lệ, vốn được phép vì ID không đổi. Đề xuất của người viết, chưa chốt.
- **Bộ đếm theo mã lỗi (ticket 06).** `log_to_metric` đếm mỗi bản ghi đi DLQ vào `edr_event_normalize_dlq_records_total{error_code, source_topic}`. Nguồn `static_metrics` cộng 0 vào từng chuỗi của tập mã mỗi 15 giây, để chuỗi có mặt từ khi khởi động và `prometheus_exporter` không xoá chuỗi lâu không có lỗi. Exporter mở cổng 9598 trong mạng `data`, không công bố ra máy chủ; Prometheus nội bộ thu từ ticket 11.
- **Công cụ vận hành DLQ (ticket 07).** Đề xuất của người viết, chưa chốt. 04.3 mục 11.4 giao việc đọc và phát lại `*.dlq` cho "công cụ vận hành" theo quyền riêng (12.1) mà không gắn vào container nào, nên công cụ là binary riêng `cmd/edr-dlq` với gói `internal/dlq`, có luật depguard riêng như agent giả lập (ADR 0001): chỉ dùng `internal/contract` (định dạng DLQ ở `normcontract`, envelope và `event_id` ở `rawcontract`) và `internal/platform`. Không có API nào, nên không có đường qua Web Console. Lệnh con:
  - `stats`: số bản ghi theo topic nguồn và mã lỗi, kèm toạ độ DLQ đầu và cuối của mỗi nhóm.
  - `show --partition P --offset O` hoặc `show --source <topic>:<partition>:<offset>`: header, byte phần tử cắt từ envelope (base64, kèm JSON khi giải mã được), và kế hoạch phát lại hoặc lý do từ chối.
  - `replay --partition P --from O1 --to O2 [--error-code MÃ] [--dry-run]`: phát lại phạm vi đã chọn của một partition về `agent.events.raw`, cách dựng theo [06.4 mục 3](04-luoc-do-su-kien.md); Event normalize đã sửa ánh xạ chuẩn hoá lại. `--dry-run` in kế hoạch, không ghi bus, không mở database.
  - `migrate`: tạo bảng kiểm toán bằng role migration.

  Công cụ đọc thẳng partition, không vào consumer group, không commit offset và không xoá bản ghi DLQ. Mỗi lần phát lại thật ghi kiểm toán vào database `edr_dlq` riêng (ADR 0002), role runtime `dlq_runtime` chỉ được INSERT (ADR 0009): dòng `dlq.replay.start` với phạm vi trước bản ghi đầu tiên (không ghi được thì dừng, không phát lại gì), một dòng `dlq.replay.record` cho mỗi bản ghi (thành công, hoặc thất bại kèm mã lý do cố định), và dòng `dlq.replay.finish`. Cả ba cùng `request_id`, cũng là header `edr-replay-request-id` của bản ghi phát lại. Người thực hiện là `cli:<UID hiệu dụng>` theo quy ước lệnh quản trị của Agent Management. Trên bus, lệnh phát lại dùng danh tính SCRAM `dlq` qua TLS, chỉ đọc DLQ và ghi đúng đích phát lại; lệnh `rewind` dùng danh tính riêng `dlq-rewind` (06.4 mục 1, ticket 12). Chưa có danh tính riêng cho từng người vận hành trên bus và database. Log chỉ chứa toạ độ, mã lỗi và `request_id`, không chứa nội dung bản ghi. Trong lab Compose, job `dlq-migrate`, service `dlq` và `dlq-rewind` thuộc profile `tools`, chạy bằng `scripts/compose.sh run --rm dlq <lệnh>` (lệnh `rewind` dùng `dlq-rewind`); service nối mạng `backend` (PostgreSQL) và `data` (Redpanda).
- **Kiểm thử.** Test tích hợp `test/integration/event_normalize_test.go` chạy image này với Redpanda thật, ghi envelope vào `agent.events.raw` và đọc kết quả trên `events.norm`. `make lab-smoke` kiểm thời hạn 72 giờ của `events.norm` và việc group đọc tiếp sau khi dựng lại lab. Ticket 06 thêm `event_normalize_dlq_test.go`: bản ghi 43 vào DLQ với nguyên byte envelope và cắt lại đúng byte phần tử, envelope hỏng có key là toạ độ, bộ đếm theo mã lỗi, nội dung không vào log, thiếu toạ độ thì offset không vượt bản ghi lỗi. Unit test VRL ở `deploy/vector/tests/event-normalize-dlq.test.yaml` có ca partition 2, offset 101. `make lab-smoke` kiểm thời hạn 7 ngày, giới hạn 2 MiB và một bản ghi hỏng vào DLQ. Ticket 07 thêm `dlq_tool_test.go`: ánh xạ hỏng đưa bản ghi 43 của KT-05 vào DLQ, thời hạn lưu của `agent.events.raw` rút về 1 giây cho tới khi topic nguồn hết bản ghi, chạy thử không tạo sự kiện, phát lại sau khi sửa ánh xạ cho sự kiện đúng ID, nhóm, tên Máy và giờ nhận, kiểm toán đủ ba loại dòng, DLQ còn nguyên; bản ghi phát lại vẫn lỗi chỉ vào DLQ thêm một lần; không ghi được kiểm toán thì không phát lại gì. `make lab-smoke` chạy công cụ qua Compose trên bản ghi hỏng: thống kê, xem theo toạ độ nguồn, phát lại bị từ chối có kiểm toán, và quyền chỉ INSERT của `dlq_runtime`.

Nếu envelope lỗi, chuyển sang nhánh DLQ trước khi xử lý tiếp. Không ghi `.message` hay `.raw_batch` vào log. Với envelope có định danh hợp lệ, dùng `agent_id` làm Kafka key. Nếu không đọc được envelope hoặc định danh, dùng key DLQ `<topic>:<partition>:<offset>` từ Kafka source, giữ nguyên byte gốc theo 06.4 mục 3. Thiếu toạ độ thì dừng partition trước khi xác nhận offset. Giữ ID ổn định và thứ tự trong batch. Khi tách lô, không drop bản ghi lỗi trong transform. Phải route nó tới sink DLQ và kiểm bằng một batch có cả bản ghi hợp lệ lẫn lỗi. Bật acknowledgements ở **sink** hoặc global theo phiên bản Vector, rồi kiểm cách acknowledgement lan qua bước tách và route. [Vector, nguồn Kafka](https://vector.dev/docs/reference/configuration/sources/kafka/) · [Vector, `parse_proto`](https://vector.dev/docs/reference/vrl/functions/#parse_proto) · [Vector, end-to-end acknowledgements](https://vector.dev/docs/architecture/end-to-end-acknowledgements/)

### 3.2 Event sink

Mảnh cấu hình sau định nghĩa hướng đọc/ghi, dùng cùng remap `checked_events` để giải mã JSON, xác thực theo 06.4 và chiếu đúng cột ClickHouse. Khi triển khai phải bổ sung remap, chứng chỉ tin cậy, xác thực broker và tài khoản chỉ ghi qua HTTPS. Không chạy trực tiếp mảnh này trên lab có dữ liệu. Khởi đầu dùng consumer group riêng, offset sớm nhất khi lab còn mới và insert đồng bộ. Truyền bí mật qua cấu hình triển khai.

**Cấu hình chạy thật trong lab (ticket 08, 20/12/2026).** Đề xuất của người viết, chưa chốt. Event sink là service Compose `event-sink`, cùng image `edr-vector` với Event normalize, cấu hình `deploy/vector/event-sink.yaml`. Image chạy unit test VRL của Event sink lúc build. Đường đi: source Kafka `events.norm` (group `edr-event-sink`, `sinkcontract.ConsumerGroup`) → remap `checked_events` (`event-sink.vrl`) kiểm từng bản ghi theo [06.4 mục 3](04-luoc-do-su-kien.md) và chiếu đúng cột `events_raw` → route `split_checked`. Nhánh hợp lệ vào sink ClickHouse như mảnh dưới. Nhánh sai qua `event-sink-dlq.vrl` vào `events.norm.dlq` và tăng `edr_event_sink_dlq_records_total`. Thiếu toạ độ nguồn hay mã lỗi lạ thì dừng partition bằng sink không bao giờ giao được, như Event normalize (mục 3.1). Sink ghi bằng tài khoản `edr_event_sink`, chỉ có INSERT trên `edr.events_raw`. Profile của tài khoản tắt `async_insert` (ClickHouse 26.3 bật mặc định) và từ chối trường lạ (`input_format_skip_unknown_fields = 0`, mặc định là 1), đúng cả khi client không gửi tham số. Job một lần `event-store-migrate` chạy `deploy/clickhouse/migrate.sh` bằng tài khoản `edr_migration` trước khi Event sink chạy, như `redpanda-config` với topic. Chỉ job này nhận mật khẩu migration. Biến môi trường: `EDR_EVENT_SINK_KAFKA_BROKERS`, `EDR_EVENT_SINK_CLICKHOUSE_ENDPOINT`, `EDR_EVENT_SINK_CLICKHOUSE_PASSWORD`. Lab nối ClickHouse qua HTTPS `https://clickhouse:8443` trong mạng `data`, xác minh chứng chỉ bằng CA lab công khai (ticket 12).

```yaml
sources:
  normalized_events:                  # Nguồn đọc sự kiện đã chuẩn hoá từ bus.
    type: kafka                       # Redpanda nói giao thức Kafka.
    bootstrap_servers: "${EDR_BROKERS}" # Địa chỉ broker, lấy từ cấu hình triển khai.
    topics: ["events.norm"]           # Chỉ đọc topic do Event normalize ghi.
    group_id: edr-event-sink          # Consumer group ổn định: offset đã commit nằm ở broker,
                                      # khởi động lại thì đọc tiếp từ đó. Đổi tên là đọc lại từ đầu.
    auto_offset_reset: earliest       # Group chưa có offset (lab mới) thì đọc từ bản ghi cũ nhất,
                                      # để không bỏ sót sự kiện đã nằm trên bus.
    decoding:
      codec: bytes                    # Giữ nguyên byte; remap checked_events tự giải mã và kiểm.

# Remap checked_events và route split_checked (không in ở đây) kiểm từng bản ghi theo 06.4
# và đưa bản sai sang DLQ trước sink. Nhờ vậy request tới ClickHouse chỉ chứa bản ghi đúng lược đồ.

sinks:
  event_store:                        # Đích ghi kho sự kiện.
    type: clickhouse
    inputs: ["split_checked.valid"]   # Chỉ nhận nhánh bản ghi hợp lệ sau remap checked_events.
    endpoint: "${EDR_CLICKHOUSE_ENDPOINT}" # HTTPS tới ClickHouse, lấy từ cấu hình triển khai.
    database: edr
    table: events_raw                 # Bảng Null; materialized view đưa sang events.
    format: json_each_row             # Mỗi sự kiện một dòng JSON, khớp tên cột của events_raw.
    skip_unknown_fields: false        # Trường lạ làm ClickHouse từ chối thay vì lặng lẽ bỏ.
    auth:
      strategy: basic
      user: edr_event_sink            # Tài khoản chỉ có INSERT trên edr.events_raw.
      password: "${EDR_CLICKHOUSE_PASSWORD}" # Lấy từ cấu hình triển khai.
    acknowledgements:
      enabled: true                   # Chỉ commit offset nguồn sau khi ClickHouse xác nhận ghi.
                                      # Tắt thì Vector có thể commit trước khi dữ liệu vào kho.
    query_settings:
      async_insert_settings:
        enabled: false                # Insert đồng bộ: ClickHouse chỉ trả thành công khi đã ghi part.
    # Cố ý không đặt request.retry_*: giữ thử lại không giới hạn mặc định của Vector 0.54.0
    # (khởi đầu 1 giây, trần 30 giây, jitter Full) cho lỗi tạm thời của cả đích.
    # Đây là ngoại lệ có ghi rõ với CODING_STANDARDS, xem mục 4.
```

Bản cấu hình đích cần kiểm `vector validate` theo phiên bản đã ghim. Cấu hình bảo mật ClickHouse và broker dùng tài khoản/ACL riêng. Nhánh SIEM tuỳ chọn, khi bật, nên dùng source/consumer group riêng trong Event sink để kiểm soát offset và độ trễ riêng. Không liên kết ACK ghi kho với tình trạng thu nhận của SIEM. [Vector, ClickHouse sink](https://vector.dev/docs/reference/configuration/sinks/clickhouse/) · [Vector, Kafka sink](https://vector.dev/docs/reference/configuration/sinks/kafka/)

## 4. Hành vi khi lỗi

| Điểm hỏng | Xử lý và bằng chứng cần giữ |
| --- | --- |
| Broker chưa xác nhận ghi | Gateway giữ mốc cũ. Agent gửi lại cùng bản ghi, có thể trong lô chia khác. Đo số retry và độ trễ ACK. |
| Broker đã nhận, Gateway chết trước khi lưu mốc | Agent nối lại và gửi bù. Hai bản sao vật lý giữ cùng ID khi chuẩn hoá, tra cứu và đếm lần khớp. |
| Agent bỏ bản ghi khi hàng đợi đầy | Agent gửi `GapNotice`. Agent Management ghi khoảng mất, dời mốc; luồng không đứng ở `SEQ_GAP`. Số bản ghi mất hiện ở metric và chi tiết máy (mục 5). |
| Mốc server lùi hoặc mất dòng tiến độ | Agent Management ghi khoảng loại 3 cho phần chênh lệch. Nếu khác epoch, chỉ ghi loại 2 khi mốc cũ dưới MaxInt64 rồi đối chiếu epoch mới từ 0. Không tạo khoảng rỗng (06.1). |
| Agent gửi lại hàng đợi đã nghỉ, ví dụ sau khi khôi phục ảnh đĩa | Agent Management từ chối epoch đó, Gateway đóng phiên với `QUEUE_EPOCH_RETIRED`. Agent tạo hàng đợi mới. Không giữ chỗ lại số cũ nên một `event_id` không thể mang nhóm mới (06.1). |
| Khôi phục PostgreSQL có thể mất giữ chỗ | Trong lab là bảo trì có kế hoạch: dừng Agent Gateway, Agent Management và Event Search trước khi restore. Lệnh phục hồi lập phạm vi bị chặn sau khôi phục theo 06.1 (kể cả hai mốc cùng 43), cận trên lấy từ topic nguồn, DLQ và ClickHouse. Nhận và khai báo bỏ trong phạm vi trả `RETRY_LATER`, Agent giữ dữ liệu; đọc loại phần bị chặn. Chỉ thu hẹp sau khi đối soát đủ bằng chứng. Phần thiếu bằng chứng giữ chặn và hiện ở số đo vận hành. Phát hiện restore tự động và cách ly thuộc Phase 7 (06.1 việc mở 15). |
| Mất phản hồi commit hoặc mất `Ack` | Đóng phiên khi không rõ kết quả commit. Khi nối lại lấy mốc từ `HelloResult`, thử riêng trước và sau commit theo 06.1. |
| Mapper không hiểu schema | Đưa phần lỗi vào DLQ. Giữ bản ghi hợp lệ trong cùng batch. DLQ tạm thời không ghi được thì producer giữ bản ghi, offset đứng lại. Nếu DLQ từ chối hẳn, bản Vector báo toạ độ để người vận hành lùi offset sau khi sửa đích. |
| Bản ghi trên `events.norm` sai so với 06.4 (thiếu trường bắt buộc, sai kiểu, sai tên cột) | Remap `checked_events` của Event sink route bản ghi sang DLQ, đếm theo mã lỗi và cho bản ghi hợp lệ đi tiếp. Đây là lỗi vĩnh viễn của từng bản ghi nên không chặn partition. Nếu DLQ không ghi được, xử lý theo dòng trên. |
| ClickHouse không truy cập được | Event sink thử lại không giới hạn theo đoạn **Thử lại của Event sink** bên dưới. Offset không đi qua bản ghi chưa ghi kho. Tình trạng thu thập chuyển Chậm rồi Suy giảm theo mục 5.2. Dữ liệu chờ trên broker trong thời hạn lưu 72 giờ. |
| ClickHouse từ chối do sai schema đích hoặc thiếu quyền (4xx) | Chặn lỗi cấu hình đã biết ở lần khởi động. Nếu phát sinh sau khi chạy, finalizer báo đúng toạ độ các bản ghi bị từ chối; bản ghi hợp lệ không đi DLQ. Sửa đích, dừng group và kiểm mốc. Nếu đã commit qua bản ghi lỗi, lùi về toạ độ đó trước khi mở lại. |
| Dữ liệu có trong ClickHouse nhưng offset chưa commit | Phát lại được phép. 06.4 định nghĩa cách đọc một ID logic và rule cần chống đếm lặp. |
| Consumer backlog vượt retention hoặc đĩa đầy | Cảnh báo, xuất số liệu phạm vi thời gian/offset không còn phục hồi được và ghi nhận suy giảm trên bảng vận hành. Việc giữ đủ dữ liệu cần được đo cùng R6/R7. |

**Thử lại của Event sink.** **Đã chốt** (người dùng, 19/12/2026, sau review lần 3; việc mở 5): giữ thử lại không giới hạn mặc định của Vector cho lỗi tạm thời của cả đích ClickHouse (mất kết nối, quá tải, 5xx). Đây là ngoại lệ có ghi rõ với quy tắc thử lại có giới hạn của [CODING_STANDARDS](../../CODING_STANDARDS.md). Quy tắc đó nhằm không để một bản ghi hỏng chặn cả partition. Ở Event sink, bản ghi hỏng đã bị tách sang DLQ trước sink, nên lỗi còn lại thuộc cả đích chứ không thuộc bản ghi nào. Bỏ request sau N lần sẽ làm mất dữ liệu hợp lệ hoặc cần thêm một trình giám sát khởi động lại; chờ đích phục hồi thì không mất gì trong thời hạn lưu của broker. Với Vector 0.54.0, sink ClickHouse mặc định `request.retry_attempts` bằng MaxInt64, khoảng chờ khởi đầu 1 giây, giãn theo dãy Fibonacci tới trần 30 giây, jitter `Full` (đã kiểm bằng `vector generate`). Mảnh YAML ở mục 3.2 cố ý không đặt các khoá này và ghi chú lý do. Ba ràng buộc đi kèm. (1) Remap `checked_events` kiểm từng bản ghi theo 06.4 và route bản sai sang DLQ, như dòng tương ứng ở bảng trên. (2) Lỗi kéo dài phải nhìn thấy được: Tình trạng thu thập chuyển Suy giảm khi đích lỗi liên tục từ 60 giây (mục 5.2), cùng tuổi chờ và lag tăng. (3) Khi đích từ chối hẳn, xử lý theo dòng ClickHouse từ chối ở bảng trên.

**Đã chốt (người dùng, 20/12/2026): chấp nhận có kiểm soát.** Cả DLQ và ClickHouse đã tái hiện #24543 trên Vector 0.54.0: Kafka source chỉ lưu offset của kết quả `Delivered`, nhưng một kết quả `Delivered` về sau có thể đẩy mốc qua bản ghi bị từ chối. Ticket 06 đo với offset 1 bị từ chối ở DLQ rồi group commit tới 4; ticket 08 đo với ClickHouse trả 404 ở offset 1 rồi group commit tới 3. Giữ luồng ghi của Vector. [Vector #24543](https://github.com/vectordotdev/vector/issues/24543)

- **Khởi động.** `edr-vector-preflight` kiểm topic nguồn, đích, quyền Kafka qua Metadata và trần hiệu lực qua DescribeConfigs. Trần producer và DLQ phải chừa phần bao tối thiểu 4 KiB so với nguồn, đích `events.norm` nhận ít nhất bằng nguồn. Trong lab, DLQ và producer giới hạn 2 MiB, nguồn mặc định 1 MiB. Đây là kiểm cấu hình; sau khi chạy, quyền, schema hoặc kích thước thực của bản ghi sau biến đổi vẫn có thể thay đổi. ClickHouse chạy HTTPS trực tiếp trong mạng data; kiểm quyền INSERT, kiểu cột và view ghi bằng tài khoản Event sink, không chèn dòng thăm dò. Lab không đặt proxy trước ClickHouse (ticket 12); nếu thêm, phải kiểm giới hạn thân yêu cầu ở proxy. `lab-smoke` gọi lại cùng lệnh kiểm.
- **Cảnh báo.** Image `edr-vector` biên dịch Vector v0.54.0 từ commit `2b8b875681fbf4ef8da827650f75e936f16a36a4`, xác minh archive và dùng `Cargo.lock`. Bản vá `deploy/vector/kafka-source-delivery.patch` báo từng xác nhận Kafka không thành công, với `topic`, `partition`, `offset` nguồn và `error_code` trong log JSON. Cảnh báo không chứa payload hoặc phản hồi ClickHouse, không áp giới hạn log theo thời gian. Tắt log chi tiết của retry vì phản hồi ClickHouse có thể chứa dữ liệu. Một xác nhận là một bản ghi Kafka nguồn, kể cả khi lô đầu vào tách ra nhiều phần. Hai mã cố định là `DELIVERY_REJECTED` (từ chối hẳn) và `DELIVERY_ERRORED` (xác nhận đã kết thúc bằng lỗi tạm thời); mã là trạng thái giao của Vector, không suy ngược HTTP status hoặc đích từ finalizer. Bộ đếm tại mục 5.2. Bản vá giữ nguyên hành vi commit và không tự lùi offset.
- **Phục hồi.** Sửa đích, dừng mọi instance của group bị ảnh hưởng, xem toạ độ trong log, rồi dùng `edr-dlq rewind` như 06.4 mục 3. Nếu group chưa commit qua lỗi thì mở lại từ mốc hiện có, không cần lùi. Nếu có nhiều cảnh báo, kiểm lần lượt từng partition, chọn offset lỗi nhỏ nhất còn lưu và có thể phục hồi tại partition đó. Đánh dấu trường hợp quá hạn lưu để đối soát. Lượt đọc lại có thể tạo bản sao vật lý; loại trùng theo 06.4 mục 5.
- **Bỏ bản vá.** Khi nâng Vector, kiểm với DLQ và ClickHouse từ chối riêng một bản ghi giữa hai bản ghi thành công. Bỏ bản vá khi upstream giữ mốc trước bản ghi lỗi mà không tự lặp vô hạn với lỗi vĩnh viễn, hoặc có cảnh báo toạ độ tương đương để phục hồi có kiểm toán. Nếu upstream vẫn có thể vượt lỗi dù đã báo đúng toạ độ, vẫn cần lệnh lùi có kiểm toán. Giữ kiểm cấu hình khi nâng phiên bản.

**Kết quả nhánh ClickHouse với Vector 0.54.0 và ClickHouse 26.3.77.6 (ticket 08, 20/12/2026).** Test trong `test/integration/event_sink_test.go`, mỗi ca dùng broker, kho và Event sink thật, offset đọc từ broker.

- Bản ghi sai lược đồ: bản ID sai, bản thiếu giờ phát sinh và bản không phải JSON vào `events.norm.dlq` với mã và nguyên byte. Hai bản hợp lệ trước và sau chúng vào kho, offset đi qua cả nhóm, bộ đếm tăng đúng theo mã.
- ClickHouse không truy cập được: dừng 75 giây (mặc định của `make test`) và 15 phút (chạy một lần với `EDR_IT_CLICKHOUSE_OUTAGE=15m`). Offset đứng ở bản ghi chưa vào kho, không bản ghi nào vào DLQ. ClickHouse trở lại thì Event sink ghi đủ 21 bản ghi mà không khởi động lại: sau 4 giây với ca 75 giây và 9 giây với ca 15 phút. Hai mươi bản ghi nằm trong bộ đệm 500 sự kiện của sink, nên ca này chưa đo backlog vượt bộ đệm (R6, R7).
- Thiếu quyền INSERT: ClickHouse 26.3 trả HTTP 500 với `Code: 497 … (ACCESS_DENIED)`. Vector coi đó là lỗi tạm thời và thử lại; log ghi lý do ở mức WARN. Partition đứng: không dòng nào vào kho, offset không đi, không bản ghi hợp lệ nào vào DLQ. Cấp lại quyền (sửa `users.d`, ClickHouse tự nạp lại) thì Event sink ghi tiếp từ offset chưa hoàn thành mà không khởi động lại. Luồng thiếu thời hạn trong `event_retention` cũng trả 500 (`throwIf`) và xử lý như ca này.
- Sai lược đồ đích (bảng `events_raw` không còn): ClickHouse trả 404. Vector không thử lại 4xx: log ghi `Not retriable; dropping the request` ở mức ERROR, kèm mã HTTP, không kèm thân lỗi. Không có bản ghi sau thành công thì offset đứng ở bản ghi đầu chưa vào kho, không bản ghi hợp lệ nào vào DLQ. Vector 0.54.0 không tự đọc lại request đã bỏ: phải sửa lược đồ rồi khởi động lại Event sink, sau đó Event sink đọc tiếp từ offset đó và ghi đủ. ClickHouse 26.3 trả 400 cho trường lạ hay sai kiểu và 403 cho sai mật khẩu; Vector cũng bỏ không thử lại các mã này.
- **Q15/Q35, lỗi vĩnh viễn ở offset 101 (ticket 21).** Hai ca mặc định `TestEventNormalizeRecoversRecordRejectedByDLQ` và `TestEventSinkRecoversRecordRejectedByClickHouse` đọc toạ độ từ log, kiểm bộ đếm và dùng chính toạ độ để lùi offset. Sau khi sửa và mở lại, kiểm ID logic của cả ba bản ghi trong ClickHouse. Nghiệm thu đường HTTP qua Event Search thuộc ticket 14.
- Ngắt sau INSERT trước khi commit: giết Event sink (SIGKILL) ngay khi mười dòng đã vào kho. Offset đã commit là -1, Event sink mới đọc lại từ đầu. Kết quả có 20 dòng vật lý và 10 ID logic.
- Gom lô khác khi ghi lại: lượt đầu ghi mười bản ghi thành mười khối INSERT. Lùi offset của group về 0 thì lượt phát lại ghi cả mười bản trong một khối. Kết quả có 20 dòng vật lý, 10 ID logic, và lần ghi đầu thắng khi chọn theo [06.4 mục 5](04-luoc-do-su-kien.md). Bảng `events` không nhân bản nên `insert_deduplicate` không có tác dụng (`non_replicated_deduplication_window = 0`): mọi lần ghi lại thành bản sao vật lý, đường đọc loại trùng theo `event_id`.

## 5. Web Console và vận hành

### 5.1 Máy và Sự kiện

Chi tiết **Máy** chọn đúng bản cài trong lịch sử. Agent Management trả lần thấy cuối theo phiên, lần nhận sự kiện cuối theo lô sự kiện mới đã commit và các khoảng thiếu. Heartbeat, khai báo khoảng và phục hồi mốc không làm mới lần nhận sự kiện. Event Search trả lần ghi kho cuối theo quy tắc đọc của 06.4 mục 5. Khi không lấy được phạm vi chặn đầy đủ, chỉ phần đọc sự kiện trả lỗi 503. Mất kho chỉ làm lỗi phần phụ thuộc kho.

Hiển thị thời điểm, luồng, lý do và số bản ghi nếu biết. Loại 1 ghi “Dữ liệu đã bị bỏ”. Loại 2 báo tạo lại hàng đợi, số mất chưa biết. Loại 3 báo “Cần đối soát” vì dữ liệu có thể còn trong kho.

Trang **Sự kiện** mở trực tiếp hoặc qua **Xem sự kiện** với `agent_id` đã chọn. Theo [06.23 mục 3](23-danh-tinh-va-quan-tri.md), API Gateway kiểm phiên và quyền rồi chuyển đến container Event Search. Chỉ trả dữ liệu sau kiểm phạm vi và lưu bằng chứng khi bật kiểm toán. Không cho xem protobuf hay DLQ. Pipe, tác vụ xuất và cây tiến trình thuộc Phase 3.

| Thao tác | Quy tắc lab |
| --- | --- |
| Lọc | Tìm Máy, chọn một bản cài trong lịch sử, loại, từ giờ đến giờ. Khi chọn Máy qua bộ lọc, mặc định dùng bản cài hiện hành nếu có. Mặc định 24 giờ qua theo giờ phát sinh. Chuyển sang giờ nhận để xem gửi bù. Lưu UTC, hiển thị giờ trình duyệt. |
| Giới hạn | Tối đa 30 ngày, 30 giây mỗi truy vấn, 2 truy vấn đồng thời mỗi người và 8 toàn lab. Báo lý do khi vượt. ClickHouse chỉ đọc, tham số hoá và giới hạn tài nguyên riêng. |
| Phân trang | 50 dòng mặc định, tối đa 200. Áp quy tắc đọc của 06.4 mục 5, gồm phạm vi bị chặn sau khôi phục, hạn lưu, loại trùng và nhóm lúc nhận, trước khi đếm. Cursor theo giờ đã chọn và ID. Kiểm lại quyền mỗi trang. |
| Danh sách và chi tiết | Tên Máy lúc nhận (rỗng hiện “Chưa biết”), loại, kết quả, ID, giờ phát sinh, nhận, ghi kho và phiên bản từ cùng dòng logic. Chi tiết có thêm JSON OCSF đã lọc. Tách trạng thái đang tải, rỗng và lỗi. Nhãn “Ghi kho chậm” đánh dấu dòng đã đo được chênh lệch từ giờ nhận đến giờ ghi kho ít nhất 60 giây sau khi trừ dung sai lệch đồng hồ 5 giây (cách hiển thị lab, đề xuất của người viết, chưa chốt). Không suy ra hết TTL hoặc tình trạng tồn đọng từ trang rỗng. |

### 5.2 Tình trạng thu thập

Prometheus thu số đo nội bộ mỗi 15 giây, giữ 7 ngày. Web Console qua API Gateway và Event Search, chỉ dùng truy vấn định sẵn. Loại số tổng ngoài phạm vi ngay ở phản hồi. Làm mới mỗi 30 giây khi tab hiển thị. Kiểm lại quyền và không gia hạn phiên. Dừng Prometheus không làm ngừng nhận, ghi và tra cứu sự kiện. Không công bố cổng Prometheus và Vector.

| Chặng | Đơn vị và trạng thái | Nguồn số đo, đề xuất của người viết, chưa chốt (việc mở 6) |
| --- | --- | --- |
| Agent | Bản ghi và byte payload chờ gửi, số khoảng và số bản ghi thiếu nếu biết | Từ 2B, `Status` mang số bản ghi, số byte payload chờ gửi và tuổi bản ghi chờ lâu nhất do Agent đo bằng đồng hồ đơn điệu của chính nó. Agent Management giữ bản mới nhất của bản cài hiện hành cùng giờ nhận `Status` theo đồng hồ của chính nó, rồi xuất gauge có nhãn nhóm kèm giờ nhận đó. Tuổi của số đo tính từ giờ nhận `Status`, không từ giờ Prometheus thu mẫu; quá 90 giây là **Chưa có số liệu** dù gauge vẫn được thu đều. Ở 2A, phần hàng đợi hiện **Chưa có số liệu**. Khoảng thiếu đọc từ `agent_receive_gap`. |
| Chuẩn hoá | Lô chờ xử lý, tốc độ nhận và chuẩn hoá, lý do lọc | Offset cao nhất của từng partition và offset đã commit, lấy từ metric Redpanda theo cặp `agent.events.raw` / `edr-event-normalize` và `agent.scan` / `edr-event-normalize-scan`. Tốc độ và lý do lọc lấy từ metric nội bộ của Vector. |
| Ghi kho | Sự kiện chuẩn hoá chờ ghi, lỗi đích, thời điểm cập nhật | Cùng cách với `events.norm` và group Event sink. Chuỗi lỗi tính từ bộ đếm lỗi và bộ đếm đã gửi của sink ClickHouse. |
| DLQ | Số phần tử lỗi theo nguyên nhân, tách riêng số envelope không đọc được | Bộ đếm theo mã lỗi do Event normalize tăng khi route sang DLQ. Mã lỗi là tập cố định nên nhãn có giới hạn. |

Prometheus thu `edr_kafka_source_delivery_failures_total{component_id,error_code}` tại `event-normalize:9598` (`raw_batches`) và `event-sink:9598` (`normalized_events`). Vector có thể thêm nhãn loại thành phần cố định; không đưa topic, partition hoặc offset vào nhãn. Ticket 11 cảnh báo khi `DELIVERY_REJECTED` tăng và dùng log JSON của cùng instance để lấy toạ độ; luồng scrape hiện có tách khỏi bộ đếm bản ghi được đưa sang DLQ.

**Nguồn chạy trong lab 2A.** Redpanda v26.3.1 xuất `redpanda_kafka_max_offset` và `redpanda_kafka_consumer_group_committed_offset` từ `/public_metrics`, bật số đo theo partition. Vector xuất số lô nhận và số sự kiện chuẩn hoá qua `component_sent_events_total` của Kafka source `raw_batches` và sink `normalized_events`. Lỗi thử INSERT lấy từ `http_client_errors_total` và `http_client_responses_total` (HTTP 4xx/5xx) của Event sink. Số đã gửi thành công của `event_store` kết thúc chuỗi lỗi. DLQ dùng `edr_event_normalize_dlq_records_total` và `edr_event_sink_dlq_records_total`. Mã `INVALID_RAW_ENVELOPE` đếm envelope, các mã khác đếm từng bản ghi. Bản Vector có patch ticket 21 xuất thêm `edr_kafka_source_delivery_failures_total`; chỉ hiện mã lỗi và bộ đếm ở đúng chặng cho phiên có quyền toàn hệ thống.

**Tuổi chờ trên bus.** Event Search ước lượng từ chuỗi Prometheus, không đọc nội dung bus. Với mỗi partition, tìm mẫu gần nhất mà offset cao nhất chưa vượt offset đã commit hiện tại. Bản ghi chưa xử lý cũ nhất được ghi vào bus sau mẫu đó, nên tuổi chờ là giờ đánh giá trừ timestamp của mẫu. Kết quả có thể cao hơn thực tế tối đa một chu kỳ thu (15 giây). Nếu không tìm thấy mẫu trong 7 ngày giữ của Prometheus, tuổi chờ lấy bằng 7 ngày. **Chuỗi lỗi đích** bắt đầu ở mẫu đầu tiên bộ đếm lỗi tăng mà bộ đếm đã gửi không tăng, kết thúc ở mẫu bộ đếm đã gửi tăng, nên cũng sai tối đa 15 giây. Ca thử ngưỡng dựng chuỗi mẫu tổng hợp và đồng hồ điều khiển được.

**Phạm vi nhóm (Q28).** Tài khoản giới hạn nhóm chỉ thấy chặng Agent theo nhãn nhóm và khoảng thiếu của Agent đang thuộc nhóm được phép. Chuẩn hoá, ghi kho và DLQ là số chung của cả hệ thống nên bị bỏ khỏi phản hồi, không chỉ ẩn trên màn hình.

Không cộng các chặng khác đơn vị. Xét theo thứ tự dưới đây rồi dừng ở dòng đầu tiên khớp. Hàng trống có tuổi chờ bằng 0 khi số lượng đo được là 0. Không coi mất số đo là hàng trống. Đích chuyển sang lỗi từ lần ghi thất bại đầu tiên, kết thúc chuỗi lỗi khi ghi thành công.

| Thứ tự xét | Điều kiện đầu tiên đúng cho từng chặng |
| --- | --- |
| 1. Chưa có số liệu | Thiếu số đo cần thiết, giờ không hợp lệ hoặc mẫu mới nhất của bất kỳ số đo cần thiết nào đã quá 90 giây. |
| 2. Suy giảm | Bản ghi chờ lâu nhất từ 300 giây trở lên hoặc đích ghi lỗi liên tục từ 60 giây trở lên. |
| 3. Chậm | Bản ghi chờ lâu nhất từ 60 giây hoặc đích đang lỗi ghi, kể cả lỗi vừa bắt đầu. |
| 4. Bình thường | Đích không lỗi. Hàng trống hoặc tuổi chờ dưới 60 giây. |

**Đồng hồ.** Nguồn đo thời gian lỗi liên tục và tuổi chờ bằng đồng hồ của chặng đó. Với hàng trên bus, tính từ lúc vào chặng, không dùng giờ phát sinh trên Máy. Prometheus tính độ cũ theo giờ đánh giá trừ timestamp của mẫu thực gần nhất trên cùng đồng hồ, trả tuổi cùng số đo. Không dùng giờ tải trang hay thời điểm trả kết quả thay cho giờ mẫu. Event Search và các bộ tính theo cửa sổ nhận đồng hồ qua tham số để thử được các ngưỡng. Khi buộc phải so mốc khác máy, đề xuất `maxClockSkew = 5s` cho lab. Mốc đi trước trong hạn được kẹp về `now`, vượt hạn thì bỏ số đo, tăng bộ đếm lệch giờ và hiện **Chưa có số liệu**. Phát cảnh báo toàn hệ thống thuộc Phase 7.

**Tín hiệu vận hành** gồm số batch ACK/retry/`SEQ_GAP`, số lần từ chối hàng đợi đã nghỉ, số khoảng mất và số bản ghi mất theo loại khoảng (đọc từ `agent_receive_gap`), số khoảng đang bị chặn sau khôi phục và tuổi của khoảng lâu nhất, thời gian ghi bus, lag theo topic/group, số sự kiện hợp lệ/DLQ, lỗi INSERT, tuổi của bản ghi chưa xử lý cũ nhất và phân bố chênh lệch `time` → `received_at` → `ingest_time`. Dùng nhãn giới hạn như stream và loại lỗi trong metrics. Agent ID, `record_seq` và offset dùng cho log có kiểm soát. Cần cảnh báo khi thời gian giữ còn lại tiến gần thời gian phải xử lý hết backlog.

### 5.3 Cài đặt và nâng cấp

Khi nâng cấp, dừng Gateway cũ, sao lưu và chuyển mốc theo 06.1. Đối chiếu mốc và thử riêng hồ sơ Phase 1 có tên rỗng hoặc toàn khoảng trắng trước khi mở lại. Cài role và migration PostgreSQL, topic và ACL, schema ClickHouse và view, descriptor set và cấu hình Vector. Bổ sung Prometheus và container `edr-event-search`, kèm quy tắc `depguard` theo ADR 0001. Nâng toàn bộ bên đọc `agent.status` trước khi Gateway phát `Status` mới. Kiểm hai header và tin Phase 1 không header theo 06.1, kể cả khi xen kẽ với ngắt phiên. Chạy smoke test simulator. Đóng gói image, migration, descriptor, config mẫu và bộ kiểm định với phiên bản rõ để thử offline. Lab đóng gói cấu hình Prometheus trong image `edr-prometheus:dev` do `make images` tạo. Thêm image đó vào tập `docker image save` cùng các image lab, nạp bằng `docker image load` và dùng Compose với `up --no-build --pull never` trên máy offline. LLD đóng gói M1 sẽ quy định bản cài đầy đủ.

## 6. Tiêu chí xem xét trước khi viết mã

Bảng là ca kiểm tra cần triển khai. Đối chiếu [kế hoạch Phase 2, mục Nghiệm thu và Thử tải](../04-ke-hoach-trien-khai-backend-va-console.md) khi duyệt. Các bài Compose dùng project tạm và cổng riêng.

| Test | Bằng chứng yêu cầu |
| --- | --- |
| Golden fixture Authentication ba sự kiện của KT-05 | Ba bản ghi logic, trường OCSF và metadata khớp, SOC tra được theo agent, ngày và ID. |
| Fixture tổng hợp TELEMETRY và ALERT v1 (ticket 17) | Tiến trình, DLL, mạng, tệp, Windows 7045, 4698 và Detection Finding đi từ Gateway qua ClickHouse tới Event Search, tra được theo loại và ID. ALERT giữ 90 ngày. |
| Khôi phục mất chỗ 44, đổi nhóm, thử truy cập thẳng ID và tải trang kế | Hai nhóm không thấy 44 kể cả ở số đếm và lần ghi cuối. Mất RPC phạm vi trả 503. Khi đủ bằng chứng chỉ nhóm gốc thấy 44 với tên và ba mốc đúng. |
| Envelope hỏng, topic `agent.events.raw`, partition 2, offset 101 | Giữ byte gốc và key `agent.events.raw:2:101`; khi DLQ từ chối hẳn, dùng toạ độ cảnh báo để phục hồi. |
| Nguồn số đo của Tình trạng thu thập | Chuỗi offset tổng hợp cho tuổi chờ lệch không quá 15 giây. Tài khoản giới hạn nhóm chỉ nhận chặng Agent và khoảng thiếu của nhóm mình, phản hồi không có số bus, kho, DLQ. 2A hiện hàng đợi Agent là Chưa có số liệu. |
| Đồng hồ điều khiển được, số liệu hợp lệ | Tuổi chờ 59/60/299/300 giây lần lượt Bình thường/Chậm/Chậm/Suy giảm khi không lỗi. Lỗi 30 giây, chờ 10 giây là Chậm. Lỗi 60 giây là Suy giảm, ghi thành công thì xét lại tuổi chờ. |
| Độ cũ của mẫu và lệch giờ | Mẫu đúng 90 giây còn dùng được, quá 90 giây là Chưa có số liệu dù đích từng lỗi. Thử mốc tương lai đúng dung sai và vượt 1 ms. Đổi giờ máy Event Search không làm đổi tuổi do Prometheus tính. |
| Redpanda xác nhận nhưng mất ACK / restart Gateway | Giữ nhóm, tên Máy, giờ nhận và ID từng bản ghi. Mốc xác nhận tiến đúng thứ tự. Lặp lại khi agent gửi lại bằng lô chia khác (06.4 mục 6). |
| Agent khai báo khoảng đã bỏ, agent tạo lại hàng đợi | Mốc dời đúng, có dòng `agent_receive_gap`, chi tiết máy hiện khoảng mất; bản ghi của hàng đợi mới không bị khử trùng nhầm. |
| Agent gửi lại hàng đợi A đã nghỉ sau khi có B, với mốc 43 rồi mốc 30, Máy đã đổi nhóm | `SessionClosed` `QUEUE_EPOCH_RETIRED`, không có chỗ giữ mới cho A. 44 chỉ thấy ở nhóm gốc, 31–43 không ghi lại. Simulator tạo hàng đợi mới và gửi tiếp. |
| Khôi phục bản sao có mốc 43 khi kho đã có 44–47, dịch vụ đã dừng | Lệnh phục hồi lập khoảng chặn 44–47 từ ba kho trước khi mở dịch vụ. Gửi lại 44 nhận `RETRY_LATER`, số từ 48 vẫn nhận nếu không giao khoảng chặn. Không nhóm nào thấy 44–47. |
| Đối soát thiếu bằng chứng cho 44–47 | Phạm vi giữ nguyên sau khi khởi động lại. Số đo hiện một khoảng đang chặn và tuổi của nó. Không có thao tác cách ly trong Phase 2. |
| Quay lại sau khi agent đổi nhóm | Kiểm phiên hiện hành, không tiến mốc từ phiên cũ. Bản ghi đang giữ chỗ dùng nhóm ban đầu. Bản ghi mới dùng nhóm mới dù nằm trong cùng lô. |
| Lỗi trong một record của batch, branch DLQ bị ngắt | Record tốt và record lỗi đến đúng chỗ. Khi DLQ chỉ gián đoạn tạm thời, offset đứng. Khi DLQ từ chối hẳn, kiểm cảnh báo toạ độ và phục hồi theo mục 4. |
| ClickHouse lỗi trước khi INSERT và gián đoạn sau INSERT | Bản ghi được chạy lại khi đích phục hồi và kết quả đọc logic đúng. |
| ClickHouse dừng 15 phút | Event sink thử lại liên tục, offset không commit vượt bản ghi chưa ghi kho, Tình trạng thu thập hiện Suy giảm. Khi ClickHouse trở lại, dữ liệu được ghi đủ mà không cần khởi động lại Event sink. |
| Lô trên `events.norm` có một bản ghi sai lược đồ đích | Bản sai vào DLQ với mã lỗi, bản đúng vào kho, partition không bị chặn. |
| Hai bản sao của 44 khác nhóm trong cùng một khối INSERT | Theo 06.4 mục 6: nhóm có `received_at` sớm hơn luôn thấy 44, nhóm kia không lần nào thấy. |
| Lỗi 4xx xen giữa những lần ghi thành công | Offset 100 và 102 thành công, 101 bị từ chối. Đọc toạ độ 101 từ cảnh báo rồi lùi offset sau khi sửa đích. Kiểm đủ ba ID logic, riêng 101 chỉ được ghi một lần. |
| Insert chia lô khác sau rebalance hoặc replay | Không tăng số đếm logic. Ghi số row vật lý, chi phí truy vấn và giới hạn dedup của cấu hình. |
| Dữ liệu gửi muộn, invalid timestamp và truy vấn thiếu quyền | Dữ liệu hợp lệ muộn vẫn thấy; dữ liệu sai được phân loại; API từ chối request thiếu quyền theo thiết kế IAM. |
| Load và cài offline | Có số đo R6/R7/R9, profile lô/kết nối, độ trễ mốc ACK và lưu kho, đĩa/retention, bản cài lab tái lập. |

**CI dự kiến.** Mỗi PR chạy `make check`, gồm kiểm hợp đồng, unit, tích hợp và `make lab-events` cho KT-05, mất phản hồi, chia lô, DLQ, hàng đợi đã nghỉ, khôi phục, TTL. `make lab-console` giữ 12 ca Phase 1 và thử ba vai trò, truy cập trực tiếp bằng ID, lỗi kiểm toán, mất kho và mất số liệu. `make lab-upgrade` giữ Phase 0 lên 1, thử chuyển mốc Phase 1 lên 2 bị gián đoạn và chạy lại, TLS, quyền trái phép và client cũ.

**Móc vào nghiệm thu 14/20.** Thêm `TestScanHistoryUplink`, `TestScanHistoryRetentionReplay`, `TestScanHistoryRewindOnlyAllowsSourceGroupPair` và `TestVectorPreflightRejectsAnUndersizedScanDLQ` trong `test/integration` vào mẫu `go test -run` của `make lab-events` nếu target chạy mẫu chọn ca. Ca uplink đưa fixture qua gRPC mTLS, Redpanda, hai chặng Vector, ClickHouse và Event Search; ca TTL dùng cùng giờ nhận, TTL 120/300 giây và đồng hồ đọc tiêm vào để thử phát lại trước và sau hạn. Trên trang Sự kiện của ticket 10, bảng nhãn `eventClasses` đã có 6007 (Quét), 7002 (Cách ly tệp) và 2004 (Phát hiện) từ danh sách loại của ticket 17. Dùng bộ lọc bản cài và `class_uid` có sẵn, rồi mở chi tiết theo ID để kiểm `scan.uid`, `edr.item_id` hoặc `edr.tamper_type`. Class 2004 dùng chung cho can thiệp và cảnh báo tại máy; `edr.tamper_type` nhận biết lịch sử can thiệp.

**Nghiệm thu 2B.** Chạy riêng `make lab-load` với 100 Agent, mỗi Agent có chứng chỉ và hàng đợi riêng, 2 sự kiện/giây, gom tối đa một giây. Tải đều 15 phút, ngắt mạng 99 Agent trong 5 phút và dừng ClickHouse 5 phút là ba bài độc lập. Đo bằng đồng hồ đơn điệu, kiểm ID thực gửi và ID logic. Khi tải đều, `Ack` p95 ≤ 500 ms, p99 ≤ 2 giây, phát sinh tới tra được p95 ≤ 10 giây, trang 50 dòng trong 24 giờ p95 ≤ 3 giây. Sau phục hồi, bắt kịp trong 5 phút khi vẫn nhận dữ liệu mới. Agent còn kết nối nhận hai `Ack` liên tiếp cách nhau tối đa 5 giây. Đo chi phí CPU, RAM, đĩa, số bản sao vật lý và mất dữ liệu. Không chấp nhận mất bản ghi hợp lệ khi còn đủ dung lượng.

Techlead còn duyệt ánh xạ ngoài Authentication, hợp đồng mở rộng và cấu hình triển khai. R6/R7/R9 và kiểm chứng offset là công việc thực nghiệm.

## 7. Việc còn mở

Rà soát ngày 07/12/2026 theo 04.3 v0.7. Số của từng dòng giữ cố định để dẫn, ví dụ "LLD 9.1 việc mở 2". Dòng đã giải quyết thì ghi **Đã chốt** kèm nguồn ngay trong dòng, không xoá dòng. Việc về hợp đồng uplink ghi ở [06.1](01-giao-tiep-agent-server.md), việc về schema kho ghi ở [06.4](04-luoc-do-su-kien.md).

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Dictionary IoC lỗi làm dừng ghi sự kiện.** Khi 06.17 đưa dictionary IoC vào view ghi, dictionary lỗi thì view ghi lỗi và mọi INSERT dừng (04.3 mục 9.11, quy tắc). Bảng ở mục 4 cần thêm dòng này: dấu hiệu nhận biết; bảng đệm `ioc_active` giữ cho dictionary luôn nạp được; cảnh báo hệ thống khi quá 15 phút không làm mới được. | [04.3, mục 9.1 và 9.11](../03-kien-truc-backend-ban-01-04.html) | Dev backend | Trước khi đưa nhãn IoC vào view ghi |
| 2 | **Chưa có nơi thu số liệu vận hành và phát cảnh báo hệ thống.** Mục 5 liệt kê lag, DLQ, retry, lỗi INSERT…, nhưng 04.3 mục 8.1 không có thành phần nào thu các số này và báo "pipeline suy giảm" trong mạng cách ly. 04.3 đã có tiền lệ: Detection engine đọc trạng thái làm mới và trạng thái dictionary rồi ghi cảnh báo hệ thống vào topic `alert` (9.11). Đề xuất sửa HLD: chọn thành phần giữ việc này (mở rộng Detection engine, hoặc thêm bộ giám sát vào bộ cài) và trình Techlead trước khi viết LLD. **Đã chốt** Prometheus nội bộ và Event Search cho Phase 2 (người dùng, 19/12/2026, 04.3 v0.9 mục 8.1 và 9.9). Còn chọn nơi phát cảnh báo hệ thống ở Phase 7. | [04.3, mục 8.1 và 9.11](../03-kien-truc-backend-ban-01-04.html) · [Kế hoạch, việc 7.1](../04-ke-hoach-trien-khai-backend-va-console.md) | Techlead | Trước Phase 7; sớm hơn nếu làm khung vận hành ở việc 2.2 |
| 3 | **Hiển thị khoảng mất dữ liệu.** Khi 06.1 việc mở 1 chốt bản tin khai báo khoảng đã bỏ, thêm metric cho khoảng mất và trạng thái "dữ liệu đã bị bỏ" ở chi tiết máy (mục 5). **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: mục 4, 5 và 6. Còn chờ 06.1 việc mở 1 được chốt và thiết kế màn hình chi tiết máy. **Đã chốt** cho lab Phase 2 (người dùng, 19/12/2026, Q6, Q13, Q21, Q37, Q39, Q49) theo mục 5.1. Phân biệt khoảng đã bỏ và khoảng cần đối soát. | [06.1, việc còn mở](01-giao-tiep-agent-server.md) · [Kế hoạch, việc 2.4](../04-ke-hoach-trien-khai-backend-va-console.md) | Dev backend | Sau 06.1 việc mở 1 |
| 4 | **Dung sai đồng hồ.** **Đã đưa vào bản nháp, chưa chốt** giá trị 5 giây cho `maxClockSkew`. Đối chiếu với đồng bộ giờ của lab. | [Tiêu chuẩn thời gian giữa nhiều máy](../../CODING_STANDARDS.md) | Techlead, vận hành | Trước việc 2.2 |
| 5 | **Giới hạn thử lại của Event sink.** **Đã đưa vào bản nháp, chưa chốt** 25 lần, khoảng chờ khởi đầu 1 giây, trần 30 giây (mục 4). Kiểm offset khi hết lượt cùng ca 4xx của Vector #24543 và chọn trình giám sát khởi động lại Event sink. **Đã chốt** (người dùng, 19/12/2026, sau review lần 3) thay đề xuất trên: giữ thử lại không giới hạn mặc định của Vector cho lỗi tạm thời của cả đích, ghi là ngoại lệ với CODING_STANDARDS; bản ghi sai lược đồ tách sang DLQ trước sink; không cần trình giám sát khởi động lại. Còn kiểm offset với ca 4xx của Vector #24543. **Đã đo (ticket 08, 20/12/2026):** Vector 0.54.0 commit vượt bản ghi bị ClickHouse trả 4xx khi bản ghi sau thành công (mục 4). **Đã chốt** (người dùng, 20/12/2026): chấp nhận có kiểm soát; ticket 21 kiểm cấu hình, báo toạ độ từ finalizer đã vá và lùi offset có kiểm toán (mục 4). | Mục 3.2, 4 · [Thử lại có giới hạn](../../CODING_STANDARDS.md) | Techlead, dev backend | Trước việc 2.3 |
| 6 | **Nguồn số đo của Tình trạng thu thập.** **Đã đưa vào bản nháp, chưa chốt** nguồn ở mục 5.2. Chốt với đội Agent ba trường hàng đợi trong `Status` (04.2 mục 11). Ticket 11 triển khai nguồn server của lab 2A ở mục 5.2 theo bản nháp; chốt nguồn với đội Agent ở ticket 16. | Mục 5.2 · [Kế hoạch, việc 2.2](../04-ke-hoach-trien-khai-backend-va-console.md) | Dev backend, đội Agent | Trước việc 2.2 |
| 7 | **Offset qua bản ghi bị DLQ từ chối (Q15).** Vector 0.54.0 commit qua bản ghi mà sink DLQ từ chối hẳn (thiếu quyền, sai cấu hình topic) khi bản ghi sau thành công, như mục 4 ghi. Phương án trong cùng ranh giới container: (a) build Vector từ mã nguồn ghim với bản vá Kafka source dừng partition khi một xác nhận không phải `Delivered`, khởi động lại thì đọc lại từ bản ghi đó, không thử lại vòng lặp; tốn một tầng build Rust trong image và giữ bản vá tới khi upstream sửa. (b) Chấp nhận cho lab có giới hạn: loại các lý do từ chối đã biết (giới hạn 2 MiB, topic tạo ở mỗi lần dựng và smoke kiểm, quyền kiểm ở ticket 12) và cảnh báo khi sink DLQ lỗi; vẫn mất bản ghi lỗi nếu DLQ từ chối vì lý do khác. (c) Viết lại Event normalize bằng Go: giữ container, đổi công nghệ của mục 3.1. **Đề xuất của người viết, chưa chốt:** (a). **Đã chốt** (người dùng, 20/12/2026): chấp nhận có kiểm soát; cho phép bản vá nhỏ chỉ để báo toạ độ ở bước xác nhận Kafka, giữ Vector và giữ nguyên cách commit. Các phần bù, ca kiểm và điều kiện bỏ bản vá ở mục 4. | Mục 4 · [Vector #24543](https://github.com/vectordotdev/vector/issues/24543) · [Kế hoạch, Q15](../04-ke-hoach-trien-khai-backend-va-console.md) | Techlead, người dùng | Trước nghiệm thu 2A |
