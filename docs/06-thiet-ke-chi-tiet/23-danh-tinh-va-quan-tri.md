# 06.23 · Danh tính và quản trị

**Trạng thái** Đã chốt cho triển khai backend và Web Console Phase 1 (người dùng, 19/12/2026). Phần Phase 2 đã duyệt (Techlead, theo người dùng, 20/12/2026); các đề xuất còn ghi “chưa chốt” vẫn chờ quyết định riêng. HLD cha là 04.3 v0.11, mục 9.8–9.9, 11.5 và 18. Xem [hồ sơ cập nhật 04.3](../../.scratch/phase-1-danh-tinh/de-xuat-thay-doi-04-3.md).

**Thay đổi 19/12/2026** Đề xuất thiết kế theo [spec Phase 1](../../.scratch/phase-1-danh-tinh/spec.md) và [kế hoạch Phase 1](../04-ke-hoach-trien-khai-backend-va-console.md), Q1–Q4, Q8–Q12, Q25, Q32–Q36, Q38, Q44–Q46. Sửa theo: luồng quản trị, quyền, [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml) và [SQL minh hoạ](../../.scratch/phase-1-danh-tinh/06-23-postgresql.sql) trong thư mục chuẩn bị review. Chưa sửa theo: HLD, danh mục LLD, hợp đồng đang chạy và mã triển khai. Dùng [thuật ngữ EDR Server](../../.scratch/phase-1-danh-tinh/../../GLOSSARY.md).

**Thay đổi 19/12/2026** Theo phê duyệt của người dùng cho Phase 1. Sửa theo: quyết định lab trong mục 1–5 và danh mục LLD. Chưa sửa theo: đối chiếu tiêu chuẩn và tài liệu yêu cầu, tham số theo kết quả đo tải, quyền và luồng kiểm toán của các phase sau.

**Thay đổi 19/12/2026** Khi triển khai ticket 05–12. Sửa theo: khối Protobuf mục 3 chép đủ 16 RPC đang chạy (thêm quản trị tài khoản và cấu hình bảo mật); mục 1.2 cho phiên hạn chế đăng xuất; mục 2.1 ghi cách lab xác minh người vận hành khi `admin recover`; mục 2.3 ghi Phase 1 chưa có lượt dọn phiên hết hạn chạy nền; mục 6 thêm việc mở 6–8 cho các đề xuất chưa chốt. Chưa sửa theo: [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml) chưa có giới hạn trên của cấu hình bảo mật (việc mở 7).

**Thay đổi 19/12/2026** Sau code review Phase 1. Sửa theo: mục 2.2 ghi ngân sách đăng nhập tại API Gateway (16 lượt mỗi giây, tối đa 8 lượt mỗi IP, trừ theo IP trước). Chưa sửa theo: không còn chỗ nào; [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml) đã có 503 cho `POST /auth/login`.

**Thay đổi 19/12/2026** Theo 04.3 v0.9 và [kế hoạch Phase 2](../04-ke-hoach-trien-khai-backend-va-console.md) đã chốt với người dùng (Q7–Q9, Q17–Q18, Q23–Q29, Q37–Q41, Q44–Q45, Q50). Sửa theo: mục 1, 3–6 cho quyền xem, kiểm toán và số liệu thu thập. Chưa sửa theo: OpenAPI và RPC mới của Event Search, migration kiểm toán tra cứu và thực thi trong lab. Hợp đồng và kết quả thử ở mục 7 vẫn thuộc Phase 1.

**Thay đổi 19/12/2026** Theo yêu cầu của người dùng sau review Phase 2 (F1, F2, F5–F6), 04.3 v0.10. Sửa theo: mục 1, 3, 5 và việc mở 9 về phạm vi chặn, thời hạn và phản hồi sự kiện. Chưa sửa theo: OpenAPI, RPC và kiểm thử tích hợp Phase 2.

**Thay đổi 19/12/2026** Theo review lần 2 và lần 3 của bộ LLD Phase 2 (người dùng, 19/12/2026), 04.3 v0.11. (1) Khôi phục nhãn HLD cha. (2) Ghi rõ số Q trong phần Phase 2 là câu hỏi của kế hoạch Phase 2. (3) Tuyến `GET /events` dẫn về quy tắc đọc của 06.4 mục 5 thay vì chép lại; quy tắc mới loại trùng trên mọi nhóm trước khi lọc nhóm. (4) `GetUplinkHolds` trả ảnh chụp đầy đủ phạm vi bị chặn sau khôi phục; khôi phục trong lab là bảo trì có kế hoạch nên không có cờ bảo trì hay khoảng cách ly (sau review lần 3). (5) Dùng thuật ngữ “phạm vi bị chặn sau khôi phục”. (6) Ghi rõ các đường đọc Phase 3 dùng cùng RPC theo 06.4 việc mở 11. Sửa theo: mục 3, 4, 5 và việc mở 9. Chưa sửa theo: OpenAPI, RPC, danh tính gọi `GetUplinkHolds` của Phase 3 và kiểm thử tích hợp Phase 2.

**Thay đổi 20/12/2026** Ticket 09 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) bổ sung Event Search, OpenAPI, RPC nội bộ, migration kiểm toán và kiểm thử đọc theo nhóm. Sửa theo: mục 3, mục 4 và việc mở 9. Chưa sửa theo: Tình trạng thu thập (ticket 11), TLS ClickHouse (ticket 12), công cụ phục hồi (ticket 13) và danh tính Phase 3.

**Thay đổi 20/12/2026** Ticket 10 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md). Sửa theo: mục 3 dẫn hợp đồng hai mốc của Agent Management và khoảng thiếu. Console dùng các tuyến Event Search của ticket 09. Chưa sửa theo: Tình trạng thu thập thuộc ticket 11.

**Thay đổi 20/12/2026** Ticket 17 mở phép chiếu OCSF cho các loại TELEMETRY và ALERT v1. Sửa theo: mục 3. Chưa sửa theo: SCAN (ticket 18).

**Thay đổi 20/12/2026** Ticket 10 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) gộp ticket 17. Sửa theo: trang Sự kiện của Console dùng danh sách loại của ticket 17 cho cột Loại và bộ lọc, giải quyết phần “Chưa sửa theo” ở dòng ticket 17 phía trên.

**Thay đổi 20/12/2026** Ticket 11 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) triển khai Tình trạng thu thập. Sửa theo: mục 3, RPC `ReadCollection`, phạm vi của số tổng và trạng thái số đo thiếu. Chưa sửa theo: số hàng đợi từ Agent ở mốc 2B (ticket 16).

**Thay đổi 20/12/2026** Ticket 16 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md); **đề xuất của người viết, chưa chốt**. (1) `ReadCollection` nhận cả phiên giới hạn nhóm và chỉ trả chặng `agent` của các nhóm đó; phiên không có nhóm nào nhận phản hồi rỗng. `ReadCollectionResponse` thêm `agent`, `CollectionStage` thêm `pending_payload_bytes`. (2) `GET /collection/status` trả chặng `agent` có số đo từ `Status` cho mọi phiên; API Gateway vẫn tự bỏ `normalize`, `storage`, `dlq` của phiên giới hạn nhóm dù Event Search có trả. Dòng này giải quyết phần “số hàng đợi từ Agent ở mốc 2B” trong mục chưa sửa của dòng ticket 11. Sửa theo: mục 3 (bảng tuyến, đoạn Tình trạng thu thập, khối Protobuf). Chưa sửa theo: OpenAPI nháp của Phase 1 (chưa có tuyến này).

**Thay đổi 20/12/2026** Ticket 14 (nghiệm thu mốc 2A) của [Phase 2](../../.scratch/phase-2-su-kien/spec.md); **đề xuất của người viết, chưa chốt**. Fixture giới hạn nhóm của mục 5 cần một nguồn phạm vi ở Identity & Access: migration `00003` thêm bảng `iam_user_group_scope (user_id, group_id)`, role runtime chỉ được đọc, không có API hay màn hình ghi; lab chèn dòng bằng superuser. `Check` trả `all_groups = false` cùng các nhóm đã sắp xếp khi tài khoản có dòng, ngược lại giữ `all_groups` như M1. Sửa theo: mục 1 (đoạn Danh tính) và việc mở 10. Chưa sửa theo: quản lý phạm vi nhóm thật (tuyến, quyền, kiểm toán) thuộc phase sau.

**Thay đổi 20/12/2026** Ticket 20 của [Phase 2](../../.scratch/phase-2-su-kien/spec.md) ghi kết quả cuối Phase 2 vào việc mở 9 và 10, không đổi thiết kế. Sửa theo: mục 6. Chưa sửa theo: dòng **Trạng thái** sau khi Techlead duyệt phần Phase 2 (spec, Further Notes).

**Thay đổi 20/12/2026** Lượt sửa cuối Phase 2, theo quyết định của người dùng cùng ngày (spec, Further Notes) và code review toàn nhánh. (1) Dòng **Trạng thái**: phần Phase 2 đã duyệt (Techlead, theo người dùng, 20/12/2026); giải quyết phần “Chưa sửa theo” của dòng ticket 20. (2) **Đã chốt** (người dùng, 20/12/2026): `CollectionStage` thêm `stale_installations` (số 11), số bản cài có `Status` quá 90 giây đã ra khỏi tổng của chặng Agent, có cả khi chặng là `no_data`; `GET /collection/status` trả trường này dạng chuỗi thập phân. (3) OpenAPI nháp thêm `GET /collection/status` và lược đồ `CollectionStatus`; giải quyết phần “Chưa sửa theo: OpenAPI nháp của Phase 1” của dòng ticket 16. (4) Event Search chờ tối đa 5 giây khi hai chỗ đọc số liệu đang bận, thay vì trả ngay thiếu số liệu; **đề xuất của người viết, chưa chốt** ([LLD 9.1 mục 5.2](09-01-xu-ly-su-kien.md)). (5) Console bỏ tự làm mới 30 giây của lần ghi kho cuối trên chi tiết Máy (phát hiện (b)1 của review trục Spec); **đề xuất của người viết, chưa chốt**. (6) `Check` của tuyến GET và `GetSession` lấy khoá chia sẻ (`FOR SHARE`) trên hàng phiên thay vì khoá ghi; tuyến ghi giữ khoá ghi. Phiên hết hạn được kết thúc ở giao dịch riêng, sau khi đã nhả khoá đọc, và chỉ khi hàng còn quá hạn ở giờ ghi. Nguyên nhân: ca “Ba vai trò” trượt ở `make check` lượt 1 của ticket 14 vì các GET song song của một trang xếp hàng sau khoá ghi hàng phiên; mỗi commit chờ đĩa nên khi máy nghẽn I/O, `Check` vượt hạn 5 giây của API Gateway. **Đề xuất của người viết, chưa chốt**. (7) Đóng các phần “Chưa sửa theo” mà dòng sau đã làm nhưng chưa nói rõ (review tài liệu, trục E C5). Dòng ticket 11 giải quyết phần Tình trạng thu thập của dòng ticket 09 và dòng ticket 10 đầu tiên. Phần “TLS ClickHouse (ticket 12)” của dòng ticket 09 do ticket 12 làm ở [06.4](04-luoc-do-su-kien.md) mục 1 và 4: Event Search đọc ClickHouse qua TLS bằng tài khoản riêng; tài liệu này không có dòng ticket 12 vì không đổi gì. Phần “công cụ phục hồi (ticket 13)” do ticket 13 làm ở [06.1](01-giao-tiep-agent-server.md) mục Q50; tài liệu này cũng không đổi. (8) Khôi phục chữ của dòng ticket 17 mà commit gộp ticket 18 đã sửa thẳng (trục E C3). Commit đó thêm “kể cả trường SCAN của ticket 18 sau khi gộp” vào phần Sửa theo, giải quyết phần “SCAN (ticket 18)”. Nó cũng thay phần đó bằng “trang Sự kiện của Console (ticket 10) chưa dùng danh sách loại mới”; dòng ticket 10 thứ hai giải quyết phần này theo chữ đã đổi. (9) Dòng ticket 10 thứ hai (gộp ticket 17 và 18) thiếu “Chưa sửa theo”; không có chỗ còn lệch (trục E C4). (10) Fixture giới hạn nhóm chỉ bật bằng cấu hình lab (quyết định điều phối, 20/12/2026; spec Phase 2 phần 4 b1): `Check` đọc `iam_user_group_scope` chỉ khi `EDR_IDENTITY_ACCESS_GROUP_SCOPE_FIXTURE=true`, mặc định tắt; ghi vào việc mở 10, việc mở vẫn mở. (11) Khối Protobuf “API Gateway ↔ Event Search” có chú thích cho hai RPC, các ca lỗi và từng message (trục E C7). Sửa theo: trạng thái, mục 3 (khối Protobuf, đoạn chi tiết Máy), OpenAPI nháp, mục 2.3 (khoá của `Check`), việc mở 10. Chưa sửa theo: tên trường và kiểu `status` dạng chuỗi của `CollectionStage` (việc mở 9).

**Thay đổi 21/12/2026** Ghi một việc còn lại sau Phase 2 vào bảng việc mở, không đổi thiết kế. Nguồn: lượt sửa cuối Phase 2, mục 11 (ca “Ba vai trò” của ticket 14), mục mà code review Phase 2 (20/12/2026) ghi trùng; không có mã phát hiện riêng. Thêm việc mở 11: `ChangeOwnPassword` và `ResetUserPassword` băm Argon2id khi đang giữ khoá ghi; **đề xuất của người viết, chưa chốt**. Sửa theo: việc mở 11. Chưa sửa theo: mục 2.2 chưa ghi thứ tự băm và khoá cho đổi và đặt lại mật khẩu; mã Identity & Access (việc mở 11).

**Thay đổi 22/12/2026** Theo LLD [06.19](19-alert-management.md) đã duyệt cho Phase 3 (người dùng, 22/12/2026), 04.3 v0.15. (1) `Check` trả thêm tên đăng nhập để lịch sử cảnh báo ghi được ai đã đổi. (2) Ba hành động mới cho cảnh báo. (3) Event Search đọc được nhiều sự kiện theo ID kèm giờ phát sinh. (4) Bản tin `alert` của Identity & Access và Agent Management chuyển sang khuôn OCSF 2004. Sửa theo: mục 1.1, 1.2, 3 (phần bổ sung Phase 3), 4, việc mở 5. Chưa sửa theo: hai khối Protobuf ở mục 3 và OpenAPI, sửa cùng mã ở 06.19 mục 14 bước 4 và 6, vì `make proto-sync` so các khối này với `proto/`.

**Thay đổi 22/12/2026** Theo [06.16 mục 10](16-detection-engine-va-luat.md): danh tính `detection-engine` được gọi `GetUplinkHolds`. Sửa theo: mục 3, đoạn "Phạm vi sau khôi phục (Q50)". Chưa sửa theo: danh tính của tác vụ xuất, chờ LLD 9.9 (06.4 việc mở 11).

**Thay đổi 23/12/2026** **Đã chốt** (người dùng, 23/12/2026, Q19 Phase 3): bản ghi kiểm toán của mọi service được gom một bản về Identity & Access, chỉ Administrator xem và xuất ([ADR 0014](../adr/0014-gom-ban-ghi-kiem-toan-ve-identity-access.md)). Sửa theo: bảng quyền mục 1.2, việc mở 4. Chưa sửa theo: mục 3 (tuyến và RPC), mục 4 (outbox và topic kiểm toán), mục 5 (ca kiểm thử), viết thành phần bổ sung sau một vòng hỏi ngắn, trước khi làm trang Kiểm toán.

**Thay đổi 23/12/2026** Ticket 04 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md): hai tuyến đọc `GET /alerts` và `GET /alerts/{alert_id}` chạy với hành động `alerts.read` cho cả ba vai trò. Sửa theo: mục 3 (phần bổ sung Phase 3) và [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml) cho hai tuyến này. Chưa sửa theo: tên đăng nhập trong hai khối Protobuf và các tuyến cảnh báo còn lại, sửa cùng mã ở ticket 05, 06, 18 và 19.

**Thay đổi 23/12/2026** Ticket 06 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md): `GET /alerts/summary` (`alerts.read`) và `POST /alerts/status` (`alerts.write`, Administrator và SOC Analyst, có CSRF) chạy; `CheckedIdentity` trả `username`; bản tin khoá tạm mang thêm `username`, đọc từ bảng tài khoản lúc gửi (đề xuất của người viết, chưa chốt: [06.19 việc mở 10](19-alert-management.md)). Sửa theo: mục 3 (phần bổ sung Phase 3, khối Protobuf) và [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml). Dòng này giải quyết phần tên đăng nhập của dòng trên. Chưa sửa theo: các tuyến cảnh báo còn lại, sửa cùng mã ở ticket 05, 18 và 19.

**Thay đổi 23/12/2026** **Đã chốt** (người dùng, 23/12/2026): bản tin khoá tạm mang `username` như dòng trên, đã ở [06.19 việc mở 11](19-alert-management.md) (dòng trên ghi nhầm là việc mở 10).

**Thay đổi 23/12/2026** Ticket 08 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md): hai tuyến đọc `GET /rules` và `GET /rules/{rule_id}` chạy với hành động `rules.read` cho cả ba vai trò, API Gateway gọi `ListRules` và `GetRule` của Detection engine. Sửa theo: mục 3 (phần bổ sung Phase 3) và [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml). Chưa sửa theo: các tuyến ghi luật (`rules.write`), sửa cùng mã ở ticket 09 và 10.

**Thay đổi 23/12/2026** Ticket 09–12 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md): tám tuyến ghi luật (`rules.write`) và hai tuyến đọc lượt chạy thử, khoảng trống (`rules.read`) chạy, API Gateway gọi Detection engine. Sửa theo: mục 3 (phần bổ sung Phase 3) và [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml). Dòng này giải quyết phần “các tuyến ghi luật” của dòng ticket 08.

**Thay đổi 24/12/2026** Ticket 18 của đợt 3 (người dùng, 24/12/2026: giao các ticket còn lại của đợt và duyệt trước thay đổi LLD đi kèm). (1) Hai tuyến `GET /alerts/{alert_id}/events` và `GET /alerts/{alert_id}/matches` đòi `events.read`. (2) `GET /events/{event_id}` nhận `time` và trả `matched_rules`. (3) `ReadEvents` thêm nhánh `refs` và trường `event_time`. Tham số `time`, `matched_rules` và hạn 2 giây là **đề xuất của người viết, chưa chốt**. Sửa theo: mục 3; 06.16, 06.19, 04.3 mục 9.12. Sửa theo cả OpenAPI ở `.scratch/phase-1-danh-tinh/06-23-openapi.yaml`. Chưa sửa theo: Không.

**Thay đổi 24/12/2026** Ticket 19 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md) (người dùng, 24/12/2026: giao các ticket còn lại của đợt 3 và duyệt trước thay đổi LLD đi kèm): `POST /alerts/export` (`alerts.export`) chạy, trả tệp tải về. Sửa theo: mục 1.2 đã có sẵn dòng quyền, danh sách tuyến đã chạy và [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml). Chưa sửa theo: không có.

## 1. Từ Web Console đến nơi kiểm quyền

Ví dụ Administrator đăng nhập, mở trang **Máy** và thu hồi chứng chỉ bị nghi lộ khoá của KT-05. Web Console trên HTTPS 443 gửi tên và mật khẩu cho API Gateway. Gateway gửi `Login` qua mTLS, chuyển IP mà Gateway vừa lấy từ kết nối. Identity & Access kiểm IP, tài khoản, mật khẩu và giới hạn phiên; chỉ sau commit phiên và kiểm toán mới trả mã phiên. Gateway đặt cookie và trả thông tin phiên cho console.

Trang Máy lấy dữ liệu bằng phiên đó. Khi Administrator xác nhận thu hồi chứng chỉ, trình duyệt gửi cookie, token CSRF và lý do. Gateway tìm đúng tuyến đã khai báo, gọi `Check` với phương thức, mẫu đường dẫn, IP, mã phiên và token CSRF. Identity & Access kiểm quyền gọi và trả danh tính của người dùng. Gateway chuyển danh tính ấy đến RPC quản trị của Agent Management. Agent Management tra số sê-ri, Agent, Máy và nhóm trong database của mình. Khi phạm vi bao gồm đối tượng thật, nó thu hồi và ghi kiểm toán cùng giao dịch. Chỉ trả kết quả sau commit. Phiên người dùng và phiên Agent có cơ chế kết thúc riêng.

### 1.1. Biên tin cậy và RPC

| Bên gọi | Bên nhận | RPC hoặc nhóm thao tác được phép |
| --- | --- | --- |
| API Gateway | Identity & Access | `Login`, `Check`, `GetSession`, `RecordActivity`, `Logout`, `ChangeOwnPassword`, `ListUsers`, `CreateUser`, `SetUserRole`, `LockUser`, `UnlockUser`, `ResetUserPassword`, `RevokeUserSessions`, `DeleteUser`, `GetSecurityPolicy`, `UpdateSecurityPolicy`. Tên RPC là đề xuất để viết Protobuf sau review. |
| API Gateway | Agent Management | Quản trị nhóm, token, yêu cầu chờ duyệt, xem Máy và thu hồi chứng chỉ khẩn cấp theo bảng quyền. Phase 2 thêm RPC nội bộ chỉ đọc phạm vi chặn phục vụ tra cứu theo mục 3. Tên RPC và đường dẫn cụ thể thuộc [bản nháp 06.11](../../.scratch/phase-1-danh-tinh/ban-nhap-06-11-dang-ky-agent.md). |
| API Gateway | Event Search | Từ Phase 2, đọc danh sách, chi tiết và lần ghi kho cuối trong phạm vi cho phép. Đọc số liệu thu thập bằng truy vấn định sẵn. |
| API Gateway | Alert Management | Từ Phase 3, danh sách, chi tiết, đếm, đổi trạng thái và xuất cảnh báo theo [06.19 mục 9](19-alert-management.md). |
| API Gateway | Detection engine | Từ Phase 3, quản lý luật và đọc sổ khớp theo [06.16 mục 10](16-detection-engine-va-luat.md). |
| Agent Gateway | Agent Management | Từ Phase 2, đối chiếu mốc trong `OpenSession`, giữ chỗ và xác nhận từng lô, khai báo khoảng theo 06.1. Đăng ký, phiên Agent, cấp bí mật cho Agent đã xác thực và lấy danh sách thu hồi, theo 06.11. |

Các đường nội bộ được xác thực hai chiều bằng Internal CA. Client kiểm CA, tên dịch vụ nhận và mục đích chứng chỉ; server kiểm CA, định danh client, mục đích chứng chỉ và danh sách RPC mà định danh đó được gọi. Lab đề xuất khai báo SAN riêng theo tên mỗi dịch vụ trong cấu hình phát hành chứng chỉ, khớp chính xác với tên được cho phép. Chỉ bước cấp và thay chứng chỉ đọc được khoá ký Internal CA. Agent Gateway giữ riêng cặp khoá 8443 do Agent CA cấp và cặp khoá nội bộ. Mỗi tiến trình chỉ nhận khoá riêng của mình. Chứng chỉ nội bộ lab có hạn một năm. Khởi động cấp lại khi hết hạn, sai CA hoặc còn dưới 30 ngày, giữ chứng chỉ còn đúng 30 ngày. Lab chạy liên tục phải có cảnh báo trước hạn. Cổng nội bộ và PostgreSQL ở mạng riêng. Quyết định Go Gateway, CA và quyền PostgreSQL đã có ADR. Ba đường nội bộ Phase 1 đã chốt ở 04.3 v0.8. Đề xuất dùng cùng biên mTLS cho RPC tới Event Search. [ADR 0004](../adr/0004-api-gateway-bang-go.md) · [ADR 0007](../adr/0007-mtls-noi-bo-cho-danh-tinh-va-quan-tri.md) · [ADR 0008](../adr/0008-tach-ca-agent-va-ca-noi-bo.md) · [ADR 0009](../adr/0009-tach-role-migration-va-runtime.md)

- **IP.** Lab dùng địa chỉ remote tại đầu kết nối đến API Gateway, chuẩn hoá IPv4-mapped IPv6 thành IPv4. Gateway bỏ `Forwarded`, `X-Forwarded-For`, `X-Real-IP` và các header nhận dạng người dùng trước khi chuyển. Cấu hình reverse proxy tin cậy, nếu triển khai sau, cần đặc tả riêng điểm kết thúc TLS và cách xác thực proxy. Gateway 443 và Agent Gateway 8443 có các bộ tuyến riêng.
- **Tuyến và hành động.** Gateway đăng ký bộ `(method, route template, action, destination RPC)`. Bộ định tuyến chọn mẫu theo đường dẫn chuẩn duy nhất. Từ chối biến thể mơ hồ như phần đường dẫn đã mã hoá ký tự phân cách, đoạn `..` hoặc dấu phân cách lặp. Query và giá trị ID chỉ là dữ liệu cho handler. Gateway lấy phương thức và template từ tuyến đã khớp, dùng cùng tuyến để gọi `Check` và dispatch. Identity & Access giữ ánh xạ phương thức + template → hành động cùng bảng quyền. Tuyến không đăng ký hoặc ánh xạ sai bị từ chối, có số đo cấu hình. Dữ liệu gửi từ trình duyệt không được dùng làm cấu hình hành động.
- **Danh tính.** `Login` nhận tên, mật khẩu, IP và ID yêu cầu do server đặt. `Check` nhận mã phiên, IP, phương thức, template, token CSRF khi cần, thông tin Origin đã quan sát và ID yêu cầu. Sau khi kiểm, nó trả `user_id`, vai trò, từ Phase 3 thêm tên đăng nhập (`username`), phạm vi nhóm, IP và quyết định gắn với hành động đã đăng ký. Chỉ các RPC nội bộ đã cho phép từ danh tính API Gateway mới nhận ngữ cảnh này. Với RPC ghi vào Identity & Access, kiểm lại phiên/quyền hiện tại trong giao dịch để tránh một quyết định cũ vượt qua lần thu hồi vừa commit. Mã phiên chỉ đi tới Identity & Access. Agent Management nhận ngữ cảnh người dùng đã kiểm qua mTLS, kiểm hành động được dành cho RPC đó và nhóm trên hàng dữ liệu thật trong giao dịch. Liệt kê lọc ngay theo phạm vi, cập nhật có điều kiện hoặc khoá hàng để phạm vi không đổi giữa bước kiểm và bước ghi. Duyệt thay thế kiểm cả nhóm hiện hành và nhóm đích. Phase 1 cấp `all_groups` cho mọi tài khoản; biểu diễn phạm vi rõ trong ngữ cảnh và từ chối nếu thiếu. Từ Phase 2, tài khoản có dòng trong bảng fixture `iam_user_group_scope` chỉ nhận các nhóm đó (việc mở 10).
- **Lỗi.** Thiếu phiên, phiên hết hiệu lực hoặc IP không khớp trả `401`. Phiên hợp lệ nhưng sai quyền, CSRF, trạng thái buộc đổi mật khẩu hoặc phạm vi nhóm trả `403` và nơi từ chối ghi kiểm toán. Nếu gọi `Check` lỗi kết nối, hết hạn chờ, lỗi hệ thống hoặc ánh xạ triển khai sai, trả `503` và dừng trước RPC đích. Bằng chứng của từ chối quyền ở Identity & Access và từ chối phạm vi ở service sở hữu đối tượng thuộc hai quyết định khác nhau. Lỗi ghi bằng chứng làm phát sinh log và metric, quyết định từ chối vẫn giữ nguyên. Một yêu cầu Agent Management đã được cho phép trước khi thu hồi phiên có thể còn đang xử lý. Mọi yêu cầu bắt đầu kiểm phiên sau commit thu hồi phải bị chặn.

### 1.2. Quyền từng thao tác

Cột vai trò áp dụng cho phiên đầy đủ. Phiên hạn chế do mật khẩu tạm hoặc hết hạn chỉ dùng được thao tác tự đổi mật khẩu và đăng xuất phiên mình. **Đã đưa vào bản nháp, chưa chốt** (việc mở 6): cho đăng xuất để người dùng bỏ dở bước đổi mật khẩu vẫn kết thúc được phiên trên máy dùng chung.

| Thao tác | Hành động máy chủ | Administrator | SOC Analyst | Read-only |
| --- | --- | --- | --- | --- |
| Đăng nhập | `auth.login` | Có | Có | Có |
| Xem phiên của mình | `session.read` | Có | Có | Có |
| Ghi nhận thao tác của mình | `session.activity` | Có | Có | Có |
| Đăng xuất phiên mình | `session.logout` | Có | Có | Có |
| Đổi mật khẩu của mình | `password.change_own` | Có | Có | Có |
| Liệt kê tài khoản | `users.read` | Có | Không | Không |
| Tạo tài khoản | `users.create` | Có | Không | Không |
| Đổi vai trò | `users.set_role` | Có | Không | Không |
| Khoá thủ công | `users.lock` | Có | Không | Không |
| Mở khoá | `users.unlock` | Có | Không | Không |
| Đặt lại mật khẩu | `users.reset_password` | Có | Không | Không |
| Buộc đăng xuất | `users.revoke_sessions` | Có | Không | Không |
| Xoá mềm | `users.delete` | Có | Không | Không |
| Xem cấu hình bảo mật | `security_policy.read` | Có | Không | Không |
| Sửa cấu hình bảo mật | `security_policy.write` | Có | Không | Không |
| Xem danh sách Máy, chi tiết, lịch sử bản cài và trạng thái mã gỡ | `machines.read` | Có | Có | Có |
| Xem nhóm từ màn hình quản trị nhóm | `groups.read` | Có | Không | Không |
| Tạo nhóm | `groups.write` | Có | Không | Không |
| Liệt kê token | `tokens.read` | Có | Không | Không |
| Cấp hoặc thu hồi token | `tokens.write` | Có | Không | Không |
| Xem danh sách, chi tiết yêu cầu chờ duyệt | `enrollment.read` | Có | Không | Không |
| Duyệt hoặc từ chối thay thế Agent | `enrollment.decide` | Có | Không | Không |
| Thu hồi chứng chỉ khẩn cấp | `certificates.emergency_revoke` | Có | Không | Không |
| Phase 2 · Danh sách, chi tiết JSON chuẩn hoá, lần ghi kho cuối | `events.read` | Có | Có | Có |
| Phase 2 · Tình trạng thu thập | `collection.read` | Có | Có | Có |
| Phase 2 · Đọc protobuf gốc, xem hoặc phát lại DLQ qua Console | Không cấp tuyến | Không | Không | Không |
| Phase 3 · Danh sách, chi tiết, đếm cảnh báo | `alerts.read` | Có | Có | Có |
| Phase 3 · Đổi trạng thái cảnh báo | `alerts.write` | Có | Có | Không |
| Phase 3 · Xuất cảnh báo ra STIX, CEF | `alerts.export` | Có | Có | Không |
| Phase 3 · Xem luật, khoảng trống phát hiện, kết quả khớp | `rules.read` | Có | Có | Có |
| Phase 3 · Sửa luật, đổi chế độ, quét lại | `rules.write` | Có | Có | Không |
| Phase 3 · Xem, tìm bản ghi kiểm toán | `audit.read` | Có | Không | Không |
| Phase 3 · Xuất bản ghi kiểm toán | `audit.export` | Có | Không | Không |

Tên hành động Phase 2 là đề xuất cho hợp đồng. Quyền đọc chỉ có hiệu lực trong phạm vi nhóm được cấp. Tài khoản vận hành DLQ là danh tính riêng trên bus theo [06.4 mục 1](04-luoc-do-su-kien.md).

Đăng nhập là tuyến REST duy nhất trước phiên. `admin init` và `admin recover` là lệnh tại máy chủ với danh tính người vận hành. Đổi trạng thái cảnh báo, ra lệnh quét, xem/xuất/xoá kiểm toán chưa có tuyến ở Phase 1. Danh sách Máy trả các lựa chọn nhóm thuộc phạm vi được xem, đủ để ba vai trò lọc kết quả.

## 2. Tài khoản, mật khẩu và phiên

### 2.1. Khởi tạo, khôi phục và Administrator cuối cùng

- `admin init` nhận tên từ người triển khai; mật khẩu nhập ẩn hoặc từ tệp bí mật đọc bằng quyền đã cấp cho tiến trình. Từ chối mật khẩu qua argv hoặc biến môi trường. Lệnh chạy bằng quyền ghi nghiệp vụ và kiểm toán. Trong một giao dịch, khoá hàng cấu hình duy nhất, kiểm mốc `initialized_at`, tạo Administrator, ghi kiểm toán và cập nhật mốc. Chỉ một lần init có thể commit. Khi audit lỗi, cả tài khoản và mốc bị huỷ. Mốc bền qua restart và độc lập với số tài khoản hiện có.
- `admin recover` phục hồi **một Administrator hiện có** theo ID. Đề xuất chạy trên máy chủ qua uỷ quyền OS cho lệnh cố định, xác minh danh tính người vận hành từ cơ chế uỷ quyền lúc chạy, chỉ cấp tiến trình quyền runtime DB cần thiết, đọc mật khẩu như init. Người vận hành chỉ định tài khoản và lý do khôi phục có cấu trúc, có thể nhập CIDR cứu hộ chứa IP định dùng để đăng nhập. Trong cùng giao dịch, phục hồi truy cập vào Administrator, đặt mật khẩu tạm theo chính sách, xoá khoá thủ công hoặc khoá tạm, vô hiệu hoá các phiên của tài khoản, bổ sung CIDR nếu được yêu cầu và ghi kiểm toán. Trả hoàn tất sau commit. Từ chối tài khoản đã xoá hoặc không có vai trò Administrator. Từ chối vận hành nếu không lưu được kiểm toán. Mô hình xác minh quyền OS và cách phân phối bí mật vận hành cần Techlead duyệt. Lab triển khai như sau (**Đã đưa vào bản nháp, chưa chốt**, việc mở 3): người vận hành chạy `sudo scripts/admin-recover.sh recover --user-id <UUID> --reason access_lost|admin_ip_blocked [--rescue-cidr <CIDR>]`; script từ chối khi không qua sudo hoặc `SUDO_USER` là root, rồi `docker compose exec -u 0` vào container Identity & Access với `EDR_RECOVERY_OPERATOR=$SUDO_USER`. Lệnh trong container từ chối trước khi đọc cấu hình hay mở database nếu UID khác 0 hoặc thiếu tên người vận hành, và ghi audit với người thực hiện `sudo:<tên>`. Mô hình này dựa vào việc chỉ người có quyền Docker trên máy chủ mới exec được bằng UID 0; ai có quyền Docker cũng tự đặt được biến môi trường, nên tên trong audit chỉ đáng tin khi quyền Docker chỉ cấp qua sudo. `sudo scripts/admin-recover.sh list` in ID các Administrator.
- Với mọi thao tác có thể giảm số Administrator quản trị được, lấy khoá ghi trên **cùng một** hàng cấu hình, kiểm lại người thực hiện và đếm trên ảnh dữ liệu mới. Tài khoản tính vào số này khi còn vai trò Administrator, chưa xoá và chưa khoá thủ công. Khoá tạm và hết hạn mật khẩu giữ đường khôi phục riêng. Chỉ thực hiện nếu trạng thái sau thay đổi còn ít nhất một Administrator. Khi A và B cố khoá nhau đồng thời, giao dịch sau phải đọc lại quyền người thực hiện hoặc thấy chỉ còn một Administrator. Mở khoá và đổi vai trò cũng đi qua cùng khoá. Xoá mềm giữ ID và tên để truy vết.
- Sửa danh sách CIDR quản trị trong giao dịch khoá cấu hình và kiểm IP đã xác thực của người sửa thuộc danh sách mới. Dùng bản cấu hình mới cho `Login` và `Check`, đồng thời vô hiệu hoá phiên có IP bị loại. Cấu hình lab khởi tạo phải chứa dải kết nối quản trị do người triển khai khai báo. Mẫu CIDR lưu IPv4, IPv6 và có thứ tự chuẩn để nhận diện cấu hình tương đương.

### 2.2. Mật khẩu và khoá tạm

Đề xuất lab lưu chuỗi Argon2id chứa phiên bản, tham số, salt riêng ngẫu nhiên tối thiểu 16 byte và hash. Dùng mức đầu `m=19456 KiB, t=2, p=1`, đo lại trên lab trước khi chốt và giới hạn số phép băm song song để tránh cạn RAM. So hash theo cách hằng thời gian. Tài khoản không tồn tại dùng phép kiểm tương đương bằng hash giả lập để giảm chênh lệch thời gian. Từ chối chung cho IP bị chặn, tài khoản không dùng được, mật khẩu sai hoặc đủ phiên. Giới hạn kích thước và tốc độ yêu cầu ở biên trước khi băm. Lab: mỗi bản API Gateway nhận tối đa 16 lượt đăng nhập mỗi giây, mỗi IP tối đa 8 lượt trong số đó; trần theo IP trừ trước, lượt bị trần IP chặn không tốn ngân sách chung, để một IP gửi rác không khoá được Administrator ở IP khác. Vượt một trong hai trả `503 TEMPORARILY_UNAVAILABLE` mà không gọi Identity & Access. Không ghi thân yêu cầu hay giá trị bí mật vào log, span hoặc metric. [OWASP Password Storage Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Password_Storage_Cheat_Sheet.html)

| Mục | Mặc định hoặc đề xuất lab | Đối chiếu HLD |
| --- | --- | --- |
| Độ dài và loại ký tự | Tối thiểu 12 ký tự, hỗ trợ ít nhất 64. Đề xuất đếm theo Unicode code point, cho cấu hình ngưỡng tối thiểu từ 12 đến 64 và nhận tối đa 256 code point với thân JSON bị chặn kích thước. Bốn tuỳ chọn bắt buộc chữ hoa, chữ thường, số, ký tự đặc biệt; mặc định tắt. | 04.3 mục 9.8 và 11.5 |
| Tuổi và lịch sử mật khẩu | Đề xuất `max_password_age_days=0` và `password_history_count=0` để cấu hình mặc định không bật. Khi bật, tự đổi và đặt lại đối chiếu mật khẩu hiện tại cùng số hash lịch sử được giữ. Mật khẩu hết tuổi chỉ mở phiên hạn chế để đổi sau khi xác thực đúng mật khẩu cũ. | 04.3 mục 9.8 |
| Ngưỡng sai và thời gian khoá | 5 lần liên tiếp và 15 phút. | 04.3 mục 9.8 |
| Phiên đồng thời | 3 phiên còn hiệu lực cho một tài khoản. | 04.3 mục 9.8 |
| Hạn không hoạt động và hạn tối đa | 30 phút và 12 giờ. | 04.3 mục 9.8 |
| IP | Danh sách CIDR do người triển khai đặt; phiên gắn IP lúc đăng nhập. | 04.3 mục 9.8 |

Mức hỗ trợ 64 ký tự trên đây lấy từ HLD; các ngưỡng lab, tham số băm và chi tiết vòng đời là lựa chọn thiết kế. Khi áp dụng một tiêu chuẩn cụ thể thì đối chiếu điều khoản, giá trị và phương pháp nghiệm thu với bản tiêu chuẩn đó. 04.3 mục 9.8, 11.5

Tạo tài khoản hoặc đặt lại mật khẩu nhận giá trị tạm do Administrator đặt, kiểm theo chính sách rồi lưu hash và cờ `must_change_password`. Đổi mật khẩu của mình luôn so mật khẩu cũ, kể cả phiên hạn chế, rồi thay hash, ghi lịch sử nếu bật, xoá cờ tạm, tăng thế hệ xác thực và vô hiệu mọi phiên của tài khoản trong cùng giao dịch. Console quay về đăng nhập. Đổi vai trò, khoá thủ công, xoá mềm, set mật khẩu tạm hay buộc đăng xuất cũng vô hiệu mọi phiên của tài khoản. Mở khoá không khôi phục phiên cũ.

Giao dịch `Login` khoá hàng chính sách ở chế độ đọc đồng thời rồi khoá hàng tài khoản để áp tuần tự các lần thử. Có thể tính Argon2id trước khi khoá; khi lấy khoá phải so lại thế hệ xác thực, phiên bản chính sách và hash đã dùng, tính lại nếu đã thay đổi. Trước khi tính số phiên, kiểm trạng thái tài khoản và các mốc hết hạn từ giờ server. Mật khẩu đúng ngắt chuỗi sai, kể cả khi đã đầy phiên; đường từ chối này chỉ commit việc đặt lại bộ đếm và audit thất bại. Sai lần thứ N làm đặt hạn khoá, vô hiệu phiên và ghi một dòng cảnh báo cùng giao dịch. Các lần gọi trong hạn khoá trả cùng lỗi chung và giữ nguyên hạn. Sau hạn khoá, chuỗi sai mới đếm từ đầu. Khoá tạm áp dụng kể cả với Administrator cuối cùng.

### 2.3. Phiên, CSRF và tải nền

- Mỗi đăng nhập thành công sinh mã phiên 32 byte từ nguồn ngẫu nhiên an toàn, mã hoá base64url không padding cho cookie. PostgreSQL lưu SHA-256 của mã đó, tài khoản, thế hệ xác thực, IP, giờ tạo, hoạt động cuối và các mốc hạn. Phạm vi và vai trò lấy từ tài khoản đang có hiệu lực mỗi lần `Check`. Giao dịch đăng nhập khoá hàng tài khoản để đếm và cấp phiên. Nếu bốn đăng nhập tranh ba chỗ, chỉ ba giao dịch đủ chỗ có thể tạo phiên. Đăng xuất vô hiệu đúng phiên; buộc đăng xuất vô hiệu tất cả phiên của tài khoản.
- `Check` lấy khoá theo thứ tự cấu hình, tài khoản, phiên. Dùng giờ server sau khi lấy khoá. Đề xuất của người viết, chưa chốt: tuyến GET chỉ lấy khoá chia sẻ trên hàng phiên để các GET song song của một trang không chờ nhau; tuyến ghi lấy khoá ghi. Lần kết thúc phiên hết hạn chạy ở giao dịch riêng sau khi nhả khoá đọc, chỉ chuyển hàng còn quá hạn ở giờ ghi. So digest, IP, trạng thái, thế hệ xác thực, hai hạn, giới hạn của phiên hạn chế rồi mới tra quyền và CSRF. Tại `now >= deadline` phiên hết hạn. Ghi lần kết thúc đúng một lần bằng điều kiện chỉ chuyển hàng phiên chưa kết thúc; lượt đầu gặp hết hạn ghi audit, lượt chạy dọn phiên hết hạn dùng cùng điều kiện nếu cần ghi dù không có truy cập tiếp. Phase 1 chưa có lượt dọn chạy nền: phiên hết hạn mà không còn truy cập giữ `ended_at` rỗng, vẫn bị chặn vì mọi lần kiểm so mốc hạn, và không tính vào giới hạn phiên đồng thời (việc mở 8). Trạng thái hết hạn vẫn được thực thi nếu ghi audit gặp lỗi, với log và metric. Hạn tuyệt đối không được kéo dài do hoạt động. Đề xuất khi sửa chính sách giảm hạn, rút ngắn mốc hiện tại và kết thúc các phiên đã quá hạn trong giao dịch cấu hình; mốc tuyệt đối đã cấp không tăng và chính sách tăng hạn idle chỉ ảnh hưởng ở hoạt động hợp lệ kế tiếp. Giảm giới hạn đồng thời áp dụng cho lượt cấp kế tiếp, các phiên còn hiệu lực giữ nguyên.
- Gateway đặt `__Host-edr_session` với `Path=/; HttpOnly; Secure; SameSite=Strict`, dùng cookie host-only và `Cache-Control: no-store` cho phản hồi API. Đăng nhập trả token CSRF ngẫu nhiên độc lập, nạp trong bộ nhớ của console. Identity & Access giữ token trong hàng phiên và so token header `X-CSRF-Token` cho mọi thay đổi dùng cookie. `GET /api/v1/auth/session` lấy lại token cho phiên đầy đủ khi reload cùng origin. Phiên hạn chế nhận token lúc `Login`; reload bước đổi mật khẩu quay về đăng nhập. Không đưa token vào URL. Gateway kiểm Origin đúng địa chỉ HTTPS đã cấu hình cho đăng nhập; `Check` yêu cầu origin tương ứng và CSRF hợp lệ ở các tuyến thay đổi. API cùng origin, không cấp CORS cho website khác. [OWASP Session Management Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Session_Management_Cheat_Sheet.html) · [OWASP Cross-Site Request Forgery Prevention Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Cross-Site_Request_Forgery_Prevention_Cheat_Sheet.html)
- Tuyến GET luôn thụ động, kể cả lần bấm **Làm mới** có GET Máy sau đó. Lượt tải nền mỗi 30 giây khi tab hiển thị dùng cùng GET, chỉ gọi `Check` và đọc dữ liệu. Console gửi `POST /api/v1/auth/session/activity` khi có tương tác người dùng thuộc console, ví dụ bấm Làm mới, đổi bộ lọc bằng bàn phím. Không gọi từ timer, lúc đổi trạng thái hiển thị tab, lúc nạp dữ liệu, retry nền hoặc khởi động trang. Gộp lượt gửi theo nhịp giao diện mà không đặt timer gửi sau khi người dùng đã rời. Với thao tác ghi thông thường, `Check` cập nhật lần hoạt động sau khi kiểm quyền và CSRF; đăng xuất và tự đổi mật khẩu kết thúc phiên. Riêng tuyến hoạt động, `Check` chỉ xét điều kiện, `RecordActivity` kiểm lại phiên còn hiệu lực và cập nhật mốc bằng giờ server; request tới sau khi hết hạn không hồi sinh phiên. Tuyến hoạt động chứng minh một lời gọi có phiên và CSRF hợp lệ. Client nắm cả hai giá trị có thể mô phỏng lời gọi này. Hạn tuyệt đối vẫn áp dụng.
- `401` tại tuyến cần phiên làm console bỏ dữ liệu cần phiên, xoá cookie bằng phản hồi của Gateway và dẫn về đăng nhập. `403` giữ phiên, báo thiếu quyền hoặc yêu cầu đổi mật khẩu, dọn dữ liệu của màn hình bị từ chối. `503` báo lỗi tạm thời và giữ trạng thái phiên phía trình duyệt. Khi tải nền lỗi không sửa thời điểm cập nhật thành công gần nhất. Phiên Agent giữ quyền theo hợp đồng 06.11.

## 3. Hợp đồng HTTPS dùng chung

[OpenAPI 3.1 cho các tuyến Identity & Access](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml) là hợp đồng thiết kế cho lab. Dùng JSON, `/api/v1`, ID ổn định theo UUID, giờ theo RFC 3339 UTC. Tất cả thao tác ghi có cookie (kể cả `DELETE`) yêu cầu `X-CSRF-Token`. `POST /auth/login` dùng JSON và kiểm Origin, rồi trả `Set-Cookie`, hạn phiên, vai trò, cờ phải đổi mật khẩu và token CSRF. `POST /auth/logout` và đổi mật khẩu thành công trả `204` và cookie hết hạn. Các đường dẫn rút gọn trong đoạn này tính từ `/api/v1`. Danh sách dùng `limit`, `cursor`, `items`, `next_cursor`; cursor mờ chỉ để phân trang và luôn kiểm quyền lại. Khi ghi lỗi, dùng `{code, message, request_id, fields?}` với `code` ổn định, `message` an toàn cho người dùng và `fields` là ánh xạ tên trường sang mã lỗi trường. Client dùng mã để hiển thị. Không trả thông báo SQL, stack trace hoặc dữ liệu bí mật. [Hợp đồng quản trị Agent Management](../../.scratch/phase-1-danh-tinh/ban-nhap-06-11-dang-ky-agent.md) dùng cùng quy ước.

| Kết quả | HTTP | Ví dụ mã |
| --- | --- | --- |
| JSON hoặc tham số sai | 400 | `INVALID_REQUEST` |
| Đăng nhập không được | 401 | `LOGIN_DENIED` (chung, kể cả đầy phiên) |
| Phiên thiếu hoặc không dùng được | 401 | `SESSION_INVALID` |
| Phiên hợp lệ nhưng không được làm | 403 | `FORBIDDEN`, `CSRF_INVALID`, `PASSWORD_CHANGE_REQUIRED` |
| Đối tượng hợp lệ trong phạm vi nhưng không tồn tại | 404 | `NOT_FOUND` |
| Trạng thái không cho phép thao tác | 409 | `LAST_ADMINISTRATOR`, `NAME_ALREADY_EXISTS`, `CALLER_IP_EXCLUDED`, `POLICY_VERSION_CONFLICT` |
| Đầu vào nghiệp vụ không hợp lệ | 422 | `VALIDATION_FAILED` |
| Tạm thời không xác nhận được quyền hoặc commit thao tác | 503 | `TEMPORARILY_UNAVAILABLE` |

Mỗi `operationId` trong OpenAPI ghi RPC tương ứng ở `x-internal-rpc`, hành động ở `x-edr-action`. API Gateway cấp ID yêu cầu rồi chuyển vào metadata nội bộ. Gateway kết xuất HTTP sau khi nhận kết quả gRPC. Với `Check`, phản hồi có kết luận phiên/hành động từ Identity & Access là một quyết định nghiệp vụ. gRPC lỗi truyền tải lúc xin quyết định dùng nhánh 503 của mục 1.1. Các lời gọi tự đổi mật khẩu, đăng xuất và hoạt động gắn với phiên đang kiểm; tham số người dùng trong URL chỉ dùng với tuyến quản trị đã xác thực. Kiểm tra version chính sách khi ghi để hai người chỉnh cùng cấu hình không ghi đè mù.

### Phần bổ sung Phase 2

Từ đây, số Q như “Q17” hay “Q50” là câu hỏi đã chốt trong [kế hoạch Phase 2](../04-ke-hoach-trien-khai-backend-va-console.md), không phải Q cùng số của Phase 1 ở các dòng thay đổi đầu tệp.

**Đề xuất của người viết, chưa chốt tên tuyến và RPC.** Các đường GET dưới đây đi qua API Gateway. Kiểm `Check` trên từng lượt, kể cả đổi trang hoặc tải nền. Không nhận nhóm, quyền hay danh tính do trình duyệt tự khai làm căn cứ cấp quyền. Thiếu phạm vi thì từ chối. Giới hạn theo [LLD 9.1 mục 5](09-01-xu-ly-su-kien.md).

| Tuyến sau `/api/v1` | Hành động | Dữ liệu và giới hạn |
| --- | --- | --- |
| `GET /events` | `events.read` | Lọc `agent_id` của bản cài, loại, khoảng UTC và mốc phát sinh hoặc nhận. Trả `items` và `next_cursor`. Áp quy tắc đọc của [06.4 mục 5](04-luoc-do-su-kien.md) trước khi đếm và phân trang. |
| `GET /events/{event_id}` | `events.read` | ID là 64 ký tự hex thường theo 06.4, riêng định danh này khác UUID của tài nguyên quản trị. Áp cùng phạm vi với danh sách, kể cả khi biết ID. Nhận tham số tuỳ chọn `time` (giờ phát sinh đã biết, RFC 3339 đến mili giây) để khỏi tìm ID trong cả kho; giờ sai thì không thấy sự kiện. Trả cùng trường như một phần tử danh sách, kèm `ocsf` là JSON chuẩn hoá đã lọc và `matched_rules` (các luật đã khớp trong phạm vi người xem, từ Detection engine; `null` khi không hỏi được trong 2 giây). Áp cùng quy tắc đọc. ID không tồn tại, bị chặn, ngoài nhóm hoặc hết hạn đều trả 404, không tiết lộ lý do. |
| `GET /machines/{machine_id}/installations/{agent_id}/last-ingest` | `machines.read` | Agent Management kiểm bản cài thuộc Máy trong phạm vi. Sau đó Event Search trả `last_ingest_at` theo quy tắc đọc, hoặc `null` nếu tập rỗng. |
| `GET /collection/status` | `collection.read` | Chỉ trả số liệu được phép. Event Search chạy truy vấn định sẵn, từ chối PromQL do client cung cấp. Ẩn số tổng có thể lộ nhóm khác ngay trong phản hồi. |

Tình trạng thu thập từ chối query string hoặc thân yêu cầu với 400. Agent Management dùng `GetReceiveGapCounts` để đếm khoảng theo nhóm hiện tại của bản cài. Phản hồi 200 có `agent` và `receive_gaps` (`[]` nếu không có khoảng, `null` nếu lỗi đọc). Mỗi loại khoảng có `kind`, `gaps`, `known_records` và `unknown_gaps`. Chặng `agent` lấy số bản ghi, byte payload chờ gửi (`pending_payload_bytes`) và tuổi chờ lâu nhất từ `Status` qua Event Search, chỉ trong các nhóm phiên được xem; thiếu số đo thì `no_data`. Chỉ tài khoản có quyền toàn bộ nhóm nhận thêm `normalize`, `storage` và `dlq` từ Event Search qua mTLS. Mỗi chặng có `status` là `no_data`, `degraded`, `slow` hoặc `normal`; trường số đo có thể vắng. Các số nguyên 64 bit là chuỗi thập phân. Khi Prometheus dừng, phản hồi vẫn có số khoảng thiếu đọc được và trạng thái `no_data` cho những chặng phụ thuộc Prometheus. Bộ đếm ticket 21 có mã lỗi theo chặng; topic/partition/offset của bản ghi lỗi chỉ ở log vận hành.

**Phạm vi sau khôi phục (Q50).** Sau `Check`, mỗi lượt đọc sự kiện (kể cả từng trang, đếm, chi tiết và lần ghi kho cuối) API Gateway gọi `GetUplinkHolds` qua mTLS đến Agent Management. Ở Phase 2, chỉ danh tính API Gateway được gọi cho các thao tác đọc tương ứng. Từ Phase 3, danh tính `detection-engine` cũng được gọi RPC này trước mỗi lượt quét, và không được gọi RPC nào khác của Agent Management ([06.16 mục 10](16-detection-engine-va-luat.md)). Tác vụ xuất dùng cùng RPC; danh tính của nó chốt theo [06.4 việc mở 11](04-luoc-do-su-kien.md). RPC trả một ảnh chụp đầy đủ phạm vi bị chặn sau khôi phục của luồng sự kiện theo [06.1](01-giao-tiep-agent-server.md), gồm Agent, luồng, epoch cụ thể hoặc mọi epoch và hai cận đóng. Dùng hex như 06.4 khi chuyển epoch sang ClickHouse. Phải có dấu hoàn tất, kể cả khi tập rỗng. Không lọc theo nhóm hiện tại của Máy.

API Gateway chuyển tập này trong ngữ cảnh nội bộ của đúng yêu cầu tới Event Search. Không nhận từ trình duyệt, không nhúng trong cursor, không dùng cache hay trả phạm vi cho client. Nếu thiếu, lỗi, vượt giới hạn 1.024 khoảng của lab hoặc không áp dụng được toàn bộ, trả 503 cho phần đọc sự kiện. Event Search áp [06.4 mục 5](04-luoc-do-su-kien.md) trước khi trả dữ liệu và vẫn ghi bằng chứng khi bật kiểm toán.

**Dữ liệu chung.** Mỗi phần tử `items` và phản hồi chi tiết lấy từ cùng dòng logic, có `event_id`, `agent_id`, `hostname`, `class_uid`, `status_id`, `ocsf_version`, `time`, `received_at` và `ingest_time`. Ba mốc trả theo RFC 3339 UTC đến mili giây. Tên rỗng hiển thị “Chưa biết”. Chi tiết đọc thẳng bằng ID có đủ các trường này dù chưa mở danh sách. Không suy giờ ghi kho từ JSON OCSF.

Trên chi tiết Máy, `machines.read` kiểm quyền với bản cài. [06.11 mục 4](../../.scratch/phase-1-danh-tinh/ban-nhap-06-11-dang-ky-agent.md) mô tả các trường lần thấy cuối, lần nhận sự kiện cuối và khoảng thiếu do Agent Management trả. Đọc lần ghi kho cuối còn phải giới hạn theo nhóm lúc nhận sự kiện. Console chỉ tải lần ghi kho cuối khi mở chi tiết và khi người dùng bấm “Làm mới”, không theo nhịp 30 giây của danh sách và chi tiết Máy, vì mỗi lần là một lượt đọc kho tính vào ngân sách truy vấn và kiểm toán đọc của Event Search; **đề xuất của người viết, chưa chốt**. Lỗi kho không làm mất phần hồ sơ và quan sát phiên. Khi tab Tình trạng thu thập hiển thị, tải lại sau mỗi 30 giây, dừng khi tab bị ẩn. Không gửi `session.activity` cho lượt tải nền.

Bộ lọc triển khai gồm `agent_id`, `class_uid`, `time_basis` (`event` hoặc `received`), `from`, `to`, `limit` và `cursor`. Khoảng giờ đóng ở đầu và mở ở cuối. Cursor giữ cận mặc định của trang đầu và khoá sắp xếp giảm dần gồm giờ đã chọn, `event_id`. Mỗi trang kiểm lại phiên, nhóm và phạm vi chặn. Hạn 30 ngày hoặc 200 dòng trả 400 với mã giới hạn tương ứng. Lượt thứ ba của cùng người hay lượt thứ chín của lab một instance trả 429. Quá 30 giây trả 503 với mã `EVENT_QUERY_TIMEOUT`.

Chi tiết chiếu các trường TELEMETRY, ALERT và SCAN theo danh sách cho phép trong 06.4 mục 3. Tên Máy trả ở trường `hostname` của mục chi tiết. `edr` chỉ chiếu `windows_event_id`, `run_as`, `signer_subject`, `item_id`, `tamper_type` và `tamper_process_id` khi có; danh sách con như hash và bằng chứng cũng lọc theo từng trường. Khóa nguồn dùng để đối soát khôi phục và nội dung DLQ nằm trong luồng nội bộ.

### Phần bổ sung Phase 3

Tuyến cảnh báo, bộ lọc và mã lỗi ở [06.19 mục 9.2](19-alert-management.md); tuyến luật ở [06.16 mục 10](16-detection-engine-va-luat.md). Đã chạy: `GET /alerts`, `GET /alerts/summary`, `GET /alerts/{alert_id}`, `POST /alerts/status`, `POST /alerts/export` (`alerts.export`, Administrator và SOC Analyst, có CSRF); sự kiện của cảnh báo bằng `events.read`: `GET /alerts/{alert_id}/events`, `GET /alerts/{alert_id}/matches`; đọc luật bằng `rules.read` (ba vai trò): `GET /rules`, `GET /rules/{rule_id}`, `GET /rules/{rule_id}/scans`, `GET /scans/{scan_id}/matches`; ghi luật bằng `rules.write` (Administrator và SOC Analyst, có CSRF): `POST /rules`, `POST /rules/check`, `POST /rules/{rule_id}/versions`, `POST /rules/{rule_id}/mode`, `POST /rules/{rule_id}/previews`, `POST /rules/{rule_id}/rescans`, `POST /scans/{scan_id}/cancel`, `POST /scans/{scan_id}/resolve`. Phần chung với các tuyến khác:

- `username` có trong `CheckedIdentity` và `AdminActor`. Bên nhận chỉ dùng để hiển thị và ghi lịch sử; mọi quyết định quyền vẫn theo `user_id`, vai trò và phạm vi nhóm.
- Event Search nhận tối đa 50 cặp `event_id` và giờ phát sinh trong một lượt đọc, dùng cho sự kiện của cảnh báo. Giờ phát sinh chỉ thu hẹp chỗ tìm. Quy tắc đọc, phạm vi nhóm, phạm vi chặn và kiểm toán giữ nguyên như đọc một sự kiện. Đọc một sự kiện theo ID cũng nhận giờ phát sinh (`event_time`).
- `POST /alerts/status` và `POST /alerts/export` nhận thân yêu cầu tối đa 32 KiB. Các tuyến ghi luật có thân nhận tối đa 64 KiB (`MaxRuleBody`): truy vấn 8.192 ký tự và mô tả không lọt mức 8 KiB. Các tuyến khác giữ mức 8 KiB.

### Protobuf: API Gateway ↔ Event Search

```proto
syntax = "proto3";

package edr.internal.eventsearch.v1;

import "google/protobuf/timestamp.proto";
import "edr/internal/agentmanagement/v1/agent_administration.proto";

// Mọi lượt đọc kho đi qua cùng quy tắc 06.4 mục 5 và lớp kiểm toán.
service EventSearchService {
  // Tra danh sách, chi tiết theo ID, nhiều sự kiện theo ID kèm giờ (refs) hoặc
  // lần ghi kho cuối của một bản cài (luồng đọc 9.9), sau khi áp ảnh chụp phạm
  // vi chặn và ghi kiểm toán. Với refs, ID không đọc được chỉ vắng mặt trong kết
  // quả, không thành NOT_FOUND; refs rỗng, quá 50 hay có ID, giờ sai, và
  // event_time đi với loại khác event_id đều là INVALID_ARGUMENT.
  // Trả dữ liệu chỉ sau khi bằng chứng kiểm toán đã commit. Lỗi:
  // PERMISSION_DENIED khi vai trò không được tra hoặc actor thiếu phạm vi;
  // INVALID_ARGUMENT khi bộ lọc, khoảng giờ hay cursor sai;
  // RESOURCE_EXHAUSTED khi người dùng đã có hai lượt hoặc lab đã có tám lượt;
  // UNAVAILABLE khi ảnh chụp chặn không đủ (complete=false, khoảng hỏng),
  // kho không đọc được hoặc không ghi được kiểm toán; DEADLINE_EXCEEDED
  // sau 30 giây; NOT_FOUND khi ID thiếu, bị chặn, hết hạn hay ngoài nhóm.
  rpc ReadEvents(ReadEventsRequest) returns (ReadEventsResponse);
  // Đọc Tình trạng thu thập (LLD 9.1 mục 5.2) từ Prometheus. Thiếu số liệu
  // thì trả chặng no_data thay vì lỗi, để đường đọc sự kiện vẫn độc lập.
  // Lỗi PERMISSION_DENIED khi vai trò không được xem hoặc actor vừa có toàn
  // bộ nhóm vừa liệt kê nhóm.
  rpc ReadCollection(ReadCollectionRequest) returns (ReadCollectionResponse);
}

// Một lượt đọc: danh tính đã kiểm, ảnh chụp chặn và đúng một loại truy vấn.
message ReadEventsRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Phạm vi do IAM xác nhận.
  edr.internal.agentmanagement.v1.GetUplinkHoldsResponse holds = 2; // Ảnh chụp riêng cho lượt đọc này.
  oneof query {
    EventFilters filters = 3; // Danh sách có giới hạn và phân trang.
    string event_id = 4; // Chi tiết, ID hex thường đủ 64 ký tự.
    string last_ingest_agent_id = 5; // Bản cài vừa qua kiểm machines.read.
    EventRefs refs = 6; // Sự kiện của một cảnh báo, biết trước ID và giờ (06.19 mục 6.4).
  }
  // Giờ phát sinh của event_id, để kho chỉ tìm ở đúng giờ đó thay vì cả bảng.
  // Chỉ đi cùng event_id. Vắng mặt vẫn đọc được, chỉ chậm hơn.
  google.protobuf.Timestamp event_time = 7;
}

// Tối đa 50 sự kiện đọc theo ID. Trả những sự kiện đọc được, không theo thứ tự
// nào; ID thiếu trong phản hồi là không đọc được.
message EventRefs {
  repeated EventRef items = 1; // Từ 1 tới 50.
}

// Một sự kiện cần đọc.
message EventRef {
  string event_id = 1; // ID hex thường đủ 64 ký tự.
  google.protobuf.Timestamp time = 2; // Giờ phát sinh. Chỉ thu hẹp chỗ tìm, không cấp quyền.
}

// Bộ lọc của danh sách sự kiện.
message EventFilters {
  string agent_id = 1; // Bỏ trống để tra mọi bản cài trong phạm vi.
  uint32 class_uid = 2; // 0 nghĩa là mọi loại.
  string time_basis = 3; // event (mặc định) hoặc received.
  google.protobuf.Timestamp from = 4; // Cận dưới đóng, mặc định 24 giờ trước cận trên.
  google.protobuf.Timestamp to = 5; // Cận trên mở, mặc định giờ của Event Search.
  uint32 limit = 6; // 0 dùng 50, tối đa 200.
  string cursor = 7; // Mốc phân trang mờ, không cấp phạm vi nhóm.
}

// Kết quả đã loại trùng theo ID và đã bỏ sự kiện hết hạn.
message ReadEventsResponse {
  repeated EventItem items = 1; // Tối đa một dòng cho chi tiết, 50 dòng cho refs; rỗng cho lần ghi kho cuối.
  string next_cursor = 2; // Trống khi hết trang.
  google.protobuf.Timestamp last_ingest_at = 3; // Vắng mặt khi bản cài không có sự kiện đọc được.
}

// Một sự kiện logic, lấy bản ghi kho sớm nhất của ID đó.
message EventItem {
  string event_id = 1; // Định danh logic từ kho.
  string agent_id = 2; // Bản cài đã gửi sự kiện.
  string hostname = 3; // Tên lúc nhận lần đầu, rỗng nếu chưa biết.
  uint32 class_uid = 4; // Loại OCSF.
  uint32 status_id = 5; // Kết quả OCSF.
  string ocsf_version = 6; // Phiên bản lược đồ chuẩn hoá.
  google.protobuf.Timestamp time = 7; // Giờ phát sinh.
  google.protobuf.Timestamp received_at = 8; // Giờ nhận.
  google.protobuf.Timestamp ingest_time = 9; // Giờ ghi kho.
  bytes ocsf_json = 10; // JSON chuẩn hoá đã lọc, chỉ có ở chi tiết.
}

// Yêu cầu chỉ mang danh tính đã kiểm; không có trường để truyền PromQL.
message ReadCollectionRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Phạm vi giới hạn nhóm chỉ nhận chặng Agent của nhóm mình.
}

// Bốn chặng của Tình trạng thu thập; chặng ngoài phạm vi thì vắng.
message ReadCollectionResponse {
  CollectionStage normalize = 1; // Đơn vị tồn đọng là lô trên bus.
  CollectionStage storage = 2; // Đơn vị tồn đọng là sự kiện chuẩn hoá trên bus.
  CollectionStage dlq = 3; // Số đếm theo nguồn và mã lỗi, không có dữ liệu gốc.
  CollectionStage agent = 4; // Bản ghi chờ gửi tại Agent theo Status, trong phạm vi nhóm của actor.
}

// Trạng thái và số đo của một chặng.
message CollectionStage {
  string status = 1; // no_data, degraded, slow hoặc normal theo thứ tự 9.1 mục 5.2.
  optional uint64 pending = 2; // Vắng khi thiếu số đo, 0 khi hàng đo được đang trống.
  optional int64 oldest_age_ms = 3; // Tuổi ước lượng theo đồng hồ Prometheus.
  optional int64 destination_error_ms = 4; // Chỉ có trong một chuỗi lỗi đang diễn ra.
  optional double received_per_second = 5; // Lô/giây, chỉ chặng chuẩn hoá.
  optional double normalized_per_second = 6; // Sự kiện/giây, chỉ chặng chuẩn hoá.
  google.protobuf.Timestamp sampled_at = 7; // Mẫu cũ nhất trong các nguồn cần thiết.
  repeated CollectionError errors = 8; // Số đếm theo mã, chỉ chặng DLQ.
  repeated CollectionDeliveryFailure delivery_failures = 9; // Vắng nếu bản Vector chưa xuất bộ đếm ticket 21.
  optional uint64 pending_payload_bytes = 10; // Byte payload chờ gửi, chỉ chặng Agent.
  optional uint64 stale_installations = 11; // Bản cài có Status quá 90 giây, ra khỏi tổng; chỉ chặng Agent.
}

// Số bản ghi DLQ theo topic nguồn và mã lỗi.
message CollectionError {
  string source_topic = 1; // Topic nguồn trong danh sách đã biết.
  string error_code = 2; // Mã đã giới hạn trong hợp đồng chuẩn hoá/ghi kho.
  uint64 count = 3; // Bộ đếm do Vector xuất, có thể đặt lại khi tiến trình khởi động.
}

// Chỉ có mã lỗi hữu hạn của patch Vector; toạ độ phục hồi giữ ở log vận hành.
message CollectionDeliveryFailure {
  string error_code = 1; // DELIVERY_REJECTED hoặc DELIVERY_ERRORED.
  uint64 count = 2; // Số lần giao thất bại trong chặng của Vector.
}
```

### Protobuf: API Gateway ↔ Identity & Access

Khối sau là hợp đồng gRPC nội bộ đang triển khai. `make proto-sync` đối chiếu với `proto/edr/internal/identityaccess/v1/auth.proto`.

```proto
// Xác thực và kiểm phiên trên đường mTLS từ API Gateway tới Identity & Access (06.23).
syntax = "proto3";

package edr.internal.identityaccess.v1;

import "google/protobuf/timestamp.proto";

// Mỗi RPC chỉ cho danh tính mTLS của API Gateway.
service IdentityAccessService {
  rpc Login(LoginRequest) returns (LoginResponse);
  rpc Check(CheckRequest) returns (CheckResponse);
  rpc GetSession(GetSessionRequest) returns (GetSessionResponse);
  rpc RecordActivity(RecordActivityRequest) returns (RecordActivityResponse);
  rpc Logout(LogoutRequest) returns (LogoutResponse);
  rpc ListUsers(ListUsersRequest) returns (ListUsersResponse);
  rpc CreateUser(CreateUserRequest) returns (CreateUserResponse);
  rpc ChangeOwnPassword(ChangeOwnPasswordRequest) returns (ChangeOwnPasswordResponse);
  rpc SetUserRole(SetUserRoleRequest) returns (SetUserRoleResponse);
  rpc LockUser(LockUserRequest) returns (LockUserResponse);
  rpc UnlockUser(UnlockUserRequest) returns (UnlockUserResponse);
  rpc ResetUserPassword(ResetUserPasswordRequest) returns (ResetUserPasswordResponse);
  rpc RevokeUserSessions(RevokeUserSessionsRequest) returns (RevokeUserSessionsResponse);
  rpc DeleteUser(DeleteUserRequest) returns (DeleteUserResponse);
  rpc GetSecurityPolicy(GetSecurityPolicyRequest) returns (GetSecurityPolicyResponse);
  rpc UpdateSecurityPolicy(UpdateSecurityPolicyRequest) returns (UpdateSecurityPolicyResponse);
}

message LoginRequest {
  string username = 1;
  string password = 2;
  string ip = 3;          // IP chuẩn hoá từ kết nối HTTPS.
  string request_id = 4;  // UUID do Gateway cấp để nối dấu vết.
}

message LoginResponse {
  bytes session_token = 1; // 32 byte; chỉ Gateway dùng để đặt cookie.
  Session session = 2;
}

message Session {
  string user_id = 1;
  string role = 2;
  bool password_change_required = 3;
  bytes csrf_token = 4; // 32 byte độc lập với mã phiên.
  google.protobuf.Timestamp idle_expires_at = 5;
  google.protobuf.Timestamp absolute_expires_at = 6;
}

// Ngữ cảnh Gateway quan sát và đối chiếu với tuyến do server đăng ký.
message SessionRequest {
  bytes session_token = 1;  // Giải mã cookie; có thể trống nếu không có phiên.
  string ip = 2;
  string method = 3;
  string route_template = 4; // Mẫu tuyến đã khớp; không gồm query hoặc giá trị ID.
  bytes csrf_token = 5;
  string origin = 6;
  string request_id = 7;
}

message CheckRequest {
  SessionRequest session = 1;
}

enum CheckDecision {
  CHECK_DECISION_UNSPECIFIED = 0;
  CHECK_DECISION_ALLOWED = 1;
  CHECK_DECISION_SESSION_INVALID = 2;
  CHECK_DECISION_FORBIDDEN = 3;
  CHECK_DECISION_CSRF_INVALID = 4;
  CHECK_DECISION_PASSWORD_CHANGE_REQUIRED = 5;
}

message CheckResponse {
  CheckDecision decision = 1;
  CheckedIdentity identity = 2; // Chỉ có khi được phép; dùng cho RPC đích.
}

message CheckedIdentity {
  string user_id = 1;
  string role = 2;
  bool all_groups = 3;
  string ip = 4;
  string action = 5; // Identity & Access suy ra từ phương thức và mẫu tuyến.
  repeated string group_ids = 6; // Phạm vi cụ thể khi all_groups là false.
  string username = 7; // Tên đăng nhập của phiên, chỉ để hiển thị và ghi lịch sử; không cấp quyền.
}

message GetSessionRequest {
  SessionRequest session = 1;
}

message GetSessionResponse {
  Session session = 1;
}

message RecordActivityRequest {
  SessionRequest session = 1;
}

message RecordActivityResponse {}

message LogoutRequest {
  SessionRequest session = 1;
}

message LogoutResponse {}

// Chiếu các cột được trả về bảng Người dùng; mật khẩu và hash chỉ lưu ở IAM.
message User {
  string user_id = 1;
  string username = 2;
  string role = 3;
  bool password_change_required = 4;
  google.protobuf.Timestamp created_at = 5;
  bool manually_locked = 6;
  google.protobuf.Timestamp locked_until = 7;
  google.protobuf.Timestamp deleted_at = 8;
}

message ListUsersRequest {
  SessionRequest session = 1;
  int32 limit = 2; // 0 dùng mặc định; các trang lấy theo cursor của IAM.
  string cursor = 3;
}

message ListUsersResponse {
  repeated User items = 1;
  string next_cursor = 2; // Rỗng ở trang cuối.
}

message CreateUserRequest {
  SessionRequest session = 1;
  string username = 2;
  string role = 3;
  string temporary_password = 4; // Nhập bởi Administrator, chỉ gửi trên mTLS.
}

message CreateUserResponse {
  User user = 1;
}

message ChangeOwnPasswordRequest {
  SessionRequest session = 1; // Tài khoản đích lấy từ phiên đã kiểm.
  string current_password = 2;
  string new_password = 3;
}

message ChangeOwnPasswordResponse {}

// Lệnh quản trị gửi ngữ cảnh phiên để IAM kiểm lại quyền trong giao dịch.
// user_id là UUID đích từ đường dẫn HTTPS, độc lập với người thực hiện.
message SetUserRoleRequest {
  SessionRequest session = 1;
  string user_id = 2;
  string role = 3; // Vai trò mới theo danh sách của 06.23.
}
message SetUserRoleResponse {}

message LockUserRequest {
  SessionRequest session = 1;
  string user_id = 2;
}
message LockUserResponse {}

message UnlockUserRequest {
  SessionRequest session = 1;
  string user_id = 2;
}
message UnlockUserResponse {}

message ResetUserPasswordRequest {
  SessionRequest session = 1;
  string user_id = 2;
  string temporary_password = 3; // Do Administrator nhập, chỉ đi qua mTLS.
}
message ResetUserPasswordResponse {}

message RevokeUserSessionsRequest {
  SessionRequest session = 1;
  string user_id = 2;
}
message RevokeUserSessionsResponse {}

message DeleteUserRequest {
  SessionRequest session = 1;
  string user_id = 2;
}
message DeleteUserResponse {}

// Cấu hình bảo mật dùng chung cho Login, Check và các thao tác mật khẩu.
// version tăng sau mỗi lần ghi để hai người sửa cùng lúc không ghi đè mù.
message SecurityPolicy {
  int64 version = 1;
  int32 min_password_length = 2;        // Đếm theo Unicode code point, từ 12 đến 64.
  bool require_uppercase = 3;
  bool require_lowercase = 4;
  bool require_digit = 5;
  bool require_special_character = 6;
  int32 max_password_age_days = 7;      // 0 là tắt hết hạn mật khẩu.
  int32 password_history_count = 8;     // 0 là không giữ lịch sử.
  int32 failed_login_limit = 9;
  int32 temporary_lock_seconds = 10;
  int32 max_concurrent_sessions = 11;
  int32 idle_timeout_seconds = 12;
  int32 absolute_timeout_seconds = 13;
  repeated string allowed_admin_cidrs = 14; // CIDR IPv4/IPv6 đã chuẩn hoá và sắp xếp.
}

message GetSecurityPolicyRequest {
  SessionRequest session = 1;
}

message GetSecurityPolicyResponse {
  SecurityPolicy policy = 1;
}

// policy.version là phiên bản người sửa đã đọc; IAM từ chối nếu đã có bản mới hơn.
message UpdateSecurityPolicyRequest {
  SessionRequest session = 1;
  SecurityPolicy policy = 2;
}

message UpdateSecurityPolicyResponse {
  SecurityPolicy policy = 1; // Bản đã commit với version mới.
}
```

## 4. Kiểm toán, outbox và thu hồi khẩn cấp

Thư viện Go dùng chung đề xuất `audit.Write(ctx, tx, event)` với giao dịch của nơi sở hữu dữ liệu. Audit có ID do server tạo, giờ server tới giây, service, loại sự kiện, loại và ID người thực hiện, IP hoặc Agent ID, hành động, đối tượng, kết quả và mã lý do lỗi. Request ID có thể dùng để nối log. ID đối tượng lưu trong trường dành cho nghiệp vụ, số sê-ri đã chuẩn hoá dùng làm ID khi đối tượng là chứng chỉ. Lý do quản trị đã xác thực lưu riêng với mã lỗi. Dữ liệu nhập tự do, mật khẩu, hash mật khẩu, cookie, token CSRF, token đăng ký, khoá và bí mật mã gỡ không đi vào hạ tầng log. Dùng mã lý do định sẵn; trường đăng nhập không xác thực không gán người thực hiện là người dùng chỉ dựa vào tên họ gửi. Tiến trình ghi sự kiện bật kiểm toán trước sẵn sàng và tắt kiểm toán khi dừng có kiểm soát. Ghi thất bại ở hai mốc này phát sinh sự cố vận hành; đề xuất readiness chưa lên nếu ghi mốc bật thất bại.

| Đường thực thi | Trình tự giao dịch và phản hồi |
| --- | --- |
| Danh sách hoặc chi tiết sự kiện khi bật kiểm toán (Phase 2, Q17) | Event Search chạy truy vấn chỉ đọc có giới hạn. Giữ kết quả đến khi commit bằng chứng. Ghi lỗi thì trả 503, không gửi bất kỳ dòng nào, ghi log và metric an toàn. |
| Thành công thông thường | Khoá/kiểm điều kiện, ghi thay đổi, thêm audit, commit, trả. Khi INSERT audit lỗi, rollback cả nghiệp vụ, trả 503 và tăng log/metric. Không cấp phiên, tài khoản, token hoặc chứng chỉ trước commit. |
| Thất bại nghiệp vụ hoặc bị từ chối | Rollback giao dịch nghiệp vụ, ghi audit thất bại bằng giao dịch riêng. Nếu audit thất bại, báo vận hành và vẫn từ chối. Nơi phát sinh quyết định ghi bằng chứng. |
| Sai mật khẩu hoặc khoá tạm | Cập nhật bộ đếm, vô hiệu phiên và thêm outbox nếu vượt ngưỡng. Dùng savepoint trước ghi audit. Nếu INSERT audit lỗi, rollback tới savepoint rồi commit phần chống thử sai và outbox. Nếu không thể commit DB hoặc outbox, danh tính vẫn bị từ chối; báo lỗi vận hành vì chưa bảo toàn cập nhật. |
| Hết phiên | Chuyển một lần sang trạng thái hết hạn theo điều kiện DB và ghi audit. Lỗi audit giữ từ chối phiên và báo vận hành; việc không cập nhật được trạng thái cũng không cho phép qua mốc hạn. |
| Thu hồi khẩn cấp | Quy trình riêng bên dưới, chỉ áp dụng khi đúng quyền, có lý do và lưu bền được quyết định cùng audit hoặc bằng chứng dự phòng. |

Với tra cứu Phase 2, bằng chứng gồm người dùng đã kiểm, ID yêu cầu, hành động, bộ lọc đã kiểm hoặc ID sự kiện, khoảng giờ áp dụng và số dòng trả về, kể cả kết quả rỗng. Không chép nội dung sự kiện, protobuf hoặc DLQ vào kiểm toán. Đề xuất lưu bằng chứng ở PostgreSQL của Event Search qua thư viện chung với quyền chỉ thêm. Tách giao dịch này khỏi câu SELECT trên ClickHouse. Không truyền dần kết quả trước khi lưu bằng chứng.

Outbox thuộc database ghi quyết định, gồm ID lần phát sinh duy nhất, loại sự kiện, thời điểm, đối tượng và nội dung được phép. Áp dụng ở Identity & Access khi khoá tài khoản, và ở Agent Management khi đăng ký mới, thay thế hoặc phát hiện nhân bản theo 06.11. Worker lấy các dòng chưa gửi, phát vào topic `alert`, đánh dấu đã gửi sau xác nhận của Redpanda. Khi nhiều worker, chiếm dòng trong thời gian xử lý theo khoá hàng hoặc lease có hạn. Khi crash sau xác nhận trước đánh dấu, lần gửi lại giữ cùng ID phát sinh. Hai lần khoá khác nhau có ID khác. Bên nhận loại trùng theo ID lần phát sinh ([06.19 mục 3](19-alert-management.md)). Từ Phase 3, outbox lưu thêm nhóm và tên Máy (Agent Management) hoặc tên đăng nhập (Identity & Access) trong giao dịch ra quyết định, và bản tin theo khuôn OCSF 2004 chung ([06.19 mục 3.2](19-alert-management.md)). [ADR 0005](../adr/0005-outbox-cho-canh-bao-quan-tri-va-dang-ky.md)

**Thu hồi khẩn cấp.** Agent Management xác thực lại biên mTLS, thao tác từ ngữ cảnh đã kiểm, chuỗi Máy → Agent → chứng chỉ và nhóm thật. Administrator chọn lý do thuộc danh sách `suspected_key_exposure`, `confirmed_key_exposure`, `other_security_incident`. Không áp dụng ngoại lệ khi thiếu quyết định `Check` hoặc khi duyệt thay thế. Khoá hàng chứng chỉ, tạo một ID kiểm toán cho lần thu hồi và ghi quyết định. Nếu chứng chỉ đã bị thu hồi, trả trạng thái đã thu hồi theo hợp đồng 06.11, giữ bằng chứng của lần thu hồi ban đầu. Thử ghi audit sau savepoint. Nếu lỗi, rollback tới savepoint và lưu bằng chứng dự phòng gồm cùng ID, người thực hiện, IP, thời điểm, Máy, Agent, số sê-ri, lý do, kết quả. Commit quyết định và bằng chứng trong cùng giao dịch. Nếu bước dự phòng hoặc commit lỗi, rollback và trả 503. Nếu commit bằng đường dự phòng, trả kết quả thu hồi, phát log/metric không chứa bí mật. Agent Gateway đón trạng thái qua cơ chế thu hồi của 06.11, đóng phiên liên quan, từ chối mở phiên lại và tải gói bằng chứng chỉ thu hồi khi danh sách đã cập nhật.

**Phục hồi.** Worker đọc bằng chứng chưa phục hồi trong database Agent Management, khoá hàng bằng chứng, thực thi `INSERT INTO audit_events (...) VALUES (...) ON CONFLICT DO NOTHING` rồi đánh dấu phục hồi trong cùng giao dịch. Audit ID được cấp trước lần thu hồi, có khoá duy nhất và dùng lại trong mọi lượt phục hồi. Runtime không đọc bảng audit, kể cả dùng `RETURNING`. SQL minh hoạ dùng `ON CONFLICT DO NOTHING` không nêu conflict target để tránh đòi `SELECT` trên cột ID; bảng audit chỉ có khoá duy nhất là ID. Nếu audit hoặc đánh dấu lỗi thì rollback, giữ bằng chứng để thử lại.

**Quyền.** Mỗi database độc lập. Role migration sở hữu database/schema/bảng và cấp đúng quyền sau mỗi migration, kể cả đối tượng Phase 0. Tiến trình và lệnh quản trị dùng role runtime với `CONNECT`, `USAGE` schema, quyền nghiệp vụ theo bảng và chỉ `INSERT` trên bảng kiểm toán, không dùng `RETURNING` trên đó. Audit ID do service cấp nên không cần cấp sequence cho audit. Thu hồi `CONNECT` của `PUBLIC` và quyền tạo trong schema. Runtime không là thành viên role migration, không đọc chéo DB, không thể tự cấp quyền đọc, sửa, xoá, truncate hoặc DDL trên audit. [ADR 0002](../adr/0002-database-va-role-rieng-cho-tung-service.md) · [ADR 0009](../adr/0009-tach-role-migration-va-runtime.md) · [PostgreSQL 16 GRANT](https://www.postgresql.org/docs/16/sql-grant.html)

## 5. Kiểm thử trước triển khai

| Giao diện kiểm | Kịch bản | Dấu hiệu đạt |
| --- | --- | --- |
| Phase 2, ba vai trò | Giới hạn nhóm trong fixture. Thử truy vấn theo ID trực tiếp, cursor cũ sau khi đổi quyền, Máy chuyển nhóm và phạm vi bị chặn sau khôi phục. | Cùng phạm vi cho danh sách, đếm và chi tiết. Không lộ sự kiện cũ sang nhóm mới hay nội dung DLQ. |
| Phase 2, đọc theo ID | Mở thẳng ID đã phát lại, không tải danh sách trước. Thử lại sau khi đổi tên và hết TTL. | Tên và ba mốc khớp dòng logic đầu tiên, có JSON được phép. Đến hạn trả 404 và loại khỏi lần ghi kho cuối. |
| Phase 2, phạm vi chặn | Làm lỗi RPC, bỏ dấu hoàn tất, gửi phạm vi giả từ client và thử tập rỗng hợp lệ. Gọi RPC bằng danh tính khác API Gateway. | Lỗi hoặc thiếu dấu hoàn tất trả 503, không lộ số đếm. Bỏ dữ liệu giả, tập rỗng hợp lệ vẫn kiểm nhóm và TTL. Danh tính khác bị từ chối. |
| Phase 2, lỗi ghi audit | Bật kiểm toán, làm hỏng ghi bằng chứng cho danh sách và chi tiết. | 503 trước khi gửi dòng đầu. Khi phục hồi, mở lại có bằng chứng và số dòng đúng. |
| Phase 2, số liệu | Gửi PromQL, kiểm phản hồi bị giới hạn nhóm, để tab tải nền đến hết hạn. | Từ chối truy vấn tuỳ ý. Không lộ số tổng bị hạn chế, không kéo dài phiên. |
| CLI và PostgreSQL | Init lặp, init đồng thời, restart và gây lỗi audit; recover khi IP bị chặn hoặc tài khoản khoá; gọi CLI thiếu uỷ quyền OS. | Chỉ lần init đầu commit, giữ mật khẩu, khôi phục có audit, mật khẩu tạm cần đổi, gọi trái phép không chạm database. |
| HTTPS phiên | Mật khẩu 64 ký tự, mật khẩu cũ sai, mật khẩu tạm/hết hạn, bốn đăng nhập cạnh tranh, đổi IP, 30 phút idle và 12 giờ tuyệt đối theo đồng hồ thử. | Ba phiên đủ chỗ; phiên hết hạn trả 401 tại biên; phiên hạn chế chỉ đổi mật khẩu; thay hash hoặc quản trị tài khoản loại cookie cũ tại lần kiểm tiếp theo. |
| HTTPS quyền và mTLS | Ba vai trò gọi trực tiếp tuyến quản trị, kèm header tự khai; thử CSRF thiếu/sai, Origin sai, nhóm không khớp; ngắt Identity & Access; gửi từ Agent Gateway vào RPC quản trị. | 403 giữ phiên, 503 không dispatch; phạm vi áp vào hàng dữ liệu thật; RPC trái danh tính bị từ chối. Tuyến hợp lệ chạy trên 443. |
| HTTPS cấu hình và cạnh tranh | Hai Administrator đồng thời khoá, xoá hoặc hạ quyền nhau; một người thử gạt CIDR của IP mình kèm header giả. | Tối đa một thao tác loại quyền thành công; còn ít nhất một Administrator đủ điều kiện; IP lấy từ kết nối; audit ghi đúng người. |
| Web Console | Hai tab, tab Máy tải mỗi 30 giây; bấm Làm mới sau 20 phút ở một thử nghiệm; vượt hạn tối đa ở thử nghiệm khác. | GET nền không gia hạn; bấm thật gửi POST hoạt động và tạo mốc idle mới; GET/POST sau hạn đều 401; phiên Agent không đổi. |
| PostgreSQL và Redpanda | Gây lỗi audit khi login đúng, tạo tài khoản, tạo token, đăng ký và duyệt; sai lần thứ năm khi audit lỗi; crash trước gửi và sau ACK. | Hoàn tác thao tác thường; khoá tạm và outbox vẫn commit khi có thể; gửi bù, ID phát lại giữ nguyên; hai lần khoá khác ID. |
| PostgreSQL và đường thu hồi | Thu hồi với audit lỗi, tiếp đến cả nơi dự phòng cũng lỗi; chạy phục hồi hai lần, kể cả crash giữa thêm audit và đánh dấu. | Trường hợp đầu commit cùng bằng chứng, trường hợp sau rollback và báo 503, phục hồi thêm đúng một bản ghi. |
| Cấp quyền và vệ sinh dữ liệu | Kết nối bằng role runtime sau tạo mới/nâng cấp; thử đọc, sửa, xoá, truncate, ALTER audit, đổi role migration và kết nối database khác. Thu log, metric, audit trong mọi ca với giá trị bí mật thử. | Runtime chỉ thêm audit, mọi thao tác bị cấm bị từ chối. Không thấy giá trị thử trong log, metric hay audit. |

Bảng trên là ca nghiệm thu cần hiện thực ở các ticket phụ thuộc. Kiểm hợp đồng trong bước review được ghi bên dưới.

## 6. Việc còn mở

| # | Nội dung và nơi xác nhận |
| --- | --- |
| 1 | **Đã chốt** (người dùng, 19/12/2026) 04.3, 06.23 và phần bổ sung 06.11, 06.1 cho Phase 1. Đã đưa 06.23 vào danh mục LLD. |
| 2 | Cần tài liệu yêu cầu và tiêu chuẩn áp dụng để đối chiếu quyền từng thao tác, tham số mật khẩu, IP, thời hạn phiên, chi tiết kiểm toán và yêu cầu bằng chứng. |
| 3 | **Đã chốt** (người dùng, 19/12/2026) ánh xạ RPC/tuyến, CSRF, hoạt động người dùng, hành vi mật khẩu hết hạn, mốc áp dụng chính sách với phiên và mặc định lab. Đo Argon2id và đối chiếu cách giao quyền OS cho khôi phục trước khi dùng ở môi trường triển khai. |
| 4 | Quyền đọc, tìm, xuất, xoá kiểm toán qua Identity & Access khi mỗi service giữ database riêng, ghi kiểm toán cho thao tác xoá, thời hạn lưu 365 ngày theo 04.3 mục 12.2, và cảnh báo dung lượng thuộc việc 3.5. **Đã chốt** (người dùng, 23/12/2026, Q19 Phase 3): gom một bản về Identity & Access qua topic riêng, bản gốc giữ tại chỗ, chỉ Administrator xem và xuất ([ADR 0014](../adr/0014-gom-ban-ghi-kiem-toan-ve-identity-access.md)). Còn mở: khuôn bản tin, bản ghi có trước nâng cấp, xoá theo hạn và ghi kiểm toán việc xoá; viết thành phần bổ sung của tài liệu này trước khi làm. |
| 5 | Hợp đồng bên nhận dùng ID lần phát sinh để loại bản gửi lại chốt trước việc 3.2. **Đã chốt** (người dùng, 22/12/2026): sổ bản tin của Alert Management, 06.19 mục 3. |
| 6 | **Đã đưa vào bản nháp, chưa chốt** Phiên hạn chế được gọi `session.logout` ngoài `password.change_own` (mục 1.2). Techlead xác nhận khi review mã ticket 08. |
| 7 | **Đã đưa vào bản nháp, chưa chốt** Giới hạn trên của cấu hình bảo mật do người viết đề xuất để chặn giá trị vô nghĩa: tuổi mật khẩu 3650 ngày, lịch sử 24, ngưỡng sai 100, khoá tạm 86400 giây, 100 phiên đồng thời, hạn phiên 604800 giây, 64 dải CIDR. Cần đối chiếu doc 03 rồi ghi vào OpenAPI. |
| 8 | Lượt dọn phiên hết hạn chạy nền để ghi `session.expire` cho phiên không còn truy cập. Phase 1 chưa làm; cần quyết định trước khi có báo cáo phiên hoặc xuất kiểm toán (việc 3.5). |
| 9 | **Đã chốt** quyền và thứ tự ghi kiểm toán Phase 2 (người dùng, 19/12/2026, Q8, Q17, Q28 của kế hoạch Phase 2). **Đã đưa vào bản nháp, chưa chốt** tên tuyến, mã hành động, hợp đồng RPC (gồm `GetUplinkHolds`) và cách lưu bộ lọc cùng số dòng ở Event Search. Ticket 09 đã triển khai OpenAPI, migration và kiểm thử lỗi ghi ở đường đọc sự kiện. Các tên hợp đồng vẫn theo bản nháp. `GetUplinkHolds` theo dõi chung với khôi phục ở [06.1 việc mở 15](01-giao-tiep-agent-server.md). **Cuối Phase 2 (ticket 20, 20/12/2026):** Tuyến, mã hành động và RPC chạy qua `make lab-events` và `make lab-console` (ticket 14, 20); tên vẫn theo bản nháp, chưa chốt. |
| 10 | **Đã đưa vào bản nháp, chưa chốt** Nguồn phạm vi nhóm cho fixture nghiệm thu Phase 2 (ticket 14): bảng `iam_user_group_scope` chỉ đọc với runtime, chỉ lab ghi. Cần quyết định trước khi có quản lý phạm vi thật: tuyến và quyền gán nhóm, kiểm toán thay đổi phạm vi, cách thu hồi phiên đang mở khi phạm vi hẹp lại (hiện `Check` đọc lại ở mỗi yêu cầu nên phạm vi mới có hiệu lực ngay). **Cuối Phase 2 (ticket 20, 20/12/2026):** Fixture dùng trong `make lab-events` và `make lab-console`. Quản lý phạm vi nhóm thật chưa gắn phase. **Lượt sửa cuối (quyết định điều phối, 20/12/2026):** `Check` chỉ đọc bảng khi cấu hình `EDR_IDENTITY_ACCESS_GROUP_SCOPE_FIXTURE=true`; mặc định tắt trong sản phẩm, chỉ override của `lab-events` và `lab-console` bật, tiến trình ghi cảnh báo khi bật. Việc mở này vẫn mở. |
| 11 | **Đề xuất của người viết, chưa chốt** Băm Argon2id khi đang giữ khoá ghi. `ChangeOwnPassword` và `ResetUserPassword` so mật khẩu mới với hash hiện tại và tối đa `password_history_count` hash cũ (`passwordWasUsed`) bên trong giao dịch đã khoá: tự đổi giữ khoá ghi hàng tài khoản, đặt lại giữ khoá ghi hàng cấu hình bảo mật. Mỗi lần so là một phép Argon2id theo mục 2.2 và không qua giới hạn số phép băm song song. Với lịch sử tối đa 24, một lần đặt lại có thể giữ khoá hàng cấu hình qua khoảng 25 phép băm, trong lúc `Check` và `Login` (khoá chia sẻ trên hàng này) phải chờ; khi máy tải nặng, `Check` dễ vượt hạn 5 giây của API Gateway. Lệnh khôi phục Administrator (mục 2.1) gọi cùng hàm khi giữ khoá hàng cấu hình, nhưng chạy từ CLI bảo trì. Hướng sửa như `Login` ở mục 2.2: đọc hash và lịch sử, băm ngoài khoá, khi lấy khoá thì so lại thế hệ xác thực và hash đã dùng, tính lại nếu đã đổi. Việc này đổi luồng ghi mật khẩu nên Techlead quyết. Nguồn: lượt sửa cuối Phase 2, mục 11 (20/12/2026), sau code review Phase 2 cùng ngày; phần khoá của `Check` đã sửa theo dòng Thay đổi 20/12/2026, mục (6). |

## 7. Kiểm tra bản nháp 19/12/2026

- Chạy `uvx --from 'openapi-spec-validator==0.7.2' openapi-spec-validator .scratch/phase-1-danh-tinh/06-23-openapi.yaml`, nhận `OK`. Đọc YAML bằng PyYAML và kiểm 15 thao tác có mã hành động/RPC khớp bảng, các tuyến đọc và tuyến đăng nhập có kiểu bảo mật theo vai trò của tuyến, các tuyến phiên có 401 và 403, mọi tuyến ghi có phiên dùng đồng thời cookie và CSRF. Kiểm liên kết tương đối tồn tại và số cột mỗi dòng trong các bảng Markdown.
- Chạy `docker run --rm -d --network none -e POSTGRES_HOST_AUTH_METHOD=trust postgres:16.16-alpine` với container tạm không công bố cổng. Tạo hai database mẫu `iam` và `am`, hai cặp role migration/runtime, thu hồi `CONNECT` khỏi `PUBLIC`. Từ máy chủ, chạy hai lần lệnh dưới đây với `db=iam, iam=true` rồi `db=am, iam=false`, trong đó `ticket_pg` là ID container tạm.

  ```sh
  docker exec -i "$ticket_pg" psql -X -v ON_ERROR_STOP=1 \
    -U "${db}_migration" -d "$db" -v "migration_role=${db}_migration" \
    -v "runtime_role=${db}_runtime" -v "identity_access=$iam" \
    < .scratch/phase-1-danh-tinh/06-23-postgresql.sql
  ```

- Cả hai nhánh DDL chạy được. Đăng nhập bằng từng role runtime, `INSERT` audit được; `SELECT`, `UPDATE`, `DELETE`, `TRUNCATE`, `ALTER TABLE` audit, `SET ROLE` migration và kết nối database kia đều bị PostgreSQL từ chối.
- Dùng hai kết nối runtime chạy giao dịch mẫu với `SELECT version FROM iam_security_policy FOR UPDATE`. Hai lần init để lại một tài khoản. Hai Administrator khoá chéo để lại đúng một tài khoản quản trị hoạt động.
- Đặt `CHECK (false) NOT VALID` tạm trên bảng audit để gây lỗi INSERT. Thử thu hồi trên hai hàng chứng chỉ mẫu. Hàng `aa` commit cùng bằng chứng. Hàng `bb` cũng bị làm hỏng bước ghi dự phòng và rollback. Bỏ điểm gây lỗi rồi chạy phục hồi hai lần, cả hai lần dùng cùng ID và `ON CONFLICT DO NOTHING`; truy vấn bằng role sở hữu bảng xác nhận chỉ một bản ghi. Trong database Identity & Access, thử chèn audit lúc khoá tạm với cùng điểm gây lỗi. Sau rollback đến savepoint và commit, bộ đếm bằng 5, hạn khoá còn hiệu lực, outbox có một dòng.
- Đã dừng container tạm. Các kết quả SQL kiểm schema, khoá và savepoint với dữ liệu mẫu. Ca qua HTTPS/gRPC, kiểm nâng cấp volume, báo cáo log thực tế và gửi bù Redpanda cần chạy khi có triển khai Phase 1.
