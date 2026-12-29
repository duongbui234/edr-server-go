package packagecontract

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// opensslPublicKey là khoá công khai do "openssl ec -pubout" ghi ra, còn
// opensslKeyID là 16 chữ đầu của "openssl pkey -pubin -outform DER | sha256sum".
// Cặp này giữ định nghĩa mã khoá độc lập với mã Go. Chỉ có khoá công khai nên
// không phải bí mật.
const (
	opensslPublicKey = `-----BEGIN PUBLIC KEY-----
MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAEZpOtxWMTKIvD7bYnWF4ecKSURVzu
pI4+gbcQdpecITstpw2+WkS1kuvubqX8hLYHAfWc84pRASz6QF7KDnj6kQ==
-----END PUBLIC KEY-----
`
	opensslKeyID = "11cc280e94d1d23a"
)

// publicPEM sinh một cặp khoá trên đường cong curve và trả phần công khai dạng PEM.
func publicPEM(t *testing.T, curve elliptic.Curve) []byte {
	t.Helper()
	private, err := ecdsa.GenerateKey(curve, rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	require.NoError(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

// writeFile ghi data vào root/name, tạo thư mục cha nếu chưa có.
func writeFile(t *testing.T, root, name string, data []byte) {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(name))
	require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o755))
	require.NoError(t, os.WriteFile(full, data, 0o600))
}

// ignoredFiles trả tên các tệp bị bỏ qua, để so cả danh sách một lần.
func ignoredFiles(keys TrustedKeys) []string {
	var names []string
	for _, ignored := range keys.Ignored() {
		names = append(names, ignored.File)
	}
	return names
}

func TestParsePublicKeyPEMReadsKeysWrittenByOpenSSL(t *testing.T) {
	t.Parallel()
	pub, err := ParsePublicKeyPEM([]byte(opensslPublicKey))
	require.NoError(t, err)
	id, err := KeyIDOf(pub)
	require.NoError(t, err)
	require.Equal(t, opensslKeyID, id.String())
}

func TestParsePublicKeyPEMRejectsAnythingButOnePublicP256Key(t *testing.T) {
	t.Parallel()
	good := publicPEM(t, elliptic.P256())
	private := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: []byte{1, 2, 3}})
	tests := []struct {
		name string
		data []byte
		want string
	}{
		{name: "empty", data: nil, want: "không phải PEM"},
		{name: "text before the block", data: append([]byte("ghi chú\n"), good...), want: "không phải PEM"},
		{name: "text after the block", data: append(append([]byte{}, good...), "ghi chú"...), want: "một khoá công khai"},
		{name: "two public keys", data: append(append([]byte{}, good...), good...), want: "một khoá công khai"},
		{name: "private key", data: private, want: "khoá bí mật"},
		{name: "private key after a public key", data: append(append([]byte{}, good...), private...), want: "khoá bí mật"},
		{name: "cut off private key", data: private[:len(private)-10], want: "không phải PEM"},
		{name: "certificate block", data: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte{1}}), want: "PUBLIC KEY"},
		{name: "broken key bytes", data: pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: []byte{1}}), want: "hỏng"},
		{name: "wrong curve", data: publicPEM(t, elliptic.P384()), want: "P-256"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := ParsePublicKeyPEM(tt.data)
			require.Error(t, err)
			// Khối khoá bí mật bị cắt cụt không còn dòng END, nên chỉ cần nó bị từ chối.
			if tt.name != "cut off private key" {
				require.ErrorContains(t, err, tt.want)
			}
		})
	}
}

func TestLoadTrustedKeysTrustsEachKindSeparately(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFile(t, root, "agent/a.pem", []byte(opensslPublicKey))
	writeFile(t, root, "content/c.pem", publicPEM(t, elliptic.P256()))
	// Thư mục rules trống và tệp không phải .pem đều không phải lỗi.
	require.NoError(t, os.MkdirAll(filepath.Join(root, "rules"), 0o755))
	writeFile(t, root, "agent/README.md", []byte("ghi chú"))

	keys, err := LoadTrustedKeys(root)
	require.NoError(t, err)
	require.Empty(t, keys.Ignored())
	require.Len(t, keys.For(KindAgent), 1)
	require.Len(t, keys.For(KindContent), 1)
	require.Empty(t, keys.For(KindRules))

	id := keys.For(KindAgent)[0].ID
	require.Equal(t, opensslKeyID, id.String())
	require.Equal(t, "agent/a.pem", keys.For(KindAgent)[0].File)
	_, ok := keys.Find(KindAgent, id)
	require.True(t, ok)
	_, ok = keys.Find(KindContent, id)
	require.False(t, ok, "khoá của gói Agent không được mở gói bộ nhận diện")
}

func TestLoadTrustedKeysSkipsBadFilesAndKeepsGoodOnes(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFile(t, root, "agent/good.pem", publicPEM(t, elliptic.P256()))
	writeFile(t, root, "agent/broken.pem", []byte("-----BEGIN PUBLIC KEY-----\nxx\n"))
	writeFile(t, root, "agent/huge.pem", []byte(strings.Repeat("a", maxKeyFileBytes+1)))
	writeFile(t, root, "agent/p384.pem", publicPEM(t, elliptic.P384()))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "agent", "folder.pem"), 0o755))
	require.NoError(t, os.Symlink(filepath.Join(root, "missing"), filepath.Join(root, "agent", "dangling.pem")))
	// content là tệp chứ không phải thư mục: cả loại đó được nêu tên.
	writeFile(t, root, "content", []byte("x"))

	keys, err := LoadTrustedKeys(root)
	require.NoError(t, err)
	require.Len(t, keys.For(KindAgent), 1)
	require.Equal(t, "agent/good.pem", keys.For(KindAgent)[0].File)
	require.Equal(t, []string{
		"agent/broken.pem", "agent/dangling.pem", "agent/folder.pem", "agent/huge.pem", "agent/p384.pem", "content",
	}, ignoredFiles(keys))
}

func TestLoadTrustedKeysDistrustsKeyPlacedInTwoKinds(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	shared := publicPEM(t, elliptic.P256())
	writeFile(t, root, "agent/shared.pem", shared)
	writeFile(t, root, "rules/shared.pem", shared)
	writeFile(t, root, "rules/own.pem", publicPEM(t, elliptic.P256()))

	keys, err := LoadTrustedKeys(root)
	require.NoError(t, err)
	require.Empty(t, keys.For(KindAgent))
	require.Len(t, keys.For(KindRules), 1)
	require.Equal(t, []string{"agent/shared.pem", "rules/shared.pem"}, ignoredFiles(keys))
}

func TestLoadTrustedKeysCountsDuplicatesOnceAndCapsEachKind(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	same := publicPEM(t, elliptic.P256())
	writeFile(t, root, "content/one.pem", same)
	writeFile(t, root, "content/two.pem", same)
	for i := range maxKeyFilesPerKind + 1 {
		writeFile(t, root, fmt.Sprintf("agent/k%02d.pem", i), publicPEM(t, elliptic.P256()))
	}

	keys, err := LoadTrustedKeys(root)
	require.NoError(t, err)
	require.Len(t, keys.For(KindContent), 1)
	require.Len(t, keys.For(KindAgent), maxKeyFilesPerKind)
	require.Equal(t, []string{"agent/k10.pem"}, ignoredFiles(keys))
}

func TestLoadTrustedKeysFailsOnlyWithoutReadableRoot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	writeFile(t, root, "file", []byte("x"))
	for _, dir := range []string{filepath.Join(root, "missing"), filepath.Join(root, "file"), ""} {
		_, err := LoadTrustedKeys(dir)
		require.Error(t, err, dir)
		require.ErrorContains(t, err, dir)
	}
	// Thư mục gốc trống: chạy được, chưa loại nào có khoá.
	keys, err := LoadTrustedKeys(t.TempDir())
	require.NoError(t, err)
	require.Empty(t, keys.Ignored())
}
