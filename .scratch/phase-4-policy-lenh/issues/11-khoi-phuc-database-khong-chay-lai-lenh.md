# 11: Khôi phục database không chạy lại lệnh cũ

**What to build:** Người vận hành khôi phục PostgreSQL của Agent Management từ bản sao cũ. Lệnh đã chạy không chạy lại, lệnh tạo sau khi khôi phục vẫn chạy bình thường. Xem [spec Phase 4](../spec.md), nhu cầu 28.

**Blocked by:** [05 · Đúng một lần quét khi có sự cố](05-dung-mot-lan-quet-khi-co-su-co.md), [06 · Máy đang tắt, lệnh hết hạn và Không rõ kết quả](06-may-tat-het-han-khong-ro-ket-qua.md)

**Status:** ready-for-agent

- [ ] Khôi phục về trước lúc tạo lệnh: Agent không quét lần hai; lệnh mới tạo sau đó tới Agent và chạy.
- [ ] Khôi phục về lúc lệnh còn ở Chờ gửi, trong khi Agent đã chạy xong: server gửi lại, Agent chỉ báo lại kết quả cũ.
- [ ] Kết quả của một lệnh mà database không còn biết thì không làm nghẽn việc đọc và có số đo hoặc log.
- [ ] Quy trình bảo trì khôi phục hiện có được cập nhật phần của lệnh và chạy được trên lab.
