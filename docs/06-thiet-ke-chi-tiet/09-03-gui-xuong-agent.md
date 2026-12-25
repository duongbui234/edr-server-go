# LLD luồng 9.3 · Gửi xuống Agent

**Trạng thái** Đã duyệt (người dùng, 25/12/2026), đã có mã trên nhánh `phase4/dot-1`, chờ người dùng xem PR. Bản này viết phần **lệnh** cho Đợt 1 của Phase 4 ([ticket 01](../../.scratch/phase-4-policy-lenh/issues/01-lld-duong-gui-xuong-va-lenh.md)). Nhóm và policy viết nối vào cuối ở ticket 13. HLD cha là [04.3 mục 9.3](../03-kien-truc-backend.md). Phiên Agent và luồng gửi lên nằm ở [06.1](01-giao-tiep-agent-server.md); bản này chỉ thêm quy tắc cho luồng kết quả lệnh.

**Thay đổi 25/12/2026** Bản đầu, viết theo Q1–Q13, Q25, Q27, Q29, Q32 của Phase 4 (người dùng, 25/12/2026). Sửa theo: tài liệu này. Chưa sửa theo: các tài liệu ở mục 13, chờ duyệt.

**Thay đổi 25/12/2026** **Đã chốt** (người dùng, 25/12/2026): duyệt LLD này, gồm cả mười điểm Đ1–Đ10 và ba điều nêu dưới bảng ở mục 1.2. Dòng này giải quyết phần "chờ duyệt" của dòng trên. Sửa theo: Trạng thái, mục 1.2, việc mở 1; các tài liệu ở mục 13. Chưa sửa theo: khối Protobuf ở 06.1, 06.4, 06.11, `lab/mtls/uplink.proto`, `buf.yaml` và `scripts/proto-sync.sh`, đổi cùng mã ở ticket 03 và 04; dòng Hiện trạng của 04.3 mục 9.3, ở ticket 12.

**Thay đổi 25/12/2026** Ticket 02 và 03, không đổi quyết định nào ở mục 1; các điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 1. (1) Các khối Protobuf chuyển sang 06.1, 06.4, 06.11; mục 6.1–6.3 giữ bảng tóm tắt và khối `agent_command.proto`. (2) Gửi lại cùng `batch_id` mà đổi thứ tự `agent_ids` thì coi là yêu cầu khác. (3) Agent Gateway tính trần 600 bản ghi cả với lô broker chưa xác nhận, nên số đo bị chặn cũng tăng khi Redpanda dừng. (4) Lọc theo nhóm ngoài phạm vi mà không ghi được kiểm toán thì trả 503, như mở một lệnh. (5) Trang Máy có thêm lý do tắt nút: Máy chưa có Agent hiện hành. Sửa theo: mục 6; 06.1, 06.4, 06.11, 06.23 mục 1.1, `lab/mtls/uplink.proto`, `buf.yaml`, `scripts/proto-sync.sh`. Chưa sửa theo: không có. Dòng này giải quyết phần Protobuf ở "Chưa sửa theo" của dòng trên.

**Thay đổi 25/12/2026** Ticket 04 và 06, không đổi quyết định nào ở mục 1. (1) "Lần quét gần nhất" đọc cả báo cáo do Agent bản cũ gửi, ghi nguồn là "Agent không báo nguồn". (2) Mốc hoạt động liền 1 giờ ở mục 5.3 còn đặt lại khi consumer `agent.cmdresult` phải vào lại group, ví dụ lúc topic bị tạo lại. (3) Số đo `edr_agent_command_ended_total` đếm cả lệnh cũ bị kết thúc lúc tạo lệnh mới. Sửa theo: tài liệu này. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Ticket 05, 07 và 08, không đổi quyết định nào ở mục 1. (1) Danh sách lệnh chỉ tự làm mới khi trang đang hiện lệnh chưa kết thúc, đúng mục 9; muốn thấy lệnh người khác vừa tạo thì bấm **Làm mới**. (2) "Của tôi" ghi tên đăng nhập lên địa chỉ, nên gửi địa chỉ cho người khác vẫn ra đúng các lệnh đó; phiên đăng nhập trả thêm `username` (06.23 mục 3). Sửa theo: mục 9. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Ticket 09, 10 và 11, không đổi quyết định nào ở mục 1. (1) Trang Máy giữ Máy đã chọn cả khi đổi bộ lọc, để gom Máy từ nhiều lần tìm. (2) `keep` chỉ in và ghi kiểm toán lệnh còn hạn; lệnh quá hạn thì bộ dọn kết thúc như thường. `cancel` tính cả lệnh quá hạn. (3) Bước đọc thử tệp và so tên database áp cho cả bản sao của Alert Management; cách nạp của Alert Management giữ nguyên. Sửa theo: mục 9, 10.3. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Sau review cả đợt (ticket 12), không đổi quyết định nào ở mục 1; các điểm dưới đây là đề xuất của người viết, chờ người dùng xem ở PR Đợt 1. (1) Agent gửi kết quả lệnh trước lô telemetry kế tiếp. (2) Mốc hoạt động liền 1 giờ đặt lại cả khi broker không trả lời lúc topic yên, và khi kết quả không áp được. (3) Huỷ một lệnh hệ thống vừa tự huỷ cũng trả thành công. (4) Hạn chứng chỉ lúc tạo lệnh so bằng đồng hồ PostgreSQL, như lúc kiểm phiên. (5) Nạp bản sao chỉ `COMMIT` khi `pg_restore` đọc xong tệp. Sửa theo: mục 5.3, 5.4, 7, 10.3, 12, 16. Chưa sửa theo: không có.

## 1. Mục tiêu và ranh giới

SOC Analyst bấm **Quét ngay** trên Console, Agent quét đúng một lần, và lệnh luôn dừng ở một kết quả đọc hiểu được. LLD này thêm:

| Phần | Người dùng làm được gì | Mục |
| --- | --- | --- |
| Đường gửi xuống | Lệnh tới Agent đang online trong vài giây, tới Agent đang tắt khi nó bật lại | 3 |
| Vòng đời lệnh | Theo dõi mười trạng thái, huỷ lệnh chưa gửi | 5 |
| Kết quả | Thấy số tệp đã quét, số phát hiện, giờ bắt đầu và giờ xong | 6.1, 6.4 |
| Trang Lệnh | Tìm lại mọi lệnh, theo dõi cả đợt 100 Máy | 9 |

Phần dễ sai nhất là **đúng một lần quét** khi mạng, Agent hay server dừng giữa chừng. Cách làm: server gửi lại thoải mái, còn Agent bỏ trùng theo mã lệnh đã ghi xuống đĩa.

Không có container mới. Có một topic mới là `agent.cmdresult`, đã có chỗ ở 04.3 mục 12.1. Ngoài phạm vi: nhóm, policy và lịch quét (Đợt 2), lệnh khôi phục tệp cách ly (Đợt 3), dừng một lần quét đang chạy (Q12: lệnh đã gửi thì không huỷ được), huỷ cả đợt một lần.

**Để nắm nhanh**, đọc mục 1, 2, 5, 9 và 10. Mục 4 và 6 là SQL và hợp đồng đầy đủ cho người viết mã.

### 1.1 Đã chốt

**Đã chốt** (người dùng, 25/12/2026).

| Q | Quyết định |
| --- | --- |
| 1, 2 | Hai loại lệnh: quét và khôi phục tệp cách ly. Đợt 1 làm lệnh quét |
| 8 | Ba vai trò cùng xem. Administrator và SOC Analyst ra lệnh, huỷ. Read-only nhận 403 |
| 10 | Quét nhanh hoặc quét toàn bộ |
| 11 | Máy hoặc Agent dừng giữa lúc quét thì Bị gián đoạn, không tự chạy lại. Im lặng 24 giờ thì Không rõ kết quả; kết quả tới muộn vẫn được ghi |
| 12 | Chỉ huỷ được lệnh chưa giao cho Gateway. Mỗi bản cài có tối đa một lệnh quét chưa kết thúc; tạo thêm thì trả lệnh đang có |
| 13 | Tối đa 100 Máy một lần, mỗi Máy một lệnh. Có trang Lệnh |
| 25 | Hạn mặc định 24 giờ, chọn được từ 1 giờ tới 7 ngày, tính theo giờ server |
| 27 | Báo cáo quét ghi nguồn là lệnh hay lịch. Lệnh tới khi lịch đang chạy thì chờ |
| 29 | Agent chưa hỗ trợ thì bị từ chối ngay lúc tạo, các Máy khác vẫn có lệnh. Agent kết thúc vòng đời hoặc bị thu hồi thì lệnh đang chờ tự huỷ trong cùng giao dịch |
| 32 | Bấm quét tới lúc Agent online nhận: p95 không quá 5 giây. Mất thông báo: không quá 90 giây |

### 1.2 Các điểm duyệt cùng LLD

**Đã chốt** (người dùng, 25/12/2026) cả mười điểm, vốn là đề xuất của người viết.

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ1 | Tên quyền là `commands.read` và `commands.write`, vai trò theo Q8. [06.23 mục 1.2](23-danh-tinh-va-quan-tri.md) đang ghi hai tên này là đề xuất | Đổi tên sau thì phải sửa Identity & Access, API Gateway và Console cùng lúc |
| Đ2 | Không dùng `last_command_seq` trong `Hello`. Agent bỏ trùng theo mã lệnh (mục 6.1). Đây là điểm (a) spec để lại | Dùng số thứ tự thì khôi phục database làm số lùi, và lệnh mới có thể bị Agent bỏ vì "đã qua số này" |
| Đ3 | Số tệp và số phát hiện nằm ngay trong kết quả lệnh. Spec ghi là ghép từ báo cáo quét theo mã lần quét | Hai topic tới lệch nhau nên có lúc lệnh đã Xong mà chưa có số. Mất báo cáo thì số thiếu mãi |
| Đ4 | Agent đã nhận lệnh nhưng quá hạn trước khi kịp quét (Máy tắt, hoặc phải chờ lần quét khác) thì không quét, báo Bị gián đoạn với lý do "Quá hạn trước khi chạy" | Máy bật lại sau ba ngày rồi bất ngờ quét, trái với nhu cầu 17 |
| Đ5 | Lệnh Đã gửi mà chưa có xác nhận: còn hạn thì gửi lại. Quá hạn thì có người tạo lệnh mới là thành Không rõ kết quả ngay; không ai tạo thì thành sau 24 giờ im lặng (mục 5.3). Đổi lại, trong lúc còn hạn thì không huỷ được lệnh này và không tạo được lệnh mới cho Máy đó, tối đa 7 ngày | Đúng chữ của spec: lệnh hạn 7 ngày mất kết nối ngay lúc gửi thì thành Không rõ kết quả sau 24 giờ và không được gửi lại, dù còn hạn 6 ngày |
| Đ6 | Quyền xem và ra lệnh tính theo nhóm **hiện tại của bản cài** nhận lệnh, giống lịch sử bản cài trên trang Máy. Chuyển nhóm thì lệnh cũ đi theo. Cài lại sang nhóm khác thì lệnh của bản cài cũ ở lại nhóm cũ. Đổi lại, người chỉ có nhóm cũ, kể cả người tạo lệnh, không còn xem hay huỷ được lệnh đó. Sự kiện và cảnh báo vẫn giữ nhóm lúc nhận (Q4) | Giữ nhóm lúc tạo lệnh thì sau khi chuyển nhóm, người của nhóm mới không thấy các lệnh trước đó |
| Đ7 | Lệnh giữ 365 ngày rồi xoá, bằng hạn của cảnh báo. Bản ghi kiểm toán giữ theo hạn riêng của nó | Bảng lớn dần không có điểm dừng |
| Đ8 | Hai consumer mới thử lại không giới hạn khi PostgreSQL tạm thời không ghi được. Đây là **ngoại lệ thứ bảy** của `CODING_STANDARDS.md` | Bỏ qua sau vài lần thử thì lệnh đã quét xong lại hiện Không rõ kết quả, còn "Lần quét gần nhất" đứng ở lần cũ |
| Đ9 | Khôi phục database thì lệnh **đã huỷ sau lúc sao lưu sẽ sống lại**. Người chạy khôi phục phải chọn trước: giữ hay huỷ mọi lệnh đang chờ trong bản sao (mục 10.3) | Lệnh đã huỷ được gửi đi mà không ai biết |
| Đ10 | Lệnh Đã nhận hoặc Đang chạy quá **7 ngày** thì thành Không rõ kết quả dù Agent vẫn báo tin. Agent tự dừng và báo Lỗi khi bộ quét đứng yên 1 giờ (mục 5.3, 7). Agent không tự dừng được thì trần 7 ngày chỉ đóng hồ sơ lệnh; lệnh mới vẫn không chạy tới khi Agent khởi động lại (việc mở 2) | Bộ quét treo thì lệnh Đang chạy mãi, Máy đó không quét lại được cho tới khi có người khởi động lại Agent tại chỗ |

**Đã chốt** (người dùng, 25/12/2026) cùng ba điều sau:

- Ai có `commands.write` thì huỷ được lệnh của người khác trong phạm vi của mình (mục 8).
- Kết quả từng Máy có năm loại, thêm "không còn nhận lệnh" so với bốn loại trong spec (mục 4.2).
- Thu hồi hoặc thay bản cài thì lệnh đã gửi, đã nhận hay đang chạy thành Không rõ kết quả ngay, kèm lý do. Spec chỉ nói lệnh Chờ gửi tự huỷ, còn lại chờ 24 giờ (mục 5.4).

## 2. Ví dụ xuyên suốt

Cảnh báo `certutil -urlcache` trên KT-05 lúc 14:32. Người trực `lan` chọn **Quét ngay**, quét nhanh, hạn 24 giờ.

```text
14:35:10.0  Console → API Gateway       POST /commands, một Máy, đợt 7f3a…
14:35:10.1  Agent Management            lưu lệnh c1… Chờ gửi và bản ghi kiểm toán, commit
14:35:10.1  → agent.downlink            "KT-05 có lệnh", không kèm nội dung
14:35:10.2  Agent Gateway → AM          FetchCommands cho đúng phiên của KT-05
14:35:10.2  Agent Management            c1 thành Đã gửi, commit rồi mới trả nội dung
14:35:10.3  Agent trên KT-05            ghi c1 xuống đĩa, báo Đã nhận, bắt đầu quét
14:35:13    Console                     Đang chạy (lượt hỏi lại sau 3 giây)
14:41:52    Agent                       báo Xong: 48.213 tệp, 1 phát hiện
14:42:10    Console                     Xong, kèm liên kết về cảnh báo (lượt hỏi lại 30 giây)
```

Cùng lúc đó Máy KT-09 đang tắt. Lệnh của nó ở Chờ gửi. KT-09 bật lại lúc 09:10 hôm sau, còn hạn, nên nhận lệnh ngay khi mở phiên. Nếu bật lại lúc 15:00 thì lệnh đã Hết hạn từ 14:35 và KT-09 không quét.

## 3. Đường đi của một lệnh

```text
Console ─ REST ─► API Gateway ─ gRPC ─► Agent Management ──► PostgreSQL
                                          │        ▲   ▲
                            agent.downlink│        │   │ agent.cmdresult, agent.scan
                                          ▼        │   │
                                       Agent Gateway ──┘
                                          ▲ │
                         kết quả (luồng 5)│ ▼ frame Command
                                         Agent
```

| Bước | Thành phần | Việc |
| --- | --- | --- |
| 1 | API Gateway | Kiểm phiên và quyền `commands.write`, gọi `CreateScanCommands` |
| 2 | Agent Management | Kiểm lại vai trò và từng Máy, lưu lệnh và kiểm toán trong một giao dịch (mục 4.2) |
| 3 | Agent Management | Sau commit, phát `agent.downlink` loại `COMMAND_PENDING` cho từng Agent. Đây chỉ là gợi ý: phát hỏng thì bước 4 vẫn xảy ra ở lần đối chiếu |
| 4 | Agent Gateway | Có thông báo, hoặc `OpenSession` hay `CheckSessions` trả `commands_waiting`, thì gọi `FetchCommands` cho phiên đó |
| 5 | Agent Management | Kiểm phiên còn hiện hành, chuyển lệnh sang Đã gửi, commit rồi mới trả nội dung |
| 6 | Agent Gateway | Đẩy từng frame `Command`. Không nhớ gì về lệnh |
| 7 | Agent | Ghi mã lệnh xuống đĩa rồi báo Đã nhận, Đang chạy và kết quả trên luồng `STREAM_COMMAND_RESULT` |
| 8 | Agent Gateway | Giữ chỗ, ghi `agent.cmdresult`, chốt mốc, trả `Ack`, đúng như luồng STATUS |
| 9 | Agent Management | Đọc `agent.cmdresult`, cập nhật lệnh (mục 5.2) |

**Lệnh gửi được** là lệnh ở Chờ gửi hoặc Đã gửi, còn hạn, và Agent có khai hỗ trợ loại đó. Ba chỗ dùng đúng một định nghĩa này: `commands_waiting` của `OpenSession`, của `CheckSessions`, và `FetchCommands`. Vì gồm cả Đã gửi nên một frame bị mất được đẩy lại ở lần đối chiếu 60 giây kế tiếp hoặc ở phiên sau, và Gateway không phải nhớ lệnh nào đã đẩy. Agent nhận trùng thì chỉ báo lại trạng thái.

**Trong vòng phiên của Gateway.** Thông báo loại này đánh thức thẳng phiên đang giữ, không gọi `CheckSessions` trước như hai loại cũ. Khi mở phiên, frame `Command` đi sau `HelloResult` và sau bí mật mã gỡ nếu có. Thông báo và kết quả đối chiếu đánh thức vòng `Connect`; chính vòng đó gọi `FetchCommands` (tối đa 5 giây) rồi gửi frame, nên không có hai goroutine cùng ghi một stream. Nhiều thông báo tới dồn thì gộp thành một lần gọi. `FetchCommands` lỗi thì chỉ ghi log và chờ lần đối chiếu sau; phiên và telemetry không bị ảnh hưởng.

Hạn đóng phiên 180 giây vẫn tính từ frame cuối của Agent. Đánh thức để lấy lệnh **không** đặt lại hạn này; `next()` hiện tạo timer mới mỗi lần gọi nên phải sửa theo. Không sửa thì một Agent treo có lệnh Đã gửi sẽ giữ phiên chết tới hết hạn lệnh.

## 4. Dữ liệu

Migration `00024_lenh.sql` của Agent Management. Mọi bảng đều mới, chỉ `agent` thêm một cột có giá trị mặc định cố định nên PostgreSQL không ghi lại bảng.

```sql
-- +goose Up
SET LOCAL lock_timeout = '5s'; -- Không chờ khoá lâu hơn 5 giây; lỗi thì chạy lại migration.

ALTER TABLE agent
  -- Số của CommandKind mà Agent khai trong Hello của phiên gần nhất. Rỗng là chưa hỗ trợ lệnh nào.
  -- Lưu cả số server chưa biết, để nâng cấp server xong không phải chờ Agent khai lại.
  ADD COLUMN supported_commands int[] NOT NULL DEFAULT '{}'
    CONSTRAINT agent_supported_commands_size CHECK (cardinality(supported_commands) <= 32);

-- Một dòng cho mỗi yêu cầu tạo lệnh. Khoá chính chặn gửi lặp cùng yêu cầu.
CREATE TABLE agent_command_batch (
  batch_id       uuid PRIMARY KEY, -- Console sinh khi mở hộp thoại, giữ nguyên khi gửi lại.
  created_by     uuid NOT NULL, -- Người dùng, từ phiên Console đã xác thực.
  created_at     timestamptz NOT NULL, -- Giờ Agent Management.
  request_sha256 bytea NOT NULL CHECK (octet_length(request_sha256) = 32), -- Băm nội dung yêu cầu; cùng ID mà khác nội dung thì từ chối.
  results        jsonb NOT NULL DEFAULT '[]' -- Kết quả từng Máy đã trả, để lần gửi lại nhận đúng câu trả lời cũ.
);
CREATE INDEX agent_command_batch_age ON agent_command_batch (created_at); -- Xoá theo hạn lưu.

-- Mỗi dòng là một lệnh cho một bản cài.
CREATE TABLE agent_command (
  command_id        uuid PRIMARY KEY, -- Mã lệnh, cũng là khoá bỏ trùng trên Agent.
  batch_id          uuid NOT NULL, -- Đợt lệnh. Không đặt khoá ngoại để hai lượt xoá theo hạn không phụ thuộc nhau.
  agent_id          uuid NOT NULL REFERENCES agent(agent_id), -- Bản cài nhận lệnh, không đổi.
  kind              text NOT NULL CHECK (kind IN ('scan')), -- Đợt 3 thêm loại khôi phục tệp.
  scan_mode         text NOT NULL CHECK (scan_mode IN ('quick', 'full')), -- Quét nhanh hay toàn bộ.
  alert_id          bytea CHECK (octet_length(alert_id) = 32), -- Cảnh báo đã dẫn tới lệnh; NULL khi tạo từ trang Máy.
  state             text NOT NULL DEFAULT 'pending' CHECK (state IN (
                      'pending', 'sent', 'received', 'running', -- Chưa kết thúc.
                      'succeeded', 'failed', 'interrupted', -- Kết quả thật do Agent báo.
                      'expired', 'cancelled', 'unknown')), -- Server tự kết luận.
  created_at        timestamptz NOT NULL, -- Giờ Agent Management.
  created_by        uuid NOT NULL, -- Người tạo.
  created_by_name   text NOT NULL, -- Tên đăng nhập lúc tạo, để danh sách không phải hỏi Identity & Access.
  agent_online      boolean NOT NULL, -- Agent có đang online lúc tạo không; chỉ dùng cho số đo ở mục 11.
  expires_at        timestamptz NOT NULL, -- Sau giờ này không gửi nữa.
  sent_at           timestamptz, -- Lần đầu giao cho Gateway.
  received_at       timestamptz, -- Server nhận tin đầu tiên của Agent về lệnh; mốc tính trần 7 ngày (Đ10).
  started_at        timestamptz, -- Giờ Agent bắt đầu quét, đã kẹp theo mục 5.2.
  finished_at       timestamptz, -- Giờ Agent quét xong hoặc dừng, đã kẹp.
  last_activity_at  timestamptz NOT NULL, -- Lần gần nhất gửi lệnh hoặc có tin của Agent; lúc tạo bằng created_at. Mốc tính im lặng 24 giờ.
  ended_at          timestamptz, -- Giờ server ghi trạng thái kết thúc.
  scan_id           text CHECK (char_length(scan_id) <= 128), -- Mã lần quét do Agent cấp, để tìm sự kiện của lần quét.
  num_files         bigint CHECK (num_files >= 0), -- Số tệp đã quét; NULL khi Agent không báo.
  num_detections    bigint CHECK (num_detections >= 0), -- Số phát hiện.
  reason            text, -- Mã lý do khi Lỗi, Bị gián đoạn, hoặc khi server kết luận Không rõ kết quả vì thu hồi, thay bản cài, khôi phục.
  detail            text CHECK (char_length(detail) <= 1000), -- Lời giải thích của Agent, đã cắt và bỏ ký tự điều khiển.
  cancel_reason     text CHECK (cancel_reason IN ('user', 'agent_replaced', 'certificate_revoked', 'database_restored')), -- Vì sao bị huỷ.
  cancelled_by      uuid, -- Người huỷ; NULL khi hệ thống tự huỷ.
  cancelled_by_name text, -- Tên đăng nhập của người huỷ.
  CHECK (expires_at > created_at), -- Hạn phải nằm sau lúc tạo.
  CHECK ((state IN ('pending', 'sent', 'received', 'running')) = (ended_at IS NULL)), -- Chưa kết thúc thì chưa có giờ kết thúc.
  CHECK (state <> 'cancelled' OR cancel_reason IS NOT NULL) -- Đã huỷ thì phải có lý do.
);
-- Tối đa một lệnh quét chưa kết thúc cho mỗi bản cài (Q12), kể cả khi mã có lỗi.
CREATE UNIQUE INDEX agent_command_one_open_scan ON agent_command (agent_id)
  WHERE kind = 'scan' AND state IN ('pending', 'sent', 'received', 'running');
CREATE INDEX agent_command_open ON agent_command (state, expires_at)
  WHERE state IN ('pending', 'sent', 'received', 'running'); -- Lượt quét hạn 30 giây một lần chỉ đọc lệnh chưa kết thúc.
CREATE INDEX agent_command_newest ON agent_command (created_at DESC, command_id DESC); -- Trang Lệnh và xoá theo hạn.
CREATE INDEX agent_command_by_agent ON agent_command (agent_id, created_at DESC, command_id DESC); -- Lịch sử lệnh trên trang Máy.
CREATE INDEX agent_command_by_batch ON agent_command (batch_id); -- Trang Lệnh lọc theo đợt vừa tạo.

-- Lần quét gần nhất của mỗi bản cài, lấy từ agent.scan. Gồm cả lần quét của Agent bản cũ và lần quét theo lịch.
CREATE TABLE agent_last_scan (
  agent_id       uuid PRIMARY KEY REFERENCES agent(agent_id), -- Một dòng mỗi bản cài.
  received_at    timestamptz NOT NULL, -- Giờ server giữ chỗ lô, so để biết báo cáo nào mới hơn.
  record_seq     bigint NOT NULL, -- Số bản ghi trên luồng SCAN, phân thứ tự trong cùng một lô.
  finished_at    timestamptz NOT NULL, -- Giờ quét xong theo Máy, kẹp không vượt received_at.
  num_files      bigint NOT NULL, -- Số tệp đã quét.
  num_detections bigint NOT NULL, -- Số phát hiện.
  source         text NOT NULL CHECK (source IN ('unknown', 'command', 'schedule')), -- Agent bản cũ là unknown.
  command_id     uuid -- Lệnh của chính bản cài này đã gây ra lần quét; không có khoá ngoại vì lệnh có thể đã bị xoá theo hạn.
);

GRANT SELECT, INSERT, DELETE ON agent_command, agent_command_batch TO agent_management_runtime;
GRANT UPDATE (state, sent_at, received_at, started_at, finished_at, last_activity_at, ended_at, scan_id,
              num_files, num_detections, reason, detail, cancel_reason, cancelled_by, cancelled_by_name)
  ON agent_command TO agent_management_runtime; -- Người tạo, Máy, loại và hạn không sửa được sau khi tạo.
GRANT UPDATE (results) ON agent_command_batch TO agent_management_runtime;
GRANT SELECT, INSERT, UPDATE ON agent_last_scan TO agent_management_runtime;
GRANT UPDATE (supported_commands) ON agent TO agent_management_runtime;

-- +goose Down
DROP TABLE agent_last_scan, agent_command, agent_command_batch; -- Mất lịch sử lệnh.
ALTER TABLE agent DROP COLUMN supported_commands; -- Phiên sau sẽ khai lại.
```

### 4.1 Xoá dữ liệu cũ

Mỗi giờ xoá lệnh **đã kết thúc** và đợt lệnh tạo quá 365 ngày (Đ7), 500 dòng một giao dịch, dùng `FOR UPDATE SKIP LOCKED`. `agent_last_scan` có một dòng mỗi bản cài nên không cần xoá.

### 4.2 Tạo lệnh

Một giao dịch `READ COMMITTED`, theo thứ tự sau. Giờ là đồng hồ của Agent Management, truyền vào làm tham số.

```sql
-- (1) Giữ chỗ yêu cầu. Yêu cầu trùng chạy cùng lúc sẽ chờ ở đây tới khi bên kia commit.
INSERT INTO agent_command_batch (batch_id, created_by, created_at, request_sha256)
VALUES ($1, $2, $3, $4) ON CONFLICT (batch_id) DO NOTHING;

-- (2) Khoá các bản cài theo thứ tự ID, để hai yêu cầu chung vài Máy không khoá chéo nhau.
SELECT agent_id FROM agent WHERE agent_id = ANY($1::uuid[]) ORDER BY agent_id FOR NO KEY UPDATE;

-- (3) Đọc tình trạng sau khi đã giữ khoá. Gộp vào câu (2) thì phần đọc bảng khác dùng ảnh chụp
-- trước lúc chờ khoá, và có thể tạo lệnh cho Agent vừa bị thu hồi.
SELECT a.agent_id, a.machine_id, a.hostname, a.group_id,
       CASE WHEN a.lifecycle NOT IN ('active', 'lost') THEN a.lifecycle::text -- replaced, unenrolled, uninstalled.
            WHEN c.serial_hex IS NULL THEN 'certificate_revoked'
            WHEN c.not_after <= $2 THEN 'certificate_expired'
       END AS ended_reason, -- NULL là còn nhận lệnh được.
       1 = ANY(a.supported_commands) AS supported -- 1 là COMMAND_KIND_SCAN.
FROM agent a
LEFT JOIN agent_certificate c ON c.agent_id = a.agent_id AND c.revoked_at IS NULL -- Nhiều nhất một dòng, nhờ chỉ mục agent_certificate_one_valid.
WHERE a.agent_id = ANY($1::uuid[]);

-- Từ đây $1 chỉ còn các Máy trong phạm vi người gọi, còn nhận lệnh được và có hỗ trợ.
-- Truyền cả danh sách ban đầu thì người gọi đổi được trạng thái lệnh của nhóm khác.

-- (4) Dọn lệnh đã quá hạn mà lượt quét 30 giây chưa tới, và lệnh Đã gửi quá hạn (Đ5).
UPDATE agent_command
SET state = CASE state WHEN 'pending' THEN 'expired' ELSE 'unknown' END, ended_at = $2
WHERE agent_id = ANY($1::uuid[]) AND kind = 'scan' AND state IN ('pending', 'sent') AND expires_at <= $2;

-- (5) Lệnh quét chưa kết thúc: Máy nào có thì trả lệnh đó.
SELECT agent_id, command_id FROM agent_command
WHERE agent_id = ANY($1::uuid[]) AND kind = 'scan' AND state IN ('pending', 'sent', 'received', 'running');
```

Sau đó thêm một dòng `agent_command` và một bản ghi kiểm toán cho mỗi Máy còn lại (`agent_online` dùng cùng phép tính online với trang Máy), ghi `results` rồi commit. Kiểm toán lỗi thì huỷ cả giao dịch và trả 503.

Câu (1) không thêm được dòng nào thì đọc đợt đang có. Cùng người, cùng `request_sha256` thì trả `results` cũ, không ghi gì. Khác một trong hai thì trả `COMMAND_BATCH_CONFLICT`.

**Kết quả từng Máy**, xét từ trên xuống:

| Kết quả | Khi nào |
| --- | --- |
| `out_of_scope` | Không có bản cài này, hoặc nhóm của nó ngoài phạm vi người gọi. Không nói rõ là trường hợp nào và không kèm tên Máy |
| `agent_ended` | Bản cài không nhận lệnh được nữa; kèm lý do `replaced`, `unenrolled`, `uninstalled`, `certificate_revoked` hoặc `certificate_expired`, và mã Máy để mở bản cài hiện hành |
| `unsupported` | Phiên gần nhất của Agent không khai hỗ trợ quét, hoặc Agent chưa từng mở phiên |
| `existing` | Đang có lệnh quét chưa kết thúc; kèm mã lệnh đó, dù kiểu quét khác với kiểu vừa chọn |
| `created` | Đã tạo lệnh mới; kèm mã lệnh |

`agent_ended` là loại thứ năm so với bốn loại trong spec, vì ticket 10 cần nói rõ vì sao Máy trong một cảnh báo cũ không quét được.

Hộp thoại gửi `agent_id`, không gửi `machine_id`: lệnh gắn với bản cài, và cảnh báo có thể trỏ tới một bản cài đã bị thay.

### 4.3 Thứ tự khoá

Mọi đường ghi khoá theo thứ tự: đợt lệnh, `agent`, chứng chỉ, `agent_command`. Consumer kết quả, huỷ lệnh và lượt quét hạn chỉ khoá `agent_command`, không khoá ngược lên trên, nên không có vòng chờ. Lượt quét hạn và lượt xoá dùng `SKIP LOCKED`.

Role `agent_management_runtime` đặt `idle_in_transaction_session_timeout = '30s'` trong bước cấp quyền của database, cho **mọi** giao dịch chứ không riêng phần lệnh. Máy chạy Agent Management mất điện giữa giao dịch thì PostgreSQL nhả khoá sau 30 giây, thay vì chờ TCP báo chết hơn 2 giờ. Nếu chỉ đặt cho giao dịch mới thì một lần `OpenSession` bỏ dở vẫn khoá một Máy và làm cả yêu cầu 100 Máy nhận 503. Các vòng outbox giữ giao dịch lúc gửi Redpanda có hạn 5 và 10 giây mỗi lần nên không bị cắt nhầm.

## 5. Trạng thái

### 5.1 Bảng chuyển

| Từ | Sang | Ai chuyển | Trong giao dịch nào |
| --- | --- | --- | --- |
| (chưa có) | Chờ gửi | Người dùng | Tạo lệnh, cùng kiểm toán |
| Chờ gửi | Đã gửi | `FetchCommands` | Riêng, commit trước khi trả nội dung cho Gateway |
| Chờ gửi | Đã huỷ | Người dùng | Huỷ lệnh, cùng kiểm toán |
| Chờ gửi | Đã huỷ | Hệ thống | Cùng giao dịch thay bản cài hoặc thu hồi chứng chỉ |
| Đã gửi, Đã nhận, Đang chạy | Không rõ kết quả, kèm lý do | Hệ thống | Như dòng trên; Agent không báo kết quả được nữa |
| Chờ gửi | Hết hạn | Lượt quét hạn, hoặc lúc tạo lệnh mới | Riêng, hoặc của lệnh mới |
| Đã gửi | Đã gửi | `FetchCommands` gửi lại | Chỉ đổi `last_activity_at` |
| Chờ gửi, Đã gửi, Đã nhận | Đã nhận, Đang chạy | Consumer `agent.cmdresult` | Áp một bản ghi |
| Mọi trạng thái trừ ba kết quả thật | Xong, Lỗi, Bị gián đoạn | Consumer `agent.cmdresult` | Áp một bản ghi |
| Đã gửi | Không rõ kết quả | Lượt quét hạn | Quá hạn **và** `last_activity_at` quá 24 giờ |
| Đã gửi | Không rõ kết quả | Tạo lệnh mới | Quá hạn, của giao dịch tạo lệnh mới (Đ5) |
| Đã nhận, Đang chạy | Không rõ kết quả | Lượt quét hạn | `last_activity_at` quá 24 giờ, hoặc `received_at` quá 7 ngày (Đ10) |
| Chờ gửi / Đã gửi | Đã huỷ / Không rõ kết quả | Người vận hành chọn huỷ khi khôi phục (mục 10.3) | Riêng, cùng kiểm toán |

Consumer có thể thấy lệnh còn ở Chờ gửi mà Agent đã báo kết quả. Chuyện này chỉ xảy ra sau khi khôi phục database (mục 10.3).

### 5.2 Áp một bản ghi kết quả

Mỗi bản ghi của Agent là **ảnh chụp đầy đủ** của lệnh trên Máy lúc đó, không phải một thay đổi. Vì vậy bản tin trùng hay đảo thứ tự vẫn ra cùng trạng thái và số liệu cuối, miễn Agent chỉ báo một kết quả thật; các mốc giờ của server có thể khác. Consumer khoá dòng lệnh, tính trạng thái mới bằng một hàm thuần rồi ghi:

1. **Kết quả thật đầu tiên thắng.** Lệnh đã Xong, Lỗi hoặc Bị gián đoạn thì mọi bản ghi sau không đổi gì.
2. Bản ghi mang kết quả thật thắng mọi trạng thái còn lại, kể cả Hết hạn, Đã huỷ và Không rõ kết quả: việc đã xảy ra trên Máy thì hồ sơ phải ghi như vậy.
3. Đã nhận và Đang chạy chỉ đi tới, không đi lùi. Lệnh đang ở Hết hạn, Đã huỷ hoặc Không rõ kết quả thì chỉ ghi các mốc giờ, giữ nguyên trạng thái. Đưa nó về Đang chạy có thể đụng chỉ mục "một lệnh chưa kết thúc" khi người dùng đã tạo lệnh mới.
4. `last_activity_at` là giờ Agent Management **lúc áp bản ghi**. `received_at` là giờ giữ chỗ của bản ghi đầu tiên; giờ này do PostgreSQL ghi nên được kẹp trong khoảng từ `created_at` tới giờ Agent Management hiện tại.
5. `started_at`, `finished_at` theo đồng hồ của Máy, kẹp trong khoảng từ `created_at` tới `received_at` của bản ghi đó. Đồng hồ Máy sai thì giờ hiển thị có thể lệch, nhưng trạng thái không đổi.
6. Kết quả thật thay một kết luận của server thì `ended_at` lấy giờ mới và `reason` lấy theo Agent, kể cả để trống. Các cột huỷ giữ nguyên làm lịch sử; trang ghi "Đã huỷ, nhưng sau đó Agent báo kết quả".
7. Lỗi hoặc Bị gián đoạn mà Agent không nêu lý do thì lưu `other`.

**Dữ liệu Agent gửi không tin được.** `scan_id` phải dài 1–128 ký tự ASCII in được, sai thì coi như vắng; trạng thái và số tệp vẫn được áp. `detail` được thay byte không phải UTF-8, bỏ ký tự điều khiển rồi cắt còn 1.000 ký tự. Thiếu các bước này thì một Agent bị chiếm quyền gửi vài chục `scan_id` dài 256 KiB là trang Lệnh của mọi người vượt trần 4 MiB của gRPC.

Bản ghi không áp được thì đếm và bỏ qua: `unknown_command` khi database không có lệnh đó, `wrong_agent` khi lệnh thuộc bản cài khác với chứng chỉ đã gửi, `invalid` khi sai khuôn. `wrong_agent` nghĩa là một Agent báo kết quả thay Agent khác, nên cần người vận hành xem. Log gộp mỗi phút một dòng cho mỗi Agent và loại, chỉ ghi mã lệnh khi nó là UUID.

### 5.3 Hạn và im lặng

Lượt quét hạn chạy 30 giây một lần, mỗi giao dịch 500 dòng, tới khi hết việc:

```sql
-- Chờ gửi quá hạn thành Hết hạn.
WITH due AS (
  SELECT command_id FROM agent_command WHERE state = 'pending' AND expires_at <= $1
  ORDER BY expires_at LIMIT 500 FOR UPDATE SKIP LOCKED)
UPDATE agent_command c SET state = 'expired', ended_at = $1 FROM due WHERE c.command_id = due.command_id;

-- Im lặng 24 giờ, hoặc Agent đã nhận quá 7 ngày, thành Không rõ kết quả.
-- Đã gửi mà còn hạn thì vẫn chờ, vì sẽ được gửi lại (Đ5).
WITH due AS (
  SELECT command_id FROM agent_command
  WHERE (state = 'sent' AND expires_at <= $1 AND last_activity_at <= $1::timestamptz - interval '24 hours')
     OR (state IN ('received', 'running')
         AND (last_activity_at <= $1::timestamptz - interval '24 hours' OR received_at <= $1::timestamptz - interval '7 days'))
  ORDER BY last_activity_at LIMIT 500 FOR UPDATE SKIP LOCKED)
UPDATE agent_command c SET state = 'unknown', ended_at = $1 FROM due WHERE c.command_id = due.command_id;
```

**Không tính lúc Agent Management ngừng là Agent im lặng.** Câu thứ hai chỉ chạy khi Agent Management đã hoạt động liền 1 giờ. Mốc này đặt lại lúc tiến trình khởi động, khi một lượt quét hạn lỗi, và khi consumer `agent.cmdresult` không đọc được hoặc không áp được kết quả. Hết hạn chờ mà không có bản tin nào thì consumer hỏi broker: broker trả lời mới là topic yên, không trả lời là không đọc được, vì thư viện Kafka báo hai trường hợp giống nhau khi dịch vụ mở lên lúc Redpanda dừng. Lỗi của các consumer khác không tính, để một quyền đọc thiếu ở chỗ khác không làm lệnh kẹt. Không có mốc này thì Agent Management ngừng 25 giờ rồi mở lại sẽ ghi Không rõ kết quả cho mọi lệnh đang chạy, trước khi Agent kịp nối lại.

`FetchCommands` tự kiểm `expires_at`, nên lệnh quá hạn không được gửi dù lượt quét chưa kịp chạy. Server kiểm hạn chỉ bằng đồng hồ của Agent Management. Agent kiểm lại trước khi quét bằng giờ của Agent Gateway, có dung sai (mục 7). Đồng hồ Agent Management lùi thì hạn tới muộn hơn; nhảy tới thì hạn tới sớm, và lệnh đã Hết hạn không sống lại.

Lần quét toàn bộ có thể kéo dài hơn 24 giờ. Agent báo lại trạng thái mỗi 6 giờ khi lệnh chưa xong (mục 7), nên không bị ghi nhầm là im lặng. Trang chi tiết hiện giờ của tin cuối cùng, để người trực thấy Agent còn báo hay không.

### 5.4 Lấy lệnh và huỷ lệnh

```sql
-- FetchCommands, sau khi đã khoá agent và kiểm phiên hiện hành, chứng chỉ, Gateway như GetUninstallSecret.
-- Không xét supports_uninstall_secret: Agent không hỗ trợ mã gỡ vẫn nhận lệnh được.
UPDATE agent_command c
SET state = 'sent', sent_at = COALESCE(c.sent_at, $2), last_activity_at = $2
FROM agent a
WHERE a.agent_id = c.agent_id AND c.agent_id = $1 AND c.state IN ('pending', 'sent') AND c.expires_at > $2
  AND (c.kind = 'scan' AND 1 = ANY(a.supported_commands)) -- Agent bị lùi bản thì lệnh chờ tới Hết hạn.
RETURNING c.command_id, c.kind, c.scan_mode, c.expires_at;

-- Huỷ: khoá đúng một dòng, đọc nhóm hiện tại để kiểm phạm vi.
SELECT c.state, a.group_id FROM agent_command c JOIN agent a USING (agent_id)
WHERE c.command_id = $1 FOR UPDATE OF c;
UPDATE agent_command
SET state = 'cancelled', ended_at = $2, cancel_reason = 'user', cancelled_by = $3, cancelled_by_name = $4
WHERE command_id = $1 AND state = 'pending';
```

Hai việc này khoá cùng một dòng nên chỉ có hai kết cục. Huỷ trước thì lệnh không còn gửi được và Agent không nhận. Gửi trước thì huỷ nhận `COMMAND_ALREADY_SENT`. Huỷ lại một lệnh đã huỷ, kể cả lệnh hệ thống vừa tự huỷ, trả thành công và không ghi thêm kiểm toán.

**Khi Agent không còn nhận lệnh được.** Ba nơi gọi `revokeAgentCertificates` (duyệt thay bản cài, thu hồi khẩn cấp, CLI `cert revoke`) kết thúc mọi lệnh chưa xong của bản cài ngay sau khi thu hồi, trong cùng giao dịch. Mỗi bản cài chỉ có một chứng chỉ còn hiệu lực, nên thu hồi xong là nó không nhận lệnh và không báo kết quả được nữa.

```sql
-- $3 là 'agent_replaced' hoặc 'certificate_revoked'. Lệnh Agent có thể đã nhận thì không gọi là huỷ.
UPDATE agent_command
SET state = CASE state WHEN 'pending' THEN 'cancelled' ELSE 'unknown' END, ended_at = $2,
    cancel_reason = CASE state WHEN 'pending' THEN $3::text END,
    reason = CASE state WHEN 'pending' THEN NULL ELSE $3::text END -- Để trang nói vì sao không có kết quả.
WHERE agent_id = $1 AND state IN ('pending', 'sent', 'received', 'running')
RETURNING command_id, state;
```

Kiểm toán hỏng thì ba nơi xử lý như sau:

| Nơi gọi | Kiểm toán hỏng |
| --- | --- |
| Duyệt thay bản cài | Huỷ cả giao dịch, như hiện nay |
| Thu hồi khẩn cấp | Vẫn thu hồi và huỷ lệnh. Câu SQL trên đứng trước `SAVEPOINT emergency_revocation_audit`, bản ghi kiểm toán đứng sau. Vòng phục hồi bằng chứng đang có ghi bù cả dòng kiểm toán của các lệnh có `cancel_reason = 'certificate_revoked'` của Agent đó |
| CLI `cert revoke` | Vẫn thu hồi và huỷ lệnh, cũng bằng `SAVEPOINT`, rồi in cảnh báo kèm mã các lệnh ra stderr. Hiện nay lệnh này không ghi kiểm toán, nên không được để nó hỏng theo kiểm toán |

## 6. Hợp đồng

### 6.1 Agent và Agent Gateway

Protobuf nằm ở [06.1, "Protobuf tối thiểu cho lab"](01-giao-tiep-agent-server.md#protobuf-tối-thiểu-cho-lab) (`uplink.proto`). Phần dành cho lệnh:

| Phần | Việc |
| --- | --- |
| `Hello.supported_commands` = 10 | Các loại lệnh Agent nhận được trong phiên, tối đa 32 giá trị khác nhau. Rỗng thì server không gửi `Command`. `last_command_seq` không dùng nữa (Đ2) |
| `GatewayFrame.command` = 10 | Một lệnh: mã, hạn theo giờ server, kiểu quét. Có thể tới nhiều lần với cùng mã |
| `CommandResultBatchV1` | Payload v1 của `STREAM_COMMAND_RESULT`. Mỗi bản ghi là ảnh chụp đầy đủ của một lệnh: trạng thái, giờ bắt đầu và xong theo đồng hồ Máy, lý do, chi tiết, kết quả quét (Đ3) |
| `CommandState` | `RECEIVED`, `RUNNING`, `SUCCEEDED`, `FAILED`, `INTERRUPTED` |
| `CommandResultReason` | `UNSUPPORTED`, `SCAN_ENGINE`, `AGENT_STOPPED`, `EXPIRED_BEFORE_START`. Server lưu tên viết thường; số lạ, hoặc thiếu lý do khi Lỗi hay Bị gián đoạn, lưu `other` |

`detail` có kiểu `bytes` chứ không phải `string`: một chuỗi sai UTF-8 làm Gateway không giải mã được cả lô, và Agent phải dừng luồng.

**Vì sao cần thêm một ngoại lệ trong `buf.yaml`.** Lấy số 10 ra khỏi dải `reserved 10 to 19` làm `buf breaking` báo quy tắc `RESERVED_MESSAGE_NO_DELETE`, dù dải này đặt ra chính là để dùng dần. Thêm `breaking.ignore_only` cho đúng quy tắc đó và đúng tệp `uplink.proto`. Các quy tắc cấm xoá trường, đổi số và đổi kiểu vẫn áp dụng cho tệp này.

**Bên cũ gặp bên mới:**

| Tình huống | Kết quả |
| --- | --- |
| Agent cũ, server mới | Không khai `supported_commands` nên không bao giờ nhận `Command`. Sự kiện gửi như trước |
| Agent mới, Gateway cũ | Gateway bỏ qua trường lạ, không lấy lệnh. Agent không có bản ghi nào trên luồng 5 |
| Gateway bị lùi bản khi Agent còn kết quả chưa gửi | Gateway cũ từ chối luồng 5 bằng `UNSUPPORTED_VERSION`. Agent giữ bản ghi, thử lại ở phiên sau (mục 7) |
| Gateway mới, Agent Management cũ | `FetchCommands` không được gọi vì `commands_waiting` luôn vắng |
| Agent báo loại lệnh server chưa biết | Lưu số, không dùng tới |

### 6.2 Báo cáo quét

Protobuf nằm ở [06.4, "Protobuf: lịch sử bảo vệ SCAN"](04-luoc-do-su-kien.md#protobuf-lịch-sử-bảo-vệ-scan). `ScanReport` thêm hai trường tuỳ chọn: `source` (không biết, lệnh, lịch) và `command_id`. Báo cáo của Agent bản cũ vẫn được nhận.

Event normalize đổi hai trường này sang OCSF Scan Activity: `scan.type_id` là 1 (Manual) khi nguồn là lệnh, 2 (Scheduled) khi là lịch, 0 như hiện nay khi không biết; `command_uid` là mã lệnh. Đoạn dưới thay phần dựng sự kiện của `scan_report` trong `event-normalize-scan.vrl`:

```coffee
    # Nguồn lần quét (LLD 9.3 mục 6.2). Thiếu nguồn (Agent bản cũ) thì type_id là 0, Unknown.
    scan_types = {"SCAN_SOURCE_COMMAND": 1, "SCAN_SOURCE_SCHEDULE": 2}
    source = string(item.scan_report.source) ?? ""
    event = {
      "category_uid": 6, "class_uid": 6007, "activity_id": 2, "status_id": 1,
      "scan": {"uid": scan_id, "type_id": int(get(scan_types, [source]) ?? 0) ?? 0},
      "num_files": int(item.scan_report.num_files) ?? 0,
      "num_detections": int(item.scan_report.num_detections) ?? 0,
    }
    # Mã lệnh chỉ có khi quét theo lệnh; bỏ trống thì không thêm trường.
    command_id = string(item.scan_report.command_id) ?? ""
    if command_id != "" { event.command_uid = command_id }
```

Sau này thêm một giá trị `ScanSource` thì phải nâng Event normalize **trước** Agent. Vector gặp số mà descriptor không biết sẽ coi cả lô là hỏng và đưa vào DLQ, kể cả sự kiện cách ly nằm chung lô. Đợt 1 đã khai sẵn cả ba giá trị nên chưa gặp.

### 6.3 Agent Gateway và Agent Management

Các trường thêm vào hợp đồng đang có, khối đầy đủ ở [06.11](11-dang-ky-agent.md) và [06.1](01-giao-tiep-agent-server.md):

| Trường | Việc |
| --- | --- |
| `OpenSessionRequest.supported_commands` = 11 | Chép từ `Hello`. Agent Management bỏ trùng, cắt còn 32 rồi ghi đè khả năng đã lưu |
| `OpenSessionResponse.commands_waiting` = 4 | Có lệnh gửi được; Gateway gọi `FetchCommands` sau `HelloResult` và bí mật mã gỡ nếu có |
| `SessionCheck.commands_waiting` = 3 | Chỉ có nghĩa khi phiên còn hiện hành; bù cho thông báo bị mất |
| `AGENT_DOWNLINK_KIND_COMMAND_PENDING` = 3 | Có lệnh mới; Gateway gọi `FetchCommands` nếu đang giữ Agent |
| `GetMachineResponse.supports_scan` = 8, `last_scan` = 9 | Khả năng Agent khai ở phiên gần nhất, không xét chứng chỉ; lần quét gần nhất |

Phần còn lại nằm ở tệp mới `agent_command.proto` với service riêng, chạy trên cùng cổng gRPC của Agent Management. LLD này giữ bản chép:

```protobuf
// Lệnh gửi xuống Agent và kết quả (LLD 9.3).
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "edr/internal/agentmanagement/v1/agent_presence.proto";
import "edr/lab/uplink/v1/uplink.proto";
import "google/protobuf/timestamp.proto";

// Đường lệnh. FetchCommands chỉ dành cho Agent Gateway. Bốn RPC sau chỉ dành cho API Gateway và kiểm lại
// vai trò của actor: sai vai trò thì PERMISSION_DENIED.
service AgentCommandService {
  // Lấy mọi lệnh gửi được của đúng cặp Agent và phiên, chuyển chúng sang Đã gửi rồi mới trả.
  // Phiên không còn hiện hành, chứng chỉ đã thu hồi hoặc sai Gateway: từ chối với cùng mã lỗi như
  // GetUninstallSecret, không lệnh nào đổi trạng thái. Gọi lại thì nhận lại các lệnh chưa có xác nhận.
  rpc FetchCommands(FetchCommandsRequest) returns (FetchCommandsResponse);
  // Tạo lệnh quét cho 1–100 bản cài. Lỗi: INVALID_ARGUMENT khi yêu cầu sai khuôn hoặc quá trần,
  // ALREADY_EXISTS khi batch_id thuộc yêu cầu khác, UNAVAILABLE khi kho hoặc kiểm toán không ghi được.
  rpc CreateScanCommands(CreateScanCommandsRequest) returns (CreateScanCommandsResponse);
  // Một trang lệnh trong phạm vi, mới nhất trước. Lọc theo nhóm ngoài phạm vi thì PERMISSION_DENIED.
  rpc ListCommands(ListCommandsRequest) returns (ListCommandsResponse);
  // Một lệnh. NOT_FOUND khi không có hoặc ngoài phạm vi, không nói rõ là trường hợp nào.
  rpc GetCommand(GetCommandRequest) returns (GetCommandResponse);
  // Huỷ lệnh ở Chờ gửi. FAILED_PRECONDITION với lý do COMMAND_ALREADY_SENT hoặc COMMAND_ENDED khi
  // không huỷ được; NOT_FOUND như GetCommand.
  rpc CancelCommand(CancelCommandRequest) returns (CancelCommandResponse);
}

// Gateway hỏi lệnh cho một phiên nó đang giữ.
message FetchCommandsRequest {
  string gateway_instance_id = 1; // Tiến trình đã mở phiên; khác thì bị từ chối.
  SessionRef session = 2; // Lấy từ ngữ cảnh stream, không từ frame của Agent.
}

// Các lệnh đã chuyển sang Đã gửi. Rỗng khi không còn lệnh nào gửi được.
message FetchCommandsResponse {
  repeated edr.lab.uplink.v1.Command commands = 1; // Gateway đẩy nguyên từng phần tử. Đợt 1 có nhiều nhất một.
}

// Bản tin trên agent.cmdresult, key là agent_id. Cùng khuôn với AgentStatus.
message AgentCommandResult {
  string gateway_instance_id = 1; // Gateway đã giữ chỗ và ghi bus.
  SessionRef session = 2; // Agent từ chứng chỉ và phiên đã giữ chỗ.
  string install_id = 3; // Bản cài trong Hello của phiên.
  bytes queue_epoch = 4; // Hàng đợi của Hello, đúng 16 byte.
  int64 record_seq = 5; // Số gốc trên luồng COMMAND_RESULT, để đối chiếu khi điều tra.
  int64 received_at_unix_ms = 6; // Giờ giữ chỗ lần đầu, theo đồng hồ PostgreSQL của Agent Management.
  edr.lab.uplink.v1.CommandResultItemV1 result = 7; // Nội dung Agent gửi, chép nguyên.
}

// Yêu cầu tạo lệnh quét cho nhiều bản cài.
message CreateScanCommandsRequest {
  AdminActor actor = 1; // Danh tính và phạm vi từ Identity & Access.
  string batch_id = 2; // UUID của yêu cầu, giữ nguyên khi gửi lại.
  repeated string agent_ids = 3; // 1–100 bản cài khác nhau.
  edr.lab.uplink.v1.ScanMode scan_mode = 4; // Quét nhanh hoặc toàn bộ.
  int64 expires_in_seconds = 5; // 3600–604800.
  bytes alert_id = 6; // 32 byte của cảnh báo dẫn tới lệnh; rỗng khi tạo từ trang Máy.
}

message CreateScanCommandsResponse {
  repeated CommandTarget targets = 1; // Đúng một phần tử cho mỗi agent_id, theo thứ tự yêu cầu.
}

// Kết quả của một bản cài trong yêu cầu.
message CommandTarget {
  string agent_id = 1; // Bản cài đã yêu cầu.
  string hostname = 2; // Tên Máy; rỗng khi result là out_of_scope.
  string result = 3; // created, existing, unsupported, agent_ended hoặc out_of_scope (mục 4.2).
  string command_id = 4; // Có khi result là created hoặc existing.
  string machine_id = 5; // Máy của bản cài, để mở trang Máy; rỗng khi result là out_of_scope.
  string ended_reason = 6; // Vì sao không nhận lệnh được nữa; chỉ có khi result là agent_ended (mục 4.2).
}

// Hồ sơ một lệnh cho danh sách và trang chi tiết.
message AgentCommand {
  string command_id = 1; // Mã lệnh.
  string batch_id = 2; // Đợt lệnh.
  string kind = 3; // scan.
  string scan_mode = 4; // quick hoặc full.
  string state = 5; // Mười giá trị ở mục 4.
  string agent_id = 6; // Bản cài nhận lệnh.
  string machine_id = 7; // Máy của bản cài.
  string hostname = 8; // Tên Máy hiện tại.
  string group_id = 9; // Nhóm hiện tại của bản cài (Đ6).
  string created_by_name = 10; // Người tạo.
  google.protobuf.Timestamp created_at = 11; // Giờ tạo.
  google.protobuf.Timestamp expires_at = 12; // Hạn.
  google.protobuf.Timestamp sent_at = 13; // Lần đầu gửi; vắng khi chưa gửi.
  google.protobuf.Timestamp received_at = 14; // Agent xác nhận.
  google.protobuf.Timestamp started_at = 15; // Bắt đầu quét, giờ Máy đã kẹp.
  google.protobuf.Timestamp finished_at = 16; // Xong hoặc dừng, giờ Máy đã kẹp.
  google.protobuf.Timestamp ended_at = 17; // Server ghi trạng thái kết thúc.
  string scan_id = 18; // Mã lần quét; rỗng khi chưa có kết quả.
  optional uint64 num_files = 19; // Số tệp đã quét; vắng khác với 0.
  optional uint64 num_detections = 20; // Số phát hiện; vắng khác với 0.
  // Agent báo: unsupported, scan_engine, agent_stopped, expired_before_start, other.
  // Server kết luận: agent_replaced, certificate_revoked, database_restored.
  string reason = 21;
  string detail = 22; // Lời giải thích của Agent, là văn bản thường.
  string cancel_reason = 23; // user, agent_replaced, certificate_revoked, database_restored.
  string cancelled_by_name = 24; // Người huỷ; rỗng khi hệ thống tự huỷ.
  bytes alert_id = 25; // Cảnh báo dẫn tới lệnh; rỗng khi không có.
  google.protobuf.Timestamp last_activity_at = 26; // Tin cuối của Agent hoặc lần gửi cuối.
}

// Lọc danh sách lệnh. Các ô trống không lọc; nhiều ô thì phải đạt cả.
message ListCommandsRequest {
  AdminActor actor = 1; // Danh tính và phạm vi.
  string machine_id = 2; // Mọi bản cài của Máy này, kể cả bản đã bị thay.
  string group_id = 3; // Nhóm hiện tại; ngoài phạm vi thì FORBIDDEN như ListMachines.
  repeated string states = 4; // Một hoặc nhiều trạng thái.
  string created_by_name = 5; // Đúng tên đăng nhập, phân biệt hoa thường như lúc đăng nhập.
  google.protobuf.Timestamp created_from = 6; // Từ giờ này, gồm cả mốc.
  google.protobuf.Timestamp created_to = 7; // Trước giờ này.
  string batch_id = 8; // Các lệnh cùng một đợt.
  bytes alert_id = 9; // Các lệnh tạo từ một cảnh báo.
  int32 limit = 10; // 1–100, mặc định 50.
  string cursor = 11; // Từ trang trước; gắn với đúng bộ lọc.
}

message ListCommandsResponse {
  repeated AgentCommand items = 1; // Mới nhất trước.
  string next_cursor = 2; // Rỗng khi hết.
}

message GetCommandRequest {
  AdminActor actor = 1; // Danh tính và phạm vi.
  string command_id = 2; // Lệnh cần xem.
}

message GetCommandResponse {
  AgentCommand command = 1; // Hồ sơ đầy đủ.
}

message CancelCommandRequest {
  AdminActor actor = 1; // Người huỷ, ghi vào lệnh và kiểm toán.
  string command_id = 2; // Lệnh cần huỷ.
}

message CancelCommandResponse {
  AgentCommand command = 1; // Hồ sơ sau khi huỷ.
}
```

Cả năm RPC phải có trong bảng quyền theo danh tính mTLS của Agent Management (`mtls.RPCPolicy`); thiếu thì mọi lời gọi bị từ chối.

### 6.4 Topic và hai consumer

| Việc | Giá trị |
| --- | --- |
| Topic mới | `agent.cmdresult`: 1 partition, key `agent_id`, giữ 7 ngày, segment 1 ngày |
| Header | `edr-type: command-result`, `edr-version: 1`; dùng chung bộ kiểm header với `agent.status` |
| Quyền ghi | `agent-gateway` |
| Quyền đọc | `agent-management`: topic `agent.cmdresult`, `agent.scan`; group `edr-agent-management-cmdresult-v1`, `edr-agent-management-scan-v1` |

**Consumer kết quả lệnh** áp từng bản tin theo mục 5.2, commit PostgreSQL rồi mới đánh dấu offset. Đọc lại sau khi chết không đổi trạng thái và số liệu.

**Consumer báo cáo quét** đọc `RawUplinkBatch` trên `agent.scan`, chỉ lấy `scan_report`, bỏ qua sự kiện cách ly và can thiệp. Nó cập nhật `agent_last_scan` khi cặp (`received_at`, `record_seq`) lớn hơn dòng đang có, nên bản trùng, bản muộn hay bản do DLQ phát lại không đổi gì. Lần chạy đầu đọc từ đầu topic, nên có ngay lần quét trong 72 giờ trước nâng cấp. `command_id` không phải UUID hoặc không phải lệnh của chính bản cài đó thì bỏ trống, vẫn ghi lần quét và không đếm là bị bỏ. Báo cáo thiếu giờ thì `finished_at` lấy `received_at`. Phạm vi chặn sau khôi phục không áp ở đây, vì consumer chỉ lấy vài con số của chính Agent đó và không dùng nhóm trong envelope.

Cả hai consumer:

- Lỗi tạm thời của PostgreSQL: thử lại không giới hạn, thưa dần từ 1 tới 30 giây (Đ8). Không bỏ bản tin.
- Bản tin sai header (chỉ xét ở `agent.cmdresult`; `agent.scan` không có header), sai Protobuf, sai key, hoặc PostgreSQL trả SQLSTATE lớp 22 hay 23: ghi log mã lỗi và toạ độ, đếm, bỏ qua. Bản tin hỏng không giữ hàng.
- Topic bị xoá rồi tạo lại (`UNKNOWN_TOPIC_ID`): đóng client và vào lại group, đọc từ đầu topic mới. Bản tin chưa đọc của topic cũ thì mất (mục 10.2).

Gateway chỉ kiểm cấu trúc lô: giải mã được và số phần tử bằng `count`. Mã lệnh sai dạng hay trạng thái lạ vẫn được nhận rồi bị bỏ ở consumer, vì từ chối lô ở Gateway sẽ làm Agent dừng cả luồng.

**Trần cho một Agent.** Gateway nhận tối đa 600 bản ghi luồng 5 mỗi phút cho mỗi Agent, quá thì trả `RETRY_LATER` kèm thời gian chờ. Mức này đủ cho 100 ảnh chụp lúc Agent tạo hàng đợi mới. Đếm theo `agent_id` chứ không theo phiên, để nối lại không xoá trần. Không có trần thì một Agent bị chiếm quyền gửi dồn vài chục giây là kết quả của mọi Máy trễ nhiều phút: review đo được Gateway ghi khoảng 8.000 bản ghi mỗi giây, consumer đọc khoảng 200–1.300.

### 6.5 REST

| Tuyến | Quyền | Trả về |
| --- | --- | --- |
| `POST /api/v1/commands` | `commands.write` | 200 với `batch_id` và `targets`; không tạo được lệnh nào vẫn là 200 |
| `GET /api/v1/commands` | `commands.read` | Trang lệnh; tham số như `ListCommandsRequest` |
| `GET /api/v1/commands/{command_id}` | `commands.read` | Một lệnh |
| `POST /api/v1/commands/{command_id}/cancel` | `commands.write` | Lệnh sau khi huỷ |

```json
{
  "batch_id": "7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90",
  "kind": "scan",
  "agent_ids": ["0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05"],
  "scan_mode": "quick",
  "expires_in_seconds": 86400,
  "alert_id": "9d1c4e0b7a52f36c8e4410d9b7c25a6f03e18b94d7c6a5120f3e9b8d7c6a5e41"
}
```

`alert_id` là 64 ký tự hex như trong API cảnh báo, `null` khi tạo từ trang Máy. Thân yêu cầu có trần 64 KiB, để chọn nhầm vài trăm Máy vẫn nhận đúng `COMMAND_TOO_MANY_TARGETS` thay vì lỗi khuôn dạng.

Một lệnh trong danh sách và chi tiết; giá trị vắng là `null`:

```json
{
  "command_id": "c1a7e0d2-3b54-4f1e-9c86-5a2b7d9e4f10",
  "batch_id": "7f3a1c9e-6f0f-4b42-9f0e-2d1f3c5b7a90",
  "kind": "scan", "scan_mode": "quick", "state": "succeeded",
  "agent_id": "0b9e6c1e-52a0-4c58-8a53-0d3a8f6b1c05",
  "machine_id": "5d2f8b34-7c1a-4e96-b0d3-6f4a9c8e2b17",
  "hostname": "KT-05", "group_id": "6f1d1c58-4b4e-4c7e-9a3e-5d1f0c2b7a11",
  "created_by_name": "lan",
  "created_at": "2026-12-25T07:35:10Z", "expires_at": "2026-12-26T07:35:10Z",
  "sent_at": "2026-12-25T07:35:10Z", "received_at": "2026-12-25T07:35:10Z",
  "started_at": "2026-12-25T07:35:10Z", "finished_at": "2026-12-25T07:41:52Z",
  "ended_at": "2026-12-25T07:41:52Z", "last_activity_at": "2026-12-25T07:41:52Z",
  "scan_id": "S-20261225-0001", "num_files": 48213, "num_detections": 1,
  "reason": null, "detail": null, "cancel_reason": null, "cancelled_by_name": null,
  "alert_id": "9d1c4e0b7a52f36c8e4410d9b7c25a6f03e18b94d7c6a5120f3e9b8d7c6a5e41"
}
```

Bộ lọc `states` nhận nhiều giá trị cách nhau bằng dấu phẩy, như trang Cảnh báo. `GET /machines/{machine_id}` thêm `supports_scan` và `last_scan`.

| HTTP | Mã | Khi nào |
| --- | --- | --- |
| 400 | `INVALID_REQUEST` | Thiếu trường, UUID sai, ID trùng nhau, hạn ngoài 1 giờ–7 ngày, bộ lọc hay cursor sai |
| 400 | `COMMAND_TOO_MANY_TARGETS` | Quá 100 bản cài. Không tạo lệnh nào |
| 403 | `FORBIDDEN` | Thiếu quyền, hoặc lọc theo nhóm ngoài phạm vi |
| 404 | `NOT_FOUND` | Không có lệnh, đã xoá theo hạn, hoặc Máy ngoài phạm vi. Không nói rõ là trường hợp nào |
| 409 | `COMMAND_BATCH_CONFLICT` | `batch_id` đã dùng cho một yêu cầu khác |
| 409 | `COMMAND_ALREADY_SENT` | Huỷ không kịp: lệnh đang ở Đã gửi, Đã nhận hoặc Đang chạy |
| 409 | `COMMAND_ENDED` | Huỷ một lệnh đã kết thúc theo cách khác |
| 503 | `TEMPORARILY_UNAVAILABLE` | Agent Management hoặc PostgreSQL dừng, hoặc không ghi được kiểm toán |

API Gateway không hỏi Alert Management xem `alert_id` có thật không: trường này chỉ để mở ngược về cảnh báo, và trang cảnh báo tự kiểm quyền khi mở.

## 7. Quy tắc phía Agent

Đây là hợp đồng cho Agent thật; Agent giả lập làm đúng như vậy.

**Sổ lệnh** trên đĩa của Agent là gốc; bản ghi trên hàng đợi chỉ là ảnh chụp của nó. Mỗi lần đổi trạng thái, Agent ghi sổ và xếp ảnh chụp trong một giao dịch. Hàng đợi đầy thì vẫn ghi sổ, rồi xếp ảnh chụp mới nhất khi có chỗ. Ảnh chụp giống hệt bản đang chờ gửi thì không xếp thêm.

Lệnh đã nhận mà ghi sổ lỗi (đĩa đầy) thì giữ trạng thái mới trong bộ nhớ, thử lại mỗi phút tới khi được, và trong lúc đó không báo lại trạng thái cũ. Chưa ghi được `RUNNING` thì chưa quét. Agent dừng trước khi ghi được thì theo bước 7.

1. **Nhận `Command` lạ.** Ghi mã lệnh, hạn, tham số vào sổ ở `RECEIVED`. Xong mới được quét. Ghi đĩa lỗi thì bỏ frame; server gửi lại sau.
2. **Nhận `Command` đã có mã.** Chỉ xếp lại ảnh chụp trạng thái đang giữ. Không quét lại, dù lần trước Lỗi hay Bị gián đoạn.
3. **Trước khi bắt đầu quét**, ghi `RUNNING`. Mỗi lúc chỉ một lần quét chạy; lệnh khác hoặc lịch đang chạy thì chờ.
4. **Quá hạn trước khi quét** thì báo `INTERRUPTED`, lý do `EXPIRED_BEFORE_START` (Đ4). Kiểm ngay trước khi bắt đầu, và cả lúc tới hạn khi lệnh còn đang chờ lượt. Giờ dùng để so là `HelloResult.server_time_unix_ms` cộng thời gian đã trôi theo đồng hồ đơn điệu, tính cả lúc Máy ngủ; đồng hồ Windows không tham gia. Sau khi khởi động lại thì chờ có phiên mới kiểm được. Giờ này là của Agent Gateway còn hạn là của Agent Management, nên chỉ coi là quá hạn khi vượt hơn 5 phút.
5. **Quét xong**, ghi kết quả vào sổ rồi xếp `ScanReport` và kết quả lệnh cùng nhau. Chưa xếp được thì giữ trong sổ và xếp lại cả hai.
6. **Bộ quét đứng yên** 1 giờ, không đọc thêm byte nào và không xong thêm tệp nào, thì dừng lần quét và báo `FAILED`, lý do `SCAN_ENGINE` (Đ10). Không dừng thì lệnh sau phải chờ tới quá hạn, dù server đã cho tạo. Không tính lúc Máy ngủ: Máy thức dậy thì đếm lại từ đầu, nếu không laptop gập máy qua đêm sẽ luôn báo Lỗi.
7. **Khởi động lại** mà lệnh đang `RUNNING` thì báo `INTERRUPTED`, lý do `AGENT_STOPPED`. Lệnh mới ở `RECEIVED` thì chưa quét lần nào, nên quét theo bước 3 và 4.
8. **Lệnh chưa xong** thì xếp lại ảnh chụp mỗi 6 giờ, để server biết Agent còn sống.
9. **Tạo hàng đợi mới** thì xếp lại ảnh chụp của 100 lệnh gần nhất, vì bản ghi chưa `Ack` của hàng đợi cũ đã mất.
10. **Giữ ít nhất 1.000 mã lệnh gần nhất**, không xoá theo giờ. Mỗi bản cài chỉ có một lệnh quét chưa kết thúc, nên 1.000 mã đủ cho nhiều năm.
11. Luồng `COMMAND_RESULT` bị từ chối `UNSUPPORTED_VERSION` thì giữ bản ghi và thử lại ở phiên sau. Các luồng khác giữ quy tắc cũ của 06.1.
12. **Kết quả lệnh không xếp sau telemetry.** Còn telemetry chưa gửi thì gửi kết quả lệnh trước lô telemetry kế tiếp. Máy vừa nối lại có thể còn dồn nhiều phút dữ liệu; chờ hết mới báo thì Console hiện Đã gửi dù Agent đang quét, và server gửi lại lệnh mỗi phút. Kết quả lệnh bị hẹn gửi lại thì telemetry vẫn đi.

## 8. Quyền và kiểm toán

| Hành động | Administrator | SOC Analyst | Read-only |
| --- | --- | --- | --- |
| `commands.read`: danh sách, chi tiết | Có | Có | Có |
| `commands.write`: tạo, huỷ | Có | Có | Không |

Agent Management kiểm lại vai trò ở cả bốn RPC cho API Gateway, không chỉ dựa vào `Check`. Ai có `commands.write` thì huỷ được lệnh của người khác, miễn Máy nằm trong phạm vi của mình.

**Phạm vi nhóm** (Đ6). Mọi đường đọc và ghi đều nối `agent_command` với `agent` và lọc theo `agent.group_id`: danh sách, chi tiết, huỷ, tạo. Ba bộ lọc `machine_id`, `batch_id`, `alert_id` không mở thêm quyền: lệnh ngoài phạm vi thì vắng mặt trong danh sách.

| Thao tác | Bản ghi kiểm toán |
| --- | --- |
| Tạo | Một dòng mỗi lệnh: `agent_command.create`, đối tượng là mã lệnh; `details` có `agent_id`, kiểu quét, hạn, đợt, cảnh báo |
| Tạo, có Máy ngoài phạm vi | Thêm một dòng thất bại cho cả yêu cầu, lý do `OUT_OF_SCOPE`, `details` có các `agent_id` đó |
| Huỷ | `agent_command.cancel`, đối tượng là mã lệnh |
| Huỷ bị từ chối | `agent_command.cancel` thất bại, lý do `NOT_FOUND`, `COMMAND_ALREADY_SENT` hoặc `COMMAND_ENDED`. Ghi bằng giao dịch riêng; ghi lỗi thì vẫn từ chối (06.23 mục 4) |
| Mở một lệnh không có hoặc ngoài phạm vi | `agent_command.read` thất bại, lý do `NOT_FOUND`. Không ghi được thì trả 503, như chi tiết cảnh báo |
| Lọc theo nhóm ngoài phạm vi | `agent_command.read` thất bại, lý do `FORBIDDEN` |
| Tự huỷ khi thu hồi hoặc thay bản cài | `agent_command.cancel` cho mỗi lệnh Chờ gửi, `details` có lý do. Người thực hiện là người đã thu hồi hoặc duyệt; với CLI là `operator`, `cli:<uid>`. Kiểm toán hỏng thì theo mục 5.4 |
| Chọn giữ hay huỷ lệnh khi khôi phục | Một dòng mỗi lệnh, người thực hiện là `operator`: `agent_command.restore_keep` hoặc `agent_command.cancel`, `details` có trạng thái mới |
| Hết hạn, Không rõ kết quả, kết quả từ Agent | Không ghi. Mốc giờ nằm trên chính lệnh |

Read-only gọi thẳng tuyến ghi thì API Gateway trả 403 và Identity & Access ghi kiểm toán, theo cơ chế đang có. Kết quả lệnh do Agent tự khai, nên `detail` luôn hiện như văn bản thường, không dựng thành HTML hay liên kết.

## 9. Trang

Người không có `commands.write` không thấy nút **Quét ngay**, ô chọn Máy và nút **Huỷ lệnh** ở mọi trang.

**Nhãn trạng thái.** Mỗi trạng thái có chữ và icon riêng, không chỉ khác màu: Chờ gửi, Đã gửi, Đã nhận, Đang chạy, Xong, Lỗi, Bị gián đoạn, Hết hạn, Đã huỷ, Không rõ kết quả.

**Hộp thoại Quét** dùng chung cho trang Máy và chi tiết cảnh báo. Có danh sách Máy với ô chọn từng dòng, bộ đếm "Đã chọn 12/100", kiểu quét (mặc định quét nhanh) và hạn (1 giờ, 24 giờ, 3 ngày, 7 ngày). Quá 100 thì nút **Quét** tắt và nêu trần, dù mở từ đâu.

`batch_id` sinh khi mở hộp thoại. Gửi lại **đúng nội dung cũ** sau lỗi mạng hoặc 503 thì giữ ID, nên không tạo thêm lệnh. Đổi Máy, kiểu quét hay hạn thì sinh ID mới. Nhận được kết quả rồi thì hộp thoại chỉ còn phần kết quả, không còn nút **Quét**; muốn quét nữa thì mở lại. Kết quả hiện như sau:

- Một Máy, đã tạo: mở lệnh đó. Đang có lệnh: cũng mở lệnh đó, kèm dòng "KT-05 đang có lệnh quét nhanh chưa kết thúc, chưa tạo lệnh mới".
- Nhiều Máy, mọi Máy đều được tạo lệnh: sang trang Lệnh lọc theo đợt.
- Có Máy bị từ chối (kể cả khi chỉ chọn một Máy), hoặc nhiều Máy mà có Máy đã có lệnh: hộp thoại ở lại, nêu tên từng Máy, lý do và liên kết sang lệnh đang có, kèm nút **Xem các lệnh đã tạo**. Bản cài đã bị thay thì có liên kết sang trang Máy để quét bản cài hiện hành; chứng chỉ bị thu hồi hoặc hết hạn thì chỉ nêu lý do.

**Trang Máy**

- Ngăn chi tiết có nút **Quét ngay**. Nút tắt kèm lý do: "Agent chưa hỗ trợ nhận lệnh" khi `supports_scan` là sai, "Chứng chỉ của Agent đã bị thu hồi" hoặc "đã hết hạn" dựa vào trường chứng chỉ đang có.
- `/machines?machine_id=<id>` mở thẳng ngăn chi tiết của Máy đó, để các trang khác dẫn tới được.
- "Lần quét gần nhất": giờ xong, số tệp, số phát hiện, nguồn. Chưa có thì ghi "Chưa có báo cáo quét".
- "Lịch sử lệnh": 10 lệnh mới nhất của Máy, kèm liên kết sang trang Lệnh đã lọc theo Máy.
- Danh sách Máy có ô chọn từng dòng, giữ lựa chọn khi sang trang và khi đổi bộ lọc.

**Trang Lệnh** (`/commands`, `/commands/{id}`)

- Bộ lọc: Máy, nhóm, trạng thái, người tạo (có nút "Của tôi"), khoảng giờ tạo. Bộ lọc nằm trên URL; "Của tôi" ghi tên đăng nhập của người xem lên đó. Lọc theo đợt thì tải 100 dòng một trang nên thấy trọn đợt, kèm dòng đếm theo trạng thái.
- Chi tiết: người tạo, hạn, từng mốc giờ, "Tin cuối của Agent" (chưa có xác nhận thì ghi "Lần gửi gần nhất", chưa gửi lần nào thì không hiện), kết quả hoặc lý do, liên kết sang Máy, sang cảnh báo và sang các lệnh cùng đợt. Lệnh ở Chờ gửi có nút **Huỷ lệnh**, hỏi lại một lần.
- Huỷ không kịp: "Lệnh đã được gửi tới Agent nên không huỷ được nữa", rồi tải lại trạng thái mới.
- Không rõ kết quả: thêm dòng "Kết quả tới sau vẫn được ghi vào lệnh này". Lý do là thu hồi hoặc thay bản cài thì ghi "Agent đã bị thu hồi" hoặc "đã bị thay, không báo kết quả được nữa"; lý do là khôi phục thì ghi "Lệnh bị đóng khi khôi phục database".
- Lệnh từng bị huỷ mà Agent vẫn báo kết quả: hiện kết quả, kèm dòng "Đã huỷ, nhưng sau đó Agent báo kết quả".
- Trống: "Chưa có lệnh nào" khi không lọc, "Không có lệnh nào khớp bộ lọc" khi có lọc.
- Lỗi: giữ dữ liệu đã tải, báo lỗi và nút **Thử lại**. Mở một mã không có thì "Không tìm thấy lệnh" và ngừng tự làm mới, để không sinh một dòng kiểm toán mỗi 3 giây.

**Tự làm mới.** Trang đang hiện lệnh chưa kết thúc thì hỏi lại mỗi 3 giây trong 2 phút đầu, sau đó 30 giây như trang Máy. Tab ẩn thì ngừng. Lượt tải nền là `GET` nên không kéo dài phiên đăng nhập (06.23 mục 2.3).

**Từ cảnh báo.** Nút **Quét ngay** mở hộp thoại với các bản cài của cảnh báo trong phạm vi người xem. Có tối đa 100 thì chọn sẵn tất cả; nhiều hơn thì không chọn sẵn Máy nào. Cảnh báo còn Máy ngoài phạm vi thì ghi "Còn Máy ngoài phạm vi của bạn", như trang chi tiết đang làm. Máy đã có lệnh từ trước thì lệnh đó không ghi thêm cảnh báo này.

## 10. Hành vi khi lỗi

### 10.1 Tiến trình dừng giữa chừng

| Dừng ở đâu | Lệnh đang ở | Ai làm tiếp |
| --- | --- | --- |
| Agent Management, trước commit lúc tạo | Không có lệnh | Console báo lỗi; **Thử lại** dùng cùng `batch_id` nên tạo đúng một lần |
| Agent Management, sau commit mà chưa trả lời hoặc chưa phát thông báo | Chờ gửi | Thử lại nhận kết quả cũ. Đối chiếu 60 giây tìm ra lệnh |
| Agent Management, sau commit của `FetchCommands` mà chưa trả lời | Đã gửi | Đối chiếu 60 giây hoặc phiên sau gửi lại cùng mã |
| Agent Gateway, trước hoặc sau khi đẩy frame | Đã gửi | Agent nối lại, phiên mới gửi lại. Agent đã có mã thì chỉ báo lại |
| Agent, trước khi ghi mã xuống đĩa | Đã gửi | Như trên; Agent chưa có mã nên quét lần đầu |
| Agent, đã ghi mã mà chưa quét | Đã nhận | Agent khởi động lại, còn hạn thì quét, quá hạn thì Bị gián đoạn |
| Agent, đang quét | Đang chạy | Agent khởi động lại, báo Bị gián đoạn |
| Agent, quét xong mà chưa ghi kết quả | Đang chạy | Bị gián đoạn. Phát hiện đã xếp hàng trong lúc quét vẫn được gửi |
| Agent Gateway, trước `Ack` của kết quả | Trạng thái cũ | Agent gửi lại lô, quy tắc giữ chỗ của 06.1 |
| Agent Management, đã ghi kết quả mà chưa báo offset | Đã đổi | Đọc lại bản tin, không đổi gì |
| Phiên bị thay giữa lúc gửi | Đã gửi | Phiên mới lấy lệnh. Phiên cũ gọi `FetchCommands` bị từ chối, và giữ chỗ uplink của nó cũng bị từ chối, nên không xác nhận thay được |

Agent chỉ quét hai lần cùng một mã khi Máy bị khôi phục về ảnh đĩa (máy ảo) chụp trước lúc bắt đầu quét, và lệnh còn hạn. Không chặn trường hợp này vì hậu quả chỉ là một lần quét thừa; trạng thái lệnh không đổi.

### 10.2 Phần phụ thuộc bị lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy gì |
| --- | --- | --- |
| PostgreSQL của Agent Management dừng | Không tạo, không huỷ, không lấy lệnh. Consumer chờ và thử lại; kết quả lệnh nằm trên topic tới 7 ngày, báo cáo quét 72 giờ | 503; lệnh đang chạy giữ trạng thái cũ, rồi tự cập nhật. Lúc server ngừng không tính là Agent im lặng (mục 5.3) |
| PostgreSQL dừng quá 7 ngày | Kết quả hết hạn lưu trên topic | Lệnh thành Không rõ kết quả |
| Redpanda dừng khi tạo lệnh | Lệnh đã lưu. Phát thông báo hỏng thì ghi log | Lệnh ở Chờ gửi, tới Agent ở lần đối chiếu kế tiếp, không quá 90 giây |
| Redpanda dừng khi Agent báo kết quả | Gateway trả `RETRY_LATER`, Agent giữ bản ghi | Trạng thái chậm cập nhật |
| Topic `agent.cmdresult` bị xoá rồi tạo lại | Consumer tự đọc topic mới. Bản tin chưa đọc thì mất | Lệnh thành Không rõ kết quả sau 24 giờ |
| Agent Gateway dừng | Agent nối lại Gateway khác hoặc chờ | Lệnh ở Chờ gửi hoặc Đã gửi. Dừng quá 24 giờ thì lệnh Đã nhận, Đang chạy hiện Không rõ kết quả; kết quả tới sau vẫn được ghi |
| Agent Management dừng | API trả lỗi; Gateway không đối chiếu được, phiên theo quy tắc 06.1 | 503 |
| Identity & Access dừng | Không kiểm được phiên | 503 hoặc đăng nhập lại, như các trang khác |
| Alert Management dừng | Không ảnh hưởng lệnh | Mở ngược về cảnh báo thì trang cảnh báo báo lỗi |
| Vector hoặc ClickHouse dừng | Không ảnh hưởng lệnh | Sự kiện quét tới muộn trong trang Sự kiện |
| Kiểm toán không ghi được | Không tạo, không huỷ. Thu hồi khẩn cấp và CLI `cert revoke` vẫn chạy (mục 5.4) | 503, không có lệnh nào |
| Đĩa của Agent đầy | Lúc nhận: Agent không ghi được mã nên không xác nhận. Lúc quét xong: Agent giữ kết quả trong bộ nhớ và ghi lại mỗi phút | Lệnh ở Đã gửi, gửi lại mỗi 60 giây tới hạn, rồi thành Không rõ kết quả sau thêm 24 giờ. Đã quét xong thì kết quả tới khi có chỗ |
| Hàng đợi của Agent đầy | Kết quả nằm trong sổ lệnh, xếp lại khi có chỗ (mục 7) | Trạng thái chậm cập nhật |
| Bộ quét của Agent treo | Agent dừng lần quét sau 1 giờ đứng yên. Agent không tự dừng được thì server kết thúc lệnh sau 7 ngày (Đ10) | Lỗi, lý do bộ quét; hoặc Không rõ kết quả |
| Một Agent gửi dồn kết quả | Gateway giữ ở 600 bản ghi mỗi phút (mục 6.4) | Máy khác không bị chậm |
| Agent gửi bản ghi hỏng hoặc giả mã của Máy khác | Đếm, ghi log, bỏ qua | Không đổi |

### 10.3 Khôi phục database

Người vận hành phải chọn trước cách xử lý lệnh đang chờ, bằng biến `EDR_RESTORE_COMMANDS` của `scripts/lab-restore.sh` (Đ9). Thiếu biến này thì script thoát ngay, chưa dừng dịch vụ nào. Biến chỉ bắt buộc khi khôi phục Agent Management; sao lưu và khôi phục Alert Management giữ nguyên cách hiện nay.

- `cancel`: Chờ gửi thành Đã huỷ, Đã gửi thành Không rõ kết quả vì có thể Agent đã quét, đều kèm lý do `database_restored`. Dùng khi không chắc; muốn quét thì tạo lại lệnh.
- `keep`: gửi tiếp mọi lệnh còn hạn, **kể cả lệnh đã bị huỷ sau lúc sao lưu**. Lệnh quá hạn không được giữ, bộ dọn kết thúc nó như thường (mục 5.3).

Chọn trước để script chạy một mạch tới cuối. Nếu dừng giữa chừng chờ người chọn thì trong lúc đó mọi Agent mất kết nối. Phần đổi so với quy trình đang có, theo thứ tự:

1. **Nạp bản sao.** Trước khi dừng dịch vụ, với cả bản sao của Alert Management, đọc thử hết tệp bằng `pg_restore -f /dev/null`, và so dòng `dbname` của `pg_restore -l` với database sẽ nạp để không nạp nhầm bản sao của dịch vụ khác. Sai một trong hai thì thoát, chưa đụng gì. Rồi trong một giao dịch `psql`: `DROP SCHEMA public CASCADE`, `CREATE SCHEMA public AUTHORIZATION pg_database_owner`, và nội dung do `pg_restore -f -` in ra. Lỗi SQL thì database giữ nguyên. Lệnh `COMMIT` chỉ được gửi sau khi `pg_restore` đọc xong tệp, nên nó chết giữa chừng thì cả giao dịch bị bỏ.
   - Đọc thử trước để tệp bị cụt bị phát hiện khi dịch vụ còn chạy.
   - Thiếu `AUTHORIZATION` thì role migration mất quyền trên schema.
   - Không dùng tiếp `pg_restore --clean` như hiện nay, vì nó không nạp được bản sao chụp trước migration `00024`: hai bảng mới có khoá ngoại tới `agent` mà bản sao không biết để xoá.
2. **Migration và phạm vi chặn** như hiện nay.
3. **Đưa hai group mới về đầu topic** bằng `rpk group seek <group> --to start --topics <topic> --allow-new-topics`, dùng danh tính của `redpanda-config`. Trước đó chờ group không còn thành viên, tối đa 60 giây. Sau đó đọc lại: mọi partition phải có CURRENT-OFFSET bằng LOG-START-OFFSET, sai thì dừng. Không dựa vào mã thoát, vì `rpk` thoát 0 cả khi từ chối.
4. **Xử lý lệnh đang chờ** bằng `edr-agent-management command restored keep|cancel` khi dịch vụ còn dừng. Lệnh in từng lệnh (mã, Máy, người tạo, giờ tạo, trạng thái mới) và ghi kiểm toán.
5. **Mở lại cả bốn dịch vụ.** Consumer đọc lại 7 ngày kết quả lệnh và 72 giờ báo cáo quét. Phần đã áp giữ nguyên trạng thái và số liệu, phần database đã quên được ghi lại.

| Lúc sao lưu, lệnh ở | Từ đó tới lúc sự cố | Sau khi khôi phục |
| --- | --- | --- |
| Chưa tạo | Agent đã quét | Kết quả đọc lại là `unknown_command`: đếm, ghi log. Agent không quét lần hai. Lệnh biến mất khỏi Console |
| Chưa tạo | Chưa gửi, Máy đang tắt | Lệnh mất, Máy không quét |
| Chờ gửi | Agent đã quét xong | Bước 5 đưa lệnh về Xong, dù đã chọn `keep` hay `cancel`. Quá 7 ngày thì kết quả không còn trên topic: `keep` ra Hết hạn, `cancel` giữ Đã huỷ |
| Chờ gửi | Đã bị người dùng huỷ | `cancel`: vẫn Đã huỷ. `keep`: sống lại và được gửi |
| Đang chạy | Agent đã quét xong | Bước 5 đưa lệnh về Xong. Quá 7 ngày thì thành Không rõ kết quả |
| Tạo sau khi khôi phục | | Mã mới, Agent chưa có, chạy bình thường |

Với `keep`, server có thể gửi lại một lệnh Agent đã quét trước khi consumer đọc tới kết quả. Agent đã có mã nên chỉ báo lại kết quả cũ.

Bản ghi kiểm toán của lệnh đã biến mất vẫn còn ở Identity & Access (ADR 0014), nên tra được ai đã tạo. Sau khi khôi phục, người vận hành lọc trang Kiểm toán theo `agent_command.create` và `agent_command.cancel` từ giờ sao lưu để biết lệnh nào cần tạo lại.

Database trở về bản cũ khi dịch vụ **vẫn chạy** là trái quy trình ở ADR 0011. Khi đó không có bước 3 nên lệnh đang chạy trong bản sao thành Không rõ kết quả sau 24 giờ; Agent vẫn không quét lần hai.

## 11. Cấu hình, số đo, triển khai

**Cấu hình.** Các dịch vụ không có biến môi trường mới. `scripts/lab-restore.sh` có thêm biến bắt buộc `EDR_RESTORE_COMMANDS` khi khôi phục Agent Management (mục 10.3). Các ngưỡng là hằng số có tên trong mã: 100 bản cài một yêu cầu, hạn 1 giờ–7 ngày, im lặng 24 giờ, trần 7 ngày cho lệnh Agent đã nhận, lượt quét hạn 30 giây, 1 giờ hoạt động liền trước khi xét im lặng, 600 bản ghi luồng 5 mỗi phút mỗi Agent, lưu 365 ngày. Test đổi chúng qua tham số và đồng hồ tiêm vào.

| Số đo của Agent Management | Ý nghĩa | Cần chú ý khi |
| --- | --- | --- |
| `edr_agent_command_open{state}` | Số lệnh chưa kết thúc | |
| `edr_agent_command_receive_seconds` | Từ lúc tạo tới lúc Agent Management áp bản ghi đầu tiên, cùng một đồng hồ, có một mốc đúng 5 giây. Chỉ tính Agent đang online lúc tạo | p95 trên 5 giây |
| `edr_agent_command_ended_total{state}` | Số lần một lệnh vào trạng thái kết thúc; đổi từ Không rõ kết quả sang Xong thì đếm cả hai | `unknown` tăng |
| `edr_agent_command_records_skipped_total{topic,reason}` | Bản tin bị bỏ: `unknown_command`, `wrong_agent`, `invalid` và mã lỗi header | `wrong_agent` lớn hơn 0; loại khác tăng liên tục |
| `edr_agent_command_consumer_retries_total{topic}` | Số lần chờ PostgreSQL | Tăng liên tục |

Agent Gateway thêm `edr_agent_gateway_command_result_throttled_total`: số lô bị trả `RETRY_LATER` vì quá trần của một Agent.

Prometheus thêm các tên trên vào danh sách giữ lại của job tương ứng.

**Thứ tự nâng cấp:**

1. `redpanda-config`: topic `agent.cmdresult` và quyền. Bước cấp quyền PostgreSQL: hạn giao dịch 30 giây của role runtime (mục 4.3).
2. Agent Management (migration `00024`) và Event normalize. Gateway cũ không gửi khả năng nên mọi Agent còn là "chưa hỗ trợ".
3. Agent Gateway. Phiên mở lại, khả năng được lưu.
4. Identity & Access, API Gateway và Console.
5. Agent.

Event normalize cũ gặp hai trường mới của `ScanReport` thì bỏ qua và ghi `type_id` 0, nên thứ tự với Agent không quan trọng.

**Đường lùi**, theo thứ tự ngược lại:

| Lùi | Hệ quả |
| --- | --- |
| API Gateway, Console | Không tạo được lệnh mới; lệnh cũ vẫn chạy |
| Agent Gateway | Lệnh Chờ gửi không đi, thành Hết hạn. Agent giữ kết quả chưa gửi tới khi có Gateway mới |
| Agent Management | Bản cũ chạy được trên lược đồ mới. Không ai áp kết quả hay quét hạn; bản mới quay lại thì đọc tiếp từ offset cũ: kết quả lệnh trong 7 ngày, báo cáo quét trong 72 giờ, quá nữa thì "Lần quét gần nhất" có thể đứng ở lần cũ. Thu hồi trong lúc này không kết thúc lệnh, nhưng lệnh cũng không gửi được vì phiên bị từ chối, và sẽ Hết hạn hoặc Không rõ kết quả |
| Migration `00024` | Mất lịch sử lệnh. Agent còn mã cũ nên không quét lại |

## 12. Kiểm thử

Hai seam đã chốt ở spec: **(1)** lab, Agent giả lập vào, API Gateway và Console ra; **(2)** phiên Agent gRPC một đầu, gRPC quản trị đầu kia, PostgreSQL và Redpanda thật, đồng hồ tiêm vào.

| Seam | Kịch bản | Dấu hiệu đúng |
| --- | --- | --- |
| Unit | Hàm chuyển trạng thái (mục 5.2): mọi cặp trạng thái đang có × trạng thái Agent báo | Đúng bảng 5.1; áp lại một bản ghi không đổi trạng thái và số liệu; dãy có một kết quả thật thì mọi thứ tự ra cùng trạng thái và số liệu cuối |
| HTTP | API Gateway với Agent Management giả, theo mẫu `alerts_test.go`: từng dòng ở bảng lỗi mục 6.5, thân 64 KiB | Đúng mã HTTP và mã lỗi |
| 2 | Tạo lệnh cho Agent online | Agent nhận frame; trạng thái đi tới Xong với đúng số tệp ngay ở bản tin cuối (Đ3) |
| 2 | Dừng Agent Management, Gateway, Agent ở từng dòng của mục 10.1 | Đúng một lần quét, đúng trạng thái cuối |
| 2 | Bỏ thông báo `agent.downlink`; Redpanda dừng lúc tạo | Agent nhận trong 90 giây |
| 2 | Phiên bị thay giữa lúc lấy lệnh | Phiên cũ bị từ chối, phiên mới nhận lệnh |
| 2 | Huỷ và `FetchCommands` cùng chờ một khoá dòng, theo cả hai thứ tự | Huỷ tới trước: đã huỷ, Agent không nhận. Lấy lệnh tới trước: 409, Agent nhận |
| 2 | Bản ghi kết quả đảo thứ tự, trùng, tới sau Không rõ kết quả, Hết hạn, Đã huỷ | Kết quả thật đầu tiên thắng (mục 5.2) |
| 2 | Bản tin sai header, sai Protobuf, mã không có, mã của Agent khác, `detail` không phải UTF-8, có byte NUL và dài 5.000 ký tự, `scan_id` dài 200 KiB, `command_id` của báo cáo quét không phải UUID | Bản tin sau vẫn được đọc; số đo đúng loại; trạng thái và số tệp vẫn được áp; phiên và luồng không dừng |
| 2 | PostgreSQL dừng 5 phút khi có kết quả chờ (Đ8) | Không mất bản tin; tiếp tục khi có lại |
| 2 | Xoá rồi tạo lại `agent.cmdresult` | Consumer tự đọc topic mới |
| 2 | Redpanda dừng lúc Agent báo kết quả | `RETRY_LATER`; kết quả tới sau, không mất |
| 2 | Agent Management, PostgreSQL hoặc Redpanda ngừng 25 giờ khi có lệnh Đang chạy; consumer `agent.scan` lỗi quyền liên tục | Lệnh không thành Không rõ kết quả trong giờ đầu sau khi mở lại; lỗi của consumer kia không chặn lượt quét |
| 2 | Agent treo có lệnh Đã gửi, không gửi frame nào | Phiên vẫn đóng sau 180 giây |
| 2 | Một Agent gửi dồn 10.000 bản ghi luồng 5 | Bị `RETRY_LATER`, không dừng luồng; Agent khác vẫn nhận kết quả trong 5 giây |
| 2 | Bộ quét đứng yên 1 giờ; Máy ngủ 10 giờ giữa lúc quét; Agent báo Đang chạy đều quá 7 ngày (Đ10) | Lỗi, lý do bộ quét; quét tiếp và Xong; Không rõ kết quả và tạo được lệnh mới |
| 2 | Đĩa Agent đầy lúc nhận lệnh; đĩa đầy hoặc hàng đợi đầy lúc quét xong, rồi có chỗ | Không quét, lệnh ở Đã gửi; lệnh thành Xong |
| 2 | Agent tạo hàng đợi mới khi kết quả chưa được `Ack` | Kết quả vẫn tới |
| 2 | Agent khai 33 loại lệnh và không khai hỗ trợ mã gỡ | Phiên vẫn mở, lệnh vẫn tới |
| 2 | Hạn 1 giờ: bật lại sau 30 phút và sau 2 giờ; đồng hồ Máy lệch một ngày; đồng hồ Gateway nhanh 4 phút | Quét; Hết hạn; hai đồng hồ lệch không đổi kết quả |
| 2 | Agent đã nhận rồi dừng, mở lại sau khi quá hạn (Đ4) | Không quét, Bị gián đoạn, đúng lý do |
| 2 | Đã gửi mà không có xác nhận (Đ5): hạn 7 ngày, nối lại ngày thứ 3; hạn 1 giờ, tạo lệnh mới sau 2 giờ; hạn 1 giờ, không ai làm gì | Gửi lại cùng mã; tạo được lệnh mới, lệnh cũ là Không rõ kết quả; thành Không rõ kết quả sau 24 giờ im lặng |
| 2 | Quét kéo dài 30 giờ, Agent báo lại mỗi 6 giờ | Vẫn Đang chạy |
| 2 | Hai người tạo cùng lúc cho một Máy; hai yêu cầu chung 50 Máy ngược thứ tự | Một lệnh mỗi Máy; không deadlock |
| 2 | Gửi lại cùng `batch_id`; cùng ID khác nội dung; cùng ID khác người | Kết quả cũ; 409; 409 |
| 2 | 100 Máy có bản cũ, đang quét, đã thu hồi, đã thay bản cài, ngoài phạm vi; 101 và 300 Máy | Đủ năm loại kết quả, đúng lý do; `COMMAND_TOO_MANY_TARGETS` |
| 2 | Người nhóm A gửi `agent_id` của nhóm B đang có lệnh Đã gửi quá hạn | `out_of_scope`; lệnh của nhóm B không đổi |
| 2 | Thu hồi khẩn cấp, thay bản cài, CLI khi có lệnh Chờ gửi và lệnh Đang chạy; làm lại với kiểm toán hỏng | Đã huỷ và Không rõ kết quả kèm lý do, cùng giao dịch; chứng chỉ vẫn bị thu hồi ở hai đường khẩn cấp và CLI; kiểm toán của thu hồi khẩn cấp được ghi bù khi kho lành lại |
| 2 | Thu hồi chạy đua với tạo lệnh | Không còn lệnh Chờ gửi nào cho Agent đã thu hồi |
| 2 | Kiểm toán hỏng lúc tạo và lúc huỷ | 503, không có lệnh, không đổi trạng thái |
| 2 | Chuyển Agent sang nhóm khác bằng SQL (Đ6; chưa có API tới Đợt 2); cài lại Máy bằng token của nhóm khác | Lệnh cũ theo nhóm mới; lệnh của bản cài cũ ở lại nhóm cũ |
| 2 | Mở bằng ID, huỷ, lọc theo nhóm, theo Máy, theo đợt, theo cảnh báo với tài khoản giới hạn nhóm | Lệnh ngoài phạm vi không lộ ra ở đường nào; mở, huỷ và lọc theo nhóm có dòng kiểm toán thất bại |
| 2 | Gọi thẳng gRPC với vai trò Read-only | `PERMISSION_DENIED` ở hai RPC ghi |
| 2 | Trang danh sách khi có lệnh mới chen vào | Không lặp, không sót |
| 2 | Lệnh đủ 365 ngày; lệnh chưa kết thúc cũ hơn 365 ngày (Đ7) | Bị xoá; được giữ |
| 2 | Agent bản cũ; Gateway bản cũ nhận loại thông báo mới; luồng 5 bị `UNSUPPORTED_VERSION` rồi Gateway mới quay lại | Không có frame lạ; phiên không đóng; kết quả được gửi |
| Vector | `scan_report` có nguồn lệnh, nguồn lịch, không có nguồn | `type_id` 1, 2, 0; có `command_uid` ở ca đầu |
| 2 | Báo cáo quét trùng, muộn, thiếu giờ, của Agent bản cũ | `last_scan` là lần mới nhất, không có giờ năm 1970 |
| 2 | Cắt kết nối của một giao dịch đang giữ khoá mà không đóng TCP | Khoá nhả sau 30 giây, lệnh khác chạy tiếp |
| 1 | Khôi phục database (Đ9): từng dòng ở bảng mục 10.3 với `keep` và với `cancel`; thiếu `EDR_RESTORE_COMMANDS`; cắt `agent.cmdresult` bằng `rpk topic trim-prefix` trước khi khôi phục; group chưa từng đọc bản tin nào; group còn thành viên | Không quét lần hai; thoát ngay và dịch vụ còn chạy; server gửi lại, Agent chỉ báo lại kết quả cũ; chạy tới cuối; script dừng, không đi tiếp |
| 2 | Database lùi về lúc lệnh Đang chạy, kết quả không còn trên topic | Không rõ kết quả sau 24 giờ, tạo được lệnh mới |
| 1 | Bản sao chụp trước `00024` nạp vào database sau `00024`; bản sao bị cắt cụt; bản sao của Alert Management | Nạp được, migration chạy lại được; hai ca sau thì script thoát, dịch vụ còn chạy, database giữ nguyên |
| 1 | Dừng Alert Management, Vector và ClickHouse rồi quét; dừng Agent Management rồi mở trang Lệnh | Lệnh vẫn Xong; trang báo lỗi và giữ dữ liệu đã tải |
| 1 | `lab-smoke`: quét KT-05 từ đầu tới cuối | Xong, có số tệp; cảnh báo từ phát hiện vẫn có như Phase 3 |
| 1 | `lab-console`: trang Máy, cảnh báo, nhiều Máy có Máy đã có lệnh, đổi kiểu quét sau một lần gửi lỗi, huỷ, Read-only (Đ1), bàn phím | Đạt; Read-only gọi thẳng API nhận 403 |
| 1 | `lab-upgrade`: nâng từ cuối Phase 3 và lùi lại | Agent cũ gửi sự kiện suốt quá trình |
| 1 | 200 lần bấm quét với Agent online | p95 của `edr_agent_command_receive_seconds` không quá 5 giây |

Trường `last_command_seq` (Đ2) có một ca: Agent gửi số bất kỳ, server gửi lệnh như thường. Không thử riêng: database lùi về bản cũ khi dịch vụ vẫn chạy (trái quy trình của ADR 0011), PostgreSQL dừng quá 7 ngày (chỉ là hạn lưu của topic), Identity & Access dừng (cơ chế chung của mọi trang), Agent Gateway dừng (đã nằm trong ca dừng từng bước).

## 13. Tài liệu sửa sau khi duyệt

- [04.3](../03-kien-truc-backend.md): mục 9.3 bước 5, 8, 9, 10; mục 9.4 (Agent Management đọc `agent.scan`); mục 11.3; mục 12.1 (topic, group), 12.2 (hạn lưu 365 ngày), 12.3 (Gateway nhận luồng 5); mục 16 (quy trình khôi phục); mục 18. Dòng Hiện trạng sửa ở ticket 12.
- [06.1](01-giao-tiep-agent-server.md): khối `uplink.proto`, `agent_downlink.proto`; quy tắc `UNSUPPORTED_VERSION` và trần 600 bản ghi của luồng 5; `last_command_seq`; quy trình khôi phục (Q50). Cùng `lab/mtls/uplink.proto`.
- [06.4](04-luoc-do-su-kien.md): khối `scan.proto`, ánh xạ Scan Activity, bảng quyền trên bus ở mục 1.
- [06.11](11-dang-ky-agent.md): khối `agent_management.proto`, `agent_administration.proto`; kết thúc lệnh khi thu hồi và thay bản cài; CLI `cert revoke` ghi kiểm toán.
- [06.23](23-danh-tinh-va-quan-tri.md): mục 1.2 đổi "đề xuất" thành đã chốt và sửa "lệnh Agent chưa nhận" thành "lệnh chưa gửi"; mục 3 thêm bốn tuyến, cùng OpenAPI nháp `.scratch/phase-1-danh-tinh/06-23-openapi.yaml`.
- [Kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md): việc 4.2 còn ghi `command_seq` và nối lệnh qua `scan_id`; bảng quyết định của Phase 4 còn ghi "LLD chưa viết".
- `CODING_STANDARDS.md`: ngoại lệ thứ bảy (Đ8).
- `GLOSSARY.md`: thêm **Đợt lệnh** (các lệnh tạo trong một yêu cầu); **Lệnh** và **Bị gián đoạn** thêm trường hợp đã nhận mà quá hạn trước khi chạy (Đ4); **Không rõ kết quả** thành "lệnh đã gửi xuống mà server thôi chờ kết quả, vì Agent im lặng quá lâu, không báo được nữa, hoặc database được khôi phục".
- `buf.yaml`, `scripts/proto-sync.sh`: ngoại lệ `reserved`; bản chép của `agent_command.proto` ở tài liệu này.
- [Spec Phase 4](../../.scratch/phase-4-policy-lenh/spec.md): Đ3, Đ4, Đ5, Đ10, lệnh đã gửi khi thu hồi, và loại kết quả thứ năm.
- Ticket: 03 (nhận từ 04 việc tạo topic và consumer kết quả; trạng thái hiện ở trang chi tiết lệnh), 04 (nhận từ 08 lần quét gần nhất), 05 (Agent tự dừng bộ quét, trần 600 bản ghi mỗi phút), 06 (Đ4, Đ5, trần 7 ngày, xoá theo hạn lưu), 07 (lệnh đã gửi khi thu hồi), 09 và 10 (loại thứ năm, trần 100 ở hộp thoại, khi nào chuyển sang trang Lệnh), 11 (chọn `keep` hay `cancel`, bản sao cũ hơn migration). `scripts/lab-smoke.sh` và `scripts/lab-events.sh` phải truyền `EDR_RESTORE_COMMANDS`.

## 14. Thứ tự làm

| Bước | Kết quả | Ticket |
| --- | --- | --- |
| 1 | Agent giả lập nghe frame bất cứ lúc nào, giữ phiên lâu dài | 02 |
| 2 | Migration, tạo lệnh, `FetchCommands`, frame `Command`, bản ghi `RECEIVED`, nút Quét ngay, trang chi tiết lệnh tự làm mới, địa chỉ mở thẳng một Máy. Topic và consumer kết quả có từ bước này để hiện được Đã nhận | 03 |
| 3 | Đang chạy, Xong, Lỗi; `agent.scan` và lần quét gần nhất; VRL | 04 |
| 4 | Dừng từng bước, gửi lại, Bị gián đoạn, trần cho một Agent | 05 |
| 5 | Hạn, im lặng, trần 7 ngày, kết quả muộn, xoá theo hạn lưu | 06 |
| 6 | Huỷ, kết thúc lệnh khi thu hồi, nút Huỷ ở trang chi tiết | 07 |
| 7 | Danh sách lệnh và bộ lọc, lịch sử lệnh trên trang Máy | 08 |
| 8 | Nhiều Máy, gửi lại cùng yêu cầu | 09 |
| 9 | Từ cảnh báo | 10 |
| 10 | Khôi phục database | 11 |
| 11 | Nghiệm thu đợt | 12 |

## 15. Việc còn mở

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Mười điểm cần duyệt** ở mục 1.2. **Đã chốt** (người dùng, 25/12/2026): duyệt cả mười. | Mục 1.2 | Người dùng | Trước ticket 02 |
| 2 | **Agent thật có tính được giờ server qua đồng hồ đơn điệu, kể cả lúc Máy ngủ không.** Agent giả lập làm được. Không làm được thì Đ4 chỉ kiểm được ngay sau khi mở phiên. Cũng cần biết bộ quét có báo được tiến độ trong một tệp lớn và có dừng được khi treo không (Đ10). | Mục 7 | Đội Agent | Khi có Agent thật |
| 3 | **Trần số lệnh trong một lần `FetchCommands`.** Đợt 1 có nhiều nhất một lệnh mỗi bản cài. Lệnh khôi phục tệp có thể nhiều hơn. | Mục 6.3 | Người viết | LLD Đợt 3 (ticket 26) |

## 16. Kiểm tra bản nháp

**Đã chạy (25/12/2026)**, mọi khối trích thẳng từ tài liệu này sau khi sửa theo review, trên container dùng một lần:

- **SQL**, PostgreSQL 16.16 đã có migration `00001`–`00023`. Migration `00024` chạy lên, xuống, lên lại bằng role migration. Các câu ở mục 4.2, 5.3, 5.4 chạy bằng role `agent_management_runtime`:
  - Hai người tạo cùng lúc cho một Máy: 30 lượt, mỗi lượt một lệnh. Hai yêu cầu chung 50 Máy ngược thứ tự: 20 lượt, không deadlock. Bốn lần gửi cùng `batch_id` song song: cùng một kết quả.
  - Huỷ chạy đua với lấy lệnh: 200 lượt, 151 lượt huỷ được và không có lệnh nào được trả, 49 lượt đã gửi. Thu hồi chạy đua với tạo lệnh: 100 lượt, không sót lệnh nào chưa kết thúc.
  - Gộp câu (2) và (3) của mục 4.2 thì vẫn thấy chứng chỉ còn hiệu lực sau khi nó đã bị thu hồi. Vì vậy phải tách hai câu.
  - Chín ca hạn, im lặng và trần 7 ngày ra đúng trạng thái ở mục 5.1. Đủ năm loại kết quả từng Máy. Người ngoài nhóm không đổi được lệnh của nhóm khác. Thu hồi kết thúc cả bốn trạng thái chưa xong, kể cả khi dòng kiểm toán lỗi. Role runtime không sửa được hạn, người tạo và băm yêu cầu.
  - Với 201.347 lệnh và 2.815 Agent: hai câu quét hạn dưới 1 ms, trang danh sách trong trường hợp xấu nhất (nhóm không có lệnh nào) 0,7 giây. Với 141.625 lệnh, tính `commands_waiting` cho 256 phiên đều có hỗ trợ mất 19 ms.
- **Khôi phục**: bản sao chụp trước `00024` nạp vào database sau `00024` theo cách ở mục 10.3 bước 1. Lược đồ và quyền giống hệt bản gốc, migration `00024` chạy lại được, lỗi giữa chừng thì database giữ nguyên. Cách hiện nay báo lỗi khoá ngoại. Cắt cụt bản sao ở 24 chỗ thì bước đọc thử chặn cả 24.
- **Protobuf** ghép vào bản chép của `proto/`, buf 1.74.0: `buf lint` và `buf build` đạt. `buf breaking` chỉ báo `RESERVED_MESSAGE_NO_DELETE` trên `GatewayFrame`; thêm ngoại lệ ở mục 6.1 thì đạt. Có ngoại lệ rồi, thử xoá một trường và đổi kiểu một trường trong cùng tệp vẫn bị báo.
- **VRL** ghép vào bản chép của `event-normalize-scan.vrl`, Vector 0.54.0 với descriptor mới: một ca cho ba nguồn ở mục 6.2 và cả 16 ca đang có đều đạt. Descriptor cũ đọc được báo cáo có trường mới, ra `type_id` 0.
- **Redpanda** v26.3.1, do review chạy: `rpk group seek` trả mã 0 kể cả khi bị từ chối vì group còn thành viên; lệnh ở mục 10.3 bước 3 đặt được offset cho cả group chưa từng đọc; topic xoá rồi tạo lại thì group đọc từ đầu topic mới.

**Review độc lập (25/12/2026), ba vòng.** Vòng một: một agent soát cả tài liệu, rồi bốn agent soát theo bốn góc (sự cố và tranh chấp, khớp với mã, quyền và trần, đủ yêu cầu). Vòng hai, trên bản đã sửa: ba agent (thiết kế có đúng không, người viết mã, người duyệt). Vòng ba: hai agent chỉ tìm lỗi mất dữ liệu, sai quyền, kẹt và chỗ mâu thuẫn. Mỗi phát hiện của các agent chia góc được một agent khác kiểm lại. Không có lỗi nghiêm trọng. Đã sửa, mỗi lỗi có ca ở mục 12:

- Vòng một: lệnh kẹt khi bộ quét treo, đổi được lệnh của nhóm khác, dữ liệu của Agent không có trần, một Agent làm chậm mọi Agent, lúc server ngừng bị tính là im lặng, bản sao cũ không nạp được, script khôi phục dừng giữa chừng, thiếu kiểm toán khi từ chối.
- Vòng hai: bản sao bị cụt làm database bị ghi dở, group chưa từng đọc làm script dừng nhầm, lệnh kết thúc vì thu hồi không nói lý do, lỗi của consumer khác chặn lượt quét im lặng.
- Vòng ba: không còn lỗi mất dữ liệu, sai quyền hay kẹt ở mức vừa trở lên. Đã sửa: Máy ngủ khi đang quét bị báo Lỗi, đĩa đầy lúc quét xong, nạp nhầm bản sao của dịch vụ khác, và 12 chỗ chữ không khớp nhau.

**Đã chạy với mã thật (25/12/2026, ticket 05–12)**, trên lab Compose với Agent giả lập:

- **Thời gian** (Q32): 200 lệnh cho bốn Agent online, cả 200 tới Agent trong 5 giây. Chặn quyền ghi `agent.downlink` để mất thông báo: ba lần đo, Agent nhận sau tối đa 22, 18 và 18 giây, ngưỡng là 90.
- **Khôi phục** (mục 10.3): `keep` và `cancel`, mỗi lần có lệnh chờ gửi, đang chạy, đã huỷ và tạo sau lúc sao lưu. Không Máy nào quét lần hai. Script thoát khi thiếu lựa chọn, bản sao bị cụt hoặc của dịch vụ khác, và dừng khi group còn thành viên. Tắt đột ngột Agent Management thì script chờ group hết hạn phiên rồi đi tiếp.
- **Nâng cấp** (mục 11) từ cuối Phase 3: Agent bản cũ gửi sự kiện được sau từng bước, cả lúc nâng và lúc lùi. Bản sao chụp ở Phase 3 nạp được. Agent giữ kết quả qua lúc Gateway và Agent Management lùi về bản cũ.
- **Kho dừng**: Alert Management, Vector và ClickHouse dừng thì lệnh vẫn quét xong.

**Chưa chạy:** EDR Agent thật trên Windows (việc mở 2).
