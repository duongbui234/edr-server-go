package agentmanagement

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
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
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
)

// permanentCardinality là SQLSTATE PostgreSQL trả khi một câu ghi theo lô gặp hai dòng cùng khoá.
const permanentCardinality = "21000"

// NewLastScanConsumer dựng consumer đọc agent.scan, chưa kết nối. Từ mỗi lô nó giữ
// lần quét gần nhất của bản cài (LLD 9.3 mục 6.4), danh sách tệp cách ly (LLD 9.4
// mục 5) và tin gỡ Agent (LLD 9.7 mục 5.2). Lần chạy đầu đọc từ đầu topic, nên có
// ngay lần quét trong 72 giờ trước khi nâng cấp.
//
// Tham số:
//   - db:   pool role runtime của Agent Management.
//   - opts: xem CommandConsumerOptions; Audit bắt buộc.
//
// Trả lỗi như newCommandConsumer, và khi thiếu Audit: tin gỡ không được phép mất dòng
// kiểm toán chỉ vì cấu hình thiếu.
func NewLastScanConsumer(db *sql.DB, opts CommandConsumerOptions) (*CommandConsumer, error) {
	if opts.Audit == nil {
		return nil, errors.New("cấu hình consumer agent.scan thiếu kiểm toán")
	}
	scans := &scanRecords{
		db: db, now: opts.Now, log: opts.Log, metrics: opts.Metrics, quarantine: opts.Quarantine,
		audit: opts.Audit, uninstalls: opts.Uninstalls, skips: newSkipLog(opts.Log, opts.Now),
	}
	return newCommandConsumer(opts, scans.apply, scans.skips.flush)
}

// scanRecords áp các lô SCAN vào bảng agent_last_scan, các bảng tệp cách ly và bảng agent_uninstall.
type scanRecords struct {
	db         *sql.DB
	now        func() time.Time // Đồng hồ Agent Management.
	log        *slog.Logger
	metrics    *CommandMetrics    // Đếm lô bị bỏ, cùng số đo với agent.cmdresult.
	quarantine *QuarantineMetrics // Đếm mục cách ly bị bỏ; nil thì không đếm.
	audit      *audit.Recorder    // Ghi tin gỡ, với người thực hiện là Agent.
	uninstalls *UninstallMetrics  // Đếm tin gỡ; nil thì không đếm.
	skips      *skipLog           // Gộp log của mục cách ly bị bỏ do Agent gửi sai.
}

// scanBatch là một lô SCAN đã giải mã, đúng luồng và đúng phiên bản.
type scanBatch struct {
	agentID    uuid.UUID            // Từ envelope do Gateway điền, không phải Agent tự khai.
	receivedAt time.Time            // Giờ giữ chỗ lô, chung cho mọi bản ghi.
	firstSeq   int64                // Số thứ tự trên luồng SCAN của bản ghi đầu; các bản ghi sau tăng dần từng số.
	records    []*scanv1.ScanItemV1 // Theo đúng thứ tự Agent xếp.
}

// scanSummary là một báo cáo quét đã kiểm, sẵn sàng ghi.
type scanSummary struct {
	recordSeq     int64         // Số bản ghi trên luồng SCAN.
	finishedAt    time.Time     // Giờ quét xong theo Máy, đã kẹp.
	numFiles      int64         // Số tệp đã quét.
	numDetections int64         // Số phát hiện.
	source        string        // contract.ScanSource*.
	commandID     uuid.NullUUID // Lệnh Agent nói đã gây ra lần quét; chưa kiểm chủ.
}

// apply áp một lô của agent.scan: lần quét gần nhất và danh sách tệp cách ly trong
// một giao dịch, rồi tin gỡ Agent trong giao dịch riêng (applyUninstall). Sự kiện can
// thiệp trong lô bị bỏ qua: nó thuộc Event normalize.
//
// Trả nil khi đã ghi, không có gì để ghi, hoặc lô hỏng đã được đếm; trả lỗi khi
// PostgreSQL tạm thời không ghi được và nên thử lại.
func (s *scanRecords) apply(ctx context.Context, record *kgo.Record) error {
	batch, err := readScanBatch(record.Value)
	code := recordcontract.ErrorInvalidPayload
	if err == nil && string(record.Key) != batch.agentID.String() {
		code, err = recordcontract.ErrorInvalidKey, errors.New("key khác agent_id")
	}
	if err != nil {
		// Event normalize đưa chính lô này vào DLQ, nên ở đây chỉ đếm và bỏ.
		s.skip(ctx, record, code, err)
		return nil
	}
	skipped, scanErr := s.store(ctx, batch)
	rejected := permanentScanError(scanErr)
	if scanErr != nil && !rejected {
		return scanErr
	}
	if rejected && batch.touchesQuarantine() {
		// Giao dịch đã quay lui nên mục cách ly trong lô mất theo. Ghi dấu thiếu bằng câu riêng, trước khi đếm: câu này
		// hỏng tạm thời thì cả lô được thử lại, và số đo không được đếm hai lần.
		if err := markQuarantineIncomplete(ctx, s.db, batch.agentID, false); err != nil && !permanentScanError(err) {
			return err
		}
	}
	// Áp cả khi phần trên bị bỏ vì dữ liệu hỏng: bỏ tin gỡ thì Máy nằm offline mãi và SOC không biết (LLD 9.7 mục 5.2). Cũng
	// đứng trước mọi lần đếm, vì nó hỏng tạm thời thì cả lô được thử lại; phần quét và cách ly áp lại ra cùng kết quả.
	uninstallErr := s.applyUninstall(ctx, batch)
	if uninstallErr != nil && !errors.Is(uninstallErr, errNoInstallation) && !permanentScanError(uninstallErr) {
		return uninstallErr
	}
	if rejected && batch.touchesQuarantine() {
		s.quarantine.skip(quarantineSkipRejected)
	}
	// Hai phần hỏng cùng lúc thường vì một lý do, là bản cài không còn trong database sau khi khôi phục, nên lô chỉ bị đếm một lần.
	if cause := cmp.Or(scanErr, uninstallErr); cause != nil {
		s.skip(ctx, record, skipInvalid, withoutValues(cause))
	}
	for _, reason := range skipped {
		s.quarantine.skip(reason)
		s.skips.add(ctx, batch.agentID.String(), reason, "", record)
	}
	return nil
}

// withoutValues bỏ thông điệp của PostgreSQL khỏi một lỗi trước khi ghi log, chỉ giữ SQLSTATE: thông điệp có thể kèm giá trị
// Agent gửi. Lỗi không đến từ PostgreSQL trả nguyên.
func withoutValues(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return fmt.Errorf("PostgreSQL từ chối, SQLSTATE %s", pgErr.Code)
	}
	return err
}

// permanentScanError như permanentError, cộng 21000: hai dòng cùng khoá trong một câu ghi theo lô thì lần nào cũng hỏng.
// Bước kiểm mã tăng dần của bản kê đã chặn ca này; đây là chốt cuối để một chỗ sót không giữ cả partition (LLD 9.4 mục
// 5.3, ngoại lệ thứ bảy ở CODING_STANDARDS.md).
func permanentScanError(err error) bool {
	var pgErr *pgconn.PgError
	return permanentError(err) || errors.As(err, &pgErr) && pgErr.Code == permanentCardinality
}

// store ghi lần quét gần nhất và mọi bản ghi cách ly của lô theo đúng thứ tự, trong một giao dịch. Một nửa lô được ghi thì
// lần đọc lại sau khi dịch vụ chết vẫn ra đúng, nhưng dấu thiếu có thể lệch với các mục.
//
// Trả lý do của từng mục cách ly bị bỏ, để đếm sau khi đã commit. Lô không có gì để ghi thì không mở giao dịch. Lỗi là
// lỗi database, khi đó không gì được ghi.
func (s *scanRecords) store(ctx context.Context, batch scanBatch) (skipped []string, err error) {
	now := s.now()
	summary, found := newestScan(batch, now)
	if !found && !batch.touchesQuarantine() {
		return nil, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("mở giao dịch áp lô quét: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if found {
		if err := saveLastScan(ctx, tx, batch, summary); err != nil {
			return nil, err
		}
	}
	writer := &quarantineWriter{tx: tx, agentID: batch.agentID, receivedAt: batch.receivedAt, now: now}
	surplus := batch.inventoryParts() - maxInventoryParts
	if surplus > 0 {
		if err := writer.markIncomplete(ctx, false, slices.Repeat([]string{quarantineSkipInventory}, surplus)...); err != nil {
			return nil, err
		}
	}
	for i, record := range batch.records {
		if surplus > 0 && record.GetQuarantineInventory() != nil {
			surplus-- // Bỏ các phần đầu lô, giữ các phần cuối: bản kê mới nhất nằm ở đó.
			continue
		}
		if err := writer.apply(ctx, record, batch.firstSeq+int64(i)); err != nil {
			return nil, err
		}
	}
	if err := saveTrialFiles(ctx, tx, batch.agentID, batch.receivedAt, writer.quarantined); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit lô quét: %w", err)
	}
	return writer.skipped, nil
}

// saveLastScan cập nhật lần quét gần nhất của bản cài. Dòng đang có mà mới hơn thì giữ nguyên: bản trùng, bản muộn hay
// bản do DLQ phát lại không đổi gì. Trả lỗi database.
func saveLastScan(ctx context.Context, tx *sql.Tx, batch scanBatch, summary scanSummary) error {
	// Mã lệnh chỉ được giữ khi lệnh thuộc đúng bản cài đã gửi; nếu không trang
	// Máy sẽ dẫn sang lệnh của Máy khác.
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO agent_last_scan AS l
			(agent_id, received_at, record_seq, finished_at, num_files, num_detections, source, command_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7,
		        (SELECT command_id FROM agent_command WHERE command_id = $8 AND agent_id = $1))
		ON CONFLICT (agent_id) DO UPDATE
		SET received_at = EXCLUDED.received_at, record_seq = EXCLUDED.record_seq, finished_at = EXCLUDED.finished_at,
		    num_files = EXCLUDED.num_files, num_detections = EXCLUDED.num_detections,
		    source = EXCLUDED.source, command_id = EXCLUDED.command_id
		WHERE (l.received_at, l.record_seq) < (EXCLUDED.received_at, EXCLUDED.record_seq)`,
		batch.agentID, batch.receivedAt, summary.recordSeq, summary.finishedAt,
		summary.numFiles, summary.numDetections, summary.source, summary.commandID); err != nil {
		return fmt.Errorf("ghi lần quét gần nhất: %w", err)
	}
	return nil
}

// skip đếm và ghi log một lô bị bỏ, kèm toạ độ để tìm lại.
func (s *scanRecords) skip(ctx context.Context, record *kgo.Record, reason string, err error) {
	s.metrics.skipped.WithLabelValues(record.Topic, reason).Inc()
	s.log.WarnContext(ctx, "bỏ lô quét", "error_code", reason,
		"topic", record.Topic, "partition", record.Partition, "offset", record.Offset, "err", err)
}

// readScanBatch giải mã một bản tin của agent.scan. value là byte RawUplinkBatch.
//
// Nhận payload_version 1 (báo cáo quét, sự kiện) và 2 (bản kê cách ly); cả hai cùng khuôn ScanBatchV1. Trả lỗi khi lô
// không giải mã được, sai luồng, sai phiên bản hoặc thiếu định danh; đọc lại không khác.
func readScanBatch(value []byte) (scanBatch, error) {
	var envelope rawv1.RawUplinkBatch
	if err := proto.Unmarshal(value, &envelope); err != nil {
		return scanBatch{}, fmt.Errorf("giải mã envelope: %w", err)
	}
	batch := envelope.GetBatch()
	version := batch.GetPayloadVersion()
	if batch.GetStream() != uplink.Stream_STREAM_SCAN || version != uplinkcontract.ScanPayloadV1 && version != uplinkcontract.ScanPayloadV2 {
		return scanBatch{}, errors.New("không phải lô SCAN phiên bản 1 hoặc 2")
	}
	agentID, err := uuid.Parse(envelope.GetAgentId())
	if err != nil {
		return scanBatch{}, errors.New("agent_id sai dạng")
	}
	if envelope.GetFirstReceivedTimeUnixMs() <= 0 || batch.GetFirstSeq() < 1 {
		return scanBatch{}, errors.New("thiếu giờ nhận hoặc số bản ghi")
	}
	var items scanv1.ScanBatchV1
	if err := proto.Unmarshal(batch.GetPayload(), &items); err != nil {
		return scanBatch{}, fmt.Errorf("giải mã lô SCAN: %w", err)
	}
	return scanBatch{
		agentID: agentID, receivedAt: time.UnixMilli(envelope.GetFirstReceivedTimeUnixMs()).UTC(),
		firstSeq: batch.GetFirstSeq(), records: items.GetEvents(),
	}, nil
}

// touchesQuarantine báo lô có sự kiện cách ly hoặc bản kê, tức có thể đổi danh sách tệp cách ly.
func (b scanBatch) touchesQuarantine() bool {
	return slices.ContainsFunc(b.records, func(record *scanv1.ScanItemV1) bool {
		return record.GetQuarantineEvent() != nil || record.GetQuarantineInventory() != nil
	})
}

// maxInventoryParts là số phần bản kê được áp trong một lô (LLD 9.4 mục 5.4). Agent bình thường có một hoặc hai phần trong
// một lô, vì mỗi phần gần bằng cả lô. Mỗi phần quét lại một khoảng tới 10.000 dòng, nên một lô 256 phần nhỏ mất nhiều
// giây, và mọi Máy khác cùng partition phải chờ.
const maxInventoryParts = 16

// inventoryParts đếm các phần bản kê trong lô.
func (b scanBatch) inventoryParts() int {
	n := 0
	for _, record := range b.records {
		if record.GetQuarantineInventory() != nil {
			n++
		}
	}
	return n
}

// newestScan tìm báo cáo quét cuối cùng trong một lô. Các bản ghi trong lô có
// cùng giờ nhận và số tăng dần, nên báo cáo cuối luôn là báo cáo mới nhất.
//
// Tham số:
//   - batch: lô đã giải mã.
//   - now:   giờ Agent Management, để kẹp giờ quét xong khi đồng hồ PostgreSQL
//     (nơi ghi giờ nhận) chạy nhanh hơn.
//
// Trả found = false khi lô không có báo cáo quét.
func newestScan(batch scanBatch, now time.Time) (summary scanSummary, found bool) {
	for i, item := range slices.Backward(batch.records) {
		report := item.GetScanReport()
		if report == nil {
			continue
		}
		summary = scanSummary{
			recordSeq:  batch.firstSeq + int64(i),
			finishedAt: scanFinishedAt(item.GetEventTimeUnixMs(), batch.receivedAt, now),
			numFiles:   int64(report.GetNumFiles()), numDetections: int64(report.GetNumDetections()),
			source: scanSourceName(report.GetSource()),
		}
		if id, ok := parseCommandID(report.GetCommandId()); ok && summary.source == contract.ScanSourceCommand {
			summary.commandID = uuid.NullUUID{UUID: id, Valid: true}
		}
		return summary, true
	}
	return scanSummary{}, false
}

// scanFinishedAt trả giờ quét xong, hoặc giờ cách ly, để hiển thị: giờ Máy, không muộn hơn lúc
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
