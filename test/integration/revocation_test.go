package integration

import (
	"context"
	"crypto/elliptic"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"

	amv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	enrollv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
)

// Phiên đang mở của chứng chỉ vừa bị thu hồi nhận SessionClosed CERT_REVOKED
// trong một chu kỳ hỏi danh sách thu hồi (06.11, "Danh sách thu hồi ở
// Gateway"), không kèm thời gian chờ nối lại.
func TestRevocationClosesOpenSession(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, st := enrolledAgent(t, lab, lab.createToken(t, 1))
	session := openSession(t, lab, id, st)

	lab.revoke(t, id.AgentID)
	start := time.Now()
	// Gateway không trả lời heartbeat: Send chờ tới frame kế tiếp, tức
	// SessionClosed khi Gateway thấy thu hồi.
	_, err := session.Send(&uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_Heartbeat{Heartbeat: &uplinkv1.Heartbeat{}}})
	elapsed := time.Since(start)
	var closed *agentsim.SessionClosedError
	if !errors.As(err, &closed) || closed.Reason != uplinkv1.CloseReason_CLOSE_REASON_CERT_REVOKED || closed.RetryAfter != 0 {
		t.Fatalf("phiên sau khi thu hồi: lỗi = %v, mong đợi SessionClosed CERT_REVOKED không thời gian chờ", err)
	}
	// Một chu kỳ hỏi cộng thời gian gọi Agent Management và gửi frame.
	if limit := lab.revocationPoll + time.Second; elapsed > limit {
		t.Fatalf("phiên bị đóng sau %s, quá độ trễ tối đa %s", elapsed, limit)
	}
}

// Chứng chỉ đã thu hồi mở phiên mới thì nhận CERT_REVOKED ngay, không phải
// chờ Gateway hỏi danh sách: Agent Management kiểm trong OpenSession.
func TestRevokedCertificateCannotOpenSession(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, st := enrolledAgent(t, lab, lab.createToken(t, 1))

	lab.revoke(t, id.AgentID)
	_, err := agentsim.OpenSession(context.Background(), lab.simConfig(""), id, st)
	if !errors.Is(err, agentsim.ErrCertRevoked) {
		t.Fatalf("mở phiên ngay sau khi thu hồi: lỗi = %v, mong đợi SessionClosed CERT_REVOKED", err)
	}
}

// Chứng chỉ đã thu hồi tải gói nhận 403 trong một chu kỳ hỏi danh sách; agent
// giả lập báo ErrCertRevoked.
func TestRevokedCertificateCannotDownloadPackage(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))
	cert := id.TLSCertificate()
	client := agentsim.PackageClient(lab.simConfig(""), &cert)
	url := agentsim.PackageURL(lab.simConfig(""), labPackage)
	if resp := getPackage(t, client, url, ""); resp.status != http.StatusOK {
		t.Fatalf("tải gói trước khi thu hồi: %d, mong đợi 200", resp.status)
	}

	lab.revoke(t, id.AgentID)
	waitForRevocation(t, lab, func() bool { return getPackage(t, client, url, "").status == http.StatusForbidden })
	_, err := agentsim.DownloadPackage(context.Background(), lab.simConfig(""), id, labPackage, filepath.Join(t.TempDir(), labPackage.File))
	if !errors.Is(err, agentsim.ErrCertRevoked) {
		t.Fatalf("agent giả lập tải gói sau khi thu hồi: lỗi = %v, mong đợi ErrCertRevoked", err)
	}
}

// Enroll qua kết nối mang chứng chỉ đã thu hồi bị từ chối CERT_REVOKED (06.11,
// "Trình tự Enroll" bước 3): máy bị thu hồi không tự đăng ký lại bằng chính
// kết nối đó, dù token còn lượt. Bước này đứng trước kiểm khuôn dạng, nên
// token sai tiền tố cũng nhận CERT_REVOKED chứ không phải TOKEN_INVALID.
func TestEnrollWithRevokedCertificateIsRejected(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 2)
	id, _ := enrolledAgent(t, lab, token)

	lab.revoke(t, id.AgentID)
	var err error
	waitForRevocation(t, lab, func() bool {
		err = enrollWithCertificate(t, lab, id, token)
		return status.Code(err) == codes.PermissionDenied
	})
	wantEnrollError(t, err, codes.PermissionDenied, "CERT_REVOKED")
	wantEnrollError(t, enrollWithCertificate(t, lab, id, "sai-tien-to"), codes.PermissionDenied, "CERT_REVOKED")
	if uses := lab.tokenUses(t, token); uses != 1 {
		t.Fatalf("token đã dùng %d lượt, mong đợi 1: Enroll bị từ chối không được trừ lượt", uses)
	}
}

// Gateway không làm mới được danh sách thu hồi quá MaxStaleness (Agent
// Management dừng) thì không cho qua chứng chỉ mà nó không còn biết chắc:
// /readyz báo lỗi, tải gói nhận 503, Enroll mang chứng chỉ nhận
// SERVER_UNAVAILABLE ngay cả khi token sai tiền tố (tức trước mọi kiểm tra
// khác). Cùng nhánh certUnknown với lúc chưa nạp danh sách lần đầu.
func TestStaleRevocationListFailsClosed(t *testing.T) {
	t.Parallel()
	lab := startLabWith(t, labOptions{revocationMaxStaleness: 3 * revocationPollForTests})
	id, _ := enrolledAgent(t, lab, lab.createToken(t, 1))
	cert := id.TLSCertificate()
	client := agentsim.PackageClient(lab.simConfig(""), &cert)
	url := agentsim.PackageURL(lab.simConfig(""), labPackage)
	if resp := getPackage(t, client, url, ""); resp.status != http.StatusOK {
		t.Fatalf("tải gói khi danh sách còn hạn: %d, mong đợi 200", resp.status)
	}

	lab.stopAgentManagement()
	deadline := time.Now().Add(3*revocationPollForTests + 2*time.Second)
	for getPackage(t, client, url, "").status != http.StatusServiceUnavailable {
		if time.Now().After(deadline) {
			t.Fatal("tải gói vẫn được phục vụ khi danh sách thu hồi đã quá hạn")
		}
		time.Sleep(50 * time.Millisecond)
	}
	if err := lab.revocations.Ready(context.Background()); err == nil {
		t.Fatal("/readyz vẫn sẵn sàng khi danh sách thu hồi đã quá hạn")
	}
	wantEnrollError(t, enrollWithCertificate(t, lab, id, "sai-tien-to"), codes.Unavailable, "SERVER_UNAVAILABLE")
}

// enrollWithCertificate gọi Enroll qua kết nối mang chứng chỉ của id, như một
// máy đã đăng ký gọi Enroll lại; agent giả lập không bao giờ tự làm vậy.
//
// Tham số:
//   - t:     test đang chạy.
//   - lab:   lab đích.
//   - id:    định danh có chứng chỉ trình lúc bắt tay.
//   - token: token gửi trong yêu cầu (có thể sai tiền tố).
//
// Trả lỗi của Enroll; nil khi thành công.
func enrollWithCertificate(t *testing.T, lab *lab, id agentsim.Identity, token string) error {
	t.Helper()
	cert := id.TLSCertificate()
	conn, err := grpc.NewClient(lab.gatewayAddr, grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
		RootCAs:      lab.caPool,
		ServerName:   "localhost",
		MinVersion:   tls.VersionTLS13,
		Certificates: []tls.Certificate{cert},
	})))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err = enrollv1.NewAgentEnrollmentClient(conn).Enroll(ctx, &enrollv1.EnrollRequest{
		Token:     token,
		CsrDer:    csrWithCurve(t, elliptic.P384()),
		InstallId: id.InstallID,
	})
	return err
}

// Gateway đi hết các trang của ListRevokedCertificates trong một lần làm
// mới: mười chứng chỉ thu hồi cùng lúc, Gateway xin một dòng mỗi trang, và cả
// mười bị từ chối tải gói trong khoảng hai chu kỳ hỏi. Gateway chỉ đọc một
// trang mỗi lần làm mới thì phải mất mười chu kỳ.
func TestGatewayLoadsEveryRevocationPage(t *testing.T) {
	t.Parallel()
	const agents = 10
	lab := startLabWith(t, labOptions{revocationPageSize: 1})
	token := lab.createToken(t, agents)
	var ids []agentsim.Identity
	for range agents {
		id, _ := enrolledAgent(t, lab, token)
		ids = append(ids, id)
	}
	url := agentsim.PackageURL(lab.simConfig(""), labPackage)
	for _, id := range ids {
		lab.revoke(t, id.AgentID)
	}
	deadline := time.Now().Add(2*lab.revocationPoll + 500*time.Millisecond)
	for i, id := range ids {
		cert := id.TLSCertificate()
		client := agentsim.PackageClient(lab.simConfig(""), &cert)
		for getPackage(t, client, url, "").status != http.StatusForbidden {
			if time.Now().After(deadline) {
				t.Fatalf("chứng chỉ thứ %d chưa bị từ chối sau hai chu kỳ hỏi danh sách thu hồi", i+1)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}

// Agent giả lập nhận CERT_REVOKED thì dừng và ghi lại: lần chạy sau dừng ngay
// với ErrCertRevoked mà không nối Gateway (không thử lại vô hạn).
func TestAgentSimStopsAfterRevocation(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	path := filepath.Join(t.TempDir(), "agent.db")
	report := runKT05WithStateFile(t, lab.simConfig(lab.createToken(t, 1)), path)

	lab.revoke(t, report.AgentID)
	runKT05 := func() error {
		st, err := agentsim.OpenState(context.Background(), path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = st.Close() }()
		_, err = agentsim.RunKT05(context.Background(), lab.simConfig(""), st, kt05Seed)
		return err
	}
	if err := runKT05(); !errors.Is(err, agentsim.ErrCertRevoked) {
		t.Fatalf("KT-05 sau khi thu hồi: lỗi = %v, mong đợi ErrCertRevoked", err)
	}
	// Gateway dừng hẳn: nếu agent giả lập còn nối lại thì lỗi sẽ là lỗi kết
	// nối, không phải ErrCertRevoked.
	lab.stopGateway()
	if err := runKT05(); !errors.Is(err, agentsim.ErrCertRevoked) {
		t.Fatalf("KT-05 lần sau: lỗi = %v, mong đợi ErrCertRevoked mà không nối Gateway", err)
	}
}

// ListRevokedCertificates theo trang trả đủ, tăng dần, has_more đúng; gọi tiếp
// từ last_seq không sót dòng (06.11, "Ca kiểm thử").
func TestListRevokedCertificatesPages(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 3)
	want := map[string]bool{}
	var firstSeq int64
	for range 3 {
		id, _ := enrolledAgent(t, lab, token)
		leaf, err := x509.ParseCertificate(id.CertificateDER)
		if err != nil {
			t.Fatal(err)
		}
		// Thu hồi theo số sê-ri, đường còn lại của lệnh "cert revoke".
		out, err := agentmanagement.RevokeCertificates(context.Background(), sharedDB,
			agentmanagement.RevokeSpec{SerialHex: agentmanagementcontract.SerialHex(leaf.SerialNumber), RequestedBy: "cli:0"})
		if err != nil || len(out.Certificates) != 1 {
			t.Fatalf("thu hồi: %v", err)
		}
		revoked := out.Certificates
		want[revoked[0].SerialHex] = true
		if firstSeq == 0 {
			firstSeq = revoked[0].RevocationSeq
		}
	}

	// Trang một dòng, bắt đầu ngay trước chứng chỉ đầu. Database dùng chung
	// với test chạy song song, nên trang có thể có chứng chỉ của test khác:
	// chỉ đòi đủ ba chứng chỉ của test này và thứ tự tăng dần.
	client := amv1.NewAgentManagementServiceClient(lab.agentManagement)
	after := firstSeq - 1
	for {
		page, err := client.ListRevokedCertificates(context.Background(),
			&amv1.ListRevokedCertificatesRequest{AfterSeq: after, PageSize: 1})
		if err != nil {
			t.Fatalf("ListRevokedCertificates: %v", err)
		}
		if n := len(page.GetCertificates()); n > 1 || (n == 0 && page.GetHasMore()) {
			t.Fatalf("trang %d dòng, has_more = %v", n, page.GetHasMore())
		}
		for _, c := range page.GetCertificates() {
			if c.GetRevocationSeq() <= after || c.GetRevocationSeq() != page.GetLastSeq() {
				t.Fatalf("revocation_seq %d sau mốc %d, last_seq %d", c.GetRevocationSeq(), after, page.GetLastSeq())
			}
			delete(want, c.GetSerialHex())
		}
		after = page.GetLastSeq()
		if !page.GetHasMore() {
			break
		}
	}
	if len(want) != 0 {
		t.Fatalf("đi hết các trang vẫn thiếu %d chứng chỉ vừa thu hồi", len(want))
	}
}

// waitForRevocation chờ Gateway thấy thu hồi, tối đa một chu kỳ hỏi danh
// sách cộng một giây, rồi báo đỏ nếu quá.
//
// Tham số:
//   - t:    test đang chạy.
//   - lab:  lab có chu kỳ hỏi revocationPoll.
//   - done: kiểm điều kiện (ví dụ tải gói nhận 403); gọi lặp mỗi 50 ms.
func waitForRevocation(t *testing.T, lab *lab, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(lab.revocationPoll + time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatalf("Gateway chưa thấy thu hồi sau %s", lab.revocationPoll+time.Second)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
