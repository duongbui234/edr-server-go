package integrationservice

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caarlos0/env/v11"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"

	integrationv1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/integrationservice/v1"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// TestConfigRequiresDatabaseAndBrokers: thiếu chuỗi kết nối hay địa chỉ Redpanda thì
// dịch vụ không khởi động, và lỗi nêu đúng tên biến.
func TestConfigRequiresDatabaseAndBrokers(t *testing.T) {
	for _, missing := range []string{"EDR_INTEGRATION_SERVICE_DATABASE_URL", "EDR_INTEGRATION_SERVICE_KAFKA_BROKERS"} {
		t.Run(missing, func(t *testing.T) {
			vars := map[string]string{
				"EDR_INTEGRATION_SERVICE_DATABASE_URL":  "x",
				"EDR_INTEGRATION_SERVICE_KAFKA_BROKERS": "x",
			}
			delete(vars, missing)
			var cfg Config
			require.ErrorContains(t, env.ParseWithOptions(&cfg, env.Options{Environment: vars}), missing)
		})
	}
}

// TestConfigValidatesSecretKeyAndHostname: giá trị sai thì dịch vụ không khởi động và
// lỗi nêu đúng biến. Mặc định phải qua.
func TestConfigValidatesSecretKeyAndHostname(t *testing.T) {
	var defaults Config
	require.NoError(t, env.ParseWithOptions(&defaults, env.Options{Environment: map[string]string{
		"EDR_INTEGRATION_SERVICE_DATABASE_URL": "x", "EDR_INTEGRATION_SERVICE_KAFKA_BROKERS": "x",
	}}))
	require.NoError(t, defaults.validate())
	require.Equal(t, "edr-server", defaults.SyslogHostname)
	require.Equal(t, "Asia/Ho_Chi_Minh", defaults.Timezone)
	tests := []struct {
		name     string               // Tên ca.
		edit     func(config *Config) // Làm hỏng một biến.
		variable string               // Tên biến mà lỗi phải nêu.
	}{
		{"thư mục khoá rỗng", func(c *Config) { c.SecretKeyDir = "" }, "SECRET_KEY_DIR"},
		{"phiên bản khoá thoát khỏi thư mục", func(c *Config) { c.SecretKeyVersion = "../v1" }, "SECRET_KEY_DIR"},
		{"tên máy rỗng", func(c *Config) { c.SyslogHostname = "" }, "SYSLOG_HOSTNAME"},
		{"tên máy có dấu cách", func(c *Config) { c.SyslogHostname = "edr server" }, "SYSLOG_HOSTNAME"},
		{"tên máy có dấu tiếng Việt", func(c *Config) { c.SyslogHostname = "máy-chủ" }, "SYSLOG_HOSTNAME"},
		{"tên máy xuống dòng", func(c *Config) { c.SyslogHostname = "a\nb" }, "SYSLOG_HOSTNAME"},
		{"tên máy quá dài", func(c *Config) { c.SyslogHostname = strings.Repeat("a", 256) }, "SYSLOG_HOSTNAME"},
		{"múi giờ không có", func(c *Config) { c.Timezone = "Asia/Saigon-2" }, "TIMEZONE"},
		{"múi giờ của máy chạy", func(c *Config) { c.Timezone = "Local" }, "TIMEZONE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := defaults
			tt.edit(&config)
			require.ErrorContains(t, config.validate(), tt.variable)
		})
	}
}

// TestAddressPolicyConfig: biến khai dải chặn và địa chỉ Web Console được đọc đúng;
// giá trị sai thì dịch vụ không khởi động và lỗi nêu đúng biến. Chặn thiếu vì gõ sai
// mà vẫn chạy thì người vận hành tưởng đã chặn.
func TestAddressPolicyConfig(t *testing.T) {
	var cfg Config
	require.NoError(t, env.ParseWithOptions(&cfg, env.Options{Environment: map[string]string{
		"EDR_INTEGRATION_SERVICE_DATABASE_URL":  "x",
		"EDR_INTEGRATION_SERVICE_KAFKA_BROKERS": "x",
		// Compose ghép dải ingress với giá trị của người vận hành, nên dấu phẩy cuối là thường.
		"EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS": "172.30.243.0/24, fd00:9::/64,",
		"EDR_API_GATEWAY_ORIGIN":                "https://edr.corp.test:8443",
	}}))
	require.NoError(t, cfg.validate())
	network, err := cfg.addressRules()
	require.NoError(t, err)
	require.Equal(t, []netip.Prefix{netip.MustParsePrefix("172.30.243.0/24"), netip.MustParsePrefix("fd00:9::/64")}, network.Extra)
	require.Equal(t, "edr.corp.test", network.ConsoleHost)

	tests := []struct {
		name     string               // Tên ca.
		edit     func(config *Config) // Làm hỏng một biến.
		variable string               // Tên biến mà lỗi phải nêu.
	}{
		{"IP không có độ dài dải", func(c *Config) { c.BlockedCIDRs = []string{"10.0.0.5"} }, "EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS"},
		{"độ dài dải quá lớn", func(c *Config) { c.BlockedCIDRs = []string{"10.0.0.0/33"} }, "EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS"},
		{"không phải địa chỉ", func(c *Config) { c.BlockedCIDRs = []string{"noi-bo"} }, "EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS"},
		{"dải IPv4 viết trong IPv6", func(c *Config) { c.BlockedCIDRs = []string{"::ffff:10.0.0.0/104"} }, "EDR_INTEGRATION_SERVICE_BLOCKED_CIDRS"},
		{"origin thiếu lược đồ", func(c *Config) { c.ConsoleOrigin = "edr.corp.test" }, "EDR_API_GATEWAY_ORIGIN"},
		{"origin không có tên máy", func(c *Config) { c.ConsoleOrigin = "https://" }, "EDR_API_GATEWAY_ORIGIN"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := cfg
			tt.edit(&config)
			require.ErrorContains(t, config.validate(), tt.variable)
		})
	}

	// Không khai gì: không chặn thêm, không chặn theo tên Console.
	cfg.BlockedCIDRs, cfg.ConsoleOrigin = nil, ""
	require.NoError(t, cfg.validate())
	network, err = cfg.addressRules()
	require.NoError(t, err)
	require.Empty(t, network.Extra)
	require.Empty(t, network.ConsoleHost)
}

// TestStoreHostsComeFromTheServiceConfig: host của PostgreSQL và từng broker là thứ
// dùng để nhận ra mạng EDR, nên mọi cách viết chuỗi kết nối phải ra đúng host.
func TestStoreHostsComeFromTheServiceConfig(t *testing.T) {
	for _, tt := range []struct {
		name    string   // Tên ca.
		url     string   // Chuỗi kết nối PostgreSQL.
		brokers []string // Địa chỉ Redpanda.
		want    []string // Host mong đợi, không trùng.
	}{
		{"như Compose", "postgres://u:p@postgres:5432/db?sslmode=disable", []string{"redpanda:9092"}, []string{"postgres", "redpanda"}},
		{"nhiều broker, có IPv6 và thiếu cổng", "postgres://u:p@db.internal/db", []string{"[fd00::7]:9092", "kafka-2", " kafka-3:9092"}, []string{"db.internal", "fd00::7", "kafka-2", "kafka-3"}},
		{"chuỗi dạng khoá=giá trị, nhiều host", "host=pg-1,pg-2 user=u dbname=db sslmode=disable", []string{"pg-1:9092"}, []string{"pg-1", "pg-2"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := storeHosts(tt.url, tt.brokers)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

// TestSecretKeyInitCreatesKeyOnce: job integration-key-init chạy lại mỗi lần dựng lab,
// nên lần sau phải giữ nguyên khoá đã có.
func TestSecretKeyInitCreatesKeyOnce(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("EDR_INTEGRATION_SERVICE_SECRET_KEY_DIR", dir)
	require.True(t, IsCommand([]string{"secret-key", "init"}))
	require.NoError(t, Command(t.Context(), []string{"secret-key", "init"}))
	first, err := os.ReadFile(filepath.Join(dir, "v1"))
	require.NoError(t, err)
	require.Len(t, first, 32)
	require.NoError(t, Command(t.Context(), []string{"secret-key", "init"}))
	second, err := os.ReadFile(filepath.Join(dir, "v1"))
	require.NoError(t, err)
	require.Equal(t, first, second, "khoá đã có không bị thay")
}

// TestCommandRejectsUnknownArguments: gõ sai lệnh thì in cách dùng, không mở database.
func TestCommandRejectsUnknownArguments(t *testing.T) {
	require.False(t, IsCommand(nil), "không có tham số là chạy dịch vụ")
	require.False(t, IsCommand([]string{"healthcheck"}), "khung chạy chung xử lý healthcheck")
	for _, args := range [][]string{{"migrate", "x"}, {"rejects"}, {"serve"}, {"secret-key"}, {"secret-key", "rotate"}} {
		require.True(t, IsCommand(args), args)
		require.ErrorContains(t, Command(t.Context(), args), "dùng:", args)
	}
}

// TestCommandNeedsDatabaseURL: thiếu chuỗi kết nối thì lỗi nêu đúng tên biến.
func TestCommandNeedsDatabaseURL(t *testing.T) {
	t.Setenv(DatabaseEnv, "")
	require.ErrorContains(t, Command(t.Context(), []string{"migrate"}), DatabaseEnv)
}

// TestRPCPolicyNamesOneCallerForEveryMethod đi qua mọi RPC khai trong hợp đồng của các
// service mà cổng gRPC đăng ký. Bảng quyền từ chối RPC không có tên, nên RPC thêm vào proto
// mà quên khai ở bảng sẽ luôn trả PERMISSION_DENIED khi chạy thật dù handler đúng. Cấu hình
// chỉ API Gateway được gọi; giao cảnh báo cần gửi chỉ Alert Management được gọi.
func TestRPCPolicyNamesOneCallerForEveryMethod(t *testing.T) {
	policy := rpcPolicy()
	count := 0 // Số RPC của mọi service.
	for caller, services := range map[string][]grpc.ServiceDesc{
		mtls.APIGateway: {
			integrationv1.IntegrationService_ServiceDesc, integrationv1.EmailAdminService_ServiceDesc,
			integrationv1.IocSourceService_ServiceDesc,
		},
		mtls.AlertManagement: {integrationv1.EmailDeliveryService_ServiceDesc},
	} {
		for _, desc := range services {
			require.NotEmpty(t, desc.Methods, desc.ServiceName)
			var methods []string // Tên đầy đủ "/gói.Service/Method".
			for _, method := range desc.Methods {
				methods = append(methods, "/"+desc.ServiceName+"/"+method.MethodName)
			}
			for _, stream := range desc.Streams {
				methods = append(methods, "/"+desc.ServiceName+"/"+stream.StreamName)
			}
			for _, method := range methods {
				require.Equal(t, []string{caller}, policy[method], method)
			}
			count += len(methods)
		}
	}
	require.Len(t, policy, count, "bảng quyền không giữ tên RPC đã bỏ khỏi hợp đồng")
}
