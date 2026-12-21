package agentsim

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
)

// Bộ sinh nội dung của chế độ tải (kế hoạch Q33): nội dung theo seed và chỉ
// số Agent, giờ phát sinh lấy lúc chạy. Cùng seed, cùng Agent, cùng giờ cho
// cùng byte; Agent khác cho dãy khác; mỗi bản ghi mang đúng giờ được giao và
// là một TelemetryItemV1 có body, trải qua nhiều loại telemetry của Phase 2.
func TestLoadContentIsSeededAndUsesRunTime(t *testing.T) {
	at := time.Date(2026, time.December, 20, 9, 30, 0, 123_000_000, time.UTC)
	sequence := func(seed uint64, index int) [][]byte {
		gen, err := newLoadContent(seed, index)
		require.NoError(t, err)
		var out [][]byte
		for i := range 200 {
			item, err := gen.next(at.Add(time.Duration(i) * 500 * time.Millisecond))
			require.NoError(t, err)
			out = append(out, item)
		}
		return out
	}

	first := sequence(5, 1)
	require.Equal(t, first, sequence(5, 1), "cùng seed và Agent cho cùng byte")
	require.NotEqual(t, first, sequence(5, 2), "Agent khác cho dãy khác")
	require.NotEqual(t, first, sequence(6, 1), "seed khác cho dãy khác")

	kinds := map[string]bool{}
	for i, raw := range first {
		item := &uplinkv1.TelemetryItemV1{}
		require.NoError(t, proto.Unmarshal(raw, item))
		require.Equal(t, at.Add(time.Duration(i)*500*time.Millisecond).UnixMilli(), item.GetEventTimeUnixMs(), "giờ phát sinh là giờ lúc chạy")
		require.NotNil(t, item.GetBody(), "mọi bản ghi có body")
		kinds[bodyKind(item)] = true
	}
	require.GreaterOrEqual(t, len(kinds), 6, "trải qua nhiều loại telemetry: %v", kinds)
}

// bodyKind trả tên trường oneof body đã đặt của item, để đếm loại telemetry.
func bodyKind(item *uplinkv1.TelemetryItemV1) string {
	field := item.ProtoReflect().WhichOneof(item.ProtoReflect().Descriptor().Oneofs().ByName("body"))
	if field == nil {
		return ""
	}
	return string(field.Name())
}
