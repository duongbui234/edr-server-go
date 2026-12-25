# 17: Agent quét theo lịch

**What to build:** Tới giờ trong policy, Agent tự quét và gửi báo cáo. Trang Máy hiện lần quét gần nhất và cho biết lần đó do lịch hay do lệnh. Xem [spec Phase 4](../spec.md), nhu cầu 41, 42. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 23.1 (`WAITING_SCAN`), 24 (quy tắc 6–15), và bước 4 ở mục 31.

**Blocked by:** [16 · Lịch quét tới Agent, trang Máy cho biết đã áp chưa](16-lich-toi-agent-va-trang-thai-ap-dung.md)

**Status:** ready-for-agent

- [ ] Lịch chạy theo giờ địa phương của Máy. Hai Máy khác múi giờ quét ở hai thời điểm khác nhau.
- [ ] Máy tắt qua ba kỳ lịch thì chạy đúng một lần khi bật lại.
- [ ] Kỳ đã qua trước lúc Agent nhận lịch thì không quét bù (Đ14). Nhận lại đúng lịch đang dùng thì không đổi gì.
- [ ] Lần quét theo lịch bị ngắt vì Máy hoặc Agent tắt thì quét lại đúng một lần; bị ngắt lần nữa thì bỏ kỳ đó (Đ19). Kỳ còn đang chờ, chưa bắt đầu, thì vẫn được quét.
- [ ] Agent xét kỳ bằng giờ server đổi sang múi giờ của Máy. Từ lúc khởi động mà chưa mở được phiên nào thì chờ 10 phút rồi mới tạm dùng đồng hồ Máy.
- [ ] Chỉnh đồng hồ Máy tới hoặc lùi, hay đổi giờ mùa hè, không làm quét hai lần cho một kỳ, và không làm Máy ngừng quét sau khi có giờ server.
- [ ] Lệnh quét tới khi lịch đang chạy thì chờ. Trang Lệnh ghi "Đang chờ lần quét theo lịch chạy xong". Lệnh và lịch cùng chờ thì lệnh chạy trước.
- [ ] Bộ quét đứng yên 1 giờ thì Agent dừng lần quét, coi kỳ đó là xong và không quét lại.
- [ ] Đổi lịch khi đang quét không dừng lần quét đang chạy.
- [ ] Báo cáo của lần quét theo lịch ghi nguồn là lịch và không gắn vào lệnh nào.
- [ ] Đổi cùng mã: lý do `WAITING_SCAN` trong khối Protobuf ở [06.1](../../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) và `lab/mtls/uplink.proto`.
