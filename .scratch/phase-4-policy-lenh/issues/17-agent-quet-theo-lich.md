# 17: Agent quét theo lịch

**What to build:** Tới giờ trong policy, Agent tự quét và gửi báo cáo. Trang Máy hiện lần quét gần nhất và cho biết lần đó do lịch hay do lệnh. Xem [spec Phase 4](../spec.md), nhu cầu 41, 42.

**Blocked by:** [16 · Lịch quét tới Agent, trang Máy cho biết đã áp chưa](16-lich-toi-agent-va-trang-thai-ap-dung.md)

**Status:** ready-for-agent

- [ ] Lịch chạy theo giờ địa phương của Máy. Hai Máy khác múi giờ quét ở hai thời điểm khác nhau.
- [ ] Máy tắt qua ba kỳ lịch thì chạy đúng một lần khi bật lại.
- [ ] Chỉnh đồng hồ Máy tới hoặc lùi, hay đổi giờ mùa hè, không làm quét hai lần cho một kỳ.
- [ ] Lệnh quét tới khi lịch đang chạy thì chờ, Console nói rõ đang chờ vì sao.
- [ ] Đổi lịch khi đang quét không dừng lần quét đang chạy.
- [ ] Báo cáo của lần quét theo lịch ghi nguồn là lịch và không gắn vào lệnh nào.
