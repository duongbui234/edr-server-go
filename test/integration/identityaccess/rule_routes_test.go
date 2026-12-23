package identityaccess_test

import (
	"encoding/base64"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	iam "github.com/duongbui234/edr-server-go/gen/edr/internalapi/identityaccess/v1"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
)

// TestEveryRoleMayReadRules: cả ba vai trò mở được trang Luật (06.16 mục 10),
// kể cả Read-only, qua đúng hai mẫu tuyến mà API Gateway gửi.
func TestEveryRoleMayReadRules(t *testing.T) {
	c := startAdminTestConsole(t)
	admin := c.login(t, "primary", "primary-password")
	for role, user := range map[string]adminTestSession{
		"administrator": admin,
		"soc_analyst":   c.createActiveUser(t, admin, "rules-analyst", "soc_analyst"),
		"read_only":     c.createActiveUser(t, admin, "rules-viewer", "read_only"),
	} {
		token, err := base64.RawURLEncoding.DecodeString(user.cookie.Value)
		require.NoError(t, err)
		for _, template := range []string{rules.RulesPath, rules.RulePath} {
			reply, err := c.rpc.Check(t.Context(), &iam.CheckRequest{Session: &iam.SessionRequest{
				SessionToken: token, Ip: "127.0.0.1", Method: "GET", RouteTemplate: template, RequestId: uuid.NewString(),
			}})
			require.NoError(t, err, "%s %s", role, template)
			require.Equal(t, iam.CheckDecision_CHECK_DECISION_ALLOWED, reply.GetDecision(), "%s %s", role, template)
			require.Equal(t, "rules.read", reply.GetIdentity().GetAction(), "%s %s", role, template)
		}
	}
}

// TestOnlyAdministratorsAndAnalystsMayWriteRules: bốn tuyến ghi luật đi qua Identity &
// Access với hành động rules.write. Read-only nhận 403 và lần thử có trong kiểm toán;
// hai vai trò còn lại qua được Check và chỉ dừng ở chỗ test này không gắn Detection
// engine (503).
func TestOnlyAdministratorsAndAnalystsMayWriteRules(t *testing.T) {
	c := startAdminTestConsole(t)
	admin := c.login(t, "primary", "primary-password")
	analyst := c.createActiveUser(t, admin, "rules-analyst", "soc_analyst")
	viewer := c.createActiveUser(t, admin, "rules-viewer", "read_only")
	rule := "/rules/" + uuid.NewString()

	for _, path := range []string{"/rules", rule + "/versions", "/rules/check", rule + "/mode"} {
		for role, allowed := range map[string]adminTestSession{"administrator": admin, "soc_analyst": analyst} {
			reply, err := c.call(t.Context(), allowed, "POST", path, `{}`)
			require.NoError(t, err, "%s %s", role, path)
			require.Equal(t, http.StatusServiceUnavailable, reply.status, "%s %s: %s", role, path, reply.body)
		}
		reply, err := c.call(t.Context(), viewer, "POST", path, `{}`)
		require.NoError(t, err, path)
		require.Equal(t, http.StatusForbidden, reply.status, "%s: %s", path, reply.body)
		require.Equal(t, "FORBIDDEN", reply.code, path)
	}

	var denied int
	require.NoError(t, c.owner.QueryRowContext(t.Context(), `SELECT count(*) FROM audit_events
		WHERE event_type = 'access_denied' AND action = 'rules.write' AND outcome = 'failure' AND actor_id = $1`, viewer.userID).Scan(&denied))
	require.Equal(t, 4, denied, "mỗi lần Read-only thử ghi có một dòng kiểm toán")
}
