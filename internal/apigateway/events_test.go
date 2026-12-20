package apigateway_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	"github.com/duongbui234/edr-server-go/internal/apigateway"
)

// Các RPC giả chỉ cấp danh tính và ảnh chụp synthetic cho lượt HTTPS kiểm thử.
//
// eventAuth giả Identity & Access: Check trả đúng quyết định và danh tính
// mà test đặt sẵn, không kiểm phiên thật.
type eventAuth struct {
	iam.IdentityAccessServiceClient                   // Nhúng để các RPC khác (không dùng) vẫn thoả interface.
	decision                        iam.CheckDecision // Quyết định Check trả về (cho phép, từ chối...).
	role                            string            // Vai trò của danh tính đã kiểm.
	action                          string            // Hành động ghi vào danh tính; rỗng là events.read.
	all                             bool              // true: phạm vi mọi nhóm; false: một nhóm kiểm thử cố định.
}

// Check trả danh tính của một người dùng kiểm thử cố định, cùng IP của phiên
// gửi lên, để Gateway chuyển tiếp sang Event Search. Không bao giờ trả lỗi.
func (a eventAuth) Check(_ context.Context, in *iam.CheckRequest, _ ...grpc.CallOption) (*iam.CheckResponse, error) {
	s := in.GetSession()
	action := a.action
	if action == "" {
		action = "events.read"
	}
	var groups []string
	if !a.all {
		groups = []string{"fa20ef1f-b339-4a30-a6bf-674c8416b2e2"} // Nhóm kiểm thử được IAM cấp.
	}
	return &iam.CheckResponse{Decision: a.decision, Identity: &iam.CheckedIdentity{
		UserId: "8767b332-a783-46d3-a8b8-1a2755469109", Role: a.role,
		Ip: s.GetIp(), Action: action,
		AllGroups: a.all, GroupIds: groups,
	}}, nil
}

// holdClient giả Agent Management cho ảnh chụp phạm vi chặn của tuyến đọc.
type holdClient struct {
	am.AgentAdministrationServiceClient                            // Nhúng để các RPC khác vẫn thoả interface.
	response                            *am.GetUplinkHoldsResponse // Ảnh chụp trả về (hoàn tất hay thiếu dấu hoàn tất).
	err                                 error                      // Lỗi trả về thay cho ảnh chụp, nếu có.
	calls                               int                        // Số lần Gateway gọi, để test biết Gateway dừng trước bước này.
}

// GetUplinkHolds đếm lượt gọi rồi trả response và err đã đặt.
func (c *holdClient) GetUplinkHolds(context.Context, *am.GetUplinkHoldsRequest, ...grpc.CallOption) (*am.GetUplinkHoldsResponse, error) {
	c.calls++
	return c.response, c.err
}

// eventClient giả Event Search: ghi lại yêu cầu cuối để test kiểm Gateway
// chuyển đúng actor và ảnh chụp.
type eventClient struct {
	es.EventSearchServiceClient                       // Nhúng để các RPC khác vẫn thoả interface.
	last                        *es.ReadEventsRequest // Yêu cầu ReadEvents gần nhất; nil là Gateway chưa gọi.
}

// ReadEvents lưu req vào last rồi trả một trang rỗng, không lỗi.
func (c *eventClient) ReadEvents(_ context.Context, req *es.ReadEventsRequest, _ ...grpc.CallOption) (*es.ReadEventsResponse, error) {
	c.last = req
	return &es.ReadEventsResponse{}, nil // Kho synthetic trả một trang rỗng.
}

// TestEventReadsRequireFreshCompleteHolds đi qua HTTP để kiểm thứ tự Check,
// GetUplinkHolds và truy vấn kho, gồm phiên bị từ chối và thiếu dấu hoàn tất.
func TestEventReadsRequireFreshCompleteHolds(t *testing.T) {
	for _, role := range []string{"administrator", "soc_analyst", "read_only"} {
		t.Run(role, func(t *testing.T) {
			dist := t.TempDir()
			writeConsoleIndex(t, dist)
			h := &holdClient{response: &am.GetUplinkHoldsResponse{Complete: true}}
			esClient := &eventClient{}
			a := eventAuth{decision: iam.CheckDecision_CHECK_DECISION_ALLOWED, role: role}
			handler, err := apigateway.NewHandler(a, h, "https://console.test", dist, apigateway.WithEventSearch(esClient))
			require.NoError(t, err)
			get := func(path string) *httptest.ResponseRecorder {
				w := httptest.NewRecorder()
				r := httptest.NewRequest(http.MethodGet, path, nil)
				r.Header.Set("X-User-Role", "forged")
				handler.ServeHTTP(w, r)
				return w
			}
			w := get("/api/v1/events?limit=1")
			require.Equal(t, http.StatusOK, w.Code, w.Body.String())
			require.JSONEq(t, `{"items":[],"next_cursor":null}`, w.Body.String())
			require.Equal(t, role, esClient.last.GetActor().GetRole())
			require.False(t, esClient.last.GetActor().GetAllGroups())
			require.Equal(t, uint32(1), esClient.last.GetFilters().GetLimit())
			require.Equal(t, 1, h.calls)

			esClient.last = nil
			h.response = &am.GetUplinkHoldsResponse{}
			w = get("/api/v1/events?limit=1&cursor=another-page")
			require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
			require.NotContains(t, w.Body.String(), "items")
			require.Nil(t, esClient.last)
			require.Equal(t, 2, h.calls)
			h.err = errors.New("lỗi kết nối synthetic")
			w = get("/api/v1/events/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
			require.Equal(t, http.StatusServiceUnavailable, w.Code, w.Body.String())
			require.Equal(t, 3, h.calls)
			require.Nil(t, esClient.last)

			for decision, code := range map[iam.CheckDecision]int{
				iam.CheckDecision_CHECK_DECISION_SESSION_INVALID: http.StatusUnauthorized,
				iam.CheckDecision_CHECK_DECISION_CSRF_INVALID:    http.StatusForbidden,
			} {
				a.decision = decision
				denied, err := apigateway.NewHandler(a, h, "https://console.test", dist, apigateway.WithEventSearch(esClient))
				require.NoError(t, err)
				w = httptest.NewRecorder()
				denied.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/v1/events", nil))
				require.Equal(t, code, w.Code)
				require.Equal(t, 3, h.calls)
				require.Nil(t, esClient.last)
			}
		})
	}
}
