# Tiêu chuẩn code backend

Agent review đối chiếu diff với từng quy tắc dưới đây. Mỗi quy tắc là một phán đoán mà linter không làm thay được. Quy tắc cơ học (import, định dạng, tên) thuộc về `.golangci.yml`, `buf.yaml` hoặc một script trong `scripts/`, không thuộc tệp này.

Báo vi phạm kèm tệp:dòng, kịch bản lỗi cụ thể và cách sửa. Một quy tắc không áp dụng cho diff thì bỏ qua.

## Giới hạn tần suất

- **Trừ theo nguồn trước, giới hạn tổng sau.** Mỗi bộ giới hạn nhận yêu cầu chưa xác thực (đăng nhập, Enroll) trừ ngân sách theo nguồn (IP, token, install ID) trước. Giới hạn tổng chỉ là lớp chặn cuối, để một nguồn không thể làm cạn phần của mọi nguồn khác. Kịch bản cần loại: một IP gửi rác vượt ngân sách chung và khoá mọi Administrator hoặc mọi Agent.
- **Đồng hồ tiêm vào.** Bộ giới hạn và mọi logic theo cửa sổ thời gian nhận đồng hồ qua tham số, không gọi thẳng `time.Now()`, để test điều khiển được thời gian thay vì chập chờn theo giờ thật.

## Thời gian giữa nhiều máy

- **Dung sai lệch đồng hồ.** Mỗi lần so một mốc thời gian do máy khác tạo (Gateway, Agent, PostgreSQL `clock_timestamp()`) với giờ của máy hiện tại phải cho phép lệch trong một giới hạn có tên, rồi kẹp giá trị về `now`. So `<=` tuyệt đối với giờ máy khác là lỗi.

## Thử lại và consumer

- **Thử lại có giới hạn.** Mỗi vòng thử lại (consumer Redpanda, outbox, gọi RPC) có giới hạn số lần hoặc thời gian, và tách lỗi vĩnh viễn (SQLSTATE lớp 22/23, protobuf sai, ID sai định dạng) khỏi lỗi tạm thời. Lỗi vĩnh viễn được ghi log, đếm metric và bỏ qua, để một bản ghi hỏng không chặn cả partition.
  Ngoại lệ đã chốt (người dùng): sink ClickHouse của Event sink và các sink Kafka của Event normalize thử lại không giới hạn khi cả đích tạm thời không ghi được, để offset nguồn không vượt bản ghi chưa tới đích ([LLD 9.1 việc mở 5 và 8](docs/06-thiet-ke-chi-tiet/09-01-xu-ly-su-kien.md)). Không báo vi phạm cho hai chỗ này; vẫn báo nếu bản ghi hỏng có thể giữ vòng thử lại.
  Ngoại lệ thứ ba (người dùng, 22/12/2026): consumer topic `alert` của Alert Management thử lại không giới hạn khi PostgreSQL không ghi được, vì bỏ qua một bản tin là mất một cảnh báo ([06.19 mục 3.5](docs/06-thiet-ke-chi-tiet/19-alert-management.md)). Bản ghi sai khuôn và lỗi SQLSTATE lớp 22/23 phải được tách vào `alert_reject` trước vòng này.
  Ngoại lệ thứ tư (người dùng, 23/12/2026): vòng gửi outbox của Detection engine thử lại không giới hạn khi lỗi tạm thời, vì bỏ một bản tin là mất một cảnh báo ([06.16 việc mở 14](docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md)). Bản tin mà broker không bao giờ nhận phải được tách ra trước vòng này.
  Ngoại lệ thứ năm (người dùng, 24/12/2026): vòng tạo hai luật chuyển thẳng lúc Detection engine khởi động thử lại không giới hạn, thưa dần tới 30 giây một lần, vì bỏ vòng thì tới lần khởi động sau không phát hiện nào của Agent thành cảnh báo. Vòng này không đọc bản ghi nào từ ngoài nên không có bản hỏng giữ hàng ([06.16 việc mở 21](docs/06-thiet-ke-chi-tiet/16-detection-engine-va-luat.md)).
  Ngoại lệ thứ sáu (người dùng, 24/12/2026): vòng gửi `audit_outbox` của các service và bên đọc topic `audit` của Identity & Access thử lại không giới hạn khi lỗi tạm thời, vì bỏ qua là mất một bản sao kiểm toán ([06.23 mục 8.4](docs/06-thiet-ke-chi-tiet/23-danh-tinh-va-quan-tri.md)). Dòng mà broker không bao giờ nhận và bản tin sai khuôn phải được tách ra trước vòng này.
  Ngoại lệ thứ bảy (người dùng, 25/12/2026): hai consumer `agent.cmdresult` và `agent.scan` của Agent Management thử lại không giới hạn khi PostgreSQL tạm thời không ghi được, thưa dần từ 1 tới 30 giây một lần. Bỏ qua thì lệnh đã quét xong lại hiện Không rõ kết quả, còn lần quét gần nhất đứng ở lần cũ ([LLD 9.3 mục 6.4](docs/06-thiet-ke-chi-tiet/09-03-gui-xuong-agent.md#64-topic-và-hai-consumer)). Bản tin sai header, sai Protobuf, sai key và lỗi SQLSTATE lớp 22/23 phải được ghi log, đếm và bỏ qua, không vào vòng này. Consumer `agent.scan` coi cả `21000` là lỗi vĩnh viễn, vì một câu ghi theo lô gặp hai dòng cùng khoá thì lần nào cũng hỏng ([LLD 9.4 mục 5.3](docs/06-thiet-ke-chi-tiet/09-04-ket-qua-bao-ve-tai-may.md#53-dữ-liệu-agent-gửi-không-tin-được)). Tin gỡ Agent đi cùng consumer này, và kiểm toán không ghi được thì không được giữ partition ([LLD 9.7 mục 5.2](docs/06-thiet-ke-chi-tiet/09-07-vong-doi-agent.md#52-agent-management-áp-tin-gỡ), Đ12).
- **Kafka consumer group ổn định.** Tên group không chứa giá trị sinh ngẫu nhiên mỗi lần khởi động; nếu mỗi instance cần đọc mọi bản ghi, đọc partition trực tiếp không qua group.

## Cảnh báo và outbox

- **Loại trùng cảnh báo.** Mỗi dòng outbox sinh từ hành vi có thể lặp (kết nối lại, đăng nhập sai, nghi nhân bản) có khoá loại trùng hoặc giới hạn tần suất theo đối tượng, để một Agent hay tài khoản lặp lỗi không làm ngập topic `alert`.

## Bí mật trong bộ nhớ

- **Xoá ở mọi nhánh thoát.** Bí mật dạng rõ (mã gỡ cài đặt, mật khẩu tạm, khoá) được `clear` ở mọi nhánh thoát sau khi nhận, kể cả nhánh lỗi. Ngoại lệ duy nhất: message đã đưa vào `SendMsg` của grpc-go thì không được sửa nữa.

## Cấu hình

- **Kiểm đúng như thông báo lỗi nói.** Điều kiện kiểm một biến `EDR_*` khớp với thông báo lỗi của nó ("phải dương" nghĩa là từ chối `<= 0`). Giá trị 0 không được âm thầm thay bằng mặc định, trừ khi `Config` ghi rõ 0 nghĩa là mặc định.
- **Ngân sách tắt máy.** Mỗi hạn của một bước tắt máy suy ra từ `EDR_SHUTDOWN_TIMEOUT` (drain lấy 2/3, phần còn lại cho flush producer và đóng kết nối) phải dương với mọi giá trị hợp lệ của biến đó, và tổng các hạn không vượt nó; `app.Run` từ chối giá trị không dương. Một phép tính có thể ra 0 hoặc âm với cấu hình hợp lệ là lỗi, vì bước cuối sẽ bị bỏ qua.
