package identityaccess_test

import (
	"encoding/base64"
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
