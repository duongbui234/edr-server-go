package main

// ca.go – CA nội bộ của lab.
//
// CA (Certificate Authority) là bên duy nhất được quyền ký chứng chỉ. Ai cầm
// chứng chỉ do CA này ký thì Gateway và agent tin là "người nhà".
// Trong thiết kế thật, CA nằm ở container Agent Management (04.3 mục 9.2):
// Gateway không giữ khoá CA. Lab gộp CA vào cùng tiến trình cho gọn.
//
// File này có ba việc, ứng với ba loại chứng chỉ:
//   - NewCA:        CA tự tạo chứng chỉ cho chính mình (giai đoạn chuẩn bị).
//   - IssueServer:  CA cấp chứng chỉ cho Agent Gateway (giai đoạn chuẩn bị).
//   - SignAgentCSR: CA cấp chứng chỉ cho agent khi agent đăng ký (giai đoạn Enroll).

import (
	"crypto/ecdsa"     // thuật toán chữ ký số trên đường cong elliptic (ECDSA)
	"crypto/elliptic"  // chọn đường cong cụ thể (P-384)
	"crypto/rand"      // nguồn số ngẫu nhiên an toàn cho mật mã
	"crypto/tls"       // kiểu tls.Certificate dùng khi mở cổng TLS
	"crypto/x509"      // tạo, đọc, kiểm chứng chỉ theo chuẩn X.509
	"crypto/x509/pkix" // kiểu pkix.Name: tên ghi trong chứng chỉ
	"encoding/pem"     // định dạng văn bản "-----BEGIN ...-----" bọc dữ liệu nhị phân
	"fmt"
	"math/big" // số nguyên lớn, dùng cho số sê-ri chứng chỉ
	"net"
	"net/url"
	"strings"
	"time"
)

// CA gom những gì một CA cần: chứng chỉ của nó, khoá riêng để ký, và một
// "danh sách CA tin cậy" chỉ chứa chính nó để đưa cho các bên khác.
type CA struct {
	// Cert là chứng chỉ của CA. Công khai: phát cho mọi agent và Gateway để
	// họ kiểm chữ ký CA trên chứng chỉ của bên kia.
	Cert *x509.Certificate

	// key là khoá riêng của CA, thứ quý nhất hệ thống: ai có nó thì tự ký được
	// chứng chỉ cho bất kỳ agent nào. Viết thường (không export) để code ngoài
	// package không đọc được. Thật: nằm trong Agent Management, không ra ngoài.
	key *ecdsa.PrivateKey

	// Pool là tập chứng chỉ CA mà một bên tin. Gateway đặt nó vào ClientCAs
	// (để kiểm agent); agent đặt nó vào RootCAs (để kiểm Gateway).
	Pool *x509.CertPool
}

// NewCA tạo một CA mới: sinh cặp khoá, rồi tự ký chứng chỉ cho chính mình
// (chứng chỉ "tự ký", gốc của mọi niềm tin trong hệ thống).
//
// Tham số:
//   - name: tên hiển thị của CA, ghi vào Subject và Issuer của chứng chỉ
//     (ví dụ "EDR Lab CA"). Chỉ để người đọc nhận ra, không dùng để kiểm.
//
// Trả về *CA đã sẵn sàng ký. Không trả lỗi: lỗi ở đây chỉ xảy ra khi hệ điều
// hành hết số ngẫu nhiên, lúc đó lab dừng hẳn (panic qua must).
func NewCA(name string) *CA {
	// Sinh cặp khoá ECDSA trên đường cong P-384. Khoá riêng ở lại trong CA,
	// khoá công khai sẽ được ghi vào chứng chỉ.
	key := must(ecdsa.GenerateKey(elliptic.P384(), rand.Reader))

	// tmpl là "bản mẫu": những gì muốn ghi vào chứng chỉ. CreateCertificate
	// sẽ chép các trường này vào chứng chỉ rồi ký lên toàn bộ.
	tmpl := &x509.Certificate{
		// SerialNumber: số sê-ri, duy nhất trong mọi chứng chỉ CA này cấp.
		// Danh sách thu hồi dựa vào số này để chặn đúng một chứng chỉ.
		SerialNumber: randSerial(),

		// Subject: chứng chỉ này nói về ai. CommonName (CN) là tên ngắn.
		// Với chứng chỉ tự ký, Issuer (người ký) cũng chính là Subject này.
		Subject: pkix.Name{CommonName: name},

		// NotBefore / NotAfter: khoảng thời gian chứng chỉ có hiệu lực.
		// Lùi NotBefore 1 giờ để máy có đồng hồ chạy chậm vẫn chấp nhận.
		NotBefore: time.Now().Add(-time.Hour),
		// 04.3 mục 9.7: CA nội bộ có hạn 20 năm. Hết hạn thì mọi chứng chỉ
		// nó ký cũng hết được tin, nên CA sống lâu hơn mọi chứng chỉ con.
		NotAfter: time.Now().AddDate(20, 0, 0),

		// IsCA: đánh dấu chứng chỉ này được phép ký chứng chỉ khác. Thiếu cờ
		// này thì TLS từ chối mọi chứng chỉ con ("not a CA").
		IsCA: true,
		// BasicConstraintsValid: bảo Go thật sự ghi phần mở rộng "Basic
		// Constraints" (nơi chứa IsCA) vào chứng chỉ. Thiếu nó thì IsCA bị bỏ qua.
		BasicConstraintsValid: true,

		// KeyUsage: những việc khoá này được phép làm.
		// CertSign = ký chứng chỉ; CRLSign = ký danh sách thu hồi (CRL).
		// CA không cần DigitalSignature vì nó không tự bắt tay TLS.
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}

	// CreateCertificate(rand, template, parent, pub, priv):
	//   - template = tmpl:  nội dung chứng chỉ mới.
	//   - parent   = tmpl:  chứng chỉ của người ký. Tự ký nên người ký là chính nó.
	//   - pub      = khoá công khai ghi vào chứng chỉ mới (của CA).
	//   - priv     = khoá riêng dùng để ký (cũng của CA, vì tự ký).
	// Kết quả là chứng chỉ ở dạng DER (nhị phân).
	der := must(x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key))

	// Đọc lại DER thành struct để dùng làm "parent" khi ký chứng chỉ con.
	cert := must(x509.ParseCertificate(der))

	// Tạo danh sách tin cậy chỉ chứa CA này.
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &CA{Cert: cert, key: key, Pool: pool}
}

// IssueServer cấp chứng chỉ cho Agent Gateway. Agent dùng chứng chỉ này để
// kiểm rằng mình đang nói chuyện với Gateway thật, không phải máy giả mạo.
//
// Tham số:
//   - ip: địa chỉ IP mà agent dùng để kết nối tới Gateway (lab: "127.0.0.1").
//     Ghi vào chứng chỉ để agent so khớp: chứng chỉ phải đúng của địa chỉ
//     mình đang gọi. Thật thì thường là tên miền (DNSNames).
//
// Trả về tls.Certificate gồm chứng chỉ và khoá riêng của Gateway, đưa thẳng
// vào tls.Config.Certificates khi mở cổng.
func (c *CA) IssueServer(ip string) tls.Certificate {
	// Gateway có cặp khoá riêng của nó, khác khoá CA.
	key := must(ecdsa.GenerateKey(elliptic.P384(), rand.Reader))
	tmpl := &x509.Certificate{
		// Số sê-ri mới, để phân biệt với mọi chứng chỉ khác CA đã cấp.
		SerialNumber: randSerial(),
		// Tên của Gateway. Chỉ để người đọc; TLS kiểm IP/tên miền ở dưới.
		Subject: pkix.Name{CommonName: "agent-gateway"},
		// IPAddresses (một phần của SAN – Subject Alternative Name): danh sách
		// IP chứng chỉ này hợp lệ. Agent gọi 127.0.0.1 thì IP đó phải có ở đây,
		// nếu không TLS báo "certificate is not valid for IP".
		IPAddresses: []net.IP{net.ParseIP(ip)},
		NotBefore:   time.Now().Add(-time.Hour),
		// Chứng chỉ server sống ngắn (1 năm) và thay định kỳ.
		NotAfter: time.Now().AddDate(1, 0, 0),
		// DigitalSignature: khoá dùng để ký trong lúc bắt tay TLS, tức là
		// chứng minh "tôi đang giữ khoá riêng của chứng chỉ này".
		KeyUsage: x509.KeyUsageDigitalSignature,
		// ExtKeyUsage ServerAuth: chỉ được dùng làm chứng chỉ phía server.
		// Ai lấy chứng chỉ này đi làm client thì TLS từ chối.
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}

	// Khác NewCA ở hai tham số:
	//   - parent = c.Cert: người ký là CA, nên Issuer của chứng chỉ mới = Subject của CA.
	//   - priv   = c.key:  ký bằng khoá riêng của CA.
	// Còn pub = khoá công khai của Gateway, vì chứng chỉ này là của Gateway.
	der := must(x509.CreateCertificate(rand.Reader, tmpl, c.Cert, &key.PublicKey, c.key))

	// Certificate: chuỗi chứng chỉ gửi cho agent khi bắt tay (ở đây chỉ một cái).
	// PrivateKey: khoá riêng Gateway dùng để ký trong bắt tay; không gửi đi.
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// SignAgentCSR ký CSR (Certificate Signing Request, "đơn xin chứng chỉ") của
// agent và trả về chứng chỉ. Gọi một lần khi agent đăng ký (Enroll).
//
// agent_id do SERVER chọn và ghi vào chứng chỉ. Từ đây mọi kết nối của agent
// mang danh tính này; agent không tự khai được danh tính khác.
//
// Tham số:
//   - csrPEM: CSR agent gửi lên, dạng PEM. Chứa khoá công khai của agent và
//     chữ ký bằng khoá riêng tương ứng. Khoá riêng không có trong CSR.
//   - agentID: mã máy server vừa cấp (UUID), sẽ ghi vào chứng chỉ.
//
// Trả về chứng chỉ dạng PEM. Lỗi khi:
//   - dữ liệu không phải PEM loại "CERTIFICATE REQUEST";
//   - không đọc được CSR;
//   - chữ ký trên CSR sai, tức người gửi không giữ khoá riêng khớp với khoá công khai.
func (c *CA) SignAgentCSR(csrPEM []byte, agentID string) ([]byte, error) {
	// Bóc lớp PEM để lấy phần nhị phân (DER) bên trong.
	blk, _ := pem.Decode(csrPEM)
	if blk == nil || blk.Type != "CERTIFICATE REQUEST" {
		return nil, fmt.Errorf("CSR không phải PEM")
	}
	csr, err := x509.ParseCertificateRequest(blk.Bytes)
	if err != nil {
		return nil, err
	}
	// CSR được ký bằng khoá riêng của agent. Kiểm chữ ký bằng khoá công khai
	// trong chính CSR: đúng thì chứng tỏ người gửi giữ khoá riêng đó
	// ("proof of possession"). Không kiểm thì ai cũng xin được chứng chỉ cho
	// khoá công khai của người khác.
	if err := csr.CheckSignature(); err != nil {
		return nil, fmt.Errorf("chữ ký CSR sai: %w", err)
	}

	// Danh tính agent ở dạng URI, ví dụ "urn:edr:agent:3f2a…". Gateway đọc lại
	// bằng AgentIDFromCert.
	u := must(url.Parse("urn:edr:agent:" + agentID))
	tmpl := &x509.Certificate{
		SerialNumber: randSerial(),
		// CommonName = agentID do server chọn. Mọi Subject agent tự ghi trong
		// CSR đều bị bỏ qua: không lấy csr.Subject.
		Subject: pkix.Name{CommonName: agentID},
		// URIs (cũng thuộc SAN): nơi chính thức chứa agent_id. Dùng URI vì nó
		// có tiền tố rõ ràng, không lẫn với tên người dùng tự đặt.
		URIs:      []*url.URL{u},
		NotBefore: time.Now().Add(-time.Hour),
		// 04.3 mục 9.7: chứng chỉ agent có hạn 10 năm. Huỷ trước hạn bằng thu hồi.
		NotAfter: time.Now().AddDate(10, 0, 0),
		// Agent dùng khoá để ký trong lúc bắt tay mTLS.
		KeyUsage: x509.KeyUsageDigitalSignature,
		// ClientAuth: chỉ được dùng ở phía client. Lấy chứng chỉ agent đi giả
		// làm Gateway thì agent khác từ chối.
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}

	// Giống IssueServer: parent = chứng chỉ CA, priv = khoá riêng CA.
	// Khác ở pub: lấy từ csr.PublicKey, vì khoá riêng nằm ở máy agent, server
	// chỉ có khoá công khai.
	der, err := x509.CreateCertificate(rand.Reader, tmpl, c.Cert, csr.PublicKey, c.key)
	if err != nil {
		return nil, err
	}
	// Bọc lại thành PEM để trả về agent trong JSON.
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), nil
}

// AgentIDFromCert đọc agent_id từ chứng chỉ client đã được TLS kiểm.
// Gateway chỉ tin agent_id lấy ở đây, không tin agent_id trong nội dung gửi lên.
//
// Tham số:
//   - cert: chứng chỉ agent, lấy từ r.TLS.PeerCertificates[0]. Phải là chứng
//     chỉ đã qua kiểm của TLS; gọi trên chứng chỉ chưa kiểm thì kết quả vô nghĩa.
//
// Trả về agent_id, hoặc chuỗi rỗng nếu chứng chỉ không có URI "urn:edr:agent:".
func AgentIDFromCert(cert *x509.Certificate) string {
	for _, u := range cert.URIs {
		if s := u.String(); strings.HasPrefix(s, "urn:edr:agent:") {
			return strings.TrimPrefix(s, "urn:edr:agent:")
		}
	}
	return ""
}

// randSerial sinh số sê-ri ngẫu nhiên 127 bit cho chứng chỉ.
// Ngẫu nhiên thay vì đếm tăng để kẻ tấn công không đoán trước được số sê-ri.
// 127 bit (không phải 128) để số luôn dương khi mã hoá, như chuẩn yêu cầu.
func randSerial() *big.Int {
	// 1 << 127 là giới hạn trên; rand.Int trả số trong [0, 2^127).
	return must(rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127)))
}

// must bọc một hàm trả (giá trị, lỗi): có lỗi thì dừng chương trình (panic),
// không thì trả giá trị. Chỉ hợp với lab, nơi lỗi nghĩa là bài thử hỏng.
// Code sản phẩm phải trả lỗi lên trên thay vì panic.
//
// Tham số:
//   - v:   giá trị hàm trả về.
//   - err: lỗi hàm trả về.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
