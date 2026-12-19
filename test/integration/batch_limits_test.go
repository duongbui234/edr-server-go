package integration

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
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
