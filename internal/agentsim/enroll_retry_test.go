package agentsim

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"

	enroll "github.com/duongbui234/edr-server-go/gen/edr/lab/enroll/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/enrollcontract"
)

type enrollRetryStub struct {
	enroll.AgentEnrollmentClient
	call func(*enroll.EnrollRequest) (*enroll.EnrollResponse, error)
}

// Enroll gọi kịch bản test và chuyển nguyên req của Agent giả lập.
func (s enrollRetryStub) Enroll(_ context.Context, req *enroll.EnrollRequest, _ ...grpc.CallOption) (*enroll.EnrollResponse, error) {
	return s.call(req)
}

// TestEnrollRetryWaits kiểm từng RetryInfo bằng đồng hồ ảo, cả khi có hạn
// hồ sơ và khi nhịp tới lượt kế tiếp đã nằm ngoài hạn đó.
func TestEnrollRetryWaits(t *testing.T) {
	for _, untilExpiry := range []time.Duration{8 * time.Second, time.Minute} {
		t.Run(untilExpiry.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				start := time.Now()
				expires := start.Add(untilExpiry)
				pending, err := status.New(codes.FailedPrecondition, "chờ duyệt").WithDetails(
					&errdetails.ErrorInfo{Domain: enrollcontract.Domain, Reason: "APPROVAL_PENDING", Metadata: map[string]string{"expires_at": expires.Format(time.RFC3339Nano)}},
					&errdetails.RetryInfo{RetryDelay: durationpb.New(10 * time.Second)},
				)
				if err != nil {
					t.Fatal(err)
				}
				req := &enroll.EnrollRequest{}
				var calls int
				last := start
				stub := enrollRetryStub{call: func(got *enroll.EnrollRequest) (*enroll.EnrollResponse, error) {
					if got != req {
						t.Fatal("Agent đổi yêu cầu giữa các lần thử lại")
					}
					calls++
					wait := time.Since(last)
					last = time.Now()
					switch calls {
					case 1:
						return nil, enrollcontract.RetryError(codes.ResourceExhausted, enroll.EnrollErrorReason_ENROLL_ERROR_REASON_RATE_LIMITED, "giới hạn", 2*time.Second)
					case 2:
						if wait < 2*time.Second || wait >= 3*time.Second {
							t.Fatalf("đợi RATE_LIMITED %s", wait)
						}
						return nil, pending.Err()
					default:
						if wait < 10*time.Second || wait >= 11*time.Second || !time.Now().Before(expires) {
							t.Fatalf("đợi APPROVAL_PENDING %s, hết hạn vào %s", wait, expires)
						}
						return &enroll.EnrollResponse{AgentId: "đã cấp"}, nil
					}
				}}
				resp, err := enrollWithRetry(t.Context(), stub, req)
				if untilExpiry < 10*time.Second {
					if calls != 2 || status.Code(err) != codes.FailedPrecondition || !time.Now().Equal(expires) {
						t.Fatalf("hồ sơ sắp hết hạn: %d lời gọi, dừng sau %s, lỗi %v", calls, time.Since(start), err)
					}
				} else if calls != 3 || err != nil || resp.GetAgentId() == "" {
					t.Fatalf("hồ sơ đã có kết quả: %d lời gọi, lỗi %v", calls, err)
				}
			})
		})
	}
}
