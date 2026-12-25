package integration

import (
	"context"
	"crypto/tls"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// TestEnrollmentRateDefault gửi 61 bản cài mới qua cổng TLS từ cùng IP.
// Lượt bị chặn phải giữ nguyên lượt token và báo khi nào gọi lại được.
func TestEnrollmentRateDefault(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	seed := *l
	seed.gatewayAddr, _ = serveLabGateway(t, l.gatewayOptions) // Máy gốc vào qua bản Gateway khác.
	pending, _, _ := seedRatePending(t, &seed)
	token := l.createToken(t, 61)
	for i := 1; i <= 60; i++ {
		resp, err := l.enrollRaw(t, pendingEnrollInput(t, token, uuid.NewString()))
		if err != nil || resp.GetAgentId() == "" {
			t.Fatalf("bản cài mới thứ %d: %v", i, err)
		}
		if i == 30 || i == 60 {
			setPollDue(t, pending, "5 seconds")
			_, err := l.enrollRaw(t, pending)
			wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
		}
	}
	resp, err := l.enrollRaw(t, pendingEnrollInput(t, token, uuid.NewString()))
	if resp.GetAgentId() != "" {
		t.Fatal("lượt thứ 61 nhận danh tính")
	}
	wantEnrollError(t, err, codes.ResourceExhausted, "RATE_LIMITED")
	if wait := rpcerr.RetryAfter(err); wait <= 0 || wait > time.Minute {
		t.Fatalf("RetryInfo ở lượt thứ 61: %s", wait)
	}
	if got := l.tokenUses(t, token); got != 60 {
		t.Fatalf("token đã mất %d lượt, cần 60", got)
	}
}

// TestEnrollmentRateSeparateBudgets kiểm giới hạn tuỳ chỉnh từ ba IP thật,
// nhận sai một dữ kiện và kiểm tổng lượt kể cả lượt hỏi khớp hồ sơ. Tổng 16
// cho mỗi IP trần 8 lượt: đủ cho tám lượt của IP đầu, và chỉ IP thứ ba (chưa
// tiêu lượt nào) mới chạm hạn mức tổng trước trần của chính nó.
func TestEnrollmentRateSeparateBudgets(t *testing.T) {
	t.Parallel()
	logFile, err := os.Create(filepath.Join(t.TempDir(), "enroll.log"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = logFile.Close() })
	l := startLabWith(t, labOptions{log: slog.New(slog.NewTextHandler(logFile, nil))})
	pending, original, seed := seedRatePending(t, l)
	issued := pendingEnrollInput(t, seed, uuid.NewString())
	if _, err := l.enrollRaw(t, issued); err != nil {
		t.Fatal(err)
	}
	opts := l.gatewayOptions
	opts.EnrollPerIPPerMinute = 1
	opts.EnrollTotalPerMinute = 16 // Trần mỗi IP = 16/2 = 8 lượt.
	l.gatewayAddr, _ = serveLabGateway(t, opts)
	const proxyIP = "127.0.0.1"
	// Một hạn cho tổng mọi lời gọi bên dưới, chừa chỗ cho máy thiếu CPU. Phải
	// dưới 50 giây: lượt đầu còn nằm trong cửa sổ trượt một phút thì RetryInfo
	// cuối bài mới lớn hơn 10 giây như phép kiểm cần.
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	first := rateClient(t, l, proxyIP)
	otherIP := rateClient(t, l, "127.0.0.2")
	if _, err := first.Enroll(ctx, pendingEnrollInput(t, seed, uuid.NewString())); err != nil {
		t.Fatal(err)
	}
	wrongKey, wrongToken := proto.CloneOf(pending), proto.CloneOf(pending)
	wrongID, wrongSignature := proto.CloneOf(pending), proto.CloneOf(pending)
	wrongKey.CsrDer = pendingEnrollInput(t, seed, uuid.NewString()).GetCsrDer()
	wrongToken.Token = l.createToken(t, 1)
	wrongID.InstallId = uuid.NewString()
	wrongSignature.CsrDer[len(wrongSignature.CsrDer)-1] ^= 1 // Giữ SPKI, làm hỏng chữ ký CSR.
	for _, req := range []*enroll.EnrollRequest{wrongKey, wrongToken, wrongID, wrongSignature, issued} {
		// Header giả IP khác không đổi địa chỉ TCP mà Gateway quan sát.
		_, err := first.Enroll(metadata.AppendToOutgoingContext(ctx, "x-forwarded-for", "127.0.0.2"), req)
		wantEnrollError(t, err, codes.ResourceExhausted, "RATE_LIMITED")
	}
	setPollDue(t, pending, "5 seconds")
	_, err = first.Enroll(ctx, pending)
	wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
	_, err = first.Enroll(ctx, pending)
	wantEnrollError(t, err, codes.ResourceExhausted, "RATE_LIMITED")
	if wait := rpcerr.RetryAfter(err); wait <= 0 || wait > 10*time.Second {
		t.Fatalf("RetryInfo của hồ sơ: %s", wait)
	}
	if _, err := otherIP.Enroll(ctx, pendingEnrollInput(t, seed, uuid.NewString())); err != nil {
		t.Fatalf("IP khác bị dùng chung hạn mức IP: %v", err)
	}
	// IP đầu đã tiêu 8 lượt (có 2 lượt hỏi), IP thứ hai 1 lượt. Bảy bản cài
	// mới nữa từ IP thứ hai bị giới hạn theo IP nhưng vẫn tính vào trần của
	// IP đó và hạn mức tổng: tổng lên đủ 16, IP thứ hai vừa đúng trần 8.
	for range 7 {
		_, err := otherIP.Enroll(ctx, pendingEnrollInput(t, seed, uuid.NewString()))
		wantEnrollError(t, err, codes.ResourceExhausted, "RATE_LIMITED")
	}
	// IP thứ ba chưa tiêu lượt nào nên qua trần IP; lượt hỏi đã tới mốc của
	// nó chỉ còn bị hạn mức tổng chặn. Nếu lượt hỏi không tính vào tổng thì
	// tổng mới là 13 và lượt này lọt qua.
	thirdIP := rateClient(t, l, "127.0.0.3")
	setPollDue(t, pending, "5 seconds")
	_, err = thirdIP.Enroll(ctx, pending)
	wantEnrollError(t, err, codes.ResourceExhausted, "RATE_LIMITED")
	if wait := rpcerr.RetryAfter(err); wait <= 10*time.Second || wait > time.Minute {
		t.Fatalf("RetryInfo của hạn mức tổng: %s", wait)
	}
	if l.tokenUses(t, seed) != 4 || l.tokenUses(t, wrongToken.GetToken()) != 0 {
		t.Fatal("lượt bị giới hạn hoặc lượt hỏi đã mất token")
	}
	if response, err := first.Enroll(ctx, original); response.GetAgentId() != "" || rpcerr.Reason(err) != "RATE_LIMITED" {
		t.Fatalf("kết quả đã commit phải chịu giới hạn: %v", err)
	}
	logs, err := os.ReadFile(logFile.Name())
	if err != nil || !strings.Contains(string(logs), "Enroll thành công") {
		t.Fatalf("không đọc được bằng chứng Enroll đã ghi log: %v", err)
	}
	if strings.Contains(string(logs), seed) || strings.Contains(string(logs), wrongToken.GetToken()) {
		t.Fatal("log chứa token đăng ký")
	}
}

// TestEnrollmentPollAcrossGateways cho hai cổng TLS cùng hỏi khi tới mốc
// và đọc trạng thái vừa đổi qua đúng ID do ClassifyEnrollment trả.
func TestEnrollmentPollAcrossGateways(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	other := *l
	other.gatewayAddr, _ = serveLabGateway(t, l.gatewayOptions)
	pending, _, token := seedRatePending(t, l)
	// Một hạn cho tổng hơn hai mươi lời gọi bên dưới, chỉ để dừng khi có lời
	// gọi treo. Máy rảnh chạy hết trong nửa giây, nhưng khi cả gói chạy song
	// song trên máy thiếu CPU thì tổng vượt 10 giây dù từng lời gọi vẫn xong.
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	management := am.NewAgentManagementServiceClient(l.agentManagement)
	classification, err := management.ClassifyEnrollment(ctx, &am.ClassifyEnrollmentRequest{Request: pending})
	if err != nil || classification.GetPendingRequestId() == "" {
		t.Fatalf("không phân loại được hồ sơ đang chờ: %v", err)
	}
	id := classification.GetPendingRequestId()
	admin, actor := pendingAdmin(t, l)
	read := &am.GetEnrollmentRequestRequest{Actor: actor, RequestId: id}
	begin, err := admin.GetEnrollmentRequest(ctx, read)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		age  string
		wait time.Duration
	}{{"5 seconds", 10 * time.Second}, {"1 minute", 30 * time.Second}, {"5 minutes", time.Minute}} {
		setPollDue(t, pending, tc.age)
		outcomes := make(chan error, 2)
		for _, gw := range []*lab{l, &other} {
			go func() {
				_, err := gw.enrollRaw(t, pending)
				outcomes <- err
			}()
		}
		allowed := 0
		for range 2 {
			err := <-outcomes
			wait := rpcerr.RetryAfter(err)
			if rpcerr.Reason(err) == "APPROVAL_PENDING" {
				wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
				allowed++
				if wait != tc.wait {
					t.Fatalf("tuổi %s, RetryInfo %s, muốn %s", tc.age, wait, tc.wait)
				}
			} else {
				wantEnrollError(t, err, codes.ResourceExhausted, "RATE_LIMITED")
				if wait <= 0 || wait >= tc.wait {
					t.Fatalf("lượt hỏi sớm có RetryInfo %s, cần nhỏ hơn %s", wait, tc.wait)
				}
			}
		}
		if allowed != 1 {
			t.Fatalf("hai Gateway cho qua %d lượt hỏi, muốn 1", allowed)
		}
	}
	end, err := admin.GetEnrollmentRequest(ctx, read)
	if err != nil || !proto.Equal(begin.GetRequest().GetExpiresAt(), end.GetRequest().GetExpiresAt()) {
		t.Fatalf("hỏi lại làm đổi hạn gốc: %v", err)
	}
	if _, err := admin.RejectEnrollmentRequest(ctx, &am.RejectEnrollmentRequestRequest{
		Actor: actor, RequestId: id, ExpectedAgentId: begin.GetRequest().GetPrevious().GetAgentId(),
	}); err != nil {
		t.Fatal(err)
	}
	pinned := &am.EnrollRequest{Request: pending, PendingRequestId: id}
	_, err = management.Enroll(ctx, pinned)
	wantEnrollError(t, err, codes.PermissionDenied, "APPROVAL_REJECTED")
	pinned.Request = pendingEnrollInput(t, token, uuid.NewString())
	_, err = management.Enroll(ctx, pinned)
	wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_STALE")
	if l.tokenUses(t, token) != 1 {
		t.Fatal("nhánh đã phân loại cấp mới hoặc mất lượt token")
	}
	expiring, _, expiryToken := seedRatePending(t, l)
	classification, err = management.ClassifyEnrollment(ctx, &am.ClassifyEnrollmentRequest{Request: expiring})
	if err != nil || classification.GetPendingRequestId() == "" {
		t.Fatalf("phân loại trước khi hết hạn: %v", err)
	}
	if _, err := managementOwnerDB.ExecContext(ctx, `
		UPDATE enrollment_request SET created_at = clock_timestamp() - interval '25 hours',
		       expires_at = clock_timestamp() - interval '1 hour'
		WHERE request_id = $1`, classification.GetPendingRequestId()); err != nil {
		t.Fatal(err)
	}
	// Hết hạn có hiệu lực ngay cả khi next_poll_at vẫn còn ở tương lai.
	_, err = management.Enroll(ctx, &am.EnrollRequest{Request: expiring, PendingRequestId: classification.GetPendingRequestId()})
	wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_EXPIRED")
	if l.tokenUses(t, expiryToken) != 1 {
		t.Fatal("hồ sơ hết hạn đã mất lượt token")
	}
	approving, _, approvalToken := seedRatePending(t, l)
	classification, err = management.ClassifyEnrollment(ctx, &am.ClassifyEnrollmentRequest{Request: approving})
	if err != nil || classification.GetPendingRequestId() == "" {
		t.Fatalf("phân loại trước khi duyệt: %v", err)
	}
	read.RequestId = classification.GetPendingRequestId()
	before, err := admin.GetEnrollmentRequest(ctx, read)
	if err != nil {
		t.Fatal(err)
	}
	decision, err := admin.ApproveEnrollmentRequest(ctx, &am.ApproveEnrollmentRequestRequest{
		Actor: actor, RequestId: read.GetRequestId(), ExpectedAgentId: before.GetRequest().GetPrevious().GetAgentId(),
	})
	if err != nil {
		t.Fatal(err)
	}
	granted, err := management.Enroll(ctx, &am.EnrollRequest{Request: approving, PendingRequestId: read.GetRequestId()})
	if err != nil || granted.GetResponse().GetAgentId() != decision.GetRequest().GetIssuedAgentId() {
		t.Fatalf("lượt đã phân loại không trả đúng danh tính vừa duyệt: %v", err)
	}
	replayed, err := other.enrollRaw(t, approving)
	if err != nil || !proto.Equal(replayed, granted.GetResponse()) || l.tokenUses(t, approvalToken) != 2 {
		t.Fatalf("gửi lại sau khi duyệt phải nhận đúng kết quả đã cấp: %v", err)
	}
}

// seedRatePending tạo một Máy và một bản cài cùng GUID chờ duyệt qua l.
// Trả hồ sơ đầu vào của hai bản cài và token dùng chung cho test.
func seedRatePending(t *testing.T, l *lab) (pending, original *enroll.EnrollRequest, token string) {
	t.Helper()
	token = l.createToken(t, 10)
	guid := uuid.NewString()
	original = pendingEnrollInput(t, token, guid)
	if _, err := l.enrollRaw(t, original); err != nil {
		t.Fatal(err)
	}
	pending = pendingEnrollInput(t, token, guid)
	_, err := l.enrollRaw(t, pending)
	wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
	return pending, original, token
}

// setPollDue chỉnh giờ tạo và nhịp đã lưu cho đúng hồ sơ của req. Giữ
// nguyên expires_at để test nhanh các biên theo age mà không chờ thực.
func setPollDue(t *testing.T, req *enroll.EnrollRequest, age string) {
	t.Helper()
	if _, err := managementOwnerDB.ExecContext(t.Context(), `
		UPDATE enrollment_request SET created_at = clock_timestamp() - $2::interval,
		       next_poll_at = clock_timestamp() WHERE install_id = $1`, req.GetInstallId(), age); err != nil {
		t.Fatal(err)
	}
}

// rateClient dùng IP nguồn thật localIP để mở kết nối tới Gateway của l.
// Dùng Agent CA của lab, và dừng test nếu không tạo được client.
func rateClient(t *testing.T, l *lab, localIP string) enroll.AgentEnrollmentClient {
	t.Helper()
	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(localIP)}}
	conn, err := grpc.NewClient(l.gatewayAddr,
		grpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{RootCAs: l.caPool, MinVersion: tls.VersionTLS13})),
		grpc.WithContextDialer(func(ctx context.Context, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp", addr)
		}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return enroll.NewAgentEnrollmentClient(conn)
}
