package agentmanagement

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

const uninstallKeyBytes = 32 // Khoá AES-256 lấy 256 bit ngẫu nhiên.

// uninstallKeyVersion giới hạn tên phiên bản dùng như tên tệp trong thư mục khoá.
var uninstallKeyVersion = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// UninstallSecrets giữ bộ mã hoá cho phiên bản hiện hành cùng thư mục chứa
// các phiên bản đã dùng. Chỉ tiến trình Agent Management được đọc các tệp này.
type UninstallSecrets struct {
	dir     string      // Nơi giữ cả khoá cũ để giải mã blob đã cấp.
	version string      // Phiên bản ghi cạnh blob để tìm đúng khoá cũ.
	active  cipher.AEAD // AES-256-GCM, tự sinh và ghép nonce cho mỗi lần Seal.
}

// LoadUninstallSecrets nạp phiên bản version trong dir đã được mount chỉ đọc.
// Trả lỗi nếu sai tên phiên bản, thiếu tệp, quyền đọc quá rộng hoặc sai kích thước.
func LoadUninstallSecrets(dir, version string) (*UninstallSecrets, error) {
	if dir == "" || !uninstallKeyVersion.MatchString(version) {
		return nil, errors.New("cấu hình thư mục hoặc phiên bản khoá mã gỡ không hợp lệ")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("mở thư mục khoá mã gỡ: %w", err)
	}
	defer func() { _ = root.Close() }()
	// Kiểm trước khi mở để cấu hình nhầm thành FIFO cũng trả lỗi ngay.
	info, err := root.Stat(version)
	if err != nil {
		return nil, fmt.Errorf("kiểm tệp khoá mã gỡ: %w", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("tệp khoá mã gỡ phải là tệp thường")
	}
	file, err := root.Open(version)
	if err != nil {
		return nil, fmt.Errorf("mở tệp khoá mã gỡ: %w", err)
	}
	defer func() { _ = file.Close() }()
	// Kiểm quyền trên chính tệp sẽ đọc, kể cả khi tên được đổi đồng thời.
	info, err = file.Stat()
	if err != nil {
		return nil, fmt.Errorf("kiểm tệp khoá mã gỡ: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o077 != 0 || info.Size() != uninstallKeyBytes {
		return nil, errors.New("tệp khoá mã gỡ phải có đúng 32 byte và chỉ dành cho chủ tệp")
	}
	// Giới hạn đọc nếu tệp thay đổi kích thước sau lần kiểm trên.
	key, err := io.ReadAll(io.LimitReader(file, uninstallKeyBytes+1))
	defer clear(key)
	if err != nil {
		return nil, fmt.Errorf("đọc tệp khoá mã gỡ: %w", err)
	}
	if len(key) != uninstallKeyBytes {
		return nil, errors.New("khoá mã gỡ phải có đúng 32 byte")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &UninstallSecrets{dir: dir, version: version, active: aead}, nil
}

// initUninstallKey tạo khoá trong volume của riêng lab khi chưa có version.
// Không thay khoá đã có, kể cả khi hai job khởi tạo cạnh tranh. Lỗi cấu hình,
// đọc, sinh ngẫu nhiên hoặc ghi tệp khiến job thoát trước khi chạy service.
func initUninstallKey(dir, version string) error {
	if _, err := LoadUninstallSecrets(dir, version); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// Tệp tạm có quyền 0600. Tạo liên kết cứng sau khi ghi xong để tệp đích
	// xuất hiện nguyên vẹn và để hệ điều hành chặn ghi đè tệp đã có.
	file, err := os.CreateTemp(dir, ".uninstall-key-*")
	if err != nil {
		return err
	}
	name := file.Name()
	defer func() { _ = os.Remove(name) }() // #nosec G703 -- Đường dẫn do os.CreateTemp ở trên tạo.
	var key [uninstallKeyBytes]byte
	defer clear(key[:])
	_, err = rand.Read(key[:])
	if err == nil {
		_, err = file.Write(key[:])
	}
	if err == nil {
		err = file.Sync()
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	err = os.Link(name, filepath.Join(dir, version))
	if errors.Is(err, os.ErrExist) {
		_, err = LoadUninstallSecrets(dir, version)
	}
	return err
}

// uninstallSecretAAD ràng buộc blob với agentID đã cấp và version đã lưu,
// để chuyển ciphertext sang Agent hoặc mục đích khác làm lỗi xác thực.
func uninstallSecretAAD(agentID uuid.UUID, version string) []byte {
	return []byte("edr:agent:uninstall-secret:" + agentID.String() + ":" + version)
}

// issue sinh bí mật cho agentID mới và mã hoá trước khi PostgreSQL tiếp xúc
// dữ liệu. Trả blob gồm nonce và thẻ xác thực, phiên bản khoá hoặc lỗi sinh khoá.
func (s *UninstallSecrets) issue(agentID uuid.UUID) ([]byte, string, error) {
	if s == nil {
		return nil, "", errors.New("chưa cấu hình khoá mã gỡ")
	}
	var secret [uplinkcontract.UninstallSecretBytes]byte
	defer clear(secret[:])
	if _, err := rand.Read(secret[:]); err != nil {
		return nil, "", fmt.Errorf("sinh bí mật mã gỡ: %w", err)
	}
	// GCM tự sinh nonce 96 bit. Mỗi phiên bản khoá phải dùng dưới 2³² lần ghi.
	return s.active.Seal(nil, nil, secret[:], uninstallSecretAAD(agentID, s.version)), s.version, nil // #nosec G407 -- NewGCMWithRandomNonce yêu cầu nonce rỗng và tự sinh nonce.
}

// open giải mã blob của agentID bằng phiên bản khoá lưu cạnh blob. Trả
// đúng số byte của hợp đồng hoặc lỗi khi thiếu khoá, blob sai hay bị đổi chủ.
func (s *UninstallSecrets) open(agentID uuid.UUID, version string, blob []byte) ([]byte, error) {
	if s == nil {
		return nil, errors.New("chưa cấu hình khoá mã gỡ")
	}
	key := s
	if version != s.version {
		var err error
		key, err = LoadUninstallSecrets(s.dir, version)
		if err != nil {
			return nil, err
		}
	}
	secret, err := key.active.Open(nil, nil, blob, uninstallSecretAAD(agentID, version))
	if err != nil || len(secret) != uplinkcontract.UninstallSecretBytes {
		clear(secret)
		return nil, errors.New("bí mật mã gỡ lưu sai dạng hoặc không xác thực")
	}
	return secret, nil
}
