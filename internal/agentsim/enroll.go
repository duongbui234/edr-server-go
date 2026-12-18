// Package agentsim là agent giả lập: công cụ test đóng vai EDR Agent gọi vào
// cổng agent của Agent Gateway (spec Phase 0, "Agent giả lập").
//
// Agent giả lập chỉ dùng hợp đồng (gen/) và nền tảng chung, không import
// code server (depguard trong .golangci.yml), để nó thấy server đúng như
// agent thật thấy: qua mạng, qua hợp đồng.
package agentsim

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	enrollv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
)

// agentVersion: phiên bản gửi trong HostInfo (Enroll) và Hello (phiên), để
// console và log phía server phân biệt máy giả lập với EDR Agent thật.
const agentVersion = "0.0.0-sim"

// enrollTimeout: hạn chờ một lần Enroll. Dài hơn hạn 5 giây Gateway chờ
// Agent Management, để agent nhận được SERVER_UNAVAILABLE thay vì tự bỏ trước.
const enrollTimeout = 30 * time.Second

// Config là cách agent giả lập gọi vào cổng agent.
type Config struct {
	// GatewayAddr: địa chỉ cổng agent, "host:port".
	GatewayAddr string
	// ServerName: tên kiểm trong chứng chỉ Gateway (SAN). Rỗng thì lấy host
	// của GatewayAddr.
	ServerName string
	// RootCAs: CA nội bộ (từ bộ cài). Chỉ tin Gateway có chứng chỉ do CA này ký.
	RootCAs *x509.CertPool
	// Token: token đăng ký; chỉ cần khi máy chưa đăng ký.
	Token string
	// Hostname: tên máy giả lập gửi trong HostInfo.
	Hostname string
}

// Identity là định danh của máy giả lập sau khi đăng ký.
type Identity struct {
	// AgentID: agent_id do Agent Management cấp.
	AgentID string
	// InstallID: install_id máy giả lập sinh lúc cài.
	InstallID string
	// CertificateDER: chứng chỉ agent, dùng cho mTLS ở các kết nối sau.
	CertificateDER []byte
	// PrivateKey: khoá riêng của chứng chỉ trên.
	PrivateKey *ecdsa.PrivateKey
}

// TLSCertificate trả chứng chỉ và khoá ở dạng crypto/tls dùng cho mTLS.
func (id Identity) TLSCertificate() tls.Certificate {
	return tls.Certificate{Certificate: [][]byte{id.CertificateDER}, PrivateKey: id.PrivateKey}
}

// EnsureEnrolled đưa máy giả lập về trạng thái đã đăng ký (06.11, "Trình tự
// Enroll" bước 1, 2, 8):
//   - đã có chứng chỉ trong st: trả định danh đã lưu, không gọi server;
//   - chưa "cài": sinh install_id, GUID máy, khoá P-384 và lưu trước;
//   - chưa có chứng chỉ: tạo CSR, gọi Enroll qua TLS chỉ xác thực server,
//     kiểm kết quả, lưu agent_id và chứng chỉ.
//
// Tham số:
//   - ctx: huỷ thì bỏ giữa chừng.
//   - cfg: địa chỉ cổng, CA, token.
//   - st:  tệp trạng thái của máy giả lập.
//
// Trả định danh, và true nếu lần này vừa Enroll. ErrCertRevoked khi lần
// chạy trước đã nhận CERT_REVOKED (không nối Gateway nữa). Lỗi Enroll của
// server được bọc bằng %w nên status.Code và rpcerr.Reason đọc được mã gốc.
func EnsureEnrolled(ctx context.Context, cfg Config, st *State) (Identity, bool, error) {
	stored, installed, err := st.loadIdentity(ctx)
	if err != nil {
		return Identity{}, false, err
	}
	if !installed {
		stored, err = install(ctx, st)
		if err != nil {
			return Identity{}, false, err
		}
	}
	parsed, err := x509.ParsePKCS8PrivateKey(stored.privateKey)
	if err != nil {
		return Identity{}, false, fmt.Errorf("đọc khoá đã lưu: %w", err)
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return Identity{}, false, fmt.Errorf("khoá đã lưu là %T, cần ECDSA", parsed)
	}
	if stored.certificate != nil {
		// Đã nhận CERT_REVOKED ở lần chạy trước: dừng ngay, không nối Gateway.
		if stored.revoked {
			return Identity{}, false, ErrCertRevoked
		}
		return stored.identity(key), false, nil
	}

	if cfg.Token == "" {
		return Identity{}, false, errors.New("máy chưa đăng ký và không có token đăng ký")
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		// Subject: server bỏ qua mọi tên agent tự khai; ghi hostname cho dễ đọc.
		Subject: pkix.Name{CommonName: cfg.Hostname},
	}, key)
	if err != nil {
		return Identity{}, false, fmt.Errorf("tạo CSR: %w", err)
	}

	conn, err := DialWithoutCertificate(cfg)
	if err != nil {
		return Identity{}, false, err
	}
	defer func() { _ = conn.Close() }()
	callCtx, cancel := context.WithTimeout(ctx, enrollTimeout)
	defer cancel()
	resp, err := enrollv1.NewAgentEnrollmentClient(conn).Enroll(callCtx, &enrollv1.EnrollRequest{
		Token:     cfg.Token,
		CsrDer:    csr,
		InstallId: stored.installID,
		Host: &enrollv1.HostInfo{
			MachineGuid:  stored.machineGUID,
			Hostname:     cfg.Hostname,
			OsVersion:    "EDR Agent giả lập",
			AgentVersion: agentVersion,
		},
	})
	if err != nil {
		return Identity{}, false, fmt.Errorf("gọi Enroll: %w", err)
	}
	if err := checkEnrollResponse(resp, key, cfg.RootCAs); err != nil {
		return Identity{}, false, err
	}
	if err := st.saveEnrollment(ctx, resp.GetAgentId(), resp.GetCertificateDer()); err != nil {
		return Identity{}, false, err
	}
	stored.agentID, stored.certificate = resp.GetAgentId(), resp.GetCertificateDer()
	return stored.identity(key), true, nil
}

// install sinh install_id, GUID máy và khoá riêng P-384 rồi lưu vào st:
// bước "cài" của agent thật.
//
// Tham số:
//   - ctx: huỷ thì bỏ lần ghi.
//   - st:  tệp trạng thái chưa có định danh.
//
// Trả định danh vừa lưu (chưa có agent_id, chứng chỉ). Lỗi khi sinh khoá
// hoặc ghi tệp thất bại.
func install(ctx context.Context, st *State) (storedIdentity, error) {
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		return storedIdentity{}, fmt.Errorf("sinh khoá: %w", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return storedIdentity{}, fmt.Errorf("mã hoá khoá: %w", err)
	}
	id := storedIdentity{installID: uuid.NewString(), machineGUID: uuid.NewString(), privateKey: der}
	if err := st.saveInstall(ctx, id); err != nil {
		return storedIdentity{}, err
	}
	return id, nil
}

// checkEnrollResponse kiểm kết quả Enroll trước khi lưu, như agent thật phải
// làm: chứng chỉ do CA trong bộ cài ký cho clientAuth, mang đúng khoá công
// khai của máy và URI urn:edr:agent:<agent_id>. Lưu chứng chỉ sai thì mọi
// lần mở phiên sau đều hỏng mà không rõ lý do. Không kiểm ca_chain_der: CA
// trong bộ cài mới là thứ máy tin, và Verify ở trên đã dùng nó.
//
// Tham số:
//   - resp:  EnrollResponse nhận từ Gateway.
//   - key:   khoá riêng của máy, đã dùng để ký CSR.
//   - roots: CA nội bộ trong bộ cài (Config.RootCAs).
//
// Trả lỗi mô tả chỗ sai đầu tiên; nil khi kết quả dùng được.
func checkEnrollResponse(resp *enrollv1.EnrollResponse, key *ecdsa.PrivateKey, roots *x509.CertPool) error {
	cert, err := x509.ParseCertificate(resp.GetCertificateDer())
	if err != nil {
		return fmt.Errorf("chứng chỉ nhận về không đọc được: %w", err)
	}
	if _, err := cert.Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		return fmt.Errorf("chứng chỉ nhận về không do CA nội bộ ký: %w", err)
	}
	pub, ok := cert.PublicKey.(*ecdsa.PublicKey)
	if !ok || !pub.Equal(&key.PublicKey) {
		return errors.New("chứng chỉ nhận về không mang khoá của máy này")
	}
	want := "urn:edr:agent:" + resp.GetAgentId()
	if len(cert.URIs) != 1 || cert.URIs[0].String() != want {
		return fmt.Errorf("chứng chỉ nhận về không có URI %s", want)
	}
	return nil
}

// gatewayTLSConfig dựng cấu hình TLS phía agent cho mọi kết nối tới cổng
// agent: Enroll, phiên và tải gói dùng chung một cấu hình (06.1, "Một cổng
// cho đăng ký, phiên và tải gói").
//
// Tham số:
//   - cfg:  CA và tên của Gateway.
//   - cert: chứng chỉ agent trình lúc bắt tay (mTLS); nil với máy chưa đăng
//     ký, chỉ gọi được Enroll.
//
// Trả cấu hình mới mỗi lần gọi, phía gọi được sửa thêm.
func gatewayTLSConfig(cfg Config, cert *tls.Certificate) *tls.Config {
	tlsCfg := &tls.Config{
		// RootCAs: chỉ tin Gateway có chứng chỉ do CA nội bộ ký, không tin
		// CA của hệ điều hành (chặn proxy chặn giữa dùng CA công cộng).
		RootCAs: cfg.RootCAs,
		// ServerName: tên phải có trong SAN của chứng chỉ Gateway.
		ServerName: cfg.ServerName,
		// TLS 1.3, như Gateway đòi (04.3 mục 11.2); bản cũ hơn bị từ chối
		// ngay lúc bắt tay.
		MinVersion: tls.VersionTLS13,
	}
	if cert != nil {
		// Certificates: chứng chỉ agent gửi khi Gateway yêu cầu. Go chỉ gửi
		// khi chứng chỉ do một CA Gateway liệt kê ký; không thì bắt tay
		// không chứng chỉ và Gateway từ chối (UNAUTHENTICATED, 401).
		tlsCfg.Certificates = []tls.Certificate{*cert}
	}
	return tlsCfg
}

// DialWithoutCertificate mở kết nối TLS chỉ xác thực server tới cổng agent:
// kiểu kết nối của máy chưa đăng ký, chỉ gọi được Enroll.
//
// Tham số:
//   - cfg: địa chỉ cổng, tên server, CA.
//
// Trả kết nối gRPC (kết nối thật mở ở lời gọi đầu); phía gọi Close khi xong.
func DialWithoutCertificate(cfg Config) (*grpc.ClientConn, error) {
	conn, err := grpc.NewClient(cfg.GatewayAddr, grpc.WithTransportCredentials(credentials.NewTLS(gatewayTLSConfig(cfg, nil))))
	if err != nil {
		return nil, fmt.Errorf("tạo kết nối tới %s: %w", cfg.GatewayAddr, err)
	}
	return conn, nil
}
