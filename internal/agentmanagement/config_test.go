package agentmanagement_test

import (
	"strings"
	"testing"
	"time"

	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
)

// TestRunRejectsNonPositiveLostAfter kiểm EDR_AGENT_MANAGEMENT_LOST_AFTER:
// thông báo lỗi nói giá trị phải dương, nên 0 cũng bị từ chối trước khi
// service mở chứng chỉ, database hay cổng nào. Runtime nil vì Run phải dừng
// trước khi dùng tới nó.
func TestRunRejectsNonPositiveLostAfter(t *testing.T) {
	for _, lostAfter := range []time.Duration{0, -time.Second} {
		err := agentmanagement.Run(t.Context(), nil, agentmanagement.Config{LostAfter: lostAfter})
		if err == nil || !strings.Contains(err.Error(), "EDR_AGENT_MANAGEMENT_LOST_AFTER") {
			t.Fatalf("LostAfter=%v: Run = %v, muốn lỗi cấu hình EDR_AGENT_MANAGEMENT_LOST_AFTER", lostAfter, err)
		}
	}
}
