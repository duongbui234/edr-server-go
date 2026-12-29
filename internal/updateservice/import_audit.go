package updateservice

// Kiểm toán và số đo của việc nhập gói (06.20 mục 10 và 14).

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// Hành động và loại đối tượng trong bản ghi kiểm toán của Update Service.
const (
	auditImport       = "package.import"        // Gói vào kho, hoặc bị từ chối kèm mã lý do.
	auditUploadCancel = "package.upload_cancel" // Huỷ lượt đang nhận.
	auditMissing      = "package.missing"       // Hệ thống thấy gói trong kho hỏng.

	auditEventType     = "update_package" // Nhóm sự kiện của dịch vụ này.
	auditPackageObject = "package"        // Đối tượng là gói trong kho, ID là package_id.
	auditUploadObject  = "package_upload" // Đối tượng là lượt tải lên: gói chưa bao giờ vào kho.
)

// packageAudit là audit_events.details của gói. Trường nào chưa biết thì vắng.
type packageAudit struct {
	Kind            packagecontract.Kind `json:"kind,omitempty"`             // Loại gói.
	Name            string               `json:"name,omitempty"`             // Tên gói luật.
	Version         string               `json:"version,omitempty"`          // Ba số.
	ContentID       string               `json:"content_id,omitempty"`       // Mã nội dung dạng hex, như trên trang và ở edr-package inspect.
	KeyIDs          []string             `json:"key_ids,omitempty"`          // Khoá đã ký đúng.
	FileName        string               `json:"file_name,omitempty"`        // Tên tệp người dùng chọn.
	SizeBytes       int64                `json:"size_bytes,omitempty"`       // Cỡ cả tệp .edrpkg.
	Detail          string               `json:"detail,omitempty"`           // Phần thay đổi của lý do từ chối, ví dụ tên tệp sai.
	AlreadyStored   bool                 `json:"already_stored,omitempty"`   // Kho đã có sẵn đúng gói này.
	SignaturesAdded bool                 `json:"signatures_added,omitempty"` // Gói có sẵn được thêm chữ ký số.
	Replaced        string               `json:"replaced,omitempty"`         // package_id của lần nhập trước mà lượt này thay.
}

// uploadAudit dựng bản ghi về một lượt tải lên. Người làm, IP và mã yêu cầu lấy từ dòng của
// lượt, vì gói vào kho khi yêu cầu HTTP đã xong.
//
// Tham số:
//   - u:       lượt, ở tình trạng sẽ được ghi.
//   - keys:    mã khoá đã ký đúng; rỗng khi gói bị từ chối trước khi biết.
//   - details: phần riêng của kết quả; các trường chung được điền thêm ở đây.
//
// Lượt failed thành bản ghi thất bại mang ErrorCode; tình trạng khác là thành công.
func uploadAudit(u upload, keys []packagecontract.KeyID, details packageAudit) audit.Event {
	details.Kind, details.Name, details.Version = u.Kind, u.Name, u.Version
	details.ContentID = hex.EncodeToString(u.ManifestSHA256)
	details.FileName, details.SizeBytes, details.Detail = u.FileName, u.Size, u.ErrorDetail
	details.AlreadyStored, details.SignaturesAdded = u.AlreadyStored, u.SignaturesAdded
	for _, id := range keys {
		details.KeyIDs = append(details.KeyIDs, id.String())
	}
	event := audit.Event{
		OccurredAt: u.UpdatedAt,          // Lúc có kết quả, cùng mốc với dòng của lượt.
		EventType:  auditEventType,       // Để lọc mọi việc trên kho gói.
		ActorType:  "user",               // Chỉ người dùng mở được lượt.
		ActorID:    u.CreatedBy.String(), // Người mở lượt.
		ActorIP:    u.CreatedByIP,        // IP lúc mở lượt.
		Action:     auditImport,          // Bên gọi đổi khi là việc khác.
		ObjectType: auditUploadObject,    // Đổi bên dưới khi gói đã vào kho.
		ObjectID:   u.ID.String(),        // Để nối với log.
		Outcome:    "success",            // Đổi bên dưới khi bị từ chối.
		RequestID:  u.RequestID,          // Lượt HTTP đã mở lượt tải lên.
		Details:    details.encode(),     // Đủ để đối chiếu với bên phát hành.
	}
	if u.PackageID != uuid.Nil {
		event.ObjectType, event.ObjectID = auditPackageObject, u.PackageID.String()
	}
	if u.State == uploadFailed {
		event.Outcome, event.ReasonCode = "failure", u.ErrorCode
	}
	return event
}

// encode đổi sang JSON. Struct chỉ có chuỗi, số và bool nên Marshal không lỗi.
func (d packageAudit) encode() json.RawMessage {
	data, _ := json.Marshal(d)
	return data
}

// importMetrics là các số đo về nhập gói. Mọi nhãn lấy từ tập giá trị cố định.
type importMetrics struct {
	imports  *prometheus.CounterVec // Lượt đã kết thúc, theo loại gói và kết quả.
	packages *prometheus.GaugeVec   // Gói đang có, theo loại và tình trạng.
	verify   prometheus.Histogram   // Thời gian băm một gói.
}

// newImportMetrics tạo và đăng ký các số đo vào registry của tiến trình.
func newImportMetrics(registry prometheus.Registerer) importMetrics {
	m := importMetrics{
		// sum by (result) (increase(edr_update_imports_total[1h])): result khác done tăng liên
		// tục là bên phát hành đưa gói sai, hoặc có người thử đưa gói giả.
		imports: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "edr_update_imports_total",
			Help: "Số lượt nhập gói đã kết thúc, theo loại gói (unknown khi chưa đọc được) và kết quả.",
		}, []string{"kind", "result"}),
		// edr_update_packages{state=~"missing|locked"} > 0: có gói Agent không tải được.
		packages: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "edr_update_packages",
			Help: "Số gói đang có trong kho, theo loại và tình trạng.",
		}, []string{"kind", "state"}),
		// histogram_quantile(0.9, …) quá 30 giây là đĩa chậm: gói lớn nhất chỉ 1 GiB.
		verify: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "edr_update_verify_seconds",
			Help:    "Thời gian đọc lại và băm mọi tệp của một gói.",
			Buckets: []float64{0.1, 0.5, 1, 2, 5, 10, 30, 60, 120},
		}),
	}
	registry.MustRegister(m.imports, m.packages, m.verify)
	return m
}

// finished đếm một lượt vừa kết thúc.
func (m importMetrics) finished(u upload) {
	kind := string(u.Kind)
	if kind == "" {
		kind = "unknown" // Bị từ chối hoặc huỷ trước khi đọc được manifest.
	}
	m.imports.WithLabelValues(kind, string(u.State)).Inc()
}

// observePackages đếm lại gói trong kho theo loại và tình trạng. Tổ hợp không có gói nào
// được đặt về 0, để cảnh báo tự tắt khi gói cuối cùng được sửa. Trả lỗi của PostgreSQL.
func (i *Importer) observePackages(ctx context.Context) error {
	rows, err := i.packages.db.QueryContext(ctx, `SELECT kind, state, count(*) FROM package WHERE state <> 'removed' GROUP BY kind, state`)
	if err != nil {
		return fmt.Errorf("đếm gói trong kho: %w", err)
	}
	defer func() { _ = rows.Close() }() // Lỗi đọc đã có rows.Err bên dưới.
	counts := map[[2]string]float64{}
	for rows.Next() {
		var key [2]string // Loại và tình trạng.
		var count float64
		if err := rows.Scan(&key[0], &key[1], &count); err != nil {
			return fmt.Errorf("đếm gói trong kho: %w", err)
		}
		counts[key] = count
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("đếm gói trong kho: %w", err)
	}
	for _, kind := range packagecontract.Kinds() {
		for _, state := range []packageState{stateAvailable, stateMissing, stateLocked, stateRemoving} {
			i.metrics.packages.WithLabelValues(string(kind), string(state)).Set(counts[[2]string{string(kind), string(state)}])
		}
	}
	return nil
}

// markMissing ghi rằng một gói trong kho thiếu hoặc hỏng tệp, cùng bản ghi kiểm toán. tx
// đang giữ khoá kho và khoá dòng của gói; tệp hỏng đã được dời đi trước đó.
//
// u là lượt đã phát hiện ra, để nối hai bản ghi; now là giờ ghi. Trả lỗi của PostgreSQL.
func (i *Importer) markMissing(ctx context.Context, tx *sql.Tx, id uuid.UUID, u upload, file string, now time.Time) error {
	if _, err := tx.ExecContext(ctx, `UPDATE package SET state = 'missing' WHERE package_id = $1`, id); err != nil {
		return fmt.Errorf("ghi gói thiếu tệp: %w", err)
	}
	return i.recorder.Write(ctx, tx, audit.Event{
		OccurredAt: now,                // Cùng mốc với dòng của lượt.
		EventType:  auditEventType,     // Như mọi việc trên kho gói.
		ActorType:  "system",           // Không ai bấm gì: server băm lại và thấy sai.
		ActorID:    Name,               // Dịch vụ này.
		Action:     auditMissing,       // Gói ngừng dùng được.
		ObjectType: auditPackageObject, // Gói trong kho.
		ObjectID:   id.String(),        // Lần nhập cũ.
		Outcome:    "success",          // Việc ghi nhận đã làm xong.
		RequestID:  u.RequestID,        // Lượt nhập đã làm lộ ra.
		Details: packageAudit{Kind: u.Kind, Name: u.Name, Version: u.Version,
			ContentID: hex.EncodeToString(u.ManifestSHA256), Detail: file}.encode(),
	})
}
