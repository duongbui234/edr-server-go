package packagetool

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

func TestKeygenProtectsThePrivateKey(t *testing.T) {
	t.Parallel()
	p := newPublisher(t)
	out := mustRun(t, "keygen", "--kind", "agent", "--out", p.path("moi/k"))
	private, public := value(t, out, "private_key"), value(t, out, "public_key")
	require.Equal(t, p.path("moi/k/private.pem"), private)
	require.Equal(t, p.path("moi/k/"+value(t, out, "key_id")+".pem"), public)

	info, err := os.Stat(private)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	info, err = os.Stat(filepath.Dir(private))
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o700), info.Mode().Perm())
	// Tệp khoá công khai không được dính phần bí mật, và server phải đọc được.
	data, err := os.ReadFile(public)
	require.NoError(t, err)
	_, err = packagecontract.ParsePublicKeyPEM(data)
	require.NoError(t, err)
}

func TestKeygenNeverOverwrites(t *testing.T) {
	t.Parallel()
	p := newPublisher(t)
	private := p.key("agent", "k")
	before, err := os.ReadFile(private)
	require.NoError(t, err)
	_, _, err = run("keygen", "--kind", "content", "--out", p.path("k"))
	require.ErrorContains(t, err, "không ghi đè")
	after, err := os.ReadFile(private)
	require.NoError(t, err)
	// So bằng True để khi sai, test không in khoá ra log.
	require.True(t, string(before) == string(after), "khoá cũ đã bị đổi")
	entries, err := os.ReadDir(p.path("k"))
	require.NoError(t, err)
	require.Len(t, entries, 2, "lần chạy hỏng không được để lại khoá công khai mồ côi")

	// Liên kết mềm trỏ vào chỗ trống cũng tính là "đã có": đi theo nó thì khoá sẽ
	// được ghi ra nơi người chạy không thấy.
	require.NoError(t, os.Mkdir(p.path("link"), 0o700))
	require.NoError(t, os.Symlink(p.path("cho-khac"), p.path("link/private.pem")))
	_, _, err = run("keygen", "--kind", "agent", "--out", p.path("link"))
	require.ErrorContains(t, err, "không ghi đè")
	require.NoFileExists(t, p.path("cho-khac"))
}

// openssl chạy một lệnh OpenSSL thật. Thiếu nó thì test hỏng chứ không bỏ qua, vì
// scripts/lab-env.sh cũng cần đúng công cụ này.
func openssl(t *testing.T, args ...string) []byte {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "openssl", args...).Output()
	require.NoError(t, err, "openssl %v", args)
	return out
}

// TestOpenSSLAndKeygenKeysAreInterchangeable: lab sinh khoá bằng OpenSSL, bên phát
// hành sinh bằng keygen; hai loại phải ký và kiểm được như nhau (06.20 mục 14).
func TestOpenSSLAndKeygenKeysAreInterchangeable(t *testing.T) {
	t.Parallel()
	// Mỗi ca là một cách OpenSSL ghi khoá bí mật ra tệp.
	tests := []struct {
		name     string
		generate func(t *testing.T, path string)
	}{
		{name: "genpkey PKCS8", generate: func(t *testing.T, path string) {
			openssl(t, "genpkey", "-algorithm", "EC", "-pkeyopt", "ec_paramgen_curve:P-256", "-out", path)
		}},
		{name: "ecparam SEC1 with parameters", generate: func(t *testing.T, path string) {
			openssl(t, "ecparam", "-name", "prime256v1", "-genkey", "-out", path)
		}},
		{name: "ecparam SEC1 without parameters", generate: func(t *testing.T, path string) {
			openssl(t, "ecparam", "-name", "prime256v1", "-genkey", "-noout", "-out", path)
		}},
		{name: "keygen", generate: func(t *testing.T, path string) {
			dir := filepath.Dir(path)
			mustRun(t, "keygen", "--kind", "agent", "--out", filepath.Join(dir, "sinh"))
			require.NoError(t, os.Rename(filepath.Join(dir, "sinh", "private.pem"), path))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			p := newPublisher(t)
			private := p.path("khoa.pem")
			tt.generate(t, private)

			// OpenSSL suy khoá công khai từ khoá bí mật, kể cả tệp của keygen có dòng
			// loại gói đứng trước khối PEM; server đọc được tệp đó.
			keys := t.TempDir()
			require.NoError(t, os.Mkdir(filepath.Join(keys, "agent"), 0o755))
			public := filepath.Join(keys, "agent", "openssl.pem")
			openssl(t, "pkey", "-in", private, "-pubout", "-out", public)
			sum := sha256.Sum256(openssl(t, "pkey", "-pubin", "-in", public, "-outform", "DER"))

			out := p.path("goi.edrpkg")
			mustRun(t, p.agentArgs(private, out)...)
			verified := mustRun(t, "verify", "--keys", keys, out)
			require.Equal(t, hex.EncodeToString(sum[:packagecontract.KeyIDSize]), value(t, verified, "verified_key_id"))

			// OpenSSL tự kiểm chữ ký số mà công cụ ghi, để biết Agent viết bằng thư
			// viện khác cũng kiểm được.
			f, err := os.Open(out)
			require.NoError(t, err)
			defer func() { _ = f.Close() }()
			header, err := packagecontract.ReadHeader(f)
			require.NoError(t, err)
			signed := p.file("signed.bin", "EDR-PACKAGE-MANIFEST-V1\n"+string(header.Manifest))
			signature := p.file("signature.der", string(header.Signatures[0].DER))
			openssl(t, "dgst", "-sha256", "-verify", public, "-signature", signature, signed)
		})
	}
}

func TestKeysWithoutAKindOnlyWarn(t *testing.T) {
	t.Parallel()
	p := newPublisher(t)
	private := p.path("khoa.pem")
	openssl(t, "genpkey", "-algorithm", "EC", "-pkeyopt", "ec_paramgen_curve:P-256", "-out", private)
	_, stderr, err := run(p.agentArgs(private, p.path("a.edrpkg"))...)
	require.NoError(t, err)
	require.Contains(t, stderr, "không ghi loại gói")

	_, stderr, err = run(p.agentArgs(p.key("agent", "k"), p.path("b.edrpkg"))...)
	require.NoError(t, err)
	require.Empty(t, stderr)
}

// privatePEM ghi một khoá bí mật bất kỳ thành khối PKCS #8.
func privatePEM(t *testing.T, key any) []byte {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

func TestParsePrivateKeyAcceptsOnlyOneP256Key(t *testing.T) {
	t.Parallel()
	p256, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	publicDER, err := x509.MarshalPKIXPublicKey(&p256.PublicKey)
	require.NoError(t, err)
	good := string(privatePEM(t, p256))
	tests := []struct {
		name string
		data string
		kind packagecontract.Kind
		want string // Rỗng nghĩa là đọc được, với loại gói là kind.
	}{
		{name: "no label", data: good},
		{name: "label", data: "edr-package-kind: rules\n" + good, kind: packagecontract.KindRules},
		{name: "label saved on Windows", data: "edr-package-kind: rules\r\n" + good, kind: packagecontract.KindRules},
		{name: "label of unknown kind", data: "edr-package-kind: linux\n" + good, want: "loại gói không có"},
		{name: "empty", data: "", want: "không chứa khoá bí mật"},
		{name: "not PEM", data: "mật khẩu", want: "không chứa khoá bí mật"},
		{name: "public key", data: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER})), want: "khoá công khai"},
		{name: "certificate", data: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte{1}})), want: "CERTIFICATE"},
		{name: "two keys", data: good + good, want: "hơn một khoá"},
		{name: "wrong curve", data: string(privatePEM(t, p384)), want: "P-256"},
		{name: "wrong algorithm", data: string(privatePEM(t, ed)), want: "P-256"},
		{name: "broken PKCS8", data: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte{1}})), want: "hỏng"},
		{name: "broken SEC1", data: string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: []byte{1}})), want: "hỏng"},
		{name: "encrypted PKCS8", data: string(pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: []byte{1}})), want: "mật khẩu"},
		{name: "encrypted SEC1", data: string(pem.EncodeToMemory(&pem.Block{
			Type: "EC PRIVATE KEY", Headers: map[string]string{"DEK-Info": "AES-256-CBC,00"}, Bytes: []byte{1},
		})), want: "mật khẩu"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			key, err := parsePrivateKey([]byte(tt.data))
			if tt.want != "" {
				require.ErrorContains(t, err, tt.want)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.kind, key.kind)
			require.True(t, key.private.Equal(p256), "đọc ra khoá khác")
		})
	}
}

func TestReadPrivateKeyFileStopsAtLargeFiles(t *testing.T) {
	t.Parallel()
	p := newPublisher(t)
	path := p.file("lon.bin", "")
	require.NoError(t, os.Truncate(path, 1<<30)) // Tệp thưa 1 GiB, không chiếm đĩa.
	_, err := readPrivateKeyFile(path)
	require.ErrorContains(t, err, "không phải khoá")
	_, err = readPrivateKeyFile(p.path("khong-co"))
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestCreateFileRemovesHalfWrittenFiles(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "goi.edrpkg")
	full := errors.New("đĩa đầy")
	err := createFile(path, 0o644, func(w io.Writer) error {
		_, writeErr := io.WriteString(w, "một nửa")
		return errors.Join(writeErr, full)
	})
	require.ErrorIs(t, err, full)
	require.NoFileExists(t, path)
}
