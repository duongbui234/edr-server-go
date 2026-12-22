package storetls_test

import (
	"crypto/tls"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/duongbui234/edr-server-go/internal/platform/storetls"
)

// TestClientTrustsConfiguredCAAndHost kiểm biên TLS thật: CA và tên kho phải
// khớp, còn CA thiếu hoặc không đọc được phải làm cấu hình thất bại.
func TestClientTrustsConfiguredCAAndHost(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	ca := filepath.Join(t.TempDir(), "ca.crt")
	for _, path := range []string{"", ca} {
		if _, err := storetls.ClientConfig(path); err == nil {
			t.Fatalf("chấp nhận CA thiếu: %q", path)
		}
	}

	cert := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(ca, cert, 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := storetls.ClientConfig(ca)
	if err != nil {
		t.Fatal(err)
	}
	// Cùng CA đúng nhưng sai tên kho phải bị từ chối ở bắt tay.
	wrongHost := config.Clone()
	wrongHost.ServerName = "wrong.invalid"
	if conn, err := tls.Dial("tcp", server.Listener.Addr().String(), wrongHost); err == nil {
		_ = conn.Close()
		t.Fatal("chấp nhận chứng chỉ của máy chủ khác")
	}

	transport := &http.Transport{TLSClientConfig: config}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}
	response, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("mã HTTP: %d", response.StatusCode)
	}
}

// TestParseEndpointRejectsCredentialsAndPaths kiểm địa chỉ kho lấy từ cấu hình:
// không mang mật khẩu, không đổi đường dẫn, và lỗi không chép lại địa chỉ.
func TestParseEndpointRejectsCredentialsAndPaths(t *testing.T) {
	for _, raw := range []string{"https://clickhouse:8443", "http://127.0.0.1:8123/"} {
		if _, err := storetls.ParseEndpoint(raw); err != nil {
			t.Errorf("từ chối %q: %v", raw, err)
		}
	}
	for _, raw := range []string{
		"", "clickhouse:8443", "https://", "ftp://clickhouse", "https://user:bi-mat@clickhouse:8443",
		"https://clickhouse:8443/?password=bi-mat", "https://clickhouse:8443/#bi-mat", "https://clickhouse:8443/play", "://bi-mat",
	} {
		_, err := storetls.ParseEndpoint(raw)
		if err == nil {
			t.Errorf("chấp nhận %q", raw)
		} else if strings.Contains(err.Error(), "bi-mat") {
			t.Errorf("lỗi chép lại địa chỉ: %v", err)
		}
	}
}
