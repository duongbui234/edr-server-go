package agentmanagement_test

import (
	"crypto/tls"
	"path/filepath"
	"testing"
	"time"

	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
)

// TestProvisionInternalCA kiểm khởi động với chứng chỉ cũ ở ranh giới 30 ngày.
// Đồng hồ giả giúp kiểm đúng tới giây mà không phải chờ.
func TestProvisionInternalCA(t *testing.T) {
	t.Parallel()
	const day = 24 * time.Hour
	issuedAt := time.Date(2026, 12, 19, 0, 0, 0, 0, time.UTC)
	caDir, outDir := t.TempDir(), t.TempDir()
	provision := func(now time.Time) {
		t.Helper()
		if err := agentmanagement.ProvisionInternalCA(caDir, outDir, now); err != nil {
			t.Fatal(err)
		}
	}
	readLeaf := func() tls.Certificate {
		t.Helper()
		dir := filepath.Join(outDir, "agent-gateway")
		pair, err := tls.LoadX509KeyPair(filepath.Join(dir, "tls.crt"), filepath.Join(dir, "tls.key"))
		if err != nil {
			t.Fatal(err)
		}
		return pair
	}
	provision(issuedAt)
	first := readLeaf().Leaf
	if want := issuedAt.Add(365 * day); !first.NotAfter.Equal(want) {
		t.Fatalf("hạn chứng chỉ = %v, mong %v", first.NotAfter, want)
	}
	provision(issuedAt.Add(335 * day))
	if leaf := readLeaf().Leaf; !leaf.Equal(first) {
		t.Fatal("chứng chỉ còn đúng 30 ngày đã bị thay")
	}
	provision(issuedAt.Add(335*day + time.Second))
	renewed := readLeaf().Leaf
	if renewed.Equal(first) {
		t.Fatal("chứng chỉ còn dưới 30 ngày chưa được thay")
	}
	provision(issuedAt.Add(800 * day))
	valid := readLeaf().Leaf
	if valid.Equal(renewed) {
		t.Fatal("chứng chỉ hết hạn chưa được thay")
	}
	// Dùng volume chứng chỉ của CA trước với một Internal CA khác để kiểm
	// việc cấp lại ngay cả khi chứng chỉ cũ còn đủ một năm.
	if err := agentmanagement.ProvisionInternalCA(t.TempDir(), outDir, issuedAt.Add(800*day)); err != nil {
		t.Fatal(err)
	}
	if leaf := readLeaf().Leaf; leaf.Equal(valid) {
		t.Fatal("chứng chỉ do CA khác ký chưa được thay")
	}
}

// TestProvisionInternalCARejectsAgentCA bảo vệ Agent CA đã có nếu bước
// cấp danh tính nội bộ bị mount nhầm volume.
func TestProvisionInternalCARejectsAgentCA(t *testing.T) {
	t.Parallel()
	caDir := t.TempDir()
	now := time.Now()
	if _, err := agentmanagement.InitCA(caDir, now); err != nil {
		t.Fatal(err)
	}
	if err := agentmanagement.ProvisionInternalCA(caDir, t.TempDir(), now); err == nil {
		t.Fatal("bước cấp danh tính nội bộ đã chấp nhận Agent CA")
	}
}
