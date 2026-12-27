package agentmanagement

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

// TestLoadUninstallSecretsRejectsKeyOutsideDirectory kiểm tên phiên bản chỉ
// đọc được khoá trong thư mục đã chọn, kể cả khi tên là liên kết tượng trưng.
func TestLoadUninstallSecretsRejectsKeyOutsideDirectory(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(t.TempDir(), "key")
	// Dữ liệu thử có đúng kích thước và quyền đọc để chỉ thử ranh giới thư mục.
	require.NoError(t, os.WriteFile(outside, make([]byte, 32), 0o600))
	require.NoError(t, os.Symlink(outside, filepath.Join(dir, "v1")))
	_, err := LoadUninstallSecrets(dir, "v1")
	require.Error(t, err)
}

// TestUninstallSecretStoredBeforeSecretboxStillOpens giữ khuôn của bản mã đã nằm trong PostgreSQL. Bản mã và bí mật
// dưới đây do mã trước khi chuyển phần mã hoá sang internal/platform/secretbox sinh ra (khoá là các byte 0…31), nên
// test đỏ nghĩa là sau khi nâng cấp, bí mật mã gỡ đã lưu không mở được nữa.
func TestUninstallSecretStoredBeforeSecretboxStillOpens(t *testing.T) {
	dir := t.TempDir()
	key := make([]byte, 32) // Khoá thử cố định, chỉ dùng cho bản mã mẫu này.
	for i := range key {
		key[i] = byte(i)
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, "v1"), key, 0o600))
	stored, err := hex.DecodeString("cac196de2572461e6ec1662c3fc0fcb87ee1c42bceee177798340328175196c9f01b9f0a" +
		"8522090d895e16d99acf80cea546cdb28f5bf0b403f7a435")
	require.NoError(t, err)

	secrets, err := LoadUninstallSecrets(dir, "v1")
	require.NoError(t, err)
	opened, err := secrets.open(uuid.MustParse("7c0c5a7e-2f10-4d8b-9a3e-0b6f1d2c3e4f"), "v1", stored)
	require.NoError(t, err)
	require.Equal(t, "b1fa2ceb2ce94b77d91577dd58d9bea6fe19af8d75747f0e13ed48adc9f21cc1", hex.EncodeToString(opened))
}
