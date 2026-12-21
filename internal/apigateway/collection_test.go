package apigateway_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
)

// TestCollectionRequiresSession kiểm tuyến đọc nền vẫn bắt buộc có phiên.
func TestCollectionRequiresSession(t *testing.T) {
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	handler, err := apigateway.NewHandler(eventAuth{decision: iam.CheckDecision_CHECK_DECISION_SESSION_INVALID}, nil, "https://console.test", dist)
	require.NoError(t, err)
	out := httptest.NewRecorder()
	handler.ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/api/v1/collection/status", nil))
	require.Equal(t, http.StatusUnauthorized, out.Code)
}

// scopedGaps giả Agent Management cho số khoảng mất của trang Tình trạng
// thu thập.
type scopedGaps struct {
	am.AgentAdministrationServiceClient // Nhúng để các RPC khác vẫn thoả interface.
}

// GetReceiveGapCounts trả một dòng loại 2 có số khoảng bằng số nhóm của
// actor, để test thấy Gateway chuyển đúng phạm vi nhóm. Không trả lỗi.
func (scopedGaps) GetReceiveGapCounts(_ context.Context, req *am.GetReceiveGapCountsRequest, _ ...grpc.CallOption) (*am.GetReceiveGapCountsResponse, error) {
	count := uint64(len(req.GetActor().GetGroupIds()))
	return &am.GetReceiveGapCountsResponse{Counts: []*am.ReceiveGapCount{{Kind: 2, Gaps: count, UnknownGaps: count}}}, nil
}

// collectionMetrics giả Event Search cho số liệu các chặng.
type collectionMetrics struct {
	es.EventSearchServiceClient // Nhúng để các RPC khác vẫn thoả interface.
}

// ReadCollection giả Event Search trả cả số tổng lẫn chặng Agent cho mọi
// actor; số bản ghi chờ ở chặng Agent là số nhóm của actor, để test thấy
// Gateway chuyển đúng phạm vi và tự bỏ số tổng của phiên giới hạn nhóm.
func (collectionMetrics) ReadCollection(_ context.Context, req *es.ReadCollectionRequest, _ ...grpc.CallOption) (*es.ReadCollectionResponse, error) {
	return &es.ReadCollectionResponse{
		Storage: &es.CollectionStage{Status: "normal", Pending: new(uint64(27))},
		Agent:   &es.CollectionStage{Status: "normal", Pending: new(uint64(len(req.GetActor().GetGroupIds())))},
	}, nil
}

// TestCollectionKeepsGlobalMetricsOutOfScopedResponse kiểm cả JSON trả về
// và lỗi yêu cầu có PromQL hay body, với quyền chỉ đọc đã được IAM cấp.
func TestCollectionKeepsGlobalMetricsOutOfScopedResponse(t *testing.T) {
	dist := t.TempDir()
	writeConsoleIndex(t, dist)
	for _, all := range []bool{false, true} {
		a := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: "read_only", action: "collection.read", all: all}
		handler, err := apigateway.NewHandler(a, scopedGaps{}, "https://console.test", dist, apigateway.WithEventSearch(collectionMetrics{}))
		require.NoError(t, err)
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/api/v1/collection/status", nil))
		require.Equal(t, http.StatusOK, out.Code, out.Body.String())
		if all {
			require.Contains(t, out.Body.String(), `"pending":"27"`)
		} else {
			require.JSONEq(t, `{"agent":{"status":"normal","pending":"1","errors":[],"delivery_failures":[]},"receive_gaps":[{"kind":2,"gaps":"1","known_records":"0","unknown_gaps":"1"}]}`, out.Body.String())
		}
		for _, r := range []*http.Request{
			httptest.NewRequest(http.MethodGet, "/api/v1/collection/status?query=up", nil),
			httptest.NewRequest(http.MethodGet, "/api/v1/collection/status", strings.NewReader(`{"query":"up"}`)),
		} {
			out = httptest.NewRecorder()
			handler.ServeHTTP(out, r)
			require.Equal(t, http.StatusBadRequest, out.Code, out.Body.String())
		}
	}
}
