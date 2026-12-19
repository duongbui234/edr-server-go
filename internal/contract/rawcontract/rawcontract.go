// Package rawcontract giữ phần hợp đồng của envelope RawUplinkBatch (LLD
// 06.4 mục 1–2) mà .proto không mô tả được: tên topic và thời hạn giữ trên
// bus trong lab. Agent Gateway ghi theo các giá trị này; Event normalize,
// công cụ đối soát khôi phục và test tích hợp đọc cùng các giá trị, nên
// không bên nào tự khai báo lại (ADR 0003).
package rawcontract

import "time"

// Topic là topic Agent Gateway ghi RawUplinkBatch của luồng TELEMETRY, key
// agent_id (06.4 mục 1). Luồng ALERT dùng chung topic này khi Gateway nhận
// nó (ticket 17); luồng SCAN đi agent.scan (ticket 18). Topic được tạo trước
// khi Gateway chạy (lab tắt tự tạo topic), nên gõ sai tên là lỗi ghi chứ
// không phải một topic mới.
const Topic = "agent.events.raw"

// ScanTopic giữ lô SCAN, cùng thời hạn Retention với Topic (06.4 mục 1).
const ScanTopic = "agent.scan"

// Retention là thời hạn giữ bản ghi trên Topic trong lab (06.4 mục 1: 72
// giờ). Đây là khoảng thời gian Event normalize còn đọc lại được để bắt kịp
// sau sự cố, và công cụ đối soát khôi phục còn thấy bằng chứng gốc. Compose
// đặt cùng giá trị bằng retention.ms = 259200000 (redpanda-config).
const Retention = 72 * time.Hour

// Header Kafka công cụ DLQ (ticket 07) gắn vào bản ghi phát lại lên Topic
// (06.4 mục 3, đề xuất chưa chốt). Bản ghi Gateway ghi không có header nào;
// Event normalize bỏ qua header, nên bản ghi phát lại được chuẩn hoá như bản
// gốc. Hai header chỉ để đối chiếu: bản ghi nguồn nào là bản phát lại, từ bản
// ghi DLQ nào, trong lần phát lại nào (cột request_id của kiểm toán edr-dlq).
// Giá trị là chuỗi UTF-8.
const (
	// HeaderReplayOf là toạ độ "<topic>:<partition>:<offset>" của bản ghi DLQ
	// được phát lại. Khi bản ghi phát lại lại lỗi, bản ghi DLQ mới trỏ về bản
	// ghi nguồn này, nên người vận hành lần ngược được về bản ghi DLQ ban đầu.
	HeaderReplayOf = "edr-replay-of"
	// HeaderReplayRequestID là UUID của lần chạy lệnh phát lại, trùng
	// request_id của các dòng kiểm toán cùng lần.
	HeaderReplayRequestID = "edr-replay-request-id"
)
