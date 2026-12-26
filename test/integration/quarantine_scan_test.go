package integration

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/contract/agentcommandcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/platform/audit"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// Danh sách tệp cách ly dựng từ agent.scan (LLD 9.4 mục 5), với Redpanda và PostgreSQL thật.

// fileReportLab là lab tệp cách ly có consumer agent.scan đang chạy trên broker riêng.
type fileReportLab struct {
	*quarantineLab
	bus      *resultBus
	registry *prometheus.Registry // Số đo của consumer.
	marker   string               // Bản cài chỉ dùng để biết consumer đã đọc tới đâu.
	sent     uint32               // Số lần đã dùng marker.
}

// startFileReportLab dựng lab với consumer ghi vào db; nil là pool dùng chung của các bài thử.
func startFileReportLab(t *testing.T, db *breakablePool) *fileReportLab {
	t.Helper()
	l := &fileReportLab{quarantineLab: startQuarantineLab(t), bus: startResultBus(t), registry: prometheus.NewRegistry()}
	createTopic(t, l.bus.broker, rawcontract.ScanTopic)
	markers, _ := l.scanAgents(t, 1)
	l.marker = markers[0]
	pool := sharedDB
	if db != nil {
		pool = db.DB
	}
	runScanConsumer(t, pool, l.bus.broker, l.registry, slog.New(slog.DiscardHandler))
	return l
}

// runScanConsumer chạy consumer agent.scan với đủ số đo và kiểm toán trên pool, đọc từ broker, tới khi bài thử xong. log nhận log
// của cả consumer và bộ ghi kiểm toán.
func runScanConsumer(t *testing.T, pool *sql.DB, broker string, registry *prometheus.Registry, log *slog.Logger) {
	t.Helper()
	commands, err := agentmanagement.NewCommandMetrics(registry)
	require.NoError(t, err)
	quarantine, err := agentmanagement.NewQuarantineMetrics(registry)
	require.NoError(t, err)
	uninstalls, err := agentmanagement.NewUninstallMetrics(registry)
	require.NoError(t, err)
	consumer, err := agentmanagement.NewLastScanConsumer(pool, agentmanagement.CommandConsumerOptions{
		Brokers: []string{broker}, Topic: rawcontract.ScanTopic, Group: agentcommandcontract.ScanGroup,
		LeaveTimeout: 5 * time.Second, Now: time.Now, Log: log, Metrics: commands, Quarantine: quarantine,
		Audit: audit.New(mtls.AgentManagement, log, registry), Uninstalls: uninstalls,
	})
	require.NoError(t, err)
	runUntilStopped(t, consumer.Run)
}

// scanBatchRecord dựng một bản tin agent.scan như Gateway ghi. version là payload_version: 1 cho sự kiện, 2 cho bản kê.
func scanBatchRecord(t *testing.T, agentID string, at time.Time, first int64, version uint32, items ...*scanv1.ScanItemV1) *kgo.Record {
	t.Helper()
	payload, err := proto.Marshal(&scanv1.ScanBatchV1{Events: items})
	require.NoError(t, err)
	value, err := proto.Marshal(&rawv1.RawUplinkBatch{
		AgentId: agentID, GroupId: uuid.NewString(), FirstReceivedTimeUnixMs: at.UnixMilli(), QueueEpoch: newQueueEpoch(),
		Batch: &uplink.UplinkBatch{Stream: uplink.Stream_STREAM_SCAN, FirstSeq: first, Count: uint32(len(items)), PayloadVersion: version, Payload: payload}, // #nosec G115 -- vài phần tử
	})
	require.NoError(t, err)
	return &kgo.Record{Topic: rawcontract.ScanTopic, Key: []byte(agentID), Value: value}
}

// events gửi một lô phiên bản 1.
func (l *fileReportLab) events(t *testing.T, agentID string, at time.Time, first int64, items ...*scanv1.ScanItemV1) {
	t.Helper()
	require.NoError(t, l.bus.kafka.ProduceSync(t.Context(), scanBatchRecord(t, agentID, at, first, 1, items...)).FirstErr())
}

// inventory gửi một lô phiên bản 2.
func (l *fileReportLab) inventory(t *testing.T, agentID string, at time.Time, first int64, parts ...*scanv1.QuarantineInventoryV1) {
	t.Helper()
	items := make([]*scanv1.ScanItemV1, 0, len(parts))
	for _, part := range parts {
		items = append(items, inventoryItem(at, part))
	}
	require.NoError(t, l.bus.kafka.ProduceSync(t.Context(), scanBatchRecord(t, agentID, at, first, 2, items...)).FirstErr())
}

// drain chờ consumer áp xong mọi lô đã gửi: gửi thêm một báo cáo quét của marker rồi chờ nó hiện ra. Topic có một
// partition nên các lô được áp theo đúng thứ tự gửi. Đọc được tới đây cũng nghĩa là không lô nào giữ hàng.
func (l *fileReportLab) drain(t *testing.T) {
	t.Helper()
	l.sent++
	l.events(t, l.marker, time.Now(), int64(l.sent), scanItem(time.Now(), &scanv1.ScanReport{ScanId: "moc", NumFiles: l.sent}))
	require.Eventually(t, func() bool { return l.lastScan(t, l.marker).GetNumFiles() == uint64(l.sent) }, 3*time.Minute, 20*time.Millisecond, "consumer không đọc tới bản tin mốc")
}

// items trả danh sách tệp đang cách ly mà trang Máy hiện, đi qua mọi trang.
func (l *quarantineLab) items(t *testing.T, agentID string) []*am.QuarantineItem {
	t.Helper()
	var out []*am.QuarantineItem
	req := &am.ListQuarantineItemsRequest{Actor: commandActor("read_only"), AgentId: agentID, Limit: 7} // Nhỏ để đi qua nhiều trang.
	for {
		page := l.page(t, req)
		out = append(out, page.GetItems()...)
		if page.GetNextCursor() == "" {
			return out
		}
		req.Cursor = page.GetNextCursor()
	}
}

// page đọc một trang tệp cách ly.
func (l *quarantineLab) page(t *testing.T, req *am.ListQuarantineItemsRequest) *am.ListQuarantineItemsResponse {
	t.Helper()
	page, err := l.files.ListQuarantineItems(t.Context(), req)
	require.NoError(t, err)
	return page
}

// itemIDs trả mã các tệp đang cách ly, đã sắp xếp.
func (l *quarantineLab) itemIDs(t *testing.T, agentID string) []string {
	t.Helper()
	ids := []string{}
	for _, item := range l.items(t, agentID) {
		ids = append(ids, item.GetItemId())
	}
	slices.Sort(ids)
	return ids
}

// standing trả giờ bản kê đủ gần nhất và dấu danh sách chưa đủ.
func (l *quarantineLab) standing(t *testing.T, agentID string) (inventoryAt time.Time, incomplete bool) {
	t.Helper()
	page := l.page(t, &am.ListQuarantineItemsRequest{Actor: commandActor("read_only"), AgentId: agentID, Limit: 1})
	if page.GetInventoryAt() != nil {
		inventoryAt = page.GetInventoryAt().AsTime()
	}
	return inventoryAt, page.GetIncomplete()
}

const (
	isolate = scanv1.QuarantineEvent_ACTION_ISOLATE
	restore = scanv1.QuarantineEvent_ACTION_RESTORE
	erase   = scanv1.QuarantineEvent_ACTION_DELETE
)

// fileEvent dựng sự kiện thành công action cho mục id, đủ mọi trường như Agent Đợt 3.
func fileEvent(at time.Time, id string, action scanv1.QuarantineEvent_Action) *scanv1.ScanItemV1 {
	size := int64(len(id))
	return &scanv1.ScanItemV1{EventTimeUnixMs: at.UnixMilli(), Body: &scanv1.ScanItemV1_QuarantineEvent{QuarantineEvent: &scanv1.QuarantineEvent{
		ItemId: id, FileName: id + ".dll", Action: action, Outcome: scanv1.QuarantineEvent_OUTCOME_SUCCESS, OperationId: uuid.NewString(),
		Path: `C:\KeToan\` + id + ".dll", Sha256: hex.EncodeToString(contentHash(id)), DetectionType: "LabTrojan", Size: &size,
	}}}
}

// edited sửa sự kiện cách ly bên trong item.
func edited(item *scanv1.ScanItemV1, edit func(*scanv1.QuarantineEvent)) *scanv1.ScanItemV1 {
	edit(item.GetQuarantineEvent())
	return item
}

// inventoryItem bọc một phần bản kê thành bản ghi SCAN chụp lúc at.
func inventoryItem(at time.Time, part *scanv1.QuarantineInventoryV1) *scanv1.ScanItemV1 {
	return &scanv1.ScanItemV1{EventTimeUnixMs: at.UnixMilli(), Body: &scanv1.ScanItemV1_QuarantineInventory{QuarantineInventory: part}}
}

// listed dựng một mục bản kê, cùng nội dung với sự kiện cách ly fileEvent của mục đó.
func listed(at time.Time, id string) *scanv1.QuarantineItemV1 {
	event := fileEvent(at, id, isolate).GetQuarantineEvent()
	return &scanv1.QuarantineItemV1{ItemId: id, FileName: event.GetFileName(), Path: event.GetPath(), Sha256: event.GetSha256(),
		DetectionType: event.GetDetectionType(), Size: event.Size, QuarantinedAtUnixMs: at.UnixMilli()}
}

// splitInventory chia các mục đã xếp theo mã thành các phần tối đa size mục, đúng như Agent (LLD 9.4 mục 7 bước 2). Trống thì
// vẫn có một phần, khoảng là toàn bộ.
func splitInventory(items []*scanv1.QuarantineItemV1, size int) []*scanv1.QuarantineInventoryV1 {
	id, chunks := uuid.NewString(), slices.Collect(slices.Chunk(items, size))
	if len(chunks) == 0 {
		chunks = [][]*scanv1.QuarantineItemV1{nil}
	}
	parts := make([]*scanv1.QuarantineInventoryV1, 0, len(chunks))
	after := ""
	for i, chunk := range chunks {
		part := &scanv1.QuarantineInventoryV1{InventoryId: id, Part: uint32(i + 1), PartCount: uint32(len(chunks)), AfterItemId: after, Items: chunk} // #nosec G115 -- vài chục phần
		if i < len(chunks)-1 {
			part.ThroughItemId = chunk[len(chunk)-1].GetItemId()
		}
		after = part.GetThroughItemId()
		parts = append(parts, part)
	}
	return parts
}

// skippedBy trả số mục cách ly đã bị đếm vì reason.
func (l *fileReportLab) skippedBy(t *testing.T, reason string) int {
	t.Helper()
	return commandMetric(t, l.registry, "edr_agent_quarantine_skipped_total", reason)
}

// TestQuarantineListFromReports chạy các kịch bản của danh sách tệp cách ly trên một consumer.
func TestQuarantineListFromReports(t *testing.T) {
	t.Parallel()
	l := startFileReportLab(t, nil)
	now := time.Now().UTC().Truncate(time.Millisecond)
	agent := func(t *testing.T) string {
		t.Helper()
		ids, _ := l.restoreAgents(t, 1)
		return ids[0]
	}

	t.Run("sự kiện dựng danh sách", func(t *testing.T) {
		id := agent(t)
		before, incomplete := l.standing(t, id)
		require.Zero(t, before, "chưa có bản kê: danh sách có thể thiếu tệp từ trước")
		require.False(t, incomplete)
		at := now.Add(-3 * time.Hour)
		// Cả lô: một báo cáo quét, hai tệp vào, một tệp ra, một lần khôi phục thất bại.
		l.events(t, id, at, 10,
			fileEvent(at.Add(-time.Minute), "a", isolate),
			scanItem(at, &scanv1.ScanReport{ScanId: "S1", NumFiles: 77}),
			fileEvent(at.Add(-30*time.Second), "b", isolate),
			fileEvent(at, "b", restore),
			edited(fileEvent(at, "a", restore), func(e *scanv1.QuarantineEvent) { e.Outcome = scanv1.QuarantineEvent_OUTCOME_FAILURE }),
			// Agent bản cũ: thiếu đường dẫn, mã băm, lý do, cỡ tệp.
			&scanv1.ScanItemV1{EventTimeUnixMs: at.Add(-time.Hour).UnixMilli(), Body: &scanv1.ScanItemV1_QuarantineEvent{QuarantineEvent: &scanv1.QuarantineEvent{
				ItemId: "cu", FileName: "<img src=x>.exe", Action: isolate, Outcome: scanv1.QuarantineEvent_OUTCOME_SUCCESS}}})
		l.drain(t)
		require.EqualValues(t, 77, l.lastScan(t, id).GetNumFiles(), "lần quét gần nhất đi cùng lô")
		items := l.items(t, id)
		require.Len(t, items, 2)
		require.Equal(t, []string{"a", "a.dll", `C:\KeToan\a.dll`, hex.EncodeToString(contentHash("a")), "LabTrojan", "", ""}, []string{
			items[0].GetItemId(), items[0].GetFileName(), items[0].GetPath(), hex.EncodeToString(items[0].GetSha256()),
			items[0].GetDetectionType(), items[0].GetCommandId(), items[0].GetCommandState()})
		require.EqualValues(t, 1, items[0].GetSize())
		require.Equal(t, at.Add(-time.Minute), items[0].GetQuarantinedAt().AsTime())
		require.Equal(t, []string{"cu", "<img src=x>.exe", "", "", ""}, []string{
			items[1].GetItemId(), items[1].GetFileName(), items[1].GetPath(), string(items[1].GetSha256()), items[1].GetDetectionType()})
		require.Nil(t, items[1].Size, "không biết cỡ khác với 0 byte")

		// Phát lại cả lô, và một tin cũ hơn tới muộn: danh sách đứng yên.
		l.events(t, id, at, 12, fileEvent(at.Add(-30*time.Second), "b", isolate))
		l.events(t, id, at.Add(-time.Hour), 1, edited(fileEvent(at, "a", erase), func(*scanv1.QuarantineEvent) {}))
		l.drain(t)
		require.Equal(t, []string{"a", "cu"}, l.itemIDs(t, id))

		// Hỏi đúng một mục: tệp đã rời vẫn trả, có dấu; mục server chưa thấy thì rỗng chứ không phải lỗi.
		one := func(item string) []*am.QuarantineItem {
			return l.page(t, &am.ListQuarantineItemsRequest{Actor: commandActor("read_only"), AgentId: id, ItemId: item}).GetItems()
		}
		require.Len(t, one("b"), 1)
		require.True(t, one("b")[0].GetGone())
		require.False(t, one("a")[0].GetGone())
		require.Empty(t, one("chua-toi"))

		// Lệnh khôi phục gần nhất của mục đi kèm.
		first := l.restore(t, id, "a")
		finishCommand(t, first, "failed")
		l.clock.forward(time.Second)
		second := l.restore(t, id, "a")
		require.Equal(t, []string{second, "pending"}, []string{one("a")[0].GetCommandId(), one("a")[0].GetCommandState()})
		// Agent khôi phục xong: tệp rời danh sách nhưng hỏi đúng mã thì vẫn thấy lệnh.
		l.events(t, id, now, 30, edited(fileEvent(now, "a", restore), func(e *scanv1.QuarantineEvent) { e.Path, e.Sha256, e.DetectionType, e.Size = "", "", "", nil }))
		l.drain(t)
		require.Equal(t, []string{"cu"}, l.itemIDs(t, id))
		require.Equal(t, contentHash("a"), one("a")[0].GetSha256(), "tin khôi phục thiếu trường thì giữ giá trị đã biết")
	})

	t.Run("bản kê sửa phần bị mất", func(t *testing.T) {
		id := agent(t)
		at := now.Add(-2 * time.Hour)
		// "mat" là tệp mà sự kiện cách ly bị mất; "sot" đã được khôi phục mà sự kiện khôi phục bị mất.
		l.events(t, id, at, 1, fileEvent(at, "giu", isolate), fileEvent(at, "sot", isolate))
		l.inventory(t, id, at.Add(time.Minute), 3, splitInventory([]*scanv1.QuarantineItemV1{listed(at, "giu"), listed(at, "mat")}, 10)...)
		l.drain(t)
		require.Equal(t, []string{"giu", "mat"}, l.itemIDs(t, id))
		inventoryAt, incomplete := l.standing(t, id)
		require.Equal(t, at.Add(time.Minute), inventoryAt)
		require.False(t, incomplete)

		// Sự kiện sau lúc chụp, dù tới trước hay sau bản kê, không bị bản kê ghi đè.
		later := at.Add(10 * time.Minute)
		l.events(t, id, later, 6, fileEvent(later, "moi", isolate), fileEvent(later, "giu", restore))
		l.inventory(t, id, later, 5, splitInventory([]*scanv1.QuarantineItemV1{listed(at, "giu"), listed(at, "mat")}, 10)...)
		l.drain(t)
		require.Equal(t, []string{"mat", "moi"}, l.itemIDs(t, id))

		// Khu cách ly trống: một phần, không mục nào.
		l.inventory(t, id, later.Add(time.Minute), 8, splitInventory(nil, 10)...)
		l.drain(t)
		require.Empty(t, l.itemIDs(t, id))
	})

	t.Run("mất một phần chỉ ảnh hưởng khoảng của nó", func(t *testing.T) {
		id := agent(t)
		at := now.Add(-2 * time.Hour)
		l.events(t, id, at, 1, fileEvent(at, "a1", isolate), fileEvent(at, "b1", isolate), fileEvent(at, "c1", isolate))
		// Thật ra cả ba đã rời, thay bằng a2, b2, c2.
		parts := splitInventory([]*scanv1.QuarantineItemV1{listed(at, "a2"), listed(at, "b2"), listed(at, "c2")}, 1)
		l.inventory(t, id, at.Add(time.Minute), 10, parts[0])
		l.inventory(t, id, at.Add(time.Minute), 12, parts[2])
		l.drain(t)
		require.Equal(t, []string{"a2", "b1", "c2"}, l.itemIDs(t, id))
		inventoryAt, _ := l.standing(t, id)
		require.Zero(t, inventoryAt, "chưa đủ phần")
		l.inventory(t, id, at.Add(time.Minute), 11, parts[1])
		l.drain(t)
		require.Equal(t, []string{"a2", "b2", "c2"}, l.itemIDs(t, id))
		inventoryAt, _ = l.standing(t, id)
		require.Equal(t, at.Add(time.Minute), inventoryAt)

		// Bản kê hôm sau mới tới một nửa thì bản kê hôm trước phát lại: "gần nhất" vẫn thành bản mới khi đủ phần.
		next := at.Add(time.Hour)
		fresh := splitInventory([]*scanv1.QuarantineItemV1{listed(at, "a2"), listed(at, "z")}, 1)
		l.inventory(t, id, next, 20, fresh[0])
		l.inventory(t, id, at.Add(time.Minute), 10, parts...)
		l.drain(t)
		inventoryAt, _ = l.standing(t, id)
		require.Equal(t, at.Add(time.Minute), inventoryAt)
		l.inventory(t, id, next, 21, fresh[1])
		l.drain(t)
		inventoryAt, _ = l.standing(t, id)
		require.Equal(t, next, inventoryAt)
		require.Equal(t, []string{"a2", "z"}, l.itemIDs(t, id))
	})

	t.Run("dữ liệu sai không kéo theo phần đúng", func(t *testing.T) {
		id := agent(t)
		at := now.Add(-time.Hour)
		l.events(t, id, at, 1, fileEvent(at, "co-san", isolate))
		future := time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)
		l.events(t, id, at, 2,
			edited(fileEvent(at, "x", isolate), func(e *scanv1.QuarantineEvent) { e.ItemId = strings.Repeat("x", 200) }),
			edited(fileEvent(at, "nul", isolate), func(e *scanv1.QuarantineEvent) { e.FileName = "n\x00ul.dll" }),
			edited(fileEvent(at, "bam", isolate), func(e *scanv1.QuarantineEvent) { e.Sha256 = "không phải hex" }),
			fileEvent(future, "tuong-lai", isolate),
			edited(fileEvent(at, "am", isolate), func(e *scanv1.QuarantineEvent) { size := int64(-1); e.Size = &size }),
			scanItem(at, &scanv1.ScanReport{ScanId: "S9", NumFiles: 99}))
		l.drain(t)
		require.EqualValues(t, 99, l.lastScan(t, id).GetNumFiles())
		require.Equal(t, 1, l.skippedBy(t, "item_id"))
		_, incomplete := l.standing(t, id)
		require.True(t, incomplete)
		byID := map[string]*am.QuarantineItem{}
		for _, item := range l.items(t, id) {
			byID[item.GetItemId()] = item
		}
		require.Len(t, byID, 5)
		require.Equal(t, "nul.dll", byID["nul"].GetFileName())
		require.Empty(t, byID["bam"].GetSha256())
		require.Equal(t, at, byID["tuong-lai"].GetQuarantinedAt().AsTime())
		require.Nil(t, byID["am"].Size)

		// Bản kê có mục đang có nay thiếu tên và hai mã chỉ khác nhau ở ký tự điều khiển: bỏ ba mục, giữ dòng đang có.
		later := at.Add(time.Minute)
		bad := splitInventory([]*scanv1.QuarantineItemV1{listed(at, "am"), listed(at, "co-san"), listed(at, "g\x01"), listed(at, "g\x02")}, 10)
		bad[0].Items[1].FileName = "\x00"
		l.inventory(t, id, later, 20, bad...)
		l.drain(t)
		require.Equal(t, []string{"am", "co-san"}, l.itemIDs(t, id))
		require.Equal(t, 3, l.skippedBy(t, "item_id"))
		require.Equal(t, 1, l.skippedBy(t, "file_name"))
		inventoryAt, incomplete := l.standing(t, id)
		require.Equal(t, later, inventoryAt)
		require.True(t, incomplete, "bản kê đủ phần mà phải bỏ mục thì không xoá được dấu thiếu")

		// Khoảng ngược và mã lặp: bỏ cả phần, danh sách đứng yên.
		items := []*scanv1.QuarantineItemV1{listed(at, "p"), listed(at, "p")}
		reversed := &scanv1.QuarantineInventoryV1{InventoryId: uuid.NewString(), Part: 2, PartCount: 3, AfterItemId: "z", ThroughItemId: "a"}
		l.inventory(t, id, later.Add(time.Minute), 21, splitInventory(items, 10)[0], reversed)
		l.drain(t)
		require.Equal(t, []string{"am", "co-san"}, l.itemIDs(t, id))
		require.Equal(t, 2, l.skippedBy(t, "inventory"))

		// Hôm sau có bản kê đủ và sạch.
		l.inventory(t, id, later.Add(2*time.Minute), 23, splitInventory([]*scanv1.QuarantineItemV1{listed(at, "am")}, 10)...)
		l.drain(t)
		_, incomplete = l.standing(t, id)
		require.False(t, incomplete)
	})

	t.Run("dấu thiếu chỉ mất khi bản kê đủ và sạch", func(t *testing.T) {
		id := agent(t)
		at := now.Add(-time.Hour)
		flagged := func(want bool, why string) {
			t.Helper()
			l.drain(t)
			_, incomplete := l.standing(t, id)
			require.Equal(t, want, incomplete, why)
		}
		parts := splitInventory([]*scanv1.QuarantineItemV1{listed(at, "a"), listed(at, "b"), listed(at, "c")}, 1)
		broken := proto.CloneOf(parts[1])
		broken.AfterItemId = "zz"
		l.inventory(t, id, at, 1, parts[0], broken, parts[2])
		flagged(true, "bỏ cả một phần")

		next := at.Add(time.Minute)
		parts = splitInventory([]*scanv1.QuarantineItemV1{listed(at, "a"), listed(at, "b"), listed(at, "c")}, 1)
		dirty := proto.CloneOf(parts[0])
		dirty.Items[0].FileName = ""
		l.inventory(t, id, next, 10, dirty, parts[1])
		flagged(true, "bỏ một mục, còn thiếu phần cuối")
		l.inventory(t, id, next, 12, parts[2])
		flagged(true, "đủ phần nhưng đã bỏ mục")
		l.inventory(t, id, next, 11, parts[1])
		flagged(true, "phát lại phần đã có")

		clean := splitInventory([]*scanv1.QuarantineItemV1{listed(at, "a"), listed(at, "b")}, 1)
		l.inventory(t, id, next.Add(time.Minute), 20, clean[0])
		flagged(true, "bản kê sạch mới tới một nửa")
		l.inventory(t, id, next.Add(time.Minute), 21, clean[1])
		flagged(false, "bản kê đủ và sạch")
	})

	t.Run("đồng hồ PostgreSQL lùi 3 ngày", func(t *testing.T) {
		id := agent(t)
		l.events(t, id, now, 1, fileEvent(now, "a", isolate))
		l.inventory(t, id, now, 2, splitInventory([]*scanv1.QuarantineItemV1{listed(now, "a")}, 10)...)
		back := now.Add(-72 * time.Hour)
		l.events(t, id, back, 3, fileEvent(back, "a", restore))
		l.inventory(t, id, back, 4, splitInventory(nil, 10)...)
		l.drain(t)
		require.Equal(t, []string{"a"}, l.itemIDs(t, id), "tin có vị trí cũ hơn thì không đổi gì")
		inventoryAt, _ := l.standing(t, id)
		require.Equal(t, now, inventoryAt)
		ahead := now.Add(time.Second)
		l.inventory(t, id, ahead, 5, splitInventory(nil, 10)...)
		l.drain(t)
		require.Empty(t, l.itemIDs(t, id), "tự đúng khi giờ thật vượt mốc cũ")
	})

	t.Run("PostgreSQL từ chối cả lô", func(t *testing.T) {
		id := agent(t)
		name := "test_quarantine_" + id[:8]
		_, err := managementOwnerDB.ExecContext(t.Context(), fmt.Sprintf(
			`ALTER TABLE agent_quarantine_item ADD CONSTRAINT %s CHECK (agent_id <> '%s' OR item_id <> 'hong') NOT VALID`, name, uuid.MustParse(id)))
		require.NoError(t, err)
		t.Cleanup(func() {
			_, err := managementOwnerDB.Exec(`ALTER TABLE agent_quarantine_item DROP CONSTRAINT IF EXISTS ` + name)
			require.NoError(t, err)
		})
		l.events(t, id, now, 1, fileEvent(now, "tot", isolate), fileEvent(now, "hong", isolate), scanItem(now, &scanv1.ScanReport{ScanId: "S", NumFiles: 5}))
		l.events(t, uuid.NewString(), now, 1, fileEvent(now, "a", isolate)) // Bản cài database không biết: cũng là lỗi vĩnh viễn.
		l.drain(t)
		require.Empty(t, l.itemIDs(t, id), "cả lô quay lui")
		require.Nil(t, l.lastScan(t, id))
		_, incomplete := l.standing(t, id)
		require.True(t, incomplete, "dấu thiếu được đặt bằng câu riêng")
		require.Equal(t, 2, l.skippedBy(t, "rejected"))
	})
}

// TestQuarantineLimits: Agent hỏng hay bị chiếm quyền không làm đầy database, và trang nói danh sách chưa đủ tới khi có một bản
// kê đủ mà không phải bỏ mục nào (Đ9).
func TestQuarantineLimits(t *testing.T) {
	t.Parallel()
	l := startFileReportLab(t, nil)
	ids, _ := l.restoreAgents(t, 2)
	now := time.Now().UTC().Truncate(time.Millisecond)
	fill := func(agentID string, present bool, n int) {
		t.Helper()
		execOwner(t, `
			INSERT INTO agent_quarantine_item (agent_id, item_id, present, received_at, record_seq, file_name, quarantined_at)
			SELECT $1, 'cu-' || lpad(n::text, 5, '0'), $2, $3, 1, 'cu.dll', $3 FROM generate_series(1, $4) AS n`, agentID, present, now.Add(-time.Hour), n)
	}
	rows := func(agentID string) (present, total int) {
		t.Helper()
		require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
			SELECT count(*) FILTER (WHERE present), count(*) FROM agent_quarantine_item WHERE agent_id = $1`, agentID).Scan(&present, &total))
		return present, total
	}
	requireRows := func(agentID string, wantPresent, wantTotal int) {
		t.Helper()
		present, total := rows(agentID)
		require.Equal(t, []int{wantPresent, wantTotal}, []int{present, total})
	}

	// 10.000 tệp đang cách ly: tệp mới thứ hai bị bỏ, tệp đã có vẫn cập nhật, tin nói tệp lạ đã rời vẫn được nhớ.
	full := ids[0]
	fill(full, true, 9_999)
	l.events(t, full, now, 1, fileEvent(now, "moi-1", isolate), fileEvent(now, "moi-2", isolate),
		fileEvent(now, "cu-00001", isolate), fileEvent(now, "la", restore))
	l.drain(t)
	requireRows(full, 10_000, 10_001)
	require.Equal(t, 1, l.skippedBy(t, "limit"))
	_, incomplete := l.standing(t, full)
	require.True(t, incomplete)

	// Bản kê 10.001 mục: giữ đúng trần, đủ phần mà vẫn ghi là chưa đủ.
	many := make([]*scanv1.QuarantineItemV1, 0, 10_001)
	for i := range 10_001 {
		many = append(many, &scanv1.QuarantineItemV1{ItemId: fmt.Sprintf("n-%05d", i), FileName: "n.dll", QuarantinedAtUnixMs: now.UnixMilli()})
	}
	at := now.Add(time.Minute)
	send := func(items []*scanv1.QuarantineItemV1, seq int64) {
		t.Helper()
		for i, part := range splitInventory(items, 600) {
			l.inventory(t, full, at, seq+int64(i), part)
		}
		l.drain(t)
	}
	execOwner(t, `DELETE FROM agent_quarantine_item WHERE agent_id = $1 AND item_id >= 'cu-05001' AND item_id < 'cu-99999'`, full)
	send(many, 100)
	present, total := rows(full)
	require.Equal(t, 10_000, present)
	require.LessOrEqual(t, total, 20_000)
	inventoryAt, incomplete := l.standing(t, full)
	require.Equal(t, at, inventoryAt)
	require.True(t, incomplete)
	at = at.Add(time.Minute)
	send(many[:10_000], 200)
	_, incomplete = l.standing(t, full)
	require.False(t, incomplete, "bản kê sau không vượt trần thì hết nói thiếu")

	// Một lô chỉ được có 16 phần: bốn bản kê đầu bị bỏ và bị đếm, bản cuối vẫn đúng và xoá dấu thiếu.
	at = at.Add(time.Minute)
	skipped := l.skippedBy(t, "inventory")
	var flood []*scanv1.QuarantineInventoryV1
	for i := range 20 {
		flood = append(flood, splitInventory([]*scanv1.QuarantineItemV1{listed(now, fmt.Sprintf("don-%02d", i))}, 1)...)
	}
	l.inventory(t, full, at, 300, flood...)
	l.drain(t)
	require.Equal(t, 4, l.skippedBy(t, "inventory")-skipped)
	require.Equal(t, []string{"don-19"}, l.itemIDs(t, full))
	var early int
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT count(*) FROM agent_quarantine_item WHERE agent_id = $1 AND item_id = 'don-00'`, full).Scan(&early))
	require.Zero(t, early, "bản kê đầu lô không được áp")
	inventoryAt, incomplete = l.standing(t, full)
	require.Equal(t, at, inventoryAt)
	require.False(t, incomplete)

	// Agent cứ cách ly rồi khôi phục bằng mã mới: dừng ở 20.000 dòng, mục đã có vẫn cập nhật.
	churn := ids[1]
	fill(churn, false, 19_997)
	before := l.skippedBy(t, "limit")
	var cycle []*scanv1.ScanItemV1
	for i := range 6 {
		id := fmt.Sprintf("vong-%d", i)
		cycle = append(cycle, fileEvent(now, id, isolate), fileEvent(now, id, restore))
	}
	l.events(t, churn, now, 1, append(cycle, fileEvent(now, "cu-00007", isolate))...)
	l.drain(t)
	requireRows(churn, 1, 20_000)
	require.Equal(t, 6, l.skippedBy(t, "limit")-before, "ba mã thừa, mỗi mã một lần cách ly và một lần khôi phục")
	require.Equal(t, []string{"cu-00007"}, l.itemIDs(t, churn))
	_, incomplete = l.standing(t, churn)
	require.True(t, incomplete)
	l.inventory(t, churn, now.Add(time.Minute), 50, splitInventory([]*scanv1.QuarantineItemV1{listed(now, "cu-00007")}, 10)...)
	l.drain(t)
	_, incomplete = l.standing(t, churn)
	require.False(t, incomplete)
}

// simulated là một tin của Agent trong bài so với mô hình: sự kiện, hoặc một phần bản kê.
type simulated struct {
	seq  int64
	at   time.Time
	item *scanv1.ScanItemV1
}

// covers cho biết tin này nói gì về mục id: known = false là không nói gì, còn lại present là tệp có trong khu cách ly không.
func (m simulated) covers(id string) (present, known bool) {
	if event := m.item.GetQuarantineEvent(); event != nil {
		if event.GetItemId() != id || event.GetOutcome() != scanv1.QuarantineEvent_OUTCOME_SUCCESS {
			return false, false
		}
		return event.GetAction() == isolate, true
	}
	part := m.item.GetQuarantineInventory()
	if id <= part.GetAfterItemId() || part.GetThroughItemId() != "" && id > part.GetThroughItemId() {
		return false, false
	}
	return slices.ContainsFunc(part.GetItems(), func(item *scanv1.QuarantineItemV1) bool { return item.GetItemId() == id }), true
}

// simulateAgent sinh một đời khu cách ly ngẫu nhiên. Trả mọi tin theo thứ tự Agent xếp, và giờ cách ly của từng mục từng có.
func simulateAgent(rng *rand.Rand, begin time.Time) (messages []simulated, quarantined map[string]time.Time) {
	const alphabet = "AZaz09-_~ {!" // Có ký tự mà thứ tự theo ngôn ngữ khác thứ tự byte.
	quarantined = map[string]time.Time{}
	held := map[string]bool{}
	at, seq := begin, int64(0)
	add := func(item *scanv1.ScanItemV1) {
		seq++
		messages = append(messages, simulated{seq: seq, at: at, item: item})
	}
	pick := func() string {
		ids := make([]string, 0, len(held))
		for id := range held {
			ids = append(ids, id)
		}
		slices.Sort(ids) // Để cùng hạt giống ra cùng đời.
		return ids[rng.IntN(len(ids))]
	}
	for range 30 {
		at = at.Add(time.Duration(rng.IntN(3)) * time.Second) // Đôi khi cùng giờ: chỉ còn số bản ghi phân thứ tự.
		switch action := rng.IntN(10); {
		case action < 5 || len(held) == 0:
			id := ""
			for id == "" || !quarantined[id].IsZero() { // Mã không dùng lại (LLD 9.4 mục 7).
				id += string(alphabet[rng.IntN(len(alphabet))])
			}
			held[id], quarantined[id] = true, at
			add(fileEvent(at, id, isolate))
		case action < 7:
			id := pick()
			delete(held, id)
			add(fileEvent(at, id, []scanv1.QuarantineEvent_Action{restore, erase}[rng.IntN(2)]))
		case action < 8:
			add(edited(fileEvent(at, pick(), restore), func(e *scanv1.QuarantineEvent) { e.Outcome = scanv1.QuarantineEvent_OUTCOME_FAILURE }))
		default:
			items := make([]*scanv1.QuarantineItemV1, 0, len(held))
			for id := range held {
				items = append(items, listed(quarantined[id], id))
			}
			slices.SortFunc(items, func(a, b *scanv1.QuarantineItemV1) int { return cmp.Compare(a.GetItemId(), b.GetItemId()) })
			for _, part := range splitInventory(items, 1+rng.IntN(4)) {
				add(inventoryItem(at, part))
			}
		}
	}
	return messages, quarantined
}

// TestQuarantineListMatchesModel so danh sách với một mô hình viết riêng: với mỗi mục, tin có vị trí lớn nhất trong các tin đã
// tới mà có nói về mục đó quyết định tệp còn hay không. Hai kiểu đường truyền:
//
//   - xáo trộn: mọi sự kiện đều tới, theo thứ tự bất kỳ, một phần tư bị lặp, nhiều phần bản kê bị mất;
//   - mất tin: tới đúng thứ tự nhưng mất cả sự kiện lẫn phần bản kê, và tin cũ được phát lại lúc bất kỳ.
func TestQuarantineListMatchesModel(t *testing.T) {
	t.Parallel()
	const agents = 30 // Mỗi tin là một giao dịch PostgreSQL; hạt giống mỗi lần chạy một khác nên các lần chạy cộng dồn nhiều ca.
	l := startFileReportLab(t, nil)
	ids, _ := l.scanAgents(t, agents)
	seed := uint64(time.Now().UnixNano()) // #nosec G115 -- hạt giống
	t.Logf("hạt giống %d", seed)
	begin := time.Now().UTC().Truncate(time.Millisecond).Add(-24 * time.Hour)

	want := map[string][]string{} // Theo agent_id: mỗi tệp một dòng mô tả, đúng thứ tự trang.
	var records []*kgo.Record
	for n, agentID := range ids {
		rng := rand.New(rand.NewPCG(seed, uint64(n))) // #nosec G404,G115 -- dữ liệu thử lặp lại được theo hạt giống
		messages, quarantined := simulateAgent(rng, begin)
		shuffled := n%2 == 0
		var delivered []simulated // Theo thứ tự tới, có bản lặp.
		for _, message := range messages {
			event := message.item.GetQuarantineEvent() != nil
			if rng.IntN(4) > 0 || shuffled && event {
				delivered = append(delivered, message)
			}
			if !shuffled && len(delivered) > 0 && rng.IntN(4) == 0 {
				delivered = append(delivered, delivered[rng.IntN(len(delivered))])
			}
		}
		if shuffled {
			for _, message := range slices.Clone(delivered) {
				if rng.IntN(4) == 0 {
					delivered = append(delivered, message)
				}
			}
			rng.Shuffle(len(delivered), func(i, j int) { delivered[i], delivered[j] = delivered[j], delivered[i] })
		}
		for _, message := range delivered {
			records = append(records, scanBatchRecord(t, agentID, message.at, message.seq, 1, message.item))
		}

		type file struct {
			id string
			at time.Time
		}
		var kept []file
		for id, at := range quarantined {
			newest, present := int64(0), false
			for _, message := range delivered {
				if says, known := message.covers(id); known && message.seq > newest {
					newest, present = message.seq, says
				}
			}
			if present {
				kept = append(kept, file{id, at})
			}
		}
		slices.SortFunc(kept, func(a, b file) int { return cmp.Or(b.at.Compare(a.at), cmp.Compare(a.id, b.id)) })
		want[agentID] = []string{}
		for _, f := range kept {
			want[agentID] = append(want[agentID], fmt.Sprintf("%q %s.dll %x %s", f.id, f.id, contentHash(f.id), f.at.Format(time.RFC3339Nano)))
		}
	}
	require.NoError(t, l.bus.kafka.ProduceSync(t.Context(), records...).FirstErr())
	l.drain(t)
	total := 0
	for n, agentID := range ids {
		got := []string{}
		for _, item := range l.items(t, agentID) {
			got = append(got, fmt.Sprintf("%q %s %x %s", item.GetItemId(), item.GetFileName(), item.GetSha256(), item.GetQuarantinedAt().AsTime().Format(time.RFC3339Nano)))
		}
		require.Equal(t, want[agentID], got, "đời thứ %d, hạt giống %d", n, seed)
		total += len(got)
	}
	require.Greater(t, total, agents, "bài thử phải có gì để so")
	require.Zero(t, l.skippedBy(t, ""))
}

// breakablePool là pool PostgreSQL riêng của consumer, ngắt được mà không đụng các bài thử khác.
type breakablePool struct {
	*sql.DB
	down atomic.Bool // true: mọi kết nối mới đều hỏng.
}

// openBreakablePool mở pool role runtime không giữ kết nối rảnh, nên ngắt là mọi giao dịch sau đó hỏng.
func openBreakablePool(t *testing.T) *breakablePool {
	t.Helper()
	pool := &breakablePool{}
	config, err := pgx.ParseConfig(managementRuntimeURL)
	require.NoError(t, err)
	config.DialFunc = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if pool.down.Load() {
			return nil, errors.New("PostgreSQL đang dừng")
		}
		var dialer net.Dialer
		return dialer.DialContext(ctx, network, addr)
	}
	pool.DB = stdlib.OpenDB(*config)
	pool.SetMaxIdleConns(0)
	t.Cleanup(func() { _ = pool.Close() })
	return pool
}

// TestQuarantineReportsWaitForDatabase: PostgreSQL dừng khi consumer đang đọc thì tin chờ chứ không bị bỏ (LLD 9.4 mục 11).
func TestQuarantineReportsWaitForDatabase(t *testing.T) {
	t.Parallel()
	pool := openBreakablePool(t)
	l := startFileReportLab(t, pool)
	ids, _ := l.scanAgents(t, 1)
	l.drain(t)
	pool.down.Store(true)
	now := time.Now()
	l.events(t, ids[0], now, 1, fileEvent(now, "a", isolate))
	l.inventory(t, ids[0], now, 2, splitInventory([]*scanv1.QuarantineItemV1{listed(now, "a"), listed(now, "b")}, 1)...)
	require.Eventually(t, func() bool {
		return commandMetric(t, l.registry, "edr_agent_command_consumer_retries_total", "") >= 2
	}, 20*time.Second, 50*time.Millisecond)
	require.Empty(t, l.itemIDs(t, ids[0]))
	pool.down.Store(false)
	l.drain(t)
	require.Equal(t, []string{"a", "b"}, l.itemIDs(t, ids[0]))
	require.Zero(t, l.skippedBy(t, ""))
}
