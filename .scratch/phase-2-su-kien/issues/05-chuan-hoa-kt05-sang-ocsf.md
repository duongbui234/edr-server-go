# 05: Chuẩn hoá KT-05 sang OCSF bằng Event normalize

**What to build:** Event normalize (Vector) đọc `agent.events.raw`, tách lô và chuẩn hoá ba lần đăng nhập thất bại của KT-05 sang OCSF v1.4.0 trên `events.norm`. Xem [spec Phase 2](../spec.md), nhu cầu 1, 27; Q10, Q43; 06.4 mục 1–3; [LLD 9.1](../../../docs/06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md) mục 3.1.

**Blocked by:** [02 · Ghi lô lên Redpanda trước khi `Ack`](02-ghi-lo-len-redpanda-truoc-khi-ack.md)

**Status:** resolved

- [x] Descriptor set sinh từ hợp đồng lab trong bước build, có imports, đóng gói cùng Vector và dùng chung cho fixture.
- [x] Topic `events.norm` giữ 72 giờ. Event normalize dùng consumer group ổn định riêng và bật acknowledgements.
- [x] `record_seq = first_seq + index` (index từ 0 trong từng envelope) trước khi lọc. `event_id` theo 06.4 mục 2 từ Agent, epoch, luồng và số. Fixture vàng cho ra đúng ba ID mẫu của 06.4.
- [x] Ánh xạ Authentication class 3002 theo 06.4 mục 3, dùng `logon_type` chuẩn, metadata `edr.*`; nhóm, tên Máy và giờ nhận lấy từ envelope; key `agent_id`.
- [x] Hai envelope 44 và 45–50 sau khi Máy đổi nhóm cho đúng nhóm, tên Máy và giờ nhận từng sự kiện. Bản sao vật lý của 44 có cùng ID.
- [x] Test tích hợp dùng Redpanda và Vector thật theo phiên bản ghim: đầu vào đặt lên bus, kết quả quan sát trên `events.norm`.

## Comments

**21/12/2026.** Đóng ticket. Nhánh `phase2/05-chuan-hoa-kt05-sang-ocsf`, merge `06b2037` vào `phase2/integration`. Lượt sửa cuối merge `e2f9d3e`.

Bằng chứng theo tiêu chí:

1. Image `edr-vector` sinh descriptor set (có imports) bằng `buf` ghim phiên bản lúc build, đóng gói cùng Vector 0.54.0 và chạy `vector test` lúc build; fixture dùng cùng descriptor.
2. Compose tạo `events.norm` (72 giờ). Event normalize dùng group `edr-event-normalize`, bật acknowledgements ở sink.
3. `TestEventNormalizeNumbersRecordsBeforeFiltering`; `TestEventIDMatchesGoldenFixture` (`rawcontract`) ra đúng ba ID mẫu của 06.4 mục 2.
4. `TestEventNormalizeMapsKT05GoldenFixtureToOCSF`: class 3002, `logon_type` chuẩn, metadata `edr.*`, nhóm, tên Máy và giờ nhận từ envelope, key `agent_id`.
5. `TestEventNormalizeKeepsEnvelopeContextPerRecordAcrossGroupChange` (44 và 45–50, bản sao của 44 cùng ID).
6. Ba test trên đặt đầu vào lên Redpanda thật, chạy Vector thật theo phiên bản ghim, quan sát kết quả trên `events.norm`.

Lượt sửa cuối:

- `d8300f1`: sink `events.norm` đặt `message.timeout.ms=0` (quyết định người dùng 20/12/2026, LLD 9.1 việc mở 8), CA bắt buộc. `TestEventNormalizeHoldsOffsetWhileEventsNormUnwritable` ngắt ghi 5 phút 20 giây, offset nguồn không vượt.
- `67f656d`: `TestVectorErrorCodesMatchContracts` đối chiếu mã lỗi trong VRL với hợp đồng Go.

Lệch khỏi ticket: không có.

Việc còn mở: cấu hình topic theo bản nháp (06.4 việc mở 9); tập mã lỗi là đề xuất của người viết.
