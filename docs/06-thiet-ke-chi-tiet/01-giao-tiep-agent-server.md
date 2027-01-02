# 06.1 – Giao tiếp agent ↔ server

**HLD cha** 04.3 v0.13, mục 2–3, 7, 9.1–9.3, 9.5–9.7, 10–11 và 12.3<br>
**Phía agent** 04.2 v0.11, mục 7.2, 8.1 và 11  
**Trạng thái** Phần Phase 2 đã duyệt (Techlead, theo người dùng, 20/12/2026). Các đề xuất còn ghi “chưa chốt” trong thân và bảng việc mở vẫn chờ quyết định riêng; còn thử R9 với EDR Agent.  
**Thay đổi 07/12/2026** Sửa theo việc còn mở 1–3 và 5–7; đề xuất của người viết, chưa chốt. (1) Đánh số theo bản ghi: lô mang `first_seq`, `count`; agent được chia lô lại khi gửi lại; bỏ fingerprint của lô đã xác nhận. (2) `queue_epoch` trong `Hello`; đối chiếu mốc khi mở phiên, gồm ca agent tạo lại hàng đợi và ca mốc server lùi. (3) `GapNotice` khai báo khoảng đã bỏ; bảng `agent_receive_gap`. (4) `Hello` gửi phiên bản từng mục policy. (5) `RejectCode`, `SessionClosed` kèm lý do đóng phiên; giữ chỗ số trường 10–19 cho chiều xuống. (6) Thêm mục "Một cổng cho đăng ký, phiên và tải gói"; chứng chỉ đã thu hồi qua được bắt tay để nhận `CERT_REVOKED`. (7) Thêm mục "Đối chiếu với các mục 06.1 được dẫn" cho việc mở 4. Sửa theo: mọi mục của tài liệu này. 06.4 (mục 2, 5, 6) và LLD 9.1 (mục 2–6) đã sửa theo trong cùng ngày, xem dòng thay đổi của từng tài liệu. Kế hoạch (mục 1, việc 2.1, 2.4, 7.3 và mục 4) cũng đã sửa theo. Chưa sửa theo: 04.3 mục 9.4 bước 5 (Agent Management bỏ trùng kết quả quét theo `(agent_id, số thứ tự)`; đề xuất theo `event_id` ở 06.4 việc mở 5).  
**Thay đổi 09/12/2026** Đề xuất của người viết, chưa chốt. (1) Proto lab của mục "Protobuf tối thiểu cho lab" được đưa vào repo tại `proto/edr/lab/uplink/v1/uplink.proto`, giữ nguyên tên, số trường, enum và dải `reserved`; `buf lint` cần ba ngoại lệ cho tên đã có (việc mở 8). Sửa theo: mục "Protobuf tối thiểu cho lab", việc mở 8. Chưa sửa theo: không còn chỗ nào trong 06.1. (2) Comment dải `reserved 10 to 19` của `AgentFrame` ghi "chiều xuống" cho một frame đi lên; sửa thành "để agent báo đã nhận policy, lệnh được đẩy xuống", chỉ đổi comment, không đổi hợp đồng. Sửa theo: mục "Protobuf tối thiểu cho lab", `lab/mtls/uplink.proto`, proto của repo. Chưa sửa theo: không còn chỗ nào. (3) Ticket 06 của Phase 0 code phần phiên: `Hello` → `OpenSession` ở Agent Management → `HelloResult`, lô → `Ack` hoặc `Reject`, heartbeat. `Ack` trả sau khi kiểm lô và ghi mốc, chưa ghi Redpanda (việc 2.1). Bảng `agent_receive_cursor` nằm trong database của Agent Gateway theo spec Phase 0, khác mục "Phạm vi và quyết định" và "Tiến độ nhận PostgreSQL" (Agent Management sở hữu). Sửa theo: việc mở 9. Chưa sửa theo: hai mục vừa nêu, chờ việc mở 9 chốt. (4) Phase 0 chưa xử lý `GapNotice`, chưa đối chiếu `queue_epoch` và `last_seen_ack` (Phase 2): `HelloResult` trả mốc server; agent đổi epoch hoặc gửi `GapNotice` thì nhận `SessionClosed` `PROTOCOL_ERROR`. Hành vi tạm chỉ ở Phase 0: `PROTOCOL_ERROR` làm agent dừng nối lại, thay vì `SERVER_UNAVAILABLE` làm agent nối lại mãi mà không qua được. Sửa theo: không cần sửa thân tài liệu, vì Phase 2 làm đúng bảng "Mở phiên và đối chiếu mốc". Chưa sửa theo: không còn chỗ nào. (5) Gateway đóng phiên khi ba chu kỳ heartbeat không nhận frame nào, bằng status `DEADLINE_EXCEEDED` vì `CloseReason` không có lý do hợp; chu kỳ mặc định 30 giây, tối thiểu 1 giây vì `HelloResult` ghi theo giây. Agent giả lập gửi `Heartbeat` theo chu kỳ đó. Sửa theo: việc mở 10. Chưa sửa theo: bảng "Lỗi và hành vi reconnect", chờ việc mở 10 chốt. (6) Phase 0 chỉ nhận `TelemetryBatchV1` (`payload_version` 1) trên luồng telemetry; kiểu khác nhận `UNSUPPORTED_VERSION`. `first_seq` < 1, `count` 0, bản ghi không có `body` nhận `INVALID_BATCH`. Sửa theo: không cần sửa, khớp bảng "Lỗi và hành vi reconnect". Chưa sửa theo: không còn chỗ nào. (7) Code tải gói của việc 0.2 (điều kiện 5): `GET /pkg/agent/{version}/{file}` trên cùng listener, đọc từ thư mục gói Gateway mount qua `os.Root` nên không thoát ra ngoài thư mục; không có chứng chỉ agent trả `401`; tên có `..`, `/`, `\` hoặc bắt đầu bằng dấu chấm, và tệp không có, trả `404`. Gói Phase 0 là tệp lab, chưa ký. Agent giả lập tải vào tệp `.part`, tải tiếp bằng `Range: bytes=<đã có>-` kèm `If-Range` là `Last-Modified` của lần tải trước, nên gói đã đổi thì tải lại từ đầu. Sửa theo: mục "Một cổng cho đăng ký, phiên và tải gói" (thêm đường dẫn, mã `401`, `404` và `If-Range`, ghi là chưa chốt), việc mở 11. Chưa sửa theo: không còn chỗ nào. Chưa code: `503` kèm `Retry-After` khi quá giới hạn tải đồng thời (việc mở 11); `403` cho chứng chỉ đã thu hồi (cùng việc thu hồi chứng chỉ). (8) Code thu hồi chứng chỉ của việc 0.2 (điều kiện 4), giải quyết phần `403` còn thiếu ở mục (7): Gateway tra số sê-ri trong danh sách thu hồi giữ ở bộ nhớ, nạp và làm mới theo 06.11 mục "Danh sách thu hồi ở Gateway"; phiên đang mở nhận `SessionClosed` `CERT_REVOKED` trong một chu kỳ hỏi, `GET /pkg/…` nhận `403`, Enroll nhận `CERT_REVOKED`. Gateway chưa nạp danh sách lần đầu, hoặc không làm mới được quá tuổi tối đa của danh sách (06.11), thì tải gói trả `503` kèm `Retry-After`. Sửa theo: không cần sửa, khớp mục "Một cổng cho đăng ký, phiên và tải gói". Chưa sửa theo: không còn chỗ nào. (9) Test restart của agent giả lập (việc 0.4): bị giết giữa lúc ghi, tắt trước khi ghi `Ack`, xoá tệp trạng thái. Hai điều 06.1 yêu cầu chưa kiểm được qua seam ở Phase 0, ghi ở việc mở 12. Sửa theo: việc mở 12. Chưa sửa theo: không còn chỗ nào.

**Thay đổi 19/12/2026** Đã chốt cho triển khai backend và Agent giả lập Phase 1 (người dùng, 19/12/2026). Sửa theo: [bổ sung Phase 1 đã duyệt](../../.scratch/phase-1-danh-tinh/ban-nhap-06-1-phien-agent.md) quy định mở và đối chiếu phiên, tình trạng Máy, bí mật mã gỡ và đường proxy của lab theo 04.3 v0.8. Chưa sửa theo: 04.2, hợp đồng dùng chung và bài kiểm R9. Cam kết ghi bền và thay đổi mốc nhận thuộc việc 2.1. Các khối Protobuf trong tài liệu này mô tả hợp đồng lab đang chạy ở Phase 0. Đọc phần bổ sung cho thiết kế Phase 1, kể cả khi hành vi Phase 0 trong tài liệu này khác với bản bổ sung.

**Thay đổi 19/12/2026** Theo 04.3 v0.9 và [kế hoạch Phase 2](../04-ke-hoach-trien-khai-backend-va-console.md) đã chốt với người dùng (Q2–Q6, Q10–Q14, Q19–Q22, Q34, Q41, Q46–Q47, Q49–Q50). Sửa theo: hợp đồng gửi, tiến độ PostgreSQL, đối chiếu phiên, giữ chỗ, lỗi, kiểm thử, việc mở 1–3, 9–10, 12. Chưa sửa theo: mã và Protobuf của Phase 1, schema chung với EDR Agent và thử R9. Các khối Protobuf giữ hợp đồng hiện hành để kiểm `make proto-sync`. Thay đổi RPC dưới đây thuộc thiết kế Phase 2 chờ Techlead duyệt.

**Thay đổi 19/12/2026** Theo yêu cầu của người dùng sau review Phase 2 (S1–S2, F1–F3, F9), 04.3 v0.10. Sửa theo: mở phiên, giữ chỗ, khôi phục, nâng cấp, agent.status, bảng đối chiếu 5.2, ca thử và việc mở 13–14. Chưa sửa theo: mã Go, hợp đồng 2B và đối chiếu với EDR Agent.

**Thay đổi 19/12/2026** Theo review lần 2 và lần 3 của bộ LLD Phase 2 (người dùng, 19/12/2026: từ chối hàng đợi đã nghỉ; khôi phục PostgreSQL trong lab là bảo trì có kế hoạch, dừng dịch vụ trước khi restore), 04.3 v0.11. (1) Agent Management lưu mọi hàng đợi đã thấy của Agent và đóng phiên bằng `QUEUE_EPOCH_RETIRED` khi Agent quay lại hàng đợi đã nghỉ. Simulator tạo hàng đợi mới rồi nối lại theo lịch thử lại Q34. (2) Khi khôi phục, cận dưới của phạm vi chặn lấy từ mốc của bản sao, cận trên lấy từ dữ liệu còn trong kho; chỉ chặn epoch hiện hành và epoch chưa xác định, không chặn epoch đã nghỉ. (3) Phát hiện restore tự động, chụp bằng chứng và cách ly phần thiếu bằng chứng được đề xuất ở review lần 2 rồi chuyển sang Phase 7 ở review lần 3, nên không có trong DDL. (4) `Status` áp theo bản cài và hàng đợi, không đòi phiên còn hiệu lực lúc đọc. Tên Máy cắt ký tự trắng như `strings.TrimSpace`. (5) Thêm mục “Thay đổi hợp đồng Phase 2 chờ duyệt” và việc mở 15–16; việc mở 1–3 và 12 giữ nguyên nội dung gốc, nối thêm kết luận. Sửa theo: hợp đồng gửi, `agent.status`, tiến độ PostgreSQL, mở phiên, khôi phục, lỗi và reconnect, ca thử, bảng đối chiếu 5.2, việc mở 1–3, 12, 15–16. Dòng này cũng giải quyết phần “Chưa sửa theo” của dòng 07/12/2026: từ v0.9, 04.3 mục 9.4 bước 5 bỏ trùng theo `event_id`. Chưa sửa theo: mã Go, proto trong repo, 04.2 và cách EDR Agent xử lý hàng đợi đã nghỉ.

**Thay đổi 20/12/2026** Ticket 03 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) code mục “Mở phiên và đối chiếu mốc” và ca hàng đợi đã nghỉ. Tên, số trường, giá trị enum và mã lỗi là **đề xuất của người viết, chưa chốt** (việc mở 15). (1) Khối “Protobuf tối thiểu cho lab” thêm `CLOSE_REASON_QUEUE_EPOCH_RETIRED = 8` theo dòng `CloseReason` của bảng “Thay đổi hợp đồng Phase 2 chờ duyệt”; `proto/` và `lab/mtls/uplink.proto` đổi cùng. (2) Bảng `agent_receive_gap` vào migration `00015_khoang_mat.sql` của Agent Management, chép DDL của mục “Tiến độ nhận PostgreSQL”, thêm khoá ngoại tới `agent` và `agent_session`. (3) `OpenSession` báo hàng đợi đã nghỉ bằng `PERMISSION_DENIED` kèm `OPEN_SESSION_ERROR_REASON_QUEUE_EPOCH_RETIRED` (06.11); Gateway đóng phiên `QUEUE_EPOCH_RETIRED`, không kèm `retry_after_ms`. (4) `last_seen_ack` có luồng không nhận, luồng trùng hoặc số âm là `Hello` sai khuôn dạng: Gateway đóng phiên `PROTOCOL_ERROR`, Agent Management trả `INVALID_ARGUMENT`. Luồng vắng trong `last_seen_ack` tính N = 0. (5) Mỗi lần đổi epoch ghi khoảng loại 2 cho cả năm luồng, kể cả luồng chưa gửi bản ghi nào (mốc cũ 0, khoảng từ 1), vì bảng chỉ miễn mốc MaxInt64. (6) Simulator làm theo đoạn “Simulator nhận `QUEUE_EPOCH_RETIRED`”, nhưng mới có bước đầu của lịch Q34 (1 giây ±20%, không ngắn hơn `retry_after_ms`) và chỉ nối lại một lần; lịch đầy đủ thuộc ticket 04. Sửa theo: khối “Protobuf tối thiểu cho lab”, việc mở 15. Dòng này giải quyết một phần “Chưa sửa theo” của dòng 19/12/2026 cuối: mã Go và proto trong repo cho từ chối hàng đợi đã nghỉ và đối chiếu mốc. Chưa sửa theo: `DeclareGap` (ticket 15 của Phase 2), `GetUplinkHolds` và phần khôi phục (ticket 13); hai ca thử cần bus của ticket 02 (“kho không có bản nào của 31–44 thuộc Nhân sự” và “bản ghi mới được ghi với định danh mới”); 04.2 và cách EDR Agent xử lý hàng đợi đã nghỉ (việc mở 16).

**Thay đổi 20/12/2026** Ticket 04 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) code giới hạn lô, lịch thử lại và chống quá tải theo đoạn “Hàng đợi simulator” và bảng “Lỗi và hành vi reconnect”. Các cách hiểu dưới đây là **đề xuất của người viết, chưa chốt**. (1) Hai giới hạn lô (256 bản ghi, 256 KiB) là hằng chung của simulator và Gateway; 256 KiB đo trên trường `payload` của `UplinkBatch`, không tính lớp bọc. Gateway kiểm hai giới hạn trước khi giải mã, rồi số thứ tự, kiểu lô, giải mã và số phần tử; sai thì `INVALID_BATCH` cho cả lô trước khi giữ chỗ. (2) Bản ghi đơn quá 256 KiB làm simulator từ chối cả lần xếp hàng chứa nó, trước khi cấp số; bộ đếm theo luồng và lý do nằm trong tệp trạng thái của simulator. (3) Với `SEQ_CONFLICT`, `INVALID_BATCH` và `UNSUPPORTED_VERSION`, simulator ghi luồng đã dừng (mã và số đầu của lô) vào tệp trạng thái, giữ nguyên bản ghi; các lần gửi sau, kể cả sau restart, báo luồng đã dừng. Chưa có thao tác có kiểm soát để bỏ lô và mở lại luồng. (4) Lịch Q34: lần thất bại thứ n của một đợt chờ min(1 giây × 2^(n−1), 60 giây) nhân hệ số jitter trong [0,8; 1,2), cắt lại ở 60 giây rồi nâng lên ít nhất `retry_after_ms`. Lần thứ 10 của đợt ghi log suy giảm và nghỉ 5 phút (hoặc `retry_after_ms` nếu dài hơn), không jitter, rồi bắt đầu đợt mới; lô được `Ack` cũng bắt đầu đợt mới. Tín hiệu mạng phục hồi đánh thức ở giờ tín hiệu cộng 1 giây ±20%, không sớm hơn `retry_after_ms` tính từ lúc bắt đầu chờ, không muộn hơn hạn ban đầu, và bắt đầu đợt mới. `RETRY_LATER` gửi lại trên cùng phiên; `SERVER_UNAVAILABLE`, `SERVER_SHUTDOWN`, `QUEUE_EPOCH_RETIRED`, stream đóng không có `SessionClosed` và lỗi gRPC tạm thời mở phiên mới. Đồng hồ và nguồn ngẫu nhiên thay được để test. (5) Nhịp 100 bản ghi/giây là chung cho mọi phiên của một lần gửi: lô n bản ghi giữ n × 10 ms trước lô kế tiếp, lô đầu gửi ngay. Mỗi luồng chỉ một lô chờ xác nhận vì simulator chờ trả lời trước khi gửi lô sau. Gateway không đo nhịp của Agent; nó xử lý tuần tự frame của một phiên nên một phiên chiếm tối đa một chỗ xử lý lô. (6) Gateway xử lý tối đa 64 lô cùng lúc trên mọi phiên (`EDR_AGENT_GATEWAY_MAX_CONCURRENT_BATCHES`, phải dương). Lô lấy chỗ trước khi kiểm khuôn dạng; hết chỗ thì trả ngay `RETRY_LATER` kèm đúng 1 giây, không xếp hàng chờ. Heartbeat và mở phiên không tính vào giới hạn. (7) Hai ca thử cần bus mà dòng ticket 03 để lại có test tích hợp và qua với mã hiện có: bản sao ảnh đĩa mốc 30 không ghi lại 31–43 của A lên `agent.events.raw`, và envelope mang bản ghi số 1 của hàng đợi mới mang `queue_epoch` mới. Sửa theo: không cần sửa thân tài liệu, các mục trên chỉ cụ thể hoá đoạn “Hàng đợi simulator” và bảng “Lỗi và hành vi reconnect”. Dòng này giải quyết phần bus trong “Chưa sửa theo” của dòng ticket 03 ngay trên. Chưa sửa theo: phần kho của ca hàng đợi đã nghỉ (“kho không có bản nào của 31–44 thuộc Nhân sự”, ticket 08); `GapNotice` và giới hạn một `GapNotice` chờ xác nhận mỗi luồng (ticket 15); bộ đếm bản ghi bị từ chối trong `Status` (ticket 16); Gateway vẫn để giới hạn frame gRPC mặc định 4 MiB, nên lô từ 256 KiB tới 4 MiB nhận `INVALID_BATCH`, lớn hơn thì gRPC từ chối thay vì `PROTOCOL_ERROR` như bảng ghi; hàng đợi đầy 64 MiB (ticket 15).

**Thay đổi 20/12/2026** Ticket 09 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) triển khai DDL `agent_receive_hold`, quyền runtime chỉ đọc và RPC `GetUplinkHolds` theo 06.23 mục 3. Sửa theo: mục “Thay đổi hợp đồng Phase 2 chờ duyệt” và việc mở 15. Chưa sửa theo: công cụ phục hồi, quyền phục hồi và chặn lúc nhận (ticket 13).

**Thay đổi 20/12/2026** Ticket 17 thêm tag TELEMETRY và payload ALERT v1, khớp hợp đồng lab trong repo, đề xuất của người viết, chưa chốt cho Agent sản phẩm. Sửa theo: Protobuf tối thiểu cho lab và quy tắc chọn kiểu tải lên. Chưa sửa theo: SCAN (ticket 18).

**Thay đổi 20/12/2026** Theo ticket 18 của Phase 2. Sửa theo: hợp đồng lô ghi thêm payload SCAN v1 của lab theo 06.4. Chưa sửa theo: hợp đồng chính thức với đội EDR Agent (việc mở 4).

**Thay đổi 20/12/2026** Ticket 15 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) code mục “Khai báo khoảng đã bỏ” và phần hàng đợi đầy của đoạn “Hàng đợi simulator”. Các cách hiểu dưới đây là **đề xuất của người viết, chưa chốt**. (1) `DeclareGap` (hợp đồng tại 06.11) nhận phiên, `queue_epoch` của `Hello` và `GapNotice` chép nguyên; trả mốc mới hoặc `expected_seq`. “Số lượng khớp khoảng” là `dropped_records = last_seq − first_seq + 1`; lý do phải là `QUEUE_FULL`. Mọi khai báo sai (không bắt đầu ở mốc + 1, `last_seq < first_seq`, sai số lượng, sai lý do) nhận `INVALID_GAP` kèm mốc + 1, hoặc 0 khi mốc là MaxInt64, và không đổi gì. Luồng ngoài năm luồng nhận `INVALID_GAP` kèm 0 ngay tại Gateway. `DeclareGap` không đổi giờ nhận sự kiện cuối. (2) Gateway cho `GapNotice` lấy một chỗ xử lý lô như một lô: hết chỗ thì trả `RETRY_LATER` kèm 1 giây, chưa gọi Agent Management. Giới hạn một `GapNotice` chờ `Ack` mỗi luồng có sẵn vì Gateway xử lý frame của một phiên tuần tự và simulator chờ trả lời. Lỗi hạ tầng của `DeclareGap` đóng phiên `SERVER_UNAVAILABLE`, vì gửi lại sau khi đã commit sẽ nhận `INVALID_GAP`; Agent đọc mốc qua `HelloResult`. (3) Simulator đo trần bằng tổng byte bản ghi chiếm trong payload lô (tag, độ dài, nội dung), cộng mọi luồng, mặc định 64 MiB (`EDR_AGENT_SIM_QUEUE_LIMIT_BYTES`, phải dương); ghi log cảnh báo từ 80% và mức nghiêm trọng từ 95%; dung lượng tệp SQLite (tệp chính, `-wal`, `-shm`) đo riêng. Chỉ telemetry bị bỏ, cũ nhất trước và vừa đủ chỗ; mọi luồng khác được giữ. Bỏ hết telemetry vẫn thiếu chỗ thì không bỏ gì, từ chối cả lần xếp hàng trước khi cấp số và tăng bộ đếm `queue_full` của luồng. (4) Khoảng bỏ là một dòng mỗi luồng trong tệp trạng thái, ghi cùng giao dịch xoá; `Ack` và `HelloResult` cắt phần server đã có; hàng đợi mới xoá khoảng. `INVALID_GAP` kèm `expected_seq` lớn hơn `first_seq` được coi là mốc server: simulator cắt khoảng rồi khai lại phần còn lại. Trường hợp khác dừng lần gửi nhưng không ghi luồng dừng vào tệp, vì cột `stopped_code` chưa nhận `INVALID_GAP`. (5) Lệnh `queue-full` của simulator chạy ca “Hàng đợi đầy” (mốc 41, bỏ 42–1000) với trần 64 KiB; Playwright lab kiểm chi tiết Máy hiện “Dữ liệu đã bị bỏ”, luồng, giờ và 959 bản ghi. Sửa theo: không cần sửa thân tài liệu, các mục trên cụ thể hoá mục “Khai báo khoảng đã bỏ” và đoạn “Hàng đợi simulator”; việc mở 15. Dòng này giải quyết phần `GapNotice`, giới hạn một `GapNotice` chờ xác nhận và hàng đợi đầy 64 MiB trong “Chưa sửa theo” của dòng ticket 04, và phần `DeclareGap` của dòng ticket 03. Chưa sửa theo: kiểm phạm vi bị chặn sau khôi phục (Q50) trong `DeclareGap`, như `ReserveUplink` và `CommitUplink` (ticket 13); bộ đếm `queue_full` và mức dùng hàng đợi trong `Status` (ticket 16); simulator chưa gửi ALERT và SCAN qua phiên nên phần giữ cảnh báo và lịch sử bảo vệ mới được thử trên tệp trạng thái; 04.2 mục 11 và chính sách bỏ dữ liệu của EDR Agent (việc mở 1).

**Thay đổi 20/12/2026** Ticket 16 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) code mục “Protobuf: trạng thái kết nối Agent” (Q19) và tên Máy qua `Status` (Q41). Các cách hiểu dưới đây là **đề xuất của người viết, chưa chốt** (việc mở 14). (1) Payload `STREAM_STATUS` v1 là `StatusBatchV1` trong khối “Protobuf tối thiểu cho lab”: tên Máy là trường `optional`, hàng đợi có số bản ghi, byte payload chờ gửi, tuổi bản ghi chờ lâu nhất và bộ đếm bản ghi bị từ chối trước khi cấp số; ba trường hàng đợi chờ đội Agent xác nhận ([LLD 9.1 việc mở 6](09-01-xu-ly-su-kien.md)). (2) Gateway ghi `AgentStatus` bằng cùng producer acks=all của lô sự kiện, key `agent_id`, header `edr-type=status`, `edr-version=1`, rồi mới xác nhận lô; `received_at_unix_ms` là giờ Agent Management giữ chỗ lần đầu. Bản tin kết nối thêm header `edr-type=presence`, `edr-version=1`. Gateway không có chỗ ghi `Status` thì từ chối lô `STATUS` bằng `UNSUPPORTED_VERSION`; simulator ghi log rồi vẫn coi lần gửi sự kiện là xong. (3) Agent Management đếm tin bị bỏ ở `edr_agent_management_invalid_status_records_total{error_code}` với sáu mã `MISSING_HEADER`, `DUPLICATE_HEADER`, `UNKNOWN_TYPE`, `UNSUPPORTED_VERSION`, `INVALID_PAYLOAD`, `INVALID_KEY`; tin kết nối sai protobuf hay sai key cũng tính vào hai mã cuối. Nó lưu `Status` mới nhất của mỗi bản cài ở bảng `agent_status_report` (migration 00017) và đổi `agent.hostname`, không đụng `agent_session` hay `agent_receive_pending`. (4) Simulator gửi một `Status` sau khi gửi hết sự kiện trong mỗi lần `Deliver`, khi hàng đợi telemetry đã rỗng nên xếp `Status` không làm bỏ telemetry; `Status` không tính vào nhịp gửi bù. Tuổi bản ghi chờ lâu nhất đo bằng giờ xếp hàng lưu trong tệp trạng thái thay cho đồng hồ đơn điệu. Sửa theo: khối “Protobuf tối thiểu cho lab”, khối và đoạn “Protobuf: trạng thái kết nối Agent”, việc mở 14. Chưa sửa theo: 04.2 mục 11 (nội dung và chu kỳ gửi `Status` của EDR Agent).

**Thay đổi 20/12/2026** Ticket 13 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) code mục “Mất dữ liệu giữ chỗ sau khôi phục (Q50)” theo [ADR 0011](../adr/0011-chan-nhan-va-doc-sau-khoi-phuc.md). Các cách hiểu dưới đây là **đề xuất của người viết, chưa chốt**. (1) `ReserveUplink`, `CommitUplink` và `DeclareGap` kiểm toàn bộ phần chưa xác nhận với khoảng chặn sau khi khoá tiến độ; giao nhau thì rollback và trả lý do mới `UPLINK_ERROR_REASON_RECEIVE_HELD = 7` (hợp đồng tại 06.11). Gateway trả `RETRY_LATER` kèm 60 giây (trần lịch Q34), phiên vẫn mở. (2) Lệnh phục hồi là `edr-agent-management receive-hold restore` và `receive-hold reconcile [--agent UUID]`, chạy bằng role thứ ba `agent_management_restore` (bước cấp quyền tạo role, migration `00018_quyen_phuc_hoi.sql` cấp quyền). Role chỉ đọc cột `agent_id` của `agent`, thêm epoch và chỗ giữ, ghi bảng chặn, thêm kiểm toán, không dời mốc. PostgreSQL đòi quyền `UPDATE` trên một cột để `SELECT … FOR UPDATE`, nên role có `UPDATE (retired_at)` trên `agent_queue_epoch` chỉ để khoá theo thứ tự khoá. Bảng chặn thêm cột `created_at`, `audit_events` thêm cột `details`. Compose có job `agent-management-restore` (profile `tools`) và `scripts/lab-restore.sh backup|restore` chạy đủ quy trình: dừng ba dịch vụ, `pg_restore` trong một giao dịch, migration, lập phạm vi, rồi mới khởi động lại. (3) `restore` từ chối khi role runtime còn phiên trong database (`pg_stat_activity`). Lệnh đọc thẳng mọi partition của bốn topic từ offset còn giữ sớm nhất tới high watermark lúc bắt đầu, không vào consumer group, và gom ClickHouse theo Agent, epoch, luồng bằng `edr_restore`. Lỗi đọc cả một kho (thiếu topic, sai danh tính, broker không trả bản ghi trong 30 giây) thì không ghi gì. Bản ghi có key (hoặc header `edr-agent-id` của DLQ) là UUID mà envelope hỏng, lệch Agent hay sai khoảng số coi là không đọc được kho cho Agent đó: chặn epoch NULL từ 1 tới MaxInt64 trên ba luồng sự kiện. Bản ghi không gắn được với Agent nào chỉ được đếm và báo. Agent có trong kho mà bản sao không có (đăng ký sau lần sao lưu) không có hàng `agent` để gắn epoch nên chỉ được báo, không lập khoảng theo epoch. Epoch chưa xác định là epoch có giờ nhận muộn nhất trong số epoch bản sao không có, bằng nhau thì so byte epoch; `first_seen_at` là giờ nhận sớm nhất thấy trong kho. Mọi Agent ghi trong một giao dịch có khoá advisory, sau commit đọc lại để kiểm từng khoảng; chạy lại không lập trùng. Kiểm toán `receive_hold.restore` ghi khoảng và epoch đã thêm vào `details`. (4) `reconcile` gom bản của từng số từ topic nguồn, DLQ (nhóm, tên Máy, giờ nhận, fingerprint tính từ byte gốc), ClickHouse (không có byte gốc) và chỗ giữ trong bản sao. “Nguồn đối chiếu đầy đủ” nghĩa là mọi partition của topic nguồn của luồng còn giữ từ offset 0. Bản mâu thuẫn thì giữ chặn. Epoch đã nghỉ, và số không vượt mốc của epoch hiện hành, được mở khi các bản khớp hoặc khi không có bản nào mà nguồn đầy đủ. Số sau mốc cần fingerprint từ chỗ giữ có sẵn hoặc từ envelope; lệnh dựng lại chỗ giữ với nhóm, tên Máy và giờ nhận gốc rồi mới mở. Chỉ có bản ClickHouse thì giữ chặn. Epoch chưa xác định, epoch hiện hành mà luồng chưa có mốc của nó, khoảng NULL, Agent có bản hỏng và khoảng dài hơn 2^20 số đều giữ nguyên. Mỗi Agent một giao dịch theo thứ tự khoá (epoch, mốc, hàng chặn theo `hold_id`); phần còn chặn giữ `created_at` của khoảng gốc; lỗi giao dịch thì rollback, lệnh báo lỗi và các Agent khác vẫn được xét. Kiểm toán `receive_hold.reconcile` ghi khoảng đã mở, đã dựng chỗ giữ và còn giữ. (5) Số đo `edr_agent_management_receive_holds` và `edr_agent_management_receive_hold_oldest_age_seconds` trên `/metrics` của Agent Management, tuổi tính bằng đồng hồ PostgreSQL; đọc lỗi thì không xuất số đo. Sửa theo: không cần sửa thân tài liệu, các mục trên cụ thể hoá mục “Mất dữ liệu giữ chỗ sau khôi phục (Q50)”; việc mở 15. Dòng này giải quyết “Chưa sửa theo” của dòng ticket 09 (công cụ phục hồi, quyền phục hồi, chặn lúc nhận) và phần Q50 của `DeclareGap` trong dòng ticket 15. Chưa sửa theo: thu hẹp khoảng NULL và cách ly phần thiếu bằng chứng (Phase 7, ADR 0011); Prometheus lab chưa scrape Agent Management và [LLD 9.1 mục 5.2](09-01-xu-ly-su-kien.md) chưa ghi tên hai số đo; [ADR 0009](../adr/0009-tach-role-migration-va-runtime.md) ghi mỗi database hai role, chưa nêu role phục hồi.

**Thay đổi 20/12/2026** Ticket 20 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) ghi kết quả cuối Phase 2 vào bảng việc mở, không đổi thiết kế. Sửa theo: việc mở 1, 7, 12–16; thoát dấu `|` trong việc mở 15 để bảng giữ đủ cột. Chưa sửa theo: dòng **Trạng thái** và các chỗ còn ghi “chờ Techlead duyệt” sau khi Techlead duyệt bộ LLD Phase 2 (spec, Further Notes).

**Thay đổi 20/12/2026** Lượt sửa cuối Phase 2, theo quyết định của người dùng cùng ngày (spec, Further Notes) và code review toàn nhánh. (1) Dòng **Trạng thái**: phần Phase 2 đã duyệt (Techlead, theo người dùng, 20/12/2026); giải quyết phần “Chưa sửa theo” của dòng ticket 20. (2) **Đã chốt** (người dùng, 20/12/2026): khoảng chặn mọi epoch của Agent không đọc được kho được thay ở Phase 2, không dời sang Phase 7. `receive-hold reconcile` đọc lại kho cho Agent đó khi đang phục vụ; đọc được thì thay bằng các khoảng theo epoch trong cùng giao dịch có khoá và kiểm toán `receive_hold.replace` (mục “Mất dữ liệu giữ chỗ sau khôi phục (Q50)” bước 1, việc mở 15). Migration `00019_phuc_hoi_doc_khoang_mat.sql` cho role phục hồi đọc các cột cần của `agent_receive_gap`. (3) Việc mở 17 ghi giới hạn số khoảng chặn trong một ảnh chụp `GetUplinkHolds`, **đề xuất của người viết, chưa chốt**. (4) Dòng này giải quyết phần “Chưa sửa theo” của dòng ticket 13: LLD 9.1 mục 5.2 đã ghi tên hai số đo phạm vi chặn, ADR 0009 đã nêu role `agent_management_restore`. (5) Lệnh phục hồi và lệnh đối soát đọc thêm `events.norm.dlq`, cho khớp spec (“topic nguồn, DLQ và ClickHouse”) và phát hiện a2 của review trục Spec; danh tính `restore` có thêm quyền READ trên topic này. (6) Simulator chỉ từ chối bản ghi đơn quá 256 KiB, không từ chối cả lần xếp hàng chứa nó; các bản hợp lệ cùng lần gọi vẫn được cấp số liền mạch, lỗi báo vị trí mọi bản bị loại. Theo spec (“bản ghi đơn quá 256 KiB bị từ chối”) và phát hiện c1 của review trục Spec; dòng này thay mục (2) của dòng ticket 04. (7) Đối soát không còn bỏ qua khoảng dài từ 2^20 số: mỗi lần chạy xét 2^20 số đầu của khoảng, phần sau giữ chặn tới lần sau (phát hiện c2 của review trục Spec). Dòng này thay phần “khoảng dài hơn 2^20 số … giữ nguyên” của dòng ticket 13. (8) Trần frame, **đề xuất của người viết, chưa chốt**: frame Agent gửi trên phiên dài tối đa 512 KiB (gấp đôi trần payload), dài hơn thì Gateway đóng phiên `PROTOCOL_ERROR` không kèm `retry_after_ms`; lô vượt 256 KiB payload mà frame còn trong trần vẫn nhận `INVALID_BATCH`. gRPC của Gateway đọc tối đa 1 MiB một message và từ chối message dài hơn trước khi cấp phát; grpc-go tự kết thúc stream khi đọc lỗi, nên frame vượt 1 MiB nhận status `RESOURCE_EXHAUSTED` thay vì `SessionClosed`. Dòng này giải quyết phần “giới hạn frame gRPC mặc định 4 MiB” trong “Chưa sửa theo” của dòng ticket 04. (9) Khôi phục chữ của ba dòng thay đổi cũ mà commit sau đã sửa thẳng (review tài liệu, trục E C3); phần bổ sung ghi lại ở đây. Dòng ticket 17: sau khi gộp ticket 18, `ScanBatchV1` theo cùng quy tắc chọn kiểu tải lên; dòng ticket 18 giải quyết phần “Chưa sửa theo: SCAN (ticket 18)” của dòng ticket 17. Dòng ticket 13: job `agent-management` của Prometheus lab giữ hai số đo phạm vi bị chặn, giải quyết phần “Prometheus lab chưa scrape Agent Management” của dòng đó; đối soát giữ nguyên cả khoảng lập sau lúc lệnh gom bằng chứng. Số migration của role phục hồi trong dòng ticket 13 được sửa tại chỗ thành 00018 (sửa số, không đổi nội dung). Dòng ticket 04: lệnh một lần `kt05` của simulator dừng phần gửi sau `EDR_AGENT_SIM_DELIVER_TIMEOUT` (mặc định 2 phút) để smoke không treo khi Gateway hỏng hẳn. (10) Việc mở 15 ghi thêm các đề xuất chưa chốt của ticket 04 và ticket 17 (review tài liệu, trục E C6). (11) HLD cha ghim 04.3 v0.13: bản 0.12 đổi mục 9.1 (offset khi đích từ chối hẳn) và 0.13 đổi mục 12.1 (DLQ, lùi offset); không mục nào 06.1 dẫn đổi nội dung giao tiếp Agent–server. Sửa theo: HLD cha, trạng thái, mục Q50 bước 1, việc mở 15 và 17, đoạn “Hàng đợi simulator”, mục Q50 bước 4, đoạn “Trình tự ghi lô” (trần frame), bảng “Lỗi và hành vi reconnect” (dòng frame quá lớn); [06.4 mục 1](04-luoc-do-su-kien.md). Chưa sửa theo: phát hiện restore tự động, chụp bằng chứng và cách ly phần thiếu bằng chứng (Phase 7, ADR 0011); tên trường và số enum của hợp đồng Phase 2 (việc mở 15).

**Thay đổi 22/12/2026** Theo [06.16](16-detection-engine-va-luat.md) bước 4 và [ADR 0011](../adr/0011-chan-nhan-va-doc-sau-khoi-phuc.md): khôi phục PostgreSQL của Agent Management thì dừng cả Detection engine; dịch vụ này được gọi `GetUplinkHolds`. Sửa theo: "Mất dữ liệu giữ chỗ sau khôi phục (Q50)" bước 1 và 3, bảng thay đổi hợp đồng Phase 2. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 17 của Phase 3 (người dùng, 24/12/2026: giao các ticket còn lại của đợt 3 và duyệt trước thay đổi LLD đi kèm). (1) `agent.status` mang IP nguồn của kết nối ở `AgentPresenceObservation.connection_ip`; ghi rõ nguồn, nơi lưu, đường đọc và thứ tự nâng cấp. Sửa theo: mục "Protobuf: trạng thái kết nối Agent", [06.11](11-dang-ky-agent.md) mục "Protobuf: quản trị Agent", 06.19 mục 6.4 và việc mở 9. Chưa sửa theo: PROXY protocol cho bộ chia tải.

**Thay đổi 24/12/2026** Ticket 33 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md): danh tính `event-search` được gọi `GetUplinkHolds` khi chạy việc xuất tệp ([LLD 9.9 mục 8](09-09-tra-cuu-nang-cao.md)). Sửa theo: bảng thay đổi hợp đồng Phase 2. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 36 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md) (Q32, người dùng, 24/12/2026). (1) `ProcessActivityV1` thêm trường tuỳ chọn `parent_created_time_unix_ms = 10`: giờ tạo của tiến trình cha, để cây tiến trình chọn đúng cha khi PID bị dùng lại. Agent cũ không gửi vẫn được nhận như trước. Sửa theo: mục "Protobuf tối thiểu cho lab", `proto/`, `lab/mtls/uplink.proto`. Chưa sửa theo: hợp đồng thật của Agent (đội Agent).

**Thay đổi 25/12/2026** Theo [LLD 9.3](09-03-gui-xuong-agent.md) phần lệnh đã duyệt (người dùng, 25/12/2026); chưa có mã. (1) Luồng `STREAM_COMMAND_RESULT` mang kết quả lệnh. Gặp `UNSUPPORTED_VERSION` trên luồng này thì Agent giữ bản ghi và thử lại ở phiên sau; Gateway nhận tối đa 600 bản ghi mỗi phút cho mỗi Agent. Sửa theo: mục "Protobuf tối thiểu cho lab" (phần chữ), "Lỗi và hành vi reconnect", "Đối chiếu với các mục 06.1 được dẫn". (2) `last_command_seq` không dùng nữa; Agent bỏ trùng theo mã lệnh. Sửa theo: mục "Protobuf tối thiểu cho lab" (phần chữ). (3) Khôi phục database của Agent Management thì phải chọn trước cách xử lý lệnh đang chờ. Sửa theo: mục "Mất dữ liệu giữ chỗ sau khôi phục (Q50)" bước 1. (4) Thông báo có lệnh chờ đánh thức thẳng phiên, không qua `CheckSessions`. Sửa theo: mục "Protobuf: thông báo thay đổi và đối chiếu phiên" (phần chữ). Chưa sửa theo: khối `uplink.proto` (gồm chú thích của `last_command_seq`), khối `agent_downlink.proto` và `lab/mtls/uplink.proto`, đổi cùng mã ở ticket 03 của Phase 4; `scripts/lab-restore.sh`, ở ticket 11.

**Thay đổi 25/12/2026** Đợt 1 của Phase 4 đã có mã (ticket 02–12), không đổi thiết kế. (1) Bỏ các ghi chú "chưa có mã" của phần lệnh. Sửa theo: phần lệnh ở "Protobuf tối thiểu cho lab", "Lỗi và hành vi reconnect", "Mất dữ liệu giữ chỗ sau khôi phục (Q50)" và "Đối chiếu với các mục 06.1 được dẫn". Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Theo [LLD 9.3 phần nhóm và policy](09-03-gui-xuong-agent.md#phần-hai--nhóm-và-policy) đã duyệt (người dùng, 25/12/2026); chưa có mã. (1) `Hello.policy_versions` không dùng nữa (Đ11): Agent khai từng mục policy kèm chuỗi băm của nội dung ở trường mới `policy_sections`. Sửa theo: mục "Protobuf tối thiểu cho lab" (phần chữ), việc mở 5. (2) Policy đi trong hai frame `PolicyUpdate` và `PolicyReport`; thông báo đổi policy đánh thức thẳng phiên. Sửa theo: mục "Protobuf: thông báo thay đổi và đối chiếu phiên" (phần chữ), "Đối chiếu với các mục 06.1 được dẫn". (3) Bỏ câu nói chú thích của `last_command_seq` còn ghi cách cũ, vì ticket 03 đã sửa chú thích đó. Sửa theo: mục "Protobuf tối thiểu cho lab" (phần chữ). Chưa sửa theo: khối `uplink.proto` (gồm chú thích của `policy_versions`), `agent_presence.proto`, `agent_downlink.proto` và `lab/mtls/uplink.proto`, đổi cùng mã ở ticket 16 của Phase 4.

**Thay đổi 26/12/2026** Đợt 2 của Phase 4 đã có mã (ticket 14–24), không đổi thiết kế. (1) Bỏ các ghi chú "chưa có mã" của phần policy; các khối Protobuf đã đổi cùng mã nên dòng này giải quyết phần "Chưa sửa theo" của dòng trên. Sửa theo: phần chữ ở "Protobuf tối thiểu cho lab" và "Protobuf: thông báo thay đổi và đối chiếu phiên", "Đối chiếu với các mục 06.1 được dẫn". Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Theo [LLD 9.4](09-04-ket-qua-bao-ve-tai-may.md) đã duyệt (người dùng, 26/12/2026). (1) Khối `uplink.proto` thêm lệnh khôi phục tệp, ba mục policy, lần chạy bị chặn, mã mục cách ly của cảnh báo và `accepts_quarantine_inventory`. (2) Luồng SCAN có thêm `payload_version` 2 cho bản kê cách ly. Sửa theo: "Protobuf tối thiểu cho lab", bảng "Lỗi và hành vi reconnect". Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Theo [LLD 9.4 mục 5.4](09-04-ket-qua-bao-ve-tai-may.md#54-một-agent-gửi-dồn) (Đ12), là **đề xuất của người viết, chưa chốt**: luồng SCAN có trần 600 bản ghi mỗi phút mỗi Agent, cùng cách trả lời với luồng kết quả lệnh. Sửa theo: bảng lỗi khi gửi lô. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** **Đã chốt** (người dùng, 26/12/2026): trần luồng SCAN ở dòng trên. Sửa theo: không cần sửa chỗ nào khác. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Theo [LLD 9.7](09-07-vong-doi-agent.md) đã duyệt (người dùng, 26/12/2026). (1) `UNENROLLED` chỉ khi bản cài đã kết thúc; chứng chỉ ngoài thời hạn và Agent không có hồ sơ nhận `SERVER_UNAVAILABLE` 5 phút. Sửa theo: bảng lỗi khi nối lại. (2) `Hello.uninstall_code_version`, `HelloResult.accepts_uninstall_event`, `current_version` trong hai message về bí mật mã gỡ, `GatewayFrame.uninstall_secret_session`, thông báo và cờ đối chiếu cho bí mật mới. Sửa theo: khối "Protobuf tối thiểu cho lab", khối đối chiếu phiên. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo vòng hỏi Phase 6 (người dùng, 29/12/2026, Q9, Q16, Q19 Phase 6). (1) Không có `PackageNotice`: phiên bản Agent đích và bộ nhận diện cần có là hai mục mới của `PolicyUpdate` ([ADR 0019](../adr/0019-ban-cap-nhat-di-qua-duong-policy.md)). (2) Gateway giới hạn số lượt tải gói cùng lúc. (3) Agent báo thêm tình trạng lớp bảo vệ. Sửa theo: việc mở 6 và 11. Chưa sửa theo: khối protobuf và chú thích `reserved 13 to 19`, viết ở LLD của Phase 6.

**Thay đổi 30/12/2026** Theo [06.20](20-update-service.md) (tự duyệt, 30/12/2026). (1) Thêm đường tải bộ nhận diện `/pkg/content/…` và tệp `package.manifest`. (2) Chốt đường dẫn, mã trả và cách tải tiếp; không dùng `ETag`. Sửa theo: mục "Một cổng cho đăng ký, phiên và tải gói", việc mở 11. Chưa sửa theo: con số giới hạn lượt tải cùng lúc, viết ở LLD nâng cấp Agent.

**Thay đổi 30/12/2026** Theo [06.21](21-nang-cap-agent.md) (tự duyệt, 30/12/2026; ticket 08 của Phase 6); chưa có mã. (1) Gateway cho tối đa 32 lượt tải cùng lúc; dòng này giải quyết phần "Chưa sửa theo" của dòng trên. Sửa theo: mục "Một cổng cho đăng ký, phiên và tải gói", việc mở 11. (2) Thêm `UpgradeReport`, `UpgradeAck`, `Hello.upgrade`, `HelloResult.accepts_upgrade_report` và mục policy `POLICY_SECTION_AGENT_VERSION`. Chưa sửa theo: các khối Protobuf, sửa cùng mã của ticket 09 và 10 của Phase 6.

**Thay đổi 30/12/2026** Theo [06.20](20-update-service.md) (tự duyệt, 30/12/2026, khi làm ticket 37). (1) `If-Range` mang giờ phát hành đã ký thay cho `Last-Modified` mà Agent tự lưu; hai giá trị này bằng nhau với mọi tệp của kho. (2) Phiên bản trong URL phải viết đúng dạng ba số. Sửa theo: mục "Một cổng cho đăng ký, phiên và tải gói". Chưa sửa theo: không.

**Thay đổi 30/12/2026** Ticket 09 của Phase 6, không đổi quyết định nào. `POLICY_SECTION_AGENT_VERSION = 5` và `AgentVersionV1` đã vào khối proto lab theo [06.21 mục 12.1](21-nang-cap-agent.md#121-với-agent-uplinkproto). Sửa theo: mục "Protobuf tối thiểu cho lab", `proto/edr/lab/uplink/v1/uplink.proto`, `lab/mtls/uplink.proto`. Chưa sửa theo: `UpgradeReport`, `UpgradeAck`, `Hello.upgrade` và `HelloResult.accepts_upgrade_report`, ở ticket 10 của Phase 6.

**Thay đổi 30/12/2026** Ticket 10 của Phase 6, không đổi quyết định nào. `UpgradeReport`, `UpgradeAck`, `UpgradeStatus`, `Hello.upgrade` và `HelloResult.accepts_upgrade_report` đã vào khối proto lab theo [06.21 mục 12.1](21-nang-cap-agent.md#121-với-agent-uplinkproto); dải `reserved` của `AgentFrame` và `GatewayFrame` thu lại tương ứng. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên và của dòng ticket 08. Sửa theo: mục "Protobuf tối thiểu cho lab", `proto/edr/lab/uplink/v1/uplink.proto`, `lab/mtls/uplink.proto`. Chưa sửa theo: không.

**Thay đổi 30/12/2026** Theo [06.20 mục 25.1](20-update-service.md#251-với-agent-uplinkproto) (tự duyệt, 30/12/2026; ticket 15 của Phase 6); chưa có mã. (1) Agent phải gửi `Status` mỗi phút; trước đây chỉ `agent-sim` tự làm vậy. (2) `Hello.content_version` không dùng; bản bộ nhận diện đang chạy nằm trong `Status`. Sửa theo: đoạn "Nhịp `Status`" ở mục "Protobuf: trạng thái kết nối Agent". (3) Thêm `ContentLoadRequest`, `ContentLoadAnswer`, `ContentStatus`, `HelloResult.accepts_content_load` và mục policy `POLICY_SECTION_CONTENT`. Chưa sửa theo: khối "Protobuf tối thiểu cho lab", gồm chú thích của `content_version`, sửa cùng mã của ticket 16.

**Thay đổi 30/12/2026** Theo [LLD 9.4 mục 21.1](09-04-ket-qua-bao-ve-tai-may.md#211-với-agent-uplinkproto) (tự duyệt, 30/12/2026; ticket 15 của Phase 6); chưa có mã. (1) Thứ tự gửi `Status` so với telemetry, số `Status` chưa được Ack, và `Status` lúc Agent dừng hay Máy ngủ. Sửa theo: đoạn "Nhịp `Status`". (2) `Status` mang thêm tình trạng lớp bảo vệ. Chưa sửa theo: khối "Protobuf tối thiểu cho lab", sửa cùng mã của ticket 20.

**Thay đổi 30/12/2026** Ticket 16 của Phase 6, không đổi quyết định nào. `ContentTargetV1`, `ContentWithdrawal`, `ContentStatus`, `ContentLoadRequest`, `ContentLoadAnswer`, `ContentFailure`, `HelloResult.accepts_content_load`, `StatusV1.content` và `POLICY_SECTION_CONTENT` đã vào khối proto lab theo [06.20 mục 25.1](20-update-service.md#251-với-agent-uplinkproto); hai dải `reserved` thu lại tương ứng, và chú thích của `content_version` nói trường này không dùng. Dòng này giải quyết phần "Chưa sửa theo" của dòng theo 06.20 mục 25.1 ở trên. Sửa theo: mục "Protobuf tối thiểu cho lab", `proto/edr/lab/uplink/v1/uplink.proto`, `lab/mtls/uplink.proto`. Chưa sửa theo: không.

**Thay đổi 30/12/2026** Ticket 20 của Phase 6, không đổi quyết định nào. `agent-sim` báo tình trạng lớp bảo vệ và làm ba luật ở đoạn "Nhịp `Status`"; luật "gửi `Status` trước" áp khi telemetry đang chờ dài hơn một lô, vì một lô đi ngay trong một lượt. Sửa theo: khối "Protobuf tối thiểu cho lab", `lab/mtls/uplink.proto`. Giải quyết phần "Chưa sửa theo" của dòng ticket 15 ở trên. Chưa sửa theo: không.

## Phạm vi và quyết định

Gateway kết thúc mTLS. Agent Management sở hữu danh tính, phiên đang hoạt động và tiến độ nhận bền trong PostgreSQL. Agent Gateway sở hữu kết nối sống và ghi bus. Sau khi đăng ký qua TLS chỉ xác thực server, agent dùng chứng chỉ riêng và gửi `Hello` để mở phiên. Mã số trường protobuf và gRPC stream dưới đây dành cho simulator. 04.3 để ngỏ transport thật ở R9, vì vậy kiểu nghiệp vụ và quy tắc retry có thể được dùng qua framing khác sau khi đối chiếu.

Bản nháp này đặc tả phần dùng cho [luồng 9.1](09-01-xu-ly-su-kien.md). CA, phát hành chứng chỉ và token thuộc 06.11. Payload đầy đủ của policy, lệnh, cập nhật và `agent.status` được mở rộng theo LLD của từng tính năng. Quy tắc tiến độ áp dụng từ Phase 2 của lab theo [ADR 0010](../adr/0010-agent-management-so-huu-moc-nhan.md). Schema dùng chung với agent do Techlead giữ (04.3, mục 3 và 12.3).

## Hợp đồng gửi và mở lại phiên

| Dữ liệu | Nguồn sự thật và quy tắc |
| --- | --- |
| `agent_id` | Gateway trích từ chứng chỉ đã xác thực, rồi gọi Agent Management. Client không cấp danh tính bằng metadata hay nội dung batch. |
| Nhóm, tên Máy và giờ nhận | Agent Management lấy nhóm và hostname từ hồ sơ Agent khi giữ chỗ lần đầu cho từng bản ghi. Gửi lại dùng đúng bộ ba đã giữ, kể cả khi Agent chuyển nhóm, đổi tên hoặc ghép lại lô. |
| Phiên | `OpenSession` cấp ID phiên. Agent Management kiểm phiên hiện tại trước mỗi lần giữ chỗ và lưu tiến độ. Phiên thay thế làm ID cũ mất hiệu lực; phiên cũ nhận `SessionClosed` kèm lý do. |
| Hàng đợi | `queue_epoch` là 16 byte ngẫu nhiên agent sinh khi tạo hàng đợi gửi, gửi trong `Hello`. Mọi luồng của một hàng đợi dùng chung epoch. Gateway gắn epoch vào envelope. Số bắt đầu từ 1 khi tạo hàng đợi. Khi khôi phục, epoch khác còn có thể do server đang giữ bản sao cũ. Đối chiếu cả mốc Agent báo. Agent Management lưu mọi epoch đã thấy của Agent. Epoch đã nghỉ không được mở lại: `Hello` mang epoch đó nhận `SessionClosed` `QUEUE_EPOCH_RETIRED` (mục “Mở phiên và đối chiếu mốc”). |
| Số thứ tự | Đánh theo từng bản ghi, mỗi luồng một dãy liền mạch bắt đầu từ 1. Khoá logic của một bản ghi là `(agent_id, queue_epoch, stream, record_seq)`. Lô mang `first_seq` và `count`; phần tử thứ i của lô có số `first_seq + i`. Agent giữ nguyên byte và số của từng bản ghi tới khi có `Ack`, nhưng được chia lô lại khi gửi lại. Mỗi luồng có tối đa một lô hoặc `GapNotice` chưa nhận `Ack` trong lab. |
| `HelloResult` | Trả giờ server, chu kỳ heartbeat và mốc đã ghi bền liên tục của từng luồng, sau khi đối chiếu epoch và mốc agent báo (mục "Mở phiên và đối chiếu mốc"). Agent bỏ khỏi hàng đợi các bản ghi tới mốc đó và gửi tiếp từ bản ghi kế tiếp. |
| `Ack` | Lũy kế theo từng luồng: số lớn nhất đã nhận liền mạch. Với lô mới, Gateway chỉ trả mốc sau khi broker xác nhận ghi đủ và Agent Management lưu bền mốc. Với `GapNotice`, xác nhận sau khi lưu khoảng và mốc, không ghi sự kiện giả. ClickHouse và SOC có thể xử lý sau. |
| Khoảng thiếu | Agent bỏ bản ghi đã cấp số, ví dụ khi hàng đợi đầy thì bỏ telemetry cũ nhất (04.2, mục 11), thì gửi `GapNotice` cho khoảng ngay sau mốc. Server ghi khoảng mất và dời mốc. Nếu khoảng khai báo giao với phạm vi bị chặn sau khôi phục (Q50), server từ chối cả lần khai báo và trả `RETRY_LATER`. Bản ghi đã khai báo bỏ không được gửi lại. |

### Protobuf tối thiểu cho lab

Các message dưới đây đủ đặc tả envelope, phát lại, khoảng thiếu, đóng phiên và một mẫu telemetry đăng nhập. Transport lab dùng gRPC hai chiều trên mTLS sau khi simulator có chứng chỉ CA lab. Các số trường của sản phẩm cần được đối chiếu theo 06.1 chính thức trước khi ghép agent thật. Simulator đang dùng proto này. Áp quy tắc tiến hoá protobuf cho mọi phiên bản lab, gồm giữ số trường cũ và đánh dấu `reserved` khi bỏ trường. [Protocol Buffers, cập nhật message](https://protobuf.dev/programming-guides/proto3/#updating)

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
  // Kết quả lệnh (CommandResultBatchV1).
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
  // Không dùng (LLD 9.3 Đ2): Agent bỏ trùng theo command_id. Agent gửi 0, server
  // không đọc. Giữ số trường để không ai dùng lại cho nghĩa khác.
  int64 last_command_seq = 4;
  // Không dùng (LLD 9.3 Đ11): phiên bản policy là SHA-256 của nội dung, ở policy_sections.
  // Agent để trống, server không đọc. Giữ số trường để không ai dùng lại cho nghĩa khác.
  repeated PolicySectionVersion policy_versions = 5;
  // Không dùng: Agent để trống, server không đọc. Bộ nhận diện đang chạy nằm ở StatusV1.content, vì nó đổi giữa phiên.
  string content_version = 6;
  // Mốc agent thấy lần cuối cho từng luồng. Server đối chiếu với mốc của mình
  // để phát hiện mốc server lùi (06.1 mục "Mở phiên và đối chiếu mốc").
  repeated Cursor last_seen_ack = 7;
  // Định danh hàng đợi của agent, đúng 16 byte. Đổi khi agent tạo lại hàng
  // đợi; server thấy đổi thì biết dãy số bắt đầu lại.
  bytes queue_epoch = 8;
  // Agent có thể lưu và xác nhận bí mật mã gỡ trên phiên này.
  bool supports_uninstall_secret = 9;
  // Các loại lệnh Agent nhận được trong phiên này. Rỗng là chưa hỗ trợ lệnh; server sẽ không
  // gửi frame Command. Tối đa 32 giá trị khác nhau, phần thừa bị bỏ.
  repeated CommandKind supported_commands = 10;
  // Tình trạng từng mục policy Agent hỗ trợ; vắng mục nào là chưa hỗ trợ mục đó và server không gửi nó
  // xuống (LLD 9.3 mục 23.1). Tối đa 16 phần tử, phần thừa bị bỏ.
  repeated PolicySectionStatus policy_sections = 11;
  // Phiên bản mã gỡ cao nhất Agent biết kiểm, 0 hoặc vắng là chưa biết (LLD 9.7 mục 8.1). Khai từ 1 thì Agent cũng nhận
  // được bí mật mã gỡ mới giữa phiên và tin UninstallSecretSession trong GatewayFrame.
  uint32 uninstall_code_version = 12;
  // Lần nâng cấp gần nhất chưa kết thúc tốt đẹp mà Agent còn nhớ; vắng là không có (06.21 mục 7.3).
  UpgradeStatus upgrade = 13;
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
  // Gateway này nhận lô SCAN payload_version 2. Vắng thì Agent không gửi bản kê cách ly (LLD 9.4 mục 8.1).
  bool accepts_quarantine_inventory = 5;
  // Gateway này nhận UninstallEvent trên luồng SCAN và trả lời mọi báo cáo về bí mật mã gỡ. Vắng thì Agent gỡ mà không
  // báo (LLD 9.7 mục 8.1).
  bool accepts_uninstall_event = 6;
  // Server trả lời được UpgradeReport trong phiên này. Vắng thì Agent không gửi và không bắt đầu nâng cấp (06.21 mục 7.1).
  bool accepts_upgrade_report = 7;
  // Server trả lời được ContentLoadRequest trong phiên này. Vắng thì Agent không gửi và giữ nguyên bộ nhận diện đang dùng.
  bool accepts_content_load = 8;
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
  // Phiên bản server đang dùng để tính mã gỡ, 0 khi chưa có cái nào được xác nhận. Agent đang giữ đúng phiên bản này thì
  // bỏ các bí mật có số nhỏ hơn; không giữ thì báo LOST (LLD 9.7 mục 6.1).
  uint64 current_version = 3;
}

// Gateway gửi sau HelloResult có PENDING, chỉ trên cùng stream. Phiên khai uninstall_code_version từ 1 còn nhận nó giữa
// phiên, khi Administrator cấp lại bí mật.
message UninstallSecretOffer {
  uint64 secret_version = 1; // Trùng phiên bản trong HelloResult, để Agent lưu và báo lại.
  bytes secret = 2; // 32 byte từ Agent Management, chỉ chuyển qua mTLS.
  uint64 current_version = 3; // Như UninstallSecretSession.current_version.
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
  // queue_epoch của Hello thuộc hàng đợi đã nghỉ (Agent đã đổi hàng đợi, hoặc
  // Máy khôi phục ảnh đĩa cũ). Server không đổi gì; agent không gửi lại hàng
  // đợi đó, tạo hàng đợi mới đánh số từ 1 rồi nối lại theo lịch thử lại có
  // jitter. Agent cũ chưa biết giá trị này xử lý như lý do không xác định.
  CLOSE_REASON_QUEUE_EPOCH_RETIRED = 8;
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
    // Trả lời một PolicyUpdate, chỉ trên chính stream đã nhận nó.
    PolicyReport policy_report = 10;
    // Hỏi hoặc báo về việc nâng cấp. Chỉ gửi khi HelloResult.accepts_upgrade_report.
    UpgradeReport upgrade_report = 11;
    // Xin nạp một bộ nhận diện đã tải đủ. Chỉ gửi khi HelloResult.accepts_content_load.
    ContentLoadRequest content_load_request = 12;
  }
  // 13–19: dành cho phần sau của LLD luồng 9.3, 9.5 và 9.7.
  reserved 13 to 19;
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
    // Bí mật của Agent đã được xác thực, gửi sau HelloResult có PENDING hoặc khi cấp lại giữa phiên.
    UninstallSecretOffer uninstall_secret_offer = 5;
    // Một lệnh. Chỉ gửi cho Agent đã khai loại lệnh đó, sau HelloResult.
    Command command = 10;
    // Các mục policy đang lệch. Chỉ gửi mục Agent đã khai trong Hello, sau HelloResult.
    PolicyUpdate policy_update = 11;
    // Trạng thái bí mật mã gỡ sau một báo cáo của Agent hoặc sau khi hỏi lại. Chỉ gửi cho phiên khai
    // uninstall_code_version từ 1: Agent bản cũ gặp frame này thì ngừng gửi (LLD 9.7 mục 6.2).
    UninstallSecretSession uninstall_secret_session = 12;
    // Trả lời một UpgradeReport của chính stream này.
    UpgradeAck upgrade_ack = 13;
    // Trả lời một ContentLoadRequest của chính stream này.
    ContentLoadAnswer content_load_answer = 14;
  }
  // 15–19: chiều xuống, dành cho phần sau của LLD luồng 9.3, 9.5 và 9.7.
  reserved 15 to 19;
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
    // Tạo hoặc kết thúc tiến trình.
    ProcessActivityV1 process = 11;
    // Nạp một DLL.
    ModuleLoadV1 module_load = 12;
    // Mở một kết nối.
    NetworkOpenV1 network_open = 13;
    // Tạo tệp.
    FileCreateV1 file_create = 14;
    // Event Log 7045: tạo dịch vụ.
    WindowsServiceCreateV1 windows_service_create = 15;
    // Event Log 4698: tạo tác vụ theo lịch.
    ScheduledTaskCreateV1 scheduled_task_create = 16;
  }
}

// Ảnh tiến trình, DLL hay tệp quan sát trên Máy. Tên lấy từ thành phần cuối của path.
message FileObservationV1 {
  // Đường dẫn được ghi ở nguồn, giữ nguyên kể cả dấu gạch chéo Windows.
  string path = 1;
  // Dấu vân tay dạng hex; rỗng nếu cảm biến chưa tính được.
  string sha256 = 2;
  // Dấu vân tay SHA-1 nếu có.
  string sha1 = 3;
  // Dấu vân tay MD5 nếu có.
  string md5 = 4;
  // Tên chủ thể chứng thư Authenticode nếu cảm biến có ghi nhận.
  string signer_subject = 5;
  // Kích thước byte; vắng khi chưa đo, 0 là tệp rỗng.
  optional int64 size = 6;
  // Tài khoản chủ sở hữu tệp theo nguồn.
  string owner = 7;
}

// Tạo hoặc kết thúc tiến trình từ cảm biến ETW.
message ProcessActivityV1 {
  // Chọn activity của Process Activity OCSF (06.4).
  enum Operation {
    // Thiếu thao tác, không chuẩn hoá được.
    OPERATION_UNSPECIFIED = 0;
    // Tiến trình khởi chạy.
    OPERATION_LAUNCH = 1;
    // Tiến trình kết thúc.
    OPERATION_TERMINATE = 2;
    OPERATION_LAUNCH_BLOCKED = 3; // Chặn ứng dụng không cho chạy (LLD 9.4 mục 7).
  }
  // Thao tác ETW ghi nhận.
  Operation operation = 1;
  // PID của tiến trình được quan sát.
  uint32 pid = 2;
  // PID cha, 0 nếu nguồn không ghi nhận.
  uint32 parent_pid = 3;
  // Giờ tiến trình khởi tạo, mili giây UTC; vắng khi nguồn không có.
  int64 created_time_unix_ms = 4;
  // Ảnh thực thi, kèm hash hoặc chữ ký nếu được thu.
  FileObservationV1 image = 5;
  // Dòng lệnh của tiến trình từ cảm biến.
  string cmd_line = 6;
  // Tài khoản của tiến trình.
  string account = 7;
  // SID của tài khoản tiến trình.
  string sid = 8;
  // Mức toàn vẹn đã đổi về mã OCSF v1.4.0, vắng khi chưa quan sát.
  optional uint32 integrity_id = 9;
  // Giờ tạo của tiến trình cha, mili giây UTC; vắng khi nguồn không có. Đi cùng
  // parent_pid để phân biệt hai tiến trình dùng chung một PID ở hai lúc khác nhau.
  int64 parent_created_time_unix_ms = 10;
  // Mục policy đã chặn; chỉ có khi operation là LAUNCH_BLOCKED.
  AppBlockMatchV1 app_block = 11;
}

// Nạp DLL từ cảm biến ETW.
message ModuleLoadV1 {
  // Tiến trình đã nạp DLL.
  uint32 pid = 1;
  // DLL được nạp, gồm đường dẫn và thông tin thu được.
  FileObservationV1 file = 2;
}

// Hai đầu của kết nối IP từ cảm biến ETW.
message NetworkEndpointV1 {
  // Địa chỉ IPv4 hoặc IPv6 từ cảm biến.
  string ip = 1;
  // Cổng từ nguồn, vắng nếu giao thức không mang cổng.
  optional uint32 port = 2;
}

// Mở kết nối từ cảm biến ETW.
message NetworkOpenV1 {
  // Tiến trình trên Máy gắn với kết nối, 0 nếu chưa quan sát được.
  uint32 pid = 1;
  // Đầu khởi tạo kết nối.
  NetworkEndpointV1 source = 2;
  // Đầu đáp ứng kết nối.
  NetworkEndpointV1 destination = 3;
  // Số giao thức IP theo IANA, vắng nếu nguồn không xác định.
  optional uint32 protocol_num = 4;
  // Chiều theo OCSF v1.4.0 (0 chưa biết, 1 vào, 2 ra, 3 nội bộ).
  uint32 direction_id = 5;
}

// Tệp mới ghi bởi cảm biến ETW.
message FileCreateV1 {
  // PID của tiến trình tạo tệp.
  uint32 pid = 1;
  // Tệp được tạo, có thể chưa băm được tại lúc tạo.
  FileObservationV1 file = 2;
}

// Dữ liệu đã tách trường của Windows Event Log 7045.
message WindowsServiceCreateV1 {
  // Tên dịch vụ từ ServiceName.
  string name = 1;
  // ImagePath của dịch vụ, có thể kèm đối số.
  string cmd_line = 2;
  // Tài khoản dịch vụ chạy dưới đó, từ AccountName.
  string service_account = 3;
}

// Dữ liệu đã tách trường của Windows Event Log 4698.
message ScheduledTaskCreateV1 {
  // Tên tác vụ từ TaskName.
  string name = 1;
  // Đường dẫn thực thi từ Exec/Command.
  string executable_path = 2;
  // Dòng lệnh gồm đường dẫn và đối số từ Exec, khi ghi nhận được.
  string cmd_line = 3;
  // Tên tài khoản tạo từ Subject; rỗng nếu nguồn không ghi.
  string subject_account = 4;
  // SID người tạo từ Subject; rỗng nếu nguồn không ghi.
  string subject_sid = 5;
  // Tài khoản hoặc nhóm chạy tác vụ lấy từ Principal.
  string run_as = 6;
}

// Payload của STREAM_ALERT, payload_version = 1.
message AlertBatchV1 {
  // Trường 1 giữ byte từng phần tử cho Gateway và công cụ DLQ.
  repeated AlertItemV1 events = 1;
}

// Một cảnh báo quan sát trên Máy, lưu vào kho sự kiện (06.4).
message AlertItemV1 {
  // Giờ phát hiện ở Máy, mili giây UTC.
  int64 event_time_unix_ms = 1;
  // Tag riêng, để không giải mã nhầm phần tử của TELEMETRY thành ALERT.
  EndpointAlertV1 finding = 20;
}

// Phát hiện tổng hợp tại Máy cho schema lab.
message EndpointAlertV1 {
  // Hành động tại Máy, đổi sang security_control của OCSF ở Event normalize.
  enum Action {
    // Cảm biến không báo hành động.
    ACTION_UNSPECIFIED = 0;
    // Phát hiện, không can thiệp.
    ACTION_DETECTED = 1;
    // Đã chặn hoạt động.
    ACTION_BLOCKED = 2;
    // Đã cách ly tệp.
    ACTION_QUARANTINED = 3;
    // Đã xoá tệp.
    ACTION_DELETED = 4;
  }
  // Định danh phát hiện do cảm biến cấp, tách với event_id của EDR Server.
  string uid = 1;
  // Loại phát hiện do cảm biến báo.
  string detection_type = 2;
  // Mức độ do nguồn quy về mã OCSF v1.4.0, 0 nếu chưa biết.
  uint32 severity_id = 3;
  // Đối tượng tệp do cảm biến ghi nhận.
  FileObservationV1 file = 4;
  // Hành động đã ghi nhận trên Máy.
  Action action = 5;
  // PID của tiến trình liên quan nếu nguồn có ghi nhận.
  uint32 pid = 6;
  // Mục cách ly do phát hiện này tạo ra, để từ cảnh báo tới được tệp; rỗng khi không có.
  string quarantine_item_id = 7;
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

// Payload của STREAM_STATUS, payload_version = 1 (06.1 việc mở 14, đề xuất
// chưa chốt). Gateway phát từng phần tử lên agent.status, không qua OCSF.
message StatusBatchV1 {
  // Trường 1 giữ byte từng phần tử như các kiểu lô khác.
  repeated StatusV1 events = 1;
}

// Thông tin Máy và hàng đợi gửi tại lúc Agent lập Status.
message StatusV1 {
  // Tên Máy hiện tại. Vắng hẳn: không đổi tên đã lưu; chuỗi rỗng hoặc toàn
  // khoảng trắng: lưu rỗng, hiển thị "Chưa biết". optional để phân biệt hai
  // trường hợp.
  optional string hostname = 1;
  // Hàng đợi gửi lúc lập Status; vắng khi Agent chưa đo được.
  StatusQueueV1 queue = 2;
  // Lớp bảo vệ của Máy lúc lập Status (LLD 9.4 mục 21.1). Vắng: Agent bản cũ,
  // hoặc vừa khởi động nên chưa biết; server hiện "Chưa biết" nhưng vẫn nhớ
  // trạng thái và bộ đếm trước đó.
  ProtectionStatus protection = 3;
  // Bộ nhận diện đang chạy và lần nạp lỗi gần nhất. Vắng hẳn: Agent bản cũ, server hiện "Chưa biết".
  ContentStatus content = 4;
}

// Lớp bảo vệ: công cụ quét khi có tệp mới, và phần chặn tệp độc.
enum ProtectionState {
  // Không hợp lệ: server coi như không khai.
  PROTECTION_STATE_UNSPECIFIED = 0;
  // Đang chạy: cả hai phần cùng chạy.
  PROTECTION_STATE_ON = 1;
  // Có người tắt.
  PROTECTION_STATE_OFF = 2;
  // Không ai tắt mà không chạy được.
  PROTECTION_STATE_ERROR = 3;
}

// Vì sao lớp bảo vệ không chạy.
enum ProtectionReason {
  // Đang chạy, hoặc không rõ.
  PROTECTION_REASON_UNSPECIFIED = 0;
  // Tắt trong phần cài đặt của Agent hoặc của Windows.
  PROTECTION_REASON_TURNED_OFF = 1;
  // Dịch vụ quét bị dừng.
  PROTECTION_REASON_SERVICE_STOPPED = 2;
  // Công cụ quét báo lỗi.
  PROTECTION_REASON_ENGINE = 3;
  // Chưa có bộ nhận diện nào dùng được.
  PROTECTION_REASON_NO_CONTENT = 4;
  // Driver không nạp được hoặc bị gỡ.
  PROTECTION_REASON_DRIVER = 5;
}

// Đi kèm mỗi Status, và Agent gửi ngay một Status khi trạng thái đổi. Lúc
// Windows đang tắt hay sắp ngủ, hoặc Agent đang dừng, thì giữ trạng thái trước
// đó, nhiều nhất 5 phút (Đ22).
message ProtectionStatus {
  // Đang bật, bị tắt hay lỗi.
  ProtectionState state = 1;
  // Chỉ có khi không bật; đang bật mà vẫn gửi thì server bỏ qua.
  ProtectionReason reason = 2;
  // Lời giải thích UTF-8, tối đa 1.000 ký tự; server làm sạch và cắt. Là bytes
  // chứ không phải string để byte sai không làm hỏng cả Status.
  bytes detail = 3;
}

// Ba trường hàng đợi của chặng Agent (LLD 9.1 mục 5.2, việc mở 6) cùng bộ
// đếm bản ghi bị từ chối trước khi cấp số. Chờ đội Agent xác nhận.
message StatusQueueV1 {
  // Số bản ghi chưa nhận Ack, cộng mọi luồng, không tính chính Status này.
  uint64 pending_records = 1;
  // Byte các bản ghi đó chiếm trong payload lô (tag, độ dài, nội dung).
  uint64 pending_payload_bytes = 2;
  // Tuổi bản ghi chờ lâu nhất theo đồng hồ đơn điệu của Agent; 0 khi trống.
  uint64 oldest_pending_age_ms = 3;
  // Bộ đếm tích luỹ từ lúc cài, chỉ tăng, theo luồng và lý do.
  repeated StatusRejectedV1 rejected = 4;
}

// Lý do Agent từ chối bản ghi trước khi cấp số.
enum StatusRejectReason {
  // Giá trị mặc định của proto3, không hợp lệ khi gửi.
  STATUS_REJECT_REASON_UNSPECIFIED = 0;
  // Hàng đợi đầy và không còn telemetry để bỏ.
  STATUS_REJECT_REASON_QUEUE_FULL = 1;
  // Riêng bản ghi đã vượt giới hạn 256 KiB của một lô.
  STATUS_REJECT_REASON_RECORD_TOO_LARGE = 2;
}

// Một bộ đếm bản ghi bị từ chối.
message StatusRejectedV1 {
  // Luồng của bản ghi bị từ chối.
  Stream stream = 1;
  // Vì sao từ chối.
  StatusRejectReason reason = 2;
  // Tổng số bản ghi đã từ chối.
  uint64 records = 3;
}

// Loại lệnh server gửi được. Agent khai các loại mình làm được trong Hello.
enum CommandKind {
  COMMAND_KIND_UNSPECIFIED = 0; // Mặc định của proto3, server bỏ qua khi Agent khai.
  COMMAND_KIND_SCAN = 1; // Quét Máy.
  COMMAND_KIND_RESTORE = 2; // Khôi phục một tệp cách ly (LLD 9.4 mục 6).
}

// Một lệnh gửi xuống. Có thể tới nhiều lần với cùng command_id.
message Command {
  // UUID của lệnh. Agent ghi xuống đĩa trước khi làm; gặp lại thì chỉ báo lại trạng thái.
  string command_id = 1;
  // Hạn theo giờ server, mili giây UTC. Quá hạn mà chưa bắt đầu thì không làm nữa (LLD 9.3 mục 7).
  int64 expires_at_unix_ms = 2;
  // Việc phải làm.
  oneof body {
    // Quét Máy.
    ScanCommand scan = 10;
    // Khôi phục một tệp cách ly.
    RestoreCommand restore = 11;
  }
}

// Kiểu quét.
enum ScanMode {
  SCAN_MODE_UNSPECIFIED = 0; // Không hợp lệ; Agent báo Lỗi, lý do UNSUPPORTED.
  SCAN_MODE_QUICK = 1; // Quét nhanh.
  SCAN_MODE_FULL = 2; // Quét toàn bộ.
}

// Tham số của lệnh quét.
message ScanCommand {
  ScanMode mode = 1; // Kiểu quét người dùng chọn.
}

// Payload của STREAM_COMMAND_RESULT, payload_version = 1.
message CommandResultBatchV1 {
  repeated CommandResultItemV1 results = 1; // Phần tử thứ i là bản ghi first_seq + i.
}

// Trạng thái của lệnh trên Máy.
enum CommandState {
  COMMAND_STATE_UNSPECIFIED = 0; // Không hợp lệ, server đếm và bỏ qua.
  COMMAND_STATE_RECEIVED = 1; // Đã ghi mã lệnh xuống đĩa, chưa bắt đầu.
  COMMAND_STATE_RUNNING = 2; // Đang quét.
  COMMAND_STATE_SUCCEEDED = 3; // Quét xong.
  COMMAND_STATE_FAILED = 4; // Không quét được hoặc quét hỏng.
  COMMAND_STATE_INTERRUPTED = 5; // Dừng dở, không tự chạy lại.
}

// Vì sao lệnh Lỗi hoặc Bị gián đoạn. Server lưu tên bỏ tiền tố, viết thường. Số chưa biết, hoặc 0 khi FAILED hay INTERRUPTED, được lưu là other; Console hiện "Lý do khác".
enum CommandResultReason {
  COMMAND_RESULT_REASON_UNSPECIFIED = 0; // Không có lý do, dùng cho RECEIVED, RUNNING và SUCCEEDED.
  COMMAND_RESULT_REASON_UNSUPPORTED = 1; // Agent không làm được loại lệnh hoặc kiểu quét này.
  COMMAND_RESULT_REASON_SCAN_ENGINE = 2; // Bộ quét lỗi hoặc đứng yên quá 1 giờ, chi tiết ở detail.
  COMMAND_RESULT_REASON_AGENT_STOPPED = 3; // Agent hoặc Máy dừng khi đang quét.
  COMMAND_RESULT_REASON_EXPIRED_BEFORE_START = 4; // Đã nhận nhưng quá hạn trước khi bắt đầu.
  COMMAND_RESULT_REASON_WAITING_SCAN = 5; // Đi cùng RECEIVED: đang chờ lần quét theo lịch chạy xong.
  COMMAND_RESULT_REASON_ITEM_NOT_FOUND = 6; // Mục không còn trong khu cách ly.
  COMMAND_RESULT_REASON_PATH_OCCUPIED = 7; // Chỗ cũ đã có tệp khác.
  COMMAND_RESULT_REASON_CONTENT_MISMATCH = 8; // Mã băm của tệp đang giữ khác lệnh.
  COMMAND_RESULT_REASON_EXCEPTION_MISSING = 9; // Tệp không có trong danh sách ngoại lệ đang dùng.
  COMMAND_RESULT_REASON_STORAGE = 10; // Không ghi được tệp về chỗ cũ.
  COMMAND_RESULT_REASON_PATH_CHANGED = 11; // Thư mục cũ nay dẫn tới chỗ khác.
}

// Ảnh chụp đầy đủ của một lệnh trên Máy.
message CommandResultItemV1 {
  string command_id = 1; // Mã lệnh từ frame Command.
  CommandState state = 2; // Trạng thái hiện tại.
  int64 started_at_unix_ms = 3; // Giờ bắt đầu theo đồng hồ Máy; 0 khi chưa bắt đầu.
  int64 finished_at_unix_ms = 4; // Giờ xong hoặc dừng theo đồng hồ Máy; 0 khi chưa xong.
  CommandResultReason reason = 5; // Lý do khi FAILED hoặc INTERRUPTED.
  // Lời giải thích ngắn bằng UTF-8, Agent cắt còn 1.000 ký tự. Kiểu bytes chứ không phải string: một chuỗi
  // sai UTF-8 làm Gateway không giải mã được cả lô và Agent phải dừng luồng.
  bytes detail = 6;
  // Kết quả riêng của từng loại lệnh.
  oneof result {
    ScanCommandResult scan = 10; // Chỉ có khi state là SUCCEEDED của lệnh quét.
  }
}

// Kết quả của một lần quét theo lệnh (Đ3).
message ScanCommandResult {
  string scan_id = 1; // Trùng ScanReport.scan_id của cùng lần quét; 1–128 ký tự ASCII in được.
  uint32 num_files = 2; // Số tệp đã quét.
  uint32 num_detections = 3; // Số phát hiện.
}

// Các mục policy. Mỗi mục được gửi, áp dụng và báo lỗi độc lập.
enum PolicySection {
  POLICY_SECTION_UNSPECIFIED = 0; // Mặc định của proto3, bên nhận bỏ qua.
  POLICY_SECTION_SCAN_SCHEDULE = 1; // Lịch quét, nội dung là ScanScheduleV1.
  POLICY_SECTION_SCAN_EXCLUSIONS = 2; // Loại trừ quét, nội dung là ScanExclusionsV1.
  POLICY_SECTION_APP_BLOCKS = 3; // Chặn ứng dụng, nội dung là AppBlocksV1.
  POLICY_SECTION_FILE_EXCEPTIONS = 4; // Ngoại lệ tệp của riêng bản cài này, nội dung là FileExceptionsV1.
  POLICY_SECTION_AGENT_VERSION = 5; // Phiên bản Agent đích, nội dung là AgentVersionV1.
  POLICY_SECTION_CONTENT = 6; // Bộ nhận diện phải dùng, nội dung là ContentTargetV1.
}

// Vì sao Agent không áp được một mục.
enum PolicyFailure {
  POLICY_FAILURE_UNSPECIFIED = 0; // Không lỗi.
  POLICY_FAILURE_INVALID_CONTENT = 1; // Nội dung không khớp chuỗi băm, không giải mã được hoặc có giá trị Agent không hiểu.
  POLICY_FAILURE_STORAGE = 2; // Không ghi được xuống đĩa.
  POLICY_FAILURE_ENGINE = 3; // Bộ phận thực thi trên Máy từ chối.
}

// Tình trạng một mục trên Máy. Có mặt trong Hello nghĩa là Agent hỗ trợ mục này.
message PolicySectionStatus {
  PolicySection section = 1; // Mục đang nói tới.
  bytes applied_digest = 2; // 32 byte SHA-256 của nội dung đang dùng; rỗng khi chưa áp bản nào.
  bytes failed_digest = 3; // Bản áp không được gần nhất; rỗng khi không lỗi.
  PolicyFailure failure = 4; // Lý do; chỉ có khi failed_digest có mặt.
  bytes detail = 5; // Lời giải thích UTF-8, tối đa 1.000 ký tự. Kiểu bytes vì cùng lý do với CommandResultItemV1.
}

// Agent gửi sau mỗi PolicyUpdate, trên chính stream đã nhận nó.
message PolicyReport {
  repeated PolicySectionStatus sections = 1; // Mọi mục Agent hỗ trợ, không chỉ mục vừa nhận.
  uint32 update_seq = 2; // Chép từ PolicyUpdate đang trả lời.
}

// Các mục đang lệch, nội dung mới nhất. Có thể tới nhiều lần với cùng nội dung.
message PolicyUpdate {
  repeated PolicySectionContent sections = 1; // Mỗi mục nhiều nhất một phần tử.
  uint32 update_seq = 2; // Gateway đếm từ 1 trong mỗi stream. Báo cáo mang số cũ hơn thì Gateway bỏ.
}

// Nội dung của một mục.
message PolicySectionContent {
  PolicySection section = 1; // Quyết định cách đọc content.
  bytes digest = 2; // SHA-256 của content, 32 byte. Agent tính lại, và báo lại đúng chuỗi này.
  bytes content = 3; // Protobuf của mục; rỗng là không cấu hình gì.
}

// Nội dung của POLICY_SECTION_SCAN_SCHEDULE. Nội dung rỗng là không quét theo lịch.
message ScanScheduleV1 {
  ScanMode mode = 1; // Quét nhanh hoặc toàn bộ.
  repeated uint32 iso_days = 2; // 1 là thứ Hai … 7 là Chủ nhật, tăng dần, không trùng.
  uint32 minute_of_day = 3; // 0–1439, theo giờ địa phương của Máy.
}

// Tham số của lệnh khôi phục tệp cách ly.
message RestoreCommand {
  string item_id = 1; // Mục trong khu cách ly.
  bytes sha256 = 2; // 32 byte; khác nội dung đang giữ thì Agent không khôi phục.
}

// Mục policy đã chặn một chương trình.
message AppBlockMatchV1 {
  string kind = 1; // file hoặc sha256.
  string value = 2; // Đường dẫn hoặc mã trong policy.
  uint32 attempts = 3; // Số lần thử mà sự kiện này kể, ít nhất 1.
}

// Nội dung của POLICY_SECTION_SCAN_EXCLUSIONS. Mỗi danh sách tăng dần theo byte, không trùng.
message ScanExclusionsV1 {
  repeated string folders = 1; // Thư mục, gồm mọi tầng bên dưới; không có dấu gạch cuối.
  repeated string files = 2; // Tệp.
  repeated bytes sha256 = 3; // 32 byte.
}

// Nội dung của POLICY_SECTION_APP_BLOCKS.
message AppBlocksV1 {
  repeated string files = 1; // Tệp chương trình.
  repeated bytes sha256 = 2; // 32 byte.
}

// Nội dung của POLICY_SECTION_FILE_EXCEPTIONS.
message FileExceptionsV1 {
  repeated bytes sha256 = 1; // 32 byte, tăng dần, không trùng.
}

// Nội dung của POLICY_SECTION_AGENT_VERSION. Rỗng cả nội dung là nhóm chưa từng có quyết định nào.
message AgentVersionV1 {
  string version = 1; // Phiên bản phải chạy, ba số "1.1.0". Rỗng là không có việc gì; khi đó chỉ có decided_at_unix_ms.
  bytes manifest_sha256 = 2; // Mã nội dung của gói (06.20 mục 4.1), 32 byte: băm phần manifest bên trong package.manifest, không băm cả tệp.
  uint32 jitter_seconds = 3; // Agent chọn giờ bắt đầu ngẫu nhiên trong khoảng này; 0 là bắt đầu ngay.
  int64 decided_at_unix_ms = 4; // Lúc nhóm có đích này hoặc bỏ đích, giờ server. Agent nhớ giá trị lớn nhất từng thấy.
  int64 downgrade_confirmed_at_unix_ms = 5; // Dấu xác nhận hạ về đúng version này; 0 là chưa ai xác nhận cho Agent này.
  int64 retry_at_unix_ms = 6; // Lần Thử lại gần nhất của riêng Agent này; 0 là chưa có.
}

// Agent đang ở đâu trong một lần nâng cấp.
enum UpgradeState {
  UPGRADE_STATE_UNSPECIFIED = 0; // Mặc định của proto3, server bỏ qua.
  UPGRADE_STATE_WAITING = 1; // Vừa bỏ việc đang làm, chờ nội dung mới.
  UPGRADE_STATE_DOWNLOADING = 2; // Xin tải, hoặc đang tải.
  UPGRADE_STATE_RESTARTING = 3; // Đã kiểm xong gói, xin cài vào ngăn trống rồi khởi động lại.
  UPGRADE_STATE_FAILED = 4; // Đã bỏ phiên bản này; failure nói vì sao.
  UPGRADE_STATE_HELD = 5; // Đích thấp hơn bản đang chạy mà không có dấu xác nhận dùng được.
}

// Vì sao Agent bỏ một phiên bản. Lỗi mạng không nằm ở đây: Agent tự thử lại.
enum UpgradeFailure {
  UPGRADE_FAILURE_UNSPECIFIED = 0; // Không lỗi.
  UPGRADE_FAILURE_PACKAGE_INVALID = 1; // Sai chữ ký số, sai mã băm hoặc không khớp manifest_sha256.
  UPGRADE_FAILURE_STORAGE = 2; // Hết chỗ hoặc không ghi được đĩa.
  UPGRADE_FAILURE_INSTALL = 3; // Không cài được vào ngăn trống.
  UPGRADE_FAILURE_START = 4; // Bản mới không chạy tốt, đã quay về bản cũ.
}

// Một lần nâng cấp, như Agent thấy.
message UpgradeStatus {
  string version = 1; // Phiên bản đang nói tới, chép từ AgentVersionV1.
  UpgradeState state = 2; // Đang ở bước nào.
  UpgradeFailure failure = 3; // Chỉ có khi state là FAILED.
  bytes detail = 4; // Lời giải thích UTF-8, tối đa 1.000 ký tự; server làm sạch và cắt. Kiểu bytes: một chuỗi sai UTF-8 làm Gateway không đọc được cả Hello, và Máy không mở phiên được nữa.
  int64 retry_at_unix_ms = 5; // Chép từ AgentVersionV1 của lần này, để server nhận ra báo cáo cũ.
}

// Agent hỏi hoặc báo. Mỗi lúc chỉ có một tin chờ trả lời.
message UpgradeReport {
  uint32 seq = 1; // Agent đếm từ 1 trong mỗi stream.
  UpgradeStatus status = 2; // Việc Agent muốn làm hoặc vừa làm.
}

// Server đã ghi báo cáo. Vắng tin này thì Agent coi như chưa được phép.
message UpgradeAck {
  uint32 seq = 1; // Chép từ UpgradeReport đang trả lời.
  bool proceed = 2; // true: được làm bước vừa xin. Luôn false với WAITING, FAILED và HELD.
}

// Nội dung của POLICY_SECTION_CONTENT. version rỗng: không có bản nào để nạp; withdrawals thì vẫn phải chép vào sổ và làm theo.
message ContentTargetV1 {
  string version = 1; // Phiên bản phải dùng, ba số "1.2.0".
  bytes manifest_sha256 = 2; // Mã nội dung của gói (06.20 mục 4.1), 32 byte.
  int64 mark = 3; // Dấu của quyết định này (06.20 mục 23.1). Số lớn hơn là quyết định mới hơn. Không phải giờ để tính khoảng.
  uint32 jitter_seconds = 4; // Agent chọn giờ bắt đầu tải ngẫu nhiên trong khoảng này; 0 là bắt đầu ngay.
  repeated ContentWithdrawal withdrawals = 5; // Các lệnh rút còn hiệu lực, tối đa 16, mới nhất trước. Agent chép vào sổ và so mọi bản với chúng.
}

// Một lệnh rút, do một lần bấm Bỏ hoặc Quay lại sinh ra. Bản B mà Máy dùng theo dấu D là bị rút khi B cao hơn above_version và mark
// lớn hơn D: không được chạy tiếp, không được tự về, không được nạp (06.20 mục 23.3).
message ContentWithdrawal {
  string above_version = 1; // Mọi bản cao hơn bản này; rỗng là mọi bản.
  int64 mark = 2; // Dấu của lần bấm.
}

// Vì sao một bộ nhận diện không dùng được. Lỗi mạng không nằm ở đây: Agent tự tải lại.
enum ContentFailure {
  CONTENT_FAILURE_UNSPECIFIED = 0; // Không lỗi.
  CONTENT_FAILURE_PACKAGE_INVALID = 1; // Sai chữ ký số, sai mã băm hoặc không khớp manifest_sha256.
  CONTENT_FAILURE_STORAGE = 2; // Hết chỗ hoặc không ghi được đĩa.
  CONTENT_FAILURE_ENGINE = 3; // Công cụ quét từ chối tệp mẫu, hoặc nạp quá 10 phút chưa xong.
  CONTENT_FAILURE_CRASH = 4; // Windows, Agent hay công cụ quét chết đột ngột ba lần vì gói này trước khi nó chạy yên đủ 8 giờ (06.20 mục 24.4). Tắt máy bình thường không tính.
}

// Bộ nhận diện của Máy, đi kèm mỗi Status. Mỗi lần gửi là cả trạng thái, nên mất một tin thì tin sau sửa lại.
message ContentStatus {
  string loaded_version = 1; // Bản đang chạy thật; rỗng là chưa có bản nào.
  int64 acted_mark = 2; // Dấu của bản đang chạy: dấu lớn nhất trong nội dung lúc được phép nạp nó, hoặc lúc được giao lại đúng nó; 0 là chưa có.
  string failed_version = 3; // Bản không dùng được gần nhất; rỗng khi không có. Được phép nạp một bản thì xoá. Chưa có Status nào mang lỗi này được Ack thì Agent chưa xin nạp gì thêm.
  int64 failed_mark = 4; // ContentTargetV1.mark lúc đó, để server nhận ra lỗi của lần trước. Bản đã làm Máy chết mà được giao lại thì là mark mới, dù Agent không thử.
  ContentFailure failure = 5; // Lý do.
  bytes detail = 6; // Lời giải thích UTF-8, tối đa 1.000 ký tự; server làm sạch và cắt. Kiểu bytes: chuỗi sai UTF-8 không được làm hỏng cả Status.
  uint32 quarantined = 7; // Số tệp Agent đã cách ly từ lúc nạp bản đang chạy. Sống qua khởi động lại; đổi bản hay đăng ký lại thì về 0.
  int64 seen_mark = 8; // Dấu lớn nhất Agent từng nhận trong một nội dung, kể cả dấu của lệnh rút. Không bao giờ giảm. Server thấy nó lớn hơn mọi dấu đã cấp thì biết database vừa về bản cũ.
  uint32 crashes = 9; // Số lần chết trong sổ của đúng loaded_version, đọc từ sổ lúc dựng Status. Về 0 khi bản đó đã tin được (06.20 mục 24.1), không về 0 khi nạp lại. Lớn hơn 0 thì Máy chưa ổn (mục 26.4).
}

// Agent đã tải đủ và kiểm xong, xin thay bản đang chạy. Mỗi lúc chỉ có một tin chờ trả lời.
message ContentLoadRequest {
  uint32 seq = 1; // Agent đếm từ 1 trong mỗi stream.
  string version = 2; // Chép từ ContentTargetV1.
  int64 mark = 3; // Chép từ ContentTargetV1.
  bytes run_id = 4; // 16 byte ngẫu nhiên, giữ trong sổ. Đổi sau mọi lần chết ghi vào sổ, kể cả khi chỉ công cụ quét chết còn Agent vẫn chạy; tắt máy bình thường thì giữ nguyên. Server đếm số run_id đã xin mà không có kết quả.
  bool no_usable = 5; // Agent không có bản đang chạy, hoặc bản đang chạy đã bị rút theo sổ. Bản trước có trên đĩa mà cũng bị rút hay hỏng thì vẫn là true: bản trước còn dùng được thì Agent đã về nó (dòng 4 của bảng ở 06.20 mục 24.2) chứ không xin. Chỉ khi đó gói từng làm Máy này chết mới được thử lại, 24 giờ một lần.
}

// Server đã ghi lần xin này. Vắng tin này thì Agent coi như chưa được phép.
message ContentLoadAnswer {
  uint32 seq = 1; // Chép từ ContentLoadRequest đang trả lời.
  bool proceed = 2; // true: được nạp, trong 10 phút và chỉ trong lần chạy này.
}
```

`stream` và `payload_version` chọn kiểu của `payload`. Mỗi luồng ứng với một loại tin ở 04.3 mục 12.3: `STREAM_TELEMETRY` mang `TelemetryBatch`, `STREAM_ALERT` mang `AlertBatch`, `STREAM_SCAN` mang `ScanResult`, `STREAM_STATUS` mang `Status`, `STREAM_COMMAND_RESULT` mang `CommandResult`. Lab nhận `TelemetryBatchV1` (Authentication và các tag TELEMETRY của ticket 17) và `AlertBatchV1` (ALERT) và `ScanBatchV1` (SCAN theo 06.4). Ba kiểu cùng số phiên bản 1 và dùng descriptor riêng. Gateway kiểm cặp luồng/phiên bản, cấu trúc và số phần tử; Event normalize kiểm dữ liệu từng phần tử theo [06.4 mục 3](04-luoc-do-su-kien.md). Các loại khác chỉ bật khi có schema, descriptor và fixture tương ứng.

Từ Phase 4, `STREAM_COMMAND_RESULT` mang `CommandResultBatchV1`, phiên bản 1, theo [LLD 9.3 mục 6.1](09-03-gui-xuong-agent.md#61-agent-và-agent-gateway). Gateway chỉ kiểm lô giải mã được và số phần tử bằng `count`. Mã lệnh sai dạng hay trạng thái lạ vẫn được nhận, rồi Agent Management đếm và bỏ qua: từ chối cả lô ở Gateway thì Agent dừng luồng và mất đường báo mọi kết quả sau đó.

Phần tử thứ i của payload là bản ghi `first_seq + i`. `count` phải bằng số phần tử; Gateway giải mã payload của các phiên bản đã hỗ trợ để kiểm. `first_seq ≥ 1`, `count ≥ 1` và `first_seq + count − 1` nằm trong miền `int64`; mốc 0 nghĩa là chưa nhận bản ghi nào. Sau số tối đa, simulator dừng luồng và báo lỗi thay vì quay vòng số. Giới hạn lab Phase 2 là **256 KiB** payload và **256 bản ghi** mỗi lô, cần đo lại theo R6/R9. Lô vượt giới hạn bị từ chối bằng `INVALID_BATCH`. Gateway giới hạn kích thước frame trước khi cấp phát và đặt trần tổng số lô đang giữ qua các phiên. Đề xuất của người viết, chưa chốt: trần frame là 512 KiB (gấp đôi trần payload, để lô vượt trần payload vẫn tới bước kiểm lô và nhận `INVALID_BATCH`); gRPC của Gateway đọc tối đa 1 MiB một message, dài hơn thì từ chối trước khi cấp phát.

**Khi hết số.** Kiểm `count - 1 ≤ MaxInt64 - first_seq` sau khi kiểm hai cận dưới, trước khi cộng. Tại `acked_seq = 9223372036854775807`, không tính số kế tiếp ở bất kỳ nhánh nào. Vẫn xác nhận lại lô cũ bằng mốc tối đa. Từ chối `GapNotice` bằng `INVALID_GAP`, để `expected_seq` bằng 0 vì không còn số kế tiếp. Simulator báo hết số và dừng luồng đó. Khi đổi hàng đợi, vẫn chuyển epoch và đối chiếu mốc mới, bỏ qua khoảng loại 2 trên luồng đã hết số.

`queue_epoch` dài đúng 16 byte. `policy_versions` không dùng nữa: Agent gửi danh sách rỗng và server không đọc ([LLD 9.3 mục 17.2](09-03-gui-xuong-agent.md#172-các-điểm-duyệt-cùng-phần-này), Đ11). Phiên bản policy là SHA-256 của nội dung, không phải số đếm: khôi phục database làm số đếm lùi, và policy ghép từ nhiều nhóm không có một số đếm tự nhiên. Agent khai từng mục nó hỗ trợ kèm chuỗi băm của bản đang dùng ở trường `policy_sections`; server chỉ gửi mục Agent đã khai ([LLD 9.3 mục 23.1](09-03-gui-xuong-agent.md#231-agent-và-agent-gateway)). `last_command_seq` không dùng nữa: Agent gửi 0 và server không đọc ([LLD 9.3 mục 1.2](09-03-gui-xuong-agent.md#12-các-điểm-duyệt-cùng-lld), Đ2). Agent bỏ trùng theo mã lệnh đã ghi xuống đĩa, vì khôi phục database làm số thứ tự lùi và lệnh mới có thể bị bỏ nhầm. Frame đầu của `Connect` là `Hello`; frame đầu khác hoặc `Hello` sai khuôn dạng thì Gateway đóng phiên bằng `PROTOCOL_ERROR`. Gateway hoàn tất `OpenSession` và gửi `HelloResult` trước khi nhận lô, `GapNotice` hoặc heartbeat. Bản dùng để sinh code nằm ở `proto/edr/lab/uplink/v1/uplink.proto` (thay đổi 09/12/2026; [ADR 0003](../adr/0003-hop-dong-lab-trong-buf-module-rieng.md)); `go_package` do `buf.gen.yaml` đặt, nên tệp `.proto` không có tuỳ chọn riêng của Go. Bản đó, khối proto ở đây và `lab/mtls/uplink.proto` phải khớp nhau; `make proto-sync` báo đỏ khi lệch. Đề xuất của người viết, chưa chốt: `buf lint` theo quy tắc STANDARD, trừ ba ngoại lệ ở việc mở 8. Descriptor dùng cho Vector chỉ cần các message và imports tương ứng.

**Hàng đợi simulator (Q20–Q22, Q34, Q46–Q47).** Trước khi cấp số, đo cả payload protobuf của lô một phần tử. Nếu lớn hơn 256 KiB, từ chối riêng bản ghi đó, tăng bộ đếm và báo lỗi theo loại, không cắt hay tạo `GapNotice`. Các bản hợp lệ cùng lần xếp hàng vẫn được cấp số liền mạch. Hàng đợi giữ tối đa 64 MiB payload mỗi Agent, cảnh báo ở 80% và 95%. Đo riêng tệp SQLite. Khi đầy, bỏ telemetry cũ nhất trước, bảo toàn cảnh báo và bản ghi bảo vệ. Nếu vẫn thiếu chỗ thì từ chối bản ghi mới trước khi cấp số, tăng bộ đếm và báo lỗi. Thử riêng với 64 KiB.

Mỗi Agent gửi bù tối đa 100 bản ghi/giây, mỗi Gateway xử lý đồng thời tối đa 64 lô. Hết chỗ trả `RETRY_LATER` với thời gian chờ ít nhất 1 giây, vẫn xử lý heartbeat và phiên. Lỗi tạm thời bắt đầu chờ 1 giây, tăng gấp đôi, jitter ±20%, trần 60 giây cho thời gian tự tính. Sau 10 lần thất bại báo suy giảm, nghỉ 5 phút rồi thử đợt mới. Tín hiệu mạng phục hồi có thể đánh thức sớm, thêm jitter trước khi nối lại. Luôn chờ đủ `retry_after_ms`. Giữ bản ghi chưa xác nhận qua restart.

### Protobuf: trạng thái kết nối Agent

Agent Gateway ghi quan sát về phiên trên `agent.status`. Từ 2B, `Status` thông tin Máy dùng bản tin protobuf riêng trên cùng topic. Nâng bên đọc trước, phân biệt loại và phiên bản trước giải mã, vẫn đọc được `AgentPresence` Phase 1. `Status` không đặt phiên online và không đi qua OCSF. Agent Management đối chiếu phiên và bản cài trước khi cập nhật trạng thái Máy.

**Phân loại trên bus (Q19).** Đề xuất cho lab 2B dùng hai header Kafka, mỗi tên xuất hiện đúng một lần, giá trị ASCII phân biệt hoa thường. `edr-type=presence` và `edr-version=1` chọn `AgentPresence`, key là ID Gateway. `edr-type=status` và `edr-version=1` chọn `Status`, key là `agent_id`. Chỉ khi thiếu cả hai mới dùng bộ giải mã và kiểm tra `AgentPresence` Phase 1. Thiếu một, lặp header, loại hoặc phiên bản lạ, sai protobuf hay sai key đều là lỗi vĩnh viễn. Ghi mã lỗi và toạ độ, tăng bộ đếm rồi bỏ qua, không thử bộ giải mã khác.

`STREAM_STATUS` đi qua giữ chỗ, ghi bus và xác nhận như lô sự kiện. Gateway xuất từng `Status` lên `agent.status` theo thứ tự, mang Agent, bản cài, phiên, epoch và số gốc. Không bọc `RawUplinkBatch`. Agent Management áp `Status` khi bản cài trong tin vẫn là bản cài hiện hành của Agent và epoch của tin chưa nghỉ. Không đòi phiên gửi tin còn hiệu lực lúc đọc, vì Gateway đã kiểm phiên khi giữ chỗ và commit, còn consumer có thể đọc chậm sau khi Agent đã nối phiên mới (Q19). Bỏ số đã áp dụng hoặc cũ hơn trong cùng epoch. Tin của epoch đã nghỉ bị bỏ qua vì Agent sẽ gửi `Status` mới trên hàng đợi hiện hành. `Status` không đặt phiên online. Tin quan sát phiên Phase 1 vẫn dùng đường phát riêng, không dời mốc uplink.

**`Status` trong lab (ticket 16, đề xuất của người viết, chưa chốt).** Payload `STREAM_STATUS` v1 là `StatusBatchV1`. Gateway ghi `AgentStatus` bằng producer acks=all như lô sự kiện rồi mới xác nhận. `received_at_unix_ms` là giờ Agent Management giữ chỗ lần đầu theo đồng hồ của nó, để consumer đọc chậm không làm số đo cũ trông như mới. Gateway chưa có chỗ ghi `Status` thì từ chối lô `STATUS` bằng `UNSUPPORTED_VERSION`; Agent bỏ `Status` mà vẫn gửi sự kiện. Agent Management lưu `Status` mới nhất của mỗi bản cài cùng giờ nhận (bảng `agent_status_report`) và đổi tên Máy khi tin có trường tên. Tin bị bỏ vì lỗi phân loại, protobuf hay key được đếm ở `edr_agent_management_invalid_status_records_total` theo mã lỗi; log ghi topic, partition và offset.

**Nhịp `Status` (Phase 6).** **Đã chốt** (tự duyệt, 30/12/2026, [06.20 mục 25.1](20-update-service.md#251-với-agent-uplinkproto)): Agent gửi `Status` **mỗi phút một lần**, và gửi ngay khi trạng thái đổi. Quá 5 phút không có tin thì server coi Máy đó là chưa ổn, và nhiều Máy thử như vậy thì bản bộ nhận diện đang thử không tự ra được; vì vậy gửi thưa hơn là sai hợp đồng, không chỉ là báo chậm. Mỗi tin mang cả trạng thái, nên mất một tin hay gửi trùng đều vô hại.

Ba luật nữa, từ [LLD 9.4 mục 21.1](09-04-ket-qua-bao-ve-tai-may.md#211-với-agent-uplinkproto) (tự duyệt, 30/12/2026):

- `Status` không xếp sau telemetry. Nối lại với hàng đợi đầy thì gửi `Status` trước, rồi cứ mỗi phút chen một cái vào giữa các lô sự kiện.
- Mỗi lúc nhiều nhất một `Status` chưa được Ack. Nối lại thì gửi nốt cái cũ rồi lập ngay một cái mới.
- Agent đang dừng hay Máy sắp ngủ thì `Status` giữ tình trạng lớp bảo vệ ngay trước đó, để tắt máy bình thường không trông như có người tắt lớp bảo vệ.

`Hello.content_version` không dùng: chưa Agent nào điền và server không đọc. Bản bộ nhận diện đang chạy nằm trong `Status`, vì bản đó đổi giữa phiên.

**IP kết nối của Máy (ticket 17 của Phase 3).** **Đã chốt** (người dùng, 22/12/2026, [06.19 việc mở 9](19-alert-management.md)): Agent Gateway ghi IP nguồn của kết nối vào `agent.status`, console gọi nó là "IP kết nối". Phần còn lại là **đề xuất của người viết, chưa chốt**:

- **Nguồn.** Địa chỉ peer của kết nối mTLS mà Gateway đang giữ, cùng chỗ Gateway lấy IP cho Enroll. IPv4 ánh xạ trong IPv6 đổi về IPv4, bỏ zone. Không đọc từ `Hello`, `Status` hay metadata do Agent gửi. Sau NAT hoặc bộ chia tải thì đây là IP của thiết bị đó; muốn thấy IP thật sau bộ chia tải phải bật PROXY protocol ([06.11](11-dang-ky-agent.md)), lab chưa có bộ chia tải.
- **Hợp đồng.** Trường `connection_ip` của `AgentPresenceObservation`, đi cùng mọi bản tin nối, ngắt và bản gộp 60 giây, nên mất bản tin nối thì bản gộp kế tiếp bù lại. `AgentStatus` không mang trường này: IP thuộc kết nối, không thuộc báo cáo của Agent.
- **Lưu.** Agent Management ghi IP mới nhất vào `agent.connection_ip`, chỉ khi quan sát thuộc phiên hiện hành của Agent và đúng Gateway đang giữ phiên. Không đòi giờ quan sát mới hơn lần thấy cuối: bản tin nối mang giờ Gateway nhận `Hello`, thường sớm hơn giờ Agent Management ghi phiên. Trường vắng, rỗng hoặc không phải địa chỉ IP thì giữ giá trị đã có, phần còn lại của quan sát vẫn áp.
- **Đọc.** `GetMachine` trả `connection_ip`. Chi tiết cảnh báo: API Gateway hỏi `GetConnectionIps` một lần cho mọi bản cài trong cảnh báo, Agent Management chỉ trả bản cài thuộc nhóm trong phạm vi người xem ([06.11](11-dang-ky-agent.md)). Không hỏi được thì chi tiết cảnh báo vẫn mở và cột IP ghi "Chưa đọc được". Giá trị là IP của lần kết nối gần nhất, không phải IP lúc sự kiện xảy ra.
- **Thứ tự nâng cấp.** Agent Management (migration, bên đọc, RPC mới), rồi Agent Gateway, rồi API Gateway và Console. Bản tin cũ thiếu trường vẫn áp được. Bên đọc bản cũ bỏ qua trường lạ, nên nâng Gateway trước chỉ làm chưa có IP cho tới khi Agent Management lên. API Gateway mới gặp Agent Management cũ nhận `UNIMPLEMENTED` và hiện "Chưa đọc được".

```proto
// 06.1 bổ sung: trạng thái kết nối do Agent Gateway phát lên agent.status.
syntax = "proto3";

package edr.internal.agentmanagement.v1;

import "edr/lab/uplink/v1/uplink.proto";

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
  string connection_ip = 3; // IP nguồn của kết nối do Gateway đọc; rỗng khi không đọc được hoặc Gateway bản cũ.
}

message AgentPresence {
  string gateway_instance_id = 1; // Tiến trình sở hữu stream, cũng là khoá Kafka.
  AgentPresenceKind kind = 2;
  repeated AgentPresenceObservation observations = 3; // Một mục cho nối/ngắt.
}

// Status thông tin Máy Gateway phát lên agent.status sau khi giữ chỗ, trước
// khi xác nhận (Q19; việc mở 14, đề xuất chưa chốt). Header edr-type=status,
// edr-version=1; key là agent_id. Không bọc RawUplinkBatch, không đặt phiên
// online và không dời mốc phiên.
message AgentStatus {
  string gateway_instance_id = 1; // Gateway đã giữ chỗ và ghi bus.
  SessionRef session = 2; // Agent từ chứng chỉ và phiên đã giữ chỗ.
  string install_id = 3; // Bản cài trong Hello của phiên.
  bytes queue_epoch = 4; // Hàng đợi của Hello, đúng 16 byte.
  int64 record_seq = 5; // Số gốc trên luồng STATUS; bỏ số đã áp hoặc cũ hơn.
  int64 received_at_unix_ms = 6; // Giờ Agent Management giữ chỗ lần đầu, theo đồng hồ của nó.
  edr.lab.uplink.v1.StatusV1 status = 7; // Nội dung Agent gửi.
}
```

### Protobuf: thông báo thay đổi và đối chiếu phiên

Thông báo agent.downlink chỉ cho Gateway biết Agent nào đổi. Gateway dùng mTLS gọi CheckSessions với từng cặp Agent và phiên đang giữ trước khi thực thi.

Từ Phase 4, loại `AGENT_DOWNLINK_KIND_COMMAND_PENDING` đi đường khác: Gateway đánh thức thẳng phiên đang giữ và phiên đó gọi `FetchCommands`, không gọi `CheckSessions` trước. `FetchCommands` tự kiểm cặp Agent và phiên, nên gọi thêm chỉ tốn một lượt ([LLD 9.3 mục 3](09-03-gui-xuong-agent.md#3-đường-đi-của-một-lệnh)).

Loại `AGENT_DOWNLINK_KIND_POLICY_CHANGED` đi cùng đường đó, chỉ khác là phiên gọi `FetchPolicy`. Mất thông báo thì `CheckSessions` mỗi 60 giây trả `policy_waiting` để bù ([LLD 9.3 mục 19](09-03-gui-xuong-agent.md#19-đường-đi-của-một-thay-đổi-policy)).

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
  bool commands_waiting = 3; // Chỉ có nghĩa khi standing là CURRENT; bù cho thông báo bị mất.
  bool policy_waiting = 4; // Có policy cần gửi; chỉ có nghĩa khi standing là CURRENT; bù cho thông báo bị mất.
  // Có bí mật mã gỡ chờ giao mà phiên này nhận được và chưa được giao trong một giờ qua (LLD 9.7 mục 6.2). Chỉ có nghĩa khi
  // standing là CURRENT; bù cho thông báo bị mất.
  bool uninstall_secret_waiting = 5;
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
  AGENT_DOWNLINK_KIND_COMMAND_PENDING = 3; // Có lệnh mới; Gateway gọi FetchCommands nếu đang giữ Agent.
  AGENT_DOWNLINK_KIND_POLICY_CHANGED = 4; // Policy đích có thể đã đổi; Gateway gọi FetchPolicy nếu đang giữ Agent.
  AGENT_DOWNLINK_KIND_UNINSTALL_SECRET_CHANGED = 5; // Có bí mật mã gỡ mới; Gateway gọi GetUninstallSecret nếu đang giữ Agent.
}

// Agent Management phát sau khi commit thay đổi, key là agent_id.
message AgentDownlink {
  string agent_id = 1; // Agent bị tác động; không có dữ liệu phiên hay bí mật.
  AgentDownlinkKind kind = 2; // Loại thay đổi, không quyết định kết quả đóng.
}
```

## Tiến độ nhận PostgreSQL

Từ Phase 2, Agent Management sở hữu mốc của từng cặp Agent và luồng. Khi bảo trì, dừng Gateway cũ, sao lưu và chép mốc bằng quyền migration riêng. Đối chiếu Agent, luồng, epoch và mốc. Giữ bảng cũ, không cấp quyền đọc chéo cho runtime. Chạy lại không ghi đè tiến độ mới. Nếu khác dữ liệu, dừng để đối soát trước khi mở Gateway mới. Mốc Phase 1 không tạo ra lịch sử sự kiện.

**Tên Máy cũ và mới (Q41).** Khi nâng cấp, thống kê hồ sơ thiếu tên, giữ nguyên dữ liệu Phase 1. Với hồ sơ cũ, Enroll mới và Status có trường tên Máy, dùng cùng quy tắc khi lấy tên để giữ chỗ. Bỏ khoảng trắng hai đầu theo `strings.TrimSpace`, lưu chuỗi rỗng nếu không còn ký tự. Đây là giá trị “Chưa biết” hợp lệ. Status thiếu hẳn trường tên không xoá tên đã có. Giữ nguyên giá trị lần đầu, kể cả rỗng, khi gửi lại. Tên rỗng không thay thế được một hàng giữ chỗ đã mất (Q50).

Mẫu PostgreSQL 16 tách mốc khỏi từng bản ghi đang giữ chỗ. Hai giao dịch ngắn bao quanh lần ghi bus. Đo chi phí trước khi áp dụng cho sản phẩm.

```sql
-- Mọi hàng đợi gửi đã thấy của một Agent. Hàng đợi đã nghỉ không được mở lại,
-- để bản sao ảnh đĩa cũ của Agent không giữ chỗ lại các số đã nhận.
CREATE TABLE agent_queue_epoch (
  agent_id uuid NOT NULL,                       -- Agent từ chứng chỉ đã xác thực.
  queue_epoch bytea NOT NULL CHECK (octet_length(queue_epoch) = 16), -- Epoch Agent gửi trong Hello.
  state smallint NOT NULL CHECK (state BETWEEN 1 AND 3), -- 1 hiện hành, 2 đã nghỉ, 3 chưa xác định: epoch mới nhất thấy trong kho sau restore.
  first_seen_at timestamptz NOT NULL,           -- Lần đầu server thấy epoch, dùng khi đối soát.
  retired_at timestamptz,                       -- Giờ chuyển sang đã nghỉ, NULL khi chưa nghỉ.
  PRIMARY KEY (agent_id, queue_epoch),        -- Một hàng cho mỗi hàng đợi; tạo lại hàng đợi chỉ thêm hàng mới.
  CHECK ((state = 2) = (retired_at IS NOT NULL)) -- Chỉ hàng đã nghỉ mới có giờ nghỉ.
);
-- Mỗi Agent có tối đa một hàng đợi hiện hành; giao dịch đổi epoch phải nghỉ hàng cũ trước.
CREATE UNIQUE INDEX agent_queue_epoch_current ON agent_queue_epoch (agent_id) WHERE state = 1;

-- Mỗi luồng chỉ có một mốc hiện hành, kể cả sau khi Agent đổi hàng đợi.
CREATE TABLE agent_receive_cursor (
  agent_id uuid NOT NULL,                       -- Agent từ chứng chỉ đã xác thực.
  stream smallint NOT NULL CHECK (stream BETWEEN 1 AND 5), -- Dãy số riêng của luồng.
  queue_epoch bytea NOT NULL CHECK (octet_length(queue_epoch) = 16), -- Hàng đợi của Hello.
  acked_seq bigint NOT NULL DEFAULT 0 CHECK (acked_seq >= 0), -- Số liên tục cuối, 0 khi chưa nhận.
  last_event_received_at timestamptz,           -- Giờ nhận của phần sự kiện đã commit, không đổi do gap hay phục hồi.
  PRIMARY KEY (agent_id, stream),              -- Mỗi luồng một mốc; đổi epoch là cập nhật hàng này, không thêm hàng.
  UNIQUE (agent_id, stream, queue_epoch)       -- Đích của khoá ngoại từ chỗ giữ, ràng buộc chỗ giữ vào đúng hàng đợi.
);

-- Một hàng mỗi số chưa xác nhận để chia lại lô mà vẫn kiểm được nội dung.
CREATE TABLE agent_receive_pending (
  agent_id uuid NOT NULL,                       -- Cùng Agent với mốc, không lấy từ payload.
  stream smallint NOT NULL,                     -- Luồng phải trùng hàng tiến độ.
  queue_epoch bytea NOT NULL,                   -- Ngăn tái dùng chỗ giữ của epoch trước.
  record_seq bigint NOT NULL CHECK (record_seq >= 1), -- Số của phần tử trước khi lọc.
  fingerprint bytea NOT NULL CHECK (octet_length(fingerprint) = 32), -- SHA-256 của một phần tử.
  group_id uuid NOT NULL,                       -- Phạm vi đọc tại lần nhận đầu.
  hostname text NOT NULL CHECK (hostname = btrim(hostname, -- Rỗng nếu chưa biết lúc nhận, không tra lại khi gửi bù.
    U&'\0009\000A\000B\000C\000D\0020\0085\00A0\1680\2000\2001\2002\2003\2004\2005\2006\2007\2008\2009\200A\2028\2029\202F\205F\3000')), -- Cùng tập ký tự trắng của strings.TrimSpace như internal/agentmanagement/migrations/00004_may_va_ket_qua_dang_ky.sql.
  received_at timestamptz NOT NULL,             -- Giữ giờ nhận và hạn lưu khi gửi lại.
  PRIMARY KEY (agent_id, stream, queue_epoch, record_seq), -- Mỗi số giữ chỗ một lần trong một hàng đợi.
  -- Chỗ giữ chỉ tồn tại cho epoch đang nằm trong mốc của luồng. Vì vậy phải xoá chỗ giữ
  -- trước khi đổi epoch của mốc; epoch chưa có mốc chưa thể có chỗ giữ.
  FOREIGN KEY (agent_id, stream, queue_epoch)
    REFERENCES agent_receive_cursor (agent_id, stream, queue_epoch)
);

-- kind: 1 agent khai báo bằng GapNotice; 2 agent đổi queue_epoch;
--       3 mốc server thấp hơn mốc agent báo trong Hello.
CREATE TABLE agent_receive_gap (
  gap_id                  bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY, -- Định danh nội bộ để Console và kiểm toán trỏ tới.
  agent_id                uuid        NOT NULL, -- Bản cài có khoảng mất.
  stream                  smallint    NOT NULL CHECK (stream BETWEEN 1 AND 5), -- Luồng có khoảng mất.
  queue_epoch             bytea       NOT NULL CHECK (octet_length(queue_epoch) = 16), -- Hàng đợi chứa khoảng; loại 2 là hàng đợi cũ.
  kind                    smallint    NOT NULL CHECK (kind BETWEEN 1 AND 3), -- Loại khoảng theo chú thích trên bảng.
  first_seq               bigint      NOT NULL CHECK (first_seq >= 1), -- Số đầu của khoảng, tính cả số này.
  last_seq                bigint      CHECK (last_seq >= first_seq), -- Số cuối; NULL khi chưa biết hàng đợi cũ dừng ở đâu.
  dropped_records         bigint      CHECK (dropped_records >= 0), -- Số bản ghi Agent báo đã bỏ, NULL khi không biết.
  agent_reason            smallint, -- Lý do Agent khai báo trong GapNotice.
  session_id              uuid        NOT NULL, -- Phiên đã ghi khoảng, để đối chiếu với log phiên.
  recorded_at             timestamptz NOT NULL DEFAULT now(), -- Giờ server ghi khoảng, dùng để sắp trên chi tiết Máy.
  CHECK ((kind = 1) = (agent_reason IS NOT NULL)), -- Chỉ khoảng do Agent khai báo mới có lý do của Agent.
  CHECK (kind = 2 OR last_seq IS NOT NULL) -- Chỉ khoảng đổi epoch không biết số cuối của hàng đợi cũ.
);

CREATE INDEX agent_receive_gap_agent_time
  ON agent_receive_gap (agent_id, recorded_at DESC);

-- Phạm vi bị chặn sau khôi phục: số có thể đã lên bus nhưng mất chỗ giữ khi restore.
-- Tách khỏi cursor để không mất dấu khi đổi epoch.
CREATE TABLE agent_receive_hold (
  hold_id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, -- Cố định hàng cần khoá khi tách khoảng.
  agent_id uuid NOT NULL, -- Bản cài bị ảnh hưởng, kể cả khi không còn dòng tiến độ.
  stream smallint NOT NULL CHECK (stream BETWEEN 1 AND 5), -- Không chặn luồng khác.
  queue_epoch bytea CHECK (octet_length(queue_epoch) = 16), -- NULL áp dụng cho mọi epoch của luồng.
  first_seq bigint NOT NULL CHECK (first_seq >= 1), -- Cận dưới tính cả số đầu.
  last_seq bigint NOT NULL CHECK (last_seq >= first_seq) -- Cận trên tính cả số cuối, tối đa MaxInt64.
);
-- Tìm các khoảng cùng bản cài và luồng trước khi xét epoch và hai cận.
CREATE INDEX agent_receive_hold_stream ON agent_receive_hold (agent_id, stream);
```

Đây là DDL đề xuất cho tiến độ nhận. Với `kind = 2`, khoảng mất bắt đầu sau mốc cũ của epoch cũ và không biết điểm cuối, nên `last_seq` để trống. `agent_queue_epoch` giữ mọi epoch đã thấy suốt vòng đời bản ghi Agent. Mỗi lần tạo lại hàng đợi chỉ thêm một hàng. Khi nâng cấp từ Phase 1, epoch của từng mốc được chuyển sang thành hàng hiện hành. Bảng danh tính agent, phiên và CA thuộc thiết kế đăng ký/phiên. Migration cuối gắn khóa ngoại theo schema Agent Management được duyệt. Gateway gọi interface nội bộ của Agent Management. Agent Management ghi mốc, trạng thái hàng đợi, chỗ giữ và khoảng mất. Runtime chỉ được đọc bảng chặn. Công cụ phục hồi thuộc Agent Management dùng quyền riêng để lập và thu hẹp phạm vi, không cấp quyền này cho hai Gateway.

`OpenSession`, thay thế phiên, thu hồi, tiến độ nhận và `GapNotice` dùng chung khóa trên bản ghi phiên hiện hành của agent. Khoá theo cùng thứ tự với `OpenSession` gồm Agent, chứng chỉ, phiên, các hàng `agent_queue_epoch` của Agent, tiếp đến hàng tiến độ, các bản ghi đang giữ chỗ theo số tăng dần và cuối cùng các hàng `agent_receive_hold` theo `hold_id`. Thứ tự khóa chung giúp cập nhật phiên và kiểm quyền ghi mốc không bị tách rời khi hai phiên chạy đồng thời. Giao dịch gửi broker vẫn ở ngoài các khóa này.

### Mở phiên và đối chiếu mốc

Trong giao dịch `OpenSession`, Agent Management đối chiếu từng luồng với `queue_epoch` và `last_seen_ack` của `Hello`. Chỉ sau khi kiểm danh tính và thay phiên thành công, Gateway dùng các mốc trả về để dựng `HelloResult`. N là mốc không âm mà Agent đã xác thực báo cho luồng đang xét.

**Từ chối hàng đợi đã nghỉ (người dùng, 19/12/2026).** Sau khi kiểm danh tính và trước khi thay phiên, khoá các hàng `agent_queue_epoch` của Agent rồi tra epoch của `Hello`. Nếu epoch đã nghỉ, rollback cả giao dịch. Phiên, mốc, chỗ giữ và khoảng mất đang có giữ nguyên. Gateway gửi `SessionClosed` `QUEUE_EPOCH_RETIRED` rồi đóng stream. Nếu epoch mới hoặc ở trạng thái chưa xác định sau khôi phục, epoch đó trở thành hiện hành. Mọi epoch hiện hành hoặc chưa xác định khác của Agent chuyển sang đã nghỉ trong cùng giao dịch, rồi mới đối chiếu từng luồng theo bảng dưới.

| Tình huống | Xử lý | `HelloResult` trả |
| --- | --- | --- |
| Epoch của `Hello` đã nghỉ | Không đổi dữ liệu nào, kể cả phiên đang mở. | Không có. Gateway gửi `SessionClosed` `QUEUE_EPOCH_RETIRED`. |
| Chưa có hàng tiến độ, Agent đã xác thực báo N | Tạo mốc N trên epoch của `Hello`. Nếu N dương, ghi khoảng loại 3 cho 1–N. | N |
| Epoch khác epoch đang lưu | Nếu mốc cũ dưới MaxInt64, ghi khoảng loại 2 từ mốc cũ + 1 cho epoch cũ. Xoá giữ chỗ cũ trước khi đổi epoch, giữ nguyên phạm vi bị chặn. Epoch cũ đã chuyển sang đã nghỉ ở bước trên. Áp dụng hàng trên cho epoch mới, kể cả khi N dương (Q49). | N |
| Cùng epoch, Agent báo N cao hơn mốc server | Ghi khoảng loại 3 từ mốc server + 1 tới N, nhận mốc N. Chỉ giải phóng phần đã xác nhận đến N. | N |
| Cùng epoch, mốc agent báo không cao hơn mốc server | Giữ mốc server, kể cả khi Agent mất `Ack` trước đó. | Mốc server |

Mốc agent cao hơn mốc server không xảy ra khi server chạy đúng, vì `Ack` chỉ gửi sau commit. Ca này báo trạng thái server đã lùi, ví dụ PostgreSQL được khôi phục từ bản sao lưu. Bản ghi trong khoảng `kind = 3` có thể vẫn có trong kho, vì Redpanda và ClickHouse không khôi phục cùng PostgreSQL. Nhận mốc agent là tin agent đã xác thực về chính dữ liệu của nó: trường hợp xấu nhất agent tự bỏ dữ liệu của mình, và dòng khoảng mất giữ lại dấu vết để kiểm.

**Vì sao phải từ chối.** Ví dụ, epoch A có mốc 43 và bản ghi 44 đã lên bus với nhóm Kế toán. Agent tạo hàng đợi B, server ghi khoảng loại 2 cho A và xoá chỗ giữ của 44. Máy được chuyển sang nhóm Nhân sự rồi khôi phục ảnh đĩa cũ nên gửi lại A. Nếu coi A là epoch mới, server nhận mốc 43, giữ chỗ lại 44 với nhóm Nhân sự và cùng một `event_id` xuất hiện ở hai nhóm. Với ảnh đĩa có mốc 30, server còn nhận lại 31–43 đã xác nhận trước đó. Khi từ chối A, không có lần giữ chỗ mới nào cho số cũ.

Simulator nhận `QUEUE_EPOCH_RETIRED` thì không gửi lại hàng đợi đó. Nó tạo hàng đợi mới với epoch mới, đánh số lại từ 1, ghi log số bản ghi bỏ lại, rồi nối lại theo lịch thử lại Q34 (chờ từ 1 giây, có jitter). Nối lại ngay có thể làm hai bản sao giống hệt nhau của Agent liên tục làm nghỉ hàng đợi của nhau. Bản ghi chưa xác nhận của hàng đợi cũ đã được tính trong khoảng loại 2 khi hàng đợi đó nghỉ. EDR Agent thật phát hiện khôi phục ảnh đĩa và xử lý bản ghi phát sinh sau đó như thế nào cần chốt với đội Agent (việc mở 16).

### Mất dữ liệu giữ chỗ sau khôi phục (Q50)

Ví dụ, 44 đã lên bus nhưng cả bản sao PostgreSQL và Agent đều có mốc 43. Không có khoảng loại 3. Phải kích hoạt đối soát từ thao tác khôi phục, ngay cả khi `Hello` không báo lệch. Q50 đã chốt mục tiêu. Trong lab, khôi phục PostgreSQL là bảo trì có kế hoạch: dừng dịch vụ trước khi restore và chỉ mở lại khi đã lập xong phạm vi chặn (người dùng, 19/12/2026, sau review lần 3). Khôi phục chưa xếp Mốc M1 (04.3 mục 16). Phát hiện restore tự động, chụp bằng chứng trước khi topic nguồn hết hạn và cách ly phần thiếu bằng chứng để sang Phase 7 (việc mở 15, [ADR 0011](../adr/0011-chan-nhan-va-doc-sau-khoi-phuc.md)).

1. **Trước khi mở lại.** Dừng Agent Gateway, Agent Management, Event Search và Detection engine trước khi restore, để không còn lô đang ghi dở, phiên cũ hay lượt đọc. Detection engine còn chạy thì cảnh báo ngay trên phần sắp bị chặn. Sau restore, khi các dịch vụ còn dừng, chạy lệnh phục hồi của Agent Management bằng quyền phục hồi riêng.
   - Liệt kê epoch của từng Agent trong topic nguồn, DLQ và ClickHouse. DLQ gồm `events.raw.dlq`, `agent.scan.dlq` và `events.norm.dlq` của Event sink; topic cuối giữ 7 ngày, lâu hơn topic nguồn, nên một số Event sink từ chối có thể chỉ còn ở đó. Bản ghi `events.norm.dlq` là JSON chuẩn hoá: cho nhóm, tên Máy và giờ nhận của một số như bản ClickHouse, không có byte gốc. Nếu kho có epoch mà bản sao không có, epoch có lần nhận muộn nhất được thêm vào `agent_queue_epoch` ở trạng thái chưa xác định, các epoch còn lại được thêm ở trạng thái đã nghỉ. Nhờ vậy ảnh đĩa cũ mang hàng đợi trung gian không thể giành quyền hiện hành.
   - Với epoch hiện hành và epoch chưa xác định của từng luồng, lập khoảng chặn từ mốc của epoch đó trong bản sao + 1 (bằng 1 nếu bản sao không có mốc của epoch này) đến số lớn nhất còn thấy trong ba kho. Số không vượt mốc trong bản sao đã được xác nhận trước khi sao lưu, nên không thể bị giữ chỗ lại. Số lớn hơn cận trên chưa có bản nào trong kho, nên nhận mới không làm lộ dữ liệu. Không suy ra cận trên từ mốc Agent báo. Epoch đã nghỉ không cần chặn, vì `OpenSession` từ chối nên số của nó không thể được giữ chỗ lại.
   - Nếu không đọc được kho cho một Agent, chặn mọi epoch của Agent đó (epoch NULL) từ 1 đến MaxInt64; các Agent khác vẫn mở. Nếu cả một kho không đọc được, chưa mở dịch vụ. **Đã chốt** (người dùng, 20/12/2026): khi đang phục vụ, `receive-hold reconcile` đọc lại kho cho Agent đó. Đọc được thì thay khoảng mọi epoch bằng các khoảng theo epoch, tính như bước này với cận dưới là mốc lúc lập phạm vi; nếu `Hello` đã dời mốc trong lúc bị chặn, lệnh lấy lại mốc lúc lập phạm vi từ các khoảng loại 3 ghi khi dời mốc. Việc thay nằm trong cùng giao dịch có khoá hàng chặn và ghi kiểm toán `receive_hold.replace`. Các khoảng mới nằm trong khoảng cũ, nên đây là thu hẹp phạm vi. Kho vẫn không đọc được thì giữ nguyên khoảng mọi epoch.
   - Ghi các khoảng vào `agent_receive_hold`, kiểm lại rồi mới khởi động dịch vụ. Khi đang phục vụ chỉ được thu hẹp phạm vi. Muốn mở rộng phải dừng dịch vụ và làm lại bước này.
   - **Lệnh đang chờ trong bản sao** (từ Phase 4; [LLD 9.3 mục 10.3](09-03-gui-xuong-agent.md#103-khôi-phục-database)). Người vận hành chọn trước khi dừng dịch vụ; chưa chọn thì quy trình không bắt đầu. `cancel` kết thúc mọi lệnh Chờ gửi và Đã gửi. `keep` gửi tiếp lệnh còn hạn, kể cả lệnh đã bị huỷ sau lúc sao lưu. Sau khi lập phạm vi chặn và trước khi mở dịch vụ, đưa hai consumer group đọc `agent.cmdresult` và `agent.scan` của Agent Management về đầu topic, rồi xử lý lệnh theo lựa chọn. Cách nạp bản sao cũng đổi, vì `pg_restore --clean` không nạp được bản sao chụp trước migration tạo bảng lệnh.
2. **Khi nhận.** Sau kiểm phiên, khoá tiến độ rồi kiểm các khoảng chặn cùng Agent, luồng và epoch tương ứng hoặc epoch NULL. Hai khoảng giao nhau nếu đầu mỗi khoảng không vượt cuối khoảng kia. Trước khi thêm, xoá chỗ giữ hoặc dời mốc do lô hay khai báo bỏ, `ReserveUplink`, `CommitUplink` và `DeclareGap` kiểm toàn bộ phần chưa xác nhận. Nếu giao với một khoảng chặn thì rollback, trả `RETRY_LATER` kèm thời gian chờ, không gửi thêm lên bus. Agent giữ dữ liệu trong hàng đợi. Các luồng khác vẫn hoạt động. `OpenSession` đối chiếu mốc như trên nhưng không gỡ chặn.
3. **Khi đọc.** Mỗi lượt đọc, API Gateway lấy toàn bộ phạm vi chặn sự kiện từ Agent Management theo [06.23 mục 3](23-danh-tinh-va-quan-tri.md). Event Search loại bằng khoá nguồn trước khi áp nhóm theo [06.4 mục 5](04-luoc-do-su-kien.md). Detection engine tự lấy phạm vi trước mỗi lượt quét và loại theo cùng quy tắc ([06.16 mục 4.6](16-detection-engine-va-luat.md)). Bản sao đến muộn cũng bị loại. Không cấp quyền đọc PostgreSQL chéo.
4. **Khi đối soát.** Đối chiếu mọi bản sao theo Agent, epoch, luồng và số gốc. Xác minh nhóm, tên Máy (kể cả giá trị chưa biết đã ghi nhận) và giờ nhận đầu. Với số còn có thể gửi lại, cần cả fingerprint đã lưu hoặc phiên bản và byte phần tử gốc từ envelope hay DLQ để tính lại. JSON chuẩn hoá không đủ để dựng fingerprint. Topic nguồn chỉ giữ 72 giờ, nên đối soát muộn hơn có thể thiếu byte gốc. Không dùng hồ sơ hiện tại hoặc lần gửi lại làm bằng chứng duy nhất. Chỉ xác nhận một số chưa từng nhận nếu chứng minh được nguồn đối chiếu đầy đủ. Mỗi lần chạy, lệnh đối soát xét tối đa 2^20 số đầu của mỗi khoảng theo epoch, để bộ nhớ và thời gian có trần; phần sau giữ chặn và được xét ở lần chạy kế tiếp, nên khoảng dài vẫn thu hẹp dần khi đủ bằng chứng.
5. **Mở lại.** Theo thứ tự khoá của giao dịch tiến độ, khoá thêm các hàng chặn theo `hold_id`. Kiểm lại epoch và mốc. Dựng lại hàng pending cho số đã nhận còn cần gửi lại, tách hoặc xoá đúng phần đã xác minh của các khoảng chặn và ghi kiểm toán trong cùng giao dịch. Với epoch chưa xác định, chỉ dựng lại pending sau khi Agent đã mở phiên với epoch đó, vì chỗ giữ cần mốc của luồng. Với số đã xác nhận, chỉ mở đọc sau xác minh, không tạo pending. Thiếu chứng cứ, bản sao mâu thuẫn hoặc giao dịch lỗi thì giữ chặn và báo vận hành. Khởi động lại không tự bỏ chặn. Số khoảng đang chặn và tuổi của khoảng lâu nhất là số đo vận hành ([LLD 9.1 mục 5.2](09-01-xu-ly-su-kien.md)).

### Trình tự ghi lô

1. Gateway kiểm phiên, luồng, phiên bản, hai giới hạn trước khi giải mã payload, rồi kiểm số phần tử, cấu trúc và khoảng số không tràn. Lỗi cấu trúc từ chối cả lô. Đề xuất tính SHA-256 trên `payload_version` (uint32 big-endian) nối với byte protobuf gốc của từng phần tử, bỏ phần đóng gói của lô. Không băm lại cả lô hoặc dùng byte sau khi giải mã rồi mã hoá lại.
2. `ReserveUplink` nhận Agent, phiên, epoch, luồng, khoảng và fingerprint từng số. Kiểm phiên và mốc cùng giao dịch. Nếu số cuối lô không vượt mốc thì trả mốc ngay. Kiểm phạm vi bị chặn sau khôi phục theo Q50 trước khi ghi. Bắt đầu sau mốc + 1 trả `SEQ_GAP` kèm số cần nhận. Bỏ tiền tố đã xác nhận. Nếu bất kỳ số đang giữ nào đổi nội dung, rollback cả lần giữ chỗ và trả `SEQ_CONFLICT` trước khi ghi bus. Chỉ thêm hàng còn thiếu, chụp cùng giờ cho các hàng mới. Trả các khoảng liên tiếp cùng nhóm, hostname và giờ nhận.
3. Ngoài giao dịch PostgreSQL, Gateway ghi các luồng TELEMETRY, ALERT và SCAN bằng một `RawUplinkBatch` cho mỗi khoảng với key `agent_id`, `first_seq` và `count` tương ứng. Giữ thứ tự, byte từng phần tử và epoch. Dùng `acks=all`, chờ broker xác nhận đủ các phần. Nếu chỉ một phần thành công, giữ nguyên mốc và chỗ giữ. Gửi lại có thể trùng vật lý. Cam kết trên một VM không bao gồm hỏng đĩa.
4. `CommitUplink` kiểm lại phiên, epoch, luồng, khoảng nối tiếp và từng fingerprint dưới khoá. Phiên cũ nhận `REPLACED`. Khi khớp, dời mốc và xoá đúng phần đã xác nhận cùng giao dịch. Chỉ lô sự kiện mới cập nhật giờ nhận sự kiện cuối từ giờ đã giữ, không dùng giờ thử lại. Gateway trả `Ack` sau commit. Mất phản hồi commit thì đóng phiên với `SERVER_UNAVAILABLE` để đối chiếu qua `HelloResult`.
5. Ví dụ, sau khi giữ 42–44 rồi xác nhận đến 43, Máy đổi nhóm và đổi tên. Gửi lại 43–50 chỉ ghi 44 theo thông tin cũ và 45–50 theo thông tin mới. Nếu phần sau lỗi, mốc vẫn là 43. Bản sao của 44 giữ nguyên ID theo [06.4 mục 2](04-luoc-do-su-kien.md).

### Khai báo khoảng đã bỏ

Agent gửi `GapNotice` khi đã bỏ bản ghi đã cấp số mà chưa nhận `Ack`. Theo 04.2 mục 11, hàng đợi đầy thì agent bỏ telemetry cũ nhất, nên khoảng bị bỏ luôn nằm ngay sau mốc.

1. Simulator lưu bền khoảng bỏ trong giao dịch xoá telemetry. Khi nối lại, trừ phần đã được server xác nhận. Xử lý hết số trước theo mục “Khi hết số”. Nếu còn số, `first_seq` phải bằng `acked_seq + 1` và `last_seq ≥ first_seq`. Sai thì trả `INVALID_GAP` kèm `expected_seq` nếu còn số kế tiếp. `GapNotice` tính vào giới hạn một lô chưa `Ack` của luồng.
2. Trong một giao dịch, `DeclareGap` kiểm phiên, epoch, luồng, lý do và số lượng khớp khoảng, ghi `kind = 1`, chỉ xoá giữ chỗ thuộc khoảng này và đặt `acked_seq = last_seq`. Bản ghi đang giữ chỗ có thể đã lên bus và vẫn được lưu bình thường.
3. Gateway gửi `Ack` sau commit. Agent xoá khai báo đã được xác nhận và gửi tiếp từ `last_seq + 1` nếu còn số kế tiếp.
4. Khoảng mất hiện thành số liệu vận hành và trên chi tiết máy ([LLD 9.1, việc mở 3](09-01-xu-ly-su-kien.md)). Bộ đếm số bị bỏ trong `Status` (04.2 mục 11) vẫn giữ để đối soát.

### Lỗi và hành vi reconnect

`Reject` áp cho một lô hoặc một `GapNotice`; phiên vẫn mở. `SessionClosed` kết thúc phiên: Gateway gửi frame này rồi đóng stream. Bảng dùng tên ngắn, bỏ tiền tố `REJECT_CODE_` và `CLOSE_REASON_`. Mã lỗi của Enroll (`TOKEN_INVALID`, `TOKEN_EXPIRED`, `TOKEN_EXHAUSTED`, `RATE_LIMITED`, 04.3 mục 9.2) thuộc 06.11; lỗi tạm thời của Enroll dùng cùng nghĩa với `SERVER_UNAVAILABLE`.

| Điều kiện | Trả về trong lab | Đầu việc của simulator |
| --- | --- | --- |
| Broker timeout hoặc PostgreSQL không dùng được trước commit | `Reject` `RETRY_LATER` kèm `retry_after_ms`, hoặc `SessionClosed` `SERVER_UNAVAILABLE`; không tăng mốc | Giữ bản ghi. Chờ theo backoff có jitter, không ngắn hơn `retry_after_ms`, và đọc lại mốc khi reconnect. |
| Agent Management không trả lời lúc mở phiên | `SessionClosed` `SERVER_UNAVAILABLE` kèm `retry_after_ms` (04.3 mục 10.2) | Nối lại theo backoff, thử địa chỉ gateway kế tiếp nếu có. |
| `Hello` mang epoch đã nghỉ | `SessionClosed` `QUEUE_EPOCH_RETIRED` (đề xuất, mục “Thay đổi hợp đồng Phase 2 chờ duyệt”) | Không gửi lại hàng đợi cũ. Tạo hàng đợi mới, đánh số từ 1, ghi log số bản ghi bỏ lại rồi nối lại theo lịch thử lại Q34. |
| Lô bắt đầu sau mốc + 1 | `Reject` `SEQ_GAP` và `expected_seq` | Gửi từ `expected_seq`. Bản ghi đã bỏ thì gửi `GapNotice`, không giả lập `Ack`. |
| `GapNotice` không bắt đầu ở mốc + 1 hoặc khoảng sai | `Reject` `INVALID_GAP` và `expected_seq` nếu còn số | Hết số thì dừng luồng, còn số thì sửa khoảng theo `expected_seq`. Lặp lại là lỗi phần mềm. |
| Cùng số đang giữ chỗ, khác fingerprint dù lô đổi khoảng | `Reject` `SEQ_CONFLICT` | Dừng luồng lỗi để đối soát. Dữ liệu chẩn đoán ghi mã lỗi, stream, khoảng số và định danh agent, tránh ghi payload. |
| Kiểu lô chưa hỗ trợ, sai cấu trúc, `count` không khớp hoặc vượt giới hạn | `Reject` `UNSUPPORTED_VERSION` hoặc `INVALID_BATCH` | Giữ lô lỗi để chẩn đoán, báo lỗi phần mềm và cần thao tác có kiểm soát để bỏ lô trước khi tiếp tục. |
| Lô `STREAM_COMMAND_RESULT` bị từ chối vì Gateway chưa nhận luồng hoặc phiên bản này, ví dụ khi Gateway bị lùi về bản cũ | `Reject` `UNSUPPORTED_VERSION` | Khác hàng trên: giữ bản ghi và thử lại ở phiên sau, không coi là lỗi phần mềm ([LLD 9.3 mục 7](09-03-gui-xuong-agent.md#7-quy-tắc-phía-agent), quy tắc 11). |
| Lô `STREAM_SCAN` có `payload_version` 2 (bản kê cách ly) bị từ chối, khi Gateway bị lùi về bản cũ lúc bản kê còn trong hàng đợi | `Reject` `UNSUPPORTED_VERSION` | Như hàng trên: giữ bản ghi và cả các bản ghi SCAN xếp sau, thử lại ở phiên sau. Bình thường không gặp, vì Agent chỉ xếp bản kê khi `HelloResult` có `accepts_quarantine_inventory` ([LLD 9.4 mục 8.1](09-04-ket-qua-bao-ve-tai-may.md#81-agent-và-server)) |
| Một Agent gửi quá 600 bản ghi `STREAM_COMMAND_RESULT`, hoặc quá 600 bản ghi `STREAM_SCAN`, trong một phút | `Reject` `RETRY_LATER` kèm `retry_after_ms`; đếm theo `agent_id` nên nối lại không xoá trần | Giữ bản ghi, chờ đủ `retry_after_ms` rồi gửi lại ([LLD 9.3 mục 6.4](09-03-gui-xuong-agent.md#64-topic-và-hai-consumer), [LLD 9.4 mục 5.4](09-04-ket-qua-bao-ve-tai-may.md#54-một-agent-gửi-dồn)). |
| Phiên mới cùng `install_id` thay phiên này | `SessionClosed` `REPLACED` | Dừng phiên cũ, không nối lại từ phiên này. |
| Sai `install_id` hoặc `machine_guid` kể cả khi offline, trừ ngoại lệ GUID ở 04.3 mục 9.3 | `SessionClosed` `DUPLICATE_SESSION`; Agent Management tạo cảnh báo (04.3 mục 9.3 bước 3) | Ghi nhận và dừng nối lại tự động; hành vi của agent thật theo thiết kế phía agent. |
| Chứng chỉ bị thu hồi khẩn cấp mà bản cài vẫn là Agent hiện hành | `SessionClosed` `CERT_REVOKED` | Dọn như hàng dưới. Cài lại phải chờ duyệt. |
| Bản cài đã kết thúc: huỷ đăng ký, đã gỡ hoặc bị thay | `SessionClosed` `UNENROLLED` | Xoá khoá, chứng chỉ, hàng đợi; giữ bí mật mã gỡ, khu cách ly và policy cuối; không nối lại. Đang gỡ thì gỡ tiếp ([LLD 9.7 mục 3.3](09-07-vong-doi-agent.md#33-agent-nghe-gì-và-dọn-gì)). |
| Server không có hồ sơ của Agent, hoặc chứng chỉ ngoài thời hạn theo giờ server | `SessionClosed` `SERVER_UNAVAILABLE` với `retry_after_ms` 5 phút | Giữ danh tính và hàng đợi, nối lại sau thời gian đó. Không phải bằng chứng bản cài đã kết thúc (LLD 9.7 Đ10). |
| Gateway dừng có kế hoạch | `SessionClosed` `SERVER_SHUTDOWN`, có thể kèm `retry_after_ms` | Nối lại địa chỉ gateway khác, hoặc cùng địa chỉ sau thời gian chờ. |
| Frame đầu không phải `Hello`, `Hello` sai khuôn dạng, frame quá lớn | `SessionClosed` `PROTOCOL_ERROR`; frame vượt cả trần đọc 1 MiB của gRPC nhận status `RESOURCE_EXHAUSTED` vì stream đã kết thúc trước khi Gateway gửi được `SessionClosed` | Báo lỗi phần mềm. |
| Trong lô có một bản ghi hợp lệ về wire nhưng sai quy tắc ánh xạ | `Ack` theo kết quả ghi bus | Phần chuẩn hoá xử lý bản ghi đó qua DLQ, còn bản ghi hợp lệ đi tiếp. |

### Thay đổi hợp đồng Phase 2 chờ duyệt

Các khối Protobuf ở trên giữ hợp đồng đang chạy để `make proto-sync` còn khớp với `proto/` của repo. Bảng dưới liệt kê phần Phase 2 phải thêm vào proto và hợp đồng nội bộ ở việc 2.1 và 2.4. Tên, số trường và giá trị enum là đề xuất của người viết, chưa chốt (việc mở 15). Chỉ thêm giá trị và trường mới, không đổi số đã có.

| Hợp đồng | Thay đổi | Nơi quy định hành vi |
| --- | --- | --- |
| `CloseReason` trong `uplink.proto` | Thêm `CLOSE_REASON_QUEUE_EPOCH_RETIRED = 8`: epoch của `Hello` đã nghỉ, Agent tạo hàng đợi mới rồi nối lại. Agent cũ chưa biết giá trị này xử lý như lý do không xác định. | Mục “Mở phiên và đối chiếu mốc” |
| `OpenSession` trong `agent_management.proto` | Nhận thêm `queue_epoch` và `last_seen_ack` từng luồng. Trả mốc từng luồng hoặc kết quả “hàng đợi đã nghỉ” để Gateway đóng phiên. | Mục “Mở phiên và đối chiếu mốc” |
| `ReserveUplink`, `CommitUplink`, `DeclareGap` | RPC mới của Agent Management cho Gateway: giữ chỗ từng bản ghi, xác nhận sau khi broker ghi đủ, khai báo khoảng đã bỏ. Lỗi tạm thời gồm cả phạm vi bị chặn sau khôi phục. | Mục “Trình tự ghi lô” và “Khai báo khoảng đã bỏ” |
| `GetUplinkHolds` | RPC mới cho API Gateway, từ Phase 3 cho cả Detection engine và việc xuất tệp của Event Search, trả mọi khoảng chặn đọc của TELEMETRY, ALERT và SCAN kèm dấu hoàn tất; quá 1.024 khoảng trả lỗi cho cả ảnh chụp. | [06.23 mục 3](23-danh-tinh-va-quan-tri.md) |
| Header `edr-type`, `edr-version` trên `agent.status` và bản tin `Status` | Phân loại tin trước khi giải mã. Tin thiếu cả hai header là `AgentPresence` Phase 1. Trường tên Máy trong `Status` khai báo `optional` để phân biệt thiếu hẳn với chuỗi rỗng. | Mục “Protobuf: trạng thái kết nối Agent”, việc mở 14 |

## Một cổng cho đăng ký, phiên và tải gói

04.3 đặt mọi kết nối của agent vào một cổng (mục 7, kênh ①). Agent tải gói bằng `GET /pkg/…` qua mTLS trên cùng cổng với phiên (mục 9.5 bước 7, mục 9.6 bước 5). Đăng ký dùng TLS chỉ xác thực server (mục 9.2 bước 2). Đề xuất cho lab:

- Gateway mở một listener TLS với `ClientAuth = VerifyClientCertIfGiven`, tin CA nội bộ. Sau bắt tay, Gateway tra serial của chứng chỉ trong danh sách thu hồi giữ ở bộ nhớ (04.3 mục 9.7 và 11.2). Chứng chỉ đã thu hồi vẫn qua bắt tay nhưng kết nối bị đánh dấu: `Connect` nhận `SessionClosed` `CERT_REVOKED`, `GET /pkg/…` nhận `403`, Enroll bị từ chối. Từ chối ngay trong `VerifyConnection` thì Go chỉ gửi cảnh báo TLS chung `bad_certificate`, agent không biết mình bị thu hồi để xử lý như lệnh huỷ đăng ký (04.3 mục 9.7 bước 4).
- Một `http.Server` phân luồng theo request. Kết nối chưa có chứng chỉ agent chỉ được gọi phương thức Enroll (06.11). Có chứng chỉ thì được gọi `AgentSession/Connect` (gRPC trên HTTP/2) và `GET /pkg/…`. ALPN `h2` cho gRPC; tải gói đi `h2` hoặc `http/1.1`.
- Đường dẫn và mã trả của tải gói, **Đã chốt** (tự duyệt, 30/12/2026, [06.20 mục 9.6](20-update-service.md#96-tải-gói-trên-cổng-agent); việc mở 11): `GET /pkg/agent/{version}/{file}`, từ Phase 6 thêm `GET /pkg/content/{version}/{file}` cho bộ nhận diện mã độc. Tệp `package.manifest` là phần đầu có chữ ký số của gói, Agent tải và kiểm nó trước ([06.20 mục 4.3](20-update-service.md#43-agent-kiểm-gói-thế-nào)); kết nối không có chứng chỉ agent nhận `401`; phiên bản không đúng dạng ba số, tên tệp có `..`, `/`, `\` hay bắt đầu bằng dấu chấm, hoặc tệp không có, nhận `404`. Agent tải tiếp bằng `Range: bytes=<đã có>-` kèm `If-Range` mang giờ phát hành ghi trong `package.manifest`, cũng là `Last-Modified` của mọi tệp trong gói: tệp ở kho không phải của gói đó thì Gateway gửi cả tệp (`200`). Mã băm của cả tệp được kiểm sau khi ghép, nên byte của hai bản không bao giờ lọt vào một tệp dùng được.
- Request gRPC chuyển cho `grpc.Server.ServeHTTP`. Tải gói dùng `http.ServeContent`, có sẵn `Range` cho tải tiếp. Quá giới hạn tải đồng thời (mặc định 32 lượt, [06.21 mục 11](21-nang-cap-agent.md#11-giới-hạn-lượt-tải-của-gateway)) thì trả `503` kèm `Retry-After`, ứng với "bận, thử lại sau N giây" ở 04.3 mục 9.5. [Go, `http.ServeContent`](https://pkg.go.dev/net/http#ServeContent)
- grpc-go ghi `ServeHTTP` là API thử nghiệm, chạy trên HTTP/2 của thư viện chuẩn nên tính năng và hiệu năng khác `Serve`. R9 đo số kết nối và độ trễ `Ack` trên đường này. Nếu không đạt, tách cổng là thay đổi HLD (9.5 bước 7 ghi cùng cổng) nên phải trình đề xuất trước. [grpc-go, `Server.ServeHTTP`](https://pkg.go.dev/google.golang.org/grpc#Server.ServeHTTP)
- Qua HTTP proxy, agent mở đường hầm `CONNECT` tới cổng này; TLS đi xuyên đường hầm nên Gateway xử lý như kết nối trực tiếp. Gateway chỉ thấy IP của proxy, nên giới hạn Enroll theo IP (04.3 mục 9.2 bước 3) dồn mọi máy sau cùng proxy vào một hạn mức. Ngưỡng cho trường hợp này chốt ở 06.11.

## Ca kiểm thử xuyên qua interface

- Chạy song song hai phiên có cùng danh tính. Phiên cũ nhận `REPLACED` và không tiến được mốc sau thay thế. Kết quả đọc kho vẫn có một bản ghi logic trên mỗi ID sự kiện.
- Timeout sau khi broker đã ghi và trước khi xác nhận mốc. Khởi động lại Gateway. Simulator gửi lại cùng các bản ghi; nhóm và thời điểm nhận giữ theo lần giữ chỗ đầu, số lượng logic vẫn đúng.
- Commit PostgreSQL xong nhưng mất `Ack`. `HelloResult` báo mốc đã nhận. Agent loại các bản ghi đúng một lần.
- Đổi nhóm của máy lúc lô đang pending. Retry lấy nhóm đã giữ chỗ. Lô kế tiếp lấy nhóm mới.
- Gửi lô bắt đầu từ 43 khi mốc còn 41. Gateway báo cần 42. Sau khi 42 được nhận, lô từ 43 đi tiếp.
- Agent chia lô lại: lô 42–44 mất phản hồi sau khi đã ghi bus, lần sau gửi 42–50. Mốc lên 50. Bản ghi 42–44 có thể có hai bản vật lý nhưng một bản logic, cùng nhóm và thời điểm nhận.
- Lô chồng lên mốc: mốc 45, agent gửi 43–48. Gateway chỉ ghi 46–48, mốc lên 48. Lô 40–44 khi mốc 45 nhận `Ack` 45 và không ghi bus.
- Hàng đợi đầy: mốc 41, agent bỏ 42–1000 rồi gửi `GapNotice` 42–1000. Mốc lên 1000, có một dòng khoảng `kind = 1`, lô từ 1001 đi tiếp. `GapNotice` bắt đầu từ 50 nhận `INVALID_GAP` với `expected_seq = 42`.
- Agent tạo lại hàng đợi: epoch mới, số bắt đầu từ 1 trong khi mốc cũ là 5000. Server ghi khoảng `kind = 2`, mốc về 0, bản ghi mới được ghi với định danh mới và không bị coi là bản gửi lại.
- Khôi phục PostgreSQL về bản sao lưu cũ: agent báo mốc 500, server có 300. Server nhận 500, ghi khoảng `kind = 3` từ 301 tới 500, luồng chạy tiếp mà không kẹt `SEQ_GAP`.
- Khôi phục về epoch A khi Agent đã nhận 500 trên B. Mở lại hai lần chỉ có một khoảng loại 2 cho A và một khoảng loại 3 cho B từ 1–500. Nhận tiếp 501. Thử không có dòng tiến độ và mốc 0, không tạo khoảng rỗng.
- Đặt mốc cũ bằng MaxInt64, thử lô trùng, khai báo bỏ và đổi epoch. Không cộng tràn, không sinh khoảng loại 2. Thử thêm MaxInt64 − 1 để kiểm khoảng bắt đầu đúng số cuối.
- Nâng cấp hồ sơ tên rỗng và toàn khoảng trắng. Giữ 44, cập nhật tên rồi gửi lại. 44 vẫn chưa biết tên, 45 nhận tên mới.
- Cùng mốc 43 sau restore, chặn 44 qua restart và đổi nhóm. Thử lô 44–50, khai báo bỏ 44, luồng khác, thiếu byte gốc và lỗi giữa giao dịch mở lại. Sau đối soát, 44 đổi nội dung phải trả `SEQ_CONFLICT`.
- Hàng đợi đã nghỉ: A có mốc 43 và 44 đã giữ chỗ cho Kế toán. Agent chuyển sang B, Máy chuyển sang Nhân sự, rồi gửi lại A với mốc 43 và với mốc 30. Cả hai lần đều nhận `QUEUE_EPOCH_RETIRED`. Không tạo chỗ giữ, khoảng mất hay mốc mới, phiên đang mở giữ nguyên và kho không có bản nào của 31–44 thuộc Nhân sự. Simulator tạo C và gửi tiếp.
- Sau restore, bản sao có A là hiện hành, còn kho có thêm B và C, C nhận muộn hơn. C được ghi ở trạng thái chưa xác định, B ở trạng thái đã nghỉ. Ảnh đĩa cũ mở phiên bằng B bị từ chối. Agent mở phiên bằng C thì A nghỉ.
- Cận chặn: bản sao có mốc 43, kho còn tới 47. Khoảng chặn là 44–47, nên 48 trở đi nhận bình thường. Epoch đã nghỉ không có khoảng chặn và lịch sử của nó vẫn đọc được. Ẩn dữ liệu của một Agent: Agent đó bị chặn 1 đến MaxInt64 cho mọi epoch, Agent khác vẫn nhận. Ẩn cả một kho: lệnh phục hồi báo lỗi và dịch vụ chưa mở.
- Thiếu bằng chứng: topic nguồn đã hết hạn, DLQ không có 45. Khoảng 45 giữ chặn, lô 44–50 nhận `RETRY_LATER`, số đo tuổi khoảng chặn tăng. Hai nhóm vẫn không thấy 45.
- `Status` cũ: consumer đọc chậm một `Status` của phiên đã bị thay thế. Tin vẫn được áp nếu cùng bản cài và epoch hiện hành. Tin của epoch đã nghỉ bị bỏ qua.
- Tên Máy có tab hoặc NBSP ở đầu, cuối: lưu sau khi cắt như `strings.TrimSpace`. Chèn trực tiếp tên chưa cắt bị PostgreSQL từ chối.
- Xen kẽ bản gộp Phase 1, Status, ngắt kết nối và tin lỗi header. Kiểm không làm sống lại phiên, không áp lại tin cũ, bản hợp lệ tiếp theo vẫn được xử lý.
- Giữ 42–44 rồi gửi lại 44–50 với nội dung 44 thay đổi. Kiểm `SEQ_CONFLICT` khi mốc là 43. Kiểm riêng mất hàng giữ chỗ sau khi ghi bus theo Q50.
- Thử 256 và 257 phần tử, lô đơn đúng 256 KiB và vượt 1 byte. Kiểm phục hồi mạng ngay khi bắt đầu nghỉ và khi không có tín hiệu.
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
| 4.2, 4.4, 5 | 04.3 mục 9.3 | Giao thức của phiên: lấy phần còn thiếu lúc nối, nhận policy và lệnh mới, báo online, offline | Một phần: `Hello`, `HelloResult`, `Heartbeat`, `SessionClosed`, mục "Mở phiên và đối chiếu mốc" và "Lỗi và hành vi reconnect". Gửi xuống: phần lệnh ở [LLD 9.3](09-03-gui-xuong-agent.md), đã có mã; [phần policy](09-03-gui-xuong-agent.md#phần-hai--nhóm-và-policy), đã có mã. Số trường 10–19 đang giữ chỗ. |
| 5.2 | 04.3 mục 10.2 | Thử lại với thời gian chờ tăng dần; mã lỗi tạm thời | `SERVER_UNAVAILABLE`, `RETRY_LATER` kèm `retry_after_ms`. Tham số thử lại của simulator ở mục “Protobuf tối thiểu cho lab”, đoạn “Hàng đợi simulator”. Còn đối chiếu với EDR Agent. |
| 7 | 04.2 mục 11 | Báo số telemetry bị bỏ khi hàng đợi đầy | `GapNotice`, mục "Khai báo khoảng đã bỏ". |
| 9.2, 9.3 | 04.3 mục 9.7 | Vòng đời agent; cách tính mã gỡ từ `uninstall_secret` | Chưa có (LLD luồng 9.7). |
| 11 | 04.3 mục 9.5 | Server nâng cấp trước agent | Chưa có. |
| Cột "Luồng (06.1)" | 04.2 mục 11 | Luồng ALERT, SCAN, STATUS, TELEMETRY | Enum `Stream`, thêm `STREAM_COMMAND_RESULT`. |

Dòng "Thay đổi ở 0.7" của 04.3 còn ghi các mục của 06.1 chưa sửa theo 04.3: 4.1 ("còn ghi gateway kiểm token"), 4.4, 5.3 và 10 (gửi xuống), 6.3, 8 và 9.1 (gói, cập nhật chữ ký), 3 và 9.2 (vòng đời). Câu "còn ghi" cho thấy 06.1 chính thức đã có nội dung, nên tài liệu này không thay được nó.

## Việc còn mở

Rà soát ngày 07/12/2026 theo 04.3 v0.7 và 04.2 v0.11. Số của từng dòng giữ cố định để dẫn, ví dụ "06.1 việc mở 2". Dòng đã giải quyết thì ghi **Đã chốt** kèm nguồn ngay trong dòng, không xoá dòng. Dòng đã đưa đề xuất vào bản nháp nhưng chưa được duyệt thì ghi **Đã đưa vào bản nháp, chưa chốt** và vẫn mở.

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Khoảng thiếu do agent bỏ dữ liệu.** Hàng đợi đầy thì agent bỏ telemetry cũ nhất và báo số bị bỏ trong `Status`. Nếu agent đã cấp số cho phần bị bỏ, khoảng thiếu nằm ngay sau mốc đã nhận. Theo quy tắc hiện tại, Gateway giữ mốc cũ và trả `SEQ_GAP` mãi, luồng đứng yên đúng lúc máy vừa mất mạng lâu. Đề xuất: agent gửi bản tin khai báo khoảng đã bỏ (luồng, từ số, đến số, số bản ghi, lý do). Agent Management ghi khoảng mất, dời mốc, báo vận hành và hiện trên chi tiết máy. **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: `GapNotice`, bảng `agent_receive_gap`, mục "Khai báo khoảng đã bỏ", bảng lỗi. Còn chờ nhóm agent nhận gửi `GapNotice` khi bỏ bản ghi. **Đã chốt** cho lab Phase 2 (người dùng, 19/12/2026, 04.3 v0.9). `GapNotice` và khoảng loại 1. Còn đối chiếu chính sách bỏ dữ liệu với đội Agent. **Cuối Phase 2 (ticket 20, 20/12/2026):** Lab đã chạy `GapNotice` và khoảng loại 1 (ticket 15; `TestSimulatorQueueFullScenario`, `TestGapNoticeMovesCursorPastDroppedRecords`). Chính sách bỏ dữ liệu của EDR Agent vẫn mở, chuyển sang lúc tích hợp Agent thật (spec Phase 2, Out of Scope). | 04.2, mục 7.2 và 11 | Techlead, nhóm agent, dev backend | Trước khi chốt mã lỗi (việc mở 6) và trước khi tích hợp agent thật |
| 2 | **Số thứ tự theo lô hay theo bản ghi.** Thiết kế hiện tại cần agent giữ nguyên byte và cách chia lô qua restart. 04.2 chỉ ghi hàng đợi SQLite có số thứ tự và xác nhận, không nói số gắn với bản ghi hay với lô, và không cam kết giữ nguyên lô. Nếu agent chia lô lại khi gửi lại, fingerprint lệch thành `SEQ_CONFLICT` và `event_id` đổi theo, nên không còn nhận ra bản trùng. Đề xuất: đánh số từng bản ghi; lô mang `first_seq` và `count`; `Ack` là số lớn nhất đã nhận liền mạch; `event_id` tính từ `(agent_id, stream, record_seq)`. Nếu giữ số theo lô, cần nhóm agent cam kết bằng văn bản. Kết quả việc này đổi công thức định danh ở 06.4 mục 2. **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: `UplinkBatch` (`first_seq`, `count`), bảng `agent_receive_cursor`, mục "Trình tự ghi lô". 06.4 mục 2, 6 và LLD 9.1 mục 2, 3, 6 đã sửa theo. Kế hoạch mục 1, việc 2.1 và mục 4 đã sửa theo. **Đã chốt** cho lab Phase 2 (người dùng, 19/12/2026, 04.3 v0.9). Đánh số và giữ chỗ từng bản ghi. Đổi lô giữ nguyên ID. | 04.2, mục 7.2 và 8.1 · [06.4, mục 2](04-luoc-do-su-kien.md) | Techlead, nhóm agent | Trước khi viết mã 2.1 |
| 3 | **Số thứ tự bị lùi.** (a) Agent tạo lại hàng đợi, ví dụ khi SQLite hỏng, nên số đếm lại từ 1. Server đang có mốc N trả mốc cũ mà không ghi, vì chỉ giữ fingerprint của lô gần nhất, nên dữ liệu mới bị bỏ âm thầm. (b) Server khôi phục PostgreSQL từ bản sao lưu: mốc server lùi về sau mốc agent, trong khi agent đã xoá phần đã được `Ack`, nên luồng kẹt ở `SEQ_GAP`. Đề xuất: thêm `stream_epoch` (mã ngẫu nhiên sinh khi tạo hàng đợi) vào `Hello`, khoá tiến độ nhận và `event_id`. Quy định: mốc agent báo trong `Hello` cao hơn mốc server thì server nhận mốc agent và ghi khoảng mất. Thêm hai ca này vào mục "Ca kiểm thử xuyên qua interface". **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: `Hello.queue_epoch` (tên thay cho `stream_epoch`, vì một hàng đợi chung cho mọi luồng), bảng tiến độ, mục "Mở phiên và đối chiếu mốc", hai ca kiểm thử. 06.4 mục 2 (envelope, `event_id`) đã sửa theo. Kế hoạch việc 7.3 đã sửa theo. **Đã chốt** cho lab Phase 2 (người dùng, 19/12/2026, 04.3 v0.9). Phân biệt epoch mới, mất mốc và mốc lùi theo bảng mở phiên, gồm Q49–Q50. **Đã chốt** sau review lần 2 (người dùng, 19/12/2026, 04.3 v0.11): từ chối hàng đợi đã nghỉ. | Mục "Trình tự ghi lô", bước 2 · [Kế hoạch, việc 7.3](../04-ke-hoach-trien-khai-backend-va-console.md) | Techlead, nhóm agent, dev backend | Trước khi viết mã 2.1 |
| 4 | **Hợp đồng dùng chung và mã tài liệu.** 04.3 và 04.2 quy định schema protobuf dùng chung với agent, do Techlead giữ; nhóm agent tự dựng server giả lập. Bản lab ở đây là hợp đồng riêng của backend, nên dễ lệch với bản nhóm agent dùng. Mã 06.1 cũng đã được dẫn với nội dung khác: 04.3 dẫn 06.1 mục 3, 4.1, 4.2, 4.4, 5, 5.2, 9.2, 9.3 và 11; 04.2 dẫn 06.1 mục 7 (báo số bị bỏ) và cột "Luồng (06.1)". Đề xuất: gửi tài liệu này cho Techlead như bản đề xuất của schema chung, kèm fixture byte để hai bên cùng kiểm. Hỏi Techlead nên đặt mã gì, hoặc dựng lại cấu trúc theo các mục đang được dẫn. **Đang làm (07/12/2026).** Thêm mục "Đối chiếu với các mục 06.1 được dẫn". Bảng thay đổi 0.7 của 04.3 mô tả nội dung hiện có của 06.1 chính thức (mục 4.1 "còn ghi gateway kiểm token"). 04.2 và 04.3 còn liên kết tới `../06-thiet-ke-chi-tiet/README.md`, và 04.2 liên kết tới `../06-thiet-ke-chi-tiet/03-edr-scan-adapter-sdk.md`, nên thư mục 06 gốc đã có tài liệu và 06.1 chính thức có thể đã có. Xin bản đó từ Techlead trước khi viết tiếp. | 04.3, mục 3, 9.2–9.7, 10 và 12.3 · 04.2, mục 11 và 17 | Techlead | Trước khi review bản nháp |
| 5 | **`Hello` cần phiên bản từng mục policy.** 04.3 mục 9.3 bước 1 ghi agent gửi phiên bản từng mục policy. Bản lab chỉ có một `policy_version`. Đề xuất `repeated` cặp (mục, phiên bản). **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: `Hello.policy_versions`, `PolicySectionVersion`. Tên mục policy chốt ở LLD luồng 9.3. **Đã chốt** (người dùng, 25/12/2026, [LLD 9.3 mục 17.2](09-03-gui-xuong-agent.md#172-các-điểm-duyệt-cùng-phần-này) Đ11): không dùng `policy_versions`; phiên bản là SHA-256 của nội dung, khai theo từng mục ở `policy_sections`. | 04.3, mục 9.3 | Dev backend, Techlead | Trước khi chốt proto lab |
| 6 | **Mã lỗi và frame còn thiếu.** Thiếu `UNENROLLED`, `DUPLICATE_SESSION` (04.3 mục 9.3 bước 3) và mã lỗi tạm thời khi không gọi được Agent Management, mà 04.3 mục 10.2 ghi "06.1 cần thêm". `Reject.code` nên là enum để agent phân loại. Thêm frame đóng phiên kèm lý do: bị phiên mới thay, trùng phiên, chứng chỉ bị thu hồi, đã huỷ đăng ký. Giữ chỗ số trường trong `AgentFrame` và `GatewayFrame` cho `Status`, `CommandResult`, `PolicyUpdate`, `Command`, `PackageNotice` và `Ack` chiều xuống, để các LLD sau không dùng trùng số. **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: `RejectCode`, `CloseReason`, `SessionClosed`, `reserved 10 to 19`, bảng lỗi. `Status` và `CommandResult` đi trong `UplinkBatch` theo luồng `STATUS`, `COMMAND_RESULT`, nên không cần số trường riêng. Mã lỗi của Enroll thuộc 06.11. **Đã chốt** (người dùng, 29/12/2026, Q16 Phase 6): `PackageNotice` không làm nữa. | 04.3, mục 9.3, 10.2 và 12.3 | Dev backend, Techlead | Trước khi chốt proto lab |
| 7 | **Một cổng cho phiên và tải gói.** Agent tải gói bằng `GET /pkg/…` qua mTLS, cùng cổng với phiên (04.3 mục 9.5 bước 7, mục 9.6 bước 5). Nếu phiên dùng gRPC, Gateway phải phục vụ cả gRPC lẫn HTTP tải tiếp trên một cổng. Đưa vào thử nghiệm R9, gồm cả đường qua HTTP proxy. **Đã đưa vào bản nháp, chưa chốt (07/12/2026).** Sửa theo: mục "Một cổng cho đăng ký, phiên và tải gói", ca kiểm thử một cổng. Còn đo ở R9. **Cuối Phase 2 (ticket 20, 20/12/2026):** Thử tải 2B (ticket 19) đo phiên một cổng với 100 Agent: `Ack` p95 66 ms, p99 79 ms. Khi 99 Agent gửi bù cùng lúc, Gateway trả 5 771 `RETRY_LATER` vì trần 64 lô đồng thời, khoảng cách `Ack` lớn nhất 4,9 giây ([LLD 9.1 mục 6](09-01-xu-ly-su-kien.md)). Chưa đo tải gói đồng thời và đường proxy dưới tải; vẫn mở ở R9. | 04.3, mục 9.5–9.6 và việc mở 1 | Techlead, dev backend | Thử nghiệm R9 |
| 8 | **Tên trong proto lab khác quy tắc STANDARD của `buf lint`.** Quy tắc STANDARD đòi service có hậu tố `Service` (`AgentSessionService`) và RPC dùng message `ConnectRequest`, `ConnectResponse`. 06.1 đặt `AgentSession`, `AgentFrame`, `GatewayFrame`, và các tên này đã dùng trong lab mTLS và tài liệu phía agent. **Đã đưa vào bản nháp, chưa chốt (09/12/2026)**: giữ tên, `buf.yaml` bỏ các quy tắc `SERVICE_SUFFIX`, `RPC_REQUEST_STANDARD_NAME`, `RPC_RESPONSE_STANDARD_NAME` cho `proto/edr/lab/uplink`; ghi trong comment đầu tệp proto. Phương án khác: đổi tên trước khi phát proto cho đội agent. Cùng vấn đề với 06.11 việc mở 9. | [ADR 0003](../adr/0003-hop-dong-lab-trong-buf-module-rieng.md) · [06.11, việc mở 9](11-dang-ky-agent.md) | Techlead | Trước khi phát proto cho đội agent |
| 9 | **Mốc đã nhận nằm ở Agent Management hay Agent Gateway.** **Đã chốt** cho lab Phase 2 (người dùng, 19/12/2026, 04.3 v0.9). Chuyển mốc của Gateway sang Agent Management trong thời gian bảo trì theo ADR 0010. | Mục "Phạm vi và quyết định", "Tiến độ nhận PostgreSQL"; spec Phase 0 mục "Dữ liệu" | Backend, Techlead | Trước việc 2.1 |
| 10 | **Chu kỳ heartbeat và cách đóng phiên im lặng.** **Đã chốt** cho lab từ Phase 1 (người dùng, 19/12/2026, [bổ sung 06.1 mục 3](../../.scratch/phase-1-danh-tinh/ban-nhap-06-1-phien-agent.md)) mặc định 60 giây và ngắt sau 180 giây im lặng. Mã đóng phiên riêng và chu kỳ của Agent thật cần đối chiếu R9. | 04.3 mục 9.3; mục "Hợp đồng gửi và mở lại phiên" | Backend, nhóm agent | Trước Phase 2 |
| 11 | **Đường dẫn, mã trả và cách tải tiếp gói.** 06.1 chỉ ghi `GET /pkg/…` và "bị từ chối". Lab dùng `/pkg/agent/{version}/{file}`, `401` khi không có chứng chỉ agent (`403` dành cho chứng chỉ đã thu hồi), `404` cho tên không hợp lệ hoặc tệp không có. Tải tiếp dùng `If-Range` theo `Last-Modified`, chính xác tới giây. Gói thật có chữ ký và băm (04.3 mục 9.5), nên có thể dùng `ETag` là băm của gói. Chưa code `503` kèm `Retry-After` khi quá giới hạn tải đồng thời, cũng chưa chốt giới hạn đó. **Đã đưa vào bản nháp, chưa chốt**: đường dẫn, `401`, `404` và `If-Range` theo `Last-Modified`. **Đã chốt** (người dùng, 29/12/2026, Q19 Phase 6): có giới hạn lượt tải cùng lúc, quá thì bảo thử lại sau; con số ở LLD nâng cấp Agent. **Đã chốt** (tự duyệt, 30/12/2026, [06.20 mục 4.3](20-update-service.md#43-agent-kiểm-gói-thế-nào)): giữ đường dẫn, `401`, `404` và `If-Range` theo `Last-Modified`; không cần `ETag`, vì tệp của một phiên bản không bao giờ đổi và giờ sửa của tệp đặt bằng giờ phát hành. **Đã chốt** (tự duyệt, 30/12/2026, [06.21 mục 11](21-nang-cap-agent.md#11-giới-hạn-lượt-tải-của-gateway)): tối đa 32 lượt tải cùng lúc trên một Gateway; ticket 11 của Phase 6 đo lại bằng `lab-load`. | 04.3 mục 9.5 bước 7; mục "Một cổng cho đăng ký, phiên và tải gói" | Backend, nhóm agent | Trước Phase 6 (gói cập nhật thật) |
| 12 | **Phần restart agent chưa kiểm được ở Phase 0.** (a) Agent gửi `last_seen_ack` đã lưu trong `Hello`, nhưng Gateway Phase 0 chưa đối chiếu mốc agent báo (mục "Mở phiên và đối chiếu mốc"), nên gửi sai vẫn không lộ. (b) "Server nhận mỗi bản ghi một lần" Phase 0 chỉ suy ra từ mốc đã nhận, vì chưa ghi bản ghi vào Redpanda. (c) Chưa có ca agent chia lại lô cho phần đã gửi mà chưa có `Ack`, vì Phase 0 chưa giữ chỗ (`pending_*`). **Đã đưa vào bản nháp, chưa chốt:** thêm các test này khi có đối chiếu mốc (Phase 2) và khi có Redpanda, giữ chỗ (việc 2.1). **Đã chốt** cho lab Phase 2 (người dùng, 19/12/2026, 04.3 v0.9). Kiểm `last_seen_ack`, chia lại lô và ID logic trên bus và kho. Còn chạy thử khi triển khai. **Cuối Phase 2 (ticket 20, 20/12/2026):** Đã chạy `TestPlanLostAckResendsOnlyUnconfirmed`, `TestLostCommitReplyClosesSessionAndAgentSendsOnlyUnconfirmed`, `TestEventSinkReplayInDifferentBatchesKeepsLogicalIDs` và ca 1–2 của `make lab-events` (ticket 14, 20). Phần chạy với EDR Agent thật chuyển sang lúc tích hợp Agent. | Ticket 09 của Phase 0; mục "Trình tự ghi lô" | Backend | Việc 2.1 và Phase 2 |
| 13 | **Fingerprint của phần tử.** **Đã đưa vào bản nháp, chưa chốt** cách ghép phiên bản big-endian và byte protobuf gốc. Kiểm fixture khi chia lại lô và khôi phục. **Cuối Phase 2 (ticket 20, 20/12/2026):** Đã triển khai theo bản nháp (`uplinkcontract.Fingerprint`, fixture `TestKT05ElementFingerprints`) và kiểm khi chia lại lô, gửi lại sau khôi phục (`make lab-events` ca 1 và 6). Vẫn chờ Techlead chốt. | Mục “Trình tự ghi lô”, bước 1 | Techlead, backend | Trước việc 2.1 |
| 14 | **Phân loại agent.status.** **Đã đưa vào bản nháp, chưa chốt** tên và giá trị hai header, schema Status và fixture tương thích Phase 1. Ticket 16 (20/12/2026) đưa vào mã lab hai header, `StatusBatchV1`, `AgentStatus` và bộ đếm theo mã lỗi; vẫn chờ Techlead và đội Agent chốt. **Cuối Phase 2 (ticket 20, 20/12/2026):** Mã lab chạy qua `make lab-events`, `make lab-console` và `make lab-upgrade`. Vẫn chờ Techlead và đội Agent chốt. | Mục “Protobuf: trạng thái kết nối Agent” | Techlead, backend | Trước việc 2.4 |
| 15 | **Hợp đồng và cơ chế Phase 2 chưa có trong proto.** **Đã đưa vào bản nháp, chưa chốt** các thay đổi ở mục “Thay đổi hợp đồng Phase 2 chờ duyệt”: `QUEUE_EPOCH_RETIRED`, mở rộng `OpenSession`, `ReserveUplink`, `CommitUplink`, `DeclareGap`, `GetUplinkHolds`. Cũng chưa chốt lệnh phục hồi và cận chặn theo kho. **Đã chốt** (người dùng, 19/12/2026, sau review lần 3): khôi phục trong lab là bảo trì có kế hoạch; cờ bảo trì ngoài PostgreSQL, phát hiện restore tự động, chụp bằng chứng và cách ly phần thiếu bằng chứng để Phase 7. Thêm vào `proto/`, chạy `make proto-generate` và cập nhật khối proto ở đây trong cùng PR với mã 2.1. **Đã đưa vào bản nháp, chưa chốt** (ticket 03 của Phase 2, 20/12/2026): `QUEUE_EPOCH_RETIRED` đã vào `proto/` và khối proto, là `CloseReason` 8 ở đây và `OpenSessionErrorReason` 4 ở 06.11. **Đã đưa vào bản nháp, chưa chốt** (ticket 09): RPC `GetUplinkHolds` có hợp đồng tại 06.11 và đã dùng trên đường đọc kho. **Đã đưa vào bản nháp, chưa chốt** (ticket 15): RPC `DeclareGap` có hợp đồng tại 06.11; Gateway gọi khi nhận `GapNotice`. **Đã đưa vào bản nháp, chưa chốt** (ticket 13, 20/12/2026): lệnh phục hồi `receive-hold restore\|reconcile`, role `agent_management_restore`, cận chặn theo ba kho và lý do `UPLINK_ERROR_REASON_RECEIVE_HELD`, theo dòng “Thay đổi 20/12/2026” của ticket 13. **Cuối Phase 2 (ticket 20, 20/12/2026):** Mọi thay đổi ở mục “Thay đổi hợp đồng Phase 2 chờ duyệt” đã triển khai theo bản nháp và qua nghiệm thu 2A, 2B (ticket 14, 20). Vẫn chờ chốt tên trường và số enum trước khi phát proto cho đội Agent. **Đã chốt** (người dùng, 20/12/2026): thay khoảng chặn mọi epoch bằng khoảng theo epoch khi kho đọc lại được làm ở Phase 2 (`receive-hold reconcile`, mục Q50 bước 1), không dời sang Phase 7. **Đã đưa vào bản nháp, chưa chốt** (ticket 04, 20/12/2026): hai giới hạn lô đo trên trường `payload`, thứ tự kiểm trước `INVALID_BATCH`, simulator từ chối bản ghi đơn quá 256 KiB, cách dừng luồng sau `SEQ_CONFLICT` (dòng thay đổi của ticket 04 và mục (6) của dòng lượt sửa cuối). **Đã đưa vào bản nháp, chưa chốt** (ticket 17, 20/12/2026): tag TELEMETRY 11–16 và `AlertBatchV1` cho Agent sản phẩm; chờ hợp đồng với đội EDR Agent (việc mở 4). | Mục “Thay đổi hợp đồng Phase 2 chờ duyệt” và “Mất dữ liệu giữ chỗ sau khôi phục” · [ADR 0011](../adr/0011-chan-nhan-va-doc-sau-khoi-phuc.md) | Techlead, backend | Trước việc 2.1 |
| 16 | **EDR Agent và hàng đợi đã nghỉ.** 04.2 chưa định nghĩa `queue_epoch`. Hỏi đội Agent: Agent có thể quay lại hàng đợi cũ không (khôi phục ảnh đĩa, snapshot VM, sao chép thư mục dữ liệu), phát hiện bằng cách nào, và bản ghi phát sinh sau khi khôi phục được chuyển sang hàng đợi mới hay bị bỏ. Server từ chối hàng đợi đã nghỉ theo quyết định ngày 19/12/2026. Hỏi thêm ca khôi phục ảnh đĩa trong cùng hàng đợi: bộ đếm số của Agent lùi về 30 trong khi server có mốc 50, số 31–50 mới bị cấp lại rồi bị xoá sau `HelloResult`. **Cuối Phase 2 (ticket 20, 20/12/2026):** Chưa có trả lời của đội Agent; chuyển sang lúc tích hợp EDR Agent thật (spec Phase 2, Out of Scope). | Mục “Mở phiên và đối chiếu mốc” · 04.2, mục 11 | Techlead, nhóm agent | Trước khi tích hợp agent thật |
| 17 | **Giới hạn số khoảng chặn trong một lượt đọc.** `GetUplinkHolds` trả toàn bộ phạm vi chặn cho mỗi lượt đọc sự kiện, và Event Search gửi các khoảng làm tham số truy vấn ClickHouse. **Đề xuất của người viết, chưa chốt:** tối đa 1024 khoảng (`MaxUplinkHolds` trong `internal/contract/agentmanagementcontract`), để ảnh chụp nằm dưới giới hạn thông điệp gRPC và dưới kích thước trường multipart ClickHouse 26.3 nhận. Vượt giới hạn thì cả lượt đọc trả 503, vì cắt ảnh chụp làm lộ dữ liệu lẽ ra phải ẩn. Mỗi Agent không đọc được kho tạo 3 khoảng mọi epoch, nên hơn khoảng 340 Agent như vậy là mọi lượt đọc trả 503 cho tới khi đối soát thay chúng. Khi cần nhiều hơn, chuyển sang bảng tham số ngoài của ClickHouse thay vì nâng giới hạn. | Mục “Mất dữ liệu giữ chỗ sau khôi phục (Q50)” · [06.23 mục 3](23-danh-tinh-va-quan-tri.md) | Techlead, backend | Trước Phase 7 |
