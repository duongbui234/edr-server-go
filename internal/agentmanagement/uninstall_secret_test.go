package agentmanagement

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestLoadUninstallSecretsRejectsKeyOutsideDirectory kiểm tên phiên bản chỉ
// đọc được khoá trong thư mục đã chọn, kể cả khi tên là liên kết tượng trưng.
func TestLoadUninstallSecretsRejectsKeyOutsideDirectory(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "key")
	// Dữ liệu thử có đúng kích thước và quyền đọc để chỉ thử ranh giới thư mục.
	require.NoError(t, os.WriteFile(outside, make([]byte, uninstallKeyBytes), 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "v1")))
	_, err := LoadUninstallSecrets(dir, "v1")
	require.Error(t, err)
}
