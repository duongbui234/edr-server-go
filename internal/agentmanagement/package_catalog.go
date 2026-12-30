package agentmanagement

// Danh mục phiên bản đang có trong kho gói (06.20 mục 8.1 và 8.2). Update Service gửi cả danh sách
// mỗi phút và sau mỗi thay đổi; nhờ bản chép này, Administrator chọn được phiên bản cho nhóm cả khi
// Update Service đang dừng. Bảng nằm cùng database với policy, nên xoá một gói và chọn chính gói đó
// làm phiên bản đích xếp hàng trên cùng một dòng: đúng một bên thắng.

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"math"
	"slices"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// catalogLock là tên khoá mà SyncPackages và RetirePackage cùng lấy trước khi đụng tới dòng nào, để
// hai RPC chạy lần lượt và không khoá chéo nhau. Đặt phiên bản đích không lấy khoá này, và hai RPC
// này không bao giờ khoá cây nhóm (06.20 mục 8.2).
const catalogLock = "edr:agent-management:package-catalog"

// PackageKey định danh một gói trong danh mục. Hai trường cùng dạng với khoá chính của bảng
// package_catalog.
type PackageKey struct {
	Kind    packagecontract.Kind // packagecontract.KindAgent hoặc KindContent.
	Version string               // Ba số.
}

// compare xếp theo loại rồi tới phiên bản dạng chữ. Chỗ nào ghi nhiều dòng danh mục thì ghi theo thứ
// tự này.
func (k PackageKey) compare(other PackageKey) int {
	return cmp.Or(cmp.Compare(k.Kind, other.Kind), cmp.Compare(k.Version, other.Version))
}

// PackageUsage là việc Agent Management đang làm với một phiên bản.
type PackageUsage struct {
	Uses       []am.CatalogPackageUse // Đang dùng vào việc gì; rỗng là không ai dùng và xoá được.
	Superseded bool                   // Bộ nhận diện từng phát hành mà nay không còn ai cần: Update Service được tự xoá.
}

// PackageUses đọc mọi phiên bản đang được dùng, kể cả phiên bản không còn trong danh mục.
//
// tx là giao dịch đang chạy ở mức READ COMMITTED. Hàm phải đọc bằng câu lệnh của riêng nó: nhờ vậy nó
// thấy phiên bản đích vừa commit trong lúc RetirePackage chờ khoá dòng. Hàm chỉ đọc, không khoá dòng
// hay cây nhóm. Trả lỗi database.
type PackageUses func(ctx context.Context, tx *sql.Tx) (map[PackageKey]PackageUsage, error)

// noPackageUses là câu trả lời khi chưa phần nào dùng tới gói. Ticket 09 thay bằng câu đọc
// agent_group_version_target (06.21 mục 6.4); phần bộ nhận diện thêm phần của nó.
func noPackageUses(context.Context, *sql.Tx) (map[PackageKey]PackageUsage, error) { return nil, nil }

// catalogService phục vụ PackageCatalogService. Quyền gọi (chỉ Update Service) nằm ở RPCPolicy trong
// NewGRPCServer. Không có actor và không ghi kiểm toán: người bấm Xoá được Update Service ghi.
type catalogService struct {
	am.UnimplementedPackageCatalogServiceServer
	db   *sql.DB      // Pool role runtime của Agent Management.
	log  *slog.Logger // Chi tiết lỗi kho chỉ nằm ở đây.
	uses PackageUses  // Phiên bản nào đang được dùng.
}

// catalogEntry là một dòng của package_catalog.
type catalogEntry struct {
	PackageKey
	ManifestSHA256 []byte    // Mã nội dung, 32 byte.
	TotalBytes     int64     // Tổng cỡ các tệp.
	ReleasedAt     time.Time // Giờ phát hành.
	ImportedAt     time.Time // Giờ vào kho lần đầu của nội dung này.
}

// SyncPackages thay cả danh mục bằng danh sách gửi tới, rồi trả mỗi phiên bản đang được dùng vào việc
// gì. Gọi lại với cùng danh sách thì không ghi gì.
//
// Lỗi: INVALID_ARGUMENT (INVALID_REQUEST) khi một gói sai khuôn, trùng loại và phiên bản, hoặc quá
// contract.MaxCatalogPackages; lúc đó danh mục giữ nguyên. UNAVAILABLE khi không ghi được kho.
func (s *catalogService) SyncPackages(ctx context.Context, req *am.SyncPackagesRequest) (*am.SyncPackagesResponse, error) {
	sent, err := catalogEntries(req.GetPackages())
	if err != nil {
		return nil, invalidCatalog(err)
	}
	var uses map[PackageKey]PackageUsage
	err = s.locked(ctx, func(tx *sql.Tx) error {
		if err := s.replaceCatalog(ctx, tx, sent); err != nil {
			return err
		}
		uses, err = s.uses(ctx, tx)
		return err
	})
	if err != nil {
		s.log.ErrorContext(ctx, "nhận danh mục gói từ Update Service", "err", err)
		return nil, adminUnavailable()
	}
	// Một phần tử cho mỗi gói đã gửi, rồi tới phiên bản đang dùng mà không có trong danh sách: gói đó
	// thiếu tệp hoặc bị khoá, và trang phải nói được là nó đang được dùng.
	keys := slices.Collect(maps.Keys(sent))
	for key, use := range uses {
		if _, listed := sent[key]; !listed && len(use.Uses) > 0 {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, PackageKey.compare) // map trả thứ tự ngẫu nhiên.
	out := &am.SyncPackagesResponse{}
	for _, key := range keys {
		out.Statuses = append(out.Statuses, &am.CatalogPackageStatus{
			Kind: catalogKind(key.Kind), Version: key.Version,
			Uses: uses[key].Uses, Superseded: uses[key].Superseded,
		})
	}
	return out, nil
}

// RetirePackage xin xoá một phiên bản khỏi danh mục. OK nghĩa là không ai đang dùng nó và từ nay không
// ai chọn được nó nữa. Không có dòng nào cũng là OK, nên câu trả lời bị mất thì cứ gọi lại.
//
// Lỗi: FAILED_PRECONDITION (PACKAGE_IN_USE) khi đang được dùng; INVALID_ARGUMENT (INVALID_REQUEST) khi
// loại hay phiên bản sai khuôn; UNAVAILABLE khi không ghi được kho.
func (s *catalogService) RetirePackage(ctx context.Context, req *am.RetirePackageRequest) (*am.RetirePackageResponse, error) {
	key, err := packageKey(req.GetKind(), req.GetVersion())
	if err != nil {
		return nil, invalidCatalog(err)
	}
	inUse := false
	err = s.locked(ctx, func(tx *sql.Tx) error {
		// Bước 1: giữ dòng của gói. Lượt đặt đích đang chạy giữ dòng này bằng FOR SHARE, nên câu này
		// chờ nó commit. Không có dòng nào thì vẫn sang bước 2: phiên bản có thể đang là đích dù gói
		// của nó thiếu tệp.
		var held string
		err := tx.QueryRowContext(ctx, `SELECT version FROM package_catalog WHERE kind = $1 AND version = $2 FOR UPDATE`,
			key.Kind, key.Version).Scan(&held)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("giữ dòng danh mục: %w", err)
		}
		// Bước 2: một câu riêng. Ở READ COMMITTED mỗi câu nhìn dữ liệu lúc nó bắt đầu; gộp vào câu trên
		// thì nó không thấy đích vừa commit trong lúc câu trên chờ.
		uses, err := s.uses(ctx, tx)
		if err != nil {
			return err
		}
		if len(uses[key].Uses) > 0 {
			inUse = true
			return nil
		}
		// Bước 3: từ lúc commit, lượt đặt đích đang chờ dòng này không còn thấy nó và tự từ chối.
		if _, err := tx.ExecContext(ctx, `DELETE FROM package_catalog WHERE kind = $1 AND version = $2`, key.Kind, key.Version); err != nil {
			return fmt.Errorf("xoá dòng danh mục: %w", err)
		}
		return nil
	})
	if err != nil {
		s.log.ErrorContext(ctx, "xét xoá một gói khỏi danh mục", "kind", string(key.Kind), "version", key.Version, "err", err)
		return nil, adminUnavailable()
	}
	if inUse {
		return nil, rpcerr.New(codes.FailedPrecondition, contract.Domain, contract.PackageInUse, "phiên bản này đang được dùng")
	}
	return &am.RetirePackageResponse{}, nil
}

// locked chạy work trong một giao dịch giữ khoá chung của danh mục. READ COMMITTED được nêu rõ vì cách
// tách câu của RetirePackage chỉ đúng ở mức đó. Trả lỗi của work hoặc của PostgreSQL; khi đó không gì
// được ghi.
func (s *catalogService) locked(ctx context.Context, work func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return fmt.Errorf("mở giao dịch danh mục gói: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Không làm gì sau khi Commit thành công.
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, catalogLock); err != nil {
		return fmt.Errorf("lấy khoá danh mục gói: %w", err)
	}
	if err := work(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("ghi danh mục gói: %w", err)
	}
	return nil
}

// replaceCatalog làm cho bảng bằng đúng sent, và chỉ ghi dòng thật sự khác. Lượt báo mỗi phút vì vậy
// thường không khoá dòng nào, nên không bắt lượt đặt đích nào phải chờ. tx đang giữ catalogLock.
//
//   - Dòng không có trong sent: xoá.
//   - Cùng loại, phiên bản và mã nội dung: giữ nguyên, kể cả imported_at. Gói được nhận lại từ kho vì
//     vậy không bị tính là vừa nhập.
//   - Cùng loại và phiên bản mà khác nội dung: thay cả dòng và ghi log. Chỉ xảy ra khi database của
//     Update Service mất lịch sử, vì bình thường nó từ chối dùng lại một số phiên bản.
//
// Trả lỗi của PostgreSQL.
func (s *catalogService) replaceCatalog(ctx context.Context, tx *sql.Tx, sent map[PackageKey]catalogEntry) error {
	stored, err := readCatalog(ctx, tx)
	if err != nil {
		return err
	}
	keys := slices.Collect(maps.Keys(sent))
	for key := range stored {
		if _, kept := sent[key]; !kept {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, PackageKey.compare) // Khoá nhiều dòng thì theo một thứ tự cố định.
	for _, key := range keys {
		entry, kept := sent[key]
		before, exists := stored[key]
		switch {
		case !kept:
			if _, err := tx.ExecContext(ctx, `DELETE FROM package_catalog WHERE kind = $1 AND version = $2`, key.Kind, key.Version); err != nil {
				return fmt.Errorf("bỏ một gói khỏi danh mục: %w", err)
			}
			continue
		case exists && bytes.Equal(before, entry.ManifestSHA256):
			continue
		case exists:
			s.log.WarnContext(ctx, "một phiên bản trong danh mục đổi sang nội dung khác", "kind", string(key.Kind), "version", key.Version,
				"before", hex.EncodeToString(before), "after", hex.EncodeToString(entry.ManifestSHA256))
		}
		// Sửa tại chỗ chứ không xoá rồi thêm: lượt đặt đích đang chờ dòng này phải thấy nội dung mới,
		// không phải thấy dòng đã mất.
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO package_catalog (kind, version, manifest_sha256, total_bytes, released_at, imported_at)
			VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (kind, version) DO UPDATE SET manifest_sha256 = EXCLUDED.manifest_sha256,
				total_bytes = EXCLUDED.total_bytes, released_at = EXCLUDED.released_at, imported_at = EXCLUDED.imported_at`,
			key.Kind, key.Version, entry.ManifestSHA256, entry.TotalBytes, entry.ReleasedAt, entry.ImportedAt); err != nil {
			return fmt.Errorf("ghi một gói vào danh mục: %w", err)
		}
	}
	return nil
}

// readCatalog trả mã nội dung của mọi dòng danh mục, không khoá dòng nào. Trả lỗi của PostgreSQL.
func readCatalog(ctx context.Context, tx *sql.Tx) (map[PackageKey][]byte, error) {
	rows, err := tx.QueryContext(ctx, `SELECT kind, version, manifest_sha256 FROM package_catalog`)
	if err != nil {
		return nil, fmt.Errorf("đọc danh mục gói: %w", err)
	}
	defer func() { _ = rows.Close() }() // Lỗi đọc đã có rows.Err bên dưới.
	out := map[PackageKey][]byte{}
	for rows.Next() {
		var key PackageKey
		var content []byte
		if err := rows.Scan(&key.Kind, &key.Version, &content); err != nil {
			return nil, fmt.Errorf("đọc một dòng danh mục gói: %w", err)
		}
		out[key] = content
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc hết danh mục gói: %w", err)
	}
	return out, nil
}

// catalogEntries kiểm danh sách Update Service gửi và đổi sang dòng của bảng. Trả lỗi nói rõ gói nào
// sai: quá trần, trùng, thiếu trường hoặc sai khuôn.
func catalogEntries(packages []*am.CatalogPackage) (map[PackageKey]catalogEntry, error) {
	if len(packages) > contract.MaxCatalogPackages {
		return nil, fmt.Errorf("danh sách có %d gói, tối đa %d", len(packages), contract.MaxCatalogPackages)
	}
	out := make(map[PackageKey]catalogEntry, len(packages))
	for _, p := range packages {
		key, err := packageKey(p.GetKind(), p.GetVersion())
		if err != nil {
			return nil, err
		}
		if _, twice := out[key]; twice {
			return nil, fmt.Errorf("gói %s %s có mặt hai lần", key.Kind, key.Version)
		}
		if len(p.GetManifestSha256()) != sha256.Size {
			return nil, fmt.Errorf("gói %s %s: mã nội dung dài %d byte", key.Kind, key.Version, len(p.GetManifestSha256()))
		}
		if p.GetTotalBytes() == 0 || p.GetTotalBytes() > math.MaxInt64 { // Cột bigint có dấu.
			return nil, fmt.Errorf("gói %s %s: tổng cỡ %d không hợp lệ", key.Kind, key.Version, p.GetTotalBytes())
		}
		if !validTime(p.GetReleasedAt()) || !validTime(p.GetImportedAt()) {
			return nil, fmt.Errorf("gói %s %s: thiếu giờ phát hành hoặc giờ vào kho", key.Kind, key.Version)
		}
		out[key] = catalogEntry{
			PackageKey:     key,                        // Khoá của dòng.
			ManifestSHA256: p.GetManifestSha256(),      // Agent đối chiếu với gói tải về.
			TotalBytes:     int64(p.GetTotalBytes()),   // #nosec G115 -- vừa chặn ở MaxInt64
			ReleasedAt:     p.GetReleasedAt().AsTime(), // Giờ phát hành trong manifest.
			ImportedAt:     p.GetImportedAt().AsTime(), // Chỉ được dùng khi dòng này mới hoặc khác nội dung.
		}
	}
	return out, nil
}

// packageKey kiểm loại và phiên bản do Update Service gửi. Trả lỗi khi loại không phải gói Agent hay bộ
// nhận diện, hoặc phiên bản không phải ba số.
func packageKey(kind am.CatalogPackageKind, version string) (PackageKey, error) {
	key := PackageKey{Version: version}
	switch kind {
	case am.CatalogPackageKind_CATALOG_PACKAGE_KIND_AGENT:
		key.Kind = packagecontract.KindAgent
	case am.CatalogPackageKind_CATALOG_PACKAGE_KIND_CONTENT:
		key.Kind = packagecontract.KindContent
	default:
		return PackageKey{}, fmt.Errorf("loại gói %d không có trong danh mục", kind)
	}
	if _, err := packagecontract.ParseVersion(version); err != nil {
		return PackageKey{}, err
	}
	return key, nil
}

// catalogKind đổi loại gói sang giá trị của hợp đồng. Danh mục chỉ có hai loại.
func catalogKind(kind packagecontract.Kind) am.CatalogPackageKind {
	if kind == packagecontract.KindContent {
		return am.CatalogPackageKind_CATALOG_PACKAGE_KIND_CONTENT
	}
	return am.CatalogPackageKind_CATALOG_PACKAGE_KIND_AGENT
}

// validTime cho biết một mốc giờ có mặt và nằm trong khoảng protobuf cho phép.
func validTime(at *timestamppb.Timestamp) bool { return at != nil && at.CheckValid() == nil }

// invalidCatalog là lỗi vĩnh viễn: gửi lại đúng yêu cầu đó vẫn bị từ chối. why nói gói nào sai; nó chỉ có
// loại, phiên bản và con số nên đưa được cho bên gọi.
func invalidCatalog(why error) error {
	return rpcerr.New(codes.InvalidArgument, contract.Domain, contract.InvalidRequest, why.Error())
}
