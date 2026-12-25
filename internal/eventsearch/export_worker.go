package eventsearch

// Phần chạy nền của xuất tệp (LLD 9.9 mục 8.1): nhận một việc, đọc kho theo lô, ghi
// từng mảnh nén cùng vị trí đã đọc trong một giao dịch. Bản đang làm chết thì bản khác
// nhận lại và đọc tiếp từ vị trí đó, nên tệp đủ và không lặp dòng.

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"

	contract "github.com/duongbui234/edr-server-go/internal/contract/eventsearchcontract"
	"github.com/duongbui234/edr-server-go/internal/eventread"
	"github.com/duongbui234/edr-server-go/internal/platform/sheet"
)

const (
	// exportClaim là thời gian một bản giữ việc; mỗi lô ghi xong gia hạn lại.
	exportClaim = 2 * time.Minute
	// exportBatch là số sự kiện mỗi lô. Khoảng 1,3 KB mỗi sự kiện nên phản hồi nằm dưới
	// trần 4 MiB; lô to hơn trần thì eventread tự giảm nửa.
	exportBatch = 1_000
	// maxTakeovers: nhận lại một việc từ bản đã chết quá số lần này thì bỏ, để một việc
	// làm sập worker không được nhận mãi.
	maxTakeovers = 3
	// exportIdle là nhịp hỏi việc khi không có việc hoặc việc đang phải chờ.
	exportIdle = 2 * time.Second
	// exportLotTimeout là hạn của một lô: lấy phạm vi chặn, đọc kho và ghi PostgreSQL.
	exportLotTimeout = 45 * time.Second
	// exportRelease là hạn dài nhất của lần trả việc khi tiến trình đang dừng.
	exportRelease = 5 * time.Second
	// exportPurgeEvery là nhịp dọn việc và tệp đã quá hạn (mục 8.4).
	exportPurgeEvery = 10 * time.Minute
)

// errExportStorageFull: ghi lô này thì tổng tệp quá trần.
var errExportStorageFull = errors.New("kho tệp xuất đã đầy")

// ExportOptions là phần cấu hình của một worker xuất tệp.
type ExportOptions struct {
	// Holds lấy phạm vi đang bị chặn từ Agent Management. Gọi trước mỗi lô; lỗi thì
	// việc chờ, không đọc kho thiếu kiểm tra.
	Holds func(context.Context) (eventread.Holds, error)
	// MaxRows là số sự kiện nhiều nhất của một tệp; 0 là contract.MaxExportRows.
	MaxRows int
	// Batch là số sự kiện mỗi lô; 0 là exportBatch.
	Batch int
	// PurgeEvery là nhịp dọn việc quá hạn; 0 là exportPurgeEvery.
	PurgeEvery time.Duration
	// ReleaseTimeout là hạn của lần trả việc khi dừng; 0 là exportRelease. Run đặt nó
	// theo EDR_SHUTDOWN_TIMEOUT, để một PostgreSQL chậm không kéo việc dừng quá ngân sách.
	ReleaseTimeout time.Duration
	// Clock là đồng hồ của hạn 30 phút một việc và hạn mỗi lượt đọc kho; nil là time.Now.
	Clock func() time.Time
	// Log nhận lỗi của worker; nil là bỏ.
	Log *slog.Logger
}

// Exporter chạy các việc xuất của một Server, mỗi lúc một việc.
type Exporter struct {
	server *Server       // Cho database, kho, đồng hồ, cấu hình giữ tệp và số đo.
	opts   ExportOptions // Đã điền mặc định ở NewExporter.
}

// NewExporter dựng worker trên database và kho của s. s phải có PostgreSQL.
func (s *Server) NewExporter(opts ExportOptions) *Exporter {
	if opts.MaxRows <= 0 || opts.MaxRows > contract.MaxExportRows {
		opts.MaxRows = contract.MaxExportRows
	}
	if opts.Batch <= 0 {
		opts.Batch = exportBatch
	}
	if opts.PurgeEvery <= 0 {
		opts.PurgeEvery = exportPurgeEvery
	}
	if opts.ReleaseTimeout <= 0 {
		opts.ReleaseTimeout = exportRelease
	}
	if opts.Clock == nil {
		opts.Clock = time.Now
	}
	if opts.Log == nil {
		opts.Log = slog.New(slog.DiscardHandler)
	}
	return &Exporter{server: s, opts: opts}
}

// Run làm lần lượt các việc tới khi ctx bị huỷ. Việc quá hạn được dọn ở goroutine
// riêng, vì một việc có thể chạy tới 30 phút; Run chờ goroutine đó xong mới trả về. Lỗi
// được ghi log; việc còn nguyên trong PostgreSQL nên lượt sau làm tiếp.
func (e *Exporter) Run(ctx context.Context) {
	var purger sync.WaitGroup
	defer purger.Wait()
	purger.Go(func() { e.purgeLoop(ctx) })
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		worked, err := e.RunOne(ctx)
		if err != nil && ctx.Err() == nil {
			e.opts.Log.ErrorContext(ctx, "chạy việc xuất tệp", "err", err)
		}
		next := exportIdle
		if worked && err == nil {
			next = 0 // Còn việc trong hàng thì làm ngay.
		}
		timer.Reset(next)
	}
}

// purgeLoop dọn ngay rồi dọn lại mỗi PurgeEvery tới khi ctx bị huỷ. Lỗi chỉ ghi log:
// lượt sau dọn tiếp.
func (e *Exporter) purgeLoop(ctx context.Context) {
	ticker := time.NewTicker(e.opts.PurgeEvery)
	defer ticker.Stop()
	for {
		if _, err := e.Purge(ctx); err != nil && ctx.Err() == nil {
			e.opts.Log.ErrorContext(ctx, "dọn tệp xuất quá hạn", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Purge xoá các việc đã quá hạn cùng tệp của chúng (xoá việc là xoá mảnh). Việc chưa
// kết thúc không có hạn nên không bị đụng. Trả số việc đã xoá.
func (e *Exporter) Purge(ctx context.Context) (int64, error) {
	res, err := e.server.db.ExecContext(ctx, `DELETE FROM export_job WHERE expires_at < clock_timestamp()`)
	if err != nil {
		return 0, fmt.Errorf("xoá việc xuất quá hạn: %w", err)
	}
	return res.RowsAffected()
}

// exportTask là một việc đã nhận, cùng vị trí đã làm tới.
type exportTask struct {
	id, claim    uuid.UUID        // Việc đang làm và thẻ của lần nhận này; mọi lệnh ghi kèm thẻ.
	scope        eventread.Scope  // Phạm vi nhóm chốt lúc tạo.
	query        string           // Câu pipe.
	filter       eventread.Filter // Khoảng giờ đã chốt và loại giờ.
	format       string           // csv hoặc jsonl.
	rows         int64            // Số sự kiện đã ghi vào tệp.
	chunks       int              // Số mảnh đã ghi; mảnh sau mang số kế tiếp.
	after        eventread.Cursor // Đã đọc xong tới khoá này; rỗng là chưa đọc.
	takeovers    int              // Số lần nhận lại từ một bản đã chết.
	ingestBefore time.Time        // Chỉ lấy dòng ghi kho trước mốc này.
	held         *eventread.Holds // Phạm vi bị chặn đã dùng cho phần tệp đã ghi; nil khi chưa ghi gì.
	deadline     time.Time        // Quá giờ này thì hỏng EXPORT_TIMEOUT; theo đồng hồ tiến trình.
	unreadable   error            // Cột đã lưu không đọc lại được; work đánh hỏng việc. nil là đọc được.
}

// claim nhận việc cũ nhất chưa ai giữ, hoặc việc mà bản giữ nó đã quá hạn. Trả nil khi
// không có việc nào.
func (e *Exporter) claim(ctx context.Context) (*exportTask, error) {
	task := &exportTask{claim: uuid.New()}
	var groups, held []byte
	var basis string
	var resumeTime sql.NullTime
	var resumeEvent sql.NullString
	var elapsed float64 // Số giây kể từ lần nhận đầu, do PostgreSQL tính trên đồng hồ của nó.
	err := e.server.db.QueryRowContext(ctx, `
		UPDATE export_job SET state = 'running', claim_id = $1, claimed_until = clock_timestamp() + make_interval(secs => $2),
			takeovers = takeovers + (claim_id IS NOT NULL)::int,
			started_at = coalesce(started_at, clock_timestamp())
		WHERE job_id = (
			SELECT job_id FROM export_job
			WHERE state IN ('queued', 'running') AND (claimed_until IS NULL OR claimed_until < clock_timestamp())
			ORDER BY created_at, job_id LIMIT 1 FOR UPDATE SKIP LOCKED)
		RETURNING job_id, all_groups, to_json(group_ids), query, time_basis, range_from, range_to, format,
			row_count, chunk_count, resume_time, resume_event, holds, takeovers, ingest_before,
			extract(epoch FROM clock_timestamp() - started_at)::float8`,
		task.claim, exportClaim.Seconds()).Scan(&task.id, &task.scope.All, &groups, &task.query, &basis,
		&task.filter.From, &task.filter.To, &task.format, &task.rows, &task.chunks, &resumeTime, &resumeEvent,
		&held, &task.takeovers, &task.ingestBefore, &elapsed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("nhận việc xuất: %w", err)
	}
	// Cột đã lưu không đọc lại được thì lần nhận nào cũng vậy: vẫn nhận việc, để work đánh
	// hỏng nó. Trả lỗi ở đây thì việc bị nhận lại mãi mà không chạm trần nào.
	if err := json.Unmarshal(groups, &task.scope.Groups); err != nil {
		task.unreadable = fmt.Errorf("đọc phạm vi nhóm: %w", err)
	}
	if held != nil {
		task.held = new(eventread.Holds)
		if err := json.Unmarshal(held, task.held); err != nil {
			task.unreadable = fmt.Errorf("đọc phạm vi chặn: %w", err)
		}
	}
	task.deadline = e.opts.Clock().Add(contract.ExportTimeLimit - time.Duration(elapsed*float64(time.Second)))
	if basis == "received" {
		task.filter.Basis = eventread.Received
	}
	if resumeTime.Valid {
		task.after = eventread.Cursor{Time: resumeTime.Time.UTC(), EventID: resumeEvent.String}
	}
	return task, nil
}

// RunOne nhận một việc và làm tới khi nó kết thúc, phải chờ, hoặc ctx bị huỷ. Trả true
// khi việc đã kết thúc (xong hoặc hỏng); false khi không có việc, việc phải chờ kho hay
// Agent Management, hoặc bản khác đã nhận nó. Lỗi hạ tầng được trả kèm để Run ghi log.
func (e *Exporter) RunOne(ctx context.Context) (bool, error) {
	task, err := e.claim(ctx)
	if err != nil || task == nil {
		return false, err
	}
	finished, err := e.work(ctx, task)
	switch {
	case finished:
		return true, err
	case err != nil && ctx.Err() == nil:
		return e.postpone(ctx, task, err)
	default:
		return false, errors.Join(err, e.release(ctx, task))
	}
}

// release trả việc để bản khác (hoặc lượt sau) làm ngay, không phải chờ hết hạn giữ và
// không bị tính là bản giữ nó chết. Dùng ctx riêng vì ctx có thể vừa bị huỷ.
func (e *Exporter) release(ctx context.Context, task *exportTask) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), e.opts.ReleaseTimeout)
	defer cancel()
	if _, err := e.server.db.ExecContext(ctx, `UPDATE export_job SET claim_id = NULL, claimed_until = NULL
		WHERE job_id = $1 AND claim_id = $2 AND state = 'running'`, task.id, task.claim); err != nil {
		return fmt.Errorf("trả việc xuất %s: %w", task.id, err)
	}
	return nil
}

// postpone hoãn việc sau một lỗi hạ tầng cause: lần thứ n liên tiếp chờ 2^(n-1) giây,
// nhiều nhất 30. Việc không còn thẻ mà có claimed_until là đang chờ tới giờ đó. Quá
// MaxExportFailures lần thì việc hỏng EXPORT_UNAVAILABLE. Trả finished và cause, kèm lỗi
// ghi nếu có.
func (e *Exporter) postpone(ctx context.Context, task *exportTask, cause error) (bool, error) {
	res, err := e.server.db.ExecContext(ctx, `UPDATE export_job SET failures = failures + 1, claim_id = NULL,
			claimed_until = clock_timestamp() + make_interval(secs => least(power(2, least(failures, 5)), 30))
		WHERE job_id = $1 AND claim_id = $2 AND state = 'running' AND failures < $3`,
		task.id, task.claim, contract.MaxExportFailures)
	if err != nil {
		return false, errors.Join(cause, fmt.Errorf("hoãn việc xuất %s: %w", task.id, err))
	}
	if n, err := res.RowsAffected(); err != nil || n == 1 {
		return false, errors.Join(cause, err)
	}
	// Đã lỗi đủ số lần, hoặc bản này đã mất việc: fail tự phân biệt qua thẻ.
	finished, err := e.fail(ctx, task, contract.ExportUnavailableReason)
	return finished, errors.Join(cause, err)
}

// work đọc và ghi từng lô của task. Trả true khi việc đã ở trạng thái cuối.
func (e *Exporter) work(ctx context.Context, task *exportTask) (bool, error) {
	if task.takeovers > maxTakeovers {
		return e.fail(ctx, task, contract.ExportUnavailableReason)
	}
	if task.unreadable != nil {
		e.opts.Log.ErrorContext(ctx, "việc xuất đã lưu không đọc lại được", "job_id", task.id, "err", task.unreadable)
		return e.fail(ctx, task, contract.ExportFailedReason)
	}
	if !e.opts.Clock().Before(task.deadline) {
		return e.fail(ctx, task, contract.ExportTimeoutReason)
	}
	_, where, err := compileSearch(task.query)
	if err != nil { // Câu đã kiểm lúc tạo; không dịch được nữa là lỗi vĩnh viễn.
		return e.fail(ctx, task, contract.ExportFailedReason)
	}
	// Chỉ đọc khi mọi INSERT bắt đầu trước lúc tạo việc đã xong (mục 8.1).
	horizon, err := e.server.store.Horizon(ctx)
	if err != nil {
		return false, fmt.Errorf("việc %s: %w", task.id, err)
	}
	if horizon.Safe.Before(task.ingestBefore) {
		return false, nil
	}
	for ctx.Err() == nil {
		if !e.opts.Clock().Before(task.deadline) {
			return e.fail(ctx, task, contract.ExportTimeoutReason)
		}
		finished, lost, err := e.lot(ctx, task, eventread.SearchParams{
			Filter: task.filter, Where: where, Limit: max(e.opts.Batch-1, 1), Batch: e.opts.Batch,
			WithRaw: true, IngestBefore: task.ingestBefore,
		})
		if err != nil || finished || lost {
			return finished, err
		}
	}
	return false, nil
}

// lot làm một lô: lấy phạm vi chặn, đọc một trang từ vị trí của task, ghi mảnh và vị
// trí mới. finished là việc đã tới trạng thái cuối; lost là bản này không còn giữ việc.
func (e *Exporter) lot(ctx context.Context, task *exportTask, params eventread.SearchParams) (finished, lost bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, exportLotTimeout)
	defer cancel()
	holds, err := e.opts.Holds(ctx)
	if err != nil {
		return false, false, fmt.Errorf("việc %s: lấy phạm vi bị chặn: %w", task.id, err)
	}
	// Phạm vi chặn đổi giữa lúc xuất: phần đã ghi có thể chứa dữ liệu vừa bị chặn, hoặc
	// thiếu dữ liệu vừa được gỡ. Bỏ hết và đọc lại từ đầu (mục 8.4).
	if task.held != nil && !task.held.Equal(holds) {
		lost, err = e.restart(ctx, task)
		return false, lost, err
	}
	now := e.server.now().UTC()
	view, err := eventread.Open(e.server.store, holds, task.scope, now)
	if err != nil {
		return false, false, fmt.Errorf("việc %s: %w", task.id, err)
	}
	start := e.opts.Clock() // Hai mốc và đồng hồ của lượt đọc cùng một nguồn, như lượt tìm.
	params.After, params.NoNewSlice, params.Cancel = task.after, start.Add(searchNoNewSlice), start.Add(searchCancel)
	params.Clock = e.opts.Clock
	read := time.Now() // Đo thời gian thật cho số đo, không phải hạn.
	page, err := view.Search(ctx, params)
	e.server.metrics.observe(queryExport, read)
	if err != nil {
		if eventread.Broken(err) {
			e.opts.Log.ErrorContext(ctx, "kho từ chối câu của việc xuất", "job_id", task.id, "err", err)
			finished, err = e.fail(ctx, task, contract.ExportFailedReason)
			return finished, false, err
		}
		return false, false, fmt.Errorf("việc %s: đọc kho: %w", task.id, err)
	}
	if task.rows+int64(len(page.Events)) > int64(e.opts.MaxRows) {
		finished, err = e.fail(ctx, task, contract.ExportTooLargeReason) // Không cắt bớt (Đ4).
		return finished, false, err
	}
	first := task.chunks == 0
	body, err := encodeEvents(task.format, first, page.Events)
	if err != nil {
		e.opts.Log.ErrorContext(ctx, "sự kiện của việc xuất hỏng", "job_id", task.id, "err", err)
		finished, err = e.fail(ctx, task, contract.ExportFailedReason)
		return finished, false, err
	}
	chunks, err := compressChunks(body)
	if err != nil {
		return false, false, fmt.Errorf("việc %s: nén mảnh: %w", task.id, err)
	}
	done := page.Next.Time.IsZero()
	written, err := e.commit(ctx, task, chunks, len(page.Events), page.Next, holds, done)
	if errors.Is(err, errExportStorageFull) {
		finished, err = e.fail(ctx, task, contract.ExportStorageFullReason)
		return finished, false, err
	}
	if err != nil || !written {
		return false, err == nil, err
	}
	task.rows += int64(len(page.Events))
	task.chunks += len(chunks)
	task.after, task.held = page.Next, &holds
	return done, false, nil
}

// restart xoá phần tệp đã ghi và đưa việc về đầu khoảng giờ, vẫn do bản này giữ. Hạn 30
// phút không đặt lại, nên phạm vi chặn đổi liên tục cũng không giữ việc mãi. Trả lost
// true khi bản này không còn giữ việc.
func (e *Exporter) restart(ctx context.Context, task *exportTask) (lost bool, err error) {
	wrap := func(err error) error { return fmt.Errorf("việc %s: đọc lại từ đầu: %w", task.id, err) }
	tx, err := e.server.db.BeginTx(ctx, nil)
	if err != nil {
		return false, wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE export_job SET claimed_until = clock_timestamp() + make_interval(secs => $3),
			row_count = 0, byte_count = 0, chunk_count = 0, resume_time = NULL, resume_event = NULL, holds = NULL
		WHERE job_id = $1 AND claim_id = $2 AND state = 'running'`, task.id, task.claim, exportClaim.Seconds())
	if err != nil {
		return false, wrap(err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return err == nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM export_chunk WHERE job_id = $1`, task.id); err != nil {
		return false, wrap(err)
	}
	if err := tx.Commit(); err != nil {
		return false, wrap(err)
	}
	task.rows, task.chunks, task.after, task.held = 0, 0, eventread.Cursor{}, nil
	e.opts.Log.InfoContext(ctx, "phạm vi bị chặn đổi, việc xuất đọc lại từ đầu", "job_id", task.id)
	return false, nil
}

// commit ghi các mảnh của một lô cùng vị trí mới trong một giao dịch, mở đầu bằng việc
// gia hạn giữ. Trả written false khi bản này không còn giữ việc (quá hạn và bản khác đã
// nhận, hoặc việc bị huỷ): không ghi gì, để không đè lên bản đang làm. Trả
// errExportStorageFull khi các mảnh này làm tổng tệp quá trần.
func (e *Exporter) commit(ctx context.Context, task *exportTask, chunks [][]byte, rows int, next eventread.Cursor, holds eventread.Holds, done bool) (written bool, err error) {
	wrap := func(err error) error { return fmt.Errorf("việc %s: ghi lô: %w", task.id, err) }
	tx, err := e.server.db.BeginTx(ctx, nil)
	if err != nil {
		return false, wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	held, err := json.Marshal(holds)
	if err != nil {
		return false, wrap(err)
	}
	var bytesWritten int
	for _, chunk := range chunks {
		bytesWritten += len(chunk)
	}
	var resumeTime, resumeEvent any
	if !done {
		resumeTime, resumeEvent = next.Time, next.EventID
	}
	// Trần dung lượng kiểm cả lúc ghi, vì lúc nhận việc chưa biết tệp to bao nhiêu.
	used, err := lockExportStorage(ctx, tx)
	if err != nil {
		return false, wrap(err)
	}
	if bytesWritten > 0 && used+int64(bytesWritten) > e.server.exports.MaxBytes {
		return false, errExportStorageFull
	}
	// Gia hạn trước: khoá dòng việc tới hết giao dịch, nên bản khác không nhận được giữa
	// lúc ghi.
	res, err := tx.ExecContext(ctx, `UPDATE export_job SET
			claimed_until = clock_timestamp() + make_interval(secs => $3),
			row_count = row_count + $4, byte_count = byte_count + $5, chunk_count = chunk_count + $6,
			resume_time = $7, resume_event = $8, holds = $9, failures = 0
		WHERE job_id = $1 AND claim_id = $2 AND state = 'running'`,
		task.id, task.claim, exportClaim.Seconds(), rows, bytesWritten, len(chunks), resumeTime, resumeEvent, string(held))
	if err != nil {
		return false, wrap(err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return false, err
	}
	for i, chunk := range chunks {
		if _, err := tx.ExecContext(ctx, `INSERT INTO export_chunk (job_id, seq, data) VALUES ($1, $2, $3)`,
			task.id, task.chunks+i+1, chunk); err != nil {
			return false, wrap(err)
		}
	}
	if done {
		if _, err := tx.ExecContext(ctx, `UPDATE export_job SET state = 'done', finished_at = clock_timestamp(),
				expires_at = clock_timestamp() + make_interval(secs => $2), claim_id = NULL, claimed_until = NULL
			WHERE job_id = $1`, task.id, e.server.exports.TTL.Seconds()); err != nil {
			return false, wrap(err)
		}
	}
	if err := tx.Commit(); err != nil {
		return false, wrap(err)
	}
	return true, nil
}

// fail đổi việc thành failed với reason và xoá phần tệp đã ghi. Trả finished false khi
// không ghi được, hoặc bản này không còn giữ việc.
func (e *Exporter) fail(ctx context.Context, task *exportTask, reason string) (finished bool, err error) {
	wrap := func(err error) (bool, error) {
		return false, fmt.Errorf("việc %s: ghi trạng thái hỏng: %w", task.id, err)
	}
	tx, err := e.server.db.BeginTx(ctx, nil)
	if err != nil {
		return wrap(err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE export_job SET state = 'failed', reason = $3, finished_at = clock_timestamp(),
			expires_at = clock_timestamp() + make_interval(secs => $4), claim_id = NULL, claimed_until = NULL,
			chunk_count = 0, byte_count = 0, resume_time = NULL, resume_event = NULL
		WHERE job_id = $1 AND claim_id = $2 AND state = 'running'`, task.id, task.claim, reason, e.server.exports.TTL.Seconds())
	if err != nil {
		return wrap(err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM export_chunk WHERE job_id = $1`, task.id); err != nil {
		return wrap(err)
	}
	if err := tx.Commit(); err != nil {
		return wrap(err)
	}
	return true, nil
}

// exportTime là khuôn giờ trong tệp CSV: UTC, luôn đủ ba chữ số mili giây, để sắp xếp
// theo chữ trong bảng tính cũng đúng thứ tự thời gian.
const exportTime = "2006-01-02T15:04:05.000Z07:00"

// exportCSVColumns là dòng tiêu đề của tệp CSV (LLD 9.9 mục 8.3).
var exportCSVColumns = []string{"time", "received_at", "hostname", "agent_id", "class_uid", "activity_id", "status_id",
	"severity_id", "user_name", "src_ip", "dst_ip", "process_name", "process_path", "process_cmd_line", "file_path", "event_id"}

// exportFields là phần JSON OCSF mà tệp CSV lấy thành cột. Cùng đường dẫn với các cột
// mà câu truy vấn lọc (deploy/clickhouse/migrations).
type exportFields struct {
	ActivityID json.Number `json:"activity_id"` // Cột activity_id.
	SeverityID json.Number `json:"severity_id"` // Cột severity_id.
	// Các khối dưới đây lấy cột user_name, src_ip, dst_ip, process_name, process_cmd_line,
	// process_path và file_path; trường vắng thì ô rỗng.
	User struct {
		Name string `json:"name"`
	} `json:"user"`
	Source struct {
		IP string `json:"ip"`
	} `json:"src_endpoint"`
	Destination struct {
		IP string `json:"ip"`
	} `json:"dst_endpoint"`
	Process struct {
		Name    string `json:"name"`
		CmdLine string `json:"cmd_line"`
		File    struct {
			Path string `json:"path"`
		} `json:"file"`
	} `json:"process"`
	File struct {
		Path string `json:"path"`
	} `json:"file"`
}

// encodeEvents viết events thành một đoạn của tệp. first là đoạn đầu: CSV mở đầu bằng
// BOM và dòng tiêu đề. JSON OCSF được lọc trường nội bộ như trang chi tiết; trả lỗi khi
// một sự kiện có JSON hỏng.
func encodeEvents(format string, first bool, events []eventread.Event) ([]byte, error) {
	var out bytes.Buffer
	var rows *csv.Writer
	if format == contract.ExportCSV {
		rows = csv.NewWriter(&out)
		rows.UseCRLF = true // RFC 4180.
		if first {
			out.WriteString("\ufeff") // BOM để Excel đọc UTF-8.
			_ = rows.Write(exportCSVColumns)
		}
	}
	for _, event := range events {
		public, err := projectOCSF(event.Raw)
		if err != nil {
			return nil, fmt.Errorf("sự kiện %s: %w", event.ID, err)
		}
		if rows == nil {
			out.Write(public)
			out.WriteByte('\n')
			continue
		}
		var fields exportFields
		// Sai kiểu ở một trường thì trường đó để trống, như cột của kho cho NULL.
		if err := json.Unmarshal(public, &fields); err != nil {
			var mistyped *json.UnmarshalTypeError
			if !errors.As(err, &mistyped) {
				return nil, fmt.Errorf("sự kiện %s: %w", event.ID, err)
			}
		}
		cells := []string{
			event.Time.Format(exportTime), event.ReceivedAt.Format(exportTime), event.Hostname, event.AgentID,
			strconv.FormatUint(uint64(event.ClassUID), 10), fields.ActivityID.String(),
			strconv.FormatUint(uint64(event.StatusID), 10), fields.SeverityID.String(), fields.User.Name,
			fields.Source.IP, fields.Destination.IP, fields.Process.Name, fields.Process.File.Path,
			fields.Process.CmdLine, fields.File.Path, event.ID,
		}
		for i, cell := range cells {
			cells[i] = sheet.Safe(cell) // Ô lấy từ máy trạm, không để bảng tính chạy như công thức.
		}
		_ = rows.Write(cells)
	}
	if rows != nil {
		rows.Flush()
		if err := rows.Error(); err != nil {
			return nil, err
		}
	}
	return out.Bytes(), nil
}

// compressChunks nén data thành một hay nhiều đoạn gzip độc lập, mỗi đoạn không quá
// MaxExportChunk. Nối các đoạn giải nén theo thứ tự thì ra lại data. data rỗng trả rỗng.
func compressChunks(data []byte) ([][]byte, error) {
	if len(data) == 0 {
		return nil, nil
	}
	var out bytes.Buffer
	writer := gzip.NewWriter(&out)
	if _, err := writer.Write(data); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if out.Len() <= contract.MaxExportChunk {
		return [][]byte{out.Bytes()}, nil
	}
	half := len(data) / 2
	first, err := compressChunks(data[:half])
	if err != nil {
		return nil, err
	}
	second, err := compressChunks(data[half:])
	if err != nil {
		return nil, err
	}
	return append(first, second...), nil
}
