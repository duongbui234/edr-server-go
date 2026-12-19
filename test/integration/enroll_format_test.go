package integration

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
)

// TestEnrollFormatRejectedAtGateway kiểm ticket 14 mục 1: Agent Gateway tự
// kiểm khuôn dạng install_id, token và CSR rồi trả lỗi ngay, không gọi
// ClassifyEnrollment hay Enroll của Agent Management, nên token hợp lệ đi
// kèm không mất lượt. Bộ đếm lời gọi bọc đúng kết nối mTLS mà Gateway dùng.
func TestEnrollFormatRejectedAtGateway(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	// calls đếm mọi lời gọi Enroll và ClassifyEnrollment Gateway gửi sang
	// Agent Management. Thiếu bộ đếm này thì chỉ thấy mã lỗi, không chứng
	// minh được lỗi sinh ra ở Gateway chứ không phải ở Agent Management.
	var calls atomic.Int32
	opts := l.gatewayOptions
	opts.InstanceID = "format-check" // ID riêng để log không lẫn với Gateway gốc của lab.
	opts.AgentManagement = checkRPC{
		ClientConnInterface: l.agentManagement, // Cùng đường mTLS thật tới Agent Management của lab.
		invoke: func(_ context.Context, method string, _, _ any, err error) error {
			// Chỉ đếm hai RPC thuộc luồng Enroll; ListRevokedCertificates và
			// CheckSessions đi đường khác và không liên quan tới lượt token.
			if method == am.AgentManagementService_ClassifyEnrollment_FullMethodName ||
				method == am.AgentManagementService_Enroll_FullMethodName {
				calls.Add(1)
			}
			return err
		},
	}
	addr, _ := serveLabGateway(t, opts)
	// gateway chỉ cần địa chỉ và CA để enrollRaw dựng kết nối không chứng chỉ.
	gateway := &lab{gatewayAddr: addr, caPool: l.caPool}
	token := l.createToken(t, 1)
	// valid là một bản cài mới hợp lệ; từng ca chỉ làm hỏng đúng một trường.
	valid := pendingEnrollInput(t, token, uuid.NewString())

	for _, tc := range []struct {
		name   string                      // Tên ca để đọc khi thất bại.
		mutate func(*enroll.EnrollRequest) // Làm hỏng đúng một trường của bản sao.
		code   codes.Code                  // Mã gRPC Gateway phải trả.
		reason string                      // ErrorInfo.reason; rỗng khi 06.11 không gắn reason.
	}{
		{"install_id trống", func(r *enroll.EnrollRequest) { r.InstallId = "" }, codes.InvalidArgument, ""},
		{"install_id không phải UUID", func(r *enroll.EnrollRequest) { r.InstallId = "KT-05-install" }, codes.InvalidArgument, ""},
		{"install_id là UUID 0", func(r *enroll.EnrollRequest) { r.InstallId = uuid.Nil.String() }, codes.InvalidArgument, ""},
		{"token trống", func(r *enroll.EnrollRequest) { r.Token = "" }, codes.PermissionDenied, "TOKEN_INVALID"},
		// Bỏ tiền tố nhưng giữ phần bí mật: Gateway vẫn phải chặn theo khuôn dạng.
		{"token thiếu tiền tố", func(r *enroll.EnrollRequest) { r.Token = strings.TrimPrefix(token, "edrenr_") }, codes.PermissionDenied, "TOKEN_INVALID"},
		{"CSR trống", func(r *enroll.EnrollRequest) { r.CsrDer = nil }, codes.InvalidArgument, "INVALID_CSR"},
		// 4 KiB + 1 byte: vượt giới hạn maxCSRBytes của Gateway.
		{"CSR quá 4 KiB", func(r *enroll.EnrollRequest) { r.CsrDer = make([]byte, 4<<10+1) }, codes.InvalidArgument, "INVALID_CSR"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Bản sao để ca sau vẫn nhận valid nguyên vẹn.
			req := proto.CloneOf(valid)
			tc.mutate(req)
			_, err := gateway.enrollRaw(t, req)
			wantEnrollError(t, err, tc.code, tc.reason)
		})
	}
	require.Zero(t, calls.Load(), "Gateway đã chuyển yêu cầu sai khuôn dạng sang Agent Management")
	require.Zero(t, l.tokenUses(t, token), "yêu cầu sai khuôn dạng đã làm mất lượt token")

	// Ca đối chứng: cùng Gateway và cùng token, yêu cầu đúng đi qua đủ hai RPC.
	// Nếu bộ đếm không gắn đúng kết nối thì ca này báo đỏ thay vì ca trên.
	response, err := gateway.enrollRaw(t, valid)
	require.NoError(t, err)
	require.NotEmpty(t, response.GetAgentId())
	require.EqualValues(t, 2, calls.Load())
	require.Equal(t, 1, l.tokenUses(t, token))
}
