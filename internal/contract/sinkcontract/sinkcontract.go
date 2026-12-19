// Package sinkcontract giữ phần hợp đồng của chặng Event sink (04.3; LLD 9.1
// mục 3.2 và 4; 06.4 mục 1, 3) mà không tệp .proto nào mô tả: consumer group
// trên events.norm, DLQ của bản ghi sai lược đồ đích (topic, tập mã lỗi, bộ
// đếm) và cổng số đo.
//
// Event sink là Vector, cấu hình ở deploy/vector/event-sink.yaml; tệp đó ghi
// cùng các giá trị này. Phía Go (test tích hợp, Tình trạng thu thập ở ticket
// 11, công cụ vận hành ở ticket 21) đọc từ đây, không tự khai báo lại (ADR
// 0003). Header Kafka của bản ghi DLQ dùng chung tên với DLQ của Event
// normalize (normcontract.Header*), để công cụ DLQ đọc một định dạng.
package sinkcontract

import "time"

// ConsumerGroup là consumer group của Event sink trên events.norm
// (normcontract.Topic). Tên cố định (CODING_STANDARDS, "Kafka consumer group
// ổn định"): offset đã commit nằm ở broker, Event sink khởi động lại thì đọc
// tiếp từ đó. Đổi tên là ghi lại kho từ bản ghi cũ nhất còn giữ trên
// events.norm (sinh bản sao vật lý, 06.4 mục 5).
const ConsumerGroup = "edr-event-sink"

// DLQTopic là topic Event sink ghi bản ghi của events.norm không đúng lược đồ
// đích (06.4 mục 3; LLD 9.1 mục 4, dòng "Bản ghi trên events.norm sai so với
// 06.4"). DLQ theo nguồn như events.raw.dlq của Event normalize; tên là đề
// xuất trong phạm vi *.dlq của 04.3 (06.4 việc mở 9). Giá trị mỗi bản ghi là
// nguyên byte bản ghi events.norm; key và header như DLQ của Event normalize.
const DLQTopic = "events.norm.dlq"

// DLQRetention là thời hạn giữ bản ghi trên DLQTopic trong lab (06.4 mục 1: 7
// ngày cho *.dlq), dài hơn 72 giờ của events.norm.
const DLQRetention = 7 * 24 * time.Hour

// DLQMaxMessageBytes là max.message.bytes của DLQTopic và message.max.bytes
// của producer DLQ trong Event sink: gấp đôi giới hạn 1 MiB mặc định của
// events.norm, để mọi bản ghi đọc được từ nguồn cộng header vẫn vừa DLQ.
const DLQMaxMessageBytes = 2 << 20

// ErrorCodes là tập mã lỗi cố định của remap checked_events (event-sink.vrl),
// theo thứ tự xét trong tệp đó. Bộ đếm DLQ có nhãn error_code thuộc tập này;
// mã khác làm Event sink dừng partition thay vì ghi DLQ. Đề xuất của người
// viết, chưa chốt (06.4 mục 3).
var ErrorCodes = []string{
	"INVALID_EVENT_JSON",  // Giá trị không phải một đối tượng JSON.
	"INVALID_SOURCE_KEY",  // Khoá nguồn edr.* thiếu hoặc sai dạng, hoặc Kafka key khác edr.agent_id.
	"EVENT_ID_MISMATCH",   // edr.event_id khác công thức 06.4 mục 2 trên khoá nguồn.
	"INVALID_EVENT_FIELD", // Trường OCSF ứng với cột ClickHouse thiếu, sai kiểu hoặc ngoài miền.
}

// DLQRecordsMetric là bộ đếm Prometheus Event sink tăng mỗi bản ghi đi
// DLQTopic, nhãn error_code (ErrorCodes) và source_topic (LLD 9.1 mục 5.2).
// Mỗi chuỗi có mặt từ lúc khởi động với giá trị 0.
const DLQRecordsMetric = "edr_event_sink_dlq_records_total"

// MetricsPort là cổng TCP Event sink mở số đo dạng Prometheus (đường dẫn
// /metrics). Compose không công bố cổng này ra máy chủ; Prometheus nội bộ
// (ticket 11) thu trong mạng data.
const MetricsPort = 9598
