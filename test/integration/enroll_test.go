// Package integration chạy test xuyên qua seam chính của Phase 0: cổng agent
// của Agent Gateway. Mỗi test dựng Agent Management và Agent Gateway thật
// trong tiến trình test, với PostgreSQL thật (testcontainers-go), rồi dùng
// client của agent giả lập gọi vào cổng agent, đúng như một agent bên ngoài.
//
// Đây là nơi duy nhất được ghép code của nhiều container (ADR 0001): test
// đóng vai hệ thống hoàn chỉnh. Test chỉ kiểm hành vi nhìn thấy từ bên ngoài:
// mã lỗi, chứng chỉ trả về, dữ liệu agent giả lập lưu lại.
package integration

import (
	"bytes"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"net/url"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	enrollv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/agentmanagementcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// Agent mới đăng ký bằng token hợp lệ: nhận agent_id, chứng chỉ do CA lab ký
// mang URI urn:edr:agent:<agent_id>, dùng để xác thực client, hạn 10 năm.
func TestAgentEnrollsWithValidToken(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 1)

	sim := lab.simConfig(token)
	st := openState(t)
	id, enrolled, err := agentsim.EnsureEnrolled(context.Background(), sim, st)
	if err != nil {
		t.Fatalf("Enroll: %v", err)
	}
	if !enrolled {
		t.Fatal("lần chạy đầu phải Enroll")
	}

	cert, err := x509.ParseCertificate(id.CertificateDER)
	if err != nil {
		t.Fatalf("chứng chỉ trả về không đọc được: %v", err)
	}
	if _, err := cert.Verify(x509.VerifyOptions{
		Roots:     lab.caPool,
		KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}); err != nil {
		t.Fatalf("chứng chỉ không do CA lab ký cho clientAuth: %v", err)
	}
	if len(cert.URIs) != 1 || cert.URIs[0].String() != "urn:edr:agent:"+id.AgentID {
		t.Fatalf("URI trong chứng chỉ = %v, mong đợi urn:edr:agent:%s", cert.URIs, id.AgentID)
	}
	if got := lab.tokenUses(t, token); got != 1 {
		t.Fatalf("used_count = %d sau một lần đăng ký, mong đợi 1", got)
	}
	if _, err := uuid.Parse(id.AgentID); err != nil {
		t.Fatalf("agent_id %q không phải UUID", id.AgentID)
	}
	validity := cert.NotAfter.Sub(cert.NotBefore)
	if validity < 10*365*24*time.Hour || validity > 10*366*24*time.Hour+2*time.Hour {
		t.Fatalf("hạn chứng chỉ = %v, mong đợi khoảng 10 năm (04.3 mục 9.7)", validity)
	}
	// Agent Management lưu agent và chứng chỉ khớp đúng thứ đã trả cho agent.
	stored := lab.storedAgent(t, id.AgentID)
	if stored.installID != id.InstallID || stored.lifecycle != "active" || stored.groupName != "test-"+t.Name() {
		t.Errorf("agent đã lưu: install_id=%s lifecycle=%s nhóm=%s; mong đợi %s, active, test-%s",
			stored.installID, stored.lifecycle, stored.groupName, id.InstallID, t.Name())
	}
	var saved enrollv1.EnrollResponse
	if err := proto.Unmarshal(stored.enrollResponse, &saved); err != nil {
		t.Fatalf("enroll_response đã lưu không đọc được: %v", err)
	}
	if saved.GetAgentId() != id.AgentID || !bytes.Equal(saved.GetCertificateDer(), id.CertificateDER) {
		t.Error("enroll_response đã lưu khác kết quả agent nhận")
	}
	if stored.serialHex != agentmanagementcontract.SerialHex(cert.SerialNumber) || stored.revoked {
		t.Errorf("chứng chỉ đã lưu: serial_hex=%s thu hồi=%v; mong đợi %s, chưa thu hồi",
			stored.serialHex, stored.revoked, agentmanagementcontract.SerialHex(cert.SerialNumber))
	}
	if !stored.notBefore.Equal(cert.NotBefore) || !stored.notAfter.Equal(cert.NotAfter) {
		t.Errorf("hiệu lực đã lưu %v–%v khác chứng chỉ %v–%v", stored.notBefore, stored.notAfter, cert.NotBefore, cert.NotAfter)
	}
}

// Agent giả lập chạy lần hai dùng lại định danh đã lưu, không Enroll nữa:
// token chỉ có một lượt vẫn đủ, vì lần hai không gọi server.
func TestAgentSimReusesSavedIdentity(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	sim := lab.simConfig(lab.createToken(t, 1))
	path := filepath.Join(t.TempDir(), "agent.db")

	first := enrollWithStateFile(t, sim, path)
	second, enrolled := ensureWithStateFile(t, sim, path)
	if enrolled {
		t.Fatal("lần chạy hai lại Enroll; phải dùng định danh đã lưu")
	}
	if second.AgentID != first.AgentID || string(second.CertificateDER) != string(first.CertificateDER) {
		t.Fatal("lần chạy hai trả định danh khác lần đầu")
	}
}

// TestEnrollRetriesAfterLostResponse bỏ phản hồi ở biên nhận gRPC, rồi dùng
// CSR mới từ khoá đã lưu để so byte phản hồi bên Agent nhận với byte đã commit.
func TestEnrollRetriesAfterLostResponse(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 1)
	conn, err := agentsim.DialWithoutCertificate(lab.simConfig(""))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	req := &enrollv1.EnrollRequest{
		Token:     token,            // Lượt duy nhất sẽ hết khi phản hồi đầu mất.
		InstallId: uuid.NewString(), // Bản cài giữ nguyên ID qua các lần gọi.
		CsrDer:    enrollCSR(t, "KT-05", key),
		Host:      &enrollv1.HostInfo{MachineGuid: uuid.NewString(), Hostname: "KT-05"},
	}
	var first []byte
	err = conn.Invoke(ctx, enrollv1.AgentEnrollment_Enroll_FullMethodName, req, &first, grpc.ForceCodec(rawEnrollCodec{discard: true}))
	if err == nil || first != nil || lab.tokenUses(t, token) != 1 {
		t.Fatal("phản hồi đầu phải mất sau khi đúng một lượt đã commit")
	}
	var agentID string
	if err := sharedDB.QueryRowContext(ctx, `SELECT agent_id FROM agent WHERE install_id = $1`, req.GetInstallId()).Scan(&agentID); err != nil {
		t.Fatal(err)
	}
	stored := lab.storedAgent(t, agentID)
	req.CsrDer = enrollCSR(t, "KT-05 sau khi đổi tên", key)
	// GUID chỉ yêu cầu ở lần cài mới. Dữ liệu tự khai không sửa bản cài đã cấp.
	req.Host = nil
	for _, change := range []string{"", "UPDATE enrollment_token SET expires_at = now()", "UPDATE enrollment_token SET revoked_at = now()"} {
		if change != "" {
			if _, err := managementOwnerDB.ExecContext(ctx, change+` WHERE token_id = (SELECT enrolled_with_token_id FROM agent WHERE agent_id = $1)`, agentID); err != nil {
				t.Fatal(err)
			}
		}
		var retried []byte
		if err := conn.Invoke(ctx, enrollv1.AgentEnrollment_Enroll_FullMethodName, req, &retried, grpc.ForceCodec(rawEnrollCodec{})); err != nil {
			t.Fatalf("gửi lại Enroll: %v", err)
		}
		if !bytes.Equal(retried, stored.enrollResponse) {
			t.Fatal("byte Enroll nhận trực tiếp qua gRPC khác byte đã commit")
		}
		var response enrollv1.EnrollResponse
		if err := proto.Unmarshal(retried, &response); err != nil || len(response.GetUninstallSecret()) != 0 {
			t.Fatal("Enroll gửi lại phải đọc được và để trống bí mật mã gỡ")
		}
	}
	if got := lab.tokenUses(t, token); got != 1 {
		t.Fatalf("used_count sau gửi lại = %d, cần 1", got)
	}
}

// enrollCSR ký một CSR có name do ca thử chọn, dùng key của cùng bản cài.
// Không ký được là lỗi dữ liệu thử nên dừng ca thay vì gửi CSR hỏng.
func enrollCSR(t *testing.T, name string, key *ecdsa.PrivateKey) []byte {
	t.Helper()
	data, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: name}, // Đổi tên để hai CSR thành hai yêu cầu khác nhau.
	}, key)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// rawEnrollCodec mã hoá request như Agent bình thường và nhận byte protobuf
// trước khi giải mã. discard mô phỏng Agent mất phản hồi đã gửi từ Gateway.
type rawEnrollCodec struct{ discard bool }

// Name giữ content subtype mà Gateway dùng cho RPC protobuf.
func (rawEnrollCodec) Name() string { return "proto" }

// Marshal mã hoá v là yêu cầu Enroll, trả lỗi protobuf nếu không mã hoá được.
func (rawEnrollCodec) Marshal(v any) ([]byte, error) {
	return proto.Marshal(v.(*enrollv1.EnrollRequest))
}

// Unmarshal sao chép data trước khi gRPC giải phóng buffer, hoặc trả lỗi cho
// Agent nếu ca thử yêu cầu bỏ phản hồi. v là nơi Agent sẽ nhận byte protobuf.
func (c rawEnrollCodec) Unmarshal(data []byte, v any) error {
	if c.discard {
		return errors.New("bỏ phản hồi Enroll đã nhận")
	}
	*v.(*[]byte) = bytes.Clone(data)
	return nil
}

// Token không tồn tại: PERMISSION_DENIED, reason TOKEN_INVALID (06.11).
func TestEnrollRejectsUnknownToken(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	_, _, err := agentsim.EnsureEnrolled(context.Background(), lab.simConfig(unknownToken(t)), openState(t))
	wantEnrollError(t, err, codes.PermissionDenied, "TOKEN_INVALID")
}

// Token đã dùng hết lượt: FAILED_PRECONDITION, reason TOKEN_EXHAUSTED.
func TestEnrollRejectsExhaustedToken(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 1)
	if _, _, err := agentsim.EnsureEnrolled(context.Background(), lab.simConfig(token), openState(t)); err != nil {
		t.Fatalf("lượt đầu: %v", err)
	}
	_, _, err := agentsim.EnsureEnrolled(context.Background(), lab.simConfig(token), openState(t))
	wantEnrollError(t, err, codes.FailedPrecondition, "TOKEN_EXHAUSTED")
}

// Token quá hạn: PERMISSION_DENIED, reason TOKEN_EXPIRED.
func TestEnrollRejectsExpiredToken(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createTokenWithTTL(t, 1, 100*time.Millisecond)
	// Chờ hạn ngắn của fixture qua đi; thao tác quản trị chỉ cấp hạn ở tương lai.
	time.Sleep(100 * time.Millisecond)
	_, _, err := agentsim.EnsureEnrolled(context.Background(), lab.simConfig(token), openState(t))
	wantEnrollError(t, err, codes.PermissionDenied, "TOKEN_EXPIRED")
}

// CSR hỏng hoặc chữ ký sai: INVALID_ARGUMENT, reason INVALID_CSR, và token
// không mất lượt (06.11: kiểm CSR trước giao dịch).
func TestEnrollRejectsInvalidCSRWithoutUsingToken(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 1)

	cases := map[string][]byte{
		"không phải DER": []byte("không phải CSR"),
		"chữ ký sai":     csrWithBrokenSignature(t),
		"khoá P-256":     csrWithCurve(t, elliptic.P256()),
		"khoá RSA":       csrWithRSA(t),
	}
	for name, csr := range cases {
		_, err := lab.enrollRaw(t, &enrollv1.EnrollRequest{
			Token:     token,
			CsrDer:    csr,
			InstallId: uuid.NewString(),
			Host:      &enrollv1.HostInfo{MachineGuid: uuid.NewString(), Hostname: "KT-05"},
		})
		if code, reason := status.Code(err), rpcerr.Reason(err); code != codes.InvalidArgument || reason != "INVALID_CSR" {
			t.Errorf("%s: lỗi = %v %q, mong đợi INVALID_ARGUMENT INVALID_CSR (%v)", name, code, reason, err)
		}
	}

	// Token một lượt vẫn còn nguyên sau các lần CSR hỏng.
	if got := lab.tokenUses(t, token); got != 0 {
		t.Fatalf("used_count = %d sau các lần CSR hỏng, mong đợi 0", got)
	}
	if _, _, err := agentsim.EnsureEnrolled(context.Background(), lab.simConfig(token), openState(t)); err != nil {
		t.Fatalf("token mất lượt vì CSR hỏng: %v", err)
	}
}

// CSR tự khai Subject "CN=admin" và SAN (DNS, URI agent khác): chứng chỉ
// cấp ra chỉ mang agent_id do server chọn (06.11, "Hợp đồng đăng ký").
func TestEnrollIgnoresNamesDeclaredInCSR(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	fake, _ := url.Parse("urn:edr:agent:00000000-0000-0000-0000-000000000001")
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject:  pkix.Name{CommonName: "admin"},
		DNSNames: []string{"agent-gateway"},
		URIs:     []*url.URL{fake},
	}, key)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := lab.enrollRaw(t, &enrollv1.EnrollRequest{
		Token:     lab.createToken(t, 1),
		CsrDer:    csr,
		InstallId: uuid.NewString(),
		Host:      &enrollv1.HostInfo{MachineGuid: uuid.NewString(), Hostname: "KT-05"},
	})
	if err != nil {
		t.Fatalf("Enroll: %v", err)
	}
	cert, err := x509.ParseCertificate(resp.GetCertificateDer())
	if err != nil {
		t.Fatal(err)
	}
	if cert.Subject.CommonName != resp.GetAgentId() || len(cert.DNSNames) != 0 ||
		len(cert.URIs) != 1 || cert.URIs[0].String() != "urn:edr:agent:"+resp.GetAgentId() {
		t.Fatalf("chứng chỉ mang tên agent tự khai: CN=%q DNS=%v URI=%v", cert.Subject.CommonName, cert.DNSNames, cert.URIs)
	}
}

// Nhiều agent khác install_id cùng giành lượt cuối của một token: đúng một
// thành công, còn lại TOKEN_EXHAUSTED, used_count = max_uses (06.11, khoá
// dòng token).
func TestConcurrentEnrollsShareLastTokenUse(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 1)

	const agents = 8
	errs := make(chan error, agents)
	for range agents {
		go func() {
			_, _, err := agentsim.EnsureEnrolled(context.Background(), lab.simConfig(token), openState(t))
			errs <- err
		}()
	}
	succeeded := 0
	for range agents {
		err := <-errs
		switch {
		case err == nil:
			succeeded++
		case rpcerr.Reason(err) != "TOKEN_EXHAUSTED":
			t.Errorf("lỗi = %v, mong đợi TOKEN_EXHAUSTED", err)
		}
	}
	if succeeded != 1 {
		t.Fatalf("%d agent đăng ký thành công bằng token một lượt, mong đợi 1", succeeded)
	}
	if got := lab.tokenUses(t, token); got != 1 {
		t.Fatalf("used_count = %d, mong đợi 1", got)
	}
}

// Agent Management không trả lời: Gateway trả UNAVAILABLE, reason
// SERVER_UNAVAILABLE kèm thời gian chờ, trong hạn chờ 5 giây (06.11).
func TestEnrollReportsServerUnavailableWhenAgentManagementIsDown(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	token := lab.createToken(t, 1)
	lab.stopAgentManagement()

	start := time.Now()
	_, _, err := agentsim.EnsureEnrolled(context.Background(), lab.simConfig(token), openState(t))
	wantEnrollError(t, err, codes.Unavailable, "SERVER_UNAVAILABLE")
	if rpcerr.RetryAfter(err) <= 0 {
		t.Errorf("SERVER_UNAVAILABLE thiếu RetryInfo (%v)", err)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("agent chờ %v mới nhận lỗi, quá hạn chờ của Gateway", elapsed)
	}
}

// Kết nối không chứng chỉ chỉ được gọi Enroll; mở phiên AgentSession/Connect
// bị từ chối (06.1, "Một cổng cho đăng ký, phiên và tải gói").
func TestConnectWithoutCertificateIsRejected(t *testing.T) {
	t.Parallel()
	lab := startLab(t)
	conn, err := agentsim.DialWithoutCertificate(lab.simConfig(""))
	if err != nil {
		t.Fatalf("mở kết nối: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	stream, err := uplinkv1.NewAgentSessionClient(conn).Connect(ctx)
	if err == nil {
		// Lỗi của stream có thể chỉ hiện ở lần nhận đầu tiên.
		_, err = stream.Recv()
	}
	if status.Code(err) != codes.Unauthenticated {
		t.Fatalf("Connect không chứng chỉ: lỗi = %v, mong đợi UNAUTHENTICATED", err)
	}
}

// unknownToken tạo token đúng khuôn dạng ("edrenr_" + 32 byte base64url)
// nhưng chưa từng được tạo trên server, để lỗi đến từ bước tra token chứ
// không từ bước kiểm khuôn dạng.
func unknownToken(t *testing.T) string {
	t.Helper()
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		t.Fatal(err)
	}
	return "edrenr_" + base64.RawURLEncoding.EncodeToString(raw)
}

// wantEnrollError kiểm err là lỗi gRPC với code và reason mong đợi.
func wantEnrollError(t *testing.T, err error, code codes.Code, reason string) {
	t.Helper()
	if err == nil {
		t.Fatalf("Enroll thành công, mong đợi %v %s", code, reason)
	}
	// status.Code tự gỡ lỗi đã bọc bằng %w (grpc-go từ 1.55).
	if got := status.Code(err); got != code {
		t.Errorf("status code = %v, mong đợi %v (%v)", got, code, err)
	}
	if got := rpcerr.Reason(err); got != reason {
		t.Errorf("reason = %q, mong đợi %q (%v)", got, reason, err)
	}
}

// csrWithCurve tạo CSR hợp lệ về chữ ký với khoá ECDSA trên đường cong
// curve, để kiểm server nhận P-384 và từ chối đường cong khác.
func csrWithCurve(t *testing.T, curve elliptic.Curve) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return csrFor(t, key)
}

// csrWithRSA tạo CSR hợp lệ với khoá RSA 2048, loại khoá 06.11 không nhận.
func csrWithRSA(t *testing.T) []byte {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return csrFor(t, key)
}

// csrFor tạo CSR "CN=KT-05" ký bằng key, dạng DER như EnrollRequest.csr_der.
func csrFor(t *testing.T, key crypto.Signer) []byte {
	t.Helper()
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: "KT-05"},
	}, key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

// csrWithBrokenSignature tạo CSR P-384 rồi lật một bit trong chữ ký (bit cuối
// của DER nằm trong chữ ký), nên CSR đọc được nhưng chữ ký không khớp khoá.
func csrWithBrokenSignature(t *testing.T) []byte {
	t.Helper()
	der := csrWithCurve(t, elliptic.P384())
	der[len(der)-1] ^= 0x01
	return der
}

// enrollWithStateFile chạy agent giả lập với tệp trạng thái path và đòi Enroll thành công.
func enrollWithStateFile(t *testing.T, sim agentsim.Config, path string) agentsim.Identity {
	t.Helper()
	id, enrolled := ensureWithStateFile(t, sim, path)
	if !enrolled {
		t.Fatal("lần chạy đầu phải Enroll")
	}
	return id
}

// ensureWithStateFile mở tệp trạng thái, chạy EnsureEnrolled rồi đóng tệp,
// như một lần chạy trọn của tiến trình agent giả lập.
func ensureWithStateFile(t *testing.T, sim agentsim.Config, path string) (agentsim.Identity, bool) {
	t.Helper()
	st, err := agentsim.OpenState(context.Background(), path)
	if err != nil {
		t.Fatalf("mở trạng thái: %v", err)
	}
	defer func() { _ = st.Close() }()
	id, enrolled, err := agentsim.EnsureEnrolled(context.Background(), sim, st)
	if err != nil {
		t.Fatalf("EnsureEnrolled: %v", err)
	}
	return id, enrolled
}

// openState mở một tệp trạng thái agent giả lập mới trong thư mục tạm của test.
func openState(t *testing.T) *agentsim.State {
	t.Helper()
	st, err := agentsim.OpenState(context.Background(), filepath.Join(t.TempDir(), "agent.db"))
	if err != nil {
		t.Fatalf("mở trạng thái: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}
