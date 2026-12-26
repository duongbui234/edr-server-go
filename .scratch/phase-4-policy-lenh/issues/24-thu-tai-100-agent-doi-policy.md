# 24: Thử tải 100 Agent đổi policy

**What to build:** Đổi policy ở nhóm gốc khi 100 Agent đang online qua hai Gateway, tất cả báo đã áp dụng trong 60 giây. Xem [spec Phase 4](../spec.md), ngưỡng Q32.

**Blocked by:** [16 · Lịch quét tới Agent, trang Máy cho biết đã áp chưa](16-lich-toi-agent-va-trang-thai-ap-dung.md)

**Status:** resolved

- [x] Có bài thử trong `lab-load`, chạy riêng, không thuộc `make check`, và in số đo từng mốc.
- [x] Cả 100 Agent báo đã áp dụng trong 60 giây, chạy ba lần liên tiếp đều đạt.
- [x] Trong lúc đổi, sự kiện vẫn được nhận và `Ack` không xấu hơn số đo khi không đổi policy.
- [x] Đổi policy hai lần sát nhau: mọi Agent dừng ở bản cuối.
- [x] Không đạt ngưỡng thì sửa trong ticket này, hoặc ghi số đo và hỏi người dùng.

## Kết quả, 26/12/2026

`EDR_LOAD_TESTS=policy make lab-load` trên máy của người dùng: 100 Agent giả lập qua hai Agent Gateway, 2 sự kiện mỗi giây mỗi Agent, 420 giây. Thời gian tính từ lúc gửi yêu cầu lưu tới lúc PostgreSQL nhận báo cáo của Agent cuối cùng.

| Lần đổi | Agent đã áp | Tới báo cáo cuối | Ngưỡng |
| --- | --- | --- | --- |
| Ba lần cách nhau | 100, 100, 100 | 1,1 giây mỗi lần | 60 giây |
| Hai lần sát nhau | 100, đều dừng ở bản cuối | 1,1 giây | 60 giây |

`Ack` của sự kiện: p95 là 107 ms trước lần đổi đầu tiên, 84 ms trong 15 giây sau mỗi lần đổi.
