# 14: Nghiệm thu mốc 2A

**What to build:** Nghiệm thu mốc 2A: ba lần đăng nhập thất bại của KT-05 đi từ Agent tới Web Console, gồm gửi lại, loại trùng và phục hồi, chạy lại được trong CI. Xem [spec Phase 2](../spec.md), mục Testing Decisions; Q1, Q48; mục “Nghiệm thu Phase 2” của [kế hoạch](../../../docs/04-ke-hoach-trien-khai-backend-va-console.md).

**Blocked by:** [01 · Agent Management sở hữu mốc nhận](01-agent-management-so-huu-moc-nhan.md), [02 · Ghi lô lên Redpanda trước khi `Ack`](02-ghi-lo-len-redpanda-truoc-khi-ack.md), [03 · Đối chiếu mốc khi mở phiên và từ chối hàng đợi đã nghỉ](03-doi-chieu-moc-va-hang-doi-da-nghi.md), [04 · Giới hạn lô, nhịp thử lại và chống quá tải](04-gioi-han-lo-thu-lai-va-qua-tai.md), [05 · Chuẩn hoá KT-05 sang OCSF bằng Event normalize](05-chuan-hoa-kt05-sang-ocsf.md), [06 · Đưa bản ghi lỗi vào DLQ mà không vượt offset](06-dlq-cho-ban-ghi-loi.md), [07 · Công cụ vận hành DLQ](07-cong-cu-van-hanh-dlq.md), [08 · Ghi kho ClickHouse bằng Event sink](08-ghi-kho-clickhouse-bang-event-sink.md), [09 · Event Search và API tra cứu sự kiện](09-event-search-va-api-tra-cuu.md), [10 · Web Console: ba mốc trên chi tiết Máy và trang Sự kiện](10-web-console-may-va-su-kien.md), [11 · Tình trạng thu thập](11-tinh-trang-thu-thap.md), [12 · TLS và phân quyền cho Redpanda và ClickHouse](12-tls-va-phan-quyen-kho.md), [13 · Khôi phục PostgreSQL có kế hoạch](13-khoi-phuc-postgresql-co-ke-hoach.md), [21 · Kiểm soát rủi ro Vector #24543](21-kiem-soat-vector-24543.md)

**Status:** resolved

- [ ] `make lab-events` (mới) chạy trên Compose project tạm với cổng riêng: KT-05, mất `Ack`, chia lại lô, DLQ, phục hồi kho, hàng đợi đã nghỉ, hai ca khôi phục PostgreSQL ở mục 4 của kế hoạch, phần thiếu bằng chứng giữ chặn. Đưa vào `make check` và CI.
- [ ] `make lab-console` giữ 12 ca Phase 1 và thêm ca Phase 2 bằng Playwright: KT-05 gửi 1–41, ba lần đăng nhập sai cho 42–44, sáu sự kiện khác cho 45–50; phát lại qua nửa đêm UTC; phân trang khi trùng giờ; đúng ba lần sai trong chín sự kiện của dải.
- [x] Cũng trong `lab-console`: hai đường mở trang Sự kiện, đổi bản cài, khoảng mất trên chi tiết Máy, ClickHouse dừng mà chi tiết Máy vẫn xem được, dừng Prometheus, ba vai trò qua giao diện và gọi trực tiếp, lỗi ghi kiểm toán, fixture giới hạn nhóm cho cả danh sách và ID ngoài phạm vi.
- [ ] `make lab-upgrade` chạy xanh từ Phase 0 lên 1 rồi lên 2.
- [x] Ca offset Q15 đạt trên phiên bản Vector ghim, hoặc có quyết định thay thế đã trình 04.3.
- [x] Ghi kết quả từng ca và giới hạn còn lại vào Comments.

## Comments

**20/12/2026 · Kết quả nghiệm thu 2A (nhánh `phase2/14-nghiem-thu-2a`).**

`make lab-events` (mới, `scripts/lab-events.sh`) dựng project Compose tạm `edr-events-<pid>` (cổng `127.0.0.1:16443`, đổi bằng `EDR_EVENTS_LAB_PORT`) rồi dọn hết, kể cả volume. Lượt chạy riêng: 88/88 kiểm đạt, phần Compose 141 giây. Đã đưa vào `make check` (sau `lab-down`, trước `lab-upgrade`) và job CI `lab-events`.

| Ca | Kết quả |
| --- | --- |
| KT-05 1–41, mất `Ack` của 42–44, `HelloResult` 44, chỉ gửi 45–50 | Đạt: ba envelope trên `agent.events.raw`, 50 ID mỗi ID một lần, ID theo 06.4 mục 2. |
| Chín sự kiện 42–50 qua nửa đêm UTC, đúng ba lần sai, sáu loại khác | Đạt qua API (lab-events) và qua giao diện (Playwright, múi giờ trình duyệt UTC). |
| Phân trang khi trùng giờ | Đạt: limit 2 qua API và trang 2/2/2/2/1 trùng thứ tự trang 200. |
| Phát lại qua nửa đêm UTC, chia lại lô | Đạt: lùi offset Event normalize, kho có bản sao vật lý, tra cứu vẫn chín ID, giữ giờ nhận. |
| Phục hồi kho (ClickHouse dừng khi Agent gửi) | Đạt: đủ 50 ID, mỗi ID một lần. |
| Q15 nhánh Event sink | Đạt trên Compose: ClickHouse từ chối một bản ghi, log có toạ độ, lùi offset thì tra cứu thấy đúng một lần. Hai nhánh cũng chạy ở test tích hợp phần 2. 04.3 v0.12 đã ghi quyết định chấp nhận có kiểm soát Vector #24543. |
| Hàng đợi đã nghỉ (ảnh đĩa mốc 43 và 30, Máy đã đổi nhóm) | Đạt: `QUEUE_EPOCH_RETIRED`, không ghi gì cho hàng đợi cũ, 44 chỉ ở nhóm gốc. |
| Q50 còn bằng chứng | Đạt: `RETRY_LATER`, không ai thấy 44; đối soát `released=1 pending=1`; gửi bù 45–50 sang nhóm mới, 1–44 ở nhóm cũ. |
| Q49 B báo 500 và B báo 0 | Đạt: khoảng loại 2 và 3 trên Telemetry đúng, 501 được nhận. |
| Thiếu bằng chứng | Đạt: chặn giữ qua khởi động lại, Prometheus thấy `edr_agent_management_receive_holds` = 1, 44 không hiện ở danh sách và chi tiết. |
| Phần 2: 22 test tích hợp đặt tên (mất phản hồi commit, Gateway dừng sau khi broker xác nhận, DLQ, Q15 hai nhánh, khôi phục, TTL lịch sử bảo vệ) | Đạt trong cả hai lượt `make check` (cả `lab-events` 330 và 345 giây). |

`make lab-console` giữ 12 ca Phase 1 và thêm `web/console/tests/phase2.spec.ts` (sáu ca). Lượt chạy riêng các ca Phase 2: 6/6 đạt; lượt đầy đủ: 10/10 test Playwright đạt.

| Ca Console | Kết quả |
| --- | --- |
| KT-05 1–50 mất `Ack`, nửa đêm UTC, phân trang trùng giờ, đúng ba lần sai trong chín sự kiện, tên “Loại” của 3002 và chín loại Phase 2 qua HTTPS | Đạt |
| Hai đường mở Sự kiện (menu và “Xem sự kiện” trên chi tiết Máy), đổi bản cài, khoảng mất trên chi tiết Máy | Đạt |
| ClickHouse dừng mà chi tiết Máy vẫn xem được | Đạt (đã có trong `phase1.spec.ts`) |
| Prometheus dừng: bốn chặng “Chưa có số liệu”, vẫn gửi và tra cứu được | Đạt |
| Ba vai trò qua giao diện và gọi trực tiếp (403 trên API quản trị) | Đạt |
| Lỗi ghi kiểm toán: danh sách và chi tiết trả 503, không lộ dữ liệu | Đạt |
| Fixture giới hạn nhóm: danh sách chỉ còn Máy của nhóm, ID ngoài phạm vi trả 404 | Đạt |

`make lab-upgrade` Phase 0 lên 1 rồi lên 2 và Phase 1 lên 2: 43/43 kiểm và ca Playwright nâng cấp đạt ở cả hai lượt `make check`, sau các thay đổi của ticket 16. Không còn sót volume `agent-sim-data`.

`make check` đầy đủ dưới lock, hai lượt:

- Lượt 1 (1517 giây): đạt tới hết `lab-upgrade`; smoke 186/186, có “ClickHouse dừng: Ghi kho báo Suy giảm”. `lab-console` trượt ca “Ba vai trò”: trang Sự kiện của tài khoản mới không có dòng nào sau 5 giây. Log cho thấy API Gateway hết hạn 5 giây khi gọi Identity & Access (IAM ghi “lỗi hệ thống khi kiểm phiên”, lỗi context, 09:14:42 UTC). 32 giây trước đó Event Search ghi kiểm toán lỗi không có SQLSTATE khi không ca nào huỷ yêu cầu. Nghi PostgreSQL chậm vài giây khi máy tải nặng; chưa tìm ra nguyên nhân gốc. Chạy lại `make lab-console` riêng: 10/10 đạt, ca này 1,6 giây. Ca nay chờ đúng phản hồi `/api/v1/events` và in mã HTTP cùng nội dung khi trượt.
- Lượt 2 (1430 giây): xanh toàn bộ. Smoke dùng lại volume của lượt 1 nên bỏ luồng Administrator, gồm cả “ClickHouse dừng”. Chạy thêm `make lab-clean lab-smoke` trên project sạch: 186/186.
- Bước 10 của ca Phase 1 (chập chờn ở ticket 12) đạt ở cả ba lượt `lab-console` đầy đủ.

**Lỗi của ticket trước đã sửa ở đây.**

- Ticket 11: mất một lượt scrape Redpanda ngay quanh mốc commit làm chặng Ghi kho biến mất suốt sự cố, nên Console báo “Chưa có số liệu” dù đích đã lỗi đủ 60 giây. Đây là một nguyên nhân làm kiểm smoke “ClickHouse dừng” chập chờn khi máy tải nặng. Nay tính tuổi chờ từ mẫu trước khoảng hở, có test, ghi ở LLD 9.1 (đề xuất, chưa chốt). Smoke in phản hồi cuối khi kiểm này trượt.
- `lab-upgrade` để sót volume `agent-sim-data`: nay xoá mọi volume theo nhãn project.
- Ca Phase 1 bước 10 đặt hạn idle 2 giây; nay trả cấu hình bảo mật về như cũ để các ca Phase 2 chạy sau dùng được.

**Giới hạn còn lại.**

- Lab Compose không đổi được đồng hồ dịch vụ, nên “phát lại qua nửa đêm UTC” dùng giờ phát sinh cố định quanh 00:00 UTC ngày 02/12/2026 (42–44 ở 23:59:57–59, 45–50 đúng 00:00:00) và lùi offset Event normalize, không chạy server qua nửa đêm thật.
- Q15 nhánh Event normalize (DLQ từ chối) chỉ chạy ở test tích hợp, chưa có trên Compose.
- Fixture giới hạn nhóm là bảng `iam_user_group_scope` ghi bằng SQL, chưa có API hay màn hình gán nhóm (06.23 việc mở 10, đề xuất chưa chốt).
- Đổi epoch ghi khoảng loại 2 cho cả năm luồng (06.1, thay đổi 20/12/2026 mục 5), nên kiểm Q49 và khoảng mất trên chi tiết Máy chỉ xét luồng Telemetry.
- Phần 2 của `lab-events` chạy lại một phần `make test`. Ca TTL lịch sử bảo vệ trên Compose thuộc ticket 18; nay TTL chỉ có ở test tích hợp phần 2.
- Ngoài phạm vi: thử tải 2B, nghiệm thu Phase 2 (ticket 19, 20).

**21/12/2026.** Đóng ticket. Nhánh `phase2/14-nghiem-thu-2a`, merge `ee47903` vào `phase2/integration`. Lượt sửa cuối merge `e2f9d3e`.

Đối chiếu tiêu chí với kết quả ở trên và lượt sửa cuối:

1. **Để trống.** `make lab-events` chạy trên project tạm, cổng riêng, có trong `make check` và job CI `lab-events`. KT-05, mất `Ack`, chia lại lô, phục hồi kho, hàng đợi đã nghỉ, hai ca khôi phục PostgreSQL và ca thiếu bằng chứng chạy trên Compose. DLQ chưa có ca Compose: DLQ và Q15 nhánh Event normalize chạy bằng test tích hợp ở phần 2 của cùng lệnh (`TestEventNormalizeSendsRecord43ToDLQWithOriginalEnvelope`, `TestEventNormalizeRecoversRecordRejectedByDLQ`). Điều phối quyết định ở lượt sửa cuối: ghi rõ giới hạn trong hướng dẫn đọc Phase 2 ("Giới hạn của bằng chứng"), không thêm ca Compose. Ca Compose là đề xuất chưa chốt ở LLD 9.1 việc mở 7 (thêm vào `make lab-events` trước Phase 7).
2. **Để trống.** Ca Playwright có đủ 1–41, 42–44, 45–50, phân trang khi trùng giờ, đúng ba lần sai trong chín sự kiện. Phát lại qua nửa đêm UTC trên Compose dùng giờ phát sinh cố định quanh 00:00 UTC và lùi offset Event normalize; server không chạy qua nửa đêm thật. Ca nhận trước nửa đêm, ghi kho sau nửa đêm kiểm ở seam 3: `TestEventSearchReadsReplayAcrossUTCMidnight` (lượt sửa cuối `9341e2d`). Theo quyết định seam ở spec Testing Decisions (người dùng, 20/12/2026), tổ hợp phụ thuộc đồng hồ dùng seam 3.
3. Bảy ca Phase 2 của `phase2.spec.ts` đạt. Lượt sửa cuối thêm kiểm JSON chi tiết không có `"payload"`, `/api/v1/events/{id}/raw` trả 404, phiên giới hạn nhóm đọc `/api/v1/collection/status`. `make lab-console` 11/11 ở `deeb55c`.
4. **Để trống.** `make lab-upgrade` chạy Phase 0 lên mã hiện tại (dựng lại hai lần) và Phase 1 lên mã hiện tại, không có chặng 0→1→2 qua mã Phase 1. Cách chia này theo phân bổ Q48 của spec ("`make lab-upgrade`: thêm Phase 1 lên 2 có dữ liệu…") và kế hoạch ("Giữ ca Phase 0 lên 1, thêm Phase 1 lên 2"). Lần xanh cuối ở máy: `1ff2b5a`. Sau `0d4b85d` chưa chạy ở máy; CI GitHub (PR #1) chạy.
5. Q15 nhánh Event sink đạt trên Compose (ca 4), cả hai nhánh đạt ở test tích hợp; 04.3 v0.12 ghi quyết định thay thế "chấp nhận có kiểm soát".
6. Comments 20/12/2026 ở trên và đoạn này.

Lượt sửa cuối:

- `163dedc`: hai test phục hồi đếm qua đường đọc loại trùng của Event Search. `0d4b85d`: `lab-upgrade` kiểm bằng danh tính agent-management. `c5f1da1`: nhãn khoảng mất dùng chung.
- Nguyên nhân gốc ca "Ba vai trò" trượt ở lượt 1: GET của Identity & Access khoá hàng phiên `FOR UPDATE`, các GET song song của một trang xếp hàng, mỗi commit chờ fsync; máy nghẽn I/O thì quá 5 giây. `bc26df1` đổi sang `FOR SHARE` (`TestReadChecksOfOneSessionRunTogether`; 06.23 mục 2.3, đề xuất chưa chốt).
- `make check` lần 3 của lượt sửa cuối (`fd5b691`) đỏ ở `lab-events` ca 6: sau khôi phục, API Gateway trả 503 thêm 10–25 giây vì client gRPC nội bộ chờ backoff của resolver DNS. `deeb55c`: `mtls.Identity.Dial` dùng `passthrough:///`, backoff tối đa 2 giây (`TestInternalClientsRecoverWhenServiceNameReturns`). Sau sửa: `make lab-events` xanh (108 kiểm Compose, 22 test tích hợp, 359 giây), `make lab-console` 11/11.
- Chưa chạy lại ở máy sau bản sửa: `lab-upgrade`, `lab-smoke`, `lab-mtls`, `make check` đầy đủ. CI GitHub PR #1 chạy.

Lệch khỏi ticket: tiêu chí 1 (quyết định điều phối ở lượt sửa cuối), tiêu chí 2 (quyết định seam của người dùng 20/12/2026), tiêu chí 4 (Q48).

Việc còn mở: LLD 9.1 việc mở 7 (ca Compose nhánh Event normalize); 06.23 việc mở 10 (fixture nhóm, nay chỉ bật bằng `EDR_IDENTITY_ACCESS_GROUP_SCOPE_FIXTURE`). `ChangeOwnPassword` và `ResetUserPassword` tính Argon2id khi giữ khoá `FOR UPDATE`: để Techlead, chưa ghi vào việc mở của tài liệu nào.
