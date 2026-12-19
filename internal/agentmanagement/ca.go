package agentmanagement

import (
	"crypto/ecdsa"    // khoá ECDSA: P-384 cho CA, Gateway và agent (06.11)
	"crypto/elliptic" // đường cong P-384
	"crypto/rand"     // nguồn ngẫu nhiên an toàn cho khoá và số sê-ri
	"crypto/x509"     // tạo và đọc chứng chỉ X.509
	"crypto/x509/pkix"
	"encoding/pem" // định dạng văn bản "-----BEGIN …-----" của khoá và chứng chỉ
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
)

// Tên tệp trong thư mục CA. Thư mục này chỉ Agent Management mount (06.11,
// "CA nội bộ và hồ sơ chứng chỉ"); Gateway và agent chỉ nhận bản chép của
// caCertFile.
const (
	caKeyFile  = "ca.key" // khoá riêng của CA, PEM PKCS#8, quyền 0600
	caCertFile = "ca.crt" // chứng chỉ CA, PEM, công khai
)

// Hạn và độ lùi theo bảng hồ sơ chứng chỉ của 06.11 (04.3 mục 9.7).
const (
	// caValidity: hạn chứng chỉ CA, 20 năm. Lâu hơn hạn chứng chỉ agent (10
	// năm) để chứng chỉ agent cấp cuối đời CA vẫn còn CA xác minh.
	caValidity = 20 * 365 * 24 * time.Hour
	// backdate: NotBefore lùi 1 giờ để máy có đồng hồ chạy chậm vẫn nhận
	// chứng chỉ vừa cấp; thiếu thì agent lệch giờ báo "chứng chỉ chưa hiệu lực".
	backdate = time.Hour
)

// CA là CA nội bộ của lab: chứng chỉ và khoá riêng, giữ trong bộ nhớ của
// Agent Management để ký chứng chỉ agent và chứng chỉ Gateway.
type CA struct {
	// cert: chứng chỉ CA đã đọc, làm "parent" khi ký chứng chỉ con.
	cert *x509.Certificate
	// key: khoá riêng của CA. Không bao giờ rời tiến trình Agent Management.
	key *ecdsa.PrivateKey
}

// CACertPath là đường dẫn tệp chứng chỉ CA (PEM, công khai) trong dir, tệp
// mà "ca init" ghi và agent nhận theo bộ cài (lab: EDR_AGENT_SIM_CA_FILE).
//
// Tham số:
//   - dir: thư mục CA đã truyền cho InitCA.
func CACertPath(dir string) string {
	return filepath.Join(dir, caCertFile)
}

// InitCA mở CA trong dir; nếu dir chưa có CA thì sinh CA mới và ghi vào đó.
// Dùng cho lệnh con "ca init" (chạy một lần lúc dựng lab, chạy lại vô hại)
// và cho test (mỗi test một CA riêng trong thư mục tạm).
//
// Tham số:
//   - dir: thư mục khoá CA, ví dụ volume chỉ Agent Management mount. Chưa có
//     thì được tạo với quyền 0700.
//   - now: thời điểm tính hạn chứng chỉ CA; lệnh con truyền time.Now().
//
// Trả CA đã mở. Lỗi khi: dir chỉ có một trong hai tệp (CA tạo dở, cần người
// vận hành xem lại chứ không tự ghi đè); không tạo được thư mục, khoá, tệp;
// tệp có sẵn hỏng.
func InitCA(dir string, now time.Time) (*CA, error) {
	// Giữ tên trên Agent CA Phase 0 để khi nâng cấp vẫn đọc được danh tính cũ.
	return initCA(dir, "EDR Server Internal CA", now)
}

// initCA mở hoặc tạo CA ở dir với tên hiển thị name và hạn tính từ now.
// Trả các lỗi khởi tạo và đọc như InitCA.
func initCA(dir, name string, now time.Time) (*CA, error) {
	keyExists, err := fileExists(filepath.Join(dir, caKeyFile))
	if err != nil {
		return nil, err
	}
	certExists, err := fileExists(filepath.Join(dir, caCertFile))
	if err != nil {
		return nil, err
	}
	switch {
	case keyExists && certExists:
		// Đã có CA: giữ nguyên. Ghi đè thì mọi chứng chỉ agent đã cấp mất giá trị.
		return LoadCA(dir)
	case keyExists || certExists:
		return nil, fmt.Errorf("thư mục CA %s chỉ có một trong hai tệp %s, %s: CA tạo dở, cần xem lại bằng tay", dir, caKeyFile, caCertFile)
	}

	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("sinh khoá CA: %w", err)
	}
	serial, err := newSerial()
	if err != nil {
		return nil, err
	}
	template := &x509.Certificate{
		// SerialNumber: số sê-ri 128 bit ngẫu nhiên; trùng số với chứng chỉ
		// khác của cùng CA thì danh sách thu hồi nhầm chứng chỉ.
		SerialNumber: serial,
		// Subject: tên ghi trên chứng chỉ; giữ tên lịch sử cho Agent CA.
		Subject: pkix.Name{CommonName: name},
		// NotBefore, NotAfter: khoảng hiệu lực (xem backdate, caValidity).
		NotBefore: now.Add(-backdate),
		NotAfter:  now.Add(caValidity),
		// IsCA cho phép chứng chỉ này ký chứng chỉ khác. BasicConstraintsValid
		// bắt buộc để trường IsCA được ghi vào chứng chỉ.
		IsCA:                  true,
		BasicConstraintsValid: true,
		// MaxPathLen 0 (cùng MaxPathLenZero, vì 0 mặc định nghĩa là "không
		// ghi"): CA này không ký được CA con. Kẻ chiếm được một chứng chỉ do
		// CA cấp không tự lập CA riêng được.
		MaxPathLen:     0,
		MaxPathLenZero: true,
		// KeyUsage: khoá CA chỉ dùng để ký chứng chỉ và danh sách thu hồi.
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	// Chứng chỉ CA tự ký: template vừa là chứng chỉ con vừa là chứng chỉ cha.
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, fmt.Errorf("ký chứng chỉ CA: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("mã hoá khoá CA: %w", err)
	}

	// 0700: chỉ user chạy Agent Management vào được thư mục khoá.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("tạo thư mục CA: %w", err)
	}
	// Ghi khoá trước, chứng chỉ sau. Tiến trình chết giữa hai bước thì lần
	// chạy sau thấy "CA tạo dở" thay vì tưởng đã có CA đầy đủ.
	if err := writeFileAtomic(filepath.Join(dir, caKeyFile), pemBlock("PRIVATE KEY", keyDER), 0o600); err != nil {
		return nil, err
	}
	if err := writeFileAtomic(filepath.Join(dir, caCertFile), pemBlock("CERTIFICATE", der), 0o644); err != nil {
		return nil, err
	}
	return LoadCA(dir)
}

// LoadCA đọc CA đã có trong dir. Agent Management gọi lúc khởi động.
//
// Tham số:
//   - dir: thư mục khoá CA (EDR_AGENT_MANAGEMENT_CA_DIR).
//
// Trả lỗi khi thiếu tệp, tệp không phải PEM đúng loại, khoá không phải
// ECDSA, hoặc khoá không khớp chứng chỉ (hai tệp của hai CA khác nhau).
func LoadCA(dir string) (*CA, error) {
	certDER, err := readPEM(filepath.Join(dir, caCertFile), "CERTIFICATE")
	if err != nil {
		return nil, err
	}
	cert, err := x509.ParseCertificate(certDER)
	if err != nil {
		return nil, fmt.Errorf("đọc chứng chỉ CA: %w", err)
	}
	keyDER, err := readPEM(filepath.Join(dir, caKeyFile), "PRIVATE KEY")
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKCS8PrivateKey(keyDER)
	if err != nil {
		return nil, fmt.Errorf("đọc khoá CA: %w", err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("khoá CA là %T, cần ECDSA", parsed)
	}
	// Khoá phải khớp chứng chỉ; lệch thì mọi chứng chỉ ký ra đều không xác
	// minh được bằng chứng chỉ CA đã phát cho Gateway và agent.
	if !key.PublicKey.Equal(cert.PublicKey) {
		return nil, errors.New("khoá CA không khớp chứng chỉ CA")
	}
	return &CA{cert: cert, key: key}, nil
}

// CertPEM trả chứng chỉ CA dạng PEM, để phát cho Gateway và agent giả lập.
func (c *CA) CertPEM() []byte { return pemBlock("CERTIFICATE", c.cert.Raw) }

// IssueServerCert sinh khoá và cấp chứng chỉ server cho Agent Gateway (lệnh
// con "ca issue-gateway-cert", và test). Khoá sinh ngay tại đây vì Gateway
// chưa có cơ chế gửi CSR; Phase 0 chấp nhận vì khoá ghi thẳng vào volume của
// Gateway và không lưu lại ở Agent Management.
//
// Tham số:
//   - dnsNames: tên DNS agent dùng để gọi Gateway (trong lab: "agent-gateway",
//     "localhost"); tên đầu làm Subject CN.
//   - ips:      địa chỉ IP agent dùng để gọi Gateway, nếu gọi bằng IP.
//   - validity: hạn chứng chỉ; 06.11 đề xuất 1 năm (việc mở 13).
//
// Trả chứng chỉ và khoá riêng dạng PEM. Lỗi khi không có tên hay IP nào,
// hoặc không sinh, ký được.
func (c *CA) IssueServerCert(dnsNames []string, ips []net.IP, validity time.Duration) (certPEM, keyPEM []byte, err error) {
	if len(dnsNames) == 0 && len(ips) == 0 {
		return nil, nil, errors.New("chứng chỉ Gateway cần ít nhất một tên DNS hoặc IP")
	}
	return c.issueTLSCert(dnsNames, ips, x509.ExtKeyUsageServerAuth, time.Now(), validity)
}

// issueTLSCert sinh chứng chỉ và khoá PEM cho dịch vụ; dnsNames hoặc ips
// phải có ít nhất một SAN. usage chọn đầu client hoặc server của TLS, now
// và validity xác định hạn. Trả lỗi khi không thể sinh khoá hoặc ký.
func (c *CA) issueTLSCert(dnsNames []string, ips []net.IP, usage x509.ExtKeyUsage, now time.Time, validity time.Duration) (certPEM, keyPEM []byte, err error) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("sinh khoá TLS: %w", err)
	}
	serial, err := newSerial()
	if err != nil {
		return nil, nil, err
	}
	// Subject CN: tên DNS đầu, không có thì IP đầu; chỉ để người đọc chứng
	// chỉ nhận ra, TLS kiểm theo SAN.
	var cn string
	if len(dnsNames) > 0 {
		cn = dnsNames[0]
	} else {
		cn = ips[0].String()
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: cn},
		NotBefore:    now.Add(-backdate),
		NotAfter:     now.Add(validity),
		// DNSNames, IPAddresses (SAN): tên đối tác kiểm khi bắt tay TLS.
		DNSNames:    dnsNames,
		IPAddresses: ips,
		// Không phải CA: chứng chỉ này không ký được chứng chỉ khác.
		BasicConstraintsValid: true,
		// DigitalSignature: khoá dùng để ký trong bắt tay TLS 1.3.
		KeyUsage: x509.KeyUsageDigitalSignature,
		// Chỉ dùng được ở đầu TLS đã cấp. Đổi vai client và server sẽ bị từ chối.
		ExtKeyUsage: []x509.ExtKeyUsage{usage},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, c.cert, &key.PublicKey, c.key)
	if err != nil {
		return nil, nil, fmt.Errorf("ký chứng chỉ TLS: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, nil, fmt.Errorf("mã hoá khoá TLS: %w", err)
	}
	return pemBlock("CERTIFICATE", der), pemBlock("PRIVATE KEY", keyDER), nil
}

// signAgentCert ký chứng chỉ agent theo hồ sơ của 06.11. Chỉ khoá công khai
// lấy từ CSR; Subject và SAN agent tự khai trong CSR bị bỏ qua, để agent
// không tự đặt tên khác vào chứng chỉ (06.11, "Hợp đồng đăng ký").
//
// Tham số:
//   - pub:      khoá công khai trong CSR, đã kiểm là ECDSA P-384.
//   - agentID:  agent_id do Agent Management vừa sinh.
//   - serial:   số sê-ri vừa sinh; cũng ghi vào bảng agent_certificate.
//   - now:      thời điểm cấp.
//   - validity: hạn chứng chỉ agent (EDR_AGENT_MANAGEMENT_AGENT_CERT_TTL).
//
// Trả chứng chỉ dạng DER. Lỗi khi ký thất bại.
func (c *CA) signAgentCert(pub *ecdsa.PublicKey, agentID string, serial *big.Int, now time.Time, validity time.Duration) ([]byte, error) {
	uri, err := url.Parse(enrollcontract.AgentURIPrefix + agentID)
	if err != nil {
		return nil, fmt.Errorf("tạo URI agent: %w", err)
	}
	template := &x509.Certificate{
		SerialNumber: serial,
		// CN = agent_id cho người đọc chứng chỉ; nơi chính thức là URI.
		Subject:   pkix.Name{CommonName: agentID},
		NotBefore: now.Add(-backdate),
		NotAfter:  now.Add(validity),
		// URIs (SAN): nơi Gateway đọc agent_id. Dùng URI vì nó là trường có
		// cấu trúc, không bị lẫn với tên DNS hay tên hiển thị.
		URIs:                  []*url.URL{uri},
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageDigitalSignature,
		// ClientAuth: chỉ dùng được ở phía client. Lấy chứng chỉ agent đi
		// dựng server giả Gateway thì agent khác từ chối.
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, c.cert, pub, c.key)
	if err != nil {
		return nil, fmt.Errorf("ký chứng chỉ agent: %w", err)
	}
	return der, nil
}

// newSerial sinh số sê-ri 128 bit ngẫu nhiên, dương (RFC 5280 đòi số dương).
// 128 bit ngẫu nhiên làm xác suất trùng không đáng kể mà không cần bộ đếm
// chung giữa nhiều bản Agent Management.
//
// Trả lỗi khi nguồn ngẫu nhiên của hệ điều hành lỗi.
func newSerial() (*big.Int, error) {
	// Giới hạn 2^128: số trong [0, 2^128).
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	for {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return nil, fmt.Errorf("sinh số sê-ri: %w", err)
		}
		// Bỏ số 0 (xác suất 2^-128) vì số sê-ri phải dương.
		if n.Sign() > 0 {
			return n, nil
		}
	}
}

// pemBlock bọc der thành khối PEM với nhãn typ ("CERTIFICATE", "PRIVATE KEY").
func pemBlock(typ string, der []byte) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der})
}

// readPEM đọc tệp PEM ở path và trả nội dung DER của khối đầu tiên.
//
// Tham số:
//   - path: đường dẫn tệp.
//   - typ:  nhãn PEM mong đợi; khác thì lỗi, để không đọc nhầm chứng chỉ thành khoá.
func readPEM(path, typ string) ([]byte, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- đường dẫn do người vận hành cấu hình, không từ agent
	if err != nil {
		return nil, fmt.Errorf("đọc %s: %w", path, err)
	}
	block, _ := pem.Decode(data)
	if block == nil || block.Type != typ {
		return nil, fmt.Errorf("%s không có khối PEM %q", path, typ)
	}
	return block.Bytes, nil
}

// fileExists báo path có tồn tại không. Lỗi khác "không tồn tại" (ví dụ
// thiếu quyền) được trả ra, để không tưởng nhầm là chưa có CA rồi sinh CA mới.
func fileExists(path string) (bool, error) {
	_, err := os.Stat(path)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	default:
		return false, fmt.Errorf("kiểm tra %s: %w", path, err)
	}
}

// writeFileAtomic ghi data vào path qua một tệp tạm cùng thư mục rồi đổi
// tên. Đổi tên là thao tác nguyên tử trên cùng hệ thống tệp, nên tiến trình
// chết giữa chừng không để lại tệp ghi dở mà lần sau tưởng là hợp lệ.
//
// Tham số:
//   - path: tệp đích.
//   - data: nội dung.
//   - perm: quyền của tệp; khoá riêng dùng 0600.
func writeFileAtomic(path string, data []byte, perm fs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return fmt.Errorf("tạo tệp tạm cho %s: %w", path, err)
	}
	// Dọn tệp tạm nếu chưa kịp đổi tên; đổi tên rồi thì Remove báo không có tệp, bỏ qua.
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("đặt quyền %s: %w", path, err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("ghi %s: %w", path, err)
	}
	// Sync: đẩy dữ liệu xuống đĩa trước khi đổi tên, để mất điện ngay sau đó
	// không để lại tệp đúng tên mà rỗng.
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("ghi %s xuống đĩa: %w", path, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("đóng %s: %w", path, err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("đổi tên tệp tạm thành %s: %w", path, err)
	}
	return nil
}
