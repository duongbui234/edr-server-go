# LLD luồng 9.9 · Tra cứu nâng cao

**Trạng thái** Đã duyệt (người dùng, 24/12/2026). Cột tách riêng (mục 3), tìm và đếm bằng câu truy vấn (mục 4–6), truy vấn đã lưu (mục 7), xuất tệp (mục 8) đã có mã; phần dừng, huỷ và dọn tệp của mục 8, cây tiến trình (mục 9), giờ tạo tiến trình cha (mục 9.1) và số đo (mục 12) đã có mã. HLD cha là [04.3 mục 9.9](../03-kien-truc-backend.md). Phần đã có từ Phase 2 (bộ lọc, chi tiết sự kiện, Tình trạng thu thập) nằm ở [06.23 mục 3](23-danh-tinh-va-quan-tri.md) và không đổi. Hợp đồng đọc kho ở [06.4 mục 5](04-luoc-do-su-kien.md).

**Thay đổi 24/12/2026** Bản đầu, viết theo Q27–Q32 (người dùng, 24/12/2026) cho Đợt 5 của Phase 3. Sửa theo: tài liệu này. Chưa sửa theo: các tài liệu ở mục 14, chờ duyệt.

**Thay đổi 24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt LLD này, gồm cả bảy điểm Đ1–Đ7; Đ1 thay phần "quá 30 giây thì chỉ báo lỗi" của Q28. Dòng này giải quyết phần "chờ duyệt" của dòng trên. Sửa theo: Trạng thái, mục 1.1, 1.2, 5.2, việc mở 1; Q28 trong kế hoạch. Chưa sửa theo: các tài liệu còn lại ở mục 14, sửa ở ticket đầu của Đợt 5.

**Thay đổi 24/12/2026** Review độc lập trước khi viết mã (ticket 29), không đổi quyết định nào ở mục 1. (1) Tám cột mới phải có cả trong danh sách `carried` của câu quét, không thì luật phát hiện lỗi (mục 3). (2) Đếm chỉ bỏ trùng các sự kiện có dòng khớp; bản trước bỏ trùng mọi sự kiện nên đếm khoảng dài luôn quá hạn (mục 6). (3) Phân trang theo giờ nhận áp lại cả cận khoá của lô, không thì mất sự kiện (mục 5.1). (4) Huỷ câu khi hết giờ bằng `max_execution_time` gửi theo từng câu; đóng kết nối không dừng được câu qua HTTPS. Đóng việc mở 3 (mục 5.2). (5) Cursor là khoá cuối đã xử lý xong, để **Tìm tiếp** không lặp (mục 5.2, 5.3). (6) Ghép ô lọc vào câu thì đóng ngoặc phần của người dùng; bấm một nhóm thì lọc đúng giá trị, không ghép chữ (mục 4, 6). (7) Trần 4 MiB của phản hồi kho (mục 6, 8.3). (8) Worker xuất: gia hạn theo từng mảnh, `started_at`, đếm lần nhận lại, lỗi vĩnh viễn, `EXPORT_STALE`, hạn ghi khi tải, mốc dữ liệu theo đồng hồ kho, giới hạn khi gửi đồng thời (mục 8). (9) Sự kiện không gắn tiến trình, tầng quá 1.000 ứng viên (mục 9). (10) Trần thân yêu cầu; thiếu PostgreSQL thì truy vấn đã lưu và xuất tệp trả 503 (mục 10). Sửa theo: mục 3, 4, 5, 6, 7, 8, 9, 10, 13, 16, 17 và các tài liệu ở mục 14 trừ 06.1 cùng `lab/mtls/uplink.proto`. Chưa sửa theo: hai tài liệu đó, sửa cùng mã ở ticket 36.

**Thay đổi 24/12/2026** Ticket 32 (truy vấn đã lưu), không đổi quyết định nào ở mục 1; ba điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 5. (1) `SaveQuery` trả `SaveQueryResponse { saved }` thay cho `SavedQuery`: quy tắc `RPC_RESPONSE_STANDARD_NAME` của `buf lint`. (2) `DELETE` gửi số bản ở `?version=`. (3) Danh sách quá 3,5 MiB chữ thì cắt phần truy vấn của người khác và báo `truncated`, để không vượt trần 4 MiB của một message gRPC. Sửa theo: mục 7, 10; 06.23 mục 3; 04.3 mục 9.9.

**Thay đổi 24/12/2026** Ticket 33 (xuất tệp chạy nền), không đổi quyết định nào ở mục 1; SQL của mục 8.2 đã chạy trên PostgreSQL 16.16 trước khi viết mã; bốn điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 5. (1) `CreateExport` trả `CreateExportResponse { job }` thay cho `ExportJob`, cùng lý do với dòng ticket 32. (2) Tải một việc chưa xong hay đã hỏng trả 409 `EXPORT_NOT_READY`. (3) Giờ trong tệp CSV luôn đủ ba chữ số mili giây, để so được cả theo chữ. (4) Bảng đếm và nhóm của bảng đếm không có nút **Xuất**. Sửa theo: mục 8.3, 8.4, 10, 17; 06.1, 06.11, 06.23, 06.4 việc mở 11. Chưa sửa theo: huỷ, hết hạn, trần dung lượng và các lỗi còn lại của mục 8.4 (ticket 34); dòng Hiện trạng của 04.3 mục 8.1 và 11.5 (ticket 37).

**Thay đổi 24/12/2026** Ticket 34 (huỷ, hết hạn và dừng an toàn), không đổi quyết định nào ở mục 1; năm điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 5. (1) `CancelExport` trả `CancelExportResponse { job }`, cùng lý do với dòng ticket 32. (2) Trần tổng tệp kiểm cả lúc ghi mảnh, không chỉ lúc nhận việc: lúc tạo chưa biết cỡ tệp, nên chỉ kiểm lúc đó thì trần không giữ được; việc không còn chỗ thì `failed`, `EXPORT_STORAGE_FULL`. (3) Việc đang chờ thử lại có `claimed_until` mà không có `claim_id`; ràng buộc của bảng đổi theo (migration `00005` chưa lên `main`). (4) Phạm vi nhóm hiện tại không bao trùm lúc tạo thì tải trả 403 `EXPORT_SCOPE_CHANGED`, tệp giữ lại; danh sách ghi mã đó vào `reason` của việc `done`, vì trang tải bằng đường dẫn thường không đọc được lỗi. (5) Lúc tải chỉ coi là chặn thêm khi có số thứ tự không nằm trong khoảng chặn lúc dựng tệp; thu hẹp hay gỡ bớt vẫn tải được. Sửa theo: mục 8.2, 8.4, 10, 17; 06.23, 06.4 việc mở 11, 04.3 mục 9.9. Chưa sửa theo: không.

**Thay đổi 24/12/2026** Ticket 35 (cây tiến trình), không đổi quyết định nào ở mục 1; năm điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 5. (1) Thêm loại liên kết `NOT_SEARCHED`: cha chưa tìm vì quá 10 tầng hay hết giờ, khác với `MISSING` là đã tìm mà không thấy. (2) Tiến trình của sự kiện không có sự kiện khởi chạy thì chỉ tìm con khởi chạy từ giờ của sự kiện đang xem, vì không biết nó ra đời lúc nào. (3) Đọc thêm một tầng dưới tầng con thứ ba để biết còn con chưa hiện. (4) Sự kiện mẫu của cảnh báo chỉ có liên kết cây ở sự kiện loại tiến trình (danh sách chỉ biết loại); loại khác mở từ trang chi tiết. (5) Lượt xem không trả được cây (không thấy, `EVENT_NO_PROCESS`) vẫn ghi kiểm toán, kết quả `failure`. Sửa theo: mục 9.2, 9.3, 10, 11; 06.23 mục 3; 04.3 mục 9.9, 9.12; 06.16 mục 13. Chưa sửa theo: không.

**Thay đổi 24/12/2026** Ticket 36 (giờ tạo của tiến trình cha), không đổi quyết định nào ở mục 1; ba điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 5. (1) Con ghi giờ tạo của cha mà không có lần khởi chạy nào khớp đúng giờ đó thì ghi "thiếu", không đoán sang lần khởi chạy cũ hơn: nó chắc chắn là tiến trình khác. (2) Lần khởi chạy của cha không ghi giờ tạo của chính nó thì không loại được, vẫn nối là suy đoán. (3) Tiến trình đang xem không có sự kiện khởi chạy thì bỏ con ghi cha ra đời sau giờ của sự kiện đang xem. Sửa theo: Trạng thái, mục 9.2; 06.1, 06.4 mẫu đối chiếu 2B, 04.3 mục 9.9, `lab/mtls/uplink.proto`. Chưa sửa theo: không.

**Thay đổi 24/12/2026** Ticket 37 (nghiệm thu Đợt 5), không đổi quyết định nào ở mục 1; sửa theo code review cả đợt và số đo. Các điểm người viết chốt, chờ người dùng xem ở PR Đợt 5. (1) Đếm: sau khi kho hết bộ nhớ, chỉ thử lát dài gấp đôi sau tám lát đạt liền nhau; trước đó cứ một câu đạt là một câu hỏng và đếm mọi sự kiện của 24 giờ quá hạn. (2) Cây: câu chọn ứng viên gộp bản gửi lại; thêm lượt đọc giờ kết thúc cho các nút cha. (3) `EventCounts` thêm `from`, `to`; bấm một nhóm thì tìm đúng khoảng đã đếm. (4) Đã làm các số đo của mục 12. (5) Việc xuất: lượt dọn chạy riêng, không chờ việc đang xuất; việc không đọc lại được nhóm hay khoảng chặn thì hỏng ngay. Sửa theo: Trạng thái, mục 3, 6, 9.2, 10, 12, 16; 06.23 mục 3; 04.3 mục 8.1, 9.9, 11.5. Chưa sửa theo: không.

**Thay đổi 25/12/2026** Theo [LLD 9.3 mục 23.4](09-03-gui-xuong-agent.md#234-lọc-theo-nhóm-cha) đã duyệt (người dùng, 25/12/2026); chưa có mã, làm ở ticket 23 của Phase 4. (1) Tìm, đếm và xuất tệp nhận thêm `group_id` để lọc theo nhóm Máy, gồm cả nhóm con; trang Sự kiện có thêm ô chọn nhóm. Sửa theo: mục 5.3, 5.4 (mới), 10, 11. (2) Việc xuất nhớ nhóm đã chọn ở cột `filter_group_id`. Sửa theo: mục 8.2, 11. Chưa sửa theo: khối Protobuf ở mục 10 và ở 06.23 mục 3, cùng OpenAPI nháp, đổi cùng mã.

**Thay đổi 26/12/2026** Ticket 23 của Phase 4, phía server, không đổi quyết định nào; hai điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 2. (1) Event Search đòi nhóm đã chọn và danh sách đã bung đi cùng nhau, thiếu một thì `INVALID_ARGUMENT`; chỉ nhóm gốc được đi không kèm danh sách. Nhờ vậy một lỗi ở bên gọi không thành "không lọc". (2) Dấu vân tay của cursor chỉ thêm nhóm khi có lọc, nên cursor cấp trước lúc nâng cấp vẫn dùng được. Khối Protobuf ở 06.23 đã đổi cùng nền của Đợt 2, nên dòng này giải quyết phần đó ở "Chưa sửa theo" của dòng trên. Sửa theo: mục 5.4, 8.2, 10. Chưa sửa theo: phần trang ở mục 11 và OpenAPI nháp.

**Thay đổi 26/12/2026** Đợt 2 của Phase 4 đã có mã (ticket 14–24), không đổi thiết kế. (1) Trang Sự kiện có ô chọn nhóm và trang Tệp xuất ghi nhóm đã lọc; OpenAPI nháp đã có `group_id`. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên. (2) Điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 2: đang lọc nhóm mà bấm **Lưu** hoặc **Tạo luật** thì trang nói rõ bộ lọc nhóm không đi theo. Sửa theo: mục 11. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Theo [LLD 9.4 mục 8.2](09-04-ket-qua-bao-ve-tai-may.md#82-chuẩn-hoá-sang-ocsf) đã duyệt (người dùng, 26/12/2026). (1) Lần chạy bị chặn ứng dụng từ chối hiện trong cây với dấu `blocked`, không bao giờ thành cha và không tìm con; câu SQL của mỗi tầng đọc thêm `status_id`. Một điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 3: (2) lần bị chặn còn là bằng chứng PID đã đổi chủ, nên không đoán ngược qua nó tới một tiến trình cũ hơn cùng PID. Sửa theo: mục 9.2, 9.3, 10, 13. Chưa sửa theo: không có.

**Thay đổi 27/12/2026** **Đã chốt** (người dùng, 27/12/2026), giữ nguyên như mã đang chạy: mọi điểm ở các dòng trên còn ghi "chờ người dùng xem". (1) Đợt 5 của Phase 3: các điểm của sáu dòng ticket 32–37 (24/12/2026). (2) Đợt 2 của Phase 4: hai điểm của dòng ticket 23, và điểm (2) của dòng ticket 14–24 về **Lưu** và **Tạo luật** khi đang lọc nhóm. (3) Đợt 3 của Phase 4: điểm (2) của dòng theo LLD 9.4, không đoán ngược qua lần chạy bị chặn. Dòng này giải quyết phần "chờ người dùng xem" của các dòng đó. Sửa theo: tài liệu này. Chưa sửa theo: không có.

## 1. Mục tiêu và ranh giới

SOC Analyst đang xem một cảnh báo cần trả lời ba câu: chuyện này còn xảy ra ở đâu, bao nhiêu lần, và tiến trình nào gọi tiến trình nào. LLD này thêm bốn thứ vào Event Search:

| Phần | Người dùng làm được gì | Mục |
| --- | --- | --- |
| Tìm và đếm bằng pipe | Gõ `process.cmd_line="*urlcache*"`, hoặc thêm `\| stats count by device.hostname` | 4–6 |
| Truy vấn đã lưu | Lưu câu hay dùng, chia sẻ cho cả đội | 7 |
| Xuất tệp | Lấy tới 100.000 sự kiện ra CSV hoặc JSON | 8 |
| Cây tiến trình | Từ một sự kiện, thấy tiến trình cha và con của nó | 9 |

Không có container, topic hay kho mới. Ngoài phạm vi: sắp xếp theo cột, chọn cột, biểu đồ (Q27); truy vấn tìm chạy nền (Q28); tìm từ khoá trần trên mọi trường ([06.16 mục 3.3](16-detection-engine-va-luat.md)).

### 1.1 Đã chốt

**Đã chốt** (người dùng, 24/12/2026).

| Q | Quyết định |
| --- | --- |
| 27 | Trang Sự kiện dùng đúng cú pháp của luật, thêm `stats count by <trường>`. Câu lọc có nút **Tạo luật** |
| 28 | Giữ giới hạn 30 ngày và 30 giây; quá 30 ngày thì báo thu hẹp, quá 30 giây thì theo Đ1. Không chạy truy vấn nền |
| 29 | Xuất CSV và JSON chạy nền, tệp giữ 24 giờ, tối đa 100.000 sự kiện, có kiểm toán |
| 30 | Truy vấn đã lưu là của riêng từng người, chia sẻ được cho cả đội. Read-only tra và chạy được truy vấn chia sẻ, không lưu và không xuất |
| 31 | Cây tiến trình trong một Máy, lên tối đa 10 tầng cha, xuống 3 tầng con, tối đa 200 nút. Chỗ thiếu ghi rõ là thiếu |
| 32 | Hợp đồng Agent thêm trường tuỳ chọn "giờ tạo của tiến trình cha". Thiếu thì suy theo PID và giờ, đánh dấu "suy đoán" |

### 1.2 Các điểm duyệt cùng LLD

**Đã chốt** (người dùng, 24/12/2026) cả bảy điểm, vốn là đề xuất của người viết.

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ1 | Tìm quá 30 giây thì trả phần đã thấy, ghi "Mới tìm tới 14:20" và nút **Tìm tiếp** (mục 5.2). Khác Q28 ở chỗ không vứt phần đã tìm | Đúng Q28: chỉ báo lỗi và yêu cầu thu hẹp |
| Đ2 | Tách tám trường hay tìm thành cột riêng trong kho (mục 3). Tìm 24 giờ từ 12 giây còn 0,25 giây, kho lớn thêm 7% | Tìm dòng lệnh quá khoảng 2 ngày thì hết 30 giây |
| Đ3 | `stats` chỉ đếm theo giờ phát sinh, không theo giờ nhận (mục 6) | Mỗi lát phải tìm bản sao ở lát khác, chậm hơn nhiều |
| Đ4 | Quá 100.000 sự kiện thì từ chối xuất, không cắt bớt, như xuất kiểm toán | Tệp bị cắt trông như đủ |
| Đ5 | Tệp xuất nằm trong PostgreSQL của Event Search; Event Search gọi thẳng Agent Management lấy phạm vi bị chặn khi xuất (mục 8) | Cần ổ đĩa chung hoặc kho tệp mới |
| Đ6 | Tệp JSON là JSON Lines: mỗi dòng một sự kiện (mục 8.3) | Một mảng JSON lớn, phần lớn công cụ phải nạp cả tệp mới đọc được |
| Đ7 | Truy vấn chia sẻ do chủ hoặc Administrator sửa, xoá (mục 7) | Ai trong đội cũng sửa được truy vấn của người khác |

## 2. Ví dụ xuyên suốt

Cảnh báo `certutil -urlcache` trên KT-05 lúc 14:32. Người trực:

```text
1. Bấm "Cây tiến trình" ở sự kiện      excel.exe → cmd.exe → certutil.exe → thấy tệp Excel là đầu mối
2. Tìm ở mọi Máy trong 7 ngày          process.cmd_line="*urlcache*"
3. Đếm theo Máy                        process.cmd_line="*urlcache*" | stats count by device.hostname
4. Lưu thành "Tải bằng certutil"       chia sẻ cho cả đội
5. Xuất CSV                            gửi kèm báo cáo sự cố
6. Bấm "Tạo luật"                      mở form luật với câu lọc đã điền sẵn
```

## 3. Cột tách riêng trong kho

Hiện chỉ vài trường có cột; `process.cmd_line` và phần lớn trường khác nằm trong cột `raw` dạng JSON. Tìm một dòng lệnh vì vậy phải đọc và phân tích JSON của mọi sự kiện. Đo trên một ngày dữ liệu (17,28 triệu sự kiện, tương đương 200 sự kiện mỗi giây, tài khoản `edr_event_search`):

| Khoảng | Đọc JSON | Đọc cột riêng |
| --- | --- | --- |
| 1 giờ | 0,63 giây | – |
| 6 giờ | 2,98 giây | – |
| 24 giờ | 12,1 giây | 0,25 giây |
| 7 ngày (ước tính) | khoảng 84 giây, quá hạn 30 giây | khoảng 2 giây |

Migration `00003_cot_tim_kiem.sql` thêm tám cột vào `events`:

```sql
-- Cột MATERIALIZED: kho tự tính từ raw lúc ghi, nên events_raw, view, VRL và
-- Event sink không đổi. Biểu thức giống hệt cách internal/pipe đọc JSON, kể cả
-- NULL khi trường vắng mặt: "không có trường" và "trường rỗng" là hai kết quả
-- khác nhau của phép so (06.16 mục 3.3), nên cột phải là Nullable.
-- Dữ liệu ghi trước migration không có cột; kho tính lại từ raw khi đọc, chậm
-- như hiện nay và không phải chạy lại gì. Sau 7 ngày thì telemetry nào cũng có cột.
ALTER TABLE edr.events
  ADD COLUMN IF NOT EXISTS process_name Nullable(String) MATERIALIZED JSONExtract(raw, 'process', 'name', 'Nullable(String)'),              -- process.name
  ADD COLUMN IF NOT EXISTS process_cmd_line Nullable(String) MATERIALIZED JSONExtract(raw, 'process', 'cmd_line', 'Nullable(String)'),      -- process.cmd_line
  ADD COLUMN IF NOT EXISTS process_file_path Nullable(String) MATERIALIZED JSONExtract(raw, 'process', 'file', 'path', 'Nullable(String)'), -- process.file.path
  ADD COLUMN IF NOT EXISTS file_path Nullable(String) MATERIALIZED JSONExtract(raw, 'file', 'path', 'Nullable(String)'),                    -- file.path
  ADD COLUMN IF NOT EXISTS dst_ip Nullable(IPv6) MATERIALIZED toIPv6OrNull(JSONExtractString(raw, 'dst_endpoint', 'ip')),                   -- dst_endpoint.ip; IPv4 thành ::ffff:a.b.c.d như src_ip
  ADD COLUMN IF NOT EXISTS process_pid Nullable(Int64) MATERIALIZED JSONExtract(raw, 'process', 'pid', 'Nullable(Int64)'),                  -- process.pid, cho cây tiến trình
  ADD COLUMN IF NOT EXISTS parent_pid Nullable(Int64) MATERIALIZED JSONExtract(raw, 'process', 'parent_process', 'pid', 'Nullable(Int64)'), -- process.parent_process.pid, cho cây tiến trình
  ADD COLUMN IF NOT EXISTS actor_pid Nullable(Int64) MATERIALIZED JSONExtract(raw, 'actor', 'process', 'pid', 'Nullable(Int64)');           -- actor.process.pid
```

- **Chi phí** đo trên 1 triệu sự kiện: kho lớn thêm 7,0% (376,8 so với 352,2 MiB), mỗi sự kiện tốn thêm khoảng 4 micro giây lúc ghi. Trên 240.000 dòng, bốn cột đã so (`process_name`, `process_cmd_line`, `process_pid`, `dst_ip`) không lệch dòng nào so với đọc từ JSON.
- **Đo lại khi viết mã** (ticket 29, 24/12/2026; 17,28 triệu sự kiện khởi chạy tiến trình trong 24 giờ, dòng lệnh gần như không trùng nhau, tài khoản `edr_event_search`): tìm một chuỗi trong dòng lệnh mất 0,34–0,51 giây trên cột, 3,2 giây khi đọc JSON; ghi thêm khoảng 2 micro giây mỗi sự kiện. Dung lượng tăng 22% (3,06 so với khoảng 2,5 GiB), trong đó `process_cmd_line` chiếm 438 trên 564 MiB của tám cột: mức tăng phụ thuộc dòng lệnh lặp lại nhiều hay ít, nên khi tính đĩa lấy 7–22%.
- **Đo lại qua API khi nghiệm thu** (ticket 37, 24/12/2026; cùng cỡ dữ liệu, đường `POST /events/search` của lab, ba lượt mỗi ca): tìm chuỗi trong `process.cmd_line` (cột) mất 0,05 giây cho 1 giờ, 0,17 giây cho 6 giờ, 0,43–0,45 giây cho 24 giờ; tìm theo `process.user.name` (đọc JSON) mất 0,15–0,18, 0,77–0,88 và 2,9–3,3 giây. Nhân lên 7 ngày: khoảng 3 giây trên cột và 22 giây trên JSON, sát hạn 30 giây.
- **JSON hỏng không làm lỗi lần ghi.** `JSONExtract` trả NULL khi không đọc được; đã thử với JSON cụt và sai kiểu qua đúng đường `events_raw`.
- `internal/pipe` đổi tám trường này từ đọc JSON sang đọc cột. Luật phát hiện dùng chung nên cũng nhanh lên, kết quả không đổi.
- `eligible` trong `internal/eventread` dùng `SELECT e.*`, mà `*` không gồm cột MATERIALIZED. Phải ghi thêm tên tám cột ở đó; thiếu thì câu lỗi `UNKNOWN_IDENTIFIER`.
- Cũng phải thêm tám cột vào danh sách `carried` của câu quét (`internal/eventread/scan.go`): câu quét áp lại điều kiện và trường gộp trên bảng tạm `chosen`, chỉ có các cột của `carried`. Thiếu thì mọi lượt quét có luật dùng một trong tám trường lỗi, và các luật lọc chạy chung lô nên cả lô không quét được.
- Câu mô tả kết quả của `internal/eventread` đặt bí danh cho các đối tượng tìm được. Bí danh `file_path` cũ trùng tên cột mới, và trong cùng một `SELECT` bí danh che cột: luật gộp theo `file.path` gộp nhầm theo đường dẫn tiến trình, không có lỗi nào báo (test ticket 29 bắt được). Mọi bí danh đối tượng nay mang tiền tố `obs_`; thêm cột sau này phải tránh trùng tên với bí danh.
- Chọn tám trường này vì chúng là thứ người trực hay tìm, hoặc cây tiến trình cần. Trường khác vẫn tìm được, chậm hơn. Thêm cột sau này là một migration cùng kiểu.

## 4. Câu truy vấn trên trang Sự kiện

Văn phạm là phần pipe của luật (06.16 mục 3.3), cùng gói `internal/pipe`. Khác luật ở phần sau điều kiện:

| Dạng | Trang Sự kiện | Luật |
| --- | --- | --- |
| Chỉ điều kiện | Danh sách sự kiện | Luật lọc |
| `… \| stats count by <trường>` | Bảng đếm | Từ chối: luật đếm phải có ngưỡng |
| `… \| stats count by <trường> \| where count > N` | Bảng đếm, chỉ nhóm đạt ngưỡng. N tới 1.000.000.000 | Luật đếm, N tới 500 |
| Để trống | Mọi sự kiện trong khoảng | Từ chối |

- Tối đa 8.192 ký tự và 64 điều kiện, bằng luật.
- Khoảng giờ, bản cài và loại sự kiện vẫn chọn bằng ô riêng; server nối điều kiện SQL của chúng với điều kiện của câu bằng `AND`, không ghép chữ vào câu.
- Chỗ phải ghép thành một câu chữ (lưu truy vấn, **Tạo luật**) thì phần điều kiện của người dùng luôn nằm trong ngoặc: `(A OR B) edr.agent_id=X`. Không có ngoặc thì câu thành `A OR (B AND X)` và trả cả sự kiện của Máy khác. Trần 8.192 ký tự, 64 điều kiện và độ sâu ngoặc áp cho câu sau khi ghép.
- Câu sai trả 400 `EVENT_QUERY_INVALID` kèm vị trí và lý do, Console chỉ đúng chỗ như form luật.
- **Tạo luật** mở form tạo luật với câu đã điền. Chỉ hiện với người có `rules.write`. Câu có `stats` mà chưa có `where` thì form báo thiếu ngưỡng; chưa có gì được lưu ở bước này.

## 5. Tìm

### 5.1 Hai câu cho mỗi lát

Đường đọc hiện nay chạy điều kiện hai lần trên cả khoảng: một lần tìm mép trang, một lần chọn lần ghi đầu. Với câu hiếm khớp, nó tốn gấp đôi. Đường mới đọc **theo lát từ mới tới cũ**, mỗi lát hai câu:

```sql
-- Câu 1: khoá của tối đa 1.000 dòng khớp mới nhất trong lát. Chỉ đọc cột mà điều
-- kiện cần. eligible là phần mở đầu của internal/eventread: bỏ phạm vi bị chặn, bỏ
-- dòng hết hạn. {dieu_kien} do internal/pipe dịch, giá trị luôn là tham số.
SELECT event_id, toUnixTimestamp64Milli(time) AS time_ms, toUnixTimestamp64Milli(received_at) AS received_ms
FROM eligible
WHERE ({all_groups:Bool} OR group_id IN {groups:Array(UUID)})
  AND time >= {from:DateTime64(3, 'UTC')} AND time < {to:DateTime64(3, 'UTC')} -- Lát. Theo giờ nhận thì thay bằng received_at.
  AND {dieu_kien}
ORDER BY time DESC, event_id DESC
LIMIT 1000
```

Câu 2 chọn lần ghi đầu của các khoá đó như `pickedSQL` hiện có: tìm theo đúng giờ phát sinh và ID, trên mọi nhóm. Điều kiện được tính trên từng dòng ngay trong `argMin` (như câu đếm ở mục 6), rồi trên bản thắng **áp lại** nhóm, lát, điều kiện và **cả hai cận khoá của lô**: nhỏ hơn mốc đã đọc trước đó, không nhỏ hơn khoá cuối của lô này, theo cột giờ đang sắp. Chỉ áp lát thì khi lọc theo giờ nhận, một bản thắng có `received_at` thấp hơn lô được trả sớm, cursor nhảy qua các sự kiện chưa đọc và chúng mất. Theo giờ nhận thì câu 1 và câu 2 cùng sắp theo `received_at`.

Kết quả đúng như đọc cả khoảng một lần. Lần ghi đầu của một sự kiện cũng là một dòng trong kho, nên nếu nó khớp thì câu 1 đã thấy nó. Bản sao khớp mà lần ghi đầu không khớp thì câu 2 loại. Câu 1 trả đủ 1.000 dòng thì lát chưa hết; lượt sau đọc tiếp từ khoá cuối.

**Độ dài lát** bắt đầu ở 1 giờ. Lát xong dưới 1 giây thì lát sau dài gấp bốn; quá 5 giây thì ngắn một nửa, ngắn nhất 10 phút. Câu khớp nhiều vì vậy đầy trang ngay ở lát đầu, câu hiếm khớp đi nhanh qua cả khoảng.

### 5.2 Hết giờ

Một lượt tìm có 30 giây, gồm cả ghi kiểm toán. Quá 20 giây thì không mở lát mới; lát đang chạy bị huỷ ở giây 27.

**Đã chốt** (Đ1). Lượt tìm trả những gì đã thấy, `complete = false` và `searched_to` là đầu lát cuối đã đọc xong. Trang ghi "Mới tìm tới 14:20 ngày 22/12. Chưa tìm phần cũ hơn." cạnh nút **Tìm tiếp**; nút gửi `next_cursor` để đi tiếp từ đó. Không lát nào xong thì trả 503 `EVENT_QUERY_TIMEOUT` như hiện nay, kèm gợi ý thu hẹp khoảng giờ hoặc thêm loại sự kiện.

Trang phải luôn phân biệt "không có sự kiện nào" với "chưa tìm hết". Danh sách rỗng mà `complete = false` không được hiện chữ "Không có sự kiện".

Huỷ lát **không** dựa vào việc đóng kết nối: qua HTTPS, ClickHouse không thấy client Go đã bỏ câu (mục 17). Hồ sơ `edr_event_search` cho tài khoản chỉ đọc đổi riêng `max_execution_time` nhưng không quá 30 (`<constraints>` với `<changeable_in_readonly/>`), và mỗi câu gửi kèm số giây còn lại của lượt. Kho tự dừng câu quá hạn bằng mã 159.

### 5.3 Phân trang và giới hạn

- Cỡ trang mặc định 50, tối đa 200. `next_cursor` giữ khoảng giờ đã chốt ở trang đầu, **khoá cuối đã xử lý xong**, và dấu vân tay của câu cùng các ô lọc; dùng cursor với câu khác thì trả 400. Khi lọc theo nhóm Máy (mục 5.4), dấu vân tay tính **nhóm đã chọn**, không tính danh sách đã bung. Khoá là (giờ, ID) của dòng cuối đã qua câu 2; khi dừng ở đầu một lát thì chỉ có giờ, không có ID. `searched_to` là giờ của khoá đó, nên **Tìm tiếp** không đọc lại phần đã trả.
- Mỗi người 2 lượt, cả instance 8 lượt cùng lúc, chung với đường đọc hiện có.
- Trang Sự kiện dùng tuyến mới cho cả khi không gõ câu nào. `GET /events` giữ nguyên.

### 5.4 Lọc theo nhóm Máy

**Đã chốt** (người dùng, 25/12/2026, [LLD 9.3 mục 23.4](09-03-gui-xuong-agent.md#234-lọc-theo-nhóm-cha)). Phía server đã có mã (ticket 23 của Phase 4).

Trước Đợt 2 của Phase 4, trang Sự kiện chỉ có phạm vi nhóm của người xem, chưa có ô chọn nhóm. Ô mới lọc theo **nhóm lúc nhận**: chọn một nhóm là chọn nhóm đó và mọi nhóm bên dưới, trong phạm vi của người xem, gồm cả nhóm con đã xoá trong 460 ngày gần nhất.

- API Gateway gọi `ResolveGroupFilter` của Agent Management rồi gửi danh sách ID cùng nhóm đã chọn. Không gọi được thì trả 503, không đoán và không trả kết quả thiếu.
- Event Search giao danh sách đó với phạm vi của người xem, rồi dùng kết quả làm phạm vi đọc. Phần giao rỗng thì trả rỗng. Có nhóm đã chọn mà thiếu danh sách, hoặc ngược lại, thì từ chối; chỉ nhóm gốc được đi không kèm danh sách. Các câu ClickHouse ở mục 5.1 và 6 giữ nguyên. Áp cho danh sách, đếm và xuất tệp.
- Chọn nhóm gốc là không lọc theo nhóm, nên câu đọc giống hệt lúc không lọc. Đo ngày 26/12/2026 trên 300.000 sự kiện của 24 giờ, máy phát triển đang chạy việc khác, trung vị 7 lượt của trang đầu: không lọc 200 ms, nhóm gốc 200 ms, một nhóm 126 ms, danh sách 2.000 nhóm 116 ms.
- Mỗi trang kết quả bung lại cây một lần. Cây đổi giữa hai trang thì **Tải thêm** vẫn chạy, trang sau theo cây mới.
- Event Search nâng cấp **trước** API Gateway và lùi bản **sau** nó. Bản cũ bỏ qua danh sách nhóm và trả sự kiện của mọi nhóm trong phạm vi mà không báo gì.

## 6. Đếm

`stats count by <trường>` đếm số **sự kiện khác nhau** của mỗi giá trị, theo giờ phát sinh (Đ3). Đọc theo lát như mục 5, mỗi lát một câu, rồi Event Search cộng các lát lại. Câu chỉ bỏ trùng các sự kiện có ít nhất một dòng khớp: bỏ trùng mọi sự kiện của khoảng thì đếm 7 ngày ở 200 sự kiện mỗi giây mất khoảng 58 giây, luôn quá hạn:

```sql
-- Điều kiện và giá trị nhóm tính trên từng dòng, nên argMin chỉ giữ ba giá trị ngắn
-- thay vì cả JSON. Bản sao của một sự kiện có cùng giờ phát sinh nên luôn nằm cùng
-- lát; nhờ vậy cộng các lát không đếm hai lần.
, cand AS (
  -- Sự kiện có ít nhất một dòng khớp. Bản thắng nếu khớp cũng là một dòng khớp,
  -- nên lọc trước không bỏ sót sự kiện nào.
  SELECT event_id, time FROM eligible
  WHERE ({all_groups:Bool} OR group_id IN {groups:Array(UUID)})
    AND time >= {from:DateTime64(3, 'UTC')} AND time < {to:DateTime64(3, 'UTC')}
    AND {dieu_kien}
), first_write AS (
  SELECT argMin(tuple({dieu_kien}, {truong}, group_id), tuple(received_at, ingest_time, ingest_attempt_id)) AS w
  FROM eligible
  WHERE time IN (SELECT time FROM cand) AND event_id IN (SELECT event_id FROM cand)
  GROUP BY event_id
)
SELECT w.2 AS value, count() AS n -- value NULL: sự kiện khớp mà không có trường này.
FROM first_write
WHERE w.1 AND ({all_groups:Bool} OR w.3 IN {groups:Array(UUID)})
GROUP BY value
ORDER BY n DESC, value
LIMIT 20001
```

- Lát bắt đầu ở 10 phút, dài gấp đôi khi xong dưới 0,5 giây, ngắn một nửa khi quá bộ nhớ, từ 1 phút tới 6 giờ. Sau khi quá bộ nhớ, chỉ thử dài gấp đôi sau tám lát đạt liền nhau: thử lại ngay thì cứ một câu đạt là một câu hỏng.
- **Đo lại qua API khi nghiệm thu** (ticket 37, 24/12/2026; 17,28 triệu sự kiện trong 24 giờ, `stats count by process.name`): 10 phút mất 0,11–0,15 giây, 1 giờ 0,83–0,96 giây, 24 giờ 17,3–17,8 giây. Câu đếm chạy thật dùng gần hết trần 256 MiB ở lát 20 phút, nặng hơn câu thử ở mục 17 (ước 8 giây cho 24 giờ). Đếm mọi sự kiện của 7 ngày ở mức này quá hạn 30 giây, trả `EVENT_QUERY_TIMEOUT`. Câu có điều kiện hiếm khớp (`process.cmd_line="*urlcache*"`, đếm theo `device.hostname`) mất 0,9–1,0 giây cho 24 giờ.
- Chuỗi đổi về chữ thường và cắt ở 512 ký tự, giống trường gộp của luật đếm. Khác trường gộp ở chỗ trường vắng mặt vẫn là NULL, không thành chuỗi rỗng, để đếm được số sự kiện không có trường.
- Trả tối đa 1.000 nhóm lớn nhất, kèm tổng số nhóm, tổng số sự kiện và số sự kiện không có trường. Quá 20.000 nhóm thì trả 400 `EVENT_TOO_MANY_GROUPS`: chọn trường ít giá trị hơn hoặc lọc thêm. Phản hồi của kho cho câu đếm có trần riêng 32 MiB (20.000 giá trị dài 512 ký tự vượt trần 4 MiB chung); vượt cũng trả lỗi đó.
- **Hết giờ thì báo lỗi, không trả số dở.** Một danh sách thiếu vẫn dùng được khi ghi rõ là thiếu; một số đếm thiếu thì sai.
- `where count > N` áp sau khi cộng xong. Tổng số nhóm là số nhóm đạt ngưỡng; tổng số sự kiện và số sự kiện không có trường tính trên mọi sự kiện khớp điều kiện. Sự kiện không có trường không phải một nhóm: trang nêu số này ở dòng tóm tắt, bấm vào thì mở danh sách.
- Bấm vào một nhóm thì mở danh sách sự kiện kèm **bộ lọc nhóm**: tên trường và giá trị đi riêng trong yêu cầu (vắng giá trị là "không có trường"), server so đúng bằng trên cùng biểu thức đã đếm. Không ghép giá trị vào câu: dấu `*` trong giá trị sẽ thành ký tự đại diện, và giá trị bị cắt ở 512 ký tự không còn khớp.

## 7. Truy vấn đã lưu

```sql
-- Truy vấn đã lưu của Event Search (Q30).
CREATE TABLE saved_query (
  query_id      uuid PRIMARY KEY,                                                      -- Do server cấp.
  owner_id      uuid NOT NULL,                                                         -- Người lưu, theo User ID của Identity & Access.
  owner_name    text NOT NULL,                                                         -- Tên đăng nhập lúc lưu, để hiện "của ai". Tên không cấp lại.
  name          text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),                  -- Tên người dùng đặt.
  query         text NOT NULL CHECK (length(query) BETWEEN 1 AND 8192),                -- Câu pipe nguyên văn. Mỗi lần chạy dịch lại.
  range_seconds integer NOT NULL CHECK (range_seconds BETWEEN 60 AND 2592000),         -- Độ dài khoảng giờ tính lùi từ lúc chạy, tối đa 30 ngày. Lưu giờ tuyệt đối thì tuần sau mở ra không còn gì.
  time_basis    text NOT NULL CHECK (time_basis IN ('event', 'received')),             -- Lọc theo giờ phát sinh hay giờ nhận.
  shared        boolean NOT NULL DEFAULT false,                                        -- true: cả đội thấy và chạy được.
  version       integer NOT NULL DEFAULT 1 CHECK (version > 0),                        -- Tăng mỗi lần sửa; sửa kèm số cũ thì bị từ chối.
  created_at    timestamptz NOT NULL DEFAULT now(),
  updated_at    timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX saved_query_owner_name ON saved_query (owner_id, lower(name));     -- Một người không có hai truy vấn cùng tên.
CREATE INDEX saved_query_shared ON saved_query (lower(name), query_id) WHERE shared;   -- Danh sách chia sẻ.

REVOKE ALL ON saved_query FROM PUBLIC, event_search_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON saved_query TO event_search_runtime;
```

- Mỗi người tối đa 100 truy vấn; phép đếm và phép chèn giữ khoá tư vấn theo người, để hai yêu cầu đồng thời không cùng lọt qua trần. Câu phải dịch được mới lưu. Lúc lưu, Console ghép ô bản cài và loại sự kiện thành điều kiện pipe, nên một truy vấn chỉ có một câu.
- **Chạy truy vấn chia sẻ là chạy câu chữ của nó bằng quyền của người chạy.** Phạm vi nhóm Máy của người lưu không đi theo.
- Người khác chỉ thấy truy vấn `shared`. Truy vấn riêng của người khác trả `NOT_FOUND`, kể cả với Administrator. Sửa, xoá truy vấn chia sẻ: chủ hoặc Administrator (Đ7). Administrator bỏ chia sẻ thì truy vấn trở lại riêng của chủ.
- Tạo, sửa, xoá, chia sẻ đều ghi kiểm toán trong cùng giao dịch.
- Danh sách trả truy vấn của người xem trước. Tổng chữ quá 3,5 MiB thì cắt phần của người khác và đặt `truncated`; trang nói rõ danh sách chỉ hiện một phần.

## 8. Xuất tệp

### 8.1 Đường đi

```text
 Console ── POST /events/exports ──► API Gateway ──► Event Search: kiểm câu, ghi export_job + kiểm toán
                                                          │
                    worker nhận việc (SKIP LOCKED, giữ 2 phút)
                    1. lấy phạm vi bị chặn ───► Agent Management
                    2. đọc từng lát như mục 5 ► ClickHouse
                    3. nén, ghi export_chunk + vị trí đọc, một giao dịch
                                                          │
 Console ◄── tải tệp ── API Gateway ◄── Event Search: kiểm lại quyền, phạm vi, phạm vi chặn; ghi kiểm toán
```

Mỗi instance chạy một việc một lúc. Việc bị ngắt giữa chừng thì bản khác nhận lại sau 2 phút và đọc tiếp từ vị trí đã ghi, vì vị trí và phần tệp nằm chung giao dịch.

Mỗi giao dịch ghi mảnh mở đầu bằng gia hạn `UPDATE export_job SET claimed_until = … WHERE job_id = $1 AND claim_id = $2 AND state = 'running'`. Không dòng nào khớp nghĩa là bản này đã mất việc hoặc việc đã bị huỷ: bỏ giao dịch và dừng, không ghi đè bản đang làm. Nhận lại một việc mà thẻ cũ chưa được trả (bản giữ nó đã chết) thì `takeovers` tăng; quá 3 lần thì `failed`, `EXPORT_UNAVAILABLE`, để một việc làm sập worker không được nhận mãi.

**Mốc dữ liệu** tính theo đồng hồ kho: lúc tạo việc, Event Search lấy `store_now` của view `ingest_horizon` làm `ingest_before`; tệp chỉ lấy dòng có `ingest_time < ingest_before`. Worker chỉ bắt đầu đọc khi `horizon >= ingest_before`, tức mọi INSERT bắt đầu trước đó đã xong, nên tệp không phụ thuộc xuất nhanh hay chậm và không so giờ PostgreSQL với giờ kho. `edr_event_search` thêm quyền `SELECT` trên view đó.

Hai chỗ mới so với đường đọc hiện nay:

- **Event Search gọi Agent Management** (`GetUplinkHolds`) qua mTLS, như Detection engine đang làm. Lượt tìm thường nhận phạm vi bị chặn từ API Gateway, nhưng việc chạy nền không có lời gọi nào đi kèm, mà phạm vi đó chỉ được dùng trong 30 giây. Event Search cần thêm cặp khoá client riêng ([ADR 0008](../adr/0008-tach-ca-agent-va-ca-noi-bo.md)).
- **Tệp nằm trong PostgreSQL**, cắt thành mảnh nén tối đa 1 MiB. Container chạy với ổ đĩa chỉ đọc và có thể có nhiều bản, nên ghi tệp ra đĩa thì bản khác không thấy; kho tệp riêng tới Phase 6 mới có. 100.000 sự kiện khoảng 130 MB trước khi nén.

### 8.2 Lược đồ

```sql
-- Một lượt xuất. Giữ 24 giờ sau khi xong rồi xoá cả dòng lẫn tệp.
CREATE TABLE export_job (
  job_id        uuid PRIMARY KEY,
  owner_id      uuid NOT NULL,                                                           -- Chỉ người này tải được.
  all_groups    boolean NOT NULL,                                                        -- Phạm vi nhóm lúc tạo. Worker đọc bằng phạm vi này.
  group_ids     uuid[] NOT NULL DEFAULT '{}',
  query         text NOT NULL CHECK (length(query) <= 8192),                             -- Câu pipe, đã ghép các ô lọc. Rỗng: mọi sự kiện trong khoảng.
  time_basis    text NOT NULL CHECK (time_basis IN ('event', 'received')),
  range_from    timestamptz NOT NULL,                                                    -- Khoảng đã chốt lúc tạo.
  range_to      timestamptz NOT NULL,
  format        text NOT NULL CHECK (format IN ('csv', 'jsonl')),
  state         text NOT NULL CHECK (state IN ('queued', 'running', 'done', 'failed', 'cancelled')),
  reason        text,                                                                    -- Mã lý do khi failed, ví dụ EXPORT_TOO_LARGE.
  row_count     bigint NOT NULL DEFAULT 0 CHECK (row_count BETWEEN 0 AND 100000),        -- Số sự kiện đã ghi vào tệp.
  byte_count    bigint NOT NULL DEFAULT 0 CHECK (byte_count >= 0),                       -- Cỡ sau nén, để so với trần chung.
  chunk_count   integer NOT NULL DEFAULT 0 CHECK (chunk_count >= 0),
  resume_time   timestamptz,                                                             -- Đã đọc xong tới giờ này; NULL khi chưa bắt đầu.
  resume_event  text,                                                                    -- Khoá phá hoà khi cùng giờ.
  holds         jsonb,                                                                   -- Phạm vi bị chặn đã dùng để dựng tệp (mục 8.4).
  failures      integer NOT NULL DEFAULT 0,                                              -- Số lần lỗi hạ tầng liên tiếp.
  claim_id      uuid,                                                                    -- Thẻ của lần nhận việc hiện tại.
  claimed_until timestamptz,                                                             -- Còn giữ hay còn hoãn tới giờ này.
  takeovers     integer NOT NULL DEFAULT 0,                                              -- Số lần nhận lại từ một bản đã chết.
  ingest_before timestamptz NOT NULL,                                                    -- Mốc dữ liệu theo đồng hồ kho, lấy lúc tạo.
  started_at    timestamptz,                                                             -- Lần nhận đầu; hạn 30 phút tính từ đây, không tính lúc xếp hàng.
  created_at    timestamptz NOT NULL DEFAULT now(),
  finished_at   timestamptz,
  expires_at    timestamptz,                                                             -- finished_at + 24 giờ.
  CHECK (range_from < range_to),
  CHECK (NOT (all_groups AND cardinality(group_ids) > 0)),
  CHECK ((state = 'failed') = (reason IS NOT NULL)),
  CHECK ((state IN ('done', 'failed', 'cancelled')) = (finished_at IS NOT NULL)),
  CHECK ((finished_at IS NULL) = (expires_at IS NULL)),
  CHECK (claim_id IS NULL OR claimed_until IS NOT NULL),                                 -- Có claimed_until mà không có thẻ: đang chờ thử lại.
  CHECK ((resume_time IS NULL) = (resume_event IS NULL))
);
CREATE UNIQUE INDEX export_job_one_open ON export_job (owner_id) WHERE state IN ('queued', 'running'); -- Mỗi người một việc chưa xong.
CREATE INDEX export_job_queue ON export_job (created_at) WHERE state IN ('queued', 'running');         -- Worker lấy việc cũ nhất.
CREATE INDEX export_job_expiry ON export_job (expires_at) WHERE expires_at IS NOT NULL;                -- Lượt dọn.

CREATE TABLE export_chunk (
  job_id uuid NOT NULL REFERENCES export_job ON DELETE CASCADE,                          -- Xoá việc là xoá tệp.
  seq    integer NOT NULL CHECK (seq > 0),                                               -- Thứ tự mảnh, từ 1.
  data   bytea NOT NULL CHECK (octet_length(data) <= 1048576),                           -- Một đoạn gzip độc lập.
  PRIMARY KEY (job_id, seq)
);
ALTER TABLE export_chunk ALTER COLUMN data SET STORAGE EXTERNAL; -- Đã nén, đừng để PostgreSQL nén lần nữa.

REVOKE ALL ON export_job, export_chunk FROM PUBLIC, event_search_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON export_job TO event_search_runtime;
GRANT SELECT, INSERT, DELETE ON export_chunk TO event_search_runtime;
```

```sql
-- Nhận việc: việc cũ nhất chưa ai giữ, hoặc bản giữ nó đã chết. $1 thẻ mới, $2 số giây giữ (120).
UPDATE export_job SET state = 'running', claim_id = $1, claimed_until = clock_timestamp() + make_interval(secs => $2),
  takeovers = takeovers + (claim_id IS NOT NULL)::int, -- Thẻ cũ còn: bản giữ nó chết mà không trả việc.
  started_at = coalesce(started_at, clock_timestamp())
WHERE job_id = (
  SELECT job_id FROM export_job
  WHERE state IN ('queued', 'running') AND (claimed_until IS NULL OR claimed_until < clock_timestamp())
  ORDER BY created_at, job_id LIMIT 1 FOR UPDATE SKIP LOCKED)
RETURNING job_id, all_groups, group_ids, query, time_basis, range_from, range_to, format,
          row_count, chunk_count, resume_time, resume_event, holds, takeovers, ingest_before,
          extract(epoch FROM clock_timestamp() - started_at); -- Giây đã trôi theo đồng hồ PostgreSQL, để tính hạn 30 phút.
```

**Cột `filter_group_id`** ([LLD 9.3 mục 23.4](09-03-gui-xuong-agent.md#234-lọc-theo-nhóm-cha), đã duyệt). Migration `00006` của Event Search thêm cột này vào `export_job`: nhóm Máy đã chọn lúc bấm **Xuất**, NULL là không lọc. Cột chỉ để trang ghi tên nhóm. Quyền đọc vẫn theo `all_groups` và `group_ids`, là phạm vi của người tạo đã thu hẹp theo nhóm đã chọn (mục 5.4). SQL nằm ở LLD 9.3.

### 8.3 Nội dung tệp

- **CSV**: UTF-8 có BOM, RFC 4180, chặn công thức như [06.23 mục 8.7](23-danh-tinh-va-quan-tri.md). Cột: `time`, `received_at`, `hostname`, `agent_id`, `class_uid`, `activity_id`, `status_id`, `severity_id`, `user_name`, `src_ip`, `dst_ip`, `process_name`, `process_path`, `process_cmd_line`, `file_path`, `event_id`. Giờ theo UTC, luôn đủ ba chữ số mili giây.
- **JSON Lines** (Đ6): mỗi dòng là JSON OCSF đã lọc trường nội bộ, đúng như trang chi tiết sự kiện.
- Sự kiện mới nhất trước. Sự kiện vào kho sau lúc tạo việc không được lấy (mục 8.1), để tệp không phụ thuộc xuất nhanh hay chậm.
- Đọc theo lô nhỏ. Phản hồi kho vượt trần 4 MiB thì giảm nửa lô rồi đọc lại, tới một sự kiện một lô; lỗi này là do cỡ dữ liệu nên thử lại cùng lô không bao giờ qua được.
- Câu có `stats` không xuất được bằng đường này; bảng đếm có nút **Sao chép CSV** ngay trên trang vì tối đa 1.000 dòng.

### 8.4 Giới hạn và an toàn

| Trường hợp | Xử lý |
| --- | --- |
| Thấy sự kiện thứ 100.001 | `failed`, `EXPORT_TOO_LARGE`, xoá phần đã ghi. Không cắt bớt (Đ4) |
| Đọc quá 30 phút kể từ `started_at` | `failed`, `EXPORT_TIMEOUT` |
| Tổng tệp của mọi người quá 2 GiB | Không nhận việc mới, 503 `EXPORT_STORAGE_FULL`. Việc đã nhận mà mảnh sắp ghi vượt trần thì `failed`, `EXPORT_STORAGE_FULL` |
| Người đó đang có việc chưa xong | 409 `EXPORT_IN_PROGRESS` |
| Tải việc chưa xong hay đã hỏng | 409 `EXPORT_NOT_READY` |
| Kho hoặc Agent Management dừng | Thử lại sau 1, 2, 4… tới 30 giây (`claimed_until` không có `claim_id`); quá 20 lần liên tiếp thì `failed`, `EXPORT_UNAVAILABLE` |
| Lỗi vĩnh viễn: câu không dịch được, kho từ chối câu, dữ liệu hỏng | `failed`, `EXPORT_FAILED` ngay, không thử lại |
| Phạm vi bị chặn đổi khi đang xuất | Xoá phần đã ghi, đọc lại từ đầu |
| Phạm vi bị chặn đổi sau khi xuất xong | Lúc tải so với `holds`. Có khoảng chặn mới thì không cho tải, 409 `EXPORT_STALE`, và trong một giao dịch xoá tệp, đổi việc thành `failed`/`EXPORT_STALE`. Tệp có thể chứa dữ liệu vừa bị chặn; để `done` thì lần tải sau, khi khoảng chặn đã gỡ, ra tệp rỗng như thể thành công |
| Người tạo mất quyền hoặc bị thu hẹp nhóm | API Gateway kiểm `events.export` mỗi lần tải; Event Search từ chối (403 `EXPORT_SCOPE_CHANGED`) khi phạm vi hiện tại không bao trùm phạm vi lúc tạo, và ghi mã đó vào `reason` của việc `done` trong danh sách |
| Quá 24 giờ | Lượt dọn mỗi 10 phút xoá dòng và tệp |
| Tải tệp lớn trên đường chậm | API Gateway đặt hạn ghi riêng 10 phút cho tuyến tải (hạn chung 60 giây cắt 130 MB ở dưới 2,2 MB/s). Lỗi giữa chừng thì huỷ kết nối, để tệp dở không trông như đủ |
| Hai yêu cầu tạo việc cùng lúc | Phép cộng dung lượng và phép chèn giữ một khoá tư vấn chung, nên trần 2 GiB không bị vượt |

Chỉ chủ việc huỷ được, như tải tệp. Kiểm toán: `events.export` khi tạo, `events.export_download` mỗi lần tải, đều ghi **trước** khi trả dữ liệu. `details` giữ câu, khoảng giờ, định dạng và số sự kiện.

## 9. Cây tiến trình

### 9.1 Vì sao không nối được bằng PID

Windows dùng lại PID ngay khi tiến trình cũ kết thúc. Một nút của cây vì vậy là bộ ba **bản cài, PID, giờ tạo**. Sự kiện hiện chỉ có PID của tiến trình cha, nên tìm cha là đoán: lấy lần khởi chạy gần nhất có PID đó trước lúc con ra đời.

Q32 thêm trường tuỳ chọn vào `ProcessActivityV1`:

```text
// Giờ tạo của tiến trình cha, mili giây UTC; vắng khi nguồn không có. Đi cùng
// parent_pid để phân biệt hai tiến trình dùng chung một PID ở hai lúc khác nhau.
int64 parent_created_time_unix_ms = 10;
```

VRL đổi thành `process.parent_process.created_time`, và trường này vào danh sách được trả ra ngoài của `internal/eventsearch/ocsf.go`, không thì chi tiết sự kiện và tệp JSON bỏ nó. Trường là thêm mới: Agent cũ không gửi thì chỉ mất độ chắc chắn, `event_id` không đổi vì không tính từ nội dung.

### 9.2 Dựng cây

Đầu vào là một sự kiện (`event_id` và giờ phát sinh). Loại 1007 thì nút gốc là `process`; loại khác thì là tiến trình có PID ở `actor.process.pid` tại giờ đó. Sự kiện không có cả hai (đăng nhập, dịch vụ, tác vụ hẹn giờ, nhiều phát hiện của Agent) thì trả 400 `EVENT_NO_PROCESS`; Console chỉ hiện nút **Cây tiến trình** khi sự kiện có PID.

| Bước | Việc | Dừng khi |
| --- | --- | --- |
| 1 | Tìm lần khởi chạy của nút gốc | Không thấy thì nút gốc chỉ có PID, ghi "thiếu sự kiện khởi chạy" |
| 2 | Lên cha, từng tầng. Con ghi giờ tạo của cha thì tìm lần khởi chạy của PID đó trong khoảng ±5 phút quanh giờ ấy: khớp đúng giờ tạo là liên kết **chắc chắn**; không khớp thì chỉ còn nhận lần khởi chạy không ghi giờ tạo trong khoảng đó (**suy đoán**), không đoán rộng hơn. Con không ghi giờ tạo của cha thì lấy lần khởi chạy gần nhất của PID trong 1 giờ, rồi 24 giờ, rồi 7 ngày trước con: **suy đoán** | 10 tầng, PID 0, hoặc không thấy |
| 3 | Bỏ ứng viên đã kết thúc trước khi con ra đời: đó là tiến trình khác dùng cùng PID | |
| 4 | Xuống con, từng tầng: các lần khởi chạy có PID cha thuộc tầng trên, từ lúc cha ra đời tới lúc cha kết thúc hoặc PID được dùng lại. Con ghi giờ tạo của cha và nút cha có giờ tạo thì chỉ giờ đó quyết định: khớp là con (**chắc chắn**), lệch là con của tiến trình khác. Tầng chạm `LIMIT 1000` ứng viên thì `truncated`. Đọc thêm một tầng dưới tầng thứ ba để biết còn con chưa hiện | 3 tầng, hoặc 200 nút |
| 5 | Ghi giờ kết thúc cho các nút cha: một câu đọc sự kiện của các PID đó từ khi nút già nhất ra đời | Câu chạm 1.000 ứng viên thì không ghi |

**Lần chạy bị chặn** ([LLD 9.4 mục 8.2](09-04-ket-qua-bao-ve-tai-may.md#82-chuẩn-hoá-sang-ocsf)) cũng là loại 1007, thao tác khởi chạy, nhưng `status_id` là 2; lần chạy thường là 0. Windows đã cấp PID cho nó rồi thu lại ngay, và tiến trình khác dùng lại PID đó sau vài giây. Vì vậy:

- Nó hiện ở đúng chỗ dưới tiến trình cha, với `blocked` là `true` và không có giờ kết thúc.
- Nó không bao giờ là cha, kể cả khi con ghi trùng cả PID lẫn giờ tạo. Cây không tìm con của nó, kể cả khi nó là sự kiện đang xem.
- Tìm cha theo PID mà lần gần nhất PID đó xuất hiện là một lần bị chặn thì ghi **thiếu**. Tiến trình cũ hơn cùng PID chắc chắn đã kết thúc trước lúc đó, dù Agent mất bản ghi kết thúc của nó.

Mỗi tầng một câu:

```sql
-- pids: các PID của tầng đang xét. children = false khi lên cha, true khi xuống con.
, cand AS (
  SELECT event_id, time FROM eligible
  WHERE ({all_groups:Bool} OR group_id IN {groups:Array(UUID)})
    AND agent_id = {agent:UUID} AND class_uid = 1007
    AND time >= {from:DateTime64(3, 'UTC')} AND time < {to:DateTime64(3, 'UTC')}
    AND (process_pid IN {pids:Array(Int64)} OR ({children:Bool} AND parent_pid IN {pids:Array(Int64)})) -- Lần chạy, lần kết thúc của chính PID; và con của nó.
  GROUP BY event_id, time -- Bản gửi lại không chiếm chỗ trong LIMIT.
  ORDER BY if({children:Bool}, 1, -1) * toUnixTimestamp64Milli(time) -- Lên cha: gần con nhất trước. Xuống con: sớm nhất trước.
  LIMIT 1000
), first_write AS (
  -- Lần ghi đầu trên mọi nhóm, chỉ tìm ở các giờ có ứng viên.
  SELECT event_id, argMin(tuple(group_id, time, activity_id, raw, status_id), tuple(received_at, ingest_time, ingest_attempt_id)) AS w
  FROM eligible
  WHERE time IN (SELECT time FROM cand) AND event_id IN (SELECT event_id FROM cand)
  GROUP BY event_id
)
SELECT event_id, toUnixTimestamp64Milli(w.2) AS time_ms, w.3 AS activity_id, -- 1 khởi chạy, 2 kết thúc.
  w.5 AS status_id, -- 2 ở lần khởi chạy: bị chặn ứng dụng từ chối.
  JSONExtractInt(w.4, 'process', 'pid') AS pid,
  JSONExtractInt(w.4, 'process', 'created_time') AS created_ms, -- 0: nguồn không ghi; khi đó dùng giờ phát sinh của lần khởi chạy.
  JSONExtractInt(w.4, 'process', 'parent_process', 'pid') AS parent_pid,
  JSONExtractInt(w.4, 'process', 'parent_process', 'created_time') AS parent_created_ms, -- 0: phải suy đoán.
  JSONExtractString(w.4, 'process', 'name') AS name,
  JSONExtractString(w.4, 'process', 'file', 'path') AS path,
  substringUTF8(JSONExtractString(w.4, 'process', 'cmd_line'), 1, 2048) AS cmd_line,
  JSONExtractString(w.4, 'process', 'user', 'name') AS user_name
FROM first_write
WHERE {all_groups:Bool} OR w.1 IN {groups:Array(UUID)}
ORDER BY time_ms, event_id
```

`parent_created_ms` bằng 0 (Agent cũ, hay nguồn không có) thì mọi liên kết của sự kiện đó là suy đoán. Một câu nhận phản hồi tối đa 16 MiB, vì 1.000 dòng lệnh dài 2.048 ký tự sau khi JSON thoát ký tự có thể vượt 4 MiB.

Đo trên một ngày dữ liệu: một câu 0,1–0,2 giây với cột riêng, 0,95 giây khi đọc JSON; cả cây 15 nút (10 tầng cha, có con) qua API mất 0,8–1,0 giây (ticket 37). Cả cây có 15 giây; hết giờ thì trả phần đã dựng, tầng chưa đọc ghi "chưa tìm".

### 9.3 Hiện chỗ thiếu

Loại liên kết hiện bằng chữ, không chỉ bằng màu: **chắc chắn** không ghi gì thêm, **suy đoán** ghi "(suy đoán theo PID)", **chưa tìm** hiện "Chưa tìm tiến trình cha PID 4312", **thiếu** hiện một dòng "Không có sự kiện khởi chạy của PID 4312" kèm lý do có thể: tiến trình chạy trước khi cài Agent, sự kiện quá hạn lưu, hoặc Agent mất bản ghi. Quá 200 nút thì ghi "Còn tiến trình con chưa hiện". Nút có `blocked` ghi "đã bị chặn, không chạy".

Máy cài lại Agent là một bản cài khác; cây không đi qua ranh giới đó.

## 10. Hợp đồng, quyền và kiểm toán

| Tuyến sau `/api/v1` | Hành động | Dữ liệu và giới hạn |
| --- | --- | --- |
| `POST /events/search` | `events.read`, có CSRF | Thân `query`, `from`, `to`, `time_basis`, `agent_id`, `class_uid`, `limit`, `cursor`, `group` (`field`, `value`; vắng `value` là nhóm không có trường). Thêm `group_id` tuỳ chọn: nhóm **Máy** cần lọc (mục 5.4), khác với `group` là một dòng của bảng đếm. Trả danh sách hoặc bảng đếm; bảng đếm kèm khoảng đã đếm (`from`, `to`). Dùng POST vì câu dài tới 8.192 ký tự |
| `GET /events/{event_id}/process-tree?event_time=` | `events.read` | Cây của mục 9 |
| `GET /saved-queries` | `events.read` | Của mình và được chia sẻ |
| `POST /saved-queries`, `PUT /saved-queries/{id}`, `DELETE /saved-queries/{id}` | `saved_queries.write`, có CSRF | `PUT` gửi `version` trong thân, `DELETE` gửi ở `?version=`; lệch thì 409 `SAVED_QUERY_CHANGED`. Trùng tên: 409 `SAVED_QUERY_NAME_TAKEN`; quá 100: 409 `SAVED_QUERY_LIMIT` |
| `GET /events/exports` | `events.export` | Việc của mình trong 24 giờ |
| `POST /events/exports` | `events.export`, có CSRF | Tạo việc. Nhận thêm `group_id` tuỳ chọn; việc xuất trả lại `group_id` đã chọn, vắng khi không lọc |
| `POST /events/exports/{id}/cancel` | `events.export`, có CSRF | Huỷ việc chưa xong, hoặc xoá tệp |
| `GET /events/exports/{id}/file` | `events.export` | Tệp, `Cache-Control: no-store` |

| Hành động | Administrator | SOC Analyst | Read-only |
| --- | --- | --- | --- |
| `events.read` (đã có) | Có | Có | Có |
| `saved_queries.write` | Có | Có | Không |
| `events.export` | Có | Có | Không |

Thân yêu cầu của tuyến tìm, truy vấn đã lưu và xuất tệp tối đa 64 KiB (trần chung 8 KiB từ chối một câu 8.192 ký tự hợp lệ). Truy vấn đã lưu và xuất tệp cần PostgreSQL của Event Search; khi Event Search chạy không có database (kiểm toán tắt) thì các tuyến đó trả 503.

Kiểm toán: `events.search` (câu, khoảng giờ, số dòng), `events.process_tree` (object là sự kiện), `saved_query.create`, `saved_query.update`, `saved_query.delete`, `events.export`, `events.export_download`, `events.export_cancel`. Lượt đọc ghi trước khi trả kết quả, ghi lỗi thì không trả, như hiện nay. Khi lọc theo nhóm Máy, `events.search` và `events.export` ghi `group_id` đã chọn, không ghi cả danh sách đã bung.

```text
// Thêm vào EventSearchService (event_search.proto). Trường actor và holds như ReadEventsRequest.
rpc SearchEvents(SearchEventsRequest) returns (SearchEventsResponse);           // Tìm hoặc đếm, tuỳ câu.
rpc GetProcessTree(GetProcessTreeRequest) returns (GetProcessTreeResponse);
rpc ListSavedQueries(ListSavedQueriesRequest) returns (ListSavedQueriesResponse);
rpc SaveQuery(SaveQueryRequest) returns (SaveQueryResponse);                    // query_id rỗng: tạo mới.
rpc DeleteSavedQuery(DeleteSavedQueryRequest) returns (DeleteSavedQueryResponse);
rpc CreateExport(CreateExportRequest) returns (CreateExportResponse);
rpc ListExports(ListExportsRequest) returns (ListExportsResponse);
rpc CancelExport(CancelExportRequest) returns (CancelExportResponse);
rpc DownloadExport(DownloadExportRequest) returns (stream DownloadExportResponse); // Mỗi phần tối đa 256 KiB, đã giải nén.

message SearchEventsResponse {
  oneof result {
    EventPage page = 1;        // Câu chỉ có điều kiện.
    EventCounts counts = 2;    // Câu có stats.
  }
}
message EventPage {
  repeated EventItem items = 1;                        // Như ReadEvents.
  string next_cursor = 2;                              // Rỗng khi hết.
  bool complete = 3;                                   // false: hết giờ trước khi tìm hết khoảng (Đ1).
  google.protobuf.Timestamp searched_to = 4;           // Đã tìm từ cận trên về tới giờ này.
}
message EventCounts {
  string field = 1;                                    // Trường sau by.
  repeated EventCount items = 2;                       // Tối đa 1.000, nhiều nhất trước.
  int64 total_groups = 3;
  int64 total_events = 4;
  int64 missing = 5;                                   // Sự kiện khớp mà không có trường này.
  google.protobuf.Timestamp from = 6;                  // Khoảng đã đếm, kể cả khi là mặc định.
  google.protobuf.Timestamp to = 7;                    // Cận trên, không tính chính nó.
}
message EventCount { string value = 1; int64 count = 2; }

message GetProcessTreeResponse {
  repeated ProcessNode nodes = 1;                      // Cha trước con. Tối đa 200.
  string focus_node_id = 2;                            // Nút của sự kiện đang xem.
  bool truncated = 3;                                  // Còn nút chưa hiện.
  bool complete = 4;                                   // false: hết giờ.
}
message ProcessNode {
  string node_id = 1;                                  // Chỉ có nghĩa trong phản hồi này.
  string parent_node_id = 2;                           // Rỗng ở nút trên cùng.
  ParentLink parent_link = 3;                          // EXACT, INFERRED, MISSING hoặc NOT_SEARCHED.
  int64 pid = 4;
  google.protobuf.Timestamp started_at = 5;            // Vắng khi thiếu sự kiện khởi chạy.
  google.protobuf.Timestamp ended_at = 6;              // Vắng khi chưa thấy kết thúc.
  string name = 7;
  string path = 8;
  string cmd_line = 9;                                 // Cắt ở 2.048 ký tự.
  string user_name = 10;
  string event_id = 11;                                // Sự kiện khởi chạy, để mở chi tiết.
  google.protobuf.Timestamp event_time = 12;
  bool blocked = 13;                                   // Chặn ứng dụng không cho chạy (mục 9.2).
}
```

Khối trên là phác thảo; ticket đầu tiên dùng tới RPC nào thì viết đủ message của RPC đó và đưa vào `make proto-sync`.

## 11. Trang

- **Sự kiện** (`/events`): ô câu truy vấn trên cùng, khoảng giờ, bản cài, loại. Câu và khoảng giờ nằm trên URL để gửi link được. Nút **Tìm**, **Lưu**, **Xuất**, **Tạo luật**. Bảng đếm thay danh sách khi câu có `stats`. Lỗi câu chỉ đúng vị trí và gắn với ô bằng `aria-describedby`. Ô chọn nhóm hiện theo cây, có phần "Nhóm đã xoá" ở cuối, dưới ô ghi "Theo nhóm lúc nhận, gồm nhóm con". Câu truy vấn không diễn đạt được nhóm, nên khi đang lọc nhóm thì hộp **Lưu** và chỗ nút **Tạo luật** nói rõ bộ lọc đó không đi theo.
- **Truy vấn đã lưu**: danh sách bên trong trang Sự kiện, chia "Của tôi" và "Của đội", mở là điền câu và chạy.
- **Tệp xuất** (`/events/exports`): việc đang chạy với số sự kiện đã lấy, tệp tải được và giờ hết hạn. Việc có lọc theo nhóm thì ghi "Nhóm: Kế toán và nhóm con".
- **Cây tiến trình** (`/events/{event_id}/tree?time=`): mở từ chi tiết sự kiện (khi sự kiện có PID) và từ sự kiện mẫu loại tiến trình của cảnh báo (04.3 mục 9.12 bước 4). Dùng `role="tree"`, đi bằng phím mũi tên; nút của sự kiện đang xem được đánh dấu bằng chữ.

## 12. Cấu hình, số đo, triển khai

| Biến | Mặc định | Việc |
| --- | --- | --- |
| `EDR_EVENT_SEARCH_EXPORT_MAX_ROWS` | 100000 | Trần sự kiện một tệp, không quá 100.000 |
| `EDR_EVENT_SEARCH_EXPORT_MAX_BYTES` | 2 GiB | Trần tổng tệp đang giữ; đặt bằng số byte |
| `EDR_EVENT_SEARCH_EXPORT_TTL` | 24h | Thời gian giữ tệp |

Số đo: `edr_event_search_query_seconds{kind}` với `kind` là `search`, `stats`, `tree`, `export`; `edr_event_search_incomplete_total{kind}`; `edr_event_export_jobs{state}`; `edr_event_export_stored_bytes`. Với `export`, mỗi mẫu là một lượt đọc kho của việc xuất, không phải cả việc. Hồ sơ `edr_event_search` nâng số câu cùng lúc từ 8 lên 10, chừa chỗ cho việc xuất.

**Thứ tự triển khai:** migration ClickHouse `00003`; Vector có trường mới; migration PostgreSQL của Event Search; cấp chứng chỉ client cho Event Search và cho phép nó gọi `GetUplinkHolds` ở Agent Management; Event Search và Detection engine; Identity & Access; API Gateway cùng Console.

**Đường lùi:** bản cũ của mọi service chạy được trên lược đồ mới, vì cột và bảng chỉ thêm. Lùi migration PostgreSQL xoá truy vấn đã lưu và tệp xuất. Cột ClickHouse để lại, không cần gỡ.

## 13. Kiểm thử

| Seam | Kịch bản | Dấu hiệu đúng |
| --- | --- | --- |
| `internal/pipe` | Tám trường đọc cột so với đọc JSON trên cùng dữ liệu, gồm trường vắng, rỗng, sai kiểu | Kết quả từng dòng giống nhau |
| `eventread.Scan` + ClickHouse | Mỗi trong tám trường làm điều kiện luật lọc, làm trường gộp và trong luật đếm | Quét được, đúng số kết quả |
| `eventread` + ClickHouse | Câu lọc ngẫu nhiên so với tính tay, có bản sao khác nhóm, bị chặn, hết hạn | Đúng tập và đúng thứ tự, mọi cỡ trang |
| Như trên | Bản sao khớp mà lần ghi đầu không khớp | Không trả |
| Như trên | Lọc theo giờ nhận, bản sao muộn có `received_at` khác, lô và trang nhỏ | Mọi sự kiện được trả đúng một lần |
| Như trên | Dữ liệu ghi trước migration `00003` | Tìm được, kết quả như sau migration |
| Event Search | Kho chậm, hết 30 giây giữa khoảng | `complete = false`, **Tìm tiếp** ghép đủ, không thiếu không lặp |
| Như trên | Đếm có bản sao ở hai lần gửi | Mỗi sự kiện đếm một lần |
| Như trên | Đếm hết giờ, quá 20.000 nhóm | Lỗi, không có số |
| PostgreSQL thật | Hai người sửa cùng truy vấn chia sẻ; đọc truy vấn riêng của người khác | Một người nhận 409; `NOT_FOUND` |
| Xuất | Worker chết giữa chừng; hai worker | Tệp đủ, không lặp dòng |
| Xuất | 100.000 và 100.001 sự kiện | Xong; `EXPORT_TOO_LARGE` và không còn mảnh nào |
| Xuất | Thêm khoảng chặn khi đang chạy, và sau khi xong | Đọc lại từ đầu; `EXPORT_STALE` |
| Xuất | Người khác tải; chủ bị thu hẹp nhóm; Read-only tạo việc | 404; 403; 403 |
| Cây | PID dùng lại; cha kết thúc trước con; thiếu khởi chạy; có và không có giờ tạo của cha | Đúng cha hoặc "thiếu"; nhãn chắc chắn hoặc suy đoán đúng |
| Cây | 300 tiến trình con; chuỗi 15 tầng | 200 nút và `truncated`; dừng ở 10 tầng |
| Cây | Một lần chạy bị chặn, rồi một tiến trình dùng lại PID đó và có con; mất sự kiện khởi chạy của tiến trình dùng lại PID | Nút ghi `blocked`, không có con, không thành cha; ca sau ghi "thiếu", không nối sang tiến trình cũ hơn |
| Console | Bàn phím, trình đọc màn hình ở cây và lỗi câu; danh sách rỗng khi chưa tìm hết | Đạt; không hiện "Không có sự kiện" |
| `make lab-smoke` | `certutil` trên Agent giả lập: tìm, đếm, cây, xuất | Thấy đúng sự kiện ở cả bốn |

## 14. Tài liệu sửa sau khi duyệt

- 04.3: mục 9.9 bước 6 (truy vấn lâu không chạy nền), dòng Hiện trạng, đường Event Search → Agent Management ở mục 8, mục 18.
- [06.4](04-luoc-do-su-kien.md): tám cột mới ở mục 4. [06.1](01-giao-tiep-agent-server.md), `lab/mtls/uplink.proto`: trường 10 của `ProcessActivityV1`.
- [06.16](16-detection-engine-va-luat.md) mục 3.3: dẫn sang mục 4 của tài liệu này cho phần văn phạm của trang Sự kiện.
- [06.23](23-danh-tinh-va-quan-tri.md) mục 1.2 và 3: hai hành động và tám tuyến mới.
- [Kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md): Q27–Q32; `GLOSSARY.md`: truy vấn đã lưu, cây tiến trình.

## 15. Thứ tự làm

| Bước | Kết quả |
| --- | --- |
| 1 | Cột trong kho, `internal/pipe` đọc cột |
| 2 | Tìm bằng pipe trên trang Sự kiện, **Tạo luật** |
| 3 | Đếm |
| 4 | Truy vấn đã lưu |
| 5 | Xuất tệp |
| 6 | Giờ tạo của tiến trình cha, cây tiến trình |
| 7 | Nghiệm thu đợt: `lab-smoke`, `lab-events`, `lab-console`, `lab-upgrade`, hướng dẫn đọc |

## 16. Việc còn mở

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Bảy điểm cần duyệt** ở mục 1.2. **Đã chốt** (người dùng, 24/12/2026): duyệt cả bảy. | Mục 1.2 | Người dùng | Trước khi chia ticket |
| 2 | **Agent thật có gửi được giờ tạo của tiến trình cha không.** Chưa có Agent thật để hỏi; Agent giả lập gửi được. Không có thì cây chỉ có liên kết suy đoán. | Q32 | Đội Agent | Khi có Agent thật |
| 3 | **Huỷ câu khi hết giờ.** Thiết lập ở mục 5.2 chưa thử thành công (mục 17). **Đã chốt** (kết quả thử của review, 24/12/2026): đóng kết nối không dừng được câu qua HTTPS; gửi `max_execution_time` theo từng câu (mục 5.2). | Mục 5.2, 17 | Dev backend | Bước 2 |
| 4 | **Số đo trên dữ liệu thật.** Các số ở mục 3, 6 và 9 đo trên một ngày dữ liệu tổng hợp ở máy phát triển, tính 7 ngày bằng phép nhân. Ticket 37 đo lại qua API (24/12/2026), vẫn là dữ liệu tổng hợp; đếm mọi sự kiện của hơn một ngày rưỡi ở 200 sự kiện mỗi giây quá hạn 30 giây. | Mục 3 | Dev backend | Bước 7 |

## 17. Kiểm tra bản nháp

**Đã chạy (24/12/2026)**, trên ClickHouse 26.3.77.6 dùng một lần, một ngày dữ liệu tổng hợp 17,28 triệu sự kiện và một mẫu 1 triệu sự kiện:

- Migration `00003` trích thẳng từ mục 3, chạy hai lần không lỗi. Mẫu 1 triệu sự kiện dùng để đo dung lượng và thời gian ghi.
- Câu 1 của mục 5.1, câu đếm của mục 6 và câu cây của mục 9.2 trích thẳng từ tài liệu, chạy với 2 luồng và trần 256 MiB. Câu đếm 10 phút dùng 105 MiB, câu 1 giờ vượt trần đúng như mục 6 nói.
- Ghi JSON cụt và JSON sai kiểu qua `events_raw`: lần ghi không lỗi. Phép thử dùng bộ cột thử ban đầu cùng kiểu biểu thức `JSONExtract`, không phải đúng tám cột cuối.

**Chưa chạy:** Protobuf của mục 10 cho cây tiến trình. SQL của mục 7 chạy ở ticket 32; SQL của mục 8.2 chạy ở ticket 33 và 34, có trong `test/integration/export_test.go`. Ticket đầu tiên dùng tới phần nào thì chạy phần đó trước khi viết mã. Câu 2 của mục 5.1 và `SearchEvents` đã chạy ở ticket 30, có trong `test/integration/`.

**Đã thử và bỏ:** `cancel_http_readonly_queries_on_client_close = 1`. Qua HTTPS kho không thấy client đã đóng kết nối, nên mỗi câu gửi kèm `max_execution_time` (mục 5.2), kiểm bằng đúng tài khoản `edr_event_search` ở `test/integration/search_query_test.go`.

**Đã chạy (24/12/2026, review độc lập)** trên ClickHouse 26.3.77.6 và PostgreSQL 16.16 dùng một lần: migration `00003` hai lần, cột mới khớp đọc JSON cho trường vắng, rỗng, sai kiểu; câu quét của luật sau khi đổi cột lỗi cho tới khi `carried` có tám cột; câu đếm chọn ứng viên trước nhanh và nhẹ hơn; huỷ câu bằng đóng kết nối được qua HTTP, không được qua HTTPS; giới hạn `max_execution_time` 2 giây gửi theo câu dừng đúng bằng mã 159; lược đồ và câu nhận việc ở mục 7, 8.2 chạy với role của repo.
