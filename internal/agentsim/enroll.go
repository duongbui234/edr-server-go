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
	"log/slog"
	randv2 "math/rand/v2"
	"time"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/status"

	enrollv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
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
	// ProxyURL: URL HTTP proxy của lab. Có giá trị thì mọi kết nối đến
	// Gateway phải đi qua CONNECT; proxy lỗi thì báo lỗi kết nối.
	ProxyURL string
	// ServerName: tên kiểm trong chứng chỉ Gateway (SAN). Rỗng thì lấy host
	// của GatewayAddr.
	ServerName string
	// RootCAs: CA nội bộ (từ bộ cài). Chỉ tin Gateway có chứng chỉ do CA này ký.
	RootCAs *x509.CertPool
	// Token: token đăng ký; chỉ cần khi máy chưa đăng ký.
	Token string
	// Hostname: tên máy giả lập gửi trong HostInfo.
	Hostname string
	// MachineGUID: UUID nhập khi tạo bản cài mới trong lab, rỗng thì tự sinh.
	MachineGUID string
	// SupportsUninstallSecret bật thương lượng trong Hello của Agent mới.
	SupportsUninstallSecret bool
	// Log: nơi Connect và Deliver ghi việc tạo hàng đợi mới (kèm số bản ghi
	// bỏ lại) và báo suy giảm. nil thì dùng slog.Default() (stderr của lệnh
	// edr-agent-sim).
	Log *slog.Logger
	// Clock: đồng hồ cho mọi lần chờ (lịch thử lại Q34, nhịp gửi bù 100 bản
	// ghi/giây). nil thì dùng đồng hồ thật; test tiêm đồng hồ điều khiển được
	// để không chờ thật và đọc được thời gian chờ đã chọn.
	Clock Clock
	// Random: nguồn số ngẫu nhiên trong [0, 1) cho jitter ±20%. nil thì dùng
	// math/rand/v2; test tiêm giá trị cố định để so thời gian chờ chính xác.
	Random func() float64
	// NetworkUp: mỗi giá trị nhận được là một lần mạng hoạt động trở lại
	// (kế hoạch Q46), đánh thức Agent sớm khỏi lần chờ đang dở. nil khi không
	// có nguồn tín hiệu, như trong lab Compose. Không đóng kênh.
	NetworkUp <-chan struct{}
	// DeliverTimeout: hạn của phần gửi trong lệnh một lần RunKT05, tính bằng
	// giờ thật từ lúc bắt đầu gửi (không tính Enroll, vốn có thể chờ duyệt
	// lâu). Hết hạn thì RunKT05 trả context.DeadlineExceeded, bản ghi chưa Ack
	// ở lại hàng đợi. 0 nghĩa là không giới hạn ngoài ctx của phía gọi, như
	// vòng gửi của EDR Agent thật (Deliver thử lại theo Q34 mãi).
	DeliverTimeout time.Duration
	// ReplyTimeout: hạn chờ frame trả lời sau khi gửi Hello, lô hay
	// GapNotice, tính cả lúc gửi bị nghẽn; cũng là hạn chờ bí mật mã gỡ mà
	// HelloResult đã hứa. Quá hạn thì phiên coi như đã hỏng:
	// Session.Send trả ErrReplyTimeout, Deliver đóng phiên và nối lại theo
	// lịch Q34, bản ghi chưa Ack vẫn ở hàng đợi. Cần khi mạng đứt mà TCP
	// không báo lỗi (thử tải ngắt mạng, ticket 19 Phase 2): không có hạn thì
	// Agent chờ Ack của lô đang bay tới khi hệ điều hành bỏ kết nối, thường
	// hàng chục phút. 0 nghĩa là không giới hạn, như các lệnh một lần trước
	// Phase 2B.
	ReplyTimeout time.Duration
	// OnAck: nếu khác nil, được gọi một lần cho mỗi lô telemetry hoặc Status
	// nhận Ack hợp lệ, ngay sau khi mốc mới đã lưu, với thời gian từ lúc gửi
	// lô tới lúc nhận Ack đo bằng Config.Clock (đồng hồ đơn điệu với đồng hồ
	// thật). Chế độ tải dùng để đo Ack p50/p95/p99 và khoảng cách giữa hai Ack
	// (kế hoạch Q33). Lô bị Reject hay hết hạn chờ không có quan sát. Gọi
	// trên goroutine gửi của phiên; hàm phải trả nhanh và an toàn khi nhiều
	// phiên cùng gọi.
	OnAck func(AckObservation)
	// Commands: cách máy giả lập làm lệnh của server. nil là Agent bản cũ:
	// không khai trong Hello nên không bao giờ nhận frame Command. Chỉ Hold
	// nhận lệnh; các lệnh gửi một lần (Deliver, RunKT05) mở phiên quá ngắn nên
	// luôn khai là chưa hỗ trợ.
	Commands *CommandSupport
	// Policy: cách máy giả lập nhận policy và quét theo lịch. nil là Agent bản
	// cũ: không khai mục nào trong Hello nên không bao giờ nhận PolicyUpdate.
	// Hold cần Commands đi kèm vì lịch dùng chung bộ quét với lệnh; chế độ tải
	// chỉ nhận và báo cáo, không quét. Các lệnh gửi một lần luôn khai là chưa
	// hỗ trợ, như với Commands.
	Policy *PolicySupport
	// Files: đĩa giả, khu cách ly, loại trừ quét, chặn ứng dụng và khôi phục tệp
	// (LLD 9.4). nil là Agent Đợt 2: không khai ba mục policy đó và lệnh khôi
	// phục, không gửi bản kê. Cần Commands và Policy đi kèm.
	Files *FileSupport

	// runner: bên làm lệnh mà Hold gắn vào các phiên của nó; nil ở nơi khác.
	runner *commandRunner
	// policy: bên nhận policy mà Hold hoặc chế độ tải gắn vào; nil ở nơi khác.
	policy *policyAgent
}

// AckObservation là một lô nhận Ack hợp lệ, cho Config.OnAck.
type AckObservation struct {
	// Stream: luồng của lô.
	Stream uplinkv1.Stream
	// FirstSeq, Records: số đầu và số bản ghi của lô đã gửi.
	FirstSeq int64
	Records  int
	// AckedSeq: mốc server trả trong Ack.
	AckedSeq int64
	// Elapsed: thời gian từ ngay trước khi gửi lô tới lúc nhận Ack, đo bằng
	// Config.Clock. Với đồng hồ thật, time.Time mang số đọc đơn điệu nên
	// chỉnh giờ hệ thống giữa chừng không làm sai phép đo.
	Elapsed time.Duration
	// FirstElapsed: thời gian từ lần gửi đầu của lô bắt đầu ở FirstSeq tới
	// lúc nhận Ack, gồm cả các lần gửi trước bị RETRY_LATER hay hết hạn chờ
	// và thời gian chờ theo lịch Q34, kể cả khi lần gửi đầu ở phiên đã đóng
	// (khi gửi qua Deliver hay chế độ tải). Đây là số đo của ngưỡng Ack kế
	// hoạch Q33; Elapsed chỉ là lần gửi cuối. Bằng Elapsed khi lô được Ack
	// ngay lần đầu.
	FirstElapsed time.Duration
	// At: giờ nhận Ack theo Config.Clock, để tính khoảng cách giữa hai Ack
	// liên tiếp của một Máy.
	At time.Time
}

// clock trả Config.Clock, hoặc đồng hồ thật khi chưa đặt.
func (c Config) clock() Clock {
	if c.Clock == nil {
		return realClock{}
	}
	return c.Clock
}

// random trả Config.Random, hoặc math/rand/v2 khi chưa đặt.
func (c Config) random() func() float64 {
	if c.Random == nil {
		return randv2.Float64 // #nosec G404 -- jitter thời điểm thử lại, không phải bí mật.
	}
	return c.Random
}

// logger trả Config.Log, hoặc slog.Default() khi chưa đặt.
func (c Config) logger() *slog.Logger {
	if c.Log == nil {
		return slog.Default()
	}
	return c.Log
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
		stored, err = install(ctx, st, cfg.MachineGUID)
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
	resp, err := enrollWithRetry(ctx, enrollv1.NewAgentEnrollmentClient(conn), &enrollv1.EnrollRequest{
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

// enrollWithRetry gửi cùng req và giữ nguyên danh tính qua các lượt hỏi.
// client gọi cổng TLS Agent, ctx nhận tín hiệu huỷ. Trả chứng chỉ khi cấp,
// lỗi cuối của server, hoặc lỗi ctx nếu dừng trong lúc chờ.
func enrollWithRetry(ctx context.Context, client enrollv1.AgentEnrollmentClient, req *enrollv1.EnrollRequest) (*enrollv1.EnrollResponse, error) {
	var expires time.Time
	for {
		deadline := time.Now().Add(enrollTimeout)
		if !expires.IsZero() && expires.Before(deadline) {
			deadline = expires // Giới hạn cả lời gọi khi hồ sơ đã có giờ hết hạn.
		}
		callCtx, cancel := context.WithDeadline(ctx, deadline)
		resp, err := client.Enroll(callCtx, req)
		cancel()
		wait := rpcerr.RetryAfter(err)
		if wait <= 0 {
			return resp, err
		}
		switch rpcerr.Reason(err) {
		case "APPROVAL_PENDING":
			if expires.IsZero() {
				for _, detail := range status.Convert(err).Details() {
					if info, ok := detail.(*errdetails.ErrorInfo); ok && info.GetDomain() == enrollcontract.Domain {
						expires, _ = time.Parse(time.RFC3339Nano, info.GetMetadata()["expires_at"])
					}
				}
				if expires.IsZero() {
					return nil, err // Chỉ hỏi khi biết mốc dừng của hồ sơ.
				}
			}
		case "RATE_LIMITED":
		case "SERVER_UNAVAILABLE":
			if expires.IsZero() {
				return nil, err // Lần đầu trả lỗi hạ tầng để lệnh gọi quyết định thử lại.
			}
		default:
			return nil, err
		}
		wait += randv2.N(time.Second) // #nosec G404 -- chỉ rải thời điểm hỏi của Máy chung proxy.
		if !expires.IsZero() {
			wait = min(wait, time.Until(expires)) // Thức dậy khi tới hạn nếu lượt sau còn xa hơn.
		}
		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
		if !expires.IsZero() && !time.Now().Before(expires) {
			return nil, err
		}
	}
}

// install sinh install_id, GUID máy và khoá riêng P-384 rồi lưu vào st:
// bước "cài" của agent thật.
//
// Tham số:
//   - ctx: huỷ thì bỏ lần ghi.
//   - st:  tệp trạng thái chưa có định danh.
//   - machineGUID: UUID do bài thử yêu cầu cho Máy, hoặc rỗng để tự sinh.
//
// Trả định danh vừa lưu (chưa có agent_id, chứng chỉ). Lỗi khi sinh khoá
// hoặc ghi tệp thất bại.
func install(ctx context.Context, st *State, machineGUID string) (storedIdentity, error) {
	if machineGUID == "" {
		machineGUID = uuid.NewString()
	} else if parsed, err := uuid.Parse(machineGUID); err != nil || parsed == uuid.Nil || parsed.String() != machineGUID {
		return storedIdentity{}, errors.New("EDR_AGENT_SIM_MACHINE_GUID phải là UUID chuẩn hoá của Máy")
	}
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		return storedIdentity{}, fmt.Errorf("sinh khoá: %w", err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return storedIdentity{}, fmt.Errorf("mã hoá khoá: %w", err)
	}
	id := storedIdentity{installID: uuid.NewString(), machineGUID: machineGUID, privateKey: der}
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
//   - cfg: địa chỉ cổng, tên server, CA và HTTP proxy nếu có.
//
// Trả kết nối gRPC (kết nối thật mở ở lời gọi đầu); phía gọi Close khi xong.
// Lỗi tạo kết nối nếu cấu hình proxy hoặc tuỳ chọn gRPC sai.
func DialWithoutCertificate(cfg Config) (*grpc.ClientConn, error) {
	return dialGateway(cfg, nil)
}
