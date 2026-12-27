// Package tlstest dựng CA, chứng chỉ, máy chủ TLS và bộ phân giải tên giả cho test
// của Integration Service (LLD 06.22 mục 14: "máy chủ TLS do test điều khiển"). Chỉ
// test dùng gói này; khoá sinh ra chỉ sống trong tiến trình test.
package tlstest

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// CA là một CA thử: ký chứng chỉ máy chủ và chứng chỉ phía EDR.
type CA struct {
	cert *x509.Certificate // Chứng chỉ CA đã tự ký, làm cha của mọi chứng chỉ cấp ra.
	key  *ecdsa.PrivateKey // Khoá ký của CA.
	PEM  []byte            // Chứng chỉ CA dạng PEM, đúng thứ Administrator dán vào ô CA.
}

// Leaf là một chứng chỉ cấp cho máy chủ hoặc cho phía EDR, kèm khoá riêng.
type Leaf struct {
	CertPEM []byte // Chứng chỉ dạng PEM.
	KeyPEM  []byte // Khoá riêng dạng PEM (PKCS#8, không mật khẩu).
	TLS     tls.Certificate
}

// Option sửa khuôn chứng chỉ trước khi ký, ví dụ đặt hạn đã qua.
type Option func(*x509.Certificate)

// Expired làm chứng chỉ hết hạn từ một giờ trước.
func Expired() Option {
	return func(c *x509.Certificate) {
		c.NotBefore = time.Now().Add(-48 * time.Hour)
		c.NotAfter = time.Now().Add(-time.Hour)
	}
}

// NewCA tạo một CA tự ký tên name.
func NewCA(t testing.TB, name string) *CA {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber:          serial(t),                      // Mỗi chứng chỉ một số riêng.
		Subject:               pkix.Name{CommonName: name},    // Tên hiện ở trang Tích hợp.
		NotBefore:             time.Now().Add(-time.Hour),     // Lùi một giờ để đồng hồ lệch nhẹ không làm hỏng test.
		NotAfter:              time.Now().Add(24 * time.Hour), // Đủ dài cho một lượt test.
		IsCA:                  true,                           // Được ký chứng chỉ khác.
		KeyUsage:              x509.KeyUsageCertSign,          // Khoá chỉ dùng để ký chứng chỉ.
		BasicConstraintsValid: true,                           // Để trường IsCA có hiệu lực.
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	cert, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	return &CA{cert: cert, key: key, PEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})}
}

// Issue cấp một chứng chỉ có tên name. names là các tên DNS hoặc IP ghi vào SAN; máy
// khách kiểm tên máy theo danh sách này. Chứng chỉ dùng được cho cả hai phía.
func (ca *CA) Issue(t testing.TB, name string, names []string, options ...Option) Leaf {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: serial(t),                                                                  // Số riêng.
		Subject:      pkix.Name{CommonName: name},                                                // Tên để người xem nhận ra.
		NotBefore:    time.Now().Add(-time.Hour),                                                 // Đã có hiệu lực.
		NotAfter:     time.Now().Add(12 * time.Hour),                                             // Còn hạn.
		KeyUsage:     x509.KeyUsageDigitalSignature,                                              // TLS dùng khoá này để ký lúc bắt tay.
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}, // Làm máy chủ hoặc máy khách.
	}
	for _, n := range names {
		if ip := net.ParseIP(n); ip != nil {
			template.IPAddresses = append(template.IPAddresses, ip)
		} else {
			template.DNSNames = append(template.DNSNames, n)
		}
	}
	for _, option := range options {
		option(template)
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca.cert, &key.PublicKey, ca.key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	leaf := Leaf{
		CertPEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		KeyPEM:  pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
	}
	leaf.TLS, err = tls.X509KeyPair(leaf.CertPEM, leaf.KeyPEM)
	require.NoError(t, err)
	return leaf
}

// Pool trả kho gốc chỉ chứa CA này.
func (ca *CA) Pool() *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AddCert(ca.cert)
	return pool
}

// serial trả số chứng chỉ ngẫu nhiên.
func serial(t testing.TB) *big.Int {
	t.Helper()
	n, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	require.NoError(t, err)
	return n
}

// PEMBlocks đếm khối PEM loại blockType trong data, cho test kiểm thứ đã lưu.
func PEMBlocks(data []byte, blockType string) int {
	count := 0
	for {
		block, rest := pem.Decode(data)
		if block == nil {
			return count
		}
		if block.Type == blockType {
			count++
		}
		data = bytes.TrimSpace(rest)
	}
}
