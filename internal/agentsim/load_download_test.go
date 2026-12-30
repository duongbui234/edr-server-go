package agentsim

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract"
	"github.com/duongbui234/edr-server-go/internal/contract/packagecontract/packagetest"
)

// loadPackage đặt gói Agent 1.1.0 vào kho của Gateway giả và trả lịch tải của bài thử: giao sau 3 phút, chờ ngẫu
// nhiên 1 phút.
func loadPackage(t *testing.T, g *packageGateway, data []byte) LoadDownload {
	t.Helper()
	manifest := packagecontract.Manifest{Kind: packagecontract.KindAgent, Version: packageVersion,
		MinServerVersion: packagecontract.Version{0, 6, 0}, ReleasedAt: time.Date(2027, 1, 11, 2, 0, 0, 0, time.UTC)}
	g.publisher.Publish(t, g.store, manifest, packagetest.Content{Name: "edr-agent.msi", Data: data}, packagetest.Content{Name: "notes.txt", Data: []byte("ghi chú")})
	return LoadDownload{Version: packageVersion, Keys: g.publisher.Keys(t), After: 3 * time.Minute, Spread: time.Minute}
}

// TestLoadDownloadWaitsAndResumes: Agent của bài tải chờ tới lượt, chờ đúng Retry-After, tải tiếp bằng Range sau khi
// bị cắt giữa chừng, và chỉ báo xong khi cả gói đúng mã băm.
func TestLoadDownloadWaitsAndResumes(t *testing.T) {
	g := newPackageGateway(t)
	data := bytes.Repeat([]byte("0123456789abcdef"), 1<<14) // 256 KiB.
	const cutAt = 100_000
	g.intercept = func(w http.ResponseWriter, _ *http.Request, n int) bool {
		switch n {
		case 0, 2: // Hết chỗ: một lần ở manifest, một lần ở tệp chính.
			w.Header().Set("Retry-After", "17")
			w.WriteHeader(packagecontract.StatusBusy)
			return true
		case 4: // Tệp chính của lượt thứ ba: Gateway cắt sau cutAt byte.
			w.Header().Set("Content-Length", "262144")
			_, _ = w.Write(data[:cutAt])
			_ = http.NewResponseController(w).Flush()
			panic(http.ErrAbortHandler)
		}
		return false
	}
	d := loadPackage(t, g, data)
	start := g.clock.Now()
	a := &loadAgent{index: 7, cfg: g.cfg}
	row := a.download(t.Context(), g.clock, start, d)
	require.NoError(t, row.err)
	require.Equal(t, 7, row.agent)
	require.Equal(t, 4, row.attempts)
	require.Equal(t, 2, row.busy)
	require.Equal(t, 34*time.Second, row.busyWait)
	require.Equal(t, 1, row.broken)
	require.Equal(t, int64(len(data)+len("ghi chú")), row.bytes, "phần đã nhận không tải lại")
	// Random của Gateway giả là 0,5: chờ nửa Spread, và jitter bằng 0.
	require.Equal(t, start.Add(3*time.Minute+30*time.Second), row.started)
	require.Equal(t, []time.Duration{3*time.Minute + 30*time.Second, 17 * time.Second, 17 * time.Second, 5 * time.Second}, g.clock.waited)
	require.Equal(t, row.started.Add(39*time.Second), row.finished)
}

// TestLoadDownloadReportsAWrongPackage: nội dung không khớp manifest thì Agent báo lỗi, không tính là tải xong.
func TestLoadDownloadReportsAWrongPackage(t *testing.T) {
	g := newPackageGateway(t)
	data := bytes.Repeat([]byte("x"), 1000)
	d := loadPackage(t, g, data)
	g.intercept = func(w http.ResponseWriter, _ *http.Request, n int) bool {
		if n == 0 {
			return false // package.manifest thật.
		}
		_, _ = w.Write(bytes.Repeat([]byte("y"), 1000)) // Đúng cỡ, sai nội dung.
		return true
	}
	row := (&loadAgent{cfg: g.cfg}).download(t.Context(), g.clock, g.clock.Now(), d)
	require.ErrorIs(t, row.err, ErrPackageInvalid)
	require.True(t, row.finished.IsZero())
}

// TestLoadDownloadStopsWithTheRun: hết giờ của bài mà Gateway vẫn bận thì vòng tải dừng và nói lý do.
func TestLoadDownloadStopsWithTheRun(t *testing.T) {
	g := newPackageGateway(t)
	d := loadPackage(t, g, []byte("gói"))
	ctx, cancel := context.WithCancel(t.Context())
	g.intercept = func(w http.ResponseWriter, _ *http.Request, _ int) bool {
		cancel()
		w.Header().Set("Retry-After", "10")
		w.WriteHeader(packagecontract.StatusBusy)
		return true
	}
	row := (&loadAgent{cfg: g.cfg}).download(ctx, g.clock, g.clock.Now(), d)
	require.Error(t, row.err)
	require.True(t, row.finished.IsZero())
	require.Equal(t, 1, row.attempts)
}
