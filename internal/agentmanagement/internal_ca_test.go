package agentmanagement_test

import (
	"context"
	"crypto/tls"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestProvisionInternalCA kiểm khởi động với chứng chỉ cũ ở ranh giới 30 ngày.
// Đồng hồ giả giúp kiểm đúng tới giây mà không phải chờ.
func TestProvisionInternalCA(t *testing.T) {
	t.Parallel()
	const day = 24 * time.Hour
	issuedAt := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	caDir, outDir := t.TempDir(), t.TempDir()
	provision := func(now time.Time) {
		t.Helper()
		if err := agentmanagement.ProvisionInternalCA(caDir, outDir, now); err != nil {
			t.Fatal(err)
		}
	}
	readLeaf := func() tls.Certificate {
		t.Helper()
		dir := filepath.Join(outDir, "agent-gateway")
		pair, err := tls.LoadX509KeyPair(filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"))
		if err != nil {
			t.Fatal(err)
		}
		return pair
	}
	provision(issuedAt)
	first := readLeaf().Leaf
	if want := issuedAt.Add(365 * day); !first.NotAfter.Equal(want) {
		t.Fatalf("hạn chứng chỉ = %v, mong %v", first.NotAfter, want)
	}
	provision(issuedAt.Add(335 * day))
	if leaf := readLeaf().Leaf; !leaf.Equal(first) {
		t.Fatal("chứng chỉ còn đúng 30 ngày đã bị thay")
	}
	provision(issuedAt.Add(335*day + time.Second))
	renewed := readLeaf().Leaf
	if renewed.Equal(first) {
		t.Fatal("chứng chỉ còn dưới 30 ngày chưa được thay")
	}
	provision(issuedAt.Add(800 * day))
	valid := readLeaf().Leaf
	if valid.Equal(renewed) {
		t.Fatal("chứng chỉ hết hạn chưa được thay")
	}
	// Dùng volume chứng chỉ của CA trước với một Internal CA khác để kiểm
	// việc cấp lại ngay cả khi chứng chỉ cũ còn đủ một năm.
	if err := agentmanagement.ProvisionInternalCA(t.TempDir(), outDir, issuedAt.Add(800*day)); err != nil {
		t.Fatal(err)
	}
	if leaf := readLeaf().Leaf; leaf.Equal(valid) {
		t.Fatal("chứng chỉ do CA khác ký chưa được thay")
	}
}

// TestProvisionInternalCARejectsAgentCA bảo vệ Agent CA đã có nếu bước
// cấp danh tính nội bộ bị mount nhầm volume.
func TestProvisionInternalCARejectsAgentCA(t *testing.T) {
	t.Parallel()
	caDir := t.TempDir()
	now := time.Now()
	if _, err := agentmanagement.InitCA(caDir, now); err != nil {
		t.Fatal(err)
	}
	if err := agentmanagement.ProvisionInternalCA(caDir, t.TempDir(), now); err == nil {
		t.Fatal("bước cấp danh tính nội bộ đã chấp nhận Agent CA")
	}
}

// TestDetectionEngineServerPairCannotCallAgentManagement giữ quyết định
// 23/12/2026 (06.16 việc mở 12): Detection engine có cặp khoá thứ hai chỉ để
// nhận lời gọi của API Gateway, và lộ khoá đó không cho ai gọi được Agent
// Management. Bài gọi một RPC mà Detection engine không được phép, nên mã lỗi
// cho biết yêu cầu dừng ở đâu: PermissionDenied là đã qua bắt tay mTLS,
// Unavailable là bị chặn ngay lúc bắt tay. Không bên nào cần database.
func TestDetectionEngineServerPairCannotCallAgentManagement(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	require.NoError(t, agentmanagement.ProvisionInternalCA(t.TempDir(), dir, time.Now()))
	load := func(service string, sub ...string) *mtls.Identity {
		t.Helper()
		from := filepath.Join(append([]string{dir, service}, sub...)...)
		identity, err := mtls.Load(filepath.Join(from, "ca.crt"), filepath.Join(from, "tls.crt"), filepath.Join(from, "tls.key"), service)
		require.NoError(t, err)
		return identity
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := agentmanagement.NewGRPCServer(nil, nil, load(mtls.AgentManagement), agentmanagement.ServerOptions{Log: slog.New(slog.DiscardHandler)})
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		require.NoError(t, <-served)
	})

	for _, tc := range []struct {
		name     string
		identity *mtls.Identity
		want     codes.Code
	}{
		{"cặp để gọi", load(mtls.DetectionEngine), codes.PermissionDenied},
		{"cặp để nhận", load(mtls.DetectionEngine, "server"), codes.Unavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, err := tc.identity.Dial(listener.Addr().String(), mtls.AgentManagement)
			require.NoError(t, err)
			defer func() { require.NoError(t, conn.Close()) }()
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			_, err = amv1.NewAgentAdministrationServiceClient(conn).ListMachines(ctx, &amv1.ListMachinesRequest{})
			require.Equal(t, tc.want, status.Code(err), "lỗi: %v", err)
		})
	}
}

// TestProvisionInternalCAAddsServerPairToExistingVolume: lab đã chạy bản trước
// giữ volume chỉ có cặp để gọi. Lần cấp kế tiếp phải thêm cặp nhận lời gọi mà
// không đổi cặp đang dùng.
func TestProvisionInternalCAAddsServerPairToExistingVolume(t *testing.T) {
	t.Parallel()
	caDir, outDir := t.TempDir(), t.TempDir()
	now := time.Now()
	require.NoError(t, agentmanagement.ProvisionInternalCA(caDir, outDir, now))
	server := filepath.Join(outDir, mtls.DetectionEngine, mtls.ServerPairDir)
	require.NoError(t, os.RemoveAll(server)) // Volume như bản trước để lại.
	read := func() []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(outDir, mtls.DetectionEngine, "tls.crt"))
		require.NoError(t, err)
		return data
	}
	before := read()

	require.NoError(t, agentmanagement.ProvisionInternalCA(caDir, outDir, now.Add(time.Hour)))
	require.Equal(t, before, read(), "cặp để gọi giữ nguyên")
	_, err := mtls.Load(filepath.Join(server, "ca.crt"), filepath.Join(server, "tls.crt"), filepath.Join(server, "tls.key"), mtls.DetectionEngine)
	require.NoError(t, err)
}

// TestProvisionInternalCAAddsClientPairs: Event Search, Alert Management, Integration Service và Update Service vừa nhận
// lời gọi của API Gateway vừa tự gọi dịch vụ khác, mà một chứng chỉ nội bộ chỉ có một mục đích TLS. Cặp để
// gọi nằm ở thư mục con client/; volume đã chạy bản trước được thêm cặp này mà cặp đang dùng
// giữ nguyên.
func TestProvisionInternalCAAddsClientPairs(t *testing.T) {
	t.Parallel()
	for _, service := range []string{mtls.EventSearch, mtls.AlertManagement, mtls.IntegrationService, mtls.UpdateService} {
		t.Run(service, func(t *testing.T) {
			t.Parallel()
			caDir, outDir := t.TempDir(), t.TempDir()
			now := time.Now()
			require.NoError(t, agentmanagement.ProvisionInternalCA(caDir, outDir, now))
			client := filepath.Join(outDir, service, mtls.ClientPairDir)
			require.NoError(t, os.RemoveAll(client))
			read := func() []byte {
				t.Helper()
				data, err := os.ReadFile(filepath.Join(outDir, service, "tls.crt"))
				require.NoError(t, err)
				return data
			}
			before := read()

			require.NoError(t, agentmanagement.ProvisionInternalCA(caDir, outDir, now.Add(time.Hour)))
			require.Equal(t, before, read(), "cặp để nhận giữ nguyên")
			_, err := mtls.Load(filepath.Join(client, "ca.crt"), filepath.Join(client, "tls.crt"), filepath.Join(client, "tls.key"), service)
			require.NoError(t, err)
		})
	}
}
