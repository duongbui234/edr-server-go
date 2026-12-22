# Chặn nhận và đọc sau khi khôi phục PostgreSQL của Agent Management

Status: accepted (người dùng, 19/12/2026: mục tiêu theo Q50 của kế hoạch Phase 2; cách khôi phục trong lab chốt sau review lần 3 bộ LLD Phase 2; thêm Detection engine vào danh sách dừng, người dùng, 22/12/2026).

Theo [ADR 0010](0010-agent-management-so-huu-moc-nhan.md), nhóm, tên Máy và giờ nhận của bản ghi chưa xác nhận chỉ nằm trong phần giữ chỗ ở PostgreSQL. Khôi phục bản sao cũ có thể làm mất phần này trong khi bản ghi đã lên bus hoặc vào kho, kể cả khi mốc của server và Agent cùng là 43 còn 44 đã lên bus. Nếu nhận lại 44 với nhóm hiện tại, cùng một sự kiện thuộc hai nhóm.

Agent Management lưu **phạm vi bị chặn sau khôi phục** riêng, độc lập với mốc, phiên và epoch. Phạm vi chặn nhận lại, khai báo bỏ và đọc phần nghi vấn, cho tới khi đối soát xác minh được nhóm, tên Máy và giờ nhận ban đầu. Khởi động lại hoặc đổi epoch không xoá phạm vi. Mỗi lượt đọc sự kiện, API Gateway lấy đủ phạm vi qua mTLS rồi chuyển cho Event Search; lỗi lấy phạm vi trả 503 cho phần đọc sự kiện. Không đọc chéo database ([ADR 0002](0002-database-va-role-rieng-cho-tung-service.md)). Đổi lại, tra cứu sự kiện phụ thuộc Agent Management.

Trong lab, khôi phục PostgreSQL là **bảo trì có kế hoạch**: dừng Agent Gateway, Agent Management, Event Search và Detection engine trước khi restore, chạy lệnh phục hồi khi dịch vụ còn dừng, chỉ mở lại khi đã lập xong phạm vi. Detection engine còn chạy trong lúc đó sẽ kịp cảnh báo trên phần đáng lẽ bị chặn; quy trình của lab dừng nó từ khi nó có trong lab ([06.16 mục 14](../06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md)). Cận trên của phạm vi là số lớn nhất còn trên bus, DLQ hoặc ClickHouse, để không ẩn lịch sử đã xác nhận và không chặn số Agent gửi mới. Phần thiếu bằng chứng giữ chặn và báo vận hành; luồng bị ảnh hưởng dừng ở đầu phạm vi cho tới khi vận hành xử lý.

**Phương án đã cân nhắc, để Phase 7.** Khôi phục là chỉ tiêu B+ (TS-REL-08), chưa xếp Mốc ([04.3 mục 16](../03-kien-truc-backend-ban-01-04.html)), nên lab không làm các phần sau ([06.1 việc mở 15](../06-thiet-ke-chi-tiet/01-giao-tiep-agent-server.md)):

- Cờ bảo trì và bộ đếm giao dịch nằm ngoài PostgreSQL, để phát hiện lần restore không theo quy trình. Lab dựa vào quy trình dừng dịch vụ.
- Chụp bằng chứng trước khi topic nguồn hết hạn 72 giờ. Lab đối soát sớm; quá hạn thì phần đó thiếu bằng chứng.
- Cách ly phần thiếu bằng chứng: Agent gửi tiếp từ số sau phạm vi, số bị bỏ tính là mất, bản sao trong kho vẫn bị ẩn. Phương án này giúp luồng không kẹt, nhưng cần thao tác có kiểm toán và một loại khoảng mất mới.
