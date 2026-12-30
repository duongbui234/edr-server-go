package updateservice

// Goroutine của kho (Run), và việc đưa gói đã nhận đủ vào kho (06.20 mục 6.2): băm lại từ
// đĩa, rồi trong một giao dịch có giữ khoá kho thì đổi chỗ thư mục và ghi dòng. Gói chỉ tới
// chỗ Agent tải sau khi mọi tệp đã kiểm và đã xuống đĩa. Lượt soát kho nằm ở sweep.go.
//
// Đổi chỗ thư mục và commit không thể là một bước nguyên tử, nên tiến trình có thể chết ở
// giữa. Mỗi bước vì vậy được viết để làm lại từ đầu mà ra cùng kết quả: storeUpload nhìn thư
// mục đang nằm ở đâu để biết lần trước đã tới bước nào.

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/updateservice/store"
)

const (
	// sweepInterval là nhịp soát kho (06.20 mục 7.4): volume mất hay database được khôi phục
	// khi dịch vụ đang chạy thì trang biết trong một phút.
	sweepInterval = 60 * time.Second
	// finishInterval là nhịp tự xét lại lượt đang chờ, khi không ai đánh thức: PostgreSQL vừa
	// không trả lời, hoặc dịch vụ vừa khởi động lại.
	finishInterval = 30 * time.Second
	// diskAttempts và diskRetryDelay: lỗi đọc ghi đĩa được thử lại từng này lần rồi mới coi là
	// hỏng.
	diskAttempts   = 3
	diskRetryDelay = 5 * time.Second
)

// errTargetTaken: chỗ đích đang có một thư mục không thuộc gói nào. Giao dịch cuối bị huỷ để
// xét thư mục đó ngoài khoá kho, rồi làm lại.
var errTargetTaken = errors.New("chỗ đích đang có một thư mục không thuộc gói nào")

// Run đưa các lượt đã nhận đủ vào kho và soát kho, lần lượt, tới khi ctx bị huỷ. Chỉ một
// goroutine chạy hàm này, một lần cho mỗi Importer: nó là nơi duy nhất đổi chỗ thư mục trong
// kho, nên hai việc không bao giờ chen nhau. Ngoại lệ là dropDamaged của vòng báo gói luật: nó dời
// một tệp hỏng, trong khoá kho.
//
// Lúc khởi động, tình trạng các gói được tính lại trước rồi mới đóng Ready. Sau đó lượt đang
// chờ được xét mỗi khi có người đánh thức và mỗi 30 giây; kho được soát ngay, mỗi 60 giây và
// mỗi khi có người gọi Sweep; gói đang xoá được làm nốt khi vòng báo có câu trả lời (settleRemoval).
func (i *Importer) Run(ctx context.Context) {
	if err := i.start(ctx); err != nil && ctx.Err() == nil {
		// Vẫn mở cổng: trang hiện tình trạng cũ thêm một lúc, còn hơn không vào được để xem.
		i.log.ErrorContext(ctx, "chưa tính lại được tình trạng các gói lúc khởi động", "err", err)
	}
	close(i.ready)
	finishing, sweeping := time.NewTicker(finishInterval), time.NewTicker(sweepInterval)
	defer finishing.Stop()
	defer sweeping.Stop()
	due := true    // Lượt này có soát kho không.
	var job errand // Việc có người nhờ và đang chờ; rỗng khi lượt này chạy theo nhịp.
	for {
		err := i.pass(ctx, due, job.removal)
		switch {
		case job.done != nil:
			job.done <- err // Người nhờ ghi log. Có đệm nên không chờ, kể cả khi họ đã bỏ đi.
		case err != nil && ctx.Err() == nil: // Dịch vụ đang dừng thì mọi lỗi chỉ là do huỷ.
			i.log.ErrorContext(ctx, "chưa soát xong kho gói, sẽ thử lại", "after", sweepInterval, "err", err)
		}
		due, job = false, errand{}
		select {
		case <-ctx.Done():
			return
		case <-i.wake:
		case <-finishing.C:
		case <-sweeping.C:
			due = true
		case job = <-i.asks:
			due = job.removal == nil
		}
	}
}

// Ready trả kênh được đóng khi tình trạng mọi gói đã được tính lại lúc khởi động. Dịch vụ chờ
// kênh này rồi mới mở cổng gRPC, để trang không hiện "dùng được" cho gói đã mất tệp.
func (i *Importer) Ready() <-chan struct{} { return i.ready }

// errand là một việc nhờ goroutine Run làm ngay.
type errand struct {
	removal *removal     // Câu trả lời cho một gói đang xoá; nil là nhờ soát kho.
	done    chan<- error // Nơi nhận kết quả, đệm một phần tử.
}

// Sweep nhờ goroutine Run xét lượt đang chờ và soát kho ngay, rồi chờ tới khi xong. Vòng báo
// (catalog_sync.go) gọi hàm này trước mỗi lần báo, để không báo gói đã mất tệp hay thiếu gói
// còn tệp.
//
// Trả nil khi đã soát hết, kể cả khi có thư mục chưa xử lý được vì lỗi đĩa. Trả lỗi khi
// PostgreSQL không trả lời, hoặc ctx bị huỷ trong lúc chờ.
func (i *Importer) Sweep(ctx context.Context) error { return i.ask(ctx, errand{}) }

// ask gửi job cho goroutine Run rồi chờ kết quả. Trả lỗi của việc đó, hoặc của ctx khi bị huỷ trong
// lúc chờ; khi đó việc vẫn có thể đã được làm.
func (i *Importer) ask(ctx context.Context, job errand) error {
	done := make(chan error, 1) // Đệm một: Run trả kết quả xong là đi tiếp.
	job.done = done
	select {
	case i.asks <- job:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// start là lượt soát trước khi mở cổng gRPC: tính lại tình trạng mọi gói, và dời khỏi chỗ
// Agent tải mọi thư mục mà không khoá nào đang tin đã ký, kể cả gói của lượt đang dở. Đây là lúc
// một khoá vừa bị gỡ có hiệu lực (06.20 mục 7.3). Không băm gì, vì nhận lại vài GB có thể lâu và
// dịch vụ chưa trả lời được ai trong lúc đó. Trả lỗi của PostgreSQL.
func (i *Importer) start(ctx context.Context) error {
	u, err := i.packages.verifying(ctx)
	if errors.Is(err, errUploadNotFound) {
		return i.sweep(ctx, "", false)
	}
	if err != nil {
		return err
	}
	busy := u.home()
	if why := i.revokedUpload(u); why != nil {
		// Gói có thể đã tới chỗ Agent tải mà chưa kịp có dòng, nên không để tới lúc finish xét.
		err := i.abandon(ctx, u.ID, why)
		if err != nil && !settledAlone(err) {
			return err
		}
		if err == nil {
			busy = "" // Lượt đã kết thúc nên chỗ đích của nó được soát như mọi chỗ khác.
		} else {
			i.log.ErrorContext(ctx, "chưa bỏ được lượt tải lên có khoá ký đã gỡ, sẽ thử lại", "upload_id", u.ID, "err", err)
		}
	}
	return i.sweep(ctx, busy, false)
}

// revokedUpload trả lý do từ chối khi không khoá nào đang tin đã ký gói của lượt u đang chạy; nil
// khi còn khoá, khi chưa nhận được phần đầu, hoặc khi không đọc được nó. Hai ca sau để bước xử lý
// kế tiếp của lượt kết luận.
func (i *Importer) revokedUpload(u upload) *packagecontract.RejectError {
	dir := store.Staging(u.ID)
	if u.State == uploadVerifying {
		// Như storeUpload: không còn .staging tức là lần trước đã đổi chỗ xong.
		if waiting, err := i.files.Exists(dir); err == nil && !waiting {
			dir = u.home()
		}
	}
	_, err := i.readPackage(dir, u)
	rejected, _ := errors.AsType[*packagecontract.RejectError](err)
	if !untrustedSigner(rejected) {
		return nil
	}
	return rejected
}

// pass xét lượt đang chờ, nếu có, làm nốt việc xoá của removal khi khác nil, soát kho khi due, rồi
// đếm lại gói cho số đo.
//
// Lượt đang chờ đứng trước: tiến trình trước có thể đã chết sau khi đổi chỗ, và gói ở chỗ đích
// là của lượt đó chứ không phải thư mục lạ. Lượt đó chưa kết luận được thì chỉ ghi log, và kho
// vẫn được soát trừ đúng chỗ đích của nó. Trả lỗi khi PostgreSQL không trả lời, ctx bị huỷ, hoặc
// chưa làm nốt được việc xoá.
func (i *Importer) pass(ctx context.Context, due bool, removal *removal) error {
	var busy store.Dir // Chỗ đích của lượt chưa kết luận được; rỗng khi không có.
	u, err := i.packages.verifying(ctx)
	switch {
	case errors.Is(err, errUploadNotFound): // Không có gì để làm.
	case err != nil:
		return err
	default:
		if err := i.finish(ctx, u); err != nil {
			if ctx.Err() != nil {
				return ctx.Err() // Dịch vụ đang dừng. Lượt còn verifying nên lần khởi động sau làm tiếp.
			}
			i.log.ErrorContext(ctx, "chưa xét xong gói đang chờ vào kho, sẽ thử lại", "upload_id", u.ID, "after", finishInterval, "err", err)
			busy = u.home()
		}
	}
	if removal != nil {
		if err := i.finishRemoval(ctx, *removal, busy); err != nil {
			return err
		}
	}
	if due {
		if err := i.sweep(ctx, busy, true); err != nil {
			return err
		}
	}
	return i.observePackages(ctx)
}

// finish làm trọn một lượt verifying: gói vào kho, lượt trở về receiving, hoặc failed.
//
// Trả lỗi khi chưa kết luận được và lượt còn verifying: PostgreSQL không trả lời, hoặc dịch
// vụ đang dừng.
func (i *Importer) finish(ctx context.Context, u upload) error {
	work := i.storeUpload
	if u.AlreadyStored {
		work = i.confirmStored
	}
	err := i.retryDisk(ctx, func() error { return work(ctx, u) })
	if err == nil || ctx.Err() != nil {
		return err
	}
	if rejected, ok := errors.AsType[*packagecontract.RejectError](err); ok {
		return i.abandon(ctx, u.ID, rejected)
	}
	_, disk := errors.AsType[*store.Error](err)
	if disk || rejectedByPostgres(err) {
		return i.abandon(ctx, u.ID, &packagecontract.RejectError{Reason: contract.ReasonStoreFailed, Message: err.Error()})
	}
	return err
}

// rejectedByPostgres cho biết PostgreSQL từ chối chính dữ liệu (SQLSTATE lớp 22 và 23). Thử
// lại bao nhiêu lần cũng vậy, khác với lúc nó không trả lời.
func rejectedByPostgres(err error) bool {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	return ok && (strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "23"))
}

// retryDisk chạy work, thử lại khi lỗi là của đĩa, tối đa diskAttempts lần. Trả nil khi một
// lần xong; lỗi của lần cuối; lỗi không phải của đĩa thì trả ngay. Thiếu quyền cũng trả ngay:
// chờ vài giây không làm thư mục đổi chủ.
func (i *Importer) retryDisk(ctx context.Context, work func() error) error {
	for attempt := 1; ; attempt++ {
		err := work()
		if _, disk := errors.AsType[*store.Error](err); !disk || attempt == diskAttempts || errors.Is(err, fs.ErrPermission) {
			return err
		}
		i.log.WarnContext(ctx, "kho gói lỗi đọc ghi, thử lại", "attempt", attempt, "after", diskRetryDelay, "err", err)
		timer := time.NewTimer(diskRetryDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

// storeUpload đưa một lượt đã nhận đủ byte vào kho.
//
// Trả nil khi gói đã ở trong kho, hoặc lượt không còn chờ nữa; *packagecontract.RejectError
// khi gói sai hoặc kho không nhận; *store.Error khi đĩa lỗi; lỗi khác là lỗi PostgreSQL hoặc
// của ctx.
func (i *Importer) storeUpload(ctx context.Context, u upload) error {
	staging, target := store.Staging(u.ID), store.PackageDir(u.Kind, u.Name, u.Version)
	waiting, err := i.files.Exists(staging)
	if err != nil {
		return err
	}
	// Không còn .staging: lần trước đã đổi chỗ xong mà chưa commit được. Gói đang ở chỗ đích;
	// băm lại nó rồi chỉ ghi database.
	from := staging
	if !waiting {
		from = target
	}
	p, err := i.readPackage(from, u)
	if err != nil {
		return err
	}
	started := i.now()
	if err := i.files.Check(ctx, from, p.Manifest.Files); err != nil {
		return err
	}
	i.metrics.verify.Observe(i.now().Sub(started).Seconds())
	if waiting {
		if err := i.files.Seal(staging, p.Manifest.Files, p.Manifest.ReleasedAt); err != nil {
			return err
		}
	}
	var done upload
	var trash []store.Dir // Thư mục của gói bị thay, xoá hẳn sau commit.
	examined := false     // Thư mục lạ ở chỗ đích, nếu có, đã được xét một lần.
	commit := func(tx *sql.Tx) error {
		current, err := lockUpload(ctx, tx, u.ID)
		if err != nil {
			return err
		}
		if current.State != uploadVerifying {
			return nil // Có người đã kết thúc lượt; done giữ rỗng.
		}
		// Kho có thể đã đổi từ lúc nhận phần đầu tiên, nên xét lại từ đầu. Chữ ký số vừa được
		// kiểm ở readPackage bằng khoá đang tin; khoá không đổi khi dịch vụ đang chạy.
		accepted, err := decide(ctx, tx, i.keys, p, true)
		if err != nil {
			return err
		}
		// Chỗ đích có gì đó mà không gói nào sở hữu, ví dụ sau khi khôi phục database về trước
		// lúc nhập: có thể nó nhận lại được, nên xét nó trước khi dời.
		if waiting && accepted.Stored == nil && !examined {
			if taken, err := i.files.Exists(target); err != nil {
				return err
			} else if taken {
				return errTargetTaken
			}
		}
		if waiting {
			if p, err = i.swap(ctx, staging, target, p, accepted.Stored); err != nil {
				return err
			}
		}
		if accepted.Stored != nil {
			trash = append(trash, store.Trash(accepted.Stored.ID))
		}
		done, err = i.record(ctx, tx, current, p, accepted.Stored)
		return err
	}
	err = i.inStoreLock(ctx, commit)
	if errors.Is(err, errTargetTaken) {
		// Có thể phải băm trọn thư mục đó, nên làm khi không giữ khoá kho. Chỉ một lần: lần sau
		// chỗ đích vẫn bị chiếm thì swap dời nó đi mà không đọc gì.
		if _, err := i.settleDir(ctx, target, true); err != nil {
			return err
		}
		examined, trash = true, nil
		err = i.inStoreLock(ctx, commit)
	}
	if err != nil || done.State != uploadDone {
		return err
	}
	i.metrics.finished(done)
	i.log.InfoContext(ctx, "gói đã vào kho", "upload_id", u.ID, "package_id", done.PackageID, "dir", string(target))
	i.discard(ctx, trash...)
	return nil
}

// readPackage đọc phần đầu của gói đang nằm ở dir, đòi đúng nội dung mà lượt u đã khai, rồi
// kiểm chữ ký số bằng khoá đang tin.
//
// Trả *packagecontract.RejectError với PACKAGE_STORE_FAILED khi gói không có ở .staging lẫn
// chỗ đích (mất volume), với mã khác khi phần đầu hỏng hoặc không khoá nào còn tin nó;
// *store.Error khi đĩa lỗi.
func (i *Importer) readPackage(dir store.Dir, u upload) (packagecontract.Package, error) {
	header, err := i.files.Header(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return packagecontract.Package{}, refuse(contract.ReasonStoreFailed, "không còn tệp nào của lượt này trong kho")
	}
	if err != nil {
		return packagecontract.Package{}, err
	}
	if id := header.ContentID(); !bytes.Equal(id[:], u.ManifestSHA256) {
		return packagecontract.Package{}, refuse(contract.ReasonStoreFailed, "gói ở %s không phải gói của lượt này", dir)
	}
	return header.Verify(i.keys)
}

// swap đưa thư mục đã kiểm từ .staging tới chỗ Agent tải. Bên gọi đang giữ khoá kho.
//
// Tham số:
//   - staging: chỗ nhận của lượt, đã Seal.
//   - target:  chỗ Agent tải.
//   - p:       gói ở staging.
//   - old:     gói đang sống có cùng nội dung mà lượt này thay; nil khi không có.
//
// Trả gói sau khi gộp chữ ký số của old. Chết ở giữa thì lần sau: còn staging là làm lại cả
// hàm này, và gói cũ đã ở .trash/<old.ID>; hết staging là đã xong.
//
// Lỗi: *store.Error; *packagecontract.RejectError với PACKAGE_SIGNATURE_LIMIT.
func (i *Importer) swap(ctx context.Context, staging, target store.Dir, p packagecontract.Package, old *livePackage) (packagecontract.Package, error) {
	if old != nil {
		merged, err := i.keepSignatures(ctx, staging, target, p, *old)
		if err != nil {
			return packagecontract.Package{}, err
		}
		p = merged
		if err := i.moveOld(target, *old); err != nil {
			return packagecontract.Package{}, err
		}
	}
	// Chỗ đích còn một thư mục không thuộc gói nào, ví dụ sau khi khôi phục database về trước
	// lúc nhập nó: dời đi chứ không xoá, để người vận hành xem được. Tên ngẫu nhiên vì không
	// có package_id nào cho nó.
	taken, err := i.files.Exists(target)
	if err != nil {
		return packagecontract.Package{}, err
	}
	if taken {
		aside, err := i.files.Evict(target, store.Locked(uuid.New()))
		if err != nil {
			return packagecontract.Package{}, err
		}
		i.log.WarnContext(ctx, "đã dời thư mục không thuộc gói nào khỏi chỗ đích", "from", string(target), "to", string(aside))
	}
	return p, i.files.Move(staging, target)
}

// keepSignatures gộp chữ ký số của gói cũ vào gói ở staging, để nhập lại tệp gốc không làm
// mất chữ ký số đã ký thêm sau đó. Gói cũ không còn phần đầu đọc được thì không có gì để gộp.
//
// Trả gói với phần đầu sẽ nằm trong kho; lỗi như swap.
func (i *Importer) keepSignatures(ctx context.Context, staging, target store.Dir, p packagecontract.Package, old livePackage) (packagecontract.Package, error) {
	for _, dir := range []store.Dir{target, store.Locked(old.ID), store.Trash(old.ID)} {
		stored, err := i.files.Header(dir)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				i.log.WarnContext(ctx, "không đọc được chữ ký số của gói cũ", "dir", string(dir), "err", err)
			}
			continue
		}
		if stored.ContentID() != p.Header.ContentID() {
			continue // Thư mục lạ, không phải gói cũ.
		}
		return i.addSignatures(staging, stored, p)
	}
	return p, nil
}

// addSignatures ghi vào dir phần đầu gồm chữ ký số của base cộng các chữ ký số đúng của p.
// Không có gì đổi so với tệp đang ở dir thì không ghi.
//
// base là phần đầu lấy làm gốc: của gói trong kho. p là gói vừa gửi lên. Trả gói với phần đầu
// mới; RejectError với PACKAGE_SIGNATURE_LIMIT khi quá 4 khoá đang tin; *store.Error.
func (i *Importer) addSignatures(dir store.Dir, base packagecontract.Header, p packagecontract.Package) (packagecontract.Package, error) {
	merged, err := mergeSignatures(base, p.Header, i.keys)
	if err != nil {
		return packagecontract.Package{}, err
	}
	now, err := i.files.Header(dir)
	if err != nil {
		return packagecontract.Package{}, err
	}
	if !sameSignatures(now, merged) {
		data, err := merged.Encode()
		if err != nil {
			return packagecontract.Package{}, fmt.Errorf("ghép phần đầu của gói: %w", err)
		}
		if err := i.files.ReplaceManifest(dir, data, p.Manifest.ReleasedAt); err != nil {
			return packagecontract.Package{}, err
		}
	}
	return merged.Verify(i.keys)
}

// moveOld dời thư mục của gói bị thay vào .trash/<package_id cũ>. Tên này cho lần chạy sau
// tìm lại được, nếu dịch vụ chết trước khi commit. Thư mục do user khác chép vào thì chỉ đổi
// được tên tại chỗ; lượt này mà hỏng thì lượt soát trả nó về cho gói cũ. Gói thiếu cả thư mục
// thì không làm gì. Trả *store.Error.
func (i *Importer) moveOld(target store.Dir, old livePackage) error {
	from := target
	// Gói bị khoá nằm ở .locked; lúc đó thứ gì ở chỗ đích cũng không phải của nó, kể cả khi
	// .locked đã mất thư mục đó.
	switch shelved, err := i.files.Exists(store.Locked(old.ID)); {
	case err != nil:
		return err
	case shelved, old.condition() == stateLocked:
		from = store.Locked(old.ID)
	}
	present, err := i.files.Exists(from)
	if err != nil || !present {
		return err
	}
	trash := store.Trash(old.ID)
	// Đã có bản ở .trash từ lần chạy trước mà chỗ cũ lại có thư mục: bản ở .trash mới là bản
	// đã được dời đi, nên giữ nó và cất thư mục này dưới tên khác.
	switch taken, err := i.files.Exists(trash); {
	case err != nil:
		return err
	case taken:
		trash = store.Trash(uuid.New())
	}
	_, err = i.files.Evict(from, trash)
	return err
}

// record ghi kết quả vào database: dòng cũ thành removed, dòng mới cho lần nhập này, kiểm
// toán, và lượt done. tx đang giữ khoá kho, khoá dòng của u và của old.
//
// p là gói vừa tới chỗ đích, đã gộp chữ ký số. Trả lượt đã done; lỗi của PostgreSQL.
func (i *Importer) record(ctx context.Context, tx *sql.Tx, u upload, p packagecontract.Package, old *livePackage) (upload, error) {
	now := i.now()
	u.State, u.PackageID, u.UpdatedAt = uploadDone, uuid.New(), now
	details := packageAudit{}
	if old != nil {
		// Đọc từ cột key_ids chứ không từ tệp, nên làm lại sau khi chết giữa chừng vẫn ra cùng
		// câu trả lời.
		u.AlreadyStored = old.State == stateAvailable
		u.SignaturesAdded = u.AlreadyStored && addsKey(old.KeyIDs, p.KeyIDs)
		details.Replaced = old.ID.String()
		// Phải làm trước INSERT: index package_live chỉ cho một dòng sống mỗi phiên bản.
		if _, err := tx.ExecContext(ctx, `
			UPDATE package SET state = 'removed', removed_by = $2, removed_by_ip = $3, remove_request_id = $4
			WHERE package_id = $1`, old.ID, u.CreatedBy, u.CreatedByIP.Unmap().String(), u.RequestID); err != nil {
			return upload{}, fmt.Errorf("bỏ lần nhập cũ: %w", err)
		}
	}
	if err := insertPackage(ctx, tx, arrival{
		ID:         u.PackageID,                                   // Mã mới, kể cả khi thay gói cũ cùng nội dung.
		Package:    p,                                             // Gói vừa tới chỗ đích.
		FileName:   u.FileName,                                    // Để người nhập nhận ra tệp của mình.
		ImportedBy: uuid.NullUUID{UUID: u.CreatedBy, Valid: true}, // Người mở lượt.
		ByName:     u.CreatedByName,                               // Tên lúc đó.
		At:         now,                                           // Cùng mốc với lượt và kiểm toán.
	}); err != nil {
		return upload{}, err
	}
	if err := i.recorder.Write(ctx, tx, uploadAudit(u, p.KeyIDs, details)); err != nil {
		return upload{}, err
	}
	return u, saveUpload(ctx, tx, u)
}

// confirmStored xét lượt gửi lại đúng gói đang có trong kho, khi vừa nhận phần đầu tiên
// (06.20 mục 6.3, "Kiểm lại trước khi nói đã có"). Tệp trong kho có thể đã hỏng mà cỡ không
// đổi, nên băm lại chúng trước khi trả lời.
//
// Tệp còn tốt thì thêm chữ ký số mới nếu có và lượt done; thư mục đứng yên nên Agent đang tải
// không thấy gì. Tệp hỏng thì dời riêng tệp đó, gói thành missing, và lượt được xử lý như một
// gói mới: chưa nhận đủ thì nhận tiếp phần còn lại, đã đủ thì vào kho từ .staging. Gói đã đổi
// trạng thái trong lúc băm thì cũng vậy. Lỗi như storeUpload; đĩa lỗi khi đọc gói trong kho
// không phải là lỗi mà là tệp hỏng.
func (i *Importer) confirmStored(ctx context.Context, u upload) error {
	staging, target := store.Staging(u.ID), store.PackageDir(u.Kind, u.Name, u.Version)
	p, err := i.readPackage(staging, u)
	if err != nil {
		return err
	}
	started := i.now()
	bad, err := i.damagedFile(ctx, target, p)
	if err != nil {
		return err
	}
	i.metrics.verify.Observe(i.now().Sub(started).Seconds())
	out := u
	trash := store.Trash(uuid.New()) // Chỗ cất tệp hỏng, xoá hẳn sau commit.
	err = i.inStoreLock(ctx, func(tx *sql.Tx) error {
		current, err := lockUpload(ctx, tx, u.ID)
		if err != nil {
			return err
		}
		if current.State != uploadVerifying || !current.AlreadyStored {
			return nil
		}
		live, err := findLive(ctx, tx, u.Kind, u.Name, u.Version, true)
		if err != nil {
			return err
		}
		now := i.now()
		usable := live != nil && live.State == stateAvailable && bytes.Equal(live.ManifestSHA256, u.ManifestSHA256)
		if usable && bad == "" {
			out, err = i.confirm(ctx, tx, current, target, p, *live, now)
			return err
		}
		if usable {
			i.log.WarnContext(ctx, "gói trong kho có tệp hỏng", "package_id", live.ID, "file", bad)
			if err := i.moveDamaged(target, bad, trash); err != nil {
				return err
			}
			if err := i.markMissing(ctx, tx, *live, u.RequestID, bad, now); err != nil {
				return err
			}
		}
		current.AlreadyStored, current.UpdatedAt = false, now
		if !current.full() {
			current.State = uploadReceiving
		}
		out = current
		return saveUpload(ctx, tx, current)
	})
	if err != nil {
		return err
	}
	i.discard(ctx, trash)
	switch {
	case out.State == uploadDone:
		i.metrics.finished(out)
		i.discard(ctx, staging)
	case out.State == uploadVerifying && !out.AlreadyStored:
		i.notify() // Đã đủ byte thì xét tiếp .staging ngay.
	}
	return nil
}

// confirm kết thúc một lượt mà gói trong kho vừa được băm lại và còn tốt: gộp chữ ký số mới
// vào package.manifest và ghi done. tx đang giữ khoá kho, khoá dòng của u và của live.
//
// Trả lượt đã done; lỗi như storeUpload.
func (i *Importer) confirm(ctx context.Context, tx *sql.Tx, u upload, target store.Dir, p packagecontract.Package, live livePackage, now time.Time) (upload, error) {
	stored, err := i.files.Header(target)
	if err != nil {
		return upload{}, err
	}
	merged, err := i.addSignatures(target, stored, p)
	if err != nil {
		return upload{}, err
	}
	u.State, u.PackageID, u.UpdatedAt = uploadDone, live.ID, now
	u.SignaturesAdded = addsKey(live.KeyIDs, merged.KeyIDs)
	// Đặt lại hai cột cuối để bộ nhận diện vừa nhập lại không bị tự xoá (mục 7.2).
	if _, err := tx.ExecContext(ctx, `UPDATE package SET key_ids = $2, was_used = false, superseded_since = NULL WHERE package_id = $1`,
		live.ID, keyNames(merged.KeyIDs)); err != nil {
		return upload{}, fmt.Errorf("ghi chữ ký số mới của gói: %w", err)
	}
	if err := i.recorder.Write(ctx, tx, uploadAudit(u, merged.KeyIDs, packageAudit{})); err != nil {
		return upload{}, err
	}
	return u, saveUpload(ctx, tx, u)
}

// damagedFile băm lại gói đang ở target và trả tên tệp hỏng đầu tiên; rỗng khi mọi tệp tốt.
// p là gói vừa gửi lên, cùng nội dung, nên danh sách tệp của nó là danh sách đúng.
//
// Đọc lỗi thì thử lại đủ số lần rồi coi tệp đó là hỏng. Chỉ trả lỗi khi ctx bị huỷ.
func (i *Importer) damagedFile(ctx context.Context, target store.Dir, p packagecontract.Package) (string, error) {
	// Gói vừa bị khoá lúc khởi động nên đã rời chỗ này, hoặc mất cả thư mục: thử lại không làm nó
	// trở về, nên không chờ như khi đĩa lỗi.
	if present, err := i.files.Exists(target); err == nil && !present {
		return packagecontract.ManifestFileName, nil
	}
	err := i.retryDisk(ctx, func() error {
		stored, err := i.files.Header(target)
		if err != nil {
			return err
		}
		if stored.ContentID() != p.Header.ContentID() {
			return refuse(packagecontract.ReasonHashMismatch, "package.manifest trong kho là của nội dung khác")
		}
		return i.files.Check(ctx, target, p.Manifest.Files)
	})
	file := ""
	if rejected, ok := errors.AsType[*packagecontract.RejectError](err); ok {
		file = rejected.Detail
	} else if broken, ok := errors.AsType[*store.Error](err); ok {
		file = broken.File
	} else {
		return "", err // nil, hoặc ctx bị huỷ.
	}
	if file == "" { // Lỗi ở phần đầu không nêu tên tệp.
		file = packagecontract.ManifestFileName
	}
	i.log.WarnContext(ctx, "băm lại gói trong kho thấy sai", "dir", string(target), "file", file, "err", err)
	return file, nil
}

// moveDamaged dời tệp hỏng file khỏi gói đang ở target, vào thư mục to. Phải dời đi vì lượt
// soát chỉ nhìn cỡ và sẽ tính gói thành dùng được trở lại. Thư mục mà dịch vụ không sửa được
// thì dời cả thư mục, nếu không một gói như vậy không bao giờ nhập lại được. Trả *store.Error.
func (i *Importer) moveDamaged(target store.Dir, file string, to store.Dir) error {
	err := i.files.MoveFile(target, file, to)
	if errors.Is(err, fs.ErrPermission) {
		_, err = i.files.Evict(target, store.Trash(uuid.New()))
	}
	return err
}

// abandon kết thúc một lượt không đưa vào kho được. Trước khi ghi failed, mọi thư mục của
// lượt rời khỏi chỗ Agent tải, và gói cũ đã bị dời đi thì trở về: một lượt đã báo hỏng không
// được để lại gì, và gói cũ vẫn còn dòng của nó.
//
// Trả lỗi khi chưa làm được; lượt còn verifying nên lần xét sau làm lại.
func (i *Importer) abandon(ctx context.Context, id uuid.UUID, why *packagecontract.RejectError) error {
	var out upload
	aside := store.Trash(uuid.New())
	err := i.inStoreLock(ctx, func(tx *sql.Tx) error {
		u, err := lockUpload(ctx, tx, id)
		if err != nil {
			return err
		}
		if u.State != uploadVerifying {
			return nil
		}
		live, err := findLive(ctx, tx, u.Kind, u.Name, u.Version, true)
		if err != nil {
			return err
		}
		keys := i.signers(u) // Đọc trước khi thư mục bị dời đi.
		if err := i.withdraw(ctx, tx, u, live, aside, why); err != nil {
			return err
		}
		out, err = i.fail(ctx, tx, u, keys, why)
		return err
	})
	if err != nil {
		return fmt.Errorf("bỏ lượt tải lên (%s): %w", why.Reason, err)
	}
	if out.State == uploadFailed {
		i.metrics.finished(out)
		i.discard(ctx, aside)
	}
	return nil
}

// signers trả mã khoá đã ký đúng gói của lượt u, cho bản ghi kiểm toán. Không đọc được thì
// trả nil: bản ghi vẫn có mã nội dung để đối chiếu.
func (i *Importer) signers(u upload) []packagecontract.KeyID {
	for _, dir := range []store.Dir{store.Staging(u.ID), store.PackageDir(u.Kind, u.Name, u.Version)} {
		if p, err := i.readPackage(dir, u); err == nil {
			return p.KeyIDs
		}
	}
	return nil
}

// withdraw dời thư mục của lượt u khỏi kho và trả gói cũ về chỗ của nó. tx đang giữ khoá kho
// và khoá dòng của live.
//
// Tham số:
//   - live:  gói đang sống cùng phiên bản; nil khi không có.
//   - aside: chỗ trong .trash cho thư mục của lượt.
//   - why:   vì sao lượt hỏng; Detail là tên tệp khi một tệp sai mã băm.
//
// Trả *store.Error khi không dời được, hoặc lỗi PostgreSQL.
func (i *Importer) withdraw(ctx context.Context, tx *sql.Tx, u upload, live *livePackage, aside store.Dir, why *packagecontract.RejectError) error {
	staging, target := store.Staging(u.ID), store.PackageDir(u.Kind, u.Name, u.Version)
	waiting, err := i.files.Exists(staging)
	if err != nil {
		return err
	}
	replaced := false // Gói cũ đã bị dời sang .trash để nhường chỗ cho lượt này.
	if live != nil {
		if replaced, err = i.files.Exists(store.Trash(live.ID)); err != nil {
			return err
		}
	}
	switch {
	case waiting:
		err = i.files.Move(staging, aside)
	case u.AlreadyStored:
		// Lượt chỉ băm lại gói trong kho, chưa đưa gì vào đó.
	case live == nil || replaced:
		err = i.clearTarget(ctx, u, target, aside, why.Reason)
	case why.Reason == packagecontract.ReasonHashMismatch || why.Reason == packagecontract.ReasonSizeMismatch:
		// Chỗ đích là của gói đang sống, và lần băm vừa rồi thấy tệp của chính nó sai.
		if err = i.moveDamaged(target, why.Detail, aside); err == nil {
			err = i.markMissing(ctx, tx, *live, u.RequestID, why.Detail, i.now())
		}
	}
	if err != nil || !replaced {
		return err
	}
	home := target
	// Gói cũ có thể chỉ có chữ ký số của khoá vừa gỡ: trả nó về chỗ Agent tải thì Agent tải được
	// cho tới khi lượt soát khoá nó. Không đọc được phần đầu thì revoked xét theo dòng.
	old, _ := i.search(live.ManifestSHA256, store.Trash(live.ID))
	if live.condition() == stateLocked || i.revoked(*live, old) {
		home = store.Locked(live.ID)
	}
	err = i.files.Move(store.Trash(live.ID), home)
	if errors.Is(err, fs.ErrExist) {
		return nil // Có người vừa chép gì đó vào chỗ này. Lượt soát chọn giữa hai thư mục.
	}
	return err
}

// clearTarget dọn chỗ đích sau khi lượt u đã đổi chỗ xong ở lần chạy trước mà không vào kho
// được. Không gói đang sống nào sở hữu thư mục ở đó.
//
// Đúng nội dung của lượt thì vào aside để xoá; riêng khi hỏng vì khoá bị gỡ thì vào .locked,
// vì đặt lại khoá là dùng được. Nội dung khác, hoặc phần đầu không đọc được, thì có thể là
// gói của người vận hành đang chép vào: cất ở .locked chứ không xoá. Trả *store.Error.
func (i *Importer) clearTarget(ctx context.Context, u upload, target, aside store.Dir, reason packagecontract.Reason) error {
	present, err := i.files.Exists(target)
	if err != nil || !present {
		return err
	}
	to := store.Locked(uuid.New())
	header, err := i.files.Header(target)
	id := header.ContentID()
	untrusted := reason == packagecontract.ReasonSignature || reason == packagecontract.ReasonWrongKey
	if err == nil && bytes.Equal(id[:], u.ManifestSHA256) && !untrusted {
		to = aside
	}
	moved, err := i.files.Evict(target, to)
	if err != nil {
		return err
	}
	i.log.WarnContext(ctx, "đã dời gói của lượt hỏng khỏi chỗ Agent tải", "upload_id", u.ID, "from", string(target), "to", string(moved))
	return nil
}

// addsKey cho biết now có mã khoá nào mà before chưa có không.
func addsKey(before []string, now []packagecontract.KeyID) bool {
	return slices.ContainsFunc(keyNames(now), func(id string) bool { return !slices.Contains(before, id) })
}

// keyNames đổi mã khoá sang dạng chữ lưu trong cột key_ids.
func keyNames(ids []packagecontract.KeyID) []string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = id.String()
	}
	return out
}
