# 11: Cả nhóm cùng tải mà sự kiện vẫn về đều

**What to build:** 100 Agent cùng tải gói 100 MB trong lúc vẫn gửi sự kiện. Gateway giới hạn số lượt tải cùng lúc, Agent quá lượt thì thử lại sau. Xem [spec Phase 6](../spec.md), nhu cầu 20, 21, ngưỡng Q35, và [06.21 mục 11](../../../docs/06-thiet-ke-chi-tiet/21-nang-cap-agent.md#11-giới-hạn-lượt-tải-của-gateway).

**Blocked by:** [10 · KT-05 tự lên phiên bản mới](10-kt-05-len-phien-ban-moi.md)

**Status:** ready-for-agent

- [ ] Mặc định 32 lượt cùng lúc, mỗi Agent một lượt cho mỗi loại gói. Quá giới hạn thì trả 503 kèm `Retry-After` ngẫu nhiên; Agent chờ đúng số đó rồi tải tiếp, không dội vào cùng một lúc.
- [ ] Agent có đường truyền rất chậm không giữ lượt mãi: quá 5 phút thì bị cắt và phải xếp hàng lại, Agent khác không phải đợi.
- [ ] 100 Agent, gói 100 MB, chờ ngẫu nhiên 1 phút: xong trong 10 phút.
- [ ] `Ack` p95 không chậm hơn bài tải đều quá 20%, đo ở giới hạn 16, 32 và 64; ghi số vào LLD. Không đạt thì báo số thật cho người dùng quyết, không tự nới.
- [ ] Agent đang giữ lượt mà mất kết nối thì lượt được trả lại.
- [ ] Có số đo lượt tải đang chạy và lượt bị từ chối.
