package apigateway_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
	"github.com/duongbui234/edr-server-go/internal/platform/rpcerr"
)

// uploadsClient giả phần nhận gói của Update Service: ghi lại yêu cầu cuối của từng RPC, trả
// lượt và lỗi đặt sẵn.
type uploadsClient struct {
	updatev1.PackageAdminServiceClient // ListPackages; để nil.

	begin  *updatev1.BeginUploadRequest  // Yêu cầu mở lượt gần nhất.
	part   *updatev1.AppendUploadRequest // Phần gần nhất.
	limit  time.Duration                 // Hạn còn lại của lời gọi AppendUpload gần nhất.
	get    *updatev1.GetUploadRequest    // Yêu cầu xem tiến độ gần nhất.
	cancel *updatev1.CancelUploadRequest // Yêu cầu huỷ gần nhất.
	out    *updatev1.PackageUpload       // Lượt trả về ở mọi RPC.
	err    error                         // Lỗi trả kèm, nếu có.
	hold   chan struct{}                 // AppendUpload chờ kênh này đóng; nil là không chờ.
}

func (c *uploadsClient) BeginUpload(_ context.Context, in *updatev1.BeginUploadRequest, _ ...grpc.CallOption) (*updatev1.BeginUploadResponse, error) {
	c.begin = in
	return &updatev1.BeginUploadResponse{Upload: c.out, PartBytes: 4 << 20}, c.err
}

func (c *uploadsClient) AppendUpload(ctx context.Context, in *updatev1.AppendUploadRequest, _ ...grpc.CallOption) (*updatev1.AppendUploadResponse, error) {
	c.part = in
	if deadline, ok := ctx.Deadline(); ok {
		c.limit = time.Until(deadline)
	}
	if c.hold != nil {
		<-c.hold
	}
	return &updatev1.AppendUploadResponse{Upload: c.out}, c.err
}

func (c *uploadsClient) GetUpload(_ context.Context, in *updatev1.GetUploadRequest, _ ...grpc.CallOption) (*updatev1.GetUploadResponse, error) {
	c.get = in
	return &updatev1.GetUploadResponse{Upload: c.out}, c.err
}

func (c *uploadsClient) CancelUpload(_ context.Context, in *updatev1.CancelUploadRequest, _ ...grpc.CallOption) (*updatev1.CancelUploadResponse, error) {
	c.cancel = in
	return &updatev1.CancelUploadResponse{Upload: c.out}, c.err
}

const (
	uploadsPath = "/api/v1/package-uploads"
	uploadID    = "5f0f3c1e-2a55-4a55-9d0b-0a7c0b1f2e3d" // Lượt trong mọi test ở tệp này.
	uploadPath  = uploadsPath + "/" + uploadID
	octets      = "application/octet-stream" // Kiểu của một phần gói.
)

// packagesImporter là Administrator mà Identity & Access cho nhập gói.
var packagesImporter = eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "administrator", action: "packages.write"}

// receiving là một lượt đang nhận, đã đọc được phần đầu của gói.
func receiving() *updatev1.PackageUpload {
	return &updatev1.PackageUpload{
		UploadId: uploadID, FileName: "agent-1.1.0.edrpkg", SizeBytes: 100 << 20, ReceivedBytes: 4 << 20,
		State: updatev1.UploadState_UPLOAD_STATE_RECEIVING, Kind: updatev1.StoredPackageKind_STORED_PACKAGE_KIND_AGENT, Version: "1.1.0",
		ReleasedAt: timestamppb.New(time.Date(2027, 1, 11, 2, 0, 0, 0, time.UTC)), FileCount: 3,
		CreatedBy: "8767b332-a783-46d3-a8b8-1a2755469109", CreatedByName: "quan-tri",
		CreatedAt: timestamppb.New(time.Date(2027, 1, 12, 2, 10, 0, 0, time.UTC)), UpdatedAt: timestamppb.New(time.Date(2027, 1, 12, 2, 10, 5, 0, time.UTC)),
	}
}

// receivingJSON là receiving ở REST, đúng khuôn web/console/src/packages/contracts.ts đọc.
const receivingJSON = `{"id":"` + uploadID + `","file_name":"agent-1.1.0.edrpkg","size_bytes":104857600,"received_bytes":4194304,
	"state":"receiving","kind":"agent","name":"","version":"1.1.0","released_at":"2027-01-11T02:00:00.000Z","file_count":3,
	"package_id":"","already_stored":false,"signatures_added":false,"error_code":"","error_detail":"",
	"created_by":"8767b332-a783-46d3-a8b8-1a2755469109","created_by_name":"quan-tri",
	"created_at":"2027-01-12T02:10:00.000Z","updated_at":"2027-01-12T02:10:05.000Z"}`

// uploadsHandler dựng Gateway với Update Service giả.
func uploadsHandler(t *testing.T, client updatev1.PackageAdminServiceClient) http.Handler {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	handler, err := apigateway.NewHandler(packagesImporter, nil, "https://console.test", dist, apigateway.WithUpdateService(client))
	require.NoError(t, err)
	return handler
}

// send gửi một yêu cầu tới handler. contentType rỗng là không khai.
func send(handler http.Handler, method, path, contentType string, body io.Reader) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, body)
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

// TestPackageUploadRoutes kiểm khuôn của bốn tuyến nhập gói (06.20 mục 9.5) và những gì
// Gateway chuyển sang Update Service: đúng byte, đúng vị trí, danh tính từ phiên đã kiểm.
func TestPackageUploadRoutes(t *testing.T) {
	client := &uploadsClient{out: receiving()}
	handler := uploadsHandler(t, client)

	w := send(handler, http.MethodPost, uploadsPath, "application/json", strings.NewReader(`{"file_name":"agent-1.1.0.edrpkg","size_bytes":104857600}`))
	require.Equal(t, http.StatusCreated, w.Code, w.Body.String())
	require.JSONEq(t, `{"upload":`+receivingJSON+`,"part_bytes":4194304}`, w.Body.String())
	require.Equal(t, "agent-1.1.0.edrpkg", client.begin.GetFileName())
	require.EqualValues(t, 100<<20, client.begin.GetSizeBytes())
	require.Equal(t, "administrator", client.begin.GetActor().GetRole())
	require.NotEmpty(t, client.begin.GetRequestId())

	part := bytes.Repeat([]byte{0, 1, 0xff}, 4<<20/3+1)[:4<<20] // Đúng 4 MiB, gồm cả byte không phải UTF-8.
	w = send(handler, http.MethodPut, uploadPath+"/content?offset=4194304", octets, bytes.NewReader(part))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"upload":`+receivingJSON+`}`, w.Body.String())
	require.Equal(t, uploadID, client.part.GetUploadId())
	require.EqualValues(t, 4<<20, client.part.GetOffset())
	require.True(t, bytes.Equal(part, client.part.GetData()))
	require.Greater(t, client.limit, 15*time.Second, "ghi 4 MiB được hạn dài hơn RPC thường")

	w = send(handler, http.MethodGet, uploadPath, "", nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, uploadID, client.get.GetUploadId())
	w = send(handler, http.MethodPost, uploadPath+"/cancel", "", nil)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Equal(t, uploadID, client.cancel.GetUploadId())
	require.NotEmpty(t, client.cancel.GetRequestId())

	// Gói bị từ chối là một kết quả, không phải lỗi HTTP; lượt chưa đọc được gói thì các
	// trường của gói rỗng.
	client.out = &updatev1.PackageUpload{UploadId: uploadID, State: updatev1.UploadState_UPLOAD_STATE_FAILED, ErrorCode: "PACKAGE_FORMAT"}
	w = send(handler, http.MethodPut, uploadPath+"/content?offset=0", octets, strings.NewReader("x"))
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.Contains(t, w.Body.String(), `"error_code":"PACKAGE_FORMAT"`)
	require.Contains(t, w.Body.String(), `"kind":""`)
	require.Contains(t, w.Body.String(), `"released_at":null`)
}

// TestPackageUploadRefusesBadRequests: yêu cầu sai dạng dừng ở Gateway, không tới Update
// Service. Phần quá 4 MiB bị chặn cả khi trình duyệt không khai cỡ.
func TestPackageUploadRefusesBadRequests(t *testing.T) {
	tooBig := make([]byte, 4<<20+1)
	tests := []struct {
		name        string    // Tên ca.
		method      string    // Phương thức HTTP.
		path        string    // Đường dẫn và query.
		contentType string    // Kiểu của thân.
		body        io.Reader // Thân.
		want        int       // Mã HTTP.
	}{
		{"mở lượt không phải JSON", http.MethodPost, uploadsPath, octets, strings.NewReader(`{"file_name":"a","size_bytes":1}`), 400},
		{"mở lượt có trường lạ", http.MethodPost, uploadsPath, "application/json", strings.NewReader(`{"file_name":"a","size_bytes":1,"kind":"agent"}`), 400},
		{"cỡ âm", http.MethodPost, uploadsPath, "application/json", strings.NewReader(`{"file_name":"a","size_bytes":-1}`), 400},
		{"mở lượt có query", http.MethodPost, uploadsPath + "?x=1", "application/json", strings.NewReader(`{"file_name":"a","size_bytes":1}`), 400},
		{"phần không có vị trí", http.MethodPut, uploadPath + "/content", octets, strings.NewReader("x"), 400},
		{"vị trí âm", http.MethodPut, uploadPath + "/content?offset=-1", octets, strings.NewReader("x"), 400},
		{"hai vị trí", http.MethodPut, uploadPath + "/content?offset=0&offset=1", octets, strings.NewReader("x"), 400},
		{"tham số lạ", http.MethodPut, uploadPath + "/content?offset=0&x=1", octets, strings.NewReader("x"), 400},
		{"phần sai kiểu", http.MethodPut, uploadPath + "/content?offset=0", "text/plain", strings.NewReader("x"), 400},
		{"phần quá 4 MiB", http.MethodPut, uploadPath + "/content?offset=0", octets, bytes.NewReader(tooBig), 413},
		{"phần quá 4 MiB không khai cỡ", http.MethodPut, uploadPath + "/content?offset=0", octets, io.MultiReader(bytes.NewReader(tooBig)), 413},
		{"đứt giữa chừng", http.MethodPut, uploadPath + "/content?offset=0", octets, io.MultiReader(strings.NewReader("x"), brokenBody{}), 400},
		{"xem lượt có query", http.MethodGet, uploadPath + "?x=1", "", nil, 400},
		{"huỷ có query", http.MethodPost, uploadPath + "/cancel?x=1", "", nil, 400},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &uploadsClient{out: receiving()}
			w := send(uploadsHandler(t, client), tt.method, tt.path, tt.contentType, tt.body)
			require.Equal(t, tt.want, w.Code, w.Body.String())
			require.Nil(t, client.begin)
			require.Nil(t, client.part)
			require.Nil(t, client.get)
			require.Nil(t, client.cancel)
		})
	}
}

// brokenBody là thân bị đứt: mọi lượt đọc trả lỗi.
type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, errors.New("kết nối đứt") }

// unreadBody báo test hỏng nếu có ai đọc nó.
type unreadBody struct{ t *testing.T }

func (b unreadBody) Read([]byte) (int, error) {
	b.t.Error("phần bị từ chối vì bận không được đọc vào bộ nhớ")
	return 0, io.EOF
}

// TestOnePackagePartAtATime: phần thứ hai nhận 429 trước khi thân của nó được đọc, và chỗ
// được trả lại khi phần đầu xong, để bộ nhớ của Gateway không vượt một phần.
func TestOnePackagePartAtATime(t *testing.T) {
	client := &uploadsClient{out: receiving(), hold: make(chan struct{})}
	handler := uploadsHandler(t, client)
	first := make(chan int, 1) // Mã HTTP của phần đầu.
	reading, body := io.Pipe()
	go func() {
		first <- send(handler, http.MethodPut, uploadPath+"/content?offset=0", octets, reading).Code
	}()
	_, err := body.Write([]byte("x")) // Trả về khi Gateway đã đọc, tức là phần đầu đang giữ chỗ.
	require.NoError(t, err)
	w := send(handler, http.MethodPut, uploadPath+"/content?offset=0", octets, unreadBody{t})
	require.Equal(t, http.StatusTooManyRequests, w.Code)
	require.Contains(t, w.Body.String(), "PACKAGE_UPLOAD_BUSY")
	require.NoError(t, body.Close())
	close(client.hold)
	require.Equal(t, http.StatusOK, <-first)
	require.Equal(t, http.StatusOK, send(handler, http.MethodPut, uploadPath+"/content?offset=0", octets, strings.NewReader("x")).Code)
}

// TestPackageUploadErrors: mỗi lỗi của Update Service thành đúng mã HTTP và mã máy đọc được ở
// 06.20 mục 9.5; lỗi lạ là 503 không lộ chi tiết.
func TestPackageUploadErrors(t *testing.T) {
	const domain = "update-service.edr"
	tests := []struct {
		name string // Tên ca.
		err  error  // Lỗi gRPC.
		want int    // Mã HTTP.
		body string // Phần phải có trong thân.
	}{
		{"đang có lượt khác", rpcerr.New(codes.FailedPrecondition, domain, "PACKAGE_UPLOAD_ACTIVE", "x"), 409, `"PACKAGE_UPLOAD_ACTIVE"`},
		{"lượt đã đóng", rpcerr.New(codes.FailedPrecondition, domain, "PACKAGE_UPLOAD_CLOSED", "x"), 409, `"PACKAGE_UPLOAD_CLOSED"`},
		{"hết chỗ", rpcerr.New(codes.FailedPrecondition, domain, "PACKAGE_STORE_FULL", "x"), 409, `"PACKAGE_STORE_FULL"`},
		{"sai vị trí", rpcerr.NewMetadata(codes.Aborted, domain, "PACKAGE_UPLOAD_OFFSET", "x", map[string]string{"received_bytes": "8388608"}), 409, `"received_bytes":8388608`},
		{"sai cỡ phần", rpcerr.New(codes.InvalidArgument, domain, "PACKAGE_PART_SIZE", "x"), 400, `"PACKAGE_PART_SIZE"`},
		{"quá cỡ", rpcerr.New(codes.InvalidArgument, domain, "PACKAGE_TOO_LARGE", "x"), 413, `"PACKAGE_TOO_LARGE"`},
		{"tên tệp sai", status.Error(codes.InvalidArgument, "tên tệp"), 400, `"INVALID_REQUEST"`},
		{"không phải người mở lượt", rpcerr.New(codes.PermissionDenied, domain, "FORBIDDEN", "x"), 403, `"FORBIDDEN"`},
		{"lỗi danh tính giữa hai dịch vụ", status.Error(codes.PermissionDenied, "thiếu danh tính"), 503, `"TEMPORARILY_UNAVAILABLE"`},
		{"không có lượt", status.Error(codes.NotFound, "x"), 404, `"NOT_FOUND"`},
		{"dịch vụ đã dừng", status.Error(codes.Unavailable, "connection refused 10.0.0.9"), 503, `"TEMPORARILY_UNAVAILABLE"`},
		{"lỗi không có mã", errors.New("lỗi lạ 10.0.0.9"), 503, `"TEMPORARILY_UNAVAILABLE"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := send(uploadsHandler(t, &uploadsClient{err: tt.err}), http.MethodPut, uploadPath+"/content?offset=0", octets, strings.NewReader("x"))
			require.Equal(t, tt.want, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), tt.body)
			require.NotContains(t, w.Body.String(), "10.0.0.9")
		})
	}
	unknown := &uploadsClient{out: &updatev1.PackageUpload{UploadId: uploadID, State: 99}}
	require.Equal(t, http.StatusServiceUnavailable, send(uploadsHandler(t, unknown), http.MethodGet, uploadPath, "", nil).Code)
	require.Equal(t, http.StatusServiceUnavailable, send(uploadsHandler(t, nil), http.MethodGet, uploadPath, "", nil).Code, "chưa cấu hình địa chỉ")
}
