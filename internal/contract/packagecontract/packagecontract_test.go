package packagecontract

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRefMatchesServePattern: đường dẫn Agent dựng và mẫu Gateway đăng ký là hai nửa
// của một hợp đồng; lệch nhau thì mọi lần tải đều 404.
func TestRefMatchesServePattern(t *testing.T) {
	for _, tc := range []struct {
		name string
		ref  Ref
		path string // Đường dẫn trên dây, viết tay theo 06.20 mục 9.6.
	}{
		{"tệp của gói Agent", Ref{KindAgent, Version{1, 1, 0}, "edr-agent.msi"}, "/pkg/agent/1.1.0/edr-agent.msi"},
		{"phần đầu của bộ nhận diện", Ref{KindContent, Version{2026, 112, 1}, ManifestFileName}, "/pkg/content/2026.112.1/package.manifest"},
		// Tên như vậy không qua được luật manifest; ở đây chỉ kiểm nó không đổi nghĩa đường dẫn.
		{"dấu gạch chéo trong tên được mã hoá", Ref{KindAgent, Version{1, 1, 0}, "a/b"}, "/pkg/agent/1.1.0/a%2Fb"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.path, tc.ref.URLPath())

			// ServeMux thật đọc lại đúng ba phần của Ref.
			var version, file string
			mux := http.NewServeMux()
			mux.HandleFunc(ServePattern(tc.ref.Kind), func(_ http.ResponseWriter, r *http.Request) {
				version, file = r.PathValue("version"), r.PathValue("file")
			})
			mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tc.ref.URLPath(), nil))
			require.Equal(t, tc.ref.Version.String(), version)
			require.Equal(t, tc.ref.File, file)
		})
	}
}

// TestServedKindsLeaveOutRules: gói luật chỉ dùng ở server, không bao giờ có tuyến tải.
func TestServedKindsLeaveOutRules(t *testing.T) {
	require.Equal(t, []Kind{KindAgent, KindContent}, ServedKinds())
}

// TestStoreDirFollowsTheDocumentedLayout: kho là chỗ hai container cùng đọc ghi, nên
// đường dẫn được so với chữ viết tay ở 06.20 mục 3.
func TestStoreDirFollowsTheDocumentedLayout(t *testing.T) {
	require.Equal(t, "agent/1.1.0", StoreDir(KindAgent, "", Version{1, 1, 0}))
	require.Equal(t, "content/2026.112.1", StoreDir(KindContent, "", Version{2026, 112, 1}))
	require.Equal(t, "rules/windows-co-ban/3.0.0", StoreDir(KindRules, "windows-co-ban", Version{3, 0, 0}))
}
