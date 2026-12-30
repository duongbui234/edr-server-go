package updateservice

// Bảng package_upload: mỗi dòng là một lượt tải gói lên (06.20 mục 6.1 và 11.1). Tệp này
// chỉ đọc và ghi dòng; luật nhận gói nằm ở accept.go, việc nhận và đưa vào kho ở import.go
// và finish.go.

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"google.golang.org/protobuf/types/known/timestamppb"

	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	contract "github.com/duongbui234/edr-server-go/internal/contract/updateservicecontract"
	"github.com/duongbui234/edr-server-go/internal/updateservice/store"
)

// uploadState là cột package_upload.state.
type uploadState string

const (
	uploadReceiving uploadState = "receiving" // Đang chờ phần kế tiếp.
	uploadVerifying uploadState = "verifying" // Goroutine đưa gói vào kho đang hoặc sắp xét.
	uploadDone      uploadState = "done"      // Gói đã ở trong kho.
	uploadFailed    uploadState = "failed"    // Bị từ chối; lý do ở ErrorCode.
	uploadCancelled uploadState = "cancelled" // Có người huỷ.
	uploadExpired   uploadState = "expired"   // Quá lâu không có phần mới nên hệ thống huỷ.
)

const (
	// uploadIdleLimit là thời gian một lượt được đứng yên trước khi hết hạn: đủ để tìm lại
	// mạng hay đăng nhập lại, mà một lượt bỏ quên không chặn người khác quá lâu (Đ3).
	uploadIdleLimit = 2 * time.Hour
	// uploadKept là thời gian giữ dòng của lượt đã kết thúc. Trang chỉ hiện 10 lượt gần nhất,
	// còn bằng chứng lâu dài nằm ở kiểm toán.
	uploadKept = 30 * 24 * time.Hour
)

// finishedShown là số lượt đã kết thúc mà trang Gói cập nhật hiện.
const finishedShown = 10

// upload là một dòng của bảng package_upload.
type upload struct {
	ID              uuid.UUID            // Cũng là tên thư mục trong .staging.
	FileName        string               // Tên tệp người dùng chọn, chỉ để hiện.
	Size            int64                // Cỡ cả tệp .edrpkg.
	Received        int64                // Đã nhận tới đâu.
	State           uploadState          // Tình trạng.
	Kind            packagecontract.Kind // Rỗng tới khi phần đầu của gói kiểm đúng; năm trường dưới cũng vậy.
	Name            string               // Tên gói luật; rỗng ở hai loại kia.
	Version         string               // Ba số.
	ManifestSHA256  []byte               // Mã nội dung, 32 byte.
	ReleasedAt      time.Time            // Giờ phát hành trong manifest.
	FileCount       int                  // Số tệp trong gói.
	PackageID       uuid.UUID            // Gói trong kho khi done; zero khi chưa.
	AlreadyStored   bool                 // Đang verifying: băm lại tệp trong kho. Khi done: kho đã có sẵn gói này.
	SignaturesAdded bool                 // Gói có sẵn được thêm chữ ký số mới.
	ErrorCode       string               // Mã lý do khi failed; rỗng ở tình trạng khác.
	ErrorDetail     string               // Phần thay đổi của lý do: tên tệp, phiên bản cần có…
	CreatedBy       uuid.UUID            // Người mở lượt; chỉ người này gửi tiếp được.
	CreatedByName   string               // Tên đăng nhập lúc đó.
	CreatedByIP     netip.Addr           // IP lúc đó, cho kiểm toán ghi khi gói vào kho.
	RequestID       uuid.UUID            // Yêu cầu HTTP đã mở lượt.
	CreatedAt       time.Time            // Giờ mở lượt.
	UpdatedAt       time.Time            // Lần đổi gần nhất.
}

// full cho biết đã nhận đủ byte của cả tệp chưa. Chỉ lượt đã đủ mới được đưa .staging vào kho.
func (u upload) full() bool { return u.Received == u.Size }

// home là chỗ Agent tải mà gói của lượt này sẽ tới. Chỉ có nghĩa khi đã đọc được manifest, tức là
// từ khi nhận xong phần đầu tiên.
func (u upload) home() store.Dir { return store.PackageDir(u.Kind, u.Name, u.Version) }

// active cho biết lượt còn chạy. Cả hệ thống mỗi lúc nhiều nhất một lượt như vậy.
func (u upload) active() bool { return u.State == uploadReceiving || u.State == uploadVerifying }

// idle cho biết lượt đang nhận đã đứng yên đủ lâu để hết hạn. now là giờ của dịch vụ, cùng
// đồng hồ đã ghi UpdatedAt; đồng hồ lùi thì hiệu âm và lượt chưa hết hạn.
func (u upload) idle(now time.Time) bool {
	return u.State == uploadReceiving && now.Sub(u.UpdatedAt) >= uploadIdleLimit
}

// nextPart là cỡ mà phần kế tiếp phải có: PartBytes, hoặc phần còn lại khi ít hơn.
func (u upload) nextPart() int64 { return min(contract.PartBytes, u.Size-u.Received) }

// isResend cho biết phần (offset, size) có đúng là phần vừa nhận xong không. Trình duyệt
// gửi lại phần đó khi câu trả lời bị mất trên đường về.
func (u upload) isResend(offset, size int64) bool {
	if u.Received == 0 {
		return false
	}
	last := (u.Received-1)%contract.PartBytes + 1 // Cỡ của phần cuối cùng đã nhận.
	return size == last && offset == u.Received-last
}

// describe ghi vào lượt những gì đã biết từ manifest đã kiểm chữ ký số, để trang hiện loại
// gói, phiên bản và giờ phát hành khi còn đang gửi.
func (u *upload) describe(p packagecontract.Package) {
	id := p.Header.ContentID()
	u.Kind = p.Manifest.Kind
	u.Name = p.Manifest.Name
	u.Version = p.Manifest.Version.String()
	u.ManifestSHA256 = id[:]
	u.ReleasedAt = p.Manifest.ReleasedAt
	u.FileCount = len(p.Manifest.Files)
}

// message đổi lượt sang thông điệp của hợp đồng.
func (u upload) message() *updatev1.PackageUpload {
	out := &updatev1.PackageUpload{
		UploadId:        u.ID.String(),
		FileName:        u.FileName,
		SizeBytes:       uint64(u.Size),     // #nosec G115 -- CHECK của bảng giữ từ 1 tới trần.
		ReceivedBytes:   uint64(u.Received), // #nosec G115 -- CHECK của bảng giữ từ 0 tới Size.
		State:           contract.UploadState(string(u.State)),
		ErrorCode:       u.ErrorCode,
		ErrorDetail:     u.ErrorDetail,
		CreatedBy:       u.CreatedBy.String(),
		CreatedByName:   u.CreatedByName,
		CreatedAt:       timestamppb.New(u.CreatedAt),
		UpdatedAt:       timestamppb.New(u.UpdatedAt),
		AlreadyStored:   u.AlreadyStored,
		SignaturesAdded: u.SignaturesAdded,
	}
	if u.Kind != "" { // Đã đọc được manifest.
		out.Kind, out.Name, out.Version = kindMessage(u.Kind), u.Name, u.Version
		out.ReleasedAt = timestamppb.New(u.ReleasedAt)
		out.FileCount = uint32(u.FileCount) // #nosec G115 -- manifest có tối đa 1.000 tệp.
	}
	if u.PackageID != uuid.Nil {
		out.PackageId = u.PackageID.String()
	}
	return out
}

// Hai lỗi mà bên gọi đổi thành reason của hợp đồng.
var (
	errUploadActive   = errors.New("đang có một lượt tải lên khác")
	errUploadNotFound = errors.New("không có lượt tải lên này")
)

// uploadColumns là các cột scanUpload đọc, đúng thứ tự.
const uploadColumns = `upload_id, file_name, size_bytes, received_bytes, state,
	COALESCE(kind, ''), COALESCE(name, ''), COALESCE(version, ''), manifest_sha256, released_at, COALESCE(file_count, 0),
	package_id, already_stored, signatures_added, COALESCE(error_code, ''), error_detail,
	created_by, created_by_name, COALESCE(host(created_by_ip), ''), request_id, created_at, updated_at`

// scanUpload đọc một dòng theo uploadColumns. scan là Scan của sql.Row hoặc sql.Rows. Trả
// nguyên lỗi của driver, kể cả sql.ErrNoRows.
func scanUpload(scan func(...any) error) (upload, error) {
	var u upload
	var released sql.NullTime
	var stored uuid.NullUUID
	var ip string
	if err := scan(&u.ID, &u.FileName, &u.Size, &u.Received, &u.State,
		&u.Kind, &u.Name, &u.Version, &u.ManifestSHA256, &released, &u.FileCount,
		&stored, &u.AlreadyStored, &u.SignaturesAdded, &u.ErrorCode, &u.ErrorDetail,
		&u.CreatedBy, &u.CreatedByName, &ip, &u.RequestID, &u.CreatedAt, &u.UpdatedAt); err != nil {
		return upload{}, err
	}
	u.ReleasedAt, u.PackageID = released.Time, stored.UUID // Zero khi cột là NULL.
	if ip != "" {
		var err error
		if u.CreatedByIP, err = netip.ParseAddr(ip); err != nil {
			return upload{}, fmt.Errorf("đọc IP của lượt tải lên: %w", err)
		}
	}
	return u, nil
}

// insertUpload mở một lượt mới. Trả errUploadActive khi đang có lượt khác chạy: index
// package_upload_one_active chỉ cho một dòng, nên hai người bấm cùng lúc vẫn chỉ một người
// được. Lỗi khác là lỗi PostgreSQL.
func (p *Packages) insertUpload(ctx context.Context, u upload) error {
	_, err := p.db.ExecContext(ctx, `
		INSERT INTO package_upload (upload_id, file_name, size_bytes, state, created_by, created_by_name, created_by_ip, request_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $9)`,
		u.ID, u.FileName, u.Size, u.State, u.CreatedBy, u.CreatedByName, u.CreatedByIP.Unmap().String(), u.RequestID, u.CreatedAt)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "package_upload_one_active" {
		return errUploadActive
	}
	if err != nil {
		return fmt.Errorf("thêm lượt tải lên: %w", err)
	}
	return nil
}

// upload đọc một lượt để xem, không khoá. Trả errUploadNotFound khi không có.
func (p *Packages) upload(ctx context.Context, id uuid.UUID) (upload, error) {
	return oneUpload(p.db.QueryRowContext(ctx, `SELECT `+uploadColumns+` FROM package_upload WHERE upload_id = $1`, id))
}

// lockUpload đọc một lượt và giữ khoá dòng tới hết giao dịch, để hai yêu cầu cho cùng một
// lượt chạy lần lượt. Trả errUploadNotFound khi không có.
func lockUpload(ctx context.Context, tx *sql.Tx, id uuid.UUID) (upload, error) {
	return oneUpload(tx.QueryRowContext(ctx, `SELECT `+uploadColumns+` FROM package_upload WHERE upload_id = $1 FOR UPDATE`, id))
}

// verifying trả lượt đang chờ đưa vào kho; errUploadNotFound khi không có. Nhiều nhất một
// lượt vì cả hệ thống mỗi lúc chỉ có một lượt đang chạy.
func (p *Packages) verifying(ctx context.Context) (upload, error) {
	return oneUpload(p.db.QueryRowContext(ctx, `SELECT `+uploadColumns+` FROM package_upload WHERE state = 'verifying'`))
}

// receiving trả lượt đang nhận dở, không khoá; errUploadNotFound khi không có.
func (p *Packages) receiving(ctx context.Context) (upload, error) {
	return oneUpload(p.db.QueryRowContext(ctx, `SELECT `+uploadColumns+` FROM package_upload WHERE state = 'receiving'`))
}

// activeUploads trả mã của các lượt còn chạy. Trả lỗi của PostgreSQL.
func (p *Packages) activeUploads(ctx context.Context) (map[uuid.UUID]bool, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT upload_id FROM package_upload WHERE state IN ('receiving', 'verifying')`)
	if err != nil {
		return nil, fmt.Errorf("đọc lượt đang chạy: %w", err)
	}
	defer func() { _ = rows.Close() }() // Lỗi đọc đã có rows.Err bên dưới.
	out := map[uuid.UUID]bool{}
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("đọc lượt đang chạy: %w", err)
		}
		out[id] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc lượt đang chạy: %w", err)
	}
	return out, nil
}

// forgetUploads xoá dòng của các lượt đã kết thúc trước giờ before. Trả lỗi của PostgreSQL.
func (p *Packages) forgetUploads(ctx context.Context, before time.Time) error {
	if _, err := p.db.ExecContext(ctx, `DELETE FROM package_upload WHERE state NOT IN ('receiving', 'verifying') AND updated_at < $1`, before); err != nil {
		return fmt.Errorf("xoá các lượt tải lên cũ: %w", err)
	}
	return nil
}

// oneUpload đọc kết quả một dòng. Trả errUploadNotFound khi không có dòng nào.
func oneUpload(row *sql.Row) (upload, error) {
	u, err := scanUpload(row.Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return upload{}, errUploadNotFound
	}
	if err != nil {
		return upload{}, fmt.Errorf("đọc lượt tải lên: %w", err)
	}
	return u, nil
}

// recentUploads trả lượt đang chạy, nếu có, rồi các lượt kết thúc gần nhất, mới trước.
func (p *Packages) recentUploads(ctx context.Context) ([]upload, error) {
	rows, err := p.db.QueryContext(ctx, `SELECT `+uploadColumns+` FROM package_upload
		ORDER BY state IN ('receiving', 'verifying') DESC, created_at DESC LIMIT $1`, finishedShown+1)
	if err != nil {
		return nil, fmt.Errorf("đọc các lượt tải lên: %w", err)
	}
	defer func() { _ = rows.Close() }() // Lỗi đọc đã có rows.Err bên dưới.
	var out []upload
	for rows.Next() {
		u, err := scanUpload(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("đọc một lượt tải lên: %w", err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("đọc các lượt tải lên: %w", err)
	}
	// Chỗ dư là cho lượt đang chạy; không có lượt nào đang chạy thì bỏ lượt cũ nhất.
	if len(out) > finishedShown && !out[0].active() {
		out = out[:finishedShown]
	}
	return out, nil
}

// saveUpload ghi lại mọi cột đổi được của một lượt mà tx đang giữ khoá dòng. Trả lỗi của
// PostgreSQL, gồm cả khi một CHECK thấy tổ hợp vô lý, ví dụ done mà chưa nhận đủ byte.
func saveUpload(ctx context.Context, tx *sql.Tx, u upload) error {
	var kind, name, version, released, count, stored, code any // NULL khi chưa biết.
	if u.Kind != "" {
		kind, name, version, released, count = u.Kind, u.Name, u.Version, u.ReleasedAt, u.FileCount
	}
	if u.PackageID != uuid.Nil {
		stored = u.PackageID
	}
	if u.ErrorCode != "" {
		code = u.ErrorCode
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE package_upload
		SET received_bytes = $2, state = $3, kind = $4, name = $5, version = $6, manifest_sha256 = $7, released_at = $8, file_count = $9,
		    package_id = $10, already_stored = $11, signatures_added = $12, error_code = $13, error_detail = $14, updated_at = $15
		WHERE upload_id = $1`,
		u.ID, u.Received, u.State, kind, name, version, u.ManifestSHA256, released, count,
		stored, u.AlreadyStored, u.SignaturesAdded, code, u.ErrorDetail, u.UpdatedAt)
	if err != nil {
		return fmt.Errorf("ghi lượt tải lên: %w", err)
	}
	return nil
}

// inTx chạy work trong một giao dịch và commit khi work trả nil. Trả lỗi của work nguyên
// vẹn, hoặc lỗi mở và commit giao dịch. Commit lỗi vì đứt kết nối thì không biết PostgreSQL
// đã ghi hay chưa; bên gọi phải đọc lại chứ không được giả định.
func (p *Packages) inTx(ctx context.Context, work func(tx *sql.Tx) error) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mở giao dịch: %w", err)
	}
	defer func() { _ = tx.Rollback() }() // Sau Commit thì không làm gì.
	if err := work(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit giao dịch: %w", err)
	}
	return nil
}

// inStoreLock là inTx có giữ khoá kho: mọi lần đổi chỗ thư mục gói và đổi trạng thái gói
// đều chạy ở đây, nên không bao giờ chen vào nhau (06.20 mục 7.1). Khoá tự nhả khi giao dịch
// kết thúc, kể cả khi tiến trình chết. Không băm tệp bên trong: việc xoá gói phải chờ khoá
// này.
func (p *Packages) inStoreLock(ctx context.Context, work func(tx *sql.Tx) error) error {
	return p.inTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('edr:update:package-store', 0))`); err != nil {
			return fmt.Errorf("lấy khoá kho gói: %w", err)
		}
		return work(tx)
	})
}
