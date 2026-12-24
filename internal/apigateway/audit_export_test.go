package apigateway_test

import (
	"context"
	"encoding/csv"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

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
	batches int    // Số lô gửi trước khi luồng kết thúc.
	end     error  // io.EOF là kết thúc bình thường.
	note    string // Lý do quản trị của mọi dòng, chữ người dùng gõ.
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
	return &exportStream{left: a.batches, end: a.end, note: a.note}, nil
}

// exportStream trả lần lượt left lô một dòng rồi trả end.
type exportStream struct {
	grpc.ClientStream
	left int
	end  error
	note string
}

// Recv trả lô kế tiếp.
func (s *exportStream) Recv() (*iam.ExportAuditRecordsResponse, error) {
	if s.left == 0 {
		return nil, s.end
	}
	s.left--
	return &iam.ExportAuditRecordsResponse{Items: []*iam.AuditRecord{{
		Id: uuid.NewString(), OccurredAt: timestamppb.New(testExpiry), ReceivedAt: timestamppb.New(testExpiry),
		Service: "identity-access", Action: "exported.row", OperationReason: s.note,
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

// TestAuditExportNeutralizesFormulasForAnySeparator: Excel trên Windows tiếng
// Việt tách cột theo ";", và dấu ngoặc kép giữa ô không giữ được ô. Chữ người
// dùng gõ không được tạo ra ô công thức nào dù tệp bị tách ở ";", tab hay xuống
// dòng; chữ thường giữ nguyên.
func TestAuditExportNeutralizesFormulasForAnySeparator(t *testing.T) {
	for _, test := range []struct {
		name string
		note string // Lý do người dùng gõ.
		want string // Ô operation_reason đọc lại theo RFC 4180.
	}{
		{name: "sau chấm phẩy", note: `x;=1+1;`, want: `x;'=1+1;`},
		{name: "sau tab", note: "x\t+1", want: "x\t'+1"},
		{name: "sau xuống dòng", note: "x\n@SUM(1)", want: "x\n'@SUM(1)"},
		{name: "ngoặc kép chen giữa", note: `x;"=1+1`, want: `x;'"=1+1`},
		{name: "dấu cách chen giữa", note: `x;  -2`, want: `x;'  -2`},
		{name: "chữ thường", note: `một; hai - ba`, want: `một; hai - ba`},
	} {
		t.Run(test.name, func(t *testing.T) {
			dist := t.TempDir()
			writeConsoleIndex(t, dist)
			handler, err := apigateway.NewHandler(exportAuth{batches: 1, end: io.EOF, note: test.note}, nil, "https://console.test", dist)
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
			require.Equal(t, http.StatusOK, resp.StatusCode, "%s", body)

			// Tách như một bảng tính dùng ";" hay tab: mọi mảnh đều có thể là đầu một ô.
			for _, piece := range strings.FieldsFunc(string(body), func(r rune) bool { return strings.ContainsRune(";\t\r\n", r) }) {
				start := strings.TrimLeft(piece, `" `)
				require.False(t, start != "" && strings.IndexByte("=+-@", start[0]) >= 0, "ô công thức %q", piece)
			}
			rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(body), "\ufeff"))).ReadAll()
			require.NoError(t, err)
			require.Len(t, rows, 2) // Tiêu đề và một dòng.
			column := slices.Index(rows[0], "operation_reason")
			require.GreaterOrEqual(t, column, 0)
			require.Equal(t, test.want, rows[1][column])
		})
	}
}

// heldExportAuth giữ mỗi lượt gọi ExportAuditRecords tới khi release đóng, và
// đếm số lượt đã tới được Identity & Access.
type heldExportAuth struct {
	exportAuth
	started *atomic.Int32
	release <-chan struct{}
}

func (a heldExportAuth) ExportAuditRecords(ctx context.Context, in *iam.ExportAuditRecordsRequest, opts ...grpc.CallOption) (
	grpc.ServerStreamingClient[iam.ExportAuditRecordsResponse], error) {
	a.started.Add(1)
	<-a.release
	return a.exportAuth.ExportAuditRecords(ctx, in, opts...)
}

// TestAuditExportRunsTwoAtATime: mỗi lượt xuất giữ cả tệp trong bộ nhớ của API
// Gateway và Identity & Access (nơi còn phục vụ đăng nhập), nên lượt thứ ba chờ.
// Chờ quá hạn thì trả 503, và chỗ được trả lại khi một lượt xong.
func TestAuditExportRunsTwoAtATime(t *testing.T) {
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	synctest.Test(t, func(t *testing.T) {
		var started atomic.Int32
		release := make(chan struct{})
		auth := heldExportAuth{exportAuth: exportAuth{batches: 1, end: io.EOF}, started: &started, release: release}
		handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist)
		require.NoError(t, err)
		statuses := make(chan int, 4)
		export := func() {
			req := httptest.NewRequest(http.MethodPost, "https://console.test/api/v1/audit/export", strings.NewReader(`{}`))
			req.Header.Set("Content-Type", "application/json")
			resp := httptest.NewRecorder()
			handler.ServeHTTP(resp, req)
			statuses <- resp.Code
		}
		for range 3 {
			go export()
		}
		synctest.Wait()
		require.EqualValues(t, 2, started.Load(), "chỉ hai lượt tới Identity & Access")

		time.Sleep(31 * time.Second) // Đồng hồ giả của synctest: quá hạn của một lượt xuất.
		require.Equal(t, http.StatusServiceUnavailable, <-statuses)
		require.EqualValues(t, 2, started.Load())

		close(release)
		require.Equal(t, http.StatusOK, <-statuses)
		require.Equal(t, http.StatusOK, <-statuses)
		go export()
		require.Equal(t, http.StatusOK, <-statuses)
		require.EqualValues(t, 3, started.Load())
	})
}
