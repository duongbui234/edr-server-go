# Agent hỏi server trước khi tải và trước khi cài bản mới

Status: accepted (tự duyệt, 30/12/2026, cùng LLD 06.21)

Phiên bản Agent đích đi xuống qua đường policy ([ADR 0019](0019-ban-cap-nhat-di-qua-duong-policy.md)). Policy chỉ nói đích là gì. Nó không cho biết Agent đang làm tới đâu, và nội dung đã nằm trên Máy thì server không rút lại ngay được: Máy có thể nhận policy lúc 09:00, chờ ngẫu nhiên tới 09:25, còn server đã ngừng phiên bản đó lúc 09:10.

Agent phải xin phép ở hai chỗ: ngay trước khi tải và ngay trước khi cài vào ngăn trống. Nó gửi `UpgradeReport` trong phiên đang mở; server ghi trạng thái xuống database rồi mới trả `UpgradeAck` với `proceed`. Không có trả lời, hoặc trả lời là không, thì Agent giữ bản đang chạy. Giấy phép cài chỉ dùng được trong 10 phút và trong tiến trình vừa nhận nó, để một Máy tắt nhiều ngày không cài bằng giấy phép cũ.

Việc cho thử lại và cho hạ phiên bản cũng là giấy phép, nên mang theo giờ PostgreSQL lúc Administrator bấm. Agent nhớ giấy phép gần nhất đã dùng và không dùng lại cái cũ.

Quyết định này khó đảo ngược: nó nằm trong hợp đồng với Agent đã cài trên Máy, và Agent bản đầu tiên biết tự nâng cấp phải làm đúng thì các bản sau mới tới được Máy.

## Considered Options

- **Agent chỉ báo tiến độ, không chờ trả lời.** Ít tin hơn. Phiên bản đã bị ngừng vẫn được cài ở Máy đã nhận policy. Báo cáo "sắp cài" có thể mất, và Máy hỏng lúc cài hay lúc khởi động thì không ai biết, đúng trường hợp cần đếm nhất.
- **Server đẩy từng lệnh nâng cấp bằng đường lệnh.** Server điều khiển được từng Máy. Mỗi Máy mới vào nhóm, mỗi lần khôi phục phải tạo lại lệnh; ADR 0019 đã chọn policy để tránh việc này.
- **Đánh số thứ tự cho giấy phép thay vì dùng giờ.** Khôi phục database làm số lùi lại, nên một giấy phép mới có thể trùng số với cái đã dùng. Giờ thì tiếp tục tăng sau khi khôi phục.

## Consequences

- Agent Management dừng thì không Máy nào bắt đầu nâng cấp. Chấp nhận được, vì nâng cấp không gấp.
- Lùi server về bản chưa có phần này cũng dừng mọi việc nâng cấp mà không cần thao tác gì.
- Đồng hồ PostgreSQL từng chạy trước rồi được chỉnh lại thì có Máy không chịu hạ cho tới khi giờ thật vượt mốc cũ. Chấp nhận được: sai lệch chỉ dẫn tới không hạ.
