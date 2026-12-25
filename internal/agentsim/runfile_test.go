package agentsim_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	uplinkv1 "github.com/duongbui234/edr-server-go/gen/edr/lab/uplink/v1"
	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Kịch bản run-file là một lần chạy tệp có mã băm, để smoke nhập đúng mã đó làm IoC
// (LLD 06.17 mục 11). Cùng seed cho cùng mã băm, khác seed khác mã: mỗi lần smoke một
// mã mới, nên lúc nhập nó chưa có trong danh sách nào và được đối chiếu lùi.
func TestRunFileRecordLaunchesAFileHashedFromTheSeed(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, time.December, 25, 9, 0, 0, 0, time.UTC)
	items, err := agentsim.RunFileRecords(7, at)
	require.NoError(t, err)
	require.Len(t, items, 1)

	var item uplinkv1.TelemetryItemV1
	require.NoError(t, proto.Unmarshal(items[0], &item))
	require.Equal(t, at.UnixMilli(), item.GetEventTimeUnixMs())
	process := item.GetProcess()
	require.Equal(t, uplinkv1.ProcessActivityV1_OPERATION_LAUNCH, process.GetOperation())
	require.Equal(t, agentsim.RunFileSHA256(7), process.GetImage().GetSha256())
	require.Regexp(t, `^[0-9a-f]{64}$`, agentsim.RunFileSHA256(7))
	require.NotEqual(t, agentsim.RunFileSHA256(7), agentsim.RunFileSHA256(8))
	// Không để luật mẫu certutil khớp thêm: smoke đếm cảnh báo của luật đó.
	require.NotContains(t, strings.ToLower(process.GetCmdLine()), "certutil")
}
