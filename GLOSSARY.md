# EDR Server

EDR Server quản lý các bản cài EDR Agent, phân tích dữ liệu từ máy được bảo vệ và hỗ trợ đội SOC xử lý cảnh báo.

## Thuật ngữ

**Máy**
Thiết bị được EDR Server bảo vệ. Đây là cách gọi trên console, nơi người vận hành xem tình trạng và lịch sử của thiết bị.

**Agent**
Một bản cài EDR Agent trên **máy**, có định danh riêng sau khi đăng ký. Máy có thể gắn với nhiều định danh agent qua các lần cài lại.

**Telemetry**
Dữ liệu quan sát mà **agent** thu từ **máy**, như hoạt động tiến trình, tệp và kết nối mạng.

**Sự kiện**
Bản ghi trong kho sự kiện. Nguồn của bản ghi có thể là **telemetry**, kết quả quét hoặc **cảnh báo tại máy**.

**Cảnh báo tại máy**
Phát hiện do lớp bảo vệ trên **máy** báo lên. EDR Server tiếp nhận phát hiện này như một **sự kiện**.

**Kết quả khớp luật**
Lần một hoặc nhiều **sự kiện** thỏa điều kiện của luật phát hiện. Luật ở chế độ chạy thử vẫn có thể tạo kết quả khớp.

**Cảnh báo**
Hồ sơ về một phát hiện mà đội SOC có thể xem và xử lý trên console. Một cảnh báo có thể gộp nhiều **kết quả khớp luật**, có số lần xuất hiện và trạng thái xử lý.

**IoC**
Chỉ dấu về nguy cơ xâm nhập, như hash tệp hoặc địa chỉ IP, dùng để đối chiếu với **sự kiện**.

**Policy đích**
Chính sách có hiệu lực mà server tính cho **agent**, dựa trên cấu hình và quy tắc kế thừa của nhóm máy.

**Policy đã áp dụng**
Chính sách mà **agent** báo đang dùng. So sánh với **policy đích** cho biết agent đã đồng bộ, còn lệch hay gặp lỗi áp dụng.
