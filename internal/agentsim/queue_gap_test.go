package agentsim

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Ack và HelloResult cắt phần khoảng đã bỏ mà server đã có (06.1 "Khai báo
// khoảng đã bỏ": trừ phần server đã xác nhận). Mốc server 3 trong khoảng
// 1–5 (server đã nhận 1–3 trước khi Agent bỏ, Ack bị mất) để lại 4–5; mốc 5
// (server đã ghi GapNotice) xoá cả khoảng. GapNotice dựng từ khoảng còn lại
// mang dropped_records = last − first + 1 và lý do QUEUE_FULL.
func TestAckTrimsDroppedRange(t *testing.T) {
	ctx := context.Background()
	st, err := OpenState(ctx, filepath.Join(t.TempDir(), "agent.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	telemetry := uplinkv1.Stream_STREAM_TELEMETRY
	item := bytes.Repeat([]byte{7}, 100) // 102 byte payload mỗi bản ghi.
	if err := st.SetQueueLimit(5 * 102); err != nil {
		t.Fatal(err)
	}
	for range 10 {
		if _, _, err := st.Enqueue(ctx, telemetry, [][]byte{item}); err != nil {
			t.Fatal(err)
		}
	}
	gap, err := st.pendingGap(ctx, telemetry)
	if err != nil {
		t.Fatal(err)
	}
	if gap.GetFirstSeq() != 1 || gap.GetLastSeq() != 5 || gap.GetDroppedRecords() != 5 || gap.GetReason() != uplinkv1.GapReason_GAP_REASON_QUEUE_FULL {
		t.Fatalf("khoảng sau khi bỏ = %v, mong đợi 1–5, 5 bản ghi, QUEUE_FULL", gap)
	}

	if err := st.ack(ctx, &uplinkv1.Cursor{Stream: telemetry, AckedSeq: 3}); err != nil {
		t.Fatal(err)
	}
	gap, err = st.pendingGap(ctx, telemetry)
	if err != nil {
		t.Fatal(err)
	}
	if gap.GetFirstSeq() != 4 || gap.GetLastSeq() != 5 || gap.GetDroppedRecords() != 2 {
		t.Errorf("khoảng sau mốc 3 = %v, mong đợi 4–5, 2 bản ghi", gap)
	}

	if err := st.ack(ctx, &uplinkv1.Cursor{Stream: telemetry, AckedSeq: 5}); err != nil {
		t.Fatal(err)
	}
	if gap, err = st.pendingGap(ctx, telemetry); err != nil || gap != nil {
		t.Errorf("sau mốc 5 còn khoảng %v (lỗi %v)", gap, err)
	}
	batch, err := st.pending(ctx, telemetry, 256, 1<<20)
	if err != nil || batch.first != 6 || len(batch.items) != 5 {
		t.Errorf("lô kế tiếp bắt đầu %d với %d bản ghi (lỗi %v), mong đợi 6–10", batch.first, len(batch.items), err)
	}
}

// Hàng đợi mới bỏ luôn khoảng đã bỏ của hàng đợi cũ: server đã tính nó vào
// khoảng loại 2 khi hàng đợi nghỉ.
func TestNewQueueDropsPendingGap(t *testing.T) {
	ctx := context.Background()
	st, err := OpenState(ctx, filepath.Join(t.TempDir(), "agent.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	telemetry := uplinkv1.Stream_STREAM_TELEMETRY
	if err := st.SetQueueLimit(102); err != nil {
		t.Fatal(err)
	}
	item := bytes.Repeat([]byte{7}, 100)
	for range 2 {
		if _, _, err := st.Enqueue(ctx, telemetry, [][]byte{item}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.NewQueue(ctx); err != nil {
		t.Fatal(err)
	}
	if gap, err := st.pendingGap(ctx, telemetry); err != nil || gap != nil {
		t.Errorf("hàng đợi mới còn khoảng %v (lỗi %v)", gap, err)
	}
	usage, err := st.QueueUsage(ctx)
	if err != nil || usage.PayloadBytes != 0 {
		t.Errorf("hàng đợi mới dùng %d byte (lỗi %v), mong đợi 0", usage.PayloadBytes, err)
	}
}
