package agentsim

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"

	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// fakeGateway là cổng agent giả chạy trong tiến trình test: TLS chỉ xác
// thực server như cổng Enroll thật của Agent Gateway, mỗi lời gọi Enroll
// chuyển cho kịch bản handle. Nhờ nó, test chạy đúng đường của lệnh
// edr-agent-sim (Main → EnsureEnrolled → gRPC qua TLS) mà không cần Compose.
type fakeGateway struct {
	enroll.UnimplementedAgentEnrollmentServer
	uplinkv1.UnimplementedAgentSessionServer
	// mu: Enroll chạy ở goroutine của gRPC server, test đọc requests ở
	// goroutine test. Race detector không thấy đồng bộ qua TCP nên mọi
	// lần đọc ghi requests và lời gọi handle đều giữ khoá này.
	mu sync.Mutex
	// requests: mọi EnrollRequest đã nhận, theo thứ tự đến.
	requests []*enroll.EnrollRequest
	// handle: kịch bản trả lời lời gọi thứ n (đếm từ 1) với req nhận được.
	handle func(g *fakeGateway, n int, req *enroll.EnrollRequest) (*enroll.EnrollResponse, error)
	// connect: kịch bản của phiên thứ n (đếm từ 1); nil thì cổng không nhận
	// phiên. Chỉ session_test.go và hold_test.go đặt. Trả về là đóng stream.
	connect func(n int, stream uplinkv1.AgentSession_ConnectServer) error
	// sessions: số phiên đã mở tới cổng.
	sessions int
	// ca, caKey: CA test, ký chứng chỉ TLS của cổng giả lẫn chứng chỉ Agent
	// mà kịch bản cấp, như CA nội bộ trong bộ cài.
	ca    *x509.Certificate
	caKey *ecdsa.PrivateKey
	// addr: "127.0.0.1:port" cổng giả đang nghe, đưa vào EDR_AGENT_SIM_GATEWAY_ADDR.
	addr string
	// caFile: CA dạng PEM, đưa vào EDR_AGENT_SIM_CA_FILE.
	caFile string
	// tls: chứng chỉ của cổng, để serveFiles mở thêm một cổng cùng danh tính.
	tls *tls.Config
}

// Enroll ghi lại req rồi trả kết quả của kịch bản. ctx không dùng vì kịch
// bản trả lời ngay. Trả đúng phản hồi hoặc lỗi gRPC mà handle chọn.
func (g *fakeGateway) Enroll(_ context.Context, req *enroll.EnrollRequest) (*enroll.EnrollResponse, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.requests = append(g.requests, req)
	return g.handle(g, len(g.requests), req)
}

// Connect chuyển stream của một phiên cho kịch bản connect. Trả lỗi của kịch
// bản, hoặc UNIMPLEMENTED khi test không đặt kịch bản phiên. Kịch bản chạy
// ngoài khoá vì một phiên sống suốt test.
func (g *fakeGateway) Connect(stream uplinkv1.AgentSession_ConnectServer) error {
	g.mu.Lock()
	g.sessions++
	n, connect := g.sessions, g.connect
	g.mu.Unlock()
	if connect == nil {
		return g.UnimplementedAgentSessionServer.Connect(stream)
	}
	return connect(n, stream)
}

// received trả bản sao danh sách yêu cầu đã nhận, đọc dưới khoá.
func (g *fakeGateway) received() []*enroll.EnrollRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]*enroll.EnrollRequest(nil), g.requests...)
}

// newFakeGateway dựng CA test, chứng chỉ TLS cho 127.0.0.1, ghi CA ra tệp
// PEM và mở cổng gRPC giả, tự dừng khi test xong.
//
// Tham số:
//   - t:      test đang chạy; lỗi dựng cổng dừng test ngay.
//   - handle: kịch bản trả lời từng lời gọi Enroll.
//
// Trả cổng đã sẵn sàng nhận kết nối.
func newFakeGateway(t *testing.T, handle func(g *fakeGateway, n int, req *enroll.EnrollRequest) (*enroll.EnrollResponse, error)) *fakeGateway {
	t.Helper()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTmpl := &x509.Certificate{
		// SerialNumber: số sê-ri bắt buộc của mọi chứng chỉ; CA test chỉ cần khác chứng chỉ server.
		SerialNumber: big.NewInt(1),
		// Subject: tên CA, chỉ để đọc lỗi cho dễ.
		Subject: pkix.Name{CommonName: "CA test agentsim"},
		// NotBefore, NotAfter: hạn quanh giờ chạy test, lệch giờ nhỏ vẫn hợp lệ.
		NotBefore: time.Now().Add(-time.Hour),
		NotAfter:  time.Now().Add(time.Hour),
		// IsCA, BasicConstraintsValid: cho phép chứng chỉ này ký chứng chỉ
		// khác; thiếu thì Verify phía Agent từ chối cả chuỗi.
		IsCA:                  true,
		BasicConstraintsValid: true,
		// KeyUsage: khoá CA chỉ dùng để ký chứng chỉ.
		KeyUsage: x509.KeyUsageCertSign,
	}
	// Tự ký: mẫu vừa là chứng chỉ được ký vừa là bên ký.
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	serverKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serverDER, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		// SerialNumber: khác CA để hai chứng chỉ không trùng sê-ri.
		SerialNumber: big.NewInt(2),
		// Subject: tên cổng giả, chỉ để đọc.
		Subject:   pkix.Name{CommonName: "Agent Gateway giả"},
		NotBefore: time.Now().Add(-time.Hour),
		NotAfter:  time.Now().Add(time.Hour),
		// IPAddresses: SAN Agent kiểm khi nối "127.0.0.1:port"; thiếu thì bắt tay lỗi tên.
		IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		// KeyUsage, ExtKeyUsage: khoá ký bắt tay TLS, chỉ cho vai server.
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}, ca, &serverKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	// 0o600: tệp CA của test, không ai khác cần đọc.
	if err := os.WriteFile(caFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	lis, err := net.Listen("tcp", "127.0.0.1:0") // Cổng 0: hệ điều hành chọn cổng trống.
	if err != nil {
		t.Fatal(err)
	}
	g := &fakeGateway{handle: handle, ca: ca, caKey: caKey, addr: lis.Addr().String(), caFile: caFile, tls: &tls.Config{
		// Certificates: chứng chỉ cổng trình cho Agent; không đòi chứng chỉ
		// client vì máy chưa đăng ký chỉ có TLS một chiều.
		Certificates: []tls.Certificate{{Certificate: [][]byte{serverDER}, PrivateKey: serverKey}},
		// MinVersion: TLS 1.3 như Gateway thật (04.3 mục 11.2).
		MinVersion: tls.VersionTLS13,
	}}
	srv := grpc.NewServer(grpc.Creds(credentials.NewTLS(g.tls)))
	enroll.RegisterAgentEnrollmentServer(srv, g)
	uplinkv1.RegisterAgentSessionServer(srv, g)
	go func() { _ = srv.Serve(lis) }() // Serve trả lỗi khi Stop; test không cần lỗi đó.
	t.Cleanup(srv.Stop)
	return g
}

// issueAgentCert ký chứng chỉ Agent từ CSR như Agent Management: khoá công
// khai lấy từ CSR, URI urn:edr:agent:<agentID>, dùng cho clientAuth. Gọi
// trong kịch bản handle (goroutine server) nên trả lỗi thay vì dừng test.
//
// Tham số:
//   - csrDER:  CSR Agent gửi trong EnrollRequest.
//   - agentID: agent_id cổng giả cấp.
//
// Trả chứng chỉ DER; lỗi khi CSR hỏng hoặc ký thất bại.
func (g *fakeGateway) issueAgentCert(csrDER []byte, agentID string) ([]byte, error) {
	csr, err := x509.ParseCertificateRequest(csrDER)
	if err != nil {
		return nil, err
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, err
	}
	uri, err := url.Parse("urn:edr:agent:" + agentID)
	if err != nil {
		return nil, err
	}
	return x509.CreateCertificate(rand.Reader, &x509.Certificate{
		// SerialNumber: sê-ri riêng của chứng chỉ Agent.
		SerialNumber: big.NewInt(3),
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		// URIs: danh tính Agent mà checkEnrollResponse đòi đúng một giá trị.
		URIs: []*url.URL{uri},
		// KeyUsage, ExtKeyUsage: chứng chỉ chỉ dùng cho vai client mTLS;
		// Agent kiểm clientAuth trước khi lưu.
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}, g.ca, csr.PublicKey, g.caKey)
}

// csrPublicKey đọc khoá công khai (DER PKIX) trong CSR đã kiểm chữ ký, để
// so khoá giữa các lần Enroll mà không cần CSR giống từng byte (mỗi lần
// chạy Agent ký CSR mới bằng cùng khoá; 06.11 chấp nhận CSR mới cùng khoá).
// Trả lỗi khi CSR hỏng hoặc chữ ký sai.
func csrPublicKey(csrDER []byte) ([]byte, error) {
	csr, err := x509.ParseCertificateRequest(csrDER)
	if err != nil {
		return nil, err
	}
	if err := csr.CheckSignature(); err != nil {
		return nil, err
	}
	return x509.MarshalPKIXPublicKey(csr.PublicKey)
}

// storedInstall là phần định danh đọc thẳng từ tệp SQLite của Agent giả lập.
type storedInstall struct {
	// installID: install_id đã lưu lúc "cài".
	installID string
	// publicKey: khoá công khai (DER PKIX) của khoá riêng đã lưu.
	publicKey []byte
	// enrolled: tệp đã có chứng chỉ (Enroll xong).
	enrolled bool
}

// readStoredInstall mở tệp trạng thái ở path chỉ để đọc (tiến trình Agent
// có thể còn giữ tệp) và lấy định danh đã lưu, như người kiểm tra mở vùng
// dữ liệu của agent thật. Trả lỗi khi chưa có dòng identity hoặc khoá hỏng.
func readStoredInstall(path string) (storedInstall, error) {
	// mode=ro: không ghi gì vào tệp Agent đang dùng.
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		return storedInstall{}, err
	}
	defer func() { _ = db.Close() }()
	var out storedInstall
	var keyDER []byte
	err = db.QueryRowContext(context.Background(), `SELECT install_id, private_key, certificate IS NOT NULL FROM identity WHERE id = 1`).
		Scan(&out.installID, &keyDER, &out.enrolled)
	if err != nil {
		return storedInstall{}, fmt.Errorf("đọc identity: %w", err)
	}
	key, err := x509.ParsePKCS8PrivateKey(keyDER)
	if err != nil {
		return storedInstall{}, err
	}
	priv, ok := key.(*ecdsa.PrivateKey)
	if !ok {
		return storedInstall{}, fmt.Errorf("khoá đã lưu là %T", key)
	}
	out.publicKey, err = x509.MarshalPKIXPublicKey(&priv.PublicKey)
	return out, err
}

// setSimEnv đặt biến môi trường mà Main đọc, trỏ tới cổng giả g và tệp
// trạng thái statePath. Xoá các biến có thể lọt từ môi trường của người
// chạy test (proxy, tên server, GUID) để mọi lần chạy giống nhau.
func setSimEnv(t *testing.T, g *fakeGateway, statePath string) {
	t.Helper()
	t.Setenv("EDR_AGENT_SIM_GATEWAY_ADDR", g.addr)
	t.Setenv("EDR_AGENT_SIM_CA_FILE", g.caFile)
	t.Setenv("EDR_AGENT_SIM_STATE_FILE", statePath)
	t.Setenv("EDR_AGENT_SIM_ENROLL_TOKEN", "edrenr_token-test-agentsim")
	t.Setenv("EDR_AGENT_SIM_PROXY_URL", "")
	t.Setenv("EDR_AGENT_SIM_SERVER_NAME", "")
	t.Setenv("EDR_AGENT_SIM_MACHINE_GUID", "")
}

// runSimEnroll chạy "edr-agent-sim enroll" một lần, như một tiến trình
// mới: Main mở tệp trạng thái, Enroll nếu cần rồi đóng tệp. Trả dòng in ra
// stdout và lỗi Main trả (lỗi mà cmd/edr-agent-sim in cho người cài).
func runSimEnroll(t *testing.T) (string, error) {
	t.Helper()
	// Hạn 20 giây: cổng giả trả lời ngay, nên chỉ hồi quy kiểu "hỏi mãi"
	// mới chạm hạn; khi đó lần chạy trả lỗi ctx và test hỏng thay vì treo.
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	var out bytes.Buffer
	err := Main(ctx, []string{cmdEnroll}, &out)
	return out.String(), err
}

// TestEnrollKeepsInstallAcrossRuns (ticket 14, tiêu chí 1): Agent giả lập
// lưu khoá riêng và install_id vào tệp trạng thái TRƯỚC lần gọi Enroll đầu
// tiên; lần đó mất phản hồi, tiến trình kết thúc với lỗi; lần chạy sau (tiến
// trình mới, mở lại tệp) gửi lại đúng install_id, GUID, token và CSR mới ký
// bằng cùng khoá, nhận chứng chỉ; lần chạy thứ ba dùng lại định danh, không
// gọi server.
func TestEnrollKeepsInstallAcrossRuns(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "agent.db")
	agentID := uuid.NewString()
	g := newFakeGateway(t, func(g *fakeGateway, n int, req *enroll.EnrollRequest) (*enroll.EnrollResponse, error) {
		switch n {
		case 1:
			// Lúc server nhận lời gọi đầu, tệp đã phải có đúng install_id và
			// khoá của CSR này, nếu không lần chạy sau không gửi lại được.
			stored, err := readStoredInstall(statePath)
			pub, csrErr := csrPublicKey(req.GetCsrDer())
			switch {
			case err != nil || csrErr != nil:
				t.Errorf("lời gọi đầu: chưa đọc được định danh đã lưu (%v) hoặc CSR (%v)", err, csrErr)
			case stored.installID != req.GetInstallId() || !bytes.Equal(stored.publicKey, pub) || stored.enrolled:
				t.Errorf("lời gọi đầu: tệp chưa giữ đúng install_id và khoá trước Enroll: %+v", stored)
			}
			// Mất phản hồi: lỗi kết nối không kèm reason hay RetryInfo.
			return nil, status.Error(codes.Unavailable, "mất phản hồi sau commit")
		case 2:
			cert, err := g.issueAgentCert(req.GetCsrDer(), agentID)
			if err != nil {
				return nil, status.Error(codes.InvalidArgument, err.Error())
			}
			return &enroll.EnrollResponse{AgentId: agentID, CertificateDer: cert}, nil
		default:
			t.Errorf("lời gọi Enroll thứ %d: đã có chứng chỉ thì không được gọi lại", n)
			return nil, status.Error(codes.FailedPrecondition, "không mong đợi")
		}
	})
	setSimEnv(t, g, statePath)

	out, err := runSimEnroll(t)
	if status.Code(err) != codes.Unavailable || out != "" {
		t.Fatalf("lần chạy 1: mong đợi lỗi UNAVAILABLE, không in kết quả; nhận %q, %v", out, err)
	}
	stored, err := readStoredInstall(statePath)
	if err != nil || stored.enrolled {
		t.Fatalf("sau lần mất phản hồi: định danh %+v, lỗi %v; mong đợi còn install, chưa có chứng chỉ", stored, err)
	}

	out, err = runSimEnroll(t)
	if err != nil || out != "enrolled agent_id="+agentID+"\n" {
		t.Fatalf("lần chạy 2: nhận %q, %v", out, err)
	}
	reqs := g.received()
	if len(reqs) != 2 {
		t.Fatalf("mong đợi 2 lời gọi Enroll, nhận %d", len(reqs))
	}
	first, second := reqs[0], reqs[1]
	firstKey, err1 := csrPublicKey(first.GetCsrDer())
	secondKey, err2 := csrPublicKey(second.GetCsrDer())
	if err1 != nil || err2 != nil || !bytes.Equal(firstKey, secondKey) || !bytes.Equal(firstKey, stored.publicKey) {
		t.Fatalf("lần chạy 2 không gửi lại cùng khoá đã lưu (%v, %v)", err1, err2)
	}
	if second.GetInstallId() != first.GetInstallId() || second.GetInstallId() != stored.installID ||
		second.GetHost().GetMachineGuid() != first.GetHost().GetMachineGuid() || second.GetToken() != first.GetToken() {
		t.Fatalf("lần chạy 2 đổi định danh bản cài: %v → %v", first, second)
	}

	out, err = runSimEnroll(t)
	if err != nil || out != "reused agent_id="+agentID+"\n" || len(g.received()) != 2 {
		t.Fatalf("lần chạy 3: nhận %q, %v, %d lời gọi", out, err, len(g.received()))
	}
}

// approvalPending dựng lỗi APPROVAL_PENDING như Agent Management
// (pendingEnrollStatus): ErrorInfo có expires_at và RetryInfo retry.
//
// Tham số:
//   - retry:   thời gian chờ server yêu cầu trong RetryInfo.
//   - expires: hạn hồ sơ, không đổi qua các lượt hỏi.
func approvalPending(t *testing.T, retry time.Duration, expires time.Time) error {
	t.Helper()
	st, err := status.New(codes.FailedPrecondition, "đăng ký đang chờ Administrator xác nhận").WithDetails(
		&errdetails.ErrorInfo{Domain: enrollcontract.Domain, Reason: "APPROVAL_PENDING", Metadata: map[string]string{"expires_at": expires.UTC().Format(time.RFC3339Nano)}},
		&errdetails.RetryInfo{RetryDelay: durationpb.New(retry)},
	)
	if err != nil {
		t.Fatal(err)
	}
	return st.Err()
}

// approvalCadence là nhịp hỏi tối thiểu theo tuổi hồ sơ (spec Phase 1,
// "Nhịp hỏi", Q39; ticket 16 tiêu chí 4): 10 giây trong phút đầu, 30 giây
// từ phút 1 đến trước phút 5, rồi 60 giây. Server tính nhịp này
// (agentmanagement.pendingPollDelay) và gửi trong RetryInfo; test chép lại
// vì Agent giả lập không được import code server (depguard).
func approvalCadence(age time.Duration) time.Duration {
	switch {
	case age >= 5*time.Minute:
		return time.Minute
	case age >= time.Minute:
		return 30 * time.Second
	default:
		return 10 * time.Second
	}
}

// TestEnrollPendingCadenceAndJitter (ticket 16, tiêu chí 4) chạy bảy phút
// hỏi APPROVAL_PENDING trên đồng hồ ảo. Server giả trả RetryInfo theo ba
// bậc và, như server thật (next_poll_at), từ chối lượt hỏi sớm. Kiểm mỗi
// lượt Agent đợi đúng RetryInfo cộng nhiễu trong [0, 1 giây), đủ cả ba bậc
// 10/30/60 giây, và nhiễu thực sự ngẫu nhiên (khác 0, không là hằng số).
func TestEnrollPendingCadenceAndJitter(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		created := time.Now()                  // Giờ tạo hồ sơ = lời gọi đầu.
		expires := created.Add(24 * time.Hour) // Hạn mặc định 24 giờ, không bị chạm.
		const approvedAt = 7 * time.Minute     // Administrator duyệt sau bảy phút.
		type poll struct {
			issuedAge time.Duration // Tuổi hồ sơ lúc server gửi RetryInfo.
			retry     time.Duration // RetryInfo đã gửi.
			wait      time.Duration // Agent thực sự đợi bao lâu tới lượt sau.
		}
		var polls []poll
		var prev poll          // Lượt trước: tuổi và RetryInfo đã gửi.
		var prevAt time.Time   // Giờ lượt trước.
		var nextPoll time.Time // Mốc server cho phép hỏi tiếp, như next_poll_at.
		req := &enroll.EnrollRequest{InstallId: uuid.NewString()}
		stub := enrollRetryStub{call: func(got *enroll.EnrollRequest) (*enroll.EnrollResponse, error) {
			now := time.Now()
			if got != req {
				t.Fatal("Agent đổi yêu cầu giữa các lượt hỏi")
			}
			if now.Before(nextPoll) {
				t.Fatalf("Agent hỏi sớm %s so với RetryInfo", nextPoll.Sub(now))
			}
			if !prevAt.IsZero() {
				polls = append(polls, poll{issuedAge: prev.issuedAge, retry: prev.retry, wait: now.Sub(prevAt)})
			}
			age := now.Sub(created)
			if age >= approvedAt {
				return &enroll.EnrollResponse{AgentId: "đã duyệt"}, nil
			}
			retry := approvalCadence(age)
			prev, prevAt, nextPoll = poll{issuedAge: age, retry: retry}, now, now.Add(retry)
			return nil, approvalPending(t, retry, expires)
		}}
		resp, err := enrollWithRetry(t.Context(), stub, req)
		if err != nil || resp.GetAgentId() == "" {
			t.Fatalf("mong đợi kết quả sau khi duyệt, nhận %v", err)
		}

		tiers := map[time.Duration]int{}
		jitters := map[time.Duration]bool{}
		var nonZero bool
		for i, p := range polls {
			// Bậc mong đợi viết bằng hằng số, tách khỏi approvalCadence.
			want := 10 * time.Second
			if p.issuedAge >= 5*time.Minute {
				want = 60 * time.Second
			} else if p.issuedAge >= time.Minute {
				want = 30 * time.Second
			}
			jitter := p.wait - want
			if p.retry != want || jitter < 0 || jitter >= time.Second {
				t.Fatalf("lượt %d ở tuổi %s: RetryInfo %s, Agent đợi %s; mong đợi %s + nhiễu [0, 1s)", i+1, p.issuedAge, p.retry, p.wait, want)
			}
			tiers[want]++
			jitters[jitter] = true
			nonZero = nonZero || jitter > 0
		}
		// Phút đầu, mỗi lượt ≤ 11 giây: ít nhất 6 lượt ở bậc 10 giây. Phút
		// 1–5, mỗi lượt ≤ 31 giây: ít nhất 7 lượt bậc 30 giây. Bậc 60 giây
		// bắt đầu trước 331 giây, nên trước phút 7 có ít nhất 2 lượt.
		if tiers[10*time.Second] < 6 || tiers[30*time.Second] < 7 || tiers[60*time.Second] < 2 {
			t.Fatalf("thiếu bậc nhịp hỏi: %v", tiers)
		}
		if !nonZero || len(jitters) < 2 {
			t.Fatalf("nhiễu không ngẫu nhiên: %d giá trị khác nhau, có giá trị khác 0 = %t", len(jitters), nonZero)
		}
	})
}

// finalApprovalOutcomes là ba kết quả cuối của hồ sơ chờ duyệt, cùng mã
// gRPC và mô tả như Agent Management trả (enrollment_pending.go) và Agent
// Gateway chuyển nguyên (06.11, "Mã lỗi và hành vi của agent").
var finalApprovalOutcomes = []struct {
	reason enroll.EnrollErrorReason // Mã trong ErrorInfo.
	code   codes.Code               // Mã gRPC đi kèm.
	desc   string                   // Mô tả người cài đọc được.
}{
	{enroll.EnrollErrorReason_ENROLL_ERROR_REASON_APPROVAL_REJECTED, codes.PermissionDenied, "Administrator đã từ chối yêu cầu đăng ký"},
	{enroll.EnrollErrorReason_ENROLL_ERROR_REASON_APPROVAL_EXPIRED, codes.FailedPrecondition, "hồ sơ đăng ký hết hạn, hãy đăng ký mới"},
	{enroll.EnrollErrorReason_ENROLL_ERROR_REASON_APPROVAL_STALE, codes.FailedPrecondition, "Agent cần thay đã đổi, hãy đăng ký mới"},
}

// reasonName trả tên reason trên đường truyền (bỏ tiền tố enum), dạng
// rpcerr.Reason đọc ra, ví dụ "APPROVAL_STALE".
func reasonName(r enroll.EnrollErrorReason) string {
	return strings.TrimPrefix(r.String(), "ENROLL_ERROR_REASON_")
}

// TestEnrollStopsOnFinalApprovalOutcome (ticket 16 tiêu chí 5, ticket 17
// tiêu chí 3): đang hỏi APPROVAL_PENDING mà nhận APPROVAL_REJECTED,
// APPROVAL_EXPIRED hoặc APPROVAL_STALE thì Agent dừng ngay ở lượt đó: không
// đợi thêm, không hỏi lại, trả nguyên mã để lệnh gọi báo người cài.
func TestEnrollStopsOnFinalApprovalOutcome(t *testing.T) {
	for _, tc := range finalApprovalOutcomes {
		t.Run(reasonName(tc.reason), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				expires := time.Now().Add(24 * time.Hour)
				var calls int
				var finalAt time.Time // Giờ server trả kết quả cuối.
				stub := enrollRetryStub{call: func(*enroll.EnrollRequest) (*enroll.EnrollResponse, error) {
					calls++
					switch calls {
					case 1:
						return nil, approvalPending(t, 10*time.Second, expires)
					case 2:
						finalAt = time.Now()
						return nil, enrollcontract.Error(tc.code, tc.reason, tc.desc)
					default:
						t.Fatalf("Agent hỏi lần %d sau kết quả cuối %s", calls, reasonName(tc.reason))
						return nil, nil
					}
				}}
				_, err := enrollWithRetry(t.Context(), stub, &enroll.EnrollRequest{})
				if calls != 2 || rpcerr.Reason(err) != reasonName(tc.reason) || status.Code(err) != tc.code {
					t.Fatalf("%d lời gọi, lỗi %v; mong đợi dừng ở lời gọi 2 với %s", calls, err, reasonName(tc.reason))
				}
				if waited := time.Since(finalAt); waited != 0 {
					t.Fatalf("Agent còn đợi %s sau kết quả cuối", waited)
				}
			})
		})
	}
}

// TestCLIStopsOnFinalApprovalOutcome (ticket 16 tiêu chí 5, ticket 17
// tiêu chí 3) chạy lệnh enroll qua cổng giả trả kết quả cuối:
//   - mỗi lần chạy gọi Enroll đúng một lần rồi thoát với lỗi mang mô tả của
//     server và reason đọc được (người cài thấy "từ chối" hay "hãy đăng ký
//     mới"), không in agent_id, không lưu chứng chỉ;
//   - APPROVAL_STALE ở lần chạy đầu thì Agent tự đăng ký lại đúng một lần bằng
//     bản cài mới (LLD 9.7 Đ4); vẫn STALE thì dừng, và các lần chạy sau không
//     tự tạo thêm bản cài nào;
//   - ngoài lần đó, chạy lại vẫn gửi đúng install_id và khoá cũ: Agent không tự
//     tạo bản cài mới (tức hồ sơ thay thế) khi bị từ chối hay hết hạn;
//   - chỉ khi người cài xoá trạng thái (RemoveState, cài lại) thì lần sau
//     mới là đăng ký mới với install_id và khoá khác.
func TestCLIStopsOnFinalApprovalOutcome(t *testing.T) {
	for _, tc := range finalApprovalOutcomes {
		t.Run(reasonName(tc.reason), func(t *testing.T) {
			statePath := filepath.Join(t.TempDir(), "agent.db")
			g := newFakeGateway(t, func(_ *fakeGateway, _ int, _ *enroll.EnrollRequest) (*enroll.EnrollResponse, error) {
				return nil, enrollcontract.Error(tc.code, tc.reason, tc.desc)
			})
			setSimEnv(t, g, statePath)
			retried := 0 // Số lần Agent tự đăng ký lại, đều ở lần chạy đầu.
			if tc.reason == enroll.EnrollErrorReason_ENROLL_ERROR_REASON_APPROVAL_STALE {
				retried = 1
			}
			for run := 1; run <= 2; run++ {
				out, err := runSimEnroll(t)
				if err == nil || out != "" || rpcerr.Reason(err) != reasonName(tc.reason) || !strings.Contains(err.Error(), tc.desc) {
					t.Fatalf("lần chạy %d: in %q, lỗi %v; mong đợi dừng với %s và mô tả %q", run, out, err, reasonName(tc.reason), tc.desc)
				}
				if got := len(g.received()); got != run+retried {
					t.Fatalf("lần chạy %d: %d lời gọi Enroll, mong đợi %d", run, got, run+retried)
				}
				if stored, err := readStoredInstall(statePath); err != nil || stored.enrolled {
					t.Fatalf("lần chạy %d: định danh %+v, lỗi %v; không được lưu chứng chỉ", run, stored, err)
				}
			}
			first := g.received()[0]
			reqs := g.received()[retried:]
			key0, err0 := csrPublicKey(reqs[0].GetCsrDer())
			key1, err1 := csrPublicKey(reqs[1].GetCsrDer())
			if err0 != nil || err1 != nil || reqs[1].GetInstallId() != reqs[0].GetInstallId() || !bytes.Equal(key0, key1) {
				t.Fatalf("Agent tự đổi bản cài sau %s (%v, %v)", reasonName(tc.reason), err0, err1)
			}
			if firstKey, err := csrPublicKey(first.GetCsrDer()); retried > 0 && (err != nil || first.GetInstallId() == reqs[0].GetInstallId() ||
				bytes.Equal(firstKey, key0) || first.GetToken() != reqs[0].GetToken() || first.GetHost().GetMachineGuid() != reqs[0].GetHost().GetMachineGuid()) {
				t.Fatalf("đăng ký lại sau APPROVAL_STALE phải dùng install_id và khoá mới, cùng token và cùng Máy (%v)", err)
			}

			// Người cài làm theo hướng dẫn: gỡ (xoá trạng thái) rồi cài lại.
			if err := RemoveState(statePath); err != nil {
				t.Fatal(err)
			}
			if _, err := runSimEnroll(t); err == nil {
				t.Fatal("cổng giả luôn trả kết quả cuối, lần chạy sau cài lại phải lỗi")
			}
			reqs = g.received()[retried:]
			key2, err2 := csrPublicKey(reqs[2].GetCsrDer())
			if err2 != nil || reqs[2].GetInstallId() == reqs[0].GetInstallId() || bytes.Equal(key2, key0) {
				t.Fatalf("cài lại sau khi xoá trạng thái phải là đăng ký mới (%v)", err2)
			}
		})
	}
}

// Kiểm khi biên dịch: fakeGateway đúng là AgentEnrollmentServer.
var _ enroll.AgentEnrollmentServer = (*fakeGateway)(nil)
