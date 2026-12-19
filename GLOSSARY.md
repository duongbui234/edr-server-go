# EDR Server

EDR Server quản lý các bản cài EDR Agent, phân tích dữ liệu từ máy được bảo vệ và hỗ trợ đội SOC xử lý cảnh báo.

## Thuật ngữ

**Máy**
Thiết bị được EDR Server bảo vệ. Một **Máy** có thể có nhiều bản cài **Agent** kế tiếp nhau trong lịch sử.

**Agent**
Một bản cài EDR Agent trên **Máy**, có định danh riêng sau khi đăng ký. Khi cài lại trên cùng **Máy**, bản cài mới có định danh mới.

**Phiên Agent**
Khoảng thời gian một **Agent** duy trì kết nối đã xác thực với EDR Server. Cùng một **Agent** có thể mở nhiều phiên kế tiếp nhau.

**Phiên người dùng**
Khoảng thời gian EDR Server công nhận lần đăng nhập của người dùng Web Console. Phiên này độc lập với **phiên Agent** trên các **Máy** mà người dùng quản lý.

**Token đăng ký**
Bí mật cho phép đăng ký **Agent** vào một nhóm **Máy** xác định, trong thời hạn và số lượt được cấp.

**Xung đột đăng ký**
Tình huống một bản cài mới khai thông tin nhận dạng trùng với **Máy** đã có và cần xác minh trước khi thay thế **Agent** cũ.

**Yêu cầu đăng ký chờ duyệt**
Đề nghị thay thế một **Agent hiện hành** cụ thể, đang chờ Administrator xử lý vì có **xung đột đăng ký**. Trong thời gian chờ, bản cài mới chưa được cấp danh tính và chưa chiếm lượt của **token đăng ký**.

**Yêu cầu đăng ký lỗi thời**
Yêu cầu thay thế một **Agent** đã thôi là **Agent hiện hành** của **Máy**. Administrator không thể dùng yêu cầu này để thay thế bản cài kế tiếp.

**Agent hiện hành**
Bản cài **Agent** đang được quản lý trên **Máy**, kể cả khi đang offline hoặc mất liên lạc lâu. Bản cài đã bị thay thế, đã gỡ hoặc đã huỷ đăng ký chỉ còn trong lịch sử.

**Tình trạng kết nối**
Cho biết **Agent** đang chờ phiên đầu tiên, đang kết nối (online) hay đã mất kết nối (offline).

**Trạng thái vòng đời Agent**
Cho biết bản cài **Agent** đang hoạt động, mất liên lạc lâu, đã huỷ đăng ký, đã gỡ hay đã bị thay thế. Một **Agent** đang hoạt động có thể tạm thời offline.

**Mã gỡ**
Mã có thời hạn mà người quản trị tại **Máy** nhập để được phép gỡ một bản cài **Agent** cụ thể.

**Bí mật mã gỡ**
Bí mật riêng của từng **Agent** mà EDR Server dùng để tạo **mã gỡ** và **Agent** dùng để kiểm tra mã đó.

**Thu hồi chứng chỉ khẩn cấp**
Thao tác của Administrator nhằm vô hiệu hoá ngay chứng chỉ của một **Agent** khi có nguy cơ lộ khoá riêng. Người thực hiện phải nêu lý do và để lại bằng chứng cho kiểm toán.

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
