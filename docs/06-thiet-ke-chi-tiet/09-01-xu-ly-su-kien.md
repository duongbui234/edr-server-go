# LLD luồng 9.1 – Xử lý sự kiện

**HLD cha** [04.3 v0.7, mục 2–3, 8.1, 9.1, 9.4 và 12](../03-kien-truc-backend-ban-01-04.html)  
**Mã 06.x** Chờ đối chiếu danh mục 06 chính thức.  
**Trạng thái** Bản nháp đề nghị review, với cấu hình và bộ ca kiểm chứng cho lát cắt Authentication.  
**Thay đổi 07/12/2026** Theo 06.1 và 06.4 bản cùng ngày; đề xuất của người viết, chưa chốt. (1) Số thứ tự theo bản ghi: lô mang `first_seq`, `count`, agent được chia lô lại; ID từng bản ghi không đổi khi chia lô khác. (2) Agent khai báo khoảng đã bỏ bằng `GapNotice`; thêm thao tác `DeclareGap` và đối chiếu mốc khi mở phiên. (3) Hiển thị khoảng mất ở chi tiết máy và metric (việc mở 3). Sửa theo: mục 2, 3, 3.1, 4, 5, 6 và việc mở 3.

## 1. Mục tiêu và ranh giới

Nhận lô sự kiện từ agent đã xác thực, ghi bus trước khi trả `Ack`, chuẩn hoá sang tập con OCSF, ghi kho và làm sự kiện có thể tra cứu. Một lô có thể được giao lại ở mỗi điểm. Kết quả tra cứu và phát hiện cần giữ đúng số sự kiện logic. [06.1](01-giao-tiep-agent-server.md) định nghĩa hợp đồng và tiến độ nhận. [06.4](04-luoc-do-su-kien.md) định nghĩa envelope, ID và schema kho.

```text
Simulator → Agent Gateway ──agent.events.raw / agent.scan──→ Redpanda
                    │                                           │
                    ├─ Agent Management lưu tiến độ nhận         ▼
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
                                                        Event Search ───┴─── Detection engine
```

`agent.scan` còn một consumer group riêng của Agent Management theo 9.4. `agent.status` và `agent.cmdresult` xử lý ở các luồng phiên/lệnh tương ứng. Console đi qua API Gateway đến Event Search. Detection engine bắt đầu từ sự kiện đã vào ClickHouse, theo LLD 06.16. Nhánh xuất sự kiện tới SIEM của Event sink tắt mặc định. Alert sink đọc topic `alert` ở 9.10 và là nhánh khác.

## 2. Trình tự xử lý và quyền ghi

| Bước | Module thực hiện | Điều kiện hoàn thành bước |
| --- | --- | --- |
| **1. Nhận batch** | Agent Gateway kiểm danh tính phiên, stream, phiên bản, giới hạn, khoảng số thứ tự (`first_seq`, `count`) và `count` khớp số phần tử. Agent Management ghi tiến độ theo 06.1. | Batch hợp lệ có envelope ổn định (nhóm, thời điểm nhận, `queue_epoch`) kể cả khi Gateway đổi phiên hoặc agent chia lô lại. Không tiến mốc qua khoảng thiếu, trừ khoảng agent đã khai báo bằng `GapNotice`. |
| **2. Ghi topic thô** | Gateway ghi một record protobuf trên `agent.events.raw` hoặc `agent.scan`, key `agent_id`. | Broker xác nhận thành công rồi Gateway cập nhật mốc và mới gửi `Ack`. Timeout được xử lý như kết quả ghi chưa rõ. |
| **3. Chuẩn hoá** | Event normalize dùng Vector/VRL, đọc envelope, tách theo index, tính `record_seq = first_seq + index` và `event_id` theo 06.4, rồi ánh xạ OCSF. | Mỗi bản ghi hợp lệ tới `events.norm`. Mỗi bản ghi lỗi tới topic `*.dlq` tương ứng có tọa độ để đối soát. Một lô được coi là đã xử lý khi mọi phần đã vào một trong hai đích bền. |
| **4. Ghi kho** | Event sink dùng Vector, gom lô và ghi vào ClickHouse `events_raw`. View ghi đồng bộ vào `events`. | Chỉ xác nhận offset có kết quả ghi kho thành công. Một lỗi giữa partition chưa được xử lý thì offset commit không được vượt nó. |
| **5. Đọc sự kiện** | Event Search kiểm quyền và phạm vi truy vấn, đọc bản ghi logic từ `events`. Detection engine dùng cùng định danh nguồn. | SOC xem được ba bản ghi của fixture. Khi phát lại cùng lô, truy vấn/trạng thái điều tra giữ đúng số bản ghi. |

Gateway được ghi topic thô. Event normalize đọc topic thô và ghi topic chuẩn hoá/DLQ. Event sink đọc topic chuẩn hoá và ghi bảng nhận INSERT. Event Search dùng tài khoản chỉ đọc. Cấp quyền phục vụ migrate và xử lý DLQ cho các chủ thể riêng theo mục 2, 3 của HLD. Log nghiệp vụ chứa định danh tra cứu và mã lỗi. Bản ghi gốc và DLQ được bảo vệ như dữ liệu sự kiện.

## 3. Module Go và cấu hình thành phần

- **Agent Gateway.** Module kết nối quản lý mTLS, phiên và giới hạn. Module ingest nhận `HandleBatch(ctx, verifiedSession, batch)`, kiểm lô và điều phối giữ chỗ → ghi broker → xác nhận mốc. `HandleGapNotice(ctx, verifiedSession, notice)` chuyển khai báo khoảng đã bỏ cho Agent Management, không ghi broker. Gọi Agent Management qua interface nội bộ. Handler gRPC lab làm phần đọc/ghi stream và ánh xạ lỗi. Broker adapter chỉ báo thành công sau vòng xác nhận producer và trả topic/partition/offset cho dấu vết chẩn đoán.
- **Agent Management.** Module tiến độ nhận sở hữu giao dịch giữ chỗ/xác nhận. Ba operation nội bộ đề xuất là `ReserveUplink`, `CommitUplink` và `DeclareGap`. Hai operation đầu kiểm ID phiên, agent, stream, khoảng số thứ tự và fingerprint của lô đang giữ chỗ; `DeclareGap` kiểm khoảng bắt đầu ở mốc + 1, ghi `agent_receive_gap` và dời mốc. `OpenSession` đối chiếu `queue_epoch` và mốc agent báo theo 06.1 mục "Mở phiên và đối chiếu mốc". Kiểm tra thông qua hành vi giữ mốc sau crash, retry, chia lô lại và thay thế phiên. PostgreSQL dùng schema 06.1.
- **Thư viện ứng viên cho lab.** Dùng `crypto/tls` và `crypto/x509` cho TLS/CA, gRPC Go và Protobuf Go cho transport lab, `franz-go` cho producer Kafka-compatible, `pgx/v5` cho giao dịch Agent Management. Mỗi thư viện có nhiệm vụ cụ thể. Ghim phiên bản khi triển khai và chạy kiểm thử lỗi với broker/database thật. [gRPC Go](https://pkg.go.dev/google.golang.org/grpc) · [franz-go](https://pkg.go.dev/github.com/twmb/franz-go/pkg/kgo) · [pgx/v5](https://pkg.go.dev/github.com/jackc/pgx/v5)

### 3.1 Event normalize

Dùng source Kafka với codec bytes để VRL kiểm lỗi envelope. Biên dịch files protobuf của 06.1 và 06.4 thành descriptor set có imports rồi đóng gói cùng Vector. Transform đọc source topic, partition và offset; giải mã envelope; chọn parser theo stream/version; tách theo index. Sau ánh xạ, route bản ghi hợp lệ về `events.norm` và bản ghi lỗi về `events.raw.dlq` hoặc `agent.scan.dlq` tùy nguồn. Tên cụ thể cho DLQ là đề xuất trong phạm vi `*.dlq` của HLD. Mỗi record lỗi cần `source_topic`, `source_partition`, `source_offset`, `item_index` và `record_seq` nếu đã tách, version và mã lỗi. Khi công cụ có thể lấy lại record nguồn qua offset, dùng tham chiếu để đối soát trong thời gian lưu.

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

Khi xuất bản ghi, dùng `agent_id` từ envelope làm Kafka key. Giữ ID ổn định và thứ tự trong batch. Khi tách lô, không drop bản ghi lỗi trong transform. Phải route nó tới sink DLQ và kiểm bằng một batch có cả bản ghi hợp lệ lẫn lỗi. Bật acknowledgements ở **sink** hoặc global theo phiên bản Vector, rồi kiểm cách acknowledgement lan qua bước tách và route. [Vector, nguồn Kafka](https://vector.dev/docs/reference/configuration/sources/kafka/) · [Vector, `parse_proto`](https://vector.dev/docs/reference/vrl/functions/#parse_proto) · [Vector, end-to-end acknowledgements](https://vector.dev/docs/architecture/end-to-end-acknowledgements/)

### 3.2 Event sink

Mảnh cấu hình sau định nghĩa hướng đọc/ghi, dùng cùng remap `checked_events` để giải mã JSON, xác thực theo 06.4 và chiếu đúng cột ClickHouse. Remap và file quyền kết nối cần bổ sung khi triển khai. Khởi đầu dùng consumer group riêng, offset sớm nhất khi lab còn mới và insert đồng bộ. Truyền bí mật qua cấu hình triển khai.

```yaml
sources:
  normalized_events:
    type: kafka
    bootstrap_servers: "${EDR_BROKERS}"
    topics: ["events.norm"]
    group_id: edr-event-sink
    auto_offset_reset: earliest
    decoding:
      codec: bytes

sinks:
  event_store:
    type: clickhouse
    inputs: ["checked_events"]
    endpoint: "${EDR_CLICKHOUSE_ENDPOINT}"
    database: edr
    table: events_raw
    format: json_each_row
    acknowledgements:
      enabled: true
    query_settings:
      async_insert_settings:
        enabled: false
```

Bản cấu hình đích cần kiểm `vector validate` theo phiên bản đã ghim. Cấu hình bảo mật ClickHouse và broker dùng tài khoản/ACL riêng. Nhánh SIEM tuỳ chọn, khi bật, nên dùng source/consumer group riêng trong Event sink để kiểm soát offset và độ trễ riêng. Không liên kết ACK ghi kho với tình trạng thu nhận của SIEM. [Vector, ClickHouse sink](https://vector.dev/docs/reference/configuration/sinks/clickhouse/) · [Vector, Kafka sink](https://vector.dev/docs/reference/configuration/sinks/kafka/)

## 4. Hành vi khi lỗi

| Điểm hỏng | Xử lý và bằng chứng cần giữ |
| --- | --- |
| Broker chưa xác nhận ghi | Gateway giữ mốc cũ. Agent gửi lại cùng bản ghi, có thể trong lô chia khác. Đo số retry và độ trễ ACK. |
| Broker đã nhận, Gateway chết trước khi lưu mốc | Agent reconnect và gửi lại. Có thể thấy hai record vật lý với cùng identity nguồn. Mapper dựng cùng ID nên lần đọc logic và lần khớp dùng lại định danh. |
| Agent bỏ bản ghi khi hàng đợi đầy | Agent gửi `GapNotice`. Agent Management ghi khoảng mất, dời mốc; luồng không đứng ở `SEQ_GAP`. Số bản ghi mất hiện ở metric và chi tiết máy (mục 5). |
| Mốc server lùi sau khi khôi phục PostgreSQL | `OpenSession` nhận mốc agent báo và ghi khoảng `kind = 3` (06.1). Bản ghi trong khoảng có thể vẫn nằm trong kho; đọc theo ID logic nên không đếm trùng. |
| Mapper không hiểu schema | Đưa phần lỗi vào DLQ. Giữ bản ghi hợp lệ trong cùng batch. Nếu DLQ không ghi được, offset liên quan phải giữ để xử lý lại. |
| ClickHouse không truy cập được | Event sink retry lỗi tạm thời theo giới hạn đã chốt. Khi quá ngưỡng, báo lag và chuyển trạng thái pipeline thành suy giảm, giữ dữ liệu theo dung lượng và thời hạn lưu broker. |
| ClickHouse từ chối INSERT, lệnh có thể đã ghi một phần | Xem là kết quả chưa hoàn tất. Kiểm phiên bản, quyền, schema, materialized view và metadata lỗi. Tiến hành replay theo offset trong lab để đối soát bản ghi logic. Chỉ đánh dấu thành công những phần đã được xử lý theo cam kết. |
| Dữ liệu có trong ClickHouse nhưng offset chưa commit | Phát lại được phép. 06.4 định nghĩa cách đọc một ID logic và rule cần chống đếm lặp. |
| Consumer backlog vượt retention hoặc đĩa đầy | Cảnh báo, xuất số liệu phạm vi thời gian/offset không còn phục hồi được và ghi nhận suy giảm trên bảng vận hành. Việc giữ đủ dữ liệu cần được đo cùng R6/R7. |

**Điểm cần kiểm chứng trên bản Vector chọn.** Tài liệu sink ClickHouse phân loại một số lỗi HTTP là không retry. Báo cáo upstream Vector #24543 mô tả trường hợp Kafka source có thể commit vượt qua một bản ghi bị sink từ chối nếu bản ghi sau thành công. Vì vậy kiểm chứng phải đưa **một lỗi 4xx ở giữa hai lô thành công** và đọc offset cuối cùng, cả ở nhánh ghi ClickHouse và khi ghi DLQ bị từ chối. Chấp nhận bản Vector/cấu hình dựa trên bằng chứng offset không vượt bản ghi chưa xử lý theo thiết kế. Nếu bản đang thử không đạt, thử bản vá hoặc phiên bản đã sửa trong cùng ranh giới container. Nếu chỉ có phương án đổi container, topic hoặc cam kết ghi, trình thay đổi HLD trước khi chốt. [Vector, retry của ClickHouse sink](https://vector.dev/docs/reference/configuration/sinks/clickhouse/) · [Vector #24543](https://github.com/vectordotdev/vector/issues/24543)

## 5. Web Console và vận hành

**Màn hình chi tiết máy** lấy danh tính, nhóm và trạng thái kết nối từ Agent Management. Liên kết **Xem sự kiện** mở Event Search với agent ID và khoảng giờ. Khi `agent_receive_gap` có dòng của máy, màn hình hiện "dữ liệu đã bị bỏ" kèm thời điểm ghi nhận, luồng, số bản ghi và lý do (hàng đợi đầy, agent tạo lại hàng đợi, mốc server lùi), để SOC biết khoảng trống trong sự kiện là mất dữ liệu chứ không phải máy không hoạt động. Trên bảng sự kiện hiển thị giờ phát sinh, loại, máy, kết quả. Chi tiết thêm giờ nhận, ID, phiên bản schema, dữ liệu chuẩn hoá theo quyền. Các trạng thái UI cần phân biệt không có kết quả, dữ liệu đang đến chậm, lỗi truy vấn và bằng chứng đã hết hạn khi có căn cứ. Lọc và xem chi tiết qua API Gateway và Event Search theo 04.3 mục 9.8–9.9.

Đề xuất API lab cho Event Search là `GET /api/v1/events` với giới hạn thời gian, agent và phân trang, cùng `GET /api/v1/events/{event_id}` để mở một bản ghi. Mọi truy vấn qua quyền của phiên đăng nhập. Đây là giao diện thử nghiệm cho lát cắt; DSL pipe, tác vụ xuất và cây tiến trình được mở rộng trong LLD của 9.9.

**Tín hiệu vận hành** gồm số batch ACK/retry/`SEQ_GAP`, số khoảng mất và số bản ghi mất theo loại khoảng (đọc từ `agent_receive_gap`), thời gian ghi bus, lag theo topic/group, số sự kiện hợp lệ/DLQ, lỗi INSERT, tuổi của bản ghi chưa xử lý cũ nhất và phân bố chênh lệch `time` → `received_at` → `ingest_time`. Dùng nhãn giới hạn như stream và loại lỗi trong metrics. Agent ID, `record_seq` và offset dùng cho log có kiểm soát. Cần cảnh báo khi thời gian giữ còn lại tiến gần thời gian phải xử lý hết backlog.

**Cài lab** theo thứ tự tạo role và migration PostgreSQL, các topic và ACL, schema ClickHouse và view, descriptor set và config Vector, rồi khởi động Gateway/Agent Management. Chạy smoke test simulator. Đóng gói image, migration, descriptor, config mẫu và bộ kiểm định với phiên bản rõ để thử offline. LLD đóng gói M1 sẽ quy định bản cài đầy đủ.

## 6. Tiêu chí xem xét trước khi viết mã

| Test | Bằng chứng yêu cầu |
| --- | --- |
| Golden fixture Authentication ba sự kiện của KT-05 | Ba bản ghi logic, trường OCSF và metadata khớp, SOC tra được theo agent, ngày và ID. |
| Redpanda xác nhận nhưng mất ACK / restart Gateway | Cùng group snapshot, cùng ID từng bản ghi, mốc ACK đi đúng thứ tự. Lặp lại khi agent gửi lại bằng lô chia khác (06.4 mục 6). |
| Agent khai báo khoảng đã bỏ, agent tạo lại hàng đợi | Mốc dời đúng, có dòng `agent_receive_gap`, chi tiết máy hiện khoảng mất; bản ghi của hàng đợi mới không bị khử trùng nhầm. |
| Quay lại sau khi agent đổi nhóm | Kiểm phiên hiện hành, không tiến mốc từ phiên cũ. Lô pending giữ nhóm đã ghi nhận, lô mới dùng nhóm mới. |
| Lỗi trong một record của batch, branch DLQ bị ngắt | Record tốt và record lỗi đến đúng chỗ. Nếu DLQ chưa ghi, offset không được đi qua batch. |
| ClickHouse lỗi trước khi INSERT và gián đoạn sau INSERT | Bản ghi được chạy lại khi đích phục hồi và kết quả đọc logic đúng. |
| Lỗi 4xx xen giữa những lần ghi thành công | Đối chiếu record nguồn, record ClickHouse/DLQ và offset đã commit. Xác minh hành vi ở phiên bản Vector thực dùng. |
| Insert chia lô khác sau rebalance hoặc replay | Không tăng số đếm logic. Ghi số row vật lý, chi phí truy vấn và giới hạn dedup của cấu hình. |
| Dữ liệu gửi muộn, invalid timestamp và truy vấn thiếu quyền | Dữ liệu hợp lệ muộn vẫn thấy; dữ liệu sai được phân loại; API từ chối request thiếu quyền theo thiết kế IAM. |
| Load và cài offline | Có số đo R6/R7/R9, profile lô/kết nối, độ trễ mốc ACK và lưu kho, đĩa/retention, bản cài lab tái lập. |

Các mục Techlead cần chốt cho bước sau gồm transport và phần phiên theo R9, kích thước và cách lưu tiến độ nhận, phiên bản OCSF cùng danh sách mapping ngoài Authentication, cơ chế khai báo khoảng thiếu do agent đã bỏ bản ghi (`GapNotice` ở 06.1), cấu hình ClickHouse dedup/TTL và bằng chứng Vector đạt các ca offset. Quyết định thuộc HLD, giả định lab và kết quả kiểm chứng được ghi vào từng mục trước khi chuyển trạng thái duyệt.

## 7. Việc còn mở

Rà soát ngày 07/12/2026 theo 04.3 v0.7. Số của từng dòng giữ cố định để dẫn, ví dụ "LLD 9.1 việc mở 2". Dòng đã giải quyết thì ghi **Đã chốt** kèm nguồn ngay trong dòng, không xoá dòng. Việc về hợp đồng uplink ghi ở [06.1](01-giao-tiep-agent-server.md), việc về schema kho ghi ở [06.4](04-luoc-do-su-kien.md).

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Dictionary IoC lỗi làm dừng ghi sự kiện.** Khi 06.17 đưa dictionary IoC vào view ghi, dictionary lỗi thì view ghi lỗi và mọi INSERT dừng (04.3 mục 9.11, quy tắc). Bảng ở mục 4 cần thêm dòng này: dấu hiệu nhận biết; bảng đệm `ioc_active` giữ cho dictionary luôn nạp được; cảnh báo hệ thống khi quá 15 phút không làm mới được. | [04.3, mục 9.1 và 9.11](../03-kien-truc-backend-ban-01-04.html) | Dev backend | Trước khi đưa nhãn IoC vào view ghi |
| 2 | **Chưa có nơi thu số liệu vận hành và phát cảnh báo hệ thống.** Mục 5 liệt kê lag, DLQ, retry, lỗi INSERT…, nhưng 04.3 mục 8.1 không có thành phần nào thu các số này và báo "pipeline suy giảm" trong mạng cách ly. 04.3 đã có tiền lệ: Detection engine đọc trạng thái làm mới và trạng thái dictionary rồi ghi cảnh báo hệ thống vào topic `alert` (9.11). Đề xuất sửa HLD: chọn thành phần giữ việc này (mở rộng Detection engine, hoặc thêm bộ giám sát vào bộ cài) và trình Techlead trước khi viết LLD. | [04.3, mục 8.1 và 9.11](../03-kien-truc-backend-ban-01-04.html) · [Kế hoạch, việc 7.1](../04-ke-hoach-trien-khai-backend-va-console.md) | Techlead | Trước Phase 7; sớm hơn nếu làm khung vận hành ở việc 2.2 |
| 3 | **Hiển thị khoảng mất dữ liệu.** Khi 06.1 việc mở 1 chốt bản tin khai báo khoảng đã bỏ, thêm metric cho khoảng mất và trạng thái "dữ liệu đã bị bỏ" ở chi tiết máy (mục 5). **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: mục 4, 5 và 6. Còn chờ 06.1 việc mở 1 được chốt và thiết kế màn hình chi tiết máy. | [06.1, việc còn mở](01-giao-tiep-agent-server.md) · [Kế hoạch, việc 2.4](../04-ke-hoach-trien-khai-backend-va-console.md) | Dev backend | Sau 06.1 việc mở 1 |
