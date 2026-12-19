// Package uplinkcontract giữ phần hợp đồng uplink (agent ↔ Agent Gateway,
// LLD 06.1) mà .proto không mô tả được: độ dài queue_epoch và payload_version
// của từng kiểu lô. Agent Gateway kiểm, agent giả lập tạo theo cùng các giá
// trị này, nên không bên nào tự khai báo lại (ADR 0003).
package uplinkcontract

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
