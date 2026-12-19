package integration

import (
	"bytes"
	"context"
	"encoding/hex"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/agentmanagement"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/receivecursorcontract"
)

// Nâng cấp Phase 1 lên Phase 2 (Q14, ADR 0010): mốc Phase 1 trong database
// của Gateway được chép sang Agent Management bằng hai lệnh, mỗi lệnh dùng
// role migration của database mình (không đọc chéo database). Tài liệu bị
// cắt giữa chừng thì không ghi gì; chạy lại chép đủ; HelloResult báo mốc
// Phase 1 và Agent gửi tiếp; chạy lại lần nữa giữ mốc đã tiến; dữ liệu lệch
// thì dừng và giữ nguyên dữ liệu.
//
// Không chạy song song: lệnh export đọc cả bảng mốc cũ, chỉ bài này ghi bảng đó.
func TestPhase1ReceiveCursorUpgrade(t *testing.T) {
	ctx := t.Context()
	l := startLab(t)
	token := l.createToken(t, 2)
	idA, stA := enrolledAgent(t, l, token)
	idB, stB := enrolledAgent(t, l, token)
	// Gateway Phase 1 đã nhận 1–3 của A; B mới mở phiên, chưa gửi gì.
	seedPhase1Cursors(t, idA.AgentID, queueEpochOf(t, stA), 3)
	seedPhase1Cursors(t, idB.AgentID, queueEpochOf(t, stB), 0)

	var exported bytes.Buffer
	require.NoError(t, agentgateway.ExportReceiveCursors(ctx, gatewayOwnerDB, &exported))
	document := exported.Bytes()

	// Chép đứt giữa chừng: tài liệu bị cắt, không ghi hàng nào.
	_, err := agentmanagement.ImportReceiveCursors(ctx, managementOwnerDB, bytes.NewReader(document[:len(document)/2]))
	require.Error(t, err)
	require.Zero(t, receiveRows(t, idA.AgentID, idB.AgentID), "lần chép đứt đã ghi")

	result, err := agentmanagement.ImportReceiveCursors(ctx, managementOwnerDB, bytes.NewReader(document))
	require.NoError(t, err)
	require.Equal(t, agentmanagement.ImportResult{Agents: 2, Inserted: 10}, result)

	// Agent giả lập còn 1–6 trong hàng đợi (chưa từng gửi trong bài này):
	// HelloResult báo mốc 3 chép từ Phase 1 nên nó bỏ 1–3 và gửi 4–6.
	enqueueKT05(t, stA)
	enqueueKT05(t, stA)
	session := openSession(t, l, idA, stA)
	received, _ := agentsim.ReceivedOf(session.Hello, uplink.Stream_STREAM_TELEMETRY)
	require.EqualValues(t, 3, received)
	flushed, err := session.Flush(ctx)
	require.NoError(t, err)
	require.Equal(t, agentsim.FlushResult{Batches: 1, Acked: 3, AckedSeq: 6}, flushed)
	session.Close()

	// Chạy lại sau khi Gateway mới đã nhận thêm: giữ mốc 6, không ghi đè 3.
	result, err = agentmanagement.ImportReceiveCursors(ctx, managementOwnerDB, bytes.NewReader(document))
	require.NoError(t, err)
	require.Equal(t, agentmanagement.ImportResult{Agents: 2, Kept: 10}, result)
	require.EqualValues(t, 6, helloTelemetry(t, l, idA, stA))

	// Dữ liệu lệch thì dừng cả lần chép và giữ nguyên Agent Management.
	cursors, err := receivecursorcontract.Decode(bytes.NewReader(document))
	require.NoError(t, err)
	mutate := func(change func([]receivecursorcontract.Cursor) []receivecursorcontract.Cursor) []byte {
		t.Helper()
		changed := change(append([]receivecursorcontract.Cursor(nil), cursors...))
		var out bytes.Buffer
		require.NoError(t, receivecursorcontract.Encode(&out, changed))
		return out.Bytes()
	}
	isB := func(c receivecursorcontract.Cursor) bool { return c.AgentID == idB.AgentID }
	for name, bad := range map[string][]byte{
		"B mang epoch khác": mutate(func(cs []receivecursorcontract.Cursor) []receivecursorcontract.Cursor {
			other := hex.EncodeToString(newQueueEpoch())
			for i := range cs {
				if isB(cs[i]) {
					cs[i].QueueEpoch = other
				}
			}
			return cs
		}),
		"mốc chép của B cao hơn mốc đang có": mutate(func(cs []receivecursorcontract.Cursor) []receivecursorcontract.Cursor {
			for i := range cs {
				if isB(cs[i]) && cs[i].Stream == int16(uplink.Stream_STREAM_TELEMETRY) {
					cs[i].AckedSeq = 9
				}
			}
			return cs
		}),
		"Agent không có ở Agent Management": mutate(func(cs []receivecursorcontract.Cursor) []receivecursorcontract.Cursor {
			ghost := cs[0]
			ghost.AgentID = uuid.NewString()
			return append(cs, ghost)
		}),
	} {
		_, err := agentmanagement.ImportReceiveCursors(ctx, managementOwnerDB, bytes.NewReader(bad))
		require.Error(t, err, name)
	}
	require.EqualValues(t, 6, helloTelemetry(t, l, idA, stA))
	require.EqualValues(t, 0, helloTelemetry(t, l, idB, stB)) // Cùng epoch cũ, không bị coi là hàng đợi khác.
	// Hai epoch và mười mốc như sau lần chép đủ: lần chép lệch không ghi thêm.
	require.Equal(t, 12, receiveRows(t, idA.AgentID, idB.AgentID))
}

// seedPhase1Cursors ghi năm hàng mốc như Gateway Phase 1 tạo lúc Hello đầu
// (mọi luồng cùng epoch, mốc 0) rồi dời mốc telemetry tới telemetry.
//
// Tham số:
//   - agentID: Agent đã đăng ký ở Agent Management.
//   - epoch:   queue_epoch của máy giả lập.
//   - telemetry: mốc telemetry Phase 1 đã Ack.
func seedPhase1Cursors(t *testing.T, agentID string, epoch []byte, telemetry int64) {
	t.Helper()
	for stream := int16(1); stream <= 5; stream++ {
		acked := int64(0)
		if stream == int16(uplink.Stream_STREAM_TELEMETRY) {
			acked = telemetry
		}
		_, err := gatewayOwnerDB.ExecContext(context.Background(), `
			INSERT INTO agent_receive_cursor (agent_id, stream, queue_epoch, acked_seq) VALUES ($1, $2, $3, $4)`,
			agentID, stream, epoch, acked)
		require.NoError(t, err)
	}
	t.Cleanup(func() {
		_, _ = gatewayOwnerDB.ExecContext(context.Background(), `DELETE FROM agent_receive_cursor WHERE agent_id = $1`, agentID)
	})
}

// receiveRows đếm hàng epoch và mốc của các Agent ở Agent Management, để
// kiểm lần chép lỗi không ghi gì. Chưa có interface đọc bảng tiến độ mà không
// mở phiên (mở phiên tự tạo mốc), nên đọc bằng role migration.
func receiveRows(t *testing.T, agentIDs ...string) int {
	t.Helper()
	var n int
	require.NoError(t, managementOwnerDB.QueryRowContext(context.Background(), `
		SELECT (SELECT count(*) FROM agent_queue_epoch WHERE agent_id = ANY($1::uuid[]))
		     + (SELECT count(*) FROM agent_receive_cursor WHERE agent_id = ANY($1::uuid[]))`, agentIDs).Scan(&n))
	return n
}
