# 08: Thu hồi chứng chỉ

**What to build:** Người vận hành (vai Admin, Phase 0 chưa có console) thu hồi chứng chỉ của một **agent**. Từ đó **agent** vẫn qua được bắt tay nhưng biết mình bị thu hồi: phiên nhận `SessionClosed` `CERT_REVOKED`, tải gói nhận `403`, Enroll bằng kết nối mang chứng chỉ đó bị từ chối. Đến ticket này Phase 0 đủ năm điều kiện mTLS của việc 0.2. Spec: [Phase 0](../spec.md), mục "Cổng agent".

**Blocked by:** 06 (Agent giả lập mở phiên và nhận Ack), 07 (Tải gói có Range trên cùng cổng)

**Status:** resolved

**Ghi chú từ ticket 06:** `OpenSession` của Agent Management đã trả `PERMISSION_DENIED` `CERT_REVOKED` khi chứng chỉ có `revoked_at`, và Gateway đã đổi sang `SessionClosed` `CERT_REVOKED` lúc mở phiên. Phần này chưa có test, vì chưa có lệnh thu hồi; ticket này viết test cho nó.

**Ghi chú từ ticket 07:** tải gói (`packageHandler` của Gateway) mới kiểm có chứng chỉ agent, chưa tra thu hồi: chứng chỉ đã thu hồi hiện vẫn nhận `200`. Danh sách thu hồi ở bộ nhớ Gateway cần một chỗ tra dùng chung cho `Connect` và tải gói, để tải gói trả `403`.

- [ ] Agent Management có lệnh con thu hồi chứng chỉ theo `agent_id` hoặc số sê-ri, ghi trạng thái vào database của nó.
- [ ] Gateway lấy danh sách số sê-ri đã thu hồi từ Agent Management qua hợp đồng nội bộ và giữ trong bộ nhớ; cách làm mới danh sách (định kỳ hoặc khi mở phiên) ghi rõ, và nói rõ độ trễ tối đa.
- [ ] Phiên đang mở của chứng chỉ vừa bị thu hồi nhận `SessionClosed` `CERT_REVOKED` trong độ trễ đó; phiên mới nhận ngay khi mở.
- [ ] `GET /pkg/…` → `403`; Enroll qua kết nối mang chứng chỉ đã thu hồi → `CERT_REVOKED`.
- [ ] Agent giả lập nhận `CERT_REVOKED` thì dừng gửi và báo rõ, không thử lại vô hạn.
- [ ] Test qua seam chính cho cả ba trường hợp trên, và một test gom đủ năm điều kiện của việc 0.2.
- [ ] Kế hoạch: điều kiện mTLS của việc 0.2 đánh dấu đã có test, dẫn tới test.
- [ ] Comment tiếng Việt theo luật trong AGENTS.md.

## Comments

**27/12/2026 (dọn trạng thái).** Đóng ticket theo phase: mã của Phase 0 vào `main` ngày 18/12/2026, các phase sau xây tiếp trên đó, và cách chạy lại bài kiểm nằm ở [hướng dẫn Phase 0, mục 5](../../../docs/phase/00-lab-va-hop-dong-gia-lap.md#5-chạy-thử-và-đối-chiếu). Các ô tiêu chí ở trên để nguyên vì chưa đối chiếu lại từng ô.
