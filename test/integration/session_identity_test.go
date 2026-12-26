package integration

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	contract "github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// TestSessionRecordsHelloVersionAndGateway kiểm ticket 19 mục 1: phiên bản
// Agent khai trong Hello đi qua OpenSession và hiện ở chi tiết Máy; phiên
// được ghi cho đúng Gateway đã xác thực mTLS (tên dịch vụ từ chứng chỉ nội
// bộ, ID tiến trình của chính Gateway). Bên gọi khác Agent Gateway không mở
// được phiên.
func TestSessionRecordsHelloVersionAndGateway(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	admin, actor := pendingAdmin(t, l)
	guid := uuid.NewString()
	// Lúc Enroll khai 1.0.0 (pendingEnrollInput); Hello của ticket19Hello khai "ticket19".
	id, in := enrollIdentity(t, l, guid)
	require.Equal(t, "1.0.0", in.GetHost().GetAgentVersion())
	machineID := machineOf(t, id.AgentID)
	before, err := admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: actor, MachineId: machineID})
	require.NoError(t, err)
	require.Equal(t, "1.0.0", before.GetMachine().GetAgentVersion())

	require.NoError(t, ticket19Hello(t, ticket19Dial(t, l, id), id, openState(t), id.InstallID, guid, uplink.CloseReason_CLOSE_REASON_UNSPECIFIED))
	after, err := admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: actor, MachineId: machineID})
	require.NoError(t, err)
	require.Equal(t, "ticket19", after.GetMachine().GetAgentVersion(), "phiên bản trong Hello chưa tới chi tiết Máy")
	require.Len(t, after.GetInstallations(), 1)
	require.Equal(t, "ticket19", after.GetInstallations()[0].GetAgentVersion())

	cert, err := x509.ParseCertificate(id.CertificateDER)
	require.NoError(t, err)
	// Đọc phiên Agent Management đã lưu. gateway_service chỉ được lấy từ
	// danh tính mTLS của bên gọi; ID tiến trình là InstanceID của Gateway lab.
	var service, instance, serial string
	var sessions int
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT gateway_service, gateway_instance_id, certificate_serial_hex,
		       (SELECT count(*) FROM agent_session WHERE agent_id = $1)
		FROM agent_session WHERE agent_id = $1 AND is_current`, id.AgentID).Scan(&service, &instance, &serial, &sessions))
	require.Equal(t, mtls.AgentGateway, service)
	require.Equal(t, l.gatewayOptions.InstanceID, instance)
	require.Equal(t, contract.SerialHex(cert.SerialNumber), serial, "số sê-ri phải lấy từ chứng chỉ mTLS")
	require.Equal(t, 1, sessions)

	// API Gateway có chứng chỉ nội bộ hợp lệ nhưng không được mở phiên Agent,
	// kể cả khi tự khai đúng mọi trường như Agent Gateway.
	api := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(api.ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	_, err = am.NewAgentManagementServiceClient(conn).OpenSession(t.Context(), &am.OpenSessionRequest{
		AgentId: id.AgentID, CertificateSerialHex: serial, GatewayInstanceId: l.gatewayOptions.InstanceID,
		InstallId: id.InstallID, MachineGuid: guid, AgentVersion: "api-gateway",
	})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	var version string
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT (SELECT count(*) FROM agent_session WHERE agent_id = $1), agent_version
		FROM agent WHERE agent_id = $1`, id.AgentID).Scan(&sessions, &version))
	require.Equal(t, 1, sessions, "bên gọi không phải Agent Gateway đã tạo phiên")
	require.Equal(t, "ticket19", version, "bên gọi không phải Agent Gateway đã đổi phiên bản")
}

// TestSessionRejectsUnrecordedCertificate kiểm ticket 19 mục 2: chứng chỉ
// do đúng Agent CA ký nhưng số sê-ri không khớp hồ sơ cấp phát, hoặc Agent
// ID không có hồ sơ, bị từ chối với SERVER_UNAVAILABLE chứ không phải UNENROLLED:
// không có hồ sơ không chứng minh được bản cài đã kết thúc (LLD 9.7 Đ10). Số sê-ri
// của Agent khác gửi thẳng qua hợp đồng nội bộ cũng bị từ chối. Agent hợp lệ vẫn mở
// được phiên.
func TestSessionRejectsUnrecordedCertificate(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	guid := uuid.NewString()
	id, _ := enrollIdentity(t, l, guid)
	other, _ := enrollIdentity(t, l, uuid.NewString())
	unavailable := uplink.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE

	// Cùng Agent ID, install_id và GUID, nhưng chứng chỉ có số sê-ri chưa
	// từng được ghi (như chứng chỉ cũ hay bản ký ngoài luồng Enroll).
	shadow := forgeAgentCertificate(t, l, id.AgentID, id.InstallID)
	require.NoError(t, ticket19Hello(t, ticket19Dial(t, l, shadow), shadow, openState(t), id.InstallID, guid, unavailable))
	// Agent ID không có hồ sơ cấp phát nào.
	ghost := forgeAgentCertificate(t, l, uuid.NewString(), uuid.NewString())
	require.NoError(t, ticket19Hello(t, ticket19Dial(t, l, ghost), ghost, openState(t), ghost.InstallID, uuid.NewString(), unavailable))

	// Gọi thẳng OpenSession bằng danh tính Agent Gateway: Agent ID của id
	// với số sê-ri thật của other (chứng chỉ của Agent khác).
	otherCert, err := x509.ParseCertificate(other.CertificateDER)
	require.NoError(t, err)
	_, err = am.NewAgentManagementServiceClient(l.agentManagement).OpenSession(t.Context(), &am.OpenSessionRequest{
		AgentId: id.AgentID, CertificateSerialHex: contract.SerialHex(otherCert.SerialNumber),
		GatewayInstanceId: "ticket19-serial", InstallId: id.InstallID, MachineGuid: guid,
		QueueEpoch: newQueueEpoch(), // Khuôn dạng đúng để tới bước kiểm chứng chỉ.
	})
	require.Equal(t, codes.PermissionDenied, status.Code(err))
	require.Equal(t, "NOT_RECOGNIZED", rpcerr.Reason(err))

	// Không lần từ chối nào được tạo phiên; chứng chỉ thật vẫn dùng được.
	var sessions int
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT count(*) FROM agent_session WHERE agent_id = $1`, id.AgentID).Scan(&sessions))
	require.Zero(t, sessions)
	require.NoError(t, ticket19Hello(t, ticket19Dial(t, l, id), id, openState(t), id.InstallID, guid, uplink.CloseReason_CLOSE_REASON_UNSPECIFIED))
}

// TestCloneWithOtherGUIDKeepsConnectionState kiểm ticket 19 mục 3 với GUID
// khác (không trống): trước phiên đầu và khi đang có phiên, chứng chỉ hợp lệ
// đi kèm GUID khác nhận DUPLICATE_SESSION, còn trạng thái kết nối của Máy và
// phiên hiện hành giữ nguyên.
func TestCloneWithOtherGUIDKeepsConnectionState(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	admin, actor := pendingAdmin(t, l)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	machineID := machineOf(t, id.AgentID)
	// machine đọc phần chung của Máy (kết nối, vòng đời, lần thấy cuối).
	machine := func() *am.GetMachineResponse {
		t.Helper()
		out, err := admin.GetMachine(t.Context(), &am.GetMachineRequest{Actor: actor, MachineId: machineID})
		require.NoError(t, err)
		return out
	}
	conn := ticket19Dial(t, l, id)
	clone := uplink.CloseReason_CLOSE_REASON_DUPLICATE_SESSION

	// Trước phiên đầu tiên: đúng install_id, GUID là UUID khác.
	waiting := machine()
	require.Equal(t, "awaiting_first_session", waiting.GetMachine().GetConnection())
	require.NoError(t, ticket19Hello(t, conn, id, st, id.InstallID, uuid.NewString(), clone))
	require.True(t, proto.Equal(waiting, machine()), "từ chối nhân bản đã đổi trạng thái Máy chưa có phiên")
	var sessions int
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT count(*) FROM agent_session WHERE agent_id = $1`, id.AgentID).Scan(&sessions))
	require.Zero(t, sessions)

	// Khi đang có phiên: phiên hợp lệ giữ nguyên ID, giờ mở và lần thấy cuối.
	session := openSession(t, l, id, st)
	online := machine()
	require.Equal(t, "online", online.GetMachine().GetConnection())
	var current string
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT session_id::text FROM agent_session WHERE agent_id = $1 AND is_current`, id.AgentID).Scan(&current))
	require.NoError(t, ticket19Hello(t, conn, id, st, id.InstallID, uuid.NewString(), clone))
	require.True(t, proto.Equal(online, machine()), "từ chối nhân bản đã đổi trạng thái Máy đang online")
	var still string
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `SELECT session_id::text FROM agent_session WHERE agent_id = $1 AND is_current AND ended_at IS NULL`, id.AgentID).Scan(&still))
	require.Equal(t, current, still)
	require.NoError(t, session.Heartbeat(), "phiên hợp lệ phải còn mở sau lần từ chối")

	// Hai lần từ chối trong cùng một giờ chỉ để lại một cảnh báo nghi nhân bản
	// bền vững: bản sao kết nối lại liên tục không làm ngập topic alert.
	countAlerts := func() int {
		t.Helper()
		var alerts int
		require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
			SELECT count(*) FROM agent_alert_outbox WHERE agent_id = $1 AND kind = 'agent.clone_suspected'`, id.AgentID).Scan(&alerts))
		return alerts
	}
	require.Equal(t, 1, countAlerts())

	// Cảnh báo đã cũ hơn một giờ thì lần từ chối kế tiếp ghi cảnh báo mới, để
	// SOC biết bản sao vẫn còn hoạt động.
	_, ageErr := managementOwnerDB.ExecContext(t.Context(), `
		UPDATE agent_alert_outbox SET occurred_at = occurred_at - interval '61 minutes'
		WHERE agent_id = $1 AND kind = 'agent.clone_suspected'`, id.AgentID)
	require.NoError(t, ageErr)
	require.NoError(t, ticket19Hello(t, conn, id, st, id.InstallID, uuid.NewString(), clone))
	require.Equal(t, 2, countAlerts())
}

// enrollIdentity đăng ký một bản cài mới qua cổng Agent của l với GUID guid,
// giữ khoá riêng để mở phiên bằng chính chứng chỉ được cấp. Trả danh tính
// dùng cho mTLS và yêu cầu đã gửi; Enroll lỗi làm dừng ca thử.
func enrollIdentity(t *testing.T, l *lab, guid string) (agentsim.Identity, *enroll.EnrollRequest) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	in := pendingEnrollInput(t, l.createToken(t, 1), guid)
	in.CsrDer = enrollCSR(t, "KT-05", key) // Thay CSR để khoá riêng nằm trong tay ca thử.
	out, err := l.enrollRaw(t, in)
	require.NoError(t, err)
	return agentsim.Identity{
		AgentID:        out.GetAgentId(),        // Agent ID do Agent Management cấp.
		InstallID:      in.GetInstallId(),       // install_id đã khai khi Enroll.
		CertificateDER: out.GetCertificateDer(), // Chứng chỉ thật đã ghi hồ sơ.
		PrivateKey:     key,                     // Khoá khớp CSR ở trên.
	}, in
}

// machineOf đọc Máy chứa agentID từ database của Agent Management, để gọi
// GetMachine không phải quét danh sách dùng chung giữa các ca song song.
func machineOf(t *testing.T, agentID string) string {
	t.Helper()
	var machineID string
	require.NoError(t, sharedDB.QueryRowContext(t.Context(), `SELECT machine_id FROM agent WHERE agent_id = $1`, agentID).Scan(&machineID))
	return machineID
}

// forgeAgentCertificate ký chứng chỉ Agent bằng chính khoá Agent CA của lab
// (thư mục CA chỉ Agent Management mount), cùng khuôn với chứng chỉ Enroll
// cấp nhưng số sê-ri ngẫu nhiên chưa ghi vào agent_certificate. Mô phỏng
// chứng chỉ có chữ ký hợp lệ mà không có hồ sơ cấp phát khớp.
//
// Tham số: agentID ghi vào URI SAN; installID chỉ gắn vào danh tính trả về.
// Trả danh tính mang khoá riêng mới; lỗi đọc CA hay ký làm dừng ca thử.
func forgeAgentCertificate(t *testing.T, l *lab, agentID, installID string) agentsim.Identity {
	t.Helper()
	readBlock := func(name string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(l.managementConfig.CADir, name))
		require.NoError(t, err)
		block, _ := pem.Decode(data)
		require.NotNil(t, block, name)
		return block.Bytes
	}
	caCert, err := x509.ParseCertificate(readBlock("ca.crt"))
	require.NoError(t, err)
	parsed, err := x509.ParsePKCS8PrivateKey(readBlock("ca.key"))
	require.NoError(t, err)
	caKey, ok := parsed.(*ecdsa.PrivateKey)
	require.True(t, ok, "khoá Agent CA phải là ECDSA")
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	// Số sê-ri 128 bit cộng 1 để luôn dương như RFC 5280 đòi.
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	require.NoError(t, err)
	serial.Add(serial, big.NewInt(1))
	uri, err := url.Parse(enrollcontract.AgentURIPrefix + agentID)
	require.NoError(t, err)
	der, err := x509.CreateCertificate(rand.Reader, &x509.Certificate{
		SerialNumber:          serial,                                         // Không có dòng agent_certificate nào mang số này.
		Subject:               pkix.Name{CommonName: agentID},                 // Tên cho người đọc, như chứng chỉ thật.
		NotBefore:             time.Now().Add(-time.Minute),                   // Đã có hiệu lực để TLS chấp nhận.
		NotAfter:              time.Now().Add(time.Hour),                      // Còn hạn suốt ca thử.
		URIs:                  []*url.URL{uri},                                // Nơi Gateway đọc Agent ID.
		BasicConstraintsValid: true,                                           // Đánh dấu rõ đây không phải CA.
		KeyUsage:              x509.KeyUsageDigitalSignature,                  // Chỉ dùng ký trong bắt tay TLS.
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, // Chỉ dùng ở phía client.
	}, caCert, &key.PublicKey, caKey)
	require.NoError(t, err)
	return agentsim.Identity{AgentID: agentID, InstallID: installID, CertificateDER: der, PrivateKey: key}
}
