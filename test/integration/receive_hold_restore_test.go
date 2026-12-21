package integration

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	es "github.com/duongbui234/edr-server-go/gen/edr/internalapi/eventsearch/v1"
	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/sinkcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
	"github.com/duongbui234/edr-server-go/internal/eventsearch"
	"github.com/duongbui234/edr-server-go/internal/platform/mtls"
)

// Ca chính của ticket 13 (06.1 "Mất dữ liệu giữ chỗ sau khôi phục (Q50)";
// ADR 0011): bản sao PostgreSQL có mốc 43 trong khi kho đã có 44–47 với nhóm
// gốc, rồi Máy đổi nhóm. Bảo trì có kế hoạch: dừng Agent Management, khôi
// phục bản sao, chạy lệnh phục hồi bằng role riêng khi dịch vụ còn dừng, rồi
// mới mở lại. Lệnh lập đúng khoảng chặn 44–47 (mốc + 1 tới số lớn nhất kho
// thấy) và ghi kiểm toán. Sau khi mở lại, gửi lại 44 nhận RETRY_LATER, lô bắt
// đầu ở 48 vẫn nhận SEQ_GAP như thường, và không nhóm nào thấy 44–47. Đối
// soát đủ bằng chứng thì chỉ nhóm gốc thấy 44 với tên Máy và ba mốc giờ của
// bản đầu; 44 đổi nội dung nhận SEQ_CONFLICT.
func TestRestoreHoldsWhatStoresSawUntilReconciled(t *testing.T) {
	t.Parallel()
	r := startRestoreStores(t)
	l := startLabWith(t, labOptions{rawBrokers: []string{r.bus.addr}})
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	epoch := queueEpochOf(t, st)
	items := telemetryItems(t, 1, 50)
	// Hàng đợi của Agent cấp số 1–50, để Agent nhận mốc 43 hay 47 server báo
	// khi mở phiên lại; test gửi lô bằng tay theo từng bước của ca.
	enqueueTelemetry(t, st, items)
	session := openSession(t, l, id, st)
	requireAck(t, sendBatch(t, session, 1, items[0:43]), 43)
	replica := snapshotReceiveProgress(t, id.AgentID) // Bản sao lưu PostgreSQL lúc mốc 43.
	requireAck(t, sendBatch(t, session, 44, items[43:47]), 47)
	session.Close()
	original := r.envelopes(t, rawcontract.Topic, id.AgentID)
	require.Len(t, original, 2)
	r.ingest(t, original...) // Event sink đã ghi 1–47 vào kho với nhóm gốc.
	oldGroup, newGroup := moveMachine(t, l, id, st, "KT-06")

	l.stopAgentManagement()
	replica.restore(t)
	result, err := agentmanagement.RestoreReceiveHolds(t.Context(), managementRestoreDB, r.options())
	require.NoError(t, err)
	require.Equal(t, agentmanagement.RestoreResult{Agents: 1, Holds: 1}, result)
	require.Equal(t, []receiveHold{{stream: telemetry, epoch: epoch, first: 44, last: 47}}, receiveHolds(t, id.AgentID))
	var details string
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT details::text FROM audit_events
		WHERE action = 'receive_hold.restore' AND object_type = 'agent' AND object_id = $1
		  AND actor_type = 'operator' AND actor_id = 'test' AND outcome = 'success'`, id.AgentID).Scan(&details))
	require.JSONEq(t, `{"holds":[{"stream":1,"queue_epoch":"`+hex.EncodeToString(epoch)+`","first_seq":44,"last_seq":47}]}`, details)
	l.restartAgentManagement(t)

	session = openSessionAfterRestart(t, l, id, st)
	reject := sendBatch(t, session, 44, items[43:50]).GetReject()
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, reject.GetCode(), "44 nằm trong phạm vi chặn")
	require.Positive(t, reject.GetRetryAfterMs())
	gap := sendBatch(t, session, 48, items[47:50]).GetReject()
	require.Equal(t, uplink.RejectCode_REJECT_CODE_SEQ_GAP, gap.GetCode(), "48–50 không giao phạm vi chặn")
	require.EqualValues(t, 44, gap.GetExpectedSeq())
	require.Len(t, r.envelopes(t, rawcontract.Topic, id.AgentID), len(original), "lô bị chặn không lên bus")
	require.Equal(t, seqList(1, 43), seqsOf(r.visible(t, l, id.AgentID, epoch, oldGroup)), "nhóm gốc chỉ thấy phần đã xác nhận trong bản sao")
	require.Empty(t, r.visible(t, l, id.AgentID, epoch, newGroup), "nhóm mới không thấy 44–47")

	// Đối soát (06.1 Q50 bước 4–5): topic nguồn còn envelope gốc 44–47 và kho
	// có bản cùng nhóm, tên Máy và giờ nhận. Lệnh dựng lại chỗ giữ 44–47 bằng
	// fingerprint tính từ byte gốc và gỡ chặn, cùng giao dịch với kiểm toán.
	reconciled, err := agentmanagement.ReconcileReceiveHolds(t.Context(), managementRestoreDB, r.options(id.AgentID))
	require.NoError(t, err)
	require.Equal(t, agentmanagement.ReconcileResult{Agents: 1, Released: 4, Pending: 4}, reconciled)
	require.Empty(t, receiveHolds(t, id.AgentID))
	require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(), `
		SELECT details::text FROM audit_events
		WHERE action = 'receive_hold.reconcile' AND object_type = 'agent' AND object_id = $1
		  AND actor_type = 'operator' AND actor_id = 'test' AND outcome = 'success'`, id.AgentID).Scan(&details))
	span := `{"stream":1,"queue_epoch":"` + hex.EncodeToString(epoch) + `","first_seq":44,"last_seq":47}`
	require.JSONEq(t, `{"released":[`+span+`],"pending":[`+span+`]}`, details)

	// Chỗ giữ dựng lại mang fingerprint gốc: 44 đổi nội dung bị SEQ_CONFLICT.
	changed := append(telemetryItems(t, 1044, 1044), items[44:50]...)
	conflict := sendBatch(t, session, 44, changed).GetReject()
	require.Equal(t, uplink.RejectCode_REJECT_CODE_SEQ_CONFLICT, conflict.GetCode())
	require.EqualValues(t, 44, conflict.GetFirstSeq())

	// Gửi lại đúng nội dung: 44–47 lên bus với nhóm gốc, tên Máy và giờ nhận
	// đầu của chỗ giữ dựng lại; 48–50 nhận mới cho nhóm mới.
	requireAck(t, sendBatch(t, session, 44, items[43:50]), 50)
	resent := r.envelopes(t, rawcontract.Topic, id.AgentID)[len(original):]
	firstReceipt := original[1] // Envelope gốc 44–47.
	got := map[int64][2]string{}
	for _, envelope := range resent {
		batch := envelope.GetBatch()
		for i := range int64(batch.GetCount()) {
			seq := batch.GetFirstSeq() + i
			got[seq] = [2]string{envelope.GetGroupId(), envelope.GetHostname()}
			if seq <= 47 {
				require.Equal(t, firstReceipt.GetFirstReceivedTimeUnixMs(), envelope.GetFirstReceivedTimeUnixMs(), "giờ nhận đầu của %d", seq)
			}
		}
	}
	old, moved := [2]string{oldGroup, firstReceipt.GetHostname()}, [2]string{newGroup, "KT-06"}
	require.Equal(t, map[int64][2]string{44: old, 45: old, 46: old, 47: old, 48: moved, 49: moved, 50: moved}, got)
	r.ingest(t, resent...) // Event sink ghi cả bản gửi lại; Event Search lấy bản nhận đầu.
	visible := r.visible(t, l, id.AgentID, epoch, oldGroup)
	require.Equal(t, seqList(1, 47), seqsOf(visible), "chỉ nhóm gốc thấy 44–47")
	require.Equal(t, seqList(48, 50), seqsOf(r.visible(t, l, id.AgentID, epoch, newGroup)))
	// 44 mang tên Máy và ba mốc giờ (phát sinh, nhận, ghi kho) của bản đầu.
	var stored storedEvent
	for _, row := range r.store.storedRows(t, id.AgentID) {
		if row.RecordSeq == 44 {
			stored = row // Sắp theo giờ ghi kho: hàng đầu của 44 là bản đầu.
			break
		}
	}
	item := visible[44]
	require.Equal(t, firstReceipt.GetHostname(), item.GetHostname())
	require.Equal(t, parseStoreTime(t, stored.Time).UnixMilli(), item.GetTime().AsTime().UnixMilli())
	require.Equal(t, stored.receivedAt(t).UnixMilli(), item.GetReceivedAt().AsTime().UnixMilli())
	require.Equal(t, stored.ingestTime(t).UnixMilli(), item.GetIngestTime().AsTime().UnixMilli())
}

// Ca hàng đợi B và C của 06.1 Q50: bản sao có A hiện hành với mốc 3, còn kho
// có thêm B (1–2) và C (1–4), C nhận muộn hơn. Lệnh phục hồi ghi C ở trạng
// thái chưa xác định, B đã nghỉ, và chỉ chặn C: A không có số sau mốc trong
// kho, B đã nghỉ nên lịch sử của B vẫn đọc được. Ảnh đĩa cũ mở phiên bằng B
// bị từ chối QUEUE_EPOCH_RETIRED; Agent mở phiên bằng C thì C thành hiện hành
// và A nghỉ. Đối soát sau đó mở C 1–4 vì mọi bản khớp.
func TestRestoreRetiresIntermediateQueueAndHoldsLatest(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	r := startRestoreStores(t)
	l := startLabWith(t, labOptions{rawBrokers: []string{r.bus.addr}})
	path := filepath.Join(t.TempDir(), "agent.db")
	st := openStateAt(t, path)
	id, _, err := agentsim.EnsureEnrolled(ctx, l.simConfig(l.createToken(t, 1)), st)
	require.NoError(t, err)
	epochA := queueEpochOf(t, st)
	require.EqualValues(t, 3, sendRecords(t, l, id, st, 3))
	replica := snapshotReceiveProgress(t, id.AgentID) // Bản sao: A hiện hành, mốc 3.
	_, err = st.NewQueue(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 2, sendRecords(t, l, id, st, 2))
	epochB := queueEpochOf(t, st)
	st, imageB := snapshotState(t, st, path, "anh-B") // Ảnh đĩa còn mang hàng đợi B.
	_, err = st.NewQueue(ctx)
	require.NoError(t, err)
	require.EqualValues(t, 4, sendRecords(t, l, id, st, 4))
	epochC := queueEpochOf(t, st)
	r.ingest(t, r.envelopes(t, rawcontract.Topic, id.AgentID)...)
	var group string
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx,
		`SELECT group_id::text FROM agent WHERE agent_id = $1`, id.AgentID).Scan(&group))

	l.stopAgentManagement()
	replica.restore(t)
	result, err := agentmanagement.RestoreReceiveHolds(ctx, managementRestoreDB, r.options())
	require.NoError(t, err)
	require.Equal(t, agentmanagement.RestoreResult{Agents: 1, UndeterminedEpochs: 1, RetiredEpochs: 1, Holds: 1}, result)
	require.Equal(t, map[string]int16{
		hex.EncodeToString(epochA): 1, hex.EncodeToString(epochB): 2, hex.EncodeToString(epochC): 3,
	}, epochStates(t, id.AgentID))
	require.Equal(t, []receiveHold{{stream: telemetry, epoch: epochC, first: 1, last: 4}}, receiveHolds(t, id.AgentID))
	l.restartAgentManagement(t)
	require.Equal(t, seqList(1, 3), seqsOf(r.visible(t, l, id.AgentID, epochA, group)))
	require.Equal(t, seqList(1, 2), seqsOf(r.visible(t, l, id.AgentID, epochB, group)), "epoch đã nghỉ không bị chặn")
	require.Empty(t, r.visible(t, l, id.AgentID, epochC, group), "epoch chưa xác định bị chặn")

	openSessionAfterRestart(t, l, id, st).Close() // Chờ Gateway nối lại Agent Management.
	_, err = agentsim.OpenSession(ctx, l.simConfig(""), id, openStateAt(t, imageB))
	var closed *agentsim.SessionClosedError
	require.ErrorAs(t, err, &closed)
	require.Equal(t, uplink.CloseReason_CLOSE_REASON_QUEUE_EPOCH_RETIRED, closed.Reason, "ảnh đĩa mang B")
	openSession(t, l, id, st).Close()
	require.Equal(t, map[string]int16{
		hex.EncodeToString(epochA): 2, hex.EncodeToString(epochB): 2, hex.EncodeToString(epochC): 1,
	}, epochStates(t, id.AgentID), "C thành hiện hành, A nghỉ")
	require.Equal(t, []receiveHold{{stream: telemetry, epoch: epochC, first: 1, last: 4}}, receiveHolds(t, id.AgentID), "mở phiên không gỡ chặn")

	reconciled, err := agentmanagement.ReconcileReceiveHolds(ctx, managementRestoreDB, r.options(id.AgentID))
	require.NoError(t, err)
	require.Equal(t, agentmanagement.ReconcileResult{Agents: 1, Released: 4}, reconciled)
	require.Empty(t, receiveHolds(t, id.AgentID))
	require.Equal(t, seqList(1, 4), seqsOf(r.visible(t, l, id.AgentID, epochC, group)))
}

// Ca ẩn dữ liệu của 06.1 Q50 ("Cận chặn"): topic nguồn có một bản ghi mang
// key của Agent X mà không giải mã được. Lệnh phục hồi chặn mọi epoch của X
// từ 1 tới MaxInt64 trên ba luồng sự kiện; Agent Y vẫn được lập khoảng như
// thường và vẫn nhận sau khi mở lại. Ẩn cả một kho (sai mật khẩu ClickHouse,
// topic DLQ bị xoá): lệnh báo lỗi, không ghi khoảng hay epoch nào.
func TestRestoreHoldsEveryEpochOfUnreadableAgent(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	r := startRestoreStores(t)
	l := startLabWith(t, labOptions{rawBrokers: []string{r.bus.addr}})
	x, xState := enrolledAgent(t, l, l.createToken(t, 1))
	y, yState := enrolledAgent(t, l, l.createToken(t, 1))
	require.EqualValues(t, 3, sendRecords(t, l, x, xState, 3))
	require.EqualValues(t, 3, sendRecords(t, l, y, yState, 3))
	replicaY := snapshotReceiveProgress(t, y.AgentID) // Bản sao của Y lúc mốc 3.
	require.EqualValues(t, 5, sendRecords(t, l, y, yState, 2))
	epochY := queueEpochOf(t, yState)
	r.ingest(t, append(r.envelopes(t, rawcontract.Topic, x.AgentID), r.envelopes(t, rawcontract.Topic, y.AgentID)...)...)
	// Byte 0xff mang kiểu wire 7 không tồn tại: protobuf không giải mã được.
	r.produce(t, rawcontract.Topic, x.AgentID, []byte{0xff, 0xff})

	l.stopAgentManagement()
	replicaY.restore(t)
	unchanged := func() {
		t.Helper()
		require.Empty(t, receiveHolds(t, x.AgentID))
		require.Empty(t, receiveHolds(t, y.AgentID))
		require.Equal(t, map[string]int16{hex.EncodeToString(epochY): 1}, epochStates(t, y.AgentID))
	}
	wrongPassword := r.options()
	wrongPassword.ClickHousePassword = "sai-mat-khau"
	_, err := agentmanagement.RestoreReceiveHolds(ctx, managementRestoreDB, wrongPassword)
	require.ErrorContains(t, err, "ClickHouse")
	unchanged()
	r.deleteTopic(t, normcontract.ScanDLQTopic)
	_, err = agentmanagement.RestoreReceiveHolds(ctx, managementRestoreDB, r.options())
	require.ErrorContains(t, err, normcontract.ScanDLQTopic)
	unchanged()
	r.createTopic(t, normcontract.ScanDLQTopic)

	result, err := agentmanagement.RestoreReceiveHolds(ctx, managementRestoreDB, r.options())
	require.NoError(t, err)
	require.Equal(t, agentmanagement.RestoreResult{Agents: 2, Unreadable: 1, Holds: 4}, result)
	require.Equal(t, []receiveHold{
		{stream: telemetry, first: 1, last: maxSeq},
		{stream: uplink.Stream_STREAM_ALERT, first: 1, last: maxSeq},
		{stream: uplink.Stream_STREAM_SCAN, first: 1, last: maxSeq},
	}, receiveHolds(t, x.AgentID))
	require.Equal(t, []receiveHold{{stream: telemetry, epoch: epochY, first: 4, last: 5}}, receiveHolds(t, y.AgentID))
	l.restartAgentManagement(t)

	session := openSessionAfterRestart(t, l, x, xState)
	reject := sendBatch(t, session, 4, telemetryItems(t, 4, 4)).GetReject()
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, reject.GetCode(), "X bị chặn mọi số")
	session.Close()
	require.EqualValues(t, 6, sendRecords(t, l, y, yState, 1), "Y vẫn nhận")

	// Đối soát không thu hẹp X (kho có bản hỏng, khoảng NULL); Y đã có mốc 5
	// từ Hello nên 4–5 mở khi các bản khớp.
	reconciled, err := agentmanagement.ReconcileReceiveHolds(ctx, managementRestoreDB, r.options(x.AgentID, y.AgentID))
	require.NoError(t, err)
	require.Equal(t, agentmanagement.ReconcileResult{Agents: 2, Released: 2, Kept: 3}, reconciled)
	require.Len(t, receiveHolds(t, x.AgentID), 3)
	require.Empty(t, receiveHolds(t, y.AgentID))
}

// Quyết định của người dùng 20/12/2026 (spec Further Notes; 06.1 việc mở
// 15): Agent X có bản ghi không đọc được lúc lập phạm vi nên bị chặn mọi
// epoch từ 1 tới MaxInt64. Bản sao có mốc 3, kho có 1–5. Sau khi mở lại,
// Hello của X dời mốc lên 5 (khoảng loại 3) nhưng lô vẫn bị chặn.
//   - Kho còn bản hỏng: lệnh đối soát giữ nguyên ba khoảng NULL.
//   - Bản hỏng hết hạn khỏi topic: lệnh đọc lại kho cho X, thay ba khoảng
//     NULL bằng khoảng theo epoch tính như bước lập phạm vi (từ mốc lúc lập
//     phạm vi + 1, tức 4, không phải từ mốc 5 mà Hello vừa dời tới số lớn
//     nhất kho thấy, tức 4–5), trong cùng giao dịch khoá hàng chặn và ghi
//     kiểm toán; khoảng mới giữ giờ lập của khoảng NULL. Cùng lần chạy, 4–5
//     đã xác nhận và có bản ClickHouse khớp nên được gỡ; X nhận lại số 6.
func TestReconcileReplacesUnboundedHoldOnceStoresAreReadable(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	r := startRestoreStores(t)
	l := startLabWith(t, labOptions{rawBrokers: []string{r.bus.addr}})
	x, xState := enrolledAgent(t, l, l.createToken(t, 1))
	require.EqualValues(t, 3, sendRecords(t, l, x, xState, 3))
	replica := snapshotReceiveProgress(t, x.AgentID) // Bản sao lúc mốc 3.
	require.EqualValues(t, 5, sendRecords(t, l, x, xState, 2))
	epoch := queueEpochOf(t, xState)
	r.ingest(t, r.envelopes(t, rawcontract.Topic, x.AgentID)...) // Kho có 1–5.
	// Byte 0xff mang kiểu wire 7 không tồn tại: protobuf không giải mã được.
	r.produce(t, rawcontract.Topic, x.AgentID, []byte{0xff, 0xff})

	l.stopAgentManagement()
	replica.restore(t)
	result, err := agentmanagement.RestoreReceiveHolds(ctx, managementRestoreDB, r.options())
	require.NoError(t, err)
	require.Equal(t, 1, result.Unreadable)
	unbounded := []receiveHold{
		{stream: telemetry, first: 1, last: maxSeq},
		{stream: uplink.Stream_STREAM_ALERT, first: 1, last: maxSeq},
		{stream: uplink.Stream_STREAM_SCAN, first: 1, last: maxSeq},
	}
	require.Equal(t, unbounded, receiveHolds(t, x.AgentID))
	var created time.Time
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx,
		`SELECT min(created_at) FROM agent_receive_hold WHERE agent_id = $1`, x.AgentID).Scan(&created))
	l.restartAgentManagement(t)
	session := openSessionAfterRestart(t, l, x, xState) // Hello dời mốc 3 → 5.
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER,
		sendBatch(t, session, 6, telemetryItems(t, 6, 6)).GetReject().GetCode(), "X còn bị chặn mọi số")
	session.Close()

	// Kho còn bản hỏng: không thu hẹp.
	reconciled, err := agentmanagement.ReconcileReceiveHolds(ctx, managementRestoreDB, r.options(x.AgentID))
	require.NoError(t, err)
	require.Equal(t, agentmanagement.ReconcileResult{Agents: 1, Kept: 3}, reconciled)
	require.Equal(t, unbounded, receiveHolds(t, x.AgentID))

	// Bản hỏng hết hạn: kho đọc được cho X.
	r.expireTopic(t, rawcontract.Topic)
	// occurred_at của kiểm toán là timestamptz(0), làm tròn tới giây. Chờ đồng
	// hồ qua giây kế tiếp của lúc lập phạm vi, để giờ kiểm toán phân biệt được
	// với giờ lập mà khoảng mới giữ lại; thiếu bước này, máy nhanh chạy cả ca
	// trong một giây và giờ làm tròn có thể sớm hơn created_at.
	time.Sleep(time.Until(created.Round(time.Second).Add(time.Second)))
	reconciled, err = agentmanagement.ReconcileReceiveHolds(ctx, managementRestoreDB, r.options(x.AgentID))
	require.NoError(t, err)
	require.Equal(t, agentmanagement.ReconcileResult{Agents: 1, Replaced: 3, Released: 2}, reconciled)
	require.Empty(t, receiveHolds(t, x.AgentID))
	var details string
	var replacedAt time.Time
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx, `
		SELECT details::text, occurred_at FROM audit_events
		WHERE action = 'receive_hold.replace' AND object_type = 'agent' AND object_id = $1
		  AND actor_type = 'operator' AND actor_id = 'test' AND outcome = 'success'`, x.AgentID).Scan(&details, &replacedAt))
	require.JSONEq(t, `{"replaced":[
		{"stream":1,"queue_epoch":null,"first_seq":1,"last_seq":`+strconv.FormatInt(maxSeq, 10)+`},
		{"stream":2,"queue_epoch":null,"first_seq":1,"last_seq":`+strconv.FormatInt(maxSeq, 10)+`},
		{"stream":3,"queue_epoch":null,"first_seq":1,"last_seq":`+strconv.FormatInt(maxSeq, 10)+`}],
		"holds":[{"stream":1,"queue_epoch":"`+hex.EncodeToString(epoch)+`","first_seq":4,"last_seq":5}]}`, details)
	require.True(t, replacedAt.After(created), "kiểm toán ghi sau lúc lập phạm vi: %s, %s", replacedAt, created)
	require.EqualValues(t, 6, sendRecords(t, l, x, xState, 1), "X nhận lại")
}

// Ca thiếu bằng chứng của 06.1 Q50: bản sao có mốc 43, Gateway đã ghi 44,
// 45, 46, 47 (mỗi số một lô). Event normalize chuyển 44 sang DLQ, 45–47 vào
// kho; rồi topic nguồn hết hạn. Lệnh phục hồi chặn 44–47. Đối soát:
//   - lỗi giữa giao dịch (trigger từ chối chỗ giữ dựng lại): rollback, khoảng
//     giữ nguyên, lệnh báo lỗi;
//   - chạy lại: 44 có byte gốc trong DLQ nên dựng lại chỗ giữ và mở; 45–47
//     chỉ có bản ClickHouse (không có byte gốc để tính fingerprint) và topic
//     nguồn không còn đủ, nên giữ chặn với giờ lập cũ.
//
// Sau đó 44 gửi lại được với nhóm, tên Máy và giờ nhận gốc; lô 45–50 nhận
// RETRY_LATER, kể cả sau khi Agent Management khởi động lại; hai nhóm không
// thấy 45–47.
func TestReconcileKeepsHoldWithoutEvidence(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	r := startRestoreStores(t)
	l := startLabWith(t, labOptions{rawBrokers: []string{r.bus.addr}})
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	epoch := queueEpochOf(t, st)
	items := telemetryItems(t, 1, 50)
	enqueueTelemetry(t, st, items)
	session := openSession(t, l, id, st)
	requireAck(t, sendBatch(t, session, 1, items[0:43]), 43)
	replica := snapshotReceiveProgress(t, id.AgentID)
	for seq := int64(44); seq <= 47; seq++ {
		requireAck(t, sendBatch(t, session, seq, items[seq-1:seq]), seq)
	}
	session.Close()
	original := r.envelopes(t, rawcontract.Topic, id.AgentID)
	require.Len(t, original, 5)
	r.ingest(t, original[0], original[2], original[3], original[4]) // 1–43 và 45–47 vào kho.
	dlqValue, err := proto.Marshal(original[1])
	require.NoError(t, err)
	r.produce(t, normcontract.DLQTopic, id.AgentID, dlqValue) // 44 sang DLQ nguyên byte gốc.
	oldGroup, newGroup := moveMachine(t, l, id, st, "KT-06")
	r.expireTopic(t, rawcontract.Topic)

	l.stopAgentManagement()
	replica.restore(t)
	result, err := agentmanagement.RestoreReceiveHolds(ctx, managementRestoreDB, r.options())
	require.NoError(t, err)
	require.Equal(t, agentmanagement.RestoreResult{Agents: 1, Holds: 1}, result)
	require.Equal(t, []receiveHold{{stream: telemetry, epoch: epoch, first: 44, last: 47}}, receiveHolds(t, id.AgentID))
	var created time.Time
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx,
		`SELECT created_at FROM agent_receive_hold WHERE agent_id = $1`, id.AgentID).Scan(&created))
	l.restartAgentManagement(t)
	session = openSessionAfterRestart(t, l, id, st)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, sendBatch(t, session, 44, items[43:50]).GetReject().GetCode())

	failPendingInsert(t, id.AgentID)
	reconciled, err := agentmanagement.ReconcileReceiveHolds(ctx, managementRestoreDB, r.options(id.AgentID))
	require.Error(t, err, "giao dịch lỗi thì báo vận hành")
	require.Equal(t, agentmanagement.ReconcileResult{Agents: 1, Kept: 1, Failed: 1}, reconciled)
	require.Equal(t, []receiveHold{{stream: telemetry, epoch: epoch, first: 44, last: 47}}, receiveHolds(t, id.AgentID), "rollback giữ nguyên khoảng")
	allowPendingInsert(t, id.AgentID)

	reconciled, err = agentmanagement.ReconcileReceiveHolds(ctx, managementRestoreDB, r.options(id.AgentID))
	require.NoError(t, err)
	require.Equal(t, agentmanagement.ReconcileResult{Agents: 1, Released: 1, Pending: 1, Kept: 1}, reconciled)
	require.Equal(t, []receiveHold{{stream: telemetry, epoch: epoch, first: 45, last: 47}}, receiveHolds(t, id.AgentID))
	var kept time.Time
	require.NoError(t, managementOwnerDB.QueryRowContext(ctx,
		`SELECT created_at FROM agent_receive_hold WHERE agent_id = $1`, id.AgentID).Scan(&kept))
	require.True(t, created.Equal(kept), "phần còn chặn giữ giờ lập, tuổi không bị đặt lại")

	requireAck(t, sendBatch(t, session, 44, items[43:44]), 44)
	resent := r.envelopes(t, rawcontract.Topic, id.AgentID)
	require.Len(t, resent, 1, "topic nguồn chỉ còn lần gửi lại 44")
	require.Equal(t, oldGroup, resent[0].GetGroupId())
	require.Equal(t, original[1].GetHostname(), resent[0].GetHostname())
	require.Equal(t, original[1].GetFirstReceivedTimeUnixMs(), resent[0].GetFirstReceivedTimeUnixMs())
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, sendBatch(t, session, 45, items[44:50]).GetReject().GetCode())
	session.Close()

	l.stopAgentManagement()
	l.restartAgentManagement(t)
	session = openSessionAfterRestart(t, l, id, st)
	require.Equal(t, uplink.RejectCode_REJECT_CODE_RETRY_LATER, sendBatch(t, session, 45, items[44:50]).GetReject().GetCode(), "khởi động lại không gỡ chặn")
	require.Equal(t, []receiveHold{{stream: telemetry, epoch: epoch, first: 45, last: 47}}, receiveHolds(t, id.AgentID))
	r.ingest(t, resent...)
	require.Equal(t, seqList(1, 44), seqsOf(r.visible(t, l, id.AgentID, epoch, oldGroup)), "45–47 vẫn bị chặn")
	require.Empty(t, r.visible(t, l, id.AgentID, epoch, newGroup))
}

// Ca DLQ của Event sink (spec: lệnh phục hồi đọc "topic nguồn, DLQ và
// ClickHouse"; 06.1 Q50 bước 1): bản sao có mốc 3, Gateway đã ghi 4–5. Event
// sink từ chối số 5 (sai lược đồ đích) nên 5 chỉ còn bản sao ở events.norm.dlq
// (giữ 7 ngày); kho có 1–3; topic nguồn hết hạn sau 72 giờ. Lệnh phục hồi
// phải thấy 5 ở events.norm.dlq và chặn 4–5, thay vì coi 3 là số lớn nhất
// kho thấy rồi mở dịch vụ không chặn gì. Sau khi Hello dời mốc lên 5, đối
// soát mở 5 nhờ bản ở DLQ (nhóm, tên Máy, giờ nhận như bản ClickHouse) và giữ
// chặn 4 vì không kho nào còn bản và topic nguồn không còn đầy đủ.
func TestRestoreReadsEventSinkDLQ(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	r := startRestoreStores(t)
	l := startLabWith(t, labOptions{rawBrokers: []string{r.bus.addr}})
	x, xState := enrolledAgent(t, l, l.createToken(t, 1))
	require.EqualValues(t, 3, sendRecords(t, l, x, xState, 3))
	replica := snapshotReceiveProgress(t, x.AgentID) // Bản sao lúc mốc 3.
	require.EqualValues(t, 5, sendRecords(t, l, x, xState, 2))
	epoch := queueEpochOf(t, xState)
	original := r.envelopes(t, rawcontract.Topic, x.AgentID)
	require.Len(t, original, 2) // Lô 1–3 và lô 4–5.
	r.ingest(t, original[0])    // Kho có 1–3; 4–5 chưa vào kho.
	// Bản ghi events.norm của số 5 như Event normalize ghi, với nhóm, tên Máy
	// và giờ nhận của envelope gốc; Event sink chép nguyên byte sang DLQ, key
	// là agent_id vì khoá nguồn đã kiểm được.
	last := original[1]
	event := sinkTestEvent(x.AgentID, last.GetGroupId(), 5, time.UnixMilli(last.GetFirstReceivedTimeUnixMs()))
	event.EDR.QueueEpoch = hex.EncodeToString(epoch)
	event.EDR.EventID = eventIDFor(x.AgentID, event.EDR.QueueEpoch, int(telemetry), 5)
	event.Device = &ocsfDevice{Hostname: last.GetHostname()}
	value, err := json.Marshal(event)
	require.NoError(t, err)
	r.produce(t, sinkcontract.DLQTopic, x.AgentID, value)
	r.expireTopic(t, rawcontract.Topic)

	l.stopAgentManagement()
	replica.restore(t)
	result, err := agentmanagement.RestoreReceiveHolds(ctx, managementRestoreDB, r.options())
	require.NoError(t, err)
	require.Equal(t, agentmanagement.RestoreResult{Agents: 1, Holds: 1}, result)
	require.Equal(t, []receiveHold{{stream: telemetry, epoch: epoch, first: 4, last: 5}}, receiveHolds(t, x.AgentID))
	l.restartAgentManagement(t)
	openSessionAfterRestart(t, l, x, xState).Close() // Hello dời mốc 3 → 5.

	reconciled, err := agentmanagement.ReconcileReceiveHolds(ctx, managementRestoreDB, r.options(x.AgentID))
	require.NoError(t, err)
	require.Equal(t, agentmanagement.ReconcileResult{Agents: 1, Released: 1, Kept: 1}, reconciled)
	require.Equal(t, []receiveHold{{stream: telemetry, epoch: epoch, first: 4, last: 4}}, receiveHolds(t, x.AgentID))
}

// Khoảng chặn dài hơn 2^20 số (phát hiện c2 của review trục Spec): Agent
// telemetry dày hay bản sao lưu cũ cho lệnh restore một khoảng rất dài. Đối
// soát không bỏ qua khoảng đó mà xét 2^20 số đầu mỗi lần chạy; phần sau giữ
// chặn tới lần chạy kế tiếp. Ở đây X đã gửi 1–3 (mốc 3) và topic nguồn còn
// đủ từ offset 0, nên mọi số được xét đều gỡ được: 1–3 khớp bản trên topic,
// các số sau chưa từng nhận. Lần đầu gỡ 1 tới 2^20 và giữ phần đuôi; lần sau
// gỡ nốt.
func TestReconcileNarrowsLongHoldOneWindowPerRun(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	r := startRestoreStores(t)
	l := startLabWith(t, labOptions{rawBrokers: []string{r.bus.addr}})
	x, xState := enrolledAgent(t, l, l.createToken(t, 1))
	require.EqualValues(t, 3, sendRecords(t, l, x, xState, 3))
	epoch := queueEpochOf(t, xState)
	const window = int64(1) << 20
	insertReceiveHold(t, x.AgentID, telemetry, epoch, 1, window+3) // Như lệnh restore lập.

	reconciled, err := agentmanagement.ReconcileReceiveHolds(ctx, managementRestoreDB, r.options(x.AgentID))
	require.NoError(t, err)
	require.Equal(t, agentmanagement.ReconcileResult{Agents: 1, Released: int(window), Kept: 1}, reconciled)
	require.Equal(t, []receiveHold{{stream: telemetry, epoch: epoch, first: window + 1, last: window + 3}}, receiveHolds(t, x.AgentID))

	reconciled, err = agentmanagement.ReconcileReceiveHolds(ctx, managementRestoreDB, r.options(x.AgentID))
	require.NoError(t, err)
	require.Equal(t, agentmanagement.ReconcileResult{Agents: 1, Released: 3}, reconciled)
	require.Empty(t, receiveHolds(t, x.AgentID))
}

// failPendingInsert gắn trigger từ chối mọi hàng agent_receive_pending mới
// của agentID, như lỗi giữa giao dịch mở lại; các Agent khác (test song song)
// không bị ảnh hưởng. t.Cleanup gỡ trigger.
func failPendingInsert(t *testing.T, agentID string) {
	t.Helper()
	name := "fail_pending_" + strings.ReplaceAll(agentID, "-", "")
	_, err := managementOwnerDB.ExecContext(t.Context(), `
		CREATE FUNCTION `+name+`() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
		  IF NEW.agent_id = '`+agentID+`' THEN
		    RAISE EXCEPTION 'lỗi giữa giao dịch (giả lập trong test)';
		  END IF;
		  RETURN NEW;
		END $$;
		CREATE TRIGGER `+name+` BEFORE INSERT ON agent_receive_pending
		  FOR EACH ROW EXECUTE FUNCTION `+name+`();`)
	require.NoError(t, err)
	t.Cleanup(func() { allowPendingInsert(t, agentID) })
}

// allowPendingInsert gỡ trigger của failPendingInsert; gọi lại không lỗi.
func allowPendingInsert(t *testing.T, agentID string) {
	t.Helper()
	name := "fail_pending_" + strings.ReplaceAll(agentID, "-", "")
	_, err := managementOwnerDB.ExecContext(context.Background(), `
		DROP TRIGGER IF EXISTS `+name+` ON agent_receive_pending;
		DROP FUNCTION IF EXISTS `+name+`();`)
	require.NoError(t, err)
}

// openSessionAfterRestart là openSession ngay sau restartAgentManagement:
// kết nối gRPC của Gateway tới Agent Management còn trong backoff nên Gateway
// có thể đóng phiên SERVER_UNAVAILABLE; thử lại tới 15 giây như Agent theo
// retry_after.
func openSessionAfterRestart(t *testing.T, l *lab, id agentsim.Identity, st *agentsim.State) *agentsim.Session {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); ; {
		ctx, cancel := context.WithTimeout(context.Background(), sessionTimeout)
		session, err := agentsim.OpenSession(ctx, l.simConfig(""), id, st)
		if err == nil {
			t.Cleanup(cancel)
			t.Cleanup(session.Close)
			return session
		}
		cancel()
		var closed *agentsim.SessionClosedError
		if !errors.As(err, &closed) || closed.Reason != uplink.CloseReason_CLOSE_REASON_SERVER_UNAVAILABLE || time.Now().After(deadline) {
			t.Fatalf("mở phiên sau khi dựng lại Agent Management: %v", err)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// epochStates trả trạng thái từng hàng đợi của Agent theo epoch dạng hex.
func epochStates(t *testing.T, agentID string) map[string]int16 {
	t.Helper()
	rows, err := managementOwnerDB.QueryContext(t.Context(),
		`SELECT encode(queue_epoch, 'hex'), state FROM agent_queue_epoch WHERE agent_id = $1`, agentID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	out := map[string]int16{}
	for rows.Next() {
		var epoch string
		var state int16
		require.NoError(t, rows.Scan(&epoch, &state))
		out[epoch] = state
	}
	require.NoError(t, rows.Err())
	return out
}

// restoreStores là bộ kho riêng của một test khôi phục: Redpanda (topic nguồn
// và DLQ) và ClickHouse, để lệnh phục hồi chỉ thấy dữ liệu của test đó.
type restoreStores struct {
	bus   eventBus    // Broker riêng; Gateway của lab ghi lô lên đây.
	store *eventStore // Kho riêng; test ghi dòng như Event sink.
}

// restoreStoresSlot cho mỗi lúc một test dựng bộ kho riêng: mỗi Redpanda giữ
// một phần lớn AIO của máy (fs.aio-max-nr), nhiều broker khởi động cùng lúc
// trên máy dùng chung thì có broker không lên. Các test khác vẫn chạy song
// song.
var restoreStoresSlot = make(chan struct{}, 1)

// startRestoreStores dựng broker và kho riêng; t.Cleanup dọn cả hai rồi trả
// lượt cho test khôi phục kế tiếp.
func startRestoreStores(t *testing.T) *restoreStores {
	t.Helper()
	restoreStoresSlot <- struct{}{}
	t.Cleanup(func() { <-restoreStoresSlot }) // Chạy sau cùng: sau khi dọn broker và kho.
	bus, stop, err := startEventBroker(t.Context())
	require.NoError(t, err)
	t.Cleanup(stop)
	return &restoreStores{bus: bus, store: startEventStore(t, eventStoreOptions{})}
}

// options trả cấu hình kho cho lệnh phục hồi: broker và kho của test, không
// TLS (kho test chỉ mở HTTP), danh tính chỉ đọc edr_restore của users.d.
// agentIDs giới hạn lệnh đối soát vào Agent của test, vì các test chạy song
// song dùng chung database Agent Management.
func (r *restoreStores) options(agentIDs ...string) agentmanagement.RecoveryOptions {
	agents := make([]uuid.UUID, len(agentIDs))
	for i, id := range agentIDs {
		agents[i] = uuid.MustParse(id)
	}
	return agentmanagement.RecoveryOptions{
		KafkaBrokers:       []string{r.bus.addr},    // Broker riêng của test.
		ClickHouseURL:      r.store.httpURL,         // Giao diện HTTP của kho test.
		ClickHousePassword: r.store.restorePassword, // Mật khẩu edr_restore của kho test.
		Actor:              "test",                  // actor_id của kiểm toán.
		Agents:             agents,                  // Chỉ đối soát Agent của test.
	}
}

// admin mở client Kafka tới broker riêng; t.Cleanup đóng client.
func (r *restoreStores) admin(t *testing.T) *kgo.Client {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(r.bus.addr))
	require.NoError(t, err)
	t.Cleanup(client.Close)
	return client
}

// produce ghi một bản ghi key/value lên topic của broker riêng, như một bên
// ghi ngoài Gateway (bản ghi hỏng).
func (r *restoreStores) produce(t *testing.T, topic, key string, value []byte) {
	t.Helper()
	require.NoError(t, r.admin(t).ProduceSync(t.Context(), &kgo.Record{Topic: topic, Key: []byte(key), Value: value}).FirstErr())
}

// deleteTopic xoá topic trên broker riêng, như một kho mất topic.
func (r *restoreStores) deleteTopic(t *testing.T, topic string) {
	t.Helper()
	request := kmsg.NewPtrDeleteTopicsRequest()
	// Phiên bản cũ đọc TopicNames, từ v6 đọc Topics; đặt cả hai.
	request.TopicNames = []string{topic}
	named := kmsg.NewDeleteTopicsRequestTopic()
	named.Topic = kmsg.StringPtr(topic)
	request.Topics = append(request.Topics, named)
	request.TimeoutMillis = 10_000
	response, err := request.RequestWith(t.Context(), r.admin(t))
	require.NoError(t, err)
	require.Len(t, response.Topics, 1)
	require.Zero(t, response.Topics[0].ErrorCode)
}

// expireTopic xoá mọi bản ghi hiện có của partition 0 như khi hết thời hạn
// giữ: offset sớm nhất còn giữ dời tới high watermark.
func (r *restoreStores) expireTopic(t *testing.T, topic string) {
	t.Helper()
	client := r.admin(t)
	request := kmsg.NewPtrDeleteRecordsRequest()
	request.TimeoutMillis = 10_000
	request.Topics = []kmsg.DeleteRecordsRequestTopic{{
		// Offset -1: xoá tới high watermark.
		Topic: topic, Partitions: []kmsg.DeleteRecordsRequestTopicPartition{{Partition: 0, Offset: -1}},
	}}
	response, err := request.RequestWith(t.Context(), client)
	require.NoError(t, err)
	require.Len(t, response.Topics, 1)
	require.Len(t, response.Topics[0].Partitions, 1)
	require.Zero(t, response.Topics[0].Partitions[0].ErrorCode)
}

// createTopic tạo lại topic một partition trên broker riêng.
func (r *restoreStores) createTopic(t *testing.T, topic string) {
	t.Helper()
	request := kmsg.NewPtrCreateTopicsRequest()
	created := kmsg.NewCreateTopicsRequestTopic()
	created.Topic = topic
	created.NumPartitions = 1     // Như gói test: một partition.
	created.ReplicationFactor = 1 // Một broker.
	request.Topics = append(request.Topics, created)
	request.TimeoutMillis = 10_000
	response, err := request.RequestWith(t.Context(), r.admin(t))
	require.NoError(t, err)
	require.Len(t, response.Topics, 1)
	require.Zero(t, response.Topics[0].ErrorCode)
}

// envelopes đọc mọi RawUplinkBatch với key agentID trên topic của broker
// riêng, theo thứ tự offset.
func (r *restoreStores) envelopes(t *testing.T, topic, agentID string) []*rawv1.RawUplinkBatch {
	t.Helper()
	var out []*rawv1.RawUplinkBatch
	for _, record := range topicRecords(t, []string{r.bus.addr}, topic) {
		if string(record.Key) != agentID {
			continue
		}
		envelope := &rawv1.RawUplinkBatch{}
		require.NoError(t, proto.Unmarshal(record.Value, envelope))
		out = append(out, envelope)
	}
	return out
}

// ingest ghi vào kho các dòng Event sink sẽ ghi cho từng phần tử của các
// envelope: cùng ID (06.4 mục 2), nhóm, tên Máy, giờ nhận đầu và giờ phát
// sinh của bản ghi.
func (r *restoreStores) ingest(t *testing.T, envelopes ...*rawv1.RawUplinkBatch) {
	t.Helper()
	var rows []eventStoreRow
	for _, envelope := range envelopes {
		batch := envelope.GetBatch()
		elements, err := uplinkcontract.SplitElements(batch.GetPayload())
		require.NoError(t, err)
		epochHex := hex.EncodeToString(envelope.GetQueueEpoch())
		stream := int(batch.GetStream())
		receivedAt := time.UnixMilli(envelope.GetFirstReceivedTimeUnixMs()).UTC()
		for i, element := range elements {
			item := &uplink.TelemetryItemV1{}
			require.NoError(t, proto.Unmarshal(element, item))
			seq := batch.GetFirstSeq() + int64(i)
			row := testStoreRow(envelope.GetAgentId(), envelope.GetGroupId(), stream, seq, receivedAt)
			row.EventID = eventIDFor(envelope.GetAgentId(), epochHex, stream, seq)
			row.QueueEpoch = epochHex
			row.Hostname = envelope.GetHostname()
			row.Time = formatStoreTime(time.UnixMilli(item.GetEventTimeUnixMs()).UTC())
			rows = append(rows, row)
		}
	}
	r.store.insertAsSink(t, rows...)
}

// visible tra qua Event Search, với ảnh chụp phạm vi chặn mới lấy từ
// Agent Management bằng danh tính API Gateway, các số của Agent mà người
// dùng chỉ có nhóm group thấy được (06.1 Q50 bước 3).
//
// Trả sự kiện TELEMETRY thấy được của epoch theo số; sự kiện của epoch khác
// không tính.
func (r *restoreStores) visible(t *testing.T, l *lab, agentID string, epoch []byte, group string) map[int64]*es.EventItem {
	t.Helper()
	identity := loadInternalIdentity(t, l.internalIdentities, mtls.APIGateway)
	conn, err := grpc.NewClient(l.managementConfig.GRPCAddr, grpc.WithTransportCredentials(credentials.NewTLS(identity.ClientTLS(mtls.AgentManagement))))
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	holds, err := am.NewAgentAdministrationServiceClient(conn).GetUplinkHolds(t.Context(), &am.GetUplinkHoldsRequest{})
	require.NoError(t, err)
	srv, err := eventsearch.NewServer(r.store.httpURL, r.store.searchPassword, time.Now, 5*time.Second, nil, nil)
	require.NoError(t, err)
	now := time.Now().Truncate(time.Millisecond) // Event Search chỉ nhận cận tròn mili giây (DateTime64(3)).
	out, err := srv.ReadEvents(t.Context(), &es.ReadEventsRequest{
		Actor: &am.AdminActor{UserId: "00000000-0000-4000-8000-000000000013", Role: "read_only", Ip: "127.0.0.1", GroupIds: []string{group}},
		Holds: holds,
		Query: &es.ReadEventsRequest_Filters{Filters: &es.EventFilters{
			AgentId: agentID, TimeBasis: "received", Limit: 200,
			From: timestamppb.New(now.Add(-time.Hour)), To: timestamppb.New(now.Add(time.Minute)),
		}},
	})
	require.NoError(t, err)
	bySeq := map[string]int64{}
	epochHex := hex.EncodeToString(epoch)
	for seq := int64(1); seq <= 200; seq++ {
		bySeq[eventIDFor(agentID, epochHex, int(telemetry), seq)] = seq
	}
	visible := map[int64]*es.EventItem{}
	for _, item := range out.GetItems() {
		if seq, ok := bySeq[item.GetEventId()]; ok { // Bỏ qua sự kiện của epoch khác.
			visible[seq] = item
		}
	}
	return visible
}

// seqsOf trả các số của kết quả visible theo thứ tự tăng, để so với seqList.
func seqsOf(visible map[int64]*es.EventItem) []int64 {
	seqs := make([]int64, 0, len(visible))
	for seq := range visible {
		seqs = append(seqs, seq)
	}
	slices.Sort(seqs)
	return seqs
}

// receiveProgress là bản chụp tiến độ nhận của một Agent trong PostgreSQL:
// epoch, mốc, chỗ giữ và khoảng mất, mỗi bảng một mảng JSON các hàng.
type receiveProgress struct {
	agentID                        string
	epochs, cursors, pending, gaps string
}

// snapshotReceiveProgress chụp tiến độ nhận của agentID như bản sao lưu
// PostgreSQL tại thời điểm gọi, bằng role sở hữu schema.
func snapshotReceiveProgress(t *testing.T, agentID string) receiveProgress {
	t.Helper()
	p := receiveProgress{agentID: agentID}
	for table, dst := range map[string]*string{
		"agent_queue_epoch": &p.epochs, "agent_receive_cursor": &p.cursors,
		"agent_receive_pending": &p.pending, "agent_receive_gap": &p.gaps,
	} {
		require.NoError(t, managementOwnerDB.QueryRowContext(t.Context(),
			`SELECT coalesce(jsonb_agg(to_jsonb(r)), '[]')::text FROM `+table+` r WHERE agent_id = $1`, agentID).Scan(dst))
	}
	return p
}

// restore đưa tiến độ nhận của Agent về bản chụp, như khôi phục PostgreSQL
// từ bản sao lưu: xoá hàng hiện có rồi chép lại hàng của bản chụp, theo thứ
// tự khoá ngoại, trong một giao dịch.
func (p receiveProgress) restore(t *testing.T) {
	t.Helper()
	tx, err := managementOwnerDB.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	for _, table := range []string{"agent_receive_gap", "agent_receive_pending", "agent_receive_cursor", "agent_queue_epoch"} {
		_, err := tx.ExecContext(t.Context(), `DELETE FROM `+table+` WHERE agent_id = $1`, p.agentID)
		require.NoError(t, err)
	}
	for _, step := range []struct{ table, rows, overriding string }{
		{"agent_queue_epoch", p.epochs, ""},
		{"agent_receive_cursor", p.cursors, ""},
		{"agent_receive_pending", p.pending, ""},
		{"agent_receive_gap", p.gaps, "OVERRIDING SYSTEM VALUE"}, // gap_id là cột identity.
	} {
		_, err := tx.ExecContext(t.Context(), `INSERT INTO `+step.table+` `+step.overriding+`
			SELECT * FROM jsonb_populate_recordset(NULL::`+step.table+`, $1::jsonb)`, step.rows)
		require.NoError(t, err)
	}
	require.NoError(t, tx.Commit())
}

// topicRecords đọc mọi bản ghi còn giữ trên partition 0 của topic (gói test
// tạo mỗi topic một partition), đọc thẳng không vào consumer group.
func topicRecords(t *testing.T, brokers []string, topic string) []*kgo.Record {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...),
		kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{topic: {0: kgo.NewOffset().AtStart()}}))
	require.NoError(t, err)
	defer client.Close()
	end := topicEnd(t, ctx, client, topic)
	var out []*kgo.Record
	for next := int64(-1); next < end-1; {
		fetches := client.PollFetches(ctx)
		require.NoError(t, ctx.Err(), "đọc %s tới offset %d", topic, end)
		fetches.EachError(func(topic string, partition int32, err error) {
			t.Fatalf("đọc %s/%d: %v", topic, partition, err)
		})
		fetches.EachRecord(func(record *kgo.Record) {
			next = record.Offset
			if record.Offset < end {
				out = append(out, record)
			}
		})
	}
	return out
}
