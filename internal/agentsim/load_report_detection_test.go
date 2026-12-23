package agentsim_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/duongbui234/edr-server-go/internal/agentsim"
)

const (
	checkScanLag     = "Luật chậm nhất trễ < 10 s"
	checkRulesLive   = "Đủ số luật đang chạy"
	checkNoGaps      = "Không khoảng trống phát hiện, không luật lỗi"
	checkStoreMatch  = "Luật tức thời: vào kho tới ghi khớp p95 ≤ 3 s"
	detectionMetrics = `# TYPE edr_detection_matches_total counter
edr_detection_matches_total{mode="alert"} 1234
# TYPE edr_detection_scan_duration_seconds histogram
edr_detection_scan_duration_seconds_bucket{type="filter",le="0.1"} 90
edr_detection_scan_duration_seconds_bucket{type="filter",le="0.5"} 100
edr_detection_scan_duration_seconds_bucket{type="filter",le="+Inf"} 100
edr_detection_scan_duration_seconds_sum{type="filter"} 5
edr_detection_scan_duration_seconds_count{type="filter"} 100
`
)

// detectionReport dựng thư mục kết quả của bài detection mà mọi ngưỡng đều đạt: tải
// đều như bài steady, 100 giây phát, số đo độ trễ luật mỗi 10 giây. files ghi đè tệp
// cùng tên.
func detectionReport(t *testing.T, files map[string]string) agentsim.LoadReportResult {
	t.Helper()
	d := newReportDir(t, "TEST=detection", "START_MS=1000000", "END_MS=1100000", "AGENTS=2", "RATE=2", "PROJECT=p",
		"RULES_FILTER=50", "RULES_COUNT=10", "RULES_FILTER_RUNNING=55", "RULES_COUNT_RUNNING=10", "GAPS=0")
	d.agents("all", agentA, agentB)
	d.table("all/acks.csv", "agent,ack_ms,elapsed_us,first_seq,records", []string{"1,1001000,100000,1,3", "2,1002000,100000,1,3"})
	d.table("all/samples.csv", "agent,seq,event_id,event_ms,acked_ms,visible_ms,latency_ms,polls,errors,status",
		[]string{"1,1,x,1002000,1003000,1005000,3000,3,0,visible"})
	d.table("all/pages.csv", "started_ms,elapsed_ms,items,error", []string{"1010000,200,50,"})
	var store []string
	for _, a := range []reportAgent{agentA, agentB} {
		for seq := int64(1); seq <= 3; seq++ {
			store = append(store, storeRow(t, a, seq, 1_000_000+seq*500, 1_001_000+seq*500, 1))
		}
	}
	d.store(store)
	d.write("api-check.tsv", fmt.Sprintf("1\t%s\t3\t3\t0\n2\t%s\t3\t3\t0\n", agentA.id, agentB.id))
	// Cột: giờ lấy mẫu, độ trễ luật chậm nhất, độ trễ mốc đọc, bản tin chờ, tuổi bản
	// tin chờ. Hai dòng ngoài lúc phát (trước START, sau END) không tính.
	var lag strings.Builder
	lag.WriteString("990000\t40\t0\t0\t0\n")
	for at := int64(1_000_000); at <= 1_100_000; at += 10_000 {
		value := "0"
		if at == 1_050_000 {
			value = "8.5"
		}
		fmt.Fprintf(&lag, "%d\t%s\t0.5\t2\t0.1\n", at, value)
	}
	lag.WriteString("1110000\t40\t0\t0\t0\n")
	d.write("lag.tsv", lag.String())
	// Ghi khớp sau giờ vào kho 1,2 tới 1,7 giây (ingest_time = 1_001_000 + seq×500).
	d.write("matches.tsv", fmt.Sprintf("%s\t1002700\n%s\t1003400\n%s\t1004200\n",
		agentA.eventID(t, 1), agentA.eventID(t, 2), agentA.eventID(t, 3)))
	d.write("detection-metrics.txt", detectionMetrics)
	for name, body := range files {
		d.write(name, body)
	}
	r, err := agentsim.LoadReport(d.dir)
	require.NoError(t, err)
	return r
}

// Bài detection (ticket 20 Phase 3; 06.16 mục 13, ca 5): ngưỡng Phase 2 cho Ack, tra
// cứu và trang, cộng bốn phép kiểm của phát hiện.
func TestLoadReportDetectionPasses(t *testing.T) {
	r := detectionReport(t, nil)

	for _, name := range []string{checkAckP95, checkAckP99, checkQuery, checkPage, checkNoLoss, checkAPI} {
		require.True(t, check(t, r, name).Pass, name)
	}
	require.Equal(t, "8.50 s (11 mẫu, quãng thiếu số lâu nhất 10.0 s)", check(t, r, checkScanLag).Value)
	require.True(t, check(t, r, checkScanLag).Pass)
	require.Equal(t, "55 luật lọc, 10 luật đếm", check(t, r, checkRulesLive).Value)
	require.True(t, check(t, r, checkRulesLive).Pass)
	require.True(t, check(t, r, checkNoGaps).Pass)
	require.Equal(t, "1.7 s (3 kết quả)", check(t, r, checkStoreMatch).Value)
	require.True(t, check(t, r, checkStoreMatch).Pass)
	require.True(t, r.Passed())
	edge := detectionReport(t, map[string]string{"lag.tsv": "1000000\t0\t0\t0\t0\n1010000\t9.967\t0\t0\t0\n1030000\t0\t0\t0\t0\n" +
		"1060000\t0\t0\t0\t0\n1090000\t0\t0\t0\t0\n"})
	require.True(t, check(t, edge, checkScanLag).Pass)
	require.Contains(t, check(t, edge, checkScanLag).Value, "9.97 s", "làm tròn một số lẻ thì đọc thành 10.0 s, như đã vi phạm ngưỡng")
	require.Contains(t, r.Markdown, "| filter | 100 | 500 ms |", "p95 thời gian đọc theo làn, lấy ngưỡng khoang")
	require.Contains(t, r.Markdown, "| 1234 |", "số kết quả khớp")
}

// Mỗi phép kiểm của phát hiện không đạt được một mình. Không có ca này thì một phép
// kiểm luôn đạt cũng qua được bài trên.
func TestLoadReportDetectionFails(t *testing.T) {
	const slow = "1000000\t0\t0\t0\t0\n1010000\t12\t0\t0\t0\n1100000\t0\t0\t0\t0\n"
	// meta dựng lại meta.env của detectionReport với số luật đếm và số khoảng trống khác.
	meta := func(countRunning, gaps int) map[string]string {
		return map[string]string{"meta.env": fmt.Sprintf("TEST=detection\nSTART_MS=1000000\nEND_MS=1100000\n"+
			"RULES_FILTER=50\nRULES_COUNT=10\nRULES_FILTER_RUNNING=55\nRULES_COUNT_RUNNING=%d\nGAPS=%d\n", countRunning, gaps)}
	}
	tests := []struct {
		name  string
		files map[string]string
		check string
	}{
		{name: "luật trễ quá 10 giây", files: map[string]string{"lag.tsv": slow}, check: checkScanLag},
		{
			// Bộ lấy mẫu đứng 60 giây: số lớn nhất của các mẫu còn lại không nói gì về quãng đó.
			name:  "thiếu số đo quá lâu",
			files: map[string]string{"lag.tsv": "1000000\t0\t0\t0\t0\n1070000\t0\t0\t0\t0\n1100000\t0\t0\t0\t0\n"},
			check: checkScanLag,
		},
		{
			// Kho hay PostgreSQL không trả lời thì số đo vắng mặt, cột để trống.
			name:  "số đo vắng mặt",
			files: map[string]string{"lag.tsv": "1000000\t\t0\t0\t0\n1100000\t\t0\t0\t0\n"},
			check: checkScanLag,
		},
		{name: "thiếu luật đang chạy", files: meta(9, 0), check: checkRulesLive},
		// Đếm trong database nên cả khoảng trống đã quét xong cũng tính.
		{name: "có khoảng trống phát hiện", files: meta(10, 1), check: checkNoGaps},
		{
			name:  "có luật lỗi",
			files: map[string]string{"detection-metrics.txt": detectionMetrics + "# TYPE edr_detection_rule_failures_total counter\nedr_detection_rule_failures_total{code=\"QUERY_TIMEOUT\"} 2\n"},
			check: checkNoGaps,
		},
		{
			// Không đọc được /metrics cuối bài thì không kết luận là không có khoảng trống.
			name:  "không có số đo cuối bài",
			files: map[string]string{"detection-metrics.txt": ""},
			check: checkNoGaps,
		},
		{
			name:  "ghi khớp chậm hơn 3 giây",
			files: map[string]string{"matches.tsv": agentA.eventID(t, 1) + "\t1006000\n"},
			check: checkStoreMatch,
		},
		{name: "không kết quả nào", files: map[string]string{"matches.tsv": ""}, check: checkStoreMatch},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := detectionReport(t, tt.files)
			require.False(t, check(t, r, tt.check).Pass, check(t, r, tt.check).Value)
			require.False(t, r.Passed())
		})
	}
}
