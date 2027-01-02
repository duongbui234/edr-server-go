# 06.23 · Danh tính và quản trị

**Trạng thái** Đã chốt cho triển khai backend và Web Console Phase 1 (người dùng, 19/12/2026). Phần Phase 2 đã duyệt (Techlead, theo người dùng, 20/12/2026); các đề xuất còn ghi “chưa chốt” vẫn chờ quyết định riêng. Mục 8 (kiểm toán gom, Phase 3) đã duyệt (người dùng, 24/12/2026). HLD cha là 04.3 v0.11, mục 9.8–9.9, 11.5 và 18. Xem [hồ sơ cập nhật 04.3](../../.scratch/phase-1-danh-tinh/de-xuat-thay-doi-04-3.md).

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

**Thay đổi 24/12/2026** Phần bổ sung Đợt 4 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md), trang Kiểm toán, theo [ADR 0014](../adr/0014-gom-ban-ghi-kiem-toan-ve-identity-access.md) và vòng hỏi (người dùng, 24/12/2026): chép cả bản ghi cũ, chưa xoá theo hạn, thêm lượt dọn phiên hết hạn, xuất CSV. (1) Mục 8 mới: đường gom, khuôn bản tin topic `audit`, lược đồ, mốc đầy đủ, tuyến và RPC, lượt dọn phiên, triển khai và ca kiểm thử. Phần ngoài bốn quyết định trên chưa chốt. (2) Việc mở 4 và 8 đánh dấu quyết định; thêm việc mở 12. Sửa theo: mục 6, mục 8. Chưa sửa theo: 04.3 mục 8.1 và 9.8, 06.4 mục 1, ADR 0014, CODING_STANDARDS, GLOSSARY, khối Protobuf và bảng tuyến ở mục 3; sửa sau khi người dùng duyệt (mục 8.11).

**Thay đổi 24/12/2026** **Đã chốt** (người dùng, 24/12/2026): duyệt mục 8. (1) Sửa theo: 04.3 mục 9.8 và 12.1 (bảng topic; dòng trên ghi nhầm là mục 8.1), 06.4 mục 1, ADR 0014, `CODING_STANDARDS.md`, GLOSSARY, mục 8.11. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên, trừ khối Protobuf và bảng tuyến ở mục 3, gộp cùng mã ở ticket 21 và 25.

**Thay đổi 24/12/2026** Ticket 21 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md) (người dùng, 24/12/2026: duyệt mục 8, code từ ticket 21): `GET /audit` và trang `/audit` chạy với bản ghi của Identity & Access, kể cả bản ghi có từ trước khi nâng cấp. (1) Khối Protobuf mục 3 có `ListAuditRecords`. (2) **Đề xuất của người viết, chưa chốt**: khuôn của bộ lọc và trang dừng sớm khi `details` quá 2 MiB (mục 8.7). Sửa theo: mục 1.1, 3, 8.7, [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml), dòng Hiện trạng của 04.3 mục 9.8. Chưa sửa theo: `sources`, `complete_until`, `rejected_count` và `POST /audit/export` ở mục 8.7 (ticket 22, 24, 25).

**Thay đổi 24/12/2026** Ticket 22 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md) (người dùng, 24/12/2026: duyệt mục 8, code từ ticket 21): topic `audit`, hàng chờ và vòng gửi của Agent Management, bên đọc và `audit_archive_reject` của Identity & Access, số bản bị từ chối trên trang. (1) `ListAuditRecordsResponse.rejected_count` là số 4, đếm cả bảng, không theo bộ lọc; số 3 và 5 để trống tới khi có mốc đầy đủ. Sửa theo: khối Protobuf ở mục 3, 04.3 mục 9.8 và 12.1. Chưa sửa theo: không có. (2) **Đề xuất của người viết, chưa chốt:** cùng vị trí và cùng thân thì không thêm dòng `audit_archive_reject` thứ hai, để đọc lại topic không làm số bản bị từ chối tăng; bên đọc không tham gia `/readyz`, để đăng nhập vẫn chạy khi việc gom bị kẹt. Sửa theo: mục này. Chưa sửa theo: mục 8.6.

**Thay đổi 24/12/2026** Ticket 23 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md) (người dùng, 24/12/2026: duyệt mục 8, code từ ticket 21): hàng chờ và vòng gửi của Detection engine, Alert Management, Event Search và `edr-dlq`; danh tính `event-search`; lệnh `edr-dlq audit-flush`, `make lab-up` chạy lệnh đó. (1) Số đo cỡ bản ghi ở mục 8.2; thêm việc mở 13. Sửa theo: mục 6, 8.2, 8.4, 04.3 mục 9.8, 06.4 mục 1, 06.16 mục 12, 06.19 mục 9.2. Chưa sửa theo: không có. (2) **Đề xuất của người viết, chưa chốt:** Event Search tắt kiểm toán thì không chạy vòng gửi và không đòi `EDR_KAFKA_*`; service này không `depends_on` `redpanda-config`. Sửa theo: mục 8.4. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 24 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md) (người dùng, 24/12/2026: duyệt mục 8, code từ ticket 21): mốc đầy đủ, bảng `audit_source` và dòng **Đầy đủ tới**. (1) Mốc tính bằng ba câu theo thứ tự thay cho một câu, để giao dịch commit đúng lúc tính không lọt khỏi mốc. Sửa theo: mục 8.5. Chưa sửa theo: không có. (2) `ListAuditRecordsResponse` thêm `sources` và `complete_until`. Sửa theo: mục 3, 8.5, 04.3 mục 9.8. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 25 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md) (người dùng, 24/12/2026: duyệt mục 8, code từ ticket 21): `POST /audit/export` và nút **Xuất CSV**. (1) Khối Protobuf mục 3 có `ExportAuditRecords`. Sửa theo: mục 3, [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml), dòng Hiện trạng của 04.3 mục 9.8. Chưa sửa theo: không có. (2) **Đề xuất của người viết, chưa chốt:** trần cỡ `details` của một tệp, tiêu đề cột và hạn của luồng. Sửa theo: mục 8.7. Chưa sửa theo: không có. (3) OpenAPI nháp bổ sung `sources`, `complete_until` còn sót ở ticket 24.

**Thay đổi 24/12/2026** Ticket 26 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md) (người dùng, 24/12/2026: duyệt mục 8, code từ ticket 21): lượt dọn phiên hết hạn. (1) Câu đóng phiên dùng CTE `MATERIALIZED` thay cho `IN (SELECT …)` để lô không vượt 100; lượt chạy thêm một lần lúc khởi động, đi hết số phiên quá hạn, mỗi lô có hạn 10 giây. Sửa theo: mục 8.8, dòng Hiện trạng của 04.3 mục 9.8. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 27 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md) (người dùng, 24/12/2026: duyệt mục 8, code từ ticket 21): liên kết **Lịch sử kiểm toán** trên Web Console. (1) Liên kết có ở trang chi tiết cảnh báo, trang chi tiết luật, ngăn chi tiết Máy (theo Agent ID của bản cài hiện hành) và mỗi dòng của trang Người dùng. Sửa theo: dòng Hiện trạng của 04.3 mục 9.8; mục 8.7 đã đúng. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 28 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md) (người dùng, 24/12/2026: duyệt mục 8, code từ ticket 21): sửa theo code review cuối Đợt 4. (1) Tệp CSV chặn công thức cả sau `;`, tab và xuống dòng ở giữa ô. (2) Trang nói khoảng giờ của tệp khi không chọn giờ nào. (3) **Đề xuất của người viết, chưa chốt:** bản ghi cũ chép lúc nâng cấp có `queued_at` bằng `occurred_at`; mỗi bản API Gateway chạy tối đa 2 lượt xuất. Sửa theo: mục 8.3, 8.5, 8.7, 8.10. Chưa sửa theo: không có.

**Thay đổi 24/12/2026** Ticket 29 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md), theo [LLD 9.9 mục 10](09-09-tra-cuu-nang-cao.md) đã duyệt (người dùng, 24/12/2026). (1) Hai hành động mới `saved_queries.write`, `events.export`. (2) Tuyến tìm, truy vấn đã lưu, xuất tệp và cây tiến trình; thân tối đa 64 KiB. Sửa theo: mục 1.2, 3. Chưa sửa theo: khối Protobuf mục 3 và mã, làm ở ticket 30–35.

**Thay đổi 24/12/2026** Ticket 33 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md), theo [LLD 9.9 mục 8 và 10](09-09-tra-cuu-nang-cao.md): xuất tệp chạy nền. Sửa theo: mục 3 (đoạn "Phạm vi sau khôi phục", danh sách tuyến và ba RPC trong khối Protobuf Event Search); giải quyết phần "danh tính của tác vụ xuất" của dòng 22/12/2026. Chưa sửa theo: tuyến huỷ, sửa ở ticket 34.

**Thay đổi 24/12/2026** Ticket 34 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md), theo [LLD 9.9 mục 8.4 và 10](09-09-tra-cuu-nang-cao.md): huỷ việc xuất và xoá tệp. Sửa theo: mục 3 (danh sách tuyến, RPC `CancelExport` trong khối Protobuf Event Search); giải quyết phần "tuyến huỷ" của dòng ticket 33. Chưa sửa theo: không.

**Thay đổi 24/12/2026** Ticket 35 (cây tiến trình), theo [LLD 9.9 mục 9 và 10](09-09-tra-cuu-nang-cao.md): tuyến `GET /events/{event_id}/process-tree`, RPC `GetProcessTree`. Sửa theo: mục 3 và mã. Chưa sửa theo: không.

**Thay đổi 24/12/2026** Ticket 37 của [Phase 3](../../.scratch/phase-3-phat-hien/spec.md), theo code review cuối Đợt 5; **đề xuất của người viết, chưa chốt**. (1) `EventCounts` thêm `from = 6`, `to = 7`: khoảng đã đếm, để mở một nhóm thì tìm đúng khoảng đó cả khi người dùng không chọn giờ. Sửa theo: mục 3 (khối Protobuf Event Search), [LLD 9.9 mục 10](09-09-tra-cuu-nang-cao.md). Chưa sửa theo: không.

**Thay đổi 24/12/2026** Theo [LLD 17](17-ioc.md) đã duyệt (người dùng, 24/12/2026, Q37). (1) Hai hành động `ioc.read` và `ioc.write`. (2) Tám tuyến `/ioc`. Sửa theo: mục 1.2, 3. Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Theo vòng hỏi Phase 4 (người dùng, 25/12/2026, Q8). (1) Bảng quyền thêm mười dòng của Phase 4. Sửa theo: mục 1.2. Chưa sửa theo: mục 3 (tuyến và RPC), sửa cùng LLD và mã của từng đợt.

**Thay đổi 25/12/2026** Theo [LLD 9.3 mục 5.4, 6.5 và 8](09-03-gui-xuong-agent.md#65-rest) đã duyệt (người dùng, 25/12/2026); chưa có mã. (1) Tên `commands.read`, `commands.write` đã chốt; huỷ được là "lệnh chưa gửi", không phải "lệnh Agent chưa nhận". Sửa theo: mục 1.2. (2) Bốn tuyến `/commands` và hai trường mới của `GET /machines/{machine_id}`. Sửa theo: mục 3, [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml); giải quyết phần lệnh trong "Chưa sửa theo" của dòng trên. (3) Thu hồi khẩn cấp kết thúc lệnh của bản cài, và worker phục hồi ghi bù cả kiểm toán của các lệnh bị huỷ. Sửa theo: mục 4. Chưa sửa theo: bảng RPC ở mục 1.1, sửa cùng mã ở ticket 03 của Phase 4.

**Thay đổi 25/12/2026** Ticket 08 của Phase 4, người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 1. (1) `Login` và `GetSession` trả thêm `username`, để nút "Của tôi" ở trang Lệnh ghi được tên người xem lên địa chỉ. Trường này chỉ để hiển thị và lọc, không cấp quyền; Identity & Access bản cũ không trả thì API là chuỗi rỗng và Console ẩn nút. Sửa theo: khối Protobuf mục 3, [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml). Chưa sửa theo: không có.

**Thay đổi 25/12/2026** Theo [LLD 9.3 phần nhóm và policy](09-03-gui-xuong-agent.md#phần-hai--nhóm-và-policy) đã duyệt (người dùng, 25/12/2026); chưa có mã. (1) Chốt tên năm quyền: `groups.read`, `groups.write`, `policies.read`, `policies.write`, `machines.move`; `groups.read` mở thêm cho SOC Analyst và Read-only (Đ12). Sửa theo: mục 1.2. (2) Phạm vi nhóm không tự gồm nhóm con; sửa cây và policy cần phạm vi toàn bộ (Đ13). Sửa theo: mục 1.2. (3) Các tuyến nhóm, policy, chuyển Máy và `group_id` khi tìm, xuất sự kiện. Sửa theo: mục 3 ("Phần bổ sung Phase 4"). Chưa sửa theo: bảng RPC ở mục 1.1, khối Protobuf Event Search ở mục 3 và OpenAPI nháp, đổi cùng mã ở ticket 14–16, 18, 19 và 21–23 của Phase 4.

**Thay đổi 26/12/2026** Phần server của ticket 16 và 18 đã có mã, không đổi thiết kế. (1) Hai RPC `FetchPolicy` và `ReportPolicy`. Sửa theo: bảng ở mục 1.1. (2) `policy_state`, `policy_slow`, `policy` và `group_id` gồm nhóm con ở hai tuyến Máy. Sửa theo: OpenAPI nháp. Dòng này giải quyết phần của ticket 16 và 18 trong "Chưa sửa theo" của dòng trên. Chưa sửa theo: phần còn lại của dòng trên.

**Thay đổi 26/12/2026** Ticket 22 của Phase 4. (1) OpenAPI nháp có đủ các tuyến và trường của Đợt 2, kể cả các tuyến do ticket khác viết mã: cây nhóm, policy, `POST /machines/move`, `group_id` khi tìm và xuất sự kiện, bộ lọc nhóm gồm nhóm con, mã `APPROVAL_GROUP_CHANGED`. Sửa theo: [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml); giải quyết phần OpenAPI trong "Chưa sửa theo" của dòng trên. (2) Lọc `GET /alerts` theo nhóm ngoài phạm vi trả 403 thay cho trang rỗng, như các trang khác ([LLD 9.3 mục 23.3](09-03-gui-xuong-agent.md#233-rest)). Sửa theo: OpenAPI nháp. (3) Thân `POST /machines/move` tối đa 64 KiB, vì 100 Máy vượt trần chung 8 KiB. Sửa theo: mục 3. Chưa sửa theo: bảng RPC ở mục 1.1, như dòng trên.

**Thay đổi 26/12/2026** Ticket 14, 15, 19, 20 và 21 của Phase 4: mã phía server của chín tuyến cây nhóm và policy. (1) Bảng RPC có mười một RPC của API Gateway và hai RPC của Agent Gateway. Sửa theo: mục 1.1. (2) Chín tuyến có trong [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml), trừ `POST /machines/move`, thuộc ticket 22. Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Đợt 2 của Phase 4 đã có mã (ticket 14–24), không đổi thiết kế. (1) Bỏ các ghi chú "chưa có mã" của phần lệnh (Đợt 1) và phần nhóm, policy. Sửa theo: mục 1.2, 3 ("Phần bổ sung Phase 4"). Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Đợt 3 của Phase 4 (ticket 27–32), phần API Gateway và Event Search, theo [LLD 9.4 mục 8.2, 8.4 và 9](09-04-ket-qua-bao-ve-tai-may.md#84-rest) đã duyệt (người dùng, 26/12/2026). (1) Bốn tuyến `/quarantine` và `/file-exceptions`, bốn RPC của `AgentQuarantineService`. (2) Policy của nhóm có thêm hai danh sách; lệnh có thêm loại `restore`; sự kiện của cảnh báo có `quarantine_item_id`; nút của cây tiến trình có `blocked`. (3) Chi tiết sự kiện trả thêm `edr.detection_type`, `edr.inventory`, `edr.app_block`. Hai điểm người viết chốt khi viết mã, chờ người dùng xem ở PR Đợt 3: (4) `scan_exclusions` hoặc `app_blocks` là `null` khi lưu thì trả 400, để một lỗi của bên gọi không bị hiểu thành "giữ nguyên"; (5) `quarantine_item_id` là `null` khi mã do Agent gửi sai khuôn, vì Agent Management đã bỏ mục đó và bấm khôi phục chỉ ra lỗi. Sửa theo: mục 1.1, 3 và [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml). Chưa sửa theo: không có.

**Thay đổi 26/12/2026** Đợt 4 của Phase 4 (ticket 35, 37–39), phần API Gateway và Identity & Access, theo [LLD 9.7 mục 8.4 và 9](09-07-vong-doi-agent.md#84-rest) đã duyệt (người dùng, 26/12/2026). (1) Ba tuyến huỷ đăng ký, lấy mã gỡ, cấp lại bí mật và ba RPC của `AgentLifecycleService`. (2) Danh sách Máy lọc được Máy đã kết thúc; chi tiết Máy có phần huỷ đăng ký và gỡ của từng bản cài; vòng đời của Máy chỉ còn lịch sử không còn là `null`. Sửa theo: mục 1.1, 3 và [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml). Chưa sửa theo: mục 4 (đường áp tin gỡ, Đ12), đi cùng mã của Agent Management.

**Thay đổi 26/12/2026** Đợt 4 của Phase 4 (ticket 38), phần Agent Management, theo [LLD 9.7 mục 5.2](09-07-vong-doi-agent.md#52-agent-management-áp-tin-gỡ) đã duyệt (người dùng, 26/12/2026): kiểm toán hỏng không chặn việc áp tin gỡ. Sửa theo: bảng đường thực thi ở mục 4. Dòng này giải quyết phần "Chưa sửa theo" của dòng trên. Chưa sửa theo: không có.

**Thay đổi 27/12/2026** **Đã chốt** (người dùng, 27/12/2026), giữ nguyên như mã đang chạy: (1) `Login` và `GetSession` trả thêm `username`; giải quyết phần "chờ người dùng xem ở PR Đợt 1" của dòng ticket 08 của Phase 4. (2) `scan_exclusions` hoặc `app_blocks` là `null` khi lưu thì trả 400. (3) `quarantine_item_id` là `null` khi mã do Agent gửi sai khuôn. Hai điểm sau là điểm (4) và (5) của dòng Đợt 3 (ticket 27–32); giải quyết phần "chờ người dùng xem ở PR Đợt 3" của dòng đó. Sửa theo: tài liệu này. Chưa sửa theo: không có.

**Thay đổi 27/12/2026** Theo vòng hỏi [Phase 5](../04-ke-hoach-trien-khai-backend-va-console.md#quyết-định-của-phase-5) (người dùng, 27/12/2026); chưa có mã. (1) Ba hành động mới cho tích hợp và quy tắc email. Sửa theo: mục 1.2. Chưa sửa theo: bảng RPC ở mục 1.1, tuyến REST ở mục 3 và OpenAPI nháp, viết ở LLD của từng đợt.

**Thay đổi 28/12/2026** Ticket 04 của Phase 5 (tự duyệt, 28/12/2026, theo [06.22 mục 10](22-integration-service.md#10-quyền-và-kiểm-toán)). (1) Integration Service là nơi thứ năm gửi bản sao kiểm toán và mốc đầy đủ; Identity & Access phải nâng cấp trước nó, nếu không bản ghi của nó vào `audit_archive_reject`. Sửa theo: mục 8.2, 8.3, 8.5, 8.9 và khối Protobuf mục 8. (2) Ba tuyến `/integrations/siem` (đọc, lưu, gửi bản thử) chạy với `integrations.write`. Sửa theo: bảng tuyến của Identity & Access trong mã, [06.22 mục 9.2](22-integration-service.md#92-rest). Chưa sửa theo: bảng tuyến ở mục 3 và OpenAPI nháp không liệt kê tuyến tích hợp.

**Thay đổi 28/12/2026** `integrations.write` đòi phạm vi toàn bộ nhóm, theo [06.22 mục 10](22-integration-service.md#10-quyền-và-kiểm-toán) (tự duyệt, 28/12/2026). Phạm vi được kiểm ở Integration Service, Identity & Access không đổi. Sửa theo: mục 1.2.

**Thay đổi 28/12/2026** `email_rules.write` đòi phạm vi toàn bộ nhóm, theo thiết kế email đã duyệt (tự duyệt, 28/12/2026, [06.22 Đ30](22-integration-service.md#192-điểm-duyệt-của-phần-gửi)). Sửa theo: mục 1.2. Chưa sửa theo: tuyến REST và RPC của email ở mục 3 cùng OpenAPI nháp, sửa cùng mã của ticket 12, 13 và 17.

**Thay đổi 28/12/2026** Theo ticket 17 của Phase 5 (tự duyệt, 28/12/2026, [06.22 mục 25.3](22-integration-service.md#253-rest)): `POST /email-history/search`, `GET /email-history/{entry_id}` và `GET /email-history/rule-health` đòi `email_rules.write`, đã có mã. Sửa theo: không cần sửa bảng quyền ở mục 1.2. Chưa sửa theo: mục 3 và OpenAPI nháp cho mọi tuyến email.

**Thay đổi 28/12/2026** Ticket 18 của Phase 5 (tự duyệt, 28/12/2026). (1) Ghi các tuyến email vào hợp đồng dùng chung, giải quyết phần email của hai dòng “Chưa sửa theo” ở trên. Sửa theo: mục 3 (Phần bổ sung Phase 5) và OpenAPI nháp, gồm cả `GET /integrations`. Chưa sửa theo: tuyến `/integrations/siem…` chưa có trong OpenAPI nháp và mục 3; bảng RPC ở mục 1.1 chưa có RPC của Integration Service.

**Thay đổi 28/12/2026** Ticket 20 của Phase 5 (tự duyệt, 28/12/2026): dòng tuyến IoC nêu thêm tệp STIX của `POST /ioc/imports` ([06.17 mục 19](17-ioc.md#19-nhập-tệp-stix)). Sửa theo: danh sách tuyến IoC. Chưa sửa theo: không.

**Thay đổi 28/12/2026** Ticket 21 của Phase 5 (tự duyệt, 28/12/2026, [06.22 mục 41.3](22-integration-service.md#413-rest)). (1) Sáu tuyến của nguồn IoC chạy với `integrations.write`, đã có mã; `GET /integrations` trả thêm `ioc_sources`. Sửa theo: mục 3 (Phần bổ sung Phase 5), bảng tuyến của Identity & Access trong mã, khoá mới trong OpenAPI nháp. Chưa sửa theo: sáu tuyến trong OpenAPI nháp và RPC của `IocSourceService` ở mục 1.1.

**Thay đổi 29/12/2026** Ticket 23 của Phase 5 (tự duyệt, 29/12/2026, [06.22 mục 39.5](22-integration-service.md#395-bản-kéo-chờ-xác-nhận)). (1) Thêm tuyến `POST /integrations/ioc-sources/{source_id}/pull` với `integrations.write`, để áp hoặc bỏ bản kéo chờ xác nhận. Sửa theo: mục 3 (Phần bổ sung Phase 5), bảng tuyến của Identity & Access trong mã. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Ticket 26 của Phase 5 (tự duyệt, 29/12/2026, [06.22 mục 39.6](22-integration-service.md#396-tắt-xoá-và-xoá-lại)). (1) Thêm tuyến `DELETE /integrations/ioc-sources/{source_id}` với `integrations.write`, để xoá nguồn và danh sách của nó. Sửa theo: mục 3 (Phần bổ sung Phase 5), bảng tuyến của Identity & Access trong mã. Chưa sửa theo: không có.

**Thay đổi 29/12/2026** Theo vòng hỏi Phase 6 (người dùng, 29/12/2026, Q13, Q24, Q27 Phase 6): thêm quyền cho gói cập nhật, dashboard và báo cáo. Sửa theo: mục 1.2. Chưa sửa theo: tên hành động và tuyến REST, chốt ở LLD của Phase 6.

**Thay đổi 30/12/2026** Theo [06.20 mục 9.5 và 10](20-update-service.md#10-quyền-và-kiểm-toán) (tự duyệt, 30/12/2026): giữ tên `packages.read` và `packages.write`; phạm vi toàn bộ nhóm kiểm ở Update Service. Bảng quyền ở mục 1.2 đã đúng. Chưa sửa theo: tuyến REST của gói ở mục 3 và OpenAPI nháp, nơi gửi kiểm toán thứ sáu ở mục 8, sửa cùng mã của ticket 03 và 04; tên hành động của dashboard và báo cáo.

**Thay đổi 30/12/2026** Theo [06.16 mục 24.3](16-detection-engine-va-luat.md#243-rest-quyền-và-kiểm-toán) (tự duyệt, 30/12/2026; ticket 21): xem, xem trước, áp dụng và gỡ gói luật dùng `packages.read` và `packages.write`; phạm vi toàn bộ nhóm kiểm ở Detection engine. Sửa theo: mục 1.2. Chưa sửa theo: bốn tuyến gói luật và tham số mới của `GET /rules` ở mục 3 và OpenAPI nháp, sửa cùng mã của ticket 22 và 24.

**Thay đổi 30/12/2026** Ticket 03 của Phase 6 (tự duyệt, 30/12/2026, [06.20 mục 9.5 và 10](20-update-service.md#10-quyền-và-kiểm-toán)). (1) Thêm tuyến `GET /packages` với `packages.read`. Sửa theo: mục 3 (Phần bổ sung Phase 6), OpenAPI nháp, bảng tuyến của Identity & Access trong mã. (2) Update Service là nơi thứ sáu gửi bản sao kiểm toán và mốc đầy đủ; Identity & Access phải nâng cấp trước nó. Sửa theo: mục 8.2, 8.3, 8.5, 8.9 và khối Protobuf ở mục 3. Hai mục của dòng ở trên về việc này đã xong, trừ các tuyến ghi. Chưa sửa theo: các tuyến ghi của gói (ticket 04, 07); tên hành động của dashboard và báo cáo.

**Thay đổi 30/12/2026** Theo [06.21 mục 13](21-nang-cap-agent.md#13-quyền-và-kiểm-toán) (tự duyệt, 30/12/2026; ticket 08): thêm thao tác `agents.retry_upgrade`. Sửa theo: mục 1.2. Chưa sửa theo: bốn tuyến REST của việc nâng cấp ở mục 3 và OpenAPI nháp, sửa cùng mã của ticket 09, 12 và 13 của Phase 6.

**Thay đổi 30/12/2026** Theo [06.21 mục 10.1 và 13](21-nang-cap-agent.md#13-quyền-và-kiểm-toán) (tự duyệt, 30/12/2026): mở khoá nâng cấp Agent sau khi khôi phục database dùng `packages.write`. Sửa theo: mục 1.2. Chưa sửa theo: tuyến `POST /agent-upgrades/unlock` ở mục 3 và OpenAPI nháp, sửa cùng mã của ticket 13.

**Thay đổi 30/12/2026** Ticket 04 của Phase 6 (tự duyệt, 30/12/2026, [06.20 mục 9.5](20-update-service.md#95-rest)): thêm bốn tuyến nhập gói với `packages.write`; `GET /packages` trả thêm `uploads`. Sửa theo: mục 3 (Phần bổ sung Phase 6), OpenAPI nháp, bảng tuyến của Identity & Access trong mã. Chưa sửa theo: tuyến xoá gói (ticket 07); tên hành động của dashboard và báo cáo.

**Thay đổi 30/12/2026** Ticket 07 của Phase 6 (tự duyệt, 30/12/2026, [06.20 mục 7.2 và 9.5](20-update-service.md#72-xoá)): thêm tuyến `DELETE /packages/{package_id}` với `packages.write`; `GET /packages` trả thêm gói đang được dùng vào việc gì, lý do lần xoá gần nhất không được, và giờ Agent Management nhận danh sách gần nhất. Sửa theo: mục 3 (Phần bổ sung Phase 6), OpenAPI nháp, bảng tuyến của Identity & Access trong mã. Dòng này giải quyết phần tuyến xoá mà các dòng của ticket 03 và 04 để lại. Chưa sửa theo: tên hành động của dashboard và báo cáo.

**Thay đổi 30/12/2026** Ticket 22 của Phase 6 (tự duyệt, 30/12/2026, [06.16 mục 24.3](16-detection-engine-va-luat.md#243-rest-quyền-và-kiểm-toán)): thêm ba tuyến gói luật: xem danh sách và xem trước với `packages.read`, áp dụng với `packages.write`; `GET /packages` trả thêm tình trạng của gói luật ở Detection engine. Sửa theo: mục 3 (Phần bổ sung Phase 6), OpenAPI nháp, bảng tuyến của Identity & Access trong mã. Dòng này giải quyết ba trong bốn tuyến mà dòng của ticket 21 để lại. Chưa sửa theo: tuyến gỡ gói luật và tham số mới của `GET /rules` (ticket 24); tên hành động của dashboard và báo cáo.

**Thay đổi 30/12/2026** Ticket 24 của Phase 6 (tự duyệt, 30/12/2026, [06.16 mục 24.3](16-detection-engine-va-luat.md#243-rest-quyền-và-kiểm-toán)): thêm tuyến gỡ gói luật với `packages.write`; `GET /rules` nhận tham số lọc và phân trang. Sửa theo: mục 3 (Phần bổ sung Phase 6), OpenAPI nháp, bảng tuyến của Identity & Access trong mã. Dòng này giải quyết phần tuyến gỡ và tham số của `GET /rules` mà dòng của ticket 22 để lại. Chưa sửa theo: tên hành động của dashboard và báo cáo.

**Thay đổi 30/12/2026** Ticket 09 của Phase 6 (tự duyệt, 30/12/2026, [06.21 mục 12.4 và 13](21-nang-cap-agent.md#13-quyền-và-kiểm-toán)): thêm tuyến `GET /agent-versions` với `packages.read`; các tuyến xem, lưu và quay về policy nhận và trả thêm phiên bản Agent đích, vẫn với `policies.read` và `policies.write`. Sửa theo: mục 3 (Phần bổ sung Phase 6), OpenAPI nháp, bảng tuyến của Identity & Access trong mã. Chưa sửa theo: tuyến lỗi theo phiên bản, cho chạy tiếp, thử lại và mở khoá (ticket 12, 13); tên hành động của dashboard và báo cáo.

**Thay đổi 30/12/2026** Ticket 10 của Phase 6 (tự duyệt, 30/12/2026, [06.21 mục 12.4](21-nang-cap-agent.md#124-rest-của-api-gateway)): `GET /machines` và `GET /machines/{machine_id}` trả thêm `upgrade`, danh sách lọc được theo `upgrade_state`; dời nhóm trả thêm `impact.upgrade`. Quyền không đổi. Sửa theo: mục 3 (Phần bổ sung Phase 6), OpenAPI nháp. Chưa sửa theo: các tuyến mà dòng của ticket 09 để lại cho ticket 12 và 13; tên hành động của dashboard và báo cáo.

**Thay đổi 30/12/2026** Ticket 20 của Phase 6 (tự duyệt, 30/12/2026, [LLD 9.4 mục 21.3](09-04-ket-qua-bao-ve-tai-may.md#213-rest-và-bản-cũ-gặp-bản-mới)): `GET /machines` và `GET /machines/{machine_id}` trả thêm `protection`, danh sách lọc được theo `protection_state`. Quyền không đổi. Sửa theo: mục 3 (Phần bổ sung Phase 6), OpenAPI nháp. Chưa sửa theo: không.

**Thay đổi 30/12/2026** Ticket 12 của Phase 6 (tự duyệt, 30/12/2026, [06.21 mục 12.4 và 13](21-nang-cap-agent.md#13-quyền-và-kiểm-toán)): thêm tuyến Thử lại việc nâng cấp với `agents.retry_upgrade`. Sửa theo: mục 3 (Phần bổ sung Phase 6), OpenAPI nháp, bảng quyền và bảng tuyến của Identity & Access trong mã. Chưa sửa theo: tuyến lỗi theo phiên bản, cho chạy tiếp và mở khoá (ticket 13); tên hành động của dashboard và báo cáo.

**Thay đổi 30/12/2026** Ticket 13 của Phase 6 (tự duyệt, 30/12/2026, [06.21 mục 12.4 và 13](21-nang-cap-agent.md#13-quyền-và-kiểm-toán)): thêm tuyến Máy lỗi theo phiên bản với `packages.read`, Cho chạy tiếp và mở khoá nâng cấp với `packages.write`; `GET /agent-versions` trả thêm số Máy, việc ngừng và khoá. Sửa theo: mục 3 (Phần bổ sung Phase 6), OpenAPI nháp, bảng tuyến của Identity & Access trong mã. Dòng này giải quyết phần tuyến nâng cấp mà các dòng của ticket 08, 09, 12 và dòng về 06.21 mục 10.1 để lại. Chưa sửa theo: tên hành động của dashboard và báo cáo.

**Thay đổi 30/12/2026** Ticket 16 của Phase 6 (tự duyệt, 30/12/2026, [06.20 mục 25.3 và 31](20-update-service.md#31-quyền-và-kiểm-toán)): thêm năm tuyến phát hành bộ nhận diện với `packages.read` và `packages.write`; `GET /machines` và `GET /machines/{machine_id}` trả thêm `content`, danh sách lọc được theo `content_state`. Quyền không đổi. Hai hành động kiểm toán mới `content.release` và `content.release_now`, `object_type` là `content_release`. Sửa theo: mục 3 (Phần bổ sung Phase 6). Chưa sửa theo: OpenAPI nháp; các tuyến của nhóm thử, tạm dừng và quay lại (ticket 17 tới 19).

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 18 của Phase 6): hai tuyến Cho đi tiếp và Bỏ của [06.20 mục 25.3](20-update-service.md#253-rest) đã có mã, cùng ba hành động kiểm toán `content.hold`, `content.continue`, `content.drop`. Sửa theo: bảng tuyến. Chưa sửa theo: không.

**Thay đổi 30/12/2026** (tự duyệt, 30/12/2026, khi làm ticket 19 của Phase 6): ba tuyến Tạm dừng, Chạy tiếp và Quay lại của [06.20 mục 25.3](20-update-service.md#253-rest) đã có mã, cùng ba hành động kiểm toán `content.pause`, `content.resume`, `content.return`. Quyền không đổi. Sửa theo: bảng tuyến. Chưa sửa theo: không.

**Thay đổi 02/01/2027** Theo [LLD 9.14](09-14-dashboard-va-so-lieu-theo-ngay.md) đã duyệt (tự duyệt, 02/01/2027). (1) Bỏ hai tên từng đề xuất, `dashboard.read` và `protection_criteria.write`; chưa mã nào dùng chúng. Dashboard không có quyền riêng: hai khối về Máy đòi `machines.read`, hai khối về cảnh báo đòi `alerts.read`, vì bấm vào số là mở đúng hai danh sách đó. Đổi mốc đánh giá Máy là `compliance_thresholds.write`. Cột vai trò không đổi. (2) Thêm sáu tuyến và tham số mới của hai danh sách. Sửa theo: mục 1.2, 3. Chưa sửa theo: [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml), ticket 26 tới 29 sửa phần của mình cùng mã.

## 1. Từ Web Console đến nơi kiểm quyền

Ví dụ Administrator đăng nhập, mở trang **Máy** và thu hồi chứng chỉ bị nghi lộ khoá của KT-05. Web Console trên HTTPS 443 gửi tên và mật khẩu cho API Gateway. Gateway gửi `Login` qua mTLS, chuyển IP mà Gateway vừa lấy từ kết nối. Identity & Access kiểm IP, tài khoản, mật khẩu và giới hạn phiên; chỉ sau commit phiên và kiểm toán mới trả mã phiên. Gateway đặt cookie và trả thông tin phiên cho console.

Trang Máy lấy dữ liệu bằng phiên đó. Khi Administrator xác nhận thu hồi chứng chỉ, trình duyệt gửi cookie, token CSRF và lý do. Gateway tìm đúng tuyến đã khai báo, gọi `Check` với phương thức, mẫu đường dẫn, IP, mã phiên và token CSRF. Identity & Access kiểm quyền gọi và trả danh tính của người dùng. Gateway chuyển danh tính ấy đến RPC quản trị của Agent Management. Agent Management tra số sê-ri, Agent, Máy và nhóm trong database của mình. Khi phạm vi bao gồm đối tượng thật, nó thu hồi và ghi kiểm toán cùng giao dịch. Chỉ trả kết quả sau commit. Phiên người dùng và phiên Agent có cơ chế kết thúc riêng.

### 1.1. Biên tin cậy và RPC

| Bên gọi | Bên nhận | RPC hoặc nhóm thao tác được phép |
| --- | --- | --- |
| API Gateway | Identity & Access | `Login`, `Check`, `GetSession`, `RecordActivity`, `Logout`, `ChangeOwnPassword`, `ListUsers`, `CreateUser`, `SetUserRole`, `LockUser`, `UnlockUser`, `ResetUserPassword`, `RevokeUserSessions`, `DeleteUser`, `GetSecurityPolicy`, `UpdateSecurityPolicy`. Tên RPC là đề xuất để viết Protobuf sau review. Từ Phase 3 thêm `ListAuditRecords` (mục 8.7). |
| API Gateway | Agent Management | Quản trị nhóm, token, yêu cầu chờ duyệt, xem Máy và thu hồi chứng chỉ khẩn cấp theo bảng quyền. Phase 4 thêm `CreateScanCommands`, `ListCommands`, `GetCommand`, `CancelCommand` ([LLD 9.3 mục 6.3](09-03-gui-xuong-agent.md)), rồi `GetGroupTree`, `ResolveGroupFilter`, `RenameAgentGroup`, `MoveAgentGroup`, `DeleteAgentGroup`, `MoveMachines`, `GetGroupPolicy`, `SaveGroupPolicy`, `ListPolicyVersions`, `GetPolicyVersion`, `RestorePolicyVersion` ([LLD 9.3 mục 23.2](09-03-gui-xuong-agent.md#232-grpc-của-agent-management)), rồi `ListQuarantineItems`, `RestoreQuarantineItem`, `ListFileExceptions`, `RemoveFileException` ([LLD 9.4 mục 8.3](09-04-ket-qua-bao-ve-tai-may.md#83-agent-management)), rồi `UnenrollAgent`, `IssueUninstallCode`, `RotateUninstallSecret` ([LLD 9.7 mục 8.3](09-07-vong-doi-agent.md#83-dịch-vụ-mới)). Phase 2 thêm RPC nội bộ chỉ đọc phạm vi chặn phục vụ tra cứu theo mục 3. Tên RPC và đường dẫn cụ thể thuộc [bản nháp 06.11](../../.scratch/phase-1-danh-tinh/ban-nhap-06-11-dang-ky-agent.md). |
| API Gateway | Event Search | Từ Phase 2, đọc danh sách, chi tiết và lần ghi kho cuối trong phạm vi cho phép. Đọc số liệu thu thập bằng truy vấn định sẵn. |
| API Gateway | Alert Management | Từ Phase 3, danh sách, chi tiết, đếm, đổi trạng thái và xuất cảnh báo theo [06.19 mục 9](19-alert-management.md). |
| API Gateway | Detection engine | Từ Phase 3, quản lý luật và đọc sổ khớp theo [06.16 mục 10](16-detection-engine-va-luat.md). |
| Agent Gateway | Agent Management | Từ Phase 4, `FetchCommands` lấy lệnh, `FetchPolicy` lấy policy và `ReportPolicy` chuyển báo cáo policy của phiên đang giữ (LLD 9.3). Từ Phase 2, đối chiếu mốc trong `OpenSession`, giữ chỗ và xác nhận từng lô, khai báo khoảng theo 06.1. Đăng ký, phiên Agent, cấp bí mật cho Agent đã xác thực và lấy danh sách thu hồi, theo 06.11. |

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
| Xem cây nhóm và danh sách nhóm. SOC Analyst và Read-only có quyền này từ Đợt 2 của Phase 4, trước đó chỉ Administrator | `groups.read` | Có | Có | Có |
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
| Phase 3 · Lưu, sửa, chia sẻ, xoá truy vấn đã lưu | `saved_queries.write` | Có | Có | Không |
| Phase 3 · Xuất sự kiện ra CSV, JSONL | `events.export` | Có | Có | Không |
| Phase 3 · Xem danh sách IoC, IoC, danh sách loại trừ | `ioc.read` | Có | Có | Có |
| Phase 3 · Nhập, thu hồi, loại trừ IoC, xoá danh sách | `ioc.write` | Có | Có | Không |
| Phase 3 · Xem, tìm bản ghi kiểm toán | `audit.read` | Có | Không | Không |
| Phase 3 · Xuất bản ghi kiểm toán | `audit.export` | Có | Không | Không |
| Phase 4 · Xem lệnh và kết quả | `commands.read` | Có | Có | Có |
| Phase 4 · Ra lệnh quét, huỷ lệnh chưa gửi | `commands.write` | Có | Có | Không |
| Phase 4 · Xem policy, lịch sử phiên bản, tình trạng áp dụng | `policies.read` | Có | Có | Có |
| Phase 4 · Sửa policy, khoá mục, quay về bản cũ | `policies.write` | Có | Không | Không |
| Phase 4 · Đổi tên, dời, xoá nhóm | `groups.write` | Có | Không | Không |
| Phase 4 · Chuyển Máy sang nhóm khác | `machines.move` | Có | Không | Không |
| Phase 4 · Xem tệp cách ly, ngoại lệ tệp | `quarantine.read` | Có | Có | Có |
| Phase 4 · Khôi phục tệp cách ly, gỡ ngoại lệ tệp | `quarantine.write` | Có | Có | Không |
| Phase 4 · Huỷ đăng ký | `agents.unenroll` | Có | Không | Không |
| Phase 4 · Lấy mã gỡ, cấp lại bí mật mã gỡ | `uninstall_codes.write` | Có | Không | Không |
| Phase 5 · Xem tình trạng và lỗi gần nhất của SIEM, máy chủ email, nguồn IoC | `integrations.read` | Có | Có | Có |
| Phase 5 · Xem và sửa cấu hình SIEM, SMTP, nguồn IoC; gửi bản thử, gửi lại sang SIEM, kéo thử, xác nhận bản kéo | `integrations.write` | Có, cần phạm vi toàn bộ | Không | Không |
| Phase 5 · Xem và sửa quy tắc email, xem lịch sử gửi (có địa chỉ người nhận) | `email_rules.write` | Có, cần phạm vi toàn bộ | Không | Không |
| Phase 6 · Xem gói cập nhật, bản đang phát hành, tiến độ nâng cấp; xem và xem trước gói luật | `packages.read` | Có | Có | Có |
| Phase 6 · Nhập, xoá gói; phát hành, tạm dừng, quay lại bản trước; chọn nhóm thử; áp dụng, gỡ gói luật; cho chạy tiếp phiên bản bị ngừng; mở khoá nâng cấp Agent sau khi khôi phục database | `packages.write` | Có, cần phạm vi toàn bộ | Không | Không |
| Phase 6 · Đặt phiên bản Agent đích | `policies.write` | Có | Không | Không |
| Phase 6 · Thử lại việc nâng cấp Agent trên một Máy | `agents.retry_upgrade` | Có, Máy trong phạm vi | Không | Không |
| Phase 6 · Xem dashboard và mốc đánh giá Máy | `machines.read`; khối về cảnh báo cần `alerts.read` | Có | Có | Có |
| Phase 6 · Đổi mốc đánh giá Máy | `compliance_thresholds.write` | Có, cần phạm vi toàn bộ | Không | Không |
| Phase 6 · Xem báo cáo trên màn hình | `reports.read` | Có | Có | Có |
| Phase 6 · Tạo, tải báo cáo, xoá báo cáo của mình | `reports.write` | Có, xoá được của mọi người | Có | Không |

Cột vai trò của các dòng Phase 6 **đã chốt** (người dùng, 29/12/2026, Q13, Q24, Q27 Phase 6). Hai dòng về dashboard và mốc đánh giá, gồm tên hành động: **đã chốt** (tự duyệt, 02/01/2027, [LLD 9.14 mục 10](09-14-dashboard-va-so-lieu-theo-ngay.md#10-quyền-và-kiểm-toán)). Tên hành động và điều kiện phạm vi toàn bộ của các dòng còn lại là đề xuất của người viết, chưa chốt ở trang này; LLD của từng phần chốt. SOC Analyst đổi chế độ của luật trong gói bằng `rules.write` như luật khác.

Cột vai trò của các dòng Phase 5 **đã chốt** (người dùng, 27/12/2026, Q13 Phase 5). Tên `integrations.read`, `integrations.write` và `email_rules.write` **đã chốt** (tự duyệt, 28/12/2026, [06.22 mục 1.2](22-integration-service.md#12-các-điểm-duyệt-cùng-lld) Đ10). Nhập tệp STIX dùng `ioc.write` như tệp CSV. Đích SIEM, máy chủ email và nguồn IoC là cấu hình chung cho mọi nhóm, nên `integrations.write` đòi phạm vi toàn bộ như `groups.write` (**Đã chốt**, tự duyệt, 28/12/2026, [06.22 mục 10](22-integration-service.md#10-quyền-và-kiểm-toán)). `email_rules.write` cũng đòi phạm vi toàn bộ, vì quy tắc và lịch sử gửi chạm cảnh báo của mọi nhóm (**Đã chốt**, tự duyệt, 28/12/2026, [06.22 mục 19.2](22-integration-service.md#192-điểm-duyệt-của-phần-gửi) Đ30). Phạm vi được kiểm ở service giữ dữ liệu, Identity & Access không đổi.

Cột vai trò của các dòng Phase 4 **đã chốt** (người dùng, 25/12/2026, Q8 Phase 4). Tên `quarantine.read` và `quarantine.write` **đã chốt** (người dùng, 26/12/2026, [LLD 9.4 mục 1.2](09-04-ket-qua-bao-ve-tai-may.md#12-các-điểm-duyệt-cùng-lld) Đ10). Tên `commands.read` và `commands.write` **đã chốt** (người dùng, 25/12/2026, [LLD 9.3 mục 1.2](09-03-gui-xuong-agent.md#12-các-điểm-duyệt-cùng-lld) Đ1). Ai có `commands.write` thì huỷ được cả lệnh của người khác, miễn Máy nằm trong phạm vi nhóm của mình. Tên `groups.read`, `groups.write`, `policies.read`, `policies.write` và `machines.move` **đã chốt** (người dùng, 25/12/2026, [LLD 9.3 mục 17.2](09-03-gui-xuong-agent.md#172-các-điểm-duyệt-cùng-phần-này) Đ12). Tên `agents.unenroll` và `uninstall_codes.write` **đã chốt** (người dùng, 26/12/2026, [LLD 9.7 mục 1.2](09-07-vong-doi-agent.md#12-các-điểm-duyệt-cùng-lld) Đ11).

**Phạm vi nhóm với cây nhóm** **đã chốt** (người dùng, 25/12/2026, LLD 9.3 Đ13). Được cấp một nhóm **không** có nghĩa là được cấp nhóm con của nó: người có "Kế toán" chưa thấy "Kế toán kho". `groups.write` và `policies.write` chỉ dùng được khi tài khoản có phạm vi toàn bộ. `machines.move` cần có cả nhóm cũ lẫn nhóm mới. Lọc theo nhóm cha chỉ gồm những nhóm con mà người xem được cấp.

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

**Phạm vi sau khôi phục (Q50).** Sau `Check`, mỗi lượt đọc sự kiện (kể cả từng trang, đếm, chi tiết và lần ghi kho cuối) API Gateway gọi `GetUplinkHolds` qua mTLS đến Agent Management. Ở Phase 2, chỉ danh tính API Gateway được gọi cho các thao tác đọc tương ứng. Từ Phase 3, danh tính `detection-engine` cũng được gọi RPC này trước mỗi lượt quét, và không được gọi RPC nào khác của Agent Management ([06.16 mục 10](16-detection-engine-va-luat.md)). Việc xuất tệp chạy nền không có lời gọi nào của người dùng đi kèm, nên Event Search tự gọi cùng RPC bằng danh tính `event-search`, cũng chỉ được gọi RPC này ([LLD 9.9 mục 8](09-09-tra-cuu-nang-cao.md)). RPC trả một ảnh chụp đầy đủ phạm vi bị chặn sau khôi phục của luồng sự kiện theo [06.1](01-giao-tiep-agent-server.md), gồm Agent, luồng, epoch cụ thể hoặc mọi epoch và hai cận đóng. Dùng hex như 06.4 khi chuyển epoch sang ClickHouse. Phải có dấu hoàn tất, kể cả khi tập rỗng. Không lọc theo nhóm hiện tại của Máy.

API Gateway chuyển tập này trong ngữ cảnh nội bộ của đúng yêu cầu tới Event Search. Không nhận từ trình duyệt, không nhúng trong cursor, không dùng cache hay trả phạm vi cho client. Nếu thiếu, lỗi, vượt giới hạn 1.024 khoảng của lab hoặc không áp dụng được toàn bộ, trả 503 cho phần đọc sự kiện. Event Search áp [06.4 mục 5](04-luoc-do-su-kien.md) trước khi trả dữ liệu và vẫn ghi bằng chứng khi bật kiểm toán.

**Dữ liệu chung.** Mỗi phần tử `items` và phản hồi chi tiết lấy từ cùng dòng logic, có `event_id`, `agent_id`, `hostname`, `class_uid`, `status_id`, `ocsf_version`, `time`, `received_at` và `ingest_time`. Ba mốc trả theo RFC 3339 UTC đến mili giây. Tên rỗng hiển thị “Chưa biết”. Chi tiết đọc thẳng bằng ID có đủ các trường này dù chưa mở danh sách. Không suy giờ ghi kho từ JSON OCSF.

Trên chi tiết Máy, `machines.read` kiểm quyền với bản cài. [06.11 mục 4](../../.scratch/phase-1-danh-tinh/ban-nhap-06-11-dang-ky-agent.md) mô tả các trường lần thấy cuối, lần nhận sự kiện cuối và khoảng thiếu do Agent Management trả. Đọc lần ghi kho cuối còn phải giới hạn theo nhóm lúc nhận sự kiện. Console chỉ tải lần ghi kho cuối khi mở chi tiết và khi người dùng bấm “Làm mới”, không theo nhịp 30 giây của danh sách và chi tiết Máy, vì mỗi lần là một lượt đọc kho tính vào ngân sách truy vấn và kiểm toán đọc của Event Search; **đề xuất của người viết, chưa chốt**. Lỗi kho không làm mất phần hồ sơ và quan sát phiên. Khi tab Tình trạng thu thập hiển thị, tải lại sau mỗi 30 giây, dừng khi tab bị ẩn. Không gửi `session.activity` cho lượt tải nền.

Bộ lọc triển khai gồm `agent_id`, `class_uid`, `time_basis` (`event` hoặc `received`), `from`, `to`, `limit` và `cursor`. Khoảng giờ đóng ở đầu và mở ở cuối. Cursor giữ cận mặc định của trang đầu và khoá sắp xếp giảm dần gồm giờ đã chọn, `event_id`. Mỗi trang kiểm lại phiên, nhóm và phạm vi chặn. Hạn 30 ngày hoặc 200 dòng trả 400 với mã giới hạn tương ứng. Lượt thứ ba của cùng người hay lượt thứ chín của lab một instance trả 429. Quá 30 giây trả 503 với mã `EVENT_QUERY_TIMEOUT`.

Chi tiết chiếu các trường TELEMETRY, ALERT và SCAN theo danh sách cho phép trong 06.4 mục 3. Tên Máy trả ở trường `hostname` của mục chi tiết. `edr` chỉ chiếu `windows_event_id`, `run_as`, `signer_subject`, `item_id`, `tamper_type`, `tamper_process_id` và ba trường của [LLD 9.4 mục 8.2](09-04-ket-qua-bao-ve-tai-may.md#82-chuẩn-hoá-sang-ocsf) là `detection_type`, `inventory`, `app_block` khi có; danh sách con như hash và bằng chứng cũng lọc theo từng trường. Khóa nguồn dùng để đối soát khôi phục và nội dung DLQ nằm trong luồng nội bộ.

### Phần bổ sung Phase 3

Tuyến cảnh báo, bộ lọc và mã lỗi ở [06.19 mục 9.2](19-alert-management.md); tuyến luật ở [06.16 mục 10](16-detection-engine-va-luat.md). Đã chạy: `GET /alerts`, `GET /alerts/summary`, `GET /alerts/{alert_id}`, `POST /alerts/status`, `POST /alerts/export` (`alerts.export`, Administrator và SOC Analyst, có CSRF); sự kiện của cảnh báo bằng `events.read`: `GET /alerts/{alert_id}/events`, `GET /alerts/{alert_id}/matches`; đọc luật bằng `rules.read` (ba vai trò): `GET /rules`, `GET /rules/{rule_id}`, `GET /rules/{rule_id}/scans`, `GET /scans/{scan_id}/matches`; trang Kiểm toán bằng `audit.read` (chỉ Administrator, mục 8.7): `GET /audit`; ghi luật bằng `rules.write` (Administrator và SOC Analyst, có CSRF): `POST /rules`, `POST /rules/check`, `POST /rules/{rule_id}/versions`, `POST /rules/{rule_id}/mode`, `POST /rules/{rule_id}/previews`, `POST /rules/{rule_id}/rescans`, `POST /scans/{scan_id}/cancel`, `POST /scans/{scan_id}/resolve`. Phần chung với các tuyến khác:

- IoC (Phase 3, Đợt 6): `GET /ioc/lists`, `GET /ioc/entries`, `GET /ioc/exclusions` (`ioc.read`); `POST /ioc/imports`, `POST /ioc/revoke`, `POST /ioc/exclusions`, `DELETE /ioc/exclusions/{value}`, `DELETE /ioc/lists/{list_id}` (`ioc.write`, có CSRF). `POST /ioc/imports` nhận thân `text/csv` tối đa 3 MiB, hoặc với `format=stix` là `application/json` tối đa 16 MiB. Tham số và mã lỗi ở [LLD 17 mục 7](17-ioc.md#7-hợp-đồng-quyền-và-kiểm-toán).
- `username` có trong `CheckedIdentity` và `AdminActor`. Bên nhận chỉ dùng để hiển thị và ghi lịch sử; mọi quyết định quyền vẫn theo `user_id`, vai trò và phạm vi nhóm.
- Event Search nhận tối đa 50 cặp `event_id` và giờ phát sinh trong một lượt đọc, dùng cho sự kiện của cảnh báo. Giờ phát sinh chỉ thu hẹp chỗ tìm. Quy tắc đọc, phạm vi nhóm, phạm vi chặn và kiểm toán giữ nguyên như đọc một sự kiện. Đọc một sự kiện theo ID cũng nhận giờ phát sinh (`event_time`).
- `POST /alerts/status` và `POST /alerts/export` nhận thân yêu cầu tối đa 32 KiB. Các tuyến ghi luật có thân nhận tối đa 64 KiB (`MaxRuleBody`): truy vấn 8.192 ký tự và mô tả không lọt mức 8 KiB. Tuyến tìm, truy vấn đã lưu và xuất tệp cũng nhận tối đa 64 KiB. Các tuyến khác giữ mức 8 KiB.
- Tra cứu nâng cao (Phase 3, Đợt 5; đã chạy `POST /events/search`, bốn tuyến truy vấn đã lưu, bốn tuyến tệp xuất và tuyến cây tiến trình): `POST /events/search` (`events.read`, có CSRF); `GET /events/{event_id}/process-tree` (`events.read`); `GET /saved-queries` (`events.read`); `POST /saved-queries`, `PUT /saved-queries/{id}`, `DELETE /saved-queries/{id}?version=` (`saved_queries.write`, có CSRF); `GET /events/exports`, `GET /events/exports/{id}/file` (`events.export`); `POST /events/exports`, `POST /events/exports/{id}/cancel` (`events.export`, có CSRF). Dữ liệu và giới hạn ở [LLD 9.9 mục 10](09-09-tra-cuu-nang-cao.md#10-hợp-đồng-quyền-và-kiểm-toán).

### Phần bổ sung Phase 4

Bốn tuyến lệnh theo [LLD 9.3 mục 6.5](09-03-gui-xuong-agent.md#65-rest), đã duyệt (người dùng, 25/12/2026). Cột cuối ghi ticket đã làm tuyến đó.

| Tuyến sau `/api/v1` | Hành động | Dữ liệu và giới hạn | Ticket |
| --- | --- | --- | --- |
| `POST /commands` | `commands.write`, có CSRF | Tạo lệnh quét cho 1–100 bản cài. Trả 200 với `batch_id` và `targets`: một kết quả cho mỗi bản cài, kể cả khi không tạo được lệnh nào. Gửi lại cùng `batch_id` và cùng nội dung thì nhận lại kết quả cũ. Thân tối đa 64 KiB. | 03, 09 |
| `GET /commands` | `commands.read` | Một trang lệnh trong phạm vi, mới nhất trước. Lọc `machine_id`, `group_id`, `states` (cách nhau bằng dấu phẩy), `created_by_name`, `created_from`, `created_to`, `batch_id`, `alert_id`. `limit` 1–100, mặc định 50. | 08 |
| `GET /commands/{command_id}` | `commands.read` | Một lệnh. Không có, đã xoá theo hạn hay ngoài phạm vi đều trả 404, không nói rõ là trường hợp nào. | 03 |
| `POST /commands/{command_id}/cancel` | `commands.write`, có CSRF | Huỷ lệnh ở Chờ gửi, trả lệnh sau khi huỷ. Không cần thân yêu cầu. | 07 |

`GET /machines/{machine_id}` có thêm hai trường: `supports_scan` (phiên gần nhất của Agent hiện hành có khai nhận lệnh quét, ticket 03) và `last_scan` (lần quét gần nhất, `null` khi chưa có báo cáo, ticket 04).

Mã lỗi mới: `COMMAND_TOO_MANY_TARGETS` (400); `COMMAND_BATCH_CONFLICT`, `COMMAND_ALREADY_SENT`, `COMMAND_ENDED` (409). Khi nào trả mã nào: [LLD 9.3 mục 6.5](09-03-gui-xuong-agent.md#65-rest).

**Nhóm và policy** (Đợt 2) theo [LLD 9.3 mục 23.3](09-03-gui-xuong-agent.md#233-rest), đã duyệt (người dùng, 25/12/2026). Cột cuối ghi ticket đã làm tuyến đó. Mọi tuyến `POST` và `PUT` có CSRF.

| Tuyến sau `/api/v1` | Hành động | Dữ liệu và giới hạn | Ticket |
| --- | --- | --- | --- |
| `GET /agent-groups/tree` | `groups.read` | Cây nhóm trong phạm vi, số Máy theo trạng thái áp dụng, và tên các nhóm xoá trong 460 ngày gần nhất. Tối đa 2.000 nhóm. | 14, 18 |
| `POST /agent-groups` | `groups.write` | Như hiện nay, thêm `parent_id` tuỳ chọn; bỏ trống là nhóm gốc. | 14 |
| `POST /agent-groups/{group_id}/rename` | `groups.write` | Đổi tên, trả nhóm sau khi đổi. Mang `expected_revision`. | 14 |
| `POST /agent-groups/{group_id}/move` | `groups.write` | Dời cả nhánh, trả nhóm và `impact`. `dry_run` thì chỉ tính ảnh hưởng. | 21 |
| `POST /agent-groups/{group_id}/delete` | `groups.write` | Xoá nhóm trống, trả 204. | 21 |
| `GET /agent-groups/{group_id}/policy` | `policies.read` | Giá trị riêng, giá trị có hiệu lực kèm nhóm nguồn, phiên bản. | 15 |
| `PUT /agent-groups/{group_id}/policy` | `policies.write` | Lưu, khoá hoặc mở khoá. Mang `expected_version`; trả `version` và `impact`. `dry_run` thì chưa lưu. | 15, 20 |
| `GET /agent-groups/{group_id}/policy/versions` | `policies.read` | Một trang lịch sử, mới nhất trước, 1–100 bản, mặc định 50. | 19 |
| `GET /agent-groups/{group_id}/policy/versions/{version}` | `policies.read` | Một phiên bản và bản ngay trước nó. | 19 |
| `POST /agent-groups/{group_id}/policy/versions/{version}/restore` | `policies.write` | Quay về bản cũ. Xem trước, xác nhận và trả về như `PUT`. | 19 |
| `POST /machines/move` | `machines.move` | Chuyển 1–100 Máy sang một nhóm. Thân tối đa 64 KiB. Trả 200 với một kết quả cho mỗi Máy: `moved`, `unchanged`, `conflict`, `ended` hoặc `out_of_scope`. | 22 |
| `POST /events/search`, `POST /events/exports` | Như hiện nay | Thân nhận thêm `group_id` tuỳ chọn, gồm cả nhóm con; việc xuất trả lại `group_id` ([LLD 9.9 mục 5.4](09-09-tra-cuu-nang-cao.md#54-lọc-theo-nhóm-máy)). | 23 |

`GET /machines` nhận thêm `policy_state` (`applied`, `pending`, `failed`, `unsupported`) và `policy_slow=true`; mỗi Máy có thêm hai trường đó (ticket 16, 18). `GET /machines/{machine_id}` thêm `policy`, tình trạng từng mục (ticket 16). `GET /agent-groups` mở cho cả ba vai trò và bỏ nhóm đã xoá (ticket 14). `group_id` ở `GET /machines`, `GET /commands`, `GET /alerts` và `GET /alerts/summary` gồm cả nhóm con (ticket 23).

Mã lỗi mới, đều 409: `GROUP_CHANGED`, `GROUP_TOO_DEEP`, `GROUP_CYCLE`, `GROUP_LIMIT`, `GROUP_ROOT_FIXED`, `GROUP_NOT_EMPTY`, `APPROVAL_GROUP_CHANGED`, `POLICY_SECTION_LOCKED`, `POLICY_IMPACT_CHANGED`. `GROUP_NAME_CONFLICT` đã có. `POLICY_VERSION_CONFLICT` dùng chung tên với cấu hình bảo mật; tuyến cho biết là policy nào. Khi nào trả mã nào: [LLD 9.3 mục 23.3](09-03-gui-xuong-agent.md#233-rest).

**Loại trừ quét, chặn ứng dụng, tệp cách ly** (Đợt 3) theo [LLD 9.4 mục 8.4](09-04-ket-qua-bao-ve-tai-may.md#84-rest), đã duyệt (người dùng, 26/12/2026). Khuôn JSON của từng trường ở mục đó. Hai tuyến `POST` có CSRF.

| Tuyến sau `/api/v1` | Hành động | Dữ liệu và giới hạn | Ticket |
| --- | --- | --- | --- |
| `GET /quarantine` | `quarantine.read` | Tệp đang cách ly của một bản cài, mới cách ly trước. `agent_id` bắt buộc; `item_id` hỏi đúng một mục, kể cả mục đã rời khu cách ly. `limit` 1–100, mặc định 50. | 29, 30 |
| `POST /quarantine/restore` | `quarantine.write` | Tạo lệnh khôi phục và ngoại lệ cho nội dung tệp trên đúng bản cài đó. Trả 200 với `command_id` và `existing`. | 31 |
| `GET /file-exceptions` | `quarantine.read` | Ngoại lệ còn hiệu lực của một bản cài. `agent_id` bắt buộc; `limit` như trên. | 32 |
| `POST /file-exceptions/remove` | `quarantine.write` | Gỡ ngoại lệ của một SHA-256, trả 204. | 32 |
| `GET`, `PUT /agent-groups/{group_id}/policy`, và `GET …/versions/{version}` | Như trên | Thêm hai danh sách. Thân của `PUT` tối đa 2 MiB; vắng `scan_exclusions` hay `app_blocks` là giữ nguyên, còn `null` là yêu cầu sai. `impact.losses[]` thêm `lists`, và `scan_schedule` là `null` khi nhóm đó không mất lịch. | 27, 28 |
| `GET /commands`, `GET /commands/{command_id}` | Như trên | Có cả lệnh khôi phục: `kind` là `restore`, `scan_mode` là `null`, `restore` là tệp của lệnh. | 31 |
| `GET /alerts/{alert_id}/events`, `GET /alerts/{alert_id}/matches` | Như trên | Mỗi sự kiện thêm `quarantine_item_id` ([06.19 mục 6.4](19-alert-management.md#64-chi-tiết-và-sự-kiện)). | 31 |
| `GET /events/{event_id}/process-tree` | Như trên | Mỗi nút thêm `blocked` ([LLD 9.9 mục 9.2](09-09-tra-cuu-nang-cao.md#92-dựng-cây)). | 28 |

Mã lỗi mới: `POLICY_ENTRY_INVALID` (400, thân lỗi thêm `entries`); `POLICY_TOO_MANY_ENTRIES` (409, thêm `groups`), `POLICY_TOO_LARGE`, `AGENT_ENDED`, `AGENT_UNSUPPORTED`, `RESTORE_NO_HASH`, `FILE_EXCEPTION_LIMIT` (409). Agent Management gửi `entries` và `groups` trong metadata của lỗi; API Gateway không đọc được thì vẫn trả đúng mã, với mảng rỗng. Khi nào trả mã nào: [LLD 9.4 mục 8.4](09-04-ket-qua-bao-ve-tai-may.md#84-rest).

**Huỷ đăng ký, mã gỡ, cấp lại bí mật** (Đợt 4) theo [LLD 9.7 mục 8.4](09-07-vong-doi-agent.md#84-rest), đã duyệt (người dùng, 26/12/2026). Ba tuyến `POST` có CSRF, thân tối đa 4 KiB. `reason` là một dòng 1–500 ký tự.

| Tuyến sau `/api/v1` | Hành động | Dữ liệu và giới hạn | Ticket |
| --- | --- | --- | --- |
| `POST /machines/{machine_id}/agents/{agent_id}/unenroll` | `agents.unenroll` | Thân `{"reason"}`. Trả 200 với `unenrolled_at`, `unenrolled_by`, `reason`, `existing`, `closed_requests`. Đã huỷ từ trước thì trả lại lần huỷ đó, `existing` là `true`. | 35 |
| `POST /machines/{machine_id}/agents/{agent_id}/uninstall-codes` | `uninstall_codes.write` | Thân `{"reason", "expires_in_seconds"}`, hạn 3.600–604.800. Trả 201 với `code`, `issued_at`, `expires_at`. Đây là lần duy nhất mã ra khỏi server: không tuyến nào đọc lại được, và API Gateway không ghi nó vào log hay thông điệp lỗi. | 37 |
| `POST /machines/{machine_id}/agents/{agent_id}/uninstall-secret/rotate` | `uninstall_codes.write` | Thân `{"reason"}`. Trả 202 với `requested_at`, `requested_by`, `existing`: bí mật mới chưa có hiệu lực cho tới khi Agent xác nhận đã lưu. | 39 |
| `GET /machines` | Như trên | `lifecycle` nhận thêm `ended`, và `unenrolled`, `uninstalled` để lấy riêng từng loại. Máy đã kết thúc có `agent_id`, `connection`, `policy_state` là `null`. | 35 |
| `GET /machines/{machine_id}` | Như trên | Mỗi bản cài thêm `unenrollment` và `uninstall`, đủ các trường của hai message ở [LLD 9.7 mục 8.3](09-07-vong-doi-agent.md#83-dịch-vụ-mới), giá trị vắng là `null`. `lifecycle` của Máy chỉ còn lịch sử là của bản cài mới nhất, trước đây là `null`. | 35, 37–39 |
| `GET /commands`, `GET /commands/{command_id}` | Như trên | `cancel_reason` và `reason` thêm `agent_unenrolled`, `agent_uninstalled`. | 35, 38 |

Mã lỗi mới, đều 409: `UNINSTALL_SECRET_NOT_STORED`, `UNINSTALL_SECRET_LOST`. Ba tuyến dùng lại `AGENT_UNSUPPORTED`, và `AGENT_ENDED` với `ended_reason` ở ngay thân lỗi: `replaced`, `unenrolled`, `uninstalled`, `certificate_revoked`, `certificate_expired`, hoặc `null` khi Agent Management không cho biết. Khi nào trả mã nào: [LLD 9.7 mục 8.4](09-07-vong-doi-agent.md#84-rest).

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
  // Tìm sự kiện bằng câu truy vấn pipe (LLD 9.9). Câu chỉ có điều kiện trả page,
  // câu có stats trả counts. Cùng ngân sách lượt đọc và cùng quy tắc kiểm toán với
  // ReadEvents. Hết giờ sau khi đã tìm được một phần thì trả page với
  // complete = false. Lỗi: INVALID_ARGUMENT khi câu (EVENT_QUERY_INVALID kèm một
  // detail QueryProblem cho mỗi chỗ sai), khoảng giờ, cỡ trang hay cursor sai;
  // RESOURCE_EXHAUSTED như ReadEvents; DEADLINE_EXCEEDED khi hết giờ trước khi
  // tìm được phần nào.
  rpc SearchEvents(SearchEventsRequest) returns (SearchEventsResponse);
  // ListSavedQueries trả truy vấn đã lưu của người gọi và truy vấn người khác chia sẻ
  // (LLD 9.9 mục 7). Lỗi: PERMISSION_DENIED; UNAVAILABLE khi Event Search không có
  // PostgreSQL.
  rpc ListSavedQueries(ListSavedQueriesRequest) returns (ListSavedQueriesResponse);
  // SaveQuery lưu mới (query_id rỗng) hoặc sửa một truy vấn. Lỗi: INVALID_ARGUMENT khi
  // tên, khoảng giờ hay mốc thời gian sai (câu không dịch được thì EVENT_QUERY_INVALID);
  // PERMISSION_DENIED cho Read-only, hoặc sửa truy vấn chia sẻ của người khác mà không
  // phải Administrator; NOT_FOUND khi không có hoặc là truy vấn riêng của người khác;
  // ABORTED SAVED_QUERY_CHANGED; ALREADY_EXISTS SAVED_QUERY_NAME_TAKEN;
  // FAILED_PRECONDITION SAVED_QUERY_LIMIT; UNAVAILABLE khi không ghi được kiểm toán.
  rpc SaveQuery(SaveQueryRequest) returns (SaveQueryResponse);
  // DeleteSavedQuery xoá một truy vấn theo đúng bản người gọi đang thấy. Lỗi như SaveQuery.
  rpc DeleteSavedQuery(DeleteSavedQueryRequest) returns (DeleteSavedQueryResponse);
  // CreateExport ghi một lượt xuất tệp chạy nền (LLD 9.9 mục 8). Lỗi: INVALID_ARGUMENT khi
  // định dạng, mốc thời gian hay khoảng giờ sai (câu không dịch được hoặc có stats thì
  // EVENT_QUERY_INVALID); PERMISSION_DENIED cho Read-only; ALREADY_EXISTS
  // EXPORT_IN_PROGRESS; UNAVAILABLE khi không đọc được mốc của kho, không ghi được kiểm
  // toán hoặc Event Search không có PostgreSQL.
  rpc CreateExport(CreateExportRequest) returns (CreateExportResponse);
  // ListExports trả các lượt xuất của người gọi còn trong 24 giờ. Lỗi: PERMISSION_DENIED,
  // UNAVAILABLE.
  rpc ListExports(ListExportsRequest) returns (ListExportsResponse);
  // DownloadExport trả tệp của một lượt đã xong: phần đầu mang job, các phần sau mang
  // data. Kiểm toán events.export_download commit trước phần đầu. Lỗi: PERMISSION_DENIED,
  // kèm EXPORT_SCOPE_CHANGED khi phạm vi nhóm hiện tại không bao trùm lúc tạo tệp;
  // NOT_FOUND khi không có, của người khác hoặc đã hết hạn; FAILED_PRECONDITION khi việc
  // chưa xong hay đã hỏng (EXPORT_NOT_READY), hoặc phạm vi bị chặn đã rộng hơn lúc dựng
  // tệp (EXPORT_STALE: tệp bị xoá, lượt thành failed); UNAVAILABLE.
  rpc DownloadExport(DownloadExportRequest) returns (stream DownloadExportResponse);
  // CancelExport huỷ một lượt chưa xong, hoặc xoá tệp của lượt đã xong (LLD 9.9 mục 8.4):
  // lượt thành cancelled, phần tệp bị xoá, kiểm toán events.export_cancel. Lượt đã failed
  // hay cancelled thì trả nguyên. Lỗi: PERMISSION_DENIED; NOT_FOUND như DownloadExport;
  // UNAVAILABLE.
  rpc CancelExport(CancelExportRequest) returns (CancelExportResponse);
  // GetProcessTree dựng cây tiến trình quanh một sự kiện (LLD 9.9 mục 9): các tiến trình
  // cha, tiến trình của sự kiện và các tiến trình con, trong phạm vi nhóm và phạm vi chặn
  // như ReadEvents. Kiểm toán events.process_tree commit trước khi trả. Hết 15 giây thì trả
  // phần đã dựng với complete = false, không phải lỗi. Lỗi: INVALID_ARGUMENT (event_id hay
  // event_time sai; EVENT_NO_PROCESS khi sự kiện không gắn tiến trình nào),
  // RESOURCE_EXHAUSTED (EVENT_USER_QUERY_LIMIT, EVENT_GLOBAL_QUERY_LIMIT), NOT_FOUND (sự
  // kiện không có hoặc ngoài phạm vi), DEADLINE_EXCEEDED khi hết giờ trước khi dựng được gì,
  // UNAVAILABLE.
  rpc GetProcessTree(GetProcessTreeRequest) returns (GetProcessTreeResponse);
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
  string quarantine_item_id = 11; // Mục cách ly mà sự kiện nói tới (edr.item_id); rỗng khi không có. Chỉ có khi đọc theo ID, không có ở danh sách và kết quả tìm.
}

// Một truy vấn đã lưu (LLD 9.9 mục 7).
message SavedQuery {
  string query_id = 1; // Do Event Search cấp.
  string owner_id = 2; // User ID của người lưu.
  string owner_name = 3; // Tên đăng nhập lúc lưu, để hiện "của ai".
  string name = 4; // Tên người dùng đặt, tối đa 100 ký tự.
  string query = 5; // Câu pipe nguyên văn, mỗi lần chạy dịch lại.
  uint32 range_seconds = 6; // Khoảng giờ tính lùi từ lúc chạy, 60 giây tới 30 ngày.
  string time_basis = 7; // event hoặc received.
  bool shared = 8; // Cả đội thấy và chạy được.
  uint32 version = 9; // Tăng mỗi lần sửa; sửa hay xoá kèm số cũ thì bị từ chối.
  google.protobuf.Timestamp updated_at = 10; // Lần lưu gần nhất.
}

// Yêu cầu danh sách truy vấn đã lưu.
message ListSavedQueriesRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người xem, do IAM xác nhận.
}

// Truy vấn của người gọi đứng trước, rồi truy vấn chia sẻ của người khác; trong mỗi
// phần xếp theo tên.
message ListSavedQueriesResponse {
  repeated SavedQuery items = 1;
  bool truncated = 2; // Danh sách quá lớn cho một phản hồi: còn truy vấn chia sẻ chưa gửi.
}

// Lưu mới hoặc sửa một truy vấn. Mọi trường nội dung được ghi đè khi sửa.
message SaveQueryRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Người lưu; username thành owner_name khi lưu mới.
  string query_id = 2; // Rỗng là lưu mới.
  uint32 version = 3; // Bản đang sửa; 0 khi lưu mới.
  string name = 4; // Khoảng trắng hai đầu bị bỏ.
  string query = 5; // Phải dịch được theo cú pháp của trang Sự kiện.
  uint32 range_seconds = 6;
  string time_basis = 7; // event hoặc received.
  bool shared = 8;
}

// Truy vấn sau khi lưu.
message SaveQueryResponse {
  SavedQuery saved = 1;
}

// Xoá một truy vấn.
message DeleteSavedQueryRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
  string query_id = 2;
  uint32 version = 3; // Bản người xoá đang thấy.
}

// Đã xoá.
message DeleteSavedQueryResponse {}

// Một lượt xuất tệp (LLD 9.9 mục 8).
message ExportJob {
  string job_id = 1;
  string query = 2; // Câu đã ghép các ô lọc; rỗng là mọi sự kiện trong khoảng.
  google.protobuf.Timestamp from = 3; // Khoảng đã chốt lúc tạo.
  google.protobuf.Timestamp to = 4;
  string time_basis = 5; // event hoặc received.
  string format = 6; // csv hoặc jsonl.
  string state = 7; // queued, running, done, failed hoặc cancelled.
  // Mã lý do khi failed, ví dụ EXPORT_TOO_LARGE; hoặc EXPORT_SCOPE_CHANGED trên lượt
  // done mà phạm vi nhóm hiện tại của người gọi không còn tải được.
  string reason = 8;
  int64 row_count = 9; // Số sự kiện đã ghi vào tệp.
  google.protobuf.Timestamp created_at = 10;
  google.protobuf.Timestamp expires_at = 11; // Vắng khi việc chưa kết thúc.
  string group_id = 12; // Nhóm đã chọn lúc tạo; rỗng là không lọc theo nhóm.
}

message CreateExportRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Phạm vi nhóm của nó được chốt vào việc.
  string query = 2; // Câu pipe, Console đã ghép ô bản cài và loại.
  google.protobuf.Timestamp from = 3; // Vắng: 24 giờ trước to.
  google.protobuf.Timestamp to = 4; // Vắng: lúc nhận yêu cầu.
  string time_basis = 5; // event (mặc định) hoặc received.
  string format = 6; // csv hoặc jsonl.
  repeated string group_ids = 7; // Như SearchEventsRequest.group_ids; thu hẹp phạm vi của việc.
  string group_id = 8; // Nhóm người dùng đã chọn, để trang xuất ghi tên.
}
message CreateExportResponse {
  ExportJob job = 1;
}
message ListExportsRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1;
}
message ListExportsResponse {
  repeated ExportJob items = 1; // Mới tạo trước, tối đa 100.
}
message DownloadExportRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Chỉ chủ việc tải được.
  string job_id = 2;
}
message CancelExportRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Chỉ chủ việc huỷ được.
  string job_id = 2;
}
message CancelExportResponse {
  ExportJob job = 1; // Trạng thái sau khi huỷ.
}
message DownloadExportResponse {
  ExportJob job = 1; // Chỉ có ở phần đầu.
  bytes data = 2; // Một đoạn của tệp đã giải nén, tối đa 256 KiB.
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

// Một lượt tìm bằng câu truy vấn. API Gateway điền actor và holds như ReadEventsRequest.
message SearchEventsRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Phạm vi do IAM xác nhận.
  edr.internal.agentmanagement.v1.GetUplinkHoldsResponse holds = 2; // Ảnh chụp riêng cho lượt đọc này.
  string query = 3; // Câu truy vấn, tối đa 8.192 ký tự; rỗng là mọi sự kiện trong khoảng.
  google.protobuf.Timestamp from = 4; // Cận dưới đóng, mặc định 24 giờ trước cận trên.
  google.protobuf.Timestamp to = 5; // Cận trên mở, mặc định giờ của Event Search.
  string time_basis = 6; // event (mặc định) hoặc received.
  string agent_id = 7; // Bỏ trống để tìm mọi bản cài trong phạm vi.
  uint32 class_uid = 8; // 0 nghĩa là mọi loại.
  uint32 limit = 9; // 0 dùng 50, tối đa 200.
  string cursor = 10; // Mốc đi tiếp của cùng câu và cùng bộ lọc; câu khác thì lỗi.
  EventGroup group = 11; // Câu có stats và group thì trả danh sách của nhóm đó thay cho bảng đếm.
  repeated string group_ids = 12; // Các nhóm đã bung từ group_id (LLD 9.3 mục 23.4); rỗng là không lọc theo nhóm.
  string group_id = 13; // Nhóm người dùng đã chọn: tính vào dấu vân tay của cursor và ghi kiểm toán.
}

// Một nhóm của bảng đếm mà người dùng mở ra xem.
message EventGroup {
  string field = 1; // Trường đã đếm.
  optional string value = 2; // Giá trị của nhóm; vắng là "không có trường này".
}

// Kết quả của SearchEvents, tuỳ câu.
message SearchEventsResponse {
  oneof result {
    EventPage page = 1; // Câu chỉ có điều kiện.
    EventCounts counts = 2; // Câu có stats.
  }
}

// Một trang kết quả tìm, mới nhất trước.
message EventPage {
  repeated EventItem items = 1; // Như ReadEvents, không có ocsf_json.
  string next_cursor = 2; // Rỗng khi đã tìm hết khoảng.
  // false: hết giờ trước khi đủ trang hay hết khoảng. Danh sách rỗng khi đó không có
  // nghĩa là không có sự kiện.
  bool complete = 3;
  google.protobuf.Timestamp searched_to = 4; // Đã tìm từ cận trên về tới giờ này.
}

// Bảng đếm của câu "stats count by".
message EventCounts {
  string field = 1; // Trường sau by.
  repeated EventCount items = 2; // Tối đa 1.000 nhóm, nhiều nhất trước.
  int64 total_groups = 3; // Số nhóm đạt ngưỡng, kể cả nhóm không nằm trong items.
  int64 total_events = 4; // Số sự kiện khớp câu.
  int64 missing = 5; // Sự kiện khớp mà không có trường này.
  // Khoảng đã đếm, kể cả khi người gọi để server chọn mặc định: mở một nhóm thì tìm đúng khoảng này.
  google.protobuf.Timestamp from = 6;
  google.protobuf.Timestamp to = 7; // Cận trên, không tính chính nó.
}

// Một nhóm của bảng đếm.
message EventCount {
  string value = 1; // Giá trị của trường, dạng chữ.
  int64 count = 2; // Số sự kiện, mỗi sự kiện đếm một lần.
}

// Một chỗ sai trong câu truy vấn, đi trong detail của lỗi EVENT_QUERY_INVALID.
message QueryProblem {
  string reason = 1; // Mã ổn định, ví dụ FIELD_UNKNOWN.
  uint32 offset = 2; // Vị trí byte trong query, để console tô đỏ.
  uint32 length = 3; // Số byte của đoạn sai; 0 khi thiếu thứ gì đó ở cuối câu.
  string message = 4; // Câu giải thích tiếng Việt.
}

// Một lượt xem cây tiến trình. API Gateway điền actor và holds như ReadEventsRequest.
message GetProcessTreeRequest {
  edr.internal.agentmanagement.v1.AdminActor actor = 1; // Phạm vi do IAM xác nhận.
  edr.internal.agentmanagement.v1.GetUplinkHoldsResponse holds = 2; // Ảnh chụp riêng cho lượt đọc này.
  string event_id = 3; // Sự kiện đang xem, ID hex thường đủ 64 ký tự.
  google.protobuf.Timestamp event_time = 4; // Giờ phát sinh của nó, để kho chỉ tìm ở đúng giờ đó. Bắt buộc.
}

// Cây tiến trình quanh một sự kiện.
message GetProcessTreeResponse {
  repeated ProcessNode nodes = 1; // Cha đứng trước con. Tối đa 200 nút.
  string focus_node_id = 2; // Nút của tiến trình gắn với sự kiện đang xem.
  bool truncated = 3; // Còn tiến trình con chưa hiện: quá tầng, quá số nút hoặc quá số sự kiện một lượt đọc.
  bool complete = 4; // false: hết giờ, còn tầng chưa tìm.
}

// Một tiến trình trong cây. Tiến trình được nhận ra bằng bản cài, PID và giờ tạo, vì
// Windows dùng lại PID ngay khi tiến trình cũ kết thúc.
message ProcessNode {
  string node_id = 1; // Chỉ có nghĩa trong phản hồi này.
  string parent_node_id = 2; // Rỗng ở nút trên cùng.
  ParentLink parent_link = 3; // Liên kết với nút cha; UNSPECIFIED ở nút trên cùng.
  int64 pid = 4;
  google.protobuf.Timestamp started_at = 5; // Giờ tạo tiến trình; vắng khi không có sự kiện khởi chạy.
  google.protobuf.Timestamp ended_at = 6; // Vắng khi chưa thấy sự kiện kết thúc.
  string name = 7;
  string path = 8;
  string cmd_line = 9; // Cắt ở 2.048 ký tự.
  string user_name = 10;
  string event_id = 11; // Sự kiện khởi chạy, để mở chi tiết; rỗng khi không có.
  google.protobuf.Timestamp event_time = 12; // Giờ phát sinh của sự kiện khởi chạy.
  bool blocked = 13; // Chặn ứng dụng không cho chạy: tiến trình chưa bao giờ chạy, không có con (LLD 9.4 mục 8.2).
}

// Cách một nút được nối với cha. Nút cha không có event_id khi liên kết là MISSING hoặc
// NOT_SEARCHED: chỉ biết PID của nó.
enum ParentLink {
  PARENT_LINK_UNSPECIFIED = 0;
  PARENT_LINK_EXACT = 1; // Khớp PID và giờ tạo tiến trình cha.
  PARENT_LINK_INFERRED = 2; // Suy đoán: lần khởi chạy gần nhất có PID đó trước khi con ra đời.
  PARENT_LINK_MISSING = 3; // Không có sự kiện khởi chạy của PID cha.
  PARENT_LINK_NOT_SEARCHED = 4; // Chưa tìm cha: quá 10 tầng hoặc hết giờ.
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
  // Tra kho gom kiểm toán. Kiểm lại phiên và quyền audit.read; ghi audit.read
  // trong cùng giao dịch trước khi trả (06.23 mục 8.7).
  rpc ListAuditRecords(ListAuditRecordsRequest) returns (ListAuditRecordsResponse);
  // Mọi dòng khớp bộ lọc, theo lô (06.23 mục 8.7). Kiểm lại phiên và quyền
  // audit.export, ghi audit.export trước lô đầu. Quá trần trả FAILED_PRECONDITION
  // lý do EXPORT_TOO_LARGE và không gửi lô nào.
  rpc ExportAuditRecords(ExportAuditRecordsRequest) returns (stream ExportAuditRecordsResponse);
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
  string username = 7; // Tên đăng nhập, để Console lọc "của tôi" và hiển thị; không cấp quyền.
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

// Bộ lọc của trang Kiểm toán; trường rỗng là không lọc.
message AuditFilter {
  string actor = 1;                   // ID người thực hiện hoặc tên đăng nhập.
  string action = 2;                  // Ví dụ users.create.
  string object_type = 3;             // Ví dụ user, agent, rule, alert.
  string object_id = 4;               // ID đối tượng.
  string service = 5;                 // Nơi ghi, ví dụ identity-access.
  string outcome = 6;                 // success hoặc failure.
  google.protobuf.Timestamp from = 7; // Cận dưới, gồm; vắng là 24 giờ trước to hoặc trước bây giờ.
  google.protobuf.Timestamp to = 8;   // Cận trên, không gồm; vắng là không chặn.
}

// Một dòng của kho gom. Cột NULL đi qua dây là chuỗi rỗng.
message AuditRecord {
  string id = 1;                              // UUID của bản ghi.
  google.protobuf.Timestamp occurred_at = 2;  // Giờ thao tác theo nơi ghi.
  string service = 3;                         // Nơi ghi.
  string event_type = 4;                      // Nhóm sự kiện của nơi ghi.
  string actor_type = 5;                      // user, operator, system, agent hoặc anonymous.
  string actor_id = 6;                        // Rỗng khi anonymous.
  string actor_username = 7;                  // Chỉ có khi người thực hiện là tài khoản.
  string actor_ip = 8;                        // IP quan sát, rỗng nếu không có kết nối.
  string agent_id = 9;                        // Chỉ khi Agent là bên gọi.
  string action = 10;                         // Việc đã làm hoặc đã thử.
  string object_type = 11;                    // Loại đối tượng.
  string object_id = 12;                      // ID đối tượng, rỗng nếu không xác định.
  string outcome = 13;                        // success hoặc failure.
  string reason_code = 14;                    // Mã lý do khi thất bại.
  string operation_reason = 15;               // Lý do quản trị, có thể là chữ người dùng gõ.
  string request_id = 16;                     // Nối các dòng của cùng một lần gọi.
  string details_json = 17;                   // Nguyên JSON của cột details; rỗng là NULL.
  google.protobuf.Timestamp received_at = 18; // Giờ vào kho gom.
}

message ListAuditRecordsRequest {
  SessionRequest session = 1; // Để Identity & Access kiểm lại phiên và quyền.
  AuditFilter filter = 2;     // Vắng là không lọc, 24 giờ gần nhất.
  int32 limit = 3;            // 0 là mặc định 50; tối đa 200.
  string cursor = 4;          // next_cursor của trang trước; rỗng ở trang đầu.
}

// Tình trạng của một nơi gửi mốc đầy đủ (06.23 mục 8.5).
message AuditSource {
  string service = 1;                           // Tên nơi gửi.
  google.protobuf.Timestamp complete_until = 2; // Vắng: chưa nhận mốc nào.
  bool stale = 3;                               // Im quá 60 giây, hoặc mốc tụt quá 60 giây.
}

message ListAuditRecordsResponse {
  repeated AuditRecord items = 1;               // Mới nhất trước. Ít hơn limit khi bằng chứng của trang quá lớn.
  string next_cursor = 2;                       // Rỗng khi hết.
  repeated AuditSource sources = 3;             // Mỗi service gửi mốc một dòng, theo thứ tự tên.
  int64 rejected_count = 4;                     // Số bản tin kho gom đã từ chối, không theo bộ lọc.
  google.protobuf.Timestamp complete_until = 5; // Mốc nhỏ nhất của các nơi đó; vắng khi còn nơi chưa gửi mốc.
}

message ExportAuditRecordsRequest {
  SessionRequest session = 1; // Để Identity & Access kiểm lại phiên và quyền.
  AuditFilter filter = 2;     // Cùng bộ lọc với ListAuditRecords; vắng là 24 giờ gần nhất.
}

message ExportAuditRecordsResponse {
  repeated AuditRecord items = 1; // Một lô, mới nhất trước, tối đa 500 dòng.
}
```

### Phần bổ sung Phase 5

Tuyến tích hợp và email theo [06.19 mục 22.3](19-alert-management.md#223-rest-và-quyền) (quy tắc) và [06.22 mục 25.3](22-integration-service.md#253-rest) (máy chủ thư, lịch sử), đã duyệt và đã có mã. Khuôn JSON ở [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml). `email_rules.write` và `integrations.write` chỉ Administrator có và đòi phạm vi toàn bộ nhóm; Identity & Access kiểm vai trò, service giữ dữ liệu kiểm lại vai trò và phạm vi. Mọi tuyến `POST`, `PUT` và `DELETE` có CSRF.

| Tuyến sau `/api/v1` | Hành động | Dữ liệu và giới hạn |
| --- | --- | --- |
| `GET /integrations` | `integrations.read` (ba vai trò) | Tình trạng SIEM (`siem`), email (`smtp`) và các nguồn IoC (`ioc_sources`), không có địa chỉ hay cấu hình. |
| `GET`, `PUT /integrations/smtp` | `integrations.write` | Cấu hình máy chủ thư. Không lượt đọc nào trả mật khẩu; vắng `password` khi lưu là giữ mật khẩu cũ. Thân của `PUT` tối đa 128 KiB. |
| `POST /integrations/smtp/test` | `integrations.write` | Gửi một thư thử bằng cấu hình đã lưu. |
| `GET`, `POST /integrations/ioc-sources` | `integrations.write` | Cấu hình các nguồn IoC; khai nguồn (201). Đọc cũng đòi quyền ghi vì có URL và tài khoản; không trả mật khẩu hay token. |
| `PUT /integrations/ioc-sources/{source_id}` | `integrations.write` | Sửa mang `version`; vắng `secret` hay `ca_pem` là giữ giá trị cũ. Thân tối đa 128 KiB. |
| `DELETE /integrations/ioc-sources/{source_id}` | `integrations.write` | Xoá nguồn và danh sách của nó; `?version=` là bản đang thấy. Trả `{removed_values, list_removal_pending}` ([06.22 mục 39.6](22-integration-service.md#396-tắt-xoá-và-xoá-lại)). |
| `POST /integrations/ioc-sources/{source_id}/test`, `…/enable`, `…/disable` | `integrations.write` | Kéo thử bằng cấu hình đã lưu; bật và tắt mang `version` ([06.22 mục 41.3](22-integration-service.md#413-rest)). |
| `POST /integrations/ioc-sources/{source_id}/pull` | `integrations.write` | Áp hoặc bỏ bản kéo chờ xác nhận; thân `{"pull_id","would_remove","accept"}`, trả `{removed_values}`; 409 `IOC_PULL_CHANGED` hay `IOC_SOURCE_BUSY`. |
| `GET`, `POST /email-rules` | `email_rules.write` | Mọi quy tắc và tình trạng phần chờ giao; tạo quy tắc (201). Đọc cũng đòi quyền ghi vì có địa chỉ người nhận. |
| `PUT`, `DELETE /email-rules/{rule_id}` | `email_rules.write` | Sửa mang `revision` trong thân, xoá mang `?revision=`. Thân tối đa 8 KiB. |
| `POST /email-history/search` | `email_rules.write` | Lịch sử gửi 30 ngày. Dùng `POST` để địa chỉ người nhận không nằm trong URL. |
| `GET /email-history/{entry_id}` | `email_rules.write` | Cảnh báo của một thư, 100 mục một trang. |
| `GET /email-history/rule-health` | `email_rules.write` | Số thư chờ, hỏng và bị từ chối theo quy tắc. |

### Phần bổ sung Phase 6

Khuôn JSON ở [OpenAPI nháp](../../.scratch/phase-1-danh-tinh/06-23-openapi.yaml). Mã lỗi của từng tuyến và mã từ chối gói ở [06.20 mục 9.5](20-update-service.md#95-rest). `packages.write` chỉ Administrator có; Update Service, và Detection engine với gói luật, kiểm lại vai trò và đòi phạm vi toàn bộ nhóm. Mọi tuyến `POST`, `PUT` và `DELETE` có CSRF.

| Tuyến sau `/api/v1` | Hành động | Dữ liệu và giới hạn |
| --- | --- | --- |
| `GET /packages` | `packages.read` (ba vai trò) | Gói trong kho và gói nào đang được dùng, mã khoá công khai server đang tin, tệp khoá bị bỏ qua, chỗ trống của kho và phiên bản EDR Server. `uploads` là lượt nhập đang chạy và 10 lượt gần nhất, rỗng với người không nhập được gói. Không nhận tham số nào. |
| `POST /package-uploads` | `packages.write` | Mở lượt nhập, thân `{file_name, size_bytes}`, trả 201 `{upload, part_bytes}`. Cả hệ thống mỗi lúc một lượt. |
| `PUT /package-uploads/{upload_id}/content` | `packages.write` | Gửi một phần, thân `application/octet-stream` đúng 4 MiB trừ phần cuối, vị trí ở `?offset=`. Chỉ người mở lượt gửi được. API Gateway nhận mỗi lúc một phần. Gói bị từ chối vẫn trả 200, với `state` là `failed` và `error_code`. |
| `GET /package-uploads/{upload_id}` | `packages.write` | Tiến độ của lượt. |
| `POST /package-uploads/{upload_id}/cancel` | `packages.write` | Huỷ lượt đang nhận, của bất kỳ ai. Không huỷ được khi server đã bắt đầu kiểm. |
| `DELETE /packages/{package_id}` | `packages.write` | Xoá gói Agent hoặc bộ nhận diện khi Agent Management xác nhận không ai dùng. 204 khi đã xoá, 202 `{"state":"removing"}` khi Agent Management chưa trả lời trong 5 giây; server tự làm nốt. |
| `GET /agent-versions` | `packages.read` | Các phiên bản Agent có trong kho hoặc đang ngừng, để chọn đích cho nhóm. Tối đa 10 bản trong kho. Mỗi bản kèm số nhóm đang lấy làm đích, số Máy trong phạm vi theo trạng thái, số lỗi và số đã thử trong 24 giờ, lần ngừng đang mở; `lock` khi việc nâng cấp đang khoá sau khôi phục database, gồm danh sách đích và chuỗi băm chỉ cho người mở được khoá. Không nhận tham số nào. |
| `GET /machines`, `GET /machines/{machine_id}` | `machines.read` | Thêm `upgrade`: trạng thái nâng cấp Agent, phiên bản đích, lý do lỗi; `null` khi nhóm không có đích. Danh sách thêm tham số `upgrade_state`. |
| `GET /machines`, `GET /machines/{machine_id}` | `machines.read` | Thêm `protection`: lớp bảo vệ lúc này, lý do và từ lúc nào; `null` khi Máy chỉ còn lịch sử hay Agent Management là bản cũ. Danh sách thêm tham số `protection_state` (`on`, `off`, `error`, `unknown`, `not_on` là tắt hoặc lỗi); giá trị lạ nhận 400 ([LLD 9.4 mục 24](09-04-ket-qua-bao-ve-tai-may.md#24-trang-bộ-lọc-quyền-máy-không-đạt)). |
| `POST /machines/{machine_id}/agents/{agent_id}/retry-upgrade` | `agents.retry_upgrade` | Cho một Máy thử lại phiên bản đã lỗi, thân `{version}` là phiên bản người bấm đang thấy. Trả 204. Máy ngoài phạm vi nhận 404. Máy không còn lỗi ở phiên bản đó thì 409 `UPGRADE_NOT_FAILED`, gói không còn trong kho thì 409 `AGENT_VERSION_UNAVAILABLE`. |
| `GET /agent-versions/{version}/failures` | `packages.read` | Một trang các Máy đang lỗi ở phiên bản này, mới nhất trước. `limit` từ 1 tới 100, mặc định 50, và `cursor`. Tên Máy chỉ trong phạm vi; `outside_scope` là số Máy lỗi ngoài phạm vi. |
| `POST /agent-versions/{version}/resume` | `packages.write` | Cho chạy tiếp phiên bản đang ngừng, thân `{halt_id}` là lần ngừng người bấm đang thấy. Trả 204. Lần ngừng đó không còn mở thì 409 `VERSION_NOT_HALTED`. Agent Management đòi phạm vi toàn bộ. |
| `POST /agent-upgrades/unlock` | `packages.write` | Mở khoá sau khôi phục database, thân `{lock_id, targets_digest}` của khoá người bấm đang xem, chuỗi băm viết bằng hex. Trả 204. 409 `UPGRADES_NOT_LOCKED` khi khoá đó đã mở hoặc đã được thay, `UPGRADE_TARGETS_CHANGED` khi đích, xác nhận hạ hay việc ngừng đã đổi. Agent Management đòi phạm vi toàn bộ. |
| `GET /rule-packages` | `packages.read` | Gói luật mà Detection engine đang giữ: chờ xem trước, bị từ chối kèm các luật sai, đang dùng. Không nhận tham số nào. |
| `GET /rule-packages/{package_id}/preview` | `packages.read` | Luật nào thêm, đổi, bỏ, luật nào hết chỗ, và `preview_token` để áp dụng đúng bản đã xem. Không ghi gì. Mỗi người một lượt một lúc, lượt thứ hai nhận 429. |
| `POST /rule-packages/{package_id}/apply` | `packages.write` | Áp dụng bản đã xem trước, thân `{preview_token}`. Tất cả hoặc không gì cả. Luật đã đổi từ lúc xem thì 409 và phải xem lại. Mã lỗi ở [06.16 mục 24.3](16-detection-engine-va-luat.md#243-rest-quyền-và-kiểm-toán). |
| `POST /rule-packages/{package_id}/remove` | `packages.write` | Gỡ một gói, thân `{expected_state}` là tình trạng người bấm đang thấy (`pending`, `rejected`, `applied`). Trả `{paused}`, số luật vừa Tạm dừng. Gói đã đổi tình trạng thì 409. |
| `GET /content-rollout` | `packages.read` | Bản bộ nhận diện đang phát hành, bản trước, bản đang thử, số Máy được giao, đã nạp và lỗi, và `revision` mà mọi thao tác ghi phải gửi lại. Không nhận tham số nào. |
| `GET /content-releases` | `packages.read` | Lịch sử phát hành, mới nhất trước, phân trang bằng `cursor`. |
| `GET /content-releases/{release_id}/machines` | `packages.read` | Máy của một lần phát hành, lọc bằng `state`. Tên Máy chỉ trong phạm vi nhóm, ngoài phạm vi chỉ có số. |
| `POST /content-rollout/release` | `packages.write` | Phát hành một phiên bản trong kho, thân `{version, revision, confirm_bad}`. Mã lỗi ở [06.20 mục 25.3](20-update-service.md#253-rest). |
| `POST /content-rollout/release-now` | `packages.write` | Như trên, thêm `reason` dài 10 tới 500 ký tự. |
| `PUT /content-rollout/trial` | `packages.write` | Chọn nhóm thử và số giờ thử cho lần phát hành kế tiếp, thân `{group_id, hours, revision}`; `group_id` rỗng là không thử. 400 khi chọn nhóm gốc hay giờ ngoài 1–72, 404 khi không có nhóm, 409 `ROLLOUT_CHANGED`. |
| `POST /content-releases/{release_id}/continue` | `packages.write` | Cho bản đang thử bị giữ đi tiếp, thân `{revision, failures_seen, files_seen, lost_seen}`. 409 `ROLLOUT_CHANGED`, `RELEASE_ENDED`. Kiểm toán `content.continue`. |
| `POST /content-releases/{release_id}/drop` | `packages.write` | Bỏ bản đang thử, thân `{revision, reason}`, `reason` không bắt buộc, tối đa 500 ký tự. 409 như trên. Kiểm toán `content.drop`. Server tự giữ lại thì ghi `content.hold`. |
| `POST /content-releases/{release_id}/pause` | `packages.write` | Tạm dừng bản đang thử hoặc đang phát hành, thân `{}`. Không xét `revision`. 409 `RELEASE_ENDED`. Kiểm toán `content.pause`. |
| `POST /content-releases/{release_id}/resume` | `packages.write` | Chạy tiếp một bản đang tạm dừng, thân `{revision}`. 409 `ROLLOUT_CHANGED`, `RELEASE_ENDED`. Kiểm toán `content.resume`. |
| `POST /content-releases/{release_id}/return` | `packages.write` | Quay lại bản trước, thân `{revision, reason}`, `reason` dài 10 tới 500 ký tự. 409 `ROLLOUT_CHANGED`, `RELEASE_ENDED`, `NO_PREVIOUS_CONTENT`, `CONTENT_UNAVAILABLE`. Kiểm toán `content.return`. |
| `GET /rules` | `rules.read` (ba vai trò) | Một trang 100 luật: luật lỗi, luật chậm lịch, rồi theo tên. Tham số `package`, `name` (tối đa 200 ký tự), `dropped_drafts` (`true` hoặc `false`) và `page_token`; tham số lạ hay viết hai lần nhận 400. Trả thêm `next_page_token`, `total`, `failing`, `behind`, `package_names`, `dropped_drafts`. |
| `GET /dashboard/machines`, `GET /dashboard/trend` (**chưa có mã**, ticket 27 và 29) | `machines.read` | Số Máy theo kết quả, tiêu chí, kết nối, phiên bản, nâng cấp, bộ nhận diện; và số liệu từng ngày. Tham số `group_id`, `days` từ 1 tới 365. Quá tải thì 503 `DASHBOARD_BUSY` ([LLD 9.14 mục 9.3](09-14-dashboard-va-so-lieu-theo-ngay.md#93-rest)). |
| `GET /dashboard/objects`, `GET /dashboard/alerts` (**chưa có mã**, ticket 28) | `alerts.read` | Mười đối tượng ở nhiều Máy nhất; cảnh báo theo mức độ và trạng thái, và năm cảnh báo Mới chờ lâu nhất. Tham số `group_id`, `hours` là 24, 168 hoặc 720. |
| `GET /compliance-thresholds` (**chưa có mã**, ticket 26) | `machines.read` | Năm mốc đánh giá Máy của cả tổ chức và `revision`. |
| `PUT /compliance-thresholds` (**chưa có mã**, ticket 26) | `compliance_thresholds.write` | Đổi năm mốc, mang `revision` đã xem; có người đổi trước thì 409 `COMPLIANCE_THRESHOLDS_CHANGED`. Agent Management đòi phạm vi toàn bộ. Kiểm toán `compliance_thresholds.update`. |
| `GET /machines`, `GET /machines/{machine_id}` (**chưa có mã**, ticket 26) | `machines.read` | Thêm `compliance`: đạt, không đạt hay chưa biết, và sáu tiêu chí. Danh sách thêm tham số `compliance`, `rule`, `agent_version` và giá trị `upgrade_state=none`. |
| `GET /alerts` (**chưa có mã**, ticket 28) | `alerts.read` | Thêm tham số `object_type` (`hash`, `ip`, `account`) và `object`, đi cùng nhau. |

Ba mã quy ước khác bảng chung ở đầu mục: ô nhập sai của quy tắc email trả 400 `VALIDATION_FAILED` kèm `fields`, còn của máy chủ thư, địa chỉ nhận thử và ô lọc lịch sử trả 422 cùng mã đó; `INTEGRATION_VERSION_CONFLICT`, `VERSION_CONFLICT`, `EMAIL_RULE_NAME`, `EMAIL_RULE_LIMIT` và `GROUP_UNKNOWN` đều là 409.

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
| Áp tin gỡ của Agent (Phase 4) | Đổi vòng đời, thu hồi chứng chỉ, kết thúc lệnh và thêm outbox, rồi mới ghi audit sau savepoint, người thực hiện là Agent. Lỗi audit thì rollback tới savepoint, commit phần còn lại, tăng metric và ghi log. Agent đã gỡ rồi nên không có gì để từ chối, và chờ thì giữ cả partition ([LLD 9.7 Đ12](09-07-vong-doi-agent.md#12-các-điểm-duyệt-cùng-lld)). |

Với tra cứu Phase 2, bằng chứng gồm người dùng đã kiểm, ID yêu cầu, hành động, bộ lọc đã kiểm hoặc ID sự kiện, khoảng giờ áp dụng và số dòng trả về, kể cả kết quả rỗng. Không chép nội dung sự kiện, protobuf hoặc DLQ vào kiểm toán. Đề xuất lưu bằng chứng ở PostgreSQL của Event Search qua thư viện chung với quyền chỉ thêm. Tách giao dịch này khỏi câu SELECT trên ClickHouse. Không truyền dần kết quả trước khi lưu bằng chứng.

Outbox thuộc database ghi quyết định, gồm ID lần phát sinh duy nhất, loại sự kiện, thời điểm, đối tượng và nội dung được phép. Áp dụng ở Identity & Access khi khoá tài khoản, và ở Agent Management khi đăng ký mới, thay thế hoặc phát hiện nhân bản theo 06.11. Worker lấy các dòng chưa gửi, phát vào topic `alert`, đánh dấu đã gửi sau xác nhận của Redpanda. Khi nhiều worker, chiếm dòng trong thời gian xử lý theo khoá hàng hoặc lease có hạn. Khi crash sau xác nhận trước đánh dấu, lần gửi lại giữ cùng ID phát sinh. Hai lần khoá khác nhau có ID khác. Bên nhận loại trùng theo ID lần phát sinh ([06.19 mục 3](19-alert-management.md)). Từ Phase 3, outbox lưu thêm nhóm và tên Máy (Agent Management) hoặc tên đăng nhập (Identity & Access) trong giao dịch ra quyết định, và bản tin theo khuôn OCSF 2004 chung ([06.19 mục 3.2](19-alert-management.md)). [ADR 0005](../adr/0005-outbox-cho-canh-bao-quan-tri-va-dang-ky.md)

**Thu hồi khẩn cấp.** Agent Management xác thực lại biên mTLS, thao tác từ ngữ cảnh đã kiểm, chuỗi Máy → Agent → chứng chỉ và nhóm thật. Administrator chọn lý do thuộc danh sách `suspected_key_exposure`, `confirmed_key_exposure`, `other_security_incident`. Không áp dụng ngoại lệ khi thiếu quyết định `Check` hoặc khi duyệt thay thế. Khoá hàng chứng chỉ, tạo một ID kiểm toán cho lần thu hồi và ghi quyết định. Nếu chứng chỉ đã bị thu hồi, trả trạng thái đã thu hồi theo hợp đồng 06.11, giữ bằng chứng của lần thu hồi ban đầu. Thử ghi audit sau savepoint. Nếu lỗi, rollback tới savepoint và lưu bằng chứng dự phòng gồm cùng ID, người thực hiện, IP, thời điểm, Máy, Agent, số sê-ri, lý do, kết quả. Commit quyết định và bằng chứng trong cùng giao dịch. Nếu bước dự phòng hoặc commit lỗi, rollback và trả 503. Nếu commit bằng đường dự phòng, trả kết quả thu hồi, phát log/metric không chứa bí mật. Agent Gateway đón trạng thái qua cơ chế thu hồi của 06.11, đóng phiên liên quan, từ chối mở phiên lại và tải gói bằng chứng chỉ thu hồi khi danh sách đã cập nhật.

**Phục hồi.** Worker đọc bằng chứng chưa phục hồi trong database Agent Management, khoá hàng bằng chứng, thực thi `INSERT INTO audit_events (...) VALUES (...) ON CONFLICT DO NOTHING` rồi đánh dấu phục hồi trong cùng giao dịch. Audit ID được cấp trước lần thu hồi, có khoá duy nhất và dùng lại trong mọi lượt phục hồi. Runtime không đọc bảng audit, kể cả dùng `RETURNING`. SQL minh hoạ dùng `ON CONFLICT DO NOTHING` không nêu conflict target để tránh đòi `SELECT` trên cột ID; bảng audit chỉ có khoá duy nhất là ID. Nếu audit hoặc đánh dấu lỗi thì rollback, giữ bằng chứng để thử lại.

**Lệnh của bản cài bị thu hồi** (Phase 4). Hai đoạn trên thêm phần lệnh. Lần thu hồi kết thúc luôn các lệnh chưa xong của bản cài trong cùng giao dịch, trước savepoint, nên kiểm toán hỏng vẫn không để lại lệnh chờ. Mỗi lệnh bị huỷ có bản ghi kiểm toán riêng, nên một lần thu hồi có thể có nhiều bản ghi. Worker phục hồi ghi bù cả các bản ghi đó, không chỉ bản ghi của lần thu hồi. Chi tiết ở [06.11, "Kết thúc lệnh khi thu hồi hoặc thay bản cài"](11-dang-ky-agent.md#kết-thúc-lệnh-khi-thu-hồi-hoặc-thay-bản-cài) và [LLD 9.3 mục 5.4](09-03-gui-xuong-agent.md#54-lấy-lệnh-và-huỷ-lệnh).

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
| 4 | Quyền đọc, tìm, xuất, xoá kiểm toán qua Identity & Access khi mỗi service giữ database riêng, ghi kiểm toán cho thao tác xoá, thời hạn lưu 365 ngày theo 04.3 mục 12.2, và cảnh báo dung lượng thuộc việc 3.5. **Đã chốt** (người dùng, 23/12/2026, Q19 Phase 3): gom một bản về Identity & Access qua topic riêng, bản gốc giữ tại chỗ, chỉ Administrator xem và xuất ([ADR 0014](../adr/0014-gom-ban-ghi-kiem-toan-ve-identity-access.md)). Còn mở: khuôn bản tin, bản ghi có trước nâng cấp, xoá theo hạn và ghi kiểm toán việc xoá; viết thành phần bổ sung của tài liệu này trước khi làm. **Đã chốt** (người dùng, 24/12/2026): chép cả bản ghi có trước nâng cấp (mục 8.3); chưa xoá theo hạn, giữ mãi. **Đã chốt** (người dùng, 24/12/2026) khuôn bản tin ở mục 8.2. Còn mở: xoá theo hạn 365 ngày, quyền xoá, ghi kiểm toán việc xoá và cảnh báo dung lượng. |
| 5 | Hợp đồng bên nhận dùng ID lần phát sinh để loại bản gửi lại chốt trước việc 3.2. **Đã chốt** (người dùng, 22/12/2026): sổ bản tin của Alert Management, 06.19 mục 3. |
| 6 | **Đã đưa vào bản nháp, chưa chốt** Phiên hạn chế được gọi `session.logout` ngoài `password.change_own` (mục 1.2). Techlead xác nhận khi review mã ticket 08. |
| 7 | **Đã đưa vào bản nháp, chưa chốt** Giới hạn trên của cấu hình bảo mật do người viết đề xuất để chặn giá trị vô nghĩa: tuổi mật khẩu 3650 ngày, lịch sử 24, ngưỡng sai 100, khoá tạm 86400 giây, 100 phiên đồng thời, hạn phiên 604800 giây, 64 dải CIDR. Cần đối chiếu doc 03 rồi ghi vào OpenAPI. |
| 8 | Lượt dọn phiên hết hạn chạy nền để ghi `session.expire` cho phiên không còn truy cập. Phase 1 chưa làm; cần quyết định trước khi có báo cáo phiên hoặc xuất kiểm toán (việc 3.5). **Đã chốt** (người dùng, 24/12/2026): có lượt dọn, làm ở Đợt 4 (mục 8.8). |
| 9 | **Đã chốt** quyền và thứ tự ghi kiểm toán Phase 2 (người dùng, 19/12/2026, Q8, Q17, Q28 của kế hoạch Phase 2). **Đã đưa vào bản nháp, chưa chốt** tên tuyến, mã hành động, hợp đồng RPC (gồm `GetUplinkHolds`) và cách lưu bộ lọc cùng số dòng ở Event Search. Ticket 09 đã triển khai OpenAPI, migration và kiểm thử lỗi ghi ở đường đọc sự kiện. Các tên hợp đồng vẫn theo bản nháp. `GetUplinkHolds` theo dõi chung với khôi phục ở [06.1 việc mở 15](01-giao-tiep-agent-server.md). **Cuối Phase 2 (ticket 20, 20/12/2026):** Tuyến, mã hành động và RPC chạy qua `make lab-events` và `make lab-console` (ticket 14, 20); tên vẫn theo bản nháp, chưa chốt. |
| 10 | **Đã đưa vào bản nháp, chưa chốt** Nguồn phạm vi nhóm cho fixture nghiệm thu Phase 2 (ticket 14): bảng `iam_user_group_scope` chỉ đọc với runtime, chỉ lab ghi. Cần quyết định trước khi có quản lý phạm vi thật: tuyến và quyền gán nhóm, kiểm toán thay đổi phạm vi, cách thu hồi phiên đang mở khi phạm vi hẹp lại (hiện `Check` đọc lại ở mỗi yêu cầu nên phạm vi mới có hiệu lực ngay). **Cuối Phase 2 (ticket 20, 20/12/2026):** Fixture dùng trong `make lab-events` và `make lab-console`. Quản lý phạm vi nhóm thật chưa gắn phase. **Lượt sửa cuối (quyết định điều phối, 20/12/2026):** `Check` chỉ đọc bảng khi cấu hình `EDR_IDENTITY_ACCESS_GROUP_SCOPE_FIXTURE=true`; mặc định tắt trong sản phẩm, chỉ override của `lab-events` và `lab-console` bật, tiến trình ghi cảnh báo khi bật. Việc mở này vẫn mở. |
| 11 | **Đề xuất của người viết, chưa chốt** Băm Argon2id khi đang giữ khoá ghi. `ChangeOwnPassword` và `ResetUserPassword` so mật khẩu mới với hash hiện tại và tối đa `password_history_count` hash cũ (`passwordWasUsed`) bên trong giao dịch đã khoá: tự đổi giữ khoá ghi hàng tài khoản, đặt lại giữ khoá ghi hàng cấu hình bảo mật. Mỗi lần so là một phép Argon2id theo mục 2.2 và không qua giới hạn số phép băm song song. Với lịch sử tối đa 24, một lần đặt lại có thể giữ khoá hàng cấu hình qua khoảng 25 phép băm, trong lúc `Check` và `Login` (khoá chia sẻ trên hàng này) phải chờ; khi máy tải nặng, `Check` dễ vượt hạn 5 giây của API Gateway. Lệnh khôi phục Administrator (mục 2.1) gọi cùng hàm khi giữ khoá hàng cấu hình, nhưng chạy từ CLI bảo trì. Hướng sửa như `Login` ở mục 2.2: đọc hash và lịch sử, băm ngoài khoá, khi lấy khoá thì so lại thế hệ xác thực và hash đã dùng, tính lại nếu đã đổi. Việc này đổi luồng ghi mật khẩu nên Techlead quyết. Nguồn: lượt sửa cuối Phase 2, mục 11 (20/12/2026), sau code review Phase 2 cùng ngày; phần khoá của `Check` đã sửa theo dòng Thay đổi 20/12/2026, mục (6). |
| 12 | **Đã chốt** (người dùng, 24/12/2026, duyệt mục 8) Các điểm của mục 8 ngoài bốn quyết định ngày 24/12/2026: chép bằng trigger, khuôn bản tin và mốc đầy đủ, ngưỡng trễ 60 giây, thử lại không giới hạn, `edr-dlq audit-flush`, giới hạn xuất 10.000 dòng, chu kỳ dọn phiên 1 phút. Người viết đề xuất, người dùng duyệt cả mục. |
| 13 | **Đề xuất của người viết, chưa chốt** Bản ghi `receive_hold.reconcile` có thể vượt trần gửi. `details` liệt kê từng khoảng con đã gỡ và còn giữ, không giới hạn số khoảng, trong khi một lượt đối soát xét tới 1.048.576 số của mỗi khoảng chặn. Số được gỡ và số còn giữ xen kẽ nhau thì khoảng 9.100 khoảng con đã vượt trần (mục 8.2): bản ghi nằm lại hàng chờ, không tới kho gom, và mốc đầy đủ của Agent Management đứng lại tới khi xử lý tay. Hướng sửa: ghi nhiều dòng kiểm toán cùng `request_id`, mỗi dòng có trần số khoảng. Việc này đổi cách ghi kiểm toán đối soát nên cần người dùng quyết. |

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

## 8. Kiểm toán gom (Phase 3, Đợt 4)

**Trạng thái** Đã duyệt (người dùng, 24/12/2026). Phạm vi là [spec Phase 3](../../.scratch/phase-3-phat-hien/spec.md) nhu cầu 64–70, theo [ADR 0014](../adr/0014-gom-ban-ghi-kiem-toan-ve-identity-access.md). **Đã chốt** (người dùng, 24/12/2026): (a) chép cả bản ghi có trước nâng cấp; (b) chưa xoá theo hạn, giữ mãi như hiện tại; (c) thêm lượt dọn phiên hết hạn chạy nền; (d) xuất ra CSV. Các điểm còn lại do người viết đề xuất và được duyệt cùng mục này (việc mở 12).

### 8.1. Đường đi của một bản ghi

Ví dụ Administrator Lan tạo token đăng ký. Agent Management ghi token và một dòng `audit_events` trong cùng giao dịch, như hiện nay. Một trigger của PostgreSQL chép dòng đó vào hàng chờ `audit_outbox`, vẫn trong giao dịch ấy. Sau commit, vòng gửi đưa bản sao lên topic `audit`. Identity & Access đọc topic và thêm vào kho gom `audit_archive`. Trang **Kiểm toán** chỉ đọc kho gom. Redpanda dừng thì token vẫn được tạo, bản sao nằm trong hàng chờ tới khi gửi được.

Chép bằng trigger để không đường ghi nào bị sót, kể cả câu `INSERT` viết tay của đường phục hồi bằng chứng thu hồi khẩn cấp (mục 4), và để binary cũ còn chạy lúc nâng cấp vẫn được chép. Service không đổi mã ghi kiểm toán.

| Nơi ghi | Đường vào kho gom | Kết nối Redpanda |
| --- | --- | --- |
| Agent Management, gồm lệnh phục hồi sau khôi phục | `audit_outbox` → topic `audit` | Đã có |
| Detection engine | `audit_outbox` → topic `audit` | Đã có |
| Alert Management | `audit_outbox` → topic `audit` | Thêm producer |
| Event Search | `audit_outbox` → topic `audit` | Thêm danh tính, biến môi trường và producer |
| `edr-dlq` (`replay`, `rewind`) | `audit_outbox` → topic `audit`, gửi cuối mỗi lần chạy | Đã có |
| Identity & Access | Trigger ghi thẳng vào `audit_archive` | Không gửi |

### 8.2. Bản tin trên topic `audit`

Topic `audit` có 1 partition, giữ 7 ngày, `segment.ms` 1 ngày như `alert`. Header `edr-audit-kind` là `record` hoặc `watermark`.

| Loại | Key | Thân JSON |
| --- | --- | --- |
| `record` | ID bản ghi kiểm toán | Đúng các cột của dòng `audit_events`, do PostgreSQL dựng bằng `to_jsonb`: `id`, `occurred_at`, `service`, `event_type`, `actor_type`, `actor_id`, `actor_ip`, `agent_id`, `action`, `object_type`, `object_id`, `outcome`, `reason_code`, `operation_reason`, `request_id`, và `details` ở bảng có cột này. Cột rỗng là `null`. Giờ theo RFC 3339 kèm độ lệch múi giờ. |
| `watermark` | Tên nơi gửi | `service`, `as_of`, `complete_until` (mục 8.5). |

`details` đi theo bản sao. Hiện nó chỉ giữ ID, mã, trạng thái, số đếm, khoảng và bộ lọc đã kiểm, không có nội dung sự kiện. Đợt 5 thêm câu truy vấn vào bộ lọc thì xét lại điểm này. `operation_reason` có thể là chữ người dùng gõ (lý do bỏ qua một khoảng trống phát hiện), nên tệp CSV chặn công thức (mục 8.7).

Bên đọc từ chối bản tin khi thiếu header, JSON sai, `id` không phải UUID, thiếu trường bắt buộc, hoặc `service` ngoài sáu service gửi (Agent Management, Detection engine, Alert Management, Event Search, Integration Service, Update Service) và `edr-dlq`. `identity-access` cũng bị từ chối: nó không gửi qua topic, nên bản tin mang tên đó là giả. Khoá JSON lạ được bỏ qua. Thêm cột ở bảng gốc thì nâng cấp kho gom trước.

Tên topic, header và khuôn nằm ở `internal/contract/auditcontract`. Vòng gửi dùng chung nằm ở `internal/platform/audit` và nhận hàm dựng bản ghi từ bên gọi, vì `depguard` cấm `platform` import `contract`.

Bản ghi vượt trần lô 1.000.012 byte của client Kafka (tính trước khi nén; broker mặc định 1 MiB) thì ở lại hàng chờ, được đếm, và mốc đầy đủ của nơi đó đứng lại ở nó nên trang hiện đang trễ.

Đo ngày 24/12/2026 (ticket 23) trên PostgreSQL 16.16, cỡ thân bản tin là `octet_length(to_jsonb(dòng)::text)`, đúng biểu thức trigger ghi vào hàng chờ:

| Bản ghi | Trần của một lượt | Cỡ thân |
| --- | --- | --- |
| Xem sự kiện theo ID (`events.read`) | 50 sự kiện | 3.927 byte |
| Xuất cảnh báo (`alerts.export`) | 100 cảnh báo | 4.553 byte |
| Đối soát phạm vi chặn (`receive_hold.reconcile`), 1.000 khoảng con | Không có trần | 109.564 byte |
| Đối soát phạm vi chặn, 10.000 khoảng con | Không có trần | 1.090.564 byte |

Hai loại đầu cách trần rất xa. Đối soát từ khoảng 9.100 khoảng con trở lên thì bản ghi không gửi được (việc mở 13).

### 8.3. Lược đồ ở nơi gửi

Năm database nguồn (Agent Management, Detection engine, Alert Management, Event Search, DLQ) thêm cùng một migration; tên role runtime đổi theo service. Database của Integration Service (Phase 5) và Update Service (Phase 6) có hàng chờ này ngay từ migration `00001` ([06.22 mục 5](22-integration-service.md#5-dữ-liệu), [06.20 mục 11.1](20-update-service.md#111-update-service)).

```sql
-- Hàng chờ gửi bản sao kiểm toán lên topic audit. Gửi xong thì xoá; bản gốc vẫn ở audit_events.
CREATE TABLE audit_outbox (
  audit_id  uuid PRIMARY KEY,                                -- ID của dòng kiểm toán; key bản tin và khoá loại trùng.
  record    jsonb NOT NULL,                                  -- Đủ mọi cột của dòng kiểm toán, là thân bản tin.
  queued_at timestamptz NOT NULL DEFAULT clock_timestamp()   -- Giờ PostgreSQL lúc xếp hàng, cho thứ tự gửi và mốc đầy đủ.
);
CREATE INDEX audit_outbox_queued_idx ON audit_outbox (queued_at, audit_id);

-- Chạy bằng quyền chủ bảng (SECURITY DEFINER): mọi role được thêm dòng kiểm toán
-- đều xếp được hàng mà không cần quyền trên audit_outbox, và runtime không tự
-- chèn được bản tin. search_path cố định để hàm không gọi nhầm bảng trùng tên.
CREATE FUNCTION audit_enqueue() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
BEGIN
  INSERT INTO audit_outbox (audit_id, record) VALUES (NEW.id, to_jsonb(NEW));
  RETURN NULL; -- Trigger AFTER bỏ qua giá trị trả về.
END $$;
CREATE TRIGGER audit_events_enqueue AFTER INSERT ON audit_events
  FOR EACH ROW EXECUTE FUNCTION audit_enqueue();

REVOKE ALL ON audit_outbox FROM PUBLIC, event_search_runtime;
-- UPDATE một cột chỉ để SELECT ... FOR UPDATE; runtime không sửa được thân bản tin.
GRANT SELECT, DELETE, UPDATE (queued_at) ON audit_outbox TO event_search_runtime;
```

Xếp hàng lỗi thì câu `INSERT` kiểm toán lỗi theo, nên thao tác bị huỷ như khi kiểm toán hỏng (mục 4).

Bản ghi cũ được chép bằng một migration riêng, chạy sau migration trên. Tách ra để khoá chặn ghi lúc tạo trigger không kéo dài suốt thời gian chép.

```sql
-- Chép bản ghi có trước nâng cấp vào hàng chờ (người dùng, 24/12/2026). queued_at lấy giờ
-- của bản ghi, không phải giờ chép: mốc đầy đủ (mục 8.5) lấy dòng chờ cũ nhất, nên trong
-- lúc gửi bù, trang không báo đầy đủ tới lúc nâng cấp.
INSERT INTO audit_outbox (audit_id, record, queued_at)
SELECT a.id, to_jsonb(a), a.occurred_at FROM audit_events AS a
ON CONFLICT (audit_id) DO NOTHING; -- Dòng vừa được trigger xếp thì giữ nguyên.
```

### 8.4. Vòng gửi

Một giao dịch lấy tối đa 100 dòng cũ nhất theo `queued_at, audit_id` bằng `FOR UPDATE SKIP LOCKED`, gửi với `acks=all`, xoá những dòng broker đã xác nhận rồi commit. Dừng giữa gửi và commit thì gửi lại cùng ID, kho gom bỏ bản trùng. Hết việc thì chờ 1 giây.

- Lỗi tạm thời (broker, database) thử lại không giới hạn, thưa dần từ 1 tới 30 giây. Bỏ một dòng là mất bản sao. Đây là ngoại lệ mới của quy tắc "Thử lại có giới hạn" trong [`CODING_STANDARDS.md`](../../CODING_STANDARDS.md).
- Lỗi vĩnh viễn của riêng một dòng (quá cỡ) thì giữ dòng, ghi log, cộng `edr_audit_outbox_unsendable_total` và loại dòng đó khỏi câu lấy lô tới khi khởi động lại, để nó không chiếm chỗ của dòng sau.
- Số đo `edr_audit_outbox_oldest_seconds` là tuổi dòng chờ cũ nhất.

`edr-dlq` không có tiến trình nền. Cuối mỗi lệnh `replay` và `rewind`, công cụ gửi hàng chờ trong tối đa 10 giây; không gửi hết thì in `audit_pending=N`, lệnh không vì thế mà thất bại. Lệnh mới `edr-dlq audit-flush` chỉ làm việc gửi, mỗi lô có hạn 10 giây và dừng ở lô lỗi đầu tiên; xong thì in `audit-flush pending=N`, gửi lỗi thì cảnh báo và thoát 0. Database DLQ chỉ được migrate khi chạy công cụ (`dlq-migrate` ở profile `tools`), nên `up` không chép bản ghi cũ của nó. `make lab-up` chạy thêm `run --rm dlq audit-flush` sau `up`: lệnh tự migrate, chép rồi gửi. Triển khai bằng cách khác thì chạy lệnh này một lần sau nâng cấp.

Event Search chỉ chạy vòng gửi khi bật kiểm toán; tắt thì dòng đã xếp nằm lại tới khi bật lại. Dòng `audit.disable` ghi lúc tắt máy được gửi ở lần khởi động sau. **Đề xuất của người viết, chưa chốt** (ticket 23).

### 8.5. Dữ liệu đầy đủ tới lúc nào

Không thấy bản ghi nào có thể vì không có, hoặc vì chưa tới. Cứ 10 giây, mỗi vòng gửi của sáu service tính một mốc và gửi bản tin `watermark`. `as_of` là giờ lúc tính; `complete_until` là giờ sớm nhất trong `as_of` và kết quả hai câu sau, câu nào trả NULL thì bỏ qua:

```sql
-- 1. as_of.
SELECT clock_timestamp();
-- 2. Giao dịch ghi còn mở: dòng của nó chưa thấy được. Không tính chính kết nối đang hỏi.
SELECT min(xact_start) FROM pg_stat_activity
WHERE datname = current_database() AND backend_xid IS NOT NULL AND pid <> pg_backend_pid();
-- 3. Dòng cũ nhất chưa gửi.
SELECT min(queued_at) FROM audit_outbox;
```

Ba câu chạy riêng, đúng thứ tự này, mỗi câu một snapshot. Gộp làm một câu thì giao dịch commit giữa lúc chụp snapshot và lúc đọc `pg_stat_activity` không nằm trong kết quả nào, và mốc vượt qua dòng chưa gửi của nó. Đọc giao dịch mở trước thì giao dịch đã đóng ở câu đó đã commit, nên câu đọc hàng chờ thấy dòng (ticket 24).

Role runtime chỉ thấy `xact_start` của các kết nối cùng role, nên giao dịch của role khác (lệnh phục hồi sau khôi phục) không tính; bản ghi của nó hiện ra khi đã gửi. Mốc được tính sau khi lô trước đã commit, và topic có một partition, nên mọi bản ghi xếp hàng trước mốc đứng trước bản tin mốc trên topic. Lượt gửi lỗi thì không có mốc.

Trang hiện một dòng **Đầy đủ tới** bằng mốc nhỏ nhất của sáu service, và nêu nơi đang trễ. Một nơi bị coi là trễ khi Identity & Access không nhận mốc nào trong 60 giây (đồng hồ của Identity & Access), hoặc `as_of − complete_until` quá 60 giây (đồng hồ của database nguồn). Mỗi phép so chỉ dùng một đồng hồ. Nơi chưa gửi mốc nào hiện "chưa nhận". Bản ghi của Identity & Access luôn đầy đủ. `edr-dlq` không nằm trong mốc: trang ghi rõ bản ghi của công cụ tới sau mỗi lần chạy lệnh. Event Search tắt kiểm toán thì không gửi mốc, nên hiện "chưa nhận". Trang lấy mốc của trang đầu, vì các dòng mới nhất đang hiện được đọc lúc đó.

Mốc nói về giờ ghi, không phải `occurred_at`. Bản ghi ghi muộn với giờ cũ, như bằng chứng thu hồi khẩn cấp được phục hồi, hiện ra sau. Bản ghi cũ chép lúc nâng cấp mang giờ xếp hàng bằng `occurred_at` (mục 8.3), nên tới khi gửi bù xong, nơi đó hiện đang trễ với mốc bằng giờ của bản ghi cũ nhất chưa gửi. **Đề xuất của người viết, chưa chốt** (ticket 28).

### 8.6. Kho gom và bên đọc

```sql
-- Lý do và bộ lọc của chính lượt xem, xuất kiểm toán (mục 8.7).
ALTER TABLE audit_events ADD COLUMN details jsonb;

-- Kho gom: một bản của mọi bản ghi kiểm toán. Cùng cột với audit_events, thêm
-- giờ kho gom nhận. Không CHECK chặt hơn bảng gốc, để dòng hợp lệ ở gốc luôn vào được.
CREATE TABLE audit_archive (
  id               uuid PRIMARY KEY,                               -- ID do nơi ghi cấp; loại bản gửi lại.
  occurred_at      timestamptz(0) NOT NULL,                        -- Giờ thao tác theo nơi ghi, tới giây.
  service          text NOT NULL,                                  -- Thành phần đã ghi.
  event_type       text NOT NULL,                                  -- Nhóm sự kiện của nơi ghi.
  actor_type       text NOT NULL,                                  -- user, operator, system, agent, anonymous.
  actor_id         text,                                           -- Người thực hiện; NULL khi anonymous.
  actor_ip         inet,                                           -- IP quan sát, nếu có kết nối.
  agent_id         uuid,                                           -- Chỉ khi Agent là bên gọi.
  action           text NOT NULL,                                  -- Việc đã làm hoặc đã thử.
  object_type      text NOT NULL,                                  -- Loại đối tượng.
  object_id        text,                                           -- ID đối tượng, nếu xác định được.
  outcome          text NOT NULL,                                  -- success hoặc failure.
  reason_code      text,                                           -- Mã lý do khi thất bại.
  operation_reason text,                                           -- Lý do quản trị theo danh sách cho phép.
  request_id       uuid NOT NULL,                                  -- Nối các dòng của cùng một lần gọi.
  details          jsonb,                                          -- Bằng chứng riêng của từng việc.
  received_at      timestamptz NOT NULL DEFAULT clock_timestamp()  -- Giờ vào kho gom.
);
CREATE INDEX audit_archive_time_idx ON audit_archive (occurred_at DESC, id DESC);                          -- Trang mặc định.
CREATE INDEX audit_archive_actor_idx ON audit_archive (actor_id, occurred_at DESC, id DESC);               -- Lọc theo người.
CREATE INDEX audit_archive_object_idx ON audit_archive (object_type, object_id, occurred_at DESC, id DESC); -- Lọc theo đối tượng.

-- Bản ghi của chính Identity & Access vào thẳng kho gom, cùng giao dịch.
CREATE FUNCTION audit_archive_own() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path = public, pg_temp AS $$
BEGIN
  INSERT INTO audit_archive (id, occurred_at, service, event_type, actor_type, actor_id, actor_ip, agent_id,
    action, object_type, object_id, outcome, reason_code, operation_reason, request_id, details)
  VALUES (NEW.id, NEW.occurred_at, NEW.service, NEW.event_type, NEW.actor_type, NEW.actor_id, NEW.actor_ip,
    NEW.agent_id, NEW.action, NEW.object_type, NEW.object_id, NEW.outcome, NEW.reason_code,
    NEW.operation_reason, NEW.request_id, NEW.details)
  ON CONFLICT (id) DO NOTHING; -- Chạy lại việc chép không tạo dòng thứ hai.
  RETURN NULL;
END $$;
CREATE TRIGGER audit_events_archive AFTER INSERT ON audit_events
  FOR EACH ROW EXECUTE FUNCTION audit_archive_own();

-- Bản tin không ghi được vào kho gom, giữ nguyên byte để sửa lỗi rồi đưa lại.
CREATE TABLE audit_archive_reject (
  topic         text NOT NULL,                                   -- Luôn là audit.
  partition     integer NOT NULL,                                -- Vị trí của bản ghi trên bus.
  record_offset bigint NOT NULL,
  error_code    text NOT NULL,                                   -- Mã lý do cố định.
  payload       bytea NOT NULL,                                  -- Thân bản tin như đã nhận.
  rejected_at   timestamptz NOT NULL DEFAULT clock_timestamp(),  -- Topic tạo lại thì offset đếm lại; giờ phân biệt hai bản.
  PRIMARY KEY (topic, partition, record_offset, rejected_at)
);

-- Mốc đầy đủ của từng nơi gửi qua topic (mục 8.5).
CREATE TABLE audit_source (
  service        text PRIMARY KEY,     -- Nơi gửi.
  complete_until timestamptz NOT NULL, -- Giờ database nguồn.
  as_of          timestamptz NOT NULL, -- Giờ database nguồn lúc tính mốc.
  received_at    timestamptz NOT NULL  -- Giờ lúc nhận, theo đồng hồ tiêm vào của Identity & Access.
);

REVOKE ALL ON audit_archive, audit_archive_reject, audit_source FROM PUBLIC, identity_access_runtime;
GRANT SELECT, INSERT ON audit_archive, audit_archive_reject TO identity_access_runtime; -- Chỉ thêm và đọc.
GRANT SELECT, INSERT, UPDATE ON audit_source TO identity_access_runtime;                -- Mốc được thay mỗi lần nhận.

-- Bản ghi có trước nâng cấp của Identity & Access.
INSERT INTO audit_archive (id, occurred_at, service, event_type, actor_type, actor_id, actor_ip, agent_id,
  action, object_type, object_id, outcome, reason_code, operation_reason, request_id, details)
SELECT id, occurred_at, service, event_type, actor_type, actor_id, actor_ip, agent_id,
  action, object_type, object_id, outcome, reason_code, operation_reason, request_id, details
FROM audit_events
ON CONFLICT (id) DO NOTHING;
```

Bên đọc dùng consumer group `edr-identity-access-audit-v1` và chỉ báo offset sau khi PostgreSQL đã commit.

```sql
-- $1..$16 lấy từ bản tin record đã kiểm, theo đúng thứ tự cột. Bản gửi lại trùng ID thì bỏ.
INSERT INTO audit_archive (id, occurred_at, service, event_type, actor_type, actor_id, actor_ip, agent_id,
  action, object_type, object_id, outcome, reason_code, operation_reason, request_id, details)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
ON CONFLICT (id) DO NOTHING;

-- $1 nơi gửi, $2 complete_until, $3 as_of của bản tin watermark; $4 giờ lúc nhận theo
-- đồng hồ tiêm vào của Identity & Access, cùng đồng hồ dùng để xét đang trễ.
INSERT INTO audit_source (service, complete_until, as_of, received_at) VALUES ($1, $2, $3, $4)
ON CONFLICT (service) DO UPDATE
SET complete_until = EXCLUDED.complete_until, as_of = EXCLUDED.as_of, received_at = EXCLUDED.received_at;
```

- PostgreSQL không ghi được thì thử lại không giới hạn, cùng ngoại lệ ở mục 8.4.
- Bản tin sai khuôn, hoặc PostgreSQL từ chối bằng SQLSTATE lớp 22 hay 23, vào `audit_archive_reject`, được đếm và không chặn partition. Trang hiện số bản ghi bị từ chối khi khác 0.
- Vị trí đọc chỉ ở consumer group, không chép vào PostgreSQL như Alert Management. Khôi phục database Identity & Access từ bản sao thì người vận hành lùi group về đầu topic để nạp lại 7 ngày; bản gốc vẫn ở từng service.

Một service bị chiếm có thể gửi bản sao giả mang tên service khác (hệ quả đã nêu ở ADR 0014). Bản gốc là nơi đối chiếu.

### 8.7. Tuyến, RPC, quyền và trang

Chỉ Administrator, theo bảng ở mục 1.2.

| Tuyến sau `/api/v1` | Hành động | Dữ liệu và giới hạn |
| --- | --- | --- |
| `GET /audit` | `audit.read` | Lọc `actor`, `action`, `object_type`, `object_id`, `service`, `outcome`, `from`, `to`. Khoảng đóng ở đầu, mở ở cuối. Thiếu `from` thì lấy 24 giờ trước `to`, hoặc trước bây giờ. Thiếu `to` thì không chặn trên, để bản ghi của máy chạy nhanh hơn vài giây vẫn hiện. `limit` mặc định 50, tối đa 200; `cursor` giữ khoảng giờ của trang đầu. Mới nhất trước. Trả `items`, `next_cursor`, `sources`, `complete_until`, `rejected_count`. |
| `POST /audit/export` | `audit.export`, có CSRF | Cùng bộ lọc trong thân JSON. Trả tệp CSV. Quá 10.000 dòng trả 422 `EXPORT_TOO_LARGE`, không cắt bớt trong im lặng. |

`actor` nhận ID người thực hiện hoặc tên đăng nhập; tên đăng nhập không cấp lại nên người đã xoá vẫn tra được. Phiên không phải Administrator nhận `403 FORBIDDEN` và có bản ghi `access_denied`.

Khuôn của bộ lọc: `action`, `object_type`, `service` chỉ nhận `a`–`z`, `0`–`9`, `_`, `.`, `-`; mọi trường lọc tối đa 256 ký tự và không có ký tự điều khiển; sai thì trả 400 `INVALID_REQUEST`. Một trang dừng trước `limit` khi tổng `details` đã quá 2 MiB, để phản hồi nằm trong giới hạn 4 MiB mặc định của gRPC; `next_cursor` đi tiếp. **Đề xuất của người viết, chưa chốt** (ticket 21).

Mỗi lượt xem và xuất được ghi `audit.read` hoặc `audit.export` (`object_type` là `audit`, `details` giữ bộ lọc và số dòng) trong cùng giao dịch với câu đọc, trước khi trả dữ liệu. Ghi lỗi thì trả 503 và không trả dòng nào, như đọc sự kiện.

```sql
-- $1 actor, $2 action, $3 object_type, $4 object_id, $5 service, $6 outcome (rỗng là không lọc);
-- $7, $8 khoảng [from, to), $8 NULL là không chặn trên; $9, $10 occurred_at và id của dòng cuối trang trước (NULL ở trang đầu);
-- $11 số dòng cộng một, để biết còn trang sau.
SELECT a.id, a.occurred_at, a.service, a.event_type, a.actor_type, a.actor_id, u.username, host(a.actor_ip),
       a.agent_id, a.action, a.object_type, a.object_id, a.outcome, a.reason_code, a.operation_reason,
       a.request_id, a.details, a.received_at
FROM audit_archive AS a
LEFT JOIN iam_users AS u ON a.actor_type = 'user' AND u.id::text = a.actor_id -- Tên để hiển thị.
WHERE a.occurred_at >= $7
  AND ($8::timestamptz IS NULL OR a.occurred_at < $8)
  AND ($1 = '' OR a.actor_id = $1 OR a.actor_id = (SELECT id::text FROM iam_users WHERE username = $1))
  AND ($2 = '' OR a.action = $2)
  AND ($3 = '' OR a.object_type = $3)
  AND ($4 = '' OR a.object_id = $4)
  AND ($5 = '' OR a.service = $5)
  AND ($6 = '' OR a.outcome = $6)
  AND ($9::timestamptz IS NULL OR (a.occurred_at, a.id) < ($9, $10::uuid)) -- Phân trang theo khoá.
ORDER BY a.occurred_at DESC, a.id DESC
LIMIT $11;
```

Hai RPC mới thêm vào `IdentityAccessService`. Khi triển khai, gộp khối dưới vào khối Protobuf ở mục 3 để `make proto-sync` so.

```proto
// Thêm vào service IdentityAccessService:
//   // Tra kho gom. Kiểm lại phiên và quyền audit.read; ghi audit.read trước khi trả.
//   rpc ListAuditRecords(ListAuditRecordsRequest) returns (ListAuditRecordsResponse);
//   // Mọi dòng khớp bộ lọc, theo lô. Ghi audit.export trước lô đầu. Quá 10.000 dòng
//   // trả FAILED_PRECONDITION lý do EXPORT_TOO_LARGE và không gửi lô nào.
//   rpc ExportAuditRecords(ExportAuditRecordsRequest) returns (stream ExportAuditRecordsResponse);

// Bộ lọc; trường rỗng là không lọc.
message AuditFilter {
  string actor = 1;                   // ID người thực hiện hoặc tên đăng nhập.
  string action = 2;                  // Ví dụ token.create.
  string object_type = 3;             // Ví dụ agent, rule, alert.
  string object_id = 4;               // ID đối tượng.
  string service = 5;                 // Nơi ghi.
  string outcome = 6;                 // success hoặc failure.
  google.protobuf.Timestamp from = 7; // Cận dưới, gồm; vắng là 24 giờ trước to hoặc trước bây giờ.
  google.protobuf.Timestamp to = 8;   // Cận trên, không gồm; vắng là không chặn.
}

message AuditRecord {
  string id = 1;                             // UUID của bản ghi.
  google.protobuf.Timestamp occurred_at = 2; // Giờ thao tác.
  string service = 3;
  string event_type = 4;
  string actor_type = 5;
  string actor_id = 6;                       // Rỗng khi anonymous.
  string actor_username = 7;                 // Chỉ có khi người thực hiện là tài khoản.
  string actor_ip = 8;
  string agent_id = 9;
  string action = 10;
  string object_type = 11;
  string object_id = 12;
  string outcome = 13;
  string reason_code = 14;
  string operation_reason = 15;
  string request_id = 16;
  string details_json = 17;                  // Nguyên JSON của cột details; rỗng là NULL.
  google.protobuf.Timestamp received_at = 18; // Giờ vào kho gom.
}

// Tình trạng của một nơi gửi (mục 8.5).
message AuditSource {
  string service = 1;
  google.protobuf.Timestamp complete_until = 2; // Vắng: chưa nhận mốc nào.
  bool stale = 3;                               // Đang trễ theo mục 8.5.
}

message ListAuditRecordsRequest {
  SessionRequest session = 1;
  AuditFilter filter = 2;
  int32 limit = 3;   // 0 là mặc định 50; tối đa 200.
  string cursor = 4; // Rỗng ở trang đầu.
}

message ListAuditRecordsResponse {
  repeated AuditRecord items = 1;
  string next_cursor = 2;            // Rỗng khi hết.
  repeated AuditSource sources = 3;  // Mỗi service gửi mốc một dòng.
  int64 rejected_count = 4;          // Số bản tin kho gom đã từ chối.
  google.protobuf.Timestamp complete_until = 5; // Mốc nhỏ nhất của các nơi đó; vắng khi còn nơi chưa gửi mốc.
}

message ExportAuditRecordsRequest {
  SessionRequest session = 1;
  AuditFilter filter = 2;
}

message ExportAuditRecordsResponse {
  repeated AuditRecord items = 1; // Một lô, tối đa 500 dòng.
}
```

**Tệp CSV.** API Gateway dựng tệp sau khi nhận hết luồng, nên lỗi giữa chừng không ra tệp dở. UTF-8 có BOM để Excel đọc đúng tiếng Việt, dòng tiêu đề, khuôn RFC 4180. Ô bắt đầu bằng `=`, `+`, `-`, `@`, tab hoặc xuống dòng được thêm `'` phía trước, để bảng tính không chạy nó như công thức. Excel ở máy dùng `;` làm dấu tách (gồm Windows tiếng Việt) còn cắt một ô tại `;`, nên `'` cũng được chèn ngay sau `;`, tab hay xuống dòng ở giữa ô khi theo sau là một trong `=`, `+`, `-`, `@`, kể cả khi có dấu ngoặc kép hay dấu cách chen giữa. Tên tệp `edr-audit-<giờ UTC>.csv`, `Cache-Control: no-store`. Mỗi bản API Gateway chạy tối đa 2 lượt xuất cùng lúc; lượt sau chờ trong hạn 30 giây của nó rồi trả 503, vì mỗi lượt giữ cả tệp trong bộ nhớ của Gateway và Identity & Access. **Đề xuất của người viết, chưa chốt** (ticket 28).

**Đề xuất của người viết, chưa chốt** (ticket 25): tiêu đề cột là tên trường của `GET /audit`, giờ theo UTC. Ngoài trần 10.000 dòng còn trần tổng cỡ `details` 64 MiB, cùng trả `EXPORT_TOO_LARGE`: Identity & Access và API Gateway giữ cả tệp trong bộ nhớ, mà một dòng đối soát có thể tới khoảng 1 MiB. Mỗi lô của luồng tối đa 500 dòng và khoảng 2 MiB `details`. Gateway đặt hạn 30 giây cho cả luồng.

**Trang `/audit`.** Nằm trong nhóm trang quản trị. Người khác mở thẳng đường dẫn thấy "Bạn không có quyền truy cập trang này.". Bộ lọc nằm trên URL, bảng mới nhất trước, mở một dòng để xem `details`, nút **Tải thêm**, dòng **Đầy đủ tới** kèm nơi đang trễ, cảnh báo khi có bản ghi bị từ chối, nút **Xuất CSV**. Không chọn giờ nào thì cạnh nút ghi rằng tệp lấy 24 giờ tính tới lúc bấm, vì danh sách đang hiện giữ khoảng của lần đọc đầu.

**Đi từ đối tượng tới lịch sử** (việc 3.5 của kế hoạch). Trang chi tiết cảnh báo, luật, Máy và dòng người dùng có liên kết **Lịch sử kiểm toán**, chỉ hiện với Administrator, mở `/audit` đã lọc theo đối tượng và 365 ngày gần nhất. Cảnh báo, luật và tài khoản lọc theo `alert`, `rule`, `user` cùng ID của chúng; Máy lọc theo `agent` và ID bản cài hiện hành. Bản ghi gắn với đối tượng khác (chứng chỉ, yêu cầu đăng ký) không nằm trong liên kết của Máy, và lần đổi trạng thái bị từ chối cả gói không gắn ID cảnh báo nên cũng không hiện ở đó.

### 8.8. Lượt dọn phiên hết hạn

Mỗi phút, và một lần ngay khi service khởi động, Identity & Access đóng phiên đã quá hạn mà chưa đóng và ghi `session.expire` cho từng phiên trong cùng giao dịch. Một lượt đi hết số phiên quá hạn, mỗi lô một giao dịch tối đa 100 phiên và có hạn 10 giây.

```sql
-- Lọc ra phiên còn mở đã quá hạn mà không quét cả bảng. Migration dựng index
-- bằng CONCURRENTLY trong tệp riêng, vì bảng đã có dữ liệu.
CREATE INDEX iam_sessions_open_idx ON iam_sessions (least(idle_deadline, absolute_deadline)) WHERE ended_at IS NULL;

-- $1 giờ server của lượt dọn, $2 số phiên tối đa một lô. SKIP LOCKED để không chờ
-- lượt Check đang giữ phiên; lượt đó tự ghi. MATERIALIZED để câu chọn chạy đúng
-- một lần: chạy lại theo từng hàng thì SKIP LOCKED trả hàng khác và lô vượt $2.
-- Lý do chọn như Check: hạn tuyệt đối trước.
WITH due AS MATERIALIZED (
  SELECT token_digest FROM iam_sessions
  WHERE ended_at IS NULL AND least(idle_deadline, absolute_deadline) <= $1
  ORDER BY least(idle_deadline, absolute_deadline) LIMIT $2 FOR UPDATE SKIP LOCKED)
UPDATE iam_sessions AS s
SET ended_at = $1,
    end_reason = CASE WHEN s.absolute_deadline <= $1 THEN 'absolute_timeout' ELSE 'idle_timeout' END
FROM due WHERE s.token_digest = due.token_digest
RETURNING s.user_id, s.end_reason;
```

Ghi kiểm toán lỗi thì cả lô rollback và lượt sau làm lại; phiên vẫn bị chặn vì mọi lần kiểm so mốc hạn. `occurred_at` là giờ lượt dọn, nên phiên hết hạn từ trước nâng cấp mang giờ của lượt đầu. Việc này đóng việc mở 8.

### 8.9. Triển khai và đường lùi

Thứ tự: `make lab-env` (thêm `EDR_KAFKA_EVENT_SEARCH_PASSWORD`), `redpanda-config` (topic, danh tính, ACL), migration, service, rồi `edr-dlq audit-flush` (mục 8.4). Binary cũ chạy với trigger mới chỉ làm hàng chờ dài ra; binary mới gửi bù. Lùi binary thì hàng chờ dài ra và bản gốc không đổi; lùi migration thì bỏ trigger, hàm và `audit_outbox`.

| Danh tính Redpanda | Quyền thêm |
| --- | --- |
| `agent-management`, `detection-engine`, `dlq` | ghi `audit` |
| `dlq-rewind`, `alert-management` | ghi `audit`, `idempotentwrite` |
| `event-search` (mới) | ghi `audit`, `idempotentwrite` |
| `integration-service` (Phase 5) | ghi `audit`, `idempotentwrite` |
| `update-service` (Phase 6) | ghi `audit`, `idempotentwrite`; không có quyền nào khác trên bus |
| `identity-access` | đọc `audit` và group `edr-identity-access-audit-v1` |

Event Search thêm `EDR_EVENT_SEARCH_KAFKA_BROKERS`, `EDR_KAFKA_USER`, `EDR_KAFKA_PASSWORD`, `EDR_KAFKA_CA_FILE`; nó đã ở mạng `data`. Redpanda dừng không làm Event Search ngừng trả kết quả tra cứu.

### 8.10. Ca kiểm thử

| Seam | Kịch bản | Dấu hiệu đạt |
| --- | --- | --- |
| Lab | Dừng Redpanda, tạo token, đổi trạng thái cảnh báo, bật lại | Hai thao tác thành công ngay; bản sao tới sau, mỗi bản một dòng |
| HTTPS | Bản ghi có `occurred_at` sớm hơn đồng hồ Identity & Access vài giây, xem không nêu `to` | Bản ghi hiện ngay |
| Lab | Nâng cấp từ Đợt 3 | Bản ghi cũ của sáu nơi có trên trang, mỗi ID một dòng |
| Topic `audit` và gRPC | Gửi cùng một bản tin hai lần | Một dòng |
| Topic `audit` và gRPC | JSON sai, `service` là `identity-access`, rồi một bản tin đúng | Hai bản vào `audit_archive_reject`, bản đúng vẫn vào |
| PostgreSQL | Giữ một giao dịch ghi đang mở rồi tính mốc | `complete_until` không vượt giờ giao dịch đó bắt đầu |
| Topic `audit` và gRPC | Một nơi ngừng gửi mốc quá 60 giây theo đồng hồ thử | Nơi đó đang trễ |
| HTTPS | SOC Analyst và Read-only gọi hai tuyến | 403, có `access_denied` |
| HTTPS | Làm hỏng ghi kiểm toán ở Identity & Access rồi xem và xuất | 503, không dòng nào |
| HTTPS | Xuất hơn 10.000 dòng; tên đối tượng bắt đầu bằng `=` | 422; ô trong tệp bắt đầu bằng `'` |
| HTTPS | Lý do có `;=1+1`, tệp bị tách ở `;` | Không mảnh nào bắt đầu bằng `=` |
| HTTPS | Ba lượt xuất cùng lúc | Hai lượt tới Identity & Access, lượt thứ ba chờ |
| PostgreSQL | Phiên bỏ không quá hạn; một `Check` chạy cùng lúc với lượt dọn | Đúng một `session.expire` cho phiên |
| PostgreSQL | Role runtime chèn, sửa `audit_outbox.record`; sửa, xoá `audit_archive` | Bị từ chối |
| Web Console | Đổi trạng thái một cảnh báo rồi bấm **Lịch sử kiểm toán**; làm lại bằng SOC Analyst | Administrator thấy lượt đổi; SOC Analyst không có liên kết |

Mỗi nơi ghi có thêm một ca: một thao tác thật của nó hiện trên trang.

### 8.11. Tài liệu sửa sau khi duyệt

1. [04.3](../03-kien-truc-backend.md) mục 12.1: topic `audit` có thêm bản tin mốc đầy đủ; mục 9.8 bước 14: Identity & Access ghi thẳng vào kho gom, không qua topic.
2. [06.4](04-luoc-do-su-kien.md) mục 1: thêm topic `audit`.
3. [ADR 0014](../adr/0014-gom-ban-ghi-kiem-toan-ve-identity-access.md): phần "Đề xuất, chưa chốt" trỏ về mục này.
4. [`CODING_STANDARDS.md`](../../CODING_STANDARDS.md): ngoại lệ thứ sáu cho vòng gửi `audit_outbox` và bên đọc topic `audit`.
5. [GLOSSARY](../../GLOSSARY.md): "kho gom kiểm toán", "mốc đầy đủ".

### 8.12. Kiểm tra bản nháp 24/12/2026

SQL ở mục 8.3, 8.5, 8.6, 8.7 và 8.8, trích thẳng từ tài liệu (chỉ đổi tên role), chạy trên PostgreSQL 16.16 trong container tạm không mạng, đã xoá sau khi thử, với bảng `audit_events` chép từ migration của Alert Management và Identity & Access, bảng phiên và bảng tài khoản rút gọn.

- Dòng có trước nâng cấp và dòng ghi sau, bằng hai role được thêm kiểm toán, đều vào hàng chờ. Rollback bỏ cả hai dòng. `INSERT ... ON CONFLICT DO NOTHING` trùng ID không xếp lần hai.
- Runtime bị từ chối khi chèn hoặc sửa thân bản tin, khoá và xoá được hàng chờ, không sửa và xoá được kho gom.
- `to_jsonb` cho giờ dạng RFC 3339 kèm độ lệch ở cả UTC và `Asia/Ho_Chi_Minh`.
- Giao dịch ghi đang mở 3 giây kéo `complete_until` lùi 3 giây.
- Kho gom loại trùng theo ID; lọc theo tên đăng nhập và phân trang theo khoá đúng; lượt dọn đóng hai phiên quá hạn với đúng lý do và để yên phiên còn hạn.

Khối Protobuf ở mục 8.7, ghép vào bản chép của `auth.proto`, qua `buf lint`, `buf build` và `buf breaking` so với hợp đồng hiện tại. `make proto-sync` vẫn khớp vì khối này chưa gộp vào khối ở mục 3.

Chưa thử: Redpanda, khoá giữa lượt dọn và `Check`, và mọi phần Go.
