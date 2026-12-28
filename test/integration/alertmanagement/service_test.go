package alertmanagement_test

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kerr"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	alertsv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/alertmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/alertmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/alertcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/auditcontract"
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
// trên kho của test, với danh tính trong dir. edit sửa cấu hình trước khi chạy. Trả
// địa chỉ gRPC và registry số đo của dịch vụ. Tự dừng khi test xong và báo hỏng nếu
// dịch vụ dừng với lỗi.
//
// Mọi dịch vụ dùng chung topic và group cố định, nên mỗi lúc chỉ một test được
// gọi hàm này.
func (l *lab) startService(t *testing.T, dir string, edit func(*alertmanagement.Config)) (string, *prometheus.Registry) {
	t.Helper()
	address := freeAddress(t)
	identity := filepath.Join(dir, mtls.AlertManagement)
	rt := &app.Runtime{Log: logger(t), Health: health.New(), Metrics: prometheus.NewRegistry()}
	ctx, cancel := context.WithCancel(context.Background()) // Không dùng t.Context(): nó bị huỷ trước Cleanup.
	done := make(chan error, 1)
	cfg := alertmanagement.Config{
		Base:             config.Base{ShutdownTimeout: 15 * time.Second}, // Hạn dừng như mặc định khi chạy thật.
		DatabaseURL:      dsnFor(l.database, "alert_management_runtime"), // Role runtime, đúng quyền của lab.
		KafkaBrokers:     brokers,                                        // Redpanda của gói test.
		Retention:        8760 * time.Hour,                               // Hạn lưu mặc định.
		GRPCAddr:         address,                                        // Cổng gRPC nội bộ.
		InternalCAFile:   filepath.Join(identity, "ca.crt"),              // CA nội bộ.
		InternalCertFile: filepath.Join(identity, "tls.crt"),             // Chứng chỉ server của dịch vụ.
		InternalKeyFile:  filepath.Join(identity, "tls.key"),             // Khoá riêng của chứng chỉ đó.
		// Cặp khoá gọi đi mà ca provision-internal cấp cho Alert Management.
		InternalClientCertFile: filepath.Join(identity, mtls.ClientPairDir, "tls.crt"),
		InternalClientKeyFile:  filepath.Join(identity, mtls.ClientPairDir, "tls.key"),
	}
	edit(&cfg)
	go func() { done <- alertmanagement.Run(ctx, rt, cfg) }()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			require.NoError(t, err, "dịch vụ phải dừng êm")
		case <-time.After(waitLimit):
			t.Error("dịch vụ không dừng")
		}
	})
	return address, rt.Metrics
}

// createAuditTopic tạo topic audit trên broker chung của gói; đã có thì thôi.
// Dịch vụ chạy thật gửi bản sao kiểm toán lên đó (06.23 mục 8).
func createAuditTopic(t *testing.T) {
	t.Helper()
	request := kmsg.NewPtrCreateTopicsRequest()
	request.Topics = append(request.Topics, kmsg.CreateTopicsRequestTopic{
		Topic: auditcontract.Topic, NumPartitions: 1, ReplicationFactor: 1,
	})
	response, err := request.RequestWith(t.Context(), kafka)
	require.NoError(t, err)
	if err := kerr.ErrorForCode(response.Topics[0].ErrorCode); !errors.Is(err, kerr.TopicAlreadyExists) {
		require.NoError(t, err)
	}
}

// requireAuditRecord đọc topic audit từ đầu tới khi gặp bản ghi có action đã cho
// của database l, rồi trả nó. ID được đối chiếu với audit_events của l vì ca
// khác trong gói dùng chung broker.
func (l *lab) requireAuditRecord(t *testing.T, action string) auditcontract.Record {
	t.Helper()
	consumer, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		auditcontract.Topic: {0: kgo.NewOffset().AtStart()},
	}))
	require.NoError(t, err)
	defer consumer.Close()
	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()
	for {
		batch := consumer.PollFetches(ctx)
		require.NoError(t, ctx.Err(), "không thấy bản ghi %s trên topic audit", action)
		require.NoError(t, batch.Err())
		for _, message := range batch.Records() {
			if auditcontract.Kind(message) != auditcontract.KindRecord {
				continue // Bản tin mốc đầy đủ.
			}
			record, err := auditcontract.Decode(message)
			require.NoError(t, err)
			if record.Action == action && l.number(t, "SELECT count(*) FROM audit_events WHERE id = $1", record.ID) == 1 {
				return record
			}
		}
	}
}

// requireWatermark đọc topic audit từ đầu tới khi gặp bản tin mốc đầy đủ của
// service.
func (l *lab) requireWatermark(t *testing.T, service string) {
	t.Helper()
	consumer, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{
		auditcontract.Topic: {0: kgo.NewOffset().AtStart()},
	}))
	require.NoError(t, err)
	defer consumer.Close()
	ctx, cancel := context.WithTimeout(t.Context(), waitLimit)
	defer cancel()
	for {
		batch := consumer.PollFetches(ctx)
		require.NoError(t, ctx.Err(), "không thấy mốc đầy đủ của %s", service)
		require.NoError(t, batch.Err())
		for _, message := range batch.Records() {
			if auditcontract.Kind(message) != auditcontract.KindWatermark || string(message.Key) != service {
				continue
			}
			mark, err := auditcontract.DecodeWatermark(message)
			require.NoError(t, err)
			require.False(t, mark.CompleteUntil.After(mark.AsOf))
			return
		}
	}
}

// TestServiceServesOnlyAPIGateway chạy cả dịch vụ như trong lab: cảnh báo khoá tài
// khoản khuôn Phase 1 đi từ topic vào kho rồi ra gRPC, và chỉ chứng chỉ của API
// Gateway gọi được cổng này. Chiếm được dịch vụ nội bộ khác không đọc được cảnh báo.
//
// Bài gọi cả RPC đếm và đổi trạng thái: bảng quyền RPC của dịch vụ chạy thật phải
// cho Gateway gọi mọi việc mà trang Cảnh báo dùng.
func TestServiceServesOnlyAPIGateway(t *testing.T) {
	l := newLab(t)
	l.topic = alertcontract.Topic // Dịch vụ đọc đúng topic của lab, không phải topic riêng của test.
	l.createTopic(t, 1)
	createAuditTopic(t)
	dir, load := internalIdentities(t)
	tree := newFakeDirectory()
	address, metrics := l.startService(t, dir, func(cfg *alertmanagement.Config) {
		cfg.AgentManagementAddr = tree.listen(t, load) // Dịch vụ tự chép cây nhóm từ đây.
	})
	l.send(t, phase1Lock(uuid.New(), uuid.New()))

	// dial mở client tới cổng của dịch vụ với cấu hình TLS đã cho.
	dial := func(config *tls.Config) alertsv1.AlertManagementServiceClient {
		t.Helper()
		conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(credentials.NewTLS(config)))
		require.NoError(t, err)
		t.Cleanup(func() { _ = conn.Close() })
		return alertsv1.NewAlertManagementServiceClient(conn)
	}
	list := func(client alertsv1.AlertManagementServiceClient) (*alertsv1.ListAlertsResponse, error) {
		return client.ListAlerts(t.Context(), &alertsv1.ListAlertsRequest{Actor: everyGroup()})
	}
	gateway := load(mtls.APIGateway).ClientTLS(mtls.AlertManagement)
	client := dial(gateway)
	var alert *alertsv1.Alert
	eventually(t, func() bool {
		page, err := list(client)
		if err != nil || len(page.GetAlerts()) != 1 {
			return false
		}
		alert = page.GetAlerts()[0]
		return alert.GetTitle() == "Tài khoản quản trị bị khoá tạm"
	}, "cảnh báo khoá tài khoản đọc được qua gRPC")

	_, err := client.CountAlerts(t.Context(), &alertsv1.CountAlertsRequest{Actor: everyGroup()})
	require.NoError(t, err, "API Gateway đếm được cảnh báo")
	changed, err := client.SetAlertStatus(t.Context(), &alertsv1.SetAlertStatusRequest{
		Actor:  operator("soc-an"),
		Alerts: []*alertsv1.AlertRef{{AlertId: alert.GetAlertId(), StatusSeq: alert.GetStatusSeq()}},
		Status: statusInProgress,
	})
	require.NoError(t, err, "API Gateway đổi được trạng thái")
	require.Equal(t, statusInProgress, changed.GetAlerts()[0].GetStatus())
	// Dịch vụ chạy thật gửi bản sao kiểm toán của việc đổi trạng thái.
	record := l.requireAuditRecord(t, "alert.set_status")
	require.Equal(t, alertmanagement.Name, record.Service)
	require.Equal(t, "success", record.Outcome)
	// Cùng vòng gửi đó báo mốc đầy đủ của Alert Management.
	l.requireWatermark(t, alertmanagement.Name)
	// Vòng 10 giây của dịch vụ chạy thật chép cây nhóm bằng cặp khoá gọi đi và xuất tuổi của bản chép.
	eventually(t, func() bool {
		families, err := metrics.Gather()
		if err != nil {
			return false
		}
		for _, family := range families {
			if family.GetName() == "edr_alert_group_sync_age_seconds" {
				return l.number(t, "SELECT count(*) FROM group_node") == 3
			}
		}
		return false
	}, "cây nhóm được chép và số đo tuổi bản chép xuất hiện")

	for _, name := range []string{mtls.AgentGateway, mtls.DetectionEngine} {
		_, err := list(dial(load(name).ClientTLS(mtls.AlertManagement)))
		require.Equal(t, codes.Unavailable, status.Code(err), "%s phải bị từ chối ở bước bắt tay TLS: %v", name, err)
	}
	anonymous := gateway.Clone()
	anonymous.Certificates = nil
	_, err = list(dial(anonymous))
	require.Equal(t, codes.Unavailable, status.Code(err), "không có chứng chỉ thì không vào được")
}
