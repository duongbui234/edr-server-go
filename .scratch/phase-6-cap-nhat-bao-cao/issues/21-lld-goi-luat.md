# 21: LLD gói luật

**What to build:** Phần thiết kế nối vào [06.16](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md): khuôn tệp luật trong gói, xem trước, áp dụng, gỡ. LLD được duyệt trước khi viết mã của ticket 22–24. Xem [spec Phase 6](../spec.md), nhu cầu 48–56, mục Gói luật.

**Blocked by:** [01 · LLD Update Service và dạng gói](01-lld-update-service.md)

**Status:** resolved

- [x] Có khuôn `rules.json`, luật kiểm từng trường, và danh tính của luật qua các phiên bản.
- [x] Có cách tính bản xem trước, cách nhận ra bản xem trước đã cũ, và giao dịch áp dụng 200 luật không làm hở đoạn nào.
- [x] Có bảng: luật mới, đổi, bỏ, SOC đã Tạm dừng, SOC đã nhân bản, vượt trần thì mỗi loại ra sao.
- [x] Nêu cách gỡ gói đang chờ, gói bị từ chối và gói đang dùng, vì trang Gói cập nhật chỉ xoá được gói luật mà Detection engine chưa giữ.
- [x] Theo đúng thứ tự xét tình trạng và quy tắc "mới hơn" ở 06.20 mục 8.3.
- [x] Bỏ giá trị `sql` khỏi lược đồ luật (Q7).
- [x] Đạt mọi điều kiện "Xong khi" ở bước 1–5 của [hướng dẫn viết LLD](../../../docs/agents/lld-guide.md).
- [x] LLD đã duyệt. Ticket 22–24 sửa lại nếu LLD đổi yêu cầu.

**Kết quả (30/12/2026):** [06.16 mục 16 tới 31](../../../docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md#16-gói-luật-phase-6-mục-tiêu-và-ranh-giới), tự duyệt 30/12/2026 sau ba vòng review độc lập. Chưa có mã.

- Luật được nhận ra qua các phiên bản bằng tên gói cộng `key`. Một luật sai thì cả gói bị từ chối và liệt kê đủ.
- Bản xem trước và lần áp dụng dùng chung một hàm. Có người đổi luật hay gói sau khi xem trước thì mã của bản xem trước hết khớp và phải xem lại.
- Bảng mười ba dòng ở mục 21.2 cho biết mỗi luật ra sao, gồm hai cách hiểu Q8 và Q33 cần người dùng biết: luật từng bị bỏ mà trở lại thì vào Chạy thử (Đ1), và luật Nháp thì vẫn Nháp khi gỡ gói vì nó chưa từng chạy (Đ2).
- Đã chạy thử migration, SQL, protobuf và bản mẫu của phần áp dụng trên PostgreSQL 16.16, gồm 20 lượt mô phỏng nhiều tiến trình. Chưa chạy: bộ đọc tệp 20 MiB, RPC và REST thật, phân trang, trang web.
- Ticket 22, 23, 24, 35 có thêm tiêu chí. Việc mở 22 và 23 ở mục 30 chờ người dùng, không cản việc viết mã.
