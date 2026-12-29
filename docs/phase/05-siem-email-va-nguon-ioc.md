# Phase 5 — SIEM, email và nguồn IoC

## 1. Phase này đóng vai trò gì?

Sau [Phase 3](03-phat-hien-canh-bao-va-dieu-tra.md), EDR Server phát hiện tấn công trên KT-05 trong vài giây, nhưng chỉ người đang mở Web Console mới biết. Cảnh báo không vào SIEM của tổ chức, ban đêm không ai được báo, và IoC mới phải có người tải tệp về nhập. Phase 5 nối EDR với ba hệ thống bên ngoài.

| Đợt | Người dùng làm được gì | Đi qua |
| --- | --- | --- |
| 1 | Thấy mỗi cảnh báo thành một dòng CEF ở SIEM, gửi lại được khi SIEM thiếu | Topic `alert`, syslog TLS, trang **Tích hợp** |
| 2 | Nhận email về cảnh báo theo quy tắc: mức Nghiêm trọng ngay, mức khác gom lại | Alert Management, SMTP, trang **Quy tắc email** và **Lịch sử email** |
| 3 | IoC từ nguồn TAXII tự về mỗi giờ; nhập được tệp STIX bằng tay | Integration Service, Detection engine, trang **Tích hợp** và **IoC** |

Phase thêm đúng một container là **Integration Service**: nơi duy nhất trong EDR gọi ra hệ thống của người khác. Bốn điều khó, và câu trả lời lặp lại nhiều lần trong mã:

| Điều khó | Câu trả lời |
| --- | --- |
| Syslog không có xác nhận: ghi được vào kết nối chưa nghĩa là SIEM đã đọc | Chỉ coi là xong sau khi **đóng sạch**; đứt trước đó thì gửi lại, dòng trùng mang đúng ID cũ |
| Máy chủ thư nhận thư rồi mất trả lời | Ghi "chưa rõ" trước khi gửi dấu chấm cuối; gửi lại và ghi là có thể trùng, tối đa ba bản |
| Nguồn IoC trả về sai làm tắt việc phát hiện | Đọc trọn rồi mới thay; mất quá nửa thì giữ danh sách cũ và hỏi người |
| Server bị người ngoài dẫn đi gọi chính nó | Kiểm địa chỉ IP thật ngay lúc nối: chặn loopback, link-local và mạng của EDR |

Khi đọc mã, ghi lại năm thứ. **Bản tin cảnh báo** là một bản ghi trên topic `alert`; một cảnh báo có nhiều bản tin, mỗi bản thành một dòng ở SIEM. **Đóng sạch** là đóng kết nối TLS rồi chờ máy chủ đóng phía của nó. **Cặp** (quy tắc, địa chỉ) là đơn vị gửi thư, nên một hộp thư đầy không chặn người khác. **Bản chép** là các đối tượng STIX đã đọc của một nguồn, còn **danh sách của nguồn** là thứ Detection engine đang đối chiếu. **Bản kéo chờ xác nhận** là lần kéo sẽ làm mất quá nửa danh sách. [Thuật ngữ EDR Server](../../GLOSSARY.md)

Phạm vi là việc 5.1–5.5 và Q1–Q40 của [kế hoạch](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-5), thống nhất ngày 27/12/2026. Thiết kế nguồn: [06.22](../06-thiet-ke-chi-tiet/22-integration-service.md) cho Integration Service (SIEM, email, nguồn IoC); [06.19](../06-thiet-ke-chi-tiet/19-alert-management.md) mục 16–29 cho quy tắc email; [06.17](../06-thiet-ke-chi-tiet/17-ioc.md) mục 16–32 cho tệp STIX và danh sách của nguồn; [ADR 0017](../adr/0017-gui-siem-bang-go-trong-integration-service.md) cho việc gửi SIEM. [Spec Phase 5](../../.scratch/phase-5-siem-email-tip/spec.md)

**Nếu chỉ có 20 phút**, xem sơ đồ ở mục 2 và 4.1, rồi mở bốn hàm theo thứ tự: [`Loop.step`](../../internal/integrationservice/siem/loop.go), [`EmailSender.deliver`](../../internal/integrationservice/email_sender.go), [`planSourceApply`](../../internal/detectionengine/ledger/iocplan.go), [`Dialer.connect`](../../internal/integrationservice/outbound/outbound.go). Bảng dưới theo một cảnh báo mức Trung bình của KT-05 cho tới khi nó thành Nghiêm trọng.

| Mốc quan sát | Alert Management | Integration Service | SIEM | Hộp thư |
| --- | --- | --- | --- | --- |
| Bản tin đầu lên topic | Cảnh báo **Mới**, một dòng khớp quy tắc nhóm | Luồng SIEM đọc được, luồng email nhận một mục chờ | Một dòng `externalId` của bản tin | Chưa có gì: đang gom 5 phút |
| Phát hiện thêm 5 lần | Số lần tăng, không khớp thêm | Mục đang chờ không đổi | Dòng thứ hai, cùng `AlertID`, `cnt=5` | Chưa có gì |
| Tăng lên Nghiêm trọng | Quy tắc mức Nghiêm trọng khớp lần đầu; dòng cũ đánh dấu tăng mức | Gửi ngay, không đợi hết cửa sổ | Thêm một dòng | Thư tới trong vài giây |
| SIEM ngừng | Không đổi | **Đang nối lại**, số bản tin chờ tăng; quá 15 phút ra cảnh báo hệ thống | Không nhận | Thư vẫn đi |
| SIEM chạy lại | Không đổi | Gửi lại phần chưa được đóng sạch rồi phần chờ | Đủ mọi dòng, có thể trùng ID | Không gửi lại thư |

## 2. Những thành phần tham gia

![Kiến trúc Phase 5: API Gateway gọi Alert Management cho quy tắc email và Integration Service cho cấu hình; cả Alert Management và Integration Service đọc topic alert; Integration Service gửi CEF tới SIEM, thư tới máy chủ thư, kéo IoC từ server TAXII rồi giao danh sách cho Detection engine.](05-kien-truc.svg)

| Thành phần | Thêm gì ở Phase 5 | Giữ trạng thái gì |
| --- | --- | --- |
| Integration Service (mới) | Gửi SIEM, gửi email, kéo nguồn IoC; database, role, chứng chỉ mTLS và tài khoản bus riêng | Cấu hình ba loại kết nối, bí mật đã mã hoá, vị trí đọc, hàng chờ và lịch sử thư 30 ngày, bản chép của nguồn ([migration](../../internal/integrationservice/migrations)) |
| Alert Management | Quy tắc email, xét trong giao dịch nhận bản tin; vòng giao; bản chép cây nhóm lấy từ Agent Management | Quy tắc, dòng khớp, cây nhóm ([`00006`](../../internal/alertmanagement/migrations/00006_quy_tac_email.sql)) |
| Detection engine | Đọc tệp STIX; nhận trọn danh sách của một nguồn; trí nhớ thu hồi theo phiên bản | Mọi danh sách IoC ([`00007`](../../internal/detectionengine/migrations/00007_ioc_nguon.sql)) |
| API Gateway, Identity & Access | Tuyến và quyền mới, kiểm toán | Không |
| Redpanda | Không topic mới: Integration Service đọc `alert` và ghi cảnh báo hệ thống lên đó | Bản tin 7 ngày, là giới hạn gửi bù của SIEM |
| Lab | `siem-receiver` (Filebeat), `mail-receiver` (Mailpit), `taxii-server` | Chỉ để nghiệm thu, không phải thành phần của EDR |

Ba luồng ra ngoài chạy độc lập trong một tiến trình: SIEM treo không giữ email, máy chủ thư chậm không giữ việc kéo IoC. **Detection engine vẫn giữ mọi danh sách IoC**; Integration Service không đối chiếu gì. **Integration Service giữ mật khẩu SMTP, Alert Management giữ quy tắc**, nên bên quyết định ai được báo không chạm tới bí mật.

### 2.1. Hai mươi bảy ticket

| Đợt | Ticket |
| --- | --- |
| 1 | [01 · LLD Integration Service và SIEM](../../.scratch/phase-5-siem-email-tip/issues/01-lld-integration-service-va-siem.md), [02 · Dòng CEF có tên Máy và giá trị IoC](../../.scratch/phase-5-siem-email-tip/issues/02-dong-cef-co-ten-may-va-gia-tri-ioc.md), [03 · Trang Tích hợp](../../.scratch/phase-5-siem-email-tip/issues/03-trang-tich-hop.md), [04 · Khai SIEM và gửi bản thử](../../.scratch/phase-5-siem-email-tip/issues/04-khai-siem-va-gui-ban-thu.md), [05 · Từ chối kết nối sai chứng chỉ hoặc vào EDR](../../.scratch/phase-5-siem-email-tip/issues/05-tu-choi-ket-noi-sai-chung-chi-hoac-vao-edr.md), [06 · Cảnh báo hiện ở SIEM](../../.scratch/phase-5-siem-email-tip/issues/06-canh-bao-hien-o-siem.md), [07 · SIEM hỏng rồi chạy lại không sót](../../.scratch/phase-5-siem-email-tip/issues/07-siem-hong-roi-chay-lai-khong-sot.md), [08 · Tắt, bật lại và gửi lại khoảng giờ](../../.scratch/phase-5-siem-email-tip/issues/08-tat-bat-lai-va-gui-lai-khoang-gio.md), [09 · Biết SIEM đang hỏng](../../.scratch/phase-5-siem-email-tip/issues/09-biet-siem-dang-hong.md), [10 · Nghiệm thu Đợt 1](../../.scratch/phase-5-siem-email-tip/issues/10-nghiem-thu-dot-1.md) |
| 2 | [11 · LLD email](../../.scratch/phase-5-siem-email-tip/issues/11-lld-email.md), [12 · Khai máy chủ email và gửi thử](../../.scratch/phase-5-siem-email-tip/issues/12-khai-may-chu-email-va-gui-thu.md), [13 · Email ngay khi Nghiêm trọng](../../.scratch/phase-5-siem-email-tip/issues/13-email-ngay-khi-nghiem-trong.md), [14 · Quy tắc theo nhóm và nguồn](../../.scratch/phase-5-siem-email-tip/issues/14-quy-tac-theo-nhom-va-nguon.md), [15 · Gom email](../../.scratch/phase-5-siem-email-tip/issues/15-gom-email.md), [16 · Máy chủ email hỏng không sót](../../.scratch/phase-5-siem-email-tip/issues/16-may-chu-email-hong-khong-sot.md), [17 · Lịch sử gửi 30 ngày](../../.scratch/phase-5-siem-email-tip/issues/17-lich-su-gui-30-ngay.md), [18 · Nghiệm thu Đợt 2](../../.scratch/phase-5-siem-email-tip/issues/18-nghiem-thu-dot-2.md) |
| 3 | [19 · LLD nguồn IoC và tệp STIX](../../.scratch/phase-5-siem-email-tip/issues/19-lld-nguon-ioc-va-tep-stix.md), [20 · Nhập tệp STIX bằng tay](../../.scratch/phase-5-siem-email-tip/issues/20-nhap-tep-stix-bang-tay.md), [21 · Khai nguồn TAXII và kéo thử](../../.scratch/phase-5-siem-email-tip/issues/21-khai-nguon-taxii-va-keo-thu.md), [22 · Bật nguồn, IoC tự về mỗi giờ](../../.scratch/phase-5-siem-email-tip/issues/22-bat-nguon-ioc-tu-ve-moi-gio.md), [23 · Kéo đêm và bản kéo chờ xác nhận](../../.scratch/phase-5-siem-email-tip/issues/23-keo-dem-va-ban-keo-cho-xac-nhan.md), [24 · IoC đã thu hồi không tự sống lại](../../.scratch/phase-5-siem-email-tip/issues/24-ioc-da-thu-hoi-khong-tu-song-lai.md), [25 · Nguồn lớn không chiếm hết chỗ](../../.scratch/phase-5-siem-email-tip/issues/25-nguon-lon-khong-chiem-het-cho.md), [26 · Tắt, xoá nguồn và biết nguồn hỏng](../../.scratch/phase-5-siem-email-tip/issues/26-tat-xoa-nguon-va-biet-nguon-hong.md), [27 · Nghiệm thu Đợt 3 và đóng Phase 5](../../.scratch/phase-5-siem-email-tip/issues/27-nghiem-thu-dot-3-va-dong-phase-5.md) |

## 3. Thứ tự đọc từng tệp

Mở mã theo số thứ tự. Ở mỗi ranh giới, hỏi ba câu: ai giữ trạng thái, ghi gì trong cùng một giao dịch, và làm lại lần hai thì kết quả có khác không. Nếu đang tìm nguyên nhân của một hiện tượng, bắt đầu từ bảng dưới.

| Hiện tượng | Bắt đầu ở bước | Điều cần tìm |
| --- | --- | --- |
| Trang Tích hợp báo SIEM **Đang nối lại** mãi | 10–12 | Mã lỗi: chứng chỉ, địa chỉ bị chặn, hay `PEER_NOT_CLOSING` (SIEM không đóng kết nối khi được yêu cầu) |
| SIEM thiếu một khoảng giờ | 13–14 | Có khoảng **Chưa gửi** không (tắt), khoảng **mất** không (topic quá 7 ngày) |
| Không nhận được thư | 18–24 | **Lịch sử email**: quá cũ, đã đóng, hết hạn, không gửi được; hay quy tắc chưa khớp nhóm |
| Nhận thư hai lần | 22 | Lịch sử ghi "có thể trùng": kết nối đứt sau dấu chấm cuối |
| IoC của nguồn không về | 29–31 | Tình trạng nguồn: mã lỗi, giờ kéo được gần nhất, số bỏ qua theo lý do |
| IoC đã thu hồi xuất hiện lại | 33 | Nguồn đã phát hành phiên bản `modified` mới hơn lúc thu hồi |
| Vừa khôi phục database, IoC của nguồn thiếu | 37 | Khôi phục theo thứ tự nào; chu kỳ kéo kế đã chạy chưa |

### 3.1. Phạm vi, thiết kế và hợp đồng

1. [Kế hoạch Phase 5](../04-ke-hoach-trien-khai-backend-va-console.md#phase-5--siem-sẵn-có-email-và-tip) đọc bảng Q1–Q40 và bảng ba đợt.
2. [Spec Phase 5](../../.scratch/phase-5-siem-email-tip/spec.md) đọc Implementation Decisions, bảng Ca bắt buộc và Out of Scope.
3. [04.3 mục 9.10, 9.11, 9.12, 11.7](../03-kien-truc-backend.md) đọc từng dòng `Hiện trạng` và các bước.
4. [06.22](../06-thiet-ke-chi-tiet/22-integration-service.md) mục 2, 6, 22 và 34, 38–39: ba ví dụ xuyên suốt và ba bảng trạng thái.
5. [`integration_service.proto`](../../proto/edr/internal/integrationservice/v1/integration_service.proto), [`email.proto`](../../proto/edr/internal/integrationservice/v1/email.proto), [`ioc_source.proto`](../../proto/edr/internal/integrationservice/v1/ioc_source.proto) đọc các thông điệp trả về: không trường nào mang bí mật.

### 3.2. Đợt 1: kết nối ra ngoài và SIEM

6. [`outbound.go`](../../internal/integrationservice/outbound/outbound.go) đọc `Dial`, `connect`, `check`; [`edr.go`](../../internal/integrationservice/outbound/edr.go) đọc `Prepare`, `detect`: danh sách địa chỉ của chính EDR được hỏi lại lúc nối, nên tên miền đổi địa chỉ sau khi lưu cũng không lọt.
7. [`secretbox.go`](../../internal/platform/secretbox/secretbox.go) đọc `Seal`, `Open`: bản mã gắn với đúng chỗ dùng, chép sang dòng khác thì không mở được.
8. [`cef.go`](../../internal/contract/alertcontract/cef.go) đọc `BuildCEF`: một hàm cho cả dòng gửi SIEM lẫn tệp xuất, có trần độ dài và thứ tự bỏ trường.
9. [Migration 00001](../../internal/integrationservice/migrations/00001_tich_hop.sql) đọc bảng cấu hình, `siem_position`, `siem_sent`.
10. [`loop.go`](../../internal/integrationservice/siem/loop.go) đọc `Run`, `step`, `connect`, `send`, `sendPartition`: một bản gửi, giữ khoá trên PostgreSQL.
11. Cũng ở `loop.go`, đọc `rotationDue`, `lost`, `forget`, `recheck`; [`send.go`](../../internal/integrationservice/siem/send.go) đọc `closeClean`; [`rhythm.go`](../../internal/integrationservice/siem/rhythm.go) đọc nhịp đóng sạch tự chỉnh.
12. [`watch.go`](../../internal/integrationservice/siem/watch.go) đọc `judge`, `tick`, `stalled`; [`publish.go`](../../internal/integrationservice/siem/publish.go) đọc `publishAlerts`: cảnh báo "không gửi được" đi qua outbox.
13. [`resend.go`](../../internal/integrationservice/siem/resend.go) đọc `runResends`, `resendStart`: gửi lại chạy kết nối riêng.
14. [`send.go`](../../internal/integrationservice/siem/send.go) đọc `SendTest` cho bản thử `EDR-TEST-…`. Console: [`contracts.ts`](../../web/console/src/integrations/contracts.ts) (câu chữ của từng tình trạng), [`siem-settings.tsx`](../../web/console/src/integrations/siem-settings.tsx), [`siem-resend.tsx`](../../web/console/src/integrations/siem-resend.tsx).

### 3.3. Đợt 2: email

15. [Migration 00006 của Alert Management](../../internal/alertmanagement/migrations/00006_quy_tac_email.sql) đọc quy tắc và dòng khớp; [`email_rules.go`](../../internal/alertmanagement/email_rules.go) đọc `CreateEmailRule`, `UpdateEmailRule`.
16. [`email_intake.go`](../../internal/alertmanagement/email_intake.go) đọc `emailStep`, `evaluate`, `insertMatches`: xét quy tắc trong chính giao dịch nhận bản tin, sau một `SAVEPOINT`, nên quy tắc lỗi không làm mất cảnh báo.
17. [`group_sync.go`](../../internal/alertmanagement/group_sync.go) đọc `SyncGroups`; [`email_recheck.go`](../../internal/alertmanagement/email_recheck.go) đọc `RecheckEmail`: chưa biết cây nhóm lúc nhận thì xét lại sau.
18. [`email_delivery.go`](../../internal/alertmanagement/email_delivery.go) đọc `Run`, `cycle`, `sendRules`, `deliverMatches`, `reconcile`, `expire`.
19. [Migration 00002 của Integration Service](../../internal/integrationservice/migrations/00002_email.sql) đọc mục, cặp và lịch sử; [`store_email_intake.go`](../../internal/integrationservice/store_email_intake.go) đọc `IntakeEmail`: nhận lại cùng cảnh báo thì không thêm mục.
20. [`store_email_queue.go`](../../internal/integrationservice/store_email_queue.go) đọc `claim`, `markCommitting`, `finish`, `recoverPair`, `sweep`.
21. [`email_sender.go`](../../internal/integrationservice/email_sender.go) đọc `Run`, `work`, `attempt`, `deliver`.
22. Cũng ở đó, đọc `record`, `classify`, `retryDelay`; [`session.go`](../../internal/integrationservice/email/session.go) đọc `Send` và các hàm phân loại câu trả lời SMTP.
23. [`message.go`](../../internal/integrationservice/email/message.go) và [`content.go`](../../internal/integrationservice/email/content.go): thư chỉ có chữ thường, ghi tên luật chứ không ghi tiêu đề cảnh báo, vì tiêu đề của cảnh báo IoC chứa IP hay mã băm.
24. [`email_health.go`](../../internal/integrationservice/email_health.go) đọc `check`, `watch`, `probe`. Console: [`rule-dialog.tsx`](../../web/console/src/email-rules/rule-dialog.tsx), [`smtp-settings.tsx`](../../web/console/src/integrations/smtp-settings.tsx).

### 3.4. Đợt 3: tệp STIX và nguồn IoC

25. [`pattern.go`](../../internal/iocread/pattern.go) đọc `parsePattern`: chỉ nhận phép so bằng và "hoặc", cùng khuôn hai vế mà MISP ghi một IP (`foldMISPAddresses`); [`object.go`](../../internal/iocread/object.go) đọc `Read`, `readIndicator`: mỗi giá trị bị bỏ có một lý do.
26. [`stixfile.go`](../../internal/detectionengine/stixfile.go) đọc `parseStixFile`: tệp nhập tay đi cùng đường với tệp CSV.
27. [Migration 00003 của Integration Service](../../internal/integrationservice/migrations/00003_nguon_ioc.sql) đọc cấu hình nguồn, trạng thái kéo và bản chép.
28. [`client.go`](../../internal/integrationservice/taxii/client.go) đọc `Read`, `readPages`, `get`, `checkCollection`: trần số trang, cỡ trang và thời gian đối với một server xấu.
29. [`ioc_source_pull.go`](../../internal/integrationservice/ioc_source_pull.go) đọc `TestIocSource`, `pullForTest`: kéo thử không ghi gì vào danh sách.
30. [`ioc_source_loop.go`](../../internal/integrationservice/ioc_source_loop.go) đọc `Run`, `startDue`, `PullOne`, `pull`, `run`, `read`, `deliver`, `Redeliver`.
31. [`ioc_source_loop_store.go`](../../internal/integrationservice/ioc_source_loop_store.go) đọc `claimIocSource`, `applyIocMirror`, `finishIocPull`, `failIocPull`, `claimIocRedelivery`; [`mirror.go`](../../internal/iocread/mirror.go) đọc `Objects`, `merge`.
32. [`server_iocsource.go`](../../internal/detectionengine/server_iocsource.go) đọc `ApplySourceIocList`; [`iocsource.go`](../../internal/detectionengine/ledger/iocsource.go) đọc `ApplySourceIocList`, `planFromStore`, `writeSourcePlan`.
33. [`iocplan.go`](../../internal/detectionengine/ledger/iocplan.go) đọc `planSourceApply`, `fill`, `sourceCap`, `forgottenRevocations`: hàm thuần quyết định thêm, gỡ, giữ; [`ioc.go`](../../internal/detectionengine/ledger/ioc.go) đọc `RevokeIoc`, `sourceScope`, `addRetro`.
34. [`ioc_source_held.go`](../../internal/integrationservice/ioc_source_held.go) đọc `Watch`; [`ioc_source_decide.go`](../../internal/integrationservice/ioc_source_decide.go) đọc `DecideIocPull`, `applyHeldPull`, `discardHeldPull`.
35. [`ioc_source_delete.go`](../../internal/integrationservice/ioc_source_delete.go) đọc `DeleteIocSource`, `RemoveDeleted`: ghi việc xoá trước, gỡ danh sách sau và gỡ lại tới khi xong; [`ioc_source_failing.go`](../../internal/integrationservice/ioc_source_failing.go) đọc `queueFailingSourceAlerts`.
36. Console: [`ioc-sources.tsx`](../../web/console/src/integrations/ioc-sources.tsx), [`import.tsx`](../../web/console/src/ioc/import.tsx).
37. [06.22 mục 44.3](../06-thiet-ke-chi-tiet/22-integration-service.md#443-khôi-phục-postgresql-điểm-g) và [`lab-restore.sh`](../../scripts/lab-restore.sh): thứ tự khôi phục ba database.

### 3.5. Bài kiểm thử

38. SIEM: [`delivery_test.go`](../../test/integration/integrationservice/delivery_test.go) giết bộ nhận và service giữa lúc gửi; [`address_test.go`](../../test/integration/integrationservice/address_test.go) kiểm chứng chỉ và địa chỉ bị chặn; [`resend_test.go`](../../test/integration/integrationservice/resend_test.go), [`gap_test.go`](../../test/integration/integrationservice/gap_test.go).
39. Email: [`email_send_test.go`](../../test/integration/integrationservice/email_send_test.go), [`email_failure_test.go`](../../test/integration/integrationservice/email_failure_test.go), [`email_process_test.go`](../../test/integration/integrationservice/email_process_test.go); phía quy tắc ở [`email_end_to_end_test.go`](../../test/integration/alertmanagement/email_end_to_end_test.go) và [`email_process_test.go`](../../test/integration/alertmanagement/email_process_test.go).
40. Nguồn IoC: [`ioc_loop_test.go`](../../test/integration/integrationservice/ioc_loop_test.go), [`ioc_held_test.go`](../../test/integration/integrationservice/ioc_held_test.go), [`ioc_large_source_test.go`](../../test/integration/integrationservice/ioc_large_source_test.go), [`ioc_process_test.go`](../../test/integration/integrationservice/ioc_process_test.go) giết service giữa lượt kéo, [`detection_ioc_test.go`](../../test/integration/detection_ioc_test.go).
41. [`phase5.spec.ts`](../../web/console/tests/phase5.spec.ts) là ba hành trình trên trình duyệt thật, mỗi loại kết nối một; [`lab-ioc.sh`](../../scripts/lab-ioc.sh) là kịch bản khôi phục và nguồn lớn.

## 4. Theo dấu kịch bản

### 4.1. Một cảnh báo tới SIEM

![Luồng gửi SIEM: bản tin lên topic alert; Integration Service đọc một lô, dựng dòng CEF, ghi lên kết nối, ghi vị trí, đóng sạch theo nhịp rồi mới coi các dòng là xong; đứt trước đó thì gửi lại.](05-gui-siem.svg)

| Bước | Lời gọi | Vào | Ra | Nhánh lỗi |
| --- | --- | --- | --- | --- |
| 1–2 | Detection engine → topic `alert` → [`Loop.read`](../../internal/integrationservice/siem/loop.go) | Bản tin | Lô tối đa 100 bản ghi | Bản ghi sai hợp đồng: ghi log, đếm, bỏ qua |
| 3–4 | [`BuildCEF`](../../internal/contract/alertcontract/cef.go), `sendPartition` | Bản tin đạt mức tối thiểu | Một dòng, đóng khung RFC 5425 | Ghi quá 30 giây: coi là đứt |
| 5 | Giao dịch ghi `siem_sent` và dời `siem_position` | Dải offset vừa ghi | Vị trí mới | Vị trí trong kho khác giá trị đang giữ (vừa khôi phục): bỏ phiên, đọc lại |
| 6–7 | [`closeClean`](../../internal/integrationservice/siem/send.go) theo nhịp 45 giây | Kết nối đang mở | EOF, FIN và mọi byte đã được ACK | Không thấy FIN sau 30 giây: `PEER_NOT_CLOSING`, giãn nhịp |
| 8 | Đánh dấu `confirmed` | Offset đã đóng sạch | Dòng được dọn sau 5 phút | — |
| 9 | Nối lại | `min(from_offset)` còn lại | Gửi lại từ lần đóng sạch gần nhất, tối thiểu 5 phút | Topic bị cắt hay tạo lại: ghi khoảng **mất**, ra cảnh báo |
| 10 | [`tick`](../../internal/integrationservice/siem/watch.go) | `down_since`, tuổi bản chờ cũ nhất | Cảnh báo sau 15 phút; mức Cao khi tồn quá 5 ngày | Ghi topic hỏng: outbox giữ tới khi được |

Phần khó là bước 8. Vì sao không coi là xong ngay khi `write` trả về? Byte lúc đó mới nằm trong bộ đệm của máy này; SIEM treo vẫn để hàng trăm KB đi vào đó mà không đọc. [06.22 mục 6.3](../06-thiet-ke-chi-tiet/22-integration-service.md#63-khi-nào-một-dòng-được-coi-là-xong) giải từng trường hợp.

### 4.2. Từ cảnh báo tới hộp thư

![Luồng email: Alert Management ghi cảnh báo và dòng khớp trong một giao dịch rồi giao cho Integration Service; Integration Service giành một cặp, dựng thư, ghi lượt là chưa rõ trước dấu chấm cuối rồi ghi đã gửi.](05-email.svg)

1. Alert Management nhận bản tin. [`emailStep`](../../internal/alertmanagement/email_intake.go) xét mọi quy tắc còn phải xét, ghi dòng khớp **cùng giao dịch** với cảnh báo. Cặp quy tắc và cảnh báo đã có email thì không xét nữa, nên số lần tăng không sinh thư.
2. [`Delivery.cycle`](../../internal/alertmanagement/email_delivery.go) gửi ảnh quy tắc rồi `DeliverEmailMatches`. Chỉ đánh dấu đã giao khi Integration Service trả thành công; mất câu trả lời thì giao lại và bên nhận bỏ qua cặp đã có.
3. Integration Service ghi một mục cho mỗi (quy tắc, địa chỉ, cảnh báo). Mức Nghiêm trọng đi ngay, tối đa 10 thư gửi ngay của mỗi quy tắc và người nhận trong 10 phút; phần sau gom. Mức khác chờ hết cửa sổ gom.
4. Một worker giành một cặp, lấy mọi mục đến hạn của nó và **dựng thư lúc gửi**, nên cảnh báo đã đóng trong lúc chờ không còn trong thư gom.
5. Trước dấu chấm cuối của `DATA`, lượt được ghi là "chưa rõ". Có trả lời 250 thì ghi đã gửi. Mất trả lời thì gửi lại và lịch sử ghi có thể trùng; ba lượt như vậy thì dừng.

Máy chủ thư ngừng thì mục dồn lại, chạy lại thì mỗi người nhận một thư gộp cho mỗi quy tắc. Mục chờ quá 24 giờ bị bỏ và có dòng trong lịch sử.

### 4.3. Một lượt kéo nguồn IoC

![Luồng kéo nguồn IoC: nguồn đến hạn thì Integration Service đọc từng trang, ghi bản chép rồi giao trọn danh sách cho Detection engine; Detection engine áp chốt mất quá nửa, trần và thu hồi trong một giao dịch, rồi đối chiếu lùi phần mới.](05-nguon-ioc.svg)

| Bước | Việc | Nhánh lỗi |
| --- | --- | --- |
| 1–2 | Administrator khai, kéo thử, bật; vòng kéo nhận việc khi đến hạn | Chưa kéo thử được bản cấu hình này thì chưa bật được |
| 3–4 | Đọc từng trang với `added_after` | Hỏng ở bất kỳ trang nào: không ghi gì, mốc đứng yên, thử lại giãn dần. Quá 100.000 đối tượng hay giá trị thì hỏng chứ không cắt |
| 5 | Ghi bản chép trong một giao dịch; kéo đêm xoá đối tượng không còn thấy | Đối tượng hỏng được giữ bản tốt cũ |
| 6 | Giao **trọn** nội dung, không giao phần thay đổi | Giao lại cùng nội dung không đổi gì |
| 7–8 | [`planSourceApply`](../../internal/detectionengine/ledger/iocplan.go) quyết định | Mất quá nửa: chỉ thêm, giữ phần cũ, trả `held`. Vượt trần 20.000 mỗi nguồn hay phần chia của 40.000: giữ giá trị mới nhất và báo số đã bỏ |
| 9 | Dời mốc, hẹn lượt kế | Giao hỏng thì mốc không dời |
| 10 | Đối chiếu lùi 7 ngày phần mới | Gộp nhiều lượt vào một việc đang chờ, để các nguồn không xếp chồng |

Kéo đêm làm mất quá nửa thì trang Tích hợp ghi số sẽ mất và hai nút. **Áp bản kéo** gỡ đúng số đã hiện, số đã đổi thì từ chối; **Bỏ** giữ danh sách cũ tới lần kéo toàn bộ kế.

### 4.4. Thu hồi một IoC của nguồn

Thu hồi ở dòng của danh sách nguồn chỉ tắt giá trị ở **danh sách đó**: nguồn báo nhầm không được làm mất giá trị SOC tự nhập. Detection engine nhớ phiên bản `modified` lúc thu hồi. Kéo đêm mang lại đúng phiên bản đó thì dòng vẫn thu hồi; nguồn phát hành phiên bản muộn hơn thì dòng có hiệu lực lại. Thu hồi ở danh sách nhập tay thì tắt ở mọi danh sách, như Phase 3.

### 4.5. Khôi phục database

| Database lùi | Điều xảy ra | Việc người vận hành làm |
| --- | --- | --- |
| Integration Service | SIEM nhận lại phần từ lúc sao lưu, trùng ID. Thư có thể đi lại nhưng cảnh báo quá 24 giờ thì không. Mốc kéo bị bỏ, mọi nguồn đang bật kéo lại toàn bộ | Kiểm trang Tích hợp: đích SIEM, máy chủ thư, nguồn nào đang bật |
| Alert Management | Đọc lại topic từ vị trí trong bản sao; bản tin quá 24 giờ không sinh email | Kiểm trang Quy tắc email |
| Detection engine | IoC của nguồn thiếu tới lượt giao lại hay lượt kéo kế; nguồn đã xoá được gỡ lại | Đợi một chu kỳ, hoặc khởi động lại Integration Service |
| Cả ba về cùng một lúc | Khôi phục Integration Service **sau cùng** | Làm trước thì lần giao đầu rơi vào Detection engine chưa lùi rồi bị bản sao xoá |

## 5. Chạy thử và đối chiếu

### 5.1. Chạy tay trên lab mới

Cần `make`, Docker có Compose v2, trình duyệt và hai cổng trống 8443, 443. Chạy từ gốc repo trong cùng cửa sổ Bash. Lệnh dưới dùng project riêng để không chạm vào volume của lab đang làm việc; mọi lab dùng chung dải mạng `ingress`, nên dừng lab khác trước. [Hướng dẫn lab](../../README.md)

```sh
export COMPOSE_PROJECT_NAME="edr-doc-phase5-$$"
make lab-up
scripts/compose.sh exec identity-access /app/edr-identity-access admin init --username admin
```

Lệnh cuối hỏi mật khẩu cho tài khoản `admin`: gõ tối thiểu 12 ký tự. Dán riêng khối trên. Mở <https://localhost> (chứng chỉ lab tự ký), đăng nhập, vào trang **Tích hợp**. Ba hệ thống giả đã chạy sẵn, chứng chỉ và tài khoản của chúng nằm trong `deploy/compose/`:

| Kết nối | Khai ở trang | Tệp cần dán |
| --- | --- | --- |
| SIEM | Máy chủ `siem.lab`, cổng 6514, dùng CA nội bộ, có chứng chỉ phía EDR | CA `receiver-tls/ca.crt`, chứng chỉ `receiver-tls/edr-client.crt`, khoá `receiver-tls/edr-client.key` |
| Máy chủ thư | Máy chủ `mail.lab`, cổng 587, STARTTLS, người gửi `edr-server@example.test` | CA `mail-tls/ca.crt`; tài khoản và mật khẩu ở `mail-tls/auth`, dạng `tài-khoản:mật-khẩu` |
| Nguồn IoC | URL `https://taxii.lab/api/collections/91a7b528-80eb-42ed-a74d-c6fbd5a26116/`, đăng nhập bằng tài khoản và mật khẩu bạn chọn | CA `taxii-tls/ca.crt` |

Làm lần lượt:

1. Lưu SIEM, bấm **Gửi bản thử**, chép mã `EDR-TEST-…`, rồi **Bật**. Xem dòng SIEM đã đọc:

```sh
scripts/compose.sh exec -T siem-receiver bash -c 'cat /usr/share/filebeat/data/siem/events*'
```

2. Lưu máy chủ thư, gửi thử tới `truc@example.test`, bật. Vào **Quy tắc email**, tạo một quy tắc "Mọi nhóm", mức Trung bình.
3. Tạo một cảnh báo: đăng ký KT-05 rồi cho nó chạy `certutil`, như [kịch bản Phase 3](03-phat-hien-canh-bao-va-dieu-tra.md). Khi cảnh báo đã hiện ở Console, SIEM có một dòng sau vài giây; thư tới sau cửa sổ gom (mặc định 5 phút). Xem hộp thư giả:

```sh
token=$(scripts/compose.sh exec -T agent-management /app/edr-agent-management token create --max-uses 1)
scripts/compose.sh run --rm -e EDR_AGENT_SIM_ENROLL_TOKEN="$token" agent-sim enroll
scripts/compose.sh run --rm agent-sim certutil
scripts/compose.sh exec -T mail-receiver wget -qO- 'http://127.0.0.1:8025/api/v1/messages'
```

4. Đặt nội dung cho server TAXII giả, dùng đúng tài khoản vừa chọn. Sau đó khai nguồn, **Kéo thử**, **Bật**:

```sh
now=$(date -u +%Y-%m-%dT%H:%M:%SZ)
scripts/compose.sh exec -T taxii-server /app/edr-taxii-sim set <<JSON
{"username":"edr","password":"mat-khau-lab","objects":[{"type":"indicator","spec_version":"2.1",
"id":"indicator--00000000-0000-4000-8000-000000000001","created":"$now","modified":"$now","valid_from":"$now",
"pattern_type":"stix","pattern":"[ipv4-addr:value = '203.0.113.9']","name":"IP điều khiển"}]}
JSON
```

5. Trang **IoC** có danh sách mang tên nguồn. Tắt `siem-receiver` (`scripts/compose.sh stop siem-receiver`) rồi gây thêm cảnh báo: trang Tích hợp chuyển sang **Đang nối lại** và đếm bản tin chờ; bật lại (`scripts/compose.sh start siem-receiver`) thì phần chờ tự tới.

Khi học xong, kiểm `echo "$COMPOSE_PROJECT_NAME"` vẫn in tên project tạm, rồi chạy `make lab-clean` và `unset COMPOSE_PROJECT_NAME token now`.

### 5.2. Bộ kiểm thử có thể chạy lại

Cần Go theo [go.mod](../../go.mod), Node 24 và npm cho Console, Docker cho kiểm thử tích hợp và lab. Chỉ một lab chạy được tại một thời điểm.

| Lệnh | Kiểm điều gì ở Phase 5 | Kết quả mong đợi |
| --- | --- | --- |
| `make test` | Unit, hợp đồng và tích hợp, gồm các tệp ở mục 3.5 | Mọi gói `ok` |
| `make lab-smoke` | Một ca đầu cuối cho mỗi loại kết nối, khôi phục database Integration Service, tìm bí mật trong log, bus, database | Mọi kiểm in ✔. Ghi dữ liệu thử vào project đang chọn |
| `make lab-siem` | Độ trễ tới SIEM; SIEM hỏng với 10.000 cảnh báo tồn; giết bộ nhận và Integration Service | Không sót dòng nào |
| `make lab-ioc` | Nguồn 20.000 IoC, bản kéo chờ xác nhận, khôi phục database, tắt và xoá nguồn, nguồn 37.000 IoC cạnh 9.000 IoC nhập tay | Mọi kiểm in ✔, kèm các dòng `đo:` |
| `make lab-console` | Playwright trên image thật, gồm ba ca Phase 5 | Đủ ba vai trò, gồm lời gọi ngoài quyền bị từ chối và ghi kiểm toán |
| `make lab-upgrade` | Nâng từ cuối [Phase 4](../../scripts/lab-upgrade-phase5-dot1.sh), [Đợt 1](../../scripts/lab-upgrade-phase5-dot2.sh), [Đợt 2](../../scripts/lab-upgrade-phase5-dot3.sh) lên bản hiện tại, kèm đường lùi | Mọi tích hợp tắt; luật, cảnh báo và danh sách IoC cũ vẫn chạy |
| `make check` | Toàn bộ CI | Chạy theo thứ tự của đích `check` trong Makefile |

### 5.3. Bằng chứng cho từng ca bắt buộc

Bảng theo đúng thứ tự "Ca bắt buộc" của spec. Tìm một hàm test bằng `grep -rn <tên hàm> test internal`; các tệp chính ở mục 3.5.

| Đợt | Ca | Bằng chứng |
| --- | --- | --- |
| 1 | Tên luật tiếng Việt, gạch đứng, xuống dòng; tới trong 5 giây | Bộ mẫu `ky-tu-dac-biet` ở `internal/contract/alertcontract/testdata/cef/`; ca SIEM của `phase5.spec.ts`; `make lab-siem` đo p95 |
| 1 | Giết bộ nhận rồi Integration Service giữa 10.000 bản tin | `TestNothingIsLostWhenTheReceiverAndThenTheServiceAreKilled`; `make lab-siem` |
| 1 | Bộ nhận ngừng đọc rồi đứt | `TestLinesBufferedForASIEMThatStoppedReadingAreSentAgain` |
| 1 | Tồn 10.000 bản tin | `TestABacklogOfTenThousandClearsWithinFiveMinutes`; cảnh báo sau 15 phút ở `alert_test.go` |
| 1–3 | CA sai, tên máy sai, chứng chỉ hết hạn | `TestSendTestNamesEachCertificateProblem`, `TestSmtpTestMailReportsWhy` (CA lạ), `TestSmtpTestMailNamesExpiredAndMisnamedCertificates`, `TestIOCSourceCertificateProblems` |
| 1 | Địa chỉ vào chính EDR, tên miền đổi sau khi lưu | `TestSendTestRechecksTheNameAfterItWasSaved`, `TestTheSenderRefusesANameThatMovedToABlockedAddressAfterItWasSaved`, `TestRunningServiceRefusesItsOwnServer`, `TestIOCSourceBlockedAddress` |
| 1 | Gửi lại khoảng giờ khi cảnh báo mới vẫn tới | `TestNewAlertsAreNotSlowerWhileAResendRuns` |
| 1 | Tắt một giờ rồi bật lại | `TestMessagesPublishedWhileDisabledAreNotSentAndTheGapIsShown` |
| 2 | Cảnh báo Nghiêm trọng tới trong 60 giây | `make lab-smoke` đo p95 trên 50 thư |
| 2 | Trung bình ở Kho, lan sang Kế toán, tăng lên Cao | `TestMediumAlertSpreadingThenRaisedMailsEachRuleOnce` |
| 2 | 200 cảnh báo Nghiêm trọng trong một phút | `TestTwoHundredCriticalAlertsInAMinute` |
| 2 | Lỗi tạm, lỗi hẳn, đứt sau khi đã nhận thư | `TestRecipientRepliesDecidePermanentOrRetry`, `TestDeliveryUnknownStopsAfterThreeCopies` |
| 2 | SMTP hỏng 23 giờ và 25 giờ | `TestOutageThenOneMailAndExpiry` |
| 2 | Giết Alert Management rồi Integration Service | `TestKilledBetweenStepsLosesNothing`, `TestKilledSenderLosesNothing` |
| 2 | Khôi phục Alert Management về ba ngày trước | `TestRestoringAlertManagementThreeDaysBackMailsNothingOld` |
| 2 | Không IP, tài khoản, đường dẫn, mã băm trong thư | `TestMailHidesSensitiveNames`, `TestIoCAlertMailCarriesNoSensitiveValue` |
| 3 | Nguồn 20.000 IoC, sự kiện 6 ngày trước ra cảnh báo | `make lab-ioc`; `TestIocLoopTakesTwentyThousandIndicatorsInTime`, `TestSourceDeliveryIsSearchedSevenDaysBack` |
| 3 | Ngắt ở từng trang, giết giữa lần kéo | `TestIocLoopKeepsListAndMarkWhenAPageFails`, `TestKilledIocPullLosesNothing` |
| 3 | Thu hồi, kéo đêm, rồi phiên bản mới | `TestIocLoopDoesNotBringBackARevokedIndicator` |
| 3 | Nguồn rỗng và đúng một nửa | `TestPlanSourceApplyHalfGuard` (có ca nguồn rỗng), `TestIocLoopHoldsAPullThatLosesMoreThanHalf`, `TestIocLoopAppliesExactlyHalf` |
| 3 | Nguồn 37.000 IoC, danh sách tay 9.000 | `make lab-ioc` (ca 5); `TestSourceListsShareTheCaps`, `TestIocLoopCapsEverySourceAndFollowsANewCap` |
| 3 | Mẫu STIX không hỗ trợ bị bỏ đúng lý do | `internal/iocread` ([`object_test.go`](../../internal/iocread/object_test.go)), [`stixfile_test.go`](../../internal/detectionengine/stixfile_test.go), ca tệp STIX ở `phase5.spec.ts` |
| 1–3 | Gọi thẳng API ngoài quyền | Ba ca của `phase5.spec.ts`; `TestIOCSourceOnlyAdministratorAndAudited` |
| 1–3 | Tìm bí mật trong log, bus, kiểm toán, phản hồi API | `make lab-smoke` (mật khẩu máy chủ thư và nguồn IoC ở cả bốn nơi, khoá phía SIEM ở log và phản hồi); `TestPrivateKeyNeverLeaves`, `TestIOCSourceSecretNeverLeaves` |
| 3 | Nâng cấp lab cuối Phase 4 có dữ liệu | `make lab-upgrade`, script [`lab-upgrade-phase5-dot3.sh`](../../scripts/lab-upgrade-phase5-dot3.sh) |

**Giới hạn của bằng chứng.** SIEM, máy chủ thư và server TIP đều là bản giả lập của lab: định dạng CEF mới được Filebeat đọc, chưa được SIEM của tổ chức phân tích cú pháp; chưa thử giới hạn và xác thực của máy chủ thư thật; chưa thử server TAXII nào ngoài `taxii-server`. Số đo của từng lượt nghiệm thu nằm trong Comments của [ticket 10](../../.scratch/phase-5-siem-email-tip/issues/10-nghiem-thu-dot-1.md), [ticket 18](../../.scratch/phase-5-siem-email-tip/issues/18-nghiem-thu-dot-2.md) và [ticket 27](../../.scratch/phase-5-siem-email-tip/issues/27-nghiem-thu-dot-3-va-dong-phase-5.md).

## 6. Phần nào chuyển sang phase sau?

- **Kiểm với SIEM thật** (việc 5.3) chưa chứng minh được, chuyển sang việc 7.4; máy chủ thư và TIP thật cũng vậy.
- Cảnh báo về phiên bản Agent, tải gói và chữ ký mã độc đi cùng đường cảnh báo này: Phase 6.
- Nằm ngoài phạm vi: gửi telemetry hay trạng thái xử lý sang SIEM, LEEF, nhiều đích SIEM, OAuth2, proxy HTTP, kết nối không TLS, IoC là tên miền, URL hay dải IP, đẩy IoC xuống Agent.
- Địa chỉ email chưa gắn với tài khoản người dùng: người nhận được gõ trong quy tắc.

## 7. Tự kiểm tra

Trả lời được mà không mở lại tài liệu thì đã nắm phase này.

1. `write` của dòng CEF đã trả về thành công. Vì sao dòng đó chưa được coi là tới SIEM, và cái gì làm nó được coi là tới?
2. SIEM tắt tám ngày rồi chạy lại. Phần nào tự tới, phần nào mất, người dùng biết bằng cách nào?
3. Cảnh báo tăng từ 1 lên 500 lần. SIEM có mấy dòng, hộp thư có mấy thư?
4. Hộp thư của một người đầy. Vì sao người khác trong cùng quy tắc vẫn nhận ngay?
5. Máy chủ thư nhận `DATA` xong thì mạng đứt. Điều gì xảy ra, và lịch sử ghi gì?
6. Nguồn IoC lỗi trả về ba đối tượng lúc kéo đêm. Sự kiện khớp một IoC cũ có còn ra cảnh báo không?
7. SOC thu hồi một IP ở danh sách nguồn A, IP đó cũng nằm trong tệp nhập tay. Còn đối chiếu không?
8. Ai đó khai máy chủ SIEM là `evil.example`, tên này trỏ về `127.0.0.1` sau khi lưu. Chỗ nào chặn?
9. Vì sao khôi phục cả ba database thì Integration Service phải làm sau cùng?
