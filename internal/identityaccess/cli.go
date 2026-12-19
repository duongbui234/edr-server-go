package identityaccess

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/netip"
	"os"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"golang.org/x/term"

	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/logging"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// commandConfig chỉ đọc cấu hình mà lệnh cục bộ sử dụng.
type commandConfig struct {
	// DatabaseURL xác định DB IAM và role được cấp cho tiến trình; thiếu thì dừng.
	DatabaseURL string `env:"EDR_IDENTITY_ACCESS_DATABASE_URL,required"`
	// AllowedCIDRs là các dải IP người triển khai đặt khi tạo chính sách.
	AllowedCIDRs string `env:"EDR_IDENTITY_ACCESS_ALLOWED_ADMIN_CIDRS"`
	config.Base
}

// Command chạy lệnh từ args của binary. stdin là terminal khi nhập ẩn,
// stdout nhận kết quả của lệnh liệt kê, stderr nhận lời nhắc và log. Lỗi cú
// pháp, đọc bí mật, thiếu uỷ quyền hay thao tác DB làm lệnh thất bại. Không
// đọc mật khẩu Administrator từ argv hoặc môi trường.
func Command(ctx context.Context, args []string, stdin *os.File, stdout, stderr io.Writer) error {
	switch {
	case len(args) == 1 && args[0] == "migrate":
		return migrateCommand(ctx)
	case len(args) >= 2 && args[0] == "admin" && args[1] == "init":
		return initCommand(ctx, args[2:], stdin, stderr)
	case len(args) == 2 && args[0] == "admin" && args[1] == "list":
		return listCommand(ctx, stdout, stderr)
	case len(args) >= 2 && args[0] == "admin" && args[1] == "recover":
		return recoverCommand(ctx, args[2:], stdin, stderr)
	default:
		return errors.New("dùng migrate, healthcheck, admin init --username <tên> [--password-file <tệp>], " +
			"admin list hoặc admin recover --user-id <UUID> --reason <lý do> [--rescue-cidr <CIDR>] [--password-file <tệp>]")
	}
}

// recoveryOperatorEnv là biến môi trường scripts/admin-recover.sh đặt từ
// SUDO_USER của máy chủ, tức người đã qua uỷ quyền sudo để chạy lệnh cố định.
const recoveryOperatorEnv = "EDR_RECOVERY_OPERATOR"

// recoveryOperator xác minh uỷ quyền OS trước khi chạm database: tiến trình
// phải chạy bằng UID 0 trong container IAM (service thường chạy bằng UID
// 65532, chỉ người có quyền Docker trên máy chủ mới exec được bằng root) và
// mang tên người vận hành do sudo xác thực. Trả ID ghi vào audit hoặc lỗi.
func recoveryOperator() (string, error) {
	operator := strings.TrimSpace(os.Getenv(recoveryOperatorEnv))
	if os.Geteuid() != 0 || operator == "" || !validUsername(operator) {
		return "", errors.New("admin recover cần chạy qua scripts/admin-recover.sh với sudo trên máy chủ")
	}
	return "sudo:" + operator, nil
}

// openRuntime đọc cấu hình lệnh và mở DB bằng role runtime. stderr nhận log
// của bộ ghi audit. Trả store, hàm đóng và lỗi nếu cấu hình hoặc kết nối sai.
func openRuntime(ctx context.Context, stderr io.Writer) (*Store, func(), error) {
	var cfg commandConfig
	if err := config.Load(&cfg); err != nil {
		return nil, nil, err
	}
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, nil, err
	}
	recorder := audit.New(Name, logging.New(stderr, Name, cfg.LogLevel), prometheus.NewRegistry())
	return NewStore(db, recorder), func() { _ = db.Close() }, nil
}

// listCommand in các Administrator (kể cả đang khoá) ra stdout để người vận
// hành chọn ID cần khôi phục. Chỉ đọc; không in hash hay dữ liệu phiên.
func listCommand(ctx context.Context, stdout, stderr io.Writer) error {
	store, closeDB, err := openRuntime(ctx, stderr)
	if err != nil {
		return err
	}
	defer closeDB()
	rows, err := store.db.QueryContext(ctx, `
		SELECT id, username, manually_locked, coalesce(locked_until > now(), false), must_change_password
		FROM iam_users WHERE role = 'administrator' AND deleted_at IS NULL ORDER BY created_at, id
	`)
	if err != nil {
		return errors.New("không đọc được danh sách Administrator")
	}
	defer func() { _ = rows.Close() }()
	_, _ = fmt.Fprintln(stdout, "ID\tTên\tKhoá thủ công\tKhoá tạm\tPhải đổi mật khẩu")
	for rows.Next() {
		var id, username string
		var manual, temporary, mustChange bool
		if err := rows.Scan(&id, &username, &manual, &temporary, &mustChange); err != nil {
			return errors.New("không đọc được danh sách Administrator")
		}
		_, _ = fmt.Fprintf(stdout, "%s\t%q\t%t\t%t\t%t\n", id, username, manual, temporary, mustChange)
	}
	return rows.Err()
}

// recoverCommand khôi phục một Administrator theo ID. args gồm --user-id,
// --reason (access_lost hoặc admin_ip_blocked), --rescue-cidr tuỳ chọn và
// --password-file tuỳ chọn. Kiểm uỷ quyền OS trước mọi kết nối database.
func recoverCommand(ctx context.Context, args []string, stdin *os.File, stderr io.Writer) error {
	operator, err := recoveryOperator()
	if err != nil {
		return err
	}
	flags := flag.NewFlagSet("admin recover", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // Không in lại giá trị truyền nhầm qua argv.
	userID := flags.String("user-id", "", "UUID Administrator cần khôi phục")
	reason := flags.String("reason", "", "access_lost hoặc admin_ip_blocked")
	rescue := flags.String("rescue-cidr", "", "CIDR chứa IP sẽ dùng để đăng nhập")
	path := flags.String("password-file", "", "tệp bí mật chứa mật khẩu tạm")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return errors.New("tham số: admin recover --user-id <UUID> --reason <lý do> [--rescue-cidr <CIDR>] [--password-file <tệp>]")
	}
	id, err := uuid.Parse(*userID)
	if err != nil {
		return errors.New("--user-id cần UUID của Administrator (xem admin list)")
	}
	var cidr netip.Prefix
	if *rescue != "" {
		if cidr, err = netip.ParsePrefix(*rescue); err != nil {
			return errors.New("--rescue-cidr cần một CIDR hợp lệ")
		}
	}
	password, err := readAdminPassword(*path, stdin, stderr)
	if err != nil {
		return err
	}
	defer clear(password)
	store, closeDB, err := openRuntime(ctx, stderr)
	if err != nil {
		return err
	}
	defer closeDB()
	return store.RecoverAdmin(ctx, id, password, operator, *reason, cidr)
}

// migrateCommand đọc chuỗi kết nối của role migration và danh sách CIDR phân
// tách bởi dấu phẩy. Trả lỗi nếu thiếu cấu hình, không kết nối hay migrate lỗi.
func migrateCommand(ctx context.Context) error {
	var cfg commandConfig
	if err := config.Load(&cfg); err != nil {
		return err
	}
	var prefixes []netip.Prefix
	for prefix := range strings.SplitSeq(cfg.AllowedCIDRs, ",") {
		cidr, err := netip.ParsePrefix(strings.TrimSpace(prefix))
		if err != nil {
			return errors.New("EDR_IDENTITY_ACCESS_ALLOWED_ADMIN_CIDRS cần danh sách CIDR hợp lệ")
		}
		prefixes = append(prefixes, cidr)
	}
	db, err := postgres.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	return Migrate(ctx, db, prefixes)
}

// initCommand đọc tên và nguồn mật khẩu từ args của admin init, sau đó chạy
// bootstrap với DB runtime. stdin nhận nhập ẩn, stderr nhận nhắc và log lỗi.
func initCommand(ctx context.Context, args []string, stdin *os.File, stderr io.Writer) error {
	flags := flag.NewFlagSet("admin init", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // Lỗi flag có thể chứa giá trị truyền nhầm qua argv.
	username := flags.String("username", "", "tên Administrator")
	path := flags.String("password-file", "", "tệp bí mật chứa mật khẩu")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *username == "" {
		return errors.New("tham số: admin init --username <tên> [--password-file <tệp>]")
	}
	password, err := readAdminPassword(*path, stdin, stderr)
	if err != nil {
		return err
	}
	defer clear(password)
	store, closeDB, err := openRuntime(ctx, stderr)
	if err != nil {
		return err
	}
	defer closeDB()
	return store.InitAdmin(ctx, *username, password, strconv.Itoa(os.Geteuid()))
}

// readAdminPassword đọc một dòng từ tệp path do người triển khai chỉ định,
// hoặc đọc ẩn từ terminal stdin và gửi lời nhắc vào stderr. Trả lỗi khi nguồn
// không đọc được, quá giới hạn, hoặc stdin không phải terminal.
func readAdminPassword(path string, stdin *os.File, stderr io.Writer) ([]byte, error) {
	if path == "" {
		fd := int(stdin.Fd()) // File descriptor có kiểu int trong API của term.
		if !term.IsTerminal(fd) {
			return nil, errors.New("nhập mật khẩu qua terminal hoặc dùng --password-file")
		}
		_, _ = fmt.Fprint(stderr, "Mật khẩu Administrator: ")
		password, err := term.ReadPassword(fd)
		_, _ = fmt.Fprintln(stderr)
		return password, err
	}

	file, err := os.Open(path) // #nosec G304 -- đường dẫn tệp bí mật do người vận hành chỉ định
	if err != nil {
		return nil, errors.New("không mở được tệp mật khẩu Administrator")
	}
	defer func() { _ = file.Close() }()
	// Giới hạn số byte cho ký tự UTF-8, CRLF của tệp một dòng và byte báo vượt hạn.
	const maxFileBytes = passwordMax*utf8.UTFMax + 2
	password, err := io.ReadAll(io.LimitReader(file, maxFileBytes+1))
	if err != nil || len(password) > maxFileBytes {
		clear(password)
		return nil, errors.New("không đọc được tệp mật khẩu Administrator trong giới hạn")
	}
	// Bỏ đúng ký tự xuống dòng cuối tệp, giữ nguyên khoảng trắng của mật khẩu.
	if bytes.HasSuffix(password, []byte("\n")) {
		password = bytes.TrimSuffix(bytes.TrimSuffix(password, []byte("\n")), []byte("\r"))
	}
	if bytes.ContainsAny(password, "\r\n") {
		clear(password)
		return nil, errors.New("tệp mật khẩu Administrator cần chứa đúng một dòng")
	}
	return password, nil
}
