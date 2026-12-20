package eventsearch

import (
	"strings"
	"testing"
)

// TestRunRequiresDatabaseWhenAuditEnabled kiểm CODING_STANDARDS "Cấu hình":
// bật kiểm toán (mặc định) mà thiếu EDR_EVENT_SEARCH_DATABASE_URL thì Run báo
// đúng tên biến thiếu, không để pgx lùi về PGHOST hay localhost.
func TestRunRequiresDatabaseWhenAuditEnabled(t *testing.T) {
	err := Run(t.Context(), nil, Config{AuditEnabled: true})
	if err == nil || !strings.Contains(err.Error(), DatabaseEnv) {
		t.Fatalf("Run = %v, muốn lỗi nêu %s", err, DatabaseEnv)
	}
}
