package agentsim_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

// Tên các phép kiểm của bài content, như trên báo cáo.
const (
	checkContentSeeded = "Trước khi bấm, mọi Agent đang chạy bản cũ"
	checkContentAll    = "Mọi Agent nạp bản mới ≤ 10 phút từ lúc bấm Phát hành"
	checkContentServer = "Server thấy mọi Máy đang chạy bản mới ≤ 10 phút"
	checkContentFiles  = "Mỗi Agent chỉ tải đúng các tệp đã đổi"
)

const contentHeader = "agent,at_ms,action,version,files,bytes,busy,error"

// contentReport dựng thư mục kết quả của bài content mà mọi ngưỡng đều đạt: hai Agent chạy bản cũ, bấm Phát hành ở
// 1.060.000, mỗi Agent tải 2 tệp 3 byte và nạp xong sau 30 rồi 60 giây. files thay nội dung tệp cùng tên.
func contentReport(t *testing.T, files map[string]string) agentsim.LoadReportResult {
	t.Helper()
	d := newReportDir(t, "TEST=content", "START_MS=1000000", "END_MS=1900000", "AGENTS=2", "RELEASE_AT_MS=1060000",
		"CONTENT_OLD_VERSION=1.1.0", "CONTENT_VERSION=1.2.0", "CONTENT_CHANGED=2", "CONTENT_FILE_BYTES=3",
		"CONTENT_FILES=100", "DOWNLOAD_LIMIT=1", "DOWNLOAD_MBIT=1000")
	d.write("all/content.csv", strings.Join([]string{contentHeader,
		"1,1010000,running,1.1.0,0,0,0,",
		"2,1020000,running,1.1.0,0,0,0,",
		"1,1070000,download,1.2.0,2,0,1,tải: Gateway trả 503",
		"1,1080000,download,1.2.0,2,6,0,",
		"2,1100000,download,1.2.0,2,6,0,",
		"1,1090000,running,1.2.0,0,0,0,",
		"2,1120000,running,1.2.0,0,0,0,",
	}, "\n")+"\n")
	d.write("content-rollout.tsv", "1062000\t1.2.0\t0\t0\n1100000\t1.2.0\t1\t0\n1122000\t1.2.0\t2\t0\n1124000\t\t\t\n")
	d.write("gateway-downloads.tsv", "1080000\t1\t1\t0\n1130000\t0\t1\t0\n")
	for name, content := range files {
		d.write(name, content)
	}
	r, err := agentsim.LoadReport(d.dir)
	require.NoError(t, err)
	return r
}

// Đủ bốn điều kiện thì đạt, số đo tính từ lúc bấm.
func TestLoadReportContentPasses(t *testing.T) {
	r := contentReport(t, nil)
	require.Equal(t, "2/2 Agent", check(t, r, checkContentSeeded).Value)
	require.Equal(t, "2/2 Agent, Agent cuối sau 60.0 s", check(t, r, checkContentAll).Value)
	require.Equal(t, "2/2 Máy sau 62.0 s", check(t, r, checkContentServer).Value)
	require.Equal(t, "2/2 Agent; mỗi Agent 2 tới 2 tệp, 6 tới 6 byte", check(t, r, checkContentFiles).Value)
	for _, name := range []string{checkContentSeeded, checkContentAll, checkContentServer, checkContentFiles, checkDownloadSlots} {
		require.True(t, check(t, r, name).Pass, name)
	}
}

// Một Agent không nạp bản mới, hoặc tải thừa tệp, hoặc server không thấy đủ: phép kiểm tương ứng không đạt.
func TestLoadReportContentFails(t *testing.T) {
	cases := []struct {
		name, file, content, failed string
	}{
		{"thiếu một Agent", "all/content.csv", contentHeader + "\n1,1090000,running,1.2.0,0,0,0,\n", checkContentAll},
		{"quá 10 phút", "all/content.csv", contentHeader + "\n1,1090000,running,1.2.0,0,0,0,\n2,1660001,running,1.2.0,0,0,0,\n", checkContentAll},
		{"tải cả gói", "all/content.csv", contentHeader + "\n1,1080000,download,1.2.0,100,300,0,\n2,1080000,download,1.2.0,2,6,0,\n", checkContentFiles},
		{"server chưa thấy đủ", "content-rollout.tsv", "1100000\t1.2.0\t1\t0\n", checkContentServer},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			require.False(t, check(t, contentReport(t, map[string]string{tc.file: tc.content}), tc.failed).Pass)
		})
	}
}
