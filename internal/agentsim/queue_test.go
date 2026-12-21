package agentsim_test

import (
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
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

// openQueue mở tệp trạng thái mới trong thư mục tạm của test với trần hàng
// đợi limit byte. Trả State; test tự đóng khi xong.
func openQueue(t *testing.T, limit int64) *agentsim.State {
	t.Helper()
	st, err := agentsim.OpenState(context.Background(), filepath.Join(t.TempDir(), "agent.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.SetQueueLimit(limit); err != nil {
		t.Fatal(err)
	}
	return st
}

// records trả n bản ghi giả dài 100 byte. Mỗi bản chiếm 102 byte payload:
// tag 1 byte, độ dài varint 1 byte (100 < 128) và 100 byte nội dung.
func records(n int) [][]byte {
	out := make([][]byte, n)
	for i := range out {
		out[i] = bytes.Repeat([]byte{byte(i + 1)}, 100)
	}
	return out
}

// recordBytes: payload một bản ghi của records chiếm, tính tay theo cách
// protobuf mã hoá trường bytes (tag + độ dài varint + nội dung).
const recordBytes = 102

// Hàng đợi đầy (06.1 "Hàng đợi simulator", Q21): trần đủ 10 bản ghi; 2 cảnh
// báo tại máy và telemetry 1–8 lấp đầy. Xếp thêm 3 telemetry thì bỏ đúng 1–3,
// cũ nhất, ghi khoảng 1–3 cùng lần đó và cấp số 9–11; cảnh báo còn nguyên.
// Lần bỏ sau nối dài khoảng thành 1–5. Khoảng giữ qua khi mở lại tệp.
func TestFullQueueDropsOldestTelemetryFirst(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "agent.db")
	st, err := agentsim.OpenState(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetQueueLimit(10 * recordBytes); err != nil {
		t.Fatal(err)
	}
	alert, telemetry := uplinkv1.Stream_STREAM_ALERT, uplinkv1.Stream_STREAM_TELEMETRY
	mustEnqueue(t, st, alert, records(2))
	mustEnqueue(t, st, telemetry, records(8))

	first, last, err := st.Enqueue(ctx, telemetry, records(3))
	if err != nil {
		t.Fatalf("hàng đợi đầy phải bỏ telemetry cũ thay vì từ chối: %v", err)
	}
	if first != 9 || last != 11 {
		t.Errorf("cấp số %d–%d, mong đợi 9–11", first, last)
	}
	requireProgress(t, st, telemetry, agentsim.StreamProgress{LastSeq: 11, GapFirst: 1, GapLast: 3})
	requireQueued(t, st, telemetry, 8)
	requireQueued(t, st, alert, 2)

	mustEnqueue(t, st, telemetry, records(2))
	requireProgress(t, st, telemetry, agentsim.StreamProgress{LastSeq: 13, GapFirst: 1, GapLast: 5})
	usage, err := st.QueueUsage(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if usage.PayloadBytes != 10*recordBytes || usage.LimitBytes != 10*recordBytes {
		t.Errorf("dùng %d/%d byte, mong đợi đầy %d", usage.PayloadBytes, usage.LimitBytes, 10*recordBytes)
	}

	// Khoảng ghi bền: mở lại tệp như sau khi tiến trình bị giết.
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := agentsim.OpenState(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = reopened.Close() })
	requireProgress(t, reopened, telemetry, agentsim.StreamProgress{LastSeq: 13, GapFirst: 1, GapLast: 5})
}

// Chỉ còn dữ liệu ưu tiên (06.1 "Hàng đợi simulator"): cảnh báo tại máy và
// lịch sử bảo vệ không bao giờ bị bỏ. Hàng đợi đầy cảnh báo thì telemetry hay
// cảnh báo mới đều bị từ chối trước khi cấp số, bộ đếm queue_full của luồng
// tăng đúng số bản ghi. Không đủ telemetry để bỏ thì cũng từ chối và không bỏ
// gì: telemetry đã xếp hàng giữ nguyên, không có khoảng.
func TestFullQueueRejectsWhenOnlyPriorityRecordsRemain(t *testing.T) {
	alert, scan, telemetry := uplinkv1.Stream_STREAM_ALERT, uplinkv1.Stream_STREAM_SCAN, uplinkv1.Stream_STREAM_TELEMETRY
	st := openQueue(t, 10*recordBytes)
	mustEnqueue(t, st, alert, records(6))
	mustEnqueue(t, st, scan, records(2))
	mustEnqueue(t, st, telemetry, records(2))

	requireQueueFull(t, st, alert, 3)
	requireQueued(t, st, telemetry, 2)
	requireProgress(t, st, telemetry, agentsim.StreamProgress{LastSeq: 2})
	requireRejected(t, st, alert, 3)

	// Bỏ đủ telemetry thì nhận được.
	mustEnqueue(t, st, alert, records(2))
	requireQueued(t, st, telemetry, 0)
	requireProgress(t, st, telemetry, agentsim.StreamProgress{LastSeq: 2, GapFirst: 1, GapLast: 2})

	// Chỉ còn cảnh báo và lịch sử bảo vệ.
	requireQueueFull(t, st, telemetry, 1)
	requireQueueFull(t, st, scan, 1)
	requireRejected(t, st, telemetry, 1)
	requireRejected(t, st, scan, 1)
	requireQueued(t, st, alert, 8)
	requireQueued(t, st, scan, 2)
	requireProgress(t, st, telemetry, agentsim.StreamProgress{LastSeq: 2, GapFirst: 1, GapLast: 2})

	// Một lần xếp lớn hơn cả trần thì không bao giờ vừa.
	empty := openQueue(t, 10*recordBytes)
	requireQueueFull(t, empty, telemetry, 11)
}

// Mức dùng hàng đợi (06.1 "Hàng đợi simulator"): cảnh báo từ 80% và nghiêm
// trọng từ 95% trần. Trần 10 000 byte; một bản ghi dài n byte (128 ≤ n <
// 16 384) chiếm n + 3 byte payload. Dung lượng tệp SQLite đo riêng và không
// nhỏ hơn payload đã lưu.
func TestQueueUsageLevels(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		payload int64 // Byte payload mong muốn sau khi xếp một bản ghi.
		want    agentsim.QueueLevel
	}{
		{payload: 7999, want: agentsim.QueueLevelNormal},
		{payload: 8000, want: agentsim.QueueLevelWarning},
		{payload: 9499, want: agentsim.QueueLevelWarning},
		{payload: 9500, want: agentsim.QueueLevelCritical},
		{payload: 10000, want: agentsim.QueueLevelCritical},
	}
	for _, c := range cases {
		st := openQueue(t, 10000)
		mustEnqueue(t, st, uplinkv1.Stream_STREAM_TELEMETRY, [][]byte{make([]byte, c.payload-3)})
		usage, err := st.QueueUsage(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if usage.PayloadBytes != c.payload || usage.Level != c.want {
			t.Errorf("payload %d: đo %d byte mức %v, mong đợi mức %v", c.payload, usage.PayloadBytes, usage.Level, c.want)
		}
		if usage.FileBytes < usage.PayloadBytes {
			t.Errorf("tệp SQLite %d byte nhỏ hơn payload %d byte đã lưu", usage.FileBytes, usage.PayloadBytes)
		}
	}
}

// Bản ghi đơn quá 256 KiB (spec user story 7, kế hoạch Q47, ticket 04): chỉ
// bản ghi đó bị từ chối trước khi cấp số. Các bản hợp lệ cùng lần gọi vẫn
// được xếp hàng với số liền mạch tiếp sau số đã cấp; lỗi báo vị trí mọi bản
// bị loại và bộ đếm too_large của luồng tăng đúng số bản bị loại.
func TestEnqueueRejectsOnlyOversizedRecords(t *testing.T) {
	ctx := context.Background()
	st := openQueue(t, 64<<20) // Trần mặc định của simulator, đủ chỗ cho mọi bản ghi.
	telemetry := uplinkv1.Stream_STREAM_TELEMETRY
	mustEnqueue(t, st, telemetry, records(1)) // Số 1.
	// Nội dung đúng bằng trần thì cả lô một phần tử (thêm tag và độ dài) vượt trần.
	tooBig := make([]byte, uplinkcontract.MaxBatchPayloadBytes)
	valid := records(2)

	first, last, err := st.Enqueue(ctx, telemetry, [][]byte{valid[0], tooBig, valid[1], tooBig})
	var tooLarge *agentsim.RecordTooLargeError
	if !errors.As(err, &tooLarge) {
		t.Fatalf("Enqueue trả %v, mong đợi *RecordTooLargeError", err)
	}
	if tooLarge.Stream != telemetry || !slices.Equal(tooLarge.Indexes, []int{1, 3}) {
		t.Errorf("lỗi báo luồng %s, vị trí %v; mong đợi %s, [1 3]", tooLarge.Stream, tooLarge.Indexes, telemetry)
	}
	if first != 2 || last != 3 {
		t.Errorf("cấp số %d–%d cho hai bản hợp lệ, mong đợi 2–3", first, last)
	}
	requireProgress(t, st, telemetry, agentsim.StreamProgress{LastSeq: 3})
	requireQueued(t, st, telemetry, 3)
	rejected, err := st.RejectedRecords(ctx, telemetry, agentsim.RejectTooLarge)
	if err != nil {
		t.Fatal(err)
	}
	if rejected != 2 {
		t.Errorf("bộ đếm too_large = %d, mong đợi 2", rejected)
	}
}

// Trần hàng đợi phải dương: 0 hay âm không có nghĩa "không giới hạn".
func TestSetQueueLimitRejectsNonPositive(t *testing.T) {
	st := openQueue(t, 1)
	for _, limit := range []int64{0, -1} {
		if err := st.SetQueueLimit(limit); err == nil {
			t.Errorf("trần %d được nhận", limit)
		}
	}
}

// mustEnqueue xếp items vào luồng stream, dừng test khi lỗi.
func mustEnqueue(t *testing.T, st *agentsim.State, stream uplinkv1.Stream, items [][]byte) {
	t.Helper()
	if _, _, err := st.Enqueue(context.Background(), stream, items); err != nil {
		t.Fatalf("xếp %d bản ghi vào %s: %v", len(items), stream, err)
	}
}

// requireQueueFull xếp n bản ghi vào stream và kiểm Enqueue từ chối bằng
// *QueueFullError cho đúng luồng và số bản ghi.
func requireQueueFull(t *testing.T, st *agentsim.State, stream uplinkv1.Stream, n int) {
	t.Helper()
	_, _, err := st.Enqueue(context.Background(), stream, records(n))
	var full *agentsim.QueueFullError
	if !errors.As(err, &full) {
		t.Fatalf("xếp %d bản ghi %s vào hàng đợi đầy trả %v, mong đợi *QueueFullError", n, stream, err)
	}
	if full.Stream != stream || full.Rejected != n {
		t.Errorf("lỗi báo luồng %s, %d bản ghi; mong đợi %s, %d", full.Stream, full.Rejected, stream, n)
	}
}

// requireProgress kiểm tiến độ của stream.
func requireProgress(t *testing.T, st *agentsim.State, stream uplinkv1.Stream, want agentsim.StreamProgress) {
	t.Helper()
	got, err := st.Progress(context.Background(), stream)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("tiến độ %s = %+v, mong đợi %+v", stream, got, want)
	}
}

// requireQueued kiểm số bản ghi đang chờ gửi của stream.
func requireQueued(t *testing.T, st *agentsim.State, stream uplinkv1.Stream, want int64) {
	t.Helper()
	got, err := st.QueuedRecords(context.Background(), stream)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("%s còn %d bản ghi chờ gửi, mong đợi %d", stream, got, want)
	}
}

// requireRejected kiểm bộ đếm queue_full của stream.
func requireRejected(t *testing.T, st *agentsim.State, stream uplinkv1.Stream, want int64) {
	t.Helper()
	got, err := st.RejectedRecords(context.Background(), stream, agentsim.RejectQueueFull)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("bộ đếm queue_full của %s = %d, mong đợi %d", stream, got, want)
	}
}
