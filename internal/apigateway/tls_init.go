package apigateway

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Command chạy lệnh vận hành cục bộ của API Gateway. Hiện có "tls init" tạo
// chứng chỉ HTTPS tự ký cho lab. stdout nhận dòng kết quả. Trả lỗi khi cú
// pháp sai hoặc không ghi được tệp.
func Command(args []string, stdout io.Writer) error {
	if len(args) >= 2 && args[0] == "tls" && args[1] == "init" {
		return tlsInitCommand(args[2:], stdout, time.Now())
	}
	return errors.New("dùng healthcheck hoặc tls init --out-dir <thư mục> --hosts <tên,IP>")
}

// tlsInitCommand đọc --out-dir và --hosts rồi gọi EnsureSelfSigned.
func tlsInitCommand(args []string, stdout io.Writer, now time.Time) error {
	flags := flag.NewFlagSet("tls init", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	outDir := flags.String("out-dir", "", "thư mục ghi tls.crt và tls.key")
	hosts := flags.String("hosts", "", "tên DNS và IP trong SAN, phân tách bởi dấu phẩy")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 || *outDir == "" || *hosts == "" {
		return errors.New("tham số: tls init --out-dir <thư mục> --hosts <tên,IP>")
	}
	created, err := EnsureSelfSigned(*outDir, strings.Split(*hosts, ","), now)
	if err != nil {
		return err
	}
	state := "giữ chứng chỉ hiện có"
	if created {
		state = "đã tạo chứng chỉ mới"
	}
	_, _ = fmt.Fprintf(stdout, "Web Console HTTPS: %s trong %s\n", state, *outDir)
	return nil
}

// EnsureSelfSigned giữ cặp tls.crt/tls.key trong dir nếu còn hạn hơn 30 ngày
// và SAN khớp hosts; nếu không thì tạo cặp ECDSA P-256 tự ký hạn một năm.
// Trả true khi vừa tạo mới. Lỗi khi hosts rỗng hoặc không ghi được tệp.
func EnsureSelfSigned(dir string, hosts []string, now time.Time) (bool, error) {
	var dnsNames []string
	var ips []net.IP
	for _, host := range hosts {
		host = strings.TrimSpace(host)
		switch ip := net.ParseIP(host); {
		case host == "":
			continue
		case ip != nil:
			ips = append(ips, ip)
		default:
			dnsNames = append(dnsNames, host)
		}
	}
	if len(dnsNames)+len(ips) == 0 {
		return false, errors.New("cần ít nhất một tên hoặc IP cho chứng chỉ HTTPS")
	}
	certFile, keyFile := filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key")
	if pair, err := tls.LoadX509KeyPair(certFile, keyFile); err == nil && pair.Leaf != nil &&
		pair.Leaf.NotAfter.Sub(now) > 30*24*time.Hour && slices.Equal(pair.Leaf.DNSNames, dnsNames) &&
		slices.EqualFunc(pair.Leaf.IPAddresses, ips, net.IP.Equal) {
		return false, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return false, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return false, err
	}
	template := &x509.Certificate{
		SerialNumber:          serial,                                                // Số sê-ri ngẫu nhiên, không đoán được.
		Subject:               pkix.Name{CommonName: "EDR Server Web Console (lab)"}, // Tên hiển thị khi trình duyệt cảnh báo.
		NotBefore:             now.Add(-time.Minute),                                 // Chịu lệch đồng hồ nhỏ.
		NotAfter:              now.AddDate(1, 0, 0),                                  // Hạn một năm như chứng chỉ lab khác.
		KeyUsage:              x509.KeyUsageDigitalSignature,                         // ECDSA chỉ ký trong bắt tay TLS.
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},        // Chỉ dùng làm server HTTPS.
		BasicConstraintsValid: true,
		IsCA:                  false, // Không ký được chứng chỉ khác.
		DNSNames:              dnsNames,
		IPAddresses:           ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return false, err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return false, err
	}
	// Ghi khoá trước với quyền 0600; chỉ tiến trình API Gateway (cùng UID) đọc.
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return false, err
	}
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o644); err != nil { // #nosec G306 -- chứng chỉ công khai
		return false, err
	}
	return true, nil
}
