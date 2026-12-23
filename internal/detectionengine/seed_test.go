package detectionengine

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/detectionengine/ledger"
)

// TestSampleRulesCompile kiểm mọi luật mẫu dịch được: lệnh seed không dịch thử, nên
// câu viết sai chỉ lộ ra khi luật đã chạy và lỗi.
func TestSampleRulesCompile(t *testing.T) {
	for _, r := range sampleRules {
		_, err := compile(ledger.Rule{Language: "pipe", Query: r.Query})
		require.NoError(t, err, r.Name)
	}
}
