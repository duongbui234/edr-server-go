package storetls_test

import (
	"crypto/tls"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
