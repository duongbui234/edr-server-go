package agentsim_test

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Tạo hàng đợi mới (06.1, khi Gateway báo QUEUE_EPOCH_RETIRED): bỏ mọi bản ghi
// chưa Ack của mọi luồng và báo số bản ghi đã bỏ, sinh epoch mới, và luồng
// đánh số lại từ 1. Hàng đợi rỗng thì bỏ 0 bản ghi nhưng vẫn đổi epoch.
func TestNewQueueDropsRecordsAndRestartsNumbering(t *testing.T) {
	ctx := context.Background()
	st, err := agentsim.OpenState(ctx, filepath.Join(t.TempDir(), "agent.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	old, err := st.QueueEpoch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.Enqueue(ctx, uplinkv1.Stream_STREAM_TELEMETRY, [][]byte{{1}, {2}, {3}}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.Enqueue(ctx, uplinkv1.Stream_STREAM_ALERT, [][]byte{{4}, {5}}); err != nil {
		t.Fatal(err)
	}

	dropped, err := st.NewQueue(ctx)
	if err != nil {
		t.Fatalf("tạo hàng đợi mới: %v", err)
	}
	if dropped != 5 {
		t.Errorf("bỏ %d bản ghi, mong đợi 5", dropped)
	}
	fresh, err := st.QueueEpoch(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(fresh) != 16 || bytes.Equal(fresh, old) {
		t.Errorf("epoch mới %x phải dài 16 byte và khác epoch cũ %x", fresh, old)
	}
	first, last, err := st.Enqueue(ctx, uplinkv1.Stream_STREAM_TELEMETRY, [][]byte{{6}})
	if err != nil {
		t.Fatal(err)
	}
	if first != 1 || last != 1 {
		t.Errorf("bản ghi đầu của hàng đợi mới mang số %d–%d, mong đợi 1", first, last)
	}

	again, err := st.NewQueue(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if again != 1 {
		t.Errorf("lần hai bỏ %d bản ghi, mong đợi 1", again)
	}
}
