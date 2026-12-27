package integrationservice

import (
	"crypto/sha256"
	"fmt"

	"github.com/duongbui234/edr-server-go/internal/platform/secretbox"
)

// clientKeyAAD là dữ liệu đi kèm (không mã hoá nhưng được kiểm) của khoá phía EDR: nó
// buộc bản mã vào đúng đích lúc nạp. Sửa địa chỉ, cổng hay CA thẳng trong database thì
// bản mã không mở được, nên quy tắc Đ1 không lách được bằng cách sửa dòng.
func clientKeyAAD(config siemConfig) []byte {
	// CA rỗng (CA hệ thống) vẫn băm: đổi giữa CA hệ thống và CA nội bộ cũng là đổi đích.
	return fmt.Appendf(nil, "edr:integration:siem:client-key:%s:%d:%x", config.Host, config.Port, sha256.Sum256([]byte(config.CAPEM)))
}

// openClientKey mở khoá riêng của chứng chỉ phía EDR đã lưu trong config.
//
// Tham số:
//   - dir:    thư mục tệp khoá (EDR_INTEGRATION_SERVICE_SECRET_KEY_DIR).
//   - config: cấu hình có KeySealed.
//
// Trả PEM của khoá, bên gọi phải clear; lỗi khi tệp khoá mất, bị thay hoặc bản mã
// không thuộc về đích đang lưu.
func openClientKey(dir string, config siemConfig) ([]byte, error) {
	box, err := secretbox.Load(dir, config.KeyVersion)
	if err != nil {
		return nil, fmt.Errorf("khoá bí mật tích hợp: %w", err)
	}
	return box.Open(config.KeyVersion, config.KeySealed, clientKeyAAD(config))
}
