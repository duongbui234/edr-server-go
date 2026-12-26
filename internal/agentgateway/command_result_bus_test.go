package agentgateway

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	am "github.com/duongbui234/edr-server-go/gen/edr/internalapi/agentmanagement/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/agentcommandcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// resultRecorder là CommandResultWriter giả: nhớ mọi bản tin đã ghi, hoặc giả
// broker lỗi khi fail được đặt.
type resultRecorder struct {
	mu      sync.Mutex
	fail    error
	written []*am.AgentCommandResult
}

// WriteCommandResults nhớ results, hoặc trả fail mà không nhớ gì.
func (r *resultRecorder) WriteCommandResults(_ context.Context, results []*am.AgentCommandResult) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fail != nil {
		return r.fail
	}
	r.written = append(r.written, results...)
	return nil
}

// withResults gắn writer vào Options của khung thử.
func withResults(writer CommandResultWriter) func(*Options) {
	return func(opts *Options) { opts.CommandResultWriter = writer }
}

// resultFrame dựng một lô COMMAND_RESULT từ số first.
//
// Tham số:
//   - first:   số của phần tử đầu.
//   - version: payload_version ghi trong lô.
//   - count:   count khai báo; có thể cố ý lệch với items.
//   - items:   ảnh chụp lệnh.
func resultFrame(t *testing.T, first int64, version, count uint32, items ...*uplink.CommandResultItemV1) *uplink.AgentFrame {
	t.Helper()
	payload, err := proto.Marshal(&uplink.CommandResultBatchV1{Results: items})
	require.NoError(t, err)
	return &uplink.AgentFrame{Body: &uplink.AgentFrame_Batch{Batch: &uplink.UplinkBatch{
		Stream: uplink.Stream_STREAM_COMMAND_RESULT, FirstSeq: first, Count: count, PayloadVersion: version, Payload: payload,
	}}}
}

// results dựng n ảnh chụp "đang chạy" của cùng một lệnh.
func results(n int) []*uplink.CommandResultItemV1 {
	items := make([]*uplink.CommandResultItemV1, n)
	for i := range items {
		items[i] = &uplink.CommandResultItemV1{CommandId: "c1", State: uplink.CommandState_COMMAND_STATE_RUNNING}
	}
	return items
}

// Mỗi ảnh chụp thành một bản tin mang danh tính từ chứng chỉ, số gốc và giờ giữ
// chỗ, ghi xong mới chốt mốc và Ack (LLD 9.3 mục 3 bước 8). Gateway chỉ kiểm cấu
// trúc: mã lệnh sai dạng, trạng thái lạ và detail không phải UTF-8 vẫn đi qua,
// vì từ chối lô làm Agent dừng cả luồng (mục 6.4).
func TestCommandResultsAreWrittenBeforeAck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		writer := &resultRecorder{}
		h := startHarness(t, &fakeManagement{}, withResults(writer))
		installID := uuid.NewString()
		// Agent Windows hay viết GUID chữ hoa; bên đọc chỉ nhận dạng chuẩn.
		hello := scanSupport()
		hello.InstallId = strings.ToUpper(installID)
		agent := h.connect(t, "", hello)

		items := []*uplink.CommandResultItemV1{
			{CommandId: "không phải UUID", State: 99, Detail: []byte{0xff, 0x00}},
			{CommandId: uuid.NewString(), State: uplink.CommandState_COMMAND_STATE_SUCCEEDED,
				Result: &uplink.CommandResultItemV1_Scan{Scan: &uplink.ScanCommandResult{ScanId: "s1", NumFiles: 48213, NumDetections: 1}}},
		}
		agent.send(t, resultFrame(t, 7, uplinkcontract.CommandResultPayloadV1, 2, items...))
		ack := agent.frames()[1].GetAck().GetReceived()
		require.Equal(t, uplink.Stream_STREAM_COMMAND_RESULT, ack.GetStream())
		require.EqualValues(t, 8, ack.GetAckedSeq())
		require.Equal(t, 1, h.management.commits)

		require.Len(t, writer.written, 2)
		for i, got := range writer.written {
			require.NoError(t, agentcommandcontract.Validate(got))
			require.Equal(t, agent.id, got.GetSession().GetAgentId())
			require.Equal(t, installID, got.GetInstallId())
			require.EqualValues(t, 7+i, got.GetRecordSeq())
			require.EqualValues(t, harnessReceivedAt, got.GetReceivedAtUnixMs())
			require.True(t, proto.Equal(items[i], got.GetResult()), "bản tin %d: %v", i, got)
		}
	})
}

// Các lô Gateway không nhận. Không lô nào được chốt mốc, nên Agent còn giữ bản ghi.
func TestCommandResultBatchRejections(t *testing.T) {
	tests := []struct {
		name    string
		writer  CommandResultWriter
		version uint32
		count   uint32
		want    uplink.RejectCode
	}{
		{"Gateway không có chỗ ghi", nil, uplinkcontract.CommandResultPayloadV1, 1, uplink.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION},
		{"phiên bản payload lạ", &resultRecorder{}, uplinkcontract.CommandResultPayloadV1 + 1, 1, uplink.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION},
		{"count khác số phần tử", &resultRecorder{}, uplinkcontract.CommandResultPayloadV1, 2, uplink.RejectCode_REJECT_CODE_INVALID_BATCH},
		{"broker không xác nhận", &resultRecorder{fail: errors.New("broker dừng")}, uplinkcontract.CommandResultPayloadV1, 1, uplink.RejectCode_REJECT_CODE_RETRY_LATER},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := startHarness(t, &fakeManagement{}, withResults(tt.writer))
				agent := h.connect(t, "", scanSupport())
				agent.send(t, resultFrame(t, 1, tt.version, tt.count, results(1)...))
				require.Equal(t, tt.want, agent.frames()[1].GetReject().GetCode())
				require.True(t, agent.open())
				require.Zero(t, h.management.commits)
			})
		})
	}
}
