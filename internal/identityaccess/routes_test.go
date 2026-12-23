package identityaccess

import (
	"testing"

	"github.com/stretchr/testify/require"

	alerts "github.com/duongbui234/edr-server-go/internal/contract/alertmanagementcontract"
	rules "github.com/duongbui234/edr-server-go/internal/contract/detectionenginecontract"
)

// TestWhoReadsAlertsAlsoReadsRules: Alert Management cho mọi người xem được cảnh báo thấy
// luôn cảnh báo tình trạng phát hiện, vì ai xem được cảnh báo cũng xem được luật (06.19 mục
// 6.1). Bảng quyền đổi khác đi thì phải xét lại điều đó.
func TestWhoReadsAlertsAlsoReadsRules(t *testing.T) {
	require.Subset(t, actionRoles[rules.RulesRead], actionRoles[alerts.AlertsRead])
}
