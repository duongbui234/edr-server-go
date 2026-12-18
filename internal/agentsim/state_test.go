package agentsim_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// VerifyState nhận ra tệp trạng thái hỏng: tệp nguyên vẹn thì qua, ghi đè
// rác vào giữa tệp (như ổ đĩa hỏng một khối) thì báo lỗi. Test restart chỉ
// thấy tệp nguyên vẹn, nên không phát hiện được VerifyState luôn trả nil.
func TestVerifyStateDetectsCorruption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "agent.db")
	st, err := agentsim.OpenState(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	// Đủ bản ghi để tệp có nhiều trang; trang đầu là header, rác ghi vào các
	// trang dữ liệu phía sau.
	items := make([][]byte, 200)
	for i := range items {
		items[i] = make([]byte, 100)
	}
	if _, _, err := st.Enqueue(context.Background(), uplinkv1.Stream_STREAM_TELEMETRY, items); err != nil {
		t.Fatal(err)
	}
	// Close gộp nhật ký -wal vào tệp chính, nên rác ghi vào tệp chính có hiệu lực.
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if err := agentsim.VerifyState(context.Background(), path); err != nil {
		t.Fatalf("tệp nguyên vẹn: %v", err)
	}

	f, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	garbage := make([]byte, 4096)
	for i := range garbage {
		garbage[i] = 0xA5
	}
	// Ghi đè nửa sau của tệp, chừa trang header để SQLite vẫn mở được tệp
	// và phải tự phát hiện trang hỏng.
	if _, err := f.WriteAt(garbage, info.Size()/2); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if err := agentsim.VerifyState(context.Background(), path); err == nil {
		t.Fatal("tệp đã bị ghi đè rác: VerifyState trả nil, mong đợi lỗi")
	}
}

// RemoveState xoá cả tệp chính lẫn tệp -wal, -shm SQLite ghi cạnh nó, và
// không lỗi khi tệp không có (xoá lần hai).
func TestRemoveStateRemovesEveryFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "agent.db")
	st, err := agentsim.OpenState(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.QueueEpoch(context.Background()); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	// Đóng sạch thì SQLite tự xoá -wal và -shm; tiến trình bị giết thì để
	// lại cả hai. Tạo lại chúng để giả lập ca đó.
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := os.WriteFile(path+suffix, []byte("con lai sau khi bi giet"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := agentsim.RemoveState(path); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("còn %d tệp sau RemoveState: %v", len(entries), entries[0].Name())
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("tệp chính còn: %v", err)
	}
}
