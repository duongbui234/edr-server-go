# 16: Lịch quét tới Agent, trang Máy cho biết đã áp chưa

**What to build:** Lưu lịch xong thì Agent trong nhóm nhận policy, áp dụng và báo lại. Trang Máy hiện từng mục đang Đã áp dụng, Đang chờ, Lỗi hay Agent chưa hỗ trợ. Xem [spec Phase 4](../spec.md), nhu cầu 48, 51, 54. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 19, 21, 23.1, 23.2, 24 (quy tắc 1–5), 27, 28, và bước 3 ở mục 31.

**Blocked by:** [15 · Đặt lịch quét cho một nhóm](15-dat-lich-quet-cho-nhom.md)

**Status:** ready-for-agent

- [ ] Phiên bản Agent nhận và báo lại là SHA-256 của nội dung, không phải số đếm (Đ11). `policy_versions` trong `Hello` không dùng.
- [ ] Agent tắt qua hai lần đổi policy, nối lại thì nhận thẳng bản mới nhất.
- [ ] Agent dừng giữa lúc áp dụng, mở lại thì dùng trọn bản cũ hoặc trọn bản mới.
- [ ] Mất thông báo trên bus thì policy vẫn tới Agent trong 90 giây.
- [ ] Agent chưa khai hỗ trợ policy thì không nhận frame policy, và Console ghi Agent chưa hỗ trợ.
- [ ] Báo cáo đến từ phiên cũ, hay trả lời một lần gửi policy cũ hơn, không ghi đè trạng thái mới.
- [ ] Mất báo cáo của bản mới rồi policy trở lại nội dung cũ trong vòng một phút: trạng thái là Đang chờ và server gửi lại. Không lúc nào ghi Đã áp dụng khi Agent còn chạy bản khác.
- [ ] Mục Agent báo lỗi thì hiện lý do, và được gửi lại sau 1 giờ hoặc ngay ở phiên mới, không bị gửi lại mỗi 60 giây.
- [ ] Mục này lỗi không chặn mục khác. Đợt 2 chỉ có lịch quét nên thử bằng hàm thuần với mục giả; ca đủ ba mục ở [ticket 28](28-chan-ung-dung-cho-nhom.md).
- [ ] Giá trị lạ trong `Hello` hay báo cáo (chuỗi băm sai độ dài, mục lạ, mục lặp) không làm hỏng lần mở phiên và không chặn sự kiện.
- [ ] Một Agent gửi dồn báo cáo bị giới hạn 60 lần mỗi phút, Agent khác không bị chậm.
- [ ] Lưu policy khi có 1.000 Agent online thì Console nhận trả lời ngay sau commit. Dịch vụ tắt giữa lúc đang phát thông báo thì Agent còn lại nhận ở lần đối chiếu.
- [ ] Khôi phục database về trước lần lưu gần nhất: Agent đang giữ bản mới hơn vẫn về đúng policy của server. Quy trình khôi phục không thêm bước nào (Đ17). Nạp được cả bản sao chụp trước migration `00025`.
- [ ] Đổi cùng mã: các khối Protobuf ở [06.1](../../../docs/06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md) và [06.11](../../../docs/06-thiet-ke-chi-tiet/11-dang-ky-agent.md), `lab/mtls/uplink.proto`, `agent_policy.proto` ở LLD 9.3, OpenAPI nháp, bảng RPC ở [06.23](../../../docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md) mục 1.1.
