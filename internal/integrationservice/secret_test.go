package integrationservice

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	contract "github.com/duongbui234/edr-server-go/internal/contract/integrationservicecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
)

// TestIocSecretOpensOnlyForTheSavedDestination: mật khẩu đã mã hoá của một nguồn IoC chỉ mở được với đúng nguồn, cách
// đăng nhập, máy chủ, cổng, CA và tên đăng nhập lúc mã hoá (06.22 mục 37.2). Nhờ vậy chép dòng sang nguồn khác hay sửa
// đích thẳng trong database không làm service gửi mật khẩu tới chỗ khác.
func TestIocSecretOpensOnlyForTheSavedDestination(t *testing.T) {
	dir := t.TempDir()                            // Thư mục khoá riêng của test.
	require.NoError(t, secretbox.Init(dir, "v1")) // Sinh khoá như job integration-key-init.
	box, err := secretbox.Load(dir, "v1")
	require.NoError(t, err)
	saved := iocSource{
		ID:         uuid.New(),                 // Nguồn sở hữu bí mật.
		URL:        "https://taxii.example/c/", // Máy chủ và cổng 443 là đích bí mật được gửi tới.
		AuthKind:   contract.IocAuthBasic,
		Username:   "edr",
		CAPEM:      "CA của CERT", // Đổi CA là đổi bên được tin khi bắt tay TLS.
		KeyVersion: box.Version(),
	}
	saved.Sealed = box.Seal([]byte("mat-khau"), iocSecretAAD(saved))

	// Đổi đường dẫn vẫn cùng đích nên vẫn mở được (Đ42). Phép này cũng cho thấy các phép từ chối bên dưới không đạt
	// nhờ một thiết lập hỏng.
	samePlace := saved
	samePlace.URL = "https://taxii.example/khac/"
	plain, err := openIocSecret(dir, samePlace)
	require.NoError(t, err)
	require.Equal(t, "mat-khau", string(plain))

	for name, move := range map[string]func(*iocSource){
		"nguồn khác":     func(s *iocSource) { s.ID = uuid.New() },
		"cách đăng nhập": func(s *iocSource) { s.AuthKind = contract.IocAuthBearer },
		"máy chủ":        func(s *iocSource) { s.URL = "https://ke-xau.example/c/" },
		"cổng":           func(s *iocSource) { s.URL = "https://taxii.example:8443/c/" },
		"CA":             func(s *iocSource) { s.CAPEM = "CA khác" },
		"tên đăng nhập":  func(s *iocSource) { s.Username = "khac" },
	} {
		t.Run(name, func(t *testing.T) {
			moved := saved // Bản sao của cấu hình; bản mã giữ nguyên.
			move(&moved)
			_, err := openIocSecret(dir, moved)
			require.Error(t, err)
		})
	}
}
