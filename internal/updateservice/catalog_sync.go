package updateservice

// Vòng báo cho Agent Management (06.20 mục 8.1 và 8.4). Agent Management giữ danh mục các phiên bản mà
// Administrator chọn làm đích được, và là bên quyết một phiên bản có được xoá hay không. Vòng này là nơi
// duy nhất gọi nó. Mỗi lượt gửi lại toàn bộ danh sách, nên mất một lượt, hay khôi phục database ở bên
// nào, cũng tự khớp lại ở lượt sau. Gói luật do vòng báo của Detection engine lo.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	amcontract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

const (
	// syncInterval là nhịp báo khi không có gì thay đổi.
	syncInterval = 60 * time.Second
	// catalogCallTimeout là hạn của mỗi lời gọi. Mọi RetirePackage của một lượt chạy cùng lúc trong một
	// hạn này, nên một gói không xoá được chỉ làm danh sách tới chậm chừng đó.
	catalogCallTimeout = 5 * time.Second
	// overdueAfter: quá thời gian này chưa báo được thì trang hiện cảnh báo, và hai lượt báo cách nhau quá
	// chừng này thì không còn là "liên tục".
	overdueAfter = 5 * time.Minute
	// supersededFor là thời gian bộ nhận diện phải bị thay thế liên tục trước khi tự xoá, để Máy đang tải
	// dở kịp nhận yêu cầu mới.
	supersededFor = time.Hour

	// receiverAgentManagement là tên bên nhận trong bảng package_sync và nhãn của số đo.
	receiverAgentManagement = "agent_management"
)

// CatalogSyncOptions là những thứ vòng báo cần ngoài kho và Agent Management.
type CatalogSyncOptions struct {
	Log     *slog.Logger          // Log của tiến trình.
	Metrics prometheus.Registerer // Nơi đăng ký số đo tuổi của lần báo gần nhất.
	Now     func() time.Time      // Đồng hồ: tính "quá 5 phút" và "liên tục 1 giờ".
}

// CatalogSync là vòng báo. Dựng nó trước Importer, vì ImporterOptions.Changed gọi Wake của nó.
type CatalogSync struct {
	packages *Packages                      // Danh sách gói, và nơi ghi câu trả lời.
	catalog  am.PackageCatalogServiceClient // Agent Management.
	log      *slog.Logger                   // Log của tiến trình.
	now      func() time.Time               // Đồng hồ.
	wake     chan struct{}                  // Có gói vừa đổi. Đệm một phần tử: nhiều lần gọi gộp thành một lượt.
	age      *syncAge                       // Lần báo được gần nhất của tiến trình này.
}

// NewCatalogSync dựng vòng báo; bên gọi chạy Run trong một goroutine. catalog là kết nối tới Agent
// Management; chưa nối được thì mỗi lượt báo tự lỗi và lượt sau thử lại.
func NewCatalogSync(packages *Packages, catalog am.PackageCatalogServiceClient, options CatalogSyncOptions) *CatalogSync {
	return &CatalogSync{
		packages: packages,
		catalog:  catalog,
		log:      options.Log,
		now:      options.Now,
		wake:     make(chan struct{}, 1),
		age:      newSyncAge(options.Metrics, receiverAgentManagement, options.Now),
	}
}

// Wake nhờ vòng báo chạy ngay. Không chờ. Đang có lượt chạy thì sau nó có thêm một lượt nữa, vì lượt đang
// chạy có thể đã đọc danh sách trước thay đổi này.
func (c *CatalogSync) Wake() {
	select {
	case c.wake <- struct{}{}:
	default: // Đã có một tín hiệu đang chờ.
	}
}

// Overdue cho biết đã quá 5 phút chưa báo được, tính từ lần báo được gần nhất hoặc từ lúc dịch vụ khởi
// động. Lúc đó gói mới nhập chưa chọn làm đích được.
func (c *CatalogSync) Overdue() bool { return c.age.get() > overdueAfter }

// Run báo ngay, mỗi 60 giây, và mỗi khi có người gọi Wake, tới khi ctx bị huỷ.
//
// importer là phần giữ kho: mỗi lượt nhờ goroutine Importer.Run soát kho và làm nốt việc xoá, nên
// Importer.Run phải đang chạy.
func (c *CatalogSync) Run(ctx context.Context, importer *Importer) {
	ticker := time.NewTicker(syncInterval)
	defer ticker.Stop()
	for {
		if err := c.Report(ctx, importer); err != nil && ctx.Err() == nil {
			c.log.WarnContext(ctx, "chưa báo được danh sách gói cho Agent Management, sẽ báo lại", "after", syncInterval, "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-c.wake:
		case <-ticker.C:
		}
	}
}

// Report là một lượt báo: hỏi về các gói đang xoá, soát kho, gửi danh sách, rồi xét việc tự xoá. Run gọi hàm
// này; test gọi thẳng khi không chạy Run, để biết chắc một lượt đã xong. Hai lượt không được chạy cùng lúc.
//
// Trả lỗi khi danh sách chưa tới được Agent Management. Một gói không xoá được không phải là lỗi của lượt:
// nó chỉ được ghi log, và danh sách vẫn được gửi.
func (c *CatalogSync) Report(ctx context.Context, importer *Importer) error {
	if err := c.retire(ctx, importer); err != nil {
		return err
	}
	// Soát trước khi đọc danh sách. Sau khi database được khôi phục, kho có thể còn gói mà database không
	// biết; gửi danh sách thiếu gói đó thì Agent Management bỏ mất một phiên bản vẫn còn tệp.
	if err := importer.Sweep(ctx); err != nil {
		return fmt.Errorf("soát kho trước khi báo: %w", err)
	}
	rows, err := c.packages.catalogRows(ctx)
	if err != nil {
		return err
	}
	req := &am.SyncPackagesRequest{}
	for _, row := range rows {
		if row.usable() {
			req.Packages = append(req.Packages, row.message())
		}
	}
	call, cancel := context.WithTimeout(ctx, catalogCallTimeout)
	defer cancel()
	answer, err := c.catalog.SyncPackages(call, req, grpc.WaitForReady(true))
	if err != nil {
		return fmt.Errorf("gửi danh sách %d gói: %w", len(req.Packages), err)
	}
	superseded, err := c.record(ctx, rows, answer.GetStatuses())
	if err != nil {
		return err
	}
	c.age.reset()
	for _, id := range superseded {
		if err := importer.retireSuperseded(ctx, id); err != nil {
			return fmt.Errorf("tự xoá bộ nhận diện đã bị thay thế: %w", err)
		}
	}
	return nil
}

// retire hỏi Agent Management về mọi gói đang xoá, rồi nhờ importer làm theo từng câu trả lời.
//
// Các lời gọi chạy cùng lúc và chung một hạn, nên có bao nhiêu gói kẹt cũng chỉ mất chừng đó. Không có câu
// trả lời thì gói đứng nguyên ở removing và lượt sau hỏi lại. Chỉ trả lỗi khi không đọc được các gói đang
// xoá, hoặc ctx bị huỷ.
func (c *CatalogSync) retire(ctx context.Context, importer *Importer) error {
	removing, err := c.packages.removing(ctx)
	if err != nil || len(removing) == 0 {
		return err
	}
	answers := make([]error, len(removing))
	call, cancel := context.WithTimeout(ctx, catalogCallTimeout)
	defer cancel()
	var asking sync.WaitGroup
	for n, p := range removing {
		asking.Go(func() {
			// WaitForReady: Agent Management vừa khởi động lại thì chờ nối xong trong hạn, thay vì lỗi ngay
			// rồi để người bấm Xoá chờ thêm một phút.
			_, answers[n] = c.catalog.RetirePackage(call, &am.RetirePackageRequest{Kind: catalogKind(p.Kind), Version: p.Version}, grpc.WaitForReady(true))
		})
	}
	asking.Wait()
	for n, p := range removing {
		verdict, answered := c.verdict(ctx, p, answers[n])
		if !answered {
			continue
		}
		if err := importer.settleRemoval(ctx, verdict); err != nil && ctx.Err() == nil {
			c.log.WarnContext(ctx, "chưa làm nốt được việc xoá gói, sẽ làm lại", "package_id", p.ID, "after", syncInterval, "err", err)
		}
	}
	return ctx.Err()
}

// verdict đổi kết quả của RetirePackage về gói p sang việc phải làm, theo bảng ở mục 8.4. Trả false khi
// chưa có câu trả lời: mất kết nối, quá hạn, hoặc Agent Management đang lỗi kho.
func (c *CatalogSync) verdict(ctx context.Context, p livePackage, err error) (removal, bool) {
	switch {
	case err == nil:
		return removal{ID: p.ID}, true
	case status.Code(err) == codes.FailedPrecondition && rpcerr.Reason(err) == amcontract.PackageInUse:
		return removal{ID: p.ID, Refused: contract.ReasonPackageInUse}, true
	case status.Code(err) == codes.InvalidArgument:
		// Hai dịch vụ hiểu hợp đồng khác nhau. Gọi lại cũng vậy, nên không để gói kẹt mãi ở "Đang xoá".
		c.log.ErrorContext(ctx, "Agent Management không hiểu yêu cầu xoá gói", "package_id", p.ID, "kind", string(p.Kind), "version", p.Version, "err", err)
		return removal{ID: p.ID, Refused: contract.ReasonCatalogRejected}, true
	}
	if ctx.Err() == nil { // Dịch vụ đang dừng thì lỗi chỉ là do huỷ.
		c.log.WarnContext(ctx, "chưa hỏi được Agent Management về gói đang xoá, sẽ hỏi lại", "package_id", p.ID, "after", syncInterval, "err", err)
	}
	return removal{}, false
}

// record ghi câu trả lời của SyncPackages: mỗi gói đang được dùng vào việc gì, bộ nhận diện bị thay thế từ
// bao giờ, và giờ báo được.
//
// rows là các gói lúc đọc danh sách. Chỉ ghi vào đúng các dòng đó: gói vừa nhập trong lúc chờ câu trả lời
// có package_id khác và chưa được hỏi tới. Trả mã các bộ nhận diện đã tới lúc tự xoá; lỗi của PostgreSQL.
//
// Không đi qua Importer.inStoreLock: các cột này không đổi danh sách gói, nên không cần thêm một lượt báo.
func (c *CatalogSync) record(ctx context.Context, rows []catalogRow, statuses []*am.CatalogPackageStatus) ([]uuid.UUID, error) {
	type key struct {
		kind    am.CatalogPackageKind
		version string
	}
	answers := make(map[key]*am.CatalogPackageStatus, len(statuses))
	for _, s := range statuses {
		answers[key{s.GetKind(), s.GetVersion()}] = s
	}
	asked := make(map[uuid.UUID]*am.CatalogPackageStatus, len(rows)) // nil: không ai dùng.
	for _, row := range rows {
		asked[row.ID] = answers[key{catalogKind(row.Kind), row.Version}]
	}
	now := c.now()
	var due []uuid.UUID
	err := c.packages.inTx(ctx, func(tx *sql.Tx) error {
		var last sql.Null[time.Time]
		if err := tx.QueryRowContext(ctx, `SELECT synced_at FROM package_sync WHERE receiver = $1`, receiverAgentManagement).Scan(&last); err != nil {
			return fmt.Errorf("đọc giờ báo gần nhất: %w", err)
		}
		// Giữ các dòng tới hết giao dịch, để lượt nhập lại đúng gói (đặt was_used về false) không chen
		// vào giữa lúc đọc và lúc ghi.
		usages, err := lockUsages(ctx, tx)
		if err != nil {
			return err
		}
		for _, before := range usages {
			answer, known := asked[before.ID]
			if !known {
				continue
			}
			after := before.next(answer, last, now)
			if after.Superseded.Valid && now.Sub(after.Superseded.V) >= supersededFor {
				due = append(due, before.ID)
			}
			if after.equal(before) {
				continue
			}
			if _, err := tx.ExecContext(ctx, `UPDATE package SET uses = $2, was_used = $3, superseded_since = $4 WHERE package_id = $1`,
				after.ID, []string(after.Uses), after.WasUsed, after.Superseded); err != nil {
				return fmt.Errorf("ghi việc dùng gói: %w", err)
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE package_sync SET synced_at = $2 WHERE receiver = $1`, receiverAgentManagement, now); err != nil {
			return fmt.Errorf("ghi giờ báo: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return due, nil
}

// packageUsage là phần của dòng package mà câu trả lời của Agent Management quyết định.
type packageUsage struct {
	ID         uuid.UUID           // Lần nhập.
	Uses       textArray           // Đang được dùng vào việc gì, xếp theo chữ.
	WasUsed    bool                // Lần nhập này từng được thấy là đang dùng.
	Superseded sql.Null[time.Time] // Bị thay thế liên tục từ lúc nào.
}

// next tính packageUsage sau một lượt báo.
//
// Tham số:
//   - answer: câu trả lời cho phiên bản này; nil khi không ai dùng.
//   - last:   giờ của lượt báo được trước đó.
//   - now:    giờ của lượt này.
//
// "Liên tục" là lượt nào cũng thấy. Hai lượt cách nhau quá 5 phút, hay một mốc nằm ở tương lai, thì tính lại
// từ đầu: dịch vụ vừa dừng lâu hoặc đồng hồ vừa nhảy, nên không biết ở giữa có ai dùng gói không.
func (u packageUsage) next(answer *am.CatalogPackageStatus, last sql.Null[time.Time], now time.Time) packageUsage {
	out := packageUsage{ID: u.ID, Uses: useNames(answer.GetUses()), WasUsed: u.WasUsed}
	if len(out.Uses) > 0 {
		out.WasUsed = true
	}
	// Chưa từng được dùng thì không tự xoá: có thể người dùng vừa nhập lại bản cũ để phát hành lần nữa.
	if !answer.GetSuperseded() || len(out.Uses) > 0 || !out.WasUsed {
		return out
	}
	out.Superseded = u.Superseded
	broken := !last.Valid || now.Before(last.V) || now.Sub(last.V) > overdueAfter
	if !u.Superseded.Valid || broken || now.Before(u.Superseded.V) {
		out.Superseded = sql.Null[time.Time]{V: now, Valid: true}
	}
	return out
}

// equal cho biết hai giá trị ghi ra cùng một dòng.
func (u packageUsage) equal(other packageUsage) bool {
	return slices.Equal(u.Uses, other.Uses) && u.WasUsed == other.WasUsed &&
		u.Superseded.Valid == other.Superseded.Valid && u.Superseded.V.Equal(other.Superseded.V)
}

// useNames đổi câu trả lời sang các tên trong cột uses, không trùng và xếp theo chữ. Không ai dùng thì là
// mảng rỗng, không phải nil, vì cột không nhận NULL.
func useNames(uses []am.CatalogPackageUse) textArray {
	names := textArray{}
	for _, use := range uses {
		if use == am.CatalogPackageUse_CATALOG_PACKAGE_USE_UNSPECIFIED {
			continue // Hợp đồng ghi: không dùng.
		}
		names = append(names, contract.UseName(packageUse(use)))
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// packageUse đổi việc dùng gói từ hợp đồng của Agent Management sang hợp đồng của dịch vụ này. Việc mà bản
// này chưa biết thành UNSPECIFIED, nhưng vẫn được tính là đang dùng.
func packageUse(use am.CatalogPackageUse) updatev1.PackageUseKind {
	switch use {
	case am.CatalogPackageUse_CATALOG_PACKAGE_USE_TARGET:
		return updatev1.PackageUseKind_PACKAGE_USE_KIND_TARGET
	case am.CatalogPackageUse_CATALOG_PACKAGE_USE_RELEASED:
		return updatev1.PackageUseKind_PACKAGE_USE_KIND_RELEASED
	case am.CatalogPackageUse_CATALOG_PACKAGE_USE_TRIAL:
		return updatev1.PackageUseKind_PACKAGE_USE_KIND_TRIAL
	case am.CatalogPackageUse_CATALOG_PACKAGE_USE_PREVIOUS:
		return updatev1.PackageUseKind_PACKAGE_USE_KIND_PREVIOUS
	default:
		return updatev1.PackageUseKind_PACKAGE_USE_KIND_UNSPECIFIED
	}
}

// catalogKind đổi loại gói sang giá trị của danh mục. Bên gọi chỉ đưa gói Agent và bộ nhận diện.
func catalogKind(kind packagecontract.Kind) am.CatalogPackageKind {
	switch kind {
	case packagecontract.KindAgent:
		return am.CatalogPackageKind_CATALOG_PACKAGE_KIND_AGENT
	case packagecontract.KindContent:
		return am.CatalogPackageKind_CATALOG_PACKAGE_KIND_CONTENT
	default:
		return am.CatalogPackageKind_CATALOG_PACKAGE_KIND_UNSPECIFIED // Agent Management từ chối cả lượt.
	}
}

// catalogRow là một gói Agent hoặc bộ nhận diện chưa xoá, lúc lượt báo đọc danh sách.
type catalogRow struct {
	livePackage
	TotalBytes uint64    // Tổng cỡ các tệp.
	ReleasedAt time.Time // Giờ phát hành trong manifest.
	ImportedAt time.Time // Giờ vào kho.
}

// usable cho biết gói có mặt trong danh sách gửi đi. Gói đang xoá vẫn có mặt khi nó còn đủ tệp, vì nó có thể
// quay về; bỏ nó ra thì có lúc gói dùng được mà không ai chọn được.
func (r catalogRow) usable() bool { return r.condition() == stateAvailable }

// message đổi sang thông điệp của danh mục.
func (r catalogRow) message() *am.CatalogPackage {
	return &am.CatalogPackage{
		Kind:           catalogKind(r.Kind),           // Cùng version tạo thành khoá.
		Version:        r.Version,                     // Ba số.
		ManifestSha256: r.ManifestSHA256,              // Đi kèm xuống Agent để nó kiểm gói tải về.
		TotalBytes:     r.TotalBytes,                  // Console ước lượng lượng tải.
		ReleasedAt:     timestamppb.New(r.ReleasedAt), // Để hiện.
		ImportedAt:     timestamppb.New(r.ImportedAt), // Lời nhắc 7 ngày tính từ đây.
	}
}

// catalogRows trả mọi gói Agent và bộ nhận diện chưa xoá. Trả lỗi của PostgreSQL.
func (p *Packages) catalogRows(ctx context.Context) ([]catalogRow, error) {
	rows, err := p.db.QueryContext(ctx, `
		SELECT `+liveColumns+`, total_bytes, released_at, imported_at
		FROM package WHERE kind IN ('agent', 'content') AND state <> 'removed'
		ORDER BY kind, version`)
	if err != nil {
		return nil, fmt.Errorf("đọc danh sách gói để báo: %w", err)
	}
	defer func() { _ = rows.Close() }() // Lỗi đọc đã có rows.Err bên dưới.
	var out []catalogRow
	for rows.Next() {
		var row catalogRow
		var err error
		row.livePackage, err = scanLive(func(live ...any) error {
			return rows.Scan(append(live, &row.TotalBytes, &row.ReleasedAt, &row.ImportedAt)...)
		})
		if err != nil {
			return nil, fmt.Errorf("đọc một gói để báo: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc danh sách gói để báo: %w", err)
	}
	return out, nil
}

// removing trả các gói Agent và bộ nhận diện đang chờ xoá. Trả lỗi của PostgreSQL.
func (p *Packages) removing(ctx context.Context) ([]livePackage, error) {
	live, err := p.live(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(live, func(l livePackage) bool {
		return l.State != stateRemoving || l.Kind == packagecontract.KindRules
	}), nil
}

// lockUsages đọc và khoá phần packageUsage của mọi gói Agent và bộ nhận diện chưa xoá. Trả lỗi của PostgreSQL.
func lockUsages(ctx context.Context, tx *sql.Tx) ([]packageUsage, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT package_id, to_json(uses), was_used, superseded_since
		FROM package WHERE kind IN ('agent', 'content') AND state <> 'removed'
		ORDER BY package_id FOR UPDATE`)
	if err != nil {
		return nil, fmt.Errorf("đọc việc dùng gói: %w", err)
	}
	defer func() { _ = rows.Close() }() // Lỗi đọc đã có rows.Err bên dưới.
	var out []packageUsage
	for rows.Next() {
		var u packageUsage
		if err := rows.Scan(&u.ID, &u.Uses, &u.WasUsed, &u.Superseded); err != nil {
			return nil, fmt.Errorf("đọc việc dùng một gói: %w", err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc việc dùng gói: %w", err)
	}
	return out, nil
}

// syncedAt trả giờ của lần báo được gần nhất cho receiver, để hiện trên trang; Valid là false khi chưa lần
// nào. Trả lỗi của PostgreSQL.
func (p *Packages) syncedAt(ctx context.Context, receiver string) (sql.Null[time.Time], error) {
	var at sql.Null[time.Time]
	if err := p.db.QueryRowContext(ctx, `SELECT synced_at FROM package_sync WHERE receiver = $1`, receiver).Scan(&at); err != nil {
		return at, fmt.Errorf("đọc giờ báo gần nhất: %w", err)
	}
	return at, nil
}

// retireSuperseded bắt đầu tự xoá bộ nhận diện id, đã bị thay thế đủ supersededFor. Từ đây nó đi đúng đường
// của lần xoá do người bấm. Gói đã đổi trong lúc đó, ví dụ vừa được nhập lại hay có người vừa bấm Xoá, thì
// không làm gì. Trả lỗi của PostgreSQL.
func (i *Importer) retireSuperseded(ctx context.Context, id uuid.UUID) error {
	return i.inStoreLock(ctx, func(tx *sql.Tx) error {
		var still bool
		err := tx.QueryRowContext(ctx, `SELECT was_used AND superseded_since IS NOT NULL FROM package
			WHERE package_id = $1 AND state = 'available' FOR UPDATE`, id).Scan(&still)
		if errors.Is(err, sql.ErrNoRows) || err == nil && !still {
			return nil
		}
		if err != nil {
			return fmt.Errorf("xem lại bộ nhận diện sắp tự xoá: %w", err)
		}
		i.log.InfoContext(ctx, "bộ nhận diện đã bị thay thế đủ lâu, bắt đầu tự xoá", "package_id", id, "after", supersededFor)
		return startRemoval(ctx, tx, id, remover{Request: uuid.New()})
	})
}

// syncAge nhớ lần báo được gần nhất cho một bên nhận trong tiến trình này. Mốc nằm trong bộ nhớ chứ không
// lấy từ package_sync: time.Time của tiến trình mang cả đồng hồ đơn điệu, nên người vận hành chỉnh giờ máy
// không làm cảnh báo hiện sai.
type syncAge struct {
	now  func() time.Time          // Đồng hồ.
	last atomic.Pointer[time.Time] // Lần báo được gần nhất; lúc đầu là giờ khởi động.
}

// newSyncAge bắt đầu tính từ bây giờ, và đăng ký số đo cho bên nhận receiver.
func newSyncAge(metrics prometheus.Registerer, receiver string, now func() time.Time) *syncAge {
	a := &syncAge{now: now}
	a.reset()
	// edr_update_sync_age_seconds > 300: bên nhận ở nhãn receiver dừng, hoặc hai dịch vụ lệch bản. Với
	// agent_management thì gói mới nhập chưa chọn làm đích được và gói đang xoá chưa xong; với
	// detection_engine thì gói luật mới nhập chưa xem trước được.
	metrics.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name:        "edr_update_sync_age_seconds",
		Help:        "Số giây từ lần gần nhất báo được danh sách gói cho bên nhận, hoặc từ lúc khởi động.",
		ConstLabels: prometheus.Labels{"receiver": receiver},
	}, func() float64 { return a.get().Seconds() }))
	return a
}

// reset ghi rằng vừa báo được.
func (a *syncAge) reset() {
	now := a.now()
	a.last.Store(&now)
}

// get trả thời gian từ lần báo được gần nhất.
func (a *syncAge) get() time.Duration { return a.now().Sub(*a.last.Load()) }
