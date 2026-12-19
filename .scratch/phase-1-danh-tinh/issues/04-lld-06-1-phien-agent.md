# 04: Cập nhật LLD 06.1 — Phiên Agent

**What to build:** Cập nhật [06.1](../../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) để hai đội có thể đối chiếu bản tin và kết quả khi KT-05 mở phiên, mất mạng, đổi Gateway hoặc dùng Agent cũ. Xem [spec Phase 1](../spec.md), việc 1.4–1.5, Q6–Q7, Q16–Q17, Q24, Q26–Q27, Q31, Q37, Q41–Q43.

**Blocked by:** [01 · Đề xuất cập nhật kiến trúc 04.3](01-de-xuat-cap-nhat-kien-truc-04-3.md)

**Status:** resolved

- [x] Xác định dữ liệu lấy từ chứng chỉ và từ Hello, kiểm tra tại OpenSession, ngoại lệ hồ sơ cũ thiếu GUID, lý do đóng phiên và mốc theo luồng. Nêu giới hạn phát hiện bản sao giống hệt.
- [x] Mô tả vòng đời và kết nối riêng, thời điểm quan sát, heartbeat, sự kiện nối và ngắt, bản gộp trên agent.status và điều kiện khôi phục khi tin đến muộn.
- [x] Đặc tả thông báo agent.downlink, đối chiếu đúng cặp Agent và phiên, kiểm theo lô, trường hợp mất tin, phản hồi trễ và xử lý lỗi đường gọi đối chiếu.
- [x] Mô tả thương lượng khả năng trong Hello, chuyển bí mật, xác nhận đã lưu, gửi lại và tương thích Agent Phase 0. Tách xác nhận này khỏi Ack telemetry. Đối chiếu 06.11 và ghi phần cần đội Agent duyệt.
- [x] Có ca thử hai Gateway, HTTP CONNECT, tải tiếp gói và reconnect từ mốc cũ. Phân biệt bằng chứng lab với R9 và phần ghi bền ở việc 2.1.
- [x] Kiểm mẫu protobuf, SQL nếu có, bảng và liên kết. Giữ hợp đồng đang chạy đồng bộ, phân biệt bản đề xuất, ghi rõ các mục còn chờ duyệt theo 04.3 mục 18.

## Comments

**19/12/2026.** Đã chuẩn bị [bản nháp bổ sung 06.1](../ban-nhap-06-1-phien-agent.md) về đối chiếu phiên, trạng thái kết nối, cấp bí mật mã gỡ và proxy. Mẫu Protobuf trên bản tạm đã qua Buf build, lint và kiểm tương thích. Chờ Techlead duyệt thay đổi HLD và đội Agent đối chiếu hợp đồng để cập nhật 06.1.

Người dùng đã duyệt [bổ sung 06.1](../ban-nhap-06-1-phien-agent.md) cho phạm vi Phase 1 ngày 19/12/2026. [06.1](../../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) dẫn đến phần đã duyệt. Kiểm thử với EDR Agent Windows thuộc nghiệm thu riêng.
