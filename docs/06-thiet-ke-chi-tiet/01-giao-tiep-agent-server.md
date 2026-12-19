# 06.1 – Giao tiếp agent ↔ server

**HLD cha** [04.3 v0.7, mục 2–3, 7, 9.1–9.3, 9.5–9.7, 10–11 và 12.3](../03-kien-truc-backend-ban-01-04.html)  
**Phía agent** [04.2 v0.11, mục 7.2, 8.1 và 11](../02-kien-truc-agent-windows-ban-01-04.html)  
**Trạng thái** Bản nháp cho phần uplink. Thiết kế cần Techlead review và thử R9.  
**Thay đổi 07/12/2026** Sửa theo việc còn mở 1–3 và 5–7; đề xuất của người viết, chưa chốt. (1) Đánh số theo bản ghi: lô mang `first_seq`, `count`; agent được chia lô lại khi gửi lại; bỏ fingerprint của lô đã xác nhận. (2) `queue_epoch` trong `Hello`; đối chiếu mốc khi mở phiên, gồm ca agent tạo lại hàng đợi và ca mốc server lùi. (3) `GapNotice` khai báo khoảng đã bỏ; bảng `agent_receive_gap`. (4) `Hello` gửi phiên bản từng mục policy. (5) `RejectCode`, `SessionClosed` kèm lý do đóng phiên; giữ chỗ số trường 10–19 cho chiều xuống. (6) Thêm mục "Một cổng cho đăng ký, phiên và tải gói"; chứng chỉ đã thu hồi qua được bắt tay để nhận `CERT_REVOKED`. (7) Thêm mục "Đối chiếu với các mục 06.1 được dẫn" cho việc mở 4. Sửa theo: mọi mục của tài liệu này. 06.4 (mục 2, 5, 6) và LLD 9.1 (mục 2–6) đã sửa theo trong cùng ngày, xem dòng thay đổi của từng tài liệu. Kế hoạch (mục 1, việc 2.1, 2.4, 7.3 và mục 4) cũng đã sửa theo. Chưa sửa theo: 04.3 mục 9.4 bước 5 (Agent Management bỏ trùng kết quả quét theo `(agent_id, số thứ tự)`; đề xuất theo `event_id` ở 06.4 việc mở 5).  
**Thay đổi 09/12/2026** Đề xuất của người viết, chưa chốt. (1) Proto lab của mục "Protobuf tối thiểu cho lab" được đưa vào repo tại `proto/edr/lab/uplink/v1/uplink.proto`, giữ nguyên tên, số trường, enum và dải `reserved`; `buf lint` cần ba ngoại lệ cho tên đã có (việc mở 8). Sửa theo: mục "Protobuf tối thiểu cho lab", việc mở 8. Chưa sửa theo: không còn chỗ nào trong 06.1. (2) Comment dải `reserved 10 to 19` của `AgentFrame` ghi "chiều xuống" cho một frame đi lên; sửa thành "để agent báo đã nhận policy, lệnh được đẩy xuống", chỉ đổi comment, không đổi hợp đồng. Sửa theo: mục "Protobuf tối thiểu cho lab", `lab/mtls/uplink.proto`, proto của repo. Chưa sửa theo: không còn chỗ nào. (3) Ticket 06 của Phase 0 code phần phiên: `Hello` → `OpenSession` ở Agent Management → `HelloResult`, lô → `Ack` hoặc `Reject`, heartbeat. `Ack` trả sau khi kiểm lô và ghi mốc, chưa ghi Redpanda (việc 2.1). Bảng `agent_receive_cursor` nằm trong database của Agent Gateway theo spec Phase 0, khác mục "Phạm vi và quyết định" và "Tiến độ nhận PostgreSQL" (Agent Management sở hữu). Sửa theo: việc mở 9. Chưa sửa theo: hai mục vừa nêu, chờ việc mở 9 chốt. (4) Phase 0 chưa xử lý `GapNotice`, chưa đối chiếu `queue_epoch` và `last_seen_ack` (Phase 2): `HelloResult` trả mốc server; agent đổi epoch hoặc gửi `GapNotice` thì nhận `SessionClosed` `PROTOCOL_ERROR`. Hành vi tạm chỉ ở Phase 0: `PROTOCOL_ERROR` làm agent dừng nối lại, thay vì `SERVER_UNAVAILABLE` làm agent nối lại mãi mà không qua được. Sửa theo: không cần sửa thân tài liệu, vì Phase 2 làm đúng bảng "Mở phiên và đối chiếu mốc". Chưa sửa theo: không còn chỗ nào. (5) Gateway đóng phiên khi ba chu kỳ heartbeat không nhận frame nào, bằng status `DEADLINE_EXCEEDED` vì `CloseReason` không có lý do hợp; chu kỳ mặc định 30 giây, tối thiểu 1 giây vì `HelloResult` ghi theo giây. Agent giả lập gửi `Heartbeat` theo chu kỳ đó. Sửa theo: việc mở 10. Chưa sửa theo: bảng "Lỗi và hành vi reconnect", chờ việc mở 10 chốt. (6) Phase 0 chỉ nhận `TelemetryBatchV1` (`payload_version` 1) trên luồng telemetry; kiểu khác nhận `UNSUPPORTED_VERSION`. `first_seq` < 1, `count` 0, bản ghi không có `body` nhận `INVALID_BATCH`. Sửa theo: không cần sửa, khớp bảng "Lỗi và hành vi reconnect". Chưa sửa theo: không còn chỗ nào. (7) Code tải gói của việc 0.2 (điều kiện 5): `GET /pkg/agent/{version}/{file}` trên cùng listener, đọc từ thư mục gói Gateway mount qua `os.Root` nên không thoát ra ngoài thư mục; không có chứng chỉ agent trả `401`; tên có `..`, `/`, `\` hoặc bắt đầu bằng dấu chấm, và tệp không có, trả `404`. Gói Phase 0 là tệp lab, chưa ký. Agent giả lập tải vào tệp `.part`, tải tiếp bằng `Range: bytes=<đã có>-` kèm `If-Range` là `Last-Modified` của lần tải trước, nên gói đã đổi thì tải lại từ đầu. Sửa theo: mục "Một cổng cho đăng ký, phiên và tải gói" (thêm đường dẫn, mã `401`, `404` và `If-Range`, ghi là chưa chốt), việc mở 11. Chưa sửa theo: không còn chỗ nào. Chưa code: `503` kèm `Retry-After` khi quá giới hạn tải đồng thời (việc mở 11); `403` cho chứng chỉ đã thu hồi (cùng việc thu hồi chứng chỉ). (8) Code thu hồi chứng chỉ của việc 0.2 (điều kiện 4), giải quyết phần `403` còn thiếu ở mục (7): Gateway tra số sê-ri trong danh sách thu hồi giữ ở bộ nhớ, nạp và làm mới theo 06.11 mục "Danh sách thu hồi ở Gateway"; phiên đang mở nhận `SessionClosed` `CERT_REVOKED` trong một chu kỳ hỏi, `GET /pkg/…` nhận `403`, Enroll nhận `CERT_REVOKED`. Gateway chưa nạp danh sách lần đầu, hoặc không làm mới được quá tuổi tối đa của danh sách (06.11), thì tải gói trả `503` kèm `Retry-After`. Sửa theo: không cần sửa, khớp mục "Một cổng cho đăng ký, phiên và tải gói". Chưa sửa theo: không còn chỗ nào. (9) Test restart của agent giả lập (việc 0.4): bị giết giữa lúc ghi, tắt trước khi ghi `Ack`, xoá tệp trạng thái. Hai điều 06.1 yêu cầu chưa kiểm được qua seam ở Phase 0, ghi ở việc mở 12. Sửa theo: việc mở 12. Chưa sửa theo: không còn chỗ nào.

**Thay đổi 19/12/2026** Đã chốt cho triển khai backend và Agent giả lập Phase 1 (người dùng, 19/12/2026). Sửa theo: [bổ sung Phase 1 đã duyệt](../../.scratch/phase-1-danh-tinh/ban-nhap-06-1-phien-agent.md) quy định mở và đối chiếu phiên, tình trạng Máy, bí mật mã gỡ và đường proxy của lab theo 04.3 v0.8. Chưa sửa theo: 04.2, hợp đồng dùng chung và bài kiểm R9. Cam kết ghi bền và thay đổi mốc nhận thuộc việc 2.1. Các khối Protobuf trong tài liệu này mô tả hợp đồng lab đang chạy ở Phase 0. Đọc phần bổ sung cho thiết kế Phase 1, kể cả khi hành vi Phase 0 trong tài liệu này khác với bản bổ sung.

## Phạm vi và quyết định

Gateway kết thúc mTLS. Agent Management sở hữu danh tính, phiên đang hoạt động và tiến độ nhận bền trong PostgreSQL. Agent Gateway sở hữu kết nối sống và ghi bus. Sau khi đăng ký qua TLS chỉ xác thực server, agent dùng chứng chỉ riêng và gửi `Hello` để mở phiên. Mã số trường protobuf và gRPC stream dưới đây dành cho simulator. 04.3 để ngỏ transport thật ở R9, vì vậy kiểu nghiệp vụ và quy tắc retry có thể được dùng qua framing khác sau khi đối chiếu.

Bản nháp này đặc tả phần dùng cho [luồng 9.1](09-01-xu-ly-su-kien.md). CA, phát hành chứng chỉ và token thuộc 06.11. Payload đầy đủ của policy, lệnh, cập nhật và `agent.status` được mở rộng theo LLD của từng tính năng. Quy tắc số thứ tự, khoảng thiếu và đóng phiên ở đây là đề xuất của người viết, chưa chốt. Schema dùng chung với agent do Techlead giữ ([04.3, mục 3 và 12.3](../03-kien-truc-backend-ban-01-04.html)).

## Hợp đồng gửi và mở lại phiên

| Dữ liệu | Nguồn sự thật và quy tắc |
| --- | --- |
| `agent_id` | Gateway trích từ chứng chỉ đã xác thực, rồi gọi Agent Management. Client không cấp danh tính bằng metadata hay nội dung batch. |
| Nhóm | Agent Management cung cấp nhóm lúc giữ chỗ lần đầu. Lần gửi lại, kể cả khi agent chia lô khác, giữ nhóm và thời điểm nhận đã chụp vào envelope để dữ liệu và quyền đọc nhất quán. |
| Phiên | `OpenSession` cấp ID phiên. Agent Management kiểm phiên hiện tại trước mỗi lần giữ chỗ và lưu tiến độ. Phiên thay thế làm ID cũ mất hiệu lực; phiên cũ nhận `SessionClosed` kèm lý do. |
| Hàng đợi | `queue_epoch` là 16 byte ngẫu nhiên agent sinh khi tạo hàng đợi gửi, gửi trong `Hello`. Mọi luồng của một hàng đợi dùng chung epoch. Gateway gắn epoch vào envelope. Epoch mới nghĩa là hàng đợi cũ đã mất: số thứ tự bắt đầu lại từ 1 mà không bị coi là bản gửi lại. |
| Số thứ tự | Đánh theo từng bản ghi, mỗi luồng một dãy liền mạch bắt đầu từ 1. Khoá logic của một bản ghi là `(agent_id, queue_epoch, stream, record_seq)`. Lô mang `first_seq` và `count`; phần tử thứ i của lô có số `first_seq + i`. Agent giữ nguyên byte và số của từng bản ghi tới khi có `Ack`, nhưng được chia lô lại khi gửi lại. Mỗi luồng có tối đa một lô hoặc `GapNotice` chưa nhận `Ack` trong lab. |
| `HelloResult` | Trả giờ server, chu kỳ heartbeat và mốc đã ghi bền liên tục của từng luồng, sau khi đối chiếu epoch và mốc agent báo (mục "Mở phiên và đối chiếu mốc"). Agent bỏ khỏi hàng đợi các bản ghi tới mốc đó và gửi tiếp từ bản ghi kế tiếp. |
| `Ack` | Lũy kế theo từng luồng: số lớn nhất đã nhận liền mạch. Gateway chỉ trả mốc mới sau khi broker xác nhận ghi và mốc đã được lưu bền. ClickHouse và SOC có thể xử lý sau. |
| Khoảng thiếu | Agent bỏ bản ghi đã cấp số, ví dụ khi hàng đợi đầy thì bỏ telemetry cũ nhất ([04.2, mục 11](../02-kien-truc-agent-windows-ban-01-04.html)), thì gửi `GapNotice` cho khoảng ngay sau mốc. Server ghi khoảng mất và dời mốc, nên không khoảng thiếu nào làm luồng đứng yên. Bản ghi đã khai báo bỏ không được gửi lại. |

### Protobuf tối thiểu cho lab

Các message dưới đây đủ đặc tả envelope, phát lại, khoảng thiếu, đóng phiên và một mẫu telemetry đăng nhập. Transport lab dùng gRPC hai chiều trên mTLS sau khi simulator có chứng chỉ CA lab. Các số trường của sản phẩm cần được đối chiếu theo 06.1 chính thức trước khi ghép agent thật. Bản nháp chưa có simulator nào dùng, nên số trường được sửa thẳng. Từ khi simulator dùng proto này, áp quy tắc tiến hoá protobuf cho mọi phiên bản lab, gồm giữ số trường cũ và đánh dấu `reserved` khi bỏ trường. [Protocol Buffers, cập nhật message](https://protobuf.dev/programming-guides/proto3/#updating)

```proto
// Hợp đồng lab giữa EDR Agent (hoặc agent giả lập) và Agent Gateway: mở phiên,
// gửi dữ liệu lên theo lô có số thứ tự, xác nhận, khai báo khoảng đã bỏ, đóng
// phiên.
//
// Nguồn: LLD 06.1 (docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md),
// mục "Protobuf tối thiểu cho lab". Tên, số trường, giá trị enum và dải
// reserved giữ đúng 06.1; đổi ở đây thì đổi ở 06.1 và lab/mtls/uplink.proto
// cùng lúc. Package có chữ "lab" vì schema chung với agent do Techlead giữ
// (04.3 mục 12.3; ADR 0003).
//
// Quy tắc tiến hoá: không đổi số hay kiểu của trường đã có; bỏ trường thì
// đánh dấu reserved. CI chạy "buf breaking" để chặn thay đổi phá tương thích.
//
// Ngoại lệ lint so với quy tắc STANDARD của buf (buf.yaml; 06.1 việc mở 8):
// service AgentSession không có hậu tố "Service", và RPC Connect dùng
// AgentFrame/GatewayFrame thay vì ConnectRequest/ConnectResponse, vì tên đã
// có trong 06.1 và tài liệu phía agent.
syntax = "proto3";

package edr.lab.uplink.v1;

// Luồng dữ liệu agent gửi lên. Mỗi luồng có dãy số thứ tự riêng và ứng với
// một loại tin ở 04.3 mục 12.3; cùng với UplinkBatch.payload_version, luồng
// quyết định kiểu của UplinkBatch.payload.
enum Stream {
  // Giá trị mặc định của proto3, không hợp lệ khi gửi.
  STREAM_UNSPECIFIED = 0;
  // Telemetry (TelemetryBatch). Lab v1 chỉ nhận luồng này.
  STREAM_TELEMETRY = 1;
  // Cảnh báo do agent sinh (AlertBatch); giữ chỗ.
  STREAM_ALERT = 2;
  // Kết quả quét (ScanResult); giữ chỗ.
  STREAM_SCAN = 3;
  // Trạng thái agent (Status); giữ chỗ.
  STREAM_STATUS = 4;
  // Kết quả lệnh (CommandResult); giữ chỗ.
  STREAM_COMMAND_RESULT = 5;
}

// Mốc của một luồng: số thứ tự lớn nhất đã được xác nhận liền mạch.
message Cursor {
  // Luồng của mốc. Thiếu thì không biết mốc thuộc dãy số nào.
  Stream stream = 1;
  // Số thứ tự cuối đã xác nhận; 0 = chưa có bản ghi nào. Agent bỏ khỏi
  // hàng đợi mọi bản ghi có số nhỏ hơn hoặc bằng mốc này.
  int64 acked_seq = 2;
}

// Phiên bản agent đang áp cho một mục policy (tên mục theo LLD luồng 9.3).
message PolicySectionVersion {
  // Tên mục policy. Lab gửi danh sách rỗng.
  string section = 1;
  // Phiên bản mục đang áp; server so để biết cần đẩy policy mới không.
  int64 version = 2;
}

// Frame đầu tiên agent gửi sau khi mở Connect. Thiếu hoặc sai khuôn dạng thì
// Gateway đóng phiên bằng CLOSE_REASON_PROTOCOL_ERROR.
message Hello {
  // UUID agent sinh lúc cài. Phiên mới cùng install_id thay phiên cũ
  // (CLOSE_REASON_REPLACED).
  string install_id = 1;
  // GUID máy Windows; dùng để nhận ra máy nhân bản
  // (CLOSE_REASON_DUPLICATE_SESSION).
  string machine_guid = 2;
  // Phiên bản EDR Agent, dạng semver. Server dùng để biết bản nào cần nâng cấp.
  string agent_version = 3;
  // Số thứ tự lệnh cuối agent đã nhận; server gửi tiếp từ sau số này (LLD
  // luồng 9.3).
  int64 last_command_seq = 4;
  // Phiên bản từng mục policy đang áp; server đẩy mục nào lệch.
  repeated PolicySectionVersion policy_versions = 5;
  // Phiên bản gói nội dung (chữ ký, luật) đang dùng.
  string content_version = 6;
  // Mốc agent thấy lần cuối cho từng luồng. Server đối chiếu với mốc của mình
  // để phát hiện mốc server lùi (06.1 mục "Mở phiên và đối chiếu mốc").
  repeated Cursor last_seen_ack = 7;
  // Định danh hàng đợi của agent, đúng 16 byte. Đổi khi agent tạo lại hàng
  // đợi; server thấy đổi thì biết dãy số bắt đầu lại.
  bytes queue_epoch = 8;
  // Agent có thể lưu và xác nhận bí mật mã gỡ trên phiên này.
  bool supports_uninstall_secret = 9;
}

// Trả lời Hello. Gateway gửi sau khi OpenSession xong và trước khi nhận lô.
message HelloResult {
  // Giờ server, để agent ước lượng độ lệch đồng hồ.
  int64 server_time_unix_ms = 1;
  // Chu kỳ agent gửi Heartbeat khi không có dữ liệu. Thiếu heartbeat quá lâu
  // thì Gateway coi kết nối đã chết.
  uint32 heartbeat_interval_seconds = 2;
  // Mốc server đã nhận cho từng luồng; agent gửi tiếp từ mốc + 1.
  repeated Cursor received = 3;
  // Chỉ có khi Agent khai hỗ trợ; PENDING được theo ngay bởi một offer.
  UninstallSecretSession uninstall_secret_session = 4;
}

// Trạng thái cấp bí mật của phiên đã thương lượng trong HelloResult.
enum UninstallSecretState {
  UNINSTALL_SECRET_STATE_UNSPECIFIED = 0; // Không gửi trong phiên đã thương lượng.
  UNINSTALL_SECRET_STATE_PENDING = 1; // Đã chuẩn bị offer, chờ xác nhận lưu.
  UNINSTALL_SECRET_STATE_ACKNOWLEDGED = 2; // Server đã ghi nhận xác nhận lưu.
  UNINSTALL_SECRET_STATE_LOST = 3; // Agent báo mất sau xác nhận, chờ xử lý việc 4.3.
  UNINSTALL_SECRET_STATE_DEFERRED = 4; // Đường cấp tạm lỗi, thử lại vào phiên sau.
}

// Metadata để Agent phân biệt chưa hỗ trợ, sắp có offer và trạng thái đã lưu.
message UninstallSecretSession {
  UninstallSecretState state = 1; // Trạng thái từ Agent Management hoặc lỗi tạm tại Gateway.
  uint64 secret_version = 2; // Phiên bản bí mật; 0 chỉ khi DEFERRED.
}

// Gateway gửi sau HelloResult có PENDING, chỉ trên cùng stream.
message UninstallSecretOffer {
  uint64 secret_version = 1; // Trùng phiên bản trong HelloResult, để Agent lưu và báo lại.
  bytes secret = 2; // 32 byte từ Agent Management, chỉ chuyển qua mTLS.
}

// Kết quả Agent quan sát được tại vùng lưu bí mật trên Máy.
enum UninstallSecretReportKind {
  UNINSTALL_SECRET_REPORT_KIND_UNSPECIFIED = 0; // Mặc định, từ chối khi nhận.
  UNINSTALL_SECRET_REPORT_KIND_STORED = 1; // Agent đã lưu an toàn đúng phiên bản.
  UNINSTALL_SECRET_REPORT_KIND_LOST = 2; // Agent xác định đã mất phiên bản từng được xác nhận.
}

// Agent gửi độc lập với uplink telemetry, không chứa lại giá trị bí mật.
message UninstallSecretReport {
  uint64 secret_version = 1; // Phiên bản từ offer hoặc trạng thái ACKNOWLEDGED.
  UninstallSecretReportKind kind = 2; // Kết quả Agent đã kiểm tại Máy.
}

// Một lô bản ghi liên tiếp của một luồng.
message UplinkBatch {
  // Luồng của lô.
  Stream stream = 1;
  // Số thứ tự của bản ghi đầu, ≥ 1. Phần tử thứ i của payload là bản ghi
  // first_seq + i.
  int64 first_seq = 2;
  // Số bản ghi trong lô, ≥ 1; phải bằng số phần tử của payload, nếu không
  // Gateway từ chối bằng REJECT_CODE_INVALID_BATCH.
  uint32 count = 3;
  // Phiên bản kiểu của payload (ví dụ 1 = TelemetryBatchV1). Gateway từ chối
  // phiên bản chưa hỗ trợ bằng REJECT_CODE_UNSUPPORTED_VERSION.
  uint32 payload_version = 4;
  // Payload protobuf đã tuần tự hoá, kiểu do stream và payload_version chọn.
  // Lab giới hạn 256 KiB và 256 bản ghi mỗi lô.
  bytes payload = 5;
}

// Lý do agent bỏ bản ghi trước khi gửi được.
enum GapReason {
  // Giá trị mặc định của proto3, không hợp lệ khi gửi.
  GAP_REASON_UNSPECIFIED = 0;
  // Hàng đợi tại máy đầy, agent bỏ bản ghi cũ nhất.
  GAP_REASON_QUEUE_FULL = 1;
}

// Agent khai báo một khoảng số thứ tự đã bỏ, để server ghi khoảng mất thay vì
// chờ mãi. Chỉ gửi khi khoảng bắt đầu đúng ở mốc + 1.
message GapNotice {
  // Luồng của khoảng.
  Stream stream = 1;
  // Số đầu của khoảng đã bỏ (= mốc + 1).
  int64 first_seq = 2;
  // Số cuối của khoảng đã bỏ; sau khi chấp nhận, mốc server nhảy tới đây.
  int64 last_seq = 3;
  // Số bản ghi đã bỏ, để console báo mức mất dữ liệu.
  uint64 dropped_records = 4;
  // Vì sao bỏ.
  GapReason reason = 5;
}

// Xác nhận tới mốc này; agent được xoá bản ghi khỏi hàng đợi. Theo thiết kế,
// Gateway chỉ gửi sau khi bus đã ghi bền lô (04.3 mục 11.2; kế hoạch việc
// 2.1). Phase 0 chưa có bus: Gateway gửi khi nhận lô hợp lệ, nên Ack ở Phase 0
// chưa bảo đảm dữ liệu đã ghi bền (kế hoạch, thay đổi 08/12/2026).
message Ack {
  // Mốc mới của luồng.
  Cursor received = 1;
}

// Lý do Gateway từ chối một lô hoặc một GapNotice. Phiên vẫn mở.
enum RejectCode {
  // Giá trị mặc định của proto3, không bao giờ được gửi.
  REJECT_CODE_UNSPECIFIED = 0;
  // Lỗi tạm thời phía server; gửi lại sau retry_after_ms.
  REJECT_CODE_RETRY_LATER = 1;
  // Lô bắt đầu sau mốc + 1; gửi lại từ expected_seq.
  REJECT_CODE_SEQ_GAP = 2;
  // Cùng khoảng số nhưng nội dung khác bản đang giữ chỗ; dừng luồng để đối soát.
  REJECT_CODE_SEQ_CONFLICT = 3;
  // payload_version chưa được hỗ trợ.
  REJECT_CODE_UNSUPPORTED_VERSION = 4;
  // Lô sai cấu trúc, count không khớp hoặc vượt giới hạn.
  REJECT_CODE_INVALID_BATCH = 5;
  // GapNotice không bắt đầu ở mốc + 1 hoặc khoảng sai.
  REJECT_CODE_INVALID_GAP = 6;
}

// Từ chối một lô hoặc một GapNotice.
message Reject {
  // Luồng của lô bị từ chối.
  Stream stream = 1;
  // first_seq của lô bị từ chối, để agent biết lô nào.
  int64 first_seq = 2;
  // Lý do; agent rẽ nhánh theo mã này.
  RejectCode code = 3;
  // Số server chờ tiếp theo (cho SEQ_GAP, INVALID_GAP).
  int64 expected_seq = 4;
  // Thời gian chờ tối thiểu trước khi gửi lại (cho RETRY_LATER); 0 = không chờ.
  uint32 retry_after_ms = 5;
}

// Lý do Gateway đóng phiên.
enum CloseReason {
  // Giá trị mặc định của proto3, không bao giờ được gửi.
  CLOSE_REASON_UNSPECIFIED = 0;
  // Phiên mới cùng install_id đã thay phiên này; không nối lại từ phiên này.
  CLOSE_REASON_REPLACED = 1;
  // Máy khác dùng cùng chứng chỉ (máy nhân bản); server tạo cảnh báo.
  CLOSE_REASON_DUPLICATE_SESSION = 2;
  // Chứng chỉ đã bị thu hồi; xử lý như lệnh huỷ đăng ký.
  CLOSE_REASON_CERT_REVOKED = 3;
  // Agent đã bị huỷ đăng ký.
  CLOSE_REASON_UNENROLLED = 4;
  // Server tạm không phục vụ được; nối lại sau retry_after_ms.
  CLOSE_REASON_SERVER_UNAVAILABLE = 5;
  // Gateway dừng có kế hoạch; nối lại gateway khác hoặc chờ.
  CLOSE_REASON_SERVER_SHUTDOWN = 6;
  // Agent vi phạm giao thức (frame đầu không phải Hello, frame quá lớn…).
  CLOSE_REASON_PROTOCOL_ERROR = 7;
}

// Frame cuối Gateway gửi trước khi đóng stream.
message SessionClosed {
  // Vì sao đóng; agent quyết định có nối lại không theo lý do này.
  CloseReason reason = 1;
  // Thời gian chờ tối thiểu trước khi nối lại; 0 = không chờ.
  uint32 retry_after_ms = 2;
}

// Agent gửi khi không có dữ liệu, để giữ kết nối và báo còn sống.
message Heartbeat {}

// Frame từ agent lên Gateway trong Connect.
message AgentFrame {
  // Đúng một loại tin mỗi frame.
  oneof body {
    // Frame đầu tiên của phiên.
    Hello hello = 1;
    // Lô dữ liệu.
    UplinkBatch batch = 2;
    // Báo còn sống.
    Heartbeat heartbeat = 3;
    // Khai báo khoảng đã bỏ.
    GapNotice gap_notice = 4;
    // Báo đã lưu hoặc báo mất trên chính stream đã thương lượng.
    UninstallSecretReport uninstall_secret_report = 5;
  }
  // 10–19: dành cho LLD luồng 9.3, để agent báo đã nhận policy, lệnh được đẩy xuống.
  reserved 10 to 19;
}

// Frame từ Gateway xuống agent trong Connect.
message GatewayFrame {
  // Đúng một loại tin mỗi frame.
  oneof body {
    // Trả lời Hello.
    HelloResult hello_result = 1;
    // Xác nhận tới mốc (xem Ack về mức bảo đảm ở Phase 0).
    Ack ack = 2;
    // Từ chối một lô hoặc GapNotice.
    Reject reject = 3;
    // Đóng phiên.
    SessionClosed session_closed = 4;
    // Bí mật của Agent đã được xác thực, chỉ gửi sau HelloResult có PENDING.
    UninstallSecretOffer uninstall_secret_offer = 5;
  }
  // 10–19: chiều xuống, dành cho LLD luồng 9.3, 9.5 và 9.7
  // (PolicyUpdate, Command, PackageNotice, thông báo thu hồi).
  reserved 10 to 19;
}

// Phiên thường trực của agent đã có chứng chỉ, trên mTLS (06.1 mục "Một cổng
// cho đăng ký, phiên và tải gói").
service AgentSession {
  // Stream hai chiều: agent gửi Hello rồi các lô; Gateway trả HelloResult,
  // Ack, Reject, và SessionClosed khi đóng. agent_id lấy từ chứng chỉ, không
  // từ nội dung frame.
  rpc Connect(stream AgentFrame) returns (stream GatewayFrame);
}

// Payload của STREAM_TELEMETRY, payload_version = 1.
message TelemetryBatchV1 {
  // Các sự kiện theo thứ tự số; phần tử thứ i là bản ghi first_seq + i.
  repeated TelemetryItemV1 events = 1;
}

// Một bản ghi telemetry.
message TelemetryItemV1 {
  // Thời điểm sự kiện xảy ra trên máy (đồng hồ của máy).
  int64 event_time_unix_ms = 1;

  // Nội dung theo loại sự kiện; số 2–9 chưa dùng.
  oneof body {
    // Đăng nhập, đăng xuất Windows.
    AuthenticationV1 authentication = 10;
  }
}

// Sự kiện đăng nhập, đăng xuất (OCSF Authentication; 06.4).
message AuthenticationV1 {
  // Thao tác.
  enum Operation {
    // Giá trị mặc định của proto3, không hợp lệ khi gửi.
    OPERATION_UNSPECIFIED = 0;
    // Đăng nhập.
    OPERATION_LOGON = 1;
    // Đăng xuất.
    OPERATION_LOGOFF = 2;
  }

  // Kết quả.
  enum Outcome {
    // Giá trị mặc định của proto3, không hợp lệ khi gửi.
    OUTCOME_UNSPECIFIED = 0;
    // Thành công.
    OUTCOME_SUCCESS = 1;
    // Thất bại (sai mật khẩu, tài khoản khoá…).
    OUTCOME_FAILURE = 2;
  }

  // Đăng nhập hay đăng xuất.
  Operation operation = 1;
  // Thành công hay thất bại; luật dò mật khẩu đếm các lần thất bại.
  Outcome outcome = 2;
  // Tên tài khoản, dạng "DOMAIN\user".
  string account = 3;
  // SID của tài khoản; ổn định khi tài khoản đổi tên.
  string sid = 4;
  // IP nguồn với đăng nhập qua mạng; rỗng với đăng nhập tại máy.
  string source_ip = 5;
  // Mã sự kiện Windows gốc (ví dụ 4624, 4625, 4634).
  uint32 windows_event_id = 6;
  // Kiểu đăng nhập Windows (ví dụ "2" tại máy, "3" qua mạng, "10" RDP).
  string logon_type = 7;
}
```

`stream` và `payload_version` chọn kiểu của `payload`. Mỗi luồng ứng với một loại tin ở 04.3 mục 12.3: `STREAM_TELEMETRY` mang `TelemetryBatch`, `STREAM_ALERT` mang `AlertBatch`, `STREAM_SCAN` mang `ScanResult`, `STREAM_STATUS` mang `Status`, `STREAM_COMMAND_RESULT` mang `CommandResult`. Lab v1 nhận `STREAM_TELEMETRY` và `TelemetryBatchV1` đầy đủ cho Authentication. Các loại khác giữ chỗ theo HLD và chỉ được bật khi có schema, descriptor và fixture tương ứng.

Phần tử thứ i của payload là bản ghi `first_seq + i`. `count` phải bằng số phần tử; Gateway giải mã payload của các phiên bản đã hỗ trợ để kiểm. `first_seq ≥ 1`, `count ≥ 1` và `first_seq + count − 1` nằm trong miền `int64`; mốc 0 nghĩa là chưa nhận bản ghi nào. Sau số tối đa, simulator dừng luồng và báo lỗi thay vì quay vòng số. Giới hạn khởi điểm cho lab là **256 KiB** payload và **256 bản ghi** mỗi lô, cần đo lại theo R6/R9. Lô vượt giới hạn bị từ chối bằng `INVALID_BATCH`. Gateway giới hạn kích thước frame trước khi cấp phát và đặt trần tổng số lô đang giữ qua các phiên.

`queue_epoch` dài đúng 16 byte. `policy_versions` dùng tên mục policy của LLD luồng 9.3; lab gửi danh sách rỗng. Frame đầu của `Connect` là `Hello`; frame đầu khác hoặc `Hello` sai khuôn dạng thì Gateway đóng phiên bằng `PROTOCOL_ERROR`. Gateway hoàn tất `OpenSession` và gửi `HelloResult` trước khi nhận lô, `GapNotice` hoặc heartbeat. Bản dùng để sinh code nằm ở `proto/edr/lab/uplink/v1/uplink.proto` (thay đổi 09/12/2026; [ADR 0003](../adr/0003-hop-dong-lab-trong-buf-module-rieng.md)); `go_package` do `buf.gen.yaml` đặt, nên tệp `.proto` không có tuỳ chọn riêng của Go. Bản đó, khối proto ở đây và `lab/mtls/uplink.proto` phải khớp nhau; `make proto-sync` báo đỏ khi lệch. Đề xuất của người viết, chưa chốt: `buf lint` theo quy tắc STANDARD, trừ ba ngoại lệ ở việc mở 8. Descriptor dùng cho Vector chỉ cần các message và imports tương ứng.

### Protobuf: trạng thái kết nối Agent

Agent Gateway ghi quan sát về phiên trên `agent.status`. Agent Management đối chiếu phiên và bản cài trước khi cập nhật trạng thái Máy.

```proto
// 06.1 bổ sung: trạng thái kết nối do Agent Gateway phát lên agent.status.
syntax = "proto3";

package edr.internal.agentmanagement.v1;

// Khoá của stream đã được Agent Management chấp nhận.
message SessionRef {
  string agent_id = 1; // Agent ID từ chứng chỉ mTLS đã xác minh.
  string session_id = 2; // ID do OpenSession cấp riêng cho stream.
}

enum AgentPresenceKind {
  AGENT_PRESENCE_KIND_UNSPECIFIED = 0;
  AGENT_PRESENCE_KIND_CONNECTED = 1; // Gateway nhận OpenSession thành công.
  AGENT_PRESENCE_KIND_DISCONNECTED = 2; // Gateway dọn đúng stream, kể cả lỗi mở.
  AGENT_PRESENCE_KIND_OBSERVATIONS = 3; // Bản gộp quan sát mỗi 60 giây.
}

message AgentPresenceObservation {
  SessionRef session = 1; // Cặp được giữ tại lúc nhận frame hợp lệ.
  int64 observed_at_unix_ms = 2; // Giờ Gateway nhận frame, giữ nguyên khi phát lại.
}

message AgentPresence {
  string gateway_instance_id = 1; // Tiến trình sở hữu stream, cũng là khoá Kafka.
  AgentPresenceKind kind = 2;
  repeated AgentPresenceObservation observations = 3; // Một mục cho nối/ngắt.
}
```

### Protobuf: thông báo thay đổi và đối chiếu phiên

Thông báo agent.downlink chỉ cho Gateway biết Agent nào đổi. Gateway dùng mTLS gọi CheckSessions với từng cặp Agent và phiên đang giữ trước khi thực thi.

```proto
// 06.1 bổ sung: đối soát phiên và thông báo thay đổi trên agent.downlink.
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "edr/internal/agentmanagement/v1/agent_presence.proto";

// Gateway gửi cả lô hoặc một cặp đang cần kiểm.
message CheckSessionsRequest {
  string gateway_instance_id = 1; // Tiến trình đã đăng ký lúc OpenSession.
  repeated SessionRef sessions = 2; // Danh sách cặp duy nhất, có giới hạn kích thước.
}

// Kết quả Agent Management đọc từ dữ liệu đã commit.
enum SessionStanding {
  SESSION_STANDING_UNSPECIFIED = 0; // Mặc định, coi như chưa đối chiếu.
  SESSION_STANDING_CURRENT = 1; // Cặp còn hiệu lực, giữ đúng stream đã hỏi.
  SESSION_STANDING_REPLACED = 2; // Một phiên cùng bản cài đã thay phiên này.
  SESSION_STANDING_CERT_REVOKED = 3; // Chứng chỉ của cặp đã bị thu hồi.
  SESSION_STANDING_UNENROLLED = 4; // Agent đã kết thúc vòng đời.
  SESSION_STANDING_CLOSED = 5; // Phiên đã kết thúc hoặc không có cặp theo dữ liệu đã commit.
}

// Gắn kết quả với đúng cặp, kể cả khi đáp ứng về trễ.
message SessionCheck {
  SessionRef session = 1; // Cặp nguyên văn từ yêu cầu.
  SessionStanding standing = 2; // Kết quả có thẩm quyền của cặp.
}

// Lời gọi thành công có đúng một kết quả cho mỗi cặp yêu cầu.
message CheckSessionsResponse {
  repeated SessionCheck checks = 1; // Gateway ghép theo cặp, không ghép theo vị trí.
}

// Loại thông báo rút gọn của Phase 1 trên agent.downlink.
enum AgentDownlinkKind {
  AGENT_DOWNLINK_KIND_UNSPECIFIED = 0; // Mặc định, bỏ qua.
  AGENT_DOWNLINK_KIND_SESSION_REPLACED = 1; // Hỏi lại hiệu lực phiên đang giữ.
  AGENT_DOWNLINK_KIND_CERTIFICATE_REVOKED = 2; // Hỏi phiên và làm mới danh sách sê-ri.
}

// Agent Management phát sau khi commit thay đổi, key là agent_id.
message AgentDownlink {
  string agent_id = 1; // Agent bị tác động; không có dữ liệu phiên hay bí mật.
  AgentDownlinkKind kind = 2; // Loại thay đổi, không quyết định kết quả đóng.
}
```

## Tiến độ nhận PostgreSQL

Đề xuất lab dùng một hàng mỗi cặp agent–luồng. Dữ liệu nằm ở Agent Management. Hai giao dịch ngắn giữ chỗ và xác nhận; lần ghi Redpanda nằm giữa hai giao dịch, nên khóa PostgreSQL được giải phóng trước khi gọi broker. Cách này giữ ổn định nhóm và thời điểm nhận khi mất phản hồi. Cần đo chi phí hai giao dịch mỗi lô. Kết quả R6/R9 quyết định có dùng cách này cho sản phẩm hay không.

Hàng tiến độ giữ epoch hiện tại, mốc và lô đang giữ chỗ. Không lưu fingerprint của lô đã xác nhận: lô nằm dưới mốc chỉ là bản gửi lại, còn trường hợp số bị dùng lại cho dữ liệu khác (hàng đợi tạo lại) được nhận ra bằng `queue_epoch`. Khoảng mất ghi ở bảng riêng để vận hành và console đọc.

```sql
CREATE TABLE agent_receive_cursor (
  agent_id                uuid        NOT NULL,
  stream                  smallint    NOT NULL CHECK (stream BETWEEN 1 AND 5),
  queue_epoch             bytea       NOT NULL CHECK (octet_length(queue_epoch) = 16),
  acked_seq               bigint      NOT NULL DEFAULT 0 CHECK (acked_seq >= 0),
  pending_first_seq       bigint,
  pending_last_seq        bigint,
  pending_fingerprint     bytea,
  pending_group_id        uuid,
  pending_received_at     timestamptz,
  PRIMARY KEY (agent_id, stream),
  CHECK (
    (
      pending_first_seq IS NULL AND pending_last_seq IS NULL
      AND pending_fingerprint IS NULL
      AND pending_group_id IS NULL AND pending_received_at IS NULL
    )
    OR (
      pending_first_seq >= 1
      AND pending_first_seq::numeric <= acked_seq::numeric + 1
      AND pending_last_seq > acked_seq
      AND pending_last_seq >= pending_first_seq
      AND octet_length(pending_fingerprint) = 32
      AND pending_group_id IS NOT NULL AND pending_received_at IS NOT NULL
    )
  )
);

-- kind: 1 agent khai báo bằng GapNotice; 2 agent đổi queue_epoch;
--       3 mốc server thấp hơn mốc agent báo trong Hello.
CREATE TABLE agent_receive_gap (
  gap_id                  bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  agent_id                uuid        NOT NULL,
  stream                  smallint    NOT NULL CHECK (stream BETWEEN 1 AND 5),
  queue_epoch             bytea       NOT NULL CHECK (octet_length(queue_epoch) = 16),
  kind                    smallint    NOT NULL CHECK (kind BETWEEN 1 AND 3),
  first_seq               bigint      NOT NULL CHECK (first_seq >= 1),
  last_seq                bigint      CHECK (last_seq >= first_seq),
  dropped_records         bigint      CHECK (dropped_records >= 0),
  agent_reason            smallint,
  session_id              uuid        NOT NULL,
  recorded_at             timestamptz NOT NULL DEFAULT now(),
  CHECK ((kind = 1) = (agent_reason IS NOT NULL)),
  CHECK (kind = 2 OR last_seq IS NOT NULL)
);

CREATE INDEX agent_receive_gap_agent_time
  ON agent_receive_gap (agent_id, recorded_at DESC);
```

Đây là DDL đề xuất cho tiến độ ingest. Với `kind = 2`, khoảng mất bắt đầu sau mốc cũ của epoch cũ và không biết điểm cuối, nên `last_seq` để trống. Bảng danh tính agent, phiên và CA thuộc thiết kế đăng ký/phiên. Migration cuối gắn khóa ngoại theo schema Agent Management được duyệt. Gateway gọi interface nội bộ của Agent Management. Quyền ghi bảng đi theo tài khoản service Agent Management.

`OpenSession`, thay thế phiên, thu hồi, tiến độ nhận và `GapNotice` dùng chung khóa trên bản ghi phiên hiện hành của agent. Các giao dịch giữ chỗ, xác nhận và khai báo khoảng khóa bản ghi đó trước, rồi khóa hàng tiến độ nhận. Thứ tự khóa chung giúp cập nhật phiên và kiểm quyền ghi mốc không bị tách rời khi hai phiên chạy đồng thời. Giao dịch gửi broker vẫn ở ngoài các khóa này.

### Mở phiên và đối chiếu mốc

Trong giao dịch `OpenSession`, Agent Management đối chiếu từng luồng với `queue_epoch` và `last_seen_ack` của `Hello`, rồi trả mốc trong `HelloResult`.

| Tình huống | Xử lý | `HelloResult` trả |
| --- | --- | --- |
| Chưa có hàng tiến độ của luồng | Tạo hàng với epoch của `Hello`, mốc 0. | 0 |
| Epoch khác epoch đang lưu: agent đã tạo lại hàng đợi | Ghi khoảng `kind = 2` cho epoch cũ, bắt đầu từ mốc cũ + 1. Đổi sang epoch mới, mốc 0, xoá giữ chỗ. | 0 |
| Cùng epoch, mốc agent báo cao hơn mốc server | Ghi khoảng `kind = 3` từ mốc server + 1 tới mốc agent. Nhận mốc agent, xoá giữ chỗ. | Mốc agent |
| Cùng epoch, mốc agent báo không cao hơn mốc server | Agent mất `Ack` trước đó. Giữ mốc server. | Mốc server |

Mốc agent cao hơn mốc server không xảy ra khi server chạy đúng, vì `Ack` chỉ gửi sau commit. Ca này báo trạng thái server đã lùi, ví dụ PostgreSQL được khôi phục từ bản sao lưu. Bản ghi trong khoảng `kind = 3` có thể vẫn có trong kho, vì Redpanda và ClickHouse không khôi phục cùng PostgreSQL. Nhận mốc agent là tin agent đã xác thực về chính dữ liệu của nó: trường hợp xấu nhất agent tự bỏ dữ liệu của mình, và dòng khoảng mất giữ lại dấu vết để kiểm.

### Trình tự ghi lô

1. Gateway đọc một lô trên phiên đã xác thực và kiểm giới hạn, framing, stream, version, cấu trúc và `count` khớp số phần tử. Tính fingerprint SHA-256 trên `first_seq` (int64 big-endian), `count` và `payload_version` (uint32 big-endian) nối với chính byte `payload`. Đặt `last = first_seq + count − 1`.
2. Agent Management kiểm ID phiên hiện hành và hàng tiến độ trong giao dịch giữ chỗ:
   - `last ≤ acked_seq`: lô đã nhận trọn. Trả mốc hiện tại, không ghi bus.
   - `first_seq > acked_seq + 1`: khoảng thiếu. Trả `SEQ_GAP` với `expected_seq = acked_seq + 1`, giữ nguyên mốc.
   - Còn lại, lô nối tiếp hoặc chồng lên mốc. Chưa giữ chỗ thì lưu `pending_*` với nhóm và thời điểm nhận hiện tại. Đã giữ chỗ cùng khoảng thì fingerprint phải khớp; khác fingerprint là `SEQ_CONFLICT`. Đã giữ chỗ khác khoảng, tức agent chia lô lại sau khi mất phản hồi, thì thay khoảng và fingerprint, giữ nhóm và thời điểm nhận của lần giữ chỗ đầu.
3. Gateway ghi một record bao lô vào Redpanda với key `agent_id`, kèm nhóm, thời điểm nhận và `queue_epoch` từ bước 2. Phần của lô nằm dưới mốc vẫn được ghi lại; định danh tính theo từng bản ghi nên phía sau khử trùng được. Chỉ khi broker xác nhận thành công, Gateway gọi Agent Management để xác nhận. Theo đề xuất lab, dùng `acks=all`, producer idempotent và tắt write caching cho topic có cam kết này. M1 chạy một VM. Cam kết không mất sau lỗi tiến trình cần phân biệt với hỏng ổ đĩa hoặc mất VM. [Redpanda, cấu hình producer](https://docs.redpanda.com/streaming/current/develop/produce-data/configure-producers/)
4. Trong giao dịch xác nhận, Agent Management kiểm lại phiên hiện tại, khoảng và fingerprint của pending, đặt `acked_seq = last` và xoá pending. Gateway gửi `Ack` sau commit. Nếu mất response từ PostgreSQL, Gateway đọc lại mốc hoặc để agent tiếp tục theo `HelloResult` khi reconnect.
5. Nếu lô đã ghi bus nhưng chưa xác nhận được trong PostgreSQL, lần gửi sau có thể ghi cùng bản ghi lần nữa, có khi trong một lô chia khác. Event normalize dựng cùng `event_id` cho từng bản ghi và các consumer xử lý theo định danh ổn định. ID phiên chặn phiên cũ tiến mốc sau khi bị thay thế. Một ghi bus đã bắt đầu trước khi phiên bị thay thế vẫn có thể đến broker, nên xử lý trùng là phần bắt buộc của thiết kế.

### Khai báo khoảng đã bỏ

Agent gửi `GapNotice` khi đã bỏ bản ghi đã cấp số mà chưa nhận `Ack`. Theo 04.2 mục 11, hàng đợi đầy thì agent bỏ telemetry cũ nhất, nên khoảng bị bỏ luôn nằm ngay sau mốc.

1. `first_seq` phải bằng `acked_seq + 1` và `last_seq ≥ first_seq`. Sai thì trả `INVALID_GAP` kèm `expected_seq`. `GapNotice` tính vào giới hạn một lô chưa `Ack` của luồng.
2. Trong một giao dịch, Agent Management kiểm phiên hiện hành, ghi khoảng `kind = 1` (số bản ghi, lý do), xoá giữ chỗ nếu có và đặt `acked_seq = last_seq`. Bản ghi của lô đang giữ chỗ có thể đã lên bus và vẫn được lưu bình thường.
3. Gateway gửi `Ack` sau commit. Agent xoá các bản ghi đã khai báo khỏi hàng đợi và gửi tiếp từ `last_seq + 1`.
4. Khoảng mất hiện thành số liệu vận hành và trên chi tiết máy ([LLD 9.1, việc mở 3](09-01-xu-ly-su-kien.md)). Bộ đếm số bị bỏ trong `Status` (04.2 mục 11) vẫn giữ để đối soát.

### Lỗi và hành vi reconnect

`Reject` áp cho một lô hoặc một `GapNotice`; phiên vẫn mở. `SessionClosed` kết thúc phiên: Gateway gửi frame này rồi đóng stream. Bảng dùng tên ngắn, bỏ tiền tố `REJECT_CODE_` và `CLOSE_REASON_`. Mã lỗi của Enroll (`TOKEN_INVALID`, `TOKEN_EXPIRED`, `TOKEN_EXHAUSTED`, `RATE_LIMITED`, 04.3 mục 9.2) thuộc 06.11; lỗi tạm thời của Enroll dùng cùng nghĩa với `SERVER_UNAVAILABLE`.

| Điều kiện | Trả về trong lab | Đầu việc của simulator |
| --- | --- | --- |
| Broker timeout, PostgreSQL tạm không dùng được | `Reject` `RETRY_LATER` kèm `retry_after_ms`, hoặc `SessionClosed` `SERVER_UNAVAILABLE`; không tăng mốc | Giữ bản ghi. Chờ theo backoff có jitter, không ngắn hơn `retry_after_ms`, và đọc lại mốc khi reconnect. |
| Agent Management không trả lời lúc mở phiên | `SessionClosed` `SERVER_UNAVAILABLE` kèm `retry_after_ms` (04.3 mục 10.2) | Nối lại theo backoff, thử địa chỉ gateway kế tiếp nếu có. |
| Lô bắt đầu sau mốc + 1 | `Reject` `SEQ_GAP` và `expected_seq` | Gửi từ `expected_seq`. Bản ghi đã bỏ thì gửi `GapNotice`, không giả lập `Ack`. |
| `GapNotice` không bắt đầu ở mốc + 1 hoặc khoảng sai | `Reject` `INVALID_GAP` và `expected_seq` | Sửa khoảng theo `expected_seq`. Lặp lại là lỗi phần mềm. |
| Cùng khoảng đang giữ chỗ, khác fingerprint | `Reject` `SEQ_CONFLICT` | Dừng luồng lỗi để đối soát. Dữ liệu chẩn đoán ghi mã lỗi, stream, khoảng số và định danh agent, tránh ghi payload. |
| Kiểu lô chưa hỗ trợ, sai cấu trúc, `count` không khớp hoặc vượt giới hạn | `Reject` `UNSUPPORTED_VERSION` hoặc `INVALID_BATCH` | Giữ lô lỗi để chẩn đoán, báo lỗi phần mềm và cần thao tác có kiểm soát để bỏ lô trước khi tiếp tục. |
| Phiên mới cùng `install_id` thay phiên này | `SessionClosed` `REPLACED` | Dừng phiên cũ, không nối lại từ phiên này. |
| Phiên mới khác `install_id` hoặc `machine_guid` trong khi phiên khác còn sống (máy nhân bản) | `SessionClosed` `DUPLICATE_SESSION`; Agent Management tạo cảnh báo (04.3 mục 9.3 bước 3) | Ghi nhận và dừng nối lại tự động; hành vi của agent thật theo thiết kế phía agent. |
| Chứng chỉ bị thu hồi, Gateway nhận ra qua danh sách thu hồi hoặc Agent Management trả lúc mở phiên | `SessionClosed` `CERT_REVOKED` | Xử lý như nhận lệnh huỷ đăng ký (04.3 mục 9.7 bước 4). |
| Agent đã huỷ đăng ký | `SessionClosed` `UNENROLLED` | Như trên. |
| Gateway dừng có kế hoạch | `SessionClosed` `SERVER_SHUTDOWN`, có thể kèm `retry_after_ms` | Nối lại địa chỉ gateway khác, hoặc cùng địa chỉ sau thời gian chờ. |
| Frame đầu không phải `Hello`, `Hello` sai khuôn dạng, frame quá lớn | `SessionClosed` `PROTOCOL_ERROR` | Báo lỗi phần mềm. |
| Trong lô có một bản ghi hợp lệ về wire nhưng sai quy tắc ánh xạ | `Ack` theo kết quả ghi bus | Phần chuẩn hoá xử lý bản ghi đó qua DLQ, còn bản ghi hợp lệ đi tiếp. |

## Một cổng cho đăng ký, phiên và tải gói

04.3 đặt mọi kết nối của agent vào một cổng (mục 7, kênh ①). Agent tải gói bằng `GET /pkg/…` qua mTLS trên cùng cổng với phiên (mục 9.5 bước 7, mục 9.6 bước 5). Đăng ký dùng TLS chỉ xác thực server (mục 9.2 bước 2). Đề xuất cho lab:

- Gateway mở một listener TLS với `ClientAuth = VerifyClientCertIfGiven`, tin CA nội bộ. Sau bắt tay, Gateway tra serial của chứng chỉ trong danh sách thu hồi giữ ở bộ nhớ (04.3 mục 9.7 và 11.2). Chứng chỉ đã thu hồi vẫn qua bắt tay nhưng kết nối bị đánh dấu: `Connect` nhận `SessionClosed` `CERT_REVOKED`, `GET /pkg/…` nhận `403`, Enroll bị từ chối. Từ chối ngay trong `VerifyConnection` thì Go chỉ gửi cảnh báo TLS chung `bad_certificate`, agent không biết mình bị thu hồi để xử lý như lệnh huỷ đăng ký (04.3 mục 9.7 bước 4).
- Một `http.Server` phân luồng theo request. Kết nối chưa có chứng chỉ agent chỉ được gọi phương thức Enroll (06.11). Có chứng chỉ thì được gọi `AgentSession/Connect` (gRPC trên HTTP/2) và `GET /pkg/…`. ALPN `h2` cho gRPC; tải gói đi `h2` hoặc `http/1.1`.
- Đường dẫn và mã trả của tải gói, **đã đưa vào bản nháp, chưa chốt** (việc mở 11): `GET /pkg/agent/{version}/{file}`; kết nối không có chứng chỉ agent nhận `401`; tên phiên bản hay tệp có `..`, `/`, `\`, bắt đầu bằng dấu chấm, hoặc tệp không có, nhận `404`. Agent tải tiếp bằng `Range: bytes=<đã có>-` kèm `If-Range` mang `Last-Modified` của lần tải trước: gói đã đổi thì Gateway gửi cả tệp (`200`), agent không ghép byte của hai phiên bản.
- Request gRPC chuyển cho `grpc.Server.ServeHTTP`. Tải gói dùng `http.ServeContent`, có sẵn `Range` cho tải tiếp. Quá giới hạn tải đồng thời thì trả `503` kèm `Retry-After`, ứng với "bận, thử lại sau N giây" ở 04.3 mục 9.5. [Go, `http.ServeContent`](https://pkg.go.dev/net/http#ServeContent)
- grpc-go ghi `ServeHTTP` là API thử nghiệm, chạy trên HTTP/2 của thư viện chuẩn nên tính năng và hiệu năng khác `Serve`. R9 đo số kết nối và độ trễ `Ack` trên đường này. Nếu không đạt, tách cổng là thay đổi HLD (9.5 bước 7 ghi cùng cổng) nên phải trình đề xuất trước. [grpc-go, `Server.ServeHTTP`](https://pkg.go.dev/google.golang.org/grpc#Server.ServeHTTP)
- Qua HTTP proxy (`TS-COM-09`), agent mở đường hầm `CONNECT` tới cổng này; TLS đi xuyên đường hầm nên Gateway xử lý như kết nối trực tiếp. Gateway chỉ thấy IP của proxy, nên giới hạn Enroll theo IP (04.3 mục 9.2 bước 3) dồn mọi máy sau cùng proxy vào một hạn mức. Ngưỡng cho trường hợp này chốt ở 06.11.

## Ca kiểm thử xuyên qua interface

- Chạy song song hai phiên có cùng danh tính. Phiên cũ nhận `REPLACED` và không tiến được mốc sau thay thế. Kết quả đọc kho vẫn có một bản ghi logic trên mỗi ID sự kiện.
- Timeout sau khi broker đã ghi và trước khi xác nhận mốc. Khởi động lại Gateway. Simulator gửi lại cùng các bản ghi; nhóm và thời điểm nhận giữ theo lần giữ chỗ đầu, số lượng logic vẫn đúng.
- Commit PostgreSQL xong nhưng mất `Ack`. `HelloResult` báo mốc đã nhận. Agent loại các bản ghi đúng một lần.
- Đổi nhóm của máy lúc lô đang pending. Retry lấy nhóm đã giữ chỗ. Lô kế tiếp lấy nhóm mới.
- Gửi lô bắt đầu từ 43 khi mốc còn 41. Gateway báo cần 42. Sau khi 42 được nhận, lô từ 43 đi tiếp.
- Agent chia lô lại: lô 42–44 mất phản hồi sau khi đã ghi bus, lần sau gửi 42–50. Mốc lên 50. Bản ghi 42–44 có thể có hai bản vật lý nhưng một bản logic, cùng nhóm và thời điểm nhận.
- Lô chồng lên mốc: mốc 45, agent gửi 43–48. Gateway nhận, mốc lên 48. Lô 40–44 khi mốc 45 nhận `Ack` 45 và không ghi bus.
- Hàng đợi đầy: mốc 41, agent bỏ 42–1000 rồi gửi `GapNotice` 42–1000. Mốc lên 1000, có một dòng khoảng `kind = 1`, lô từ 1001 đi tiếp. `GapNotice` bắt đầu từ 50 nhận `INVALID_GAP` với `expected_seq = 42`.
- Agent tạo lại hàng đợi: epoch mới, số bắt đầu từ 1 trong khi mốc cũ là 5000. Server ghi khoảng `kind = 2`, mốc về 0, bản ghi mới được ghi với định danh mới và không bị coi là bản gửi lại.
- Khôi phục PostgreSQL về bản sao lưu cũ: agent báo mốc 500, server có 300. Server nhận 500, ghi khoảng `kind = 3` từ 301 tới 500, luồng chạy tiếp mà không kẹt `SEQ_GAP`.
- Máy nhân bản: phiên thứ hai khác `install_id` nhận `DUPLICATE_SESSION`, phiên đầu vẫn chạy, có cảnh báo.
- Agent Management dừng lúc mở phiên: agent nhận `SERVER_UNAVAILABLE` kèm `retry_after_ms` và nối lại sau khi Agent Management chạy lại.
- Một cổng: kết nối không chứng chỉ gọi được Enroll nhưng bị từ chối ở `Connect` và `GET /pkg/…`. Có chứng chỉ thì mở phiên và tải gói có `Range` trên cùng cổng. Lặp lại qua HTTP proxy lab. Chứng chỉ đã thu hồi: `Connect` nhận `CERT_REVOKED`, `GET /pkg/…` nhận `403`.

[LLD luồng 9.1](09-01-xu-ly-su-kien.md) mô tả ranh giới kế tiếp từ ACK của agent đến ACK ở Vector. [06.4](04-luoc-do-su-kien.md) mô tả envelope và cách tính định danh của từng bản ghi.

## Đối chiếu với các mục 06.1 được dẫn

04.3 và 04.2 dẫn các mục dưới đây của 06.1. Bảng ghi phần tương ứng ở bản này, để Techlead đối chiếu với 06.1 chính thức (việc mở 4).

| Mục được dẫn | Nơi dẫn | Nội dung theo nơi dẫn | Ở bản này |
| --- | --- | --- | --- |
| 3 | 04.3 mục 10.1 | Agent tự thử lần lượt danh sách địa chỉ gateway | Chưa có. Danh sách địa chỉ trả trong `EnrollResult` (06.11). |
| 4.1 | 04.3 mục 9.2 | Giao thức đăng ký | Thuộc 06.11. Chỉ có quy tắc dùng chung cổng ở mục "Một cổng cho đăng ký, phiên và tải gói". |
| 4.2, 4.4, 5 | 04.3 mục 9.3 | Giao thức của phiên: lấy phần còn thiếu lúc nối, nhận policy và lệnh mới, báo online, offline | Một phần: `Hello`, `HelloResult`, `Heartbeat`, `SessionClosed`, mục "Mở phiên và đối chiếu mốc" và "Lỗi và hành vi reconnect". Gửi xuống chưa có; giữ chỗ số trường 10–19. |
| 5.2 | 04.3 mục 10.2 | Thử lại với thời gian chờ tăng dần; mã lỗi tạm thời | `SERVER_UNAVAILABLE`, `RETRY_LATER` kèm `retry_after_ms`. Công thức backoff chưa có. |
| 7 | 04.2 mục 11 | Báo số telemetry bị bỏ khi hàng đợi đầy | `GapNotice`, mục "Khai báo khoảng đã bỏ". |
| 9.2, 9.3 | 04.3 mục 9.7 | Vòng đời agent; cách tính mã gỡ từ `uninstall_secret` | Chưa có (LLD luồng 9.7). |
| 11 | 04.3 mục 9.5 | Server nâng cấp trước agent | Chưa có. |
| Cột "Luồng (06.1)" | 04.2 mục 11 | Luồng ALERT, SCAN, STATUS, TELEMETRY | Enum `Stream`, thêm `STREAM_COMMAND_RESULT`. |

Dòng "Thay đổi ở 0.7" của 04.3 còn ghi các mục của 06.1 chưa sửa theo 04.3: 4.1 ("còn ghi gateway kiểm token"), 4.4, 5.3 và 10 (gửi xuống), 6.3, 8 và 9.1 (gói, cập nhật chữ ký), 3 và 9.2 (vòng đời). Câu "còn ghi" cho thấy 06.1 chính thức đã có nội dung, nên tài liệu này không thay được nó.

## Việc còn mở

Rà soát ngày 07/12/2026 theo 04.3 v0.7 và 04.2 v0.11. Số của từng dòng giữ cố định để dẫn, ví dụ "06.1 việc mở 2". Dòng đã giải quyết thì ghi **Đã chốt** kèm nguồn ngay trong dòng, không xoá dòng. Dòng đã đưa đề xuất vào bản nháp nhưng chưa được duyệt thì ghi **Đã đưa vào bản nháp, chưa chốt** và vẫn mở.

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Khoảng thiếu do agent bỏ dữ liệu.** Hàng đợi đầy thì agent bỏ telemetry cũ nhất và báo số bị bỏ trong `Status`. Nếu agent đã cấp số cho phần bị bỏ, khoảng thiếu nằm ngay sau mốc đã nhận. Theo quy tắc hiện tại, Gateway giữ mốc cũ và trả `SEQ_GAP` mãi, luồng đứng yên đúng lúc máy vừa mất mạng lâu. Đề xuất: agent gửi bản tin khai báo khoảng đã bỏ (luồng, từ số, đến số, số bản ghi, lý do). Agent Management ghi khoảng mất, dời mốc, báo vận hành và hiện trên chi tiết máy. **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: `GapNotice`, bảng `agent_receive_gap`, mục "Khai báo khoảng đã bỏ", bảng lỗi. Còn chờ nhóm agent nhận gửi `GapNotice` khi bỏ bản ghi. | [04.2, mục 7.2 và 11](../02-kien-truc-agent-windows-ban-01-04.html) | Techlead, nhóm agent, dev backend | Trước khi chốt mã lỗi (việc mở 6) và trước khi tích hợp agent thật |
| 2 | **Số thứ tự theo lô hay theo bản ghi.** Thiết kế hiện tại cần agent giữ nguyên byte và cách chia lô qua restart. 04.2 chỉ ghi hàng đợi SQLite có số thứ tự và xác nhận, không nói số gắn với bản ghi hay với lô, và không cam kết giữ nguyên lô. Nếu agent chia lô lại khi gửi lại, fingerprint lệch thành `SEQ_CONFLICT` và `event_id` đổi theo, nên không còn nhận ra bản trùng. Đề xuất: đánh số từng bản ghi; lô mang `first_seq` và `count`; `Ack` là số lớn nhất đã nhận liền mạch; `event_id` tính từ `(agent_id, stream, record_seq)`. Nếu giữ số theo lô, cần nhóm agent cam kết bằng văn bản. Kết quả việc này đổi công thức định danh ở 06.4 mục 2. **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: `UplinkBatch` (`first_seq`, `count`), bảng `agent_receive_cursor`, mục "Trình tự ghi lô". 06.4 mục 2, 6 và LLD 9.1 mục 2, 3, 6 đã sửa theo. Kế hoạch mục 1, việc 2.1 và mục 4 đã sửa theo. | [04.2, mục 7.2 và 8.1](../02-kien-truc-agent-windows-ban-01-04.html) · [06.4, mục 2](04-luoc-do-su-kien.md) | Techlead, nhóm agent | Trước khi viết mã 2.1 |
| 3 | **Số thứ tự bị lùi.** (a) Agent tạo lại hàng đợi, ví dụ khi SQLite hỏng, nên số đếm lại từ 1. Server đang có mốc N trả mốc cũ mà không ghi, vì chỉ giữ fingerprint của lô gần nhất, nên dữ liệu mới bị bỏ âm thầm. (b) Server khôi phục PostgreSQL từ bản sao lưu: mốc server lùi về sau mốc agent, trong khi agent đã xoá phần đã được `Ack`, nên luồng kẹt ở `SEQ_GAP`. Đề xuất: thêm `stream_epoch` (mã ngẫu nhiên sinh khi tạo hàng đợi) vào `Hello`, khoá tiến độ nhận và `event_id`. Quy định: mốc agent báo trong `Hello` cao hơn mốc server thì server nhận mốc agent và ghi khoảng mất. Thêm hai ca này vào mục "Ca kiểm thử xuyên qua interface". **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: `Hello.queue_epoch` (tên thay cho `stream_epoch`, vì một hàng đợi chung cho mọi luồng), bảng tiến độ, mục "Mở phiên và đối chiếu mốc", hai ca kiểm thử. 06.4 mục 2 (envelope, `event_id`) đã sửa theo. Kế hoạch việc 7.3 đã sửa theo. | Mục "Trình tự ghi lô", bước 2 · [Kế hoạch, việc 7.3](../04-ke-hoach-trien-khai-backend-va-console.md) | Techlead, nhóm agent, dev backend | Trước khi viết mã 2.1 |
| 4 | **Hợp đồng dùng chung và mã tài liệu.** 04.3 và 04.2 quy định schema protobuf dùng chung với agent, do Techlead giữ; nhóm agent tự dựng server giả lập. Bản lab ở đây là hợp đồng riêng của backend, nên dễ lệch với bản nhóm agent dùng. Mã 06.1 cũng đã được dẫn với nội dung khác: 04.3 dẫn 06.1 mục 3, 4.1, 4.2, 4.4, 5, 5.2, 9.2, 9.3 và 11; 04.2 dẫn 06.1 mục 7 (báo số bị bỏ) và cột "Luồng (06.1)". Đề xuất: gửi tài liệu này cho Techlead như bản đề xuất của schema chung, kèm fixture byte để hai bên cùng kiểm. Hỏi Techlead nên đặt mã gì, hoặc dựng lại cấu trúc theo các mục đang được dẫn. **Đang làm (07/12/2026).** Thêm mục "Đối chiếu với các mục 06.1 được dẫn". Bảng thay đổi 0.7 của 04.3 mô tả nội dung hiện có của 06.1 chính thức (mục 4.1 "còn ghi gateway kiểm token"). 04.2 và 04.3 còn liên kết tới `../06-thiet-ke-chi-tiet/README.md`, và 04.2 liên kết tới `../06-thiet-ke-chi-tiet/03-edr-scan-adapter-sdk.md`, nên thư mục 06 gốc đã có tài liệu và 06.1 chính thức có thể đã có. Xin bản đó từ Techlead trước khi viết tiếp. | [04.3, mục 3, 9.2–9.7, 10 và 12.3](../03-kien-truc-backend-ban-01-04.html) · [04.2, mục 11 và 17](../02-kien-truc-agent-windows-ban-01-04.html) | Techlead | Trước khi review bản nháp |
| 5 | **`Hello` cần phiên bản từng mục policy.** 04.3 mục 9.3 bước 1 ghi agent gửi phiên bản từng mục policy. Bản lab chỉ có một `policy_version`. Đề xuất `repeated` cặp (mục, phiên bản). **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: `Hello.policy_versions`, `PolicySectionVersion`. Tên mục policy chốt ở LLD luồng 9.3. | [04.3, mục 9.3](../03-kien-truc-backend-ban-01-04.html) | Dev backend, Techlead | Trước khi chốt proto lab |
| 6 | **Mã lỗi và frame còn thiếu.** Thiếu `UNENROLLED`, `DUPLICATE_SESSION` (04.3 mục 9.3 bước 3) và mã lỗi tạm thời khi không gọi được Agent Management, mà 04.3 mục 10.2 ghi "06.1 cần thêm". `Reject.code` nên là enum để agent phân loại. Thêm frame đóng phiên kèm lý do: bị phiên mới thay, trùng phiên, chứng chỉ bị thu hồi, đã huỷ đăng ký. Giữ chỗ số trường trong `AgentFrame` và `GatewayFrame` cho `Status`, `CommandResult`, `PolicyUpdate`, `Command`, `PackageNotice` và `Ack` chiều xuống, để các LLD sau không dùng trùng số. **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: `RejectCode`, `CloseReason`, `SessionClosed`, `reserved 10 to 19`, bảng lỗi. `Status` và `CommandResult` đi trong `UplinkBatch` theo luồng `STATUS`, `COMMAND_RESULT`, nên không cần số trường riêng. Mã lỗi của Enroll thuộc 06.11. | [04.3, mục 9.3, 10.2 và 12.3](../03-kien-truc-backend-ban-01-04.html) | Dev backend, Techlead | Trước khi chốt proto lab |
| 7 | **Một cổng cho phiên và tải gói.** Agent tải gói bằng `GET /pkg/…` qua mTLS, cùng cổng với phiên (04.3 mục 9.5 bước 7, mục 9.6 bước 5). Nếu phiên dùng gRPC, Gateway phải phục vụ cả gRPC lẫn HTTP tải tiếp trên một cổng. Đưa vào thử nghiệm R9, gồm cả đường qua HTTP proxy (`TS-COM-09`). **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: mục "Một cổng cho đăng ký, phiên và tải gói", ca kiểm thử một cổng. Còn đo ở R9. | [04.3, mục 9.5–9.6 và việc mở 1](../03-kien-truc-backend-ban-01-04.html) | Techlead, dev backend | Thử nghiệm R9 |
| 8 | **Tên trong proto lab khác quy tắc STANDARD của `buf lint`.** Quy tắc STANDARD đòi service có hậu tố `Service` (`AgentSessionService`) và RPC dùng message `ConnectRequest`, `ConnectResponse`. 06.1 đặt `AgentSession`, `AgentFrame`, `GatewayFrame`, và các tên này đã dùng trong lab mTLS và tài liệu phía agent. **Đã đưa vào bản nháp, chưa chốt (09/12/2026)**: giữ tên, `buf.yaml` bỏ các quy tắc `SERVICE_SUFFIX`, `RPC_REQUEST_STANDARD_NAME`, `RPC_RESPONSE_STANDARD_NAME` cho `proto/edr/lab/uplink`; ghi trong comment đầu tệp proto. Phương án khác: đổi tên trước khi phát proto cho đội agent. Cùng vấn đề với 06.11 việc mở 9. | [ADR 0003](../adr/0003-hop-dong-lab-trong-buf-module-rieng.md) · [06.11, việc mở 9](11-dang-ky-agent.md) | Techlead | Trước khi phát proto cho đội agent |
| 9 | **Mốc đã nhận nằm ở Agent Management hay Agent Gateway.** 06.1 đặt `agent_receive_cursor` ở Agent Management, cùng khoá với bản ghi phiên. Spec Phase 0 đặt ở database của Gateway, và ticket 06 code theo spec. Ở việc 2.1, giữ chỗ và xác nhận cần kiểm phiên hiện hành trong cùng giao dịch, nên đề xuất của người viết, chưa chốt: chuyển về Agent Management khi làm việc 2.1, Gateway gọi qua hợp đồng nội bộ. **Đã đưa vào bản nháp, chưa chốt**: Phase 0 đặt ở Gateway. | Mục "Phạm vi và quyết định", "Tiến độ nhận PostgreSQL"; spec Phase 0 mục "Dữ liệu" | Backend, Techlead | Trước việc 2.1 |
| 10 | **Chu kỳ heartbeat và cách đóng phiên im lặng.** 06.1 chỉ ghi `HelloResult` báo chu kỳ heartbeat. Lab đặt 30 giây và đóng phiên sau ba chu kỳ không có frame, bằng status `DEADLINE_EXCEEDED` không kèm `SessionClosed`. Cần chốt chu kỳ (băng thông của mọi máy so với độ trễ phát hiện mất máy, 04.3 mục 9.3) và có thêm `CLOSE_REASON_IDLE_TIMEOUT` hay không. **Đã đưa vào bản nháp, chưa chốt**: 30 giây, ba chu kỳ. | 04.3 mục 9.3; mục "Hợp đồng gửi và mở lại phiên" | Backend, nhóm agent | Trước Phase 2 |
| 11 | **Đường dẫn, mã trả và cách tải tiếp gói.** 06.1 chỉ ghi `GET /pkg/…` và "bị từ chối". Lab dùng `/pkg/agent/{version}/{file}`, `401` khi không có chứng chỉ agent (`403` dành cho chứng chỉ đã thu hồi), `404` cho tên không hợp lệ hoặc tệp không có. Tải tiếp dùng `If-Range` theo `Last-Modified`, chính xác tới giây. Gói thật có chữ ký và băm (04.3 mục 9.5), nên có thể dùng `ETag` là băm của gói. Chưa code `503` kèm `Retry-After` khi quá giới hạn tải đồng thời, cũng chưa chốt giới hạn đó. **Đã đưa vào bản nháp, chưa chốt**: đường dẫn, `401`, `404` và `If-Range` theo `Last-Modified`. | 04.3 mục 9.5 bước 7; mục "Một cổng cho đăng ký, phiên và tải gói" | Backend, nhóm agent | Trước Phase 6 (gói cập nhật thật) |
| 12 | **Phần restart agent chưa kiểm được ở Phase 0.** (a) Agent gửi `last_seen_ack` đã lưu trong `Hello`, nhưng Gateway Phase 0 chưa đối chiếu mốc agent báo (mục "Mở phiên và đối chiếu mốc"), nên gửi sai vẫn không lộ. (b) "Server nhận mỗi bản ghi một lần" Phase 0 chỉ suy ra từ mốc đã nhận, vì chưa ghi bản ghi vào Redpanda. (c) Chưa có ca agent chia lại lô cho phần đã gửi mà chưa có `Ack`, vì Phase 0 chưa giữ chỗ (`pending_*`). **Đã đưa vào bản nháp, chưa chốt:** thêm các test này khi có đối chiếu mốc (Phase 2) và khi có Redpanda, giữ chỗ (việc 2.1). | Ticket 09 của Phase 0; mục "Trình tự ghi lô" | Backend | Việc 2.1 và Phase 2 |
