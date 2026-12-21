package integration

import (
	"bytes"
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentgateway"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Giới hạn lô ở Gateway (ticket 04 Phase 2; kế hoạch Q12; 06.1 "Trình tự
// ghi lô" bước 1): thử đúng trần và vượt từng trần một bản ghi hoặc một
// byte. Lô vượt trần nhận INVALID_BATCH, phiên vẫn mở, không có gì lên bus
// và không có chỗ giữ: gửi lại cùng các số với nội dung khác vẫn được nhận
// (nếu đã giữ chỗ thì sẽ là SEQ_CONFLICT). Hai trần được kiểm trước khi giải
// mã payload: lô vượt trần mang phiên bản payload chưa hỗ trợ và byte rác
// vẫn nhận INVALID_BATCH chứ không phải UNSUPPORTED_VERSION.
func TestGatewayChecksBatchLimitsBeforeDecoding(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	session := openSession(t, l, id, st)
	limit := int64(uplinkcontract.MaxBatchRecords)

	// Vượt trần số bản ghi một bản ghi; nội dung lấy từ dãy khác (1001…)
	// để lần gửi đúng trần sau đó mang nội dung khác cho cùng các số.
	over := telemetryItems(t, 1001, 1001+limit)
	requireReject(t, sendRawBatch(t, session, 1, uint32(len(over)), uplinkcontract.TelemetryPayloadV1, uplinkcontract.JoinElements(over)), // #nosec G115 -- 257
		uplink.RejectCode_REJECT_CODE_INVALID_BATCH, 1)
	exact := telemetryItems(t, 1, limit)
	requireAck(t, sendRawBatch(t, session, 1, uint32(len(exact)), uplinkcontract.TelemetryPayloadV1, uplinkcontract.JoinElements(exact)), limit) // #nosec G115 -- 256

	// Vượt trần byte một byte với lô một phần tử, rồi đúng trần cho cùng số.
	tooBig := itemWithPayloadSize(t, "lon-qua", uplinkcontract.MaxBatchPayloadBytes+1)
	requireReject(t, sendRawBatch(t, session, limit+1, 1, uplinkcontract.TelemetryPayloadV1, uplinkcontract.JoinElements([][]byte{tooBig})),
		uplink.RejectCode_REJECT_CODE_INVALID_BATCH, limit+1)
	fits := itemWithPayloadSize(t, "vua-tran", uplinkcontract.MaxBatchPayloadBytes)
	requireAck(t, sendRawBatch(t, session, limit+1, 1, uplinkcontract.TelemetryPayloadV1, uplinkcontract.JoinElements([][]byte{fits})), limit+1)

	// Hai trần kiểm trước phiên bản và trước giải mã: payload_version chưa
	// hỗ trợ kèm byte rác, vượt từng trần, vẫn là INVALID_BATCH. Lô cùng
	// kiểu nhưng trong trần thì mới tới bước phiên bản.
	const unknownVersion = uplinkcontract.TelemetryPayloadV1 + 1
	garbage := bytes.Repeat([]byte{0xff}, 16)
	requireReject(t, sendRawBatch(t, session, limit+2, uint32(limit+1), unknownVersion, garbage), // #nosec G115 -- 257
		uplink.RejectCode_REJECT_CODE_INVALID_BATCH, limit+2)
	requireReject(t, sendRawBatch(t, session, limit+2, 1, unknownVersion, bytes.Repeat([]byte{0xff}, uplinkcontract.MaxBatchPayloadBytes+1)),
		uplink.RejectCode_REJECT_CODE_INVALID_BATCH, limit+2)
	requireReject(t, sendRawBatch(t, session, limit+2, 1, unknownVersion, garbage),
		uplink.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION, limit+2)

	// Trên bus chỉ có hai lô đã Ack, với đúng byte đã gửi; lô bị từ chối
	// không để lại gì.
	envelopes := rawEnvelopes(t, id.AgentID)
	require.Len(t, envelopes, 2)
	require.EqualValues(t, 1, envelopes[0].GetBatch().GetFirstSeq())
	got, err := uplinkcontract.SplitElements(envelopes[0].GetBatch().GetPayload())
	require.NoError(t, err)
	require.Equal(t, exact, got)
	require.Equal(t, limit+1, envelopes[1].GetBatch().GetFirstSeq())
	require.Len(t, envelopes[1].GetBatch().GetPayload(), uplinkcontract.MaxBatchPayloadBytes)
}

// Trần frame ở Gateway (lượt sửa cuối Phase 2 mục 5; 06.1 bảng "Lỗi và
// hành vi reconnect": frame quá lớn nhận SessionClosed PROTOCOL_ERROR). Lô
// vượt trần payload nhưng frame còn trong uplinkcontract.MaxFrameBytes vẫn
// tới bước kiểm lô và nhận INVALID_BATCH, phiên vẫn mở. Frame dài hơn trần
// làm Gateway đóng phiên bằng PROTOCOL_ERROR, không kèm retry_after_ms (lỗi
// phần mềm của Agent, không nối lại), thay vì lỗi gRPC thô. Frame vượt cả
// trần đọc của gRPC ở Gateway (1 MiB) bị từ chối trước khi cấp phát bằng
// status RESOURCE_EXHAUSTED: grpc-go tự kết thúc stream khi đọc lỗi nên
// Gateway không gửi được SessionClosed.
func TestGatewayClosesSessionForOversizedFrame(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	session := openSession(t, l, id, st)

	// Payload kém trần frame 1 KiB: frame (cộng vài chục byte của các trường
	// khác) vẫn trong trần nên Gateway đọc được và từ chối theo trần payload.
	nearFrame := bytes.Repeat([]byte{0xff}, uplinkcontract.MaxFrameBytes-1024)
	requireReject(t, sendRawBatch(t, session, 1, 1, uplinkcontract.TelemetryPayloadV1, nearFrame),
		uplink.RejectCode_REJECT_CODE_INVALID_BATCH, 1)

	// Payload một mình đã dài hơn trần frame.
	_, err := session.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_Batch{Batch: &uplink.UplinkBatch{
		Stream: uplink.Stream_STREAM_TELEMETRY, FirstSeq: 1, Count: 1,
		PayloadVersion: uplinkcontract.TelemetryPayloadV1,
		Payload:        bytes.Repeat([]byte{0xff}, uplinkcontract.MaxFrameBytes+1),
	}}})
	var closed *agentsim.SessionClosedError
	require.ErrorAs(t, err, &closed, "frame quá trần phải nhận SessionClosed, không phải lỗi gRPC: %v", err)
	require.Equal(t, uplink.CloseReason_CLOSE_REASON_PROTOCOL_ERROR, closed.Reason)
	require.Zero(t, closed.RetryAfter, "lỗi phần mềm của Agent: không mời nối lại")

	// Phiên mới; frame 2 MiB: trên trần đọc 1 MiB của Gateway, dưới mặc định
	// 4 MiB của gRPC, nên ca này chỉ đạt khi Gateway thật sự đặt trần đọc.
	session = openSession(t, l, id, st)
	_, err = session.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_Batch{Batch: &uplink.UplinkBatch{
		Stream: uplink.Stream_STREAM_TELEMETRY, FirstSeq: 1, Count: 1,
		PayloadVersion: uplinkcontract.TelemetryPayloadV1,
		Payload:        bytes.Repeat([]byte{0xff}, 4*uplinkcontract.MaxFrameBytes),
	}}})
	require.Equal(t, codes.ResourceExhausted, status.Code(err), "frame vượt trần đọc: %v", err)
	require.Empty(t, rawEnvelopes(t, id.AgentID), "không lô nào lên bus")
}

// sendRawBatch gửi một lô telemetry dựng tay trên phiên đang mở và chờ trả
// lời, để test chọn từng trường (count, payload_version, payload) mà agent
// giả lập không bao giờ tạo sai.
//
// Tham số:
//   - t:       test đang chạy.
//   - session: phiên đã nhận HelloResult.
//   - first:   first_seq của lô.
//   - count:   count khai báo, có thể khác số phần tử thật.
//   - version: payload_version.
//   - payload: byte payload gửi nguyên văn.
//
// Trả frame Gateway trả (Ack hoặc Reject); test dừng khi phiên lỗi.
func sendRawBatch(t *testing.T, session *agentsim.Session, first int64, count, version uint32, payload []byte) *uplink.GatewayFrame {
	t.Helper()
	reply, err := session.Send(&uplink.AgentFrame{Body: &uplink.AgentFrame_Batch{Batch: &uplink.UplinkBatch{
		Stream:         uplink.Stream_STREAM_TELEMETRY,
		FirstSeq:       first,
		Count:          count,
		PayloadVersion: version,
		Payload:        payload,
	}}})
	require.NoError(t, err)
	return reply
}

// requireReject kiểm reply là Reject của luồng telemetry, lô first, mã code.
func requireReject(t *testing.T, reply *uplink.GatewayFrame, code uplink.RejectCode, first int64) {
	t.Helper()
	reject := reply.GetReject()
	require.NotNil(t, reject, "trả %v, mong đợi Reject %s", reply, code)
	require.Equal(t, code, reject.GetCode())
	require.Equal(t, uplink.Stream_STREAM_TELEMETRY, reject.GetStream())
	require.Equal(t, first, reject.GetFirstSeq())
}

// itemWithPayloadSize dựng một bản ghi đăng nhập hợp lệ mà payload của lô
// chỉ chứa nó (gồm cả tag và độ dài bao ngoài, như agent giả lập ghép) dài
// đúng size byte, bằng cách độn tên tài khoản.
//
// Tham số:
//   - t:      test đang chạy.
//   - marker: đầu tên tài khoản, để hai bản ghi cùng cỡ có nội dung khác nhau.
//   - size:   độ dài payload mong muốn, cỡ hàng trăm KiB.
//
// Trả byte TelemetryItemV1 đã mã hoá.
func itemWithPayloadSize(t *testing.T, marker string, size int) []byte {
	t.Helper()
	pad := size
	for range 8 {
		item, err := proto.Marshal(&uplink.TelemetryItemV1{
			EventTimeUnixMs: 1, // Giờ phát sinh bất kỳ; Gateway không đọc.
			Body: &uplink.TelemetryItemV1_Authentication{Authentication: &uplink.AuthenticationV1{
				Operation: uplink.AuthenticationV1_OPERATION_LOGON,
				Outcome:   uplink.AuthenticationV1_OUTCOME_FAILURE,
				Account:   marker + string(bytes.Repeat([]byte{'a'}, pad)), // Phần độn chỉnh độ dài.
			}},
		})
		require.NoError(t, err)
		got := len(uplinkcontract.JoinElements([][]byte{item}))
		if got == size {
			return item
		}
		pad -= got - size
	}
	t.Fatalf("không dựng được bản ghi có payload %d byte", size)
	return nil
}

// Agent giả lập chia lô theo hai trần (kế hoạch Q12). Hàng đợi có 257 bản
// ghi nhỏ rồi ba bản ghi mà lô một phần tử của mỗi bản dài đúng 128 KiB. Lô
// đầu dừng ở trần 256 bản ghi; lô hai là bản ghi nhỏ cuối cùng với bản 128
// KiB đầu tiên (thêm bản sau sẽ vượt trần byte); lô ba là hai bản 128 KiB,
// đúng 256 KiB. Mỗi luồng chỉ có một lô chờ Ack (kế hoạch Q22): khi Gateway
// ghi lô sau lên bus, Agent đã nhận Ack của lô trước và bỏ các bản ghi đó
// khỏi hàng đợi.
func TestSimulatorSplitsBatchesAtLimits(t *testing.T) {
	t.Parallel()
	var st *agentsim.State
	var ackedAtWrite []int64 // Mốc Agent đã lưu lúc Gateway ghi từng lô.
	l := startLabWith(t, labOptions{rawWriter: func(real agentgateway.RawBatchWriter) agentgateway.RawBatchWriter {
		return observingWriter{real: real, observe: func() {
			progress, err := st.Progress(context.Background(), uplink.Stream_STREAM_TELEMETRY)
			require.NoError(t, err)
			ackedAtWrite = append(ackedAtWrite, progress.AckedSeq)
		}}
	}})
	var id agentsim.Identity
	id, st = enrolledAgent(t, l, l.createToken(t, 1))
	limit := int64(uplinkcontract.MaxBatchRecords)
	small := telemetryItems(t, 1, limit+1)
	enqueueTelemetry(t, st, small)
	half := uplinkcontract.MaxBatchPayloadBytes / 2
	large := [][]byte{itemWithPayloadSize(t, "a", half), itemWithPayloadSize(t, "b", half), itemWithPayloadSize(t, "c", half)}
	enqueueTelemetry(t, st, large)

	// Đồng hồ ảo: nhịp gửi bù (2,56 giây trước lô hai) không chờ thật.
	cfg := l.simConfig("")
	cfg.Clock = newVirtualClock()
	session, err := agentsim.OpenSession(t.Context(), cfg, id, st)
	require.NoError(t, err)
	defer session.Close()
	flushed, err := session.Flush(t.Context())
	require.NoError(t, err)
	require.Equal(t, agentsim.FlushResult{Batches: 3, Acked: limit + 4, AckedSeq: limit + 4}, flushed)

	envelopes := rawEnvelopes(t, id.AgentID)
	require.Len(t, envelopes, 3)
	for i, want := range []struct {
		first int64
		count uint32
	}{{1, uint32(limit)}, {limit + 1, 2}, {limit + 3, 2}} { // #nosec G115 -- 256
		batch := envelopes[i].GetBatch()
		require.Equal(t, want.first, batch.GetFirstSeq(), "lô %d", i)
		require.Equal(t, want.count, batch.GetCount(), "lô %d", i)
		require.LessOrEqual(t, len(batch.GetPayload()), uplinkcontract.MaxBatchPayloadBytes, "lô %d", i)
	}
	require.Len(t, envelopes[2].GetBatch().GetPayload(), uplinkcontract.MaxBatchPayloadBytes, "hai bản ghi 128 KiB vừa đúng trần")
	require.Equal(t, []int64{0, limit, limit + 2}, ackedAtWrite, "lô sau chỉ gửi khi lô trước đã Ack")
}

// observingWriter gọi observe ngay trước mỗi lần ghi bus rồi chuyển xuống bộ
// ghi thật, để test chụp trạng thái phía Agent đúng lúc Gateway đang xử lý
// một lô (Agent đang chờ trả lời của lô đó).
type observingWriter struct {
	real    agentgateway.RawBatchWriter // Bộ ghi Kafka thật của lab.
	observe func()                      // Chạy trước khi ghi; test tự đồng bộ.
}

// WriteRawBatches hiện thực agentgateway.RawBatchWriter: observe rồi ghi thật.
func (w observingWriter) WriteRawBatches(ctx context.Context, envelopes []*rawv1.RawUplinkBatch) error {
	w.observe()
	return w.real.WriteRawBatches(ctx, envelopes)
}

// Bản ghi đơn quá lớn (kế hoạch Q47; 06.1 "Hàng đợi simulator"): trước khi
// cấp số, simulator đo payload của lô chỉ chứa bản ghi đó. Vượt 256 KiB một
// byte thì từ chối, không cấp số, hàng đợi giữ nguyên và bộ đếm lỗi của đúng
// loại dữ liệu (luồng telemetry) tăng một. Bản ghi vừa đúng 256 KiB nhận số
// kế tiếp liền mạch và được Gateway nhận trong lô của riêng nó.
func TestSimulatorRejectsOversizedRecordBeforeNumbering(t *testing.T) {
	t.Parallel()
	l := startLab(t)
	id, st := enrolledAgent(t, l, l.createToken(t, 1))
	ctx := t.Context()
	telemetry := uplink.Stream_STREAM_TELEMETRY
	enqueueTelemetry(t, st, telemetryItems(t, 1, 2))

	tooBig := itemWithPayloadSize(t, "lon-qua", uplinkcontract.MaxBatchPayloadBytes+1)
	_, _, err := st.Enqueue(ctx, telemetry, [][]byte{tooBig})
	var tooLarge *agentsim.RecordTooLargeError
	require.ErrorAs(t, err, &tooLarge)
	require.Equal(t, telemetry, tooLarge.Stream)
	require.Equal(t, uplinkcontract.MaxBatchPayloadBytes+1, tooLarge.PayloadBytes)
	progress, err := st.Progress(ctx, telemetry)
	require.NoError(t, err)
	require.Equal(t, agentsim.StreamProgress{LastSeq: 2}, progress, "không cấp số cho bản ghi bị từ chối")
	requireRejectedRecords(t, st, telemetry, 1)
	requireRejectedRecords(t, st, uplink.Stream_STREAM_ALERT, 0)

	fits := itemWithPayloadSize(t, "vua-tran", uplinkcontract.MaxBatchPayloadBytes)
	first, last, err := st.Enqueue(ctx, telemetry, [][]byte{fits})
	require.NoError(t, err)
	require.Equal(t, [2]int64{3, 3}, [2]int64{first, last}, "số kế tiếp liền mạch")
	session := openSession(t, l, id, st)
	flushed, err := session.Flush(ctx)
	require.NoError(t, err)
	require.Equal(t, agentsim.FlushResult{Batches: 2, Acked: 3, AckedSeq: 3}, flushed)
	envelopes := rawEnvelopes(t, id.AgentID)
	require.Len(t, envelopes, 2)
	require.EqualValues(t, 3, envelopes[1].GetBatch().GetFirstSeq())
	require.Len(t, envelopes[1].GetBatch().GetPayload(), uplinkcontract.MaxBatchPayloadBytes)
	requireRejectedRecords(t, st, telemetry, 1)
}

// requireRejectedRecords kiểm bộ đếm bản ghi bị từ chối vì quá lớn của luồng.
func requireRejectedRecords(t *testing.T, st *agentsim.State, stream uplink.Stream, want int64) {
	t.Helper()
	got, err := st.RejectedRecords(t.Context(), stream, agentsim.RejectTooLarge)
	require.NoError(t, err)
	require.Equal(t, want, got, "bộ đếm bản ghi quá lớn của luồng %s", stream)
}
