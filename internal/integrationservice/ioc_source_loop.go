package integrationservice

// Vòng kéo nguồn IoC (LLD 06.22 mục 38.2, 39): 5 giây một lần nhận nguồn đến hạn, đọc server TAXII, ghi bản chép,
// giao cả danh sách cho Detection engine rồi mới dời mốc. Một vòng khác giao lại mọi bản chép lúc khởi động và mỗi
// ngày, để Detection engine khôi phục về bản cũ có lại IoC.
//
// Thứ tự "bản chép → giao → mốc" là chỗ giữ cho không IoC nào bị bỏ sót: chết ở bất kỳ bước nào thì mốc còn nguyên,
// lượt sau đọc lại đúng phần đó và áp lại không đổi gì.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	devv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/detectionengine/v1"
	detection "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/outbound"
	"github.com/duongbui234/edr-server-go/internal/integrationservice/taxii"
	"github.com/duongbui234/edr-server-go/internal/iocread"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const (
	iocTick           = 5 * time.Second // Nhịp tìm nguồn đến hạn.
	iocPullWorkers    = 2               // Số lượt kéo chạy cùng lúc; mỗi lượt giữ tới trăm nghìn đối tượng trong bộ nhớ.
	iocRedeliverEvery = 24 * time.Hour  // Nhịp giao lại mọi bản chép.
	iocRedeliverRetry = 5 * time.Minute // Lần giao lại có nguồn hỏng vì lỗi tạm thời thì làm lại sau từng này.
	iocReportEvery    = 60 * time.Second
	// iocApplyDeadline là hạn của lời gọi ApplySourceIocList.
	iocApplyDeadline = 60 * time.Second
	// iocDeliveryLimit là hạn của cả giao dịch giao: đọc bản chép, lời gọi và ghi kết quả.
	iocDeliveryLimit = 100 * time.Second
	// iocCleanupDeadline là hạn của lần ghi sau khi lượt đã xong hay bị huỷ: nhả việc, ghi lỗi.
	iocCleanupDeadline = 3 * time.Second
	iocStopTimeout     = 10 * time.Second // Ngân sách dừng khi bên gọi không đặt.
	// maxMirrorValues là số giá trị nhiều nhất bản chép giữ cho một nguồn (mục 37.4): bằng số giá trị một lần giao.
	maxMirrorValues = detection.MaxSourceDelivery
	// iocMarkOverlap: kéo phần mới lùi lại từng này để bắt đối tượng server ghi trễ (Đ43).
	iocMarkOverlap = 5 * time.Minute
)

// SourceListReceiver là phần của Detection engine mà Integration Service gọi cho danh sách của nguồn: giao danh sách
// và gỡ nó khi nguồn bị xoá. Client gRPC sinh sẵn thoả nó.
type SourceListReceiver interface {
	ApplySourceIocList(ctx context.Context, opts ...grpc.CallOption) (grpc.ClientStreamingClient[devv1.ApplySourceIocListRequest, devv1.ApplySourceIocListResponse], error)
	// DeleteSourceIocList gỡ danh sách của một nguồn đã xoá; gọi lại không đổi gì (ioc_source_delete.go).
	DeleteSourceIocList(ctx context.Context, in *devv1.DeleteSourceIocListRequest, opts ...grpc.CallOption) (*devv1.DeleteSourceIocListResponse, error)
}

// IocLoopOptions là những thứ vòng kéo cần ngoài kho.
type IocLoopOptions struct {
	Log          *slog.Logger       // Log của tiến trình.
	SecretKeyDir string             // Thư mục khoá, để mở mật khẩu và token của nguồn.
	Policy       outbound.Policy    // Địa chỉ nào được nối ra ngoài; chung với SIEM và email.
	Resolver     *net.Resolver      // Phân giải tên đích; nil là của hệ thống.
	Detection    SourceListReceiver // nil: chưa khai địa chỉ Detection engine, mọi lượt báo DETECTION_UNAVAILABLE.
	Location     *time.Location     // Múi giờ của lượt kéo toàn bộ 01:00.
	Now          func() time.Time   // Đồng hồ của tiến trình.
	Metrics      *IocMetrics        // Số đo edr_ioc_source_*; nil: không đăng ký.
	Tick         time.Duration      // Nhịp tìm nguồn đến hạn; 0 là 5 giây.
	// RemoveEvery là nhịp gọi lại cho nguồn đã xoá chưa gỡ được danh sách; 0 là 60 giây (mục 39.6). Test đặt nhỏ.
	RemoveEvery time.Duration
	// MaxMirrorValues là số giá trị nhiều nhất bản chép giữ cho một nguồn; 0 là 100.000 (mục 37.4). Test đặt nhỏ.
	MaxMirrorValues int
	// MaxReadObjects là số đối tượng nhiều nhất một lượt đọc giữ, mới nhất; 0 là trần của client (100.000). Test đặt nhỏ.
	MaxReadObjects int
	// StopTimeout là ngân sách của việc dừng, lấy từ EDR_SHUTDOWN_TIMEOUT: lượt đang ghi kết quả được thêm một nửa,
	// việc nhả nguồn một phần tư. 0 là 10 giây. Thiếu nó thì một PostgreSQL treo giữ tiến trình quá hạn dừng.
	StopTimeout time.Duration
}

// IocLoop kéo các nguồn IoC đang bật. Chạy được nhiều bản cùng lúc: claim_id cho một nguồn đúng một bản.
type IocLoop struct {
	store     *Store
	log       *slog.Logger
	keyDir    string
	taxii     *taxii.Client
	detection SourceListReceiver
	location  *time.Location
	now       func() time.Time
	metrics   *IocMetrics
	tick      time.Duration
	maxValues int           // Trần giá trị của bản chép.
	stop      time.Duration // Ngân sách dừng.
	remove    time.Duration // Nhịp gọi lại của vòng xoá.
}

// NewIocLoop dựng vòng kéo trên store.
func NewIocLoop(store *Store, options IocLoopOptions) *IocLoop {
	dialer := outbound.NewDialer(options.Policy)
	dialer.Resolver = options.Resolver
	tick := options.Tick
	if tick == 0 {
		tick = iocTick
	}
	metrics := options.Metrics
	if metrics == nil {
		metrics = NewIocMetrics(nil)
	}
	maxValues := options.MaxMirrorValues
	if maxValues == 0 {
		maxValues = maxMirrorValues
	}
	stop := options.StopTimeout
	if stop == 0 {
		stop = iocStopTimeout
	}
	remove := options.RemoveEvery
	if remove == 0 {
		remove = iocRemoveEvery
	}
	return &IocLoop{
		store: store, log: options.Log, keyDir: options.SecretKeyDir,
		taxii:     taxii.NewClient(dialer, taxii.Limits{Objects: options.MaxReadObjects}), // 0 là trần mặc định của mục 37.4.
		detection: options.Detection, location: options.Location, now: options.Now, metrics: metrics, tick: tick,
		maxValues: maxValues, stop: stop, remove: remove,
	}
}

// Run chạy vòng kéo, vòng giao lại, vòng xoá lại, vòng theo dõi và việc cập nhật số đo tới khi ctx bị huỷ, và trả về
// khi mọi lượt đang chạy đã nhả việc. Lượt đang chạy lúc dừng bị cắt, không tính là hỏng.
func (l *IocLoop) Run(ctx context.Context) {
	var workers sync.WaitGroup
	defer workers.Wait()
	workers.Go(func() { l.redeliverLoop(ctx) })
	workers.Go(func() { l.every(ctx, iocReportEvery, "đọc số liệu nguồn IoC", l.Report) })
	workers.Go(func() { l.every(ctx, iocWatchEvery, "theo dõi nguồn IoC", l.Watch) })
	// Nguồn đã xoá mà Detection engine chưa trả lời (mục 39.6). Lượt gọi lại cho mọi nguồn đã xoá nằm ở redeliverLoop.
	workers.Go(func() {
		l.every(ctx, l.remove, "gỡ danh sách của nguồn đã xoá", func(ctx context.Context) error {
			return l.RemoveDeleted(ctx, false) // Chỉ nguồn chưa xác nhận.
		})
	})

	slots := make(chan struct{}, iocPullWorkers)
	ticker := time.NewTicker(l.tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		l.startDue(ctx, &workers, slots)
	}
}

// startDue nhận và khởi chạy các nguồn đến hạn cho tới khi hết chỗ hoặc hết việc.
func (l *IocLoop) startDue(ctx context.Context, workers *sync.WaitGroup, slots chan struct{}) {
	for {
		select {
		case slots <- struct{}{}:
		default:
			return // Đủ lượt đang chạy.
		}
		job, ok, err := l.store.claimIocSource(ctx)
		if err != nil || !ok {
			<-slots
			if err != nil && ctx.Err() == nil {
				l.log.WarnContext(ctx, "không nhận được việc kéo nguồn IoC", "err", err)
			}
			return
		}
		workers.Go(func() {
			defer func() { <-slots }()
			l.pull(ctx, job)
		})
	}
}

// every gọi do ngay rồi mỗi period tới khi ctx bị huỷ; lỗi chỉ ghi log, lần sau làm lại.
func (l *IocLoop) every(ctx context.Context, period time.Duration, what string, do func(context.Context) error) {
	ticker := time.NewTicker(period)
	defer ticker.Stop()
	for {
		if err := do(ctx); err != nil && ctx.Err() == nil {
			l.log.WarnContext(ctx, what, "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// redeliverLoop gỡ lại danh sách của mọi nguồn đã xoá rồi gọi Redeliver, ngay lúc khởi động rồi mỗi ngày, tới khi ctx
// bị huỷ. Gỡ trước: một nguồn khai lại cùng tên bị từ chối IOC_LIST_NAME_TAKEN chừng nào danh sách cũ còn. Lần nào còn
// việc chưa xong vì lỗi tạm thời thì làm lại sau năm phút: lúc khởi động, Detection engine chưa lên mà phải đợi một
// ngày thì một bản Detection engine vừa khôi phục thiếu IoC, và giữ danh sách đã xoá, suốt ngày đó.
func (l *IocLoop) redeliverLoop(ctx context.Context) {
	timer := time.NewTimer(0) // Lần đầu chạy ngay.
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		next := iocRedeliverEvery
		// Hai việc độc lập: việc này hỏng không chặn việc kia.
		if err := errors.Join(l.RemoveDeleted(ctx, true), l.Redeliver(ctx)); err != nil && ctx.Err() == nil {
			l.log.WarnContext(ctx, "gỡ lại và giao lại các nguồn IoC", "err", err, "retry_in", iocRedeliverRetry)
			next = iocRedeliverRetry
		}
		timer.Reset(next)
	}
}

// outlive trả một context cho việc ghi phải xong dù service đang dừng: nó hết hạn sau limit kể từ bây giờ, hoặc grace
// sau khi ctx bị huỷ, tuỳ cái nào tới trước. ctx là của vòng kéo; cancel của kết quả phải được gọi.
func outlive(ctx context.Context, limit, grace time.Duration) (context.Context, context.CancelFunc) {
	out, cancel := context.WithTimeout(context.WithoutCancel(ctx), limit)
	// ctx đã bị huỷ sẵn thì hàm này chạy ngay, nên việc bắt đầu lúc đang dừng cũng chỉ có grace.
	stop := context.AfterFunc(ctx, func() {
		sleep(out, grace) // Trả về sớm khi việc ghi đã xong.
		cancel()
	})
	return out, func() {
		stop()
		cancel()
	}
}

// PullOne nhận một nguồn đến hạn và chạy trọn lượt kéo của nó. Trả false khi không có nguồn nào đến hạn. Kết quả của
// lượt, kể cả lỗi, nằm ở tình trạng nguồn và log; err chỉ khác nil khi không nhận được việc.
func (l *IocLoop) PullOne(ctx context.Context) (bool, error) {
	job, ok, err := l.store.claimIocSource(ctx)
	if err != nil || !ok {
		return false, err
	}
	l.pull(ctx, job)
	return true, nil
}

// pullReport là phần của một lượt kéo đưa vào log.
type pullReport struct {
	interval time.Duration // Chu kỳ của nguồn, cho việc giãn thử lại.
	pages    int           // Số trang đã đọc.
	objects  int           // Số đối tượng đã đọc.
	held     bool          // Phần gỡ bị giữ.
	version  uint64        // version của cấu hình lượt này đọc; 0 khi chưa đọc được.
}

// deliveryError đánh dấu lỗi của lời gọi Detection engine, để không lẫn với lỗi đọc nguồn hay lỗi kho.
type deliveryError struct{ err error }

// Error trả chi tiết cho log.
func (e *deliveryError) Error() string { return "giao cho Detection engine: " + e.err.Error() }

// Unwrap trả lỗi gRPC.
func (e *deliveryError) Unwrap() error { return e.err }

// iocFailureCode đổi lỗi của một lượt sang mã ở mục 37.5.
func iocFailureCode(err error) string {
	if delivery, ok := errors.AsType[*deliveryError](err); ok {
		switch rpcerr.Reason(delivery.err) {
		case detection.IocListNameTakenReason:
			return contract.CodeIocListNameTaken
		case detection.IocSourceDeletedReason:
			return contract.CodeIocSourceDeleted
		}
		if status.Code(delivery.err) == codes.InvalidArgument {
			return contract.CodeDetectionRejected
		}
		return contract.CodeDetectionUnavailable
	}
	if coded, ok := errors.AsType[*outbound.Error](err); ok {
		return coded.Code
	}
	return contract.CodeStoreRejected // PostgreSQL của service từ chối bước ghi.
}

// pull chạy một lượt đã nhận việc và ghi kết quả. Mọi đường ra đều nhả việc.
func (l *IocLoop) pull(ctx context.Context, job iocJob) {
	start := l.now()
	kind := pullKindIncremental
	if job.full {
		kind = pullKindFull
	}
	report, err := l.run(ctx, job, start)
	// Việc dọn dẹp sau lượt vẫn phải chạy khi service đang dừng.
	after, cancel := outlive(ctx, iocCleanupDeadline, l.stop/4)
	defer cancel()
	attrs := []any{"source_id", job.id, "kind", kind, "pages", report.pages, "objects", report.objects, "duration", l.now().Sub(start)}
	switch {
	case err == nil:
		result := pullOK
		if report.held {
			result = pullHeld
		}
		l.metrics.pulls.WithLabelValues(kind, result).Inc()
		l.metrics.effective.WithLabelValues(kind).Observe(l.now().Sub(start).Seconds())
		l.log.InfoContext(ctx, "đã kéo nguồn IoC", append(attrs, "held", report.held)...)
		return // Bước 5 đã nhả việc.
	case errors.Is(err, errIocRunDropped):
		l.log.InfoContext(ctx, "bỏ lượt kéo vì nguồn đã đổi", attrs...)
	case ctx.Err() != nil: // Service đang dừng: không phải lỗi của nguồn.
	default:
		code := iocFailureCode(err)
		asked := taxii.RetryAfter(err)
		l.metrics.pulls.WithLabelValues(kind, pullError).Inc()
		// Lỗi của client TAXII không mang URL đầy đủ, header hay nội dung server trả.
		l.log.WarnContext(ctx, "kéo nguồn IoC hỏng", append(attrs, "error_code", code, "err", err)...)
		if failed := l.store.failIocPull(after, job, report.version, code, iocRetryDelay(job.failures, report.interval, asked), asked > 0); failed != nil {
			l.log.ErrorContext(ctx, "không ghi được lượt kéo hỏng", "source_id", job.id, "err", failed)
		}
		return // failIocPull đã nhả việc.
	}
	if err := l.store.releaseIocSource(after, job.id, job.claim); err != nil {
		l.log.WarnContext(ctx, "không nhả được việc, chờ hết hạn giữ", "source_id", job.id, "err", err)
	}
}

// run làm bước 2 tới 5 của một lượt (mục 38.2): đọc các trang, ghi bản chép, giao và ghi kết quả.
func (l *IocLoop) run(ctx context.Context, job iocJob, start time.Time) (pullReport, error) {
	report := pullReport{interval: time.Hour} // Khi chưa đọc được cấu hình.
	source, err := l.store.IocSource(ctx, job.id)
	if errors.Is(err, errSourceNotFound) {
		return report, errIocRunDropped
	}
	if err != nil {
		return report, err
	}
	report.interval = time.Duration(source.IntervalSeconds) * time.Second
	report.version = source.Version
	// Claim đang giữ nên không việc nào khác đổi bản chép hay listed_values cho tới bước ghi bản chép.
	listed, err := l.store.iocListed(ctx, job.id)
	if err != nil {
		return report, err
	}
	mirrored, err := l.store.iocMirrored(ctx, job.id)
	if err != nil {
		return report, err
	}
	// Trần của lượt đọc không được bỏ đối tượng bản chép đang có (phiên bản mới, kể cả thu hồi, phải được đọc; bỏ nó thì
	// bản cũ ở lại hay trông như bị gỡ) hay đối tượng mang giá trị danh sách đang giữ (nguồn phát lại bằng id mới).
	result, err := l.read(ctx, source, job, start, func(id string, object json.RawMessage) bool {
		return mirrored[id] || iocread.Mentions(object, listed)
	})
	report.pages, report.objects = result.Pages, len(result.Objects)
	kind := pullKindIncremental
	if job.full {
		kind = pullKindFull
	}
	l.metrics.pullSeconds.WithLabelValues(kind).Observe(l.now().Sub(start).Seconds())
	if err != nil {
		return report, err // Lượt đọc hỏng thì không áp gì, kể cả các trang đã đọc.
	}
	cut, err := l.store.applyIocMirror(ctx, job, source.ContentVersion, readMirror(result, l.maxValues, listed), l.maxValues)
	if err != nil {
		return report, err
	}
	report.held, err = l.deliver(ctx, job, source, result, cut)
	return report, err
}

// read đọc nguồn từ cửa sổ của loại lượt kéo. keep là taxii.Query.Keep.
func (l *IocLoop) read(ctx context.Context, source iocSource, job iocJob, start time.Time,
	keep func(string, json.RawMessage) bool,
) (taxii.Result, error) {
	authorization, err := iocAuthorization(l.keyDir, source)
	if err != nil {
		return taxii.Result{}, err
	}
	roots, err := iocRoots(source)
	if err != nil {
		return taxii.Result{}, err
	}
	// Kéo toàn bộ: mọi thứ còn hạn được (Q23), dư một giờ cho đồng hồ hai máy lệch nhau.
	added := start.Add(-time.Duration(source.ValidityDays)*24*time.Hour - iocWindowSlack)
	if mark, err := time.Parse(time.RFC3339Nano, job.mark); !job.full && err == nil {
		added = mark.Add(-iocMarkOverlap)
	}
	return l.taxii.Read(ctx,
		taxii.Endpoint{URL: source.URL, Authorization: authorization, RootCAs: roots},
		taxii.Query{AddedAfter: added, Keep: keep})
}

// readMirror đổi những gì client TAXII đọc được sang phần ghi vào bản chép (mục 39.4). Giá trị vượt maxValues, tính từ
// đối tượng mới nhất, không được giữ, trừ giá trị danh sách đang giữ (listed): cắt chúng thì ở lần giao chúng trông
// như bị nguồn gỡ, hoặc bản chép còn giữ mãi phiên bản cũ mà nguồn đã thay.
func readMirror(result taxii.Result, maxValues int, listed map[string]bool) mirrorPull {
	objects, unreadable := iocread.Objects(result.Objects, maxValues, listed)
	out := mirrorPull{bad: result.Bad + unreadable, seen: []string{}}
	for _, object := range objects {
		out.seen = append(out.seen, object.ID)
		if object.Bad {
			out.bad++ // Không ghi: bản tốt đang giữ, nếu có, ở lại.
			continue
		}
		out.over += object.Over
		row := mirrorRow{
			ObjectID: object.ID,
			// Cắt tới micro giây của PostgreSQL: làm tròn lên có thể đẩy năm 9999 sang 10000.
			Modified: object.Modified.Truncate(time.Microsecond), Revoked: object.Revoked,
			Vals: []string{}, Skipped: append([]string{}, object.Skipped...), Description: object.Description,
			Capped: object.Over > 0,
		}
		if !object.ValidUntil.IsZero() {
			until := object.ValidUntil.Truncate(time.Microsecond)
			row.ValidUntil = &until
		}
		for _, v := range object.Values {
			row.Vals = append(row.Vals, v.Value)
		}
		out.rows = append(out.rows, row)
	}
	// Đối tượng bị bỏ vì lồng quá sâu (đã tính trong result.Bad) vẫn là "còn thấy": bản đang giữ ở lại.
	for _, id := range result.DeepIDs {
		if iocread.ValidID(id) {
			out.seen = append(out.seen, id)
		}
	}
	return out
}

// deliver giao bản chép cho Detection engine trong một giao dịch giữ FOR SHARE dòng nguồn suốt lời gọi, rồi ghi bước
// 5 và commit (mục 39.4). Sau khi tắt, đổi cấu hình hay xoá trả lời thì không còn gì mới của nguồn được ghi.
//
// Trả held khi Detection engine giữ phần gỡ.
func (l *IocLoop) deliver(ctx context.Context, job iocJob, read iocSource, result taxii.Result, cut int) (bool, error) {
	// Giao dịch không theo ctx: service dừng lúc Detection engine vừa commit thì vẫn ghi được bước 5.
	txCtx, cancel := outlive(ctx, iocDeliveryLimit, l.stop/2)
	defer cancel()
	tx, err := l.store.iocLoopTx(txCtx, iocDeliveryIdle)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	// Kiểm lại: nguồn có thể vừa bị tắt hay đổi URL sau bước ghi bản chép.
	source, err := lockForIocRun(txCtx, tx, job.id, job.claim, read.ContentVersion, true)
	if err != nil {
		return false, err
	}
	values, total, err := iocContent(txCtx, tx, source, detection.MaxSourceDelivery)
	if err != nil {
		return false, err
	}
	resp, err := sendSourceList(ctx, l.detection, source, values, sourceSend{})
	if err != nil {
		return false, &deliveryError{err: err}
	}
	skipped, err := iocSkippedCounts(txCtx, tx, job.id, iocread.BadObject)
	if err != nil {
		return false, err
	}
	accepted := liveValues(values)
	if expired := len(values) - accepted; expired > 0 {
		skipped[iocExpired] = expired
	}
	now := l.now()
	return resp.GetHeld(), finishIocPull(txCtx, tx, job, source, iocSuccess{
		mark:     nextMark(job.mark, result.Mark, now, job.full),
		full:     job.full,
		nextFull: nextFullAt(now, l.location, job.id).Sub(now),
		accepted: accepted,
		inList:   int(resp.GetInList()),
		listed:   listedValues(values, source.MaxIocs),
		// Vượt trần một lần giao, trần danh sách, trần bộ nhớ của lượt đọc và trần bản chép.
		dropped: total - len(values) + int(resp.GetDropped()) + result.Dropped + cut,
		skipped: skipped,
		held:    resp.GetHeld(), current: int(resp.GetCurrent()), removing: int(resp.GetWouldRemove()),
		stale: source.Version != read.Version,
	})
}

// sourceSend là phần của header khác nhau giữa các loại lần giao. Giá trị rỗng là lần giao thường của vòng kéo.
type sourceSend struct {
	restoreOnly       bool           // Giao lại để khôi phục: Detection engine không gỡ, không rút hạn.
	acceptRemovalUpTo uint32         // Số IoC Administrator đã đồng ý cho mất khi xác nhận bản kéo; 0: không đồng ý gì.
	actor             *am.AdminActor // Người xác nhận, cho kiểm toán của Detection engine; nil: vòng kéo.
	requestID         string         // Nối kiểm toán với lượt HTTP; rỗng: tự sinh.
}

// listedValues trả những giá trị của một lần giao mà danh sách của nguồn có thể giữ sau lần đó: còn hạn, đi theo phiên bản
// mới trước rồi theo giá trị đúng như Detection engine chọn (06.17 mục 21.4), nhiều nhất trần của nguồn.
// Lần giao sau luôn mang chúng khi nguồn còn phát hành (mục 39.4), nên trần của bản chép hay của lần giao không làm chúng
// trông như bị nguồn gỡ. Tham số: values là nội dung vừa giao; limit là trần của nguồn lúc giao. Không trả nil: cột
// listed_values không nhận NULL.
func listedValues(values []iocValue, limit int) []string {
	live := make([]iocValue, 0, len(values))
	for _, v := range values {
		if v.liveVersion.Valid {
			live = append(live, v)
		}
	}
	slices.SortFunc(live, func(a, b iocValue) int {
		if c := b.version.Compare(a.version); c != 0 {
			return c
		}
		return strings.Compare(a.value, b.value)
	})
	out := make([]string, min(len(live), limit, detection.MaxSourceIocs))
	for i := range out {
		out[i] = live[i].value
	}
	return out
}

// liveValues đếm giá trị còn hạn trong một lần giao; phần còn lại đã hết hạn hay bị thu hồi.
func liveValues(values []iocValue) int {
	live := 0
	for _, v := range values {
		if v.liveVersion.Valid {
			live++
		}
	}
	return live
}

// sendSourceList gửi cả danh sách của source cho Detection engine theo từng khối và trả phản hồi.
//
// Tham số:
//   - ctx:      hạn của người gọi; hàm còn tự giới hạn ở iocApplyDeadline.
//   - receiver: client tới Detection engine; nil khi service chưa được khai địa chỉ, lỗi trả về là Unavailable.
//   - source:   cấu hình đang khoá.
//   - values:   đọc từ bản chép.
//   - how:      loại lần giao.
func sendSourceList(ctx context.Context, receiver SourceListReceiver, source iocSource, values []iocValue,
	how sourceSend,
) (*devv1.ApplySourceIocListResponse, error) {
	if receiver == nil {
		return nil, status.Error(codes.Unavailable, "chưa khai EDR_INTEGRATION_SERVICE_DETECTION_ENGINE_ADDR")
	}
	severity := map[string]int{
		"sha256": source.SeveritySHA256, "sha1": source.SeveritySHA1, "md5": source.SeverityMD5, "ip": source.SeverityIP,
	}
	if how.requestID == "" {
		how.requestID = uuid.NewString()
	}
	ctx, cancel := context.WithTimeout(ctx, iocApplyDeadline)
	defer cancel()
	call, err := receiver.ApplySourceIocList(ctx)
	if err != nil {
		return nil, err
	}
	err = call.Send(&devv1.ApplySourceIocListRequest{Part: &devv1.ApplySourceIocListRequest_Header{Header: &devv1.SourceIocHeader{
		SourceId:          source.ID.String(),
		SourceName:        source.Name,
		MaxIocs:           count(source.MaxIocs),
		ValueCount:        count(len(values)),
		AcceptRemovalUpTo: how.acceptRemovalUpTo,
		Actor:             how.actor, // Vắng: Detection engine ghi là system/integration-service.
		RequestId:         how.requestID,
		RestoreOnly:       how.restoreOnly,
	}}})
	for chunk := range slices.Chunk(values, detection.SourceIocChunkSize) {
		if err != nil {
			break
		}
		out := make([]*devv1.SourceIoc, 0, len(chunk))
		for _, v := range chunk {
			_, kind, _ := iocread.Normalize(v.value) // Bản chép chỉ giữ giá trị đã chuẩn hoá.
			ioc := &devv1.SourceIoc{
				Value: v.value, Kind: kind, SeverityId: int32(severity[kind]), // #nosec G115 -- 2 đến 5.
				Description: v.description, ExpiresAt: timestamppb.New(v.expiresAt), SourceVersion: timestamppb.New(v.version),
			}
			if v.liveVersion.Valid {
				ioc.LiveVersion = timestamppb.New(v.liveVersion.Time)
			}
			out = append(out, ioc)
		}
		err = call.Send(&devv1.ApplySourceIocListRequest{Part: &devv1.ApplySourceIocListRequest_Chunk{Chunk: &devv1.SourceIocChunk{Values: out}}})
	}
	// io.EOF khi gửi nghĩa là server đã trả lời: lỗi thật nằm ở CloseAndRecv.
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	return call.CloseAndRecv()
}

// Redeliver giao lại bản chép của mọi nguồn đã từng giao được, kể cả nguồn đang tắt hay đang hỏng, với restore_only:
// Detection engine chỉ thêm giá trị thiếu và gia hạn. Không đổi mốc hay tình trạng. Nguồn đang có lượt khác giữ thì bỏ
// qua, lần sau giao lại. Trả lỗi khi còn nguồn hỏng vì lỗi thử lại được; lỗi mà thử lại không khỏi (tên danh sách đã bị
// dùng, nguồn đã xoá, Detection engine từ chối dữ liệu) chỉ ghi log.
func (l *IocLoop) Redeliver(ctx context.Context) error {
	ids, err := l.store.iocRedeliverable(ctx)
	if err != nil {
		return err
	}
	failed := 0 // Số nguồn đáng thử lại sớm.
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return err
		}
		claim, ok, err := l.store.claimIocRedelivery(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		err = l.restore(ctx, id, claim)
		after, cancel := outlive(ctx, iocCleanupDeadline, l.stop/4)
		released := l.store.releaseIocSource(after, id, claim)
		cancel()
		if err != nil && !errors.Is(err, errIocRunDropped) && ctx.Err() == nil {
			l.log.WarnContext(ctx, "không giao lại được bản chép nguồn IoC", "source_id", id, "err", err)
			switch iocFailureCode(err) {
			case contract.CodeIocListNameTaken, contract.CodeIocSourceDeleted, contract.CodeDetectionRejected:
			default:
				failed++
			}
		}
		if released != nil {
			l.log.WarnContext(ctx, "không nhả được việc, chờ hết hạn giữ", "source_id", id, "err", released)
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d nguồn IoC chưa giao lại được", failed)
	}
	return nil
}

// restore giao một lần restore_only cho nguồn đã nhận việc.
func (l *IocLoop) restore(ctx context.Context, id, claim uuid.UUID) error {
	read, err := l.store.IocSource(ctx, id)
	if err != nil {
		return err
	}
	txCtx, cancel := outlive(ctx, iocDeliveryLimit, l.stop/2)
	defer cancel()
	tx, err := l.store.iocLoopTx(txCtx, iocDeliveryIdle)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	source, err := lockForIocRun(txCtx, tx, id, claim, read.ContentVersion, false)
	if err != nil {
		return err
	}
	values, _, err := iocContent(txCtx, tx, source, detection.MaxSourceDelivery)
	if err != nil {
		return err
	}
	if _, err := sendSourceList(ctx, l.detection, source, values, sourceSend{restoreOnly: true}); err != nil {
		return &deliveryError{err: err}
	}
	// Lượt này có thể vừa thêm giá trị vào danh sách (bản giao của lượt kéo hỏng), nên nhớ chúng để trần không làm chúng
	// trông như bị nguồn gỡ. Đây là thứ duy nhất lượt giao lại ghi.
	if err := addListedValues(txCtx, tx, id, listedValues(values, source.MaxIocs)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("ghi giá trị của lượt giao lại: %w", err)
	}
	return nil
}

// Report đặt các gauge theo tình trạng đang lưu.
func (l *IocLoop) Report(ctx context.Context) error {
	// Nguồn đã xoá không còn trên trang, mà danh sách chưa gỡ vẫn đang đối chiếu: số này là chỗ để thấy điều đó.
	pending, err := l.store.iocPendingRemovals(ctx)
	if err != nil {
		return err
	}
	l.metrics.pending.Set(float64(pending))
	gauges, err := l.store.iocGauges(ctx)
	if err != nil {
		return err
	}
	// Reset để nguồn đã xoá không còn nằm trong số đo.
	l.metrics.lastSuccess.Reset()
	l.metrics.values.Reset()
	l.metrics.held.Reset()
	for _, g := range gauges {
		id := g.id.String()
		if g.age.Valid {
			l.metrics.lastSuccess.WithLabelValues(id).Set(g.age.Float64)
		}
		l.metrics.values.WithLabelValues(id, "accepted").Set(float64(g.accepted))
		l.metrics.values.WithLabelValues(id, "in_list").Set(float64(g.inList))
		l.metrics.values.WithLabelValues(id, "dropped").Set(float64(g.dropped))
		held := 0.0
		if g.held {
			held = 1
		}
		l.metrics.held.WithLabelValues(id).Set(held)
	}
	return nil
}
