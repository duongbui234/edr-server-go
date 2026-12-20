package integration

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// TestEnrollmentConflictWaits kiểm hành vi quan sát qua cổng Agent thật
// khi cài lại KT-05 trên cùng Máy, kể cả khi chưa từng mở phiên.
func TestEnrollmentConflictWaits(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	token := l.createToken(t, 3)
	guid := uuid.NewString()
	first := pendingEnrollInput(t, token, guid)
	original, err := l.enrollRaw(t, first)
	if err != nil {
		t.Fatal(err)
	}
	second := pendingEnrollInput(t, token, guid)
	response, err := l.enrollRaw(t, second)
	wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
	if response.GetAgentId() != "" || l.tokenUses(t, token) != 1 {
		t.Fatal("bản cài chờ đã nhận danh tính hoặc mất lượt")
	}
	var hasDeadline, hasRetry bool
	for _, detail := range status.Convert(err).Details() {
		switch d := detail.(type) {
		case *errdetails.ErrorInfo:
			hasDeadline = d.GetMetadata()["expires_at"] != ""
		case *errdetails.RetryInfo:
			hasRetry = d.GetRetryDelay().GetSeconds() == 10
		}
	}
	if !hasDeadline || !hasRetry {
		t.Fatal("thiếu hạn chờ hoặc nhịp hỏi ban đầu")
	}
	again, err := l.enrollRaw(t, first)
	if err != nil || again.GetAgentId() != original.GetAgentId() {
		t.Fatalf("bản cài cũ không lấy lại được danh tính: %v", err)
	}
	other, err := l.enrollRaw(t, pendingEnrollInput(t, token, uuid.NewString()))
	if err != nil || other.GetAgentId() == original.GetAgentId() {
		t.Fatalf("Máy cùng hostname, khác GUID không đăng ký được: %v", err)
	}
}

// TestEnrollmentConflictDecision đối chiếu hai nhóm qua RPC quản trị mTLS.
// Yêu cầu lặp từ Agent và lệnh từ chối lặp chỉ có một kết quả được lưu.
func TestEnrollmentConflictDecision(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	admin, actor := pendingAdmin(t, l)
	groups := make([]string, 2)
	tokens := make([]string, 2)
	for i := range groups {
		group, err := admin.CreateAgentGroup(ctx, &am.CreateAgentGroupRequest{Actor: actor, Name: "KT-05 " + uuid.NewString()})
		if err != nil {
			t.Fatal(err)
		}
		groups[i] = group.GetGroup().GetGroupId()
		token, err := admin.CreateEnrollmentToken(ctx, &am.CreateEnrollmentTokenRequest{
			Actor: actor, GroupId: groups[i], ExpiresAt: timestamppb.New(time.Now().Add(time.Hour)), MaxUses: 2,
		})
		if err != nil {
			t.Fatal(err)
		}
		tokens[i] = token.GetEnrollmentToken()
	}
	guid := uuid.NewString()
	original, err := l.enrollRaw(t, pendingEnrollInput(t, tokens[0], guid))
	if err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	in := pendingEnrollInput(t, tokens[1], guid)
	in.CsrDer = enrollCSR(t, "lần đầu", key)
	replay := proto.CloneOf(in)
	replay.CsrDer = enrollCSR(t, "CSR mới cùng khoá", key)
	// Cả hai lời gọi đều đi qua cùng cổng thật, với hai CSR hợp lệ khác nhau.
	outcomes := make(chan error, 2)
	for _, req := range []*enroll.EnrollRequest{in, replay} {
		go func() {
			_, err := l.enrollRaw(t, req)
			outcomes <- err
		}()
	}
	var deadline string
	var limitedCalls int
	for range 2 {
		err := <-outcomes
		if rpcerr.Reason(err) == "RATE_LIMITED" {
			wantEnrollError(t, err, codes.ResourceExhausted, "RATE_LIMITED")
			limitedCalls++
			continue
		}
		wantEnrollError(t, err, codes.FailedPrecondition, "APPROVAL_PENDING")
		for _, detail := range status.Convert(err).Details() {
			if info, ok := detail.(*errdetails.ErrorInfo); ok {
				seen := info.GetMetadata()["expires_at"]
				if seen == "" || (deadline != "" && deadline != seen) {
					t.Fatal("hai lần gọi phải cùng hạn ban đầu")
				}
				deadline = seen
			}
		}
	}
	if limitedCalls != 1 || deadline == "" {
		t.Fatal("một lời gọi phải nhận hạn ban đầu và lời gọi còn lại phải bị giới hạn nhịp hỏi")
	}
	list, err := admin.ListEnrollmentRequests(ctx, &am.ListEnrollmentRequestsRequest{Actor: actor, Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	var request *am.EnrollmentRequest
	for _, item := range list.GetItems() {
		if item.GetIncoming().GetInstallId() == in.GetInstallId() {
			if request != nil {
				t.Fatal("hai lời gọi đã tạo hai hồ sơ")
			}
			request = item
		}
	}
	if request == nil || request.GetPrevious().GetAgentId() != original.GetAgentId() ||
		request.GetPrevious().GetGroup().GetGroupId() != groups[0] || request.GetIncoming().GetGroup().GetGroupId() != groups[1] ||
		request.GetExpiresAt().AsTime().Sub(request.GetCreatedAt().AsTime()) != 24*time.Hour ||
		request.GetConflictReason() != "MACHINE_GUID_CONFLICT" {
		t.Fatal("hồ sơ thiếu bản cài cần thay, hai nhóm, lý do hoặc hạn gốc")
	}
	filter := &am.ListEnrollmentRequestsRequest{Actor: actor, MachineId: request.GetMachineId()}
	limited := proto.CloneOf(actor)
	limited.AllGroups, limited.GroupIds = false, groups[:1]
	filter.Actor = limited
	scoped, err := admin.ListEnrollmentRequests(ctx, filter)
	if err != nil || len(scoped.GetItems()) != 0 {
		t.Fatalf("danh sách lộ hồ sơ ngoài phạm vi: %v", err)
	}
	get := &am.GetEnrollmentRequestRequest{Actor: limited, RequestId: request.GetRequestId()}
	if _, err := admin.GetEnrollmentRequest(ctx, get); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("đọc ngoài phạm vi: %v", err)
	}
	get.Actor = actor
	if _, err := am.NewAgentAdministrationServiceClient(l.agentManagement).GetEnrollmentRequest(ctx, get); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("Agent Gateway đọc hồ sơ quản trị: %v", err)
	}
	reject := &am.RejectEnrollmentRequestRequest{Actor: limited, RequestId: request.GetRequestId(), ExpectedAgentId: original.GetAgentId()}
	if _, err := admin.RejectEnrollmentRequest(ctx, reject); status.Code(err) != codes.PermissionDenied {
		t.Fatalf("từ chối ngoài phạm vi: %v", err)
	}
	reject.Actor = actor
	for range 2 {
		rejected, err := admin.RejectEnrollmentRequest(ctx, reject)
		if err != nil || rejected.GetRequest().GetStatus() != "rejected" {
			t.Fatalf("từ chối hồ sơ: %v", err)
		}
	}
	_, err = l.enrollRaw(t, replay)
	wantEnrollError(t, err, codes.PermissionDenied, "APPROVAL_REJECTED")
	if l.tokenUses(t, tokens[1]) != 0 {
		t.Fatal("bản cài bị từ chối đã mất lượt")
	}
	var decisions int
	if err := managementOwnerDB.QueryRowContext(ctx, `
		SELECT count(*) FROM audit_events WHERE action = 'enrollment_request.reject' AND object_id = $1`, request.GetRequestId()).Scan(&decisions); err != nil || decisions != 1 {
		t.Fatalf("kiểm toán từ chối: %d bản ghi, lỗi %v", decisions, err)
	}
}

// pendingAdmin dùng danh tính API Gateway của lab để gọi RPC quản trị.
func pendingAdmin(t *testing.T, l *lab) (am.AgentAdministrationServiceClient, *am.AdminActor) {
	t.Helper()
	identity := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return am.NewAgentAdministrationServiceClient(conn), &am.AdminActor{
		UserId: uuid.NewString(), Role: "administrator", AllGroups: true, Ip: "127.0.0.1",
	}
}

// pendingEnrollInput tạo một bản cài mới trong lab. guid xác định Máy,
// token do lab tạo. Lỗi sinh khoá làm test dừng trước khi gọi RPC.
func pendingEnrollInput(t *testing.T, token, guid string) *enroll.EnrollRequest {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return &enroll.EnrollRequest{
		Token: token, InstallId: uuid.NewString(), CsrDer: enrollCSR(t, "KT-05", key),
		Host: &enroll.HostInfo{MachineGuid: guid, Hostname: "KT-05", OsVersion: "Windows", AgentVersion: "1.0.0"},
	}
}
