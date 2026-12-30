package agentsim_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

const (
	checkDownloadAll   = "Mọi Agent tải xong gói ≤ 10 phút"
	checkDownloadAck   = "Ack p95 lúc cả nhóm tải ≤ 1,2 lần lúc tải đều"
	checkDownloadSlots = "Gateway không cho quá trần, tải xong thì trả hết chỗ"

	downloadHeader = "agent,started_ms,finished_ms,bytes,attempts,busy,busy_wait_ms,broken,error"
)

// downloadAcks ghi acks.csv: một Ack mỗi giây trong cả bài, mất busyMS mili giây từ lúc giao gói (giây 60) tới lúc
// Agent cuối tải xong (giây 120), và 100 mili giây ngoài quãng đó.
func downloadAcks(busyMS int) string {
	var b strings.Builder
	b.WriteString("agent,ack_ms,elapsed_us,first_seq,records\n")
	for at := 1_001_000; at < 1_900_000; at += 1000 {
		ms := 100
		if at >= 1_060_000 && at <= 1_120_000 {
			ms = busyMS
		}
		fmt.Fprintf(&b, "%d,%d,%d,1,1\n", 1+at/1000%2, at, ms*1000)
	}
	return b.String()
}

// downloadReport dựng thư mục kết quả của bài download mà mọi ngưỡng đều đạt: hai Agent, giao gói ở giây 60, trần một
// lượt, xong ở giây 90 và 120. files ghi đè tệp cùng tên.
func downloadReport(t *testing.T, files map[string]string) agentsim.LoadReportResult {
	t.Helper()
	d := newReportDir(t, "TEST=download", "START_MS=1000000", "END_MS=1900000", "AGENTS=2", "RATE=2", "PROJECT=p",
		"DOWNLOAD_AT_MS=1060000", "DOWNLOAD_LIMIT=1", "DOWNLOAD_MBIT=1000", "DOWNLOAD_BYTES=100000000", "DOWNLOAD_SPREAD_SECONDS=60")
	d.agents("all", agentA, agentB)
	d.write("all/acks.csv", downloadAcks(120))
	d.table("all/downloads.csv", downloadHeader, []string{
		"1,1065000,1090000,100000000,1,0,0,0,", "2,1070000,1120000,100000000,3,1,20000,1,",
	})
	d.write("gateway-downloads.tsv", "1059000\t0\t0\t0\n1080000\t1\t1\t0\n1082000\t\t\t\n1130000\t0\t1\t0\n") // Dòng ba: một lần hỏi hỏng.
	var store []string
	for _, a := range []reportAgent{agentA, agentB} {
		for seq := int64(1); seq <= 3; seq++ {
			store = append(store, storeRow(t, a, seq, 1_000_000+seq*500, 1_001_000+seq*500, 1))
		}
	}
	d.store(store)
	d.write("api-check.tsv", fmt.Sprintf("1\t%s\t3\t3\t0\n2\t%s\t3\t3\t0\n", agentA.id, agentB.id))
	for name, body := range files {
		d.write(name, body)
	}
	r, err := agentsim.LoadReport(d.dir)
	require.NoError(t, err)
	return r
}

// Bài cả nhóm cùng tải (Q35): Ack lúc tải so với nền trong cùng lượt, đúng 1,2 lần thì vẫn đạt.
func TestLoadReportDownloadPasses(t *testing.T) {
	r := downloadReport(t, nil)
	require.Equal(t, "2/2 Agent, Agent cuối sau 60.0 s", check(t, r, checkDownloadAll).Value)
	require.Equal(t, "1.20 lần: 120 ms so với 100 ms", check(t, r, checkDownloadAck).Value)
	require.Equal(t, "cao nhất 1/1, cuối bài 0", check(t, r, checkDownloadSlots).Value)
	require.True(t, r.Passed(), "%+v", r.Checks)
	require.Contains(t, r.Markdown, "trần 1 lượt cùng lúc, đường ra của cổng agent bóp ở 1000 Mbit/s")
	require.Contains(t, r.Markdown, "| Từ yêu cầu đầu tiên tới lúc đủ gói | 2 | 25.0 s | 50.0 s | 50.0 s | 50.0 s |")
	require.Contains(t, r.Markdown, "| 27 Mbit/s | 1 | 1 | 1/3 | 1 | 0 |", "200 MB trong 60 giây; mẫu hỏng không tính")
}

// Một phần mười số lô phải chờ một giây rồi gửi lại, ở cả lúc tải đều lẫn lúc tải gói. p95 từ lần gửi đầu khi đó là
// khoảng chờ ấy ở cả hai quãng, nên phép kiểm Q35 đạt dù lần gửi được nhận đã chậm gấp ba. Báo cáo phải cho thấy cả hai.
func TestLoadReportDownloadShowsWhatResendsHide(t *testing.T) {
	var b strings.Builder
	b.WriteString("agent,ack_ms,elapsed_us,first_seq,records,first_elapsed_us\n")
	for i := range 900 { // Mỗi giây một Ack từ giây 1; giao gói ở giây 60, Agent cuối xong ở giây 120.
		at, ms := 1_001_000+i*1000, 100
		if at >= 1_060_000 && at <= 1_120_000 {
			ms = 300
		}
		first := ms
		if i%10 == 0 { // Lô này bị trả RETRY_LATER một lần rồi mới được nhận.
			first += 1000
		}
		fmt.Fprintf(&b, "%d,%d,%d,1,1,%d\n", 1+i%2, at, ms*1000, first*1000)
	}
	r := downloadReport(t, map[string]string{"all/acks.csv": b.String()})
	require.Equal(t, "1.18 lần: 1300 ms so với 1100 ms", check(t, r, checkDownloadAck).Value)
	require.True(t, check(t, r, checkDownloadAck).Pass)
	require.Contains(t, r.Markdown, "| Tải đều | 59 | 100 ms | 100 ms | 100 ms | 100 ms |")
	require.Contains(t, r.Markdown, "| Cả nhóm tải | 61 | 300 ms | 300 ms | 300 ms | 300 ms |")
	require.Contains(t, r.Markdown, "Lô phải gửi lại: tải đều 10.2%, cả nhóm tải 9.8%, sau đó 10.0%.")
}

// Mỗi phép kiểm của bài download không đạt được một mình.
func TestLoadReportDownloadFails(t *testing.T) {
	rows := func(second string) map[string]string {
		return map[string]string{"all/downloads.csv": downloadHeader + "\n1,1065000,1090000,100000000,1,0,0,0,\n" + second + "\n"}
	}
	for _, tt := range []struct {
		name  string
		files map[string]string
		check string
	}{
		{"Ack chậm hơn nền 21%", map[string]string{"all/acks.csv": downloadAcks(121)}, checkDownloadAck},
		{"không có Ack nào", map[string]string{"all/acks.csv": ""}, checkDownloadAck},
		{"một Agent chưa xong", rows("2,1070000,,5000,3,1,20000,1,hết giờ"), checkDownloadAll},
		{"Agent cuối quá 10 phút", rows("2,1070000,1660001,100000000,3,1,20000,1,"), checkDownloadAll},
		{"thiếu một Agent", map[string]string{"all/downloads.csv": downloadHeader + "\n1,1065000,1090000,100000000,1,0,0,0,\n"}, checkDownloadAll},
		{"quá trần", map[string]string{"gateway-downloads.tsv": "1080000\t2\t1\t0\n1130000\t0\t1\t0\n"}, checkDownloadSlots},
		{"còn chỗ chưa trả", map[string]string{"gateway-downloads.tsv": "1080000\t1\t1\t0\n1130000\t1\t1\t0\n"}, checkDownloadSlots},
		{"không hỏi được Gateway", map[string]string{"gateway-downloads.tsv": ""}, checkDownloadSlots},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := downloadReport(t, tt.files)
			require.False(t, check(t, r, tt.check).Pass, "%+v", check(t, r, tt.check))
			require.False(t, r.Passed())
		})
	}
}
