package updateservice_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
)

// noRevocations đóng vai Agent Management trong bài này: mọi lời gọi thành công với câu trả
// lời rỗng, tức danh sách thu hồi trống. Cổng tải gói chỉ cần đúng danh sách đó.
type noRevocations struct{}

// Invoke để nguyên thông điệp trả lời rỗng.
func (noRevocations) Invoke(context.Context, string, any, any, ...grpc.CallOption) error { return nil }

// NewStream không được dùng: tải gói không mở phiên.
func (noRevocations) NewStream(context.Context, *grpc.StreamDesc, string, ...grpc.CallOption) (grpc.ClientStream, error) {
	return nil, errors.New("bài thử không mở phiên")
}

// downloader là một Agent đã đăng ký, tải gói từ một Agent Gateway thật đang đọc kho của lab.
type downloader struct {
	cfg  agentsim.Config   // Địa chỉ và CA của Gateway.
	id   agentsim.Identity // Chứng chỉ Agent.
	keys packagecontract.TrustedKeys
	dir  string // Mỗi phiên bản tải về một thư mục con.
}

// startDownloader chạy Agent Gateway trên một cổng TLS thật, chỉ đọc thư mục kho mà Update
// Service của lab đang ghi: hai dịch vụ chỉ gặp nhau ở ổ đĩa, đúng như hai container chung
// volume package-store. Agent tin các khoá đang có trong thư mục khoá của lab.
func (l *lab) startDownloader(t *testing.T) downloader {
	t.Helper()
	ca, caKey := issue(t, nil, nil, x509.Certificate{IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign})
	server, serverKey := issue(t, ca, caKey, x509.Certificate{DNSNames: []string{"localhost"}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}})
	uri, err := url.Parse(enrollcontract.AgentURIPrefix + uuid.NewString()) // Gateway lấy agent_id từ URI này.
	require.NoError(t, err)
	agent, agentKey := issue(t, ca, caKey, x509.Certificate{URIs: []*url.URL{uri}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}})
	pool := x509.NewCertPool()
	pool.AddCert(ca)

	revocations := agentgateway.NewRevocationList(noRevocations{}, agentgateway.RevocationOptions{
		PollInterval: time.Second, ReloadInterval: time.Hour, MaxStaleness: time.Hour, CallTimeout: time.Second, Log: logger(t),
	})
	go revocations.Run(t.Context()) // Dừng khi test xong.
	require.Eventually(t, func() bool { return revocations.Ready(t.Context()) == nil }, waitLimit, 5*time.Millisecond)
	root, err := os.OpenRoot(l.storeDir)
	require.NoError(t, err)
	t.Cleanup(func() { _ = root.Close() })
	gateway := agentgateway.NewServer(agentgateway.Options{
		ServerCertificate: tls.Certificate{Certificate: [][]byte{server.Raw}, PrivateKey: serverKey},
		ClientCAs:         pool,                                    // Tin chứng chỉ Agent vừa cấp.
		AgentManagement:   noRevocations{},                         // Không RPC nào khác được gọi.
		Revocations:       revocations,                             // Đã nạp, rỗng.
		Packages:          root,                                    // Kho mà Update Service đang ghi.
		RawWriter:         struct{ agentgateway.RawBatchWriter }{}, // Bắt buộc có; không lô nào được gửi.
		HeartbeatInterval: time.Minute, BusWriteTimeout: time.Second, MaxConcurrentBatches: 1, MaxDownloads: 32,
		Log: logger(t),
	})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	stopped := make(chan error, 1)
	go func() { stopped <- gateway.ServeTLS(listener, "", "") }()
	t.Cleanup(func() {
		_ = gateway.Close()
		require.ErrorIs(t, <-stopped, http.ErrServerClosed)
	})

	keys, err := packagecontract.LoadTrustedKeys(l.keysDir)
	require.NoError(t, err)
	return downloader{
		cfg: agentsim.Config{GatewayAddr: listener.Addr().String(), ServerName: "localhost", RootCAs: pool, Log: logger(t)},
		id:  agentsim.Identity{CertificateDER: agent.Raw, PrivateKey: agentKey}, keys: keys, dir: t.TempDir(),
	}
}

// issue cấp một chứng chỉ P-256 hạn một giờ theo mẫu template, ký bằng parent và parentKey;
// parent nil thì tự ký. Trả chứng chỉ và khoá riêng của nó.
func issue(t *testing.T, parent *x509.Certificate, parentKey *ecdsa.PrivateKey, template x509.Certificate) (*x509.Certificate, *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template.SerialNumber = big.NewInt(time.Now().UnixNano()) // Khác nhau giữa các chứng chỉ của một CA.
	template.Subject = pkix.Name{CommonName: "test " + template.SerialNumber.String()}
	template.NotBefore, template.NotAfter = time.Now().Add(-time.Minute), time.Now().Add(time.Hour)
	if parent == nil {
		parent, parentKey = &template, key
	}
	der, err := x509.CreateCertificate(rand.Reader, &template, parent, &key.PublicKey, parentKey)
	require.NoError(t, err)
	certificate, err := x509.ParseCertificate(der)
	require.NoError(t, err)
	return certificate, key
}

// fetch tải gói Agent phiên bản version theo hợp đồng ở 06.20 mục 4.3 và trả thư mục đích.
func (d downloader) fetch(t *testing.T, version string) (string, error) {
	t.Helper()
	dir := filepath.Join(d.dir, version)
	_, err := agentsim.FetchPackage(t.Context(), d.cfg, d.id, agentsim.PackageRequest{
		Kind: packagecontract.KindAgent, Version: parseVersion(t, version), Keys: d.keys, Dir: dir,
	})
	return dir, err
}

// TestAgentDownloadsOnlyAfterTheWholeCheck (06.20 mục 6.2 và 9.6): Agent chỉ tải được gói sau
// khi Update Service kiểm xong mã băm của mọi tệp. Trước đó, kể cả lúc server đã nhận đủ byte
// và chữ ký số đã đúng, Agent nhận 404. Gói sai mã băm thì không bao giờ tới Agent.
func TestAgentDownloadsOnlyAfterTheWholeCheck(t *testing.T) {
	t.Parallel()
	l := newLab(t)
	key := l.signingKey(t, "agent/phat-hanh.pem")
	agent := l.startDownloader(t)
	requireMissing := func(version, when string) {
		t.Helper()
		_, err := agent.fetch(t, version)
		require.ErrorIs(t, err, agentsim.ErrPackageNotFound, when)
	}
	files := []part{{"edr-agent.msi", noise(1, partBytes+mib)}, {"notes.txt", []byte("ghi chú phát hành")}}
	good := newDraft(t, packagecontract.KindAgent, "1.1.0", files...).sign(t, key)
	requireMissing("1.1.0", "kho trống")

	// Dịch vụ này không chạy phần kiểm, nên lượt đứng yên ở "đang kiểm" cho Agent hỏi.
	idle := newImporter(l.client(t, ""))
	upload, err := idle.append(t, idle.begin(t, len(good)).GetUploadId(), good, 0)
	require.NoError(t, err)
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_RECEIVING, upload.GetState())
	requireMissing("1.1.0", "mới nhận phần đầu, chữ ký số đã đúng")
	upload, err = idle.append(t, upload.GetUploadId(), good, partBytes)
	require.NoError(t, err)
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_VERIFYING, upload.GetState())
	requireMissing("1.1.0", "đã nhận đủ byte, chưa kiểm mã băm")

	// Dịch vụ chạy lại thì làm nốt lượt đang chờ kiểm; từ lúc đó Agent tải được.
	restarted := importer{client: l.serve(t, serving{}), actor: idle.actor}
	require.Equal(t, updatev1.UploadState_UPLOAD_STATE_DONE, restarted.settled(t, upload.GetUploadId()).GetState())
	dir, err := agent.fetch(t, "1.1.0")
	require.NoError(t, err)
	for _, want := range files {
		got, err := os.ReadFile(filepath.Join(dir, want.name)) // #nosec G304 -- thư mục tạm của test
		require.NoError(t, err)
		require.Equal(t, want.data, got, want.name)
	}

	broken := newDraft(t, packagecontract.KindAgent, "1.2.0", files...).sign(t, key)
	broken[len(broken)-1] ^= 1 // Byte cuối của notes.txt: mọi tệp trước nó đều đúng.
	restarted.refuse(t, broken, packagecontract.ReasonHashMismatch)
	requireMissing("1.2.0", "gói sai mã băm ở tệp cuối")
}
