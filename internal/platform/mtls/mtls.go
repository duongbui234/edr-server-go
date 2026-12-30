// Package mtls cấu hình TLS hai chiều và kiểm quyền RPC cho các dịch vụ EDR Server.
package mtls

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"
)

const (
	// Tên DNS trong SAN khớp với tên dịch vụ trong lab Compose.
	AgentGateway    = "agent-gateway"
	AgentManagement = "agent-management"
	APIGateway      = "api-gateway"
	IdentityAccess  = "identity-access"
	EventSearch     = "event-search"
	AlertManagement = "alert-management"
	DetectionEngine = "detection-engine"
	// IntegrationService là danh tính của container nối ra hệ thống ngoài (SIEM, máy chủ
	// thư, nguồn IoC). API Gateway gọi nó để đọc và sửa cấu hình (06.22 mục 3), Alert
	// Management gọi để giao cảnh báo cần gửi email (06.19 mục 21).
	IntegrationService = "integration-service"
	// UpdateService là danh tính của kho gói cập nhật (06.20). Chỉ API Gateway gọi nó; nó gọi
	// Agent Management để báo danh mục gói và xin xoá một phiên bản, và Detection engine để giao
	// gói luật.
	UpdateService = "update-service"

	// ServerPairDir là thư mục con giữ cặp khoá nhận lời gọi của dịch vụ vừa
	// gọi vừa nhận mà gốc volume là cặp để gọi (Detection engine).
	ServerPairDir = "server"
	// ClientPairDir là thư mục con giữ cặp khoá để gọi của dịch vụ mà gốc volume là
	// cặp nhận lời gọi (Event Search, LLD 9.9 mục 8.1; Alert Management, 06.19 mục 23;
	// Integration Service, 06.22 mục 39.4; Update Service, 06.20 mục 8.4).
	ClientPairDir = "client"

	// RenewBefore là ngưỡng cảnh báo và cấp lại chứng chỉ nội bộ khi dựng lab.
	RenewBefore = 30 * 24 * time.Hour
)

// Identity giữ danh tính của chính tiến trình và các CA tin cậy cho mTLS.
type Identity struct {
	pair  tls.Certificate
	roots *x509.CertPool
}

// Load đọc cặp certFile/keyFile của serviceName và CA công khai từ caFile.
// Trả lỗi khi thiếu tệp, lệch khoá, sai tên, sai CA hoặc chứng chỉ ngoài hạn.
func Load(caFile, certFile, keyFile, serviceName string) (*Identity, error) {
	caPEM, err := os.ReadFile(caFile) // #nosec G304 -- đường dẫn do vận hành cấu hình
	if err != nil {
		return nil, fmt.Errorf("đọc Internal CA: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return nil, fmt.Errorf("%s không có chứng chỉ CA dạng PEM", caFile)
	}
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("đọc danh tính nội bộ %s: %w", serviceName, err)
	}
	// Đọc lá nếu người vận hành tắt bộ nhớ đệm x509keypairleaf của Go.
	if pair.Leaf == nil {
		pair.Leaf, err = x509.ParseCertificate(pair.Certificate[0])
		if err != nil {
			return nil, fmt.Errorf("đọc chứng chỉ nội bộ %s: %w", serviceName, err)
		}
	}
	if pair.Leaf.IsCA || len(pair.Leaf.DNSNames) != 1 || pair.Leaf.DNSNames[0] != serviceName || len(pair.Leaf.ExtKeyUsage) != 1 {
		return nil, fmt.Errorf("chứng chỉ nội bộ cần đúng một SAN %q và một mục đích TLS", serviceName)
	}
	usage := pair.Leaf.ExtKeyUsage[0]
	if usage != x509.ExtKeyUsageClientAuth && usage != x509.ExtKeyUsageServerAuth {
		return nil, fmt.Errorf("mục đích của chứng chỉ nội bộ %s phải là TLS client hoặc server", serviceName)
	}
	if _, err := pair.Leaf.Verify(x509.VerifyOptions{
		DNSName:   serviceName,               // Kiểm tên trong SAN khi khởi động.
		Roots:     roots,                     // Chỉ tin Internal CA đã cấu hình.
		KeyUsages: []x509.ExtKeyUsage{usage}, // Kiểm chuỗi cho vai của chứng chỉ lá.
	}); err != nil {
		return nil, fmt.Errorf("xác minh chứng chỉ nội bộ %s: %w", serviceName, err)
	}
	return &Identity{pair: pair, roots: roots}, nil
}

// ClientTLS trả cấu hình cho bên gọi, trình danh tính đã nạp và kiểm chính
// xác serverName trong SAN của bên nhận, kể cả khi địa chỉ kết nối là IP.
func (id *Identity) ClientTLS(serverName string) *tls.Config {
	return &tls.Config{
		Certificates:     []tls.Certificate{id.pair},                                   // Danh tính mà server xác minh.
		RootCAs:          id.roots,                                                     // Tin Internal CA thay cho kho CA hệ điều hành.
		ServerName:       serverName,                                                   // Tên dịch vụ đích, không lấy từ yêu cầu.
		MinVersion:       tls.VersionTLS13,                                             // Mức TLS tối thiểu cho đường nội bộ.
		VerifyConnection: verifyPeer(x509.ExtKeyUsageServerAuth, []string{serverName}), // Loại SAN wildcard hay mục đích không rõ.
	}
}

// ServerTLS trả cấu hình bên nhận. clientNames là danh sách tên SAN từ
// bảng các bên gọi được phép bắt tay. Từng RPC còn cần RPCPolicy riêng.
func (id *Identity) ServerTLS(clientNames ...string) *tls.Config {
	return &tls.Config{
		Certificates:     []tls.Certificate{id.pair},                          // Danh tính mà client xác minh.
		ClientCAs:        id.roots,                                            // Tách chuỗi mTLS nội bộ khỏi Agent CA.
		ClientAuth:       tls.RequireAndVerifyClientCert,                      // Thiếu chứng chỉ hay sai CA thì dừng bắt tay.
		MinVersion:       tls.VersionTLS13,                                    // Mức TLS tối thiểu cho đường nội bộ.
		VerifyConnection: verifyPeer(x509.ExtKeyUsageClientAuth, clientNames), // Chỉ dịch vụ gọi được nêu tên mới qua.
	}
}

// verifyPeer tạo bước kiểm SAN và EKU sau khi Go xác minh chuỗi TLS.
// usage là vai TLS yêu cầu, names là các danh tính hợp lệ cho kết nối này.
func verifyPeer(usage x509.ExtKeyUsage, names []string) func(tls.ConnectionState) error {
	return func(state tls.ConnectionState) error {
		if name := peerName(state, usage); name == "" || !slices.Contains(names, name) {
			return errors.New("danh tính hoặc mục đích chứng chỉ mTLS không được phép")
		}
		return nil
	}
}

// peerName trả SAN duy nhất trong lá của chuỗi đã xác minh và có đúng
// mục đích TLS usage. state đến từ bắt tay TLS, trả rỗng nếu thiếu các điều kiện.
func peerName(state tls.ConnectionState, usage x509.ExtKeyUsage) string {
	if len(state.VerifiedChains) == 0 {
		return ""
	}
	leaf := state.VerifiedChains[0][0]
	if leaf.IsCA || len(leaf.DNSNames) != 1 || len(leaf.ExtKeyUsage) != 1 || leaf.ExtKeyUsage[0] != usage {
		return ""
	}
	return leaf.DNSNames[0]
}
