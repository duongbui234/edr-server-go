// Package eventstorecontract giữ phần hợp đồng của kho sự kiện ClickHouse
// (06.4 mục 4) mà không tệp nào khác mô tả cho phía Go: tên database, bảng,
// tài khoản và thời hạn lưu mặc định của lab.
//
// Lược đồ thật nằm ở deploy/clickhouse/migrations (chạy bằng
// deploy/clickhouse/migrate.sh với tài khoản migration), tài khoản ở
// deploy/clickhouse/users.d/edr-users.xml. Các tệp đó ghi cùng các giá trị
// này; phía Go (test tích hợp, Event Search ở ticket 09, công cụ đối soát
// khôi phục ở ticket 13) đọc từ đây, không tự khai báo lại (ADR 0003).
package eventstorecontract

import "time"

// Database là database ClickHouse chứa kho sự kiện. migrate.sh tạo nó ở lần
// chạy đầu bằng tài khoản migration.
const Database = "edr"

// InputTable là bảng đầu vào Event sink INSERT vào (06.4 mục 4). Engine
// Null: không giữ dòng nào, chỉ để materialized view chuyển dòng sang Table.
// Tài khoản Event sink chỉ có quyền INSERT trên bảng này.
const InputTable = "events_raw"

// Table là bảng lịch sử sự kiện (MergeTree) mà materialized view ghi vào,
// thêm giờ ghi kho, mã lần ghi và hạn lưu. Event Search đọc bảng này theo
// hợp đồng đọc của 06.4 mục 5.
const Table = "events"

// View là materialized view chuyển mỗi khối INSERT của InputTable sang Table.
const View = "events_raw_to_events"

// HorizonView trả mốc đọc an toàn (06.16 mục 4.1): mọi dòng của Table có giờ
// ghi kho nhỏ hơn cột horizon đều đã đọc được. Detection engine chỉ quét tới
// mốc này, để không bỏ sót dòng của một INSERT chưa xong.
const HorizonView = "ingest_horizon"

// RetentionTable là bảng thời hạn lưu theo luồng (stream, retention_seconds)
// mà View đọc ở mỗi khối INSERT để tính expires_at = received_at + thời hạn.
// Migration điền giá trị mặc định bên dưới; migrate.sh đặt lại theo biến
// môi trường EDR_EVENT_STORE_RETENTION_*_SECONDS khi có. Đổi thời hạn chỉ
// áp cho dòng ghi sau đó: hạn của dòng đã ghi giữ nguyên (06.4 mục 4).
const RetentionTable = "event_retention"

// MigrationsTable là bảng migrate.sh ghi mỗi phiên bản migration đã chạy,
// để lần chạy sau bỏ qua (06.4 mục 4, kế hoạch việc 0.2 "migration có phiên
// bản").
const MigrationsTable = "schema_migrations"

// Thời hạn lưu mặc định của lab, tính từ received_at (giờ nhận lần đầu): Q16,
// Q27, Q36, Q51. TELEMETRY 7 ngày; ALERT (cảnh báo tại máy) và SCAN (lịch sử
// bảo vệ) 90 ngày. Thời hạn sản phẩm theo gói nằm ngoài Phase 2 (06.4 việc
// mở 1).
const (
	TelemetryRetention = 7 * 24 * time.Hour
	AlertRetention     = 90 * 24 * time.Hour
	ScanRetention      = 90 * 24 * time.Hour
)

// Tài khoản ClickHouse (users.d/edr-users.xml). Mỗi tài khoản một việc
// (04.3 mục 16; kế hoạch Q44–Q45): migration chỉ đổi lược đồ trong Database,
// Event sink chỉ INSERT vào InputTable và Event Search chỉ SELECT trên Table.
// TLS và tài khoản đối soát khôi phục thuộc ticket 12; RestoreUser chỉ đọc
// events_raw và events cho lệnh phục hồi của Agent Management (ticket 13,
// 06.1 Q50), không qua giới hạn nhóm của Event Search. DetectionUser chỉ
// SELECT trên Table và HorizonView (06.16 mục 4.3).
const (
	MigrationUser   = "edr_migration"
	EventSinkUser   = "edr_event_sink"
	EventSearchUser = "edr_event_search"
	RestoreUser     = "edr_restore"
	DetectionUser   = "edr_detection"
)
