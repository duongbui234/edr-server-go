package dlq

import (
	"bytes"
	"strings"
	"testing"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/duongbui234/edr-server-go/internal/contract/normcontract"
	"github.com/duongbui234/edr-server-go/internal/contract/rawcontract"
)

// Bản ghi có hai header edr-error-code (định dạng DLQ chỉ cho mỗi tên một
// lần): replay --error-code không được lọc theo một giá trị tuỳ ý rồi bỏ qua
// mà không dấu vết. Nó phải hiểu header như Plan và stats: in skip với lý do
// MALFORMED_HEADERS, để chạy thật còn ghi kiểm toán (review trục Standards B,
// J3).
func TestReplayFilterTreatsRepeatedErrorCodeAsMalformed(t *testing.T) {
	var out bytes.Buffer
	run := &replayRun{out: &out, dryRun: true, errorCode: "INVALID_PAYLOAD"}
	record := &kgo.Record{
		Topic: normcontract.DLQTopic, Partition: 0, Offset: 7,
		Headers: []kgo.RecordHeader{
			{Key: normcontract.HeaderSourceTopic, Value: []byte(rawcontract.Topic)},
			{Key: normcontract.HeaderErrorCode, Value: []byte("UNSUPPORTED_EVENT")},
			{Key: normcontract.HeaderErrorCode, Value: []byte("INVALID_PAYLOAD")},
		},
	}
	if err := run.handle(t.Context(), record); err != nil {
		t.Fatalf("handle trả %v", err)
	}
	if run.filtered != 0 || run.skipped != 1 || !strings.Contains(out.String(), "reason="+ReasonMalformedHeaders) {
		t.Fatalf("filtered=%d skipped=%d out=%q, cần skip với %s", run.filtered, run.skipped, out.String(), ReasonMalformedHeaders)
	}
}
