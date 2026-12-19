package identityaccess_test

import (
	"io"
	"os"
	"strings"
	"testing"

	"github.com/duongbui234/edr-server-go/internal/identityaccess"
)

// TestAdminInitInput kiểm biên CLI với stdin không phải terminal và argv.
func TestAdminInitInput(t *testing.T) {
	// stdin trong lab tự động có thể là pipe; phải chỉ định tệp bí mật.
	input, output, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = input.Close() }()
	defer func() { _ = output.Close() }()
	const value = "a test value that must not get logged"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"admin", "init", "--username", "first"}, "terminal"},
		{[]string{"admin", "init", "--username", "first", "--password", value}, "tham số"},
	} {
		err := identityaccess.Command(t.Context(), tc.args, input, io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), value) {
			t.Fatalf("lỗi CLI = %v, cần thông điệp %q không chứa dữ liệu nhập", err, tc.want)
		}
	}
}

// TestArgon2id kiểm giới hạn Unicode, salt riêng và so mật khẩu từ hash đã lưu.
func TestArgon2id(t *testing.T) {
	if _, err := identityaccess.HashPassword([]byte(strings.Repeat("ộ", 11))); err == nil {
		t.Fatal("chấp nhận mật khẩu 11 ký tự")
	}
	password := []byte(strings.Repeat("ộ", 64))
	hash, err := identityaccess.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	other, err := identityaccess.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(hash, "$argon2id$v=19$m=19456,t=2,p=1$") || hash == other ||
		!identityaccess.VerifyPassword(password, hash) ||
		identityaccess.VerifyPassword([]byte(strings.Repeat("ệ", 64)), hash) ||
		identityaccess.VerifyPassword(password, hash+"\n") {
		t.Fatal("tham số, salt hoặc kết quả kiểm mật khẩu không đúng")
	}
}

// TestAdminRecoverRequiresOperator kiểm admin recover từ chối trước khi đọc
// cấu hình hay mở database khi tiến trình không chạy bằng UID 0 hoặc thiếu
// tên người vận hành do scripts/admin-recover.sh đặt từ SUDO_USER.
func TestAdminRecoverRequiresOperator(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("kiểm nhánh không phải root; tiến trình test đang chạy bằng root")
	}
	// Không đặt EDR_IDENTITY_ACCESS_DATABASE_URL: nếu lệnh đi tới bước mở DB,
	// lỗi sẽ là thiếu cấu hình thay vì lỗi uỷ quyền.
	t.Setenv("EDR_RECOVERY_OPERATOR", "operator")
	args := []string{"admin", "recover", "--user-id", "03f82e0a-836e-456e-95d3-e1e06ebbc75b", "--reason", "access_lost"}
	err := identityaccess.Command(t.Context(), args, os.Stdin, io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "admin-recover.sh") {
		t.Fatalf("admin recover không uỷ quyền: %v, muốn lỗi yêu cầu sudo", err)
	}
}
