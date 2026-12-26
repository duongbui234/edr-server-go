package agentmanagement

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/recordcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// NewLastScanConsumer dựng consumer đọc agent.scan để giữ lần quét gần nhất của
// mỗi bản cài (LLD 9.3 mục 6.4), chưa kết nối. Lần chạy đầu đọc từ đầu topic,
// nên có ngay lần quét trong 72 giờ trước khi nâng cấp.
//
// Tham số:
//   - db:   pool role runtime của Agent Management.
//   - opts: xem CommandConsumerOptions.
//
// Trả lỗi như newCommandConsumer.
func NewLastScanConsumer(db *sql.DB, opts CommandConsumerOptions) (*CommandConsumer, error) {
	scans := &lastScans{db: db, now: opts.Now, log: opts.Log, metrics: opts.Metrics}
	return newCommandConsumer(opts, scans.apply, func(context.Context, bool) {})
}

// lastScans cập nhật bảng agent_last_scan từ các lô SCAN.
type lastScans struct {
	db      *sql.DB
	now     func() time.Time // Đồng hồ Agent Management.
	log     *slog.Logger
	metrics *CommandMetrics
}

// scanSummary là một báo cáo quét đã kiểm, sẵn sàng ghi.
type scanSummary struct {
	agentID       uuid.UUID     // Từ envelope do Gateway điền, không phải Agent tự khai.
	receivedAt    time.Time     // Giờ giữ chỗ lô.
	recordSeq     int64         // Số bản ghi trên luồng SCAN.
	finishedAt    time.Time     // Giờ quét xong theo Máy, đã kẹp.
	numFiles      int64         // Số tệp đã quét.
	numDetections int64         // Số phát hiện.
	source        string        // contract.ScanSource*.
	commandID     uuid.NullUUID // Lệnh Agent nói đã gây ra lần quét; chưa kiểm chủ.
}

// apply cập nhật lần quét gần nhất từ một lô của agent.scan. Sự kiện cách ly và
// can thiệp trong lô bị bỏ qua: chúng thuộc Event normalize.
//
// Trả nil khi đã ghi, không có gì để ghi, hoặc lô hỏng đã được đếm; trả lỗi khi
// PostgreSQL tạm thời không ghi được và nên thử lại.
func (s *lastScans) apply(ctx context.Context, record *kgo.Record) error {
	summary, found, err := newestScan(record.Value, s.now())
	code := recordcontract.ErrorInvalidPayload
	if err == nil && found && string(record.Key) != summary.agentID.String() {
		code, err = recordcontract.ErrorInvalidKey, errors.New("key khác agent_id")
	}
	if err != nil {
		// Event normalize đưa chính lô này vào DLQ, nên ở đây chỉ đếm và bỏ.
		s.skip(ctx, record, code, err)
		return nil
	}
	if !found {
		return nil
	}
	// Mã lệnh chỉ được giữ khi lệnh thuộc đúng bản cài đã gửi; nếu không trang
	// Máy sẽ dẫn sang lệnh của Máy khác. Dòng đang có mà mới hơn thì giữ nguyên:
	// bản trùng, bản muộn hay bản do DLQ phát lại không đổi gì.
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO agent_last_scan AS l
			(agent_id, received_at, record_seq, finished_at, num_files, num_detections, source, command_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7,
		        (SELECT command_id FROM agent_command WHERE command_id = $8 AND agent_id = $1))
		ON CONFLICT (agent_id) DO UPDATE
		SET received_at = EXCLUDED.received_at, record_seq = EXCLUDED.record_seq, finished_at = EXCLUDED.finished_at,
		    num_files = EXCLUDED.num_files, num_detections = EXCLUDED.num_detections,
		    source = EXCLUDED.source, command_id = EXCLUDED.command_id
		WHERE (l.received_at, l.record_seq) < (EXCLUDED.received_at, EXCLUDED.record_seq)`,
		summary.agentID, summary.receivedAt, summary.recordSeq, summary.finishedAt,
		summary.numFiles, summary.numDetections, summary.source, summary.commandID)
	if err != nil && permanentError(err) {
		// Thường là bản cài không còn trong database sau khi khôi phục (23503).
		var pgErr *pgconn.PgError
		_ = errors.As(err, &pgErr) // permanentError đã xác nhận đây là PgError.
		s.skip(ctx, record, skipInvalid, fmt.Errorf("PostgreSQL từ chối, SQLSTATE %s", pgErr.Code))
		return nil
	}
	if err != nil {
		return fmt.Errorf("ghi lần quét gần nhất: %w", err)
	}
	return nil
}

// skip đếm và ghi log một lô bị bỏ, kèm toạ độ để tìm lại.
func (s *lastScans) skip(ctx context.Context, record *kgo.Record, reason string, err error) {
	s.metrics.skipped.WithLabelValues(record.Topic, reason).Inc()
	s.log.WarnContext(ctx, "bỏ lô quét khi tìm lần quét gần nhất", "error_code", reason,
		"topic", record.Topic, "partition", record.Partition, "offset", record.Offset, "err", err)
}

// newestScan tìm báo cáo quét cuối cùng trong một lô. Các bản ghi trong lô có
// cùng giờ nhận và số tăng dần, nên báo cáo cuối luôn là báo cáo mới nhất.
//
// Tham số:
//   - value: byte RawUplinkBatch.
//   - now:   giờ Agent Management, để kẹp giờ quét xong khi đồng hồ PostgreSQL
//     (nơi ghi giờ nhận) chạy nhanh hơn.
//
// Trả found = false khi lô không có báo cáo quét. Lỗi khi lô không giải mã được,
// sai luồng, sai phiên bản hoặc thiếu định danh; đọc lại không khác.
func newestScan(value []byte, now time.Time) (summary scanSummary, found bool, err error) {
	var envelope rawv1.RawUplinkBatch
	if err := proto.Unmarshal(value, &envelope); err != nil {
		return summary, false, fmt.Errorf("giải mã envelope: %w", err)
	}
	batch := envelope.GetBatch()
	if batch.GetStream() != uplink.Stream_STREAM_SCAN || batch.GetPayloadVersion() != uplinkcontract.ScanPayloadV1 {
		return summary, false, errors.New("không phải lô SCAN phiên bản 1")
	}
	if summary.agentID, err = uuid.Parse(envelope.GetAgentId()); err != nil {
		return summary, false, errors.New("agent_id sai dạng")
	}
	if envelope.GetFirstReceivedTimeUnixMs() <= 0 || batch.GetFirstSeq() < 1 {
		return summary, false, errors.New("thiếu giờ nhận hoặc số bản ghi")
	}
	var items scanv1.ScanBatchV1
	if err := proto.Unmarshal(batch.GetPayload(), &items); err != nil {
		return summary, false, fmt.Errorf("giải mã lô SCAN: %w", err)
	}
	for i, item := range items.GetEvents() {
		report := item.GetScanReport()
		if report == nil {
			continue
		}
		found = true
		summary.recordSeq = batch.GetFirstSeq() + int64(i)
		summary.receivedAt = time.UnixMilli(envelope.GetFirstReceivedTimeUnixMs()).UTC()
		summary.finishedAt = scanFinishedAt(item.GetEventTimeUnixMs(), summary.receivedAt, now)
		summary.numFiles, summary.numDetections = int64(report.GetNumFiles()), int64(report.GetNumDetections())
		summary.source = scanSourceName(report.GetSource())
		summary.commandID = uuid.NullUUID{} // Mã của báo cáo trước trong lô không được dính sang.
		if id, ok := parseCommandID(report.GetCommandId()); ok && summary.source == contract.ScanSourceCommand {
			summary.commandID = uuid.NullUUID{UUID: id, Valid: true}
		}
	}
	return summary, found, nil
}

// scanFinishedAt trả giờ quét xong để hiển thị: giờ Máy, không muộn hơn lúc
// server nhận. Agent không báo giờ thì lấy lúc nhận, để không hiện năm 1970.
func scanFinishedAt(eventTimeMs int64, receivedAt, now time.Time) time.Time {
	latest := receivedAt
	if now.Before(latest) {
		latest = now.UTC()
	}
	at := time.UnixMilli(eventTimeMs).UTC()
	if eventTimeMs <= 0 || at.After(latest) {
		return latest
	}
	return at
}

// scanSourceName đổi nguồn lần quét sang chữ lưu trong database. Agent bản cũ
// không có trường này và số server chưa biết đều thành ScanSourceUnknown.
func scanSourceName(source scanv1.ScanSource) string {
	switch source {
	case scanv1.ScanSource_SCAN_SOURCE_COMMAND:
		return contract.ScanSourceCommand
	case scanv1.ScanSource_SCAN_SOURCE_SCHEDULE:
		return contract.ScanSourceSchedule
	default:
		return contract.ScanSourceUnknown
	}
}
