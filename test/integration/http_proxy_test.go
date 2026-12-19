package integration

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	enrollv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// proxyGatewayAddr là đích CONNECT dành riêng cho ca kiểm. Cổng 0 không
// có dịch vụ nhận TCP; chỉ proxy ánh xạ đích này tới listener thật.
const proxyGatewayAddr = "127.0.0.1:0"

// TestAgentThroughHTTPConnect kiểm đường mạng của Agent giả lập với Gateway
// thật, bằng hai lần cài độc lập. Các mốc ở đây là mốc nhận của lab.
func TestAgentThroughHTTPConnect(t *testing.T) {
	lab := startLab(t)
	var directID string
	for _, mode := range []string{"trực tiếp", "HTTP CONNECT"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			cfg := lab.simConfig(lab.createToken(t, 1))
			var proxy *connectProxy
			if mode == "HTTP CONNECT" {
				// Chứng minh Agent không thể nối thẳng tới đích chỉ proxy
				// biết ánh xạ, ngay cả khi proxy đang chạy.
				proxy = startConnectProxy(t, "", lab.gatewayAddr, 0)
				cfg.GatewayAddr, cfg.ProxyURL = proxyGatewayAddr, proxy.server.URL
				noProxy := cfg
				noProxy.ProxyURL = ""
				if err := probeEnroll(ctx, noProxy); status.Code(err) != codes.Unavailable {
					t.Fatalf("đích lab dành cho proxy vẫn nối thẳng được: %v", err)
				}
			}

			path := filepath.Join(t.TempDir(), "state.sqlite")
			// Dùng lệnh enroll thật để kiểm đường từ biến môi trường tới
			// proxy. Hai ca dùng hai tệp trạng thái và token riêng.
			for _, setting := range lab.simEnv(path) {
				key, value, _ := strings.Cut(setting, "=")
				t.Setenv(key, value)
			}
			t.Setenv("EDR_AGENT_SIM_GATEWAY_ADDR", cfg.GatewayAddr)
			t.Setenv("EDR_AGENT_SIM_PROXY_URL", cfg.ProxyURL)
			t.Setenv("EDR_AGENT_SIM_ENROLL_TOKEN", cfg.Token)
			t.Setenv("EDR_AGENT_SIM_HOSTNAME", cfg.Hostname)
			var enrolledOutput strings.Builder
			if err := agentsim.Main(ctx, []string{"enroll"}, &enrolledOutput); err != nil {
				t.Fatal(err)
			}
			st, err := agentsim.OpenState(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = st.Close() })
			cfg.Token = ""
			id, created, err := agentsim.EnsureEnrolled(ctx, cfg, st)
			if err != nil || created || id.AgentID == "" || enrolledOutput.String() != "enrolled agent_id="+id.AgentID+"\n" {
				t.Fatalf("lệnh enroll phải lưu định danh mới: đầu ra=%q, lỗi=%v", enrolledOutput.String(), err)
			}
			t.Log(strings.TrimSpace(enrolledOutput.String()))
			if proxy == nil {
				directID = id.AgentID
			} else if proxy.accepted.Load() != 1 || directID == id.AgentID {
				t.Fatalf("Enroll qua proxy: số đường hầm=%d, Agent ID trùng đường thẳng=%v",
					proxy.accepted.Load(), directID == id.AgentID)
			}

			session, err := agentsim.OpenSession(ctx, cfg, id, st)
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			if proxy != nil && proxy.accepted.Load() != 2 {
				t.Fatalf("Connect chưa mở đường hầm riêng: tổng=%d", proxy.accepted.Load())
			}
			enqueueKT05(t, st)
			checkProxyFlush(t, ctx, session, id.AgentID, 3)
			epoch, err := st.QueueEpoch(ctx)
			if err != nil {
				t.Fatal(err)
			}
			checkProxyTLS(t, ctx, cfg, id, st)

			if proxy != nil {
				proxy.stop()
			} else {
				session.Close()
			}
			// Giữ 4–6 khi đường hầm đứt. Với đích Gateway thật có đường
			// thẳng, thử cả gRPC và tải gói để phát hiện nối dự phòng.
			enqueueKT05(t, st)
			if proxy != nil {
				if _, err := session.Flush(ctx); err == nil {
					t.Fatal("phiên vẫn gửi được khi proxy đã tắt")
				}
				session.Close()
				reachable := cfg
				reachable.GatewayAddr = lab.gatewayAddr
				if got, err := agentsim.OpenSession(ctx, reachable, id, st); err == nil {
					got.Close()
					t.Fatal("phiên nối thẳng khi proxy tắt")
				} else if !strings.Contains(err.Error(), "nối HTTP proxy") {
					t.Fatalf("mong đợi lỗi nối proxy khi mở phiên: %v", err)
				}
				dest := filepath.Join(t.TempDir(), labPackage.File)
				if _, err := agentsim.DownloadPackage(ctx, reachable, id, labPackage, dest); err == nil ||
					!strings.Contains(err.Error(), "nối HTTP proxy") {
					t.Fatalf("mong đợi lỗi nối proxy khi tải gói: %v", err)
				}
				if acked, _ := telemetryCursor(t, id.AgentID); acked != 3 {
					t.Fatalf("proxy tắt mà mốc Gateway đổi thành %d", acked)
				}
				t.Logf("CONNECT %s: đã tắt proxy, gRPC và HTTP đều lỗi, mốc Gateway giữ 3", proxyGatewayAddr)
				proxy = startConnectProxy(t, proxy.server.Listener.Addr().String(), lab.gatewayAddr, 0)
			}

			// Mở lại tệp để kiểm trạng thái còn sau khi Agent chạy lại.
			if err := st.Close(); err != nil {
				t.Fatal(err)
			}
			reopened, err := agentsim.OpenState(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			st = reopened
			reused, enrolled, err := agentsim.EnsureEnrolled(ctx, cfg, st)
			if err != nil || enrolled || reused.AgentID != id.AgentID || reused.InstallID != id.InstallID ||
				!bytes.Equal(reused.CertificateDER, id.CertificateDER) {
				t.Fatalf("nối lại phải dùng bản cài và chứng chỉ cũ: Enroll=%v, lỗi=%v", enrolled, err)
			}
			gotEpoch, err := st.QueueEpoch(ctx)
			if err != nil || !bytes.Equal(gotEpoch, epoch) {
				t.Fatalf("nối lại phải giữ queue_epoch cũ: %v", err)
			}
			resumed, err := agentsim.OpenSession(ctx, cfg, reused, st)
			if err != nil {
				t.Fatal(err)
			}
			defer resumed.Close()
			found := false
			for _, cursor := range resumed.Hello.GetReceived() {
				if cursor.GetStream() == uplinkv1.Stream_STREAM_TELEMETRY && cursor.GetAckedSeq() == 3 {
					found = true
				}
			}
			if !found {
				t.Fatal("HelloResult khi nối lại phải có mốc telemetry 3")
			}
			checkProxyFlush(t, ctx, resumed, reused.AgentID, 6)
			checkProxyRange(t, ctx, lab, cfg, reused)
			if proxy != nil {
				if proxy.accepted.Load() != 2 {
					t.Fatalf("mong đợi đường hầm Connect và tải tiếp sau bật lại, thấy %d", proxy.accepted.Load())
				}
				t.Logf("proxy bật lại, đích CONNECT %s, số đường hầm mới thành công=%d",
					proxyGatewayAddr, proxy.accepted.Load())
			}
		})
	}
}

// probeEnroll gửi yêu cầu Enroll rỗng qua cấu hình cfg, dùng ctx làm hạn.
// Trả lỗi TLS, đường mạng hoặc lỗi nghiệp vụ của request Enroll rỗng.
func probeEnroll(ctx context.Context, cfg agentsim.Config) error {
	conn, err := agentsim.DialWithoutCertificate(cfg)
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	_, err = enrollv1.NewAgentEnrollmentClient(conn).Enroll(ctx, &enrollv1.EnrollRequest{})
	return err
}

// checkProxyTLS thử CA/name sai cho cả Enroll, Connect và GET. cfg là
// đường thẳng hoặc proxy, id và st đã Enroll thành công, ctx làm hạn.
// Dừng ca kiểm khi kết nối sai vẫn thành công hoặc lỗi không đến từ TLS.
func checkProxyTLS(t *testing.T, ctx context.Context, cfg agentsim.Config, id agentsim.Identity, st *agentsim.State) {
	t.Helper()
	wrongCA := cfg
	wrongCA.RootCAs = x509.NewCertPool()
	wrongName := cfg
	wrongName.ServerName = "khong-phai-gateway.invalid"
	for _, tc := range []struct {
		cfg  agentsim.Config
		want string
	}{
		{cfg: wrongCA, want: "certificate signed by unknown authority"},
		{cfg: wrongName, want: "khong-phai-gateway.invalid"},
	} {
		if err := probeEnroll(ctx, tc.cfg); err == nil || !strings.Contains(err.Error(), "x509:") ||
			!strings.Contains(err.Error(), tc.want) {
			t.Fatalf("Enroll phải từ chối TLS (%s): %v", tc.want, err)
		}
		if session, err := agentsim.OpenSession(ctx, tc.cfg, id, st); err == nil {
			session.Close()
			t.Fatalf("Connect chấp nhận TLS sai (%s)", tc.want)
		} else if !strings.Contains(err.Error(), "x509:") || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("Connect phải từ chối TLS (%s): %v", tc.want, err)
		}
		dest := filepath.Join(t.TempDir(), labPackage.File)
		if _, err := agentsim.DownloadPackage(ctx, tc.cfg, id, labPackage, dest); err == nil ||
			!strings.Contains(err.Error(), "x509:") || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("GET phải từ chối TLS (%s): %v", tc.want, err)
		}
	}
	conn, err := agentsim.DialWithoutCertificate(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	stream, err := uplinkv1.NewAgentSessionClient(conn).Connect(ctx)
	if err == nil {
		_, err = stream.Recv()
	}
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("Connect không chứng chỉ: %v, mong đợi UNAUTHENTICATED", err)
	}
	client := agentsim.PackageClient(cfg, nil)
	defer client.CloseIdleConnections()
	if got := getPackage(t, client, agentsim.PackageURL(cfg, labPackage), ""); got.status != http.StatusUnauthorized {
		t.Fatalf("GET không chứng chỉ: %d, mong đợi 401", got.status)
	}
	t.Log("Enroll, Connect và GET từ chối sai CA hoặc tên Gateway. Thiếu chứng chỉ Agent nhận UNAUTHENTICATED và HTTP 401.")
}

// checkProxyFlush gửi lô còn lại của session và kiểm Ack của Agent cùng mốc
// Gateway lưu dưới agentID. ctx làm hạn, want là mốc sau đúng một lô 3 bản
// ghi. Dừng ca kiểm khi không gửi đủ hoặc hai mốc lệch nhau.
func checkProxyFlush(t *testing.T, ctx context.Context, session *agentsim.Session, agentID string, want int64) {
	t.Helper()
	got, err := session.Flush(ctx)
	if err != nil || got != (agentsim.FlushResult{Batches: 1, Acked: 3, AckedSeq: want}) {
		t.Fatalf("Flush đến mốc %d: %+v, lỗi=%v", want, got, err)
	}
	if acked, ok := telemetryCursor(t, agentID); !ok || acked != want {
		t.Fatalf("mốc Gateway=%d, có mốc=%v, mong đợi %d", acked, ok, want)
	}
	t.Logf("Agent %s gửi %d–%d, nhận Ack %d, Gateway lưu mốc %d", agentID, want-2, want, got.AckedSeq, want)
}

// checkProxyRange cắt kết nối giữa lúc tải từ lab rồi tải phần tiếp theo
// qua đường trong cfg. id trình chứng chỉ Agent, ctx làm hạn. Dừng ca kiểm
// nếu không tải tiếp đúng byte hoặc file đích khác gói gốc.
func checkProxyRange(t *testing.T, ctx context.Context, lab *lab, cfg agentsim.Config, id agentsim.Identity) {
	t.Helper()
	dest := filepath.Join(t.TempDir(), labPackage.File)
	var have int64
	if cfg.ProxyURL == "" {
		have = interruptedDownload(t, lab, id, dest)
	} else {
		cutProxy := startConnectProxy(t, "", lab.gatewayAddr, 24<<10)
		cutCfg := cfg
		cutCfg.ProxyURL = cutProxy.server.URL
		if _, err := agentsim.DownloadPackage(ctx, cutCfg, id, labPackage, dest); err == nil {
			t.Fatal("tải gói qua proxy cắt kết nối không báo lỗi")
		}
		info, err := os.Stat(dest + agentsim.PartialSuffix)
		if err != nil || info.Size() == 0 || info.Size() >= int64(len(lab.packageBytes)) || cutProxy.accepted.Load() != 1 {
			t.Fatalf("cắt đường hầm phải để lại một phần gói: thông tin tệp=%v, lỗi=%v, số đường hầm=%d",
				info, err, cutProxy.accepted.Load())
		}
		have = info.Size()
	}
	got, err := agentsim.DownloadPackage(ctx, cfg, id, labPackage, dest)
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(dest)
	want := sha256.Sum256(lab.packageBytes)
	if err != nil || got.ResumedFrom != have || !bytes.Equal(content, lab.packageBytes) ||
		got.SHA256 != hex.EncodeToString(want[:]) {
		t.Fatalf("gói tải tiếp từ %d, mong đợi từ %d và đủ byte gốc: lỗi=%v", got.ResumedFrom, have, err)
	}
	t.Logf("tải tiếp Range bytes=%d-, đủ %d byte, SHA-256=%s", have, got.Bytes, got.SHA256)
}

// connectProxy giữ HTTP server, bộ đếm tunnel và thao tác ngắt cả listener
// lẫn các kết nối đã lấy khỏi HTTP server.
type connectProxy struct {
	server   *httptest.Server
	accepted atomic.Int32
	stop     func()
}

// startConnectProxy mở HTTP proxy chỉ chuyển CONNECT proxyGatewayAddr tới
// Gateway của ca kiểm. addr rỗng cấp cổng mới, có giá trị để bật lại sau
// sự cố. target là địa chỉ thật của Gateway. cutAfter > 0 cắt chiều Gateway
// về Agent sau số byte đã định, kể cả phần bắt tay TLS.
//
// Trả proxy và đăng ký dọn cùng t. Lỗi mở listener dừng ca kiểm.
func startConnectProxy(t *testing.T, addr, target string, cutAfter int64) *connectProxy {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	var proxy connectProxy
	var tunnels sync.WaitGroup
	proxy.server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Chỉ có đường hầm tới Gateway cố định, không chuyển request tới
		// địa chỉ người gọi tự chọn.
		if r.Method != http.MethodConnect || r.Host != proxyGatewayAddr {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		tunnels.Add(1)
		defer tunnels.Done()
		var dialer net.Dialer
		upstream, err := dialer.DialContext(ctx, "tcp", target)
		if err != nil {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer func() { _ = upstream.Close() }()
		// Hijack lấy TCP để chuyển byte TLS xuyên đường hầm sau HTTP 200.
		client, buf, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer func() { _ = client.Close() }()
		stop := context.AfterFunc(ctx, func() {
			_ = client.Close()
			_ = upstream.Close()
		})
		defer stop()
		proxy.accepted.Add(1)
		if _, err := buf.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			return
		}
		if err := buf.Flush(); err != nil {
			return
		}
		go func() {
			// buf.Reader giữ byte đã đọc trước lúc lấy TCP, nếu có.
			_, _ = io.Copy(upstream, buf.Reader)
			_ = upstream.Close()
		}()
		if cutAfter > 0 {
			_, _ = io.CopyN(client, upstream, cutAfter)
			return
		}
		_, _ = io.Copy(client, upstream)
	}))
	if addr != "" {
		_ = proxy.server.Listener.Close()
		var err error
		proxy.server.Listener, err = net.Listen("tcp", addr)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
	}
	proxy.server.Start()
	proxy.stop = sync.OnceFunc(func() {
		// Huỷ đường hầm hiện tại, đóng listener để không có CONNECT mới,
		// rồi chờ cả các handler đã Hijack đóng socket.
		cancel()
		proxy.server.Close()
		tunnels.Wait()
	})
	t.Cleanup(proxy.stop)
	return &proxy
}
