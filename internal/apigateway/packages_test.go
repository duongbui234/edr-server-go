package apigateway_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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

// packagesClient giả Update Service: ghi lại yêu cầu cuối, trả câu trả lời đặt sẵn. RPC về
// lượt tải lên không giả ở đây (uploadsClient), nên gọi tới là panic.
type packagesClient struct {
	updatev1.PackageAdminServiceClient // Các RPC còn lại; để nil.

	in    *updatev1.ListPackagesRequest  // Yêu cầu gần nhất; nil là Gateway chưa gọi.
	limit time.Duration                  // Hạn còn lại của lời gọi; 0 là Gateway không đặt hạn.
	out   *updatev1.ListPackagesResponse // Trả cho ListPackages.
	err   error                          // Lỗi trả kèm, nếu có.

	remove  *updatev1.RemovePackageRequest // Yêu cầu xoá gần nhất; nil là Gateway chưa gọi.
	pending bool                           // Trả cho RemovePackage: Agent Management chưa trả lời.
}

// RemovePackage lưu yêu cầu và hạn của nó rồi trả pending và err đã đặt.
func (c *packagesClient) RemovePackage(ctx context.Context, in *updatev1.RemovePackageRequest, _ ...grpc.CallOption) (*updatev1.RemovePackageResponse, error) {
	c.remove = in
	if deadline, ok := ctx.Deadline(); ok {
		c.limit = time.Until(deadline)
	}
	return &updatev1.RemovePackageResponse{Pending: c.pending}, c.err
}

// ListPackages lưu yêu cầu và hạn của nó rồi trả out và err đã đặt.
func (c *packagesClient) ListPackages(ctx context.Context, in *updatev1.ListPackagesRequest, _ ...grpc.CallOption) (*updatev1.ListPackagesResponse, error) {
	c.in = in
	if deadline, ok := ctx.Deadline(); ok {
		c.limit = time.Until(deadline)
	}
	return c.out, c.err
}

// getPackages gửi GET tới path bằng danh tính mà Identity & Access giả trả về. client nil là
// Gateway chưa được cấu hình địa chỉ Update Service.
func getPackages(t *testing.T, auth eventAuth, client updatev1.PackageAdminServiceClient, path string) *httptest.ResponseRecorder {
	t.Helper()
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	handler, err := apigateway.NewHandler(auth, nil, "https://console.test", dist, apigateway.WithUpdateService(client))
	require.NoError(t, err)
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

// packagesReader là người chỉ xem mà Identity & Access cho đọc kho gói.
var packagesReader = eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "read_only", action: "packages.read"}

const packagesPath = "/api/v1/packages"

// TestListPackagesJSON kiểm khuôn mà trang Gói cập nhật của Console đọc
// (web/console/src/packages/contracts.ts): đủ trường của gói và khoá, danh sách rỗng là []
// chứ không phải null, và danh tính lấy từ phiên đã kiểm.
func TestListPackagesJSON(t *testing.T) {
	client := &packagesClient{out: &updatev1.ListPackagesResponse{
		ServerVersion: "0.6.0", FreeBytes: 8 << 30, MinFreeBytes: 1 << 30,
		TrustedKeys: []*updatev1.TrustedKeys{
			{Kind: updatev1.StoredPackageKind_STORED_PACKAGE_KIND_AGENT, KeyIds: []string{"0123456789abcdef"}, RejectedFiles: []string{"agent/K2.pem"}},
			{Kind: updatev1.StoredPackageKind_STORED_PACKAGE_KIND_CONTENT},
			{Kind: updatev1.StoredPackageKind_STORED_PACKAGE_KIND_RULES},
		},
		Packages: []*updatev1.StoredPackage{{
			PackageId: "8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90", Kind: updatev1.StoredPackageKind_STORED_PACKAGE_KIND_RULES,
			Name: "windows-co-ban", Title: "Luật Windows cơ bản", Version: "1.10.0", MinServerVersion: "0.6.0",
			ReleasedAt: timestamppb.New(time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)),
			FileCount:  3, TotalBytes: 4096, ManifestSha256: "ab", KeyIds: []string{"0123456789abcdef"},
			ImportedByName: "quan-tri", ImportedAt: timestamppb.New(time.Date(2026, 12, 30, 2, 0, 0, 0, time.UTC)),
			State: updatev1.PackageState_PACKAGE_STATE_LOCKED, RuleReview: updatev1.RulePackageReview_RULE_PACKAGE_REVIEW_REJECTED,
			RuleProblems: []*updatev1.RulePackageProblem{{RuleKey: "luat-1", Code: "QUERY_INVALID", Detail: "cột 5"}}, RuleProblemCount: 2000,
			// 99 là việc của một bản Update Service mới hơn: vẫn phải hiện là đang dùng.
			Uses:        []updatev1.PackageUseKind{updatev1.PackageUseKind_PACKAGE_USE_KIND_TARGET, updatev1.PackageUseKind_PACKAGE_USE_KIND_PREVIOUS, 99},
			RemoveError: "PACKAGE_IN_USE",
		}},
		RulesSyncedAt: timestamppb.New(time.Date(2026, 12, 30, 3, 0, 0, 0, time.UTC)), RulesOverdue: true,
		CatalogSyncedAt: timestamppb.New(time.Date(2026, 12, 30, 3, 5, 0, 0, time.UTC)), CatalogOverdue: true,
	}}
	w := getPackages(t, packagesReader, client, packagesPath)
	require.Equal(t, http.StatusOK, w.Code, w.Body.String())
	require.JSONEq(t, `{"server_version":"0.6.0","free_bytes":8589934592,"min_free_bytes":1073741824,
		"trusted_keys":[
			{"kind":"agent","key_ids":["0123456789abcdef"],"rejected_files":["agent/K2.pem"]},
			{"kind":"content","key_ids":[],"rejected_files":[]},
			{"kind":"rules","key_ids":[],"rejected_files":[]}],
		"packages":[{"id":"8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90","kind":"rules","name":"windows-co-ban","title":"Luật Windows cơ bản",
			"version":"1.10.0","min_server_version":"0.6.0","released_at":"2026-12-01T02:00:00.000Z","file_count":3,"total_bytes":4096,
			"manifest_sha256":"ab","key_ids":["0123456789abcdef"],"imported_by_name":"quan-tri","imported_at":"2026-12-30T02:00:00.000Z",
			"state":"locked","rule_review":"rejected","rule_problems":[{"rule_key":"luat-1","code":"QUERY_INVALID","detail":"cột 5"}],
			"rule_problem_count":2000,"uses":["target","previous","unknown"],"remove_error":"PACKAGE_IN_USE"}],"uploads":[],
		"rules_synced_at":"2026-12-30T03:00:00.000Z","rules_overdue":true,
		"catalog_synced_at":"2026-12-30T03:05:00.000Z","catalog_overdue":true}`, w.Body.String())
	require.Equal(t, "read_only", client.in.GetActor().GetRole())
	require.Equal(t, "8767b332-a783-46d3-a8b8-1a2755469109", client.in.GetActor().GetUserId())
	require.NotEmpty(t, client.in.GetRequestId(), "log của Update Service phải nối được với lượt HTTP")
	require.Positive(t, client.limit, "dịch vụ treo không được giữ yêu cầu của trình duyệt mãi")

	// Kho trống: mảng rỗng, để trang hiện "Chưa có gói nào" thay vì báo lỗi khuôn dạng.
	w = getPackages(t, packagesReader, &packagesClient{out: &updatev1.ListPackagesResponse{}}, packagesPath)
	require.Equal(t, http.StatusOK, w.Code)
	require.JSONEq(t, `{"server_version":"","free_bytes":0,"min_free_bytes":0,"trusted_keys":[],"packages":[],"uploads":[],
		"rules_synced_at":null,"rules_overdue":false,"catalog_synced_at":null,"catalog_overdue":false}`, w.Body.String())
}

// TestListPackagesUnavailable: mọi cách Update Service không trả lời được đều là 503 với cùng
// một mã, để trang báo "tạm thời không dùng được" và cho thử lại; chi tiết không ra ngoài.
func TestListPackagesUnavailable(t *testing.T) {
	tests := []struct {
		name   string                             // Tên ca.
		client updatev1.PackageAdminServiceClient // Update Service giả; nil là chưa cấu hình.
	}{
		{"chưa cấu hình địa chỉ", nil},
		{"dịch vụ đã dừng", &packagesClient{err: status.Error(codes.Unavailable, "connection refused 10.0.0.9")}},
		{"dịch vụ từ chối danh tính", &packagesClient{err: status.Error(codes.PermissionDenied, "thiếu danh tính")}},
		{"lỗi không có mã gRPC", &packagesClient{err: errors.New("lỗi lạ")}},
		{"loại khoá chưa biết", &packagesClient{out: &updatev1.ListPackagesResponse{TrustedKeys: []*updatev1.TrustedKeys{{Kind: 99}}}}},
		{"loại gói chưa biết", &packagesClient{out: &updatev1.ListPackagesResponse{Packages: []*updatev1.StoredPackage{
			{Kind: 99, State: updatev1.PackageState_PACKAGE_STATE_AVAILABLE}}}}},
		{"tình trạng chưa biết", &packagesClient{out: &updatev1.ListPackagesResponse{Packages: []*updatev1.StoredPackage{
			{Kind: updatev1.StoredPackageKind_STORED_PACKAGE_KIND_AGENT, State: 99}}}}},
		{"tình trạng gói luật chưa biết", &packagesClient{out: &updatev1.ListPackagesResponse{Packages: []*updatev1.StoredPackage{
			{Kind: updatev1.StoredPackageKind_STORED_PACKAGE_KIND_RULES, State: updatev1.PackageState_PACKAGE_STATE_AVAILABLE, RuleReview: 99}}}}},
		{"tình trạng lượt chưa biết", &packagesClient{out: &updatev1.ListPackagesResponse{Uploads: []*updatev1.PackageUpload{{State: 99}}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := getPackages(t, packagesReader, tt.client, packagesPath)
			require.Equal(t, http.StatusServiceUnavailable, w.Code)
			require.Contains(t, w.Body.String(), "TEMPORARILY_UNAVAILABLE")
			require.NotContains(t, w.Body.String(), "10.0.0.9")
		})
	}
}

// TestListPackagesRefusesBeforeCalling: tham số lạ là 400, thiếu quyền là 403; cả hai không
// tới Update Service.
func TestListPackagesRefusesBeforeCalling(t *testing.T) {
	client := &packagesClient{}
	require.Equal(t, http.StatusBadRequest, getPackages(t, packagesReader, client, packagesPath+"?kind=agent").Code)
	denied := packagesReader
	denied.decision = iam.CheckDecision_CHECK_DECISION_FORBIDDEN
	require.Equal(t, http.StatusForbidden, getPackages(t, denied, client, packagesPath).Code)
	require.Nil(t, client.in)
}

const (
	packageID   = "8f14e45f-ceea-467f-a0f4-5c3b7e1d2a90" // Gói trong các test xoá.
	packagePath = packagesPath + "/" + packageID
)

// TestRemovePackage kiểm tuyến xoá gói (06.20 mục 9.5): xong thì 204 không thân, còn chờ thì 202, và
// Update Service nhận đúng gói, đúng người, với hạn dài hơn 5 giây nó tự chờ.
func TestRemovePackage(t *testing.T) {
	client := &packagesClient{}
	handler := uploadsHandler(t, client)
	w := send(handler, http.MethodDelete, packagePath, "", nil)
	require.Equal(t, http.StatusNoContent, w.Code, w.Body.String())
	require.Empty(t, w.Body.String())
	require.Equal(t, packageID, client.remove.GetPackageId())
	require.Equal(t, "administrator", client.remove.GetActor().GetRole())
	require.NotEmpty(t, client.remove.GetRequestId(), "kiểm toán phải nối được với lượt HTTP")
	require.Greater(t, client.limit, 6*time.Second)

	client.pending = true
	w = send(handler, http.MethodDelete, packagePath, "", nil)
	require.Equal(t, http.StatusAccepted, w.Code, w.Body.String())
	require.JSONEq(t, `{"state":"removing"}`, w.Body.String())

	client.remove = nil
	require.Equal(t, http.StatusBadRequest, send(handler, http.MethodDelete, packagePath+"?force=1", "", nil).Code)
	require.Nil(t, client.remove)
	require.Equal(t, http.StatusServiceUnavailable, send(uploadsHandler(t, nil), http.MethodDelete, packagePath, "", nil).Code, "chưa cấu hình địa chỉ")
}

// TestRemovePackageErrors: mỗi lý do không xoá được thành đúng mã mà Console đổi sang câu; lỗi lạ là 503
// không lộ chi tiết.
func TestRemovePackageErrors(t *testing.T) {
	const domain = "update-service.edr"
	tests := []struct {
		name string // Tên ca.
		err  error  // Lỗi gRPC.
		want int    // Mã HTTP.
		body string // Phần phải có trong thân.
	}{
		{"đang được dùng", rpcerr.New(codes.FailedPrecondition, domain, "PACKAGE_IN_USE", "x"), 409, `"PACKAGE_IN_USE"`},
		{"hai dịch vụ lệch bản", rpcerr.New(codes.FailedPrecondition, domain, "CATALOG_REJECTED", "x"), 409, `"CATALOG_REJECTED"`},
		{"gói luật", rpcerr.New(codes.FailedPrecondition, domain, "PACKAGE_REMOVE_UNSUPPORTED", "x"), 409, `"PACKAGE_REMOVE_UNSUPPORTED"`},
		{"gói không còn", status.Error(codes.NotFound, "x"), 404, `Không tìm thấy gói này`},
		{"thiếu phạm vi", rpcerr.New(codes.PermissionDenied, domain, "FORBIDDEN", "x"), 403, `"FORBIDDEN"`},
		{"quá hạn", status.Error(codes.DeadlineExceeded, "10.0.0.9"), 503, `"TEMPORARILY_UNAVAILABLE"`},
		{"lý do chưa biết", rpcerr.New(codes.FailedPrecondition, domain, "LA", "10.0.0.9"), 503, `"TEMPORARILY_UNAVAILABLE"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := send(uploadsHandler(t, &packagesClient{err: tt.err}), http.MethodDelete, packagePath, "", nil)
			require.Equal(t, tt.want, w.Code, w.Body.String())
			require.Contains(t, w.Body.String(), tt.body)
			require.NotContains(t, w.Body.String(), "10.0.0.9")
		})
	}
}
