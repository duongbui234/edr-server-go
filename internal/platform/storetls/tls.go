// Package storetls nạp CA riêng cho các kết nối đến kho dữ liệu.
package storetls

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
)

// ClientConfig đọc caFile do cấu hình triển khai chỉ định. Trả cấu hình
// xác minh CA và tên máy chủ, hoặc lỗi khi tệp thiếu, hỏng hay không đọc được.
func ClientConfig(caFile string) (*tls.Config, error) {
	pem, err := os.ReadFile(caFile) // #nosec G304 G703 -- CA do vận hành chỉ định, không lấy từ yêu cầu mạng
	if err != nil {
		return nil, fmt.Errorf("đọc CA của kho: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("CA của kho không chứa chứng chỉ PEM hợp lệ")
	}
	return &tls.Config{
		RootCAs:    roots,            // Chỉ tin CA của triển khai, không dùng CA hệ thống.
		MinVersion: tls.VersionTLS12, // Loại phiên bản TLS cũ.
	}, nil
}
