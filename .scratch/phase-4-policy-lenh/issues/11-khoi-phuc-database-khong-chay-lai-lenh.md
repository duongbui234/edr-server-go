# 11: Khôi phục database không chạy lại lệnh cũ

**What to build:** Người vận hành khôi phục PostgreSQL của Agent Management từ bản sao cũ. Lệnh đã chạy không chạy lại, lệnh tạo sau khi khôi phục vẫn chạy bình thường. Lệnh đã bị huỷ sau lúc sao lưu sẽ sống lại trong bản sao, nên người vận hành phải chọn trước: giữ (`keep`) hay huỷ (`cancel`) mọi lệnh đang chờ. Xem [spec Phase 4](../spec.md), nhu cầu 28. Thiết kế: [LLD 9.3](../../../docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md) mục 1.2 (Đ9), 10.3, và bước 10 ở mục 14.

**Blocked by:** [05 · Đúng một lần quét khi có sự cố](05-dung-mot-lan-quet-khi-co-su-co.md), [06 · Máy đang tắt, lệnh hết hạn và Không rõ kết quả](06-may-tat-het-han-khong-ro-ket-qua.md)

**Status:** ready-for-agent

- [ ] Khôi phục Agent Management mà chưa chọn `keep` hay `cancel` thì script thoát ngay, dịch vụ còn chạy. Khôi phục Alert Management không đòi lựa chọn này.
- [ ] `cancel`: Chờ gửi thành Đã huỷ, Đã gửi thành Không rõ kết quả, kèm lý do khôi phục. `keep`: lệnh còn hạn được gửi tiếp. Cả hai in ra từng lệnh và có bản ghi kiểm toán.
- [ ] Khôi phục về trước lúc tạo lệnh: Agent không quét lần hai; lệnh mới tạo sau đó tới Agent và chạy.
- [ ] Khôi phục về lúc lệnh còn ở Chờ gửi, trong khi Agent đã chạy xong: lệnh về Xong với cả hai lựa chọn. Với `keep`, server có thể gửi lại và Agent chỉ báo lại kết quả cũ.
- [ ] Bản sao chụp trước migration tạo bảng lệnh vẫn nạp được. Bản sao bị cụt hoặc của dịch vụ khác thì script thoát trước khi dừng dịch vụ, database giữ nguyên.
- [ ] Kết quả của một lệnh mà database không còn biết thì không làm nghẽn việc đọc và có số đo hoặc log.
- [ ] Quy trình bảo trì khôi phục hiện có được cập nhật phần của lệnh và chạy được trên lab. `scripts/lab-smoke.sh` và `scripts/lab-events.sh` truyền `EDR_RESTORE_COMMANDS`.
