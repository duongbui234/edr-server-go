package integrationservice

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/caarlos0/env/v11"
	"github.com/stretchr/testify/require"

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
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			config := defaults
			tt.edit(&config)
			require.ErrorContains(t, config.validate(), tt.variable)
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

// TestRPCPolicyAllowsAPIGatewayOnEveryMethod đi qua mọi RPC khai trong hợp đồng. Bảng
// quyền từ chối RPC không có tên, nên RPC thêm vào proto mà quên khai ở bảng sẽ luôn
// trả PERMISSION_DENIED khi chạy thật dù handler đúng.
func TestRPCPolicyAllowsAPIGatewayOnEveryMethod(t *testing.T) {
	desc := integrationv1.IntegrationService_ServiceDesc
	var methods []string
	for _, method := range desc.Methods {
		methods = append(methods, method.MethodName)
	}
	for _, stream := range desc.Streams {
		methods = append(methods, stream.StreamName)
	}
	require.NotEmpty(t, methods)

	policy := rpcPolicy()
	for _, method := range methods {
		require.Equal(t, []string{mtls.APIGateway}, policy["/"+desc.ServiceName+"/"+method], method)
	}
	require.Len(t, policy, len(methods), "bảng quyền không giữ tên RPC đã bỏ khỏi hợp đồng")
}
