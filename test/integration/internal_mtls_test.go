package integration

import (
	"context"
	"crypto/tls"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestInternalMTLS gọi trực tiếp Agent Management trên lab thật để phân
// biệt từ chối lúc bắt tay TLS với từ chối quyền khi gọi OpenSession.
func TestInternalMTLS(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	// Ca đối chứng được phép đọc danh sách qua mTLS bằng danh tính Agent Gateway.
	if _, err := amv1.NewAgentManagementServiceClient(l.agentManagement).ListRevokedCertificates(ctx, &amv1.ListRevokedCertificatesRequest{}); err != nil {
		t.Fatal(err)
	}
	gw := loadInternalIdentity(t, l.internalIdentities, mtls.AgentGateway)
	api := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	withoutCert := gw.ClientTLS(mtls.AgentManagement)
	withoutCert.Certificates = nil // Giữ xác minh đích, bỏ danh tính client.
	wrongUsage := loadInternalIdentity(t, l.internalIdentities, mtls.IdentityAccess).ClientTLS(mtls.AgentManagement)
	// Ép gửi chứng chỉ dùng cho server để kiểm phía nhận từ chối EKU client thiếu.
	wrongUsage.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
		return &wrongUsage.Certificates[0], nil
	}
	foreignIdentities := t.TempDir()
	if err := agentmanagement.ProvisionInternalCA(t.TempDir(), foreignIdentities, time.Now()); err != nil {
		t.Fatal(err)
	}
	wrongCA := gw.ClientTLS(mtls.AgentManagement)
	foreign := loadInternalIdentity(t, foreignIdentities, mtls.AgentGateway).ClientTLS(mtls.AgentManagement)
	wrongCA.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
		return &foreign.Certificates[0], nil
	}
	id, _ := enrolledAgent(t, l, l.createToken(t, 1))
	agentCert := id.TLSCertificate()
	usingAgent := gw.ClientTLS(mtls.AgentManagement)
	// Ép gửi danh tính thật của EDR Agent; đây là chứng chỉ Agent CA ký.
	usingAgent.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) {
		return &agentCert, nil
	}
	for _, tc := range []struct {
		name string
		cfg  *tls.Config
		err  string
	}{
		{"không có chứng chỉ", withoutCert, "certificate required"},
		{"sai tên bên nhận", gw.ClientTLS(mtls.IdentityAccess), "not identity-access"},
		{"sai CA bên gọi", wrongCA, "unknown certificate authority"},
		{"chứng chỉ của EDR Agent", usingAgent, "unknown certificate authority"},
		{"sai mục đích chứng chỉ bên gọi", wrongUsage, "bad certificate"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.cfg.NextProtos = []string{"h2"} // ALPN của cổng gRPC.
			dialer := tls.Dialer{Config: tc.cfg}
			conn, err := dialer.DialContext(ctx, "tcp", l.managementConfig.GRPCAddr)
			if err == nil {
				defer func() { _ = conn.Close() }()
				// TLS 1.3 có thể báo xong ở client trước khi nhận lỗi xác
				// minh phía server. Đọc alert trước khi gRPC ghi khung h2.
				if err := conn.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
					t.Fatal(err)
				}
				_, err = conn.Read(make([]byte, 1))
			}
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Fatalf("bắt tay Agent Management: %v, mong lỗi TLS có %q", err, tc.err)
			}
		})
	}
	for _, tc := range []struct {
		name string
		cred credentials.TransportCredentials
		code codes.Code
	}{
		{"gRPC không TLS", insecure.NewCredentials(), codes.Unavailable},
		{"API Gateway không có quyền mở phiên Agent", credentials.NewTLS(api.ClientTLS(mtls.AgentManagement)), codes.PermissionDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(tc.cred))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			_, err = amv1.NewAgentManagementServiceClient(conn).OpenSession(ctx, &amv1.OpenSessionRequest{})
			if status.Code(err) != tc.code {
				t.Fatalf("OpenSession: %v, mong %s", err, tc.code)
			}
		})
	}
}
