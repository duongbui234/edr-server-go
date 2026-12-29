# Báo cáo ở Report Service, dashboard không có service riêng

Status: accepted (người dùng, 29/12/2026, vòng hỏi Phase 6, Q15)

Dashboard và báo cáo dùng chung số liệu nhưng khác nhau về cách sống. Dashboard cần số lúc này và không lưu gì. Báo cáo gom số từ nhiều service, dựng tệp chạy nền và giữ 90 ngày.

Vì vậy dashboard không có service riêng: mỗi service đếm phần dữ liệu của mình, API Gateway hỏi song song và trả từng khối riêng. Báo cáo có container Report Service với database riêng. Nó chỉ gọi các service khác để đọc số, không đọc thẳng database hay kho sự kiện của ai. Số liệu theo ngày vẫn do service sở hữu dữ liệu ghi, vì chỉ nơi đó biết tình trạng tại thời điểm ấy.

## Considered Options

- **Một service gom cho cả hai.** Một chỗ cho mọi con số. Dashboard khi đó hỏng cả trang khi service này dừng, và phải giữ bản chép số liệu của nơi khác.
- **Báo cáo ở Event Search.** Nhanh nhất, vì đã có phần xuất tệp chạy nền. Bỏ, vì Event Search giữ quyền đọc toàn bộ kho sự kiện, còn báo cáo gần như không cần sự kiện.
- **Báo cáo ở Agent Management.** Bốn trong năm mẫu lấy số ở đây. Bỏ, vì container này giữ khoá Agent CA; việc dựng PDF và giữ tệp không nên nằm cùng tiến trình với khoá đó.

## Consequences

- Thêm một container, một database, một role, một danh tính mTLS và một luật `depguard`.
- Agent Management và Alert Management phải có RPC đếm và RPC đọc trọn danh sách cho báo cáo, dùng cùng một định nghĩa với dashboard để hai bên không lệch số.
