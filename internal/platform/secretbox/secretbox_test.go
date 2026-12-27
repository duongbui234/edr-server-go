package secretbox_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
)

// newBox tạo một khoá mới trong thư mục tạm rồi nạp, như job khởi tạo và dịch vụ làm trong lab.
func newBox(t *testing.T, dir, version string) *secretbox.Box {
	t.Helper()
	require.NoError(t, secretbox.Init(dir, version))
	box, err := secretbox.Load(dir, version)
	require.NoError(t, err)
	return box
}

// Bản mã chỉ mở được bằng đúng ngữ cảnh (AAD) lúc mã hoá, và không chứa dữ liệu gốc.
func TestSealOpensOnlyWithSameContext(t *testing.T) {
	t.Parallel()
	box := newBox(t, t.TempDir(), "v1")
	secret := []byte("khoa-rieng-can-giu-kin")
	sealed := box.Seal(secret, []byte("dich:siem.lab:6514"))
	require.NotContains(t, string(sealed), string(secret))

	opened, err := box.Open("v1", sealed, []byte("dich:siem.lab:6514"))
	require.NoError(t, err)
	require.Equal(t, secret, opened)

	// Đổi đích, sửa một byte hay cắt cụt đều làm xác thực thất bại.
	_, err = box.Open("v1", sealed, []byte("dich:ke-xau:6514"))
	require.Error(t, err)
	tampered := append([]byte(nil), sealed...)
	tampered[len(tampered)-1] ^= 1
	_, err = box.Open("v1", tampered, []byte("dich:siem.lab:6514"))
	require.Error(t, err)
	_, err = box.Open("v1", sealed[:4], []byte("dich:siem.lab:6514"))
	require.Error(t, err)
}

// Hai lần mã hoá cùng dữ liệu cho hai bản mã khác nhau, vì nonce sinh ngẫu nhiên.
func TestSealUsesFreshNonceEachTime(t *testing.T) {
	t.Parallel()
	box := newBox(t, t.TempDir(), "v1")
	require.NotEqual(t, box.Seal([]byte("x"), nil), box.Seal([]byte("x"), nil))
}

// Đổi phiên bản khoá hiện hành vẫn mở được bản mã của khoá cũ còn trong thư mục; mất tệp khoá thì không.
func TestOpenLoadsTheVersionStoredNextToTheCiphertext(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sealed := newBox(t, dir, "v1").Seal([]byte("bi-mat"), []byte("aad"))
	current := newBox(t, dir, "v2")
	require.Equal(t, "v2", current.Version())

	opened, err := current.Open("v1", sealed, []byte("aad"))
	require.NoError(t, err)
	require.Equal(t, []byte("bi-mat"), opened)

	require.NoError(t, os.Remove(filepath.Join(dir, "v1")))
	_, err = current.Open("v1", sealed, []byte("aad"))
	require.ErrorIs(t, err, fs.ErrNotExist)
}

// Init chạy lại không thay khoá đã có: thay khoá là mất mọi bí mật đã lưu.
func TestInitKeepsAnExistingKey(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, secretbox.Init(dir, "v1"))
	first, err := os.ReadFile(filepath.Join(dir, "v1"))
	require.NoError(t, err)
	require.Len(t, first, 32)
	info, err := os.Stat(filepath.Join(dir, "v1"))
	require.NoError(t, err)
	require.Equal(t, fs.FileMode(0o600), info.Mode().Perm(), "chỉ chủ tệp đọc được khoá")

	require.NoError(t, secretbox.Init(dir, "v1"))
	second, err := os.ReadFile(filepath.Join(dir, "v1"))
	require.NoError(t, err)
	require.Equal(t, first, second)
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 1, "tệp tạm phải được dọn")
}

// Tệp khoá sai dạng bị từ chối thay vì dùng tạm, kể cả khi Init gặp nó.
func TestLoadRejectsUnsafeKeyFiles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string                         // Tên ca.
		prepare func(t *testing.T, dir string) // Đặt một tệp "v1" hỏng vào thư mục khoá.
	}{
		{name: "người khác đọc được", prepare: func(t *testing.T, dir string) {
			require.NoError(t, os.WriteFile(filepath.Join(dir, "v1"), make([]byte, 32), 0o600))
			require.NoError(t, os.Chmod(filepath.Join(dir, "v1"), 0o644))
		}},
		{name: "sai độ dài", prepare: func(t *testing.T, dir string) {
			require.NoError(t, os.WriteFile(filepath.Join(dir, "v1"), make([]byte, 16), 0o600))
		}},
		{name: "không phải tệp thường", prepare: func(t *testing.T, dir string) {
			require.NoError(t, os.Mkdir(filepath.Join(dir, "v1"), 0o700))
		}},
		{name: "liên kết ra ngoài thư mục", prepare: func(t *testing.T, dir string) {
			outside := filepath.Join(t.TempDir(), "key")
			require.NoError(t, os.WriteFile(outside, make([]byte, 32), 0o600))
			require.NoError(t, os.Symlink(outside, filepath.Join(dir, "v1")))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			tt.prepare(t, dir)
			_, err := secretbox.Load(dir, "v1")
			require.Error(t, err)
			require.NotErrorIs(t, err, fs.ErrNotExist)
			require.Error(t, secretbox.Init(dir, "v1"))
		})
	}
}

// Tên phiên bản là tên tệp, nên chỉ nhận chữ, số, gạch nối và gạch dưới.
func TestCheckRefusesNamesThatAreNotPlainFileNames(t *testing.T) {
	t.Parallel()
	require.NoError(t, secretbox.Check("/etc/edr/integration-key", "v1"))
	for _, version := range []string{"", ".", "..", "../v1", "a/b", ".hidden", "v 1"} {
		require.Error(t, secretbox.Check("/etc/edr/integration-key", version), "%q", version)
	}
	require.Error(t, secretbox.Check("", "v1"))
	_, err := secretbox.Load(t.TempDir(), "../v1")
	require.Error(t, err)
}

// Thiếu tệp khoá trả lỗi nhận ra được, để dịch vụ vẫn chạy và chỉ từ chối việc cần khoá.
func TestLoadReportsAMissingKey(t *testing.T) {
	t.Parallel()
	_, err := secretbox.Load(t.TempDir(), "v1")
	require.ErrorIs(t, err, fs.ErrNotExist)
}
