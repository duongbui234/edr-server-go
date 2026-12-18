# Database và role riêng cho từng service trên một instance PostgreSQL

Status: accepted (08/12/2026)

Bản 01/04 chạy một instance PostgreSQL trên một máy (04.3 mục 8.1, 10). Mỗi service vẫn **sở hữu dữ liệu của mình** theo nguyên tắc database-per-service: có một database riêng (`edr_agent_management`, `edr_agent_gateway`, …) và một role riêng là chủ database đó; `CONNECT` của database bị thu hồi khỏi `PUBLIC`, nên role của service khác không mở được kết nối. Mỗi service tự giữ migration (`goose`, SQL nhúng trong binary) và tự chạy khi khởi động. Service cần dữ liệu của service khác thì gọi API của service đó, không đọc thẳng bảng. Kế hoạch mục 5 ghi rõ yêu cầu này: "Dữ liệu PostgreSQL cùng máy vẫn cần quyền truy cập và owner theo service".

## Considered Options

- **Một database chung, mỗi service một schema.** Ít database hơn, nhưng role vẫn thấy schema khác nếu cấp quyền sai, và join chéo schema rất dễ viết, khiến service dính nhau qua dữ liệu.
- **Một database chung, một role chung.** Đơn giản nhất cho bản một máy, nhưng khi tách cụm ở bản 1.0 phải gỡ toàn bộ chỗ đọc chéo, và một service bị chiếm là đọc được dữ liệu của mọi service (kể cả kiểm toán).

## Consequences

- Script khởi tạo của lab tạo database và role cho các service đã biết cần PostgreSQL. Ở Phase 0 là Agent Management và Agent Gateway; Gateway chưa có code nhưng có sẵn database để smoke test kiểm việc cô lập giữa hai service ngay từ đầu. Service mới thêm database của mình vào script này.
- Script khởi tạo chỉ chạy khi volume trống; thêm service mới vào lab đang có dữ liệu thì phải xoá volume hoặc tạo database bằng tay.
- Khi chạy cụm, mỗi database có thể chuyển sang instance riêng mà không đổi code, chỉ đổi chuỗi kết nối.
