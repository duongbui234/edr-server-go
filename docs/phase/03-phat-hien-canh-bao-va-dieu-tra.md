# Phase 3 — Phát hiện, cảnh báo và điều tra

## 1. Phase này đóng vai trò gì?

Sau [Phase 2](02-nhan-chuan-hoa-va-luu-su-kien.md), sự kiện của mọi Máy nằm trong ClickHouse và tra được, nhưng không ai được báo khi có chuyện xấu. Phase 3 thêm hai container và các trang cho SOC: **Detection engine** quét kho bằng các **luật phát hiện** và gom kết quả thành **cảnh báo**; **Alert Management** lưu cảnh báo và trạng thái xử lý; Web Console có các trang **Cảnh báo**, **Luật**, **IoC** và **Kiểm toán**, còn trang **Sự kiện** có thêm ngôn ngữ pipe, truy vấn đã lưu, xuất tệp và cây tiến trình.

Phase giao theo sáu **đợt**, mỗi đợt dùng được ngay:

| Đợt | Người dùng làm được gì | Đi qua |
| --- | --- | --- |
| 1 | Thấy cảnh báo của luật `certutil` tạo sẵn và đổi trạng thái | Detection engine → topic `alert` → Alert Management → Console |
| 2 | Viết, thử, bật, tạm dừng luật; luật đếm; khoảng trống phát hiện | Trang **Luật** |
| 3 | Thấy phát hiện của Agent; mở sự kiện gốc; xuất STIX và CEF | Trang **Cảnh báo** |
| 4 | Administrator tra ai đã làm gì ở mọi service, xuất CSV | Topic `audit` → Identity & Access |
| 5 | Tìm sự kiện bằng ngôn ngữ pipe, lưu truy vấn, xuất CSV và JSON, cây tiến trình | Event Search |
| 6 | Nhập IoC từ tệp, đối chiếu với sự kiện mới và sự kiện tới 7 ngày trước | Detection engine, trang **IoC** |

Ví dụ xuyên suốt là **KT-05 chạy `certutil -urlcache`**: Agent giả lập gửi chuỗi tiến trình `explorer.exe` → `WINWORD.EXE` → `cmd.exe` và ba sự kiện `certutil` trong một lô (lệnh [`certutil`](../../internal/agentsim/certutil.go)). Kết quả đúng là **một** cảnh báo số lần 3, không phải ba cảnh báo, và gửi lại lô đó không làm số lần tăng. Khi đọc code, ghi lại năm thứ. **Giờ ghi kho** (`ingest_time`) là giờ ClickHouse ghi dòng, Detection engine quét theo giờ này. **Mốc** (`scanned_to`) là chỗ một luật đã đọc tới. **Sổ khớp** (`rule_match`) giữ mỗi cặp (luật, sự kiện) một lần. **Thực thể** là thứ cảnh báo được gộp theo, mặc định là bản cài. **Cửa sổ gộp** mặc định là một **ngày phát hiện**, từ 03:00 giờ Việt Nam. [Thuật ngữ EDR Server](../../GLOSSARY.md)

Phạm vi gồm việc 3.1–3.5 và Q1–Q37 của [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md#phase-3--phát-hiện-và-web-console-cho-soc), thống nhất ngày 23/12/2026 và 24/12/2026. Thiết kế nguồn là 04.3 mục 9.8–9.12, [06.16](../06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md) cho luật và lượt quét, [06.19](../06-thiet-ke-chi-tiet/19-alert-management.md) cho cảnh báo, [06.23 mục 8](../06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md#8-kiểm-toán-gom-phase-3-đợt-4) cho kiểm toán gom, [LLD 9.9](../06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) cho tra cứu nâng cao và [06.17](../06-thiet-ke-chi-tiet/17-ioc.md) cho IoC. [Spec Phase 3](../../.scratch/phase-3-phat-hien/spec.md)

**Nếu chỉ có 20 phút**, xem hai sơ đồ ở mục 2 và mục 4.1, đọc ca 1–3 "Luật certutil" trong [`scripts/lab-smoke.sh`](../../scripts/lab-smoke.sh), rồi mở ba hàm theo thứ tự: [`Ledger.Claim` và `Ledger.Commit`](../../internal/detectionengine/ledger/commit.go), [`Store.Apply`](../../internal/alertmanagement/store.go), [`SetStatus`](../../internal/alertmanagement/store_status.go). Bảng dưới theo cảnh báo `certutil` của KT-05.

| Mốc quan sát | ClickHouse | PostgreSQL của Detection engine | Topic `alert` | Alert Management | Web Console |
| --- | --- | --- | --- | --- | --- |
| Agent nhận `Ack` | Có thể chưa có | Mốc đứng trước giờ ghi của ba sự kiện | Chưa có | Chưa có | Chưa thấy |
| Vector ghi kho xong | Ba sự kiện | Mốc chưa qua giờ ghi | Chưa có | Chưa có | Chưa thấy |
| Lượt quét đọc tới đó | Không đổi | Ba dòng sổ khớp, một `alert_group`, mốc mới | Chưa có | Chưa có | Chưa thấy |
| Vòng gửi chuyển outbox | Không đổi | `alert_group` ghi đã gửi 3 | Một bản tin số lần 3 | Chưa có | Chưa thấy |
| Alert Management ghi | Không đổi | Không đổi | Không đổi | Một cảnh báo **Mới**, số lần 3 | Thấy sau lượt tự làm mới |
| Agent gửi lại lô (mất `Ack`) | Có thể thêm bản sao vật lý | Sổ khớp đã có ba sự kiện, không thêm gì | Không đổi | Không đổi | Vẫn số lần 3 |

## 2. Những thành phần tham gia

![Kiến trúc Phase 3: API Gateway nối trình duyệt với Identity & Access, Alert Management, Detection engine và Event Search; Detection engine quét ClickHouse mỗi giây và gửi topic alert cho Alert Management.](03-kien-truc.svg)

| Việc | Kết quả cần quan sát | Điểm giữ trạng thái |
| --- | --- | --- |
| 3.1 Luật theo lịch | Sự kiện gửi bù vẫn được xét. Dừng rồi chạy lại thì quét tiếp từ chỗ dở, không mất và không đếm hai lần. | Detection engine: luật, mốc, sổ khớp, outbox trong PostgreSQL riêng. Kết quả và mốc ghi cùng một giao dịch. |
| 3.2 Lưu, gộp, đổi trạng thái | Bản tin gửi lại không tăng số đếm. Hai người cùng đổi thì người sau bị báo xung đột. Read-only bị từ chối. | Alert Management: cảnh báo, sổ bản tin, vị trí đọc và lịch sử trong PostgreSQL riêng. |
| 3.3 Điều tra từ cảnh báo | Mở được sự kiện gốc, phân biệt "quá hạn lưu", "không có" và "đọc lỗi". Xuất STIX 2.1 và CEF. Tìm bằng pipe, xuất tệp, cây tiến trình. | Event Search không giữ sự kiện; tác vụ xuất, tệp và truy vấn đã lưu trong PostgreSQL của nó. |
| 3.4 Mở rộng phát hiện | Luật lọc và luật đếm, chạy thử, khoảng trống, phát hiện của Agent, IoC và đối chiếu lùi 7 ngày. | Detection engine: phiên bản luật, khoảng trống, danh sách IoC, việc đối chiếu lùi. |
| 3.5 Kiểm toán gom | Administrator thấy cả thao tác bị từ chối, biết dữ liệu đầy đủ tới lúc nào. | Bản gốc ở service nguồn; bản sao ở Identity & Access, chỉ cho thêm và đọc ([ADR 0014](../adr/0014-gom-ban-ghi-kiem-toan-ve-identity-access.md)). |

Lab chạy trên Docker Compose như các phase trước. Detection engine và Alert Management không công bố cổng ra máy; API Gateway gọi chúng qua gRPC với mTLS nội bộ. Detection engine đọc ClickHouse bằng tài khoản riêng chỉ đọc; Alert Management đọc topic `alert` bằng consumer group riêng. [Docker Compose](../../deploy/compose/compose.yaml)

Hai quyết định định hình phần phát hiện. Luật **quét kho** thay vì chạy trong đường ghi ([ADR 0013](../adr/0013-luat-phat-hien-quet-kho-khong-dung-view.md)), nên luật hỏng hay chậm không làm mất hay chậm sự kiện; cái giá là cảnh báo trễ vài giây. Đường đọc kho dùng chung thư viện [`internal/eventread`](../../internal/eventread/view.go) với Event Search, nên mọi lượt quét áp cùng hợp đồng đọc của 06.4 mục 5: loại phần đang bị chặn sau khôi phục, loại dòng hết hạn, chọn lần ghi đầu trên mọi nhóm.

### 2.1. Bốn mươi bốn ticket

| Đợt | Ticket |
| --- | --- |
| 1 | [01 · Sửa bài test quá tải Gateway](../../.scratch/phase-3-phat-hien/issues/01-sua-bai-test-qua-tai-gateway.md), [02 · Đọc kho theo điều kiện luật lọc](../../.scratch/phase-3-phat-hien/issues/02-doc-kho-theo-dieu-kien-luat-loc.md), [03 · `certutil` thành cảnh báo](../../.scratch/phase-3-phat-hien/issues/03-certutil-thanh-canh-bao.md), [04 · Trang Cảnh báo](../../.scratch/phase-3-phat-hien/issues/04-trang-canh-bao-danh-sach-va-chi-tiet.md), [05 · Lọc và tìm](../../.scratch/phase-3-phat-hien/issues/05-loc-va-tim-canh-bao.md), [06 · Đổi trạng thái](../../.scratch/phase-3-phat-hien/issues/06-doi-trang-thai-canh-bao.md) |
| 2 | [07 · Luật đếm](../../.scratch/phase-3-phat-hien/issues/07-luat-dem.md), [08 · Trang Luật chỉ xem](../../.scratch/phase-3-phat-hien/issues/08-trang-luat-chi-xem.md), [09 · Viết, sửa, nhân bản](../../.scratch/phase-3-phat-hien/issues/09-viet-sua-nhan-ban-luat.md), [10 · Bật, chạy thử, tạm dừng](../../.scratch/phase-3-phat-hien/issues/10-bat-chay-thu-va-tam-dung-luat.md), [11 · Thử trên dữ liệu cũ](../../.scratch/phase-3-phat-hien/issues/11-thu-luat-tren-du-lieu-cu.md), [12 · Khoảng trống](../../.scratch/phase-3-phat-hien/issues/12-khoang-trong-phat-hien.md), [13 · Chịu tấn công dồn dập](../../.scratch/phase-3-phat-hien/issues/13-chiu-tan-cong-don-dap.md), [14 · Cảnh báo tình trạng phát hiện](../../.scratch/phase-3-phat-hien/issues/14-canh-bao-tinh-trang-phat-hien.md) |
| 3 | [15 · Phát hiện của Agent](../../.scratch/phase-3-phat-hien/issues/15-phat-hien-cua-agent-thanh-canh-bao.md), [16 · Cảnh báo quản trị dùng khuôn chung](../../.scratch/phase-3-phat-hien/issues/16-canh-bao-quan-tri-dung-khuon-chung.md), [17 · IP kết nối của Máy](../../.scratch/phase-3-phat-hien/issues/17-ip-ket-noi-cua-may.md), [18 · Mở sự kiện gốc](../../.scratch/phase-3-phat-hien/issues/18-mo-su-kien-goc-tu-canh-bao.md), [19 · Xuất STIX và CEF](../../.scratch/phase-3-phat-hien/issues/19-xuat-stix-va-cef.md), [20 · Thử tải phát hiện](../../.scratch/phase-3-phat-hien/issues/20-thu-tai-phat-hien.md) |
| 4 | [21 · Trang Kiểm toán](../../.scratch/phase-3-phat-hien/issues/21-trang-kiem-toan-voi-ban-ghi-identity-access.md), [22 · Gom từ Agent Management](../../.scratch/phase-3-phat-hien/issues/22-gom-kiem-toan-cua-agent-management.md), [23 · Gom từ các nơi còn lại](../../.scratch/phase-3-phat-hien/issues/23-gom-kiem-toan-cua-cac-noi-con-lai.md), [24 · Đầy đủ tới lúc nào](../../.scratch/phase-3-phat-hien/issues/24-du-lieu-kiem-toan-day-du-toi-luc-nao.md), [25 · Xuất CSV](../../.scratch/phase-3-phat-hien/issues/25-xuat-kiem-toan-ra-csv.md), [26 · Dọn phiên hết hạn](../../.scratch/phase-3-phat-hien/issues/26-don-phien-het-han.md), [27 · Đi từ đối tượng tới lịch sử](../../.scratch/phase-3-phat-hien/issues/27-di-tu-doi-tuong-toi-lich-su-kiem-toan.md), [28 · Nghiệm thu Đợt 4](../../.scratch/phase-3-phat-hien/issues/28-nghiem-thu-dot-4.md) |
| 5 | [29 · Cột tìm kiếm trong kho](../../.scratch/phase-3-phat-hien/issues/29-cot-tim-kiem-trong-kho.md), [30 · Tìm bằng câu truy vấn](../../.scratch/phase-3-phat-hien/issues/30-tim-su-kien-bang-cau-truy-van.md), [31 · `stats`](../../.scratch/phase-3-phat-hien/issues/31-dem-su-kien-bang-stats.md), [32 · Truy vấn đã lưu](../../.scratch/phase-3-phat-hien/issues/32-truy-van-da-luu.md), [33 · Xuất chạy nền](../../.scratch/phase-3-phat-hien/issues/33-xuat-su-kien-chay-nen.md), [34 · Xuất tệp an toàn](../../.scratch/phase-3-phat-hien/issues/34-xuat-tep-an-toan.md), [35 · Cây tiến trình](../../.scratch/phase-3-phat-hien/issues/35-cay-tien-trinh.md), [36 · Giờ tạo tiến trình cha](../../.scratch/phase-3-phat-hien/issues/36-gio-tao-tien-trinh-cha.md), [37 · Nghiệm thu Đợt 5](../../.scratch/phase-3-phat-hien/issues/37-nghiem-thu-dot-5.md) |
| 6 | [38 · Nhập IoC](../../.scratch/phase-3-phat-hien/issues/38-nhap-danh-sach-ioc.md), [39 · Thu hồi, loại trừ, xoá](../../.scratch/phase-3-phat-hien/issues/39-thu-hoi-loai-tru-ioc.md), [40 · Sự kiện mới khớp IoC](../../.scratch/phase-3-phat-hien/issues/40-su-kien-moi-khop-ioc-thanh-canh-bao.md), [41 · IoC ồn](../../.scratch/phase-3-phat-hien/issues/41-ioc-on-khong-lam-im-ioc-khac.md), [42 · Đối chiếu lùi](../../.scratch/phase-3-phat-hien/issues/42-doi-chieu-lui-7-ngay.md), [43 · Đi lại giữa cảnh báo và IoC](../../.scratch/phase-3-phat-hien/issues/43-di-lai-giua-canh-bao-va-ioc.md), [44 · Nghiệm thu Đợt 6 và đóng phase](../../.scratch/phase-3-phat-hien/issues/44-nghiem-thu-dot-6.md) |

## 3. Thứ tự đọc từng tệp

Mở mã theo số thứ tự. Ở mỗi ranh giới, tìm ai giữ trạng thái, ghi gì trong cùng một giao dịch và lỗi nào làm phần việc được làm lại. Mục 4 ghép các lời gọi theo thứ tự chạy. Nếu đang tìm nguyên nhân của một hiện tượng cụ thể, bắt đầu từ bảng dưới.

| Hiện tượng | Bắt đầu ở bước | Điều cần tìm |
| --- | --- | --- |
| Sự kiện đã thấy trên Console mà chưa có cảnh báo | 9–12, 18 | Chế độ của luật, mốc `scanned_to`, lỗi gần nhất và khoảng trống ở trang **Luật**. Sự kiện có đang bị chặn sau khôi phục không? |
| Số lần trên cảnh báo đứng yên dù sự kiện còn tới | 12–13 | Luật đang trong cooldown, hay cảnh báo đã chạm trần 1.000 kết quả ("từ N lần trở lên")? |
| Có bản tin trên `alert` mà Console không thấy | 15–17 | `/readyz` của Alert Management, bảng `alert_reject`, phạm vi nhóm của người đang xem. |
| Đổi trạng thái bị báo xung đột | 17, 21 | Số thứ tự trạng thái (`status_seq`) trong yêu cầu đã cũ. |
| Trang Kiểm toán thiếu bản ghi vừa làm | 28–30 | Outbox của service nguồn còn dòng không? Mốc "đầy đủ tới lúc nào" của nguồn đó. |
| Nhập IoC rồi mà sự kiện cũ không báo | 39–42 | Việc đối chiếu lùi còn chạy, giá trị đã thu hồi hay loại trừ, IoC hết hạn trước giờ sự kiện vào kho. |

### 3.1. Phạm vi, thiết kế và lab

1. [Kế hoạch Phase 3](../04-ke-hoach-trien-khai-backend-va-console.md#phase-3--phát-hiện-và-web-console-cho-soc) đọc việc 3.1–3.5, bảng Q1–Q37 và bảng sáu đợt.
2. [Spec Phase 3](../../.scratch/phase-3-phat-hien/spec.md) đọc Implementation Decisions, Testing Decisions và Out of Scope.
3. [ADR 0013](../adr/0013-luat-phat-hien-quet-kho-khong-dung-view.md) đọc vì sao luật quét kho mà không dùng materialized view.
4. [ADR 0014](../adr/0014-gom-ban-ghi-kiem-toan-ve-identity-access.md) đọc vì sao kiểm toán được sao về một chỗ, bản gốc giữ tại nguồn.
5. [04.3 mục 9.8–9.12](../03-kien-truc-backend.md) đọc từng dòng `Hiện trạng` để biết luồng nào đã chạy trên mã.
6. Migration ClickHouse [00002 phát hiện](../../deploy/clickhouse/migrations/00002_phat_hien.sql), [00003 cột tìm kiếm](../../deploy/clickhouse/migrations/00003_cot_tim_kiem.sql), [00004 đối chiếu IoC](../../deploy/clickhouse/migrations/00004_doi_chieu_ioc.sql) đọc cột nào được thêm, view giờ ghi kho và tài khoản đọc.

### 3.2. Đợt 1: từ sự kiện tới cảnh báo

7. [`rules.go` trong `detectionenginecontract`](../../internal/contract/detectionenginecontract/rules.go) đọc chế độ, loại luật, mức độ và mọi trần dùng chung.
8. [`pipe/parse.go`](../../internal/pipe/parse.go) đọc `Parse` và `condition`: câu chữ của luật thành cây điều kiện, lỗi mang vị trí.
9. [`detectionengine.go`](../../internal/detectionengine/detectionengine.go) đọc `Config`, `Run` (các vòng nền) và `runForwardRules`.
10. [`scan.go`](../../internal/detectionengine/scan.go) đọc `runLane`, `turn`, `scan` và `fail`: một lượt là nhận việc, lấy phạm vi chặn, mốc an toàn, đọc lát, ghi.
11. [`eventread/scan.go`](../../internal/eventread/scan.go) đọc `Horizon` (mốc đọc an toàn), `Scan` và `filterSQL`: điều kiện luật thành SQL có tham số.
12. [`ledger/claim.go`](../../internal/detectionengine/ledger/claim.go) đọc `Claim` (giữ việc 2 phút) và `Slice`; [`ledger/commit.go`](../../internal/detectionengine/ledger/commit.go) đọc `Commit`, `dropKnown` (sổ khớp), `applyLimits` (ba trần) và `advance` (dời mốc).
13. [`ledger/alerts.go`](../../internal/detectionengine/ledger/alerts.go) đọc `alerts`, `schedule` (cooldown) và `FlushDue`.
14. [`detectionengine/outbox.go`](../../internal/detectionengine/outbox.go) đọc `runPublisher` và `publishOnce`; [`ledger/outbox.go`](../../internal/detectionengine/ledger/outbox.go) đọc `Publish`.
15. [`alertcontract`](../../internal/contract/alertcontract/message.go) đọc khuôn OCSF 2004 chung; [`decode.go`](../../internal/contract/alertcontract/decode.go) đọc các giới hạn bên nhận kiểm lại.
16. [`consumer.go` của Alert Management](../../internal/alertmanagement/consumer.go) đọc `Run`, `handle`, `checkPositions`: vị trí đọc nằm trong PostgreSQL, nên khôi phục database không mất cảnh báo còn trên topic.
17. [`store.go`](../../internal/alertmanagement/store.go) đọc `Apply`, `merge`, `advance`; [`store_status.go`](../../internal/alertmanagement/store_status.go) đọc `SetStatus`; [`store_read.go`](../../internal/alertmanagement/store_read.go) đọc `List` và phạm vi nhóm.

### 3.3. Đợt 2: luật của SOC

18. [`ledger/mode.go`](../../internal/detectionengine/ledger/mode.go) đọc `SetMode`, `startRule`, `pauseRule`, `resumeRule`: bốn chế độ, xác nhận khi bật luật chưa thử, khoảng trống chờ quyết định.
19. [`ledger/gap.go`](../../internal/detectionengine/ledger/gap.go) đọc `ResolveGap` và `StartRescan`.
20. [`server_preview.go`](../../internal/detectionengine/server_preview.go) và [`ledger/preview.go`](../../internal/detectionengine/ledger/preview.go) đọc `StartPreview`, `countPredicted`, `PreviewMatches`: chạy thử ra số dự kiến mà không tạo cảnh báo.
21. [`apigateway/rules_write.go`](../../internal/apigateway/rules_write.go) và [`alerts_status.go`](../../internal/apigateway/alerts_status.go) đọc kiểm quyền, số phiên bản và lỗi xung đột trả cho trình duyệt.
22. Console: [`pages/rules.tsx`](../../web/console/src/pages/rules.tsx), [`rules/editor.tsx`](../../web/console/src/rules/editor.tsx), [`rules/preview.tsx`](../../web/console/src/rules/preview.tsx), [`rules/gaps.tsx`](../../web/console/src/rules/gaps.tsx).

### 3.4. Đợt 3: phát hiện của Agent, điều tra và xuất

23. [`alertcontract/system.go`](../../internal/contract/alertcontract/system.go) đọc khuôn cảnh báo quản trị; [`event-normalize.vrl`](../../deploy/vector/event-normalize.vrl) tìm nhánh chuyển phát hiện của Agent và can thiệp vào Agent thành bản tin `alert`.
24. [`apigateway/alert_events.go`](../../internal/apigateway/alert_events.go) đọc `getAlertEvents`, `getAlertMatches`: sự kiện mẫu, mọi sự kiện từ sổ khớp, và ba tình trạng đọc.
25. [`alertmanagement/export.go`](../../internal/alertmanagement/export.go) đọc `buildSTIX`, `buildCEF`, `stixID` (xuất hai lần ra cùng định danh).

### 3.5. Đợt 4: kiểm toán gom

26. [06.23 mục 8](../06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md#8-kiểm-toán-gom-phase-3-đợt-4) đọc 8.1 (đường đi), 8.5 (đầy đủ tới lúc nào) và 8.7 (quyền).
27. [`auditcontract`](../../internal/contract/auditcontract/audit.go) đọc khuôn bản tin trên topic `audit`.
28. [`platform/audit/audit.go`](../../internal/platform/audit/audit.go) và [`outbox.go`](../../internal/platform/audit/outbox.go) đọc `Sender.Run`, `lockBatch`, `sendMark`: thay đổi, bản ghi và outbox cùng giao dịch; vòng gửi thử lại không giới hạn vì bỏ một dòng là mất bản sao.
29. [`audit_intake.go`](../../internal/identityaccess/audit_intake.go) đọc `handle`, `archive`, `mark`, `reject`: loại trùng theo ID.
30. [`audit_search.go`](../../internal/identityaccess/audit_search.go) đọc `ListAuditRecords`, `ExportAuditRecords`: xem kiểm toán cũng bị ghi kiểm toán.
31. [`session_sweep.go`](../../internal/identityaccess/session_sweep.go) đọc `SweepSessions`: ghi `session.expire` cho phiên hết hạn.

### 3.6. Đợt 5: tra cứu nâng cao

32. [LLD 9.9](../06-thiet-ke-chi-tiet/09-09-tra-cuu-nang-cao.md) đọc mục 5 (tìm và hết giờ), mục 8 (xuất) và mục 9 (cây tiến trình).
33. [`eventsearch/search.go`](../../internal/eventsearch/search.go) đọc `SearchEvents`, `compileSearch`; [`eventread/search.go`](../../internal/eventread/search.go) và [`tally.go`](../../internal/eventread/tally.go) đọc hai câu cho mỗi lát và phần đếm.
34. [`eventsearch/saved.go`](../../internal/eventsearch/saved.go) đọc `SaveQuery`: riêng từng người, chia sẻ cho cả đội.
35. [`export_worker.go`](../../internal/eventsearch/export_worker.go) đọc `Exporter.Run`, `claim`, `work`, `restart`; [`export.go`](../../internal/eventsearch/export.go) đọc `CreateExport`, `DownloadExport`, `checkExportHolds`.
36. [`eventread/tree.go`](../../internal/eventread/tree.go) đọc `ProcessTree`, `launchOf`, `parentOf`: nối bằng giờ tạo của tiến trình cha, thiếu thì đánh dấu "suy đoán".
37. Console: [`pages/events.tsx`](../../web/console/src/pages/events.tsx), [`events/process-tree-view.tsx`](../../web/console/src/events/process-tree-view.tsx), [`pages/exports.tsx`](../../web/console/src/pages/exports.tsx).

### 3.7. Đợt 6: IoC

38. [06.17](../06-thiet-ke-chi-tiet/17-ioc.md) đọc mục 3 (danh sách), 5 (đối chiếu) và 6 (cảnh báo).
39. [`iocfile.go`](../../internal/detectionengine/iocfile.go) đọc `parseIocFile`, `parseIocRow`, `normalizeIoc`: một dòng sai thì từ chối cả tệp.
40. [`server_ioc.go`](../../internal/detectionengine/server_ioc.go) đọc `ImportIocList` và `iocWriter`; [`ledger/ioc.go`](../../internal/detectionengine/ledger/ioc.go) đọc `ImportIocList`, `EnsureIocRule`, `RevokeIoc`, `AddIocExclusion`.
41. [`ledger/iocmatch.go`](../../internal/detectionengine/ledger/iocmatch.go) đọc `Indicators`: lát tìm giá trị nào.
42. [`eventread/ioc.go`](../../internal/eventread/ioc.go) đọc `ScanIocs`, `iocSQL`: lọc bằng cột `ioc_keys` rồi so lại giá trị đầy đủ.
43. [`apigateway/ioc.go`](../../internal/apigateway/ioc.go) đọc `importIocList`, `singleValues`, `writeIocError`.
44. Console: [`pages/ioc.tsx`](../../web/console/src/pages/ioc.tsx), [`ioc/import.tsx`](../../web/console/src/ioc/import.tsx), [`ioc/entries.tsx`](../../web/console/src/ioc/entries.tsx), [`ioc/on-alert.tsx`](../../web/console/src/ioc/on-alert.tsx).

### 3.8. Bài kiểm thử

45. [`test/integration/detectionengine/`](../../test/integration/detectionengine/) kiểm sổ khớp và trạng thái trên PostgreSQL thật: [`commit_test.go`](../../test/integration/detectionengine/commit_test.go), [`gap_test.go`](../../test/integration/detectionengine/gap_test.go), [`ioc_test.go`](../../test/integration/detectionengine/ioc_test.go).
46. [`detection_engine_test.go`](../../test/integration/detection_engine_test.go) đọc `TestCertutilOnKT05BecomesOneAlert`, `TestEngineMissesNoEventThatArrivesLate`, `TestBrokenRuleOnlyStopsItself`: cả đường đi trên kho và broker thật.
47. [`detection_ioc_test.go`](../../test/integration/detection_ioc_test.go) đọc `TestImportedIndicatorIsSearchedSevenDaysBack`, `TestImportWhileEventsArriveMissesNothing`, `TestNoisyIocDoesNotSilenceOtherIndicators`; [`ioc_scan_test.go`](../../test/integration/ioc_scan_test.go) kiểm câu đối chiếu.
48. [`test/integration/alertmanagement/`](../../test/integration/alertmanagement/) đọc [`consumer_test.go`](../../test/integration/alertmanagement/consumer_test.go), [`contention_test.go`](../../test/integration/alertmanagement/contention_test.go), [`status_test.go`](../../test/integration/alertmanagement/status_test.go).
49. [`export_test.go`](../../test/integration/export_test.go), [`process_tree_test.go`](../../test/integration/process_tree_test.go), [`audit_sender_test.go`](../../test/integration/audit_sender_test.go), [`audit_intake_test.go`](../../test/integration/identityaccess/audit_intake_test.go).
50. [`phase3.spec.ts`](../../web/console/tests/phase3.spec.ts) là các hành trình trên trình duyệt thật.

## 4. Theo dấu kịch bản

### 4.1. `certutil` trên KT-05 thành một cảnh báo

![Luồng certutil: Agent gửi ba sự kiện, Vector ghi ClickHouse, Detection engine hỏi mốc an toàn, đọc lát, ghi sổ khớp và cảnh báo trong một giao dịch, gửi topic alert; Alert Management lưu; SOC mở, đổi trạng thái và xem sự kiện gốc.](03-canh-bao.svg)

| Bước | Lời gọi | Vào | Ra | Nhánh lỗi |
| --- | --- | --- | --- | --- |
| 1 | Agent → Agent Gateway → Redpanda → Vector | Một lô sáu bản ghi | Sáu dòng trong `edr.events`, mỗi dòng có `ingest_time` | Như Phase 2: gửi lại, DLQ. |
| 2 | [`Store.Horizon`](../../internal/eventread/scan.go) | Không | Giờ mà kho bảo đảm không còn lần ghi chậm nào phía trước | Không hỏi được thì lượt này không đọc; không đoán mốc. |
| 3 | [`Claim`](../../internal/detectionengine/ledger/claim.go), rồi `Scan` | Tối đa 50 luật lọc đến hạn, lát từ `scanned_to` tới mốc an toàn | Ba kết quả của luật `certutil` | Câu hỏng: tính một lần lỗi của luật. Lát quá nặng: giảm nửa, rồi đọc gọn. Kho dừng: giữ mốc, không ghi khoảng trống. |
| 4–5 | [`Commit`](../../internal/detectionengine/ledger/commit.go) | Kết quả đọc | Một giao dịch: ba dòng `rule_match`, `alert_group` số 3, mốc mới, bản tin vào outbox | Phạm vi chặn đổi giữa chừng: `ErrHoldsChanged`, không ghi gì, đọc lại. |
| 6 | [`runPublisher`](../../internal/detectionengine/outbox.go) | Dòng outbox | Bản tin OCSF 2004 trên `alert` | Redpanda dừng: dòng nằm chờ, luật vẫn chạy. |
| 7 | [`handle`](../../internal/alertmanagement/consumer.go) → [`Apply`](../../internal/alertmanagement/store.go) | Bản tin | Cảnh báo **Mới**, số lần 3; sổ bản tin và vị trí đọc cùng giao dịch | Lỗi tạm thời thử lại; lỗi dữ liệu vào `alert_reject`. Gửi lại cùng bản tin không đổi gì. |
| 8–9 | API Gateway → `List`/`Get`, `SetStatus` | Phiên, phạm vi nhóm, `status_seq` | Trạng thái mới, lịch sử và kiểm toán cùng giao dịch | Số cũ hay một cảnh báo ngoài phạm vi: không đổi cái nào. |
| 10 | [`getAlertEvents`](../../internal/apigateway/alert_events.go) → Event Search | Tối đa 50 sự kiện mẫu của cảnh báo | Từng sự kiện kèm tình trạng đọc | Quá hạn lưu, không có và đọc lỗi là ba câu trả lời khác nhau. |

Luật đếm khác ở bước 3: mỗi lượt chỉ một luật, đọc thêm phần trước lát cho đủ cửa sổ đếm, và cảnh báo gộp theo **thứ được đếm** (ví dụ IP đăng nhập sai) thay vì theo bản cài. Phát hiện của Agent và cảnh báo quản trị không đi qua bước 2–5: chúng vào `alert` bằng đường riêng (Vector, outbox của Agent Management và Identity & Access) rồi giống nhau từ bước 7.

### 4.2. Nhập một danh sách IoC

SOC nhận mã băm của `C:\Users\Public\update.bin`, tệp mà Agent giả lập đã chạy bằng lệnh [`run-file`](../../internal/agentsim/runfile.go) trước đó.

![Luồng IoC: SOC tải tệp CSV, kiểm thử trước, nhập thật; Detection engine ghi danh sách và việc đối chiếu lùi, đọc 7 ngày qua và lát mới theo cột ioc_keys, gộp một cảnh báo mỗi IoC, Máy, ngày; SOC mở cảnh báo, mở IoC và thu hồi nếu báo nhầm.](03-ioc.svg)

1. Trang **IoC** gửi tệp với `dry_run=true`. [`parseIocFile`](../../internal/detectionengine/iocfile.go) trả lỗi từng dòng, hoặc số IoC sẽ thêm, sửa, bỏ. Chưa ghi gì.
2. Nhập thật kèm số thay đổi (`revision`) của danh sách vừa đọc. Người khác vừa sửa danh sách thì nhận `ErrIocListChanged`.
3. [`ImportIocList`](../../internal/detectionengine/ledger/ioc.go) ghi trong một giao dịch: nội dung mới của danh sách, việc đối chiếu lùi cho các giá trị mới có hiệu lực, và kiểm toán. Đứt giữa chừng thì danh sách giữ nguyên.
4. Luật hệ thống **Đối chiếu IoC** đi cùng đường quét với luật lọc. [`Indicators`](../../internal/detectionengine/ledger/iocmatch.go) chọn giá trị cần tìm, [`ScanIocs`](../../internal/eventread/ioc.go) lọc theo `ioc_keys` rồi so lại giá trị đầy đủ. Phần 7 ngày đã qua được đọc thành việc đối chiếu lùi, không chặn lát mới.
5. Cảnh báo gộp theo (IoC, Máy, ngày phát hiện). Mã băm mức Cao, IP mức Trung bình, cột `severity` ghi đè được. Một IoC quá ồn chỉ bị hạ trần của riêng nó; kết quả đầu của mỗi cảnh báo không bị trần ngày nào bỏ ([06.17 mục 5.4](../06-thiet-ke-chi-tiet/17-ioc.md)).
6. Từ chi tiết cảnh báo, **Mở IoC** đi tới dòng của giá trị đó; thu hồi hoặc loại trừ ([`RevokeIoc`, `AddIocExclusion`](../../internal/detectionengine/ledger/ioc.go)) làm lượt quét sau không báo giá trị ấy nữa. Cảnh báo đã tạo giữ nguyên.

### 4.3. Bản ghi kiểm toán về một chỗ

![Luồng kiểm toán: service nguồn ghi thay đổi, bản ghi và outbox trong một giao dịch; vòng gửi đưa lên topic audit; Identity & Access loại trùng theo ID và lưu vào kho chỉ cho thêm; Administrator lọc, xem, xuất CSV.](03-kiem-toan.svg)

Điểm cần để ý là trang **Kiểm toán** không bao giờ nói "không có" khi thật ra là "chưa tới": mỗi nguồn gửi một mốc đầy đủ 10 giây một lần, trang hiện mốc đó. Topic dừng thì thao tác vẫn thành công, bản ghi nằm trong outbox và tới sau.

## 5. Chạy thử và đối chiếu

### 5.1. Chạy tay trên lab mới

Cần `make`, Docker có Compose v2, `jq`, trình duyệt và hai cổng trống 8443, 443. Chạy từ gốc repo trong cùng cửa sổ Bash. Lệnh dưới dùng project riêng để không chạm vào volume của lab đang làm việc; mọi lab dùng chung dải mạng `ingress`, nên dừng lab khác trước. [Hướng dẫn lab](../../README.md)

```sh
export COMPOSE_PROJECT_NAME="edr-doc-phase3-$$"
make lab-up
scripts/compose.sh exec identity-access /app/edr-identity-access admin init --username admin
```

Lệnh cuối hỏi mật khẩu cho tài khoản `admin`: gõ tối thiểu 12 ký tự, chữ gõ không hiện ra. Dán riêng khối trên, nếu không dòng lệnh kế tiếp có thể bị nhận làm mật khẩu. Sau đó tạo nhóm và token:

```sh
scripts/compose.sh exec -T agent-management /app/edr-agent-management group create --name "Kế toán"
token=$(scripts/compose.sh exec -T agent-management /app/edr-agent-management token create --group "Kế toán" --max-uses 1)
```

Đăng ký KT-05, gửi kịch bản `certutil` và chạy tệp thử cho phần IoC:

```sh
scripts/compose.sh run --rm -e EDR_AGENT_SIM_ENROLL_TOKEN="$token" agent-sim enroll
scripts/compose.sh run --rm agent-sim certutil
scripts/compose.sh run --rm agent-sim run-file
```

Lệnh thứ hai in `acked=6 acked_seq=6`. Lệnh cuối in `sha256=<64 ký tự>`. Mở <https://localhost> (chứng chỉ lab tự ký nên trình duyệt cảnh báo), đăng nhập, vào **Cảnh báo**: sau vài giây có một cảnh báo của luật `certutil`, số lần 3. Giờ của cảnh báo này là 08:00 UTC ngày 01/12/2026, vì kịch bản `certutil` ghi giờ cố định. Mở nó, chuyển sang **Đang xử lý**, mở sự kiện gốc và cây tiến trình.

Nhập mã băm vừa in. Tạo tệp CSV hai dòng; ở trang **IoC**, gõ tên danh sách mới, chọn tệp, bấm **Kiểm tệp** rồi **Nhập**:

```sh
printf 'type,value,severity\nsha256,%s,high\n' '<64 ký tự ở trên>' > /tmp/ioc.csv
```

Sau vài giây trang **Cảnh báo** có cảnh báo IoC cho lần chạy tệp đã xảy ra trước khi nhập. Chạy lại `agent-sim run-file` thì số lần của cảnh báo đó tăng; nếu cảnh báo vừa gửi chưa quá 5 phút thì số mới hiện khi hết cooldown. Khi học xong, kiểm `echo "$COMPOSE_PROJECT_NAME"` vẫn in tên project tạm, rồi chạy `make lab-clean` và `unset COMPOSE_PROJECT_NAME token`.

### 5.2. Bộ kiểm thử có thể chạy lại

Cần Go theo [go.mod](../../go.mod), Node 24 và npm cho Console, Docker cho kiểm thử tích hợp và lab. Chỉ một lab chạy được tại một thời điểm.

| Lệnh | Kiểm điều gì ở Phase 3 | Kết quả mong đợi |
| --- | --- | --- |
| `make test` | Unit, hợp đồng và tích hợp, gồm các tệp ở mục 3.8 | Mọi gói `ok`. |
| `make lab-smoke` | Cả lab: `certutil` thành đúng một cảnh báo, gửi lại và dừng Detection engine không đổi số lần; phát hiện của Agent; kiểm toán gom; xuất tệp; IoC cho sự kiện cũ và mới | Mọi kiểm in ✔. Ghi dữ liệu thử vào project đang chọn. |
| `make lab-console` | Playwright trên image API Gateway thật, gồm tám ca Phase 3 trong [`phase3.spec.ts`](../../web/console/tests/phase3.spec.ts) | Cảnh báo, luật, kiểm toán, tra cứu và IoC đạt, gồm Read-only và nhập IoC bằng bàn phím. |
| `make lab-upgrade` | Nâng cấp từ Phase 0, Phase 1, cuối Đợt 3, Đợt 4 và [Đợt 5](../../scripts/lab-upgrade-phase3-dot5.sh) lên bản hiện tại, kèm đường lùi của Đợt 6 | Luật đang chạy không có khoảng trống mới; lùi Detection engine thì luật của SOC vẫn chạy. |
| `make check` | Toàn bộ CI | Chạy theo thứ tự của đích `check` trong Makefile. |

**Giới hạn của bằng chứng.** Lab dùng Agent giả lập; chưa có EDR Agent Windows thật. Thử tải phát hiện ([ticket 20](../../.scratch/phase-3-phat-hien/issues/20-thu-tai-phat-hien.md)) làm ở Đợt 3, trước khi có tra cứu nâng cao và IoC, nên chưa đo tác động của đối chiếu lùi trên kho 7 ngày đầy. Kết quả từng lượt chạy nghiệm thu nằm trong Comments của [ticket 28](../../.scratch/phase-3-phat-hien/issues/28-nghiem-thu-dot-4.md), [ticket 37](../../.scratch/phase-3-phat-hien/issues/37-nghiem-thu-dot-5.md) và [ticket 44](../../.scratch/phase-3-phat-hien/issues/44-nghiem-thu-dot-6.md).

## 6. Phần nào chuyển sang phase sau?

- Lệnh xuống Máy (quét, khôi phục tệp cách ly) thuộc Phase 4. Cảnh báo hiện chỉ để xem và đổi trạng thái. Cô lập máy và diệt tiến trình nằm ngoài phạm vi ([04.3 mục 1.3](../03-kien-truc-backend.md#13-ngoài-phạm-vi)).
- Kéo IoC từ TIP/TAXII, nhập STIX, gửi email và đẩy sang SIEM thuộc Phase 5; lúc đó mới có Integration Service.
- Luật SQL và gói luật có ký thuộc Phase 6. Lược đồ đã có chỗ cho nguồn "gói có ký" nhưng chưa dùng.
- Chưa có: luật chuỗi nhiều sự kiện, ngưỡng đếm trên 500, gán người cho cảnh báo, ghi chú, gộp vụ việc, sự kiện registry, kiểm OCSF JSON Schema trong CI.
- Kiểm toán chưa xoá theo hạn 365 ngày (06.23 việc mở 4).
- Một số điểm triển khai theo đề xuất của người viết, chưa chốt: kết quả đầu của mỗi cảnh báo không bị trần ngày nào bỏ (06.17 việc mở 3); cách đọc gọn chọn theo cặp, dọn dòng đếm ngày của từng IoC, "khớp gần nhất" là giờ sự kiện, và gộp tên các danh sách trên cảnh báo. Xem [06.17 mục 14](../06-thiet-ke-chi-tiet/17-ioc.md) và Comments của [ticket 39](../../.scratch/phase-3-phat-hien/issues/39-thu-hoi-loai-tru-ioc.md), [ticket 41](../../.scratch/phase-3-phat-hien/issues/41-ioc-on-khong-lam-im-ioc-khac.md), [ticket 43](../../.scratch/phase-3-phat-hien/issues/43-di-lai-giua-canh-bao-va-ioc.md).

## 7. Tự kiểm tra

Trả lời được mà không mở lại tài liệu thì đã nắm phase này.

1. Vì sao Detection engine quét theo giờ ghi kho mà không theo giờ phát sinh? Máy mất mạng một ngày rồi gửi bù thì sao?
2. Detection engine chết sau khi đọc lát nhưng trước khi `Commit`. Lượt sau xảy ra gì? Chết sau `Commit` nhưng trước khi gửi outbox thì sao?
3. Cùng một bản tin `alert` tới Alert Management hai lần. Cái gì ngăn số lần tăng?
4. PostgreSQL của Alert Management được khôi phục về bản sao hôm qua. Cảnh báo tạo sáng nay đi đâu?
5. Kho ClickHouse dừng 10 phút thì có khoảng trống phát hiện không? Một câu luật hỏng thì sao?
6. Vì sao một cảnh báo đã đóng không tự mở lại, và SOC biết việc đó còn tiếp diễn bằng gì?
7. Một IoC là IP của máy chủ DNS nội bộ khớp một triệu lần. Các IoC khác có bị im không, và SOC làm gì để hết ồn?
8. Trang **Kiểm toán** không thấy thao tác vừa làm. Kiểm hai chỗ nào trước khi kết luận là mất?
