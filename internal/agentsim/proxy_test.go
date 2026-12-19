package agentsim

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestCLIRejectsInvalidProxy kiểm lệnh enroll báo sai proxy trước khi đọc
// CA hay mở tệp trạng thái. Giá trị cấu hình có thể chứa bí mật gõ nhầm.
func TestCLIRejectsInvalidProxy(t *testing.T) {
	dir := t.TempDir()
	state := filepath.Join(dir, "state.sqlite")
	t.Setenv("EDR_AGENT_SIM_GATEWAY_ADDR", "localhost:8443")
	t.Setenv("EDR_AGENT_SIM_CA_FILE", filepath.Join(dir, "chua-co-ca.pem"))
	t.Setenv("EDR_AGENT_SIM_STATE_FILE", state)
	for _, raw := range []string{"https://proxy:3128", "http://user:sample-password@proxy:3128", "http://proxy:65536"} {
		t.Setenv("EDR_AGENT_SIM_PROXY_URL", raw)
		err := Main(t.Context(), []string{"enroll"}, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "EDR_AGENT_SIM_PROXY_URL") || strings.Contains(err.Error(), raw) {
			t.Fatalf("mong đợi lỗi cấu hình proxy không in URL, nhận %v", err)
		}
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatalf("cấu hình proxy sai phải dừng trước khi tạo trạng thái: %v", err)
	}
}

// TestDialHTTPConnectReportsRefusal kiểm proxy từ chối CONNECT, Agent
// trả lỗi có mã HTTP và bỏ nội dung phản hồi do proxy cung cấp.
func TestDialHTTPConnectReportsRefusal(t *testing.T) {
	t.Parallel()
	const target = "gateway.lab:8443"
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Host != target {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		http.Error(w, "nội dung do proxy đặt", http.StatusProxyAuthRequired)
	}))
	defer proxy.Close()
	addr, err := httpProxyAddr(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	conn, err := dialHTTPConnect(ctx, addr, target)
	if conn != nil {
		_ = conn.Close()
		t.Fatal("proxy từ chối nhưng Agent vẫn trả đường hầm")
	}
	if err == nil || err.Error() != "HTTP proxy từ chối CONNECT (HTTP 407)" {
		t.Fatalf("mong đợi lỗi CONNECT với mã HTTP 407, nhận %v", err)
	}
}
