package agentgateway

import (
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/contract/uplinkcontract"
)

// Bản kê cách ly đi lô riêng có payload_version 2 (LLD 9.4 mục 8.1). Gateway phải từ chối phiên bản nó chưa biết
// bằng UNSUPPORTED_VERSION: INVALID_BATCH làm Agent dừng cả luồng SCAN.
func TestInventoryTravelsInItsOwnBatchVersion(t *testing.T) {
	inventory := &scanv1.ScanItemV1{EventTimeUnixMs: 1, Body: &scanv1.ScanItemV1_QuarantineInventory{
		QuarantineInventory: &scanv1.QuarantineInventoryV1{InventoryId: "i", Part: 1, PartCount: 1},
	}}
	event := &scanv1.ScanItemV1{EventTimeUnixMs: 1, Body: &scanv1.ScanItemV1_QuarantineEvent{
		QuarantineEvent: &scanv1.QuarantineEvent{ItemId: "q"},
	}}
	// Tin gỡ (LLD 9.7 mục 5.1) đi cùng lô với mọi sự kiện khác, nên phải nhận được ở phiên bản 1.
	uninstall := &scanv1.ScanItemV1{EventTimeUnixMs: 1, Body: &scanv1.ScanItemV1_UninstallEvent{
		UninstallEvent: &scanv1.UninstallEvent{CodeExpiresAtUnixMs: 1_799_000_040_000, CodeVersion: 1},
	}}
	const ok = uplinkv1.RejectCode_REJECT_CODE_UNSPECIFIED
	for _, tt := range []struct {
		name    string
		version uint32
		items   []*scanv1.ScanItemV1
		want    uplinkv1.RejectCode
	}{
		{"sự kiện ở phiên bản 1", uplinkcontract.ScanPayloadV1, []*scanv1.ScanItemV1{event}, ok},
		{"tin gỡ cùng lô với sự kiện khác", uplinkcontract.ScanPayloadV1, []*scanv1.ScanItemV1{event, uninstall}, ok},
		{"tin gỡ thiếu giờ hết hạn, để Agent Management xét", uplinkcontract.ScanPayloadV1, []*scanv1.ScanItemV1{{Body: &scanv1.ScanItemV1_UninstallEvent{UninstallEvent: &scanv1.UninstallEvent{}}}}, ok},
		{"tin gỡ lẫn vào phiên bản 2", uplinkcontract.ScanPayloadV2, []*scanv1.ScanItemV1{uninstall}, uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH},
		{"bản kê ở phiên bản 2", uplinkcontract.ScanPayloadV2, []*scanv1.ScanItemV1{inventory, inventory}, ok},
		{"sự kiện lẫn vào phiên bản 2", uplinkcontract.ScanPayloadV2, []*scanv1.ScanItemV1{inventory, event}, uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH},
		{"phần tử không có nội dung", uplinkcontract.ScanPayloadV2, []*scanv1.ScanItemV1{{EventTimeUnixMs: 1}}, uplinkv1.RejectCode_REJECT_CODE_INVALID_BATCH},
		{"phiên bản chưa biết", 3, []*scanv1.ScanItemV1{inventory}, uplinkv1.RejectCode_REJECT_CODE_UNSUPPORTED_VERSION},
	} {
		t.Run(tt.name, func(t *testing.T) {
			payload, err := proto.Marshal(&scanv1.ScanBatchV1{Events: tt.items})
			require.NoError(t, err)
			require.Equal(t, tt.want, checkBatch(&uplinkv1.UplinkBatch{
				Stream: uplinkv1.Stream_STREAM_SCAN, FirstSeq: 1, Count: uint32(len(tt.items)), // #nosec G115 -- vài phần tử
				PayloadVersion: tt.version, Payload: payload,
			}))
		})
	}
}

// Một Agent gửi dồn luồng SCAN thì phần quá 600 bản ghi mỗi phút bị hẹn lại, còn luồng khác của nó và mọi Agent khác vẫn
// chạy: consumer của agent.scan ghi từng bản ghi vào PostgreSQL, nên không có trần thì danh sách cách ly của mọi Máy đứng
// theo (LLD 9.4 mục 5.4).
func TestScanFloodIsThrottledPerAgent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startHarness(t, &fakeManagement{}, withResults(&resultRecorder{}))
		scan := func(first int64) *uplinkv1.AgentFrame {
			items := make([]*scanv1.ScanItemV1, 256)
			for i := range items {
				items[i] = &scanv1.ScanItemV1{EventTimeUnixMs: 1, Body: &scanv1.ScanItemV1_QuarantineEvent{QuarantineEvent: &scanv1.QuarantineEvent{ItemId: "q"}}}
			}
			payload, err := proto.Marshal(&scanv1.ScanBatchV1{Events: items})
			require.NoError(t, err)
			return &uplinkv1.AgentFrame{Body: &uplinkv1.AgentFrame_Batch{Batch: &uplinkv1.UplinkBatch{
				Stream: uplinkv1.Stream_STREAM_SCAN, FirstSeq: first, Count: 256, PayloadVersion: uplinkcontract.ScanPayloadV1, Payload: payload,
			}}}
		}
		flooder := h.connect(t, "", scanSupport())
		for _, first := range []int64{1, 257, 513} {
			flooder.send(t, scan(first))
		}
		require.EqualValues(t, 512, flooder.frames()[2].GetAck().GetReceived().GetAckedSeq())
		reject := flooder.frames()[3].GetReject()
		require.Equal(t, uplinkv1.RejectCode_REJECT_CODE_RETRY_LATER, reject.GetCode())
		require.EqualValues(t, 60_000, reject.GetRetryAfterMs())
		require.True(t, flooder.open())
		flooder.send(t, resultFrame(t, 1, uplinkcontract.CommandResultPayloadV1, 1, results(1)...))
		require.EqualValues(t, 1, flooder.frames()[4].GetAck().GetReceived().GetAckedSeq(), "trần riêng cho từng luồng")

		other := h.connect(t, "", scanSupport())
		other.send(t, scan(1))
		require.EqualValues(t, 256, other.frames()[1].GetAck().GetReceived().GetAckedSeq())
		require.Equal(t, 1, counterOf(t, h.metrics, "edr_agent_gateway_scan_throttled_total"))
		require.Zero(t, counterOf(t, h.metrics, "edr_agent_gateway_command_result_throttled_total"))
	})
}
