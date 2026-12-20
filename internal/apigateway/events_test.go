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
type eventAuth struct {
	iam.IdentityAccessServiceClient
	decision iam.CheckDecision
	role     string
	action   string
	all      bool
}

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

type holdClient struct {
	am.AgentAdministrationServiceClient
	response *am.GetUplinkHoldsResponse
	err      error
	calls    int
}

func (c *holdClient) GetUplinkHolds(context.Context, *am.GetUplinkHoldsRequest, ...grpc.CallOption) (*am.GetUplinkHoldsResponse, error) {
	c.calls++
	return c.response, c.err
}

type eventClient struct {
	es.EventSearchServiceClient
	last *es.ReadEventsRequest
}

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
