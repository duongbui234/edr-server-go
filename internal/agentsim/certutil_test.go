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

// Chuỗi cha của certutil (LLD 9.9 mục 9) là explorer → Word → cmd, đều ra đời trước lần
// chạy certutil đầu, nối nhau đúng PID và giờ tạo của cha, và không dòng lệnh nào khiến luật
// certutil khớp thêm.
func TestCertutilParentsLeadToCertutil(t *testing.T) {
	t.Parallel()
	parents, err := agentsim.CertutilParentRecords()
	require.NoError(t, err)
	attempts, err := agentsim.CertutilRecords()
	require.NoError(t, err)

	decode := func(raw []byte) (*uplinkv1.ProcessActivityV1, time.Time) {
		var item uplinkv1.TelemetryItemV1
		require.NoError(t, proto.Unmarshal(raw, &item))
		return item.GetProcess(), time.UnixMilli(item.GetEventTimeUnixMs())
	}
	first, firstAt := decode(attempts[0])

	var names []string
	var pid uint32
	var created int64
	var last time.Time
	for i, raw := range parents {
		process, at := decode(raw)
		require.Equal(t, uplinkv1.ProcessActivityV1_OPERATION_LAUNCH, process.GetOperation())
		if i > 0 {
			require.Equal(t, pid, process.GetParentPid(), "con ghi đúng PID cha")
		}
		// Cha của explorer.exe không được gửi nên không có giờ tạo; các tầng dưới ghi đúng giờ
		// tạo của cha, để cây tiến trình nối chắc chắn.
		require.Equal(t, created, process.GetParentCreatedTimeUnixMs())
		require.True(t, at.After(last) && at.Before(firstAt), "cha ra đời trước con")
		require.Equal(t, at.UnixMilli(), process.GetCreatedTimeUnixMs())
		require.NotContains(t, strings.ToLower(process.GetCmdLine()), "certutil")
		path := process.GetImage().GetPath()
		names = append(names, strings.ToLower(path[strings.LastIndex(path, `\`)+1:]))
		pid, created, last = process.GetPid(), process.GetCreatedTimeUnixMs(), at
	}
	require.Equal(t, []string{"explorer.exe", "winword.exe", "cmd.exe"}, names)
	require.Equal(t, pid, first.GetParentPid(), "certutil do cmd.exe cuối chuỗi chạy")
	for _, raw := range attempts {
		process, _ := decode(raw)
		require.Equal(t, created, process.GetParentCreatedTimeUnixMs())
	}
}
