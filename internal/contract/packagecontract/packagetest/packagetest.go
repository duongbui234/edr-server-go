// Package packagetest đóng vai bên phát hành và kho gói cho test của các container dùng
// gói cập nhật: sinh khoá, ký gói bằng chính packagecontract, và đặt gói vào một thư mục
// xếp như volume package-store (06.20 mục 3). Chỉ test dùng gói này; khoá sinh ra chỉ
// sống trong tiến trình test.
package packagetest

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// Content là một tệp của gói cùng nội dung của nó.
type Content struct {
	Name string // Tên tệp trong manifest và trong kho.
	Data []byte // Nội dung; manifest cần ít nhất một byte.
}

// Publisher là một bên phát hành giả, giữ một khoá ký cho mỗi loại gói.
type Publisher struct {
	keys    map[packagecontract.Kind]*ecdsa.PrivateKey // Khoá ký theo loại gói.
	keysDir string                                     // Xem KeysDir.
}

// NewPublisher sinh ba khoá ký và ghi phần công khai của chúng ra một thư mục tạm.
func NewPublisher(t testing.TB) *Publisher {
	t.Helper()
	p := &Publisher{keys: make(map[packagecontract.Kind]*ecdsa.PrivateKey), keysDir: t.TempDir()}
	for _, kind := range packagecontract.Kinds() {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)
		der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
		require.NoError(t, err)
		dir := filepath.Join(p.keysDir, string(kind))
		require.NoError(t, os.Mkdir(dir, 0o700))
		public := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
		require.NoError(t, os.WriteFile(filepath.Join(dir, "test.pem"), public, 0o600))
		p.keys[kind] = key
	}
	return p
}

// KeysDir trả thư mục khoá công khai, xếp như EDR_AGENT_SIM_PACKAGE_KEYS_DIR cần: mỗi
// loại gói một thư mục con.
func (p *Publisher) KeysDir() string { return p.keysDir }

// Keys đọc KeysDir bằng LoadTrustedKeys, như một bên tin bên phát hành này.
func (p *Publisher) Keys(t testing.TB) packagecontract.TrustedKeys {
	t.Helper()
	keys, err := packagecontract.LoadTrustedKeys(p.keysDir)
	require.NoError(t, err)
	require.Empty(t, keys.Ignored())
	return keys
}

// Sign dựng phần đầu có chữ ký số của một gói.
//
// manifest: mọi trường trừ Files. signer: loại của khoá dùng để ký, bình thường là
// manifest.Kind; loại khác để thử khoá sai loại. files: các tệp của gói; Files trong
// manifest được tính từ đây.
func (p *Publisher) Sign(t testing.TB, manifest packagecontract.Manifest, signer packagecontract.Kind, files ...Content) packagecontract.Header {
	t.Helper()
	manifest.Files = nil
	for _, content := range files {
		file, err := packagecontract.NewFile(content.Name, bytes.NewReader(content.Data))
		require.NoError(t, err)
		manifest.Files = append(manifest.Files, file)
	}
	header, err := packagecontract.NewHeader(manifest)
	require.NoError(t, err)
	require.NoError(t, header.AddSignature(p.keys[signer]))
	return header
}

// Publish ký một gói đúng cách rồi đặt nó vào kho như Update Service làm sau khi nhận.
//
// store: gốc của kho. manifest, files: như Sign.
//
// Trả phần đầu đã ký và thư mục của gói trong kho.
func (p *Publisher) Publish(t testing.TB, store string, manifest packagecontract.Manifest, files ...Content) (packagecontract.Header, string) {
	t.Helper()
	header := p.Sign(t, manifest, manifest.Kind, files...)
	return header, Put(t, store, manifest, header, files...)
}

// Put ghi package.manifest và các tệp vào đúng thư mục của gói, không kiểm chúng khớp
// nhau, để test đặt được cả gói hỏng.
//
// store: gốc của kho. manifest: cho biết thư mục và giờ sửa của các tệp. header: phần đầu
// ghi ra package.manifest. files: nội dung thật sự nằm trong kho.
//
// Trả thư mục của gói.
func Put(t testing.TB, store string, manifest packagecontract.Manifest, header packagecontract.Header, files ...Content) string {
	t.Helper()
	dir := filepath.Join(store, filepath.FromSlash(packagecontract.StoreDir(manifest.Kind, manifest.Name, manifest.Version.String())))
	require.NoError(t, os.MkdirAll(dir, 0o700))
	data, err := header.Encode()
	require.NoError(t, err)
	for _, content := range append([]Content{{Name: packagecontract.ManifestFileName, Data: data}}, files...) {
		name := filepath.Join(dir, content.Name)
		require.NoError(t, os.WriteFile(name, content.Data, 0o600))
		// Giờ sửa bằng giờ phát hành: Last-Modified mà Gateway trả lấy từ đây (06.20 mục 4.3).
		require.NoError(t, os.Chtimes(name, manifest.ReleasedAt, manifest.ReleasedAt))
	}
	return dir
}
