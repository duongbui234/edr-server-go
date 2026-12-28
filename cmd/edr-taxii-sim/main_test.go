package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/taxiisim"
)

// Lệnh "set" là đường duy nhất để lab đổi nội dung, tài khoản và lỗi của server đang chạy.
func TestSetReplacesScenario(t *testing.T) {
	sim := taxiisim.New(taxiisim.Scenario{}) // Server ngoan, không đăng nhập.
	public := httptest.NewServer(sim)
	defer public.Close()
	control := httptest.NewServer(controlHandler(sim))
	defer control.Close()
	address := strings.TrimPrefix(control.URL, "http://") // set nhận host:cổng như cờ -control.

	// status hỏi collection không kèm đăng nhập và trả mã HTTP.
	status := func() int {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, public.URL+taxiisim.CollectionPath, nil)
		require.NoError(t, err)
		request.Header.Set("Accept", "application/taxii+json;version=2.1")
		response, err := http.DefaultClient.Do(request)
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		return response.StatusCode
	}
	require.Equal(t, http.StatusOK, status())

	require.NoError(t, set(t.Context(), address, strings.NewReader(`{"token":"lab-only"}`)))
	require.Equal(t, http.StatusUnauthorized, status())

	// Tệp gõ sai tên trường phải bị từ chối; nhận im lặng thì người thử tưởng đã đổi được.
	require.ErrorContains(t, set(t.Context(), address, strings.NewReader(`{"tokenn":"x"}`)), "400")
	require.ErrorContains(t, set(t.Context(), address, strings.NewReader(`{`)), "400")
	require.Equal(t, http.StatusUnauthorized, status(), "kịch bản hỏng không được thay kịch bản đang chạy")
}
