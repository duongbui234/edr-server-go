package agentgateway

import (
	"testing"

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
	const ok = uplinkv1.RejectCode_REJECT_CODE_UNSPECIFIED
	for _, tt := range []struct {
		name    string
		version uint32
		items   []*scanv1.ScanItemV1
		want    uplinkv1.RejectCode
	}{
		{"sự kiện ở phiên bản 1", uplinkcontract.ScanPayloadV1, []*scanv1.ScanItemV1{event}, ok},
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
