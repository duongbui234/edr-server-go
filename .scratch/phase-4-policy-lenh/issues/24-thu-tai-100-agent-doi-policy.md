# 24: Thử tải 100 Agent đổi policy

**What to build:** Đổi policy ở nhóm gốc khi 100 Agent đang online qua hai Gateway, tất cả báo đã áp dụng trong 60 giây. Xem [spec Phase 4](../spec.md), ngưỡng Q32.

**Blocked by:** [16 · Lịch quét tới Agent, trang Máy cho biết đã áp chưa](16-lich-toi-agent-va-trang-thai-ap-dung.md)

**Status:** ready-for-agent

- [ ] Có bài thử trong `lab-load`, chạy riêng, không thuộc `make check`, và in số đo từng mốc.
- [ ] Cả 100 Agent báo đã áp dụng trong 60 giây, chạy ba lần liên tiếp đều đạt.
- [ ] Trong lúc đổi, sự kiện vẫn được nhận và `Ack` không xấu hơn số đo khi không đổi policy.
- [ ] Đổi policy hai lần sát nhau: mọi Agent dừng ở bản cuối.
- [ ] Không đạt ngưỡng thì sửa trong ticket này, hoặc ghi số đo và hỏi người dùng.
