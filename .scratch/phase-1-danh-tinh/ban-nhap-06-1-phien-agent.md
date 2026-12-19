# Bổ sung 06.1 · Phiên Agent Phase 1

**HLD cha** [04.3 v0.8, mục 7, 9.2–9.3, 9.7, 10.2, 11.2–11.3, 12 và 18](../../docs/03-kien-truc-backend-ban-01-04.html)

**Căn cứ** [Spec Phase 1, việc 1.4–1.5](spec.md) · [Ticket 04](issues/04-lld-06-1-phien-agent.md) · [Đề xuất sửa 04.3](de-xuat-thay-doi-04-3.md) · [Bản nháp bổ sung 06.11](ban-nhap-06-11-dang-ky-agent.md)

**Trạng thái** Đã chốt cho triển khai backend và Agent giả lập Phase 1 (người dùng, 19/12/2026). Đây là phần bổ sung áp dụng cho [06.1](../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md). Hợp đồng dùng chung và hành vi của EDR Agent Windows chờ đội Agent và Techlead đối chiếu.

**Thay đổi 19/12/2026** Theo Q6–Q7, Q16–Q17, Q24, Q26–Q27, Q31, Q37, Q41–Q43 của kế hoạch Phase 1. Sửa theo: các mục 1–6 của bản bổ sung này. Chưa sửa theo: 04.2 mục 7.3, 8.1, 9, 11, 16–17, 04.3 mục 9.2–9.3, 9.7, 11.2–11.3, 12.3, các bản đang dùng của 06.1, 06.11, protobuf, mã sinh và lab mTLS. [Kế hoạch Phase 1](../../docs/04-ke-hoach-trien-khai-backend-va-console.md)

**Thay đổi 19/12/2026** Theo phê duyệt của người dùng cho backend và Agent giả lập Phase 1. Sửa theo: mô hình phiên, hợp đồng bổ sung và mặc định lab trong các mục 1–6, liên kết từ 06.1. Chưa sửa theo: 04.2, schema dùng chung, R9 và phần ghi bền ở việc 2.1.

## 1. Mở phiên và kiểm đúng bản cài

Agent Gateway sở hữu stream mTLS đang sống và database mốc nhận của Gateway. Agent Management sở hữu Agent, chứng chỉ, phiên hiện hành và tình trạng Máy. Một bản cài có thể có hai stream trong lúc thay phiên, nhưng tại một thời điểm chỉ có một phiên được Agent Management công nhận. `OpenSession` áp dụng cùng một phép kiểm dù KT-05 chưa từng mở phiên, đang online, đang offline hay đã mất liên lạc lâu.

| Dữ liệu | Nguồn và cách dùng |
| --- | --- |
| `agent_id`, `certificate_serial_hex` | Gateway trích Agent ID từ URI định danh Agent và sê-ri dạng hex thường của cùng chứng chỉ lá trong chuỗi mTLS đã xác thực bằng Agent CA. Metadata và `Hello` không có quyền cấp Agent ID, sê-ri hay nhóm. |
| `gateway_instance_id` | Gateway điền từ định danh duy nhất của tiến trình đang giữ stream, đổi khi khởi động lại. Agent Management kiểm danh tính dịch vụ Agent Gateway từ chứng chỉ Internal CA và lưu cả định danh dịch vụ lẫn ID tiến trình cùng phiên. Nếu hai tiến trình lab dùng cùng chứng chỉ dịch vụ, chúng thuộc cùng miền tin cậy. |
| `install_id`, `machine_guid` | Gateway chuyển từ `Hello`. Agent Management so với hồ sơ cấp phát sau chuẩn hoá như lúc đăng ký. `install_id` là UUID lưu từ khi cài. Dạng GUID, nguồn và vòng đời trên Windows cần đội Agent đối chiếu. |
| `agent_version`, `supports_uninstall_secret` | Gateway chuyển từ `Hello`. Phiên bản dùng để hiển thị; khả năng nhận bí mật được khai báo riêng. Cả hai chỉ được ghi nhận sau khi xác thực bản cài. |
| `queue_epoch`, `last_seen_ack`, phiên bản policy/nội dung, mốc lệnh | Từ `Hello`. Phase 1 giữ kiểm `queue_epoch` 16 byte và mốc theo luồng tại Gateway. Các trường policy, nội dung và lệnh giữ theo hợp đồng 06.1. |
| `hello_observed_at_unix_ms` | Giờ UTC Gateway nhận `Hello` hợp lệ, ghi trước khi gọi `OpenSession`. Agent Management dùng làm lần thấy đầu của phiên. |

1. Sau TLS, Gateway nhận `Hello` đầu stream trong hạn chờ, kiểm hình dạng và giới hạn. `install_id` sai cú pháp, `queue_epoch` sai độ dài hoặc frame đầu sai loại nhận `PROTOCOL_ERROR`. `machine_guid` trống được chuyển để Agent Management quyết định theo hồ sơ. Không gán lại nhận dạng của một phiên từ frame thứ hai.
2. Qua mTLS nội bộ, Agent Management tuần tự hoá trên Agent ID. Kiểm chứng chỉ đúng Agent và đúng sê-ri trong hồ sơ cấp phát, còn hạn, chưa thu hồi, và Agent còn hiện hành (`active` hoặc `lost`). Các giao dịch thu hồi, thay thế và mở phiên phải tranh chấp cùng khoá Agent để kết quả phản ánh thứ tự commit. Chứng chỉ đã hết hạn hoặc sai CA tại bắt tay bị TLS từ chối. Chứng chỉ còn hạn đã thu hồi nhận `CERT_REVOKED`, kể cả khi Gateway chưa làm mới danh sách.
3. Nếu `install_id` sai giá trị hoặc `machine_guid` khác hồ sơ, gồm trường hợp bỏ trống GUID đã có trong hồ sơ, trả `DUPLICATE_SESSION`. Lưu bền một lần phát sinh cảnh báo nghi nhân bản theo ADR 0005 trước khi báo kết quả. Khi Redpanda gián đoạn, phát lại `alert` với cùng ID lần phát sinh. Nếu ghi bằng chứng bền thất bại, trả lỗi tạm thời và vẫn từ chối mở phiên. Phiên cũ, trạng thái và quyền nhận bí mật giữ nguyên. Phép kiểm coi hai bản sao cùng khoá riêng, chứng chỉ và toàn bộ định danh là cùng một bản cài. [ADR 0005](../../docs/adr/0005-outbox-cho-canh-bao-quan-tri-va-dang-ky.md)
4. Ngoại lệ Q43 chỉ cho hồ sơ tồn tại trước nâng cấp, đã được migration đánh dấu thiếu GUID. Vẫn phải khớp Agent, chứng chỉ, sê-ri, vòng đời và `install_id`. `Hello` chỉ là thông tin để xác minh. Console hiện “Thiếu thông tin định danh Máy”; bổ sung GUID cần Administrator xác minh theo 06.11. Các hồ sơ cũ trùng GUID giữ nguyên danh tính và được đánh dấu cần kiểm tra. Enroll mới bắt buộc có GUID theo 06.11.
5. Với bản cài hợp lệ, tạo `session_id` mới, gắn với Agent, chứng chỉ đã xác thực và Gateway sở hữu. Trong cùng giao dịch đặt phiên mới hiện hành, lưu giờ mở theo đồng hồ Agent Management, ghi lần thấy đầu, đưa vòng đời về đang hoạt động và đánh dấu phiên cũ đã bị thay. Trả `session_id` và nhóm đã lưu sau commit. Kết quả `OpenSession` có nghĩa là Agent Management đã chấp nhận phiên, kể cả khi Agent chưa nhận `HelloResult`.
6. Ngay khi có ID phiên, Gateway đăng ký kết thúc theo đúng cặp Agent và phiên, theo dõi thu hồi và lưu stream theo cặp đó. Gateway so phiên tại Agent Management trước khi gửi phản hồi mở, để một phản hồi `OpenSession` về chậm của A có thể bị chặn nếu B đã thay A. Gateway đọc mốc theo `(agent_id, queue_epoch, stream)`, rồi gửi `HelloResult` đầu tiên với giờ server, chu kỳ heartbeat và mốc từng luồng. Sau đó Agent gửi từ mốc của luồng `+ 1`. Nếu đọc mốc, đối chiếu khởi tạo hoặc gửi `HelloResult` hỏng, Gateway dọn đúng stream, báo ngắt của chính phiên đã mở và trả lỗi phù hợp khi đường truyền còn dùng được.

Nếu `OpenSession` đã commit nhưng phản hồi mất, Gateway chưa biết ID nên không báo ngắt bằng suy đoán. Phiên thiếu quan sát tiếp theo sẽ offline theo ngưỡng im lặng. Lần nối lại hợp lệ mở phiên mới với cùng danh tính và mốc. Cách dọn này cũng áp dụng khi tiến trình Gateway chết. [06.1, “Mở phiên và đối chiếu mốc”](../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) · [Gateway Phase 0](../../internal/agentgateway/session.go) · [Agent Management Phase 0](../../internal/agentmanagement/session.go)

| Khi đóng | Kết quả trong lab và hành vi Agent |
| --- | --- |
| Chứng chỉ thiếu danh tính Agent đã xác thực, sai CA hoặc hết hạn | Lỗi TLS hoặc `UNAUTHENTICATED` ở đầu `Connect`. Sửa danh tính hoặc cấu hình trước khi thử lại. |
| Chứng chỉ bị thu hồi, hoặc Agent đã kết thúc vòng đời / hồ sơ chứng chỉ không khớp | `CERT_REVOKED` ưu tiên khi chứng chỉ khớp đã thu hồi, còn lại `UNENROLLED` khi từ chối vì hồ sơ hoặc vòng đời. Agent xử lý theo luồng huỷ đăng ký của 04.3 mục 9.7. |
| Bản cài khác dùng chứng chỉ hợp lệ, hoặc phiên của cùng bản cài đã bị phiên mới thay | `DUPLICATE_SESSION` cho kết nối mới sai định danh. `REPLACED` cho stream cũ đã bị thay. Cả hai dừng vòng nối lại tự động của stream đó. |
| Lỗi dịch vụ khi mở, đọc mốc hoặc đối chiếu lần đầu; Gateway dừng có kế hoạch | `SERVER_UNAVAILABLE` hoặc `SERVER_SHUTDOWN` khi còn gửi được. Giữ hàng đợi, nối lại theo backoff có jitter và sớm nhất sau `retry_after_ms`. |
| Im lặng tới ngưỡng, mất truyền tải hoặc Agent tự đóng | Giữ `DEADLINE_EXCEEDED` của lab khi Gateway chủ động kết thúc do im lặng; lỗi vận chuyển/EOF khi không còn đường gửi frame. Agent giữ mốc và áp dụng nối lại theo lỗi tạm thời khi còn cần duy trì kết nối. |
| Hello sai giao thức, hoặc `queue_epoch` đã đổi trong Phase 1 | `PROTOCOL_ERROR`. Giữ hàng đợi để đối soát. Quy tắc khôi phục khi đổi epoch thuộc Phase 2. |

Các tên ngắn tương ứng `CLOSE_REASON_*` đã có trong `uplink.proto`. Cho nghi nhân bản, Agent Management dùng `PERMISSION_DENIED` kèm `google.rpc.ErrorInfo` của domain `agentmanagement.edr`, lý do `DUPLICATE_SESSION`. Gateway ánh xạ riêng mã này. Lỗi nội bộ hoặc hết hạn RPC khi mở dẫn tới `SERVER_UNAVAILABLE`. [Hợp đồng lỗi hiện hành](../../internal/contract/agentmanagementcontract/agentmanagementcontract.go)

## 2. Thông báo và đối soát phiên

1. Agent Management commit phiên B và đánh dấu A đã bị thay rồi mới phát thông báo `agent.downlink`. Thu hồi cũng commit trước khi phát. Payload chỉ gồm `agent_id` và loại `SESSION_REPLACED` hoặc `CERTIFICATE_REVOKED` của Phase 1. Các loại của policy, lệnh và gói theo 04.3 mục 12.3. Dùng `agent_id` làm khoá bản tin và mỗi tiến trình Gateway dùng một consumer group riêng để cùng nhận thông báo; tin khởi động từ vị trí mới nhất. Cùng khoá giúp đọc theo thứ tự ghi trong partition, nhưng quyết định hiệu lực theo thứ tự commit tại Agent Management. Phát chậm, đổi thứ tự, trùng và mất tin đều có thể xảy ra.
2. Khi có tin liên quan đến phiên, Gateway chụp `(agent_id, session_id)` và tham chiếu stream tương ứng đang giữ. Gọi `CheckSessions` với cặp vừa chụp qua mTLS nội bộ. Nếu đang giữ nhiều stream chuyển tiếp của Agent thì kiểm từng cặp. Bản không giữ phiên bỏ qua việc kiểm stream. Tin thu hồi còn kích hoạt làm mới danh sách sê-ri theo 06.11, kể cả ở Gateway không giữ phiên, để chặn tải gói và theo dõi thu hồi đang mở.
3. Agent Management đọc dữ liệu đã commit trên PostgreSQL, đối chiếu từng cặp với phiên hiện hành, Gateway sở hữu, chứng chỉ và vòng đời. Kết quả `CURRENT` giữ phiên kể cả khi trạng thái hiển thị đang offline do im lặng. Các kết quả đã xác nhận gồm `REPLACED`, `CERT_REVOKED`, `UNENROLLED` và `CLOSED`. Nếu đã có lý do phiên bị thay, giữ lý do đó kể cả khi phiên kế tiếp đã ngắt. Nếu chứng chỉ của cặp đã bị thu hồi, trả `CERT_REVOKED`. `CLOSED` bao gồm phiên đã kết thúc do ngắt hoặc cặp không tồn tại theo dữ liệu đã commit. Cặp thuộc Gateway khác trả lỗi quyền. Lưu đủ thông tin phiên kết thúc để còn trả đúng lý do cho các stream có thể đang chạy. Thời gian giữ hồ sơ này cần Techlead chốt.
4. Khi áp dụng kết quả, Gateway so lại đúng cặp và đúng tham chiếu stream trước khi dừng. Luồng ghi stream gửi một `SessionClosed` nếu còn gửi được, rồi đóng. `CLOSED` dùng `SERVER_UNAVAILABLE` để nối lại khi stream đó còn chạy và còn cần duy trì kết nối. Nếu lệnh kiểm A trả sau khi Gateway giữ B, chỉ A có thể bị đóng. Phát lại tin thay A khi chỉ còn B sẽ hỏi về B và nhận `CURRENT`.
5. Mỗi 60 giây chụp các cặp còn giữ và chia lô hữu hạn. Đề xuất tối đa 256 cặp mỗi RPC, cùng RPC cho kiểm một cặp theo thông báo. Gateway đối chiếu kết quả theo cặp, độc lập với thứ tự trong đáp ứng. Bỏ qua phản hồi đã quá hạn. Khi timeout, mất mạng, lỗi quyền, RPC lỗi, thiếu kết quả, trùng cặp, cặp dư hay giá trị enum lạ, coi lô đó chưa đối chiếu được. Giữ stream đang chạy, ghi metric/log đã loại dữ liệu nhạy cảm, tiếp tục chu kỳ 60 giây và thử lại có backoff với hạn RPC hữu hạn. Lô khác vẫn kiểm độc lập. Lần thành công kế tiếp đóng đúng cặp đã hết hiệu lực. Kiểm khởi tạo ở mục 1 có thể trả `SERVER_UNAVAILABLE` trước `HelloResult` nếu chưa xác minh được phiên.

Danh sách thu hồi đã nạp vẫn chặn stream với bằng chứng sê-ri cụ thể. `agent.downlink` chỉ là tín hiệu yêu cầu kiểm, không phải lệnh đóng. Nếu Agent Management gián đoạn, stream cũ có thể tồn tại lâu hơn một chu kỳ. Kiểm phiên hiện hành trong cùng giao dịch giữ chỗ và xác nhận mỗi lô thuộc việc 2.1. [04.3, mục 9.3 và 12.3](../../docs/03-kien-truc-backend-ban-01-04.html) · [Ticket 22](issues/22-thay-phien-giua-hai-agent-gateway.md)

## 3. Tình trạng kết nối và vòng đời

- `HelloResult` báo chu kỳ heartbeat mặc định 60 giây. Agent gửi `Heartbeat` khi không có dữ liệu; Gateway ghi giờ UTC nhận frame uplink hợp lệ gần nhất của phiên. `Hello`, heartbeat và frame dữ liệu hợp lệ được tính là lần thấy. Frame sai bị từ chối, PING của HTTP/2 và thời điểm Gateway xuất bản không làm mới lần thấy. Gateway mặc định kết thúc kết nối sau 180 giây im lặng. Bộ đếm chờ tại Gateway dùng đồng hồ đơn điệu. Đồng hồ UTC của Gateway và Agent Management cần đồng bộ để so thời điểm giữa tiến trình.
- `agent.status` mang `CONNECTED` khi `OpenSession` thành công, `DISCONNECTED` khi Gateway dọn stream kể cả lỗi khởi tạo, và `OBSERVATIONS` là bản gộp các phiên còn đang giữ mỗi 60 giây. Nối/ngắt có đúng một mục, bản gộp có nhiều mục và có thể chia theo giới hạn kích thước bus. Mỗi mục mang `agent_id`, `session_id` và `observed_at_unix_ms` của frame hợp lệ gần nhất. Gateway chụp bản gộp từ giờ quan sát đã lưu, không lấy giờ gửi để thay. Đề xuất dùng ID bản Gateway làm khoá bản tin khi cần giữ thứ tự xuất bản của cùng tiến trình. Agent Management phải chịu được tin chậm, thiếu và phát lại. Nếu báo ngắt không tới được, dùng ngưỡng im lặng.
- Agent Management dùng cùng bộ tính cho danh sách, bộ lọc và chi tiết Máy. Mọi cập nhật `agent.status` kiểm đúng cặp hiện hành, Gateway sở hữu và chứng chỉ còn hiệu lực trong cùng giao dịch cập nhật trạng thái. Nối/bản gộp cập nhật `last_seen` chỉ bằng giờ quan sát mới hơn. Bỏ quan sát thiếu, sai hoặc ở tương lai so với giờ Agent Management, ghi số liệu lệch giờ. Khi ngắt đúng cặp và nguồn, ghi kết thúc phiên và trạng thái offline ngay lúc xử lý; có thể cập nhật `last_seen` bằng giờ quan sát hợp lệ mới hơn trong tin ngắt. `DISCONNECTED` vẫn thắng khi đến trước tin nối hoặc bản gộp, hoặc khi giờ quan sát của nó bằng hay cũ hơn lần thấy cuối. Sau khi kết thúc, tin sau về cặp đó không có hiệu lực.

| Dữ kiện ở Agent Management | Kết nối hiển thị | Vòng đời và thời điểm |
| --- | --- | --- |
| Đăng ký xong và chưa chấp nhận phiên nào | Chờ phiên đầu tiên | Bản cài hiện hành, chưa có lần thấy cuối hay giờ mở phiên. |
| Chấp nhận phiên hiện hành | Online | Đang hoạt động. Lưu giờ mở phiên và lần thấy đầu. |
| Nhận ngắt hợp lệ của cặp hiện hành | Offline | Đang hoạt động. Đóng cặp, dùng giờ xử lý ngắt làm mốc offline nếu trước đó vẫn online. |
| Đủ 180 giây kể từ lần thấy cuối | Offline | Đang hoạt động. `offline_since` là `last_seen + 180 giây`. Giữ cặp hiện hành để có thể nhận quan sát đến muộn. |
| Offline quá ngưỡng cấu hình, mặc định 30 ngày từ `offline_since` | Offline | Mất liên lạc lâu. Phiên hợp lệ mới đưa Agent về đang hoạt động và online. |
| Thu hồi chứng chỉ của phiên hiện hành | Offline nếu bản cài vẫn thuộc danh sách | Phiên hết hiệu lực ngay tại Agent Management. Thu hồi chứng chỉ và kết thúc vòng đời bản cài là hai dữ kiện riêng. |
| Agent đã thay thế, đã gỡ hoặc đã huỷ đăng ký | Chỉ hiển thị trong lịch sử bản cài | Giữ vòng đời kết thúc và lần thấy cuối phục vụ đối chiếu. |

Chỉ `OBSERVATIONS` của phiên hiện hành còn hiệu lực mới phục hồi online sau im lặng. Lần quan sát phải mới hơn `last_seen` và tuổi phải dưới 180 giây theo giờ Agent Management. Ví dụ, KT-05 được thấy `09:00:00`, offline lúc `09:03:00`, rồi bản gộp đến lúc `09:03:10` với `observed_at = 09:02:50`. Nếu cặp vẫn còn hiệu lực và chưa nhận ngắt, KT-05 online lại và hiển thị `09:02:50`. Lặp với cặp đã ngắt, đã bị thay, bị thu hồi, quan sát bằng/cũ hơn `last_seen` hoặc tuổi đúng 180 giây thì giữ offline. Nối thành phiên mới có hiệu lực qua `OpenSession` dù tin `CONNECTED` của phiên cũ chưa tới. Phiên người dùng trên Web Console độc lập với phiên này. [Ticket 20](issues/20-hien-thi-may-online-va-offline.md) · [Ticket 21](issues/21-mat-lien-lac-va-ban-tin-den-muon.md)

## 4. Chuyển bí mật mã gỡ trong phiên có hỗ trợ

1. `Enroll` và phản hồi cấp phát lưu bền luôn để trống `uninstall_secret` số 4. Agent Management sở hữu bí mật ngẫu nhiên 32 byte, riêng từng Agent, mã hoá khi lưu và có phiên bản bí mật. Agent Management lưu bền phiên bản đang cấp, khả năng đã được ghi nhận, xác nhận lưu và báo mất. Phiên bản bí mật đi cùng xác nhận, độc lập với phiên bản khoá mã hoá khi lưu (`uninstall_secret_key_version` trong 06.11). Hồ sơ Phase 0 có cột bí mật trống được cấp bổ sung có kiểm toán trong phiên hợp lệ đầu tiên hỗ trợ, giữ Agent ID và lượt token. [Bản nháp bổ sung 06.11](ban-nhap-06-11-dang-ky-agent.md) · [ADR 0006](../../docs/adr/0006-cap-bi-mat-ma-go-qua-mtls.md)
2. Agent khai `Hello.supports_uninstall_secret`. Gateway chỉ gọi `GetUninstallSecret` sau khi phiên mTLS đã được mở và mốc nhận đã đọc được. Agent Management kiểm lại đúng cặp hiện hành, Gateway sở hữu đã xác thực, chứng chỉ, khả năng đã khai của phiên và trạng thái cấp phát trong cùng giao dịch. Chỉ trả byte bí mật sau khi kiểm toán cấp phát/gửi thành công. Tất cả lỗi kiểm toán hoặc lỗi truy xuất đều giữ kín giá trị. Giá trị đi qua RPC nội bộ mTLS và chính stream mTLS đã mở, không qua bus, log, trace, kiểm toán, API quản trị hoặc Web Console. Gateway giữ dữ liệu chỉ để gửi trên đúng stream vừa hỏi và bỏ dữ liệu khi stream bị huỷ hay đã bị thay khi chuẩn bị gửi.
3. Gateway gửi `HelloResult` trước. Khi hai bên hỗ trợ, trường `uninstall_secret_session` cho biết `PENDING`, `ACKNOWLEDGED`, `LOST` hoặc `DEFERRED`. `PENDING` có phiên bản và được theo ngay bởi một `UninstallSecretOffer` mang đúng phiên bản và 32 byte. `ACKNOWLEDGED` có phiên bản đã xác nhận và `LOST` có phiên bản đã báo mất; cả hai không kèm nội dung bí mật. `DEFERRED` báo lỗi tạm ở đường cấp, gồm lỗi kiểm toán, cho phép telemetry chạy và thử lại khi mở phiên hợp lệ tiếp theo. Nếu nhận được lỗi có căn cứ rằng phiên đã hết hiệu lực, Gateway đóng đúng stream theo mục 2. Luồng ghi của Gateway tuần tự hoá `HelloResult`, offer và phản hồi uplink.
4. Agent có hỗ trợ kiểm phiên bản và độ dài, ghi bí mật vào vùng được Self Defense bảo vệ cùng phiên bản, rồi mới gửi `UninstallSecretReport` loại `STORED`. Nếu đã lưu đúng bí mật cùng phiên bản, Agent xác nhận lại mà không ghi đè. Cùng phiên bản nhưng khác byte là lỗi cần điều tra; Agent giữ bản đã lưu và không xác nhận. Báo cáo chỉ mang phiên bản, Gateway gắn cặp lấy từ stream và gọi `ReportUninstallSecret`. Agent Management khoá và kiểm lại phiên, danh tính Gateway sở hữu, khả năng, chứng chỉ và phiên bản trước khi cập nhật. Xác nhận lặp cùng phiên bản là thành công lặp. Khi tới từ phiên đã bị thay, hay mang phiên bản cũ, báo cáo không đổi trạng thái. `Ack` telemetry vẫn chỉ xác nhận mốc của luồng.
5. Mất stream trước lúc lưu hoặc sau lúc lưu mà server chưa commit xác nhận thì phiên có hỗ trợ tiếp theo nhận lại **cùng bí mật, cùng phiên bản**. Nếu server commit rồi mất phản hồi gọi nội bộ, lần đọc kế tiếp trả `ACKNOWLEDGED`. Có thể thử lại báo cáo đúng cặp khi lỗi tạm còn trong hạn. Nếu `HelloResult` báo `ACKNOWLEDGED` mà Agent xác định vùng lưu đã mất đúng phiên bản, Agent gửi `LOST`. Lỗi đọc tạm thời không được báo thành mất. Agent Management chỉ chuyển `ACKNOWLEDGED` sang `LOST` với phiên bản và phiên hợp lệ. Báo cáo lặp không đổi kết quả, `STORED` đến sau không xoá trạng thái `LOST`. Console hiện “Cần xử lý”; cấp lại có kiểm toán thuộc việc 4.3.
6. Agent Phase 0 không khai khả năng. Server giữ chuỗi `Hello` → `HelloResult` → lô → `Ack`/`Reject`, không phát offer hoặc trường thương lượng cho Agent đó, để trình nhận Phase 0 chỉ hiểu các frame cũ vẫn chạy. Agent mới chỉ gửi báo cáo riêng khi nhận `uninstall_secret_session` hợp lệ từ server đã thương lượng. Khi server cũ bỏ qua cờ mới và không gửi metadata này, Agent mới vẫn dùng luồng cũ. Trên Console, phân biệt bản cài chưa từng hỗ trợ, đang chờ xác nhận, đã lưu và cần xử lý. Một lần nối bằng bản cũ không xoá xác nhận hay trạng thái mất đã ghi của Agent.

## 5. Mẫu hợp đồng bổ sung

Tên và số dưới đây là đề xuất cho lab. Giữ số, kiểu và ngữ nghĩa trường cũ, gồm `EnrollResponse` số 4 và dải `reserved 10 to 19` của hai frame. Các bảng và khối protobuf cùng mô tả phần thêm vào proto hiện hành. Schema dùng chung với EDR Agent do Techlead quản lý. [Uplink](../../proto/edr/lab/uplink/v1/uplink.proto) · [Nội bộ](../../proto/edr/internal/agentmanagement/v1/agent_management.proto) · [ADR 0003](../../docs/adr/0003-hop-dong-lab-trong-buf-module-rieng.md)

| Thông điệp `edr.lab.uplink.v1` | Khai báo thêm | Ý nghĩa |
| --- | --- | --- |
| `Hello` | `bool supports_uninstall_secret = 9;` | Cờ do Agent gửi, mặc định `false` giữ luồng cũ. |
| `HelloResult` | `UninstallSecretSession uninstall_secret_session = 4;` | Server trả khi cả hai hỗ trợ, đánh dấu có hay chưa có offer sau Hello. |
| `AgentFrame.body` | `UninstallSecretReport uninstall_secret_report = 5;` | Báo đã lưu hoặc báo mất của chính Agent trong stream. |
| `GatewayFrame.body` | `UninstallSecretOffer uninstall_secret_offer = 5;` | Offer chỉ cho Agent đã thương lượng. |

```proto
// Trạng thái cấp bí mật của phiên đã thương lượng trong HelloResult.
enum UninstallSecretState {
  UNINSTALL_SECRET_STATE_UNSPECIFIED = 0; // Mặc định, không gửi trong phiên đã thương lượng.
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
```

| Thành phần `edr.internal.agentmanagement.v1` | Khai báo thêm | Ý nghĩa |
| --- | --- | --- |
| `OpenSessionRequest` | `string install_id = 4;` | UUID do Agent lưu từ khi cài. |
| `OpenSessionRequest` | `string machine_guid = 5;` | GUID Máy do `Hello` khai. Bỏ trống chỉ chấp nhận theo Q43. |
| `OpenSessionRequest` | `string agent_version = 6;` | Phiên bản Agent đang chạy, từ `Hello`. |
| `OpenSessionRequest` | `bool supports_uninstall_secret = 7;` | Khả năng đã khai trong `Hello` của chính stream. |
| `OpenSessionRequest` | `int64 hello_observed_at_unix_ms = 8;` | Giờ Gateway nhận `Hello` hợp lệ. |
| `OpenSessionErrorReason` | `OPEN_SESSION_ERROR_REASON_DUPLICATE_SESSION = 3;` | Agent có chứng chỉ hợp lệ nhưng không khớp thông tin bản cài. |
| `AgentManagementService` | `rpc CheckSessions(CheckSessionsRequest) returns (CheckSessionsResponse);` | Đối soát phiên khi mở, nhận thông báo và mỗi 60 giây. Lỗi RPC nghĩa là chưa đối chiếu. |
| `AgentManagementService` | `rpc GetUninstallSecret(GetUninstallSecretRequest) returns (GetUninstallSecretResponse);` | Lấy metadata và bí mật có điều kiện sau khi đã mở phiên. Lỗi quyền hoặc lỗi tạm không có dữ liệu bí mật. |
| `AgentManagementService` | `rpc ReportUninstallSecret(ReportUninstallSecretRequest) returns (ReportUninstallSecretResponse);` | Lưu báo cáo hợp lệ hoặc xác nhận thành công lặp. Phiên sai, phiên bản sai hay lỗi ghi trả lỗi. |

Các RPC trên nhận danh tính dịch vụ từ mTLS. `gateway_instance_id` có ở `OpenSession` rồi được gửi lại khi đối chiếu/cấp bí mật. Giữ kiểu lỗi `ErrorInfo` của domain hiện hành. Dùng `UNAUTHENTICATED`/`PERMISSION_DENIED` cho lời gọi nội bộ sai danh tính/quyền, `INVALID_ARGUMENT` cho đầu vào sai dạng và `FAILED_PRECONDITION` cho báo cáo về phiên bản bí mật không còn áp dụng.

```proto
import "edr/lab/uplink/v1/uplink.proto";

// Khoá của stream đã được Agent Management chấp nhận.
message SessionRef {
  string agent_id = 1; // Agent ID Gateway lấy từ chứng chỉ lá đã xác thực.
  string session_id = 2; // ID do OpenSession cấp cho stream đó.
}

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

// Gateway xin dữ liệu bí mật cho một stream mTLS đã được chấp nhận.
message GetUninstallSecretRequest {
  string gateway_instance_id = 1; // So với tiến trình sở hữu phiên.
  SessionRef session = 2; // Cặp lấy từ ngữ cảnh stream, không lấy từ frame Agent.
}

// Chỉ dùng nội bộ qua mTLS, hạn chế quyền gọi và ghi nhận kiểm toán cấp phát.
message GetUninstallSecretResponse {
  edr.lab.uplink.v1.UninstallSecretSession session = 1; // Trạng thái và phiên bản đã lưu.
  bytes secret = 2; // 32 byte chỉ với PENDING và sau khi ghi kiểm toán thành công.
}

// Gateway chuyển báo cáo nhận trên đúng stream mTLS đã mở.
message ReportUninstallSecretRequest {
  string gateway_instance_id = 1; // So với tiến trình sở hữu phiên.
  SessionRef session = 2; // Cặp đã xác thực của stream nhận báo cáo.
  edr.lab.uplink.v1.UninstallSecretReport report = 3; // Phiên bản và kết quả Agent khai.
}

// OK chỉ khi cập nhật đã commit hoặc báo cáo đúng đã được ghi trước đó.
message ReportUninstallSecretResponse {}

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

// Nhóm bản tin kết nối trên agent.status; chưa mô tả Status của policy/gói.
enum AgentPresenceKind {
  AGENT_PRESENCE_KIND_UNSPECIFIED = 0; // Mặc định, từ chối.
  AGENT_PRESENCE_KIND_CONNECTED = 1; // Gateway nhận OpenSession thành công.
  AGENT_PRESENCE_KIND_DISCONNECTED = 2; // Gateway đã dọn đúng stream.
  AGENT_PRESENCE_KIND_OBSERVATIONS = 3; // Bản gộp quan sát phiên mỗi 60 giây.
}

// Một quan sát tại Gateway, không dùng đồng hồ của Agent.
message AgentPresenceObservation {
  SessionRef session = 1; // Cặp gắn với stream lúc ghi nhận frame.
  int64 observed_at_unix_ms = 2; // UTC lúc thấy frame hợp lệ gần nhất, giữ khi phát lại.
}

// Gateway xuất một mục cho nối/ngắt, nhiều mục cho bản gộp.
message AgentPresence {
  string gateway_instance_id = 1; // Tiến trình sở hữu stream khi quan sát.
  AgentPresenceKind kind = 2; // Consumer áp dụng quy tắc trạng thái theo loại.
  repeated AgentPresenceObservation observations = 3; // Mỗi mục mang Agent, phiên và giờ thấy.
}
```

Ràng buộc dữ liệu thiết kế gồm một con trỏ phiên hiện hành trên mỗi Agent, phiên gắn Agent/chứng chỉ/Gateway, cập nhật phiên và trạng thái tuần tự theo Agent. Consumer kiểm đúng cặp và cập nhật nguyên tử để báo ngắt của A không sửa B. Quyền phát `agent.status` chỉ dành cho Agent Gateway trong cấu hình bus. Migrations và câu SQL sẽ nằm trong các ticket triển khai sau khi LLD được duyệt.

## 6. Hai đường kết nối và ca nghiệm thu

Kịch bản TS-COM-09 dùng hai lần cài độc lập, mỗi lần có trạng thái cài đặt, danh tính và hàng đợi riêng. Lần một nối trực tiếp, lần hai chỉ được nối HTTP proxy lab. Agent gửi `CONNECT <gateway-host>:8443` tới proxy. Sau khi proxy chấp nhận đường hầm, Agent bắt tay TLS tới chính Gateway, kiểm DNS/SAN và Agent CA giống đường trực tiếp. Proxy chuyển byte đường hầm. Đăng ký dùng TLS chỉ xác thực server. gRPC `Connect` qua HTTP/2 và `GET /pkg/agent/{version}/{file}` đều cần mTLS. Các client đăng ký, gRPC phiên và tải gói áp dụng cùng chính sách proxy. Khi proxy lỗi, giữ dữ liệu và thử lại qua proxy. [06.1, “Một cổng cho đăng ký, phiên và tải gói”](../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) · [Agent giả lập, tải gói](../../internal/agentsim/package.go)

| Ca thử dự kiến | Dữ kiện cần quan sát qua interface |
| --- | --- |
| Thay phiên qua hai Gateway với PostgreSQL và Redpanda thật | B thay A trên cùng Agent ID. Mở đồng thời chỉ có một phiên hiện hành. A nhận `REPLACED`, B gửi lô được. Cả hai tiến trình dùng cùng database mốc Gateway trong ca thử. Compose mặc định vẫn một bản. |
| Tin downlink lặp, mất, lệch thứ tự; kết quả kiểm A về sau khi giữ B | Thả tin của A, hoãn đáp ứng A và phát lại tin. Giả lập timeout, lỗi RPC, lô thiếu hoặc có kết quả lạ. Đối chiếu thành công kế tiếp đóng đúng A, B vẫn giữ phiên và mốc. |
| Từ chối sai bản cài và thu hồi | Thử sai riêng từng định danh trước phiên đầu, đang online, offline và mất liên lạc lâu. Nhận `DUPLICATE_SESSION`, trạng thái giữ nguyên, có cảnh báo `alert` cùng ID khi phát lại và không có offer. Thử chứng chỉ sai CA/hết hạn ở TLS, và chứng chỉ còn hạn đã thu hồi ở `Connect` và tải gói. |
| Hồ sơ nâng cấp thiếu GUID | Agent cũ có `install_id` khớp được mở phiên. Thử thiếu hoặc sai `install_id`, chứng chỉ khác, hồ sơ mới thiếu GUID và một tập GUID cũ trùng. Kiểm ngoại lệ chỉ áp dụng cho đúng bản cài cũ có đánh dấu và `Hello` không tự bổ sung GUID. |
| Khởi tạo thất bại, dừng Gateway và tin trạng thái đảo | Lỗi đọc mốc, mất `HelloResult`, ngắt thường, ngắt đột ngột. Kiểm ngay trước và tại 180 giây theo đồng hồ điều khiển được. Thử tin ngắt A đến sau B, tin nối sau ngắt của chính A, trường hợp 09:02:50, tuổi đúng 180 giây và vòng đời mất liên lạc lâu. Đối chiếu trạng thái ở cả danh sách, chi tiết và lần tải Console kế tiếp. |
| Thương lượng và bí mật | Chạy Agent Phase 0 giữ `Ack`; nâng cấp đúng bản cài. Ngắt trước lưu, sau lưu trước báo cáo và sau commit báo cáo trước đáp ứng nội bộ. Kiểm gửi lại cùng phiên bản khi chưa xác nhận, trạng thái `ACKNOWLEDGED` khi đã commit, báo `LOST` khi mất sau xác nhận, từ chối báo cáo của A khi B thay, và lỗi kiểm toán chặn offer. |
| Trực tiếp và qua HTTP `CONNECT` | Dùng cùng kịch bản đăng ký, lên mTLS và nhận bí mật với hai danh tính thử độc lập. Proxy ghi nhận đích đường hầm. Mạng thử chặn đường thẳng ở lần qua proxy. Thử sai tên, sai CA, thiếu chứng chỉ ở `Connect` và tải gói. |
| Tải tiếp sau lỗi giữa chừng | Giữ `.part`, dùng `Range: bytes=<đã có>-` và `If-Range` là `Last-Modified` cũ. Khi `206`, chỉ nối nếu `Content-Range` bắt đầu đúng byte. Khi `200` do gói đổi, ghi lại từ đầu. Đối chiếu băm và kích thước tệp với gói lab gốc, gồm ca validator không khớp. Với `416`, chỉ chấp nhận tệp đã tải xong khi `Content-Range: bytes */N` báo tổng kích thước N bằng số byte `.part` và nội dung kiểm đúng; sai thì tải lại. |
| Nối lại từ mốc cũ | Trên hàng đợi mới, gửi 1–3 và thấy mốc 3. Tắt proxy, giữ 4–6 và xác nhận không nối thẳng. Bật proxy, mở bằng cùng chứng chỉ và `queue_epoch`, nhận mốc 3, gửi tiếp từ 4, thấy `Ack` tới 6. Thử mất `Ack` sau khi Gateway đã ghi mốc để `HelloResult` đọc mốc hiện có và tránh gửi lại phần đã xác nhận. |

Đường tải gói qua mTLS xác thực riêng bằng chứng chỉ Agent. Gateway trả `401` khi thiếu chứng chỉ, `403` khi đã thu hồi và `503` kèm `Retry-After` nếu danh sách thu hồi chưa sẵn sàng hoặc quá cũ theo 06.11. `Last-Modified` có độ phân giải giây nên dùng gói bất biến trong ca tải tiếp và tách thời điểm khi thử gói thay đổi. Gói lab dùng đối chiếu byte/băm để đo tải tiếp. Xác minh chữ ký gói thật theo 04.3 mục 9.5. [Ticket 26](issues/26-agent-qua-http-proxy.md) · [Ticket 27](issues/27-nghiem-thu-phase-1.md)

Trong Phase 1, Gateway giữ mốc nhận từ Phase 0, tính theo luồng và `queue_epoch` đã lưu. Server không tăng mốc từ `Hello.last_seen_ack`. Nếu mốc server lùi và phần thiếu vẫn còn tại Agent, gửi lại từ mốc server `+ 1`. Khi thiếu bản ghi cũ để gửi hoặc epoch đã đổi, đưa vào đối soát, giữ dữ liệu còn lại. Hợp đồng đổi epoch, ghi khoảng mất, giữ chỗ cùng phiên và chỉ `Ack` sau khi ghi bền Redpanda thuộc Phase 2, gồm việc 2.1. R9 còn thử framing sản phẩm với EDR Agent Windows, số kết nối một Gateway và tải nhiều Máy chung proxy. [Mốc nhận Phase 0](../../internal/agentgateway/cursor.go) · [04.3, mục 17 việc mở 1](../../docs/03-kien-truc-backend-ban-01-04.html)

## Việc còn mở

| Căn cứ | Quyết định lab và việc còn mở | Bên theo dõi |
| --- | --- | --- |
| 04.3 mục 18, 06.1 việc mở 4, 6, 8 | **Đã chốt** (người dùng, 19/12/2026) mô hình phiên, lý do lỗi, đường đối soát, `agent.status`, `agent.downlink` và Internal CA của lab. Còn đối chiếu số mục của 06.1 chính thức và phiên bản topic trong sản phẩm. | Techlead, backend |
| 04.2 mục 7.3, 8.1, 9, 11, 16–17; ADR 0006 | Chốt nguồn GUID Windows, chuẩn hoá `install_id`/GUID, trường và số protobuf, cách Agent đọc frame cấp bí mật, lưu bền dưới Self Defense, báo mất, tương thích cũ và xử lý mã đóng. Phần lưu bí mật và kiểm toán đối chiếu với 06.11. | Đội Agent, Techlead |
| 06.1 việc mở 10; 04.3 mục 9.3 | **Đã chốt** (người dùng, 19/12/2026) mặc định lab 60 giây, ngưỡng 180 giây và cách xử lý lỗi theo mục 2–3. Đo lệch giờ, thời hạn giữ hồ sơ phiên và cỡ lô khi thử tải. | Techlead, backend, đội Agent |
| 06.1 việc mở 7, 11, 12; 04.3 mục 17 việc mở 1 | **Đã chốt** (người dùng, 19/12/2026) kịch bản lab ở mục 6. R9 của sản phẩm vẫn mở. | Techlead, đội Agent |
| 06.1 việc mở 9, 12; kế hoạch việc 2.1 | Chốt chủ sở hữu mốc bền, giao dịch giữ chỗ/kiểm phiên/ghi mốc, cách đối chiếu epoch và mốc lùi. | Techlead, backend |

Khi hiện thực các đầu việc phiên Agent, đồng bộ phần thêm đã triển khai giữa 06.1, 06.11, `proto/`, `lab/mtls/uplink.proto` và `gen/`, rồi chạy `make proto` và ca mTLS. Hai mẫu bổ sung đã biên dịch thành descriptor trong cây proto tạm, qua Buf lint và Buf breaking theo quy tắc FILE so với hợp đồng hiện hành. Đã kiểm liên kết tương đối và số cột của bảng. Các ca ở mục 6 chờ triển khai để nghiệm thu.
