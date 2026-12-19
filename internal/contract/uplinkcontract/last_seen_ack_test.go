package uplinkcontract

import (
	"testing"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Hello.last_seen_ack hợp lệ cho mốc từng luồng; luồng không báo là mốc 0
// (06.1 "Mở phiên và đối chiếu mốc": N là mốc không âm Agent báo).
func TestReportedAcksFillsMissingStreamsWithZero(t *testing.T) {
	got, err := ReportedAcks([]*uplinkv1.Cursor{
		{Stream: uplinkv1.Stream_STREAM_SCAN, AckedSeq: 42},
		{Stream: uplinkv1.Stream_STREAM_TELEMETRY, AckedSeq: 0},
	})
	if err != nil {
		t.Fatalf("last_seen_ack hợp lệ bị từ chối: %v", err)
	}
	want := map[uplinkv1.Stream]int64{uplinkv1.Stream_STREAM_SCAN: 42}
	for _, stream := range ReceiveStreams {
		if got[stream] != want[stream] {
			t.Errorf("mốc luồng %s = %d, mong đợi %d", stream, got[stream], want[stream])
		}
	}
	if len(got) != len(ReceiveStreams) {
		t.Errorf("trả %d luồng, mong đợi đủ %d luồng", len(got), len(ReceiveStreams))
	}
}

// last_seen_ack sai khuôn dạng bị từ chối thay vì đoán ý Agent: mốc âm, luồng
// không có mốc nhận và một luồng báo hai lần.
func TestReportedAcksRejectsMalformedCursors(t *testing.T) {
	for name, cursors := range map[string][]*uplinkv1.Cursor{
		"mốc âm":            {{Stream: uplinkv1.Stream_STREAM_TELEMETRY, AckedSeq: -1}},
		"luồng UNSPECIFIED": {{Stream: uplinkv1.Stream_STREAM_UNSPECIFIED, AckedSeq: 1}},
		"luồng chưa biết":   {{Stream: uplinkv1.Stream(99), AckedSeq: 1}},
		"luồng báo hai lần": {
			{Stream: uplinkv1.Stream_STREAM_ALERT, AckedSeq: 1},
			{Stream: uplinkv1.Stream_STREAM_ALERT, AckedSeq: 2},
		},
		"phần tử nil": {nil},
	} {
		if _, err := ReportedAcks(cursors); err == nil {
			t.Errorf("%s: mong đợi lỗi, nhận nil", name)
		}
	}
}
