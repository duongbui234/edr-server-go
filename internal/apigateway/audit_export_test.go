package apigateway_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
)

// exportAuth cho qua mọi lần Check của tuyến xuất và trả luồng do test dựng.
type exportAuth struct {
	iam.IdentityAccessServiceClient
	batches int   // Số lô gửi trước khi luồng kết thúc.
	end     error // io.EOF là kết thúc bình thường.
}

func (a exportAuth) Check(_ context.Context, in *iam.CheckRequest, _ ...grpc.CallOption) (*iam.CheckResponse, error) {
	return &iam.CheckResponse{Decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, Identity: &iam.CheckedIdentity{
		UserId: "8767b332-a783-46d3-a8b8-1a2755469109", Role: "administrator", AllGroups: true,
		Ip: in.GetSession().GetIp(), Action: "audit.export",
	}}, nil
}

func (a exportAuth) ExportAuditRecords(ctx context.Context, _ *iam.ExportAuditRecordsRequest, _ ...grpc.CallOption) (
	grpc.ServerStreamingClient[iam.ExportAuditRecordsResponse], error) {
	// Luồng không có hạn thì IAM treo giữ luôn kết nối của trình duyệt.
	if _, bounded := ctx.Deadline(); !bounded {
		return nil, status.Error(codes.Internal, "thiếu hạn cho luồng xuất")
	}
	return &exportStream{left: a.batches, end: a.end}, nil
}

// exportStream trả lần lượt left lô một dòng rồi trả end.
type exportStream struct {
	grpc.ClientStream
	left int
	end  error
}

// Recv trả lô kế tiếp.
func (s *exportStream) Recv() (*iam.ExportAuditRecordsResponse, error) {
	if s.left == 0 {
		return nil, s.end
	}
	s.left--
	return &iam.ExportAuditRecordsResponse{Items: []*iam.AuditRecord{{
		Id: uuid.NewString(), OccurredAt: timestamppb.New(testExpiry), ReceivedAt: timestamppb.New(testExpiry),
		Service: "identity-access", Action: "exported.row",
	}}}, nil
}

// TestAuditExportNeverSendsHalfAFile: chỉ khi nhận hết luồng mới có tệp. Lỗi
// sau một lô trả lỗi JSON, không phải tệp thiếu dòng.
func TestAuditExportNeverSendsHalfAFile(t *testing.T) {
	for _, test := range []struct {
		name   string
		end    error
		status int
		rows   int // Số dòng dữ liệu mong đợi trong thân.
	}{
		{name: "hết luồng", end: io.EOF, status: http.StatusOK, rows: 2},
		{name: "đứt giữa chừng", end: status.Error(codes.Unavailable, "đứt"), status: http.StatusServiceUnavailable},
		{name: "quá hạn giữa chừng", end: status.Error(codes.DeadlineExceeded, "chậm"), status: http.StatusServiceUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			dist := t.TempDir()
			writeConsoleIndex(t, dist)
			handler, err := apigateway.NewHandler(exportAuth{batches: 2, end: test.end}, nil, "https://console.test", dist)
			require.NoError(t, err)
			server := httptest.NewTLSServer(handler)
			defer server.Close()
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/api/v1/audit/export", strings.NewReader(`{}`))
			require.NoError(t, err)
			req.Header.Set("Content-Type", "application/json")
			resp, err := server.Client().Do(req)
			require.NoError(t, err)
			defer func() { _ = resp.Body.Close() }()
			body, err := io.ReadAll(resp.Body)
			require.NoError(t, err)
			require.Equal(t, test.status, resp.StatusCode, "%s", body)
			require.Equal(t, test.rows, strings.Count(string(body), "exported.row"))
			if test.status != http.StatusOK {
				require.Empty(t, resp.Header.Get("Content-Disposition"))
				require.Contains(t, resp.Header.Get("Content-Type"), "application/json")
			}
		})
	}
}
