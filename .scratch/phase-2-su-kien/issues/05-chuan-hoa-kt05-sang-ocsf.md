# 05: Chuẩn hoá KT-05 sang OCSF bằng Event normalize

**What to build:** Event normalize (Vector) đọc `agent.events.raw`, tách lô và chuẩn hoá ba lần đăng nhập thất bại của KT-05 sang OCSF v1.4.0 trên `events.norm`. Xem [spec Phase 2](../spec.md), nhu cầu 1, 27; Q10, Q43; 06.4 mục 1–3; [LLD 9.1](../../../docs/06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md) mục 3.1.

**Blocked by:** [02 · Ghi lô lên Redpanda trước khi `Ack`](02-ghi-lo-len-redpanda-truoc-khi-ack.md)

**Status:** ready-for-agent

- [ ] Descriptor set sinh từ hợp đồng lab trong bước build, có imports, đóng gói cùng Vector và dùng chung cho fixture.
- [ ] Topic `events.norm` giữ 72 giờ. Event normalize dùng consumer group ổn định riêng và bật acknowledgements.
- [ ] `record_seq = first_seq + index` (index từ 0 trong từng envelope) trước khi lọc. `event_id` theo 06.4 mục 2 từ Agent, epoch, luồng và số. Fixture vàng cho ra đúng ba ID mẫu của 06.4.
- [ ] Ánh xạ Authentication class 3002 theo 06.4 mục 3, dùng `logon_type` chuẩn, metadata `edr.*`; nhóm, tên Máy và giờ nhận lấy từ envelope; key `agent_id`.
- [ ] Hai envelope 44 và 45–50 sau khi Máy đổi nhóm cho đúng nhóm, tên Máy và giờ nhận từng sự kiện. Bản sao vật lý của 44 có cùng ID.
- [ ] Test tích hợp dùng Redpanda và Vector thật theo phiên bản ghim: đầu vào đặt lên bus, kết quả quan sát trên `events.norm`.
