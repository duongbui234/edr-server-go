// Package storetls nạp CA riêng cho các kết nối đến kho dữ liệu.
package storetls

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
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

// ParseEndpoint kiểm một endpoint HTTP nội bộ lấy từ cấu hình khởi động, như
// ClickHouse hay Prometheus. raw là chuỗi URL trong biến môi trường. Chỉ nhận
// http hoặc https có host, không có thông tin đăng nhập, query, fragment hay
// đường dẫn khác "/": mật khẩu không nằm trong URL (nơi nó có thể lọt vào log
// lỗi), và đường dẫn mỗi nơi gọi tự đặt không bị cấu hình đổi. Nơi nối
// tới kho tự kiểm thêm Scheme là https; hàm này nhận http để test nối thẳng
// container thử và để gọi Prometheus.
//
// Trả URL đã phân tích, hoặc lỗi khi raw không phân tích được hay vi phạm một
// trong các điều kiện trên. Lỗi không chép raw.
func ParseEndpoint(raw string) (url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Path != "" && u.Path != "/" {
		return url.URL{}, errors.New("endpoint không hợp lệ")
	}
	return *u, nil
}
