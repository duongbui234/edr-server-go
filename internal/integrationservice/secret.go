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

// smtpPasswordAAD là dữ liệu đi kèm của mật khẩu máy chủ email: nó buộc bản mã vào địa
// chỉ, cổng, CA và tên đăng nhập lúc nhập (06.22 mục 21.3), nên sửa một trong bốn thứ đó
// thẳng trong database thì mật khẩu không mở được và không bao giờ đi tới đích khác.
func smtpPasswordAAD(config smtpConfig) []byte {
	// CA rỗng (CA hệ thống) vẫn băm: đổi giữa CA hệ thống và CA nội bộ cũng là đổi đích.
	return fmt.Appendf(nil, "edr:integration:smtp:password:%s:%d:%x:%s",
		config.Host, config.Port, sha256.Sum256([]byte(config.CAPEM)), config.Username)
}

// openSMTPPassword mở mật khẩu máy chủ email đã lưu trong config.
//
// Tham số:
//   - dir:    thư mục tệp khoá (EDR_INTEGRATION_SERVICE_SECRET_KEY_DIR).
//   - config: cấu hình có PasswordSealed.
//
// Trả mật khẩu dạng rõ, bên gọi phải clear; lỗi khi tệp khoá mất, bị thay hoặc bản mã
// không thuộc về đích đang lưu.
func openSMTPPassword(dir string, config smtpConfig) ([]byte, error) {
	box, err := secretbox.Load(dir, config.KeyVersion)
	if err != nil {
		return nil, fmt.Errorf("khoá bí mật tích hợp: %w", err)
	}
	return box.Open(config.KeyVersion, config.PasswordSealed, smtpPasswordAAD(config))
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

// iocSecretAAD là dữ liệu đi kèm của mật khẩu hay token một nguồn IoC (06.22 mục 37.2): nó
// buộc bản mã vào đúng nguồn, cách đăng nhập, đích, CA tin cậy và tên đăng nhập, nên chép
// dòng sang nguồn khác hay sửa đích thẳng trong database thì bản mã không mở được.
func iocSecretAAD(source iocSource) []byte {
	host, port := source.endpoint()
	return fmt.Appendf(nil, "edr:integration:ioc-source:%s:%s:%s:%d:%x:%s",
		source.ID, source.AuthKind, host, port, sha256.Sum256([]byte(source.CAPEM)), source.Username)
}

// openIocSecret mở mật khẩu hay token đã lưu của một nguồn.
//
// Tham số:
//   - dir:    thư mục tệp khoá (EDR_INTEGRATION_SERVICE_SECRET_KEY_DIR).
//   - source: cấu hình có Sealed.
//
// Trả bí mật dạng rõ, bên gọi phải clear; lỗi khi tệp khoá mất, bị thay hoặc bản mã không
// thuộc về nguồn và đích đang lưu.
func openIocSecret(dir string, source iocSource) ([]byte, error) {
	box, err := secretbox.Load(dir, source.KeyVersion)
	if err != nil {
		return nil, fmt.Errorf("khoá bí mật tích hợp: %w", err)
	}
	return box.Open(source.KeyVersion, source.Sealed, iocSecretAAD(source))
}
