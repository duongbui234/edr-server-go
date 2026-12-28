package agentmanagement

import (
	"crypto/rand"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
)

// UninstallSecrets mã hoá và mở bí mật mã gỡ của Agent. Phần khoá và thuật toán
// nằm ở internal/platform/secretbox, dùng chung với Integration Service. Chỉ
// tiến trình Agent Management được đọc các tệp khoá mã gỡ.
type UninstallSecrets struct {
	box *secretbox.Box // Khoá hiện hành, kèm thư mục để mở bản mã của khoá cũ.
}

// LoadUninstallSecrets nạp phiên bản version trong dir đã được mount chỉ đọc.
// Trả lỗi nếu sai tên phiên bản, thiếu tệp, quyền đọc quá rộng hoặc sai kích thước.
func LoadUninstallSecrets(dir, version string) (*UninstallSecrets, error) {
	box, err := secretbox.Load(dir, version)
	if err != nil {
		return nil, fmt.Errorf("khoá mã gỡ: %w", err)
	}
	return &UninstallSecrets{box: box}, nil
}

// initUninstallKey tạo khoá trong volume của riêng lab khi chưa có version.
// Không thay khoá đã có, kể cả khi hai job khởi tạo cạnh tranh. Lỗi cấu hình,
// đọc, sinh ngẫu nhiên hoặc ghi tệp khiến job thoát trước khi chạy service.
func initUninstallKey(dir, version string) error {
	if err := secretbox.Init(dir, version); err != nil {
		return fmt.Errorf("khoá mã gỡ: %w", err)
	}
	return nil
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
	version := s.box.Version()
	return s.box.Seal(secret[:], uninstallSecretAAD(agentID, version)), version, nil
}

// open giải mã blob của agentID bằng phiên bản khoá lưu cạnh blob. Trả
// đúng số byte của hợp đồng hoặc lỗi khi thiếu khoá, blob sai hay bị đổi chủ.
func (s *UninstallSecrets) open(agentID uuid.UUID, version string, blob []byte) ([]byte, error) {
	if s == nil {
		return nil, errors.New("chưa cấu hình khoá mã gỡ")
	}
	secret, err := s.box.Open(version, blob, uninstallSecretAAD(agentID, version))
	if err != nil {
		return nil, fmt.Errorf("mở bí mật mã gỡ: %w", err)
	}
	if len(secret) != uplinkcontract.UninstallSecretBytes {
		clear(secret)
		return nil, errors.New("bí mật mã gỡ lưu sai dạng")
	}
	return secret, nil
}
