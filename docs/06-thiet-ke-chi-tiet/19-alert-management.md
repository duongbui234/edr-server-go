# 06.19 – Alert Management: lưu và xử lý cảnh báo

**HLD cha** 04.3 v0.15, mục 8.1, 9.8, 9.10 bước 13–14, 9.12, 11.5, 12, 15–18<br>
**Mã** 06.19<br>
**Trạng thái** Đã duyệt (người dùng, 22/12/2026). Phase 3 do người dùng duyệt, không cần Techlead. Việc còn mở ở mục 15 vẫn chờ quyết định riêng. DDL, SQL, cách chọn vị trí đọc và Protobuf đã chạy thử ([kết quả](README.md)). Mã: đã có bước 2 tới 7 của mục 14 (nhận và lưu, danh sách, lọc, tìm, đếm, chi tiết, đổi trạng thái, trang Cảnh báo, khuôn chung ở bên gửi, đọc sự kiện gốc, xuất CEF và STIX).

**Thay đổi 22/12/2026** Bản đầu, cho việc 3.2 và phần cảnh báo của việc 3.3 trong [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md). Mọi lựa chọn trong tài liệu là **đề xuất của người viết, chưa chốt**, trừ chỗ ghi nguồn khác. Sửa theo: README của thư mục. Chưa sửa theo: các tài liệu ở mục 1.3 (06.16, 06.23, 04.3), GLOSSARY. Các chỗ này sửa sau khi bản nháp được duyệt.

**Thay đổi 22/12/2026** **Đã chốt** (người dùng, 22/12/2026): duyệt LLD này cùng sáu thay đổi kèm theo ở mục 1.3. (1) "Agent mới đăng ký" vẫn là cảnh báo, mức Thấp, gộp theo nhóm. (2) Mức độ và điểm của bốn cảnh báo hệ thống theo mục 3.2. (3) PostgreSQL dừng thì thử lại không giới hạn. (4) IP của Máy lấy từ IP nguồn của kết nối do Agent Gateway ghi. Sửa theo: mục 1.3, 3.5, 6.4, 14, việc mở 1, 2, 4, 9; 04.3 v0.15, 06.16, 06.23, 06.4, ADR 0001, 0005, `CODING_STANDARDS.md`, GLOSSARY, kế hoạch và README của thư mục. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên. Chưa sửa theo: 06.1 (`agent.status` mang IP nguồn, trước bước 6); khối Protobuf và OpenAPI của 06.23, sửa cùng mã ở bước 4 và 6; `scripts/lab-restore.sh` (bước 3).

**Thay đổi 22/12/2026** Triển khai bước 2 (`internal/contract/alertcontract`). Bảng giới hạn ở mục 3.1 thêm ba dòng mà bản đầu chưa nêu: trường thực thể, độ dài mã MITRE, và cỡ cả bản tin. Vượt 1.000 bản cài thì giữ mỗi nhóm một bản cài trước, để không nhóm nào mất cảnh báo. Tên luật toàn khoảng trắng được thay bằng ID luật. Cảnh báo không phải nguồn `system` mà thiếu bản cài thì bị từ chối. Mục 3.1 thêm quy tắc đổi khuôn về sau. Mục 8 nêu `recordcontract`, phần header dùng chung với `agent.status`. Sửa theo: mục 3.1, 4, 8, 14; [06.16 mục 5, 8.1, 14](16-detection-engine-va-luat.md). Chưa sửa theo: không có.

**Thay đổi 22/12/2026** Triển khai bước 3 (`internal/alertmanagement`: nhận, lưu, vị trí đọc, bản ghi hỏng). Viết mã và thử lỗi cho thấy ba chỗ bản đầu chưa nêu. (1) Kho được khôi phục trong lúc dịch vụ chạy mà topic yên thì không có bản ghi nào kích hoạt bước 6, nên cảnh báo bị lùi mất có thể thiếu cả đêm. Dịch vụ so vị trí với kho mỗi 30 giây khi topic yên. (2) Topic bị xoá rồi tạo lại trong lúc dịch vụ chạy thì client Kafka giữ ID cũ và đứng mãi. Dịch vụ gặp `UNKNOWN_TOPIC_ID` thì tự vào lại group; bên gửi thì vẫn phải khởi động lại. (3) Không giao lại partition khi còn ghi dở. Một lượt review độc lập thêm năm chỗ, đều đã sửa. (4) Phải tìm khoảng mất ở mọi bản ghi, không chỉ bản ghi đầu tiên. (5) Kho có vị trí cao hơn không phải là kho bị khôi phục. (6) Broker treo thì client Kafka đóng không có hạn; dịch vụ cắt sau 3 giây. (7) Câu thêm sự kiện mẫu và đối tượng bỏ phần đã có trước khi tính chỗ còn lại. (8) Xoá theo hạn đi từ bản ghi hỏng tới cảnh báo, cùng thứ tự khoá với `rejects retry`, để hai việc không chờ nhau. Sửa theo: mục 3.3, 3.4, 4, 8, 11, 13, 14; `scripts/lab-restore.sh`; README của repo và của thư mục. Dòng này giải quyết phần `scripts/lab-restore.sh` của dòng duyệt ở trên. Chưa sửa theo: hướng dẫn đọc Phase 3 (`docs/phase/`), viết khi hết phase.

**Thay đổi 23/12/2026** Theo grill Phase 3 (người dùng, 23/12/2026; bảng Q1–Q22 ở [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md)). **Đã chốt:** (1) Chuyển sang "Cảnh báo sai" phải có lý do; "Đã xử lý" thì tuỳ (Q16). Sửa theo: mục 4, 5.2, 9.1, 9.2, 10, 13. (2) Số cảnh báo đã xử lý mà còn tiếp diễn luôn hiện ở đầu trang Cảnh báo, không chỉ cạnh bộ lọc (Q8). Sửa theo: mục 5.3, 10. (3) Ca lab 2 dùng fixture `certutil`, vì lát đầu chưa có luật đếm (Q1). Sửa theo: mục 13. Mã lỗi và ràng buộc trong bảng **đã chốt** (người dùng, 23/12/2026, khi duyệt PR #5). Chưa sửa theo: migration `00001` đã có trên `main` nên ràng buộc mới đi bằng migration `00002`, làm ở bước 4.

**Thay đổi 23/12/2026** Triển khai phần xem của bước 4 ([ticket 04](../../.scratch/phase-3-phat-hien/issues/04-trang-canh-bao-danh-sach-va-chi-tiet.md)): `ListAlerts`, `GetAlert`, hai tuyến REST và trang Cảnh báo. Không đổi thiết kế; những chỗ bản đầu chưa nêu thì chọn cách đơn giản nhất, **đề xuất của người viết, chưa chốt**. (1) Một bản cài đổi nhóm giữa chừng vẫn là một dòng trong chi tiết, lấy lần thấy muộn nhất trong phạm vi; nó chỉ tính là "ngoài phạm vi" khi không có dòng nào thuộc phạm vi. (2) Mã lỗi `ALERT_PAGE_LIMIT`, `ALERT_QUERY_TIMEOUT`; tên bản ghi kiểm toán là `alert.read`. (3) Tham số REST lạ, lặp hoặc rỗng bị từ chối 400. Thiếu `status` nghĩa là không lọc; bộ lọc "chưa đóng" do Console gửi lên. (4) Console giữ mốc trang trên URL, chi tiết không tự làm mới, tên nhóm lấy từ `GET /machines`, nhịp xuất hiện vẽ thành cột kèm bảng số. (5) Đăng nhập xong vẫn vào trang Máy như trước. (6) Thực thể là tài khoản tạm hiện ID, tới khi bản tin mang tên đăng nhập. (7) Mục 9.1 tách khối Protobuf thành phần đang chạy, có `make proto-sync` so với `proto/`, và phần thêm sau; tên và số trường không đổi. Sửa theo: mục 6.1, 6.4, 8, 9.1, 9.2, 10, 12, 13, 14; [06.23](23-danh-tinh-va-quan-tri.md), 04.3 mục 1, 8, 9.12, 11.5. Chưa sửa theo: migration `00002` của dòng trên, đi cùng phần đổi trạng thái (ticket 06).

**Thay đổi 23/12/2026** Triển khai lọc và tìm của bước 4 ([ticket 05](../../.scratch/phase-3-phat-hien/issues/05-loc-va-tim-canh-bao.md)): đủ bộ lọc ở mục 6.2 qua `ListAlerts`, `GET /alerts` và trang Cảnh báo, cùng liên kết "Cảnh báo của Máy này". Không đổi thiết kế; những chỗ bản trước chưa nêu thì chọn cách đơn giản nhất, **đề xuất của người viết, chưa chốt**. (1) Đăng nhập xong mở trang Cảnh báo thay cho trang Máy; muốn quay lại thì đổi một đường dẫn trong `web/console/src/app.tsx`. Điểm này thay điểm (5) của dòng trên. (2) Lọc theo Máy mà người xem không mở được, Máy không có hoặc chưa có bản cài thì danh sách rỗng, không phải 403 hay 404: phản hồi không cho biết ID Máy đó có thật không (việc mở 10). (3) API Gateway nhận `still_active` là `true` hoặc `false`, `time_basis` là `received` hoặc `event`, `from` và `to` theo RFC 3339 tới mili giây, ID là UUID 36 ký tự khác toàn số 0; `from` không trước `to` thì 400. (4) Console giữ bộ lọc trên địa chỉ bằng đúng tên tham số của API, thêm `status=all` nghĩa là mọi trạng thái. Địa chỉ thiếu `status` thì lọc "chưa đóng", trừ khi có `still_active=true`. Liên kết "Cảnh báo của Máy này" và "Cảnh báo cùng luật này" lấy mọi trạng thái. Console bỏ khoảng trắng hai đầu chuỗi tìm, server tìm đúng chuỗi nhận được. (5) Tìm theo thực thể và đối tượng xét cả cảnh báo, như trang chi tiết đã hiện cho mọi người xem được cảnh báo (mục 6.1); tên Máy chỉ xét các dòng trong phạm vi. (6) Mười trường lọc của `AlertFilter` chuyển sang khối đang chạy ở mục 9.1; tên và số trường không đổi. Sửa theo: mục 6.2, 8, 9.1, 9.2, 10, 13, 14, việc mở 10; 04.3 mục 9.12. Chưa sửa theo: không có.

**Thay đổi 23/12/2026** Triển khai phần đổi trạng thái của bước 4 ([ticket 06](../../.scratch/phase-3-phat-hien/issues/06-doi-trang-thai-canh-bao.md)): `SetAlertStatus`, `CountAlerts`, hai tuyến REST, migration `00002` và phần ghi của trang Cảnh báo. Những chỗ bản đầu chưa nêu thì chọn cách đơn giản nhất, **đề xuất của người viết, chưa chốt**. (1) Ràng buộc lý do liệt kê đủ bộ khoảng trắng mà Go cắt, vì `btrim(reason)` chỉ cắt dấu cách nên lý do toàn tab hay xuống dòng vẫn lọt. (2) `GET /alerts/summary` không nhận tham số nào; chi tiết trả 200 lần đổi trạng thái gần nhất. (3) Cảnh báo tài khoản hiện tên đăng nhập: Identity & Access gửi `username` kèm bản tin khoá tạm (mục 3.2, việc mở 11). (4) Cách làm của trang: đang chọn thì bảng đứng yên, biểu mẫu nằm dưới bảng, số còn tiếp diễn là liên kết sang `?still_active=true`. (5) Ca lab 4 chạy bằng trình duyệt ở `make lab-console`, nơi nay chạy thêm Detection engine; `make lab-events` không lặp lại. Sửa theo: mục 3.2, 4, 9.1, 9.2, 10, 13, 14, việc mở 11; [06.23](23-danh-tinh-va-quan-tri.md), [06.11](11-dang-ky-agent.md), [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml), 04.3 mục 8.1 và 9.12. Dòng này giải quyết phần "Chưa sửa theo" về migration `00002` của hai dòng trên. Chưa sửa theo: hướng dẫn đọc Phase 3 (`docs/phase/`), viết khi hết phase.

**Thay đổi 23/12/2026** Sửa lỗi tìm được khi review nhánh tích hợp của đợt 1. (1) Danh sách RPC được phép gọi của Alert Management thiếu `CountAlerts` và `SetAlertStatus`, nên `GET /alerts/summary` và `POST /alerts/status` trả 503 trên dịch vụ thật; test nay đi qua đúng server gRPC của dịch vụ. (2) Cảnh báo trả thêm cờ `still_active` để trang danh sách và chi tiết chỉ ra được cảnh báo đã chạm trần kết quả mà vẫn còn bản tin tới, **đề xuất của người viết, chưa chốt**. (3) Thêm bài thử tranh chấp của mục 13. (4) Mục 8 nêu đúng tệp giữ phần đổi trạng thái và phần đếm. Sửa theo: mục 5.3, 6.2, 8, 9.1, 10, 14; [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml). Chưa sửa theo: không có.

**Thay đổi 23/12/2026** **Đã chốt** (người dùng, 23/12/2026), khi duyệt đợt 1. (1) Đăng nhập xong mở trang Cảnh báo. Sửa theo: mục 9. (2) Cảnh báo tài khoản hiện tên đăng nhập, mọi vai thấy cảnh báo đều thấy tên. Sửa theo: mục 3.2, việc mở 11. (3) Lọc theo Máy sau khi Máy cài lại Agent sang nhóm khác giữ kết quả rỗng. Sửa theo: việc mở 10.

**Thay đổi 24/12/2026** **Đã chốt** (người dùng, 24/12/2026), khi duyệt đợt 2 của Phase 3. (1) Tài khoản bị giới hạn nhóm xem được cảnh báo tình trạng phát hiện nhưng không đổi được trạng thái; thêm mã `ALERT_VIEW_ONLY`. Sửa theo: mục 5.2, 6.1, khối Protobuf ở mục 10; [06.16](16-detection-engine-va-luat.md) mục 8.3, 10. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 15 của đợt 3 (người dùng, 24/12/2026: giao các ticket còn lại của đợt và duyệt trước thay đổi LLD đi kèm). (1) `GetAlertResponse.events` và `AlertEvent` đã có trong `proto/`, REST chi tiết trả `events`, trang chi tiết có bảng "Sự kiện mẫu" với cột xử lý tại máy. Sửa theo: mục 6.4, 9.1. Chưa sửa theo: đọc nội dung sự kiện (bước 6), mục 9.2 sửa cùng mã đó.

**Thay đổi 24/12/2026** Ticket 16 của đợt 3 (người dùng, 24/12/2026: giao các ticket còn lại của đợt và duyệt trước thay đổi LLD đi kèm). (1) Agent Management và Identity & Access đã gửi khuôn chung; chỉ dòng outbox do bản cũ ghi còn đi khuôn cũ. Cả hai dựng bản ghi bằng `SystemAlert.Record`. Sửa theo: mục 3.2, 8, 14 và 04.3 mục 12.1. Chưa sửa theo: chưa bỏ phần đọc khuôn cũ, làm khi mọi nơi đã nâng cấp quá 10 ngày (mục 3.2).

**Thay đổi 24/12/2026** Ticket 17 của đợt 3 (người dùng, 24/12/2026: giao các ticket còn lại của đợt và duyệt trước thay đổi LLD đi kèm). (1) Chi tiết cảnh báo và chi tiết Máy hiện "IP kết nối". Alert Management không lưu IP: API Gateway hỏi Agent Management khi dựng chi tiết và trả `agents[].connection_ip`; cảnh báo vẫn mở được khi Agent Management dừng. Cách lưu và đọc là **đề xuất của người viết, chưa chốt**. Sửa theo: mục 6.4, 9.2, việc mở 9; 06.1, 06.11, 04.3 mục 9.12. Giải quyết phần "Chưa sửa theo: 06.1" của dòng duyệt 22/12/2026. Chưa sửa theo: Không.

**Thay đổi 24/12/2026** Ticket 18 của đợt 3 (người dùng, 24/12/2026: giao các ticket còn lại của đợt và duyệt trước thay đổi LLD đi kèm). (1) Từ chi tiết cảnh báo mở được sự kiện gốc: hai tuyến đọc, ba tình trạng, "Xem tất cả" và "Mở trong Sự kiện". Trường `state` và dung sai 1 phút là **đề xuất của người viết, chưa chốt**. (2) Chi tiết sự kiện nhận giờ phát sinh và hiện các luật đã khớp. (3) Thêm việc mở 12: phát hiện của Agent không mang tên bộ máy quét. Sửa theo: mục 6.4, 9.2, việc mở 8 và 12; 06.16, 06.23, 04.3 mục 9.12. Chưa sửa theo: mục 9.1 vẫn ghi Console hiện tên bộ máy quét (việc mở 12).

**Thay đổi 24/12/2026** Ticket 19 của đợt 3 (người dùng, 24/12/2026: giao các ticket còn lại của đợt và duyệt trước thay đổi LLD đi kèm). (1) Xuất CEF và STIX chạy: `ExportAlerts`, `POST /alerts/export`, nút "Xuất CEF", "Xuất STIX" trên trang Cảnh báo, bộ mẫu CEF dùng chung. (2) Quy tắc lấy giá trị của hai khuôn tệp được viết rõ, là đề xuất của người viết, chưa chốt. (3) Thêm `github.com/santhosh-tekuri/jsonschema/v6` chỉ cho test, để kiểm bundle bằng JSON Schema của OASIS chép vào `internal/alertmanagement/testdata/stix-schema/`. (4) Read-only bị Identity & Access chặn trước khi tới Alert Management, nên dòng kiểm toán của lần đó là `access_denied` với hành động `alerts.export`, không mang khuôn và danh sách cảnh báo. (5) Mục 9.1 gộp phần proto còn để riêng vào khối đang chạy. Sửa theo: mục 7, 8, 9.1, 9.2, 10, 14; 06.23; 04.3 mục 9.12; OpenAPI nháp. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Sửa lỗi tìm được khi review nhánh tích hợp của đợt 3 (người dùng, 24/12/2026: giao các ticket còn lại của đợt và duyệt trước thay đổi LLD đi kèm). (1) Vòng gửi outbox bỏ qua dòng không dựng được bản tin thay vì để nó chặn mọi cảnh báo sau. Sửa theo: mục 3.1. (2) "Xem tất cả" hiện cả khi người bị giới hạn nhóm không thấy sự kiện mẫu nào; dung sai 5 phút cho đồng hồ trình duyệt là **đề xuất của người viết, chưa chốt**. Sửa theo: mục 6.4. (3) Dòng trạng thái và bảng bước theo kịp mã. Dòng này giải quyết phần "Chưa sửa theo: đọc nội dung sự kiện" của dòng ticket 15: ticket 18 đã làm. Sửa theo: dòng trạng thái, mục 14. (4) Thêm việc mở 13. Sửa theo: mục 6.4, 15. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 23 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md), theo [06.23 mục 8](23-danh-tinh-va-quan-tri.md#8-kiểm-toán-gom-phase-3-đợt-4) đã duyệt (người dùng, 24/12/2026): Alert Management gửi bản sao bản ghi kiểm toán lên topic `audit`. Sửa theo: mục 9.2. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Theo [LLD 17](17-ioc.md) đã duyệt (người dùng, 24/12/2026). (1) Bản tin thêm trường tuỳ chọn `edr.ioc`; Alert Management lưu và hiện tên danh sách. (2) Đóng việc mở 6: tệp CSV không có độ tin cậy nên không có trường đó. Sửa theo: mục 3.1, việc mở 6. Chưa sửa theo: DDL và gRPC của trường này thêm cùng mã (ticket 43).

**Thay đổi 24/12/2026** Ticket 43 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md): Alert Management lưu chỉ dấu IoC và trả trong chi tiết cảnh báo (người dùng, 24/12/2026: đã duyệt [LLD 17](17-ioc.md) mục 6). (1) Migration `00005` thêm ba cột; `GetAlertResponse` thêm `ioc`. Dòng này giải quyết phần "Chưa sửa theo: DDL và gRPC" của dòng trên. Sửa theo: mục 4, 6.4, 9.1. (2) Cách gộp tên danh sách của nhiều bản tin là **đề xuất của người viết, chưa chốt**. Sửa theo: mục 6.4. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** **Đã chốt** (người dùng, 25/12/2026): cách gộp tên danh sách IoC của nhiều bản tin như mục 6.4 đang ghi, tức hợp các tên theo thứ tự tới trước, tối đa 5. Dòng này giải quyết phần "chưa chốt" của dòng trên. Sửa theo: không phải sửa mục nào. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Theo [LLD 9.3 mục 23.4](09-03-gui-xuong-agent.md#234-lọc-theo-nhóm-cha) đã duyệt (người dùng, 25/12/2026); chưa có mã, làm ở ticket 23 của Phase 4. (1) Lọc theo một nhóm gồm cả nhóm con: API Gateway bung cây rồi gửi danh sách nhóm. Sửa theo: mục 6.2, 10, 11. (2) Hạn lưu cảnh báo có trần 400 ngày. Sửa theo: mục 4 (đoạn "Hạn lưu"), 12. Chưa sửa theo: khối Protobuf ở mục 9.1 (`AlertFilter.group_ids`) và OpenAPI nháp, đổi cùng mã.

**Thay đổi 26/12/2026** Ticket 23 của Phase 4, phía server, không đổi quyết định nào: lọc theo danh sách nhóm và trần 400 ngày đã có mã. Khối Protobuf ở mục 9.1 đã đổi cùng nền của Đợt 2, nên dòng này giải quyết phần đó ở "Chưa sửa theo" của dòng trên. Thêm một điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 2: `GET /alerts/summary` nhận `group_id`. Sửa theo: mục 4, 6.2, 6.3, 9.2, 11, 12. Chưa sửa theo: OpenAPI nháp; tên nhóm và ô chọn nhóm ở mục 10, làm cùng trang.

**Thay đổi 26/12/2026** Đợt 2 của Phase 4 đã có mã (ticket 14–24), không đổi thiết kế. (1) Trang Cảnh báo lấy tên nhóm từ cây nhóm và có ô chọn nhóm theo cây; OpenAPI nháp có `group_id` ở `GET /alerts/summary`. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên. Sửa theo: mục 10. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Theo [LLD 9.4 mục 8.3, 8.4 và 10](09-04-ket-qua-bao-ve-tai-may.md#84-rest) đã duyệt (người dùng, 26/12/2026). (1) Mỗi sự kiện của cảnh báo có thêm `quarantine_item_id`, để trang chi tiết mở được hộp khôi phục tệp. Hợp đồng và bảng của Alert Management không đổi: Event Search đọc mã này từ nội dung sự kiện. Sửa theo: mục 6.4, 10. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Theo [LLD 9.7 mục 5.4](09-07-vong-doi-agent.md#54-cảnh-báo) đã duyệt (người dùng, 26/12/2026): thêm bốn cảnh báo hệ thống về huỷ đăng ký và gỡ Agent. Sửa theo: mục 3.2. Chưa sửa theo: không có.

**Thay đổi 27/12/2026** **Đã chốt** (người dùng, 27/12/2026), theo [LLD 9.3](09-03-gui-xuong-agent.md), giữ nguyên như mã đang chạy: `GET /alerts/summary` nhận `group_id`. Dòng này giải quyết phần "chờ người dùng xem ở PR Đợt 2" của dòng ticket 23 của Phase 4 ở trên. Sửa theo: tài liệu này. Chưa sửa theo: không có.

**Thay đổi 27/12/2026** Theo vòng hỏi [Phase 5](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-5) (người dùng, 27/12/2026) và [ADR 0017](../adr/0017-gui-siem-bang-go-trong-integration-service.md); chưa có mã. (1) Gửi SIEM viết bằng Go và dùng chung hàm dựng CEF với việc xuất tệp. Sửa theo: đoạn về bộ mẫu ở mục 7. (2) Quy tắc email xét ở mọi bản tin, không chỉ lúc tạo cảnh báo (Q6). Sửa theo: việc mở 7. Chưa sửa theo: bảng CEF ở mục 7 (thêm số Máy, tên Máy và giá trị IoC, Q31), sửa cùng mã ở Đợt 1; chú thích "Việc 5.4 xếp email ngay tại đây" ở mục 3.3 và phần quy tắc email, viết ở LLD Đợt 2.

**Thay đổi 28/12/2026** Ticket 02 của Phase 5 (người dùng, 27/12/2026: Q31; tự duyệt, 28/12/2026: Đ4 và Đ5 của [06.22](22-integration-service.md)). (1) Hàm dựng CEF chuyển sang `internal/contract/alertcontract` (`BuildCEF`), để phần gửi SIEM gọi cùng hàm. (2) Tệp CEF thêm số Máy, tối đa 10 tên Máy, giá trị IoC, và có trần 8.000 byte một dòng. Dòng này giải quyết phần "bảng CEF ở mục 7" còn thiếu của dòng 27/12/2026 ở trên. Sửa theo: mục 7, 8. Chưa sửa theo: không có.

**Thay đổi 28/12/2026** Ticket 09 của Phase 5, theo [06.22 mục 8](22-integration-service.md#8-cảnh-báo-hệ-thống) (tự duyệt, 28/12/2026). (1) Thêm hai cảnh báo hệ thống của Integration Service về kết nối SIEM. Sửa theo: mục 3.2. (2) Tài khoản giới hạn nhóm xem được hai cảnh báo này, không đổi được trạng thái; điều kiện xem chung so với danh sách `alertcontract.GlobalRuleIDs()` thay cho một ID. Sửa theo: mục 6.1. Chưa sửa theo: không có.

## 1. Mục tiêu và ranh giới

Detection engine, Agent Management và Identity & Access gửi bản tin cảnh báo lên topic `alert`. Alert Management đọc topic đó, gộp các bản tin của cùng một cảnh báo vào một hồ sơ trong PostgreSQL, rồi cho SOC xem, đổi trạng thái và xuất ra tệp.

Phần dễ sai là **con số và trạng thái**. Bus có thể giao một bản tin hai lần, giao sai thứ tự, hoặc giao đúng lúc có người đang bấm "Đã xử lý". Đếm sai thì SOC đánh giá sai mức độ. Trạng thái bị ghi đè thì hai người cùng làm một việc, hoặc không ai làm.

### 1.1 Cam kết

| # | Cam kết | Nhờ đâu | Kiểm bằng |
| --- | --- | --- | --- |
| C1 | Mỗi bản tin chỉ được cộng một lần, dù bus giao lại hay bên phát gửi lại. | Sổ bản tin có khoá chính là ID bản tin, ghi cùng giao dịch với số đếm (mục 3.3). | Ca gửi lại, ca tranh chấp |
| C2 | Bản tin tới sai thứ tự vẫn cho cùng kết quả. | Chỉ dùng phép cộng, nhỏ nhất, lớn nhất và "đã từng" (mục 3.3). | Ca xáo trộn ngẫu nhiên |
| C3 | Không bản tin nào mất mà không ai biết. | Kho dừng thì đợi, không bỏ qua. Bản ghi hỏng được giữ nguyên byte. Khôi phục từ bản sao cũ thì đọc lại phần thiếu, kể cả khi dịch vụ đang chạy (mục 3.4, 3.5). | Ca khôi phục, ca bản ghi hỏng |
| C4 | Hai người cùng xử lý một cảnh báo thì người sau được báo. Bản tin mới tới không gây báo nhầm. | Số thứ tự riêng cho trạng thái, không tăng theo bản tin (mục 5.2). | Ca hai SOC, ca bản tin tới khi đang xử lý |
| C5 | Cảnh báo đã đóng không tự mở lại, nhưng SOC thấy nó còn tiếp diễn. | Lưu số bản tin lúc đóng (mục 5.3). | Ca bản tin tới sau khi đóng |
| C6 | Đổi trạng thái và xuất luôn có kiểm toán. Không ghi được kiểm toán thì không đổi. | Ghi chung một giao dịch (mục 5.2). | Ca làm hỏng kiểm toán |
| C7 | Người chỉ có quyền ở vài nhóm không thấy cảnh báo của nhóm khác. | Mọi câu đọc và ghi đi qua cùng một điều kiện phạm vi (mục 6.1). | Ca phạm vi nhóm |

### 1.2 Phạm vi

| Trong 06.19 | Ngoài 06.19 |
| --- | --- |
| Nhận, loại trùng, gộp, giữ bản ghi hỏng | Tạo cảnh báo, cooldown, `alert_id`: [06.16](16-detection-engine-va-luat.md) |
| Bốn trạng thái, lịch sử, xử lý nhiều cảnh báo một lần | Gán người, ghi chú, gom chuỗi tấn công: để sau (04.3 mục 9.12) |
| Danh sách, tìm, đếm, chi tiết, sự kiện của cảnh báo | Ngôn ngữ pipe, cây tiến trình, truy vấn đã lưu: LLD 9.9 |
| Xuất STIX 2.1 và CEF | Gửi SIEM (việc 5.1), gửi email (việc 5.4), ra lệnh trên Máy (Phase 4) |

### 1.3 Thay đổi kèm theo ở tài liệu khác

LLD này giữ nguyên container, topic và luồng của 04.3 v0.14. Sáu thay đổi dưới đây **đã chốt** cùng LLD (người dùng, 22/12/2026).

| # | Trước khi duyệt | Đã chốt | Lý do |
| --- | --- | --- | --- |
| 1 | 06.16 mục 8.2: bản tin có 20 sự kiện mẫu, không có danh sách Máy, không có tệp, hash hay hành động. | Thêm `edr.agents`, `observables`, `finding_info.desc`, đổi nghĩa `edr.source` (mục 3.1). | 04.3 mục 9.12 yêu cầu lọc theo Máy, tìm theo hash và IP. Bản ghi gửi SIEM cần có đối tượng và hành động. 20 sự kiện mẫu không đủ để biết cuộc dò mật khẩu chạm bao nhiêu Máy. Detection engine chưa viết nên sửa lúc này rẻ nhất. |
| 2 | Agent Management và Identity & Access gửi bản tin khuôn Phase 1: chỉ có ID và loại. | Chuyển sang cùng khuôn OCSF 2004. Alert Management vẫn đọc được khuôn cũ (mục 3.2). | Khuôn cũ thiếu nhóm, tên Máy và mức độ, nên không phân quyền và không lọc được. 04.3 mục 12.1 vốn ghi topic này mang OCSF 2004. |
| 3 | 06.23: `Check` trả `user_id` và vai trò, không trả tên đăng nhập. | Thêm `username` vào `CheckedIdentity` và `AdminActor`. | Lịch sử trạng thái phải cho SOC thấy ai đã đổi, mà chỉ Administrator đọc được danh sách tài khoản. |
| 4 | 06.23: Event Search đọc từng sự kiện theo ID. | Thêm cách đọc tối đa 50 sự kiện theo ID kèm giờ phát sinh (mục 6.4). | Kho 118 triệu dòng: 50 sự kiện mất 6,3 giây khi chỉ có ID, còn 0,05 giây khi có thêm giờ phát sinh. |
| 5 | 06.16: `rule_match` không có nhóm. `ListMatches` trả ID, bản cài và thực thể của mọi nhóm, chỉ nội dung sự kiện bị ẩn. | Thêm `rule_match.group_id`, `ListMatches` lọc theo phạm vi người gọi. | Người chỉ có nhóm A lật danh sách đủ của một cảnh báo sẽ thấy bản cài của nhóm B, trái cam kết C7. |
| 6 | Topic `alert` chưa đặt hạn lưu. | Hạn 7 ngày, `segment.ms` 1 ngày. | Redpanda chỉ xoá phần (segment) đã đóng, mặc định 14 ngày mới đóng. Topic ít bản tin vì vậy giữ bản ghi tới khoảng 21 ngày. Đã thử: đặt `segment.ms` thì bản ghi bị xoá đúng hạn kể cả khi không có bản tin mới. |

Các chỗ đã sửa theo:

- 04.3 v0.15: mục 8.1, 9.10 bước 13, 9.12, 12.1, 12.2.
- 06.16 mục 4.2, 5, 6.2, 8.1, 8.2, 10. 06.23 mục 1, 3, 4. 06.4 mục 1 và 5.
- ADR 0005 (hợp đồng nhận diện và loại trùng ở mục 3), ADR 0001 (container mới), `CODING_STANDARDS.md` (mục 3.5), GLOSSARY.

## 2. Ví dụ xuyên suốt

Tiếp ví dụ của [06.16 mục 2](16-detection-engine-va-luat.md): IP `192.0.2.10` dò mật khẩu trên hai Máy. An và Bình cùng trực SOC.

| Giờ | Việc | Hồ sơ cảnh báo |
| --- | --- | --- |
| 09:07 | Bản tin thứ nhất tới, `count` 11, hai Máy KT-05 và KT-07 | Tạo mới. Số lần 11, trạng thái Mới |
| 09:07 | Alert Management dừng ngay sau khi ghi, chưa kịp báo offset. Chạy lại, bus giao lại bản tin đó | Vẫn 11. ID bản tin đã có trong sổ |
| 09:10 | An mở danh sách. Bình cũng mở danh sách | Cả hai thấy trạng thái Mới, `status_seq` 1 |
| 09:12 | Bản tin thứ hai tới, `count` 2 | Số lần 13. `status_seq` vẫn 1 |
| 09:13 | An bấm "Đang xử lý", gửi kèm `status_seq` 1 | Đang xử lý, `status_seq` 2. Bản tin 09:12 không cản An |
| 09:14 | Bình bấm "Đang xử lý", gửi kèm `status_seq` 1 | Từ chối. Console báo "An vừa đổi cảnh báo này" và tải lại |
| 09:30 | An chặn IP, bấm "Đã xử lý" | Đã xử lý. Ghi nhớ số lần lúc đóng là 13 |
| 09:41 | Bản tin thứ ba tới, `count` 6 | Số lần 19, vẫn Đã xử lý. Console hiện "còn 6 lần sau khi đóng" |
| 09:45 | An lọc "Đã xử lý nhưng còn tiếp diễn", thấy cảnh báo, mở lại | Đang xử lý, `status_seq` 4 |

## 3. Nhận bản tin

```text
topic alert ──► giải mã, kiểm khuôn ──► một giao dịch PostgreSQL ──► báo offset cho Redpanda
                      │                   sổ bản tin
                      │ hỏng              cảnh báo, Máy, sự kiện, đối tượng
                      ▼                   vị trí đọc
                 alert_reject
```

### 3.1 Hợp đồng bản tin

Khuôn gốc ở [06.16 mục 8.2](16-detection-engine-va-luat.md). Hợp đồng Go nằm ở `internal/contract/alertcontract`, dùng chung cho mọi bên phát và bên nhận. `Encode` và `Decode` dùng chung một hàm kiểm, nên bên phát không gửi được bản tin mà bên nhận sẽ từ chối. Dữ liệu dài quá thì `Encode` **cắt, không từ chối** (bảng giới hạn bên dưới): kẻ tấn công kéo dài một dòng lệnh không được phép làm nghẽn hàng chờ cảnh báo.

Các trường thêm hoặc đổi so với bản đầu của 06.16, đã đối chiếu tên trường với lược đồ OCSF v1.4.0 (`detection_finding`, `finding_info`, `observable`):

| Trường | Nghĩa | Bên nhận dùng để |
| --- | --- | --- |
| `edr.source` | Nơi phát hiện: `rule`, `ioc`, `endpoint` hoặc `system` (bảng dưới). Trước đây là nguồn của luật (`soc`, `vendor`). | Lọc theo nguồn |
| `edr.ioc` | Chỉ cảnh báo nguồn `ioc`: `kind`, `value`, `lists` (tối đa 5 tên danh sách) ([LLD 17 mục 6](17-ioc.md#6-cảnh-báo)). Vắng ở cảnh báo khác. | Hiện "Có trong danh sách: …" và mở IoC tương ứng |
| `edr.agents` | **Mọi** bản cài có sự kiện mới trong bản tin: `agent_id`, `group_id`, `hostname`, giờ phát sinh muộn nhất. Tính cả sự kiện vượt trần 1.000 kết quả của cảnh báo: IP dò xong KT-01 rồi chuyển sang KT-07 thì KT-07 vẫn phải hiện ra. | Phân quyền, lọc theo Máy và nhóm |
| `edr.evidence` | Vẫn tối đa 20 sự kiện mẫu. Bỏ `hostname` vì đã có ở `edr.agents`. Thêm `expires_at` (hạn lưu của sự kiện) và `disposition_id` (kết quả xử lý tại máy). Mỗi bản cài một sự kiện trước, còn chỗ mới lấy thêm. | Mở sự kiện, báo rõ sự kiện đã quá hạn lưu |
| `observables` | Tối đa 50 đối tượng lấy từ sự kiện mới: IP, tài khoản, tên và đường dẫn tệp, SHA-256. Mỗi giá trị cắt ở 512 ký tự. | Tìm theo IP và hash, gửi SIEM |
| `finding_info.desc` | Mô tả của luật, tối đa 2.000 ký tự. | Hồ sơ đọc được cả khi luật đã bị xoá |

| Luật | `edr.source` |
| --- | --- |
| Luật SOC tạo, luật trong gói luật có ký | `rule` |
| Khớp IoC (06.17) | `ioc` |
| "Cảnh báo tại máy" | `endpoint` |
| "Can thiệp Agent", "Tình trạng phát hiện", bốn luật ở mục 3.2 | `system` |

Giới hạn, áp ở `Encode` và kiểm lại ở `Decode`:

| Trường | Tối đa | Khi vượt |
| --- | --- | --- |
| `finding_info.title` | 200 ký tự, một dòng | Cắt, thay xuống dòng bằng dấu cách. Không còn gì thì ghi "Luật" kèm ID luật |
| `finding_info.desc` | 2.000 ký tự | Cắt |
| `edr.entity.value` | 1.024 ký tự | Cắt. `alert_id` luôn tính từ giá trị đầy đủ, nên hai thực thể chỉ khác nhau ở đuôi vẫn là hai cảnh báo |
| `edr.entity.fields` | 8 tên, mỗi tên 128 ký tự | Bỏ phần dư, cắt tên |
| `hostname` | 255 ký tự | Cắt. Enroll đang nhận tới 4.096 byte |
| Mỗi giá trị `observables` | 512 ký tự | Cắt |
| `observables`, `attacks`, `edr.evidence` | 50, 20, 20 phần tử | Bỏ phần dư |
| Mỗi mã trong `attacks` | 32 ký tự | Bỏ cả mã. Nửa đầu của một mã MITRE là một mã khác, SOC sẽ tra nhầm |
| `edr.agents` | 1.000 phần tử | Giữ bản cài mới nhất của mỗi nhóm, rồi tới các bản cài thấy gần nhất, và đặt `partial`. Chỉ lấy theo giờ thì một nhóm có thể mất hết bản cài và không thấy cảnh báo |
| Cả bản tin | 900 KiB | Rút mọi `hostname` còn 63 ký tự, không bỏ bản cài nào. Đo bằng test, bản tin lớn nhất có thể khi đó là 752.817 byte |

Ký tự NUL thành U+FFFD vì PostgreSQL không lưu được. Sau các bước đó, `Encode` chỉ còn báo lỗi khi bên gọi thiếu trường bắt buộc, tức là lỗi lập trình. Với cảnh báo hệ thống, lỗi đó còn xảy ra khi bản đang chạy cũ hơn bản đã ghi dòng outbox (loại cảnh báo lạ sau khi lùi phiên bản). `SystemAlert.Record` trả `*UnsendableError`; vòng gửi của Agent Management và Identity & Access bỏ qua dòng đó tới khi khởi động lại, ghi log, cộng `edr_agent_management_unsendable_alerts_total` hoặc `edr_identity_access_unsendable_alerts_total`, và để dòng nguyên trong bảng, để nó không chặn các cảnh báo sau.

Dòng cuối của bảng cần có vì Redpanda từ chối bản ghi trên 1 MiB. Bên gửi gửi lại mãi bản ghi đó, và mọi cảnh báo sau nó trong outbox không đi được. 1.000 bản cài với tên Máy dài 255 ký tự điều khiển đủ để vượt 1 MiB.

**Bản cài là bắt buộc**, trừ nguồn `system`. Cảnh báo không có bản cài chỉ hiện với người xem được mọi nhóm, nên nếu bên gửi quên danh sách này thì SOC của nhóm không hề biết. `Encode` báo lỗi ngay ở bên gửi; `Decode` chuyển bản ghi sang `alert_reject`.

**Đổi khuôn về sau.**

| Thay đổi | `edr-version` | Nâng cấp bên nào trước |
| --- | --- | --- |
| Thêm trường không bắt buộc, thêm loại đối tượng | Giữ nguyên, bên đọc cũ bỏ qua hoặc giữ nguyên giá trị | Bên nào cũng được |
| Thêm giá trị `edr.source`, nâng một giới hạn | Giữ nguyên | Alert Management. Bản cũ sẽ từ chối bản tin mới |
| Bỏ trường, thêm trường bắt buộc, đổi nghĩa một trường | Tăng | Alert Management. Cùng lúc đó outbox của bên gửi thêm cột phiên bản, dòng cũ mặc định là 1: header lấy theo mã đang chạy, nên thiếu cột này thì dòng cũ chưa gửi sẽ mang nhầm phiên bản mới |

Tệp mẫu `testdata/message-v1.json` là khuôn hiện tại và không được sửa. Thêm trường thì thêm tệp mẫu mới; tệp cũ giữ lại để kiểm rằng bản mới vẫn đọc được bản ghi cũ.

Ví dụ một cảnh báo tại máy, chỉ ghi các trường liên quan:

```json
{
  "class_uid": 2004, "activity_id": 1, "type_uid": 200401, "severity_id": 4, "risk_score": 70, "count": 2,
  "start_time": 1797757200000, "end_time": 1797757260000,
  "finding_info": {
    "uid": "a41c…", "title": "Cảnh báo tại máy", "desc": "Lớp bảo vệ trên máy phát hiện mã độc.",
    "analytic": {"uid": "0190f3c2-…", "name": "Cảnh báo tại máy", "type_id": 1, "version": "1"}
  },
  "observables": [
    {"name": "file.name", "type_id": 7, "value": "a.exe"},
    {"name": "file.path", "type_id": 99, "type": "File Path", "value": "C:\\Users\\nva\\a.exe"},
    {"name": "file.hash.sha256", "type_id": 8, "value": "275a021b…"}
  ],
  "metadata": {"uid": "5e1f…", "version": "1.4.0", "product": {"name": "EDR Server", "vendor_name": "EDR Server"}},
  "edr": {
    "source": "endpoint", "partial": false,
    "entity": {"fields": ["edr.agent_id", "finding_info.types"], "value": "[\"7dcff4ce-…\",\"eicar-test-file\"]"},
    "agents": [{"agent_id": "7dcff4ce-…", "group_id": "3b0e…", "hostname": "KT-05", "last_seen": 1797757260000}],
    "evidence": [{"event_id": "017f60fb…", "agent_id": "7dcff4ce-…", "group_id": "3b0e…", "time": 1797757200000, "expires_at": 1805533200000, "disposition_id": 3}]
  }
}
```

Bản tin vẫn không có dòng lệnh. Tên mối đe doạ là một phần của thực thể nên không cần trường riêng.

Phía Detection engine, thay đổi này thêm hai cột chờ gửi vào `alert_group` (`pending_agents`, `pending_observables`; cột đầu vẫn được cộng khi cảnh báo đã chạm trần), giới hạn `rule_version.description` ở 2.000 ký tự và lấy thêm vài trường ở bước cuối của câu lọc và câu đếm, nơi chỉ còn dòng đã khớp.

### 3.2 Bản tin của Agent Management và Identity & Access

Bốn loại cảnh báo của Phase 1 thành bốn **luật hệ thống** với ID cố định trong `alertcontract`. Chúng dùng cùng công thức `alert_id` và cùng cửa sổ 24 giờ từ 03:00 giờ Việt Nam như luật phát hiện.

| `kind` | Tên hiện cho SOC | Mức độ, điểm | Gộp theo | `rule_id` |
| --- | --- | --- | --- | --- |
| `agent.clone_suspected` | Nghi Agent bị nhân bản | Cao, 70 | Bản cài | `84fa1f64-31bf-42c3-94d2-557ab90bafa7` |
| `account_temporarily_locked` | Tài khoản quản trị bị khoá tạm | Trung bình, 40 | Tài khoản | `95cc45e3-2ee4-4615-ab55-058b2a4f2654` |
| `agent.replaced` | Agent bị thay bằng bản cài mới | Thấp, 20 | Máy | `0b161e30-34c1-404a-a85c-c566dba969d9` |
| `agent.enrolled` | Agent mới đăng ký | Thấp, 10 | **Nhóm** | `cc71fce9-c65c-4873-baef-3e39b5d8a31b` |
| `agent.unenrolled` | Agent đã bị huỷ đăng ký | Thấp, 10 | **Nhóm** | `cb87146e-4eac-433e-9298-47c1fd406b5c` |
| `agent.uninstalled` | Agent đã gỡ bằng mã | Thấp, 10 | **Nhóm** | `193b13e7-a502-4d54-b0a3-f6f211a94d79` |
| `agent.uninstalled_without_code` | Agent bị gỡ mà không có mã còn hạn | Cao, 70 | Máy | `886f83e7-1a1f-4f3f-a7a2-e58f0d52c3fd` |
| `agent.uninstalled_unverified` | Agent đã gỡ, chưa đối chiếu được mã | Trung bình, 40 | Máy | `67637743-5f72-4202-b3a7-e5ac748a3f29` |
| `integration.siem_unreachable` | Không gửi được cảnh báo tới SIEM | Trung bình, 50 | Kết nối (`edr.integration` = `siem`) | `7ecaae7f-df4a-43cb-a468-6777ddcd695b` |
| `integration.siem_backlog` | Bản tin chờ gửi SIEM sắp mất hoặc đã mất | Cao, 70 | Kết nối (`edr.integration` = `siem`) | `14ec2e9c-49ea-4e95-aea7-e3125c4e6a0a` |

"Agent mới đăng ký" gộp theo nhóm vì triển khai 1.000 Máy trong một ngày sẽ sinh 1.000 cảnh báo nếu gộp theo Máy, và che mất cảnh báo thật. Gộp theo nhóm thì mỗi nhóm một dòng mỗi ngày, mở ra có danh sách Máy.

Hai loại `integration.siem_*` do Integration Service gửi, cùng khuôn và cùng cách tính `alert_id`; điều kiện sinh ra chúng ở [06.22 mục 8](22-integration-service.md#8-cảnh-báo-hệ-thống). Chúng không gắn Máy hay nhóm và không nêu địa chỉ SIEM.

Bốn loại về huỷ đăng ký và gỡ Agent (`agent.unenrolled`, `agent.uninstalled…`) có từ Đợt 4 của Phase 4 ([LLD 9.7 mục 5.4](09-07-vong-doi-agent.md#54-cảnh-báo), người dùng, 26/12/2026) và chỉ đi bằng khuôn hiện tại. Bản tin mang đủ tên, mức độ và cách gộp, nên Alert Management bản cũ vẫn nhận được. ID lần phát sinh của ba loại gỡ tính từ `agent_id`: khôi phục database của Agent Management rồi đọc lại tin gỡ thì không sinh cảnh báo thứ hai.

**Khuôn cũ.** Bản ghi không có cả hai header `edr-type` và `edr-version` là khuôn Phase 1. `Decode` tự điền tên, mức độ và cách gộp theo bảng trên. Khuôn cũ không có nhóm và tên Máy, nên hồ sơ để trống nhóm và chỉ người có quyền trên toàn bộ nhóm mới thấy; "Agent mới đăng ký" khi đó gộp theo Máy. Key của khuôn cũ là ID bản tin, không phải `alert_id`, nên `Decode` so key theo từng khuôn. ID bản tin giữ nguyên qua hai khuôn, nên một dòng outbox đã gửi bằng khuôn cũ rồi gửi lại bằng khuôn mới vẫn chỉ được cộng một lần.

**Thứ tự nâng cấp.** Alert Management và Identity & Access (hành động mới, `username`) lên trước API Gateway; ngược lại thì các tuyến cảnh báo trả 503. Sau đó Agent Management và Identity & Access đổi khuôn: thêm `group_id`, `hostname` vào `agent_alert_outbox` và `username` vào `iam_alert_outbox`, lưu ngay trong giao dịch ra quyết định. Dòng outbox cũ chưa gửi có các cột này rỗng và vẫn gửi theo khuôn cũ. **Đã làm** (24/12/2026, ticket 16): ba cột nằm ở migration `00020` của Agent Management và `00004` của Identity & Access. Bỏ phần đọc khuôn cũ khi mọi nơi đã nâng cấp quá 10 ngày: bản ghi sống tối đa 7 ngày hạn lưu cộng 1 ngày chờ đóng segment, phần còn lại là dự phòng.

**Tên đăng nhập của cảnh báo tài khoản.** **Đã chốt** (người dùng, 23/12/2026); việc mở 11. Bản tin khoá tạm khuôn Phase 1 mang thêm trường `username`; publisher của Identity & Access đọc tên từ bảng tài khoản lúc gửi, nên không cần migration và không thêm lời gọi nào giữa các service. `Decode` ghi tên thành đối tượng `user.name`, và Alert Management trả nó ở `account_name` khi thực thể là `user.uid`. Tên đăng nhập không đổi được và không dùng lại, nên đọc lúc gửi cho cùng kết quả. Bên đọc cũ bỏ qua trường lạ, nên nâng cấp theo thứ tự nào cũng được. Cảnh báo đã ghi từ trước hiện ID cho tới khi nhận thêm một bản tin có tên.

### 3.3 Giao dịch nhận

Mỗi bản tin là một giao dịch. Bước 1 quyết định có cộng hay không: không thêm được dòng nào nghĩa là bản tin đã xử lý, khi đó bỏ bước 2–5 và chỉ làm bước 6.

```sql
-- (1) Sổ bản tin. Ghi trước dòng alert nên khoá ngoại được kiểm lúc commit.
-- Bản thứ hai đang xử lý cùng bản tin sẽ đợi ở đây tới khi bản thứ nhất commit.
INSERT INTO alert_occurrence (occurrence_id, alert_id, event_count, received_at)
VALUES ($1, $2, $3, now())
ON CONFLICT DO NOTHING;

-- (2) Hồ sơ cảnh báo. Mọi phép gộp đều không phụ thuộc thứ tự bản tin.
-- Không đụng tới các cột trạng thái: cảnh báo đã đóng giữ nguyên trạng thái.
INSERT INTO alert AS a (alert_id, source, rule_id, rule_version, title, description, attack,
  severity_id, risk_score, entity_fields, entity_value, event_count, message_count, partial,
  first_seen_at, last_seen_at, created_at, last_received_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, 1, $13, $14, $15, now(), now())
ON CONFLICT (alert_id) DO UPDATE SET
  event_count = a.event_count + EXCLUDED.event_count,
  message_count = a.message_count + 1,
  partial = a.partial OR EXCLUDED.partial, -- Đã thiếu một lần thì tổng luôn là "từ N trở lên".
  first_seen_at = LEAST(a.first_seen_at, EXCLUDED.first_seen_at),
  last_seen_at = GREATEST(a.last_seen_at, EXCLUDED.last_seen_at),
  severity_id = GREATEST(a.severity_id, EXCLUDED.severity_id), -- Giữ mức nặng nhất đã thấy.
  risk_score = GREATEST(a.risk_score, EXCLUDED.risk_score),
  -- Luật được sửa giữa cửa sổ gộp thì hồ sơ theo nội dung của phiên bản cao nhất.
  title = CASE WHEN EXCLUDED.rule_version > a.rule_version THEN EXCLUDED.title ELSE a.title END,
  description = CASE WHEN EXCLUDED.rule_version > a.rule_version THEN EXCLUDED.description ELSE a.description END,
  attack = CASE WHEN EXCLUDED.rule_version > a.rule_version THEN EXCLUDED.attack ELSE a.attack END,
  entity_fields = CASE WHEN EXCLUDED.rule_version > a.rule_version THEN EXCLUDED.entity_fields ELSE a.entity_fields END,
  rule_version = GREATEST(a.rule_version, EXCLUDED.rule_version),
  last_received_at = GREATEST(a.last_received_at, EXCLUDED.last_received_at) -- Đồng hồ PostgreSQL lùi thì cảnh báo không tụt xuống dưới.
RETURNING message_count = 1 AS created; -- true: cảnh báo mới. Việc 5.4 xếp email ngay tại đây, trong cùng giao dịch.

-- (3) Bản cài. Bốn mảng song song, mỗi phần tử là một bản cài của bản tin.
-- GROUP BY vì ON CONFLICT DO UPDATE không cho một câu sửa cùng một dòng hai lần.
INSERT INTO alert_agent AS m (alert_id, agent_id, group_id, hostname, last_seen_at)
SELECT $1, u.agent_id, u.group_id, max(u.hostname), max(u.last_seen_at)
FROM unnest($2::uuid[], $3::uuid[], $4::text[], $5::timestamptz[]) AS u (agent_id, group_id, hostname, last_seen_at)
GROUP BY u.agent_id, u.group_id
ORDER BY u.agent_id, u.group_id
ON CONFLICT (alert_id, agent_id, group_id) DO UPDATE SET
  -- Tên theo lần thấy muộn nhất. Hai lần cùng giờ thì lấy tên lớn hơn, để kết quả không phụ thuộc thứ tự.
  hostname = CASE WHEN (EXCLUDED.last_seen_at, EXCLUDED.hostname) > (m.last_seen_at, m.hostname) THEN EXCLUDED.hostname ELSE m.hostname END,
  last_seen_at = GREATEST(m.last_seen_at, EXCLUDED.last_seen_at);

-- (4) Sự kiện mẫu, dừng ở 50. Đếm không bị tranh chấp vì bước 2 đã khoá dòng alert.
INSERT INTO alert_event (alert_id, event_id, agent_id, group_id, event_time, expires_at, disposition_id)
SELECT $1, u.* FROM unnest($2::bytea[], $3::uuid[], $4::uuid[], $5::timestamptz[], $6::timestamptz[], $7::smallint[])
  AS u (event_id, agent_id, group_id, event_time, expires_at, disposition_id)
-- Bỏ phần đã có trước khi LIMIT tính chỗ, nếu không nó chiếm chỗ của phần mới.
WHERE NOT EXISTS (SELECT FROM alert_event e WHERE e.alert_id = $1 AND e.event_id = u.event_id)
LIMIT greatest(0, 50 - (SELECT count(*) FROM alert_event WHERE alert_id = $1))
ON CONFLICT DO NOTHING;

-- (5) Đối tượng, cùng cách, dừng ở 100.
INSERT INTO alert_observable (alert_id, name, type_id, value)
SELECT $1, u.* FROM unnest($2::text[], $3::smallint[], $4::text[]) AS u (name, type_id, value)
WHERE NOT EXISTS (SELECT FROM alert_observable o WHERE o.alert_id = $1 AND o.name = u.name AND o.value = u.value)
LIMIT greatest(0, 100 - (SELECT count(*) FROM alert_observable WHERE alert_id = $1))
ON CONFLICT DO NOTHING;

-- (6) Vị trí đọc (mục 3.4). Chạy cho mọi bản ghi, kể cả bản tin trùng và bản ghi hỏng.
-- $4 là vị trí tiến trình này đọc được lúc nhận partition, hoặc vừa ghi ở bản ghi trước.
-- 0 dòng nghĩa là vị trí đã bị đổi ở nơi khác: huỷ giao dịch và chọn lại vị trí bắt đầu.
UPDATE alert_position SET next_offset = $3 WHERE topic = $1 AND partition = $2 AND next_offset = $4;
```

Commit xong mới đánh dấu offset cho Redpanda. Dừng giữa hai việc đó thì bản tin được giao lại và bước 1 chặn nó.

### 3.4 Vị trí đọc

Redpanda nhớ offset của consumer group. Chỉ dựa vào đó thì có một lỗ hổng: khôi phục PostgreSQL từ bản sao hôm qua, offset vẫn ở hôm nay, và mọi cảnh báo ở giữa **biến mất mà không có lỗi nào**.

Vì vậy `alert_position` lưu vị trí đọc cùng giao dịch với dữ liệu. Khi được giao một partition, Alert Management đọc vị trí đã lưu rồi bắt đầu từ vị trí **thấp hơn** giữa hai nơi. Thiếu một trong hai thì đọc từ đầu topic.

```sql
-- Vị trí đã lưu của partition vừa được giao. Dòng mới có vị trí 0, nghĩa là chưa đọc gì.
INSERT INTO alert_position (topic, partition, next_offset) VALUES ($1, $2, 0) ON CONFLICT DO NOTHING;
SELECT next_offset FROM alert_position WHERE topic = $1 AND partition = $2;
```

| Tình huống | Offset ở Redpanda | Vị trí ở PostgreSQL | Bắt đầu từ |
| --- | --- | --- | --- |
| Bình thường, hoặc dừng trước khi báo offset | 500 | 501 | 500 |
| PostgreSQL vừa khôi phục từ bản sao cũ | 500 | 320 | 320 |
| Topic hoặc group bị tạo lại | không có | 500 | Đầu topic |
| Database mới, group cũ | 500 | 0 | Đầu topic |
| Chạy lần đầu | không có | 0 | Đầu topic |

**Khôi phục khi dịch vụ đang chạy.** Alert Management chờ được PostgreSQL dừng (mục 3.5), nên có thể nó vẫn sống qua một lần khôi phục, giữ vị trí 500 trong bộ nhớ trong khi kho đã lùi về 320. Ghi đè 501 vào lúc đó là mất phần 320–499 vĩnh viễn. Đã thử với consumer thật: ghi đè thì còn 35 trên 85 bản tin. Bước 6 chỉ ghi khi vị trí trong kho đúng bằng giá trị đang giữ; lệch thì huỷ giao dịch, đóng consumer, vào lại group và chọn lại vị trí từ đầu. Hai bản chạy chồng nhau lúc chuyển giao cũng được chặn bằng cách này.

Bước 6 chỉ chạy khi có bản ghi mới. Topic yên thì không ai biết kho đã lùi, nên cứ 30 giây không có bản ghi nào, dịch vụ so vị trí đang giữ với `alert_position` một lần. Kho thấp hơn thì vào lại group như trên. Kho cao hơn nghĩa là partition đã sang bản khác và bản đó đọc tiếp, nên chỉ bỏ partition ra khỏi danh sách đang giữ; vào lại group ở đây thì hai bản sẽ thay nhau làm vậy mãi.

Đọc lại luôn vô hại nhờ sổ bản tin, nên chọn vị trí thấp hơn không bao giờ sai, chỉ tốn thời gian. Bản sao cũ hơn 7 ngày (hạn lưu của topic) thì phần quá hạn mất. PostgreSQL kẹt hơn 7 ngày trong lúc dịch vụ vẫn chạy cũng vậy: franz-go tự nhảy tới bản ghi cũ nhất còn lại mà không báo lỗi. Vì thế mọi bản ghi, không riêng bản ghi đầu tiên, đều được so với offset nhỏ nhất chưa xử lý; lớn hơn thì Alert Management ghi log mức lỗi và tăng `edr_alert_position_gap_total`. Trạng thái do SOC đổi sau lúc sao lưu thì không lấy lại được.

Với franz-go, chỗ gắn là `kgo.AdjustFetchOffsetsFn`; hàm này thử lại tới khi đọc được PostgreSQL, group không bị mất trong lúc chờ. Group là `edr-alert-management-v1`, chỉ đánh dấu offset đã commit (`AutoCommitMarks`), giống consumer `agent.status`. Ba chỗ khác consumer đó:

- `BlockRebalanceOnPoll`: partition không bị giao cho bản khác khi còn ghi dở một lượt bản ghi. Mỗi lượt lấy nhiều nhất 64 bản ghi.
- `ConsumeResetOffset(AtStart)`: broker mất dữ liệu ở đoạn không xác định được thì đọc lại từ đầu topic. Mặc định của franz-go chỉ lùi một phút. Chưa có test: Redpanda một nút không dựng lại được tình huống này.
- Gặp `UNKNOWN_TOPIC_ID` thì đóng client và vào lại group. Mã lỗi này nghĩa là topic đã bị xoá rồi tạo lại cùng tên; franz-go giữ ID cũ suốt đời client nên chờ thêm không giúp gì.

### 3.5 Bản ghi hỏng và lỗi tạm thời

| Loại lỗi | Ví dụ | Xử lý |
| --- | --- | --- |
| Sai khuôn | Thiếu một header, phiên bản lạ, JSON hỏng, key sai (mục 3.2), `kind` lạ | Lưu nguyên byte vào `alert_reject` cùng vị trí đọc, trong một giao dịch. Đọc tiếp. |
| PostgreSQL từ chối dữ liệu | SQLSTATE lớp 22, 23 | Như trên, mã `DATABASE_REJECTED`. |
| Còn lại | Mất kết nối, hết pool, thiếu quyền, thiếu bảng | Thử lại sau 1, 2, 4… tới 30 giây, **không bỏ qua**, không giới hạn số lần. Quá 60 giây thì readiness báo chưa sẵn sàng. |

`CODING_STANDARDS.md` yêu cầu vòng thử lại có giới hạn, để một bản ghi hỏng không chặn cả partition. Ở đây bản ghi hỏng đã được tách riêng ở hai dòng đầu. Lỗi ở dòng cuối làm hỏng mọi bản ghi như nhau, nên bỏ qua một bản ghi nghĩa là bỏ hết cảnh báo trong lúc PostgreSQL dừng. **Đã chốt** (người dùng, 22/12/2026): chỗ này là ngoại lệ của quy tắc đó, cạnh Event sink.

`alert_reject` khác 0 là sự cố: có một cảnh báo SOC chưa thấy. Người vận hành xem bằng `edr-alert-management rejects list`. Khi đã sửa mã hoặc nâng cấp, `rejects retry` cho các bản ghi này đi lại bước 1–5 ở mục 3.3 và xoá dòng thành công trong cùng giao dịch. Nó không chạy bước 6: vị trí đọc là của consumer. Dòng quá 30 ngày thì xoá.

## 4. PostgreSQL

Database riêng `edr_alert_management`, role migration `alert_management_migration` và role runtime `alert_management_runtime` theo ADR 0002 và 0009.

```sql
-- Cảnh báo: một dòng cho mỗi alert_id. Phần đếm do bản tin cập nhật, phần trạng thái do SOC cập nhật.
CREATE TABLE alert (
  alert_id bytea PRIMARY KEY CHECK (octet_length(alert_id) = 32), -- SHA-256 do bên phát tính từ luật, thực thể và đầu cửa sổ gộp.
  source text NOT NULL CHECK (source IN ('rule', 'ioc', 'endpoint', 'system')), -- Bộ lọc "nguồn": luật, IoC, cảnh báo tại máy, hệ thống.
  rule_id uuid NOT NULL, -- Luật sinh ra cảnh báo. Không có khoá ngoại vì luật nằm ở database của Detection engine.
  rule_version integer NOT NULL CHECK (rule_version > 0), -- Phiên bản cao nhất đã góp vào cảnh báo.
  title text NOT NULL CHECK (length(title) BETWEEN 1 AND 200), -- Tên luật, theo rule_version.
  description text NOT NULL CHECK (length(description) <= 2000), -- Mô tả luật cho người xử lý. Chép vào đây để luật bị xoá vẫn đọc được.
  attack text[] NOT NULL, -- Mã kỹ thuật MITRE ATT&CK, ví dụ T1110.
  severity_id smallint NOT NULL CHECK (severity_id BETWEEN 2 AND 5), -- Mức cao nhất đã thấy: 2 thấp, 3 trung bình, 4 cao, 5 nghiêm trọng.
  risk_score smallint NOT NULL CHECK (risk_score BETWEEN 0 AND 100), -- Điểm cao nhất đã thấy để xếp ưu tiên.
  entity_fields text[] NOT NULL, -- Trường dùng để gộp, ví dụ {src_endpoint.ip}.
  entity_value text NOT NULL CHECK (length(entity_value) <= 1024), -- Giá trị của các trường đó.
  event_count bigint NOT NULL CHECK (event_count >= 0), -- Tổng count của mọi bản tin khác nhau. Bằng 0 khi mới chỉ nhận bản tin báo tấn công còn tiếp diễn.
  message_count bigint NOT NULL CHECK (message_count > 0), -- Số bản tin đã cộng. Bằng 1 nghĩa là cảnh báo vừa được tạo.
  partial boolean NOT NULL, -- true: số lần thật có thể lớn hơn. Đã true thì giữ true.
  first_seen_at timestamptz NOT NULL, -- Giờ phát sinh sớm nhất, theo đồng hồ của Máy.
  last_seen_at timestamptz NOT NULL, -- Giờ phát sinh muộn nhất, theo đồng hồ của Máy.
  created_at timestamptz NOT NULL, -- Giờ nhận bản tin đầu, theo đồng hồ PostgreSQL.
  last_received_at timestamptz NOT NULL, -- Giờ nhận bản tin gần nhất, theo đồng hồ PostgreSQL. Dùng để sắp danh sách và tính hạn lưu.
  status text NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'in_progress', 'resolved', 'false_positive')), -- Mới, Đang xử lý, Đã xử lý, Cảnh báo sai.
  status_seq bigint NOT NULL DEFAULT 1 CHECK (status_seq > 0), -- Chỉ tăng khi đổi trạng thái. Bản tin mới không đụng tới, nên người đang xử lý không bị báo xung đột oan.
  status_changed_at timestamptz, -- NULL: chưa ai xử lý.
  events_at_close bigint, -- event_count lúc đóng, để hiện "còn N lần sau khi đóng".
  messages_at_close bigint, -- message_count lúc đóng. Bản tin count = 0 không làm event_count tăng, nên phải nhớ cả số này.
  -- Ba cột sau thêm ở migration 00005, chỉ có ở cảnh báo nguồn IoC (06.17 mục 6).
  ioc_kind text CHECK (length(ioc_kind) BETWEEN 1 AND 16), -- sha256, sha1, md5 hoặc ip.
  ioc_value text CHECK (length(ioc_value) BETWEEN 1 AND 64), -- Giá trị đã khớp. Giữ ở đây vì IoC có thể đã bị xoá khỏi mọi danh sách khi người trực mở cảnh báo.
  ioc_lists text[] CHECK (cardinality(ioc_lists) <= 5), -- Tên các danh sách có giá trị này lúc khớp.
  CONSTRAINT alert_ioc_whole CHECK ((ioc_kind IS NULL) = (ioc_value IS NULL) AND (ioc_kind IS NULL) = (ioc_lists IS NULL)), -- Cả ba cùng có hoặc cùng vắng.
  CHECK (first_seen_at <= last_seen_at),
  CHECK ((status IN ('resolved', 'false_positive')) = (events_at_close IS NOT NULL)),
  CHECK ((events_at_close IS NULL) = (messages_at_close IS NULL)),
  CHECK ((status_seq = 1) = (status_changed_at IS NULL))
);
CREATE INDEX alert_newest ON alert (last_received_at DESC, alert_id DESC); -- Danh sách mới nhất trước, và việc xoá theo hạn lưu.
CREATE INDEX alert_open ON alert (last_received_at DESC, alert_id DESC) WHERE status IN ('new', 'in_progress'); -- Danh sách mặc định của console: chỉ cảnh báo chưa đóng.
CREATE INDEX alert_still_active ON alert (last_received_at DESC, alert_id DESC) WHERE status = 'resolved' AND message_count > messages_at_close; -- Đã xử lý nhưng còn tiếp diễn (mục 5.3).
CREATE INDEX alert_tally ON alert (status, severity_id); -- Đếm cho dashboard mà không đọc cả dòng.

-- Sổ bản tin: mỗi bản tin chỉ được cộng một lần, dù Redpanda giao lại hay bên phát gửi lại.
CREATE TABLE alert_occurrence (
  occurrence_id uuid PRIMARY KEY, -- metadata.uid của bản tin.
  alert_id bytea NOT NULL REFERENCES alert ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED, -- Kiểm lúc commit, vì sổ được ghi trước khi có dòng alert.
  event_count bigint NOT NULL CHECK (event_count >= 0), -- count của bản tin. Tổng theo alert_id phải bằng alert.event_count.
  received_at timestamptz NOT NULL -- Giờ nhận, để vẽ nhịp xuất hiện ở trang chi tiết.
);
CREATE INDEX alert_occurrence_alert ON alert_occurrence (alert_id, received_at);

-- Các bản cài có trong cảnh báo. Quyết định ai được xem cảnh báo, và phục vụ lọc theo Máy và nhóm.
CREATE TABLE alert_agent (
  alert_id bytea NOT NULL REFERENCES alert ON DELETE CASCADE,
  agent_id uuid NOT NULL, -- Bản cài gửi sự kiện.
  group_id uuid, -- Nhóm lúc nhận sự kiện. NULL: bản tin khuôn cũ không ghi nhóm, chỉ người có toàn bộ nhóm mới thấy.
  hostname text NOT NULL CHECK (length(hostname) <= 255), -- Tên lúc nhận sự kiện, rỗng nếu chưa biết.
  last_seen_at timestamptz NOT NULL, -- Giờ phát sinh muộn nhất trên bản cài này.
  UNIQUE NULLS NOT DISTINCT (alert_id, agent_id, group_id) -- Hai dòng cùng thiếu nhóm được coi là trùng nhau.
);
CREATE INDEX alert_agent_agent ON alert_agent (agent_id, alert_id); -- "Cảnh báo của Máy này".
CREATE INDEX alert_agent_group ON alert_agent (group_id, alert_id); -- Lọc theo nhóm.

-- Sự kiện làm bằng chứng, tối đa 50 cho mỗi cảnh báo, bằng một lượt đọc của Event Search. Danh sách đủ nằm ở sổ khớp của Detection engine.
CREATE TABLE alert_event (
  alert_id bytea NOT NULL REFERENCES alert ON DELETE CASCADE,
  event_id bytea NOT NULL CHECK (octet_length(event_id) = 32), -- Mở nội dung ở Event Search.
  agent_id uuid NOT NULL,
  group_id uuid NOT NULL, -- Nhóm lúc nhận. Người xem thiếu nhóm này thì không thấy dòng.
  event_time timestamptz NOT NULL, -- Giờ phát sinh. Event Search cần nó để không phải tìm ID trong cả kho.
  expires_at timestamptz NOT NULL, -- Hạn lưu của sự kiện. Qua giờ này console ghi "đã quá hạn lưu" thay vì báo lỗi.
  disposition_id smallint, -- Kết quả xử lý tại máy theo OCSF: 2 đã chặn, 3 đã cách ly, 5 đã xoá, 15 chỉ phát hiện. NULL với telemetry.
  PRIMARY KEY (alert_id, event_id)
);

-- Đối tượng tìm được: IP, tài khoản, tệp, hash. Tối đa 100 cho mỗi cảnh báo.
CREATE TABLE alert_observable (
  alert_id bytea NOT NULL REFERENCES alert ON DELETE CASCADE,
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 64), -- Tên trường OCSF, ví dụ file.hash.sha256.
  type_id smallint NOT NULL, -- Loại theo OCSF: 2 IP, 4 tài khoản, 7 tên tệp, 8 hash, 99 khác.
  value text NOT NULL CHECK (length(value) BETWEEN 1 AND 512), -- 512 ký tự để dòng chỉ mục không vượt giới hạn 2.704 byte của PostgreSQL.
  PRIMARY KEY (alert_id, name, value)
);
CREATE INDEX alert_observable_value ON alert_observable (lower(value)); -- Tìm đúng giá trị, không phân biệt hoa thường.

-- Lịch sử trạng thái. Chỉ thêm, không sửa.
CREATE TABLE alert_status_change (
  alert_id bytea NOT NULL REFERENCES alert ON DELETE CASCADE,
  status_seq bigint NOT NULL CHECK (status_seq > 1), -- Giá trị của alert.status_seq sau lần đổi.
  from_status text NOT NULL,
  to_status text NOT NULL,
  reason text NOT NULL CHECK (length(reason) <= 500), -- Lý do một dòng, rỗng khi người đổi không ghi.
  changed_by uuid NOT NULL, -- user_id.
  changed_by_name text NOT NULL, -- Tên đăng nhập lúc đổi, để vẫn đọc được khi tài khoản đã bị xoá.
  changed_at timestamptz NOT NULL,
  PRIMARY KEY (alert_id, status_seq),
  CHECK (to_status <> 'false_positive' OR btrim(reason, E' \t\n\u000B\f\r\u0085\u00A0\u1680\u2000\u2001\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009\u200A\u2028\u2029\u202F\u205F\u3000') <> ''), -- Lý do của "Cảnh báo sai" dùng để sửa luật, nên không được trống (mục 5.2). Chuỗi là mọi khoảng trắng mà Go cắt; btrim không tham số chỉ cắt dấu cách. Thêm bằng migration 00002.
  CHECK ((from_status, to_status) IN ( -- Các bước chuyển của 04.3 mục 9.12. Không có đường về Mới.
    ('new', 'in_progress'), ('new', 'resolved'), ('new', 'false_positive'),
    ('in_progress', 'resolved'), ('in_progress', 'false_positive'),
    ('resolved', 'in_progress'), ('false_positive', 'in_progress')))
);

-- Vị trí đọc topic, ghi cùng giao dịch với dữ liệu (mục 3.4).
CREATE TABLE alert_position (
  topic text NOT NULL,
  partition integer NOT NULL,
  next_offset bigint NOT NULL CHECK (next_offset >= 0), -- Offset kế tiếp cần đọc. 0: chưa đọc gì.
  PRIMARY KEY (topic, partition)
);

-- Bản ghi không đọc được. Giữ nguyên byte để sửa lỗi xong thì xử lý lại (mục 3.5).
CREATE TABLE alert_reject (
  topic text NOT NULL,
  partition integer NOT NULL,
  record_offset bigint NOT NULL,
  error_code text NOT NULL, -- Mã trong recordcontract, ví dụ INVALID_PAYLOAD, hoặc DATABASE_REJECTED (mục 3.5).
  record_key bytea, -- NULL: bản ghi không có key.
  headers jsonb NOT NULL, -- Mảng {key, value}, value dạng base64. Cần để giải mã lại đúng khuôn.
  payload bytea NOT NULL,
  payload_sha256 bytea NOT NULL CHECK (octet_length(payload_sha256) = 32), -- Topic bị tạo lại thì offset đếm lại từ 0; mã băm phân biệt bản ghi mới với bản ghi cũ cùng offset.
  rejected_at timestamptz NOT NULL,
  PRIMARY KEY (topic, partition, record_offset, payload_sha256) -- Đọc lại cùng bản ghi thì không tạo dòng thứ hai.
);
```

Quyền của role runtime:

```sql
GRANT USAGE ON SCHEMA public TO alert_management_runtime;
GRANT SELECT, INSERT, UPDATE, DELETE ON alert TO alert_management_runtime; -- DELETE cho việc xoá theo hạn lưu. Bảng con bị xoá theo bằng khoá ngoại nên không cần quyền riêng.
GRANT SELECT, INSERT, UPDATE ON alert_agent, alert_position TO alert_management_runtime;
GRANT SELECT, INSERT ON alert_occurrence, alert_event, alert_observable, alert_status_change TO alert_management_runtime; -- Không UPDATE, DELETE: sổ và lịch sử là sự thật đã ghi.
GRANT SELECT, INSERT, DELETE ON alert_reject TO alert_management_runtime; -- DELETE sau khi xử lý lại được, hoặc quá 30 ngày.
```

Bảng `audit_events` có cột `details` và quyền chỉ thêm, theo thư viện kiểm toán chung (06.23), giống Event Search.

**Hạn lưu.** Cảnh báo giữ 365 ngày (04.3 mục 12.2) tính từ `last_received_at`, không phân biệt trạng thái. Hạn đặt được tối đa 400 ngày (mục 12). Mỗi giờ xoá các dòng quá hạn, 500 dòng một giao dịch, dùng `FOR UPDATE SKIP LOCKED` để không chờ người đang xử lý. Mỗi đợt xoá `alert_reject` trước rồi tới `alert`, cùng thứ tự khoá với `rejects retry`. Mỗi đợt có xoá thì ghi một dòng kiểm toán với số lượng. Topic `alert` đặt `retention.ms` 7 ngày và `segment.ms` 1 ngày ở `provision.sh` (mục 1.3).

## 5. Xử lý cảnh báo

### 5.1 Trạng thái

```text
          ┌──────────────► Đã xử lý ─────┐
          │                   ▲          │ mở lại
  Mới ────┼──► Đang xử lý ────┤ ◄────────┤
          │                   ▼          │ mở lại
          └──────────────► Cảnh báo sai ─┘
```

Không có đường về Mới, và không đi thẳng từ Đã xử lý sang Cảnh báo sai: phải mở lại trước, để lịch sử có người chịu trách nhiệm cho lần đổi ý đó. Bảng `alert_status_change` tự từ chối bước chuyển sai, nên lỗi trong Go cũng không ghi được lịch sử sai.

### 5.2 Đổi trạng thái

Một yêu cầu đổi từ 1 tới 100 cảnh báo sang cùng một trạng thái. Với mỗi cảnh báo, console gửi `status_seq` mà người dùng đang nhìn thấy.

```sql
-- (1) Khoá các dòng theo alert_id tăng dần, để hai yêu cầu chồng nhau không khoá chéo.
-- FOR NO KEY UPDATE vẫn cho giao dịch nhận bản tin thêm dòng ở các bảng con.
SELECT a.alert_id, a.status, a.status_seq
FROM alert AS a
WHERE a.alert_id = ANY ($1::bytea[])
  AND ($2::boolean OR EXISTS ( -- $2: người gọi có toàn bộ nhóm. $3: các nhóm được cấp.
    SELECT 1 FROM alert_agent AS m WHERE m.alert_id = a.alert_id AND m.group_id = ANY ($3::uuid[])))
ORDER BY a.alert_id
FOR NO KEY UPDATE OF a;

-- (2) Đổi trạng thái của các dòng đã qua mọi phép kiểm. Trả cả giá trị mới để ghi lịch sử.
UPDATE alert SET
  status = $2, status_seq = status_seq + 1, status_changed_at = now(),
  events_at_close = CASE WHEN $2 IN ('resolved', 'false_positive') THEN event_count END,
  messages_at_close = CASE WHEN $2 IN ('resolved', 'false_positive') THEN message_count END
WHERE alert_id = ANY ($1::bytea[])
RETURNING alert_id, status_seq;
```

**Lý do.** Chuyển sang "Cảnh báo sai" bắt buộc có lý do, vì đó là căn cứ để sửa luật. Bỏ khoảng trắng hai đầu mà rỗng thì trả `INVALID_ARGUMENT` (`ALERT_REASON_REQUIRED`) trước khi mở giao dịch. Các bước chuyển khác thì lý do để trống được. **Đã chốt** (người dùng, 23/12/2026, Q16).

Giữa hai câu, Go kiểm từng cảnh báo theo thứ tự:

| Kiểm | Mã | Ví dụ |
| --- | --- | --- |
| Có trong kết quả câu (1) | `ALERT_NOT_FOUND` | Đã bị xoá theo hạn, hoặc ngoài phạm vi nhóm. Không nói rõ là trường hợp nào |
| Người gọi được đổi, không chỉ được xem | `ALERT_VIEW_ONLY` | Người bị giới hạn nhóm bấm "Đang xử lý" trên cảnh báo tình trạng (mục 6.1) |
| `status_seq` bằng số người dùng gửi | `ALERT_CHANGED` | Bình bấm sau An |
| Trạng thái hiện tại khác trạng thái mới | Không phải lỗi | Bỏ qua cảnh báo đó, không ghi lịch sử |
| Bước chuyển có trong bảng | `ALERT_TRANSITION_INVALID` | Đã xử lý sang Cảnh báo sai |

**Có một mã lỗi thì cả yêu cầu không đổi gì**, và phản hồi liệt kê mã của từng cảnh báo. Đổi một phần thì người dùng phải tự dò xem cái nào đã đổi. Phép kiểm `status_seq` đứng trước phép so trạng thái: hai người cùng bấm "Đang xử lý" thì người sau phải biết việc đã có người nhận.

Sau đó, trong cùng giao dịch, ghi một dòng `alert_status_change` và một dòng kiểm toán cho mỗi cảnh báo đã đổi. Kiểm toán lỗi thì huỷ tất cả và trả 503. Yêu cầu bị từ chối thì huỷ giao dịch này, rồi ghi một dòng kiểm toán thất bại bằng giao dịch riêng (06.23 mục 4). Lý do là một dòng tối đa 500 ký tự, chỉ nằm ở lịch sử trạng thái; kiểm toán và log không chép lại nội dung người dùng tự gõ (06.23 mục 4).

### 5.3 Cảnh báo đã đóng còn tiếp diễn

04.3 quy định hệ thống không tự mở lại. Hệ quả là một cuộc tấn công chưa dứt có thể nằm khuất trong danh sách đã đóng, tới khi cửa sổ gộp mới bắt đầu và sinh cảnh báo mới, mặc định tối đa 24 giờ.

Điều kiện "còn tiếp diễn" là `status = 'resolved'` và `message_count > messages_at_close`. Console luôn hiện số đếm này ở đầu trang Cảnh báo, kể cả khi đang lọc theo cách khác, bấm vào thì ra danh sách (người dùng, 23/12/2026, Q8). Để riêng trong một bộ lọc thì không ai nhìn tới. Không so giờ nhận với giờ đóng, vì một bản tin bắt đầu giao dịch trước nhưng commit sau lúc đóng sẽ bị bỏ sót.

Mỗi cảnh báo trả về còn mang cờ `still_active`, tính bằng đúng điều kiện trên, để trang danh sách đầy đủ và trang chi tiết cũng chỉ ra được (**đề xuất của người viết, chưa chốt**). Chỉ nhìn `events_after_close` thì không đủ: cảnh báo đã chạm trần kết quả nhận thêm bản tin mang số lần 0, nên số đó đứng ở 0 dù cuộc tấn công chưa dứt.

"Cảnh báo sai" không vào danh sách này: luật còn khớp tiếp là điều đã biết trước. Trang chi tiết vẫn hiện số lần tăng thêm.

## 6. Đọc cảnh báo

### 6.1 Phạm vi nhóm

Người có toàn bộ nhóm thấy mọi cảnh báo. Người có danh sách nhóm thấy cảnh báo có **ít nhất một** bản cài thuộc các nhóm đó. Cảnh báo không gắn bản cài nào, ví dụ khoá tài khoản, chỉ người có toàn bộ nhóm mới thấy.

**Ngoại lệ: cảnh báo tình trạng phát hiện** (**đã chốt**, người dùng, 24/12/2026). Cảnh báo nguồn `system`, không gắn bản cài và có `rule_id` là luật "Tình trạng phát hiện" ([06.16 mục 8.3](16-detection-engine-va-luat.md)) thì ai có `alerts.read` đều thấy, trong danh sách, số đếm và chi tiết: chúng không mang dữ liệu của Máy nào, và người trực cần biết luật đang lỗi hay chậm. Người bị giới hạn nhóm chỉ xem; đổi trạng thái thì trả `ALERT_VIEW_ONLY` và cả yêu cầu không đổi gì, vì trạng thái là chung cho mọi nhóm.

**Cùng ngoại lệ cho cảnh báo kết nối SIEM** ([06.22 mục 8](22-integration-service.md#8-cảnh-báo-hệ-thống), tự duyệt, 28/12/2026): hai luật `integration.siem_*` ở mục 3.2 ai có `alerts.read` cũng thấy, và người giới hạn nhóm chỉ xem. Chúng nói về đường ra của cả hệ thống, không về Máy nào. Danh sách `rule_id` được xem chung là `alertcontract.GlobalRuleIDs()`.

Trong chi tiết, danh sách Máy và sự kiện chỉ gồm phần thuộc phạm vi, kèm câu "còn Máy ngoài phạm vi của bạn" khi có bản cài mà người xem không thấy dòng nào. Số lần và đối tượng là của cả cảnh báo. Ở bản 01/04 mọi tài khoản có toàn bộ nhóm (04.3 mục 15), nên chỗ này mới là khung; phần còn để ngỏ ở việc mở 3.

### 6.2 Danh sách và tìm

Sắp theo `last_received_at`, mới nhất trước. Không sắp theo giờ phát sinh vì một Máy sai đồng hồ năm 2031 sẽ đứng đầu danh sách mãi, và sự kiện gửi bù của ba ngày trước cần hiện ngay lúc nó tới.

| Bộ lọc | Nghĩa |
| --- | --- |
| `status`, `severity`, `source` | Một hoặc nhiều giá trị, cách nhau bằng dấu phẩy |
| `still_active` | `true`: chỉ cảnh báo đã xử lý nhưng còn tiếp diễn |
| `rule_id` | Một luật, kể cả luật hệ thống ở mục 3.2 |
| `machine_id` | API Gateway hỏi Agent Management các bản cài của Máy rồi lọc theo mọi bản cài đó, chỉ tính các dòng thuộc phạm vi. Máy cài lại Agent trong ngày có hai cảnh báo thì cả hai cùng hiện ([06.16 việc mở 8](16-detection-engine-va-luat.md)). Máy mà người xem không mở được, không có hoặc chưa có bản cài thì kết quả rỗng (việc mở 10) |
| `group_id` | Nhóm lúc nhận sự kiện, phải thuộc phạm vi, nếu không thì 403. Gồm cả nhóm con, xem đoạn dưới |
| `time_basis`, `from`, `to` | `received` (mặc định): cảnh báo nhận bản tin trong khoảng. `event`: có sự kiện phát sinh trong khoảng. Cả hai tính theo phần giao nhau. Không truyền thì không giới hạn giờ |
| `q` | Từ 2 tới 200 ký tự. Một phần tên luật hoặc tên Máy, hoặc **đúng cả** IP, hash, tài khoản, thực thể |

Cảnh báo phải khớp mọi bộ lọc được đặt. Bộ lọc chỉ thu hẹp phạm vi nhóm của người gọi: `machine_id`, `group_id` và phần tên Máy của `q` chỉ nhìn các dòng `alert_agent` thuộc phạm vi.

**Lọc theo nhóm cha** ([LLD 9.3 mục 23.4](09-03-gui-xuong-agent.md#234-lọc-theo-nhóm-cha), đã duyệt). Chọn một nhóm là chọn nhóm đó và mọi nhóm bên dưới, trong phạm vi của người xem, gồm cả nhóm con đã xoá trong 460 ngày gần nhất. API Gateway gọi `ResolveGroupFilter` của Agent Management rồi gửi danh sách ID, tối đa 2.000 nhóm; Alert Management lọc bằng `group_id = ANY (…)`, vẫn kèm điều kiện phạm vi. `AlertFilter.group_id` của API Gateway bản cũ được hiểu là danh sách một nhóm. Chọn nhóm gốc là không lọc theo nhóm.

Alert Management phải nâng cấp **trước** API Gateway, và lùi bản thì lùi **sau**. Bản cũ bỏ qua danh sách nhóm nó không biết và trả cảnh báo của mọi nhóm trong phạm vi, mà không ai biết là bộ lọc không chạy.

Câu đọc khi lọc trạng thái chưa đóng, có tìm và ở trang thứ hai. Go chỉ nối đoạn `AND` của bộ lọc được dùng; tên cột và phép so là hằng trong mã, giá trị luôn đi bằng tham số. Điều kiện phạm vi luôn có mặt với cùng một dạng `$1 OR nhóm`, kể cả cho người có toàn bộ nhóm, nên không có nhánh nào để quên.

```sql
SELECT a.alert_id, a.source, a.rule_id, a.rule_version, a.title, a.attack, a.severity_id, a.risk_score,
  a.entity_fields, a.entity_value, a.event_count, a.partial, a.first_seen_at, a.last_seen_at, a.last_received_at,
  a.status, a.status_seq, a.event_count - a.events_at_close AS events_after_close,
  (a.status = 'resolved' AND a.message_count > a.messages_at_close) AS still_active, -- Đúng điều kiện ở mục 5.3.
  -- DISTINCT vì một bản cài đổi nhóm giữa cửa sổ, hoặc có cả bản tin khuôn cũ, thì có hai dòng.
  (SELECT count(DISTINCT m.agent_id) FROM alert_agent AS m
   WHERE m.alert_id = a.alert_id AND ($1::boolean OR m.group_id = ANY ($2::uuid[]))) AS agent_count,
  (SELECT m.hostname FROM alert_agent AS m
   WHERE m.alert_id = a.alert_id AND ($1::boolean OR m.group_id = ANY ($2::uuid[]))
   ORDER BY m.last_seen_at DESC, m.agent_id LIMIT 1) AS latest_hostname
FROM alert AS a
WHERE ($1::boolean OR EXISTS ( -- $1: người gọi có toàn bộ nhóm. $2: các nhóm được cấp.
    SELECT 1 FROM alert_agent AS m WHERE m.alert_id = a.alert_id AND m.group_id = ANY ($2::uuid[])))
  AND a.status = ANY ($3::text[]) AND a.status IN ('new', 'in_progress') -- Vế sau lặp lại điều kiện của chỉ mục alert_open để PostgreSQL dùng được nó.
  AND a.alert_id IN ( -- Gom ID từ từng nơi rồi mới đọc cảnh báo, nhanh hơn thử từng cảnh báo với ba phép OR.
    SELECT alert_id FROM alert WHERE title ILIKE $4 OR lower(entity_value) = lower($5) -- $4 là '%…%' đã thoát ký tự %, _ và \.
    UNION SELECT alert_id FROM alert_agent
      WHERE hostname ILIKE $4 AND ($1::boolean OR group_id = ANY ($2::uuid[])) -- Thiếu vế sau thì dò được tên Máy của nhóm khác trong cảnh báo chạm hai nhóm.
    UNION SELECT alert_id FROM alert_observable WHERE lower(value) = lower($5))
  AND (a.last_received_at, a.alert_id) < ($6::timestamptz, $7::bytea) -- Trang sau: từ dòng cuối của trang trước.
ORDER BY a.last_received_at DESC, a.alert_id DESC
LIMIT 51; -- Một dòng dư để biết còn trang sau.
```

Trang mặc định 50, tối đa 100, bằng trần của một lần đổi trạng thái. Con trỏ trang chỉ chứa khoá sắp xếp; phạm vi và bộ lọc kiểm lại ở mọi trang. Trong lúc lật trang, cảnh báo vừa có bản tin mới nhảy lên trang đầu; lần tự làm mới 30 giây sẽ hiện nó. Mỗi câu đọc có `statement_timeout` 5 giây.

**Số đo** trên 1 triệu cảnh báo, tương đương 2.700 cảnh báo mới mỗi ngày trong 365 ngày, PostgreSQL 16 trên máy phát triển, một tiến trình đọc:

| Câu | Thời gian |
| --- | --- |
| Danh sách mặc định (chưa đóng), trang đầu | 2 ms |
| Mọi trạng thái, trang đầu | 0,3 ms |
| Cảnh báo của một Máy | 6 ms, 0,1 ms khi Máy chỉ có một cảnh báo |
| Phạm vi một nhóm: chưa đóng, mọi trạng thái | 3–18 ms, 10–70 ms |
| Tìm chuỗi không có ở đâu cả | 0,9 giây |
| Đếm theo mức độ và trạng thái, toàn bộ | 68 ms |

Tìm chậm nhất vẫn dưới một giây nên không thêm `pg_trgm`.

### 6.3 Đếm

`CountAlerts` trả số cảnh báo theo từng cặp trạng thái và mức độ, cùng số cảnh báo đã xử lý nhưng còn tiếp diễn, trong khoảng giờ, nhóm và phạm vi của người gọi. Đây là số liệu "tình hình xử lý". Dashboard tổng quan đặt ở đâu vẫn theo 04.3 mục 17 việc mở 14; API này dùng được cho mọi cách bố trí.

### 6.4 Chi tiết và sự kiện

Chi tiết trả hồ sơ, tối đa 1.000 bản cài, tối đa 50 sự kiện mẫu trong phạm vi người xem (ID, bản cài, giờ phát sinh, hạn lưu và `disposition_id`), đối tượng, lịch sử trạng thái và nhịp xuất hiện (số lần theo từng bản tin, 200 bản tin gần nhất). Mỗi bản cài một dòng, theo lần thấy muộn nhất trong phạm vi, kể cả khi nó đổi nhóm giữa cửa sổ gộp. Các câu đọc của một chi tiết chạy trong cùng một ảnh chụp database, nên số lần khớp với nhịp xuất hiện dù bản tin mới tới giữa chừng. Phiên bản, mô tả và mã MITRE đã có trong hồ sơ, không phải hỏi Detection engine.

Bảng "Sự kiện mẫu" trên trang chi tiết nói lớp bảo vệ trên máy đã làm gì với từng sự kiện: 2 "Đã chặn", 3 "Đã cách ly", 5 "Đã xoá", 15 "Chỉ ghi nhận"; sự kiện không ghi thì "Chưa biết". Cột này hiện với cảnh báo nguồn `ENDPOINT` và với cảnh báo khác có ít nhất một sự kiện mang giá trị.

04.3 mục 9.12 bước 3 yêu cầu mỗi Máy có tên, IP, nhóm và người dùng. Tên và nhóm có trong hồ sơ, người dùng là đối tượng loại tài khoản. **IP của Máy** chưa có ở đâu trong hệ thống: Agent không khai và envelope không mang. **Đã chốt** (người dùng, 22/12/2026): Agent Gateway ghi IP nguồn của kết nối vào `agent.status`, console ghi rõ đây là "IP kết nối" vì sau NAT nó là IP của NAT (việc mở 9).

Cảnh báo nguồn IoC có thêm `ioc`: loại, giá trị và tên các danh sách có giá trị đó lúc khớp. Alert Management chép từ trường `edr.ioc` của bản tin vào hồ sơ, không hỏi Detection engine lúc đọc, nên chi tiết vẫn đủ sau khi IoC bị thu hồi hay danh sách bị xoá. Nhiều bản tin của một cảnh báo thì loại và giá trị giữ của bản tin đầu; tên danh sách là hợp của các bản tin theo thứ tự tới trước, tối đa 5. API Gateway trả `ioc` là đối tượng hoặc `null`; Console hiện và dẫn sang trang IoC như 06.17 mục 8.

Alert Management không lưu IP. Agent Management giữ IP kết nối gần nhất của từng bản cài (nguồn và hợp đồng ở [06.1](01-giao-tiep-agent-server.md), "IP kết nối của Máy"), API Gateway hỏi một lượt bằng `GetConnectionIps` cho các bản cài của chi tiết, rồi trả `agents[].connection_ip`. Vì vậy đó là IP của đường nối gần nhất, không phải IP lúc sự kiện xảy ra. Chuỗi rỗng là máy chủ chưa biết; `null` là lần này không đọc được (Agent Management dừng, hoặc quá 2 giây), và chi tiết vẫn mở như thường. Console hiện hai trường hợp bằng hai chữ khác nhau: "Chưa biết" và "Chưa đọc được". Cách lưu và đọc này, cùng hạn 2 giây, là **đề xuất của người viết, chưa chốt**.

Sự kiện đọc riêng, sau chi tiết, qua `GET /alerts/{alert_id}/events`:

```text
Console ──► API Gateway ──► Alert Management: cảnh báo có trong phạm vi không, sự kiện mẫu nào
                        ──► Agent Management: phạm vi bị chặn sau khôi phục
                        ──► Event Search:     nội dung của tối đa 50 sự kiện, theo ID kèm giờ phát sinh
```

Chi tiết cảnh báo vẫn mở được khi kho sự kiện hay Agent Management dừng: lỗi chỉ hiện ở bảng sự kiện, kèm nút đọc lại.

Event Search áp nguyên hợp đồng đọc của [06.4 mục 5](04-luoc-do-su-kien.md), phạm vi nhóm và kiểm toán đọc như mọi lượt tra cứu. Giờ phát sinh chỉ để thu hẹp chỗ tìm, không phải điều kiện cấp quyền: các bản sao của một sự kiện có cùng giờ phát sinh nên lần ghi đầu không bị sót.

| 50 sự kiện, kho 118 triệu dòng, trần 256 MiB | Thời gian | Bộ nhớ |
| --- | --- | --- |
| Chỉ có ID | 6,3 giây | 190 MiB |
| ID kèm giờ phát sinh, sự kiện liền nhau | 0,04 giây | 18 MiB |
| ID kèm giờ phát sinh, sự kiện rải nhiều ngày | 0,05 giây | 24 MiB |

Mỗi sự kiện còn mang `quarantine_item_id`: mã mục cách ly mà sự kiện nói tới, đọc từ `edr.item_id` ([LLD 9.4 mục 8.2](09-04-ket-qua-bao-ve-tai-may.md#82-chuẩn-hoá-sang-ocsf)). Có ở phát hiện mà Agent đã cách ly tệp, và ở sự kiện cách ly hay khôi phục. `null` khi sự kiện không nói tới mục nào, Agent bản cũ không gửi, mã sai khuôn, hoặc chưa đọc được sự kiện. Mã này không cho biết tệp còn trong khu cách ly hay không; Console hỏi `GET /quarantine` lúc mở hộp khôi phục.

Lấy mã này phải mở JSON của các sự kiện được hỏi, nên câu đọc nặng hơn bảng trên. Đo ngày 26/12/2026 trên 2 triệu dòng, JSON trung bình 816 byte: 50 sự kiện liền nhau mất 0,02 giây và 16 MiB; 50 sự kiện rải nhiều ngày mất 0,08–0,11 giây và 48–64 MiB.

Mỗi sự kiện mẫu hiện một trong ba tình trạng: đọc được; **đã quá hạn lưu** khi Event Search không trả và `expires_at` đã qua; hoặc **chưa đọc được** khi còn hạn mà Event Search không trả, thường do đang bị chặn sau khôi phục. Hồ sơ cảnh báo vẫn còn đủ các trường chính trong cả ba trường hợp. API Gateway kết luận tình trạng và trả ở trường `state` (`readable`, `expired`, `unreadable`). Vì Event Search ẩn dòng sớm hơn hạn một khoảng lệch đồng hồ, Gateway coi là đã quá hạn khi `expires_at` còn dưới 1 phút (**đề xuất của người viết, chưa chốt**).

Hồ sơ giữ 50 sự kiện mẫu tính trên mọi nhóm, nên người bị giới hạn nhóm có thể không thấy mẫu nào dù cảnh báo có sự kiện của họ; khi đó cảnh báo do luật sinh ra vẫn mời "Xem tất cả". Trình duyệt chưa đọc được nội dung thì chỉ ghi "đã quá hạn lưu" khi hạn đã qua hơn 5 phút theo đồng hồ của nó (**đề xuất của người viết, chưa chốt**). "Xem tất cả" không có cột xử lý tại máy vì sổ khớp không lưu `disposition_id` (việc mở 13).

Cảnh báo có số lần lớn hơn số sự kiện mẫu thì nút "Xem tất cả" gọi `GET /alerts/{alert_id}/matches`: API Gateway kiểm cảnh báo có trong phạm vi, lấy một trang 50 dòng từ `ListMatches` của Detection engine (06.16 mục 10) rồi đọc nội dung cùng cách trên. `ListMatches` chỉ trả dòng thuộc phạm vi người gọi (mục 1.3, thay đổi 5). Sổ khớp dọn dòng một ngày sau khi sự kiện hết hạn lưu, và cảnh báo không do luật sinh ra không có dòng nào; Console nói rõ điều đầu.

Mỗi dòng ở bảng Máy có liên kết "Mở trong Sự kiện", điền sẵn bản cài và khoảng từ 15 phút trước lần đầu tới 15 phút sau lần cuối; khoảng dài hơn 30 ngày thì giữ 30 ngày gần lần cuối.

## 7. Xuất STIX và CEF

Người dùng chọn tối đa 100 cảnh báo và một khuôn. Alert Management đọc hồ sơ theo phạm vi trong một ảnh chụp kho, dựng tệp theo đúng thứ tự người dùng chọn, ghi kiểm toán (khuôn, số lượng, danh sách `alert_id`) rồi mới trả. Số Máy, tên Máy và kết quả xử lý tại máy chỉ lấy từ phần người xuất được xem; đối tượng và giá trị IoC là của cả cảnh báo, giống trang chi tiết. Có cảnh báo ngoài phạm vi thì từ chối cả yêu cầu với `ALERT_NOT_FOUND`. Tệp quá 8 MiB thì trả `EXPORT_TOO_LARGE` và console đề nghị chọn ít cảnh báo hơn; giới hạn gRPC của riêng RPC này đặt 9 MiB ở cả hai đầu, vì mặc định 4 MiB sẽ cắt trước với mã lỗi khó hiểu.

**CEF**, mỗi cảnh báo một dòng. Dòng do `alertcontract.BuildCEF` dựng, cùng hàm với phần gửi SIEM ([06.22 mục 7](22-integration-service.md#7-dòng-gửi-siem)):

```text
CEF:0|EDR Server|EDR Server|1.0|0190f3c2-…|IP đăng nhập sai quá 10 lần|8|cs1Label=AlertID cs1=5f0c… start=1797757200000 end=1797757470000 cnt=13 src=192.0.2.10 dhost=KT-05 cn1Label=HostCount cn1=3 cs4Label=Hosts cs4=KT-05,KT-07,KT-09 cat=rule cs2Label=Status cs2=in_progress cs3Label=MITRE cs3=T1110
```

| Phần | Lấy từ |
| --- | --- |
| Mức độ 0–10 | OCSF 2, 3, 4, 5 thành 3, 5, 8, 10 |
| `cs1` | `alert_id`. Không dùng `externalId` vì trường đó chỉ nhận 40 ký tự |
| `src`, `suser`, `fname`, `filePath`, `fileHash` | Đối tượng `src_endpoint.ip`, `user.name`, `file.name`, `file.path`, `file.hash.sha256`. Nhiều giá trị cùng tên thì lấy giá trị nhỏ nhất khi so từng byte, để xuất hai lần ra cùng dòng. `src` chỉ nhận IPv4, IPv6 vào `c6a2`; địa chỉ đích không vào `src` |
| `dhost` | Tên Máy thấy gần nhất trong phạm vi |
| `cn1`, nhãn `HostCount` | Số bản cài khác nhau trong phạm vi người xuất. Đếm đủ, kể cả khi quá 100 Máy. Cảnh báo không gắn Máy thì bỏ. **Đã chốt** (người dùng, 27/12/2026, Q31) |
| `cs4`, nhãn `Hosts` | Tối đa 10 tên Máy khác nhau trong phạm vi, mới thấy trước, ngăn bằng dấu phẩy; dấu phẩy trong tên thành dấu cách; bản cài chưa có tên bị bỏ. Chọn trong 100 Máy thấy gần nhất. **Đã chốt** (người dùng, 27/12/2026, Q31) |
| `cs5`, nhãn `IoC` | Giá trị chỉ dấu đã khớp, đầy đủ; chỉ cảnh báo nguồn `ioc`. **Đã chốt** (người dùng, 27/12/2026, Q31) |
| `act` | `disposition_id` của sự kiện mẫu muộn nhất trong phạm vi có giá trị này; chỉ cảnh báo tại máy mới có |
| Thoát ký tự | Phần đầu: `\` và dấu gạch đứng; xuống dòng và ký tự điều khiển thành dấu cách. Phần sau: `\`, `=`, xuống dòng viết thành `\r`, `\n`; ký tự điều khiển khác thành dấu cách. Sót xuống dòng thì tên luật chèn được một dòng CEF giả |
| Trần | 8.000 byte một dòng; quá thì bỏ cả trường theo thứ tự ở [06.22 mục 7.3](22-integration-service.md#73-trần). `cs1` và `cn1` luôn còn |

Trường không có giá trị thì bỏ cả khoá lẫn nhãn. Các quy tắc lấy giá trị trong bảng là **đề xuất của người viết, chưa chốt**.

Phần gửi SIEM của Phase 5 cũng viết bằng Go và dùng lại hàm dựng này ([ADR 0017](../adr/0017-gui-siem-bang-go-trong-integration-service.md)). Dòng gửi SIEM khác dòng của tệp xuất: có `externalId` (ID bản tin), không có `cs2`, và số liệu là của bản tin chứ không phải của cả cảnh báo (06.22 mục 7.2). Bộ mẫu ở `internal/contract/alertcontract/testdata/cef/`: mỗi mẫu gồm một bản tin, dòng của tệp xuất (`.cef`) và dòng gửi SIEM (`.siem.cef`). Mẫu có tên luật chứa dấu gạch đứng và xuống dòng, đường dẫn Windows, IPv6, tiếng Việt, cảnh báo trên 15 Máy và cảnh báo IoC.

**STIX 2.1**, một `bundle` cho cả lần xuất:

| Đối tượng STIX | Ứng với | ID sinh từ |
| --- | --- | --- |
| `sighting` | Một cảnh báo: `first_seen`, `last_seen`, `count` | `alert_id` |
| `indicator` | Luật và phiên bản, là đích của `sighting_of_ref`. `pattern` chỉ ghi ID và phiên bản luật, không lộ truy vấn | `rule_id` và phiên bản |
| `attack-pattern`, `relationship` kiểu `indicates` | Mã MITRE của luật | Mã MITRE; cặp luật và mã |
| `identity` loại `system` | Máy, trong `where_sighted_refs`. Tối đa 100 Máy thấy gần nhất mỗi cảnh báo | `agent_id` |
| `observed-data` cùng `ipv4-addr`, `ipv6-addr`, `file`, `user-account` | Đối tượng của cảnh báo. Không có đối tượng nào thì bỏ `observed-data`, vì STIX bắt nó phải có ít nhất một | `alert_id`; giá trị đối tượng |

Quy tắc dựng đối tượng (**đề xuất của người viết, chưa chốt**):

- ID là UUIDv5. Đối tượng quan sát được dùng không gian do STIX 2.1 quy định trên JSON chuẩn hoá của thuộc tính nhận diện, nên công cụ khác tính ra cùng ID; các đối tượng còn lại dùng một không gian riêng của EDR Server.
- `indicator` tên "Luật EDR <rule_id> phiên bản <n>", `pattern_type` là `edr-rule`. Không mang tên luật, để cùng ID, cùng `modified` thì cùng nội dung.
- `identity` lấy tên Máy theo cảnh báo nhận bản tin muộn nhất trong lần xuất và lấy giờ đó làm `modified`; Máy chưa có tên thì dùng ID bản cài.
- `observed-data` gồm `ipv4-addr`, `ipv6-addr` (cả nguồn lẫn đích), `user-account` và `file` theo tên tệp hoặc SHA-256. Đường dẫn và đối tượng khác không có khuôn STIX tương ứng thì bỏ.
- `count` chặn ở 999.999.999 và `number_observed` ít nhất là 1, theo giới hạn của STIX.

`labels` của `sighting` mang mức độ và trạng thái; `external_references` mang `alert_id`. ID sinh cố định (UUIDv5) nên xuất hai lần rồi nạp vào TIP không thành hai bản, và 100 cảnh báo của một luật dùng chung một `indicator`. STIX coi cùng ID, cùng `modified` là cùng nội dung, nên `modified` của `sighting` và `observed-data` là lần muộn hơn giữa bản tin cuối và lần đổi trạng thái cuối. `indicator`, `attack-pattern` và `relationship` không đổi nội dung nên dùng một mốc cố định.

## 8. Module Go

```text
internal/contract/alertcontract   Message, Encode, NewRecord, Decode, công thức alert_id, bốn luật hệ thống (SystemAlert.Record cho bên gửi), dòng CEF (BuildCEF)
internal/contract/recordcontract  hai header edr-type, edr-version và sáu mã lỗi, dùng chung với agent.status
internal/contract/alertmanagementcontract  tuyến REST, mã lỗi, trần trang, tên trạng thái và nguồn, dùng chung với API Gateway và Identity & Access
internal/alertmanagement
  store.go          Apply, Reject, RetryReject, Purge, StoredPosition: SQL của phần nhận và xoá
  store_status.go   SetStatus: đổi trạng thái được cả hoặc không cái nào, kèm kiểm toán
  store_read.go     List, Get và điều kiện phạm vi nhóm: SQL của phần đọc
  store_count.go    Count: số cảnh báo theo trạng thái và mức độ
  filter.go         kiểm bộ lọc và dựng điều kiện WHERE của mục 6.2
  consumer.go       vòng đọc topic, thử lại, chọn vị trí bắt đầu
  metrics.go        số đo ở mục 12
  server.go         gRPC đọc: kiểm vai trò và tham số, gọi store, đổi lỗi sang mã
  server_status.go  gRPC SetAlertStatus
  server_count.go   gRPC CountAlerts
  server_export.go  gRPC ExportAlerts: kiểm vai trò và tham số, giới hạn cỡ tệp, kiểm toán
  store_export.go   Export: đọc hồ sơ để xuất; kiểm toán của việc xuất
  export.go         dựng tệp CEF (qua alertcontract.BuildCEF) và STIX từ hồ sơ, không chạm mạng hay database
  cli.go            rejects list, rejects retry
```

Hai giao diện giữ phần khó ở bên trong:

```go
// Decode đọc một bản ghi của topic alert, cả khuôn OCSF 2004 lẫn khuôn Phase 1
// (mục 3.1, 3.2). Bên gọi không cần biết bản ghi thuộc khuôn nào.
//
// Tham số r là bản ghi lấy từ Redpanda: header chọn khuôn, key được so với
// alert_id, value là JSON.
//
// Trả bản tin đã kiểm đủ mọi giới hạn, hoặc *RecordError mang một mã trong
// recordcontract.ErrorCodes. Mọi lỗi của hàm này là vĩnh viễn: đọc lại cùng bản ghi vẫn lỗi.
func Decode(r *kgo.Record) (Message, error)

// Apply cộng một bản tin vào hồ sơ và ghi vị trí đọc trong một giao dịch
// (mục 3.3). Gọi lại với cùng bản tin không làm thay đổi gì thêm.
//
// Tham số:
//   - ctx: huỷ thì giao dịch bị huỷ, bản tin sẽ được giao lại.
//   - at:  topic, partition, offset của bản ghi, và vị trí tiến trình này đang
//     giữ cho partition đó (tham số $4 ở bước 6).
//   - m:   bản tin từ Decode.
//
// Trả Created khi cảnh báo mới được tạo, Updated khi cộng vào cảnh báo cũ,
// Duplicate khi bản tin đã có trong sổ. Ba loại lỗi, bên gọi xử lý khác nhau:
//   - ErrPositionMoved: kho vừa được khôi phục hoặc bản khác đang đọc partition.
//     Không ghi gì. Bên gọi đóng consumer rồi vào lại group.
//   - SQLSTATE lớp 22 và 23: vĩnh viễn. Bên gọi chuyển sang Reject.
//   - Lỗi khác: tạm thời. Bên gọi thử lại, không bỏ qua.
func (s *Store) Apply(ctx context.Context, at Position, m alertcontract.Message) (Result, error)
```

ADR 0001 cần thêm container `alertmanagement` vào `depguard`: chỉ import `internal/contract`, `internal/platform` và mã sinh từ proto.

## 9. API, quyền và kiểm toán

### 9.1 gRPC

Hợp đồng đang chạy, chép từ `proto/edr/internal/alertmanagement/v1/alert_management.proto`. `make proto-sync` so khối này với tệp đó.

```proto
// Hợp đồng nội bộ API Gateway ↔ Alert Management (06.19 mục 9). API Gateway
// đã kiểm phiên và quyền qua Identity & Access rồi gọi qua mTLS nội bộ. Lỗi
// trả kèm ErrorInfo domain "alert-management.edr" và các reason ở
// internal/contract/alertmanagementcontract.
//
// Tệp này có phần đọc danh sách (đủ bộ lọc), chi tiết kèm sự kiện mẫu, đếm, đổi
// trạng thái và xuất tệp (06.19 mục 9.1).
syntax = "proto3";

package edr.internal.alertmanagement.v1;

import "google/protobuf/timestamp.proto";
import "edr/internal/agentmanagement/v1/agent_administration.proto";

// Mọi RPC áp phạm vi nhóm của actor: không có trong phạm vi thì coi như không có.
service AlertManagementService {
  // ListAlerts trả một trang cảnh báo trong phạm vi, mới nhận trước. Lỗi:
  // PERMISSION_DENIED khi actor thiếu hoặc sai, INVALID_ARGUMENT khi bộ lọc hay
  // cursor sai hoặc trang quá lớn (ALERT_PAGE_LIMIT), DEADLINE_EXCEEDED sau 5
  // giây (ALERT_QUERY_TIMEOUT), UNAVAILABLE khi PostgreSQL không trả lời.
  rpc ListAlerts(ListAlertsRequest) returns (ListAlertsResponse);
  // GetAlert trả hồ sơ đầy đủ. Lỗi như ListAlerts, thêm NOT_FOUND
  // (ALERT_NOT_FOUND) khi không có, đã xoá theo hạn hoặc ngoài phạm vi; không
  // nói rõ là trường hợp nào. Mỗi lần trả NOT_FOUND ghi một dòng kiểm toán,
  // không ghi được thì trả UNAVAILABLE.
  rpc GetAlert(GetAlertRequest) returns (GetAlertResponse);
  // CountAlerts đếm theo trạng thái và mức độ cho dashboard, và đếm cảnh báo đã
  // xử lý còn tiếp diễn cho đầu trang Cảnh báo. Lỗi như ListAlerts.
  rpc CountAlerts(CountAlertsRequest) returns (CountAlertsResponse);
  // SetAlertStatus đổi trạng thái 1 tới 100 cảnh báo, hoặc không đổi cái nào.
  // Có cảnh báo không đổi được thì trả OK với problems khác rỗng và không ghi
  // gì. Lỗi: PERMISSION_DENIED khi vai trò là Read-only, INVALID_ARGUMENT khi
  // danh sách rỗng, quá 100, trùng ID, lý do sai khuôn, thiếu lý do khi chuyển
  // sang FALSE_POSITIVE (ALERT_REASON_REQUIRED) hoặc actor thiếu tên đăng nhập,
  // UNAVAILABLE khi không ghi được kiểm toán.
  rpc SetAlertStatus(SetAlertStatusRequest) returns (SetAlertStatusResponse);
  // ExportAlerts dựng tệp CEF hoặc STIX 2.1 của 1 tới 100 cảnh báo và ghi kiểm
  // toán trước khi trả. Lỗi: PERMISSION_DENIED khi vai trò là Read-only,
  // INVALID_ARGUMENT khi danh sách rỗng, quá 100, trùng ID hoặc khuôn sai,
  // NOT_FOUND (ALERT_NOT_FOUND) khi có cảnh báo không có hoặc ngoài phạm vi (cả
  // yêu cầu bị từ chối), FAILED_PRECONDITION (EXPORT_TOO_LARGE) khi tệp quá 8
  // MiB, DEADLINE_EXCEEDED (ALERT_QUERY_TIMEOUT), UNAVAILABLE khi không đọc được
  // kho hoặc không ghi được kiểm toán. Câu trả lời tới 9 MiB, nên bên gọi phải
  // nới trần nhận của riêng lời gọi này.
  rpc ExportAlerts(ExportAlertsRequest) returns (ExportAlertsResponse);
}

// Trạng thái xử lý, cùng nghĩa với cột alert.status.
enum AlertStatus {
  ALERT_STATUS_UNSPECIFIED = 0; // Không hợp lệ trong bộ lọc, không có trong phản hồi.
  ALERT_STATUS_NEW = 1; // Mới: chưa ai nhận.
  ALERT_STATUS_IN_PROGRESS = 2; // Đang xử lý.
  ALERT_STATUS_RESOLVED = 3; // Đã xử lý.
  ALERT_STATUS_FALSE_POSITIVE = 4; // Cảnh báo sai.
}

// Nơi phát hiện, cùng nghĩa với cột alert.source.
enum AlertSource {
  ALERT_SOURCE_UNSPECIFIED = 0; // Không dùng trong phản hồi.
  ALERT_SOURCE_RULE = 1; // Luật trên server.
  ALERT_SOURCE_IOC = 2; // Khớp IoC (06.17).
  ALERT_SOURCE_ENDPOINT = 3; // Lớp bảo vệ trên máy báo lên.
  ALERT_SOURCE_SYSTEM = 4; // Chính EDR Server: đăng ký, nhân bản, khoá tài khoản, luật lỗi.
}

// Bộ lọc của danh sách (06.19 mục 6.2). Trường vắng mặt nghĩa là không lọc theo
// nó. Cảnh báo phải khớp mọi trường được đặt; trường có nhiều giá trị thì khớp
// một giá trị là đủ. Bộ lọc chỉ thu hẹp phạm vi của actor, không mở rộng được.
message AlertFilter {
  repeated AlertStatus statuses = 1; // Trạng thái cần lấy.
  repeated uint32 severity_ids = 2; // 2 đến 5 theo OCSF.
  repeated AlertSource sources = 3; // Nguồn phát hiện.
  bool still_active = 4; // true: chỉ cảnh báo đã xử lý nhưng còn tiếp diễn.
  string rule_id = 5; // UUID luật, rỗng là mọi luật.
  repeated string agent_ids = 6; // Mọi bản cài của một Máy, do API Gateway lấy từ Agent Management.
  string group_id = 7; // Nhóm lúc nhận sự kiện. Ngoài phạm vi thì kết quả rỗng.
  bool by_event_time = 8; // false: theo giờ nhận bản tin; true: theo giờ phát sinh.
  google.protobuf.Timestamp from = 9; // Cận dưới đóng, vắng mặt là không giới hạn.
  google.protobuf.Timestamp to = 10; // Cận trên mở, vắng mặt là không giới hạn.
  string query = 11; // Ô tìm, 2 tới 200 ký tự; rỗng là không tìm.
  // Các nhóm đã bung từ nhóm người dùng chọn (LLD 9.3 mục 23.4), rỗng là không lọc. Có mặt thì group_id bị
  // bỏ qua; group_id giữ cho API Gateway bản cũ.
  repeated string group_ids = 12;
}

// Yêu cầu một trang cảnh báo.
message ListAlertsRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check, kèm phạm vi nhóm.
  AlertFilter filter = 2; // Bộ lọc do người dùng chọn.
  uint32 limit = 3; // 0 dùng 50, tối đa 100.
  string cursor = 4; // Mốc phân trang mờ, không cấp quyền.
}

// Một trang cảnh báo.
message ListAlertsResponse {
  repeated Alert alerts = 1; // Mới nhận trước.
  string next_cursor = 2; // Rỗng khi hết trang.
}

// Các trường của một dòng danh sách.
message Alert {
  string alert_id = 1; // 64 ký tự hex.
  AlertSource source = 2; // Nơi phát hiện.
  string rule_id = 3; // Luật, hoặc luật hệ thống ở 06.19 mục 3.2.
  uint32 rule_version = 4; // Phiên bản cao nhất đã góp vào.
  string title = 5; // Tên luật.
  repeated string attack = 6; // Mã MITRE ATT&CK.
  uint32 severity_id = 7; // 2 đến 5 theo OCSF.
  uint32 risk_score = 8; // 0 đến 100.
  repeated string entity_fields = 9; // Trường dùng để gộp.
  string entity_value = 10; // Giá trị của các trường đó.
  uint64 event_count = 11; // Số lần xuất hiện của cả cảnh báo, kể cả phần ngoài phạm vi.
  bool partial = 12; // true: hiện "từ N lần trở lên".
  google.protobuf.Timestamp first_seen_at = 13; // Giờ phát sinh sớm nhất.
  google.protobuf.Timestamp last_seen_at = 14; // Giờ phát sinh muộn nhất.
  google.protobuf.Timestamp last_received_at = 15; // Giờ nhận bản tin gần nhất, khoá sắp xếp.
  AlertStatus status = 16; // Trạng thái hiện tại.
  int64 status_seq = 17; // Gửi lại khi đổi trạng thái, để phát hiện hai người cùng sửa.
  optional uint64 events_after_close = 18; // Số lần thêm sau khi đóng; vắng mặt khi đang mở.
  uint32 agent_count = 19; // Số bản cài khác nhau trong phạm vi người xem.
  string latest_hostname = 20; // Tên Máy thấy gần nhất trong phạm vi; rỗng khi không có hoặc chưa biết.
  string account_name = 21; // Tên đăng nhập khi thực thể là một tài khoản; rỗng khi không phải hoặc chưa biết.
  bool still_active = 22; // true: đã xử lý mà còn bản tin mới, kể cả khi số lần không tăng (06.19 mục 5.3).
}

// Yêu cầu hồ sơ một cảnh báo.
message GetAlertRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string alert_id = 2; // 64 ký tự hex.
}

// Hồ sơ đầy đủ.
message GetAlertResponse {
  Alert alert = 1; // Các trường như ở danh sách.
  string description = 2; // Mô tả luật.
  repeated AlertAgent agents = 3; // Trong phạm vi, thấy gần nhất trước, tối đa 1.000. Tổng số ở alert.agent_count.
  bool agents_outside_scope = 4; // true: còn Máy mà người xem không có quyền.
  repeated AlertEvent events = 5; // Sự kiện mẫu trong phạm vi, tối đa 50, theo giờ phát sinh.
  repeated AlertObservable observables = 6; // Tối đa 100, của cả cảnh báo.
  repeated AlertStatusChange history = 7; // Mới nhất trước.
  repeated AlertPulse pulses = 8; // 200 bản tin gần nhất, mới trước, để vẽ nhịp xuất hiện.
  AlertIoc ioc = 9; // Chỉ cảnh báo nguồn IoC; vắng ở cảnh báo khác.
}

// Chỉ dấu IoC mà cảnh báo đã khớp (06.17 mục 6). Alert Management chép từ bản tin, nên vẫn đọc được khi IoC
// đã bị xoá khỏi danh sách.
message AlertIoc {
  string kind = 1; // sha256, sha1, md5 hoặc ip.
  string value = 2; // Hex thường hoặc IP dạng chuẩn.
  repeated string lists = 3; // Tên các danh sách có nó lúc khớp, tối đa 5.
}

// Một bản cài trong cảnh báo. Mỗi bản cài một dòng, kể cả khi nó đổi nhóm giữa
// chừng: khi đó lấy lần thấy muộn nhất trong phạm vi.
message AlertAgent {
  string agent_id = 1; // Bản cài.
  string group_id = 2; // Nhóm lúc nhận sự kiện; rỗng khi bản tin khuôn cũ không ghi.
  string hostname = 3; // Tên lúc nhận sự kiện, rỗng nếu chưa biết.
  google.protobuf.Timestamp last_seen_at = 4; // Giờ phát sinh muộn nhất trên bản cài này.
}

// Một đối tượng tìm được: IP, tài khoản, tệp, hash.
message AlertObservable {
  string name = 1; // Tên trường OCSF.
  uint32 type_id = 2; // Loại theo OCSF.
  string value = 3; // Giá trị, đã cắt ở 512 ký tự.
}

// Một bản tin đã cộng vào cảnh báo.
message AlertPulse {
  google.protobuf.Timestamp received_at = 1; // Giờ nhận bản tin.
  uint64 event_count = 2; // Số sự kiện mới của bản tin; 0 khi chỉ báo còn tiếp diễn.
}

// Một sự kiện mẫu. Chỉ có ID và vài thông tin để mở được nó; nội dung lấy ở Event
// Search.
message AlertEvent {
  string event_id = 1; // 64 ký tự hex.
  string agent_id = 2; // Bản cài gửi sự kiện.
  google.protobuf.Timestamp time = 3; // Giờ phát sinh, truyền cho Event Search để tìm nhanh.
  google.protobuf.Timestamp expires_at = 4; // Hạn lưu của sự kiện trong kho.
  optional uint32 disposition_id = 5; // Lớp bảo vệ trên máy đã làm gì, theo OCSF; vắng mặt khi không biết.
}

// Yêu cầu số liệu đếm.
message CountAlertsRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  AlertFilter filter = 2; // Dùng chung bộ lọc; thường chỉ đặt khoảng giờ.
}

// Số cảnh báo theo trạng thái và mức độ.
message CountAlertsResponse {
  repeated AlertTally tallies = 1; // Chỉ các cặp có ít nhất một cảnh báo.
  uint64 still_active = 2; // Đã xử lý nhưng còn tiếp diễn.
}

// Một ô của bảng đếm.
message AlertTally {
  AlertStatus status = 1; // Hàng.
  uint32 severity_id = 2; // Cột.
  uint64 count = 3; // Số cảnh báo.
}

// Một lần đổi trạng thái.
message AlertStatusChange {
  AlertStatus from = 1; // Trạng thái cũ.
  AlertStatus to = 2; // Trạng thái mới.
  string reason = 3; // Lý do, có thể rỗng.
  string changed_by = 4; // Tên đăng nhập lúc đổi.
  google.protobuf.Timestamp changed_at = 5; // Giờ đổi.
}

// Đổi trạng thái nhiều cảnh báo.
message SetAlertStatusRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người đổi, ghi vào lịch sử và kiểm toán.
  repeated AlertRef alerts = 2; // 1 tới 100 cảnh báo, không trùng ID.
  AlertStatus status = 3; // Trạng thái mới, khác NEW.
  string reason = 4; // Một dòng tối đa 500 ký tự. Bắt buộc khi status là FALSE_POSITIVE, còn lại có thể rỗng.
}

// Một cảnh báo và số thứ tự trạng thái người dùng đang nhìn thấy.
message AlertRef {
  string alert_id = 1; // 64 ký tự hex.
  int64 status_seq = 2; // Khác giá trị hiện tại thì trả ALERT_CHANGED.
}

// Kết quả đổi trạng thái.
message SetAlertStatusResponse {
  repeated Alert alerts = 1; // Giá trị sau khi đổi, đúng thứ tự yêu cầu; rỗng khi có problems.
  repeated AlertProblem problems = 2; // Khác rỗng: không cảnh báo nào được đổi.
}

// Lý do một cảnh báo không đổi được.
message AlertProblem {
  string alert_id = 1; // Cảnh báo gặp vấn đề.
  string reason = 2; // ALERT_NOT_FOUND, ALERT_VIEW_ONLY, ALERT_CHANGED hoặc ALERT_TRANSITION_INVALID.
}

// Khuôn tệp xuất.
enum ExportFormat {
  EXPORT_FORMAT_UNSPECIFIED = 0; // Không hợp lệ.
  EXPORT_FORMAT_CEF = 1; // Mỗi cảnh báo một dòng.
  EXPORT_FORMAT_STIX = 2; // Một bundle STIX 2.1 dạng JSON.
}

// Xuất cảnh báo ra tệp.
message ExportAlertsRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người xuất, ghi vào kiểm toán.
  repeated string alert_ids = 2; // 1 tới 100, 64 ký tự hex, không trùng.
  ExportFormat format = 3; // Khuôn tệp.
}

// Tệp đã dựng.
message ExportAlertsResponse {
  bytes content = 1; // UTF-8, tối đa 8 MiB.
  string content_type = 2; // text/plain; charset=utf-8 hoặc application/stix+json;version=2.1.
}
```

Với nguồn `ENDPOINT`, Console ghi tên bộ máy quét. Bản tin cảnh báo không mang tên này, nên việc đó làm cùng phần đọc sự kiện (mục 6.4).

Thay đổi kèm theo ở ba proto đang có, đều là thêm trường nên bản cũ vẫn đọc được:

| Tệp | Thêm |
| --- | --- |
| `identityaccess/v1/auth.proto` | `CheckedIdentity.username` |
| `agentmanagement/v1/agent_administration.proto` | `AdminActor.username`. `ListMachines` tìm được cả theo Agent ID, để từ cảnh báo mở đúng Máy |
| `eventsearch/v1/event_search.proto` | Một nhánh `EventRefs` trong `ReadEventsRequest.query`: tối đa 50 cặp `event_id` và `time`; trường `event_time` đi cùng `event_id` |

### 9.2 REST và quyền

Đã chạy: `GET /alerts` với đủ bộ lọc ở mục 6.2, `limit`, `cursor`; `GET /alerts/summary`; `GET /alerts/{alert_id}`; `GET /alerts/{alert_id}/events`; `GET /alerts/{alert_id}/matches`; `POST /alerts/status`; `POST /alerts/export`.

| Tuyến sau `/api/v1` | Hành động | Ai được | Ghi chú |
| --- | --- | --- | --- |
| `GET /alerts` | `alerts.read` | Cả ba vai trò | Bộ lọc ở mục 6.2 |
| `GET /alerts/summary` | `alerts.read` | Cả ba vai trò | `CountAlerts` |
| `GET /alerts/{alert_id}` | `alerts.read` | Cả ba vai trò | Ngoài phạm vi trả 404 |
| `GET /alerts/{alert_id}/events` | `events.read` | Cả ba vai trò | Mục 6.4. Event Search ghi kiểm toán đọc như hiện nay |
| `GET /alerts/{alert_id}/matches` | `events.read` | Cả ba vai trò | Mọi sự kiện của cảnh báo, 50 dòng một trang. Detection engine dừng thì trả 503, tuyến trên vẫn chạy |
| `POST /alerts/status` | `alerts.write` | Administrator, SOC Analyst | `{alerts: [{alert_id, status_seq}], status, reason}` |
| `POST /alerts/export` | `alerts.export` | Administrator, SOC Analyst | `{alert_ids, format}` với `format` là `cef` hoặc `stix`, trả tệp tải về, tên tệp do server đặt |

- Hai tuyến `POST` cần `X-CSRF-Token` như mọi thao tác ghi (06.23 mục 3). Đổi một cảnh báo hay nhiều cảnh báo đi cùng một tuyến. Thân yêu cầu của hai tuyến này tối đa 32 KiB: 100 cảnh báo chưa kể lý do đã là 9,3 KiB, vượt mức 8 KiB chung của API Gateway.
- `group_id` ngoài phạm vi trả 403 `FORBIDDEN`. Agent Management không trả lời thì yêu cầu có `group_id` trả 503 kèm "Chưa đọc được cây nhóm"; không có `group_id` thì vẫn chạy.
- `GET /alerts` không có `status` thì trả mọi trạng thái. Tham số lạ, lặp, rỗng hoặc sai giá trị thì trả 400 `INVALID_REQUEST`: bỏ qua một bộ lọc gõ sai sẽ trả nhiều hơn điều người gọi tưởng. `limit` trên 100 thì trả 400 `ALERT_PAGE_LIMIT`.
- `GET /alerts/{alert_id}` trả thêm `agents[].connection_ip`, do API Gateway ghép từ Agent Management (mục 6.4): chuỗi IP, `""` khi chưa biết, `null` khi không đọc được. Phạm vi nhóm do cả hai bên lọc.
- Không có, đã xoá theo hạn và ngoài phạm vi trả cùng một phản hồi 404 `ALERT_NOT_FOUND`. Câu đọc quá 5 giây trả 503 `ALERT_QUERY_TIMEOUT`; Alert Management hoặc database của nó dừng thì trả 503 `TEMPORARILY_UNAVAILABLE`.
- Thiếu lý do khi chọn "Cảnh báo sai" thì trả 400 với `code` là `ALERT_REASON_REQUIRED`.
- `GET /alerts/summary` trả `{still_active, tallies: [{status, severity_id, count}]}`. Chỉ nhận `group_id`, cùng nghĩa với `GET /alerts`. `still_active` của `GET /alerts` chỉ nhận `true`.
- `POST /alerts/status` đổi được thì trả `{alerts: [...]}`, giá trị mới của từng cảnh báo theo đúng thứ tự yêu cầu.
- `POST /alerts/export` trả `text/plain; charset=utf-8` (CEF) hoặc `application/stix+json;version=2.1` (STIX). Thân sai khuôn trả 400 `INVALID_REQUEST`; có cảnh báo không có hoặc ngoài phạm vi trả 404 `ALERT_NOT_FOUND` và không có tệp; tệp quá 8 MiB trả 422 `EXPORT_TOO_LARGE`.
- `problems` khác rỗng thì trả 409 với `code` là `ALERTS_NOT_UPDATED` và `fields` ánh xạ `alert_id` sang mã. Console tải lại đúng các cảnh báo đó.
- Read-only gọi thẳng tuyến ghi thì `Check` từ chối 403 và Identity & Access ghi kiểm toán, là cơ chế đang có. Alert Management kiểm lại vai trò lần nữa.
- **Danh tính mới** `edr-alert-management` trong Internal CA. Alert Management chỉ nhận gRPC từ danh tính API Gateway. Tài khoản bus `alert-management` đọc topic `alert` bằng group `edr-alert-management-v1`; từ đợt 4 nó còn ghi topic `audit` để gửi bản sao kiểm toán ([06.23 mục 8](23-danh-tinh-va-quan-tri.md#8-kiểm-toán-gom-phase-3-đợt-4)).

| Việc | Kiểm toán |
| --- | --- |
| Đổi trạng thái | Một dòng mỗi cảnh báo: `alert.set_status`, đối tượng `alert_id`, `details` gồm trạng thái trước, sau và `status_seq` |
| Đổi trạng thái không thành | Một dòng cho cả yêu cầu, kết quả `failure`, `details` ánh xạ `alert_id` sang mã. Người dùng dò cảnh báo của nhóm khác để lại dấu ở đây |
| Xuất, kể cả khi bị từ chối | Một dòng: `alert.export`, `details` gồm khuôn, số lượng và danh sách `alert_id`. Bị từ chối vì quyền, phạm vi hay cỡ tệp thì `failure` với mã `forbidden`, `ALERT_NOT_FOUND` hay `EXPORT_TOO_LARGE`. Không ghi được thì không trả tệp. Yêu cầu sai khuôn không ghi |
| Xoá theo hạn, xử lý lại bản ghi hỏng | Một dòng mỗi đợt, người thực hiện là `system` hoặc `operator` |
| Mở một cảnh báo không có hoặc ngoài phạm vi | Một dòng `alert.read`, kết quả `failure`, mã `ALERT_NOT_FOUND`. Không ghi được thì trả 503 thay cho 404 |
| Xem danh sách, chi tiết | Không. Đọc nội dung sự kiện thì Event Search đã ghi |

## 10. Console

Trang **Cảnh báo** đứng đầu thanh điều hướng, mở sẵn bộ lọc "chưa đóng". Đăng nhập xong mở trang này (**Đã chốt** (người dùng, 23/12/2026); trước đó là trang Máy).

- Bộ lọc nằm trên danh sách: ô tìm, tìm và chọn Máy, nhóm, trạng thái, mức độ, nơi phát hiện, "Đã xử lý còn tiếp diễn", ID luật, mốc giờ (giờ nhận hay giờ phát sinh), từ giờ, đến giờ. Bấm "Áp dụng" mới gọi API; ô sai báo tại chỗ và không gửi. Bộ lọc nằm trên địa chỉ nên gửi liên kết, lật trang và quay lại từ chi tiết giữ nguyên; dòng "Đang lọc" nói đang xem phần nào. Chi tiết cảnh báo có liên kết "Cảnh báo cùng luật này".
- Mỗi dòng: mức độ, điểm, tên luật, thực thể, tên Máy (thêm "và N Máy khác"), số lần, lần đầu, lần cuối, trạng thái. Thực thể là bản cài thì hiện tên Máy thay cho UUID. `partial` hiện "từ 1.000 lần trở lên".
- Tự làm mới 30 giây khi tab đang hiện và đang ở trang đầu. Không gia hạn phiên, như trang Máy. Đang chọn cảnh báo thì chỉ báo "có dữ liệu mới", không thay dòng dưới tay người dùng.
- Đầu trang luôn hiện số cảnh báo đã xử lý còn tiếp diễn, kể cả khi bằng 0, để phân biệt với lúc chưa đếm được.
- Dòng danh sách và trang chi tiết của cảnh báo đã đóng hiện "còn N lần sau khi đóng", hay "còn tiếp diễn sau khi đóng" khi bản tin vẫn tới mà số lần không tăng.
- Chọn nhiều cảnh báo, đổi trạng thái kèm lý do. Chọn "Cảnh báo sai" thì ô lý do là bắt buộc. Bị 409 thì giữ lại lựa chọn, đọc lại và đánh dấu các dòng vừa bị đổi. Tên người đổi lấy từ lịch sử ở chi tiết cảnh báo.
- Biểu mẫu đổi trạng thái nằm dưới bảng và dính đáy màn hình, để hiện ra không đẩy dòng nào đi. Lời "Có dữ liệu mới" đứng ở chỗ giờ cập nhật, kèm nút hiện dữ liệu mới. Đổi trang hay bộ lọc thì bỏ lựa chọn.
- Lời giải thích xung đột đọc chi tiết của tối đa 10 cảnh báo bị đổi để nói ai đổi. Cảnh báo không tìm thấy thì không đọc chi tiết, vì lượt đọc đó ghi kiểm toán. Chi tiết chỉ mời chọn các bước chuyển hợp lệ.
- Đang chọn cảnh báo thì có thêm "Xuất CEF" và "Xuất STIX" (Read-only không thấy). Tải xong vẫn giữ lựa chọn. Quá 8 MiB thì trang đề nghị chọn ít cảnh báo hơn; cảnh báo không còn hoặc ngoài phạm vi thì đề nghị làm mới rồi chọn lại.
- Chi tiết ở `/alerts/{alert_id}`: tóm tắt, nhịp xuất hiện, Máy, đối tượng, sự kiện, lịch sử. Read-only không thấy nút ghi. Trang này không tự làm mới, vì mỗi lần hỏi một ID không thấy được đều ghi kiểm toán; có nút Làm mới.
- Sự kiện có `quarantine_item_id` thì có nút **Khôi phục tệp**, mở hộp thoại của [LLD 9.4 mục 10](09-04-ket-qua-bao-ve-tai-may.md#10-trang). Không sự kiện nào có mã mà cảnh báo là tệp bị cách ly, tức Agent bản cũ, thì có liên kết "Xem tệp cách ly" sang trang Máy. Read-only không thấy nút khôi phục.
- Mốc trang nằm trên URL, nên nút quay lại của trình duyệt và liên kết từ chi tiết về đúng trang đang xem. Có "Trang sau" và "Về trang đầu".
- Nhịp xuất hiện chia khoảng giờ nhận của các bản tin thành tối đa 48 phần bằng nhau, mỗi phần một cột, kèm bảng số cho người dùng bàn phím và trình đọc màn hình.
- Hồ sơ chỉ có ID nhóm. Tên nhóm lấy từ `GET /agent-groups/tree`, có cả nhóm đã xoá, hiện như "Kế toán (đã xoá)"; không đọc được thì hiện ID. Ô chọn nhóm hiện theo cây, dưới ô ghi "Theo nhóm lúc nhận, gồm nhóm con" ([LLD 9.3 mục 26](09-03-gui-xuong-agent.md#26-trang-của-phần-policy)).
- Lỗi tạm thời giữ danh sách cũ trên màn hình kèm thông báo. Bị từ chối quyền hoặc hết phiên thì bỏ dữ liệu cũ.
- Trang chi tiết Máy có liên kết "Cảnh báo của Máy này", lấy mọi trạng thái. Trang chi tiết sự kiện hiện các luật đã khớp (06.16).

## 11. Hành vi khi lỗi

| Tình huống | Hành vi | Người dùng thấy |
| --- | --- | --- |
| Alert Management dừng 2 giờ | Chạy lại từ vị trí đọc, xử lý bù | Cảnh báo tới muộn, số đúng |
| Dừng sau commit, trước khi báo offset | Bản tin được giao lại, sổ bản tin chặn | Không có gì khác |
| PostgreSQL dừng | Thử lại, giữ vị trí. Đọc trả 503 | "Chưa đọc được cảnh báo", danh sách cũ còn trên màn hình |
| Redpanda dừng | Đọc và đổi trạng thái vẫn chạy. Tắt dịch vụ lúc này mất nhiều nhất 3 giây chờ rời group | Cảnh báo mới tới muộn |
| Bản ghi hỏng | Vào `alert_reject`, đọc tiếp | Không thấy cảnh báo đó tới khi `rejects retry`; có cảnh báo vận hành |
| Detection engine hoặc Event Search dừng | Hồ sơ vẫn đọc được | Phần sự kiện báo "chưa đọc được", các phần khác bình thường |
| Agent Management dừng khi đang lọc theo nhóm | API Gateway không bung được cây nhóm nên trả 503, không trả kết quả thiếu | "Chưa đọc được cây nhóm". Bỏ lọc theo nhóm thì danh sách vẫn chạy |
| Khôi phục PostgreSQL của Alert Management | Vị trí đọc lùi theo, đọc lại từ topic. Dịch vụ quên dừng cũng không ghi đè vị trí (mục 3.4) | Không mất cảnh báo trong 7 ngày. Trạng thái đổi sau lúc sao lưu bị mất |
| Khôi phục PostgreSQL của Detection engine | Nó quét lại và sinh bản tin với ID mới | Số lần có thể bị cộng thêm (06.16 mục 11) |
| Topic `alert` bị xoá và tạo lại | Alert Management tự vào lại group sau khoảng 15 giây (đã đo với cấu hình mặc định), đọc từ đầu topic mới. Phải khởi động lại bên gửi (Agent Management, Identity & Access): client của chúng báo `UNKNOWN_TOPIC_ID` cho tới lúc đó, bản tin nằm chờ trong outbox | Cảnh báo tới muộn. Bản tin chưa đọc của topic cũ thì mất |
| Hai bản cùng đọc một partition lúc chuyển giao | Sổ bản tin chặn cộng hai lần. Bản nào thấy vị trí đã bị đổi thì huỷ giao dịch và vào lại group | Không có gì khác |
| Máy sai đồng hồ | Giờ phát sinh sai, giờ nhận đúng | Danh sách vẫn đúng thứ tự |

Khôi phục theo thứ tự: dừng Alert Management, khôi phục database, chạy lại. Không cần dừng dịch vụ nào khác, vì không ai đọc database này ngoài chính nó.

## 12. Cấu hình, số đo và vận hành

| Biến | Mặc định | Nghĩa |
| --- | --- | --- |
| `EDR_ALERT_MANAGEMENT_DATABASE_URL` | bắt buộc | PostgreSQL, role runtime |
| `EDR_ALERT_MANAGEMENT_KAFKA_BROKERS` | bắt buộc | Redpanda. Tài khoản và CA theo `EDR_KAFKA_*` như dịch vụ khác |
| `EDR_ALERT_MANAGEMENT_RETENTION` | `8760h` | Hạn lưu cảnh báo, ít nhất `240h` (10 ngày). Phải dài hơn thời gian sống của bản ghi trên topic (mục 3.2): nếu không, đọc lại topic sẽ dựng lại cảnh báo đã xoá thành cảnh báo mới. Nhiều nhất `9600h` (400 ngày), cao hơn thì dịch vụ không khởi động: cây nhóm chỉ nhớ nhóm đã xoá trong 460 ngày, giữ cảnh báo quá lâu thì lọc theo nhóm cha sẽ thiếu cảnh báo của nhóm con đã xoá mà không báo gì ([LLD 9.3 mục 28](09-03-gui-xuong-agent.md#28-cấu-hình-số-đo-triển-khai-của-phần-policy)). Kiểm biến này trước khi nâng cấp |
| `EDR_ALERT_MANAGEMENT_GRPC_ADDR` | `:8080` | Cổng gRPC nội bộ, chỉ nhận danh tính API Gateway |
| `EDR_ALERT_MANAGEMENT_INTERNAL_CA_FILE`, `EDR_ALERT_MANAGEMENT_INTERNAL_CERT_FILE`, `EDR_ALERT_MANAGEMENT_INTERNAL_KEY_FILE` | `ca.crt`, `tls.crt`, `tls.key` trong `/etc/edr/internal-tls` | Chứng chỉ mTLS nội bộ do `internal-ca-init` cấp. Thiếu hoặc sai thì dịch vụ không khởi động |
| `EDR_API_GATEWAY_ALERT_MANAGEMENT_ADDR` (ở API Gateway) | rỗng | Địa chỉ gRPC của Alert Management. Rỗng thì các tuyến cảnh báo trả 503, phần còn lại của Console vẫn chạy |

Các trần 50 sự kiện, 100 đối tượng, 100 cảnh báo mỗi lần đổi và 500 dòng mỗi đợt xoá là hằng trong mã: chưa có lý do để người vận hành đổi.

| Metric | Cảnh báo vận hành khi |
| --- | --- |
| `edr_alert_messages_total` theo kết quả (`created`, `updated`, `duplicate`, `rejected`) | |
| `edr_alert_rejects_waiting` | khác 0 |
| `edr_alert_intake_delay_seconds` (từ lúc bản ghi lên topic tới lúc commit) | p95 trên 5 giây |
| `edr_alert_intake_retries_total` | tăng liên tục trong 1 phút |
| `edr_alert_position_gap_total` | khác 0: có bản ghi hết hạn trước khi được đọc |
| `edr_alert_position_moved_total` | tăng ngoài lúc nâng cấp hay khôi phục |

## 13. Kiểm thử và điều kiện hoàn thành

Test chạy trên PostgreSQL và Redpanda thật như `test/integration` hiện có. Đồng hồ được tiêm vào.

| Nhóm | Ca |
| --- | --- |
| Loại trùng | Cùng bản tin hai lần; hai bản chạy cùng nhận một bản tin; khuôn cũ rồi khuôn mới với cùng ID; bản tin trùng vẫn dời vị trí đọc |
| **Thứ tự** | Xáo ngẫu nhiên một tập bản tin nhiều lần: mọi cột của `alert` và `alert_agent` trừ giờ nhận phải giống nhau, và tổng sổ bản tin bằng số lần |
| Gộp | `count = 0` là bản tin đầu; luật lên phiên bản giữa cửa sổ; mức độ tăng rồi giảm; `partial`; 51 sự kiện; Máy đổi nhóm giữa cửa sổ; bản tin 1.000 bản cài; luật đổi trường gộp giữa cửa sổ |
| Giới hạn của `Encode` | Mỗi hàng ở bảng mục 3.1 một ca: dữ liệu quá dài vẫn gửi được và `Decode` nhận được; hai thực thể chỉ khác nhau sau ký tự 1.024 có hai `alert_id`; fuzz: mọi chuỗi đưa vào `Encode` đều qua được `Decode` |
| Vị trí đọc | Dừng sau commit trước khi báo offset; khôi phục PostgreSQL về giữa chừng rồi đọc bù ra đúng kết quả; **khôi phục khi consumer đang chạy**; hai consumer cùng giữ một partition; group bị xoá; topic bị tạo lại, cả khi consumer đang chạy; vị trí đã bị xoá theo hạn của topic; bản thứ hai vào group khi bản thứ nhất còn ghi dở; hai bản chia nhau hai partition mà topic yên; PostgreSQL kẹt lâu hơn hạn lưu của topic; broker treo lúc tắt dịch vụ |
| Bản ghi hỏng | Mỗi mã lỗi một ca; ký tự NUL; PostgreSQL dừng 90 giây không bỏ bản tin nào; `rejects retry` sau khi sửa, và vị trí đọc không đổi; hai bản ghi hỏng khác nhau ở cùng offset sau khi tạo lại topic; bản ghi khuôn cũ thật của Phase 1 không vào `alert_reject` |
| Trạng thái | Đủ 16 cặp trước, sau; "Cảnh báo sai" không có lý do, hoặc lý do chỉ có khoảng trắng, bị từ chối ở API và ở bảng; hai SOC cùng bấm; bản tin tới giữa lúc xem và lúc bấm; 1 trong 100 cảnh báo bị người khác đổi thì không cái nào đổi; làm hỏng kiểm toán; yêu cầu bị từ chối có dòng kiểm toán `failure`; đủ 100 cảnh báo kèm lý do dài nhất qua được API Gateway; đóng rồi có bản tin `count = 0` |
| **Tranh chấp** | 4 bản nhận, 4 SOC đổi hàng loạt theo thứ tự ngẫu nhiên và việc xoá theo hạn cùng chạy trên 20 cảnh báo: không deadlock, tổng sổ bản tin bằng số lần, lịch sử liền mạch |
| Phạm vi | Ba loại người xem trên danh sách, đếm, chi tiết, đổi trạng thái, xuất; cảnh báo không có bản cài; bản tin khuôn cũ thiếu nhóm; cursor cũ sau khi đổi quyền |
| Quyền database | Role runtime không sửa, không xoá được sổ bản tin và lịch sử; xoá cảnh báo thì bảng con đi theo |
| Lọc | Từng bộ lọc và kết hợp; Máy đã cài lại Agent; cảnh báo trải qua mép khoảng giờ; giá trị sai bị từ chối, không bị bỏ qua; mọi trang giữ bộ lọc; đổi quyền giữa hai trang |
| Tìm | `%`, `_`, `\` khớp nghĩa đen; hash viết hoa; tên Máy ngoài phạm vi không tìm ra gì, kể cả trong cảnh báo chạm hai nhóm |
| Xuất | 100 cảnh báo, mỗi cảnh báo 1.000 Máy; quá 8 MiB; bộ mẫu CEF chung; kiểm bundle bằng JSON Schema STIX 2.1; xuất hai lần cho cùng ID |

**Nghiệm thu trong lab** (thêm vào `make lab-events`; ca 2 chạy ở `make lab-smoke`, ca 4 ở `make lab-console`):

1. Đăng nhập sai năm lần: có cảnh báo "Tài khoản quản trị bị khoá tạm", trên API và trên trang Cảnh báo (`make lab-console`). Chạy được trước khi có Detection engine.
2. Fixture `certutil` của 06.16 bước 5: một cảnh báo số lần 3. Phát lại fixture, số lần vẫn 3. Có luật đếm (06.16 bước 6) thì thêm ca KT-05 với cùng kết quả.
3. `docker kill` Alert Management ngay sau khi commit. Chạy lại, số lần không tăng.
4. SOC Analyst đổi trạng thái được, Read-only bị 403 và có dòng kiểm toán. Hai phiên cùng sửa, phiên sau thấy thông báo.
5. Sao lưu, tạo thêm cảnh báo, khôi phục: cảnh báo tạo sau lúc sao lưu xuất hiện lại trên API với cùng ID. Làm hai lần, lần sau không dừng Alert Management.
6. Từ cảnh báo mở được sự kiện. Đặt hạn lưu ngắn, chờ hết hạn: trang ghi "đã quá hạn lưu".

Ca 1–4 là điều kiện hoàn thành của việc 3.2; ca 6 thuộc việc 3.3.

## 14. Thứ tự làm

| Bước | Việc | Xong khi |
| --- | --- | --- |
| 1 | Sửa 06.16, 06.23, 04.3 v0.15, GLOSSARY theo mục 1.3 | **Đã xong** (22/12/2026) |
| 2 | `alertcontract`: bản tin, hai khuôn, công thức `alert_id`, luật hệ thống. Dùng chung với 06.16 bước 5 | **Đã xong** (22/12/2026): test đơn vị, fuzz hai chiều và bản ghi Phase 1 thật đều đạt |
| 3 | Khung dịch vụ, DDL, giao dịch nhận, vị trí đọc, bản ghi hỏng | **Đã xong** (22/12/2026): nhóm loại trùng, thứ tự, gộp, vị trí đọc, bản ghi hỏng đạt; ca lab 1 (bằng khuôn cũ) và ca lab 5 đạt |
| 4 | gRPC, REST, quyền, danh sách và đổi trạng thái; trang Cảnh báo | Nhóm trạng thái, tranh chấp, phạm vi đạt; ca lab 2–4. **Hết việc 3.2**. Phần xem **đã xong** (23/12/2026): danh sách, chi tiết và trang, nhóm phạm vi của hai lượt đọc này đạt. Lọc và tìm **đã xong** (23/12/2026, ticket 05): nhóm lọc, tìm và phạm vi của chúng đạt. Đếm và đổi trạng thái **đã xong** (23/12/2026, ticket 06): nhóm trạng thái và phạm vi đạt trên PostgreSQL thật. Nhóm tranh chấp **đã đạt** (23/12/2026). Ca lab 2 (`make lab-smoke`) và ca lab 4 (`make lab-console`) **đã đạt** trong CI (23/12/2026); ca lab 3 đã thêm vào `make lab-events`, chờ CI |
| 5 | Agent Management và Identity & Access đổi sang khuôn mới | Cảnh báo hệ thống có tên Máy và nhóm; `make lab-upgrade` đạt. **Đã xong** (24/12/2026, ticket 16): ba cảnh báo về Agent mang tên Máy và nhóm, cảnh báo khoá tạm mang tên đăng nhập; `lab-upgrade-phase1` kiểm một bản tin cũ trên topic và một dòng outbox cũ đều thành cảnh báo đếm một lần |
| 6 | Đọc sự kiện theo ID kèm giờ, trang chi tiết | Ca lab 6 đạt. **Đã xong** (24/12/2026, ticket 18): ca lab 6 đạt trong `make lab-events` |
| 7 | Xuất CEF và STIX | Nhóm xuất đạt. **Đã xong** (24/12/2026, ticket 19): nhóm xuất đạt trên PostgreSQL thật, bundle qua được JSON Schema STIX 2.1 |

Bước 2 và 3 không cần Detection engine, vì Phase 1 đã gửi cảnh báo thật lên topic. Có thể làm trước hoặc song song với 06.16 bước 2–4.

## 15. Việc còn mở

| # | Việc còn mở | Căn cứ | Ai | Khi nào |
| --- | --- | --- | --- | --- |
| 1 | **Agent mới đăng ký có nên là cảnh báo không.** Bản nháp giữ quyết định của Phase 1 (có), mức Thấp, gộp theo nhóm. Cách khác: chỉ ghi kiểm toán, và chỉ cảnh báo khi đăng ký ngoài khung giờ hoặc vượt số lượng dự kiến. **Đã chốt** (người dùng, 22/12/2026): giữ là cảnh báo như mục 3.2. | Mục 3.2 · Q9 Phase 1 | Người dùng | Trước bước 2 |
| 2 | **Mức độ và điểm của bốn cảnh báo hệ thống.** Số ở mục 3.2 là đề xuất. **Đã chốt** (người dùng, 22/12/2026): đúng các số ở mục 3.2. | Mục 3.2 | Người dùng | Trước bước 2 |
| 3 | **Cảnh báo chạm nhiều nhóm.** Người chỉ có một nhóm thấy số lần và đối tượng của cả cảnh báo, và đổi được trạng thái chung. Khi có quản trị theo đơn vị cần quyết: ẩn bớt, hay tách cảnh báo theo nhóm ngay từ `alert_id`. | Mục 6.1 | PO | Trước khi có quản trị theo đơn vị |
| 4 | **Ngoại lệ thử lại không giới hạn** khi PostgreSQL dừng, ghi vào `CODING_STANDARDS.md`. **Đã chốt** (người dùng, 22/12/2026): đồng ý, đã ghi. | Mục 3.5 | Người dùng | Trước bước 3 |
| 5 | **STIX với TIP thật.** `pattern_type` của `indicator` là giá trị riêng của EDR. Chưa thử OpenCTI có nhận không. | Mục 7 | Dev backend | Bước 7 |
| 6 | **Trường của IoC.** Nguồn và độ tin cậy của IoC trong chi tiết cảnh báo thêm khi viết 06.17. **Đã chốt** (người dùng, 24/12/2026, [LLD 17 mục 6](17-ioc.md#6-cảnh-báo)): trường `edr.ioc` mang tên các danh sách; không có độ tin cậy vì tệp nhập không có. | 04.3 mục 9.12 bước 3 | Dev backend | Khi viết 06.17 |
| 7 | **Email** (việc 5.4). Hàng chờ gửi ghi ở bước 2 của mục 3.3 khi `created` là true. Cần quyết có gửi khi cảnh báo cũ tăng lên mức nghiêm trọng không. **Đã chốt** (người dùng, 27/12/2026, Q6 Phase 5): có. Mỗi cặp quy tắc và cảnh báo tối đa một email, vào lần đầu khớp, kể cả khi khớp muộn. Vì vậy quy tắc phải xét ở mọi bản tin, không chỉ khi `created` là true. | 04.3 mục 9.12 bước 8–9 | PO | Phase 5 |
| 8 | **Giờ phát sinh cho trang chi tiết sự kiện.** `GET /events/{event_id}` cũng mất 6 giây ở kho 118 triệu dòng vì chỉ có ID. Nhận thêm giờ phát sinh từ danh sách thì còn khoảng 0,05 giây. Làm cùng bước 6. **Đã làm** (ticket 18 của Phase 3, 24/12/2026): tuyến nhận `time`, `ReadEventsRequest` thêm `event_time`; liên kết từ danh sách và từ cảnh báo đều mang giờ. | Mục 6.4 | Dev backend | Bước 6 |
| 9 | **IP của Máy trong chi tiết cảnh báo.** 04.3 mục 9.12 bước 3 yêu cầu, nhưng Agent không khai IP và envelope không mang. Đề xuất: Agent Gateway ghi IP nguồn của kết nối vào `agent.status`; sau NAT thì đây là IP của NAT. Bản nháp chưa làm. **Đã chốt** (người dùng, 22/12/2026): theo đề xuất. **Đã làm** (ticket 17 của Phase 3, 24/12/2026): [06.1](01-giao-tiep-agent-server.md) "IP kết nối của Máy", mục 6.4 ở đây. | 04.3 mục 9.12 bước 3 | Người dùng, đội Agent | Trước bước 6 |
| 10 | **Lọc theo Máy sau khi Máy cài lại Agent sang nhóm khác.** Người chỉ có nhóm cũ vẫn thấy cảnh báo của bản cài cũ trong danh sách, nhưng Agent Management không cho họ mở Máy (Máy đang thuộc nhóm mới) nên lọc theo Máy ra rỗng. Đề xuất: giữ như vậy; nếu cần thì Agent Management thêm một lượt đọc chỉ trả các bản cài thuộc nhóm của người hỏi. **Đã chốt** (người dùng, 23/12/2026): giữ kết quả rỗng. | Mục 6.2 | Người dùng | Trước khi có quản trị theo đơn vị |
| 11 | **Tên đăng nhập của cảnh báo tài khoản.** Bản tin khoá tạm chỉ có ID, nên trang hiện UUID. **Đã chốt** (người dùng, 23/12/2026): Identity & Access gửi kèm `username` trong bản tin (mục 3.2). Cách khác: API Gateway hỏi Identity & Access lúc đọc, là một lời gọi mới và cần quyết ai được xem tên tài khoản. | Mục 3.2 · [ticket 06](../../.scratch/phase-3-phat-hien/issues/06-doi-trang-thai-canh-bao.md) | Người dùng | Khi review Đợt 1 |
| 12 | **Tên bộ máy quét của nguồn `ENDPOINT`.** Mục 9.1 nói Console ghi tên này, nhưng phát hiện Agent gửi lên (`EndpointAlertV1`) không có trường tên bộ máy quét, chỉ có `detection_type`. Đề xuất: đội Agent thêm trường vào hợp đồng, Event normalize chuyển sang `finding_info`; tới lúc đó Console chỉ ghi "lớp bảo vệ trên máy". | Mục 9.1 · ticket 18 của Phase 3 | Người dùng, đội Agent | Khi chốt hợp đồng Agent thật |
| 13 | **Xử lý tại máy trong "Xem tất cả".** Cột "Đã chặn, cách ly, xoá, chỉ ghi nhận" chỉ có ở bảng sự kiện mẫu (tối đa 50). Cảnh báo của Agent có số lần lớn hơn thì người trực không thấy Agent đã làm gì với phần còn lại. Đề xuất: thêm `disposition_id` vào sổ khớp của Detection engine (migration và trường `Match`), hoặc Event Search trả trường này khi đọc theo ID. Người dùng (24/12/2026): để tới khi nghiệm thu Phase 3 mới quyết; việc vẫn mở. | Mục 6.4 · review đợt 3 | Người dùng | Khi nghiệm thu Phase 3 |
