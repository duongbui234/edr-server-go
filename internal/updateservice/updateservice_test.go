package updateservice

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"log/slog"
	"os"
	"path/filepath"
	"testing"

	"github.com/caarlos0/env/v11"
	"github.com/stretchr/testify/require"

	updatev1 "github.com/duongbui234/edr-server-go/gen/edr/internalapi/updateservice/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// parseConfig đọc cấu hình từ các biến bắt buộc cộng extra, như khi dịch vụ khởi động.
func parseConfig(extra map[string]string) (Config, error) {
	vars := map[string]string{
		"EDR_UPDATE_SERVICE_DATABASE_URL":          "x",
		"EDR_UPDATE_SERVICE_KAFKA_BROKERS":         "x",
		"EDR_UPDATE_SERVICE_DETECTION_ENGINE_ADDR": "x",
		"EDR_UPDATE_SERVICE_AGENT_MANAGEMENT_ADDR": "x",
	}
	for name, value := range extra {
		vars[name] = value
	}
	var cfg Config
	err := env.ParseWithOptions(&cfg, env.Options{Environment: vars})
	if err == nil {
		err = cfg.validate()
	}
	return cfg, err
}

// TestConfigDefaults: không khai gì thêm thì giữ lại 5 GB và dùng đúng các đường dẫn mà
// Compose gắn volume vào (06.20 mục 14).
func TestConfigDefaults(t *testing.T) {
	cfg, err := parseConfig(nil)
	require.NoError(t, err)
	require.Equal(t, uint64(5<<30), cfg.MinFreeBytes)
	require.Equal(t, "/srv/edr/packages", cfg.StoreDir)
	require.Equal(t, "/etc/edr/package-keys", cfg.TrustedKeysDir)
	require.Equal(t, ":8080", cfg.GRPCAddr)
	require.Equal(t, "/etc/edr/internal-tls/client/tls.crt", cfg.InternalClientCertFile)
	require.Equal(t, "/etc/edr/internal-tls/client/tls.key", cfg.InternalClientKeyFile)
}

// TestConfigNeedsAgentManagement: thiếu địa chỉ Agent Management thì không khởi động. Chạy tiếp thì mọi
// thứ trông vẫn ổn mà không gói nào chọn làm đích được.
func TestConfigNeedsAgentManagement(t *testing.T) {
	_, err := parseConfig(map[string]string{"EDR_UPDATE_SERVICE_AGENT_MANAGEMENT_ADDR": ""})
	// Biến rỗng qua được thư viện đọc cấu hình; Dial từ chối nó lúc khởi động (TestServiceRefusesToStart).
	require.NoError(t, err)
	var cfg Config
	require.ErrorContains(t, env.ParseWithOptions(&cfg, env.Options{Environment: map[string]string{
		"EDR_UPDATE_SERVICE_DATABASE_URL": "x", "EDR_UPDATE_SERVICE_KAFKA_BROKERS": "x"}}), "EDR_UPDATE_SERVICE_AGENT_MANAGEMENT_ADDR")
}

// TestConfigRejectsMinFreeBytes: mức phải còn trống sai thì không khởi động. 0 nghĩa là cho
// gói lấp đầy đĩa, kéo PostgreSQL và Redpanda cùng máy dừng theo.
func TestConfigRejectsMinFreeBytes(t *testing.T) {
	for _, value := range []string{"0", "-1", "5GB"} {
		t.Run(value, func(t *testing.T) {
			_, err := parseConfig(map[string]string{"EDR_UPDATE_SERVICE_MIN_FREE_BYTES": value})
			require.Error(t, err)
		})
	}
}

// TestCommandRejectsUnknownArguments: gõ sai lệnh thì in cách dùng, không mở database.
func TestCommandRejectsUnknownArguments(t *testing.T) {
	require.False(t, IsCommand(nil), "không có tham số là chạy dịch vụ")
	require.False(t, IsCommand([]string{"healthcheck"}), "khung chạy chung xử lý healthcheck")
	for _, args := range [][]string{{"migrate", "x"}, {"serve"}, {"keys", "add"}} {
		require.True(t, IsCommand(args), args)
		require.ErrorContains(t, Command(t.Context(), args), "dùng:", args)
	}
	t.Setenv(DatabaseEnv, "")
	require.ErrorContains(t, Command(t.Context(), []string{"migrate"}), DatabaseEnv)
}

// TestRPCPolicyNamesOnlyAPIGateway đi qua mọi RPC khai trong hợp đồng. Bảng quyền từ chối RPC
// không có tên, nên RPC thêm vào proto mà quên khai ở bảng sẽ luôn trả PERMISSION_DENIED khi
// chạy thật dù phần xử lý đúng.
func TestRPCPolicyNamesOnlyAPIGateway(t *testing.T) {
	policy := rpcPolicy()
	desc := updatev1.PackageAdminService_ServiceDesc
	var methods []string // Tên đầy đủ "/gói.Service/Method".
	for _, method := range desc.Methods {
		methods = append(methods, "/"+desc.ServiceName+"/"+method.MethodName)
	}
	for _, stream := range desc.Streams {
		methods = append(methods, "/"+desc.ServiceName+"/"+stream.StreamName)
	}
	require.NotEmpty(t, methods)
	for _, method := range methods {
		require.Equal(t, []string{mtls.APIGateway}, policy[method], method)
	}
	require.Len(t, policy, len(methods), "bảng quyền không giữ tên RPC đã bỏ khỏi hợp đồng")
}

// writeKey đặt một khoá công khai P-256 mới vào dir/file và trả nội dung tệp.
func writeKey(t *testing.T, dir, file string) []byte {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	der, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	require.NoError(t, err)
	data := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	writeFile(t, dir, file, data)
	return data
}

// writeFile ghi data vào dir/file, tạo thư mục con khi thiếu.
func writeFile(t *testing.T, dir, file string, data []byte) {
	t.Helper()
	name := filepath.Join(dir, file)
	require.NoError(t, os.MkdirAll(filepath.Dir(name), 0o700))
	require.NoError(t, os.WriteFile(name, data, 0o600))
}

// TestTrustedKeysMessageNamesRejectedFiles: trang nhận đủ ba loại theo thứ tự cố định, mỗi
// loại kèm tên các tệp không được tin của chính nó. Tên tệp không phải UTF-8 không được làm
// hỏng câu trả lời, vì protobuf từ chối mã hoá chuỗi như vậy.
func TestTrustedKeysMessageNamesRejectedFiles(t *testing.T) {
	dir := t.TempDir()
	writeKey(t, dir, "agent/K1.pem")
	writeFile(t, dir, "agent/K2.pem", []byte("hỏng"))
	shared := writeKey(t, dir, "content/chung.pem")
	writeFile(t, dir, "rules/chung.pem", shared)
	writeFile(t, dir, "rules/\xff.pem", []byte("hỏng"))
	keys, err := packagecontract.LoadTrustedKeys(dir)
	require.NoError(t, err)

	got := trustedKeysMessage(keys)
	require.Len(t, got, 3)
	require.Equal(t, updatev1.StoredPackageKind_STORED_PACKAGE_KIND_AGENT, got[0].GetKind())
	require.Len(t, got[0].GetKeyIds(), 1)
	require.Regexp(t, `^[0-9a-f]{16}$`, got[0].GetKeyIds()[0])
	require.Equal(t, []string{"agent/K2.pem"}, got[0].GetRejectedFiles())
	require.Equal(t, updatev1.StoredPackageKind_STORED_PACKAGE_KIND_CONTENT, got[1].GetKind())
	require.Empty(t, got[1].GetKeyIds(), "khoá nằm ở hai loại không được tin ở loại nào")
	require.Equal(t, []string{"content/chung.pem"}, got[1].GetRejectedFiles())
	require.Equal(t, updatev1.StoredPackageKind_STORED_PACKAGE_KIND_RULES, got[2].GetKind())
	require.Empty(t, got[2].GetKeyIds())
	require.Equal(t, []string{"rules/chung.pem", "rules/\uFFFD.pem"}, got[2].GetRejectedFiles())
}

// TestStartupLogNamesKeysAndRejectedFiles: log lúc khởi động đủ để người vận hành biết server
// tin khoá nào, bỏ qua tệp nào vì sao, và loại nào chưa có khoá (06.20 mục 5).
func TestStartupLogNamesKeysAndRejectedFiles(t *testing.T) {
	dir := t.TempDir()
	writeKey(t, dir, "agent/K1.pem")
	writeFile(t, dir, "content/K2.pem", []byte("hỏng"))
	keys, err := packagecontract.LoadTrustedKeys(dir)
	require.NoError(t, err)
	var out bytes.Buffer
	logTrustedKeys(t.Context(), slog.New(slog.NewTextHandler(&out, nil)), keys)

	require.Contains(t, out.String(), keys.For(packagecontract.KindAgent)[0].ID.String())
	require.Contains(t, out.String(), "file=content/K2.pem")
	require.Contains(t, out.String(), "tệp không phải PEM")
	require.Contains(t, out.String(), "kind=content")
	require.Contains(t, out.String(), "kind=rules")
}
