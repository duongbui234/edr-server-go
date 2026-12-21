// Package normcontract giữ phần hợp đồng của chặng Event normalize (06.4
// mục 1–3, LLD 9.1 mục 3.1 và 5.2) mà không tệp .proto nào mô tả: tên topic
// sự kiện đã chuẩn hoá, thời hạn giữ trên bus, consumer group của Event
// normalize, và DLQ của nó (topic, header, tập mã lỗi, bộ đếm theo mã lỗi).
//
// Event normalize là Vector, cấu hình ở deploy/vector/event-normalize.yaml;
// tệp đó ghi cùng các giá trị này. Phía Go (test tích hợp, Event sink và
// Tình trạng thu thập ở các ticket sau) đọc từ đây, không tự khai báo lại
// (ADR 0003). Test tích hợp của ticket 05 đọc topic và offset đã commit theo
// các hằng này, nên cấu hình Vector lệch tên là test đỏ.
package normcontract

import (
	"slices"
	"time"
)

// Topic là topic Event normalize ghi mỗi sự kiện hợp lệ thành một bản ghi
// JSON OCSF v1.4.0, key agent_id (06.4 mục 1). Event sink đọc topic này
// bằng consumer group sinkcontract.ConsumerGroup để ghi ClickHouse. Topic được tạo trước khi Event normalize chạy
// (lab tắt tự tạo topic).
const Topic = "events.norm"

// Retention là thời hạn giữ bản ghi trên Topic trong lab (06.4 mục 1: 72
// giờ). Đây là khoảng Event sink còn đọc lại được khi ClickHouse dừng lâu.
// Compose đặt cùng giá trị bằng retention.ms = 259200000 (redpanda-config).
const Retention = 72 * time.Hour

// ConsumerGroup là consumer group của Event normalize trên topic nguồn
// agent.events.raw. Tên cố định (CODING_STANDARDS,
// "Kafka consumer group ổn định"): offset đã commit nằm ở broker, Event
// normalize khởi động lại thì đọc tiếp từ đó. Đổi tên là đọc lại từ bản ghi
// cũ nhất còn giữ, nên chỉ đổi khi cố ý chuẩn hoá lại toàn bộ.
const ConsumerGroup = "edr-event-normalize"

// ScanConsumerGroup giữ mốc đọc agent.scan độc lập với ConsumerGroup.
const ScanConsumerGroup = "edr-event-normalize-scan"

// DLQTopic là topic Event normalize ghi phần không chuẩn hoá được của
// agent.events.raw (06.4 mục 1, 3; tên là đề xuất của 06.4, việc mở 9).
// Giá trị mỗi bản ghi là nguyên byte envelope RawUplinkBatch đọc từ nguồn
// (quyết định 20/12/2026: không mã hoá lại phần tử); key và header theo các
// hằng bên dưới. Công cụ DLQ (ticket 07) và công cụ đối soát khôi phục đọc
// topic này. agent.scan có DLQ riêng (agent.scan.dlq, ticket 18).
const DLQTopic = "events.raw.dlq"

// ScanDLQTopic giữ phần không chuẩn hoá được từ agent.scan, cùng định dạng
// và thời hạn DLQRetention với DLQTopic.
const ScanDLQTopic = "agent.scan.dlq"

// DLQRetention là thời hạn giữ bản ghi trên DLQTopic trong lab (06.4 mục 1:
// 7 ngày), dài hơn 72 giờ của topic nguồn để vận hành còn phát lại được sau
// khi bản ghi gốc đã hết hạn. Compose đặt retention.ms = 604800000.
const DLQRetention = 7 * 24 * time.Hour

// DLQMaxMessageBytes là max.message.bytes của DLQTopic (Compose) và
// message.max.bytes của producer DLQ trong Event normalize: gấp đôi giới hạn
// 1 MiB mặc định của agent.events.raw, để mọi bản ghi đọc được từ nguồn cộng
// header vẫn vừa DLQ và broker không từ chối vì kích thước.
const DLQMaxMessageBytes = 2 << 20

// DLQVersion là giá trị header HeaderDLQVersion của định dạng bản ghi DLQ
// hiện hành. Định dạng đổi thì tăng số; bên đọc từ chối phiên bản lạ thay vì
// đọc sai bản ghi cũ còn giữ trong DLQRetention.
const DLQVersion = "1"

// Header Kafka của bản ghi DLQ (event-normalize-dlq.vrl dựng). Mọi giá trị là
// chuỗi UTF-8; số viết thập phân. Nhóm "dựng lại" chỉ có khi envelope đã xác
// thực được định danh; nhóm "phần tử" chỉ có khi lỗi thuộc một phần tử đã
// tách. Envelope hỏng chỉ có năm header chung đầu tiên cùng giờ phát hiện.
const (
	// Chung cho mọi bản ghi DLQ.
	HeaderDLQVersion      = "edr-dlq-version"      // DLQVersion.
	HeaderErrorCode       = "edr-error-code"       // Một mã trong ErrorCodes.
	HeaderSourceTopic     = "edr-source-topic"     // Topic nguồn, ví dụ agent.events.raw.
	HeaderSourcePartition = "edr-source-partition" // Partition nguồn.
	HeaderSourceOffset    = "edr-source-offset"    // Offset nguồn.
	HeaderDetectedAt      = "edr-detected-at"      // Giờ phát hiện, ms UTC theo đồng hồ Event normalize.

	// Dựng lại ID, nhóm, tên Máy và giờ nhận (06.4 mục 2–3); cùng giá trị có
	// trong byte envelope, header chỉ để đọc nhanh mà không giải mã.
	HeaderAgentID        = "edr-agent-id"        // UUID chữ thường; cũng là Kafka key.
	HeaderGroupID        = "edr-group-id"        // Nhóm lúc giữ chỗ.
	HeaderHostname       = "edr-hostname"        // Tên Máy lúc giữ chỗ; vắng khi chưa biết.
	HeaderReceivedAt     = "edr-received-at"     // Giờ nhận lần đầu, ms UTC.
	HeaderQueueEpoch     = "edr-queue-epoch"     // queue_epoch hex chữ thường 32 ký tự.
	HeaderStream         = "edr-stream"          // Tên enum Stream, ví dụ STREAM_TELEMETRY.
	HeaderFirstSeq       = "edr-first-seq"       // first_seq của lô.
	HeaderCount          = "edr-count"           // count của lô.
	HeaderPayloadVersion = "edr-payload-version" // payload_version của lô.

	// Phần tử lỗi trong lô.
	HeaderItemIndex = "edr-item-index" // Index gốc trong payload, từ 0; cắt byte phần tử theo đây.
	HeaderRecordSeq = "edr-record-seq" // first_seq + index, tính trước khi lọc.
	HeaderEventID   = "edr-event-id"   // ID theo 06.4 mục 2.
)

// RawErrorCodes là tập mã lỗi trên agent.events.raw theo event-normalize.vrl.
var RawErrorCodes = []string{
	"INVALID_RAW_ENVELOPE",      // Envelope không giải mã được hoặc định danh, khoảng số sai.
	"UNSUPPORTED_PAYLOAD",       // Luồng hoặc payload_version chưa có ánh xạ.
	"INVALID_PAYLOAD",           // Payload không giải mã được hoặc số phần tử khác count.
	"UNSUPPORTED_EVENT",         // Phần tử không có loại sự kiện đã hỗ trợ.
	"MISSING_EVENT_TIME",        // Phần tử thiếu giờ phát sinh.
	"AUTH_ACTIVITY_UNSUPPORTED", // Đăng nhập thiếu hoặc lạ thao tác.
	"AUTH_STATUS_UNSUPPORTED",   // Đăng nhập thiếu hoặc lạ kết quả; không gán là thất bại.
	"AUTH_USER_MISSING",         // Thiếu cả tài khoản lẫn SID.
	"INVALID_SOURCE_IP",         // IP nguồn không phải IPv4/IPv6.
	"INVALID_EVENT_FIELD",       // Trường của loại mới thiếu hoặc ngoài miền 06.4.
}

// ScanErrorCodes là tập mã lỗi trên agent.scan theo cấu hình Vector.
var ScanErrorCodes = []string{
	"INVALID_RAW_ENVELOPE",
	"UNSUPPORTED_PAYLOAD",
	"INVALID_PAYLOAD",
	"UNSUPPORTED_EVENT",
	"MISSING_EVENT_TIME",
	"INVALID_SCAN_EVENT", // Thiếu mã định danh, tên hoặc thao tác/kết quả SCAN hợp lệ.
}

// ErrorCodes gồm các mã công cụ DLQ chấp nhận từ hai nguồn của Event normalize.
var ErrorCodes = append(slices.Clone(RawErrorCodes), "INVALID_SCAN_EVENT")

// DLQRecordsMetric là bộ đếm Prometheus Event normalize tăng mỗi bản ghi đi
// DLQ, nhãn error_code (ErrorCodes) và source_topic (LLD 9.1 mục 5.2). Mỗi
// chuỗi có mặt từ lúc khởi động với giá trị 0. Event normalize mở số đo ở
// cổng MetricsPort, chỉ trong mạng nội bộ.
const DLQRecordsMetric = "edr_event_normalize_dlq_records_total"

// MetricsPort là cổng TCP Event normalize mở số đo dạng Prometheus (đường dẫn
// /metrics). Compose không công bố cổng này ra máy chủ.
const MetricsPort = 9598
