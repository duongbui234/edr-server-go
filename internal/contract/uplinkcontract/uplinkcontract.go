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
// STREAM_TELEMETRY. Các loại sự kiện mới có tag oneof riêng trong cùng v1.
const TelemetryPayloadV1 = 1

// AlertPayloadV1 là payload_version của AlertBatchV1 trên STREAM_ALERT.
// Gateway chọn kiểu theo cả luồng lẫn phiên bản, kể cả khi số phiên bản trùng.
const AlertPayloadV1 = 1

// ScanPayloadV1 là payload_version của ScanBatchV1 trên luồng SCAN (06.4 mục 3).
const ScanPayloadV1 = 1

// ScanPayloadV2 là payload_version của lô ScanBatchV1 chỉ chứa các phần bản kê cách ly (LLD 9.4 mục 8.1). Bản kê
// đi lô riêng có số riêng để Gateway bản cũ từ chối bằng UNSUPPORTED_VERSION, là mã Agent giữ bản ghi và thử lại ở
// phiên sau, thay vì INVALID_BATCH, là mã làm luồng SCAN dừng hẳn.
const ScanPayloadV2 = 2

// StatusPayloadV1 là payload_version của StatusBatchV1 trên STREAM_STATUS
// (06.1 việc mở 14, đề xuất chưa chốt). Gateway không chuyển Status sang
// OCSF mà phát từng phần tử lên agent.status cho Agent Management.
const StatusPayloadV1 = 1

// CommandResultPayloadV1 là payload_version của CommandResultBatchV1 trên
// STREAM_COMMAND_RESULT (LLD 9.3 mục 6.1). Gateway phát từng phần tử lên
// agent.cmdresult cho Agent Management, không chuyển sang OCSF.
const CommandResultPayloadV1 = 1

// MaxBatchRecords là số bản ghi tối đa của một lô (06.1, giới hạn lab Phase
// 2; kế hoạch Q12). Agent giả lập không ghép quá số này; Gateway từ chối lô
// có count lớn hơn bằng INVALID_BATCH trước khi giải mã payload. Số đo lại
// theo R6/R9 trước khi dùng cho EDR Agent thật.
const MaxBatchRecords = 256

// MaxBatchPayloadBytes là độ dài tối đa của UplinkBatch.payload: 256 KiB
// protobuf đã tuần tự hoá, tính cả tag và độ dài bao ngoài của từng phần tử
// (06.1; kế hoạch Q12, Q47). Agent giả lập không ghép lô dài hơn và từ chối
// bản ghi mà riêng lô một phần tử của nó đã dài hơn (trước khi cấp số);
// Gateway từ chối lô dài hơn bằng INVALID_BATCH trước khi giải mã.
const MaxBatchPayloadBytes = 256 << 10

// MaxFrameBytes là độ dài tối đa của một frame Agent gửi trên phiên
// (AgentFrame của Connect): 512 KiB, gấp đôi trần payload của lô. Frame dài
// hơn làm Gateway đóng phiên bằng SessionClosed PROTOCOL_ERROR (06.1 bảng
// "Lỗi và hành vi reconnect"). Khoảng giữa trần payload và trần frame để lô
// vượt trần payload vẫn tới bước kiểm lô và nhận INVALID_BATCH, phiên vẫn
// mở. Gateway chỉ gửi được SessionClosed cho frame nó đã đọc, nên trần đọc
// của gRPC ở Gateway lớn hơn số này; frame vượt cả trần đọc bị gRPC từ chối
// trước khi cấp phát bằng status RESOURCE_EXHAUSTED (agentgateway
// maxFrameReadBytes). Số là đề xuất của người viết, chưa chốt (06.1 không
// ghi trần frame), đo lại cùng trần lô theo R6/R9.
const MaxFrameBytes = 2 * MaxBatchPayloadBytes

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
