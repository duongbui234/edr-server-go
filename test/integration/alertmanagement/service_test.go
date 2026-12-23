package alertmanagement_test

import (
	"context"
	"crypto/tls"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/app"
	"github.com/duongbui234/edr-server-go/internal/platform/config"
	"github.com/duongbui234/edr-server-go/internal/platform/health"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// internalIdentities cấp chứng chỉ mTLS nội bộ bằng đúng lệnh của lab và trả hàm
// nạp danh tính của một dịch vụ theo tên.
func internalIdentities(t *testing.T) (dir string, load func(name string) *mtls.Identity) {
	t.Helper()
	dir = t.TempDir()
	require.NoError(t, agentmanagement.ProvisionInternalCA(t.TempDir(), dir, time.Now()))
	return dir, func(name string) *mtls.Identity {
		t.Helper()
		id, err := mtls.Load(filepath.Join(dir, name, "ca.crt"), filepath.Join(dir, name, "tls.crt"), filepath.Join(dir, name, "tls.key"), name)
		require.NoError(t, err)
		return id
	}
}

// freeAddress trả một địa chỉ đang trống trên máy. Dịch vụ tự mở cổng theo cấu
// hình nên test phải biết cổng trước.
func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()
	return listener.Addr().String()
}

// startService chạy cả dịch vụ Alert Management (vòng đọc topic và cổng gRPC mTLS)
// trên kho của test, với danh tính trong dir. Trả địa chỉ gRPC. Tự dừng khi test
// xong và báo hỏng nếu dịch vụ dừng với lỗi.
//
// Mọi dịch vụ dùng chung topic và group cố định, nên mỗi lúc chỉ một test được
// gọi hàm này.
func (l *lab) startService(t *testing.T, dir string) string {
	t.Helper()
	address := freeAddress(t)
	identity := filepath.Join(dir, mtls.AlertManagement)
	rt := &app.Runtime{Log: logger(t), Health: health.New(), Metrics: prometheus.NewRegistry()}
	ctx, cancel := context.WithCancel(context.Background()) // Không dùng t.Context(): nó bị huỷ trước Cleanup.
	done := make(chan error, 1)
	go func() {
		done <- alertmanagement.Run(ctx, rt, alertmanagement.Config{
			Base:             config.Base{ShutdownTimeout: 15 * time.Second}, // Hạn dừng như mặc định khi chạy thật.
			DatabaseURL:      dsnFor(l.database, "alert_management_runtime"), // Role runtime, đúng quyền của lab.
			KafkaBrokers:     brokers,                                        // Redpanda của gói test.
			Retention:        8760 * time.Hour,                               // Hạn lưu mặc định.
			GRPCAddr:         address,                                        // Cổng gRPC nội bộ.
			InternalCAFile:   filepath.Join(identity, "ca.crt"),              // CA nội bộ.
			InternalCertFile: filepath.Join(identity, "tls.crt"),             // Chứng chỉ server của dịch vụ.
			InternalKeyFile:  filepath.Join(identity, "tls.key"),             // Khoá riêng của chứng chỉ đó.
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			require.NoError(t, err, "dịch vụ phải dừng êm")
		case <-time.After(waitLimit):
			t.Error("dịch vụ không dừng")
		}
	})
	return address
}

// TestServiceServesOnlyAPIGateway chạy cả dịch vụ như trong lab: cảnh báo khoá tài
// khoản khuôn Phase 1 đi từ topic vào kho rồi ra gRPC, và chỉ chứng chỉ của API
// Gateway gọi được cổng này. Chiếm được dịch vụ nội bộ khác không đọc được cảnh báo.
func TestServiceServesOnlyAPIGateway(t *testing.T) {
	l := newLab(t)
	l.topic = alertcontract.Topic // Dịch vụ đọc đúng topic của lab, không phải topic riêng của test.
	l.createTopic(t, 1)
	dir, load := internalIdentities(t)
	address := l.startService(t, dir)
	l.send(t, phase1Lock(uuid.New(), uuid.New()))

	call := func(config *tls.Config) (*alertsv1.ListAlertsResponse, error) {
		t.Helper()
		conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(credentials.NewTLS(config)))
		require.NoError(t, err)
		defer func() { _ = conn.Close() }()
		return alertsv1.NewAlertManagementServiceClient(conn).ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: everyGroup()})
	}
	gateway := load(mtls.APIGateway).ClientTLS(mtls.AlertManagement)
	eventually(t, func() bool {
		page, err := call(gateway)
		return err == nil && len(page.GetAlerts()) == 1 && page.GetAlerts()[0].GetTitle() == "Tài khoản quản trị bị khoá tạm"
	}, "cảnh báo khoá tài khoản đọc được qua gRPC")

	for _, name := range []string{mtls.AgentGateway, mtls.DetectionEngine} {
		_, err := call(load(name).ClientTLS(mtls.AlertManagement))
		require.Equal(t, codes.Unavailable, status.Code(err), "%s phải bị từ chối ở bước bắt tay TLS: %v", name, err)
	}
	anonymous := gateway.Clone()
	anonymous.Certificates = nil
	_, err := call(anonymous)
	require.Equal(t, codes.Unavailable, status.Code(err), "không có chứng chỉ thì không vào được")
}
