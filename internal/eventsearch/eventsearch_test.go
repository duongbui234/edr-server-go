package eventsearch

import (
	"strings"
	"testing"
	"time"

	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// RPC thiếu trong chính sách bị mTLS từ chối khi chạy thật, mà test gọi thẳng server
// không thấy. Mọi RPC của dịch vụ phải có trong bảng, chỉ cho API Gateway.
func TestEveryRPCAllowsAPIGatewayOnly(t *testing.T) {
	service := es.EventSearchService_ServiceDesc
	var methods []string
	for _, m := range service.Methods {
		methods = append(methods, m.MethodName)
	}
	for _, s := range service.Streams {
		methods = append(methods, s.StreamName)
	}
	policy := rpcPolicy()
	for _, name := range methods {
		allowed := policy["/"+service.ServiceName+"/"+name]
		if len(allowed) != 1 || allowed[0] != mtls.APIGateway {
			t.Errorf("RPC %s cho %v gọi, muốn chỉ %s", name, allowed, mtls.APIGateway)
		}
	}
}

// TestRunRequiresDatabaseWhenAuditEnabled kiểm CODING_STANDARDS "Cấu hình":
// bật kiểm toán (mặc định) mà thiếu EDR_EVENT_SEARCH_DATABASE_URL thì Run báo
// đúng tên biến thiếu, không để pgx lùi về PGHOST hay localhost.
func TestRunRequiresDatabaseWhenAuditEnabled(t *testing.T) {
	err := Run(t.Context(), nil, Config{AuditEnabled: true})
	if err == nil || !strings.Contains(err.Error(), DatabaseEnv) {
		t.Fatalf("Run = %v, muốn lỗi nêu %s", err, DatabaseEnv)
	}
}

// TestRunRequiresAgentManagementWhenAuditEnabled: có database thì có xuất tệp, và worker
// của nó phải hỏi được Agent Management phạm vi đang bị chặn (LLD 9.9 mục 8.1). Thiếu
// địa chỉ thì dừng lúc khởi động, không để mọi việc xuất chờ mãi.
func TestRunRequiresAgentManagementWhenAuditEnabled(t *testing.T) {
	err := Run(t.Context(), nil, Config{AuditEnabled: true, DatabaseURL: "postgres://x", KafkaBrokers: []string{"x:9092"}})
	if err == nil || !strings.Contains(err.Error(), "EDR_EVENT_SEARCH_AGENT_MANAGEMENT_ADDR") {
		t.Fatalf("Run = %v, muốn lỗi nêu EDR_EVENT_SEARCH_AGENT_MANAGEMENT_ADDR", err)
	}
}

// TestRunRejectsBadExportLimits: trần của xuất tệp sai thì dừng lúc khởi động, nêu đúng
// tên biến, thay vì chạy với trần khác hẳn điều người vận hành đặt.
func TestRunRejectsBadExportLimits(t *testing.T) {
	good := Config{ExportMaxRows: 100_000, ExportMaxBytes: 1 << 30, ExportTTL: 24 * time.Hour}
	for name, change := range map[string]func(*Config){
		"EDR_EVENT_SEARCH_EXPORT_MAX_ROWS":  func(c *Config) { c.ExportMaxRows = 100_001 },
		"EDR_EVENT_SEARCH_EXPORT_MAX_BYTES": func(c *Config) { c.ExportMaxBytes = 0 },
		"EDR_EVENT_SEARCH_EXPORT_TTL":       func(c *Config) { c.ExportTTL = 0 },
	} {
		cfg := good
		change(&cfg)
		if err := Run(t.Context(), nil, cfg); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("Run = %v, muốn lỗi nêu %s", err, name)
		}
	}
}
