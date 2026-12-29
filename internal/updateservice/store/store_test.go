package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestOpenLeavesStoreEmpty: thử ghi lúc mở không để lại tệp nào, kể cả khi lần chạy trước
// chết giữa chừng và còn sót tệp thử.
func TestOpenLeavesStoreEmpty(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, probeName), []byte("sót"), 0o600))
	files, err := Open(dir)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, files.Close()) })
	left, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Empty(t, left)
}

// TestOpenRefusesUnusableDirectory: kho không có, hoặc chỉ đọc, thì không mở được và lỗi
// nêu đường dẫn để người vận hành biết phải xem volume nào.
func TestOpenRefusesUnusableDirectory(t *testing.T) {
	t.Run("không có thư mục", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "khong-co")
		_, err := Open(dir)
		require.ErrorContains(t, err, dir)
	})
	t.Run("thư mục chỉ đọc", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ghi được vào thư mục chỉ đọc")
		}
		dir := t.TempDir()
		require.NoError(t, os.Chmod(dir, 0o500))       // #nosec G302 -- thư mục cần quyền x để mở
		t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) // #nosec G302 -- trả quyền để TempDir dọn được
		_, err := Open(dir)
		require.ErrorContains(t, err, "không ghi được")
		require.ErrorContains(t, err, dir)
	})
}

// TestFreeBytesReportsVolumeSpace: số trả về là chỗ trống thật của volume, không phải 0.
func TestFreeBytesReportsVolumeSpace(t *testing.T) {
	files, err := Open(t.TempDir())
	require.NoError(t, err)
	free, err := files.FreeBytes()
	require.NoError(t, err)
	require.Positive(t, free)
	require.NoError(t, files.Close())
	_, err = files.FreeBytes()
	require.Error(t, err, "kho đã đóng thì không trả số cũ")
}
