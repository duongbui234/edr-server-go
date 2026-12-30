package agentsim

import (
	"context"
	"crypto/ecdsa"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"sync/atomic"
	"time"

	"github.com/pressly/goose/v3"
	_ "modernc.org/sqlite" // đăng ký driver "sqlite" (Go thuần, không cần cgo)

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// migrationFiles nhúng schema SQLite của agent giả lập vào binary.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// State là tệp trạng thái của một máy giả lập: định danh, hàng đợi bản ghi
// và mốc đã nhận Ack. Giữ qua các lần chạy, kể cả khi tiến trình bị giết,
// như vùng dữ liệu của EDR Agent thật. Mỗi lần ghi (Enqueue, ghi mốc, lưu
// định danh) là một giao dịch: bị giết giữa chừng thì hoặc đã ghi trọn hoặc
// chưa ghi gì, nên không bao giờ có số thứ tự đã cấp mà mất bản ghi.
type State struct {
	db *sql.DB
	// path: đường dẫn tệp SQLite chính, để QueueUsage đo dung lượng thật của
	// tệp chính và hai tệp -wal, -shm cạnh nó.
	path string
	// file: tệp chính lúc mở, để biết tệp đang ở path có còn là nó không: một tiến trình khác có thể đã gỡ Agent và Máy đã cài
	// lại ở cùng đường dẫn.
	file os.FileInfo
	// queueLimit: trần byte payload chờ gửi của mọi luồng (06.1 "Hàng đợi
	// simulator"); mặc định DefaultQueueLimitBytes, đổi bằng SetQueueLimit.
	// Là cấu hình của tiến trình, không lưu trong tệp.
	queueLimit int64
	// clock: đồng hồ ghi giờ xếp hàng và tính tuổi bản ghi chờ lâu nhất trong
	// Status; mặc định đồng hồ hệ thống, test thay bằng SetClock.
	clock Clock
	// queued: Enqueue báo vừa có bản ghi mới, để Hold gửi ngay. Sức chứa 1:
	// nhiều lần xếp hàng dồn lại chỉ cần một tín hiệu, và Enqueue không bao
	// giờ phải chờ khi không có Hold nào nghe.
	queued chan struct{}
	// statusChanged: lớp bảo vệ vừa đổi (protectionWatch), để Hold gửi Status ngay. Sức chứa 1, như queued.
	statusChanged chan struct{}
	// renewed: NewQueue vừa tạo hàng đợi mới mà bản kê cách ly chưa được xếp lại.
	renewed atomic.Bool
}

// errStateLayout: khuôn của tệp trạng thái trên đĩa không phải khuôn bản này ghi được, và bản này không được đổi nó.
var errStateLayout = errors.New("khuôn của tệp trạng thái không phải khuôn bản này ghi được")

// OpenState mở (tạo nếu chưa có) tệp trạng thái ở path và chạy migration.
//
// Tham số:
//   - ctx:  huỷ thì bỏ giữa chừng.
//   - path: đường dẫn tệp SQLite, một tệp cho mỗi máy giả lập.
//
// Trả State đã sẵn sàng; phía gọi gọi Close khi xong. Lỗi khi không mở,
// không migrate được.
func OpenState(ctx context.Context, path string) (*State, error) { return openState(ctx, path, true) }

// openState là thân của OpenState.
//
// Tham số ctx, path như OpenState; migrate là false khi chương trình đang chạy thử: khi đó tệp phải đang ở đúng khuôn mới nhất
// bản này biết, nếu không thì trả errStateLayout và không đổi gì (06.21 mục 8.1).
func openState(ctx context.Context, path string, migrate bool) (*State, error) {
	// SQLite chép quyền tệp chính sang WAL mới. Thu hẹp các tệp Phase 0
	// đã có trước khi ghi bí mật theo hợp đồng Phase 1.
	if err := protectStateFiles(path); err != nil {
		return nil, fmt.Errorf("bảo vệ tệp trạng thái Agent giả lập: %w", err)
	}
	// Tham số _pragma của driver modernc:
	//   journal_mode(WAL): ghi nhật ký trước, tiến trình chết giữa lần ghi
	//     không làm hỏng tệp; giao dịch chưa commit bị bỏ khi mở lại. Nhật
	//     ký nằm ở tệp path-wal, đi cùng tệp chính;
	//   synchronous(FULL): mỗi commit đẩy xuống đĩa, mất điện không mất
	//     chứng chỉ vừa nhận;
	//   busy_timeout(5000): chờ tối đa 5 giây nếu tệp đang bị khoá;
	//   temp_store(MEMORY): bảng tạm và nhật ký của từng câu lệnh (ví dụ
	//     DELETE nhiều dòng có trigger trong giao dịch khi hàng đợi đầy) nằm
	//     trong bộ nhớ. Container lab chạy read_only, không có thư mục tạm
	//     ghi được; thiếu pragma này SQLite báo "disk I/O error (6410)".
	// _txlock=immediate: giao dịch lấy khoá ghi ngay từ đầu. Các lệnh disk-put,
	// run-program… ghi vào cùng tệp từ tiến trình khác trong lúc lệnh session đang
	// chạy; giao dịch đọc trước rồi mới ghi mà gặp bên kia chen vào giữa thì SQLite
	// báo khoá ngay, không chờ busy_timeout, và lệnh session dừng vì lỗi đó.
	q := url.Values{}
	q.Set("_txlock", "immediate")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Add("_pragma", "synchronous(FULL)")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Add("_pragma", "temp_store(MEMORY)")
	db, err := sql.Open("sqlite", "file:"+path+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("mở trạng thái %s: %w", path, err)
	}
	// SQLite chỉ cho một bên ghi; một kết nối thì không có hai lần ghi tranh nhau.
	db.SetMaxOpenConns(1)

	migrations, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("đọc migration nhúng: %w", err)
	}
	p, err := goose.NewProvider(goose.DialectSQLite3, db, migrations)
	if err == nil {
		if migrate {
			_, err = p.Up(ctx)
		} else {
			err = checkLayout(ctx, p)
		}
	}
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migration trạng thái %s: %w", path, err)
	}
	file, err := os.Stat(path)
	if err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("xem trạng thái %s: %w", path, err)
	}
	return &State{db: db, path: path, file: file, queueLimit: DefaultQueueLimitBytes, clock: realClock{}, queued: make(chan struct{}, 1), statusChanged: make(chan struct{}, 1)}, nil
}

// checkLayout so khuôn của tệp với khuôn mới nhất trong binary mà không đổi khuôn. Trả errStateLayout khi khác, kể cả khi tệp
// mới hơn binary; lỗi của tệp khi không đọc được.
func checkLayout(ctx context.Context, p *goose.Provider) error {
	current, latest, err := p.GetVersions(ctx)
	if err != nil {
		return err
	}
	if current != latest {
		return fmt.Errorf("%w: tệp ở phiên bản %d, bản này ghi phiên bản %d", errStateLayout, current, latest)
	}
	return nil
}

// readable thử đọc danh tính và hàng đợi gửi, hai thứ bản mới phải đọc được thì mới chạy tiếp (06.21 mục 8.4). Trả lỗi khi tệp
// hỏng, sai khuôn, hoặc Máy không có danh tính.
func (s *State) readable(ctx context.Context) error {
	id, found, err := s.loadIdentity(ctx, currentInstall)
	if err != nil {
		return err
	}
	if !found || id.agentID == "" {
		return errors.New("tệp trạng thái không có danh tính")
	}
	if _, err := s.QueueUsage(ctx); err != nil {
		return err
	}
	_, err = s.pending(ctx, uplinkv1.Stream_STREAM_TELEMETRY, 1, uplinkcontract.MaxBatchPayloadBytes)
	return err
}

// SetClock thay đồng hồ ghi giờ xếp hàng và tính tuổi trong Status (đồng
// hồ tiêm vào theo CODING_STANDARDS). Gọi trước khi xếp bản ghi.
//
// Tham số:
//   - clock: đồng hồ mới; nil giữ đồng hồ hiện tại.
func (s *State) SetClock(clock Clock) {
	if clock != nil {
		s.clock = clock
	}
}

// Close đóng tệp trạng thái.
func (s *State) Close() error { return s.db.Close() }

// stateFileSuffixes: tệp chính và hai tệp SQLite ghi cạnh nó ở chế độ WAL
// (nhật ký ghi trước và chỉ mục chia sẻ). Ba tệp là một trạng thái: thiếu
// tệp -wal thì mất các giao dịch đã commit mà chưa gộp vào tệp chính. Tệp cuối
// là khoá của việc gỡ, chỉ có khi Agent đang bị gỡ.
var stateFileSuffixes = []string{"", "-wal", "-shm", removalSuffix}

// protectStateFiles đặt SQLite ở path và hai tệp phụ đã có về quyền chỉ
// chủ tiến trình đọc/ghi. Tạo tệp chính rỗng nếu chưa có. Trả lỗi hệ tệp
// để bên gọi dừng trước khi lưu dữ liệu nhạy cảm.
func protectStateFiles(path string) error {
	dir, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	name := filepath.Base(path)
	f, err := dir.OpenFile(name, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return err
	}
	if err := errors.Join(f.Chmod(0o600), f.Close()); err != nil {
		return err
	}
	for _, suffix := range stateFileSuffixes[1:] {
		if err := dir.Chmod(name+suffix, 0o600); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// RemoveState xoá trạng thái của máy giả lập ở path, như gỡ agent và xoá
// vùng dữ liệu. Lần chạy sau là cài mới: cần token để Enroll lại, ra
// agent_id và queue_epoch mới, số thứ tự bắt đầu lại từ 1. Phía gọi đóng
// State trước.
//
// Tham số:
//   - path: tệp trạng thái (EDR_AGENT_SIM_STATE_FILE).
//
// Trả lỗi khi một tệp, thư mục nâng cấp hay thư mục bộ nhận diện có mà không xoá được; không có thì bỏ qua.
func RemoveState(path string) error {
	// Thư mục nâng cấp đi trước, và active đi đầu tiên: chết giữa chừng thì dấu "đang gỡ" trong tệp trạng thái còn đó để gỡ
	// tiếp, và bộ khởi động không gặp một ngăn mất nửa. Xoá sau thì bản cài mới chạy tiếp chương trình của bản cài cũ.
	upgrade := path + upgradeDirSuffix
	if err := os.Remove(filepath.Join(upgrade, activeFile)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("xoá thư mục nâng cấp: %w", err)
	}
	if err := os.RemoveAll(upgrade); err != nil {
		return fmt.Errorf("xoá thư mục nâng cấp: %w", err)
	}
	if err := os.RemoveAll(path + contentDirSuffix); err != nil {
		return fmt.Errorf("xoá thư mục bộ nhận diện: %w", err)
	}
	for _, suffix := range stateFileSuffixes {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("xoá trạng thái: %w", err)
		}
	}
	return nil
}

// VerifyState kiểm tệp trạng thái ở path còn nguyên vẹn (PRAGMA
// integrity_check của SQLite, đọc cả nhật ký -wal), như người vận hành kiểm
// vùng dữ liệu agent sau một lần mất điện hay bị giết. Không sửa tệp.
//
// Tham số:
//   - ctx:  huỷ thì bỏ lần kiểm.
//   - path: tệp trạng thái; phía gọi không giữ State nào đang ghi vào nó.
//
// Trả nil khi tệp nguyên vẹn; lỗi kèm kết quả kiểm khi tệp hỏng; lỗi khi
// không mở, không đọc được tệp.
func VerifyState(ctx context.Context, path string) error {
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		return fmt.Errorf("mở trạng thái %s: %w", path, err)
	}
	defer func() { _ = db.Close() }()
	var result string
	if err := db.QueryRowContext(ctx, `PRAGMA integrity_check`).Scan(&result); err != nil {
		return fmt.Errorf("kiểm trạng thái %s: %w", path, err)
	}
	// integrity_check trả đúng một dòng "ok" khi không thấy lỗi nào.
	if result != "ok" {
		return fmt.Errorf("trạng thái %s hỏng: %s", path, result)
	}
	return nil
}

// installSlot là chỗ của một bản cài trong bảng identity.
type installSlot int

const (
	currentInstall installSlot = 1 // Bản cài hiện tại của Máy: đang hoạt động, đã kết thúc, hoặc lần cài đầu chưa đăng ký xong.
	nextInstall    installSlot = 2 // Bản cài mới đang xin đăng ký, trong lúc bản hiện tại còn nguyên (LLD 9.7 mục 3.4).
)

// storedIdentity là dòng identity đọc từ tệp; các trường đăng ký rỗng khi
// máy mới sinh khoá mà chưa Enroll xong.
type storedIdentity struct {
	installID    string
	machineGUID  string
	privateKey   []byte               // DER PKCS#8; nil khi bản cài đã kết thúc.
	agentID      string               // Rỗng nếu chưa đăng ký; còn giữ sau khi kết thúc.
	certificate  []byte               // DER; nil nếu chưa đăng ký hoặc đã kết thúc.
	staleRetried bool                 // Bản cài này do Agent tự tạo sau một lần APPROVAL_STALE, nên không tự tạo nữa.
	ended        uplinkv1.CloseReason // Lý do đóng phiên đã kết thúc bản cài; UNSPECIFIED khi còn dùng được.
}

// identity đổi dòng đã lưu thành Identity trả cho phía gọi.
//
// Tham số:
//   - key: khoá riêng đã đọc từ privateKey (phía gọi đã kiểm là ECDSA).
func (id storedIdentity) identity(key *ecdsa.PrivateKey) Identity {
	return Identity{AgentID: id.agentID, InstallID: id.installID, CertificateDER: id.certificate, PrivateKey: key}
}

// loadIdentity đọc định danh đã lưu của một bản cài.
//
// Trả (dòng, true) khi đã có; (_, false) khi chỗ đó trống: máy chưa "cài" lần
// nào, hoặc không có bản cài mới nào đang xin đăng ký. Lỗi khi đọc tệp thất bại.
func (s *State) loadIdentity(ctx context.Context, slot installSlot) (storedIdentity, bool, error) {
	var (
		id      storedIdentity
		agentID sql.NullString
		ended   int32 // CloseReason lưu dạng số.
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT install_id, machine_guid, private_key, agent_id, certificate, stale_retried, ended_reason FROM identity WHERE id = ?`, slot).
		Scan(&id.installID, &id.machineGUID, &id.privateKey, &agentID, &id.certificate, &id.staleRetried, &ended)
	if errors.Is(err, sql.ErrNoRows) {
		return storedIdentity{}, false, nil
	}
	if err != nil {
		return storedIdentity{}, false, fmt.Errorf("đọc định danh: %w", err)
	}
	id.agentID, id.ended = agentID.String, uplinkv1.CloseReason(ended)
	return id, true, nil
}

// saveInstall lưu install_id, GUID máy và khoá riêng lúc "cài", trước khi
// gọi Enroll, để lần thử lại gửi đúng install_id và khoá cũ (06.11 bước 1).
//
// Tham số:
//   - ctx:  huỷ thì bỏ lần ghi.
//   - slot: chỗ ghi. Bản cài chưa đăng ký xong ở đó bị thay; bản đã đăng ký thì
//     không bao giờ.
//   - id:   định danh vừa sinh ở bước "cài"; chỉ dùng installID, machineGUID,
//     privateKey và staleRetried (agentID, certificate còn rỗng).
//
// Trả lỗi khi ghi thất bại, hoặc khi chỗ đó đang có một bản cài đã đăng ký.
func (s *State) saveInstall(ctx context.Context, slot installSlot, id storedIdentity) error {
	result, err := s.db.ExecContext(ctx, `
		INSERT INTO identity (id, install_id, machine_guid, private_key, stale_retried) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET install_id = excluded.install_id, private_key = excluded.private_key, stale_retried = excluded.stale_retried
		WHERE agent_id IS NULL`, slot, id.installID, id.machineGUID, id.privateKey, id.staleRetried)
	if err == nil {
		var saved int64
		if saved, err = result.RowsAffected(); err == nil && saved == 0 {
			err = errors.New("đang có một bản cài đã đăng ký")
		}
	}
	if err != nil {
		return fmt.Errorf("lưu khoá: %w", err)
	}
	return nil
}

// saveEnrollment lưu agent_id và chứng chỉ nhận từ Enroll. Từ đây các lần
// chạy sau dùng lại định danh, không Enroll nữa. Bản cài mới (nextInstall) thay
// chỗ bản hiện tại trong cùng giao dịch: chỉ lúc này danh tính cũ, hàng đợi và
// sổ lệnh của nó mới bị bỏ (LLD 9.7 mục 3.4). Bí mật mã gỡ của bản cài cũ ở lại
// tới khi bản mới lưu xong bí mật của nó (saveSecret).
//
// Tham số:
//   - ctx:  huỷ thì bỏ lần ghi.
//   - slot: bản cài vừa được cấp chứng chỉ.
//   - id:   agentID và certificate trong EnrollResponse, đã kiểm; installID để
//     chắc chắn đó vẫn là bản cài đã gửi yêu cầu.
//
// Trả ErrUninstalling khi Máy vừa bắt đầu gỡ Agent; lỗi khi bản cài đã bị thay
// giữa chừng hoặc ghi thất bại. Khi đó không có gì đổi.
func (s *State) saveEnrollment(ctx context.Context, slot installSlot, id storedIdentity) error {
	return s.inTx(ctx, "chứng chỉ", func(tx *sql.Tx) error {
		if uninstalling, err := isUninstalling(ctx, tx); err != nil {
			return err
		} else if uninstalling {
			return ErrUninstalling
		}
		result, err := tx.ExecContext(ctx, `UPDATE identity SET agent_id = ?, certificate = ?, enrolled_at = ? WHERE id = ? AND install_id = ?`,
			id.agentID, id.certificate, time.Now().UTC().Format(time.RFC3339), slot, id.installID)
		if err != nil {
			return fmt.Errorf("lưu chứng chỉ: %w", err)
		}
		if saved, err := result.RowsAffected(); err != nil || saved == 0 {
			return errors.Join(errors.New("lưu chứng chỉ: bản cài đã bị thay trong lúc đăng ký"), err)
		}
		if slot == currentInstall {
			return nil
		}
		if err := dropUplinkData(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM identity WHERE id = ?`, currentInstall); err != nil {
			return fmt.Errorf("bỏ danh tính cũ: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE identity SET id = ? WHERE id = ?`, currentInstall, nextInstall); err != nil {
			return fmt.Errorf("đổi sang danh tính mới: %w", err)
		}
		return nil
	})
}

// dropNextInstall bỏ bản cài mới mà server đã từ chối hẳn, để lần ra lệnh đăng
// ký lại sau là một yêu cầu mới. Bản cài hiện tại không đổi. Trả lỗi khi ghi tệp
// lỗi.
func (s *State) dropNextInstall(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM identity WHERE id = ?`, nextInstall); err != nil {
		return fmt.Errorf("bỏ bản cài bị từ chối: %w", err)
	}
	return nil
}

// machineGUID đọc GUID máy đã lưu lúc "cài", gửi trong Hello.machine_guid.
//
// Tham số:
//   - ctx: huỷ thì bỏ lần đọc.
//
// Trả GUID; lỗi khi máy chưa "cài" (chưa có dòng identity) hoặc đọc tệp lỗi.
func (s *State) machineGUID(ctx context.Context) (string, error) {
	var guid string
	if err := s.db.QueryRowContext(ctx, `SELECT machine_guid FROM identity WHERE id = 1`).Scan(&guid); err != nil {
		return "", fmt.Errorf("đọc machine_guid: %w", err)
	}
	return guid, nil
}
