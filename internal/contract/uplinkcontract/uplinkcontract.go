// Package uplinkcontract giữ phần hợp đồng uplink (agent ↔ Agent Gateway,
// LLD 06.1) mà .proto không mô tả được: độ dài queue_epoch và payload_version
// của từng kiểu lô. Agent Gateway kiểm, agent giả lập tạo theo cùng các giá
// trị này, nên không bên nào tự khai báo lại (ADR 0003).
package uplinkcontract

import uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"

// QueueEpochBytes là độ dài queue_epoch trong Hello: 16 byte ngẫu nhiên agent
// sinh khi tạo hàng đợi gửi (06.1, "Hợp đồng gửi và mở lại phiên"). Gateway
// đóng phiên (PROTOCOL_ERROR) khi Hello mang độ dài khác.
const QueueEpochBytes = 16

// UninstallSecretBytes là độ dài bí mật mã gỡ do Agent Management sinh cho
// mỗi Agent. Agent kiểm độ dài trước khi lưu và xác nhận đã nhận.
const UninstallSecretBytes = 32

// TelemetryPayloadV1 là payload_version của lô TelemetryBatchV1 trên luồng
// STREAM_TELEMETRY, kiểu lô duy nhất của hợp đồng lab. Kiểu lô mới lấy số
// mới; Gateway trả UNSUPPORTED_VERSION cho số nó chưa biết.
const TelemetryPayloadV1 = 1

// ReceiveStreams là các luồng có mốc nhận, theo thứ tự enum Stream (06.1).
// Agent Management giữ một mốc cho mỗi luồng và trả đủ danh sách này trong
// OpenSession; Gateway kiểm đủ số mốc trước khi gửi HelloResult.
var ReceiveStreams = []uplinkv1.Stream{
	uplinkv1.Stream_STREAM_TELEMETRY,
	uplinkv1.Stream_STREAM_ALERT,
	uplinkv1.Stream_STREAM_SCAN,
	uplinkv1.Stream_STREAM_STATUS,
	uplinkv1.Stream_STREAM_COMMAND_RESULT,
}
