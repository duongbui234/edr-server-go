package integration

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Năm điều kiện mTLS của việc 0.2 (kế hoạch, Phase 0; 06.1 "Một cổng cho đăng
// ký, phiên và tải gói"), chạy trên một lab, một cổng. Mỗi điều kiện còn có
// test riêng kiểm kỹ hơn; test này là bằng chứng gom đủ năm điều kiện cho kế
// hoạch dẫn tới.
func TestTask02MTLSConditions(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 2)

	t.Run("1 không chứng chỉ chỉ gọi được Enroll", func(t *testing.T) {
		// Enroll qua kết nối không chứng chỉ thành công…
		enrolledAgent(t, lab, token)
		// …nhưng Connect và tải gói trên cùng kiểu kết nối bị từ chối.
		conn, err := agentsim.DialWithoutCertificate(lab.simConfig(""))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = conn.Close() })
		ctx, cancel := context.WithTimeout(context.Background(), sessionTimeout)
		defer cancel()
		stream, err := uplinkv1.NewAgentSessionClient(conn).Connect(ctx)
		if err == nil {
			_, err = stream.Recv()
		}
		if status.Code(err) != codes.Unauthenticated {
			t.Fatalf("Connect không chứng chỉ: %v, mong đợi UNAUTHENTICATED", err)
		}
		resp := getPackage(t, agentsim.PackageClient(lab.simConfig(""), nil), agentsim.PackageURL(lab.simConfig(""), labPackage), "")
		if resp.status != http.StatusUnauthorized {
			t.Fatalf("tải gói không chứng chỉ: %d, mong đợi 401", resp.status)
		}
	})

	id, st := enrolledAgent(t, lab, token)

	t.Run("2 chứng chỉ CA lab mở được phiên, agent_id lấy từ chứng chỉ", func(t *testing.T) {
		session := openSession(t, lab, id, st)
		enqueueKT05(t, st)
		if _, err := session.Flush(context.Background()); err != nil {
			t.Fatalf("Flush: %v", err)
		}
		session.Close()
		// Mốc khoá theo agent_id Gateway đọc từ URI của chứng chỉ; HelloResult
		// của phiên sau báo đúng mốc đó.
		if acked := helloTelemetry(t, lab, id, st); acked != 3 {
			t.Fatalf("HelloResult của agent %s báo mốc %d, mong đợi 3", id.AgentID, acked)
		}
	})

	t.Run("3 chứng chỉ không do CA lab ký bị từ chối khi bắt tay", func(t *testing.T) {
		otherLab := startLab(t)
		foreign, foreignState := enrolledAgent(t, otherLab, otherLab.createToken(t, 1))
		_, err := agentsim.OpenSession(context.Background(), lab.simConfig(""), foreign, foreignState)
		if status.Code(err) != codes.Unavailable {
			t.Fatalf("chứng chỉ CA lạ: %v, mong đợi UNAVAILABLE do bắt tay thất bại", err)
		}
		// UNAVAILABLE còn có thể do lỗi nối khác; nối TLS thô và ép gửi
		// chứng chỉ để thấy chính Gateway gửi cảnh báo TLS (alert). Ở TLS
		// 1.3 client xong bắt tay trước khi server kiểm chứng chỉ client,
		// nên cảnh báo hiện ở lần đọc đầu tiên.
		cert := foreign.TLSCertificate()
		conn, err := tls.Dial("tcp", lab.gatewayAddr, &tls.Config{
			RootCAs:    lab.caPool,
			ServerName: "localhost",
			MinVersion: tls.VersionTLS13,
			NextProtos: []string{"h2"},
			// Ép gửi chứng chỉ bất kể CA Gateway liệt kê.
			GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &cert, nil },
		})
		if err == nil {
			_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			_, err = conn.Read(make([]byte, 1))
			_ = conn.Close()
		}
		// Go không công khai kiểu của cảnh báo nhận từ phía kia
		// (tls.AlertError chỉ dành cho cảnh báo tự gửi), nên so theo thông
		// điệp: "remote error" là cảnh báo Gateway gửi, "unknown certificate
		// authority" là lý do: chứng chỉ không do CA lab ký.
		if err == nil || !strings.Contains(err.Error(), "remote error: tls: unknown certificate authority") {
			t.Fatalf("chứng chỉ CA lạ, nối TLS thô: lỗi = %v, mong đợi cảnh báo TLS unknown_ca từ Gateway", err)
		}
	})

	t.Run("5 tải gói có Range trên cùng cổng", func(t *testing.T) {
		cert := id.TLSCertificate()
		resp := getPackage(t, agentsim.PackageClient(lab.simConfig(""), &cert), agentsim.PackageURL(lab.simConfig(""), labPackage), "bytes=100-199")
		if resp.status != http.StatusPartialContent || !bytes.Equal(resp.body, lab.packages.bytes[100:200]) {
			t.Fatalf("Range bytes=100-199: %d, %d byte; mong đợi 206 và đúng 100 byte", resp.status, len(resp.body))
		}
	})

	// Điều kiện 4 chạy sau cùng vì nó thu hồi chứng chỉ mà điều kiện 2 và 5
	// dùng. Kiểm cả ba đường: phiên (đang mở và mới), tải gói, Enroll.
	t.Run("4 chứng chỉ đã thu hồi nhận CERT_REVOKED", func(t *testing.T) {
		session := openSession(t, lab, id, st)
		lab.revoke(t, id.AgentID)
		// Phiên đang mở bị đóng khi Gateway hỏi danh sách lần kế tiếp, nên
		// sau dòng này tải gói và Enroll cũng thấy thu hồi.
		_, err := session.Send(&uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_Heartbeat{Heartbeat: &uplinkv1.Heartbeat{}}})
		if !errors.Is(err, agentsim.ErrCertRevoked) {
			t.Fatalf("phiên đang mở sau khi thu hồi: %v, mong đợi SessionClosed CERT_REVOKED", err)
		}
		if _, err := agentsim.OpenSession(context.Background(), lab.simConfig(""), id, st); !errors.Is(err, agentsim.ErrCertRevoked) {
			t.Fatalf("phiên mới sau khi thu hồi: %v, mong đợi SessionClosed CERT_REVOKED", err)
		}
		cert := id.TLSCertificate()
		resp := getPackage(t, agentsim.PackageClient(lab.simConfig(""), &cert), agentsim.PackageURL(lab.simConfig(""), labPackage), "")
		if resp.status != http.StatusForbidden {
			t.Fatalf("tải gói sau khi thu hồi: %d, mong đợi 403", resp.status)
		}
		wantEnrollError(t, enrollWithCertificate(t, lab, id, token), codes.PermissionDenied, "CERT_REVOKED")
	})
}
