// Package normcontract giữ phần hợp đồng của chặng Event normalize (06.4
// mục 1–3, LLD 9.1 mục 3.1) mà không tệp .proto nào mô tả: tên topic sự kiện
// đã chuẩn hoá, thời hạn giữ trên bus và consumer group của Event normalize.
//
// Event normalize là Vector, cấu hình ở deploy/vector/event-normalize.yaml;
// tệp đó ghi cùng các giá trị này. Phía Go (test tích hợp, Event sink và
// Tình trạng thu thập ở các ticket sau) đọc từ đây, không tự khai báo lại
// (ADR 0003). Test tích hợp của ticket 05 đọc topic và offset đã commit theo
// các hằng này, nên cấu hình Vector lệch tên là test đỏ.
package normcontract

import "time"

// Topic là topic Event normalize ghi mỗi sự kiện hợp lệ thành một bản ghi
// JSON OCSF v1.4.0, key agent_id (06.4 mục 1). Event sink (ticket 08) đọc
// topic này để ghi ClickHouse. Topic được tạo trước khi Event normalize chạy
// (lab tắt tự tạo topic).
const Topic = "events.norm"

// Retention là thời hạn giữ bản ghi trên Topic trong lab (06.4 mục 1: 72
// giờ). Đây là khoảng Event sink còn đọc lại được khi ClickHouse dừng lâu.
// Compose đặt cùng giá trị bằng retention.ms = 259200000 (redpanda-config).
const Retention = 72 * time.Hour

// ConsumerGroup là consumer group của Event normalize trên topic nguồn
// agent.events.raw (và agent.scan từ ticket 18). Tên cố định (CODING_STANDARDS,
// "Kafka consumer group ổn định"): offset đã commit nằm ở broker, Event
// normalize khởi động lại thì đọc tiếp từ đó. Đổi tên là đọc lại từ bản ghi
// cũ nhất còn giữ, nên chỉ đổi khi cố ý chuẩn hoá lại toàn bộ.
const ConsumerGroup = "edr-event-normalize"
