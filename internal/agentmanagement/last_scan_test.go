package agentmanagement

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	rawv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/raw/v1"
	scanv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/scan/v1"
	uplink "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// TestPermanentScanError: 21000 là lỗi vĩnh viễn như lớp 22 và 23. Coi nó là tạm thời thì một lô bản kê hỏng được thử lại mãi
// và giữ cả partition agent.scan (LLD 9.4 mục 5.3).
func TestPermanentScanError(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err  error
		want bool
	}{
		"một mã lặp trong câu ghi theo lô": {&pgconn.PgError{Code: "21000"}, true},
		"chữ sai mã hoá":                   {&pgconn.PgError{Code: "22021"}, true},
		"bản cài không còn":                {&pgconn.PgError{Code: "23503"}, true},
		"deadlock":                         {&pgconn.PgError{Code: "40P01"}, false},
		"PostgreSQL đang tắt":              {&pgconn.PgError{Code: "57P01"}, false},
		"mất kết nối":                      {errors.New("đứt"), false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.Equal(t, tc.want, permanentScanError(fmt.Errorf("ghi tệp cách ly: %w", tc.err)))
		})
	}
}

// TestReadScanBatch: nhận lô phiên bản 1 và 2; lô thiếu định danh hay phiên bản lạ bị từ chối cả lô.
func TestReadScanBatch(t *testing.T) {
	t.Parallel()
	agentID, received := uuid.New(), time.Date(2026, 12, 29, 12, 31, 0, 0, time.UTC)
	event := &scanv1.ScanItemV1{Body: &scanv1.ScanItemV1_QuarantineEvent{QuarantineEvent: &scanv1.QuarantineEvent{ItemId: "q"}}}
	inventory := &scanv1.ScanItemV1{Body: &scanv1.ScanItemV1_QuarantineInventory{QuarantineInventory: &scanv1.QuarantineInventoryV1{Part: 1}}}
	tamper := &scanv1.ScanItemV1{Body: &scanv1.ScanItemV1_TamperEvent{TamperEvent: &scanv1.TamperEvent{FindingId: "t"}}}
	for _, tc := range []struct {
		name       string
		item       *scanv1.ScanItemV1
		edit       func(*rawv1.RawUplinkBatch)
		ok         bool
		quarantine bool // Lô có phần cho danh sách tệp cách ly.
	}{
		{"sự kiện ở phiên bản 1", event, func(*rawv1.RawUplinkBatch) {}, true, true},
		{"bản kê ở phiên bản 2", inventory, func(b *rawv1.RawUplinkBatch) { b.Batch.PayloadVersion = 2 }, true, true},
		{"can thiệp không thuộc danh sách", tamper, func(*rawv1.RawUplinkBatch) {}, true, false},
		{"phiên bản lạ", event, func(b *rawv1.RawUplinkBatch) { b.Batch.PayloadVersion = 3 }, false, false},
		{"luồng khác", event, func(b *rawv1.RawUplinkBatch) { b.Batch.Stream = uplink.Stream_STREAM_ALERT }, false, false},
		{"agent_id sai dạng", event, func(b *rawv1.RawUplinkBatch) { b.AgentId = "KT-05" }, false, false},
		{"thiếu giờ nhận", event, func(b *rawv1.RawUplinkBatch) { b.FirstReceivedTimeUnixMs = 0 }, false, false},
		{"thiếu số bản ghi", event, func(b *rawv1.RawUplinkBatch) { b.Batch.FirstSeq = 0 }, false, false},
		{"payload hỏng", event, func(b *rawv1.RawUplinkBatch) { b.Batch.Payload = []byte{0xff} }, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			payload, err := proto.Marshal(&scanv1.ScanBatchV1{Events: []*scanv1.ScanItemV1{tc.item}})
			require.NoError(t, err)
			envelope := &rawv1.RawUplinkBatch{AgentId: agentID.String(), FirstReceivedTimeUnixMs: received.UnixMilli(),
				Batch: &uplink.UplinkBatch{Stream: uplink.Stream_STREAM_SCAN, FirstSeq: 7, Count: 1, PayloadVersion: 1, Payload: payload}}
			tc.edit(envelope)
			value, err := proto.Marshal(envelope)
			require.NoError(t, err)
			batch, err := readScanBatch(value)
			if !tc.ok {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, []any{agentID, received, int64(7)}, []any{batch.agentID, batch.receivedAt, batch.firstSeq})
			require.Equal(t, tc.quarantine, batch.touchesQuarantine())
		})
	}
}
