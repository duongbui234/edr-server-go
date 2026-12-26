package agentgateway

import (
	"bytes"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// pendingSecret dựng câu trả lời GetUninstallSecret có bí mật phiên bản version chờ giao, trong khi server đang tính mã
// theo phiên bản current. Mỗi phiên bản có giá trị riêng để phân biệt.
func pendingSecret(version, current uint64) *am.GetUninstallSecretResponse {
	return &am.GetUninstallSecretResponse{
		Session: &uplink.UninstallSecretSession{
			State: uplink.UninstallSecretState_UNINSTALL_SECRET_STATE_PENDING, SecretVersion: version, CurrentVersion: current,
		},
		Secret: bytes.Repeat([]byte{byte(version)}, uplinkcontract.UninstallSecretBytes),
	}
}
