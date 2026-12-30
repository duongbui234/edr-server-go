package updateservice

// Nhận gói theo phần (06.20 mục 6.1): mở lượt, ghi từng phần vào .staging, hỏi tiến độ và
// huỷ. Phần đầu tiên mang trọn phần đầu của gói, nên gói sai bị từ chối ngay ở đó thay vì
// sau khi đã gửi 1 GB. Việc băm và đưa vào kho nằm ở finish.go.

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/netip"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	auth "github.com/duongbui234/edr-server-go/internal/contract/identityaccesscontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
	"github.com/duongbui234/edr-server-go/internal/updateservice/store"
)

// auditTimeout là hạn ghi kiểm toán một lời từ chối, tách khỏi hạn của yêu cầu gRPC.
const auditTimeout = 5 * time.Second

// ImporterOptions là những thứ Importer cần ngoài hai kho.
type ImporterOptions struct {
	Log          *slog.Logger                // Log của tiến trình.
	Metrics      prometheus.Registerer       // Nơi đăng ký số đo của việc nhập gói.
	Recorder     *audit.Recorder             // Ghi kiểm toán vào database của dịch vụ.
	TrustedKeys  packagecontract.TrustedKeys // Khoá đọc lúc khởi động; không đổi khi đang chạy.
	MinFreeBytes uint64                      // Chỗ phải còn trống trên volume sau khi nhận hết gói.
	Now          func() time.Time            // Đồng hồ: các mốc của lượt và phép kiểm giờ phát hành.
	// Changed được gọi sau mỗi lần commit có đổi dòng nào của bảng package, để các vòng báo chạy ngay
	// thay vì chờ tới phút sau. Hàm này không được chờ: nó có thể chạy trong goroutine Run mà chính vòng
	// báo đang nhờ. nil thì không ai được báo.
	Changed func()
}

// Importer nhận gói từ API Gateway, đưa vào kho, và giữ cho kho khớp với database. Các hàm
// nhận gói chạy trong yêu cầu gRPC; Run là goroutine đổi chỗ thư mục trong kho (một ngoại lệ ghi ở Run).
type Importer struct {
	packages *Packages                   // Dòng của gói và của lượt trong PostgreSQL.
	files    *store.Store                // Volume package-store.
	keys     packagecontract.TrustedKeys // Khoá đang tin.
	server   packagecontract.Version     // Phiên bản EDR Server này, để so với min_server_version.
	minFree  uint64                      // Chỗ phải còn trống.
	recorder *audit.Recorder             // Kiểm toán.
	log      *slog.Logger                // Chi tiết lỗi, thứ không trả cho người gọi.
	metrics  importMetrics               // Số đo.
	now      func() time.Time            // Đồng hồ.
	wake     chan struct{}               // Đánh thức Run. Đệm một phần tử: nhiều lần gọi gộp thành một lượt xét.
	ready    chan struct{}               // Run đóng khi tình trạng các gói đã được tính lại lúc khởi động.
	asks     chan errand                 // Việc nhờ Run làm ngay, từ Sweep và settleRemoval. Không đệm: Run đang bận thì bên nhờ chờ.
	changed  func()                      // ImporterOptions.Changed; không bao giờ nil.

	// Hai trường dưới chỉ goroutine Run dùng nên không cần khoá.
	unowned map[store.Dir]string    // Thư mục còn lại sau lượt soát trước và vì sao, để mỗi cái chỉ ghi log một lần.
	judged  map[store.Dir]judgement // Thư mục đã băm mà không nhận được, để không băm lại khi chưa ai sửa gì.
}

// NewImporter dựng phần nhập gói trên hai kho. Bên gọi chạy Run trong một goroutine; không
// có nó thì lượt đã nhận đủ đứng ở "đang kiểm".
//
// Trả lỗi khi packagecontract.ServerVersion viết sai khuôn, tức là lỗi lúc dựng bản phát
// hành.
func NewImporter(packages *Packages, files *store.Store, options ImporterOptions) (*Importer, error) {
	server, err := packagecontract.ParseVersion(packagecontract.ServerVersion)
	if err != nil {
		return nil, fmt.Errorf("phiên bản của EDR Server: %w", err)
	}
	changed := options.Changed
	if changed == nil {
		changed = func() {}
	}
	return &Importer{
		packages: packages,
		files:    files,
		keys:     options.TrustedKeys,
		server:   server,
		minFree:  options.MinFreeBytes,
		recorder: options.Recorder,
		log:      options.Log,
		metrics:  newImportMetrics(options.Metrics),
		now:      options.Now,
		wake:     make(chan struct{}, 1),
		ready:    make(chan struct{}),
		asks:     make(chan errand),
		changed:  changed,
		judged:   map[store.Dir]judgement{},
	}, nil
}

// inStoreLock là Packages.inStoreLock, cộng việc gọi Changed khi giao dịch có đổi gói nào. Mọi thay đổi
// của bảng package đi qua đây, nên chỗ mới thêm về sau cũng tự báo mà không phải nhớ gọi. Trả lỗi như
// Packages.inStoreLock.
func (i *Importer) inStoreLock(ctx context.Context, work func(tx *sql.Tx) error) error {
	changed := false
	err := i.packages.inStoreLock(ctx, func(tx *sql.Tx) error {
		if err := work(tx); err != nil {
			return err
		}
		// xmin là mã của giao dịch đã ghi ra dòng, nên câu này hỏi: giao dịch này có ghi dòng nào không.
		// Giao dịch chưa ghi gì thì chưa có mã, và phép so với NULL không khớp dòng nào.
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM package WHERE xmin = pg_current_xact_id_if_assigned()::xid)`).
			Scan(&changed); err != nil {
			return fmt.Errorf("xem giao dịch có đổi gói nào: %w", err)
		}
		return nil
	})
	// Báo cả khi commit trả lỗi: đứt kết nối đúng lúc đó thì không biết đã ghi hay chưa, và một lượt báo
	// thừa thì vô hại.
	if changed {
		i.changed()
	}
	return err
}

// TrustedRuleKeys trả mã các khoá đang tin của gói luật, dạng 16 ký tự hex, rỗng khi không có
// khoá nào. Vòng báo Detection engine (rule_sync.go) gửi danh sách này ở mọi lượt, để bên đó không
// áp dụng một gói đã nhận mà khoá ký vừa bị gỡ (06.20 mục 7.3 và 8.3). Không đổi khi dịch vụ
// đang chạy, nên gọi từ goroutine nào cũng được.
func (i *Importer) TrustedRuleKeys() []string {
	return keyIDs(i.keys, packagecontract.KindRules)
}

// caller là người gọi đã kiểm: đúng Administrator, có phạm vi toàn bộ nhóm.
type caller struct {
	ID   uuid.UUID  // Tài khoản, từ phiên đã xác thực.
	Name string     // Tên đăng nhập, để hiện trên trang và ở kiểm toán.
	IP   netip.Addr // IP do API Gateway quan sát.
}

// begin mở một lượt tải lên. fileName và size do trình duyệt khai và đã qua phép kiểm khuôn;
// request là mã yêu cầu HTTP, lưu lại cho kiểm toán lúc gói vào kho.
//
// Trả lượt vừa mở; FAILED_PRECONDITION PACKAGE_UPLOAD_ACTIVE khi đang có lượt khác; lỗi
// PostgreSQL.
func (i *Importer) begin(ctx context.Context, who caller, request uuid.UUID, fileName string, size int64) (upload, error) {
	// Lượt soát chỉ chạy mỗi phút; xét ở đây nữa để lượt bỏ quên không chặn người đang bấm.
	if err := i.expireIdle(ctx); err != nil {
		return upload{}, err
	}
	now := i.now()
	u := upload{
		ID:            uuid.New(),
		FileName:      fileName,
		Size:          size,
		State:         uploadReceiving,
		CreatedBy:     who.ID,
		CreatedByName: who.Name,
		CreatedByIP:   who.IP,
		RequestID:     request,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	err := i.packages.insertUpload(ctx, u)
	if errors.Is(err, errUploadActive) {
		return upload{}, rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.ReasonUploadActive, "đang có một lượt tải lên khác")
	}
	return u, err
}

// errNotCreator: người gọi không phải người mở lượt. Tách riêng để cổng gRPC ghi kiểm toán.
var errNotCreator = errors.New("chỉ người mở lượt mới gửi tiếp được")

// append ghi một phần của gói. Cả việc ghi tệp nằm trong lúc giữ khoá dòng của lượt, nên hai
// yêu cầu cùng lúc chạy lần lượt, và yêu cầu sau rơi vào trường hợp gửi lại.
//
// Tham số:
//   - who:    người gọi; phải là người mở lượt.
//   - id:     lượt đang nhận.
//   - offset: vị trí của byte đầu tiên trong cả tệp, do trình duyệt khai.
//   - data:   các byte của phần này.
//
// Trả lượt sau khi ghi. Gói bị từ chối không phải là lỗi: lượt trả về ở tình trạng failed kèm
// mã. Lỗi: errUploadNotFound; errNotCreator; ABORTED PACKAGE_UPLOAD_OFFSET kèm số byte đã
// nhận; INVALID_ARGUMENT PACKAGE_PART_SIZE; FAILED_PRECONDITION PACKAGE_UPLOAD_CLOSED hoặc
// PACKAGE_STORE_FULL; lỗi khác là lỗi kho, và lượt giữ nguyên để gửi lại.
func (i *Importer) append(ctx context.Context, who caller, id uuid.UUID, offset uint64, data []byte) (upload, error) {
	var out upload
	err := i.packages.inTx(ctx, func(tx *sql.Tx) error {
		u, err := lockUpload(ctx, tx, id)
		if err != nil {
			return err
		}
		if u.CreatedBy != who.ID {
			return errNotCreator
		}
		size := int64(len(data))
		// Chỉ đổi sang int64 khi vị trí nằm trong tệp, để số quá lớn không thành số âm.
		position := int64(-1)
		if offset <= uint64(u.Size) { // #nosec G115 -- CHECK của bảng giữ Size dương
			position = int64(offset) // #nosec G115 -- vừa so với Size
		}
		// Gửi lại phần vừa nhận: không ghi gì, trả tình trạng hiện tại, kể cả khi lượt đã sang
		// bước kiểm hoặc đã xong. Lượt hỏng hay bị huỷ thì báo đã đóng để trang đọc lại lý do.
		if u.isResend(position, size) && (u.active() || u.State == uploadDone) {
			out = u
			return nil
		}
		switch {
		case u.State != uploadReceiving:
			return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.ReasonUploadClosed, "lượt tải lên không còn nhận dữ liệu")
		case position != u.Received:
			return rpcerr.NewMetadata(codes.Aborted, contract.Domain, contract.ReasonUploadOffset, "phần gửi lên không nối tiếp chỗ đã nhận",
				map[string]string{contract.OffsetMetadata: strconv.FormatInt(u.Received, 10)})
		case size != u.nextPart():
			return rpcerr.New(codes.InvalidArgument, contract.Domain, contract.ReasonPartSize,
				fmt.Sprintf("phần này phải dài %d byte", u.nextPart()))
		}
		out, err = i.receive(ctx, tx, u, data)
		return err
	})
	if err != nil {
		return upload{}, err
	}
	switch out.State {
	case uploadVerifying:
		i.notify()
	case uploadFailed:
		i.metrics.finished(out)
		i.discard(ctx, store.Staging(id))
	}
	return out, nil
}

// receive xét và ghi một phần đúng chỗ, đúng cỡ. tx đang giữ khoá dòng của u.
//
// Trả lượt sau khi ghi, có thể đã failed. Lỗi trả về nghĩa là giao dịch bị huỷ và lượt giữ
// nguyên: hết chỗ, hoặc kho lỗi.
func (i *Importer) receive(ctx context.Context, tx *sql.Tx, u upload, data []byte) (upload, error) {
	first := u.Received == 0
	var p packagecontract.Package
	var accepted verdict
	var err error
	if first {
		p, accepted, err = i.inspect(ctx, tx, &u, data)
	} else {
		// Kiểm lại chữ ký số ở mỗi phần: dịch vụ có thể vừa khởi động lại với một khoá đã gỡ.
		p, err = i.staged(u)
	}
	if err != nil {
		return i.rejectPart(ctx, tx, u, p.KeyIDs, err)
	}
	// Kiểm chỗ trống trước mỗi phần, vì một lượt kéo dài hàng giờ và PostgreSQL có thể ghi vào
	// cùng đĩa trong lúc đó. Gói đang có sẵn và dùng được thì phần đầu tiên không bị kiểm:
	// thường chỉ thêm chữ ký số.
	if !first || accepted.Stored == nil || accepted.Stored.State != stateAvailable {
		if err := i.checkSpace(uint64(u.Size - u.Received)); err != nil { // #nosec G115 -- CHECK giữ Received <= Size
			return upload{}, err
		}
	}
	content, position := data, u.Received-p.Header.Size() // Phần đầu của gói không nằm trong nội dung các tệp.
	if first {
		content, position = data[p.Header.Size():], 0
		header, err := p.Header.Encode()
		if err != nil {
			return upload{}, fmt.Errorf("ghi lại phần đầu của gói: %w", err)
		}
		if err := i.files.Create(store.Staging(u.ID), header, p.Manifest.Files); err != nil {
			return i.rejectPart(ctx, tx, u, p.KeyIDs, err)
		}
	}
	if err := i.files.Write(store.Staging(u.ID), p.Manifest.Files, position, content); err != nil {
		return i.rejectPart(ctx, tx, u, p.KeyIDs, err)
	}
	u.Received += int64(len(data))
	u.UpdatedAt = i.now()
	if u.full() || accepted.Recheck {
		u.State, u.AlreadyStored = uploadVerifying, accepted.Recheck
	}
	return u, saveUpload(ctx, tx, u)
}

// inspect kiểm phần đầu tiên theo đúng thứ tự của mục 6.1: chữ ký số và luật của manifest,
// giờ phát hành, phiên bản server, cỡ tệp, rồi luật nhận gói của kho. Không đọc gì từ
// manifest trước khi một chữ ký số đúng.
//
// u được điền loại gói, phiên bản và giờ phát hành ngay khi chữ ký số đúng, để trang hiện
// được kể cả khi gói bị từ chối ở luật đứng sau.
//
// Trả gói đã kiểm và kết quả xét kho; *packagecontract.RejectError khi gói bị từ chối; lỗi
// khác là lỗi PostgreSQL.
func (i *Importer) inspect(ctx context.Context, tx *sql.Tx, u *upload, data []byte) (packagecontract.Package, verdict, error) {
	header, err := packagecontract.ReadHeader(bytes.NewReader(data))
	if err != nil {
		return packagecontract.Package{}, verdict{}, err
	}
	p, err := header.Verify(i.keys)
	if err != nil {
		return packagecontract.Package{}, verdict{}, err
	}
	u.describe(p)
	if err := p.Manifest.CheckReleaseTime(i.now()); err != nil {
		return p, verdict{}, err
	}
	if err := p.Manifest.CheckServerVersion(i.server); err != nil {
		return p, verdict{}, err
	}
	if want := header.Size() + p.Manifest.ContentSize(); want != u.Size {
		return p, verdict{}, refuse(packagecontract.ReasonSizeMismatch, "tệp dài %d byte, manifest cho biết phải dài %d", u.Size, want)
	}
	accepted, err := decide(ctx, tx, i.keys, p, false)
	return p, accepted, err
}

// staged đọc lại gói đang nhận dở từ .staging và kiểm chữ ký số của nó.
//
// Trả *packagecontract.RejectError khi không còn khoá nào tin gói này, hoặc phần đầu trên đĩa
// không còn là phần đầu đã nhận; *store.Error khi không đọc được.
func (i *Importer) staged(u upload) (packagecontract.Package, error) {
	header, err := i.files.Header(store.Staging(u.ID))
	if err != nil {
		return packagecontract.Package{}, err
	}
	if id := header.ContentID(); !bytes.Equal(id[:], u.ManifestSHA256) {
		return packagecontract.Package{}, &packagecontract.RejectError{Reason: packagecontract.ReasonHashMismatch,
			Detail: packagecontract.ManifestFileName, Message: "phần đầu của gói trên đĩa khác phần đã nhận"}
	}
	return header.Verify(i.keys)
}

// rejectPart đổi lỗi khi nhận một phần thành kết quả đúng của nó:
//   - gói bị từ chối, hoặc chỗ nhận đã mất cùng các phần trước: lượt failed, trả nil;
//   - đĩa đầy: FAILED_PRECONDITION PACKAGE_STORE_FULL, lượt giữ nguyên;
//   - lỗi khác: trả nguyên để cổng gRPC báo UNAVAILABLE và Console gửi lại.
func (i *Importer) rejectPart(ctx context.Context, tx *sql.Tx, u upload, keys []packagecontract.KeyID, err error) (upload, error) {
	if store.IsFull(err) {
		return upload{}, storeFull()
	}
	rejected, ok := errors.AsType[*packagecontract.RejectError](err)
	if _, broken := errors.AsType[*store.Error](err); broken && u.Received > 0 && errors.Is(err, fs.ErrNotExist) {
		rejected, ok = &packagecontract.RejectError{Reason: contract.ReasonStoreFailed, Message: err.Error()}, true
	}
	if !ok {
		return upload{}, err
	}
	return i.fail(ctx, tx, u, keys, rejected)
}

// fail kết thúc một lượt với lý do từ chối, cùng bản ghi kiểm toán trong tx. Trả lượt đã
// failed; lỗi khi PostgreSQL không ghi được.
func (i *Importer) fail(ctx context.Context, tx *sql.Tx, u upload, keys []packagecontract.KeyID, why *packagecontract.RejectError) (upload, error) {
	i.log.WarnContext(ctx, "từ chối gói", "upload_id", u.ID, "err", why)
	u.State, u.ErrorCode, u.ErrorDetail = uploadFailed, string(why.Reason), why.Detail
	u.AlreadyStored, u.SignaturesAdded = false, false
	u.UpdatedAt = i.now()
	if err := i.recorder.Write(ctx, tx, uploadAudit(u, keys, packageAudit{})); err != nil {
		return upload{}, err
	}
	return u, saveUpload(ctx, tx, u)
}

// checkSpace kiểm rằng ghi thêm remaining byte thì volume vẫn còn trống mức phải giữ (Đ11).
// Đĩa đầy kéo PostgreSQL và Redpanda cùng máy dừng theo. Trả FAILED_PRECONDITION
// PACKAGE_STORE_FULL khi không đủ; *store.Error khi không đọc được chỗ trống.
func (i *Importer) checkSpace(remaining uint64) error {
	free, err := i.files.FreeBytes()
	if err != nil {
		return err
	}
	if free < i.minFree || free-i.minFree < remaining { // Trừ sau khi so, để số không dấu không tràn.
		return storeFull()
	}
	return nil
}

// storeFull là lỗi hết chỗ. Lượt giữ nguyên: dọn đĩa xong thì gửi tiếp được.
func storeFull() error {
	return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.ReasonStoreFull, "kho gói hết chỗ")
}

// cancel huỷ một lượt đang nhận. Mọi Administrator có phạm vi toàn bộ đều huỷ được, vì một
// lượt bỏ dở chặn mọi lượt khác. request là mã yêu cầu của lần huỷ.
//
// Trả lượt đã huỷ; errUploadNotFound; FAILED_PRECONDITION PACKAGE_UPLOAD_CLOSED khi lượt đã
// kết thúc hoặc đang kiểm, lúc đó gói có thể đang vào kho.
func (i *Importer) cancel(ctx context.Context, who caller, request, id uuid.UUID) (upload, error) {
	var out upload
	err := i.packages.inTx(ctx, func(tx *sql.Tx) error {
		u, err := lockUpload(ctx, tx, id)
		if err != nil {
			return err
		}
		if u.State != uploadReceiving {
			return rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.ReasonUploadClosed, "lượt tải lên không còn huỷ được")
		}
		u.State, u.UpdatedAt = uploadCancelled, i.now()
		event := uploadAudit(u, nil, packageAudit{})
		// Người huỷ có thể không phải người mở lượt.
		event.Action, event.ActorID, event.ActorIP, event.RequestID = auditUploadCancel, who.ID.String(), who.IP, request
		if err := i.recorder.Write(ctx, tx, event); err != nil {
			return err
		}
		out = u
		return saveUpload(ctx, tx, u)
	})
	if err != nil {
		return upload{}, err
	}
	i.metrics.finished(out)
	i.discard(ctx, store.Staging(id))
	return out, nil
}

// failRevoked kết thúc lượt đang nhận mà không khoá nào còn tin gói của nó, thay vì chờ tới phần
// kế tiếp (06.20 mục 7.3): lượt như vậy không vào kho được nữa mà vẫn chặn mọi lượt khác. Chỉ có
// thể xảy ra sau khi dịch vụ chạy lại với một khoá đã gỡ, vì khoá được đọc một lần. Trả lỗi của
// PostgreSQL.
func (i *Importer) failRevoked(ctx context.Context) error {
	u, err := i.packages.receiving(ctx)
	if errors.Is(err, errUploadNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	why := i.revokedUpload(u) // Đọc trước, không giữ khoá dòng: thường thì không có gì phải làm.
	if why == nil {
		return nil
	}
	var out upload
	err = i.packages.inTx(ctx, func(tx *sql.Tx) error {
		current, err := lockUpload(ctx, tx, u.ID)
		if errors.Is(err, errUploadNotFound) || err == nil && current.State != uploadReceiving {
			return nil // Có người vừa huỷ, hoặc phần kế tiếp vừa bị từ chối vì cùng lý do.
		}
		if err != nil {
			return err
		}
		out, err = i.fail(ctx, tx, current, nil, why)
		return err
	})
	if err != nil {
		return fmt.Errorf("bỏ lượt %s có khoá ký đã gỡ: %w", u.ID, err)
	}
	if out.State == uploadFailed {
		i.metrics.finished(out)
		i.discard(ctx, store.Staging(out.ID))
	}
	return nil
}

// expireIdle huỷ lượt đã quá uploadIdleLimit không có phần mới, trả lại chỗ trên đĩa và để
// người khác nhập được. Bản ghi kiểm toán đứng tên người mở lượt, vì đó là kết cục của lần
// nhập của họ. Trả lỗi của PostgreSQL.
func (i *Importer) expireIdle(ctx context.Context) error {
	// Đọc không khoá trước: phần đang ghi giữ khoá dòng tới hết yêu cầu, và lượt như vậy thì
	// không đứng yên, nên không có gì phải chờ nó.
	stale, err := i.packages.receiving(ctx)
	if errors.Is(err, errUploadNotFound) || err == nil && !stale.idle(i.now()) {
		return nil
	}
	if err != nil {
		return err
	}
	var out upload
	err = i.packages.inTx(ctx, func(tx *sql.Tx) error {
		u, err := lockUpload(ctx, tx, stale.ID)
		if errors.Is(err, errUploadNotFound) || err == nil && !u.idle(i.now()) {
			return nil // Vừa có phần mới, hoặc bên khác vừa cho hết hạn.
		}
		if err != nil {
			return err
		}
		u.State, u.UpdatedAt = uploadExpired, i.now()
		if err := i.recorder.Write(ctx, tx, uploadAudit(u, nil, packageAudit{})); err != nil {
			return err
		}
		out = u
		return saveUpload(ctx, tx, u)
	})
	if err != nil {
		return fmt.Errorf("cho lượt %s hết hạn: %w", stale.ID, err)
	}
	if out.State == uploadExpired {
		i.log.InfoContext(ctx, "lượt tải lên hết hạn vì quá lâu không có phần mới", "upload_id", out.ID, "received_bytes", out.Received)
		i.metrics.finished(out)
		i.discard(ctx, store.Staging(out.ID))
	}
	return nil
}

// refused ghi kiểm toán một việc bị từ chối vì thiếu quyền mà Identity & Access không thấy
// được: thiếu phạm vi toàn bộ nhóm, hoặc gửi vào lượt của người khác (06.20 mục 10).
//
// action là việc đã thử; object là mã lượt tải lên, hoặc mã gói khi việc đó là xoá; rỗng khi chưa có.
// Không ghi được thì vẫn từ chối; Recorder đã ghi log và đếm.
func (i *Importer) refused(ctx context.Context, who caller, request uuid.UUID, action, object string) {
	// Trình duyệt bỏ yêu cầu giữa chừng cũng không xoá được dấu vết.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), auditTimeout)
	defer cancel()
	objectType := auditUploadObject
	if action == auditRemove {
		objectType = auditPackageObject
	}
	_ = i.recorder.Record(ctx, i.packages.db, audit.Event{
		OccurredAt: i.now(),         // Giờ từ chối.
		EventType:  auditEventType,  // Như mọi việc trên kho gói.
		ActorType:  "user",          // Người dùng đã đăng nhập.
		ActorID:    who.ID.String(), // Tài khoản.
		ActorIP:    who.IP,          // IP.
		Action:     action,          // Việc đã thử.
		ObjectType: objectType,      // Lượt tải lên, hoặc gói trong kho.
		ObjectID:   object,          // Rỗng khi chưa mở được lượt nào.
		Outcome:    "failure",       // Không có gì thay đổi.
		ReasonCode: auth.Forbidden,  // Cùng mã với API.
		RequestID:  request,         // Lượt HTTP.
	})
}

// notify đánh thức Run. Không chờ: Run đang bận thì tín hiệu nằm trong đệm và được xét ngay
// sau đó.
func (i *Importer) notify() {
	select {
	case i.wake <- struct{}{}:
	default: // Đã có một tín hiệu đang chờ.
	}
}

// discard xoá thư mục không còn dùng sau khi database đã ghi xong. Xoá lỗi thì chỉ ghi log:
// thư mục nằm ở chỗ Agent không tải được, và lượt soát xoá lại sau.
func (i *Importer) discard(ctx context.Context, dirs ...store.Dir) {
	for _, dir := range dirs {
		if err := i.files.Remove(dir); err != nil {
			i.log.WarnContext(ctx, "chưa xoá được thư mục đã bỏ trong kho gói", "dir", string(dir), "err", err)
		}
	}
}

// isPublic cho biết err đã là lỗi gRPC dành cho người gọi, không cần đổi nữa.
func isPublic(err error) bool {
	_, ok := status.FromError(err)
	return ok
}
