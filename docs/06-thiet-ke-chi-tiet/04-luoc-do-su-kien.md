# 06.4 – Lược đồ sự kiện backend

**HLD cha** 04.3 v0.15, mục 9.1, 9.4, 9.9–9.11 và 12<br>
**Nguồn trường của agent** 04.2, mục 11  
**Trạng thái** Thiết kế lab Phase 2 đã duyệt (Techlead, theo người dùng, 20/12/2026); các đề xuất còn ghi “chưa chốt” vẫn chờ quyết định riêng. Ánh xạ ngoài Authentication là đề xuất để thử với dữ liệu tổng hợp.<br>
**Thay đổi 07/12/2026** Theo 06.1 bản cùng ngày (đánh số theo bản ghi, `queue_epoch`); đề xuất của người viết, chưa chốt. (1) `RawUplinkBatch` thêm `queue_epoch`. (2) `event_id` tính từ `(agent_id, queue_epoch, stream, record_seq)`, không còn phụ thuộc cách chia lô; fixture mới. (3) Metadata `edr.queue_epoch`, `edr.record_seq` thay `edr.seq`. (4) Bộ kiểm thử thêm ca agent chia lô lại và ca hàng đợi mới. Sửa theo: mục 2, 5 và 6; việc mở 6. Kế hoạch mục 1, việc 2.1 và mục 4 đã sửa theo cùng ngày.

**Thay đổi 19/12/2026** Theo 04.3 v0.9 và [kế hoạch Phase 2](../04-ke-hoach-trien-khai-backend-va-console.md) đã chốt với người dùng (Q2–Q5, Q10–Q11, Q15–Q16, Q19, Q23–Q27, Q35–Q36, Q41–Q45, Q50–Q51). Sửa theo: mục 1–6, việc mở 1, 3, 5, 6, 8, 9. Chưa sửa theo: hợp đồng thật của Agent, descriptor và fixture chạy trong lab, cấu hình topic và TTL sản phẩm.

**Thay đổi 19/12/2026** Theo yêu cầu của người dùng sau review Phase 2 (S2, F1–F7), 04.3 v0.10. Sửa theo: mục 1–6, việc mở 9–10, khoá nguồn, TTL, tên Máy, fixture 4698 và DLQ. Chưa sửa theo: migration, cấu hình Vector và thử tải.

**Thay đổi 19/12/2026** Theo review lần 2 và lần 3 của bộ LLD Phase 2 (người dùng, 19/12/2026), 04.3 v0.11. (1) Lọc hạn lưu theo đồng hồ Event Search truyền vào truy vấn, có dung sai lệch giờ. (2) Theo Q4, chọn lần ghi sớm nhất của mỗi ID trên mọi nhóm rồi mới lọc nhóm. (3) Công cụ đối soát khôi phục có danh tính Redpanda và tài khoản ClickHouse chỉ đọc riêng. (4) Ghi rõ Kafka key DLQ là đề xuất chưa chốt. (5) Thêm việc mở 11 cho các đường đọc Phase 3. (6) Sau review lần 3: chọn lần ghi đầu theo `received_at` trước, vì hai bản sao cùng khối INSERT có cùng `ingest_time`; ghi đúng mức ẩn sớm khi hai đồng hồ lệch; bỏ khoảng cách ly (khôi phục trong lab là bảo trì có kế hoạch, [06.1 việc mở 15](01-giao-tiep-agent-server.md)). (7) Các hàng việc mở 1, 3, 5, 6, 8, 9 giữ nội dung gốc, kết luận nối thêm phía sau. Sửa theo: mục 1, 4, 5, 6 và việc mở 1, 3, 5, 6, 8, 9, 11. Chưa sửa theo: migration, cấu hình Vector, đo chi phí truy vấn khi loại trùng trên mọi nhóm (R7).

**Thay đổi 20/12/2026** Theo ticket 02 của Phase 2 (Gateway ghi lô lên `agent.events.raw` trước khi `Ack`). (1) Khối Protobuf ở mục 2 import `edr/lab/uplink/v1/uplink.proto`, đúng đường dẫn trong `proto/` của repo, để `make proto-sync` so khối này với `proto/edr/lab/raw/v1/raw.proto`; nội dung message không đổi. (2) Topic `agent.events.raw` trong lab: một partition, giữ 72 giờ như bảng mục 1, tạo ở mỗi lần dựng lab. Sửa theo: mục 2; README mục "Kiểm tra bản nháp". Chưa sửa theo: quyền theo danh tính trên bus (ticket 12), `agent.scan` (ticket 18).

**Thay đổi 20/12/2026** Theo ticket 05 của Phase 2 (Event normalize chuẩn hoá lô KT-05 sang OCSF, chạy với Redpanda và Vector thật); đề xuất của người viết, chưa chốt. (1) Bảng mục 3 thêm `metadata.product` và `device.type_id`, hai trường OCSF v1.4.0 bắt buộc; bảng đầy đủ kiểu đăng nhập Windows sang `logon_type_id`; định dạng các trường `edr.*` trong JSON. (2) Tên Máy rỗng thì bỏ cả đối tượng `device`, không chỉ `device.hostname`. (3) Thêm tập mã lỗi cố định của Event normalize và kiểm Kafka key khớp `agent_id`. (4) Thêm JSON mẫu của bản ghi 42 trong fixture. Dòng này giải quyết phần "descriptor và fixture chạy trong lab" (dòng thay đổi 19/12/2026 thứ nhất) và phần "cấu hình Vector" của Event normalize (hai dòng 19/12/2026 sau). Sửa theo: mục 3. Chưa sửa theo: mục 3 "Lỗi dữ liệu và phát lại" theo quyết định DLQ giữ byte envelope (ticket 06), cấu hình Vector của Event sink (ticket 08), `agent.scan` (ticket 18), luồng ALERT (ticket 17).

**Thay đổi 20/12/2026** Theo ticket 06 của Phase 2 (Event normalize ghi DLQ, thử với Redpanda v26.3.1 và Vector 0.54.0 thật) và quyết định của người dùng cùng ngày. (1) **Đã chốt** (người dùng, 20/12/2026): bản ghi DLQ giữ nguyên byte envelope `RawUplinkBatch` kèm index gốc, không giữ byte phần tử riêng; công cụ DLQ cắt byte phần tử. (2) Đề xuất của người viết, chưa chốt: định dạng bản ghi DLQ (giá trị là byte gốc, thông tin lỗi trong header Kafka), giới hạn 2 MiB của `events.raw.dlq`, bộ đếm theo mã lỗi. (3) Việc mở 9 ghi phần lab đã chạy. Dòng này giải quyết phần "Chưa sửa theo: mục 3 'Lỗi dữ liệu và phát lại'" của dòng thay đổi 20/12/2026 trước. Sửa theo: mục 3, việc mở 9. Chưa sửa theo: `agent.scan.dlq` (ticket 18), công cụ DLQ (ticket 07), quyền theo danh tính trên bus (ticket 12).

**Thay đổi 20/12/2026** Theo ticket 07 của Phase 2 (công cụ vận hành DLQ `edr-dlq`, thử với Redpanda v26.3.1, Vector 0.54.0 và PostgreSQL 16.16 thật); đề xuất của người viết, chưa chốt. (1) Mục 1: đích phát lại được cấp của `events.raw.dlq` là topic nguồn `agent.events.raw`; công cụ đọc DLQ thẳng partition, không vào consumer group. (2) Mục 3: cách công cụ dựng bản ghi phát lại theo mục 2, hai header đánh dấu bản ghi phát lại và kiểm toán thao tác. (3) Việc mở 9 ghi phần lab đã chạy. Dòng này giải quyết phần "Chưa sửa theo: … công cụ DLQ (ticket 07)" của dòng thay đổi 20/12/2026 trước. Sửa theo: mục 1, 3 và việc mở 9. Chưa sửa theo: danh tính và quyền riêng trên bus của công cụ (ticket 12), `agent.scan.dlq` (ticket 18).

**Thay đổi 20/12/2026** Theo ticket 08 của Phase 2 (Event sink ghi kho ClickHouse, thử với Redpanda v26.3.1, Vector 0.54.0 và ClickHouse 26.3.77.6 thật); đề xuất của người viết, chưa chốt. (1) Thời hạn lưu theo luồng nằm trong bảng `event_retention` mà view ghi đọc ở mỗi khối INSERT, thay cho hằng 7 và 90 ngày trong view, để đặt lại và rút ngắn được khi thử; luồng thiếu thời hạn làm INSERT lỗi. (2) View ghi chạy bằng quyền tài khoản migration (`SQL SECURITY DEFINER`), nên Event sink chỉ cần INSERT trên `events_raw`. (3) DDL chạy lại được (`IF NOT EXISTS`) và có phiên bản trong `edr.schema_migrations`; migration của lab nằm ở `deploy/clickhouse/migrations/`. (4) Thêm `events.norm.dlq` cho bản ghi `events.norm` sai lược đồ đích, tập mã lỗi của Event sink và bộ đếm của nó. Dòng này giải quyết phần "migration" và "cấu hình Vector" của Event sink ở ba dòng thay đổi 19/12/2026. Sửa theo: mục 1, 3, 4, việc mở 1 và 9. Chưa sửa theo: tài khoản đọc của Event Search và công cụ đối soát, TLS (ticket 12); chi phí truy vấn khi loại trùng (R7); đích phát lại và cách xem `events.norm.dlq` trong công cụ DLQ (ticket 07 mới phát lại `events.raw.dlq`).

**Thay đổi 20/12/2026** Ticket 09 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) triển khai hợp đồng đọc qua Event Search và tài khoản ClickHouse chỉ đọc, dùng đồng hồ tiêm vào và phạm vi chặn đầy đủ. Sửa theo: mục 4–6. Chưa sửa theo: TLS kho (ticket 12), tài khoản đối soát (ticket 13) và đo tải R7 (ticket 19).

**Thay đổi 20/12/2026** Ticket 17 của Phase 2 thực hiện ánh xạ TELEMETRY và ALERT v1 trên dữ liệu tổng hợp theo OCSF v1.4.0. Đề xuất của người viết, chưa chốt cho hợp đồng Agent sản phẩm. Sửa theo: mục 1, 3, 6 và việc mở 10. Chưa sửa theo: SCAN (ticket 18), trang Sự kiện (ticket 10) và chuyển tiếp cảnh báo SOC (Phase 3).

**Thay đổi 20/12/2026** Theo quyết định chấp nhận có kiểm soát Vector #24543 (người dùng, 20/12/2026, ticket 21): thêm cảnh báo toạ độ từ bước xác nhận Kafka và thao tác lùi offset có kiểm toán. Sửa theo: mục 3, LLD 9.1 mục 4 và 04.3 mục 9.1. Chưa sửa theo: quyền và danh tính riêng của người vận hành (ticket 12), cảnh báo Prometheus (ticket 11).

**Thay đổi 20/12/2026** Theo ticket 18 của Phase 2. Đề xuất của người viết, chưa chốt hợp đồng lab và ánh xạ SCAN. Gateway ghi lô SCAN trước khi Ack; Event normalize đọc bằng group riêng và chuyển lỗi sang `agent.scan.dlq`; lịch sử đọc qua Event Search, giữ 90 ngày từ giờ nhận đầu. Sửa theo: mục 1–3, 6, việc mở 9–10. Chưa sửa theo: quyền theo danh tính trên bus (ticket 12), hợp đồng chính thức của EDR Agent, trạng thái hiện hành và gỡ cài đặt (Phase 4).

**Thay đổi 20/12/2026** Theo ticket 12 của Phase 2 và Q44–Q45. Redpanda dùng SCRAM-SHA-256 trên TLS có xác minh CA và tên máy chủ. ClickHouse chỉ mở HTTPS và native TLS, với tài khoản migration, Event sink, Event Search và đối soát riêng. Sau khi gộp ticket 11, 18 và 21, dùng mTLS cho scrape Redpanda, và cấp riêng quyền lùi offset, quyền kiểm cấu hình cho từng pipeline kể cả SCAN. Sửa theo: mục 1, 4, việc mở 9. Chưa sửa theo: lệnh sử dụng tài khoản đối soát (ticket 13).

**Thay đổi 20/12/2026** Ticket 19 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) (thử tải mốc 2B, `make lab-load`) ghi số đo dung lượng của kho và topic; không đổi lược đồ, topic hay cấu hình. Số đo dùng nội dung tổng hợp của `agent-sim`. Sửa theo: việc mở 1 và 9. Chưa sửa theo: cách chia partition, TTL sản phẩm theo gói, số partition và thời hạn sản phẩm của topic, số đo với payload của EDR Agent (R6/R7).

**Thay đổi 20/12/2026** Ticket 20 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) ghi kết quả cuối Phase 2 vào bảng việc mở, không đổi thiết kế. Sửa theo: việc mở 1, 2, 4, 5, 9–11. Chưa sửa theo: dòng trạng thái “chờ Techlead duyệt” sau khi Techlead duyệt bộ LLD Phase 2 (spec, Further Notes).

**Thay đổi 20/12/2026** Lượt sửa cuối Phase 2, theo quyết định của người dùng và của điều phối cùng ngày. (1) Dòng **Trạng thái**: đã duyệt (Techlead, theo người dùng, 20/12/2026); giải quyết phần “Chưa sửa theo” của dòng ticket 20. (2) `edr-dlq stats` và `edr-dlq show` đọc được `events.norm.dlq`: thống kê theo topic nguồn và mã lỗi, xem theo toạ độ DLQ hoặc toạ độ nguồn, in giá trị JSON một dòng (`value_json`) hoặc base64 khi giá trị không phải JSON. `edr-dlq replay --topic events.norm.dlq` bị từ chối trước khi đọc bus, vì chưa chốt đích phát lại; thêm việc mở 12. Dòng này giải quyết phần “cách xem `events.norm.dlq` trong công cụ DLQ” của dòng ticket 08. (3) Công cụ đối soát khôi phục đọc cả `events.norm.dlq`, như spec yêu cầu lệnh phục hồi đọc topic nguồn, DLQ và ClickHouse ([06.1](01-giao-tiep-agent-server.md) mục Q50 bước 1); bảng quyền ở mục 1 thêm người đọc này. (4) Thêm việc mở 13 (tách hai nguồn của 2004 trên trang Sự kiện; Console đổi nhãn 7002 thành “Khắc phục tệp”) và việc mở 14 (kiểm theo schema OCSF v1.4.0, chưa làm). (5) Đóng các phần “Chưa sửa theo” mà dòng sau đã làm nhưng chưa nói rõ (review tài liệu, trục E C5). Dòng ticket 12 giải quyết phần quyền theo danh tính trên bus và TLS kho của các dòng ticket 02, 06, 07, 08, 09, 18 và dòng quyết định Vector #24543, cùng phần tài khoản đọc của Event Search của dòng ticket 08. Dòng ticket 18 giải quyết phần `agent.scan` và `agent.scan.dlq` của các dòng ticket 02, 05, 06, 07. Dòng ticket 17 giải quyết phần luồng ALERT của dòng ticket 05. Đoạn “Đối soát (ticket 13)” ở mục 1 giải quyết phần tài khoản đối soát của dòng ticket 08 và 09 và phần lệnh sử dụng tài khoản đối soát của dòng ticket 12. Dòng ticket 19 giải quyết phần chi phí truy vấn khi loại trùng và đo tải R7 của dòng ticket 08 và 09 (việc mở 1); số đo với payload của EDR Agent vẫn mở như dòng ticket 19 ghi. Phần cảnh báo Prometheus của dòng quyết định Vector #24543 do ticket 11 làm ([LLD 9.1 mục 5.2](09-01-xu-ly-su-kien.md)). (6) Khôi phục chữ của hai dòng mà commit sau đã sửa thẳng (trục E C3); phần bổ sung ghi lại ở đây. Dòng ticket 17: sau khi gộp ticket 18, mã `UNSUPPORTED_PAYLOAD` và phép chiếu của Event Search dùng chung cho SCAN; dòng ticket 18 giải quyết phần “SCAN (ticket 18)” của dòng ticket 17. Dòng ticket 12: mục 3 có thêm lệnh và quyền lùi offset bằng danh tính `dlq-rewind`. (7) HLD cha ghim 04.3 v0.13. Quyết định DLQ giữ byte envelope cùng index của dòng ticket 06 đã vào 04.3 v0.13 mục 12.1 và [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md) việc 2.2; hai chỗ này trước đó chưa có trong “Chưa sửa theo” của dòng ticket 06. (8) Chú thích tại chỗ cho cột `stream` của `event_retention`, `SQL SECURITY DEFINER` và `LEFT ANY JOIN` trong DDL mục 4, theo chú thích của migration (trục E C7). (9) Bảng topic ở mục 1 ghi `dlq-rewind` là bên đọc `agent.events.raw`, `agent.scan` và `events.norm`; quyền lùi offset chỉ ghi ở mục 1, mục 3 dẫn sang (trục E P2). Sửa theo: HLD cha, trạng thái, mục 1 (bảng topic), mục 3 (dòng `TamperEvent`, lùi offset), mục 4 (DDL), việc mở 12, 13, 14; [LLD 9.1 mục 3.1](09-01-xu-ly-su-kien.md). Chưa sửa theo: đích phát lại của `events.norm.dlq` (việc mở 12); bộ lọc tách hai nguồn của 2004 (việc mở 13); kiểm theo schema OCSF v1.4.0 (việc mở 14).

**Thay đổi 21/12/2026** Ghi một việc còn lại sau Phase 2 vào bảng việc mở, không đổi thiết kế. Nguồn: code review Phase 2 (20/12/2026), phát hiện B-J7; lượt sửa cuối Phase 2 để lại. Thêm việc mở 15: job `redpanda-config` đưa mật khẩu SCRAM của từng danh tính vào tham số dòng lệnh khi cấp quyền bus (ticket 12); **đề xuất của người viết, chưa chốt**. Sửa theo: việc mở 15. Chưa sửa theo: `deploy/compose/redpanda/provision.sh` (việc mở 15).

**Thay đổi 22/12/2026** Theo LLD 06.16 đã duyệt cho Phase 3 (người dùng, 22/12/2026), 04.3 v0.14. (1) Kết quả khớp luật không ghi vào `events`. (2) Luật đọc tới mốc đọc an toàn thay cho khoảng lùi đoán trước. (3) Detection engine đọc theo hợp đồng ở mục 5 qua module dùng chung với Event Search. Sửa theo: mục 5, việc mở 2, 4, 11. Chưa sửa theo: mục 4 (view `ingest_horizon`, chỉ mục theo giờ ghi kho và tài khoản `edr_detection` của [06.16 mục 4.3](16-detection-engine-va-luat.md)), sửa cùng migration.

**Thay đổi 22/12/2026** Theo LLD [06.19](19-alert-management.md) đã duyệt cho Phase 3 (người dùng, 22/12/2026), 04.3 v0.15. (1) Topic `alert` giữ 7 ngày. (2) Hợp đồng đọc có thêm cách đọc nhiều sự kiện theo ID kèm giờ phát sinh. Sửa theo: mục 1 (bảng quyền trên bus), mục 5. Chưa sửa theo: `deploy/compose/redpanda/provision.sh`, sửa cùng mã ở 06.19 mục 14 bước 3.

**Thay đổi 22/12/2026** Theo 06.16 bước 3: thêm migration `00002_phat_hien.sql` (chỉ mục theo `ingest_time`, view mốc đọc an toàn) và tài khoản `edr_detection`. Bảng, cột và hợp đồng đọc giữ nguyên. Sửa theo: mục 4. Chưa sửa theo: không có.

**Thay đổi 23/12/2026** **Đã chốt** (người dùng, 23/12/2026, Q13 Phase 3): IoC đối chiếu bằng lượt quét, view ghi không tra danh sách IoC ([ADR 0013](../adr/0013-luat-phat-hien-quet-kho-khong-dung-view.md)). Cột `ioc_ids` không ai ghi và luôn rỗng. Sửa theo: mục 4. Chưa sửa theo: DDL còn cột `ioc_ids`; 06.17 quyết định bỏ hay giữ, vì bỏ cột là một migration trên kho đã có dữ liệu.

**Thay đổi 24/12/2026** Theo [06.23 mục 8](23-danh-tinh-va-quan-tri.md#8-kiểm-toán-gom-phase-3-đợt-4) đã duyệt (người dùng, 24/12/2026): thêm topic `audit`. Sửa theo: mục 1. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 23 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md), theo [06.23 mục 8.9](23-danh-tinh-va-quan-tri.md#89-triển-khai-và-đường-lùi) đã duyệt (người dùng, 24/12/2026): quyền ghi topic `audit` của `dlq` và `dlq-rewind`. Sửa theo: mục 1. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 29 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md), theo [LLD 9.9 mục 3](09-09-tra-cuu-nang-cao.md) đã duyệt (người dùng, 24/12/2026). (1) Migration ClickHouse `00003_cot_tim_kiem.sql` thêm tám cột `MATERIALIZED` đọc từ `raw`. Sửa theo: mục 4. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 36 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md) (Q32, người dùng, 24/12/2026). (1) `ProcessActivityV1` có thêm `parent_created_time_unix_ms`, chuẩn hoá vào `process.parent_process.created_time`; `event_id` không đổi. Sửa theo: mẫu đối chiếu 2B. Chưa sửa theo: không.

**Thay đổi 24/12/2026** Theo [LLD 17](17-ioc.md) đã duyệt (người dùng, 24/12/2026). (1) Migration `00004_doi_chieu_ioc.sql` thêm cột `ioc_keys` để đối chiếu IoC. (2) Cột `ioc_ids` giữ nguyên, không dùng; việc này giải quyết phần "Chưa sửa theo" của dòng 23/12/2026. Sửa theo: mục 4. Chưa sửa theo: DDL mẫu ở mục 4 chưa gồm cột của migration sau `00001`, như cũ; tệp migration thêm ở ticket 40.

**Thay đổi 25/12/2026** Theo [LLD 9.3](09-03-gui-xuong-agent.md) phần lệnh đã duyệt (người dùng, 25/12/2026); chưa có mã. (1) Thêm đường kết quả lệnh qua `agent.cmdresult`, và Agent Management đọc `agent.scan`. Sửa theo: mục 1 (bảng nguồn, bảng quyền), việc mở 5. (2) Báo cáo quét mang nguồn và mã lệnh, vào `scan.type_id` và `command_uid`. Sửa theo: mục 3 (mẫu đối chiếu 2B, đoạn đối chiếu OCSF). Chưa sửa theo: khối Protobuf "lịch sử bảo vệ SCAN" và VRL, đổi cùng mã ở ticket 04 của Phase 4.

**Thay đổi 25/12/2026** Đợt 1 của Phase 4 đã có mã (ticket 02–12), không đổi thiết kế. (1) Bỏ các ghi chú "chưa có mã" của phần lệnh. Sửa theo: mục 1 (bảng nguồn, bảng quyền), mục 3. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Theo [LLD 9.4](09-04-ket-qua-bao-ve-tai-may.md) đã duyệt (người dùng, 26/12/2026). (1) Sự kiện cách ly thêm đường dẫn, mã băm, lý do, cỡ; bản kê cách ly thành lớp 5001; lần chạy bị chặn; cảnh báo mang mã mục cách ly. Sửa theo: bảng ánh xạ ở mục 3, khối "Protobuf: lịch sử bảo vệ SCAN", việc mở 5. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Theo [LLD 9.7](09-07-vong-doi-agent.md) đã duyệt (người dùng, 26/12/2026): thêm tin gỡ trên luồng SCAN, chuẩn hoá thành lớp 6002. Sửa theo: bảng ánh xạ ở mục 3, khối "Protobuf: lịch sử bảo vệ SCAN", việc mở 5. Chưa sửa theo: không có.

## 1. Từ nguồn tới kho

| Nguồn nghiệp vụ | Đường đi theo HLD | Phần cần giữ trong schema |
| --- | --- | --- |
| Thông tin máy | `Status → agent.status → Agent Management` | OS, kiến trúc, hostname, domain, IP/MAC, phiên bản và thông tin cập nhật có sẵn. |
| Đăng nhập/đăng xuất | `TELEMETRY → agent.events.raw → events.norm` | Tài khoản, SID, kết quả, kiểu đăng nhập, nguồn, thời điểm. Authentication class 3002. |
| Tiến trình, DLL, mạng, tệp | Cùng nhánh telemetry | Giữ trường được mô tả ở 04.2 mục 11, gồm quan hệ tiến trình, hash và địa chỉ. Mỗi class có fixture riêng trước khi bật hỗ trợ. |
| Service và scheduled task | Cùng nhánh telemetry | Giữ tên, đường dẫn thực thi và tài khoản theo 04.2. Xem mẫu 7045 và 4698 ở mục 3. |
| Phát hiện tại máy | `ALERT → agent.events.raw → events.norm` | Detection Finding class 2004. Giữ loại phát hiện, độ nghiêm trọng, đối tượng và hành động. Phase 2 lưu lịch sử với hạn 90 ngày. Detection engine có nhánh chuyển tiếp sang `alert` theo 9.10 ở Phase 3. |
| Quét, cách ly, bị can thiệp | `SCAN → agent.scan` | Hai consumer group độc lập. Event normalize lưu lịch sử qua `events.norm`. Agent Management đọc riêng từ Phase 4 để giữ trạng thái hiện tại: lần quét gần nhất ở Đợt 1, tệp đang cách ly ở Đợt 3. |
| Kết quả lệnh (Phase 4) | `COMMAND_RESULT → agent.cmdresult → Agent Management` | Trạng thái, giờ, lý do và số liệu của từng lệnh ([LLD 9.3 mục 6.1](09-03-gui-xuong-agent.md#61-agent-và-agent-gateway)). Không đi qua OCSF và không vào kho sự kiện. |
| Gỡ cài đặt | `SCAN → agent.scan` | Thuộc việc 4.3, chưa đưa vào các fixture 2B. |

Topic `agent.events.raw`, `agent.scan` và `events.norm` đều dùng key `agent_id`. Thứ tự có ý nghĩa trong một partition; các nhánh và các topic có thể xử lý khác tốc độ. Trạng thái lệnh và cảnh báo nghiệp vụ tiếp tục thuộc PostgreSQL theo mục 12.2.

### Quyền và thời hạn lưu trên bus

Redpanda dùng TLS và danh tính riêng. Chỉ cấp quyền trên topic và consumer group cần thiết. Bảng liệt kê quyền runtime Phase 2, kể cả client Phase 1. Tên DLQ là đề xuất lab. Giới hạn byte, số partition và dung lượng đĩa phải đo để bảo đảm thời gian lưu.

| Topic | Ghi | Đọc | Giữ trong lab |
| --- | --- | --- | --- |
| `agent.events.raw`, `agent.scan` | Agent Gateway; công cụ vận hành DLQ khi phát lại (đề xuất, ticket 07) | Event normalize; công cụ đối soát khôi phục; danh tính `dlq-rewind` khi lùi offset (ticket 21). Riêng `agent.scan`, từ Phase 4 thêm Agent Management với group `edr-agent-management-scan-v1` | 72 giờ |
| `events.norm` | Event normalize | Event sink; danh tính `dlq-rewind` khi lùi offset (ticket 21) | 72 giờ |
| `events.raw.dlq`, `agent.scan.dlq` | Event normalize | Công cụ vận hành có quyền; công cụ đối soát khôi phục | 7 ngày |
| `events.norm.dlq` | Event sink | Công cụ vận hành có quyền; công cụ đối soát khôi phục | 7 ngày |
| `agent.status` | Agent Gateway | Agent Management | Giữ cấu hình hiện hành |
| `agent.downlink` | Agent Management | Từng Agent Gateway | Giữ cấu hình hiện hành |
| `agent.cmdresult` (Phase 4) | Agent Gateway | Agent Management, group `edr-agent-management-cmdresult-v1` | 7 ngày, `segment.ms` 1 ngày; 1 partition, key `agent_id` ([LLD 9.3 mục 6.4](09-03-gui-xuong-agent.md#64-topic-và-hai-consumer)) |
| `alert` | Agent Management, Identity & Access, Detection engine; Integration Service ở Phase 5 | Alert Management từ Phase 3; Integration Service ở Phase 5 ([ADR 0017](../adr/0017-gui-siem-bang-go-trong-integration-service.md)) | 7 ngày, `segment.ms` 1 ngày ([06.19 mục 1.3](19-alert-management.md)) |
| `audit` | Mọi service có ghi kiểm toán, trừ Identity & Access; công cụ DLQ | Identity & Access | 7 ngày, `segment.ms` 1 ngày ([06.23 mục 8.2](23-danh-tinh-va-quan-tri.md#82-bản-tin-trên-topic-audit)) |

Công cụ phát lại cần quyền ghi riêng giới hạn theo đích được cấp. Lab (ticket 07, đề xuất của người viết, chưa chốt): đích được cấp của `events.raw.dlq` là topic nguồn `agent.events.raw`; ticket 18 bổ sung đích `agent.scan` cho `agent.scan.dlq`. Bản ghi phát lại đi qua Event normalize sau khi sửa ánh xạ. Công cụ đọc DLQ thẳng partition, không vào consumer group, không commit offset và không xoá bản ghi DLQ. Công cụ đối soát khôi phục thuộc Agent Management ([06.1](01-giao-tiep-agent-server.md), mục khôi phục) dùng danh tính riêng. Danh tính này chỉ đọc topic nguồn và DLQ, đọc thẳng partition, không vào consumer group và không commit offset, vì nó không được làm lệch tiến độ của Event normalize. Không cấp quyền ghi bus cho công cụ này. Giữ quyền tạo topic và cấp ACL ngoài tài khoản runtime. `Status` dùng hai header loại và phiên bản theo [06.1](01-giao-tiep-agent-server.md), không đi qua OCSF. Tin thiếu cả hai chỉ được giải mã như `AgentPresence` Phase 1.

**Triển khai lab.** `make lab-env` cấp hai chứng chỉ máy chủ riêng bằng OpenSSL và thêm mật khẩu còn thiếu vào `.env`. Kho chỉ nhận khoá lá của nó, client chỉ nhận chứng chỉ CA. Job `redpanda-config` dùng Admin API HTTPS trên loopback để đặt quyền kể cả khi volume đã có dữ liệu. Tài khoản cấp quyền `edr_provision` chỉ dùng cho job cấu hình và kiểm lab. Phiên bản lab một node mở Kafka TLS và cổng scrape mTLS trên mạng `data`. Prometheus dùng chứng chỉ client riêng để lấy `/public_metrics`. Job cấp quyền bật xác thực Admin API trước khi Prometheus chạy; tài khoản vận hành và Prometheus không có quyền quản trị broker. Lưu danh tính SCRAM theo từng service, giữ tên consumer group cũ và quyền idempotent cho các producer. Nhánh SCAN dùng cùng danh tính Event normalize, topic được cấp riêng và group `edr-event-normalize-scan`. ALERT dùng đường ghi `agent.events.raw` hiện có. Tạo lại bộ chứng chỉ lab trước khi hết hạn, sau đó dựng lại kho và các client với cùng CA mới.

**Đối soát (ticket 13).** Chỉ job bảo trì nhận `EDR_KAFKA_RESTORE_PASSWORD` (user SCRAM `restore`), `EDR_CLICKHOUSE_RESTORE_PASSWORD` (user ClickHouse `edr_restore`) và CA công khai `/etc/edr/store-tls/ca.crt`. Với Go, truyền user/mật khẩu dưới `EDR_KAFKA_USER`/`EDR_KAFKA_PASSWORD`, đặt `EDR_KAFKA_CA_FILE` và dùng `storetls.KafkaOptionsFromEnv`. ClickHouse HTTPS ở `https://clickhouse:8443`. Danh tính đối soát đọc thẳng partition của topic nguồn và DLQ tương ứng. Không cấp quyền group, đọc cảnh báo quản trị hoặc ghi dữ liệu.

**Lùi offset có kiểm toán (ticket 21).** Chạy `scripts/compose.sh run --rm dlq-rewind rewind --group … --source …` với danh tính SCRAM `dlq-rewind`: READ trên `agent.events.raw`, `agent.scan`, `events.norm` và READ/DESCRIBE trên group tương ứng `edr-event-normalize`, `edr-event-normalize-scan`, `edr-event-sink` cho kiểm group, đọc offset và OffsetCommit khi group rỗng. Truyền TLS/SCRAM cho cả client gửi OffsetCommit lẫn client đọc trực tiếp partition. Danh tính `dlq` giữ quyền xem DLQ và ghi về đích phát lại đã cấp. Danh tính preflight của từng pipeline có DESCRIBE_CONFIGS trên đúng topic mà nó kiểm cấu hình, ngoài quyền runtime trong bảng. Từ Phase 3, `dlq` và `dlq-rewind` còn ghi topic `audit` để gửi bản sao kiểm toán của công cụ; `dlq-rewind` thêm `idempotentwrite` ([06.23 mục 8.9](23-danh-tinh-va-quan-tri.md#89-triển-khai-và-đường-lùi)).

## 2. Envelope nội bộ và định danh

Gateway bỏ tiền tố đã xác nhận rồi tách phần còn lại theo nhóm, tên Máy và giờ nhận lần đầu do `ReserveUplink` trả. Mỗi khoảng liên tiếp có cùng bộ ba tạo một envelope. Đặt lại `first_seq`, `count` và giữ byte, thứ tự từng phần tử. Bản sau dành cho lab, dùng chung descriptor với [06.1](01-giao-tiep-agent-server.md) khi biên dịch Protobuf.

```proto
syntax = "proto3";

package edr.lab.raw.v1;

import "edr/lab/uplink/v1/uplink.proto";

// Một khoảng liền số sau khi bỏ phần đã xác nhận, dùng để chuẩn hoá từng bản ghi.
message RawUplinkBatch {
  string agent_id = 1; // Danh tính từ chứng chỉ, cũng là key trên bus.
  string group_id = 2; // Nhóm khi nhận, dùng để giới hạn quyền đọc lịch sử.
  int64 first_received_time_unix_ms = 3; // Giờ nhận đầu ở server, tránh kéo dài TTL khi gửi lại.
  edr.lab.uplink.v1.UplinkBatch batch = 4; // Khoảng số và payload tương ứng để tính đúng ID.
  bytes queue_epoch = 5; // 16 byte từ Hello, tách các lần tạo lại hàng đợi.
  string hostname = 6; // Tên Máy từ hồ sơ Agent khi giữ chỗ, tránh đổi tên sự kiện cũ.
}
```

- **Định danh sự kiện.** Lấy SHA-256 hex chữ thường của UTF-8 theo mẫu `edr-uplink-v1:<agent_id>:<queue_epoch>:<stream_number>:<record_seq>`. UUID viết chuẩn chữ thường, `queue_epoch` viết hex chữ thường 32 ký tự, số dùng thập phân. `record_seq = batch.first_seq + index`, với `index` bắt đầu từ 0 theo vị trí **trước lọc**: nếu bản ghi thứ nhất lỗi, bản ghi tiếp theo vẫn là `first_seq + 1`. Vì số gắn với bản ghi theo 06.1, agent chia lô khác khi gửi lại thì mỗi bản ghi vẫn giữ ID. Agent tạo lại hàng đợi thì `queue_epoch` đổi, nên bản ghi mới có số trùng bản ghi cũ vẫn có ID khác.
- **Ba mốc giờ.** `time` là lúc sự kiện xảy ra trên máy. `received_at` là giờ Agent Management giữ chỗ lần đầu. `ingest_time` là mốc view ghi từng lần vào ClickHouse. Lưu UTC và giữ cả ba để phân biệt dữ liệu đến muộn với thời gian xử lý chậm. Partition theo ngày `received_at` giữ retry của cùng ID ở cùng ngày. Đây là lựa chọn cần đo R7.
- **Nguồn dữ liệu.** `edr.agent_id`, `edr.group_id`, `device.hostname`, `edr.stream`, `edr.queue_epoch`, `edr.record_seq`, `edr.event_id` và `edr.received_at` là metadata nội bộ. Record DLQ giữ thêm `item_index` để chỉ vị trí trong lô nguồn. Khi chuyển JSON qua trình duyệt hoặc tích hợp dùng JavaScript, biểu diễn `record_seq` bằng chuỗi thập phân để giữ nguyên giá trị lớn.
- **Định danh khi sửa lỗi.** Replay dựng lại số gốc từ `first_seq` và index ban đầu, giữ nguyên byte phần tử, Agent, epoch, luồng, nhóm, hostname và giờ nhận. Nếu chỉ phát lại một phần tử, đặt `first_seq` bằng số gốc và `count = 1`. Khi chạy lại mapper đã sửa, cùng bản ghi nguồn vẫn giữ cùng ID. Nếu phải thay nghĩa định danh hoặc sửa hồ sơ đang hiển thị, cần công việc migration/backfill có đối soát riêng.

Fixture đầu tiên là lô `first_seq = 42`, `count = 3` của luồng TELEMETRY. Mỗi chuỗi phải sinh đúng ID ở dòng ngay dưới.

```text
edr-uplink-v1:00000000-0000-4000-8000-000000000005:00112233445566778899aabbccddeeff:1:42
cf85d403c0a5ab922c603383154e40a9d9e922e60eb572b4e7cbba43c4681eed
edr-uplink-v1:00000000-0000-4000-8000-000000000005:00112233445566778899aabbccddeeff:1:43
976bb1acf991d69883cee1be49237a9e3128c55e53858dfeb25e279829a183b7
edr-uplink-v1:00000000-0000-4000-8000-000000000005:00112233445566778899aabbccddeeff:1:44
b7ea2c5ff4cfdbf73346f0dea241eef6175dc45dc3fd5533d1c17e9f66a5a887
```

## 3. Mapping Authentication mẫu

Lab dùng **tập con OCSF v1.4.0** và kiểm theo phiên bản này. HLD quyết định dùng OCSF kèm trường `edr`. Phiên bản dùng cho sản phẩm, profile và class ngoài Authentication cần được duyệt theo dữ liệu agent thật. [OCSF v1.4.0, Authentication](https://github.com/ocsf/ocsf-schema/blob/v1.4.0/events/iam/authentication.json) · [OCSF v1.4.0, Detection Finding](https://github.com/ocsf/ocsf-schema/blob/v1.4.0/events/findings/detection_finding.json)

| Đích | Quy tắc mẫu |
| --- | --- |
| `category_uid`, `class_uid`, `type_uid` | Category 3, class 3002. `type_uid = 3002 × 100 + activity_id`. |
| `activity_id`, `status_id` | Logon 1, Logoff 2. Success 1, Failure 2. Giá trị thiếu hoặc chưa hỗ trợ đi DLQ cho fixture v1, thay vì gán là đăng nhập thất bại. |
| `severity_id`, `time`, `metadata` | Mức thông tin 1 trong lab; thời điểm UTC theo mili giây từ nguồn; phiên bản schema `metadata.version = "1.4.0"`. OCSF v1.4.0 bắt buộc `metadata.product`, lab ghi `{"name": "EDR Agent", "vendor_name": "EDR Server"}`. Mức cảnh báo SOC do Detection engine quyết định. |
| `user.name`, `user.uid`, `src_endpoint.ip` | Ánh xạ tài khoản, SID và IP nguồn khi có. Kiểm định dạng IP trước khi tách cột. IP thiếu là một giá trị chưa quan sát được, dấu hiệu này được giữ khi truy vấn. Class 3002 bắt buộc `user`, nên thiếu cả tài khoản lẫn SID thì đi DLQ. |
| `edr.windows_event_id`, `logon_type_id`, `logon_type` | Giữ mã sự kiện Windows. Với KT-05, `logon_type` nguồn là chuỗi `"3"`, ánh xạ thành số 3 và tên `Network` theo [từ điển v1.4.0](https://github.com/ocsf/ocsf-schema/blob/v1.4.0/dictionary.json). Bảng đầy đủ: Windows `"0"` thành 1 `System`; `"2"`–`"5"` và `"7"`–`"13"` giữ số và lấy tên theo từ điển; giá trị khác, ví dụ `"6"` (Proxy), thành 99 `Other` và `logon_type` giữ chuỗi gốc. Nguồn không có kiểu đăng nhập thì bỏ cả hai trường. |
| `device.hostname`, `device.type_id` | Tên Máy lấy từ envelope theo mục 2. OCSF v1.4.0 bắt buộc `device.type_id`; envelope chưa mang loại máy nên lab ghi 0 `Unknown`. |
| `edr.*` | Thêm định danh và provenance từ envelope. Bản ghi Kafka mang một sự kiện chuẩn hoá. Mỗi record lỗi giữ source topic/partition/offset, index nếu đã tách được và mã lỗi. Định dạng trong JSON: `edr.agent_id`, `edr.group_id` là UUID chữ thường; `edr.stream` là tên luồng (`"TELEMETRY"`); `edr.queue_epoch` là hex chữ thường 32 ký tự; `edr.record_seq` là chuỗi thập phân; `edr.received_at` là số nguyên mili giây UTC. |

Khi tên Máy chưa biết, Gateway giữ chuỗi rỗng trong envelope. Authentication và Detection Finding bỏ đối tượng `device` lúc thiếu tên. System Activity bắt buộc có `device`, nên dùng `device.type_id=0` và `device.uid="edr-agent:<agent_id>"` có phạm vi một bản cài. Network Activity dùng cùng quy tắc nhận diện qua profile `host`. Event sink chép `device.hostname` sang cột `hostname`, dùng chuỗi rỗng nếu thiếu trường này. Không tra lại hồ sơ. Khi ghi ClickHouse, Event sink chuyển `edr.stream` thành số luồng theo 06.1. Chép `edr.queue_epoch` dạng hex thường 32 ký tự và `edr.record_seq` từ chuỗi thập phân sang Int64 sau kiểm miền 1–MaxInt64. Kiểm đủ khoá nguồn và ID khớp trước khi ghi, kể cả khi phát lại. Chỉ nhận luồng 1, 2 hoặc 3.

`raw` ở ClickHouse chứa **JSON sự kiện đã chuẩn hoá** với tập con OCSF và `edr`. Payload protobuf gốc nằm trên topic nguồn trong thời gian lưu cấu hình. Console truy cập sự kiện qua Event Search. Log vận hành dùng ID và mã lỗi, tránh chứa SID, tài khoản, nội dung nhạy cảm hoặc nguyên payload. Điều tra DLQ cần quyền đọc theo dữ liệu gốc.

Bản ghi 42 của fixture ở mục 2 (KT-05, nhóm `6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11`, đăng nhập mạng thất bại) cho đúng bản ghi `events.norm` sau, với Kafka key `00000000-0000-4000-8000-000000000005`. Unit test của Event normalize (`deploy/vector/tests/event-normalize.test.yaml`) so cả đối tượng này.

```json
{
  "category_uid": 3, "class_uid": 3002, "type_uid": 300201,
  "activity_id": 1, "status_id": 2, "severity_id": 1,
  "time": 1764576001000,
  "metadata": {"version": "1.4.0", "product": {"name": "EDR Agent", "vendor_name": "EDR Server"}},
  "user": {"name": "KT05\\administrator", "uid": "S-1-0-0"},
  "src_endpoint": {"ip": "192.0.2.10"},
  "logon_type_id": 3, "logon_type": "Network",
  "device": {"hostname": "KT-05", "type_id": 0},
  "edr": {
    "event_id": "cf85d403c0a5ab922c603383154e40a9d9e922e60eb572b4e7cbba43c4681eed",
    "agent_id": "00000000-0000-4000-8000-000000000005",
    "group_id": "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11",
    "stream": "TELEMETRY",
    "queue_epoch": "00112233445566778899aabbccddeeff",
    "record_seq": "42",
    "received_at": 1764577800123,
    "windows_event_id": 4625
  }
}
```

**Mã lỗi của Event normalize.** Đề xuất của người viết, chưa chốt. Tập mã cố định để số đếm theo mã lỗi có nhãn giới hạn. Mỗi phần tử chỉ mang mã đầu tiên khớp theo thứ tự trong bảng.

| Mã | Phạm vi | Khi nào |
| --- | --- | --- |
| `INVALID_RAW_ENVELOPE` | Cả envelope | Không giải mã được `RawUplinkBatch`; `agent_id` hoặc `group_id` không phải UUID chữ thường; `queue_epoch` khác 16 byte; thiếu giờ nhận; `first_seq` < 1, `count` < 1 hoặc số cuối vượt Int64; Kafka key khác `agent_id`. Không đoán Agent hay số. |
| `UNSUPPORTED_PAYLOAD` | Cả envelope | Cặp topic, luồng và phiên bản chưa hỗ trợ. Lab nhận TELEMETRY v1 và ALERT v1 trên `agent.events.raw`, SCAN v1 trên `agent.scan`. |
| `INVALID_PAYLOAD` | Cả envelope | Payload không giải mã được hoặc số phần tử khác `count`. |
| `UNSUPPORTED_EVENT` | Một phần tử | Phần tử không có tag nội dung thuộc loại đã hỗ trợ của luồng. |
| `MISSING_EVENT_TIME` | Một phần tử | Thiếu giờ phát sinh. |
| `AUTH_ACTIVITY_UNSUPPORTED` | Một phần tử | Thiếu thao tác hoặc thao tác khác logon/logoff. |
| `AUTH_STATUS_UNSUPPORTED` | Một phần tử | Thiếu kết quả hoặc kết quả khác thành công/thất bại. |
| `AUTH_USER_MISSING` | Một phần tử | Thiếu cả tài khoản lẫn SID. |
| `INVALID_SOURCE_IP` | Một phần tử | IP nguồn có giá trị nhưng không phải IPv4 hay IPv6. |
| `INVALID_EVENT_FIELD` | Một phần tử | Bản ghi loại mới thiếu trường bắt buộc theo bảng 2B hoặc giá trị ngoài miền, như IP/cổng, dạng hash, enum hoặc kích thước tệp. |

Lỗi một phần tử vẫn mang index gốc, `record_seq` và `event_id` đã tính trước lọc. Các phần tử khác của cùng envelope đi tiếp `events.norm`.

### Mẫu đối chiếu cho 2B

**Đề xuất của người viết, chưa chốt.** Mỗi dòng là một cặp đầu vào và kết quả tối thiểu để viết fixture. Dùng chung định danh, ba mốc giờ và thông tin Máy ở mục 2. Mọi sự kiện có `metadata.version = "1.4.0"`. Ưu tiên trường chuẩn trong [OCSF v1.4.0](https://github.com/ocsf/ocsf-schema/tree/v1.4.0/events). Giữ chi tiết riêng dưới `edr.*`. Chưa hỗ trợ thì đưa vào DLQ theo lý do cụ thể, không gán class gần giống.

| Bản ghi tổng hợp | Class và activity | Ánh xạ theo nguồn |
| --- | --- | --- |
| Tiến trình ETW `a.exe`, PID 81, PID cha 42 | Process Activity 1007, Launch 1 / Terminate 2; bị chặn ứng dụng cũng là Launch 1 | `pid → process.pid`, `parent_pid → process.parent_process.pid`, `parent_created_time_unix_ms → process.parent_process.created_time` (chỉ khi có PID cha); lúc tạo, PID cha còn vào `actor.process.pid`. `created_time_unix_ms → process.created_time`; lúc kết thúc, giờ sự kiện vào `process.terminated_time`. `image → process.file`, tên tệp vào `process.name`, `cmd_line → process.cmd_line`, `account/sid → process.user.name/uid`, `integrity_id → process.integrity_id` (0–6). PID và thao tác bắt buộc. Lần chạy bị chặn (Đợt 3 Phase 4) có `status_id=2`, `action_id=2`, `disposition_id=2`, profile `security_control`, `edr.app_block.kind`, `value`, `attempts`; thiếu `app_block` là lỗi |
| DLL ETW `a.dll` từ PID 81 | Module Activity 1005, Load 1 | `file → module.file`, `pid → actor.process.pid`, `module.load_type_id=0` vì nguồn chưa báo cách nạp. Cần PID và đường dẫn. |
| Kết nối ETW tới `192.0.2.8:443` | Network Activity 4001, Open 1 | `source/destination.ip/port → src_endpoint/dst_endpoint.ip/port`. Địa chỉ đích bắt buộc; mỗi IP có mặt phải là IPv4/IPv6; cổng 0–65535, vắng nếu chưa quan sát. `protocol_num/direction_id → connection_info.protocol_num/direction_id` (IANA 0–255, chiều 0–3). Profile `host` cho phép `actor.process.pid` và `device`. |
| Tạo tệp ETW `a.txt` từ PID 81 | File Activity 1001, Create 1 | `file → file`, `pid → actor.process.pid`. Cần PID và đường dẫn; giữ kích thước và chủ sở hữu nếu có. |
| Windows 7045, `LabSvc` chạy `C:\Lab\a.exe` bằng SYSTEM | [Windows Service Activity](https://github.com/ocsf/ocsf-schema/blob/v1.4.0/extensions/windows/events/windows_service_activity.json) 201004, Create 1 | `ServiceName → win_service.name`, `ImagePath → win_service.cmd_line`, `AccountName → win_service.service_start_name`. Cần tên và ít nhất một chi tiết thực thi/tài khoản. `metadata.extensions=[{"name":"win","uid":"2","version":"1.4.0"}]`, `edr.windows_event_id=7045`. |
| [Windows 4698](https://learn.microsoft.com/en-us/windows/security/threat-protection/auditing/event-4698), An tạo `LabJob` chạy `C:\Lab\a.exe` bằng SYSTEM | Scheduled Job Activity 1006, Create 1 | `TaskName → job.name`, `Exec/Command → job.file.path`, dòng lệnh đầy đủ nếu có vào `job.cmd_line` (mặc định dùng đường dẫn thực thi). `Subject → job.user` và `actor.user` khi có tên hoặc SID. Thiếu Subject thì bỏ `job.user` và `actor`. `Principal → edr.run_as`; OCSF 1.4.0 không có trường riêng cho tài khoản chạy tác vụ. `edr.windows_event_id=4698`. |
| Cảnh báo tại Máy `A1` trên ALERT | Detection Finding 2004, Create 1 | `uid → finding_info.uid`, `detection_type → finding_info.types[]`, `severity_id → severity_id` (0–6), `is_alert=true`. Có ít nhất tệp hoặc PID trong `evidences[]`. Profile `security_control` giữ `(action_id, disposition_id)`: chưa biết (0,0), quan sát (3,15), chặn (2,2), cách ly (2,3), xoá (4,5).. `quarantine_item_id → edr.item_id` khi phát hiện này đã cách ly tệp (Đợt 3 Phase 4) |
| `ScanReport` S1 hoàn tất, 12 tệp, 1 phát hiện | Scan Activity 6007, Completed 2 | `scan.uid=S1`, `num_files=12`, `num_detections=1`. Từ Phase 4: `source → scan.type_id` (lệnh 1, lịch 2, không biết 0), `command_id → command_uid` khi quét theo lệnh |
| `QuarantineEvent` Q1, cách ly, khôi phục hoặc xoá `a.txt` | File Remediation Activity 7002, Isolate 1, Restore 3 hoặc Evict 2 tương ứng | `file.name=a.txt`, `edr.item_id=Q1`, giữ kết quả từng thao tác. Từ Đợt 3 Phase 4 thêm `file.path`, `file.hashes`, `file.size`, `edr.detection_type` khi Agent gửi |
| `QuarantineInventoryV1`, một phần bản kê cách ly, `payload_version` 2 | Device Inventory Info 5001, Collect 2 | `edr.inventory.uid`, `part`, `part_count`, `num_items`. Không chép danh sách tệp: trạng thái hiện tại nằm ở Agent Management ([LLD 9.4 mục 8.2](09-04-ket-qua-bao-ve-tai-may.md#82-chuẩn-hoá-sang-ocsf)) |
| `UninstallEvent`, mã hết hạn 09:00 05/01 | Application Lifecycle 6002, Remove 2 | `app.name="EDR Agent"`, `edr.uninstall.code_expires_at`. Không có mã hay phần xác thực của mã ([LLD 9.7 mục 8.5](09-07-vong-doi-agent.md#85-chuẩn-hoá-sang-ocsf)) |
| `TamperEvent` T1, PID 81 can thiệp Agent | Detection Finding 2004, Create 1 | `finding_info.uid=T1`, `edr.tamper_type` và tiến trình gây ra. Phân biệt với cảnh báo tại máy bằng luồng SCAN; trang Sự kiện chưa tách được hai nguồn (việc mở 13). Chỉ tạo hồ sơ cảnh báo từ Phase 3. |

**Quy tắc dùng chung của các mẫu ticket 17.** Telemetry dùng mức thông tin 1 và trạng thái 0 khi nguồn không có kết quả riêng. Class System Activity bắt buộc có `actor` dùng `actor.app_name="Unknown"` khi nguồn không ghi người hoặc tiến trình khởi tạo. Tệp có `type_id=1`, `name` là thành phần cuối của đường dẫn và `path` giữ nguyên. Kích thước tính theo byte và có thể bằng 0. Hash SHA-256, SHA-1, MD5 vào `hashes[]` với `algorithm_id` tương ứng 3, 2, 1; `owner` vào `file.owner.name`. Chữ ký Authenticode đã quan sát có `file.signature.algorithm_id=4`. Lab chỉ thu subject nên giữ ở `edr.signer_subject`; đối tượng OCSF `certificate` cần cả issuer lẫn serial number.

**Kiểm chứng.** [Fixture tổng hợp ticket 17](../../test/integration/testdata/event-types.json) ghim đầu vào proto JSON và kết quả OCSF mong đợi theo từng loại. [Test tích hợp](../../test/integration/event_types_test.go) gửi qua Gateway mTLS, đối chiếu JSON trong ClickHouse, kiểm hạn lưu và tra cứu qua cùng bộ lọc `class_uid` của Event Search. Các class 1001, 1005, 1006, 1007, 2004, 4001 và 201004 dùng chung bộ lọc với Authentication 3002.

### Protobuf: lịch sử bảo vệ SCAN

`ScanBatchV1` là payload phiên bản 1 của `STREAM_SCAN`. Lab dùng ba bản ghi tổng hợp, trong đó báo cáo quét là lần đã hoàn tất. Mỗi phần tử dùng trường 1 kiểu length-delimited để Gateway và công cụ DLQ cùng giữ nguyên byte gốc theo mục 2. Mã lần quét, mã mục, mã thao tác, tên tệp, mã phát hiện và loại can thiệp không được rỗng trong loại tương ứng. Thiếu giờ phát sinh cho `MISSING_EVENT_TIME`; thiếu chi tiết bắt buộc hoặc thao tác, kết quả lạ cho `INVALID_SCAN_EVENT`.

```proto
// Payload lab của luồng SCAN, phiên bản 1 (06.4 mục 3).
syntax = "proto3";

package edr.lab.scan.v1;

// Mỗi phần tử dùng trường 1 để Gateway và công cụ DLQ giữ nguyên byte gốc.
message ScanBatchV1 {
  repeated ScanItemV1 events = 1;
}

// Một bản ghi lịch sử bảo vệ do Agent báo.
message ScanItemV1 {
  // Giờ phát sinh trên Máy, mili giây UTC; 0 nghĩa là thiếu giờ.
  int64 event_time_unix_ms = 1;
  oneof body {
    // Báo cáo khi quét hoàn tất.
    ScanReport scan_report = 10;
    // Kết quả của một thao tác trên tệp cách ly.
    QuarantineEvent quarantine_event = 11;
    // Phát hiện can thiệp vào Agent.
    TamperEvent tamper_event = 12;
    // Một phần của bản kê cách ly; chỉ đi trong lô payload_version 2 (LLD 9.4 mục 8.1).
    QuarantineInventoryV1 quarantine_inventory = 13;
    // Agent đang tự gỡ, đã kiểm đúng mã gỡ; chỉ gửi khi HelloResult.accepts_uninstall_event (LLD 9.7 mục 5.1).
    UninstallEvent uninstall_event = 14;
  }
}

// Kết quả của một lần quét đã hoàn tất tại Máy.
message ScanReport {
  // Mã lần quét do Agent cấp.
  string scan_id = 1;
  // Số tệp đã quét, có thể bằng 0.
  uint32 num_files = 2;
  // Số phát hiện trong lần quét, có thể bằng 0.
  uint32 num_detections = 3;
  ScanSource source = 4; // Nguồn của lần quét (Q27).
  string command_id = 5; // Mã lệnh khi source là COMMAND; rỗng ở các nguồn khác.
}

// Kết quả thao tác đã được thực hiện tại Máy.
message QuarantineEvent {
  // Thao tác trên tệp.
  enum Action {
    // Giá trị mặc định của proto3, không bao giờ được gửi; server đưa bản
    // ghi vào DLQ.
    ACTION_UNSPECIFIED = 0;
    // Chuyển tệp vào khu cách ly của Agent.
    ACTION_ISOLATE = 1;
    // Xoá tệp khỏi Máy.
    ACTION_DELETE = 2;
    // Đưa tệp từ khu cách ly về chỗ cũ.
    ACTION_RESTORE = 3;
  }
  // Kết quả Agent quan sát được sau thao tác.
  enum Outcome {
    // Giá trị mặc định của proto3, không bao giờ được gửi; server đưa bản
    // ghi vào DLQ.
    OUTCOME_UNSPECIFIED = 0;
    // Thao tác đã có hiệu lực trên Máy.
    OUTCOME_SUCCESS = 1;
    // Thao tác không thành (tệp bị khoá, thiếu quyền…); tệp giữ nguyên.
    OUTCOME_FAILURE = 2;
  }

  // Mã mục cách ly, chung giữa các thao tác trên cùng mục.
  string item_id = 1;
  // Tên tệp Agent ghi nhận.
  string file_name = 2;
  // Thao tác đã thực hiện.
  Action action = 3;
  // Kết quả Agent quan sát được của thao tác.
  Outcome outcome = 4;
  // Mã riêng của thao tác, bắt buộc cả khi thao tác do Agent tự chạy.
  string operation_id = 5;
  // Bốn trường dưới có từ Đợt 3 của Phase 4 (LLD 9.4 mục 8.1); Agent bản cũ không gửi.
  string path = 6; // Đường dẫn cũ của tệp.
  string sha256 = 7; // 64 ký tự hex; rỗng khi không tính được, khi đó không khôi phục được.
  string detection_type = 8; // Vì sao bị cách ly, cùng giá trị với EndpointAlertV1.detection_type.
  optional int64 size = 9; // Cỡ tệp theo byte.
}

// Ghi nhận can thiệp từ Agent vào lịch sử bảo vệ.
message TamperEvent {
  // Mã phát hiện do Agent cấp.
  string finding_id = 1;
  // Loại can thiệp theo Agent; giữ nguyên khi chuẩn hoá.
  string tamper_type = 2;
  // PID Agent quan sát, 0 nếu chưa biết.
  uint32 process_id = 3;
}

// Tin gỡ. Không mang mã hay phần xác thực của mã.
message UninstallEvent {
  // Giờ hết hạn ghi trong mã vừa dùng, mili giây UTC, chẵn phút. Server dùng nó để tìm đúng mã đã cấp.
  int64 code_expires_at_unix_ms = 1;
  // Phiên bản của mã vừa dùng.
  uint32 code_version = 2;
}

// Cái gì đã khởi động lần quét.
enum ScanSource {
  SCAN_SOURCE_UNSPECIFIED = 0; // Agent bản cũ, hoặc Agent tự quét.
  SCAN_SOURCE_COMMAND = 1; // Lệnh từ Console.
  SCAN_SOURCE_SCHEDULE = 2; // Lịch trong policy (Đợt 2).
}

// Một tệp đang trong khu cách ly.
message QuarantineItemV1 {
  string item_id = 1; // UUID do Agent cấp, trùng QuarantineEvent.item_id.
  string file_name = 2; // Tên tệp.
  string path = 3; // Đường dẫn cũ.
  string sha256 = 4; // 64 ký tự hex; rỗng khi không có.
  string detection_type = 5; // Vì sao bị cách ly.
  optional int64 size = 6; // Cỡ tệp theo byte.
  int64 quarantined_at_unix_ms = 7; // Giờ cách ly theo Máy, mili giây UTC.
}

// Một phần của bản kê. Kể đủ mọi mục có mã trong khoảng (after_item_id, through_item_id], so theo byte.
message QuarantineInventoryV1 {
  string inventory_id = 1; // UUID chung cho các phần của một bản kê.
  uint32 part = 2; // Từ 1.
  uint32 part_count = 3; // 1–1.000.
  string after_item_id = 4; // Rỗng ở phần đầu.
  string through_item_id = 5; // Rỗng ở phần cuối, nghĩa là tới hết.
  repeated QuarantineItemV1 items = 6; // Theo thứ tự mã, không trùng; có thể rỗng.
}
```

Đối chiếu OCSF v1.4.0: [Scan Activity](https://github.com/ocsf/ocsf-schema/blob/v1.4.0/events/application/scan_activity.json) yêu cầu `scan`, lab đặt `scan.type_id=0` khi chưa biết nguồn kích hoạt. Từ Phase 4, quét theo lệnh là 1 (Manual) kèm `command_uid` là mã lệnh, quét theo lịch là 2 (Scheduled), còn báo cáo của Agent bản cũ vẫn là 0 ([LLD 9.3 mục 6.2](09-03-gui-xuong-agent.md#62-báo-cáo-quét)). Sau này thêm nguồn mới thì nâng Event normalize trước Agent, vì Vector coi số lạ là hỏng cả lô. [File Remediation Activity](https://github.com/ocsf/ocsf-schema/blob/v1.4.0/events/remediation/file_remediation_activity.json) yêu cầu `file` và kế thừa `command_uid` của Remediation Activity. Lab lấy `command_uid` từ mã thao tác Agent, `file.type_id=1` cho tệp thường, `status_id=1/2` theo kết quả. [Detection Finding](https://github.com/ocsf/ocsf-schema/blob/v1.4.0/events/findings/detection_finding.json) dùng `finding_info.uid`, `status_id=1` (New); khi chỉ biết PID, giữ ở `edr.tamper_process_id` cùng `edr.tamper_type`. Chi tiết chỉ chiếu các trường đã định nghĩa cho tra cứu.

### Lỗi dữ liệu và phát lại

**Đã chốt** (người dùng, 20/12/2026): VRL không cắt được byte gốc của một phần tử, nên mỗi bản ghi DLQ giữ nguyên byte envelope `RawUplinkBatch` đọc từ Kafka, kèm index gốc, mã lỗi và toạ độ nguồn. Không mã hoá lại phần tử. Công cụ DLQ cắt byte phần tử từ envelope theo index gốc khi xem và phát lại. Một envelope có hai phần tử lỗi sinh hai bản ghi DLQ cùng byte envelope, khác index.

Khi đã tách được, bản ghi DLQ mang thêm phiên bản payload, thông tin ở mục 2, index gốc, số bản ghi, ID, mã lỗi và giờ phát hiện. Nếu không giải mã được envelope, giữ nguyên byte bản ghi nguồn cùng toạ độ nguồn và mã lỗi, không đoán Agent hay số. Vận hành có thể thống kê, xem theo toạ độ, chạy thử và phát lại phạm vi đã chọn sau khi sửa ánh xạ. Ghi kiểm toán thao tác, không tự phát lại theo vòng lặp, không xoá trước hạn. Kiểm cả khi topic nguồn đã hết hạn.

**Định dạng bản ghi DLQ trong lab (ticket 06).** Đề xuất của người viết, chưa chốt. Theo cách DLQ của Kafka Connect: giá trị là nguyên byte bản ghi nguồn, thông tin lỗi nằm trong header Kafka. Giá trị header là chuỗi UTF-8, số viết thập phân. Tên header và tập mã lỗi khai báo cùng ở `internal/contract/normcontract` cho công cụ DLQ. Hai topic `events.raw.dlq` và `agent.scan.dlq` giữ 7 ngày như mục 1 và nhận bản ghi tới 2 MiB, gấp đôi giới hạn mặc định của nguồn, để broker không từ chối bản ghi DLQ vì kích thước.

| Header | Có khi | Giá trị |
| --- | --- | --- |
| `edr-dlq-version` | Luôn có | Phiên bản định dạng, hiện là `1`. Bên đọc từ chối phiên bản lạ. |
| `edr-error-code` | Luôn có | Một mã trong bảng mã lỗi ở trên. |
| `edr-source-topic`, `edr-source-partition`, `edr-source-offset` | Luôn có | Toạ độ bản ghi nguồn, lấy từ Kafka source trước transform. |
| `edr-detected-at` | Luôn có | Giờ phát hiện, mili giây UTC theo đồng hồ của Event normalize. |
| `edr-agent-id`, `edr-group-id`, `edr-received-at`, `edr-queue-epoch`, `edr-stream`, `edr-first-seq`, `edr-count`, `edr-payload-version` | Envelope đã xác thực được định danh | Thông tin dựng lại ID, nhóm và giờ nhận của mục 2, chép từ envelope để đọc nhanh. Byte envelope vẫn là nguồn khi phát lại. |
| `edr-hostname` | Như trên và tên Máy khác rỗng | Tên Máy lúc giữ chỗ. Vắng nghĩa là chưa biết. |
| `edr-item-index`, `edr-record-seq`, `edr-event-id` | Lỗi thuộc một phần tử đã tách | Index gốc từ 0, số bản ghi tính trước khi lọc và ID theo mục 2. |

Mỗi bản ghi đi DLQ tăng bộ đếm `edr_event_normalize_dlq_records_total` với nhãn `error_code` và `source_topic`. Mọi chuỗi của tập mã có mặt với giá trị 0 từ khi Event normalize khởi động. Không nhãn nào mang Agent, số hay offset. Nội dung bản ghi không vào log.

**Kafka key của DLQ.** Đề xuất của người viết, chưa chốt (việc mở 9). Nếu đọc và xác thực được định danh trong envelope, dùng `agent_id`. Khi envelope hỏng hoặc không xác định được Agent, dùng UTF-8 của `<topic>:<partition>:<offset>` với hai số thập phân gốc, ví dụ `agent.events.raw:2:101`. Lấy toạ độ từ Kafka source trước transform. Giữ nguyên byte lỗi, không lấy key thay cho danh tính khi phát lại. Nếu thiếu toạ độ bắt buộc, dừng partition và giữ offset để sửa cấu hình. Lab (ticket 06) dừng partition bằng một sink không bao giờ giao được, xem [LLD 9.1 mục 3.1](09-01-xu-ly-su-kien.md).

**Phát lại trong lab (ticket 07).** Đề xuất của người viết, chưa chốt. Công cụ `edr-dlq` ([LLD 9.1 mục 3.1](09-01-xu-ly-su-kien.md)) dựng bản ghi phát lại từ byte envelope trong giá trị bản ghi DLQ, không từ header. Trước khi dựng, nó kiểm `edr-dlq-version`, mã lỗi thuộc tập cố định, topic nguồn có đích được cấp, và mọi header định danh khớp đúng envelope; lệch thì từ chối bản ghi đó. Ba trường hợp:

| Bản ghi DLQ | Bản ghi phát lại lên `agent.events.raw` |
| --- | --- |
| Lỗi thuộc một phần tử (có `edr-item-index`) | Envelope mới theo "Định danh khi sửa lỗi" ở mục 2: cắt đúng byte phần tử theo index gốc, `first_seq` bằng `edr-record-seq`, `count = 1`; giữ Agent, epoch, luồng, phiên bản payload, nhóm, tên Máy và giờ nhận. Trước khi ghi, công cụ tính `event_id` từ định danh envelope và `edr-record-seq` rồi so với `edr-event-id`. |
| Lỗi cả envelope, đã xác thực định danh | Nguyên byte envelope gốc. |
| Không có định danh (`INVALID_RAW_ENVELOPE`) | Không phát lại: không đoán Agent hay số. |

Key là `agent_id`, như bản ghi Gateway ghi. Bản ghi phát lại mang thêm hai header: `edr-replay-of` là toạ độ DLQ `<topic>:<partition>:<offset>` và `edr-replay-request-id` là UUID của lần chạy lệnh, cũng là `request_id` trong kiểm toán. Event normalize bỏ qua header nguồn, nên bản ghi phát lại mà vẫn lỗi vào DLQ thêm một lần với toạ độ mới trên `agent.events.raw` rồi dừng ở đó: công cụ chỉ chạy theo lệnh, không theo dõi DLQ. Phát lại thật ghi kiểm toán vào database riêng của công cụ trước bản ghi đầu tiên (không ghi được thì không phát lại gì), một dòng cho mỗi bản ghi và một dòng kết thúc. Bản ghi DLQ giữ tới hạn lưu kể cả khi đã phát lại thành công.

**Kiểm tra của Event sink (ticket 08).** Đề xuất của người viết, chưa chốt. Remap `checked_events` kiểm lại từng bản ghi `events.norm` trước khi ghi kho, vì một bản ghi sai làm ClickHouse từ chối cả khối INSERT. Bản sai vào `events.norm.dlq` cùng định dạng với `events.raw.dlq` ở trên: giá trị là nguyên byte bản ghi `events.norm`, header chung, key `agent_id` khi khoá nguồn đã kiểm được và toạ độ nguồn khi chưa. Header `edr-agent-id` có khi khoá nguồn đúng; `edr-event-id` có khi ID khớp công thức. Không có các header dựng lại nhóm, giờ nhận vì byte JSON đọc được trực tiếp. Tập mã khai báo cùng ở `internal/contract/sinkcontract`; bộ đếm `edr_event_sink_dlq_records_total` có hai nhãn như bộ đếm của Event normalize. Mỗi bản ghi mang mã đầu tiên khớp theo thứ tự trong bảng.

| Mã | Khi nào |
| --- | --- |
| `INVALID_EVENT_JSON` | Giá trị không phải đối tượng JSON. |
| `INVALID_SOURCE_KEY` | `edr.agent_id` không phải UUID chữ thường, `edr.queue_epoch` khác 32 ký tự hex chữ thường, `edr.stream` ngoài TELEMETRY/ALERT/SCAN, `edr.record_seq` không phải chuỗi thập phân chuẩn từ 1 tới MaxInt64, hoặc Kafka key khác `edr.agent_id`. |
| `EVENT_ID_MISMATCH` | `edr.event_id` khác công thức ở mục 2 tính lại từ khoá nguồn. |
| `INVALID_EVENT_FIELD` | Trường ứng với cột ở mục 4 thiếu, sai kiểu hoặc ngoài miền: `edr.group_id`, `time` và `edr.received_at` (miền `DateTime64(3)`), `class_uid`, `activity_id`, `status_id`, `severity_id`, `metadata.version`; `device.hostname`, `user.name`, `src_endpoint.ip` khi có mặt. |

**Lùi offset khi đích từ chối hẳn (Q15/Q35).** **Đã chốt** (người dùng, 20/12/2026): giữ Vector và chấp nhận có kiểm soát #24543. Khi bản ghi sau giao thành công, mốc có thể đi qua bản ghi bị đích từ chối. Bản vá tại Kafka source báo toạ độ gốc trong log JSON; không đưa byte hay định danh nghiệp vụ của bản ghi vào log. Xem [LLD 9.1 mục 4](09-01-xu-ly-su-kien.md).

1. Sửa quyền, lược đồ hoặc giới hạn đích; dừng tất cả instance của group. Giữ group dừng trong khi thao tác và không đổi mốc bằng công cụ khác. Giữ lại log cảnh báo và xác nhận môi trường Kafka trước khi thao tác.
2. Lấy `topic:partition:offset` từ log rồi chạy `edr-dlq rewind --group GROUP --source topic:partition:offset --dry-run`. Chỉ cho phép các cặp `edr-event-normalize` và `agent.events.raw`, `edr-event-normalize-scan` và `agent.scan`, `edr-event-sink` và `events.norm`. Chạy thử không đổi offset và không ghi kiểm toán. Lệnh từ chối nếu group chưa rỗng, thiếu lịch sử offset, mốc không thực sự lùi hoặc không đọc được đúng offset đã chọn trong phần log còn giữ. Trường hợp chưa commit qua lỗi thì tiếp tục từ mốc hiện có sau khi sửa.
3. Chạy lại cùng lệnh bỏ `--dry-run`, dùng database kiểm toán `edr_dlq`. Lệnh ghi người thực hiện, group/toạ độ và mã lần chạy trước khi đổi đúng một offset. Broker từ chối commit ngoài group nếu consumer vừa gia nhập. Bằng chứng kết thúc ghi kết quả; nếu mất phản hồi, tiến trình dừng hoặc thiếu bằng chứng kết thúc, đối chiếu mốc và mã lần chạy trong metadata Kafka trước khi thử lại. Offset không được lùi tự động.
4. Khởi động lại group và kiểm ID logic qua mục 5. Một lượt lùi đọc cả bản ghi lỗi lẫn mọi bản ghi tới sau nó, nên có thể có bản sao vật lý. Việc này khác phát lại dữ liệu hiện có trong DLQ: lùi offset cần nguồn còn giữ bản ghi, không tạo bản ghi Kafka nguồn mới.

Trong Compose, ví dụ chạy thử lỗi tại offset 101 của Event normalize sau khi đã dừng service:

```sh
scripts/compose.sh run --rm dlq-rewind rewind --group edr-event-normalize --source agent.events.raw:0:101 --dry-run
```

Quyền SCAN theo từng danh tính, cấp bằng tên tài nguyên cụ thể (ticket 12, mục 1):

- Agent Gateway ghi (`WRITE`) `agent.scan`.
- Event normalize đọc (`READ`) `agent.scan` với group `edr-event-normalize-scan` (`READ`), và ghi (`WRITE`) `agent.scan.dlq`. Preflight cần `DESCRIBE_CONFIGS` trên `agent.scan` và `agent.scan.dlq` để kiểm kích thước, cùng quyền hiện có ở `events.norm`.
- Danh tính `dlq` đọc (`READ`) `agent.scan.dlq`, ghi (`WRITE`) lại đúng `agent.scan` khi replay. Danh tính `dlq-rewind` cần `READ` trên `agent.scan` (bao hàm mô tả topic), `DESCRIBE` và `READ` trên đúng group `edr-event-normalize-scan` để xem và commit offset. Các quyền này dùng tên tài nguyên cụ thể.

Lệnh `rewind` chạy qua service `dlq-rewind`, mang danh tính broker riêng `dlq-rewind` thay cho danh tính phát lại `dlq`; danh tính `dlq` không xem hay commit được offset của group nào. Quyền của `dlq-rewind` và của preflight từng pipeline ghi một chỗ ở mục 1 (đoạn “Lùi offset có kiểm toán”). Bản ghi kiểm toán dùng danh tính `cli:<UID>` hiệu dụng như lệnh `replay`. Khi chạy thật qua Compose, thêm `--user "$(id -u):$(id -g)"` trước tên service `dlq-rewind` để lưu UID người gọi trong môi trường lab.

## 4. DDL ClickHouse đề xuất cho lab

Mẫu dưới đây dùng `events_raw` làm bảng nhận INSERT và materialized view ghi sang `events`. Bảng `events_raw` dùng Null engine theo ý định HLD là không giữ lịch sử. TTL lab tính từ `received_at` đầu tiên. Luồng TELEMETRY giữ 7 ngày, ALERT và ba loại SCAN ở 2B giữ 90 ngày. Giá trị mẫu thay được khi triển khai. HLD mục 12.2 nêu các thời hạn đề xuất và cần chốt theo loại dữ liệu/gói sản phẩm. Cột `ioc_ids` luôn rỗng: IoC đối chiếu lúc quét, không gắn nhãn lúc ghi (ADR 0013).

Lab chạy đúng DDL này qua migration có phiên bản `deploy/clickhouse/migrations/00001_kho_su_kien.sql` (ticket 08), bằng tài khoản migration, trong database `edr`. Đề xuất của người viết, chưa chốt: thời hạn theo luồng nằm trong bảng `event_retention` mà view đọc ở mỗi khối INSERT, script migration đặt lại theo cấu hình triển khai. Đổi thời hạn chỉ áp cho dòng ghi sau đó; phát lại không dời hạn của dòng cũ. Luồng thiếu thời hạn làm cả INSERT lỗi để Event sink dừng và thử lại, thay vì ghi dòng hết hạn ngay. View chạy bằng quyền của tài khoản tạo nó (`SQL SECURITY DEFINER`), nên Event sink chỉ cần INSERT trên `events_raw`; không ghi rõ thì ClickHouse 26.3 chạy view bằng quyền của người INSERT. Mọi câu chạy lại được vì ClickHouse không có giao dịch cho DDL.

```sql
CREATE TABLE IF NOT EXISTS event_retention (
  stream Enum8('TELEMETRY' = 1, 'ALERT' = 2, 'SCAN' = 3), -- Luồng nguồn, cùng Enum với events.stream.
  retention_seconds UInt32 -- Số giây giữ dòng tính từ received_at; 0 là lỗi cấu hình.
) ENGINE = MergeTree
ORDER BY stream;

-- Chỉ điền luồng chưa có, để chạy lại không ghi đè thời hạn đã đặt.
INSERT INTO event_retention
SELECT stream, retention_seconds
FROM values('stream String, retention_seconds UInt32',
  ('TELEMETRY', 604800), ('ALERT', 7776000), ('SCAN', 7776000))
WHERE stream NOT IN (SELECT toString(stream) FROM event_retention);

CREATE TABLE IF NOT EXISTS events_raw (
  event_id FixedString(64),
  agent_id UUID,
  group_id UUID,
  hostname String, -- Tên lúc giữ chỗ, chuỗi rỗng nghĩa là chưa biết.
  queue_epoch FixedString(32), -- Hex của epoch nguồn để chặn đúng hàng đợi khi restore.
  record_seq Int64, -- Số gốc trước khi lọc, dùng để loại cả khoảng bị chặn.
  stream Enum8('TELEMETRY' = 1, 'ALERT' = 2, 'SCAN' = 3), -- Chọn TTL theo nguồn đáng tin cậy.
  time DateTime64(3, 'UTC'),
  received_at DateTime64(3, 'UTC'),
  class_uid UInt32, -- Extension Windows có mã 201004 vượt miền UInt16.
  activity_id UInt16,
  status_id UInt16,
  severity_id UInt8,
  ocsf_version LowCardinality(String),
  user_name Nullable(String),
  src_ip Nullable(IPv6),
  raw String
) ENGINE = Null;

CREATE TABLE IF NOT EXISTS events AS events_raw
ENGINE = MergeTree
PARTITION BY toDate(received_at)
ORDER BY (group_id, time, agent_id, event_id);

ALTER TABLE events
  ADD COLUMN IF NOT EXISTS ingest_time DateTime64(3, 'UTC'),
  ADD COLUMN IF NOT EXISTS ingest_attempt_id UUID,
  ADD COLUMN IF NOT EXISTS expires_at DateTime64(3, 'UTC'),
  ADD COLUMN IF NOT EXISTS ioc_ids Array(String);

-- Làm tròn lên giây để TTL vật lý không xoá sớm phần mili giây cuối.
ALTER TABLE events MODIFY TTL toDateTime(expires_at + INTERVAL 999 MILLISECOND) DELETE;

-- View đọc event_retention và ghi events bằng quyền của tài khoản migration
-- tạo nó, nên Event sink chỉ cần INSERT trên events_raw. Không ghi rõ thì
-- ClickHouse 26.3 chạy view bằng quyền của người INSERT.
CREATE MATERIALIZED VIEW IF NOT EXISTS events_raw_to_events TO events
DEFINER = CURRENT_USER SQL SECURITY DEFINER
AS SELECT
  r.event_id AS event_id, r.agent_id AS agent_id, r.group_id AS group_id,
  r.hostname AS hostname, r.stream AS stream, r.time AS time,
  r.received_at AS received_at, -- Giữ nguyên bối cảnh lần nhận đầu.
  r.queue_epoch AS queue_epoch, r.record_seq AS record_seq, -- Giữ khoá nguồn để chặn cả bản sao khác nhóm.
  r.class_uid AS class_uid, r.activity_id AS activity_id, r.status_id AS status_id,
  r.severity_id AS severity_id, r.ocsf_version AS ocsf_version,
  r.user_name AS user_name, r.src_ip AS src_ip, r.raw AS raw,
  now64(3, 'UTC') AS ingest_time,
  generateUUIDv4() AS ingest_attempt_id,
  -- Ghi lại cùng ID vẫn dùng giờ nhận đầu tiên, kể cả khi qua nửa đêm.
  r.received_at + toIntervalSecond(
    p.retention_seconds + throwIf(p.retention_seconds = 0, 'event_retention chưa có thời hạn cho luồng của dòng')
  ) AS expires_at,
  CAST([], 'Array(String)') AS ioc_ids
FROM events_raw AS r
-- LEFT, không INNER: luồng chưa có thời hạn cho retention_seconds = 0 để
-- throwIf làm cả INSERT lỗi, thay vì lặng lẽ bỏ dòng. ANY lấy một dòng
-- thời hạn cho mỗi luồng.
LEFT ANY JOIN event_retention AS p ON p.stream = r.stream;
```

`event_id` là trường định danh trong DDL mẫu, tương ứng vai trò `_id` ở 04.3 mục 9.1.

Migration `00003_cot_tim_kiem.sql` (Phase 3, Đợt 5) thêm tám cột tách riêng cho trang Sự kiện và luật: `process_name`, `process_cmd_line`, `process_file_path`, `file_path`, `dst_ip`, `process_pid`, `parent_pid`, `actor_pid`. Cả tám là cột `MATERIALIZED` đọc từ `raw`, nên Vector không phải gửi thêm gì; dòng ghi trước migration được tính lúc đọc. Định nghĩa từng cột, kiểu và quy tắc khi JSON thiếu hoặc sai kiểu ở [LLD 9.9 mục 3](09-09-tra-cuu-nang-cao.md#3-cột-tách-riêng-trong-kho).

Migration `00004_doi_chieu_ioc.sql` (Phase 3, Đợt 6) thêm cột `ioc_keys Array(UInt64)`, cũng là cột `MATERIALIZED`: khoá 64 bit của mọi mã băm và IP trong sự kiện, đọc từ `raw` và `src_ip` ([LLD 17 mục 4](17-ioc.md#4-cột-đối-chiếu-trong-kho)). Cột `ioc_ids` vẫn để nguyên và luôn rỗng.

 Kiểm IPv4/IPv6 đầu vào và chuyển IPv4 sang dạng IPv4-mapped IPv6 cho cột tìm kiếm, đồng thời giữ giá trị chuẩn hoá phù hợp trong `raw`. Dùng tài khoản migrate riêng. Event sink chỉ có quyền ghi bảng đầu vào (lab: `edr_migration` và `edr_event_sink` khai báo trong `deploy/clickhouse/users.d/edr-users.xml`; profile của Event sink tắt `async_insert` và từ chối trường lạ). Event Search dùng tài khoản `edr_event_search` chỉ SELECT trên `edr.events`, với tối đa hai thread và 256 MiB mỗi truy vấn, 30 giây và tám truy vấn đồng thời cho tài khoản. Detection engine dùng tài khoản `edr_detection` chỉ SELECT trên `edr.events` và view `edr.ingest_horizon`, với tối đa hai thread, 512 MiB, 30 giây mỗi truy vấn và tám truy vấn đồng thời ([06.16 mục 4.3](16-detection-engine-va-luat.md)); migration `00002_phat_hien.sql` tạo view đó và chỉ mục theo `ingest_time`. Tài khoản chạy luật SQL của gói luật có ký là việc mở 4 của 06.16. Công cụ đối soát khôi phục dùng tài khoản `edr_restore` chỉ đọc riêng qua TLS trên `events_raw` và `events`, không qua giới hạn nhóm của Event Search, để liệt kê epoch, số lớn nhất còn trong kho và mọi bản sao cần đối chiếu.

## 5. Xử lý bản sao và hợp đồng đọc

MergeTree lưu theo lô. Khi retry vượt phạm vi dedup của broker hoặc ClickHouse, có thể xuất hiện nhiều dòng vật lý với cùng `event_id`. Quy tắc lab là **một bản ghi logic trên mỗi event ID**. Event Search áp cùng quy tắc cho danh sách, số đếm, chi tiết theo ID và lần ghi kho cuối.

1. Lấy phạm vi chặn theo [06.23 mục 3](23-danh-tinh-va-quan-tri.md). Loại mọi dòng có cùng `agent_id`, luồng, epoch khớp hoặc bị chặn mọi epoch, và `record_seq` trong hai cận đóng. Áp vào truy vấn bằng tham số, kể cả khi mở trực tiếp bằng ID. Không lọc trên một trang đã lấy về.
2. Lọc hạn lưu theo đồng hồ của Event Search. Event Search lấy `now` từ đồng hồ được tiêm vào lúc bắt đầu lượt đọc, rồi truyền vào truy vấn bằng tham số `{now:DateTime64(3, 'UTC')}`. Không gọi `now64()` trong truy vấn đọc, để test điều khiển được thời gian. `expires_at` được tính từ `received_at` do Agent Management ghi, nên phép so là so giờ giữa hai máy. Chỉ đọc dòng có `expires_at > {now} + maxClockSkew` ([LLD 9.1 mục 5.2](09-01-xu-ly-su-kien.md)). `maxClockSkew` là độ lệch tối đa giữa đồng hồ Agent Management và đồng hồ Event Search. Khi hai đồng hồ lệch trong dung sai, dòng không hiện sau hạn. Đổi lại, dòng có thể ẩn sớm tối đa gấp đôi dung sai: một lần do trừ dung sai, một lần do hai đồng hồ lệch theo chiều bất lợi. Điều kiện đọc dùng đủ mili giây. Chỉ TTL vật lý làm tròn lên giây. Phát lại quá hạn không làm dòng hiện lại.
3. Tìm ID ứng viên khớp bộ lọc và khoảng thời gian trên các dòng còn lại sau bước 1–2.
4. Với mỗi ID ứng viên, chọn lần ghi đầu theo `(received_at, ingest_time, ingest_attempt_id)` trên **mọi dòng còn lại sau bước 1–2, không giới hạn nhóm** (Q4). `received_at` đứng trước vì materialized view đặt cùng một `ingest_time` cho cả khối INSERT. Hai bản sao ghi trong cùng khối khi đó chỉ khác nhau ở UUID ngẫu nhiên; so `received_at` trước thì bản được giữ chỗ trước luôn thắng (sửa theo review lần 3, người dùng đồng ý 19/12/2026). Chỉ giữ ID khi dòng được chọn thuộc nhóm lúc nhận được phép và vẫn khớp bộ lọc. Nhờ vậy, nếu một bản sao sai nhóm vượt qua được phạm vi chặn, nhóm khác vẫn không thấy sự kiện có lần ghi đầu thuộc nhóm gốc. Đếm và phân trang sau bước này. Lấy cả dòng được chọn cho tên Máy, ba mốc giờ và JSON. Sắp theo giờ được chọn và `event_id`. Lần ghi kho cuối là `max(ingest_time)` trên các dòng được chọn còn thấy của bản cài, rỗng khi không có dòng.

   Event Search không chọn lần ghi đầu cho cả khoảng rồi mới phân trang, vì bộ nhớ khi đó tăng theo số sự kiện và vượt trần 256 MiB từ khoảng 180.000. Nó đọc theo cửa sổ: tìm khoá `(giờ, event_id)` của dòng vật lý thứ 1.000, chỉ xét các dòng có khoá không nhỏ hơn khoá đó, và đọc tiếp cửa sổ sau nếu chưa đủ trang. Lần ghi đầu của một sự kiện cũng là một dòng vật lý, nên kết quả giống hệt cách đọc cả khoảng.

**Đọc nhiều sự kiện theo ID** (sự kiện của cảnh báo, [06.19 mục 6.4](19-alert-management.md)). Mỗi ID đi kèm giờ phát sinh, tối đa 50 cặp. Mọi bản sao của một sự kiện có cùng giờ phát sinh, nên tìm trong đúng các mốc giờ đó không bỏ sót lần ghi đầu; bước 1, 2 và 4 ở trên giữ nguyên. Chỉ có ID thì phải đọc cả kho: 6,3 giây so với 0,05 giây trên 118 triệu dòng.

Với luật theo lịch, cửa sổ `ingest_time` tìm ID ứng viên, rồi phần đọc ngữ cảnh chọn bản ghi logic theo ID. Dedup phải xảy ra trước khi đếm các lần đăng nhập. Luật tức thời có thể sinh lại tín hiệu cho cùng event ID, do đó 06.16 cần khóa lần khớp ổn định cùng phiên bản luật.

06.16 đã chốt khoá này là luật và `event_id`. Phiên bản luật lưu kèm nhưng không nằm trong khoá, để sửa luật không làm sự kiện cũ bị báo lại ([06.16 mục 5](16-detection-engine-va-luat.md)).

Thử cả retry cùng block và retry chia lô khác, ở hai tầng: agent chia lô khác khi gửi lại (06.1), và Event sink gom block ClickHouse khác khi replay. Bản ghi logic ưu tiên lần ghi đầu. IoC mới thì đối chiếu lùi theo 04.3 mục 9.10–9.11. Bước 4 tra mọi bản sao theo `event_id`, trong khi `events` sắp theo `group_id` trước. Đo chi phí với chỉ mục bỏ qua hoặc projection theo `event_id`. Nếu cách đọc khử trùng làm vượt ngưỡng truy vấn của R7, so sánh phương án insert dedup và cấu hình materialized view trước khi chốt. Giữ cùng cam kết truy vấn đối với ID. [ClickHouse, khử trùng khi retry và materialized view](https://clickhouse.com/docs/concepts/features/operations/insert/deduplicating-inserts-on-retries)

## 6. Bộ kiểm thử schema tối thiểu

| Ca | Kỳ vọng |
| --- | --- |
| Golden fixture `KT-05, TELEMETRY, first_seq=42, count=3` có ba lần đăng nhập thất bại | Ba ID đúng fixture ở mục 2, class 3002, activity 1, status 2 và đúng ba mốc giờ khi query. |
| Fixture 2B của ticket 17 từ mục 3 | Chi tiết khớp OCSF v1.4.0, thử 4698 có và thiếu Subject, lọc từng `class_uid`; ALERT 2004 hết hạn sau 90 ngày. |
| Một sự kiện thiếu operation trong lô | Bản ghi lỗi có tọa độ nguồn và lý do. ID của hai bản ghi hợp lệ giữ nguyên vị trí. |
| Retry toàn lô sau khi khởi động lại và sau mốc nửa đêm UTC | Nhóm và ngày `received_at` giữ nguyên. Kết quả logic có ba bản ghi dù có bản sao vật lý. |
| Agent chia lô lại: lô 42–44 đã lên bus nhưng chưa commit mốc, lần sau gửi 42–50 | Bản ghi 42–44 giữ đúng ba ID của fixture, cùng nhóm và `received_at` của lần giữ chỗ đầu. Kết quả logic có chín bản ghi. |
| Agent tạo lại hàng đợi, số bắt đầu lại từ 1 | Bản ghi mới có ID khác bản ghi cũ cùng số, không bị khử trùng nhầm. |
| Giờ phát sinh cũ, giờ nhận mới | Search hiện đúng giờ phát sinh. Worker theo lịch đưa ID vào cửa sổ mới dựa vào `ingest_time`. |
| Ba loại SCAN qua mTLS; phần tử thiếu mã lần quét có cấu trúc hợp lệ | Ba class 6007, 7002, 2004 đọc được theo `class_uid` và ID; phần tử lỗi giữ byte envelope, index và ID trên `agent.scan.dlq`, chỉ phát lại về `agent.scan`. |
| Ba loại SCAN, cảnh báo tại máy và telemetry có cùng giờ nhận | Lịch sử SCAN và ALERT hết hạn sau 90 ngày, telemetry sau 7 ngày. Phát lại không dời hạn. Trạng thái hiện hành thuộc Phase 4. |
| Phát lại telemetry đã nhận 8 ngày trước, còn dòng vật lý | Đếm, danh sách, lần ghi kho cuối và chi tiết đều loại dòng. Với đồng hồ tiêm vào, dòng đã ẩn tại `expires_at − maxClockSkew` và còn thấy trước mốc đó 1 ms. |
| Hai bản sao của 44 thuộc hai nhóm, cùng khoá nguồn, 45 hợp lệ | Khi chặn 44, cả hai nhóm đều không thấy 44, số 45 vẫn đọc được. Giữ chặn nếu bằng chứng mâu thuẫn. |
| Hai bản sao của 44 khác nhóm, không có phạm vi chặn, bản Kế toán ghi trước | Nhóm Kế toán thấy 44 với tên và ba mốc của bản đầu. Nhóm Nhân sự không thấy 44, kể cả khi đếm, mở bằng ID hay lọc theo giờ nhận của bản sau. |
| Hai bản sao của 44 khác nhóm trong cùng một khối INSERT, bản Kế toán có `received_at` sớm hơn | Chạy lại truy vấn nhiều lần: nhóm Kế toán luôn thấy 44, nhóm Nhân sự không lần nào thấy. Kết quả không phụ thuộc `ingest_attempt_id`. |
| Envelope hỏng ở partition 2, offset 101 của `agent.events.raw` | DLQ giữ nguyên byte và key `agent.events.raw:2:101`. Không gán Agent hay tạo ID giả. |
| 4698 có An tạo và SYSTEM chạy, sau đó bỏ Subject | Lần đầu `job.user.name=An`, lần sau không có `job.user`. Hai lần đều giữ `edr.run_as=SYSTEM`. |
| Mốc 43, bản ghi 44 đã giữ cho KT-05, sau đó Máy đổi nhóm và tên | Chỉ ghi 44 với nhóm và tên cũ, 45–50 với nhóm và tên mới. Phát lại riêng 44 từ DLQ vẫn giữ đúng ID, nhóm và giờ nhận. |
| Nhập fixture lớp chưa hỗ trợ hoặc raw sai version | Pipeline phân loại rõ sai version/schema, có dấu vết qua DLQ. Kết quả lab không ghi giả một class OCSF. |

Ticket 09 kiểm đường đọc trên ClickHouse 26.3 bằng fixture tổng hợp: phạm vi chặn theo epoch và mọi epoch, hai nhóm trong cùng khối INSERT, ranh giới mili giây, cursor trùng giờ, lọc giờ nhận và lần ghi kho cuối. Lab smoke đi hết từ KT-05 tới danh sách, trang sau, chi tiết và lần ghi kho cuối qua HTTPS. Ca ánh xạ và nguồn DLQ vẫn thuộc kiểm thử pipeline; đo tải R7 thuộc ticket 19.

## 7. Việc còn mở

Rà soát ngày 07/12/2026 theo 04.3 v0.7 và 04.2 v0.11. Số của từng dòng giữ cố định để dẫn, ví dụ "06.4 việc mở 2". Dòng đã giải quyết thì ghi **Đã chốt** kèm nguồn ngay trong dòng, không xoá dòng.

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Thời hạn lưu theo loại dữ liệu và gói.** View ghi đặt cứng `received_at + 7 DAY` cho mọi dòng. 04.3 mục 12.2 đề xuất telemetry 7 ngày (gói EPP) hoặc 30–90 ngày (gói EDR), kết quả quét 90 ngày; lịch sử quét nằm chung bảng `events` (9.4). Giữ như mẫu thì lịch sử quét mất sau 7 ngày. Đề xuất: tính `expires_at` theo class, luồng và gói. Chia partition theo (nhóm thời hạn, ngày) để ClickHouse xoá cả partition (`ttl_only_drop_parts`), thay vì viết lại part để xoá từng dòng. Thời hạn đặt được theo từng luồng. **Đã chốt** (người dùng, 19/12/2026, 04.3 v0.9) cho lab (Q16, Q27, Q36, Q51) theo luồng ở mục 4. Còn đo R6/R7, cách chia partition và TTL sản phẩm theo gói. **Đã đưa vào bản nháp, chưa chốt (20/12/2026, ticket 08):** thời hạn theo luồng nằm trong bảng `event_retention`, đặt lại được qua cấu hình triển khai (mục 4); lab chạy mặc định 7 và 90 ngày. **Đã đo (ticket 19, 20/12/2026):** với nội dung tổng hợp của `agent-sim` ở 100 Agent × 2 sự kiện/giây, `edr.events` chiếm 277 byte mỗi dòng sau nén ở cả ba bài thử tải (180.000 dòng, 47,6 MiB sau 15 phút). Ước tính tuyến tính cho 200 sự kiện/giây: khoảng 4,8 GB mỗi ngày, 33 GB với thời hạn 7 ngày, 431 GB với 90 ngày, chưa tính bản sao vật lý. Ổ của ClickHouse tăng khoảng 440 MiB trong cùng bài; phần nằm ngoài `edr.events` chưa phân tích. Còn đo với payload Agent thật và part đã gộp lâu ngày ([LLD 9.1 mục 6](09-01-xu-ly-su-kien.md)). **Cuối Phase 2 (ticket 20, 20/12/2026):** Lab dùng thời hạn Q16, Q27, Q36, Q51; `make lab-events` ca 9 kiểm qua HTTPS hạn 90 ngày của cảnh báo tại máy và lịch sử bảo vệ, 7 ngày của telemetry, tính từ giờ nhận đầu. Thời hạn theo gói EPP/EDR nằm ngoài Phase 2 (spec Phase 2, Out of Scope), chưa gắn phase. | 04.3, mục 9.4, 12.2 và 13 | Dev backend, Techlead | Trước khi bổ sung schema SCAN |
| 2 | **Dòng kết quả khớp luật trong `events`.** Detection engine ghi kết quả khớp vào `events` (04.3 mục 9.10 bước 12, mục 12.2). Schema mẫu chưa có chỗ cho loại dòng này. Cần: trường phân biệt nguồn (telemetry, cảnh báo tại máy, kết quả khớp); `event_id` ổn định cho dòng kết quả khớp, ví dụ hash của luật, phiên bản luật và `event_id` nguồn; loại các dòng này khỏi view luật, vì "luật trên kết quả khớp" là việc để sau; cấp quyền ghi cho Detection engine (mục 4 đang ghi chỉ Event sink ghi bảng đầu vào). **Cuối Phase 2 (ticket 20, 20/12/2026):** Chuyển Phase 3 (việc 3.1, 06.16; spec Phase 2, Out of Scope). **Đã chốt** (người dùng, 22/12/2026): không ghi kết quả khớp vào `events`. Kết quả nằm trong PostgreSQL của Detection engine, nên schema và quyền ghi ở mục 4 giữ nguyên ([06.16 mục 1.3](16-detection-engine-va-luat.md), ADR 0013). | 04.3, mục 9.10 và 12.2 | Dev backend | Trước khi viết 06.16 |
| 3 | **Tên máy trong sự kiện.** 04.3 mục 9.9 có cột "tên máy"; mục 9.12 cho tìm cảnh báo theo tên máy. `RawUplinkBatch` chỉ có `agent_id` và `group_id`, nên Event normalize không điền được cột này. Đề xuất: Gateway chụp hostname từ kết quả `OpenSession` vào envelope, cùng cách đã làm với nhóm. **Đã chốt** (người dùng, 19/12/2026, 04.3 v0.9, Q41) lấy từ hồ sơ khi Agent Management giữ chỗ lần đầu, đưa vào envelope và kho. | 04.3, mục 9.9 và 9.12 | Dev backend | Trước khi viết mã 2.2 |
| 4 | **`ingest_time` không phải lúc dòng đọc được.** `now64()` tính khi view chạy, còn dòng chỉ đọc được khi lần INSERT xong. Luật theo lịch đọc tới "hiện tại trừ vài giây" (04.3 mục 9.10 bước 8). Lần ghi chậm hơn khoảng lùi đó thì dòng hiện ra sau mốc và bị bỏ sót, không có lỗi nào báo. Ghi cho 06.16: khoảng lùi gắn với thời gian INSERT lớn nhất đo được, có metric và cảnh báo khi vượt. **Cuối Phase 2 (ticket 20, 20/12/2026):** Chuyển Phase 3 (06.16). **Đã chốt** (người dùng, 22/12/2026): bỏ khoảng lùi đoán trước. Luật đọc tới mốc đọc an toàn, lấy từ giờ bắt đầu của lần INSERT cũ nhất còn chạy, có metric và cảnh báo khi mốc chậm ([06.16 mục 4.1](16-detection-engine-va-luat.md)). | 04.3, mục 9.10 | Dev backend | Khi viết 06.16 |
| 5 | **Sự kiện gỡ cài đặt và cách bỏ trùng ở Agent Management.** Bảng ở mục 1 thiếu sự kiện gỡ cài đặt đi qua `agent.scan` (04.3 mục 9.7 bước 6–7, mục 12.1). 04.3 mục 9.4 bước 5 ghi Agent Management bỏ trùng theo `(agent_id, số thứ tự)`, tức theo cả lô. Đề xuất bỏ trùng theo `event_id` của từng bản ghi, để xử lý lại an toàn khi tiến trình dừng giữa chừng một lô. **Đã chốt** (người dùng, 19/12/2026, 04.3 v0.9) phạm vi 2B (Q42) và định danh từng bản ghi theo 04.3 mục 9.4. Bổ sung hợp đồng gỡ cài đặt và kiểm trạng thái hiện hành ở Phase 4. **Cuối Phase 2 (ticket 20, 20/12/2026):** Ba loại bản ghi SCAN đã triển khai (ticket 18) và kiểm qua HTTPS (ticket 20). Sự kiện gỡ cài đặt và cách bỏ trùng ở Agent Management chuyển Phase 4 (spec Phase 2, Out of Scope). **Đã chốt cho lần quét gần nhất** (người dùng, 25/12/2026, [LLD 9.3 mục 6.4](09-03-gui-xuong-agent.md#64-topic-và-hai-consumer)): so giờ nhận rồi số bản ghi với dòng đang có, không cần nhớ `event_id`. **Đã chốt cho tệp cách ly** (người dùng, 26/12/2026, [LLD 9.4 mục 5](09-04-ket-qua-bao-ve-tai-may.md#5-danh-sách-tệp-cách-ly)): cũng so vị trí, cho từng tệp. Còn mở: sự kiện gỡ (LLD Đợt 4 của Phase 4). **Đã chốt cho sự kiện gỡ** (người dùng, 26/12/2026, [LLD 9.7 mục 5.2](09-07-vong-doi-agent.md#52-agent-management-áp-tin-gỡ)): mỗi bản cài chỉ nhận tin gỡ đầu tiên. Việc này đóng. | 04.3, mục 9.4, 9.7 và 12.1 | Dev backend | Khi bổ sung schema SCAN |
| 6 | **Định danh phụ thuộc 06.1.** Công thức `event_id` ở mục 2 dùng số thứ tự theo lô và chưa có `stream_epoch`. Cập nhật theo kết quả của 06.1 việc mở 2 và 3. **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: `RawUplinkBatch.queue_epoch`, công thức và fixture ở mục 2, ca kiểm thử ở mục 6. Còn chờ 06.1 việc mở 2, 3 được chốt; nếu chốt khác thì sửa lại mục 2. **Đã chốt** (người dùng, 19/12/2026, 04.3 v0.9, Q2, Q4, Q10) dùng Agent, epoch, luồng và số bản ghi trước khi lọc. | [06.1, việc còn mở](01-giao-tiep-agent-server.md) | Dev backend | Sau khi chốt 06.1 việc mở 2, 3 |
| 7 | **Mã 06.4 đã được dẫn với nội dung khác.** 04.2 coi 06.4 là schema telemetry phía agent: agent "chuẩn hoá theo schema 06.4"; cách bật audit policy của Windows và giới hạn kích thước khi tính hash "chốt ở 06.4" (04.2 mục 8.1, 11). Tài liệu này là schema kho phía backend. Hỏi Techlead nên đặt mã gì, hoặc tách phần dùng chung với agent. | 04.2, mục 8.1 và 11 | Techlead | Trước khi review bản nháp |
| 8 | **Trường kiểu đăng nhập.** OCSF có sẵn `logon_type` và `logon_type_id` trong class Authentication. Kiểm ở v1.4.0 rồi dùng trường chuẩn thay cho `edr.logon_type`. **Đã chốt** (người dùng, 19/12/2026, 04.3 v0.9) ưu tiên trường chuẩn (Q43). Đã đối chiếu Authentication v1.4.0 và từ điển cho kiểu 3 ở mục 3. | [OCSF v1.4.0, Authentication](https://github.com/ocsf/ocsf-schema/blob/v1.4.0/events/iam/authentication.json) | Dev backend | Trước khi chốt fixture KT-05 |
| 9 | **Cấu hình topic.** Mục 1 mới ghi key của từng topic. Thêm bảng: số partition, thời hạn lưu theo thời gian và dung lượng, ACL theo service, tên DLQ. Dung lượng phải giữ đủ backlog khi ClickHouse dừng, theo số đo R6, R7 ([LLD 9.1, mục 4](09-01-xu-ly-su-kien.md)). **Đã chốt** (người dùng, 19/12/2026, 04.3 v0.9, Q23–Q24, Q44–Q45) quyền và thời hạn lab ở mục 1. **Đã đưa vào bản nháp, chưa chốt** tên DLQ, Kafka key DLQ (mục 3) và quyền đọc của công cụ đối soát khôi phục. Còn đo dung lượng, số partition và duyệt cơ chế xác thực. **Đã đưa vào bản nháp, chưa chốt (20/12/2026, ticket 06):** lab chạy `events.raw.dlq` giữ 7 ngày, nhận bản ghi tới 2 MiB, key và header theo mục 3; tên và key vẫn chờ chốt. **Đã đưa vào bản nháp, chưa chốt (20/12/2026, ticket 07):** đích phát lại `agent.events.raw` của `events.raw.dlq` và hai header `edr-replay-of`, `edr-replay-request-id` (mục 1 và 3); công cụ chưa có danh tính riêng trên bus (ticket 12). **Đã đưa vào bản nháp, chưa chốt (20/12/2026, ticket 08):** `events.norm.dlq` của Event sink cùng thời hạn, giới hạn và định dạng (mục 1, 3). **Đã đưa vào bản nháp, chưa chốt (20/12/2026, ticket 18):** `agent.scan` giữ 72 giờ, `agent.scan.dlq` giữ 7 ngày và cùng định dạng DLQ ở mục 3; mỗi topic có một partition trong lab. **Đã đưa vào bản nháp, chưa chốt (20/12/2026, ticket 12):** lab cấp danh tính và quyền theo mục 1 qua SCRAM-SHA-256 trên TLS. **Đã đo (ticket 19, 20/12/2026):** bài tải đều 3 phút (100 Agent × 2 sự kiện/giây, nội dung tổng hợp), dung lượng log theo `rpk cluster logdirs describe` cho một bản sao: `agent.events.raw` 110 byte và `events.norm` 833 byte mỗi sự kiện; `agent.status` khoảng 4 byte mỗi sự kiện ở nhịp `Status` 60 giây. Ước tính tuyến tính cho 200 sự kiện/giây: khoảng 0,68 GB mỗi giờ cho hai topic sự kiện, 49 GB với thời hạn 72 giờ, chưa tính số bản sao và phần cấp trước cho segment. Hai bài sự cố 5 phút (ngắt mạng 99 Agent, dừng ClickHouse) giữ đủ phần tồn 59.564 và 60.316 sự kiện, bắt kịp sau 25,1 và 10,5 giây ([LLD 9.1 mục 6](09-01-xu-ly-su-kien.md)). Số partition, thời hạn và dung lượng sản phẩm vẫn chờ số đo với payload Agent thật. **Cuối Phase 2 (ticket 20, 20/12/2026):** Tên DLQ, key DLQ và cấu hình topic đã triển khai theo bản nháp (ticket 06, 12) và qua thử tải 2B; vẫn chưa chốt. | 04.3, mục 12.1 | Dev backend | Trước khi viết mã 2.1 |
| 10 | **Ánh xạ ngoài Authentication.** **Đã đưa vào bản nháp, chưa chốt** các ánh xạ 2B ở mục 3, gồm tài khoản chạy tác vụ 4698. **Đã kiểm trong lab (ticket 17, 20/12/2026):** tiến trình (tạo/kết thúc), DLL, mạng, tệp, 7045, 4698 (có/thiếu Subject) và ALERT 2004 theo fixture mục 3. **Đã kiểm trong lab (ticket 18, 20/12/2026):** ba ánh xạ SCAN theo fixture tổng hợp ở mục 3, 6. Còn dữ liệu Agent sản phẩm. **Cuối Phase 2 (ticket 20, 20/12/2026):** Thêm kiểm cảnh báo tại máy và ba loại SCAN qua HTTPS và Web Console (`make lab-events` ca 9, ca Playwright mốc 2B). Vẫn chờ dữ liệu Agent sản phẩm. | Mục 3 và 6 | Techlead, dev backend | Trước việc 2.4 |
| 11 | **Các đường đọc ngoài Event Search.** Hợp đồng đọc ở mục 5 mới áp cho đường đọc đồng bộ của Event Search. Detection engine, tác vụ xuất dữ liệu và kết quả truy vấn lưu tạm 24 giờ ở Phase 3 cũng phải loại phạm vi chặn và dòng hết hạn, chọn lần ghi đầu trên mọi nhóm trước khi lọc nhóm. Kết quả đã lưu tạm phải bị loại khi phạm vi chặn mở rộng. **Cuối Phase 2 (ticket 20, 20/12/2026):** Chuyển Phase 3 (spec Phase 2, Out of Scope). **Đã chốt cho Detection engine** (người dùng, 22/12/2026): dùng chung `internal/eventread` với Event Search, gồm cả việc quét lại phần vừa gỡ chặn ([06.16 mục 4.6 và 9](16-detection-engine-va-luat.md)). Còn mở: tác vụ xuất dữ liệu và kết quả lưu tạm, thuộc LLD 9.9. **Đã chốt cho tác vụ xuất** (người dùng, 24/12/2026, [LLD 9.9 mục 8](09-09-tra-cuu-nang-cao.md)): đọc qua `internal/eventread` bằng danh tính `event-search`. Tệp đã lưu bị xoá khi phạm vi chặn mở rộng, so lúc tải ([LLD 9.9 mục 8.4](09-09-tra-cuu-nang-cao.md), ticket 34). | Mục 5 · 04.3, mục 9.9–9.10 | Dev backend | Trước việc 3.1 và 3.3 |
| 12 | **Đích phát lại của `events.norm.dlq`.** Bản ghi ở đây là sự kiện OCSF Event sink tách ra vì sai so với lược đồ kho (mục 3, ticket 08). Phát lại về `events.norm` chỉ đúng sau khi sửa ánh xạ sinh ra sự kiện sai, mà ánh xạ đó nằm ở Event normalize: phát lại bản đã chuẩn hoá sai sẽ vào lại DLQ. Hai hướng: (a) phát lại về `events.norm` sau khi sửa lược đồ đích, khi lỗi nằm ở kho; (b) lần theo toạ độ nguồn trong header về bản ghi `agent.events.raw` và phát lại qua Event normalize, khi lỗi nằm ở ánh xạ, trong hạn giữ 72 giờ của topic nguồn. Cần ACL ghi riêng cho đích được chọn. **Quyết định điều phối (20/12/2026):** Phase 2 chỉ có `stats` và `show` cho topic này; `replay` từ chối rõ ràng. | Mục 1, 3 · [LLD 9.1 mục 3.1](09-01-xu-ly-su-kien.md) | Techlead, dev backend | Trước Phase 7 |
| 13 | **Tách hai nguồn của Detection Finding 2004 trên trang Sự kiện.** Cảnh báo tại máy (luồng ALERT) và can thiệp Agent (`TamperEvent`, luồng SCAN) cùng ánh xạ vào 2004 (mục 3), mà `EventItem` của hợp đồng đọc chưa có luồng, nên bộ lọc theo loại chỉ có một mục “Phát hiện”; người dùng phân biệt hai nguồn trong JSON chi tiết (`edr.tamper_type`). Tách bộ lọc cần thêm luồng hoặc một khoá phân loại vào `EventItem`, API và Console. **Đề xuất của người viết, chưa chốt:** ở M1 giữ một mục lọc. Nhãn của 7002 trên Console là “Khắc phục tệp” vì class gồm cả cách ly, khôi phục và xoá. | Mục 3, 5 · [06.23 mục 3](23-danh-tinh-va-quan-tri.md) | Techlead, dev backend | Trước Phase 3 |
| 14 | **Kiểm kết quả chuẩn hoá theo schema OCSF v1.4.0.** Ticket 17 yêu cầu kiểm theo schema; test hiện so JSON trong kho với JSON mong đợi viết tay (`test/integration/testdata/event-types.json`), chưa đối chiếu tên trường, kiểu và trường bắt buộc với OCSF. Cần ghim schema 1.4.0 dạng JSON Schema (xuất từ ocsf-server) vào repo và một thư viện kiểm JSON Schema cho Go. Lượt sửa cuối Phase 2 (20/12/2026) chưa làm: máy chủ schema.ocsf.io không trả bản xuất trong 170 giây, và thêm phụ thuộc mới cần Techlead duyệt. | Mục 3 · ticket 17 | Techlead, dev backend | Trước Phase 3 |
| 15 | **Mật khẩu SCRAM đi qua tham số dòng lệnh khi cấp quyền bus.** Job `redpanda-config` chạy `deploy/compose/redpanda/provision.sh`; hàm `provision_user` gọi `rpk security user update` (lỗi thì `create`) với `--new-password "$2"`, nên mật khẩu của chín danh tính SCRAM ở mục 1, kể cả `edr_provision`, nằm trong argv. Khi job đang chạy, `ps` trên máy chạy Docker thấy argv của tiến trình trong container. Cách này trái quy ước repo đã ghi ở `deploy/clickhouse/migrate.sh` và job `event-store-migrate`: mật khẩu không đi qua tham số dòng lệnh để không lộ trong danh sách tiến trình. Hướng sửa: gọi Admin API `/v1/security/users` bằng `curl --data @-`, đưa thân JSON qua stdin, hoặc cách nhập mật khẩu không qua argv nếu `rpk` hỗ trợ. Cần thử trên lab cách dựng JSON khi mật khẩu có ký tự đặc biệt và xác thực Admin API sau khi job bật `admin_api_require_auth`. Nguồn: code review Phase 2 (20/12/2026), phát hiện B-J7; lượt sửa cuối Phase 2 để lại vì sửa sai làm hỏng bước cấp quyền ở lượt cuối. **Đề xuất của người viết, chưa chốt.** | Mục 1 (Triển khai lab) · ticket 12 | Techlead, dev backend | Trước Phase 3 |
