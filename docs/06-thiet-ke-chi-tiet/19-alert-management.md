# 06.19 – Alert Management: lưu và xử lý cảnh báo

**HLD cha** 04.3 v0.15, mục 8.1, 9.8, 9.10 bước 13–14, 9.12, 11.5, 12, 15–18<br>
**Mã** 06.19<br>
**Trạng thái** Đã duyệt (người dùng, 22/12/2026). Phase 3 do người dùng duyệt, không cần Techlead. Việc còn mở ở mục 15 vẫn chờ quyết định riêng. DDL, SQL, cách chọn vị trí đọc và Protobuf đã chạy thử ([kết quả](README.md)). Mã: đã có bước 2 tới 7 của mục 14 (nhận và lưu, danh sách, lọc, tìm, đếm, chi tiết, đổi trạng thái, trang Cảnh báo, khuôn chung ở bên gửi, đọc sự kiện gốc, xuất CEF và STIX). **Phần email (mục 16–29, Phase 5 Đợt 2): đã duyệt (tự duyệt, 28/12/2026) sau bốn lượt review độc lập, đã có mã (ticket 12–17 của Phase 5) và đã kiểm trên lab (ticket 18).**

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

**Thay đổi 28/12/2026** Ticket 11 của Phase 5: thêm phần email vào cuối (mục 16–29), **bản nháp, chưa review, chưa duyệt**; mục 1–15 không đổi. (1) Đề xuất của người viết, chưa chốt: Đ13–Đ19 ở mục 16.2, cùng Đ20–Đ31 của [06.22 mục 19.2](22-integration-service.md#192-điểm-duyệt-của-phần-gửi). (2) Hai loại cảnh báo hệ thống mới ở mục 21.3, ngoài bảng của spec (Đ18). Sửa theo: 06.22 mục 19–32. Chưa sửa theo: 04.3 (thêm lời gọi Alert Management → Agent Management, **sửa trước khi viết mã**), mục 3.2, 3.3, 6.1, 9.1 của LLD này (mục 27), 06.23, README của thư mục, ticket 12–18 (chờ duyệt).

**Thay đổi 28/12/2026** Sửa phần email theo một lượt review độc lập, **bản nháp, chưa duyệt**; mục 1–15 không đổi. Đề xuất của người viết, chưa chốt: (1) Bộ đếm phiên bản quy tắc thay cho giờ; danh sách gửi đi gồm quy tắc xoá trong 25 giờ (Đ32). (2) Bên gửi là nơi duy nhất quyết "đã có email"; dòng bỏ không chiếm cặp (Đ33). (3) Lời giao giới hạn 3 MiB, tách lỗi vĩnh viễn, chờ quá 7 ngày thì thôi; một bản giao (Đ14). (4) Lỗi xét bắt cả lỗi phía Go; dòng xét lại một cho mỗi cảnh báo, sống tối đa 24 giờ (Đ17, Đ13). (5) Nhóm biến khỏi cây được coi là không còn (Đ15); chỉ kiểm nhóm khi `group_id` đổi. (6) Đường quay lại sau đăng nhập chỉ lưu khi mở từ ngoài (mục 23). Sửa theo: mục 16–29, [06.22](22-integration-service.md) mục 19–32. Chưa sửa theo: 04.3 (sửa trước khi viết mã), 06.23, GLOSSARY (mục 27).

**Thay đổi 28/12/2026** Theo mô hình gửi mới của [06.22](22-integration-service.md) và lượt review thứ hai, **bản nháp, chưa duyệt**; mục 1–15 không đổi. (1) **Đã chốt** (tự duyệt, 28/12/2026): thư báo nhóm không còn tách riêng (Đ15); bên gửi không so phiên bản quy tắc và Alert Management chỉ có một bên giao tại một thời điểm (Đ32, mục 21.1). Thay phần bộ đếm ở mục (1) của dòng trên; danh sách gửi đi vẫn gồm quy tắc xoá trong 25 giờ. Sửa theo: mục 16–29, 06.22 mục 19–32. (2) Đề xuất của người viết, chưa chốt: cách cô lập lỗi của vòng giao (Đ14, mục 21.1); thêm cảnh báo hệ thống `integration.email_rejected` (Đ18, mục 21.3); `email_match.queued_at` để đối soát không bị báo là chờ lâu (mục 18, 21.2); dòng xét lại quá 24 giờ được xét một lượt cuối bằng bản chép đang có, kể cả quy tắc theo nhóm, và đếm số bỏ (mục 19). Sửa theo: mục 16–29. Chưa sửa theo: 04.3, 06.23, GLOSSARY, README của thư mục (mục 27).

**Thay đổi 28/12/2026** Theo lượt review độc lập thứ ba của phần email, **bản nháp, chưa duyệt**; mục 1–15 không đổi. (1) **Đã chốt** (tự duyệt, 28/12/2026): trần Q7 đếm theo (quy tắc, người nhận) ([06.22 Đ22](22-integration-service.md#192-điểm-duyệt-của-phần-gửi)); Đ19 và ví dụ mục 17 viết lại theo đó. (2) Dòng lỗi vĩnh viễn xếp sau (`failed_at`); đối soát gửi kèm `matched_at`; ảnh quy tắc mang `group_id`; mọi mốc giờ do đồng hồ service truyền vào; thứ tự nâng cấp thêm Identity & Access. Sửa theo: mục 16–29, 06.22 mục 19–32. Chưa sửa theo: như các dòng trên.

**Thay đổi 28/12/2026** Tự duyệt phần email sau lượt review độc lập thứ tư, không đổi SQL hay hợp đồng ở đây; mục 1–15 không đổi. (1) **Đã chốt** (tự duyệt, 28/12/2026): mọi điểm Đ ở mục 16.2; việc mở 1, 2, 6, 7 ở mục 28. Sửa theo: đầu trang, mục 16, 28, 29, [README](README.md). 04.3 v1.27, [06.23](23-danh-tinh-va-quan-tri.md) mục 1.2, GLOSSARY, ticket 11–18. Chưa sửa theo: không có phần tài liệu nào; mã ở ticket 12–18.

**Thay đổi 28/12/2026** Làm phần Alert Management theo [ticket 13 của Phase 5](../../.scratch/phase-5-siem-email-tip/issues/13-email-ngay-khi-nghiem-trong.md). (1) **Đã chốt** (tự duyệt, 28/12/2026): `link_reset` không hạ cờ đã báo của đường tới Integration Service khi còn dòng chờ quá 15 phút; câu cũ cho cảnh báo hệ thống lặp ở mỗi vòng khi lời gọi thăm được mà hàng chờ vẫn kẹt. Sửa theo: mục 21.3. (2) **Đã chốt** (tự duyệt, 28/12/2026): dòng xét lại bị xoá khi không còn quy tắc theo nhóm nào có thể khớp nó (`recheck_waits`), thay vì nằm 24 giờ rồi bị đếm là hết hạn; `recheck_lock_alert` đọc thêm `source`; giao dịch xét lại đặt hạn mỗi câu 2 giây. Sửa theo: mục 19.2. (3) **Đã chốt** (tự duyệt, 28/12/2026): trang Quy tắc email mở từ trang Tích hợp, không thêm mục vào thanh điều hướng đã đầy. Sửa theo: mục 23. (4) Chưa làm ở ticket này: chọn theo nhóm, bản chép cây và cảnh báo `integration.group_sync_failed` (ticket 14; hiện chọn nhóm bị từ chối bằng `GROUP_UNKNOWN`), cột tình trạng gửi của từng quy tắc (ticket 17). Chưa sửa theo: không có.

**Thay đổi 28/12/2026** Làm phần nhóm theo [ticket 14 của Phase 5](../../.scratch/phase-5-siem-email-tip/issues/14-quy-tac-theo-nhom-va-nguon.md). (1) **Đã chốt** (tự duyệt, 28/12/2026): một phản hồi cây nhóm bị bỏ khi một lượt đồng bộ khác đã ghi sau lúc nó đọc dấu; không có kiểm này thì lượt đồng bộ của lời lưu quy tắc và vòng 10 giây chạy chồng nhau, và phản hồi cũ đè bản mới. Sửa theo: mục 20. (2) **Đã chốt** (tự duyệt, 28/12/2026): đọc được cây mà không ghi được bản chép cũng tính là lần đồng bộ hỏng, để cảnh báo `integration.group_sync_failed` thấy được. Sửa theo: mục 20. (3) **Đã chốt** (tự duyệt, 28/12/2026): banner cây nhóm cũ trên Console chỉ tính quy tắc theo nhóm **đang bật**, và nói cả trường hợp chưa chép được lần nào. Sửa theo: mục 23. Chưa sửa theo: không có.

**Thay đổi 28/12/2026** Theo [ticket 17 của Phase 5](../../.scratch/phase-5-siem-email-tip/issues/17-lich-su-gui-30-ngay.md) (tự duyệt, 28/12/2026). Thiết kế không đổi. (1) Trang Quy tắc email có cột "Gửi 24 giờ qua" lấy từ `rule-health` và liên kết tới trang Lịch sử email, giải quyết phần "cột tình trạng gửi" ở (4) của dòng ticket 13 phía trên. Sửa theo: không cần. Chưa sửa theo: không có.

**Thay đổi 28/12/2026** Theo lượt soát code cả Đợt 2 (tự duyệt, 28/12/2026). (1) Số cảnh báo chưa xét được gồm cả dòng đang chờ cây mà lượt xét lại hỏng. Sửa theo: mục 19.2. (2) Quy tắc, cập nhật và thư báo bị bên gửi từ chối được đếm ở `edr_alert_email_refused_total`. Sửa theo: mục 25. (3) `ListEmailRulesResponse` thêm `server_time` (trường 9), để Console không so giờ máy chủ với đồng hồ trình duyệt. Sửa theo: mục 22.1, 23, `proto/`, `gen/`. Chưa sửa theo: không có.

**Thay đổi 28/12/2026** Ticket 18 của Phase 5, nghiệm thu Đợt 2 (tự duyệt, 28/12/2026). Thiết kế không đổi. (1) `lab-smoke` đưa thư về một cảnh báo Nghiêm trọng của KT-05 tới máy chủ thư giả và đo độ trễ; `lab-console` đi từ khai máy chủ thư tới mở cảnh báo bằng liên kết trong thư, với ba vai trò; `lab-upgrade` nâng từ cuối Đợt 1 theo mục 25, lùi không chạy `goose down` rồi lên lại. Số đo ở [06.22 mục 32](22-integration-service.md#32-email-kiểm-tra-bản-nháp). (2) Ca giết tiến trình chạy bằng tiến trình thật ở test tích hợp (`email_process_test.go`), không phải ở lab. Sửa theo: dòng Trạng thái. Chưa sửa theo: không có.

**Thay đổi 28/12/2026** Theo một lần CI lỗi trên `main` (tự duyệt, 28/12/2026): bên nhận hồi lại hay hỏng giữa một vòng giao làm cảnh báo không hỏng bị từ chối hẳn và mất email. (1) Trước khi từ chối, bên giao gửi lại cảnh báo nghi hỏng giữa hai lần gửi một cảnh báo đã đi được. Sửa theo: mục Đ14, 21.1, Kiểm thử. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Ticket 23 của Phase 5 (tự duyệt, 29/12/2026). (1) Thêm luật cảnh báo hệ thống `integration.ioc_pull_held`, ai có `alerts.read` cũng xem được như cảnh báo SIEM. Sửa theo: mục 3.2, 6.1. Chưa sửa theo: luật `integration.ioc_source_failing` (ticket 26).

**Thay đổi 29/12/2026** Ticket 26 của Phase 5 (tự duyệt, 29/12/2026). (1) Thêm luật cảnh báo hệ thống `integration.ioc_source_failing`, ai có `alerts.read` cũng xem được như các cảnh báo của Integration Service. Sửa theo: mục 3.2, 6.1; giải quyết phần Chưa sửa theo của dòng ticket 23. Chưa sửa theo: không có.

**Thay đổi 30/12/2026** Ticket 13 của Phase 6 (tự duyệt, 30/12/2026, [06.21 mục 9.2](21-nang-cap-agent.md#92-ngừng)). (1) Thêm luật cảnh báo hệ thống `agent.upgrade_halted` của Agent Management, ai có `alerts.read` cũng xem được như cảnh báo SIEM. Sửa theo: mục 3.2, 6.1. Chưa sửa theo: không có.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 18 của Phase 6): thêm hai luật hệ thống `content.trial_held` và `content.import_overdue` theo [06.20 mục 30](20-update-service.md). Không đổi khuôn bản tin. Sửa theo: mục 3.2. Chưa sửa theo: không.

**Thay đổi 30/12/2026** Ticket 20 của Phase 6, theo [LLD 9.4 mục 22](09-04-ket-qua-bao-ve-tai-may.md#22-cảnh-báo) (tự duyệt, 30/12/2026). (1) Hai loại cảnh báo hệ thống `agent.protection_off` và `agent.protection_off_many`; `SystemAlert` thêm `Facts`, `Action`, `Agents`, `BurstID`, `GroupAt`; Console thêm nhãn cho `edr.protection_burst`. Sửa theo: mục 3.2. Chưa sửa theo: không.

**Thay đổi 02/01/2027** Theo [LLD 9.14](09-14-dashboard-va-so-lieu-theo-ngay.md) đã duyệt (tự duyệt, 02/01/2027). Nêu những gì ticket 28 đổi: lọc theo nhóm cha bằng bản chép cây nhóm của chính Alert Management, lọc theo đối tượng, hai RPC cho dashboard, cách đếm cho người bị giới hạn nhóm, một index, và `EDR_ALERT_MANAGEMENT_AGENT_MANAGEMENT_ADDR` thành bắt buộc. Sửa theo: mục 6.2, 6.3, 9.1, 9.2, 12, 20, 25. Chưa sửa theo: khối Protobuf mục 9.1, ticket 28 sửa cùng tệp `.proto`.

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
| `agent.protection_off` | Lớp bảo vệ bị tắt hoặc lỗi quá 15 phút | Cao, 70 | Máy | `af8c476e-8598-4cbe-820f-bc9f1a07c1ac` |
| `agent.protection_off_many` | Nhiều Máy cùng mất lớp bảo vệ | Cao, 70 | Đợt (`edr.protection_burst`) | `7ae2fa33-5eb5-4051-8d24-17dbb0463a67` |
| `integration.siem_unreachable` | Không gửi được cảnh báo tới SIEM | Trung bình, 50 | Kết nối (`edr.integration` = `siem`) | `7ecaae7f-df4a-43cb-a468-6777ddcd695b` |
| `integration.siem_backlog` | Bản tin chờ gửi SIEM sắp mất hoặc đã mất | Cao, 70 | Kết nối (`edr.integration` = `siem`) | `14ec2e9c-49ea-4e95-aea7-e3125c4e6a0a` |
| `integration.ioc_pull_held` | Nguồn IoC có bản kéo chờ xác nhận | Trung bình, 50 | Nguồn IoC (`edr.integration` = `ioc:<tên nguồn>`) | `e9dfecf3-5680-4874-b00d-5572d16deb33` |
| `integration.ioc_source_failing` | Nguồn IoC đang hỏng | Trung bình, 50 | Nguồn IoC (`edr.integration` = `ioc:<tên nguồn>`) | `7cb91f4e-b4ed-48e9-be10-e9efb18cb49a` |
| `agent.upgrade_halted` | Phiên bản Agent bị ngừng vì nhiều Máy lỗi | Cao, 70 | Phiên bản và lần ngừng (`edr.agent_version`) | `84a55279-5354-48c9-9d85-0069e43a70a1` |
| `content.trial_held` | Bộ nhận diện đang thử bị giữ lại | Trung bình, 50 | Bản và lần giữ (`edr.content_release`) | `3c0f4b7e-8d6a-4f0b-9a51-2e7d5c1b9f43` |
| `content.import_overdue` | Quá 7 ngày chưa nhập bộ nhận diện mới | Trung bình, 50 | Bản mới nhất và lần nhắc (`edr.content_release`) | `b91a6d25-47fe-4c3a-8f02-6d1e0a94c7b8` |

"Agent mới đăng ký" gộp theo nhóm vì triển khai 1.000 Máy trong một ngày sẽ sinh 1.000 cảnh báo nếu gộp theo Máy, và che mất cảnh báo thật. Gộp theo nhóm thì mỗi nhóm một dòng mỗi ngày, mở ra có danh sách Máy.

Hai loại `integration.siem_*` do Integration Service gửi, cùng khuôn và cùng cách tính `alert_id`; điều kiện sinh ra chúng ở [06.22 mục 8](22-integration-service.md#8-cảnh-báo-hệ-thống). Chúng không gắn Máy hay nhóm và không nêu địa chỉ SIEM.

`integration.ioc_pull_held` và `integration.ioc_source_failing` cũng do Integration Service gửi, cùng khuôn, mỗi loại một cảnh báo cho mỗi nguồn; điều kiện ở [06.22 mục 40](22-integration-service.md#40-nguồn-ioc-cảnh-báo-hệ-thống). Mô tả không nêu URL của nguồn.

`agent.upgrade_halted` do Agent Management gửi từ bảng `agent_version_halt`, không gắn Máy hay nhóm ([06.21 mục 9.2](21-nang-cap-agent.md#92-ngừng)). Giá trị thực thể ghi cả giờ ngừng, ví dụ `1.1.0 (ngừng 2027-01-15 16:40 UTC)`, để lần ngừng thứ hai trong ngày là cảnh báo mới chứ không nhập vào cảnh báo SOC đã đóng.

Hai loại `content.*` do Agent Management gửi từ bảng `content_alert`, không gắn Máy hay nhóm ([06.20 mục 30](20-update-service.md#30-cảnh-báo)). Giá trị thực thể ghi phiên bản và giờ tới giây, ví dụ `2026.112.1 (2027-01-15 16:40:12 UTC)`.

Bốn loại về huỷ đăng ký và gỡ Agent (`agent.unenrolled`, `agent.uninstalled…`) có từ Đợt 4 của Phase 4 ([LLD 9.7 mục 5.4](09-07-vong-doi-agent.md#54-cảnh-báo), người dùng, 26/12/2026) và chỉ đi bằng khuôn hiện tại. Bản tin mang đủ tên, mức độ và cách gộp, nên Alert Management bản cũ vẫn nhận được. ID lần phát sinh của ba loại gỡ tính từ `agent_id`: khôi phục database của Agent Management rồi đọc lại tin gỡ thì không sinh cảnh báo thứ hai.

Hai loại `agent.protection_off*` do Agent Management gửi, điều kiện và cách chọn riêng hay chung ở [LLD 9.4 mục 20 và 22](09-04-ket-qua-bao-ve-tai-may.md#22-cảnh-báo). Chúng mang tên Máy nên không vào `GlobalRuleIDs()`. `SystemAlert` có thêm năm trường cho hai loại này, loại khác để trống: `Facts` (câu dữ kiện, đứng đầu mô tả), `Action` (thay câu việc cần làm của luật khi Máy im lặng), `Agents` (danh sách Máy của loại chung, mỗi bản tin tối đa 1.000), `BurstID` (khoá gộp của loại chung) và `GroupAt` (giờ dùng để tính cửa sổ gộp thay cho `OccurredAt`, bằng giờ mở đợt). Cảnh báo chung gộp theo thực thể `edr.protection_burst`, nên đợt kéo qua mốc đổi ngày vẫn là một cảnh báo; Console hiện thực thể đó là “Đợt mất bảo vệ” kèm giờ thấy đầu tiên thay cho UUID.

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

**Cùng ngoại lệ cho cảnh báo kết nối SIEM** ([06.22 mục 8](22-integration-service.md#8-cảnh-báo-hệ-thống), tự duyệt, 28/12/2026): hai luật `integration.siem_*` và hai luật `integration.ioc_*` ở mục 3.2 ai có `alerts.read` cũng thấy, và người giới hạn nhóm chỉ xem. Chúng nói về đường ra của cả hệ thống, không về Máy nào. Luật `agent.upgrade_halted` cũng vậy, vì phiên bản bị ngừng có hiệu lực với mọi nhóm và cảnh báo không nêu Máy nào (tự duyệt, 30/12/2026). Danh sách `rule_id` được xem chung là `alertcontract.GlobalRuleIDs()`.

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
| `object_type`, `object` (từ ticket 28) | Đi cùng nhau. Loại là `hash`, `ip` hoặc `account`; cảnh báo có đúng đối tượng đó. Dashboard dùng nó để số và danh sách khớp nhau ([LLD 9.14 mục 6.2](09-14-dashboard-va-so-lieu-theo-ngay.md#62-đối-tượng-nguy-hại)) |

Cảnh báo phải khớp mọi bộ lọc được đặt. Bộ lọc chỉ thu hẹp phạm vi nhóm của người gọi: `machine_id`, `group_id` và phần tên Máy của `q` chỉ nhìn các dòng `alert_agent` thuộc phạm vi.

**Lọc theo nhóm cha** ([LLD 9.3 mục 23.4](09-03-gui-xuong-agent.md#234-lọc-theo-nhóm-cha), đã duyệt). Chọn một nhóm là chọn nhóm đó và mọi nhóm bên dưới, trong phạm vi của người xem, gồm cả nhóm con đã xoá trong 460 ngày gần nhất. API Gateway gọi `ResolveGroupFilter` của Agent Management rồi gửi danh sách ID, tối đa 2.000 nhóm; Alert Management lọc bằng `group_id = ANY (…)`, vẫn kèm điều kiện phạm vi. `AlertFilter.group_id` của API Gateway bản cũ được hiểu là danh sách một nhóm. Chọn nhóm gốc là không lọc theo nhóm.

**Từ ticket 28**, API Gateway gửi thẳng nhóm đang chọn (`under_group_id`) và Alert Management tự bung bằng bảng `group_node` ([LLD 9.14 mục 6.1](09-14-dashboard-va-so-lieu-theo-ngay.md#61-nhóm-đang-chọn)). Agent Management dừng thì vẫn lọc được. Nghĩa của bộ lọc không đổi. Chưa chép cây được lần nào thì trả 503 `GROUP_TREE_NOT_READY`.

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

Từ ticket 28 của Phase 6 ([LLD 9.14 mục 6](09-14-dashboard-va-so-lieu-theo-ngay.md#6-hai-khối-về-cảnh-báo)):

- Hai RPC mới, `ListTopObservables` và `GetHandlingSummary`, cho hai khối của dashboard. `GetHandlingSummary` dùng lại phép đếm của `CountAlerts` với khoảng giờ.
- Người bị giới hạn nhóm thì đếm bằng hai vế cộng lại, thay cho điều kiện có chữ `OR` ([mục 6.4 của nó](09-14-dashboard-va-so-lieu-theo-ngay.md#64-đếm-cho-người-bị-giới-hạn-nhóm)). Kết quả như cũ, chỉ nhanh hơn.
- Index `alert_new_oldest` cho danh sách "Mới chờ lâu nhất". Mọi giao dịch đọc đặt `plan_cache_mode = force_custom_plan`, vì kế hoạch dùng chung có thể bỏ qua index này.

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

Hợp đồng đang chạy, chép từ `proto/edr/internal/alertmanagement/v1/alert_management.proto`. `make proto-sync` so khối này với tệp đó. Ticket 28 thêm bộ lọc và hai RPC theo [LLD 9.14 mục 9.2](09-14-dashboard-va-so-lieu-theo-ngay.md#92-alert-management).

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
| `GET /dashboard/objects`, `GET /dashboard/alerts` (từ ticket 28) | `alerts.read` | Cả ba vai trò | Hai khối của dashboard, [LLD 9.14 mục 9.3](09-14-dashboard-va-so-lieu-theo-ngay.md#93-rest) |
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
| `EDR_ALERT_MANAGEMENT_AGENT_MANAGEMENT_ADDR` | xem mục 25 | Nơi chép cây nhóm. Bắt buộc từ ticket 28 của Phase 6 |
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

## 16. Email: mục tiêu và ranh giới

Mục 16–29 là phần email của Phase 5, Đợt 2 ([ticket 11](../../.scratch/phase-5-siem-email-tip/issues/11-lld-email.md)), phía Alert Management. Phía gửi ở [06.22 mục 19–32](22-integration-service.md#19-email-đợt-2-mục-tiêu-và-ranh-giới). **Đã duyệt (tự duyệt, 28/12/2026).** Số `Đ` từ `Đ13` trở đi ở đây và ở 06.22 là một dãy chung của LLD email, nối tiếp dãy `Đ1`–`Đ12` của 06.22.

Administrator đặt quy tắc email: mức độ tối thiểu, nhóm, nguồn và người nhận. Alert Management xét quy tắc ở mọi bản tin, quyết định cảnh báo nào cần email, rồi giao cho Integration Service gửi.

Phần dễ sai nhất là **mất mà không ai biết**: cảnh báo khớp quy tắc nhưng không bao giờ tới hộp thư, và không có dòng nào nói vì sao. Vì vậy mọi cảnh báo đã khớp đều kết thúc ở một dòng lịch sử gửi, hoặc được đếm trên trang Quy tắc khi bên gửi không nhận được nó; còn chỗ nào đường giao bị kẹt thì có cảnh báo hệ thống.

Ngoài phạm vi: địa chỉ email trong tài khoản người dùng, mẫu email tuỳ chỉnh, nhắn tin, webhook ([spec](../../.scratch/phase-5-siem-email-tip/spec.md), Out of Scope).

### 16.1 Đã chốt

| Q (Phase 5) | Điều đã chốt | Ở đâu |
| --- | --- | --- |
| Q6 | Mỗi cặp quy tắc và cảnh báo tối đa một email, vào lần đầu khớp, kể cả khớp muộn. Xét ở mọi bản tin (việc mở 7 của mục 15). "Đã có email thì không xét nữa": dòng ghi việc bỏ không tính là đã có email (Đ33) | 19.1 |
| Q8 | Quy tắc gồm tên, mức độ tối thiểu, nhóm hoặc "Mọi nhóm", nguồn, 1–20 địa chỉ | 18 |
| Q20 | Nhóm gồm cả nhóm con, kể cả tạo sau; khớp khi có ít nhất một Máy của bản tin thuộc nhóm, theo cây lúc nhận. Cảnh báo không gắn Máy chỉ khớp "Mọi nhóm" | 19, 20 |
| Q34 | Quy tắc mới hoặc vừa sửa chỉ xét bản tin tới sau lúc lưu; cảnh báo cũ còn tiếp diễn vẫn sinh email | 19.1 |
| Q35 | Bản tin tạo quá 24 giờ trước thì không sinh email, lịch sử ghi "bỏ vì quá cũ" | 19.1 |
| Q36 | Cảnh báo đã đóng trước lúc gửi thì bỏ khỏi email gom | 19.3 |
| Q13 | Chỉ Administrator xem và sửa quy tắc, người nhận, lịch sử | 22.3 |

### 16.2 Điểm duyệt của phần quy tắc

Người viết chốt mọi điểm khi tự duyệt (28/12/2026).

| # | Đề xuất | Nếu không theo |
| --- | --- | --- |
| Đ13 | **Đã chốt (tự duyệt, 28/12/2026).** **Điểm (c).** Alert Management giữ một bản chép cây nhóm, đồng bộ mỗi 10 giây qua RPC mới của Agent Management. Quy tắc xét ngay trong giao dịch nhận bằng bản chép, và cảnh báo có quy tắc theo nhóm chưa khớp được **xét lại** sau lần đồng bộ kế tiếp (mục 19.2). Một dòng chờ xét lại cho mỗi cảnh báo, không dòng nào sống quá 24 giờ | Hỏi Agent Management trong giao dịch nhận thì Agent Management dừng là việc nhận cảnh báo dừng theo. Chỉ xét một lần bằng bản chép thì Máy ở nhóm vừa tạo hay vừa dời không được báo, không ai biết |
| Đ14 | **Đã chốt (tự duyệt, 28/12/2026).** **Điểm (d).** Dòng `email_match` chính là hàng chờ. Một bản Alert Management gọi `DeliverEmailMatches` của Integration Service; lỗi tạm thì thử lại, lỗi vĩnh viễn thì tách đôi lô tới đúng mục hỏng, chờ quá 7 ngày thì thôi. Chỉ từ chối hẳn một cảnh báo khi nó vẫn lỗi trong lúc một cảnh báo khác đi được ngay trước và ngay sau (mục 21.1). Bên nhận là nơi duy nhất quyết cặp quy tắc và cảnh báo đã có email chưa. Mỗi 5 phút hai bên đối soát phần khớp 24 giờ gần nhất (mục 21) | Topic mới là đổi 04.3 và thêm ACL. Integration Service tự kéo thì đảo chiều của 04.3 mục 9.12 bước 9. Không đối soát thì khôi phục database của Integration Service làm mất email mà không dòng nào nói |
| Đ15 | **Đã chốt (tự duyệt, 28/12/2026).** Nhóm của quy tắc bị xoá, hay biến khỏi cây (Agent Management khôi phục về bản cũ): quy tắc giữ nguyên và không còn khớp cảnh báo mới; trang ghi rõ, và người nhận của quy tắc được gửi **một email báo**. Nhóm quay lại thì quy tắc khớp lại. thư báo tách riêng; cảnh báo không bao giờ nhập vào nó, nó không mang và không giữ chỗ cảnh báo | Chỉ ghi trên trang thì đội đó ngừng nhận cảnh báo mà không hay. Tự đổi sang "Mọi nhóm" thì họ nhận cảnh báo của nhóm khác. Chặn xoá nhóm thì Agent Management phải gọi Alert Management |
| Đ16 | **Đã chốt (tự duyệt, 28/12/2026).** Một quy tắc chọn được nhiều nguồn (mặc định cả bốn). Tên quy tắc duy nhất; tối đa 100 quy tắc | Một nguồn mỗi quy tắc: đội muốn luật và IoC phải tạo hai quy tắc và có thể nhận hai thư. Không trần thì mỗi bản tin xét không giới hạn quy tắc |
| Đ17 | **Đã chốt (tự duyệt, 28/12/2026).** Lỗi khi xét quy tắc không làm mất và không làm kẹt cảnh báo: huỷ riêng phần xét bằng `SAVEPOINT` (mọi lỗi của phần xét, kể cả lỗi phía Go và quá hạn 2 giây), giữ cảnh báo, xét lại sau với số lần thử giãn dần, tối đa 24 giờ | Một lỗi trong phần email đẩy bản tin vào `alert_reject` (cảnh báo biến khỏi Console) hoặc chặn partition |
| Đ18 | **Đã chốt (tự duyệt, 28/12/2026).** Alert Management có ba cảnh báo hệ thống mức Trung bình: không liên lạc được Integration Service quá 15 phút, không đồng bộ được cây nhóm quá 15 phút khi có quy tắc theo nhóm, và có cảnh báo bị Integration Service từ chối hẳn (mục 21.3). Thêm ngoài bảng cảnh báo hệ thống của spec | Integration Service chết, sai chứng chỉ hay từ chối một cảnh báo thì không email, và không cảnh báo nào ([06.22 việc mở 6](22-integration-service.md#17-việc-còn-mở)) |
| Đ19 | **Đã chốt (tự duyệt, 28/12/2026).** Cảnh báo đang chờ trong email gom mà tăng lên Nghiêm trọng thì được gửi ngay khi người nhận còn dưới trần Q7 ([06.22 Đ22](22-integration-service.md#192-điểm-duyệt-của-phần-gửi)). Vẫn một email cho mỗi cặp quy tắc và cảnh báo | Cảnh báo Nghiêm trọng đợi hết cửa sổ, tới 5 phút, trái Q7 |
| Đ32 | **Đã chốt (tự duyệt, 28/12/2026).** Bên gửi không so phiên bản quy tắc: nó ghi đè theo ảnh tới sau, và các lần nhận xếp hàng bằng khoá. Alert Management chỉ có một bên giao tại một thời điểm và gửi lại ảnh quy tắc ít nhất mỗi phút (mục 21.1), nên ảnh cũ lỡ tới muộn bị ghi đè trong một phút, và khôi phục database nào cũng tự khớp lại | So bộ đếm hay giờ giữa hai kho thì khôi phục một bên làm quy tắc kẹt ở bản cũ, phải thêm đường vượt số (`CODING_STANDARDS.md`, "Thời gian giữa nhiều máy") |
| Đ33 | **Đã chốt (tự duyệt, 28/12/2026).** Cặp đã có `email_match` được hỏi lại bên gửi khi có thể chưa ai nhận: bản trước "quá cũ", cảnh báo mở lại, hay lần khớp đã quá 25 giờ. Bên gửi bỏ qua cặp đã có email: có mục đang chờ, đã gửi, có thể đã tới hay bị từ chối hẳn | Một lần bỏ vì quá cũ hay hết hạn chiếm luôn cặp: cảnh báo còn tiếp diễn (luật gộp tới 7 ngày) không bao giờ có email |

## 17. Email: ví dụ xuyên suốt

Ngày 28/12/2026. Cây nhóm: "Toàn tổ chức" có "Kho" và "Kế toán". Ba quy tắc, cả ba lấy mọi nguồn:

| Quy tắc | Nhóm | Mức tối thiểu | Người nhận |
| --- | --- | --- | --- |
| Kho | Kho | Trung bình | `kho-it@corp.test` |
| Kế toán | Kế toán | Trung bình | `ketoan-it@corp.test` |
| Trực đêm | Mọi nhóm | Nghiêm trọng | `truc@corp.test`, `quanly@corp.test` |

Sau đó Administrator tạo nhóm con "Kế toán 2" dưới "Kế toán" và chuyển Máy KT-11 vào.

| Giờ | Việc xảy ra | Alert Management | Integration Service |
| --- | --- | --- | --- |
| 22:40:00 | KT-05 (Kho) có cảnh báo "certutil tải tệp từ Internet", mức Trung bình | Khớp "Kho" trong giao dịch nhận; ghi `email_match`; giao trong chưa tới 1 giây | Một mục chờ cho `kho-it`, cửa sổ tới 22:45:00 |
| 22:41:05 | Bản tin mới của cùng cảnh báo, thêm KT-11 (Kế toán 2) | "Kế toán" khớp vì "Kế toán 2" là nhóm con. "Kho" đã có email của cảnh báo này nên không xét | Một mục chờ cho `ketoan-it`, cửa sổ tới 22:46:05 |
| 22:43:00 | Cảnh báo lên mức Cao | Không quy tắc mới khớp; cập nhật mức độ của hai dòng đã khớp | Sửa mức độ của hai mục đang chờ |
| 22:44:00 | Cảnh báo lên Nghiêm trọng | "Trực đêm" khớp lần đầu; hai dòng kia được đánh dấu tăng mức (Đ19) | Gửi ngay bốn thư: `truc`, `quanly`, `kho-it`, `ketoan-it`; mỗi người tính một thư trong trần 10 của quy tắc. Tới hộp thư 22:44:05 |
| 02:10 | Một đợt IoC: 200 cảnh báo Nghiêm trọng ở "Kho" trong 1 phút | 200 dòng khớp "Trực đêm" và 200 dòng khớp "Kho" | Mỗi người nhận tối đa 10 thư gửi ngay của mỗi quy tắc, mỗi thư mang các cảnh báo đang chờ lúc đó; phần còn lại chờ cửa sổ tới 02:15 rồi đi một thư gom: liệt kê tối đa 100, phần dư chỉ đếm |
| 03:00 | Máy chủ email ngừng | Vẫn nhận và giao như thường | Mục dồn lại; mỗi cặp thử lại 10 tới 60 giây |
| 03:15 | | Nhận cảnh báo hệ thống từ Integration Service | Không gửi được quá 15 phút: gửi cảnh báo "Không gửi được email" lên topic `alert` |
| 05:00 | Máy chủ email chạy lại | | Trong 1 phút, mỗi người nhận một thư gộp cho mỗi quy tắc. Cảnh báo đã đóng không còn trong đó |
| 06:10 | Hộp thư `truc` đầy (máy chủ trả 452); một cảnh báo Nghiêm trọng mới ở Kho | Khớp "Kho" và "Trực đêm" như thường | `kho-it` và `quanly` nhận ngay. Mục của `truc` chờ, thử lại 10 tới 60 giây |
| 06:15 | Thêm một cảnh báo Nghiêm trọng ở Kho | Như trên | `kho-it` và `quanly` nhận thư mới ngay; `truc` giờ có 2 mục chờ |
| 06:20 | Hộp thư `truc` được dọn | | `truc` nhận **một** thư 2 cảnh báo. `quanly` không nhận lại gì |

## 18. Email: dữ liệu

Migration `internal/alertmanagement/migrations/00006_quy_tac_email.sql`. Chỉ thêm bảng; khoá ngoại tới `alert` cần khoá ghi ngắn trên bảng đó, nên đặt `lock_timeout`.

```sql
SET LOCAL lock_timeout = '5s'; -- Khoá ngoại tới alert chặn ghi trong chốc lát; chờ lâu hơn thì migration dừng, chạy lại sau.

-- Bộ đếm phiên bản của toàn bộ quy tắc, đúng một dòng. Chỉ database này đọc nó; bên gửi không so phiên bản (Đ32).
CREATE TABLE email_rules_state (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1), -- Một dòng duy nhất; CHECK chặn dòng thứ hai.
  version bigint NOT NULL DEFAULT 0, -- Tăng trong giao dịch của mỗi lần tạo, sửa, xoá quy tắc (Q34); khoá dòng này cũng xếp hàng các lần lưu.
  delivered_version bigint NOT NULL DEFAULT 0 -- version của ảnh quy tắc gần nhất bên gửi đã nhận; khác version là còn thay đổi chưa tới.
);
INSERT INTO email_rules_state (id) VALUES (1);

-- Quy tắc email. Xoá là đánh dấu deleted_at: dòng đã khớp và lịch sử gửi còn trỏ tới rule_id.
CREATE TABLE email_rule (
  rule_id uuid PRIMARY KEY, -- Do Alert Management sinh; Integration Service dùng nó để loại trùng.
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100), -- Tên hiện trên trang và trong thư.
  min_severity smallint NOT NULL CHECK (min_severity BETWEEN 2 AND 5), -- Mức tối thiểu của cảnh báo; 5 là Nghiêm trọng.
  group_id uuid, -- Nhóm áp dụng, gồm nhóm con; NULL: "Mọi nhóm", gồm cả cảnh báo không gắn Máy.
  sources text[] NOT NULL -- Nguồn cảnh báo được lấy (Đ16).
    CHECK (cardinality(sources) BETWEEN 1 AND 4 AND sources <@ ARRAY['rule', 'ioc', 'endpoint', 'system']),
  recipients text[] NOT NULL CHECK (cardinality(recipients) BETWEEN 1 AND 20), -- Địa chỉ chữ thường, đã kiểm ở dịch vụ (Q8).
  digest_minutes smallint NOT NULL CHECK (digest_minutes BETWEEN 1 AND 5), -- Độ dài cửa sổ gom (Q7).
  enabled boolean NOT NULL, -- false: không xét; email đã xếp vẫn gửi.
  revision bigint NOT NULL CHECK (revision >= 1), -- Tăng mỗi lần lưu; người lưu dựa trên bản cũ bị từ chối.
  effective_version bigint NOT NULL, -- version lúc điều kiện khớp đổi lần cuối (tạo, bật, đổi mức, nhóm, nguồn); xét lại dùng nó (Q34).
  created_at timestamptz NOT NULL, -- Giờ tạo.
  updated_at timestamptz NOT NULL, -- Giờ lưu gần nhất, chỉ để hiển thị.
  updated_by uuid NOT NULL, -- Administrator lưu gần nhất.
  deleted_at timestamptz, -- NULL: đang dùng.
  group_gone_at timestamptz, -- Lúc thấy nhóm của quy tắc không còn (Đ15); NULL: nhóm còn.
  notice_pending boolean NOT NULL DEFAULT false -- true: email báo nhóm không còn chưa được Integration Service nhận.
);
CREATE UNIQUE INDEX email_rule_name ON email_rule (lower(name)) WHERE deleted_at IS NULL; -- Đ16.

-- Cảnh báo đã khớp quy tắc, một dòng cho mỗi cặp. Cũng là hàng chờ giao sang Integration Service (Đ14).
-- Việc "đã gửi email cho cặp này chưa" (Q6) do Integration Service quyết; dòng ở đây chỉ nói đã hỏi nó.
CREATE TABLE email_match (
  rule_id uuid NOT NULL REFERENCES email_rule, -- Quy tắc đã khớp.
  alert_id bytea NOT NULL REFERENCES alert ON DELETE CASCADE, -- Cảnh báo; bị xoá theo hạn lưu thì dòng này đi theo.
  matched_at timestamptz NOT NULL, -- Lúc khớp gần nhất theo đồng hồ service; tuổi gửi kèm và hạn 7 ngày tính từ đây.
  detection_name text NOT NULL CHECK (length(detection_name) BETWEEN 1 AND 200), -- Tên luật phát hiện, không phải tiêu đề cảnh báo (Q9).
  severity_id smallint NOT NULL CHECK (severity_id BETWEEN 2 AND 5), -- Mức của cảnh báo; tăng theo bản tin sau.
  machine_count integer NOT NULL CHECK (machine_count >= 0), -- Số bản cài trong cảnh báo lúc khớp.
  hostnames text[] NOT NULL CHECK (cardinality(hostnames) <= 10), -- Tên tối đa 10 Máy, Máy của bản tin làm khớp đứng trước.
  group_ids uuid[] NOT NULL CHECK (cardinality(group_ids) <= 10), -- Nhóm của các Máy trên; tên đổi ra lúc giao.
  event_count bigint NOT NULL CHECK (event_count >= 0), -- "Số lần" lúc khớp.
  first_seen_at timestamptz NOT NULL, -- Giờ phát sinh đầu, theo đồng hồ của Máy.
  last_seen_at timestamptz NOT NULL, -- Giờ phát sinh cuối lúc khớp.
  topic_at timestamptz, -- Giờ broker nhận bản tin làm khớp (topic alert dùng LogAppendTime), để đo độ trễ; NULL: bản tin không qua topic.
  closed boolean NOT NULL, -- Cảnh báo đang đóng: email gom bỏ nó ra (Q36).
  too_old boolean NOT NULL, -- Bản tin tạo quá 24 giờ trước: chỉ ghi lịch sử, không gửi (Q35).
  delivery text NOT NULL DEFAULT 'pending' -- pending: chờ giao; delivered: đã nhận; rejected: bên nhận từ chối hẳn; expired: chờ quá 7 ngày.
    CHECK (delivery IN ('pending', 'delivered', 'rejected', 'expired')),
  dirty boolean NOT NULL DEFAULT false, -- true: closed hay severity_id đổi và Integration Service chưa nhận đổi đó.
  change_seq bigint NOT NULL DEFAULT 0, -- Tăng mỗi lần đổi closed hay severity_id; để xác nhận cập nhật không xoá đổi mới hơn.
  reopened boolean NOT NULL DEFAULT false, -- true: cảnh báo vừa được mở lại; bản tin kế tiếp hỏi lại Integration Service (Đ33).
  queued_at timestamptz NOT NULL, -- Lần gần nhất vào pending; tính "chờ bao lâu", kể cả sau đối soát.
  redelivery boolean NOT NULL DEFAULT false, -- true: đối soát thấy bên nhận không có; email đó có thể trùng.
  failed_at timestamptz, -- Lần gần nhất lỗi vĩnh viễn khi đi một mình; xếp sau các dòng chưa lỗi. NULL: chưa lỗi.
  PRIMARY KEY (rule_id, alert_id)
);
CREATE INDEX email_match_alert ON email_match (alert_id); -- Đổi trạng thái, tăng mức, xoá theo cảnh báo.
CREATE INDEX email_match_pending ON email_match (failed_at NULLS FIRST, severity_id DESC, matched_at)
  WHERE delivery = 'pending'; -- Chưa lỗi trước, rồi mức cao, cũ trước.
CREATE INDEX email_match_dirty ON email_match (failed_at NULLS FIRST, severity_id DESC, matched_at)
  WHERE dirty AND delivery = 'delivered'; -- Cập nhật cần gửi.
CREATE INDEX email_match_recent ON email_match (matched_at, rule_id, alert_id) WHERE delivery = 'delivered'; -- Đối soát theo trang.
CREATE INDEX email_match_undelivered ON email_match (matched_at) WHERE delivery IN ('rejected', 'expired'); -- Số đếm trên trang quy tắc.

CREATE SEQUENCE email_recheck_seq; -- Thứ tự đến, thay cho giờ: đồng hồ PostgreSQL bị chỉnh lùi không làm dòng nào bị bỏ sót.

-- Cảnh báo phải xét lại sau lần đồng bộ cây nhóm kế tiếp, hoặc vì lần xét đầu lỗi (Đ13, Đ17).
-- Một dòng cho mỗi cảnh báo và không dòng nào sống quá 24 giờ, nên cây không đồng bộ được lâu cũng không làm bảng phình.
CREATE TABLE email_recheck (
  alert_id bytea PRIMARY KEY REFERENCES alert ON DELETE CASCADE, -- Cảnh báo; bản tin sau của nó dồn vào dòng này.
  agent_ids uuid[] NOT NULL CHECK (cardinality(agent_ids) <= 1000), -- Máy của các bản tin, để đặt tên chúng lên đầu.
  group_ids uuid[] NOT NULL CHECK (cardinality(group_ids) <= 1000), -- Nhóm của các Máy đó lúc nhận sự kiện.
  detection_name text NOT NULL CHECK (length(detection_name) BETWEEN 1 AND 200), -- Như cột cùng tên của email_match.
  too_old boolean NOT NULL, -- true: mọi bản tin đã dồn vào đều tạo quá 24 giờ trước lúc nhận (Q35). Xét lại không so giờ lần nữa.
  topic_at timestamptz, -- Giờ broker nhận bản tin mới nhất.
  rules_version bigint NOT NULL, -- version quy tắc lúc nhận bản tin mới nhất; quy tắc đặt sau đó không áp (Q34).
  from_error boolean NOT NULL, -- true: lần xét đầu lỗi và quy tắc "Mọi nhóm" chưa được xét; không cần chờ cây.
  first_seq bigint NOT NULL DEFAULT nextval('email_recheck_seq'), -- Thứ tự của bản tin đầu; xét khi cây mới hơn nó.
  last_seq bigint NOT NULL DEFAULT nextval('email_recheck_seq'), -- Thứ tự của bản tin mới nhất; còn mới hơn cây thì giữ dòng.
  received_at timestamptz NOT NULL, -- Lúc nhận bản tin đầu theo đồng hồ service; quá 24 giờ thì xét lần cuối rồi xoá.
  attempts smallint NOT NULL DEFAULT 0, -- Số lần xét lại bị lỗi.
  next_try_at timestamptz -- Sau lỗi: sớm nhất được xét lại; NULL: ngay vòng tới.
);

-- Bản chép cây nhóm của Agent Management (Đ13). Không xoá dòng: sự kiện cũ còn mang nhóm đã xoá.
CREATE TABLE group_node (
  group_id uuid PRIMARY KEY, -- ID nhóm.
  name text NOT NULL CHECK (length(name) BETWEEN 1 AND 200), -- Tên để ghi trong thư.
  parent_id uuid, -- Nhóm cha; NULL ở nhóm gốc. Nhóm đã xoá giữ cha cuối cùng.
  deleted boolean NOT NULL, -- true: đã xoá ở Agent Management.
  missing boolean NOT NULL DEFAULT false -- true: không còn trong cây Agent Management trả về, ví dụ sau khi nó khôi phục về bản cũ.
);
-- Lần đồng bộ gần nhất, đúng một dòng.
CREATE TABLE group_sync (
  id smallint PRIMARY KEY DEFAULT 1 CHECK (id = 1), -- Một dòng duy nhất.
  fingerprint text NOT NULL DEFAULT '', -- Dấu của cây đã chép; gửi lại để Agent Management khỏi trả khi không đổi.
  synced_at timestamptz -- Lần gần nhất hỏi được; NULL khi chưa lần nào.
);
INSERT INTO group_sync (id) VALUES (1);

-- Tình trạng hai đường gọi của phần email, để báo khi hỏng (Đ18).
CREATE TABLE email_link (
  peer text PRIMARY KEY CHECK (peer IN ('integration-service', 'agent-management')), -- Dịch vụ được gọi.
  failing_since timestamptz, -- Lần gọi hỏng đầu tiên chưa được lần thành công nào xoá; NULL: đang khoẻ.
  healthy_since timestamptz, -- Khoẻ liền từ lúc nào.
  alerted boolean NOT NULL DEFAULT false -- true: đã tạo cảnh báo hệ thống cho đợt hỏng này.
);
INSERT INTO email_link (peer) VALUES ('integration-service'), ('agent-management');

GRANT SELECT, UPDATE ON email_rules_state, group_sync, email_link TO alert_management_runtime; -- Dòng đã có sẵn từ migration.
GRANT SELECT, INSERT, UPDATE ON email_rule, email_match, group_node TO alert_management_runtime; -- Không xoá: xoá quy tắc là đánh dấu.
GRANT SELECT, INSERT, UPDATE, DELETE ON email_recheck TO alert_management_runtime; -- UPDATE để khoá và dồn dòng.
GRANT USAGE ON SEQUENCE email_recheck_seq TO alert_management_runtime; -- Cho DEFAULT nextval khi chèn.
```

`Down` xoá tám bảng theo thứ tự ngược rồi xoá sequence. Xoá `email_match` là mất dấu đã hỏi bên gửi: không chạy `Down` để lùi phiên bản (mục 25).

Ai xoá dữ liệu cũ: `email_match` đi theo cảnh báo khi hết hạn lưu (mục 12, 365 ngày). `email_recheck` bị xoá sau khi xét, muộn nhất sau 24 giờ. `email_rule` đã xoá và `group_node` giữ mãi; số dòng bị chặn bởi số lần người dùng tạo quy tắc và nhóm.

## 19. Email: xét quy tắc

Mọi mốc giờ trong các câu ở mục 19–22 do service truyền vào từ đồng hồ tiêm (`CODING_STANDARDS.md`, "Đồng hồ tiêm vào"), không lấy `now()` của PostgreSQL. Các hạn ở đây tính bằng phút tới ngày, nên lệch đồng hồ vài giây giữa hai bản Alert Management không đổi kết quả.

### 19.1 Trong giao dịch nhận

Thêm một bước vào giao dịch của mục 3.3, sau bước 5 và trước khi dời vị trí đọc. Bước này chạy khi bước 1 thêm được dòng (bản tin chưa thấy), kể cả bản ghi được `rejects retry` cho đi lại. Câu `INSERT INTO alert` ở bước 2 trả thêm `severity_id`, `source`.

1. Đặt `SAVEPOINT email_eval`, rồi `SET LOCAL statement_timeout = '2s'` để một câu xét quy tắc chạy lâu không giữ giao dịch nhận (Đ17).
2. Tăng mức cho dòng đã khớp (mục 19.3).
3. Tìm quy tắc còn phải xét bằng câu `candidates`.
4. Quy tắc có `group_matches` thì ghi `email_match`: đọc số liệu bằng câu `facts`, rồi `insert_match`. Ghi `too_old = true` khi `metadata.created_time` của bản tin cũ hơn đồng hồ của service (tiêm được trong test) quá 24 giờ 5 phút; 5 phút là dung sai đồng hồ giữa hai máy. So một lần lúc nhận; `upsert_recheck` giữ kết quả, không giữ giờ. `topic_at` là giờ của bản ghi Redpanda.
5. Còn quy tắc theo nhóm chưa khớp và bản tin có Máy mang nhóm thì `upsert_recheck`.
6. `RELEASE SAVEPOINT email_eval`, rồi `SET LOCAL statement_timeout TO DEFAULT`.

"Tên luật" là `finding_info.analytic.name` của bản tin, thiếu thì là tiêu đề. Cảnh báo IoC (`source = ioc`) mà thiếu tên này thì ghi cố định "Đối chiếu IoC": tiêu đề của nó chứa giá trị IoC.

**Quy tắc "đã có email thì không xét nữa" (Q6).** Dòng `email_match` đang có chặn việc khớp lại, trừ bốn trường hợp mà có thể chưa ai nhận được thư (Đ33): lần trước bị ghi "bỏ vì quá cũ"; cảnh báo vừa được mở lại; lần khớp trước đã hơn 25 giờ (bên gửi có thể đã bỏ nó vì hết hạn 24 giờ); hoặc `matched_at` ở tương lai quá 5 phút (đồng hồ bị chỉnh lùi). Khớp lại chỉ là hỏi lại: Integration Service bỏ qua cặp đã có email ([06.22 mục 22.1](22-integration-service.md#221-nhận-từ-alert-management)).

```sql
-- name: candidates
-- $1: nhóm của các Máy trong bản tin; $2: mức của cảnh báo sau khi gộp; $3: nguồn; $4: alert_id;
-- $5: NULL trong giao dịch nhận, rules_version khi xét lại; $6: true thì chỉ lấy quy tắc "Mọi nhóm"; $7: bây giờ.
WITH RECURSIVE up (group_id) AS (
  SELECT unnest($1::uuid[]) -- Bắt đầu từ nhóm của từng Máy.
  UNION -- UNION bỏ trùng, nên dừng được cả khi bản chép lỡ có vòng.
  SELECT n.parent_id FROM up JOIN group_node n ON n.group_id = up.group_id -- Đi lên nhóm cha.
  WHERE n.parent_id IS NOT NULL
)
SELECT r.rule_id,
       coalesce(r.group_id IS NULL OR r.group_id IN (SELECT group_id FROM up), false) AS group_matches -- Q20.
FROM email_rule r
WHERE r.enabled AND r.deleted_at IS NULL
  AND r.min_severity <= $2 -- Mức của cảnh báo đạt ngưỡng.
  AND $3::text = ANY (r.sources) -- Đúng nguồn.
  AND ($5::bigint IS NULL OR r.effective_version <= $5) -- Q34: xét lại không áp quy tắc đặt sau lúc nhận.
  AND (NOT $6::boolean OR r.group_id IS NULL) -- Chưa đồng bộ được cây thì chỉ "Mọi nhóm" xét được.
  AND NOT EXISTS (SELECT FROM email_match m WHERE m.rule_id = r.rule_id AND m.alert_id = $4
    AND NOT (m.too_old OR m.reopened -- Lần trước chắc hoặc có thể không sinh thư.
      OR m.matched_at < $7::timestamptz - interval '25 hours'
      OR m.matched_at > $7::timestamptz + interval '5 minutes'))
ORDER BY r.rule_id; -- Thứ tự cố định để hai giao dịch không khoá chéo khi ghi email_match.
```

```sql
-- name: facts
-- $1: alert_id; $2: agent_id của các Máy trong bản tin.
SELECT a.severity_id, a.event_count, a.first_seen_at, a.last_seen_at,
       a.status IN ('resolved', 'false_positive') AS closed, -- Cảnh báo đã đóng vẫn khớp được; Q36 chỉ lọc email gom.
       (SELECT count(DISTINCT agent_id) FROM alert_agent WHERE alert_id = $1) AS machine_count,
       coalesce(array_agg(p.hostname ORDER BY p.in_message DESC, p.last_seen_at DESC, p.agent_id)
                FILTER (WHERE p.hostname <> ''), '{}') AS hostnames,
       coalesce(array_agg(DISTINCT p.group_id) FILTER (WHERE p.group_id IS NOT NULL), '{}') AS group_ids
FROM alert a
LEFT JOIN LATERAL ( -- Tối đa 10 Máy, Máy của bản tin trước.
  SELECT l.agent_id, l.group_id, l.hostname, l.last_seen_at, l.agent_id = ANY ($2::uuid[]) AS in_message
  FROM (SELECT DISTINCT ON (agent_id) agent_id, group_id, hostname, last_seen_at
        FROM alert_agent WHERE alert_id = $1 ORDER BY agent_id, last_seen_at DESC) l -- Nhóm và tên mới nhất của mỗi Máy.
  ORDER BY in_message DESC, l.last_seen_at DESC, l.agent_id
  LIMIT 10
) p ON true
WHERE a.alert_id = $1
GROUP BY a.alert_id;
```

```sql
-- name: insert_match
-- $1: các quy tắc khớp; $2: alert_id; $3: tên luật; $4…$11: kết quả của câu facts theo thứ tự severity_id, event_count,
-- first_seen_at, last_seen_at, closed, machine_count, hostnames, group_ids; $12: bản tin quá cũ; $13: giờ lên topic;
-- $14: bây giờ.
INSERT INTO email_match AS m (rule_id, alert_id, detection_name, severity_id, event_count, first_seen_at,
  last_seen_at, closed, machine_count, hostnames, group_ids, too_old, topic_at, matched_at, queued_at)
SELECT r, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $14 FROM unnest($1::uuid[]) AS r
ON CONFLICT (rule_id, alert_id) DO UPDATE SET -- Khớp lại: số liệu mới, chờ giao lại; dirty giữ nguyên để đổi chưa gửi không mất.
  matched_at = EXCLUDED.matched_at, detection_name = EXCLUDED.detection_name, severity_id = EXCLUDED.severity_id,
  event_count = EXCLUDED.event_count, first_seen_at = EXCLUDED.first_seen_at, last_seen_at = EXCLUDED.last_seen_at,
  closed = EXCLUDED.closed, machine_count = EXCLUDED.machine_count, hostnames = EXCLUDED.hostnames,
  group_ids = EXCLUDED.group_ids, too_old = EXCLUDED.too_old, topic_at = EXCLUDED.topic_at,
  delivery = 'pending', reopened = false, redelivery = false, queued_at = EXCLUDED.queued_at, failed_at = NULL
WHERE (m.too_old AND NOT EXCLUDED.too_old) OR m.reopened -- Cùng điều kiện với candidates, để đường xét lại tới sau không đè.
  OR m.matched_at < $14::timestamptz - interval '25 hours' OR m.matched_at > $14::timestamptz + interval '5 minutes';
```

```sql
-- name: upsert_recheck
-- $1: alert_id; $2: agent_id của bản tin; $3: group_id của chúng; $4: tên luật; $5: bản tin quá cũ; $6: giờ lên topic;
-- $7: true khi dòng sinh vì lỗi; $8: bây giờ.
INSERT INTO email_recheck AS c (alert_id, agent_ids, group_ids, detection_name, too_old, topic_at,
  rules_version, from_error, received_at)
VALUES ($1, $2, $3, $4, $5, $6, (SELECT version FROM email_rules_state WHERE id = 1), $7, $8)
ON CONFLICT (alert_id) DO UPDATE SET -- Cảnh báo đã có dòng: hợp hai tập Máy và nhóm, lấy bản tin mới nhất.
  agent_ids = ARRAY(SELECT DISTINCT u.x FROM unnest(c.agent_ids || EXCLUDED.agent_ids) AS u (x) LIMIT 1000),
  group_ids = ARRAY(SELECT DISTINCT u.x FROM unnest(c.group_ids || EXCLUDED.group_ids) AS u (x) LIMIT 1000),
  detection_name = EXCLUDED.detection_name,
  too_old = c.too_old AND EXCLUDED.too_old, -- Một bản tin còn mới là đủ để gửi.
  topic_at = EXCLUDED.topic_at,
  rules_version = greatest(c.rules_version, EXCLUDED.rules_version),
  from_error = c.from_error OR EXCLUDED.from_error,
  last_seq = EXCLUDED.last_seq; -- first_seq và received_at giữ của bản tin đầu, để dòng không bị đẩy lùi mãi.
```

**Lỗi trong phần xét (Đ17).** Sau **mọi** lỗi của bước 2 tới 5, kể cả lỗi phía Go như quét kết quả, service chạy `ROLLBACK TO SAVEPOINT email_eval`. Cả giao dịch nhận thử lại như mục 3.5 khi lệnh đó hỏng (kết nối đã mất), khi ngữ cảnh đã bị huỷ, hoặc khi lỗi thuộc SQLSTATE lớp `08`, `40`, `53`, `57P`, `58` hay mã `55P03`. Còn lại là lỗi của riêng bản tin này, gồm cả `57014` do hạn 2 giây: ghi `upsert_recheck` với `from_error` trong một `SAVEPOINT` thứ hai, tăng `edr_alert_email_eval_failures_total`, ghi log mã lỗi và `alert_id`, rồi giao dịch nhận đi tiếp. Ghi dòng xét lại cũng lỗi kiểu này thì bỏ phần email của bản tin, tăng `edr_alert_email_eval_dropped_total` và ghi log. Nhờ vậy một lỗi của phần email không đẩy bản tin vào `alert_reject` và không giữ partition.

Cảnh báo do chính Alert Management tạo (mục 21.3) và cảnh báo hệ thống của dịch vụ khác đi cùng đường này, nguồn `system`.

### 19.2 Xét lại theo cây nhóm

Mỗi vòng đồng bộ (10 giây, mục 20) đọc mốc `recheck_mark` **trước khi** hỏi Agent Management, rồi xét các dòng của `recheck_due`. Hỏi được thì dòng có `first_seq` không quá mốc được xét đủ; không hỏi được thì chỉ xét dòng `from_error` (quy tắc "Mọi nhóm" không cần cây) và dòng đã quá 24 giờ.

```sql
-- name: recheck_mark
SELECT coalesce(max(last_seq), 0) FROM email_recheck; -- Mọi dòng tới mốc này đã commit trước lúc hỏi cây.
```

```sql
-- name: recheck_due
-- $1: mốc đọc trước lần đồng bộ thành công; NULL khi lần này không đồng bộ được. $2: alert_id cuối trang trước, rỗng ở trang
-- đầu. $3: bây giờ.
-- Trang nhỏ: giao dịch khoá cảnh báo của cả trang, trang lớn chặn đường nhận và việc đổi trạng thái lâu.
SELECT alert_id FROM email_recheck
WHERE (first_seq <= $1 OR from_error OR received_at < $3::timestamptz - interval '24 hours')
  AND (next_try_at IS NULL OR next_try_at <= $3) -- Dòng vừa lỗi chờ hết lúc giãn.
  AND alert_id > $2 -- Đi theo khoá, nên một dòng lỗi không chặn dòng sau.
ORDER BY alert_id LIMIT 20;
```

Một giao dịch cho mỗi trang, hạn mỗi câu 2 giây như lần xét đầu, mỗi dòng một `SAVEPOINT`. Với mỗi dòng: khoá cảnh báo **trước**, rồi mới khoá dòng xét lại, cùng thứ tự với đường nhận nên không khoá chéo.

```sql
-- name: recheck_lock_alert
SELECT severity_id, source FROM alert WHERE alert_id = $1 FOR SHARE; -- Việc đổi trạng thái không chen vào giữa.
```

```sql
-- name: recheck_lock
-- $1: alert_id; $2: bây giờ.
SELECT agent_ids, group_ids, detection_name, too_old, topic_at, rules_version, from_error, first_seq, last_seq,
  received_at < $2::timestamptz - interval '24 hours' AS expiring
FROM email_recheck WHERE alert_id = $1 FOR UPDATE SKIP LOCKED; -- Không dòng nào: bản khác đang xét.
```

Rồi chạy `raise_severity` với mức hiện tại (lần xét đầu có thể đã bị huỷ cả phần tăng mức), `candidates` với `$5` là `rules_version` và `$6` là true khi dòng chưa được cây mới hơn phủ **và chưa quá 24 giờ**, `facts`, `insert_match` với `too_old` của dòng. Lượt cuối (quá 24 giờ) vì vậy xét cả quy tắc theo nhóm bằng bản chép đang có, kể cả khi Agent Management vẫn dừng; dòng bị xoá mà chưa được cây mới hơn phủ thì tăng `edr_alert_email_recheck_expired_total`. Dòng đã được cây phủ tới bản tin mới nhất (`last_seq` không quá mốc) hoặc đã quá 24 giờ thì xoá. Dòng còn lại chỉ được giữ khi còn quy tắc theo nhóm có thể khớp nó (`recheck_waits`); không còn thì xoá, không tính là hết hạn. Còn thì giữ và hạ cờ lỗi.

```sql
-- name: recheck_waits
-- $1: rules_version của dòng. false: không quy tắc theo nhóm nào xét được bản tin này, nên không có gì để chờ cây.
SELECT EXISTS (SELECT FROM email_rule
  WHERE enabled AND deleted_at IS NULL AND group_id IS NOT NULL AND effective_version <= $1);
```

```sql
-- name: recheck_delete
DELETE FROM email_recheck WHERE alert_id = $1;
```

```sql
-- name: recheck_keep
UPDATE email_recheck SET from_error = false, attempts = 0, next_try_at = NULL WHERE alert_id = $1; -- Phần còn lại chờ cây.
```

```sql
-- name: recheck_failed
-- Sau ROLLBACK TO SAVEPOINT của dòng. Giãn 10, 20, 40 giây… tới 1 giờ. $1: alert_id; $2: bây giờ.
UPDATE email_recheck SET attempts = attempts + 1,
  next_try_at = $2::timestamptz + least(interval '10 seconds' * power(2, least(attempts, 9)), interval '1 hour')
WHERE alert_id = $1;
```

Dòng lỗi đã quá 24 giờ bị xoá, tăng `edr_alert_email_eval_dropped_total` và ghi log: thử lại có giới hạn, không mãi. Trang Quy tắc hiện số cảnh báo đang xét lỗi: dòng `from_error`, và dòng đang chờ cây mà lượt xét lại hỏng (`attempts > 0`).

Vì sao xét hai lượt. Lượt đầu cho kết quả ngay ở ca thường. Lượt hai bắt ba ca mà bản chép cũ tới 10 giây làm sót: Máy ở nhóm vừa tạo, nhóm vừa được dời xuống dưới nhóm của quy tắc, và bản chép rỗng ngay sau khi khôi phục database. Agent Management dừng thì cây không thể đổi, nên bản chép gần như đúng và lượt hai chỉ xác nhận lại. Một Máy của nhóm vừa được dời **ra khỏi** nhóm của quy tắc trong 10 giây trước bản tin vẫn khớp ở lượt đầu: báo thừa, chấp nhận.

### 19.3 Đổi trạng thái và tăng mức

Dòng đã khớp đổi mức và cờ đóng ở hai câu sau. Cả hai đặt `dirty` để vòng giao mang sang Integration Service.

```sql
-- name: raise_severity
-- Trong giao dịch nhận và lượt xét lại. $1: alert_id; $2: mức của cảnh báo sau khi gộp.
UPDATE email_match SET severity_id = $2, change_seq = change_seq + 1, dirty = true
WHERE alert_id = $1 AND severity_id < $2; -- Chỉ khi tăng; phần lớn bản tin không đụng dòng nào.
```

```sql
-- name: set_closed
-- Trong giao dịch đổi trạng thái (mục 5.2), sau khi đã sửa alert. $1: các alert_id vừa đổi; $2: trạng thái mới có đóng không.
UPDATE email_match SET closed = $2, change_seq = change_seq + 1, dirty = true,
  reopened = NOT $2 -- Mở lại: nếu thư chưa đi vì cảnh báo đóng thì bản tin kế tiếp khớp lại được (Đ33).
WHERE alert_id = ANY ($1::bytea[]) AND closed <> $2;
```

Thứ tự khoá luôn là `alert` rồi `email_match`, ở cả đường nhận, đổi trạng thái, xét lại và xoá theo hạn. Vòng giao chỉ khoá `email_match`; lỡ khoá chéo với đường nhận thì PostgreSQL huỷ một bên và bên đó chạy lại được.

## 20. Email: cây nhóm

Alert Management cần cây nhóm cho hai việc: xét nhóm con (Q20) và ghi tên nhóm vào thư (Q9). Cảnh báo chỉ mang `group_id` của từng Máy.

Một goroutine gọi `GetGroupDirectory` của Agent Management mỗi 10 giây, hạn 5 giây, qua mTLS bằng cặp khoá gọi của Alert Management. Bản trả về gồm mọi nhóm đang dùng và đã xoá, kèm nhóm cha. Lời gọi này nhận tối đa 16 MiB: 11.000 nhóm tên dài nhất có thể vượt trần 4 MiB mặc định của gRPC (ước lượng khoảng 10 MB). Phản hồi đầy đủ mà thiếu nhóm gốc `00000000-0000-4000-8000-000000000001` (kho trống hay sai) bị bỏ và tính là lần gọi hỏng, để không đánh dấu mọi nhóm là mất. Một giao dịch ghi lại; giao dịch khoá dòng `group_sync` trước, và bỏ phản hồi nếu `synced_at` đã đổi từ lúc đọc dấu, vì khi đó một lượt đồng bộ khác (của vòng 10 giây hay của lời lưu quy tắc) đã ghi bản mới hơn (**Đã chốt**, tự duyệt, 28/12/2026). Ghi không được cũng tính là lần đồng bộ hỏng, như gọi không được (**Đã chốt**, tự duyệt, 28/12/2026):

```sql
-- name: upsert_groups
-- $1…$4: bốn mảng song song từ phản hồi: group_id, tên, nhóm cha (NULL ở gốc và khi không biết), đã xoá.
INSERT INTO group_node (group_id, name, parent_id, deleted)
SELECT * FROM unnest($1::uuid[], $2::text[], $3::uuid[], $4::boolean[])
ON CONFLICT (group_id) DO UPDATE SET name = EXCLUDED.name,
  parent_id = coalesce(EXCLUDED.parent_id, group_node.parent_id), -- Nhóm đã xoá mất cha ở bên kia thì giữ cha cuối.
  deleted = EXCLUDED.deleted, missing = false; -- Có trong phản hồi là còn.
```

```sql
-- name: mark_missing_groups
-- Chỉ sau phản hồi đầy đủ (không phải "không đổi"). $1: mọi group_id của phản hồi.
UPDATE group_node SET missing = true WHERE NOT (group_id = ANY ($1::uuid[])) AND NOT missing;
```

```sql
-- name: mark_gone_rules
-- Cùng giao dịch, ở mọi lượt kể cả khi cây không đổi (bắt quy tắc vừa lưu đúng lúc nhóm bị xoá): quy tắc trỏ tới nhóm không còn (Đ15). $1: bây giờ.
UPDATE email_rule r SET group_gone_at = $1, notice_pending = true
FROM group_node n
WHERE n.group_id = r.group_id AND (n.deleted OR n.missing) AND r.deleted_at IS NULL AND r.group_gone_at IS NULL;
```

```sql
-- name: restore_rules
-- Nhóm quay lại, ví dụ Agent Management được khôi phục lại bản mới hơn: quy tắc khớp như trước, bỏ thư báo chưa đi.
UPDATE email_rule r SET group_gone_at = NULL, notice_pending = false
FROM group_node n
WHERE n.group_id = r.group_id AND NOT n.deleted AND NOT n.missing AND r.group_gone_at IS NOT NULL;
```

Nhóm chỉ xoá được khi không còn Máy, nhóm con hay token ([LLD 9.3](09-03-gui-xuong-agent.md)), nên quy tắc trỏ tới nhóm đã xoá không còn gì để khớp ngoài sự kiện cũ còn đang đến. Quy tắc giữ nguyên, vẫn bật, và `notice_pending` làm vòng giao mang một email báo tới người nhận của nó (mục 21.1). Đổi quy tắc sang một nhóm còn dùng thì xoá `group_gone_at` và `notice_pending`; lưu mà không đổi nhóm thì giữ nguyên hai cột này.

`EDR_ALERT_MANAGEMENT_AGENT_MANAGEMENT_ADDR` rỗng thì không đồng bộ: quy tắc "Mọi nhóm" vẫn chạy, quy tắc theo nhóm chờ, và sau 15 phút có cảnh báo hệ thống. Vòng 10 giây vẫn chạy, để dòng xét lại do lỗi và dòng quá 24 giờ được xử lý. Từ ticket 28, biến này **bắt buộc**: rỗng thì service không khởi động, vì trang Cảnh báo cũng lọc theo bản chép này ([LLD 9.14 mục 13](09-14-dashboard-va-so-lieu-theo-ngay.md#13-cấu-hình-số-đo-triển-khai)).

## 21. Email: giao sang Integration Service

### 21.1 Hàng chờ và lời gọi

**Một bản Alert Management giao tại một thời điểm**, kể cả khi chạy nhiều bản:

- Bản giao giữ `pg_try_advisory_lock` trên một kết nối riêng, và **mọi** câu đọc, ghi của vòng giao đi qua chính kết nối đó. Kết nối chết thì PostgreSQL nhả khoá, và bản cũ cũng không đọc hay đánh dấu được gì nữa.
- Vừa giành được khoá thì chờ 15 giây rồi mới gọi, dài hơn hạn 10 giây của lời gọi: lời gọi dở của bản giữ khoá trước đã xong hay đã bị huỷ.
- Ảnh quy tắc được gửi lại ít nhất mỗi phút và bên gửi ghi đè theo ảnh tới sau (Đ32). Lỡ một lời gọi cũ vẫn tới muộn thì ảnh kế tiếp sửa lại. Khôi phục database của bên nào cũng vậy: không có số phiên bản nào giữa hai kho phải khớp nhau.

Vòng được đánh thức sau mỗi giao dịch ghi `email_match` **hoặc đổi quy tắc**, và mỗi 1 giây. Mỗi loại đi bằng lời gọi riêng, nên một loại hỏng không chặn loại khác:

1. **Quy tắc.** Đọc bằng `rules_snapshot`: mọi quy tắc còn dùng và quy tắc xoá trong 25 giờ, kèm người nhận lần cuối, nên gỡ một địa chỉ rồi xoá quy tắc ngay vẫn tới bên gửi. `version` khác `delivered_version`, hoặc đã 1 phút từ lần gửi trước, thì gửi, mỗi lời gọi tối đa 200 quy tắc; chỉ khi **mọi** lời thành công mới chạy `ack_rules_version`.
2. **Cảnh báo.** Đọc `pending_matches`, đóng lời gọi tối đa N cảnh báo (N từ 200) **và** 3 MiB sau khi tuần tự hoá (trần gRPC là 4 MiB; một cảnh báo ở trần, chữ 4 byte, khoảng 20 KB). Lời gọi mang quy tắc của các cảnh báo trong nó, đọc bằng `rules_by_id` nên kể cả quy tắc đã xoá quá 25 giờ.
3. **Cập nhật** mức và cờ đóng, từ `dirty_matches`.
4. **Thư báo**, từ `pending_notices`, kèm quy tắc của chúng.

Hạn mỗi lời gọi là 10 giây.

```sql
-- name: rules_snapshot
-- Một câu nên version và danh sách quy tắc cùng một ảnh chụp. $1: bây giờ.
SELECT s.version, s.delivered_version, r.rule_id, r.name, r.recipients, r.digest_minutes, r.group_id
FROM email_rules_state s
LEFT JOIN email_rule r ON r.deleted_at IS NULL OR r.deleted_at > $1::timestamptz - interval '25 hours' -- Quá hạn 24 giờ thì không còn thư chờ.
ORDER BY r.rule_id;
```

```sql
-- name: rules_by_id
-- $1: quy tắc của các cảnh báo trong một lời gọi. Bên gửi cần dòng quy tắc trước khi nhận cảnh báo.
SELECT rule_id, name, recipients, digest_minutes, group_id FROM email_rule WHERE rule_id = ANY ($1::uuid[]) ORDER BY rule_id;
```

```sql
-- name: pending_matches
-- age_seconds: tuổi của lần khớp; bên nhận tính hạn 24 giờ từ tuổi này, không so giờ của hai máy. $1: bây giờ.
SELECT m.rule_id, m.alert_id, m.matched_at,
       greatest(extract(epoch FROM $1::timestamptz - m.matched_at), 0)::bigint AS age_seconds, -- Đồng hồ lùi: kẹp về 0.
       m.detection_name, m.severity_id, m.machine_count, m.hostnames,
       ARRAY(SELECT n.name FROM group_node n WHERE n.group_id = ANY (m.group_ids) ORDER BY n.name) AS group_names,
       m.event_count, m.first_seen_at, m.last_seen_at, m.closed, m.topic_at, m.too_old, m.redelivery
FROM email_match m WHERE m.delivery = 'pending'
ORDER BY m.failed_at NULLS FIRST, -- Dòng từng lỗi đi sau, để 200 dòng hỏng ở đầu không chặn phần còn lại.
  m.severity_id DESC, m.matched_at LIMIT 200; -- Mức cao đi trước, để một đợt dồn không chặn cảnh báo Nghiêm trọng.
```

```sql
-- name: dirty_matches
SELECT rule_id, alert_id, closed, severity_id, change_seq
FROM email_match WHERE dirty AND delivery = 'delivered'
ORDER BY failed_at NULLS FIRST, severity_id DESC, matched_at LIMIT 200;
```

```sql
-- name: pending_notices
-- Thư báo chưa được nhận. group_gone_at đi vào notice_id, group_name đi vào thư.
SELECT r.rule_id, r.group_id, r.group_gone_at, n.name AS group_name
FROM email_rule r JOIN group_node n ON n.group_id = r.group_id
WHERE r.notice_pending AND r.deleted_at IS NULL
ORDER BY r.group_gone_at, r.rule_id LIMIT 100;
```

Thư báo có `notice_id` là UUID v5 của (`rule_id`, `group_id`, `group_gone_at`), nên giao lại không sinh thư thứ hai, còn nhóm mất lần nữa sinh thư mới.

```sql
-- name: mark_delivered
-- $1…$3: khoá và matched_at của các dòng vừa được nhận, đúng như đã đọc.
UPDATE email_match m SET delivery = 'delivered', redelivery = false, failed_at = NULL
FROM unnest($1::uuid[], $2::bytea[], $3::timestamptz[]) AS k (rule_id, alert_id, matched_at)
WHERE m.rule_id = k.rule_id AND m.alert_id = k.alert_id
  AND m.matched_at = k.matched_at; -- Dòng được khớp lại trong lúc gọi thì còn chờ, lần sau mang tiếp.
```

```sql
-- name: mark_rejected
-- Như mark_delivered, cho các khoá bên nhận từ chối hẳn.
UPDATE email_match m SET delivery = 'rejected'
FROM unnest($1::uuid[], $2::bytea[], $3::timestamptz[]) AS k (rule_id, alert_id, matched_at)
WHERE m.rule_id = k.rule_id AND m.alert_id = k.alert_id AND m.matched_at = k.matched_at;
```

```sql
-- name: mark_failed
-- Dòng vừa lỗi vĩnh viễn khi đi một mình (cảnh báo hay cập nhật): xuống cuối hàng. $1, $2: mảng khoá; $3: bây giờ.
UPDATE email_match m SET failed_at = $3
FROM unnest($1::uuid[], $2::bytea[]) AS k (rule_id, alert_id)
WHERE m.rule_id = k.rule_id AND m.alert_id = k.alert_id;
```

```sql
-- name: mark_updated
-- $1…$3: khoá và change_seq của các cập nhật đã được nhận hay bị từ chối hẳn.
UPDATE email_match m SET dirty = false, failed_at = NULL
FROM unnest($1::uuid[], $2::bytea[], $3::bigint[]) AS k (rule_id, alert_id, change_seq)
WHERE m.rule_id = k.rule_id AND m.alert_id = k.alert_id
  AND m.change_seq = k.change_seq; -- Đổi thêm trong lúc gọi thì còn dirty.
```

```sql
-- name: notice_done
-- $1, $2: mảng song song (rule_id, group_gone_at) của các thư báo đã được nhận.
UPDATE email_rule r SET notice_pending = false
FROM unnest($1::uuid[], $2::timestamptz[]) AS k (rule_id, group_gone_at)
WHERE r.rule_id = k.rule_id AND r.group_gone_at = k.group_gone_at; -- Nhóm mất lần nữa trong lúc gọi thì thư mới còn chờ.
```

```sql
-- name: ack_rules_version
-- $1: version đọc cùng ảnh quy tắc vừa được nhận hết.
UPDATE email_rules_state SET delivered_version = $1 WHERE id = 1;
```

Mỗi phút, ba câu dọn phần không còn đáng giao:

```sql
-- name: expire_pending
-- Chờ quá 7 ngày thì thôi, như alert_outbox (06.22 mục 8). $1: bây giờ.
UPDATE email_match SET delivery = 'expired' WHERE delivery = 'pending' AND matched_at < $1::timestamptz - interval '7 days';
```

```sql
-- name: expire_updates
-- Mục bên gửi sống 24 giờ, nên đổi mức hay trạng thái của lần khớp quá 25 giờ không còn chỗ dùng. $1: bây giờ.
UPDATE email_match SET dirty = false
WHERE dirty AND delivery = 'delivered' AND matched_at < $1::timestamptz - interval '25 hours';
```

```sql
-- name: expire_notices
-- Thư báo không giao được sau 7 ngày thì thôi; dòng đỏ trên trang Quy tắc vẫn còn. $1: bây giờ.
UPDATE email_rule SET notice_pending = false WHERE notice_pending AND group_gone_at < $1::timestamptz - interval '7 days';
```

**Lỗi tạm và lỗi vĩnh viễn** (`CODING_STANDARDS.md`, "Thử lại và consumer"):

| Kết quả lời gọi | Xử lý |
| --- | --- |
| OK | Đánh dấu đã nhận; N gấp đôi tới 200 |
| `DEADLINE_EXCEEDED`, `RESOURCE_EXHAUSTED` | Lô quá lớn cho lúc này: N còn một nửa (ít nhất 1), rồi thử lại như lỗi tạm |
| `UNAVAILABLE`, `UNIMPLEMENTED`, `PERMISSION_DENIED`, `UNAUTHENTICATED`, `CANCELLED`, `ABORTED`, lỗi nối | Tạm: giữ nguyên, thử lại sau 1 giây, giãn tới 30 giây |
| `INVALID_ARGUMENT`, `INTERNAL`, `OUT_OF_RANGE`, `FAILED_PRECONDITION`, `DATA_LOSS`, `UNKNOWN` | Một mục làm hỏng cả lời gọi: tách đôi lô, gửi từng nửa, tới đúng mục |

Cảnh báo vẫn lỗi khi đi một mình chỉ bị từ chối hẳn (`mark_rejected`) **ở cuối vòng, khi vòng đó có cảnh báo khác đi được, và sau một lần gửi lại có kẹp nhân chứng**. "Cùng vòng" chưa đủ: bên nhận hỏng hay hồi lại giữa vòng thì cảnh báo tốt cũng lỗi cạnh cảnh báo đi được. Vì vậy bên giao gửi một cảnh báo đã đi được (nhân chứng; bên nhận bỏ qua lần khớp đã có), rồi gửi lại cảnh báo lỗi một mình, rồi gửi nhân chứng lần nữa. Chỉ cảnh báo vẫn lỗi vĩnh viễn giữa hai lần nhân chứng đi được mới bị từ chối; lần gửi lại đi được thì đánh dấu đã giao; nhân chứng lỗi hay gặp lỗi tạm thì dừng, phần còn lại để vòng sau. Cảnh báo hay cập nhật lỗi khi đi một mình được ghi `failed_at` (`mark_failed`), nên vòng sau đọc nó sau mọi dòng chưa lỗi: hơn 200 dòng hỏng cũng không chặn phần còn lại. Không cảnh báo nào đi được thì lỗi nằm ở bên nhận, không ở mục: giữ tất cả `pending` và thử lại. Cập nhật hỏng nằm lại `dirty` tới khi `expire_updates` dọn; thư báo hỏng tới khi `expire_notices` dọn; quy tắc hỏng làm `changes_pending` không hạ. Mọi lỗi vĩnh viễn đều ghi log khoá và tăng số đo.

Có dòng vừa thành `rejected` thì cùng giao dịch với `mark_rejected` tạo cảnh báo hệ thống `integration.email_rejected` (mục 21.3): cảnh báo đó không sinh thư và không có dòng lịch sử bên gửi, nên phải có người thấy. Trang Quy tắc hiện số `rejected` và `expired`.

### 21.2 Đối soát và khôi phục (điểm g)

Mỗi 5 phút, và ngay sau lần gọi thành công đầu tiên sau một đợt hỏng, Alert Management gửi khoá, kèm `matched_at`, của mọi dòng khớp trong 24 giờ qua mà nó coi là đã giao, 1.000 khoá một lần. Integration Service trả các khoá chưa tới nó: không mục nào đã có email, cũng không mục nào của đúng lần khớp đó ([06.22 mục 25.2](22-integration-service.md#252-grpc-emailproto)); những dòng đó thành `pending` và `redelivery`. Đây là lượt hỏi định kỳ, không phải thử lại một bản ghi.

```sql
-- name: reconcile_page
-- $1…$3: khoá cuối của trang trước; trang đầu truyền ('-infinity', UUID 0, rỗng). $4: bây giờ trừ 24 giờ.
SELECT matched_at, rule_id, alert_id FROM email_match
WHERE delivery = 'delivered' AND matched_at > $4 -- Cũ hơn thì có giao lại cũng bị bỏ vì quá hạn.
  AND (matched_at, rule_id, alert_id) > ($1, $2, $3)
ORDER BY matched_at, rule_id, alert_id LIMIT 1000;
```

```sql
-- name: mark_missing
-- $1, $2, $3: khoá và matched_at Integration Service báo chưa có; dòng vừa khớp lại đã chờ sẵn nên không đụng.
-- $4: bây giờ. queued_at mới: dòng cũ quay lại hàng chờ không tính là đã chờ lâu.
UPDATE email_match m SET delivery = 'pending', redelivery = true, queued_at = $4, failed_at = NULL
FROM unnest($1::uuid[], $2::bytea[], $3::timestamptz[]) AS k (rule_id, alert_id, matched_at)
WHERE m.rule_id = k.rule_id AND m.alert_id = k.alert_id AND m.matched_at = k.matched_at;
```

| Kho trở về bản cũ | Điều xảy ra | Email trùng |
| --- | --- | --- |
| PostgreSQL của Alert Management | Vị trí đọc lùi nên bản tin được đọc lại. Cặp đã có ở Integration Service bị bỏ qua; cặp chưa từng tới đó được gửi nếu bản tin còn dưới 24 giờ, quá thì ghi "bỏ vì quá cũ". Ảnh quy tắc của bản sao lưu ghi đè bên gửi trong 1 phút, nên **người nhận đã gỡ sau lúc sao lưu quay lại**: kiểm trang Quy tắc email sau khi khôi phục | Không |
| PostgreSQL của Integration Service | Đối soát giao lại trong 5 phút các cặp nó mất, tối đa 24 giờ trở lại. Quy tắc được ghi đè ở lần gửi ảnh kế tiếp. Lịch sử giữa lúc sao lưu và lúc khôi phục mất | Có, với email đã gửi sau lúc sao lưu ([06.22 mục 22.4](22-integration-service.md#224-bảng-trạng-thái-của-một-email)) |
| PostgreSQL của Agent Management về trước lúc tạo một nhóm | Nhóm thành `missing`, quy tắc theo nó được ghi "nhóm không còn" và người nhận được báo (Đ15). Nhóm quay lại thì hai cột được xoá | Không |

### 21.3 Cảnh báo hệ thống của Alert Management

Mỗi lời gọi ghi kết quả vào `email_link`:

```sql
-- name: link_failed
-- $1: dịch vụ được gọi; $2: bây giờ. Giữ mốc của lần hỏng đầu.
UPDATE email_link SET failing_since = coalesce(failing_since, $2), healthy_since = NULL WHERE peer = $1;
```

```sql
-- name: link_ok
-- $1: dịch vụ được gọi; $2: bây giờ.
UPDATE email_link SET failing_since = NULL, healthy_since = coalesce(healthy_since, $2) WHERE peer = $1;
```

Mỗi 10 giây một vòng đọc trạng thái. Đường tới Integration Service còn bị coi là hỏng khi dòng `pending` chờ lâu nhất đã vào hàng quá 15 phút:

```sql
-- name: link_state
-- failing_since đã gộp tuổi hàng chờ; least bỏ qua NULL. has_group_rules: điều kiện của cảnh báo đồng bộ cây.
SELECT l.peer, l.alerted,
  CASE WHEN l.peer = 'integration-service'
    THEN least(l.failing_since, (SELECT min(queued_at) FROM email_match WHERE delivery = 'pending'))
    ELSE l.failing_since END AS failing_since,
  EXISTS (SELECT FROM email_rule WHERE enabled AND deleted_at IS NULL AND group_id IS NOT NULL) AS has_group_rules
FROM email_link l;
```

```sql
-- name: link_alert
-- $1: dịch vụ. Không đổi dòng nào: bản khác đã tạo cảnh báo.
UPDATE email_link SET alerted = true WHERE peer = $1 AND NOT alerted;
```

```sql
-- name: link_reset
-- Cho báo lại sau 5 phút khoẻ liền; mốc ở tương lai do đồng hồ lùi bị kéo về bây giờ. Đường tới Integration Service còn
-- dòng chờ quá 15 phút thì đợt hỏng chưa hết dù lời gọi thăm vẫn được: không kiểm điều này thì cờ hạ rồi bật lại ở mỗi
-- vòng 10 giây, mỗi lần thêm một lần cảnh báo. $1: bây giờ; $2: dịch vụ.
UPDATE email_link l SET
  alerted = l.alerted AND NOT (coalesce(l.healthy_since < $1::timestamptz - interval '5 minutes', false)
    AND (l.peer <> 'integration-service' OR NOT EXISTS (SELECT FROM email_match
      WHERE delivery = 'pending' AND queued_at < $1::timestamptz - interval '15 minutes'))),
  failing_since = CASE WHEN l.failing_since > $1::timestamptz THEN $1::timestamptz ELSE l.failing_since END,
  healthy_since = CASE WHEN l.healthy_since > $1::timestamptz THEN $1::timestamptz ELSE l.healthy_since END
WHERE l.peer = $2;
```

| Loại | Rule ID | Tên | Khi nào | `edr.integration` | Mức, điểm |
| --- | --- | --- | --- | --- | --- |
| `integration.service_unreachable` | `29d83cfd-45b4-44b7-8714-05eff8381c5f` | Không liên lạc được Integration Service | Đường tới Integration Service hỏng liền 15 phút | `integration-service` | Trung bình, 50 |
| `integration.group_sync_failed` | `e93559b6-d345-4e92-86d8-295be8501cc7` | Không đồng bộ được cây nhóm cho quy tắc email | Đường tới Agent Management hỏng liền 15 phút **và** có quy tắc theo nhóm đang bật | `agent-management` | Trung bình, 50 |
| `integration.email_rejected` | `63e32ed8-9702-4f03-b5d9-6b4b02fb84e4` | Có cảnh báo không chuyển đi gửi email được | Có dòng khớp vừa bị từ chối hẳn (mục 21.1); gộp theo ngày | `integration-service` | Trung bình, 50 |

Alert Management không gửi ba cảnh báo này lên topic `alert`. Nó dựng bản tin bằng `alertcontract.SystemAlert` rồi đưa thẳng vào giao dịch nhận của mình (không dời vị trí đọc), trong cùng giao dịch với `link_alert`, nên đúng một cảnh báo cho mỗi đợt. `integration.email_rejected` không dùng `email_link`: nó được tạo cùng giao dịch với `mark_rejected`. Cảnh báo hiện trên Console ngay; nó khớp quy tắc email thì được gửi khi đường thông lại.

Ba loại này thêm vào `GlobalRuleIDs()` như cảnh báo SIEM (mục 3.2, 6.1), cùng loại `integration.smtp_unreachable` của [06.22 mục 24](22-integration-service.md#24-email-thăm-dò-và-cảnh-báo-hệ-thống).

## 22. Email: hợp đồng, quyền và kiểm toán

### 22.1 gRPC của Alert Management

Tệp mới `proto/edr/internal/alertmanagement/v1/email_rule.proto`, chỉ API Gateway gọi. LLD này giữ bản chép; `scripts/proto-sync.sh` thêm một dòng cho nó.

```proto
syntax = "proto3";

package edr.internal.alertmanagement.v1;

import "edr/internal/agentmanagement/v1/agent_administration.proto";
import "google/protobuf/timestamp.proto";

// Quy tắc email (06.19 mục 22). Chỉ Administrator có phạm vi toàn bộ nhóm.
service EmailRuleService {
  // ListEmailRules trả mọi quy tắc chưa xoá và tình trạng phần chờ giao. Lỗi: PERMISSION_DENIED, UNAVAILABLE.
  rpc ListEmailRules(ListEmailRulesRequest) returns (ListEmailRulesResponse);
  // CreateEmailRule tạo một quy tắc. Lỗi: INVALID_ARGUMENT (trường sai), FAILED_PRECONDITION
  // (EMAIL_RULE_LIMIT, GROUP_UNKNOWN), ALREADY_EXISTS (tên trùng), PERMISSION_DENIED, UNAVAILABLE.
  // GROUP_UNKNOWN chỉ xét nhóm được chọn mới; sửa quy tắc mà giữ nguyên nhóm (kể cả nhóm đã xoá) không bị từ chối.
  rpc CreateEmailRule(CreateEmailRuleRequest) returns (CreateEmailRuleResponse);
  // UpdateEmailRule sửa, bật hoặc tắt. Lỗi như trên, thêm NOT_FOUND và ABORTED (VERSION_CONFLICT).
  rpc UpdateEmailRule(UpdateEmailRuleRequest) returns (UpdateEmailRuleResponse);
  // DeleteEmailRule xoá quy tắc; email đã xếp vẫn gửi. Lỗi: NOT_FOUND, ABORTED, PERMISSION_DENIED, UNAVAILABLE.
  rpc DeleteEmailRule(DeleteEmailRuleRequest) returns (DeleteEmailRuleResponse);
}

// Phần người dùng nhập.
message EmailRuleSpec {
  string name = 1; // 1–100 ký tự, không trùng quy tắc khác (không phân biệt hoa thường).
  uint32 min_severity = 2; // 2–5.
  string group_id = 3; // Rỗng: "Mọi nhóm".
  repeated string sources = 4; // rule, ioc, endpoint, system; ít nhất một.
  repeated string recipients = 5; // 1–20 địa chỉ ASCII, không kèm tên hiển thị.
  uint32 digest_minutes = 6; // 1–5.
  bool enabled = 7; // false: không xét bản tin mới.
}

// Một quy tắc đã lưu.
message EmailRule {
  string rule_id = 1; // ID quy tắc.
  EmailRuleSpec spec = 2; // Nội dung.
  uint64 revision = 3; // Gửi lại khi sửa hay xoá.
  google.protobuf.Timestamp updated_at = 4; // Lần lưu gần nhất.
  string group_name = 5; // Tên nhóm theo bản chép cây; rỗng với "Mọi nhóm".
  bool group_deleted = 6; // true: nhóm đã xoá, quy tắc không còn khớp cảnh báo mới.
}

message ListEmailRulesRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log với lượt HTTP.
}

message ListEmailRulesResponse {
  repeated EmailRule rules = 1; // Theo tên.
  uint32 max_rules = 2; // Trần số quy tắc.
  uint64 pending_matches = 3; // Cảnh báo đã khớp mà Integration Service chưa nhận.
  optional google.protobuf.Timestamp oldest_pending_at = 4; // Lúc khớp của dòng chờ cũ nhất; vắng khi không chờ.
  optional google.protobuf.Timestamp group_synced_at = 5; // Cây nhóm cập nhật lần cuối; vắng khi chưa lần nào.
  bool changes_pending = 6; // true: có thay đổi quy tắc Integration Service chưa nhận; người vừa gỡ còn có thể nhận thư đang chờ.
  uint64 undelivered_matches = 7; // Cảnh báo đã khớp bị bên gửi từ chối hẳn hay chờ quá 7 ngày (mục 21.1), trong 30 ngày qua.
  uint64 unevaluated_alerts = 8; // Cảnh báo đang xét quy tắc bị lỗi (mục 19.2).
  google.protobuf.Timestamp server_time = 9; // Giờ Alert Management lúc đọc, để Console tính tuổi các mốc.
}

message CreateEmailRuleRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log với lượt HTTP.
  EmailRuleSpec spec = 3; // Nội dung quy tắc.
}

message CreateEmailRuleResponse {
  EmailRule rule = 1; // Quy tắc vừa tạo.
}

message UpdateEmailRuleRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log với lượt HTTP.
  string rule_id = 3; // Quy tắc cần sửa.
  uint64 revision = 4; // Bản người dùng đang sửa.
  EmailRuleSpec spec = 5; // Nội dung mới, thay toàn bộ.
}

message UpdateEmailRuleResponse {
  EmailRule rule = 1; // Quy tắc sau khi sửa.
}

message DeleteEmailRuleRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người gọi đã qua Check.
  string request_id = 2; // Nối log với lượt HTTP.
  string rule_id = 3; // Quy tắc cần xoá.
  uint64 revision = 4; // Bản người dùng đang xem.
}

message DeleteEmailRuleResponse {}
```

Tạo quy tắc, hay sửa mà **đổi** `group_id`, chọn một nhóm chưa có trong `group_node` thì dịch vụ đồng bộ cây ngay một lần rồi mới kiểm; vẫn không có, đã xoá, đã mất, hay không hỏi được, thì trả `GROUP_UNKNOWN`. Sửa mà giữ nguyên nhóm thì không kiểm nhóm, nên quy tắc có nhóm đã xoá vẫn tắt và sửa người nhận được.

Mỗi lần tạo, sửa hay xoá, giao dịch bắt đầu bằng câu `bump_rules_version`. Khoá dòng đó xếp hàng mọi lần lưu, nên hai người tạo cùng lúc không vượt trần 100, và `effective_version` của quy tắc lấy số vừa trả khi điều kiện khớp đổi (tạo, bật, đổi mức, nhóm hay nguồn); sửa tên, người nhận hay phút gom thì giữ số cũ.

```sql
-- name: bump_rules_version
UPDATE email_rules_state SET version = version + 1 WHERE id = 1 RETURNING version;
```

```sql
-- name: delete_rule
-- $1: quy tắc; $2: revision người dùng đang xem; $3: người xoá; $4: bây giờ. Hạ notice_pending: quy tắc đã xoá không còn
-- gì để báo.
UPDATE email_rule SET deleted_at = $4, enabled = false, notice_pending = false, revision = revision + 1,
  updated_at = $4, updated_by = $3
WHERE rule_id = $1 AND revision = $2 AND deleted_at IS NULL;
```

Commit xong thì đánh thức vòng giao (mục 21.1).

### 22.2 gRPC của Agent Management

Tệp mới `proto/edr/internal/agentmanagement/v1/group_directory.proto`, chỉ danh tính `alert-management` gọi. Không có `actor`: đây là bản chép cho dịch vụ, không phải lượt xem của người, và Agent Management không ghi kiểm toán cho nó.

```proto
syntax = "proto3";

package edr.internal.agentmanagement.v1;

// Cây nhóm cho dịch vụ khác chép lại (06.19 mục 20).
service GroupDirectoryService {
  // GetGroupDirectory trả toàn bộ cây. Lỗi: PERMISSION_DENIED khi sai danh tính, UNAVAILABLE khi không đọc được kho.
  rpc GetGroupDirectory(GetGroupDirectoryRequest) returns (GetGroupDirectoryResponse);
}

message GetGroupDirectoryRequest {
  string known_fingerprint = 1; // Dấu của bản đang giữ; rỗng khi chưa có.
}

message GetGroupDirectoryResponse {
  bool unchanged = 1; // true: cây không đổi so với known_fingerprint, groups rỗng.
  string fingerprint = 2; // SHA-256 dạng hex của danh sách đã sắp theo group_id.
  repeated DirectoryGroup groups = 3; // Nhóm đang dùng, rồi nhóm đã xoá trong 460 ngày; nhóm xoá tối đa 10.000, mới trước.
}

message DirectoryGroup {
  string group_id = 1; // ID nhóm.
  string name = 2; // Tên hiển thị.
  string parent_id = 3; // Nhóm cha thật; rỗng ở nhóm gốc.
  bool deleted = 4; // Đã xoá.
}
```

### 22.3 REST và quyền

| Tuyến | RPC | Quyền |
| --- | --- | --- |
| `GET /api/v1/email-rules` | `ListEmailRules` | `email_rules.write` |
| `POST /api/v1/email-rules` | `CreateEmailRule` | `email_rules.write` |
| `PUT /api/v1/email-rules/{rule_id}` | `UpdateEmailRule` | `email_rules.write` |
| `DELETE /api/v1/email-rules/{rule_id}?revision=` | `DeleteEmailRule` | `email_rules.write` |

Đọc cũng cần `email_rules.write`, vì danh sách chứa địa chỉ người nhận (Q13). Tuyến ghi kiểm CSRF như mọi tuyến ghi; thân tối đa 8 KiB, đủ cho 20 địa chỉ 254 ký tự. Lỗi ánh xạ như các tuyến khác: trường sai 400 kèm mã từng ô, xung đột phiên bản và tên trùng 409, vượt trần và nhóm lạ 409, không liên lạc được 503.

Alert Management còn đòi `actor.all_groups` cho cả bốn RPC ([Đ30](22-integration-service.md#192-điểm-duyệt-của-phần-gửi)): quy tắc gửi dữ liệu của mọi nhóm tới địa chỉ tuỳ ý, nên tài khoản bị giới hạn nhóm không được đặt nó. Bị từ chối thì ghi kiểm toán `failure`.

| Hành động kiểm toán | Đối tượng | Chi tiết |
| --- | --- | --- |
| `alert.email_rule.create` | `email_rule`, `rule_id` | Nội dung quy tắc, gồm người nhận |
| `alert.email_rule.update` | `email_rule`, `rule_id` | Nội dung cũ và mới |
| `alert.email_rule.delete` | `email_rule`, `rule_id` | Nội dung lúc xoá |

Ghi trong cùng giao dịch với thay đổi, như mục 9.2.

## 23. Email: trang Console

**Quy tắc email** (`/email-rules`, trong `adminRoutes`, mở bằng liên kết trên trang Tích hợp chỉ Administrator thấy: thanh điều hướng của Administrator đã đầy ở màn 1280px).

- Bảng: tên, mức tối thiểu, nhóm, nguồn, số người nhận, bật hay tắt, và tình trạng gửi 24 giờ qua của từng quy tắc (số email không gửi được, địa chỉ bị từ chối; lấy từ Integration Service, không lấy được thì ô ghi "không rõ").
- Trống: "Chưa có quy tắc nào. Cảnh báo chỉ hiện trên Console."
- Banner khi: chưa khai máy chủ email hoặc đang tắt ("Email đang chờ và bị bỏ sau 24 giờ"); có dòng chờ giao cũ hơn 1 phút ("N cảnh báo đã khớp đang chờ chuyển đi gửi, cũ nhất lúc …"); thay đổi quy tắc chưa tới bên gửi quá 1 phút ("Thay đổi chưa tới bên gửi email; người vừa gỡ vẫn có thể nhận thư đang chờ"); có cảnh báo không giao được hay đang xét lỗi ("N cảnh báo đã khớp không chuyển đi gửi được", "N cảnh báo chưa xét được quy tắc"); cây nhóm cũ hơn 1 phút, hay chưa chép được lần nào, và có quy tắc theo nhóm đang bật ("Cây nhóm cập nhật lúc …"). Tuổi của các mốc do máy chủ ghi tính theo `server_time` của phản hồi, không theo đồng hồ trình duyệt.
- Quy tắc có nhóm đã xoá: dòng đỏ "Nhóm đã xoá, quy tắc không còn khớp cảnh báo mới".
- Hộp tạo và sửa: tên, mức, nhóm (cây nhóm đang có, thêm "Mọi nhóm"), bốn ô nguồn, ô địa chỉ mỗi dòng một địa chỉ, số phút gom. Địa chỉ sai hay địa chỉ thứ 21 báo ngay tại ô. Xung đột phiên bản thì báo và tải lại.
- Tắt và xoá có hộp xác nhận: "Email đã xếp trước lúc này vẫn được gửi tới người nhận hiện tại. Muốn chặn một địa chỉ thì sửa danh sách người nhận trước." Đường sang Integration Service đang hỏng (`changes_pending`) thì hộp ghi thêm: "Gỡ người nhận chưa có hiệu lực cho tới khi đường này thông."
- SOC Analyst và Read-only không thấy mục này; mở thẳng đường dẫn thì ra trang không đủ quyền.

**Liên kết trong thư** mở `/alerts/{alert_id}`. Đường quay lại chỉ được lưu khi Console **được mở từ ngoài mà chưa có phiên**: lượt hỏi `/api/v1/auth/session` đầu tiên của lần tải trang trả chưa đăng nhập. Khi đó đường dẫn đang xin (trừ trang đăng nhập) được lưu vào `sessionStorage` kèm giờ, rồi chuyển sang trang đăng nhập; đăng nhập xong, kể cả sau lần buộc đổi mật khẩu, thì đọc, xoá và đi tới đó nếu giờ lưu chưa quá 10 phút. Đăng xuất, hết phiên giữa chừng và đổi mật khẩu trong một trang đang chạy **không** lưu gì, và đăng xuất xoá khoá đó, nên người đăng nhập sau trên cùng tab không bị đưa tới trang của người trước. Chỉ nhận đường dẫn mà `new URL(đường dẫn, origin)` cho đúng origin của Console và bắt đầu bằng đúng một `/`; không đạt thì về danh sách Cảnh báo. Không đưa đường quay lại vào tham số URL. Cookie phiên là `SameSite=Strict`: trình duyệt không gửi nó ở lượt điều hướng từ trang thư sang, nhưng lời gọi `/api/v1/auth/session` mà Console gửi sau đó là cùng site nên vẫn kèm; `lab-console` phải kiểm điều này.

## 24. Email: hành vi khi lỗi

| Tình huống | Hệ thống làm gì | Người dùng thấy gì |
| --- | --- | --- |
| PostgreSQL của Alert Management ngừng | Như mục 11: nhận cảnh báo dừng và thử lại; không quy tắc nào được xét trong lúc đó | Console không tải được cảnh báo và quy tắc. Chạy lại thì bản tin chờ được xét; quá 24 giờ ghi "bỏ vì quá cũ" |
| Agent Management ngừng | Nhận cảnh báo như thường; xét bằng bản chép cây; dòng xét lại chờ | Sau 15 phút có cảnh báo hệ thống nếu có quy tắc theo nhóm; trang Quy tắc ghi giờ cập nhật cây |
| Integration Service ngừng | Dòng khớp nằm ở `email_match`, thử lại giãn tới 30 giây, tối đa 7 ngày | Banner trên trang Quy tắc; sau 15 phút có cảnh báo hệ thống. Chạy lại thì giao hết, phần quá 24 giờ ghi "không gửi được" |
| Integration Service chậm hơn 10 giây mỗi lô | Lô chia đôi tới khi vừa hạn | Như thường, chậm hơn |
| Integration Service từ chối một mục, lần nào cũng vậy | Tách đôi lô tới đúng mục; mục hỏng thành `rejected` khi mục khác đi được | Cảnh báo hệ thống `integration.email_rejected`; banner đếm; log ghi `alert_id` |
| Gỡ người nhận trong lúc đường sang Integration Service hỏng | Thay đổi chờ; bên gửi còn giữ danh sách cũ và vẫn gửi theo nó | Banner "Thay đổi chưa tới bên gửi email"; gỡ chưa có hiệu lực |
| Đồng hồ PostgreSQL bị chỉnh lùi | Thứ tự xét lại không dùng giờ và bên gửi không so phiên bản; tuổi gửi kèm kẹp về 0; cặp khớp ở tương lai được hỏi lại | Không có gì khác |
| PostgreSQL của Integration Service ngừng | `DeliverEmailMatches` trả `UNAVAILABLE`, như trên | Như trên |
| Máy chủ email ngừng | Không ảnh hưởng Alert Management ([06.22 mục 27](22-integration-service.md#27-email-hành-vi-khi-lỗi)) | |
| Redpanda ngừng | Không có bản tin mới. Dòng đã khớp vẫn được giao và gửi | |
| Identity & Access ngừng | Không xem, sửa được quy tắc. Xét và gửi chạy bình thường; bản sao kiểm toán chờ trong outbox | Console báo lỗi đăng nhập |
| Lỗi mã hay dữ liệu khi xét quy tắc | Giữ cảnh báo, ghi `email_recheck`, thử lại giãn dần tối đa 24 giờ rồi bỏ (Đ17) | Số đo lỗi xét tăng; banner đếm cảnh báo chưa xét được |
| Agent Management khôi phục về bản thiếu nhóm của quy tắc | Nhóm thành `missing`, quy tắc ghi nhóm không còn, thư báo đi (Đ15) | Dòng đỏ trên trang Quy tắc |
| Bản tin tới hai lần, tới muộn, tới ngược thứ tự | Sổ bản tin chặn lần hai; bên gửi loại trùng theo cặp quy tắc và cảnh báo; mức độ chỉ tăng | Không có gì khác |
| Chạy nhiều bản Alert Management | Một bản giao; bản khác tiếp quản sau khi giành được khoá và chờ 15 giây | Không có gì khác |

Khoá giữ trong giao dịch khi máy mất điện được PostgreSQL nhả khi kết nối đứt; các vòng đều chạy lại được từ đầu.

## 25. Email: cấu hình, số đo, triển khai

| Biến | Mặc định | Nghĩa |
| --- | --- | --- |
| `EDR_ALERT_MANAGEMENT_AGENT_MANAGEMENT_ADDR` | rỗng; bắt buộc từ ticket 28 của Phase 6 | Địa chỉ gRPC của Agent Management, để chép cây nhóm. Rỗng: không đồng bộ (mục 20) |
| `EDR_ALERT_MANAGEMENT_INTEGRATION_SERVICE_ADDR` | rỗng | Địa chỉ gRPC của Integration Service. Rỗng: dòng khớp nằm chờ, sau 15 phút có cảnh báo |
| `EDR_ALERT_MANAGEMENT_INTERNAL_CLIENT_CERT_FILE`, `EDR_ALERT_MANAGEMENT_INTERNAL_CLIENT_KEY_FILE` | `client/tls.crt`, `client/tls.key` trong `/etc/edr/internal-tls` | Cặp khoá để gọi đi. Chứng chỉ hiện có của Alert Management chỉ dùng làm server, nên `ca provision-internal` cấp thêm cặp này, như Event Search. Chỉ bắt buộc khi một trong hai địa chỉ trên được khai |

Compose khai hai địa chỉ. Các mốc 10 giây, 200 cảnh báo mỗi lô, 3 MiB, 200 quy tắc và 100 thư báo mỗi lời, chờ 15 giây sau khi giành khoá, 20 dòng xét lại mỗi trang, 5 phút, 15 phút, 24 giờ, 25 giờ, 7 ngày, 100 quy tắc, hạn xét 2 giây là hằng trong mã.

| Metric | Cần chú ý khi |
| --- | --- |
| `edr_alert_email_matches_total` theo `result` (`queued`, `too_old`, `rejected`, `expired`) | `too_old` tăng ngoài lúc khôi phục; `rejected` hay `expired` khác 0 |
| `edr_alert_email_refused_total` theo `kind` (`rule`, `update`, `notice`) | khác 0 |
| `edr_alert_email_pending` và `edr_alert_email_oldest_pending_seconds` (tính từ `queued_at`) | cũ nhất trên 60 giây |
| `edr_alert_email_eval_failures_total`, `edr_alert_email_eval_dropped_total` | khác 0 |
| `edr_alert_email_recheck_expired_total` | khác 0 khi Agent Management không dừng |
| `edr_alert_email_recheck_waiting` | tăng liên tục |
| `edr_alert_group_sync_age_seconds` | trên 60 giây |

**Thứ tự nâng cấp.** (1) `internal-ca-init` cấp cặp khoá gọi. (2) Agent Management (RPC mới, thêm `alert-management` vào danh sách được gọi). (3) Integration Service (migration `00002`, hai service gRPC mới). (4) Alert Management (migration `00006`). (5) Identity & Access: bảng tuyến nhận các tuyến email, tuyến chưa đăng ký bị từ chối. (6) API Gateway, rồi Console. Không đổi topic hay ACL Redpanda. Alert Management mới gặp Integration Service cũ thì lời gọi trả `UNIMPLEMENTED`, coi như lỗi tạm; gặp Agent Management cũ cũng vậy. Nâng từ Đợt 1 chưa có quy tắc nào, nên cảnh báo cũ không sinh email.

**Đường lùi.** Lùi theo thứ tự ngược, không chạy `goose down`. Alert Management bản cũ bỏ qua các bảng mới. **Trong lúc lùi không có email, và không tự gửi bù:** bản tin bản cũ đã nhận thì không được xét lại. Phải nói rõ điều này với người trực trước khi lùi. Lùi riêng Integration Service thì dòng khớp chờ ở Alert Management và được giao khi nâng lại.

## 26. Email: kiểm thử

Seam là biên đang có của Alert Management: bản tin vào, lời gọi `DeliverEmailMatches` ra (Integration Service giả trong test), Agent Management giả trả cây nhóm. PostgreSQL và Redpanda thật, đồng hồ tiêm vào.

| Ca | Dấu hiệu đúng | Phủ |
| --- | --- | --- |
| Ví dụ mục 17: Trung bình ở Kho, lan sang Kế toán, lên Cao, rồi Nghiêm trọng | Đúng một dòng khớp cho mỗi quy tắc, đúng lúc; ba cập nhật tăng mức | Q6, Q20, Đ19 |
| 200 cảnh báo luôn bị từ chối đứng đầu hàng, rồi một cảnh báo mới | Cảnh báo mới được giao trong vài vòng; dòng hỏng thành `rejected` khi cùng vòng có dòng đi được | Đ14 |
| Nhóm con tạo sau; nhóm dời vào và ra ngay trước bản tin | Lượt xét lại bắt được ca dời vào; ca dời ra báo thừa | Q20, Đ13 |
| Cảnh báo không gắn Máy; bản tin khuôn cũ thiếu nhóm | Chỉ "Mọi nhóm" khớp | Q20 |
| Agent Management dừng rồi chạy lại, có Máy ở nhóm chưa kịp chép | Nhận không dừng; sau khi chạy lại dòng khớp xuất hiện | Đ13, mục 24 |
| Quy tắc lưu giữa hai bản tin; sửa người nhận trong lúc Agent Management dừng | Bản tin cũ không khớp quy tắc mới; sửa người nhận không làm mất dòng xét lại | Q34 |
| Bản tin tạo 25 giờ trước; khôi phục PostgreSQL của Alert Management về ba ngày trước | `too_old`, không giao lại cặp đã có | Q35, mục 21.2 |
| Làm câu `insert_match` lỗi vi phạm ràng buộc; làm lỗi quét kết quả của `facts` phía Go; làm câu `candidates` chạy quá 2 giây | Cảnh báo vẫn lưu, không vào `alert_reject`, offset đi tiếp; sửa xong thì khớp | Đ17, phát hiện 7 |
| Lần xét đầu lỗi khi Agent Management đang dừng, có một quy tắc "Mọi nhóm" và một quy tắc theo nhóm; bản tin sau tăng mức trong lúc lỗi | "Mọi nhóm" khớp ở vòng kế tiếp dù chưa đồng bộ; quy tắc theo nhóm khớp sau khi đồng bộ; lượt xét lại cũng tăng mức | Đ17, phát hiện 7 |
| Một dòng xét lại luôn lỗi trong 25 giờ | Số lần thử giãn tới 1 giờ; sau 24 giờ dòng bị xoá và số đo bỏ tăng | Đ17, phát hiện 7 |
| Integration Service ngừng 20 phút rồi chạy lại | Đúng một cảnh báo hệ thống; mọi dòng được giao; không trùng | Đ14, Đ18 |
| Bên nhận giả trả `INTERNAL` cho mọi lời có một `alert_id` nhất định; rồi cho **mọi** lời; rồi `UNAVAILABLE` 8 ngày (đồng hồ tiêm) | Ca đầu: đúng mục đó `rejected`, mục khác đi, đúng một cảnh báo `integration.email_rejected`. Ca hai: không mục nào `rejected`. Ca ba: `expired`; trang đếm | Đ14, Đ18 |
| Bên nhận giả hồi lại giữa một vòng; rồi hỏng giữa một vòng | Không cảnh báo nào `rejected`, không cảnh báo `integration.email_rejected`; cả ba được giao | Đ14 |
| Bên nhận giả quá hạn với lô trên 50 cảnh báo | Lô chia đôi, mọi dòng được giao; N tăng lại tới 200 | Đ14 |
| Lời thư báo luôn `INTERNAL` trong khi có cảnh báo chờ; rồi xoá quy tắc; quy tắc khác chờ 8 ngày | Cảnh báo vẫn đi; xoá quy tắc hạ `notice_pending`; quy tắc kia hạ sau 7 ngày | Đ15 |
| 200 cảnh báo mà mọi tên ở trần, chữ 4 byte | Mỗi lời gọi dưới 3 MiB; không lời nào bị `RESOURCE_EXHAUSTED`; mọi dòng được giao | phát hiện 8 |
| Sửa người nhận rồi xoá quy tắc trong 60 giây | Bên nhận thấy danh sách đã sửa của quy tắc đã xoá; `changes_pending` hạ sau khi được nhận | Đ14, phát hiện 3 |
| Đồng hồ PostgreSQL lùi 1 giờ rồi sửa người nhận; khôi phục database về bản trước hai lần sửa; giữ một lời gọi quy tắc cũ tới sau lời mới | Bên nhận áp ảnh tới sau; chậm nhất một phút sau khớp với database | Đ32 |
| Cặp đã bị bên gửi ghi "quá cũ"; bản tin mới của cùng cảnh báo. Cảnh báo đóng rồi mở lại. Cảnh báo tiếp diễn sau 26 giờ | Dòng khớp về `pending` và được giao lại; dòng khớp dưới 25 giờ không bị hỏi lại | Đ33, phát hiện 4 |
| Quy tắc có nhóm đã xoá: tắt, sửa người nhận, rồi đổi sang nhóm khác | Hai lần đầu lưu được; đổi nhóm xoá dòng đỏ | phát hiện 6 |
| Agent Management giả trả cây thiếu một nhóm, rồi trả lại; trả cây trống | Thiếu: quy tắc ghi nhóm không còn, một thư báo; trả lại: khớp như cũ; cây trống: bị bỏ, không đánh dấu gì | Đ15, phát hiện 11 |
| Lần xét đầu lỗi, rồi Agent Management dừng 25 giờ, có một quy tắc theo nhóm | Lượt cuối khớp quy tắc theo nhóm bằng bản chép cũ; số đo `recheck_expired` tăng | Đ13, Đ17 |
| 500 cảnh báo chờ xét lại, đổi trạng thái một cảnh báo giữa lúc quét | Mỗi giao dịch khoá nhiều nhất 20 cảnh báo; việc đổi trạng thái không chờ quá một trang | Đ13 |
| Đối soát đưa một dòng khớp 20 giờ trước về `pending` | Không tạo `integration.service_unreachable` ngay; 15 phút sau vẫn chờ mới tạo | Đ18 |
| Cây không đồng bộ được 30 giờ, 1.000 bản tin mỗi phút của 50 cảnh báo | `email_recheck` không quá 50 dòng; dòng quá 24 giờ được xét rồi xoá | Đ13, phát hiện 12 |
| Bản tin vào topic thật | `topic_at` bằng giờ broker của bản ghi và đi theo mục sang bên gửi | phát hiện 14 |
| Console: mở liên kết khi chưa đăng nhập; đăng xuất rồi đăng nhập người khác trên cùng tab | Lần đầu về đúng cảnh báo; lần sau về danh sách | phát hiện 15 |
| Giết Alert Management sau commit, trong lúc gọi, sau khi được nhận mà chưa đánh dấu | Giao lại; bên nhận thấy cùng khoá | Đ14 |
| Bên nhận mất một phần dòng | Đối soát giao lại đúng phần đó, có `redelivery` | Đ14, mục 21.2 |
| Xoá nhóm của quy tắc | Trang ghi rõ; đúng một thư báo dù giao lại | Đ15 |
| Đồng bộ cây hỏng 20 phút, có và không có quy tắc theo nhóm | Cảnh báo chỉ khi có quy tắc theo nhóm | Đ18 |
| Hai Administrator cùng sửa; quy tắc thứ 101; tên trùng khác hoa thường; địa chỉ kèm tên hiển thị, có xuống dòng, không phải ASCII | Người sau bị từ chối; các ca còn lại 400 hoặc 409 đúng ô | Đ16 |
| SOC Analyst, Read-only, Administrator bị giới hạn nhóm gọi thẳng API | 403 và có kiểm toán `failure` | Q13 |
| 100 quy tắc, 200 cảnh báo trong một phút | `edr_alert_intake_delay_seconds` p95 vẫn dưới 5 giây (mục 12) | |
| 10.000 dòng khớp Trung bình đang chờ giao, rồi một dòng Nghiêm trọng | Dòng Nghiêm trọng đi ở lô kế tiếp | Q40 |
| Một dòng xét lại luôn lỗi đứng đầu hàng | Các dòng sau vẫn được xét; số đo lỗi tăng | Đ17 |
| Hai bản Alert Management cùng chạy; bản giữ khoá giao mất kết nối giữa một lời gọi | Bản kia chờ 15 giây rồi mới gọi; không có hai lời gọi chồng nhau; không thiếu dòng | Đ14, Đ32 |
| Hai lời tạo cùng lúc khi đã có 99 quy tắc | Đúng một lời thành công | Đ16 |

Ca lab thuộc [06.22 mục 29](22-integration-service.md#29-email-kiểm-thử).

## 27. Email: tài liệu sửa sau khi duyệt và thứ tự làm

| Tài liệu | Sửa |
| --- | --- |
| [04.3](../03-kien-truc-backend.md) | Thêm lời gọi Alert Management → Agent Management (chép cây nhóm) vào sơ đồ container và mục 9.12; 9.12 bước 9 nói hàng chờ, một bản giao, đối soát; 11.5 và 12.1 không đổi topic. Đây là lời gọi mới nên phải sửa **trước khi viết mã** (04.3 mục 18) |
| Mục 3.3 của LLD này | Bỏ câu chú thích "Việc 5.4 xếp email ngay tại đây" ở cột `created`; thêm bước xét quy tắc |
| Mục 3.2, 6.1, 9.1 của LLD này | Bốn loại cảnh báo mới trong danh sách cảnh báo hệ thống; `proto-sync` thêm hai tệp |
| [06.23](23-danh-tinh-va-quan-tri.md) | 1.2: tuyến quy tắc email và lịch sử; quyền đòi toàn bộ nhóm |
| [GLOSSARY](../../GLOSSARY.md) | "Quy tắc email", "email gom", "lịch sử gửi" |

Thứ tự làm của cả hai phía ở [06.22 mục 30](22-integration-service.md#30-email-tài-liệu-sửa-sau-khi-duyệt-và-thứ-tự-làm).

## 28. Email: việc còn mở

| # | Việc | Căn cứ | Ai quyết, khi nào |
| --- | --- | --- | --- |
| 1 | Cảnh báo hệ thống gộp theo ngày, nên đợt hỏng thứ hai trong ngày chỉ tăng số lần và **không có email mới**. Cùng vấn đề với [06.22 việc mở 12](22-integration-service.md#17-việc-còn-mở). **Đã chốt** (tự duyệt, 28/12/2026): giữ giống các cảnh báo hệ thống đang chạy; người dùng chốt 06.22 việc mở 12 thì đổi cùng lúc | Mục 21.3, 5.3 | |
| 2 | Xét lại theo cây dùng cây lúc đồng bộ được, không phải đúng cây lúc nhận. Lệch lớn chỉ khi đường đồng bộ hỏng lâu mà Agent Management vẫn chạy và cây bị sửa. **Đã chốt** (tự duyệt, 28/12/2026): giữ, vì xét đúng cây lúc nhận đòi lưu lịch sử cây ở hai dịch vụ | Mục 19.2, Q20 | |
| 3 | Alert Management ngừng hay PostgreSQL của nó treo: không xét, không cảnh báo nào về email. Cần giám sát từ ngoài | Mục 24 | Người dùng, khi thêm cảnh báo Prometheus |
| 4 | Người nhận không gắn tài khoản EDR (Q8): người đã nghỉ còn trong quy tắc vẫn nhận. Đề xuất: trang Quy tắc ghi lần sửa gần nhất để người quản trị rà định kỳ | Q8 | Người dùng |
| 5 | Quy tắc theo nhóm chỉ khớp qua **Máy của bản tin** đang xét, không qua Máy đã có trong cảnh báo. Quy tắc tạo sau, hay Máy dời vào nhóm sau bản tin cuối của nó, thì cảnh báo còn tiếp diễn trên Máy khác không khớp cho tới khi một Máy thuộc nhóm có bản tin mới | Q20, mục 19.1 | Người dùng, nếu gặp |
| 6 | Cảnh báo bị bên gửi từ chối hẳn hay chờ quá 7 ngày không có dòng lịch sử gửi; chỉ được đếm, ghi log, và cảnh báo hệ thống khi bị từ chối. **Đã chốt** (tự duyệt, 28/12/2026): giữ; dòng lịch sử thuộc bên gửi, mà bên gửi chưa nhận được cảnh báo đó | Mục 21.1 | |
| 7 | Chỉ có một cảnh báo đang chờ và bên nhận luôn từ chối nó thì không ai bảo đảm lỗi là của mục: nó chờ tới khi có cảnh báo khác đi được, hay tới 7 ngày. Trong lúc đó cảnh báo "Không liên lạc được Integration Service" nổ sau 15 phút, tên không nói đúng nguyên nhân. **Đã chốt** (tự duyệt, 28/12/2026): giữ; bỏ sớm một cảnh báo khi không chắc lỗi là của mục thì một lỗi phía bên nhận làm mất cảnh báo | Mục 21.1 | |

## 29. Email: kiểm tra bản nháp

Ngày 28/12/2026, sau lượt sửa theo review thứ ba; lượt review thứ tư không đổi khối nào ở đây, và kịch bản chạy lại đạt. Các khối được trích thẳng từ mục 16–28.

- **Đã chạy, PostgreSQL 16.16** (container tạm không mạng, đã xoá): migration `00001`–`00005` rồi DDL mục 18 bằng role migration trong một giao dịch; bằng role runtime `PREPARE` cả 40 câu SQL có tên ở mục 19–22, rồi chạy theo kịch bản, kiểm bằng assert. Đúng kỳ vọng: khớp lại sau 25 giờ tính theo giờ truyền vào; sau 201 dòng ghi lỗi, dòng mới vẫn đứng đầu `pending_matches`; đối soát chỉ đưa về chờ đúng lần khớp đã hỏi; cập nhật, đổi trạng thái và ba câu dọn đúng; dòng xét lại chờ cây, giãn sau lỗi và quá 24 giờ; nhóm mất sinh thư báo; ảnh quy tắc mang `group_id`; `link_reset` không kẹt khi đồng hồ lùi.
- **Đã đo** (lượt trước; máy 20 lõi, dữ liệu sinh): với 2.001 nhóm và 100 quy tắc, `candidates` khoảng 4 ms (bản tin ở 1 nhóm) và 6 ms (1.000 nhóm); `facts` cho cảnh báo 1.000 Máy khoảng 7 ms; `pending_matches`, `dirty_matches`, `rules_snapshot` và `reconcile_page` trên 99.800 dòng khớp dưới 3 ms. Lượt này đổi thứ tự của `pending_matches` và `dirty_matches` cùng index của chúng, **chưa đo lại** ở cỡ đó.
- **Đã chạy, buf** trên bản chép của `proto/` thêm hai tệp ở mục 22 cùng phần proto của 06.22: `lint` và `build` đạt; `breaking` của bản mới so với repo đạt, chiều ngược lại báo đúng phần được thêm (ba tệp, `SmtpStatus`, trường `smtp` và kiểu `google.protobuf.Duration` mới dùng).
- **Chưa chạy:** mã Go (chưa có), gồm `GetGroupDirectory`, vòng giao và khoá một bên giao, chia đôi lô, phân loại lỗi và `SAVEPOINT` của Đ17 trong giao dịch nhận thật; hai giao dịch chạy đồng thời (thứ tự khoá mới xét trên giấy); độ trễ nhận khi có 100 quy tắc. Cỡ lớn nhất của phản hồi cây nhóm (khoảng 10 MB) là ước lượng.
- **Review độc lập:** bốn lượt cho cả hai LLD email, ghi ở [06.22 mục 32](22-integration-service.md#32-email-kiểm-tra-bản-nháp). Lượt 4 không còn lỗi mức chặn.
