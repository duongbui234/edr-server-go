package agentsim

import (
	"cmp"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// inventories đọc các phần bản kê đang chờ gửi, theo thứ tự xếp.
func inventories(t *testing.T, st *State) []*scanv1.QuarantineInventoryV1 {
	t.Helper()
	var out []*scanv1.QuarantineInventoryV1
	for _, item := range scanItems(t, st) {
		if part := item.GetQuarantineInventory(); part != nil {
			out = append(out, part)
		}
	}
	return out
}

// requireInventory kiểm parts là một bản kê trọn vẹn theo hợp đồng: cùng mã, đánh số từ 1, các khoảng nối nhau phủ hết,
// mã tăng dần nằm trong khoảng của phần, mỗi phần không quá 200 KiB. Trả mọi mã mục đã kể.
func requireInventory(t *testing.T, parts []*scanv1.QuarantineInventoryV1) []string {
	t.Helper()
	require.NotEmpty(t, parts)
	var ids []string
	after := ""
	for i, part := range parts {
		require.NoError(t, uuid.Validate(part.GetInventoryId()))
		require.Equal(t, parts[0].GetInventoryId(), part.GetInventoryId())
		require.EqualValues(t, i+1, part.GetPart())
		require.EqualValues(t, len(parts), part.GetPartCount())
		require.Equal(t, after, part.GetAfterItemId())
		require.LessOrEqual(t, proto.Size(part), inventoryPartBytes)
		for _, item := range part.GetItems() {
			require.Greater(t, item.GetItemId(), after)
			after = item.GetItemId()
			ids = append(ids, after)
		}
		if i < len(parts)-1 {
			require.Equal(t, after, part.GetThroughItemId())
		} else {
			require.Empty(t, part.GetThroughItemId(), "phần cuối tới hết")
		}
	}
	return ids
}

// online báo phiên vừa mở với Gateway nhận hoặc không nhận bản kê, rồi để Agent làm việc còn hẹn.
func (l *fileLab) online(accepts bool) {
	l.t.Helper()
	l.guard.opened(&uplinkv1.HelloResult{AcceptsQuarantineInventory: accepts})
	l.guard.stepInventory(l.t.Context())
}

// Bản kê gửi sau phiên đầu tiên, mỗi 24 giờ, và khi có hàng đợi mới. Khu cách ly trống thì gửi bản kê trống. Gateway
// không nhận thì bỏ lần đó, lần sau vẫn đủ (mục 7 bước 2).
func TestInventoryTimes(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	clock := newManualClock()
	l.guard.clock = clock
	step := func() { l.guard.stepInventory(t.Context()) }
	// sent coi như Gateway đã nhận hết hàng đợi; trả số phần bản kê vừa gửi.
	sent := func() int {
		n := len(inventories(t, l.st))
		_, err := l.st.db.ExecContext(t.Context(), `DELETE FROM queue_record`)
		require.NoError(t, err)
		return n
	}
	step()
	require.Empty(t, inventories(t, l.st), "chưa có phiên thì chưa biết Gateway có nhận không")
	l.online(true)
	require.Empty(t, requireInventory(t, inventories(t, l.st)))
	clock.advance(inventoryEvery - time.Second)
	step()
	l.online(true)
	require.Equal(t, 1, sent(), "nối lại không phải khởi động")
	clock.advance(time.Second)
	step()
	require.Equal(t, 1, sent())

	putFile(t, l.st, invoicePath, invoiceBody)
	l.scan()
	_, err := l.st.NewQueue(t.Context())
	require.NoError(t, err)
	step()
	require.Equal(t, []string{quarantined(t, l.st)[0].ItemID}, requireInventory(t, inventories(t, l.st)), "hàng đợi mới thì gửi lại ngay")
	sent()

	l.online(false) // Gateway vừa bị lùi về bản cũ.
	clock.advance(inventoryEvery)
	step()
	require.Zero(t, sent())
	l.online(true)
	step()
	require.Zero(t, sent(), "lần bị bỏ không gửi bù")
	clock.advance(inventoryEvery)
	step()
	require.Equal(t, 1, sent())

	after := newFileLab(t, l.path, FileSupport{}) // Agent khởi động lại.
	after.online(true)
	require.Len(t, inventories(t, after.st), 1)
}

// Máy mất mạng nhiều ngày: hàng đợi chỉ giữ một bản kê. Gửi được nó rồi thì bản chụp lúc đó đi ngay sau.
func TestInventoriesDoNotPileUpOffline(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	clock := newManualClock()
	l.guard.clock = clock
	l.online(true)
	putFile(t, l.st, invoicePath, invoiceBody)
	l.scan()
	for range 5 {
		clock.advance(inventoryEvery)
		l.guard.stepInventory(t.Context())
	}
	require.Empty(t, requireInventory(t, inventories(t, l.st)), "vẫn là bản kê đầu, lúc khu cách ly còn trống")
	_, err := l.st.db.ExecContext(t.Context(), `DELETE FROM queue_record`) // Nối lại, Gateway nhận hết.
	require.NoError(t, err)
	l.guard.stepInventory(t.Context())
	require.Equal(t, []string{quarantined(t, l.st)[0].ItemID}, requireInventory(t, inventories(t, l.st)))
}

// Bản kê chỉ kể mục Đang giữ, và mọi trường theo sổ.
func TestInventoryListsHeldItems(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	putFile(t, l.st, invoicePath, invoiceBody)
	l.scan()
	held := quarantined(t, l.st)[0]
	for id, state := range map[string]int{"dở": itemMoving, "đã trả": itemReturned} {
		_, err := l.st.db.ExecContext(t.Context(), `
			INSERT INTO quarantine_item (`+itemColumns+`) SELECT ?, ?, file_id, path, sha256, size, detection_type, owner, acl, quarantined_at_ms FROM quarantine_item LIMIT 1`, id, state)
		require.NoError(t, err)
	}
	l.online(true)
	parts := inventories(t, l.st)
	require.Equal(t, []string{held.ItemID}, requireInventory(t, parts))
	require.True(t, proto.Equal(&scanv1.QuarantineItemV1{
		ItemId: held.ItemID, FileName: "hoadon.dll", Path: invoicePath, Sha256: held.SHA256, DetectionType: "LabTrojan",
		Size: &held.Size, QuarantinedAtUnixMs: held.QuarantinedAt.UnixMilli(),
	}, parts[0].GetItems()[0]))
}

// Bản kê lớn chia phần, mọi phần vào hàng đợi trong một giao dịch và đi trong lô payload_version 2 riêng, không chung lô
// với sự kiện trước và sau nó.
func TestLargeInventoryIsSplit(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	const count = 1500
	_, err := l.st.db.ExecContext(t.Context(), `
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO quarantine_item (`+itemColumns+`)
		SELECT lower(hex(randomblob(16))), 2, i, 'C:\' || hex(zeroblob(200)) || '\' || i || '.dll', hex(zeroblob(32)), 7, 'LabTrojan', '', '', 1 FROM n`, count)
	require.NoError(t, err)
	putFile(t, l.st, invoicePath, invoiceBody)
	l.scan()
	l.online(true)
	putFile(t, l.st, invoicePath, invoiceBody+"2")
	l.scan()

	parts := inventories(t, l.st)
	require.Greater(t, len(parts), 2)
	ids := requireInventory(t, parts)
	require.Len(t, ids, count+1)
	require.True(t, slices.IsSortedFunc(ids, cmp.Compare[string]))

	var versions []uint32
	for {
		batch, err := l.st.pending(t.Context(), uplinkv1.Stream_STREAM_SCAN, uplinkcontract.MaxBatchRecords, uplinkcontract.MaxBatchPayloadBytes)
		require.NoError(t, err)
		if len(batch.items) == 0 {
			break
		}
		versions = append(versions, batch.version)
		require.NoError(t, l.st.ack(t.Context(), &uplinkv1.Cursor{Stream: uplinkv1.Stream_STREAM_SCAN, AckedSeq: batch.first + int64(len(batch.items)) - 1}))
	}
	require.Equal(t, streamVersion, versions[0])
	require.Equal(t, streamVersion, versions[len(versions)-1])
	for _, v := range versions[1 : len(versions)-1] {
		require.EqualValues(t, uplinkcontract.ScanPayloadV2, v)
	}
}

// Hàng đợi đầy: sự kiện được ghi nợ và bản kê đợi. Có chỗ thì sự kiện nợ vào trước theo đúng thứ tự, bản kê sau cùng,
// nên server không thấy bản kê cũ hơn sự kiện mà nó đã tính (mục 7 bước 3).
func TestOwedEventsGoBeforeInventory(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	fullQueue(t, l.st, true)
	var want []string
	for i := range 3 {
		putFile(t, l.st, fmt.Sprintf(`C:\%d.dll`, i), fmt.Sprintf("%s%d", invoiceBody, i))
		l.scan()
		known := strings.Join(want, " ")
		for _, item := range quarantined(t, l.st) {
			if !strings.Contains(known, item.ItemID) {
				want = append(want, "ISOLATE "+item.ItemID)
			}
		}
	}
	require.Len(t, want, 3)
	l.online(true)
	require.Empty(t, scanItems(t, l.st))
	fullQueue(t, l.st, false)
	l.guard.stepInventory(t.Context())
	require.Equal(t, want, quarantineEvents(t, l.st))
	items := scanItems(t, l.st)
	require.Len(t, items, 4)
	require.Len(t, items[3].GetQuarantineInventory().GetItems(), 3)
	require.Len(t, alerts(t, l.st), 3)
}

// Hàng đợi còn chỗ cho bản kê nhỏ nhưng chưa đủ cho sự kiện đang nợ: bản kê vẫn phải đợi.
func TestInventoryWaitsForLargerOwedEvent(t *testing.T) {
	l := newFileLab(t, tempState(t), FileSupport{})
	require.NoError(t, l.st.SetQueueLimit(400)) // Sự kiện cách ly dưới đây lớn hơn; bản kê trống chỉ khoảng 60 byte.
	raw, err := proto.Marshal(&scanv1.ScanItemV1{Body: &scanv1.ScanItemV1_QuarantineEvent{QuarantineEvent: &scanv1.QuarantineEvent{
		ItemId: "Q1", Action: scanv1.QuarantineEvent_ACTION_ISOLATE, Outcome: scanv1.QuarantineEvent_OUTCOME_SUCCESS, Path: strings.Repeat("a", 500),
	}}})
	require.NoError(t, err)
	require.NoError(t, l.st.inTx(t.Context(), "nợ", func(tx *sql.Tx) error {
		return oweRecord(t.Context(), tx, uplinkv1.Stream_STREAM_SCAN, "Q1", raw)
	}))
	l.online(true)
	require.Empty(t, scanItems(t, l.st))
	require.NoError(t, l.st.SetQueueLimit(DefaultQueueLimitBytes))
	l.guard.stepInventory(t.Context())
	items := scanItems(t, l.st)
	require.Len(t, items, 2)
	require.NotNil(t, items[0].GetQuarantineEvent())
	require.NotNil(t, items[1].GetQuarantineInventory())
}

// Bản kê đang nằm trong hàng đợi lúc Gateway bị lùi: lô bị từ chối UNSUPPORTED_VERSION nhưng luồng SCAN không dừng để
// đối soát. Cảnh báo tại máy vẫn đi. Gateway lên lại thì mọi bản ghi tới đủ, đúng thứ tự (mục 8.1, 11).
func TestInventoryWaitsForNewerGateway(t *testing.T) {
	type sent struct {
		session int
		stream  uplinkv1.Stream
		first   int64
		version uint32
	}
	batches, restart := make(chan sent, 32), make(chan struct{})
	cfg, id, st := sessionAgent(t, func(n int, stream uplinkv1.AgentSession_ConnectServer) error {
		stop := restart
		if n > 1 {
			stop = nil
		}
		got := make(chan *uplinkv1.UplinkBatch)
		go func() {
			defer close(got)
			for {
				b, err := nextBatch(stream)
				if err != nil {
					return
				}
				select {
				case got <- b:
				case <-stream.Context().Done():
					return
				}
			}
		}()
		for {
			select {
			case <-stop:
				return stream.Send(closedFrame(uplinkv1.CloseReason_CLOSE_REASON_SERVER_SHUTDOWN, time.Millisecond))
			case b, open := <-got:
				if !open {
					return nil
				}
				batches <- sent{n, b.GetStream(), b.GetFirstSeq(), b.GetPayloadVersion()}
				reply := ackOf(b)
				if n == 1 && b.GetPayloadVersion() == uplinkcontract.ScanPayloadV2 {
					reply = rejectOf(b, uplinkv1.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION, 0)
				}
				if err := stream.Send(reply); err != nil {
					return errors.Join(errors.New("trả lời lô"), err)
				}
			}
		}
	})
	scan, alert, status := uplinkv1.Stream_STREAM_SCAN, uplinkv1.Stream_STREAM_ALERT, uplinkv1.Stream_STREAM_STATUS
	guard := newFileGuard(Config{Files: &FileSupport{}}, st, nil)
	isolate := func(name string) {
		t.Helper()
		putFile(t, st, name, invoiceBody)
		_, err := guard.scan(t.Context(), func() {})
		require.NoError(t, err)
	}
	isolate(`C:\1.dll`) // SCAN số 1, trước bản kê.
	guard.opened(&uplinkv1.HelloResult{AcceptsQuarantineInventory: true})
	guard.stepInventory(t.Context()) // Số 2.
	isolate(`C:\2.dll`)              // Số 3, xếp sau bản kê nên phải chờ cùng nó.

	clock := newManualClock()
	cfg.Clock = clock
	stop, done := startHold(t, cfg, id, st)
	// next chờ lô kế tiếp, cho đồng hồ chạy qua các lần chờ nhịp gửi bù (dưới một giây) trên đường.
	next := func() sent {
		t.Helper()
		giveUp := time.After(10 * time.Second) // Giờ thật: mã sai thì đỏ thay vì treo.
		for {
			select {
			case b := <-batches:
				return b
			case d := <-clock.added:
				if d < time.Second {
					clock.advance(d)
				}
			case <-giveUp:
				t.Fatal("không có lô nào")
			}
		}
	}
	// Hai cảnh báo của hai tệp đầu chung một lô, luồng SCAN thì không chung được với bản kê.
	require.Equal(t, sent{1, alert, 1, 1}, next())
	require.Equal(t, sent{1, scan, 1, 1}, next())
	require.Equal(t, sent{1, scan, 2, 2}, next())
	require.Equal(t, sent{1, status, 1, 1}, next(), "phiên chạy tiếp")
	isolate(`C:\3.dll`)
	require.Equal(t, sent{1, alert, 3, 1}, next(), "không gửi lại luồng SCAN trong phiên này")
	progress, err := st.Progress(t.Context(), scan)
	require.NoError(t, err)
	require.Equal(t, uplinkv1.RejectCode_REJECT_CODE_UNSPECIFIED, progress.Stopped)

	close(restart)
	clock.await(t, time.Second)
	clock.advance(time.Second)
	require.Equal(t, sent{2, scan, 2, 2}, next())
	require.Equal(t, sent{2, scan, 3, 1}, next())
	stop()
	require.NoError(t, receive(t, done))
}
