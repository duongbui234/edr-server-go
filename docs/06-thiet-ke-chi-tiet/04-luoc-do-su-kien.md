# 06.4 – Lược đồ sự kiện backend

**HLD cha** [04.3 v0.7, mục 9.1, 9.4, 9.9–9.11 và 12](../03-kien-truc-backend-ban-01-04.html)  
**Nguồn trường của agent** [04.2, mục 11](../02-kien-truc-agent-windows-ban-01-04.html)  
**Trạng thái** Bản nháp cho backend. Authentication có schema mẫu. Các nhóm còn lại có phạm vi ánh xạ để bổ sung fixture và xác nhận với agent thật.  
**Thay đổi 07/12/2026** Theo 06.1 bản cùng ngày (đánh số theo bản ghi, `queue_epoch`); đề xuất của người viết, chưa chốt. (1) `RawUplinkBatch` thêm `queue_epoch`. (2) `event_id` tính từ `(agent_id, queue_epoch, stream, record_seq)`, không còn phụ thuộc cách chia lô; fixture mới. (3) Metadata `edr.queue_epoch`, `edr.record_seq` thay `edr.seq`. (4) Bộ kiểm thử thêm ca agent chia lô lại và ca hàng đợi mới. Sửa theo: mục 2, 5 và 6; việc mở 6. Kế hoạch mục 1, việc 2.1 và mục 4 đã sửa theo cùng ngày.

## 1. Từ nguồn tới kho

| Nguồn nghiệp vụ | Đường đi theo HLD | Phần cần giữ trong schema |
| --- | --- | --- |
| Thông tin máy `TS-TEL-01` | `Status → agent.status → Agent Management` | OS, kiến trúc, hostname, domain, IP/MAC, phiên bản và thông tin cập nhật có sẵn. |
| Đăng nhập/đăng xuất `TS-TEL-02` | `TELEMETRY → agent.events.raw → events.norm` | Tài khoản, SID, kết quả, kiểu đăng nhập, nguồn, thời điểm. Authentication class 3002. |
| Tiến trình, DLL, mạng, tệp `TS-TEL-03…06` | Cùng nhánh telemetry | Giữ trường được mô tả ở 04.2 mục 11, gồm quan hệ tiến trình, hash và địa chỉ. Mỗi class có fixture riêng trước khi bật hỗ trợ. |
| Service và scheduled task | Cùng nhánh telemetry | Giữ tên, đường dẫn thực thi và tài khoản theo 04.2. Ánh xạ class cần review cùng phần telemetry mở rộng. |
| Phát hiện tại máy | `ALERT → agent.events.raw → events.norm` | Detection Finding class 2004. Giữ loại phát hiện, độ nghiêm trọng, đối tượng và hành động. Detection engine có nhánh chuyển tiếp sang `alert` theo 9.10. |
| Quét, cách ly, bị can thiệp | `SCAN → agent.scan` | Hai consumer group độc lập. Event normalize lưu lịch sử qua `events.norm`. Agent Management giữ trạng thái hiện tại. Class OCSF của từng loại cần xác nhận theo 04.3 mục 9.4. |

Topic `agent.events.raw`, `agent.scan` và `events.norm` đều dùng key `agent_id`. Thứ tự có ý nghĩa trong một partition; các nhánh và các topic có thể xử lý khác tốc độ. Trạng thái lệnh và cảnh báo nghiệp vụ tiếp tục thuộc PostgreSQL theo mục 12.2.

## 2. Envelope nội bộ và định danh

Gateway giữ nguyên payload đã nhận và gắn thông tin đã xác thực. Bản sau dành cho lab, dùng chung descriptor với [06.1](01-giao-tiep-agent-server.md) khi biên dịch Protobuf.

```proto
syntax = "proto3";

package edr.lab.raw.v1;

import "uplink.proto";

message RawUplinkBatch {
  string agent_id = 1;
  string group_id = 2;
  int64 first_received_time_unix_ms = 3;
  edr.lab.uplink.v1.UplinkBatch batch = 4;
  bytes queue_epoch = 5;
}
```

- **Định danh sự kiện.** Lấy SHA-256 hex chữ thường của UTF-8 theo mẫu `edr-uplink-v1:<agent_id>:<queue_epoch>:<stream_number>:<record_seq>`. UUID viết chuẩn chữ thường, `queue_epoch` viết hex chữ thường 32 ký tự, số dùng thập phân. `record_seq = batch.first_seq + index`, với `index` bắt đầu từ 0 theo vị trí **trước lọc**: nếu bản ghi thứ nhất lỗi, bản ghi tiếp theo vẫn là `first_seq + 1`. Vì số gắn với bản ghi theo 06.1, agent chia lô khác khi gửi lại thì mỗi bản ghi vẫn giữ ID. Agent tạo lại hàng đợi thì `queue_epoch` đổi, nên bản ghi mới có số trùng bản ghi cũ vẫn có ID khác.
- **Ba mốc giờ.** `time` là lúc sự kiện xảy ra trên máy. `received_at` là mốc Gateway giữ chỗ lần đầu. `ingest_time` là mốc view ghi từng lần vào ClickHouse. Lưu UTC và giữ cả ba để phân biệt dữ liệu đến muộn với thời gian xử lý chậm. Partition theo ngày `received_at` giữ retry của cùng ID ở cùng ngày. Đây là lựa chọn cần đo R7.
- **Nguồn dữ liệu.** `edr.agent_id`, `edr.group_id`, `edr.stream`, `edr.queue_epoch`, `edr.record_seq`, `edr.event_id` và `edr.received_at` là metadata nội bộ. Record DLQ giữ thêm `item_index` để chỉ vị trí trong lô nguồn. Khi chuyển JSON qua trình duyệt hoặc tích hợp dùng JavaScript, biểu diễn `record_seq` bằng chuỗi thập phân để giữ nguyên giá trị lớn.
- **Định danh khi sửa lỗi.** Replay giữ envelope, payload và thứ tự phần tử gốc. Khi chạy lại mapper đã sửa, cùng bản ghi nguồn vẫn giữ cùng ID. Nếu phải thay nghĩa định danh hoặc sửa hồ sơ đang hiển thị, cần công việc migration/backfill có đối soát riêng.

Fixture đầu tiên là lô `first_seq = 42`, `count = 3` của luồng TELEMETRY. Mỗi chuỗi phải sinh đúng ID ở dòng ngay dưới.

```text
edr-uplink-v1:00000000-0000-4000-8000-000000000005:00112233445566778899aabbccddeeff:1:42
5d30a582d58671901763ffc1fe07e35059668694053547262ebcd5430f635970
edr-uplink-v1:00000000-0000-4000-8000-000000000005:00112233445566778899aabbccddeeff:1:43
7054b2588dd6d1c790d678176c40429e519fb5d41c13f0e7331dd3689aacb5bc
edr-uplink-v1:00000000-0000-4000-8000-000000000005:00112233445566778899aabbccddeeff:1:44
ff4e9727fe42670defd548034cf87c1dd8e90a8dae5c0147ce2cdc3c585c33ed
```

## 3. Mapping Authentication mẫu

Lab dùng **tập con OCSF v1.4.0** và kiểm theo phiên bản này. HLD quyết định dùng OCSF kèm trường `edr`. Phiên bản dùng cho sản phẩm, profile và class ngoài Authentication cần được duyệt theo dữ liệu agent thật. [OCSF v1.4.0, Authentication](https://github.com/ocsf/ocsf-schema/blob/v1.4.0/events/iam/authentication.json) · [OCSF v1.4.0, Detection Finding](https://github.com/ocsf/ocsf-schema/blob/v1.4.0/events/findings/detection_finding.json)

| Đích | Quy tắc mẫu |
| --- | --- |
| `category_uid`, `class_uid`, `type_uid` | Category 3, class 3002. `type_uid = 3002 × 100 + activity_id`. |
| `activity_id`, `status_id` | Logon 1, Logoff 2. Success 1, Failure 2. Giá trị thiếu hoặc chưa hỗ trợ đi DLQ cho fixture v1, thay vì gán là đăng nhập thất bại. |
| `severity_id`, `time`, `metadata.version` | Mức thông tin 1 trong lab; thời điểm UTC theo mili giây từ nguồn; phiên bản schema `1.4.0`. Mức cảnh báo SOC do Detection engine quyết định. |
| `user.name`, `user.uid`, `src_endpoint.ip` | Ánh xạ tài khoản, SID và IP nguồn khi có. Kiểm định dạng IP trước khi tách cột. IP thiếu là một giá trị chưa quan sát được, dấu hiệu này được giữ khi truy vấn. |
| `edr.windows_event_id`, `edr.logon_type` | Giữ thông tin Windows cho tra cứu. Chỉ đưa các trường đã chọn vào payload chuẩn hoá. |
| `edr.*` | Thêm định danh và provenance từ envelope. Bản ghi Kafka mang một sự kiện chuẩn hoá. Mỗi record lỗi giữ source topic/partition/offset, index nếu đã tách được và mã lỗi. |

`raw` ở ClickHouse chứa **JSON sự kiện đã chuẩn hoá** với tập con OCSF và `edr`. Payload protobuf gốc nằm trên topic nguồn trong thời gian lưu cấu hình. Console truy cập sự kiện qua Event Search. Log vận hành dùng ID và mã lỗi, tránh chứa SID, tài khoản, nội dung nhạy cảm hoặc nguyên payload. Điều tra DLQ cần quyền đọc theo dữ liệu gốc.

## 4. DDL ClickHouse đề xuất cho lab

Mẫu dưới đây dùng `events_raw` làm bảng nhận INSERT và materialized view ghi sang `events`. Bảng `events_raw` dùng Null engine theo ý định HLD là không giữ lịch sử. TTL bảy ngày là cấu hình lab cho telemetry mẫu, tính từ `received_at`. HLD mục 12.2 nêu các thời hạn đề xuất và cần chốt theo loại dữ liệu/gói sản phẩm. Nhãn IoC ở mẫu còn rỗng vì dictionary thuộc 06.17.

```sql
CREATE TABLE events_raw (
  event_id FixedString(64),
  agent_id UUID,
  group_id UUID,
  time DateTime64(3, 'UTC'),
  received_at DateTime64(3, 'UTC'),
  class_uid UInt16,
  activity_id UInt16,
  status_id UInt16,
  severity_id UInt8,
  ocsf_version LowCardinality(String),
  user_name Nullable(String),
  src_ip Nullable(IPv6),
  raw String
) ENGINE = Null;

CREATE TABLE events AS events_raw
ENGINE = MergeTree
PARTITION BY toDate(received_at)
ORDER BY (group_id, time, agent_id, event_id);

ALTER TABLE events
  ADD COLUMN ingest_time DateTime64(3, 'UTC'),
  ADD COLUMN ingest_attempt_id UUID,
  ADD COLUMN expires_at DateTime64(3, 'UTC'),
  ADD COLUMN ioc_ids Array(String);

ALTER TABLE events MODIFY TTL toDateTime(expires_at) DELETE;

CREATE MATERIALIZED VIEW events_raw_to_events TO events AS
SELECT
  event_id, agent_id, group_id, time, received_at,
  class_uid, activity_id, status_id, severity_id, ocsf_version,
  user_name, src_ip, raw,
  now64(3, 'UTC') AS ingest_time,
  generateUUIDv4() AS ingest_attempt_id,
  received_at + INTERVAL 7 DAY AS expires_at,
  CAST([], 'Array(String)') AS ioc_ids
FROM events_raw;
```

`event_id` là trường định danh trong DDL mẫu, tương ứng vai trò `_id` ở 04.3 mục 9.1. M1 bổ sung cột trích riêng khi có fixture cho tiến trình, tệp, mạng và các lớp khác. Kiểm IPv4/IPv6 đầu vào và chuyển IPv4 sang dạng IPv4-mapped IPv6 cho cột tìm kiếm, đồng thời giữ giá trị chuẩn hoá phù hợp trong `raw`. Dùng tài khoản migrate riêng. Event sink chỉ có quyền ghi bảng đầu vào. Event Search và Detection engine dùng quyền theo công việc, trong đó tài khoản chạy luật SQL chỉ đọc theo 04.3.

## 5. Xử lý bản sao và hợp đồng đọc

MergeTree lưu theo lô. Khi retry vượt phạm vi dedup của broker hoặc ClickHouse, có thể xuất hiện nhiều dòng vật lý với cùng `event_id`. Đề xuất cho lát cắt đầu là **một bản ghi logic trên mỗi event ID**. Event Search áp phạm vi nhóm và thời gian, chọn lần ghi sớm nhất của từng ID theo `(ingest_time, ingest_attempt_id)` trước khi phân trang hoặc đếm. Với luật theo lịch, cửa sổ `ingest_time` tìm ID ứng viên, rồi phần đọc ngữ cảnh chọn bản ghi logic theo ID. Dedup phải xảy ra trước khi đếm các lần đăng nhập. Luật tức thời có thể sinh lại tín hiệu cho cùng event ID, do đó 06.16 cần khóa lần khớp ổn định cùng phiên bản luật.

Thử cả retry cùng block và retry chia lô khác, ở hai tầng: agent chia lô khác khi gửi lại (06.1), và Event sink gom block ClickHouse khác khi replay. Rule gắn nhãn theo phiên bản dictionary lúc ghi, bản ghi logic ưu tiên lần ghi đầu. Nếu có IoC mới, chạy đối chiếu lùi theo 9.10–9.11. Nếu cách đọc khử trùng làm vượt ngưỡng truy vấn của R7, so sánh phương án insert dedup và cấu hình materialized view trước khi chốt. Giữ cùng cam kết truy vấn đối với ID. [ClickHouse, khử trùng khi retry và materialized view](https://clickhouse.com/docs/concepts/features/operations/insert/deduplicating-inserts-on-retries)

## 6. Bộ kiểm thử schema tối thiểu

| Ca | Kỳ vọng |
| --- | --- |
| Golden fixture `KT-05, TELEMETRY, first_seq=42, count=3` có ba lần đăng nhập thất bại | Ba ID đúng fixture ở mục 2, class 3002, activity 1, status 2 và đúng ba mốc giờ khi query. |
| Một sự kiện thiếu operation trong lô | Bản ghi lỗi có tọa độ nguồn và lý do. ID của hai bản ghi hợp lệ giữ nguyên vị trí. |
| Retry toàn lô sau khi khởi động lại và sau mốc nửa đêm UTC | Nhóm và ngày `received_at` giữ nguyên. Kết quả logic có ba bản ghi dù có bản sao vật lý. |
| Agent chia lô lại: lô 42–44 đã lên bus nhưng mất `Ack`, lần sau gửi 42–50 | Bản ghi 42–44 giữ đúng ba ID của fixture, cùng nhóm và `received_at` của lần giữ chỗ đầu. Kết quả logic có chín bản ghi. |
| Agent tạo lại hàng đợi, số bắt đầu lại từ 1 | Bản ghi mới có ID khác bản ghi cũ cùng số, không bị khử trùng nhầm. |
| Giờ phát sinh cũ, giờ nhận mới | Search hiện đúng giờ phát sinh. Worker theo lịch đưa ID vào cửa sổ mới dựa vào `ingest_time`. |
| Kết quả cách ly mẫu | Khi schema SCAN được bổ sung, hai consumer group đều nhận. Lịch sử vào kho sự kiện, trạng thái hiện tại tới Agent Management. |
| Nhập fixture lớp chưa hỗ trợ hoặc raw sai version | Pipeline phân loại rõ sai version/schema, có dấu vết qua DLQ. Kết quả lab không ghi giả một class OCSF. |

## 7. Việc còn mở

Rà soát ngày 07/12/2026 theo 04.3 v0.7 và 04.2 v0.11. Số của từng dòng giữ cố định để dẫn, ví dụ "06.4 việc mở 2". Dòng đã giải quyết thì ghi **Đã chốt** kèm nguồn ngay trong dòng, không xoá dòng.

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Thời hạn lưu theo loại dữ liệu và gói.** View ghi đặt cứng `received_at + 7 DAY` cho mọi dòng. 04.3 mục 12.2 đề xuất telemetry 7 ngày (gói EPP) hoặc 30–90 ngày (gói EDR), kết quả quét 90 ngày; lịch sử quét nằm chung bảng `events` (9.4). Giữ như mẫu thì lịch sử quét mất sau 7 ngày. Đề xuất: tính `expires_at` theo class, luồng và gói. Chia partition theo (nhóm thời hạn, ngày) để ClickHouse xoá cả partition (`ttl_only_drop_parts`), thay vì viết lại part để xoá từng dòng. Thời hạn đặt được theo `TS-MGT-01`. | [04.3, mục 9.4, 12.2 và 13](../03-kien-truc-backend-ban-01-04.html) | Dev backend, Techlead | Trước khi bổ sung schema SCAN |
| 2 | **Dòng kết quả khớp luật trong `events`.** Detection engine ghi kết quả khớp vào `events` (04.3 mục 9.10 bước 12, mục 12.2). Schema mẫu chưa có chỗ cho loại dòng này. Cần: trường phân biệt nguồn (telemetry, cảnh báo tại máy, kết quả khớp); `event_id` ổn định cho dòng kết quả khớp, ví dụ hash của luật, phiên bản luật và `event_id` nguồn; loại các dòng này khỏi view luật, vì "luật trên kết quả khớp" là việc để sau; cấp quyền ghi cho Detection engine (mục 4 đang ghi chỉ Event sink ghi bảng đầu vào). | [04.3, mục 9.10 và 12.2](../03-kien-truc-backend-ban-01-04.html) | Dev backend | Trước khi viết 06.16 |
| 3 | **Tên máy trong sự kiện.** 04.3 mục 9.9 có cột "tên máy"; mục 9.12 cho tìm cảnh báo theo tên máy. `RawUplinkBatch` chỉ có `agent_id` và `group_id`, nên Event normalize không điền được cột này. Đề xuất: Gateway chụp hostname từ kết quả `OpenSession` vào envelope, cùng cách đã làm với nhóm. | [04.3, mục 9.9 và 9.12](../03-kien-truc-backend-ban-01-04.html) | Dev backend | Trước khi viết mã 2.2 |
| 4 | **`ingest_time` không phải lúc dòng đọc được.** `now64()` tính khi view chạy, còn dòng chỉ đọc được khi lần INSERT xong. Luật theo lịch đọc tới "hiện tại trừ vài giây" (04.3 mục 9.10 bước 8). Lần ghi chậm hơn khoảng lùi đó thì dòng hiện ra sau mốc và bị bỏ sót, không có lỗi nào báo. Ghi cho 06.16: khoảng lùi gắn với thời gian INSERT lớn nhất đo được, có metric và cảnh báo khi vượt. | [04.3, mục 9.10](../03-kien-truc-backend-ban-01-04.html) | Dev backend | Khi viết 06.16 |
| 5 | **Sự kiện gỡ cài đặt và cách bỏ trùng ở Agent Management.** Bảng ở mục 1 thiếu sự kiện gỡ cài đặt đi qua `agent.scan` (04.3 mục 9.7 bước 6–7, mục 12.1). 04.3 mục 9.4 bước 5 ghi Agent Management bỏ trùng theo `(agent_id, số thứ tự)`, tức theo cả lô. Đề xuất bỏ trùng theo `event_id` của từng bản ghi, để xử lý lại an toàn khi tiến trình dừng giữa chừng một lô. | [04.3, mục 9.4, 9.7 và 12.1](../03-kien-truc-backend-ban-01-04.html) | Dev backend | Khi bổ sung schema SCAN |
| 6 | **Định danh phụ thuộc 06.1.** Công thức `event_id` ở mục 2 dùng số thứ tự theo lô và chưa có `stream_epoch`. Cập nhật theo kết quả của 06.1 việc mở 2 và 3. **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: `RawUplinkBatch.queue_epoch`, công thức và fixture ở mục 2, ca kiểm thử ở mục 6. Còn chờ 06.1 việc mở 2, 3 được chốt; nếu chốt khác thì sửa lại mục 2. | [06.1, việc còn mở](01-giao-tiep-agent-server.md) | Dev backend | Sau khi chốt 06.1 việc mở 2, 3 |
| 7 | **Mã 06.4 đã được dẫn với nội dung khác.** 04.2 coi 06.4 là schema telemetry phía agent: agent "chuẩn hoá theo schema 06.4"; cách bật audit policy của Windows và giới hạn kích thước khi tính hash "chốt ở 06.4" (04.2 mục 8.1, 11). Tài liệu này là schema kho phía backend. Hỏi Techlead nên đặt mã gì, hoặc tách phần dùng chung với agent. | [04.2, mục 8.1 và 11](../02-kien-truc-agent-windows-ban-01-04.html) | Techlead | Trước khi review bản nháp |
| 8 | **Trường kiểu đăng nhập.** OCSF có sẵn `logon_type` và `logon_type_id` trong class Authentication. Kiểm ở v1.4.0 rồi dùng trường chuẩn thay cho `edr.logon_type`. | [OCSF v1.4.0, Authentication](https://github.com/ocsf/ocsf-schema/blob/v1.4.0/events/iam/authentication.json) | Dev backend | Trước khi chốt fixture KT-05 |
| 9 | **Cấu hình topic.** Mục 1 mới ghi key của từng topic. Thêm bảng: số partition, thời hạn lưu theo thời gian và dung lượng, ACL theo service, tên DLQ. Dung lượng phải giữ đủ backlog khi ClickHouse dừng, theo số đo R6, R7 ([LLD 9.1, mục 4](09-01-xu-ly-su-kien.md)). | [04.3, mục 12.1](../03-kien-truc-backend-ban-01-04.html) | Dev backend | Trước khi viết mã 2.1 |
