# 39: Cấp lại bí mật mã gỡ

**What to build:** Agent báo mất bí mật, hoặc nghi bí mật đã lộ, thì Administrator cấp lại. Console chỉ báo thành công sau khi Agent xác nhận đã lưu. Xem [ADR 0006](../../../docs/adr/0006-cap-bi-mat-ma-go-qua-mtls.md). Xem [spec Phase 4](../spec.md), nhu cầu 84.

**Blocked by:** [37 · Lấy mã gỡ, gỡ khi không có mạng](37-lay-ma-go-va-go-khi-khong-co-mang.md)

**Status:** ready-for-agent

- [ ] Máy đang tắt thì yêu cầu cấp lại chờ tới khi Máy nối vào.
- [ ] Trước khi Agent xác nhận, không lấy được mã theo bí mật mới, vẫn lấy được theo bí mật cũ (LLD 9.7 Đ6), và Console nói đang chờ Agent. Mã cấp trước lúc bấm Cấp lại là đã bị huỷ: dùng nó thì mức Cao.
- [ ] Sau khi Agent xác nhận, mã cũ còn hạn không dùng được ở Agent đó nữa, và Console nói trước điều này.
- [ ] Mất kết nối giữa lúc giao và xác nhận: Agent và server không lệch nhau về bí mật đang dùng.
- [ ] Agent đã huỷ đăng ký hoặc bị thu hồi thì không cấp lại được, kèm lý do.
- [ ] Có bản ghi kiểm toán. Bí mật không vào log.
