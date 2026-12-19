package apigateway_test

import (
	"os"
	"path/filepath"
	"testing"
)

// writeConsoleIndex tạo tệp tĩnh tối thiểu cho bài thử Gateway qua HTTPS.
func writeConsoleIndex(t *testing.T, dir string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>EDR Server</title>"), 0600); err != nil {
		t.Fatal(err)
	}
}
