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

// Kịch bản certutil là ba lần chạy tiến trình tải tệp từ mạng của cùng một người,
// cách nhau vài giây (LLD 06.16 mục 13). Lần sinh nào cũng ra cùng byte và cùng giờ:
// lab gửi lại sẽ là đúng các sự kiện cũ, và smoke chạy lúc nào thì ba lần đó cũng
// nằm trong một cửa sổ gộp.
func TestCertutilRecordsAreOneFixedDownload(t *testing.T) {
	t.Parallel()
	items, err := agentsim.CertutilRecords()
	require.NoError(t, err)
	again, err := agentsim.CertutilRecords()
	require.NoError(t, err)
	require.Equal(t, items, again)
	require.Len(t, items, 3)

	var last time.Time
	for _, raw := range items {
		var item uplinkv1.TelemetryItemV1
		require.NoError(t, proto.Unmarshal(raw, &item))
		process := item.GetProcess()
		require.Equal(t, uplinkv1.ProcessActivityV1_OPERATION_LAUNCH, process.GetOperation())
		require.Contains(t, strings.ToLower(process.GetCmdLine()), "certutil.exe -urlcache")
		at := time.UnixMilli(item.GetEventTimeUnixMs())
		require.True(t, at.After(last), "mỗi lần chạy một giờ riêng, tăng dần")
		last = at
	}
}
