package agentgateway

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"log/slog"
	"math/big"
	"net"
	"net/url"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentpresencecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Khung thử cổng agent trong một tiến trình: Agent giả nói gRPC qua mTLS với
// NewServer thật, NewServer gọi một Agent Management giả cũng qua gRPC. Hai
// kết nối chạy trên bufconn nên cả khung nằm được trong synctest: đồng hồ là
// giả, bài 180 giây xong ngay và thứ tự sự kiện lặp lại được.

// harnessHeartbeat là chu kỳ heartbeat của Gateway thử, bằng mặc định 60
// giây; phiên im lặng bị đóng sau ba chu kỳ, tức 180 giây.
const harnessHeartbeat = time.Minute

// harnessCallTimeout là hạn mỗi lời gọi Agent Management của Gateway thử,
// bằng mặc định của EDR_AGENT_GATEWAY_OPEN_SESSION_TIMEOUT.
const harnessCallTimeout = 5 * time.Second

// fakeManagement là Agent Management giả. Nó trả đúng khuôn hợp đồng: phiên
// luôn hiện hành, giữ chỗ luôn được, không lưu gì. Test đổi các trường dưới
// trước khi mở phiên, hoặc qua set khi phiên đang chạy.
type fakeManagement struct {
	am.UnimplementedAgentManagementServiceServer
	am.UnimplementedAgentCommandServiceServer
	am.UnimplementedAgentPolicyServiceServer
	am.UnimplementedAgentUpgradeServiceServer
	am.UnimplementedAgentContentServiceServer

	mu sync.Mutex
	// openWaiting, checkWaiting: commands_waiting của OpenSession và CheckSessions.
	openWaiting, checkWaiting bool
	// openFail: lỗi trả cho mọi OpenSession; nil thì mở được.
	openFail error
	// secret: bí mật mã gỡ chào ở lúc mở phiên; rỗng thì không chào.
	secret []byte
	// getSecret trả lời GetUninstallSecret thay cho secret; nil thì theo secret.
	getSecret func(context.Context) (*am.GetUninstallSecretResponse, error)
	// checkSecret: uninstall_secret_waiting của CheckSessions.
	checkSecret bool
	// secretReportFail: lỗi trả cho mọi ReportUninstallSecret; nil thì nhận hết.
	secretReportFail error
	// revoked: danh sách thu hồi trả cho ListRevokedCertificates, đủ trong một trang.
	revoked []*am.RevokedCertificate
	// reserveFail: lỗi trả cho mọi ReserveUplink; nil thì giữ chỗ luôn được.
	reserveFail error
	// fetch trả lời FetchCommands; nil thì trả danh sách rỗng.
	fetch func(context.Context) (*am.FetchCommandsResponse, error)
	// openPolicy, checkPolicy: policy_waiting của OpenSession và CheckSessions.
	openPolicy, checkPolicy bool
	// fetchPolicy trả lời FetchPolicy; nil thì không mục nào lệch.
	fetchPolicy func(context.Context) (*am.FetchPolicyResponse, error)
	// reportFail: lỗi trả cho mọi ReportPolicy; nil thì nhận hết.
	reportFail error
	// reportWaiting: báo cáo policy vừa làm một lệnh gửi được (commands_waiting).
	reportWaiting bool
	// noUpgrades: đóng vai Agent Management bản cũ, không biết gì về nâng cấp.
	noUpgrades bool
	// answerUpgrade trả lời ReportUpgrade; nil thì luôn cho phép.
	answerUpgrade func(context.Context) (*am.ReportUpgradeResponse, error)
	// noContent: đóng vai Agent Management bản cũ, không biết gì về phát hành bộ nhận diện.
	noContent bool
	// answerLoad trả lời RequestContentLoad; nil thì luôn cho phép.
	answerLoad func(context.Context) (*am.RequestContentLoadResponse, error)

	opens   []*am.OpenSessionRequest   // Mọi yêu cầu mở phiên, theo thứ tự.
	checks  int                        // Số lần gọi CheckSessions.
	fetches []*am.FetchCommandsRequest // Mọi lần hỏi lệnh, theo thứ tự.
	commits int                        // Số lần xác nhận lô.
	asks    []*am.FetchPolicyRequest   // Mọi lần hỏi policy, theo thứ tự.
	reports []*am.ReportPolicyRequest  // Mọi báo cáo policy Gateway đã chuyển, theo thứ tự.
	// upgrades: mọi báo cáo nâng cấp Gateway đã chuyển, theo thứ tự.
	upgrades []*am.ReportUpgradeRequest
	// loads: mọi lời xin nạp bộ nhận diện Gateway đã chuyển, theo thứ tự.
	loads []*am.RequestContentLoadRequest

	secretAsks    []*am.GetUninstallSecretRequest    // Mọi lần hỏi bí mật mã gỡ, theo thứ tự.
	secretReports []*am.ReportUninstallSecretRequest // Mọi báo cáo về bí mật Gateway đã chuyển, theo thứ tự.
}

// set đổi trạng thái của bản giả dưới khoá, khi phiên đang chạy.
func (f *fakeManagement) set(change func(*fakeManagement)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

// calls trả số lần đã gọi CheckSessions và FetchCommands.
func (f *fakeManagement) calls() (checks, fetches int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.checks, len(f.fetches)
}

// policyCalls trả số lần hỏi policy và các báo cáo policy đã nhận.
func (f *fakeManagement) policyCalls() (asks int, reports []*am.ReportPolicyRequest) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.asks), append([]*am.ReportPolicyRequest(nil), f.reports...)
}

// secretCalls trả số lần hỏi bí mật và các báo cáo về bí mật đã nhận.
func (f *fakeManagement) secretCalls() (asks int, reports []*am.ReportUninstallSecretRequest) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.secretAsks), append([]*am.ReportUninstallSecretRequest(nil), f.secretReports...)
}

// OpenSession nhận mọi phiên, trả ID mới và đủ năm mốc bằng 0, hoặc trả openFail.
func (f *fakeManagement) OpenSession(_ context.Context, req *am.OpenSessionRequest) (*am.OpenSessionResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.opens = append(f.opens, req)
	if f.openFail != nil {
		return nil, f.openFail
	}
	resp := &am.OpenSessionResponse{SessionId: uuid.NewString(), CommandsWaiting: f.openWaiting, PolicyWaiting: f.openPolicy,
		AcceptsUpgradeReport: !f.noUpgrades, AcceptsContentLoad: !f.noContent}
	for _, stream := range uplinkcontract.ReceiveStreams {
		resp.Received = append(resp.Received, &uplink.Cursor{Stream: stream})
	}
	return resp, nil
}

// CheckSessions báo mọi cặp đều hiện hành, kèm ba cờ checkWaiting, checkPolicy và checkSecret.
func (f *fakeManagement) CheckSessions(_ context.Context, req *am.CheckSessionsRequest) (*am.CheckSessionsResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.checks++
	resp := &am.CheckSessionsResponse{}
	for _, ref := range req.GetSessions() {
		resp.Checks = append(resp.Checks, &am.SessionCheck{
			Session: ref, Standing: am.SessionStanding_SESSION_STANDING_CURRENT,
			CommandsWaiting: f.checkWaiting, PolicyWaiting: f.checkPolicy, UninstallSecretWaiting: f.checkSecret,
		})
	}
	return resp, nil
}

// GetUninstallSecret ghi lại yêu cầu rồi trả lời theo f.getSecret, hoặc chào secret ở phiên bản 1 khi test đặt nó.
func (f *fakeManagement) GetUninstallSecret(ctx context.Context, req *am.GetUninstallSecretRequest) (*am.GetUninstallSecretResponse, error) {
	f.mu.Lock()
	f.secretAsks = append(f.secretAsks, req)
	answer, secret := f.getSecret, f.secret
	f.mu.Unlock()
	if answer != nil {
		return answer(ctx)
	}
	if len(secret) == 0 {
		return nil, status.Error(codes.Unavailable, "bản giả không có bí mật")
	}
	return &am.GetUninstallSecretResponse{
		Session: &uplink.UninstallSecretSession{State: uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING, SecretVersion: 1},
		Secret:  secret,
	}, nil
}

// ReportUninstallSecret ghi lại báo cáo rồi nhận nó, hoặc trả secretReportFail.
func (f *fakeManagement) ReportUninstallSecret(_ context.Context, req *am.ReportUninstallSecretRequest) (*am.ReportUninstallSecretResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.secretReports = append(f.secretReports, req)
	return &am.ReportUninstallSecretResponse{}, f.secretReportFail
}

// ListRevokedCertificates trả các dòng có thứ tự sau mốc Gateway đã có, như Agent Management.
func (f *fakeManagement) ListRevokedCertificates(_ context.Context, req *am.ListRevokedCertificatesRequest) (*am.ListRevokedCertificatesResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	resp := &am.ListRevokedCertificatesResponse{LastSeq: req.GetAfterSeq()}
	for _, cert := range f.revoked {
		if cert.GetRevocationSeq() > req.GetAfterSeq() {
			resp.Certificates = append(resp.Certificates, cert)
			resp.LastSeq = cert.GetRevocationSeq()
		}
	}
	return resp, nil
}

// harnessReceivedAt là giờ giữ chỗ bản giả trả cho mọi khoảng.
const harnessReceivedAt = 1_700_000_000_000

// ReserveUplink giữ chỗ cả lô thành một khoảng, hoặc trả reserveFail.
func (f *fakeManagement) ReserveUplink(_ context.Context, req *am.ReserveUplinkRequest) (*am.ReserveUplinkResponse, error) {
	f.mu.Lock()
	fail := f.reserveFail
	f.mu.Unlock()
	if fail != nil {
		return nil, fail
	}
	last := req.GetFirstSeq() + int64(len(req.GetFingerprints())) - 1
	return &am.ReserveUplinkResponse{Result: &am.ReserveUplinkResponse_Reservation{Reservation: &am.UplinkReservation{
		Runs: []*am.UplinkRun{{FirstSeq: req.GetFirstSeq(), LastSeq: last, ReceivedAtUnixMs: harnessReceivedAt}},
	}}}, nil
}

// CommitUplink dời mốc tới số cuối của phần đã ghi.
func (f *fakeManagement) CommitUplink(_ context.Context, req *am.CommitUplinkRequest) (*am.CommitUplinkResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commits++
	return &am.CommitUplinkResponse{Received: &uplink.Cursor{
		Stream: req.GetStream(), AckedSeq: req.GetFirstSeq() + int64(len(req.GetFingerprints())) - 1,
	}}, nil
}

// FetchCommands ghi lại yêu cầu rồi trả lời theo f.fetch.
func (f *fakeManagement) FetchCommands(ctx context.Context, req *am.FetchCommandsRequest) (*am.FetchCommandsResponse, error) {
	f.mu.Lock()
	f.fetches = append(f.fetches, req)
	fetch := f.fetch
	f.mu.Unlock()
	if fetch == nil {
		return &am.FetchCommandsResponse{}, nil
	}
	return fetch(ctx)
}

// FetchPolicy ghi lại yêu cầu rồi trả lời theo f.fetchPolicy.
func (f *fakeManagement) FetchPolicy(ctx context.Context, req *am.FetchPolicyRequest) (*am.FetchPolicyResponse, error) {
	f.mu.Lock()
	f.asks = append(f.asks, req)
	fetch := f.fetchPolicy
	f.mu.Unlock()
	if fetch == nil {
		return &am.FetchPolicyResponse{}, nil
	}
	return fetch(ctx)
}

// ReportPolicy ghi lại báo cáo rồi nhận nó, hoặc trả reportFail.
func (f *fakeManagement) ReportPolicy(_ context.Context, req *am.ReportPolicyRequest) (*am.ReportPolicyResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reports = append(f.reports, req)
	return &am.ReportPolicyResponse{CommandsWaiting: f.reportWaiting}, f.reportFail
}

// ReportUpgrade ghi lại báo cáo rồi trả lời theo f.answerUpgrade; bản cũ (noUpgrades) thì như không có RPC này.
func (f *fakeManagement) ReportUpgrade(ctx context.Context, req *am.ReportUpgradeRequest) (*am.ReportUpgradeResponse, error) {
	f.mu.Lock()
	f.upgrades = append(f.upgrades, req)
	answer, missing := f.answerUpgrade, f.noUpgrades
	f.mu.Unlock()
	switch {
	case missing:
		return nil, status.Error(codes.Unimplemented, "bản giả không có ReportUpgrade")
	case answer != nil:
		return answer(ctx)
	}
	return &am.ReportUpgradeResponse{Proceed: true}, nil
}

// upgradeCalls trả các báo cáo nâng cấp đã nhận.
func (f *fakeManagement) upgradeCalls() []*am.ReportUpgradeRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*am.ReportUpgradeRequest(nil), f.upgrades...)
}

// RequestContentLoad ghi lại lời xin rồi trả lời theo f.answerLoad; bản cũ (noContent) thì như không có RPC này.
func (f *fakeManagement) RequestContentLoad(ctx context.Context, req *am.RequestContentLoadRequest) (*am.RequestContentLoadResponse, error) {
	f.mu.Lock()
	f.loads = append(f.loads, req)
	answer, missing := f.answerLoad, f.noContent
	f.mu.Unlock()
	switch {
	case missing:
		return nil, status.Error(codes.Unimplemented, "bản giả không có RequestContentLoad")
	case answer != nil:
		return answer(ctx)
	}
	return &am.RequestContentLoadResponse{Proceed: true}, nil
}

// loadCalls trả các lời xin nạp đã nhận.
func (f *fakeManagement) loadCalls() []*am.RequestContentLoadRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]*am.RequestContentLoadRequest(nil), f.loads...)
}

// discardWriter nhận mọi lô sự kiện; các bài ở đây không nhìn luồng sự kiện.
type discardWriter struct{}

func (discardWriter) WriteRawBatches(context.Context, []*rawv1.RawUplinkBatch) error { return nil }

// fakeNotices là nguồn agent.downlink giả cho SessionChecks.Run.
type fakeNotices struct{ records chan *kgo.Record }

// PollRecords chờ một bản ghi như client Kafka; ctx huỷ thì trả rỗng.
func (f *fakeNotices) PollRecords(ctx context.Context, _ int) kgo.Fetches {
	select {
	case record := <-f.records:
		return kgo.Fetches{{Topics: []kgo.FetchTopic{{
			Topic: agentpresencecontract.DownlinkTopic, Partitions: []kgo.FetchPartition{{Records: []*kgo.Record{record}}},
		}}}}
	case <-ctx.Done():
		return nil
	}
}

// send phát một thông báo loại kind cho agentID, như Agent Management.
func (f *fakeNotices) send(t *testing.T, agentID string, kind am.AgentDownlinkKind) {
	t.Helper()
	value, err := proto.Marshal(&am.AgentDownlink{AgentId: agentID, Kind: kind})
	require.NoError(t, err)
	f.records <- &kgo.Record{Key: []byte(agentID), Value: value}
}

// harness là một Gateway thật nối với Agent Management giả.
type harness struct {
	management *fakeManagement
	notices    *fakeNotices
	// revocations: danh sách thu hồi của Gateway thử. Không chạy Run; bài về thu hồi gọi refresh lúc nó cần.
	revocations *RevocationList
	metrics     *prometheus.Registry
	listener    *bufconn.Listener // Cổng agent trong bộ nhớ.
	ca          *x509.Certificate // CA ký chứng chỉ của Gateway và Agent.
	caKey       *ecdsa.PrivateKey
}

// startHarness dựng Gateway và Agent Management giả trong synctest đang chạy.
//
// Tham số:
//   - t:          test đang chạy, phải nằm trong synctest.Test.
//   - management: bản giả đã đặt trạng thái ban đầu.
//   - change:     sửa Options trước khi dựng; nil thì giữ nguyên.
//
// Dừng mọi goroutine khi test xong; synctest báo lỗi nếu còn sót.
func startHarness(t *testing.T, management *fakeManagement, change func(*Options)) *harness {
	t.Helper()
	log := slog.New(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelDebug}))
	h := &harness{
		management: management, notices: &fakeNotices{records: make(chan *kgo.Record)},
		metrics: prometheus.NewRegistry(), listener: bufconn.Listen(1 << 20),
	}
	h.ca, h.caKey = newHarnessCA(t)

	internal := bufconn.Listen(1 << 20)
	rpc := grpc.NewServer()
	am.RegisterAgentManagementServiceServer(rpc, management)
	am.RegisterAgentCommandServiceServer(rpc, management)
	am.RegisterAgentPolicyServiceServer(rpc, management)
	am.RegisterAgentUpgradeServiceServer(rpc, management)
	am.RegisterAgentContentServiceServer(rpc, management)
	go func() { _ = rpc.Serve(internal) }()
	conn, err := grpc.NewClient("passthrough:///agent-management",
		grpc.WithTransportCredentials(insecure.NewCredentials()), // Chỉ trong bộ nhớ của test.
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return internal.DialContext(ctx) }))
	require.NoError(t, err)

	const instanceID = "gateway-test"
	opts := Options{
		ServerCertificate:      h.issue(t, "gateway", nil),
		ClientCAs:              h.pool(),
		AgentManagement:        conn,
		HeartbeatInterval:      harnessHeartbeat,
		AgentManagementTimeout: harnessCallTimeout,
		InstanceID:             instanceID,
		SessionChecks:          NewSessionChecks(conn, instanceID, harnessCallTimeout, log),
		Revocations:            NewRevocationList(conn, RevocationOptions{CallTimeout: harnessCallTimeout, Log: log}), // Không chạy Run: danh sách chưa nạp thì phiên vẫn mở được.
		RawWriter:              discardWriter{},
		BusWriteTimeout:        5 * time.Second,
		MaxConcurrentBatches:   64,
		MaxDownloads:           32, // Mặc định của cấu hình.
		Metrics:                h.metrics,
		Log:                    log,
	}
	if change != nil {
		change(&opts)
	}
	h.revocations = opts.Revocations
	server := NewServer(opts)
	served := make(chan struct{})
	go func() { defer close(served); _ = server.ServeTLS(h.listener, "", "") }()
	ctx, stopChecks := context.WithCancel(t.Context())
	checked := make(chan struct{})
	go func() {
		defer close(checked)
		opts.SessionChecks.Run(ctx, h.notices, agentpresencecontract.Interval, opts.Revocations)
	}()
	t.Cleanup(func() {
		stopChecks()
		<-checked
		_ = server.Close()
		<-served
		_ = conn.Close()
		rpc.Stop()
		synctest.Wait() // Để goroutine của HTTP/2 kết thúc trước khi bubble đóng.
	})
	return h
}

// newHarnessCA tạo CA dùng một lần, hạn theo đồng hồ giả của bubble.
func newHarnessCA(t *testing.T) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "CA thử"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, // Được ký chứng chỉ khác.
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	require.NoError(t, err)
	ca, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	return ca, key
}

// issue cấp chứng chỉ cho name; uri khác nil thì là chứng chỉ Agent.
func (h *harness) issue(t *testing.T, name string, uri *url.URL) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	serial, err := rand.Int(rand.Reader, big.NewInt(1<<62))
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	if uri != nil {
		template.URIs = []*url.URL{uri}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, h.ca, key.Public(), h.caKey)
	require.NoError(t, err)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// pool trả tập CA để hai đầu kiểm chứng chỉ của nhau.
func (h *harness) pool() *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AddCert(h.ca)
	return pool
}

// agentConn là một Agent giả đã mở phiên. Một goroutine đọc mọi frame vào
// frames; stream đóng thì err giữ lỗi và closed đóng.
type agentConn struct {
	id     string          // agent_id trong chứng chỉ.
	cert   tls.Certificate // Chứng chỉ của phiên, để mở phiên khác bằng đúng nó.
	stream uplink.AgentSession_ConnectClient
	mu     sync.Mutex
	got    []*uplink.GatewayFrame // Mọi frame Gateway đã gửi, theo thứ tự.
	err    error                  // Lỗi kết thúc stream; nil khi còn mở.
	closed chan struct{}
}

// connect mở một phiên với hello bằng chứng chỉ vừa cấp; tự điền queue_epoch, và
// install_id khi thiếu.
//
// Tham số:
//   - t:       test đang chạy.
//   - agentID: ID ghi vào chứng chỉ; rỗng thì sinh mới.
//   - hello:   khai báo của Agent.
func (h *harness) connect(t *testing.T, agentID string, hello *uplink.Hello) *agentConn {
	t.Helper()
	if agentID == "" {
		agentID = uuid.NewString()
	}
	uri, err := url.Parse(enrollcontract.AgentURIPrefix + agentID)
	require.NoError(t, err)
	return h.connectWith(t, agentID, h.issue(t, "agent", uri), hello)
}

// connectWith như connect nhưng dùng đúng chứng chỉ cert, để một Agent nối lại bằng chứng chỉ cũ.
func (h *harness) connectWith(t *testing.T, agentID string, cert tls.Certificate, hello *uplink.Hello) *agentConn {
	t.Helper()
	if hello.InstallId == "" {
		hello.InstallId = uuid.NewString()
	}
	hello.QueueEpoch = make([]byte, uplinkcontract.QueueEpochBytes)
	conn, err := grpc.NewClient("passthrough:///gateway",
		grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
			RootCAs: h.pool(), ServerName: "gateway", MinVersion: tls.VersionTLS13,
			Certificates: []tls.Certificate{cert}, // Danh tính của phiên.
		})),
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return h.listener.DialContext(ctx) }))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	stream, err := uplink.NewAgentSessionClient(conn).Connect(t.Context())
	require.NoError(t, err)
	a := &agentConn{id: agentID, cert: cert, stream: stream, closed: make(chan struct{})}
	go func() {
		defer close(a.closed)
		for {
			frame, err := stream.Recv()
			a.mu.Lock()
			if err != nil {
				a.err = err
				a.mu.Unlock()
				return
			}
			a.got = append(a.got, frame)
			a.mu.Unlock()
		}
	}()
	a.send(t, &uplink.AgentFrame{Body: &uplink.AgentFrame_Hello{Hello: hello}})
	return a
}

// send gửi một frame rồi chờ Gateway xử lý xong.
func (a *agentConn) send(t *testing.T, frame *uplink.AgentFrame) {
	t.Helper()
	require.NoError(t, a.stream.Send(frame))
	synctest.Wait()
}

// heartbeat gửi một heartbeat.
func (a *agentConn) heartbeat(t *testing.T) {
	t.Helper()
	a.send(t, &uplink.AgentFrame{Body: &uplink.AgentFrame_Heartbeat{Heartbeat: &uplink.Heartbeat{}}})
}

// frames trả bản sao các frame đã nhận, sau khi mọi goroutine đứng yên.
func (a *agentConn) frames() []*uplink.GatewayFrame {
	synctest.Wait()
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]*uplink.GatewayFrame(nil), a.got...)
}

// commandIDs trả mã các lệnh đã nhận, theo thứ tự tới.
func (a *agentConn) commandIDs() []string {
	var ids []string
	for _, frame := range a.frames() {
		if command := frame.GetCommand(); command != nil {
			ids = append(ids, command.GetCommandId())
		}
	}
	return ids
}

// open báo stream còn mở.
func (a *agentConn) open() bool {
	synctest.Wait()
	select {
	case <-a.closed:
		return false
	default:
		return true
	}
}

// closing trả SessionClosed Agent đã nhận; nil khi phiên chưa bị đóng bằng frame.
func (a *agentConn) closing() *uplink.SessionClosed {
	for _, frame := range a.frames() {
		if closed := frame.GetSessionClosed(); closed != nil {
			return closed
		}
	}
	return nil
}
