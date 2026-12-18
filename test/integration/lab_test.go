package integration

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	"google.golang.org/grpc"

	enrollv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/postgres"
)

// sharedDB là database của Agent Management, dùng chung cho mọi test trong
// gói. Mỗi test tự tạo CA, token và agent riêng, nên dữ liệu không đụng nhau
// và test chạy song song được.
var sharedDB *sql.DB

// gatewayDB là database của Agent Gateway (mốc đã nhận), cùng instance
// PostgreSQL nhưng database riêng như trong lab (spec Phase 0, "Dữ liệu").
// Mốc khoá theo agent_id, mỗi test có agent riêng nên không đụng nhau.
var gatewayDB *sql.DB

// TestMain dựng một PostgreSQL 16 thật bằng testcontainers-go (cùng phiên bản
// với lab Compose), chạy migration của Agent Management và Agent Gateway,
// mỗi service một database, chạy test rồi dọn.
// Docker là điều kiện chạy; không có Docker thì gói test báo lỗi rõ ràng.
func TestMain(m *testing.M) {
	// Tiến trình con của TestAgentSimSurvivesKill: chạy agent giả lập thay
	// vì chạy test, và không dựng PostgreSQL.
	if os.Getenv(agentSimLoopEnv) != "" {
		os.Exit(runAgentSimLoop())
	}
	os.Exit(runWithPostgres(m))
}

// runWithPostgres tách khỏi TestMain để defer chạy trước os.Exit.
// Trả mã thoát của m.Run, hoặc 1 khi không dựng được PostgreSQL.
func runWithPostgres(m *testing.M) int {
	ctx := context.Background()
	pg, err := tcpostgres.Run(ctx, "postgres:16.16-alpine",
		tcpostgres.WithDatabase("edr_agent_management"),
		tcpostgres.WithUsername("agent_management"),
		tcpostgres.WithPassword("test-only-password"),
		// Chờ tới khi PostgreSQL thật sự nhận kết nối (image khởi động lại
		// một lần sau khi init, nên chỉ chờ cổng mở là chưa đủ).
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "dựng PostgreSQL cho test integration (cần Docker):", err)
		return 1
	}
	defer func() { _ = testcontainers.TerminateContainer(pg) }()

	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintln(os.Stderr, "lấy chuỗi kết nối PostgreSQL:", err)
		return 1
	}
	sharedDB, err = postgres.Open(ctx, dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = sharedDB.Close() }()
	if err := agentmanagement.Migrate(ctx, sharedDB); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	// Database thứ hai cho Gateway: goose giữ bảng phiên bản riêng trong mỗi
	// database, chung một database thì migration 00001 của hai service đụng nhau.
	if _, err := sharedDB.ExecContext(ctx, `CREATE DATABASE edr_agent_gateway`); err != nil {
		fmt.Fprintln(os.Stderr, "tạo database của Gateway:", err)
		return 1
	}
	gwDSN, err := url.Parse(dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	gwDSN.Path = "/edr_agent_gateway"
	gatewayDB, err = postgres.Open(ctx, gwDSN.String())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer func() { _ = gatewayDB.Close() }()
	if err := agentgateway.Migrate(ctx, gatewayDB); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return m.Run()
}

// lab là một bộ Agent Management và Agent Gateway chạy trong tiến trình test,
// với CA lab riêng.
type lab struct {
	// gatewayAddr: địa chỉ cổng agent của Gateway, dạng "127.0.0.1:port".
	gatewayAddr string
	// caPool: tập chứng chỉ CA lab, để kiểm chứng chỉ trả về và để agent
	// giả lập tin Gateway.
	caPool *x509.CertPool
	// caFile: tệp PEM của CA lab, cho agent giả lập chạy ở tiến trình khác
	// (EDR_AGENT_SIM_CA_FILE).
	caFile string
	// stopAgentManagement dừng gRPC của Agent Management, để thử Gateway
	// khi Agent Management không trả lời.
	stopAgentManagement func()
	// restartAgentManagement dựng lại Agent Management trên cùng địa chỉ sau
	// stopAgentManagement, như container được khởi động lại.
	restartAgentManagement func(t *testing.T)
	// stopGateway bắt đầu dừng cổng agent (http.Server.Shutdown), để thử
	// phiên đang mở nhận SERVER_SHUTDOWN. Trả khi cổng đã dừng hẳn.
	stopGateway func()
	// revocations: danh sách thu hồi của Gateway, để test đọc Ready (/readyz).
	revocations *agentgateway.RevocationList
	// agentManagement: kết nối gRPC nội bộ tới Agent Management, như Gateway
	// dùng, để test gọi thẳng hợp đồng nội bộ (ListRevokedCertificates).
	agentManagement *grpc.ClientConn
	// revocationPoll: chu kỳ Gateway hỏi danh sách thu hồi, cũng là độ trễ
	// tối đa từ lúc thu hồi tới lúc Gateway từ chối chứng chỉ.
	revocationPoll time.Duration
	// packageBytes: nội dung gói labPackage, để so với bản tải về.
	packageBytes []byte
	// packageFile: đường dẫn trên đĩa của gói labPackage, để test đổi gói
	// giữa hai lần tải.
	packageFile string
}

// labPackage là gói lab mà startLabWith đặt vào thư mục gói của Gateway.
var labPackage = packagecontract.Ref{Version: "1.0.0", File: "edr-agent-lab.bin"}

// writeLabPackages dựng thư mục gói cho Gateway của test:
//
//	<base>/secret.txt                     tệp NGOÀI thư mục gói, không được tải
//	<base>/packages/agent/1.0.0/edr-agent-lab.bin   64 KiB ngẫu nhiên
//	<base>/packages/agent/1.0.0/.hidden   tệp ẩn, không được tải
//
// Tham số:
//   - t: test đang chạy.
//
// Trả thư mục gói đã mở bằng os.Root (đóng khi test xong), nội dung gói và
// đường dẫn tệp gói trên đĩa.
func writeLabPackages(t *testing.T) (*os.Root, []byte, string) {
	t.Helper()
	base := t.TempDir()
	dir := filepath.Join(base, "packages", "agent", "1.0.0")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	// 64 KiB: đủ lớn để có đoạn giữa (Range 100-199) và phần tải tiếp.
	content := make([]byte, 64<<10)
	if _, err := rand.Read(content); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{
		filepath.Join(dir, "edr-agent-lab.bin"): content,
		filepath.Join(dir, ".hidden"):           []byte("tệp ẩn"),
		filepath.Join(base, "secret.txt"):       []byte("bí mật ngoài thư mục gói"),
	}
	// Thời điểm sửa cố định trong quá khứ: Last-Modified của gói khác hẳn
	// lúc test chạy, nên agent phải lưu đúng Last-Modified (không phải giờ
	// ghi tệp .part) thì If-Range mới khớp khi tải tiếp.
	modTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for p, b := range files {
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, modTime, modTime); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(filepath.Join(base, "packages"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root, content, filepath.Join(dir, "edr-agent-lab.bin")
}

// labOptions là tuỳ chọn của startLabWith; giá trị 0 lấy mặc định của lab.
type labOptions struct {
	// heartbeat: chu kỳ heartbeat của Gateway; mặc định 30 giây như cấu hình
	// mặc định. Test heartbeat đặt ngắn để không phải chờ lâu.
	heartbeat time.Duration
	// revocationPageSize: số dòng mỗi trang Gateway xin khi nạp danh sách
	// thu hồi; 0 = mặc định của server. Test đặt 1 để Gateway phải đi nhiều trang.
	revocationPageSize int32
	// revocationMaxStaleness: tuổi tối đa của danh sách thu hồi; mặc định 1
	// phút như cấu hình. Test danh sách quá hạn đặt ngắn.
	revocationMaxStaleness time.Duration
}

// startLab dựng lab với tuỳ chọn mặc định (xem startLabWith).
func startLab(t *testing.T) *lab {
	t.Helper()
	return startLabWith(t, labOptions{})
}

// startLabWith dựng CA lab, Agent Management (gRPC nội bộ) và Agent Gateway
// (cổng agent TLS) trên các cổng ngẫu nhiên của 127.0.0.1; t.Cleanup dừng
// tất cả.
//
// Tham số:
//   - t:    test đang chạy.
//   - opts: tuỳ chọn; xem labOptions.
func startLabWith(t *testing.T, opts labOptions) *lab {
	t.Helper()
	if opts.heartbeat == 0 {
		opts.heartbeat = 30 * time.Second
	}
	if opts.revocationMaxStaleness == 0 {
		opts.revocationMaxStaleness = time.Minute
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	// CA lab riêng của test, và chứng chỉ server của Gateway cho tên 127.0.0.1.
	caDir := t.TempDir()
	ca, err := agentmanagement.InitCA(caDir, time.Now())
	if err != nil {
		t.Fatalf("khởi tạo CA: %v", err)
	}
	certPEM, keyPEM, err := ca.IssueServerCert([]string{"localhost"}, []net.IP{net.ParseIP("127.0.0.1")}, 24*time.Hour)
	if err != nil {
		t.Fatalf("cấp chứng chỉ Gateway: %v", err)
	}
	serverCert, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(ca.CertPEM())

	// Agent Management: gRPC nội bộ trên cổng ngẫu nhiên.
	amListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	// serveAgentManagement chạy một server Agent Management trên listener l;
	// restartAgentManagement gọi lại nó trên cùng địa chỉ.
	serveAgentManagement := func(l net.Listener) *grpc.Server {
		srv := agentmanagement.NewGRPCServer(sharedDB, ca, agentmanagement.ServerOptions{
			AgentCertTTL: 10 * 365 * 24 * time.Hour,
			Log:          log,
		})
		go func() { _ = srv.Serve(l) }()
		return srv
	}
	// amMu giữ am: test có thể dừng và dựng lại Agent Management.
	var amMu sync.Mutex
	am := serveAgentManagement(amListener)
	stopAgentManagement := func() { amMu.Lock(); defer amMu.Unlock(); am.Stop() }
	t.Cleanup(stopAgentManagement)
	restartAgentManagement := func(t *testing.T) {
		t.Helper()
		l, err := net.Listen("tcp", amListener.Addr().String())
		if err != nil {
			t.Fatalf("mở lại cổng Agent Management: %v", err)
		}
		amMu.Lock()
		defer amMu.Unlock()
		am = serveAgentManagement(l)
	}

	// Gateway gọi Agent Management qua gRPC nội bộ, không mã hoá, như trong
	// lab, bằng đúng hàm Run của Gateway dùng (cùng cách nối lại).
	amConn, err := agentgateway.DialAgentManagement(amListener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = amConn.Close() })

	// Danh sách thu hồi: hỏi mỗi 200 ms để test thu hồi không phải chờ 10
	// giây như cấu hình mặc định. Chờ nạp lần đầu xong rồi mới trả lab, như
	// Gateway thật báo /readyz 503 tới lúc đó.
	const revocationPoll = revocationPollForTests
	revocations := agentgateway.NewRevocationList(amConn, agentgateway.RevocationOptions{
		PollInterval:   revocationPoll,
		ReloadInterval: 5 * time.Minute,
		PageSize:       opts.revocationPageSize,
		MaxStaleness:   opts.revocationMaxStaleness,
		CallTimeout:    5 * time.Second,
		Log:            log,
	})
	revocationsCtx, stopRevocations := context.WithCancel(context.Background())
	revocationsDone := make(chan struct{})
	go func() { defer close(revocationsDone); revocations.Run(revocationsCtx) }()
	t.Cleanup(func() { stopRevocations(); <-revocationsDone })
	for deadline := time.Now().Add(10 * time.Second); revocations.Ready(context.Background()) != nil; {
		if time.Now().After(deadline) {
			t.Fatal("Gateway không nạp được danh sách thu hồi")
		}
		time.Sleep(20 * time.Millisecond)
	}

	packages, packageBytes, packageFile := writeLabPackages(t)
	gw := agentgateway.NewServer(agentgateway.Options{
		ServerCertificate: serverCert,
		ClientCAs:         pool,
		AgentManagement:   amConn,
		EnrollTimeout:     5 * time.Second,
		// Database: database riêng của Gateway; mốc khoá theo agent_id nên
		// các test chạy song song không đụng nhau.
		Database: gatewayDB,
		// HeartbeatInterval: 30 giây như mặc định, hoặc ngắn cho test heartbeat.
		HeartbeatInterval: opts.heartbeat,
		// OpenSessionTimeout: như mặc định của cấu hình.
		OpenSessionTimeout: 5 * time.Second,
		// InstanceID: tên test, để log phân biệt các lab chạy song song.
		InstanceID: "test-" + t.Name(),
		// Packages: thư mục gói lab riêng của test (writeLabPackages).
		Packages: packages,
		// Revocations: danh sách thu hồi đã nạp ở trên.
		Revocations: revocations,
		Log:         log,
	})
	gwListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		if err := gw.ServeTLS(gwListener, "", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("cổng agent dừng bất thường: %v", err)
		}
	}()
	stopGateway := func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = gw.Shutdown(shutdownCtx)
	}
	t.Cleanup(stopGateway)

	return &lab{
		gatewayAddr:            gwListener.Addr().String(),
		caPool:                 pool,
		caFile:                 agentmanagement.CACertPath(caDir),
		stopAgentManagement:    stopAgentManagement,
		restartAgentManagement: restartAgentManagement,
		stopGateway:            stopGateway,
		revocationPoll:         revocationPoll,
		agentManagement:        amConn,
		revocations:            revocations,
		packageBytes:           packageBytes,
		packageFile:            packageFile,
	}
}

// createToken tạo token lab cho nhóm riêng của test, hạn 1 giờ.
// maxUses: số lượt đăng ký tối đa.
func (l *lab) createToken(t *testing.T, maxUses int) string {
	t.Helper()
	return l.createTokenWithTTL(t, maxUses, time.Hour)
}

// revocationPollForTests là chu kỳ Gateway của test hỏi danh sách thu hồi:
// 200 ms để test thu hồi không phải chờ 10 giây như cấu hình mặc định.
const revocationPollForTests = 200 * time.Millisecond

// revoke thu hồi chứng chỉ của agent bằng đúng hàm lệnh con "cert revoke"
// dùng, như Admin chạy lệnh.
//
// Tham số:
//   - t:       test đang chạy; lỗi làm test dừng.
//   - agentID: agent cần thu hồi chứng chỉ.
func (l *lab) revoke(t *testing.T, agentID string) {
	t.Helper()
	revoked, err := agentmanagement.RevokeCertificates(context.Background(), sharedDB,
		agentmanagement.RevokeSpec{AgentID: uuid.MustParse(agentID)})
	if err != nil || len(revoked) != 1 {
		t.Fatalf("thu hồi chứng chỉ của %s: %d chứng chỉ, lỗi %v", agentID, len(revoked), err)
	}
}

// createTokenWithTTL tạo token lab; ttl âm cho token đã quá hạn.
func (l *lab) createTokenWithTTL(t *testing.T, maxUses int, ttl time.Duration) string {
	t.Helper()
	token, err := agentmanagement.CreateToken(context.Background(), sharedDB, agentmanagement.TokenSpec{
		Group:     "test-" + t.Name(),
		MaxUses:   maxUses,
		TTL:       ttl,
		CreatedBy: "test",
	})
	if err != nil {
		t.Fatalf("tạo token: %v", err)
	}
	return token
}

// tokenUses đọc số lượt đã dùng của token trong database của Agent
// Management. Database lưu SHA-256 của 32 byte sau tiền tố "edrenr_" (06.11).
func (l *lab) tokenUses(t *testing.T, token string) int {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(token, "edrenr_"))
	if err != nil {
		t.Fatal(err)
	}
	hash := sha256.Sum256(raw)
	var used int
	if err := sharedDB.QueryRowContext(context.Background(),
		`SELECT used_count FROM enrollment_token WHERE token_hash = $1`, hash[:]).Scan(&used); err != nil {
		t.Fatalf("đọc used_count: %v", err)
	}
	return used
}

// storedAgent là những gì Agent Management lưu về một agent sau Enroll:
// dòng agent, nhóm của nó và chứng chỉ đã cấp.
type storedAgent struct {
	installID      string    // agent.install_id
	lifecycle      string    // agent.lifecycle
	groupName      string    // agent_group.name của agent.group_id
	enrollResponse []byte    // agent.enroll_response (protobuf)
	serialHex      string    // agent_certificate.serial_hex
	revoked        bool      // agent_certificate.revoked_at IS NOT NULL
	notBefore      time.Time // agent_certificate.not_before
	notAfter       time.Time // agent_certificate.not_after
}

// storedAgent đọc agent agentID cùng chứng chỉ của nó trong database của
// Agent Management (spec Phase 0: test kiểm "dữ liệu đã lưu trong PostgreSQL").
func (l *lab) storedAgent(t *testing.T, agentID string) storedAgent {
	t.Helper()
	var a storedAgent
	err := sharedDB.QueryRowContext(context.Background(), `
		SELECT a.install_id::text, a.lifecycle::text, g.name, a.enroll_response,
		       c.serial_hex, c.revoked_at IS NOT NULL, c.not_before, c.not_after
		FROM agent a
		JOIN agent_group g USING (group_id)
		JOIN agent_certificate c USING (agent_id)
		WHERE a.agent_id = $1`, agentID).
		Scan(&a.installID, &a.lifecycle, &a.groupName, &a.enrollResponse, &a.serialHex, &a.revoked, &a.notBefore, &a.notAfter)
	if err != nil {
		t.Fatalf("đọc agent %s đã lưu: %v", agentID, err)
	}
	return a
}

// simConfig là cấu hình agent giả lập trỏ vào cổng agent của lab.
// token: token đăng ký; rỗng khi test không cần Enroll.
func (l *lab) simConfig(token string) agentsim.Config {
	return agentsim.Config{
		GatewayAddr: l.gatewayAddr,
		ServerName:  gatewayServerName,
		RootCAs:     l.caPool,
		Token:       token,
		Hostname:    "KT-05",
	}
}

// gatewayServerName: tên trong chứng chỉ Gateway của lab, agent giả lập kiểm
// khi bắt tay (simConfig, simEnv).
const gatewayServerName = "localhost"

// simEnv là cấu hình của simConfig ở dạng biến môi trường EDR_AGENT_SIM_*,
// cho agent giả lập chạy ở tiến trình khác như binary edr-agent-sim thật.
// Token đặt rỗng: tiến trình con chỉ chạy được bằng định danh đã lưu trong
// path, kể cả khi máy dev có sẵn EDR_AGENT_SIM_ENROLL_TOKEN.
//
// Tham số:
//   - path: tệp trạng thái (EDR_AGENT_SIM_STATE_FILE).
//
// Trả danh sách "TÊN=giá trị", nối sau os.Environ() để ghi đè.
func (l *lab) simEnv(path string) []string {
	return []string{
		"EDR_AGENT_SIM_GATEWAY_ADDR=" + l.gatewayAddr,
		"EDR_AGENT_SIM_SERVER_NAME=" + gatewayServerName,
		"EDR_AGENT_SIM_CA_FILE=" + l.caFile,
		"EDR_AGENT_SIM_STATE_FILE=" + path,
		"EDR_AGENT_SIM_ENROLL_TOKEN=",
		fmt.Sprintf("EDR_AGENT_SIM_SEED=%d", kt05Seed),
	}
}

// enrollRaw gửi một EnrollRequest tự dựng qua kết nối không chứng chỉ, để
// test được các yêu cầu sai mà agent giả lập không bao giờ tự tạo.
func (l *lab) enrollRaw(t *testing.T, req *enrollv1.EnrollRequest) (*enrollv1.EnrollResponse, error) {
	t.Helper()
	conn, err := agentsim.DialWithoutCertificate(l.simConfig(""))
	if err != nil {
		t.Fatalf("mở kết nối: %v", err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return enrollv1.NewAgentEnrollmentClient(conn).Enroll(ctx, req)
}

// telemetryCursor đọc mốc telemetry Gateway đã lưu cho agentID (spec Phase
// 0: test kiểm "dữ liệu đã lưu trong PostgreSQL").
//
// Trả (mốc, true); (0, false) khi Gateway chưa có dòng mốc của agent.
func telemetryCursor(t *testing.T, agentID string) (int64, bool) {
	t.Helper()
	var acked int64
	err := gatewayDB.QueryRowContext(context.Background(),
		`SELECT acked_seq FROM agent_receive_cursor WHERE agent_id = $1 AND stream = $2`,
		agentID, int32(uplinkv1.Stream_STREAM_TELEMETRY)).Scan(&acked)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false
	}
	if err != nil {
		t.Fatalf("đọc mốc của %s: %v", agentID, err)
	}
	return acked, true
}
