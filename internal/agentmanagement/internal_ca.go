package agentmanagement

import (
	"crypto/tls"
	"crypto/x509"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// provisionInternalCACommand đọc cờ args của "ca provision-internal" và in
// kết quả ra stdout. Sai cờ, thiếu đường dẫn hoặc cấp thất bại thì trả lỗi.
func provisionInternalCACommand(args []string, stdout io.Writer) error {
	fl := flag.NewFlagSet("ca provision-internal", flag.ContinueOnError)
	caDir := fl.String("ca-dir", "", "thư mục riêng của Internal CA")
	outDir := fl.String("out-dir", "", "thư mục chứa volume chứng chỉ của từng dịch vụ")
	if err := fl.Parse(args); err != nil {
		return err
	}
	if *caDir == "" || *outDir == "" || fl.NArg() != 0 {
		return fmt.Errorf("dùng: ca provision-internal --ca-dir DIR --out-dir DIR")
	}
	if err := ProvisionInternalCA(*caDir, *outDir, time.Now()); err != nil {
		return err
	}
	_, err := fmt.Fprintln(stdout, "Danh tính mTLS nội bộ sẵn sàng")
	return err
}

// ProvisionInternalCA chạy trước khi các dịch vụ lên. caDir giữ cặp khoá
// Internal CA, outDir chứa các volume riêng đặt theo tên dịch vụ. now là
// đồng hồ bước cấp, dùng để so hạn và tính hiệu lực khi cấp mới.
// Trả lỗi khi CA sai loại, sắp hết hạn khi cần ký, hoặc không đọc/ghi được.
func ProvisionInternalCA(caDir, outDir string, now time.Time) error {
	// X.509 lưu hạn theo giây; so cùng độ chính xác để giữ mốc đúng 30 ngày.
	now = now.Truncate(time.Second)
	const caName = "EDR Server Backend Internal CA"
	ca, err := initCA(caDir, caName, now)
	if err != nil {
		return err
	}
	// Agent CA Phase 0 có tên lịch sử khác. Không cấp chéo nếu mount nhầm volume.
	if ca.cert.Subject.CommonName != caName || !ca.cert.IsCA || now.Before(ca.cert.NotBefore) || !now.Before(ca.cert.NotAfter) {
		return fmt.Errorf("%s không có Internal CA đang hiệu lực", caDir)
	}
	for _, service := range []struct {
		name  string           // Tên trong SAN và tên thư mục volume.
		usage x509.ExtKeyUsage // Hai Gateway và Detection engine gọi RPC; các dịch vụ còn lại nhận RPC.
	}{
		{mtls.AgentManagement, x509.ExtKeyUsageServerAuth},
		{mtls.AgentGateway, x509.ExtKeyUsageClientAuth},
		{mtls.IdentityAccess, x509.ExtKeyUsageServerAuth},
		{mtls.APIGateway, x509.ExtKeyUsageClientAuth},
		{mtls.EventSearch, x509.ExtKeyUsageServerAuth},     // Chỉ nhận RPC đọc từ API Gateway.
		{mtls.AlertManagement, x509.ExtKeyUsageServerAuth}, // Chỉ nhận RPC từ API Gateway (06.19 mục 9.2).
		{mtls.DetectionEngine, x509.ExtKeyUsageClientAuth}, // Gọi Agent Management lấy phạm vi bị chặn.
		// Nhận RPC từ API Gateway và Alert Management; cặp để gọi Detection engine nằm ở client/ bên dưới.
		{mtls.IntegrationService, x509.ExtKeyUsageServerAuth},
		// Nhận RPC từ API Gateway (06.20 mục 3); cặp để gọi các bên nhận gói nằm ở client/ bên dưới.
		{mtls.UpdateService, x509.ExtKeyUsageServerAuth},
	} {
		if err := ca.ensureInternalCert(filepath.Join(outDir, service.name), service.name, service.usage, now); err != nil {
			return fmt.Errorf("cấp danh tính nội bộ %s: %w", service.name, err)
		}
	}
	// Detection engine vừa gọi Agent Management vừa nhận lời gọi của API
	// Gateway, mà một chứng chỉ nội bộ chỉ có một mục đích TLS. Cặp thứ hai,
	// chỉ để nhận, nằm ở thư mục con server/ của cùng volume: volume đã có từ
	// bản trước được thêm cặp này ở lần cấp kế tiếp mà không phải sửa Compose.
	// Lộ khoá này không cho ai gọi được Agent Management (06.16 việc mở 12).
	if err := ca.ensureInternalCert(filepath.Join(outDir, mtls.DetectionEngine, mtls.ServerPairDir), mtls.DetectionEngine, x509.ExtKeyUsageServerAuth, now); err != nil {
		return fmt.Errorf("cấp danh tính nhận lời gọi của %s: %w", mtls.DetectionEngine, err)
	}
	// Bốn dịch vụ ngược lại: gốc volume là cặp nhận, và chúng tự gọi dịch vụ khác bằng cặp thứ hai ở
	// client/. Event Search: worker xuất tệp gọi Agent Management lấy phạm vi bị chặn (LLD 9.9 mục 8.1).
	// Alert Management: giao cảnh báo khớp quy tắc email sang Integration Service (06.19 mục 21) và lấy cây
	// nhóm của Agent Management (mục 20). Integration Service: giao danh sách IoC của nguồn tin sang Detection
	// engine (06.22 mục 39.4). Update Service: báo danh mục gói cho Agent Management và xin xoá một phiên
	// bản, giao gói luật cho Detection engine (06.20 mục 8). Lộ khoá nhận của chúng không cho ai gọi được
	// dịch vụ kia.
	for _, name := range []string{mtls.EventSearch, mtls.AlertManagement, mtls.IntegrationService, mtls.UpdateService} {
		if err := ca.ensureInternalCert(filepath.Join(outDir, name, mtls.ClientPairDir), name, x509.ExtKeyUsageClientAuth, now); err != nil {
			return fmt.Errorf("cấp danh tính để gọi của %s: %w", name, err)
		}
	}
	return nil
}

// ensureInternalCert giữ cặp chứng chỉ đúng SAN, usage, CA và còn ít nhất
// 30 ngày tính từ now. dir là volume của name. Thiếu hoặc sai cặp thì cấp
// cặp mới; trả lỗi khi không thể cấp hoặc ghi các tệp.
func (c *CA) ensureInternalCert(dir, name string, usage x509.ExtKeyUsage, now time.Time) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	certFile, keyFile := filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key")
	pair, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err == nil {
		leaf, err := x509.ParseCertificate(pair.Certificate[0])
		if err == nil && !now.Before(leaf.NotBefore) && leaf.NotAfter.Sub(now) >= mtls.RenewBefore &&
			len(leaf.DNSNames) == 1 && leaf.DNSNames[0] == name &&
			len(leaf.ExtKeyUsage) == 1 && leaf.ExtKeyUsage[0] == usage && leaf.CheckSignatureFrom(c.cert) == nil {
			// Làm mới bản CA công khai ngay cả khi giữ cặp khoá đang có.
			return writeFileAtomic(filepath.Join(dir, caCertFile), c.CertPEM(), 0o644)
		}
	}
	const validity = 365 * 24 * time.Hour
	if c.cert.NotAfter.Before(now.Add(validity)) {
		return fmt.Errorf("khoá Internal CA hết hạn trước kỳ chứng chỉ mới %s", c.cert.NotAfter.Format(time.DateOnly))
	}
	certPEM, keyPEM, err := c.issueTLSCert([]string{name}, nil, usage, now, validity)
	if err != nil {
		return err
	}
	// Mỗi tệp được đổi tên nguyên tử. Nếu bị dừng giữa hai lần ghi, cặp
	// lệch khoá bị từ chối và lần provision kế tiếp sẽ cấp lại.
	if err := writeFileAtomic(keyFile, keyPEM, 0o600); err != nil {
		return err
	}
	if err := writeFileAtomic(certFile, certPEM, 0o644); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(dir, caCertFile), c.CertPEM(), 0o644)
}
