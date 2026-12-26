# 38: Biết Máy đã gỡ hay chưa

**What to build:** Agent gỡ đúng mã khi còn mạng thì báo về và Máy chuyển sang Đã gỡ. Gỡ lúc mất mạng thì Console ghi "Đã cấp mã gỡ lúc…, chưa có xác nhận đã gỡ". Xem [spec Phase 4](../spec.md), nhu cầu 85–88.

**Blocked by:** [37 · Lấy mã gỡ, gỡ khi không có mạng](37-lay-ma-go-va-go-khi-khong-co-mang.md)

**Status:** ready-for-agent

- [ ] Gỡ bằng mã còn hạn: Máy chuyển sang Đã gỡ và có một cảnh báo mức Thấp.
- [ ] Lùi đồng hồ Máy rồi dùng mã đã hết hạn khi còn mạng: gỡ được, và SOC có một cảnh báo mức Cao.
- [ ] Hạn của mã so với giờ server lúc nhận tin, cho lệch 5 phút. Đối chiếu đúng mã đã dùng: mã cũ khi có mã khác còn hạn vẫn là mức Cao (LLD 9.7 Đ7).
- [ ] Tin gỡ trùng không tạo thêm cảnh báo.
- [ ] Không có tin gỡ thì server không bao giờ tự suy ra là đã gỡ.
- [ ] Khôi phục database làm mất hồ sơ cấp mã: mức Trung bình trong 7 ngày (Đ8). Kiểm toán hỏng không giữ partition (Đ12).
